// Package repoaudit enforces Aion architectural, concurrency, safety, workflow,
// and test hygiene invariants mechanically via AST and repository contract checks.
package repoaudit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not locate repository root (go.mod)")
		}
		dir = parent
	}
}

type parsedFile struct {
	rel  string
	pkg  string
	fset *token.FileSet
	file *ast.File
}

func walkGoFiles(t *testing.T, root string, wantTest bool) []parsedFile {
	t.Helper()
	var out []parsedFile
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".git" || name == ".artideck" || name == "build" || name == "dist" || name == ".mygo" || name == "website" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		isTest := strings.HasSuffix(name, "_test.go")
		if isTest != wantTest {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		out = append(out, parsedFile{
			rel:  rel,
			pkg:  filepath.ToSlash(filepath.Dir(rel)),
			fset: fset,
			file: f,
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func importAliases(f *ast.File, targetPath string) map[string]bool {
	aliases := map[string]bool{}
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil || p != targetPath {
			continue
		}
		if imp.Name != nil && imp.Name.Name != "_" && imp.Name.Name != "." {
			aliases[imp.Name.Name] = true
		} else {
			parts := strings.Split(p, "/")
			aliases[parts[len(parts)-1]] = true
		}
	}
	return aliases
}

func isStoreLockCall(call *ast.CallExpr) (string, ast.Expr, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", nil, false
	}
	switch sel.Sel.Name {
	case "Exclusive", "ExclusiveScope", "Read", "Write":
		if len(call.Args) == 2 {
			return sel.Sel.Name, call.Args[1], true
		}
	}
	return "", nil, false
}

// Store locks must never invert BackupOperation -> Exclusive order, perform HTTP/UI work while locked, or replace databases outside store/backup packages.
func TestStoreLockOrderingAndNoBlockingIO(t *testing.T) {
	root := repoRoot(t)
	files := walkGoFiles(t, root, false)

	// Index intra-package function and method bodies for transitive call checks.
	type fnBody struct {
		pf   parsedFile
		body *ast.BlockStmt
	}
	pkgFuncs := map[string]map[string][]fnBody{}
	for _, pf := range files {
		if pkgFuncs[pf.pkg] == nil {
			pkgFuncs[pf.pkg] = map[string][]fnBody{}
		}
		for _, decl := range pf.file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			pkgFuncs[pf.pkg][fd.Name.Name] = append(pkgFuncs[pf.pkg][fd.Name.Name], fnBody{pf: pf, body: fd.Body})
		}
	}

	// Check ReplaceDatabase is never invoked outside backend/store and backend/backup.
	for _, pf := range files {
		if pf.pkg == "backend/store" || pf.pkg == "backend/backup" {
			continue
		}
		ast.Inspect(pf.file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if ok && (sel.Sel.Name == "ReplaceDatabase" || sel.Sel.Name == "ReplaceDatabaseLocked") {
				pos := pf.fset.Position(sel.Pos())
				t.Errorf("%s:%d: ReplaceDatabase is restricted to backend/store and backend/backup", pf.rel, pos.Line)
			}
			return true
		})
	}

	var inspectLocked func(pf parsedFile, node ast.Node, visited map[string]bool, origin string)
	inspectLocked = func(pf parsedFile, node ast.Node, visited map[string]bool, origin string) {
		httpAliases := importAliases(pf.file, "net/http")
		uiAliases := importAliases(pf.file, "github.com/egoist/mygo/ui")

		ast.Inspect(node, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fun := call.Fun.(type) {
			case *ast.SelectorExpr:
				name := fun.Sel.Name
				if name == "BackupOperation" {
					pos := pf.fset.Position(call.Pos())
					t.Errorf("%s:%d: lock order violation: BackupOperation called inside %s (must acquire BackupOperation before Exclusive/Read/Write)", pf.rel, pos.Line, origin)
				}
				if ident, ok := fun.X.(*ast.Ident); ok {
					if httpAliases[ident.Name] {
						pos := pf.fset.Position(call.Pos())
						t.Errorf("%s:%d: blocking net/http call %s.%s inside %s", pf.rel, pos.Line, ident.Name, name, origin)
					}
					if uiAliases[ident.Name] {
						pos := pf.fset.Position(call.Pos())
						t.Errorf("%s:%d: UI call %s.%s inside %s", pf.rel, pos.Line, ident.Name, name, origin)
					}
				}
				// Follow intra-package method calls transitively.
				key := pf.pkg + "." + name
				if !visited[key] {
					if bodies := pkgFuncs[pf.pkg][name]; len(bodies) > 0 {
						visited[key] = true
						for _, b := range bodies {
							inspectLocked(b.pf, b.body, visited, origin)
						}
					}
				}
			case *ast.Ident:
				key := pf.pkg + "." + fun.Name
				if !visited[key] {
					if bodies := pkgFuncs[pf.pkg][fun.Name]; len(bodies) > 0 {
						visited[key] = true
						for _, b := range bodies {
							inspectLocked(b.pf, b.body, visited, origin)
						}
					}
				}
			}
			return true
		})
	}

	for _, pf := range files {
		ast.Inspect(pf.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			method, cbExpr, ok := isStoreLockCall(call)
			if !ok {
				return true
			}
			pos := pf.fset.Position(call.Pos())
			origin := pf.rel + ":" + strconv.Itoa(pos.Line) + " (" + method + ")"
			switch cb := cbExpr.(type) {
			case *ast.FuncLit:
				inspectLocked(pf, cb.Body, map[string]bool{}, origin)
			case *ast.Ident:
				for _, b := range pkgFuncs[pf.pkg][cb.Name] {
					inspectLocked(b.pf, b.body, map[string]bool{pf.pkg + "." + cb.Name: true}, origin)
				}
			case *ast.SelectorExpr:
				for _, b := range pkgFuncs[pf.pkg][cb.Sel.Name] {
					inspectLocked(b.pf, b.body, map[string]bool{pf.pkg + "." + cb.Sel.Name: true}, origin)
				}
			}
			return true
		})
	}
}

// Every SQLite BeginTx call in production code must defer Rollback in the same block so failed transactions never leak locks.
func TestSQLiteBeginTxAlwaysDefersRollback(t *testing.T) {
	root := repoRoot(t)
	for _, pf := range walkGoFiles(t, root, false) {
		ast.Inspect(pf.file, func(n ast.Node) bool {
			block, ok := n.(*ast.BlockStmt)
			if !ok {
				return true
			}
			for i, stmt := range block.List {
				assign, ok := stmt.(*ast.AssignStmt)
				if !ok || len(assign.Rhs) != 1 || len(assign.Lhs) < 1 {
					continue
				}
				call, ok := assign.Rhs[0].(*ast.CallExpr)
				if !ok {
					continue
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "BeginTx" {
					continue
				}
				txIdent, ok := assign.Lhs[0].(*ast.Ident)
				if !ok {
					continue
				}
				hasDeferRollback := false
				for _, later := range block.List[i+1:] {
					def, ok := later.(*ast.DeferStmt)
					if !ok {
						continue
					}
					dsel, ok := def.Call.Fun.(*ast.SelectorExpr)
					if !ok || dsel.Sel.Name != "Rollback" {
						continue
					}
					if x, ok := dsel.X.(*ast.Ident); ok && x.Name == txIdent.Name {
						hasDeferRollback = true
						break
					}
				}
				if !hasDeferRollback {
					pos := pf.fset.Position(stmt.Pos())
					t.Errorf("%s:%d: BeginTx assigned to %s without defer %s.Rollback() in same block", pf.rel, pos.Line, txIdent.Name, txIdent.Name)
				}
			}
			return true
		})
	}
}

// Tests must use channels, custom dispatch queues, and deterministic clocks instead of time.Sleep.
func TestNoTimeSleepInTests(t *testing.T) {
	root := repoRoot(t)
	for _, pf := range walkGoFiles(t, root, true) {
		timeAliases := importAliases(pf.file, "time")
		if len(timeAliases) == 0 {
			continue
		}
		ast.Inspect(pf.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Sleep" {
				return true
			}
			if ident, ok := sel.X.(*ast.Ident); ok && timeAliases[ident.Name] {
				pos := pf.fset.Position(call.Pos())
				t.Errorf("%s:%d: forbidden time.Sleep in test; use channels or deterministic clocks", pf.rel, pos.Line)
			}
			return true
		})
	}
}

// Tests must stay isolated from real OS user directories and external command execution except explicitly allowlisted command-quoting tests.
func TestTestIsolationFromHostUserDirsAndRawExec(t *testing.T) {
	root := repoRoot(t)
	allowedExecTests := map[string]bool{
		"frontend/mcp_config_test.go":         true,
		"frontend/mcp_config_windows_test.go": true,
	}
	forbiddenOS := map[string]bool{
		"UserHomeDir":   true,
		"UserConfigDir": true,
		"UserCacheDir":  true,
	}

	for _, pf := range walkGoFiles(t, root, true) {
		osAliases := importAliases(pf.file, "os")
		execAliases := importAliases(pf.file, "os/exec")
		ast.Inspect(pf.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			if osAliases[ident.Name] && forbiddenOS[sel.Sel.Name] {
				pos := pf.fset.Position(call.Pos())
				t.Errorf("%s:%d: test calls %s.%s; use t.TempDir() and t.Setenv instead of real user dirs", pf.rel, pos.Line, ident.Name, sel.Sel.Name)
			}
			if execAliases[ident.Name] && (sel.Sel.Name == "Command" || sel.Sel.Name == "CommandContext") && !allowedExecTests[pf.rel] {
				pos := pf.fset.Position(call.Pos())
				t.Errorf("%s:%d: test calls %s.%s outside allowlisted platform command tests; stub through frontend.Host", pf.rel, pos.Line, ident.Name, sel.Sel.Name)
			}
			return true
		})
	}
}

// Every top-level Test function must open with a behaviour comment (either immediately above func or as the first comment inside its body).
func TestEveryTopLevelTestHasBehaviourComment(t *testing.T) {
	root := repoRoot(t)
	for _, pf := range walkGoFiles(t, root, true) {
		for _, decl := range pf.file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || fd.Body == nil {
				continue
			}
			name := fd.Name.Name
			if !strings.HasPrefix(name, "Test") || name == "TestMain" {
				continue
			}
			if fd.Doc != nil && strings.TrimSpace(fd.Doc.Text()) != "" {
				continue
			}
			hasBodyOpeningComment := false
			bodyStart := fd.Body.Lbrace
			firstStmtPos := fd.Body.Rbrace
			if len(fd.Body.List) > 0 {
				firstStmtPos = fd.Body.List[0].Pos()
			}
			for _, cg := range pf.file.Comments {
				if cg.Pos() > bodyStart && cg.End() < firstStmtPos && strings.TrimSpace(cg.Text()) != "" {
					hasBodyOpeningComment = true
					break
				}
			}
			if !hasBodyOpeningComment {
				pos := pf.fset.Position(fd.Pos())
				t.Errorf("%s:%d: %s is missing an opening one-sentence behaviour comment", pf.rel, pos.Line, name)
			}
		}
	}
}

// GitHub release and CI workflows must preserve draft-release lookup safety, keychain cleanup, and headless-only CI gates.
func TestWorkflowSafetyContracts(t *testing.T) {
	root := repoRoot(t)

	releaseBytes, err := os.ReadFile(filepath.Join(root, ".github/workflows/release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	release := strings.ReplaceAll(string(releaseBytes), "\r\n", "\n")

	// Verify both platform jobs validate release state before any mygo build -upload step.
	uploadRe := regexp.MustCompile(`(?m)^\s*run:\s+.*mygo build\b.*-upload\b`)
	parts := strings.Split(release, "\n  release-")
	if len(parts) < 3 {
		t.Fatalf("expected macOS and Windows release jobs in release.yml, got %d job blocks", len(parts)-1)
	}
	for _, job := range parts[1:] {
		jobName := strings.SplitN(job, ":", 2)[0]
		uploadLoc := uploadRe.FindStringIndex(job)
		if uploadLoc == nil {
			continue
		}
		uploadIdx := uploadLoc[0]
		checkIdx := strings.Index(job, "- name: Check existing GitHub Release state")
		if checkIdx < 0 || checkIdx > uploadIdx {
			t.Errorf("release-%s: missing 'Check existing GitHub Release state' step before -upload", jobName)
			continue
		}
		rest := job[checkIdx+len("- name: Check existing GitHub Release state"):]
		nextStep := strings.Index(rest, "\n      - name:")
		checkBlock := rest
		if nextStep >= 0 {
			checkBlock = rest[:nextStep]
		}
		if !strings.Contains(checkBlock, "'[]'") || !strings.Contains(checkBlock, "'[true]'") || !strings.Contains(checkBlock, "exit 1") {
			t.Errorf("release-%s: release lookup step must allow only absent ('[]') or draft ('[true]') and exit 1 otherwise", jobName)
		}
		if strings.Contains(checkBlock, "continue-on-error: true") || strings.Contains(checkBlock, "|| true") {
			t.Errorf("release-%s: release lookup step must not swallow lookup failures", jobName)
		}
	}
	if !strings.Contains(release, "if: always()") || !strings.Contains(release, "delete-keychain") {
		t.Error("release.yml must clean up temporary signing keychain under if: always()")
	}
	if !strings.Contains(release, "CHANGELOG.md") || !strings.Contains(release, "mygo.json") {
		t.Error("release.yml must validate mygo.json version against tag and CHANGELOG.md")
	}

	ciBytes, err := os.ReadFile(filepath.Join(root, ".github/workflows/ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	ci := strings.ReplaceAll(string(ciBytes), "\r\n", "\n")
	if strings.Contains(ci, "-tags e2e") || strings.Contains(ci, "mygo-automation") {
		t.Error("ci.yml must not run GUI-dependent -tags e2e / mygo-automation checks as an unconditional CI gate")
	}
	for _, req := range []string{"gofmt", "go vet ./...", "go tool mygo vet .", "go test ./...", "go test -race", "internal/repoaudit"} {
		if !strings.Contains(ci, req) {
			t.Errorf("ci.yml is missing required check %q", req)
		}
	}
}

// Platform-specific non-test Go files must maintain unix/windows file parity so cross-platform builds do not drift.
func TestCrossPlatformFileParity(t *testing.T) {
	root := repoRoot(t)
	unixFiles := map[string]bool{}
	winFiles := map[string]bool{}
	for _, pf := range walkGoFiles(t, root, false) {
		switch {
		case strings.HasSuffix(pf.rel, "_unix.go"):
			unixFiles[strings.TrimSuffix(pf.rel, "_unix.go")] = true
		case strings.HasSuffix(pf.rel, "_windows.go"):
			winFiles[strings.TrimSuffix(pf.rel, "_windows.go")] = true
		}
	}
	for base := range unixFiles {
		if !winFiles[base] {
			t.Errorf("missing Windows counterpart %s_windows.go for %s_unix.go", base, base)
		}
	}
	for base := range winFiles {
		if !unixFiles[base] {
			t.Errorf("missing Unix counterpart %s_unix.go for %s_windows.go", base, base)
		}
	}
}

// IPC method constants in ipc/types.go must stay strictly inside the safe non-destructive allowlist.
func TestIPCMethodsAreNonDestructiveAllowlist(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join(root, "ipc/types.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]string{
		"MethodWorkspaceSummary":  "workspace.summary",
		"MethodProjectsList":      "projects.list",
		"MethodProjectsCreate":    "projects.create",
		"MethodProjectsUpdate":    "projects.update",
		"MethodProjectsArchive":   "projects.archive",
		"MethodProjectsTrash":     "projects.trash",
		"MethodTasksList":         "tasks.list",
		"MethodTasksSearch":       "tasks.search",
		"MethodTasksGet":          "tasks.get",
		"MethodTasksCreate":       "tasks.create",
		"MethodTasksUpdate":       "tasks.update",
		"MethodTasksMove":         "tasks.move",
		"MethodTasksAttach":       "tasks.attach",
		"MethodTasksTrash":        "tasks.trash",
		"MethodJobsList":          "jobs.list",
		"MethodJobsGet":           "jobs.get",
		"MethodJobsCreate":        "jobs.create",
		"MethodJobsUpdate":        "jobs.update",
		"MethodJobsChangeStage":   "jobs.change_stage",
		"MethodJobsAddNote":       "jobs.add_note",
		"MethodJobsBackfillStage": "jobs.backfill_stage",
		"MethodJobsClose":         "jobs.close",
		"MethodJobsReopen":        "jobs.reopen",
		"MethodJobsTrash":         "jobs.trash",
		"MethodTrashList":         "trash.list",
		"MethodTrashRestore":      "trash.restore",
	}

	found := map[string]string{}
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if !strings.HasPrefix(name.Name, "Method") {
					continue
				}
				if i >= len(vs.Values) {
					t.Errorf("IPC method constant %s has no explicit string literal value", name.Name)
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					t.Errorf("IPC method constant %s must be a plain string literal", name.Name)
					continue
				}
				val, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}
				found[name.Name] = val
				want, ok := allowed[name.Name]
				if !ok {
					t.Errorf("unallowlisted IPC method constant %s = %q (verify non-destructive boundary)", name.Name, val)
				} else if val != want {
					t.Errorf("IPC method %s = %q, want %q", name.Name, val, want)
				}
			}
		}
	}
	if len(found) != len(allowed) {
		t.Errorf("found %d IPC Method* constants, allowlist has %d", len(found), len(allowed))
	}
}

// The commit-msg git hook must exist, be executable on Unix, and enforce Conventional Commits 1.0.0 subjects.
func TestConventionalCommitHook(t *testing.T) {
	root := repoRoot(t)
	hookPath := filepath.Join(root, ".githooks/commit-msg")
	info, err := os.Stat(hookPath)
	if err != nil {
		t.Fatalf("missing commit-msg hook: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0 {
		t.Fatalf(".githooks/commit-msg is not executable: mode %o", info.Mode().Perm())
	}
	data, err := os.ReadFile(hookPath)
	if err != nil {
		t.Fatal(err)
	}
	reLine := regexp.MustCompile(`(?m)^PATTERN='([^']+)'$`)
	m := reLine.FindStringSubmatch(strings.ReplaceAll(string(data), "\r\n", "\n"))
	if len(m) != 2 {
		t.Fatal("could not extract PATTERN from .githooks/commit-msg")
	}
	pattern, err := regexp.Compile(m[1])
	if err != nil {
		t.Fatalf("invalid regex in commit-msg hook: %v", err)
	}
	for _, good := range []string{
		"feat(ipc): support batch queries",
		"fix: prevent nil dereference on close",
		"refactor(backend/store)!: require ExclusiveScope for database replacement",
		"chore(release): prepare v0.2.4",
		"docs(README): trim obsolete workflow links",
	} {
		if !pattern.MatchString(good) {
			t.Errorf("valid Conventional Commit rejected: %q", good)
		}
	}
	for _, bad := range []string{
		"Update README",
		"feat(): empty scope",
		"feat:no space after colon",
		"wip(frontend): stuff",
	} {
		if pattern.MatchString(bad) {
			t.Errorf("invalid commit subject accepted: %q", bad)
		}
	}
}

// Local relative links in markdown files must point to existing repository files so pruned docs never leave dead references.
func TestMarkdownLocalLinksValid(t *testing.T) {
	root := repoRoot(t)
	linkRe := regexp.MustCompile(`\[[^\]]+\]\(([^)]+)\)`)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".git" || name == ".artideck" || name == "build" || name == "dist" || name == ".mygo" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".md") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relDoc, _ := filepath.Rel(root, path)
		for _, match := range linkRe.FindAllStringSubmatch(string(data), -1) {
			target := strings.TrimSpace(match[1])
			if target == "" || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
				strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") {
				continue
			}
			if idx := strings.IndexByte(target, '#'); idx >= 0 {
				target = target[:idx]
			}
			if target == "" {
				continue
			}
			resolved := filepath.Join(filepath.Dir(path), target)
			if _, err := os.Stat(resolved); err != nil {
				t.Errorf("%s: broken relative markdown link %q", filepath.ToSlash(relDoc), match[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Frontend code and tests must access Workbench.restoring only through IsRestoring/setRestoring so mutex discipline cannot be bypassed.
func TestWorkbenchRestoringGuardedByMutex(t *testing.T) {
	root := repoRoot(t)
	allFiles := append(walkGoFiles(t, root, false), walkGoFiles(t, root, true)...)
	for _, pf := range allFiles {
		if pf.pkg != "frontend" {
			continue
		}
		for _, decl := range pf.file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			if fd.Name.Name == "IsRestoring" || fd.Name.Name == "setRestoring" {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if ok && sel.Sel.Name == "restoring" {
					pos := pf.fset.Position(sel.Pos())
					t.Errorf("%s:%d: direct access to .restoring outside IsRestoring/setRestoring bypasses w.mu", pf.rel, pos.Line)
				}
				return true
			})
		}
	}
}
