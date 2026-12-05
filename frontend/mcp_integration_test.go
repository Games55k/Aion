package frontend

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Antigravity import merges mcpServers.aion while preserving unrelated keys, detects outdated targets, and respects unmigrated legacy config paths.
func TestAntigravityIntegrationMergeAndLegacyFallback(t *testing.T) {
	home := t.TempDir()
	env := integrationEnv{homeDir: home, getenv: func(string) string { return "" }, goos: runtime.GOOS}
	info := MCPCapability{
		ExecutablePath: filepath.Join(home, "Apps", "Aion"),
		DataDirArg:     filepath.Join(home, "data dir"),
	}

	// Initially absent -> unconfigured at ~/.gemini/config/mcp_config.json.
	st := probeLocalIntegration(env, IntegrationAntigravity, info)
	wantPrimary := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	if st.Status != IntegrationStatusUnconfigured || st.ConfigPath != wantPrimary {
		t.Fatalf("initial probe = %+v, want unconfigured at %s", st, wantPrimary)
	}

	// Apply on fresh home creates config file and passes re-probe.
	applied, err := applyLocalIntegration(env, IntegrationAntigravity, info)
	if err != nil || applied.Status != IntegrationStatusConfigured {
		t.Fatalf("fresh apply = %+v, err=%v", applied, err)
	}
	if re := probeLocalIntegration(env, IntegrationAntigravity, info); re.Status != IntegrationStatusConfigured {
		t.Fatalf("re-probe after fresh apply = %+v", re)
	}

	// Existing config with unrelated keys, other servers, disabled/url stale fields, and custom env on aion.
	existing := `{
  "extraTopLevel": true,
  "mcpServers": {
    "voicestudio": {
      "url": "http://127.0.0.1:3900/mcp/"
    },
    "aion": {
      "command": "/old/Aion",
      "args": ["mcp"],
      "url": "http://stale.local/mcp",
      "disabled": true,
      "env": {
        "CUSTOM_FLAG": "1"
      }
    }
  }
}
`
	if err := os.WriteFile(wantPrimary, []byte(existing), 0644); err != nil {
		t.Fatal(err)
	}
	if st := probeLocalIntegration(env, IntegrationAntigravity, info); st.Status != IntegrationStatusOutdated {
		t.Fatalf("expected outdated for disabled/old entry, got %+v", st)
	}
	if _, err := applyLocalIntegration(env, IntegrationAntigravity, info); err != nil {
		t.Fatalf("merge apply: %v", err)
	}
	raw, err := os.ReadFile(wantPrimary)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid merged JSON: %v\n%s", err, raw)
	}
	if parsed["extraTopLevel"] != true {
		t.Fatalf("lost unrelated top-level key: %s", raw)
	}
	servers := parsed["mcpServers"].(map[string]any)
	if _, ok := servers["voicestudio"]; !ok {
		t.Fatalf("lost sibling server voicestudio: %s", raw)
	}
	aion := servers["aion"].(map[string]any)
	if _, hasURL := aion["url"]; hasURL {
		t.Fatalf("stale url not removed: %s", raw)
	}
	if _, hasDisabled := aion["disabled"]; hasDisabled {
		t.Fatalf("stale disabled not removed: %s", raw)
	}
	if _, hasType := aion["type"]; hasType {
		t.Fatalf("unexpected type field on Antigravity config: %s", raw)
	}
	envMap, ok := aion["env"].(map[string]any)
	if !ok || envMap["CUSTOM_FLAG"] != "1" {
		t.Fatalf("lost preserved aion.env: %s", raw)
	}

	// Legacy fallback when primary and .migrated do not exist.
	legacyHome := t.TempDir()
	legacyEnv := integrationEnv{homeDir: legacyHome, getenv: func(string) string { return "" }, goos: runtime.GOOS}
	legacyPath := filepath.Join(legacyHome, ".gemini", "antigravity", "mcp_config.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath, []byte(`{"mcpServers":{"other":{"command":"x"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if st := probeLocalIntegration(legacyEnv, IntegrationAntigravity, info); st.ConfigPath != legacyPath || st.Status != IntegrationStatusUnconfigured {
		t.Fatalf("expected legacy path probe, got %+v", st)
	}
	if st, err := applyLocalIntegration(legacyEnv, IntegrationAntigravity, info); err != nil || st.ConfigPath != legacyPath {
		t.Fatalf("expected legacy apply, got %+v err=%v", st, err)
	}
	// Once .migrated exists, prefer the primary ~/.gemini/config/mcp_config.json path.
	migratedMarker := filepath.Join(legacyHome, ".gemini", "config", ".migrated")
	if err := os.MkdirAll(filepath.Dir(migratedMarker), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(migratedMarker, nil, 0600); err != nil {
		t.Fatal(err)
	}
	wantMigratedPrimary := filepath.Join(legacyHome, ".gemini", "config", "mcp_config.json")
	if got := antigravityConfigPath(legacyEnv); got != wantMigratedPrimary {
		t.Fatalf("expected primary after .migrated, got %q want %q", got, wantMigratedPrimary)
	}
}

// Claude Code import merges top-level mcpServers.aion with stdio type, preserves unrelated keys and file permissions, and honors CLAUDE_CONFIG_DIR.
func TestClaudeCodeIntegrationPreservesUnrelatedConfigAndMode(t *testing.T) {
	home := t.TempDir()
	customDir := filepath.Join(home, "custom-claude")
	env := integrationEnv{
		homeDir: home,
		getenv: func(k string) string {
			if k == "CLAUDE_CONFIG_DIR" {
				return customDir
			}
			return ""
		},
		goos: runtime.GOOS,
	}
	cfgPath := filepath.Join(customDir, ".claude.json")
	if err := os.MkdirAll(customDir, 0755); err != nil {
		t.Fatal(err)
	}
	orig := `{
  "numStartups": 42,
  "projects": {"/work/demo": {"allowedTools": ["Read"]}},
  "mcpServers": {
    "cua-driver": {"command": "/usr/local/bin/cua-driver", "args": ["mcp"]}
  }
}
`
	if err := os.WriteFile(cfgPath, []byte(orig), 0600); err != nil {
		t.Fatal(err)
	}
	info := MCPCapability{
		ExecutablePath: filepath.Join(home, "bin", "Aion"),
		DataDirArg:     filepath.Join(home, "Library", "Application Support", "Aion"),
	}

	if st := probeLocalIntegration(env, IntegrationClaudeCode, info); st.Status != IntegrationStatusUnconfigured {
		t.Fatalf("expected unconfigured, got %+v", st)
	}
	if st, err := applyLocalIntegration(env, IntegrationClaudeCode, info); err != nil || st.Status != IntegrationStatusConfigured {
		t.Fatalf("apply Claude Code: %+v err=%v", st, err)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0600 {
			t.Fatalf("expected preserved 0600 permissions, got %o", fi.Mode().Perm())
		}
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	if root["numStartups"] != float64(42) {
		t.Fatalf("lost numStartups: %s", raw)
	}
	if _, ok := root["projects"]; !ok {
		t.Fatalf("lost projects map: %s", raw)
	}
	servers := root["mcpServers"].(map[string]any)
	if _, ok := servers["cua-driver"]; !ok {
		t.Fatalf("lost sibling server: %s", raw)
	}
	aion := servers["aion"].(map[string]any)
	if aion["type"] != "stdio" || aion["command"] != info.ExecutablePath {
		t.Fatalf("unexpected aion entry: %+v", aion)
	}
	if st := probeLocalIntegration(env, IntegrationClaudeCode, info); st.Status != IntegrationStatusConfigured {
		t.Fatalf("re-probe expected configured, got %+v", st)
	}
}

// Codex TOML import appends and updates [mcp_servers.aion] in place while preserving comments, sibling sections, multiline arrays, CRLF, Windows escapes, and refusing conflicting inline definitions.
func TestCodexIntegrationTOMLMergePreservesCommentsAndFormatting(t *testing.T) {
	home := t.TempDir()
	codexHome := filepath.Join(home, "custom-codex")
	env := integrationEnv{
		homeDir: home,
		getenv: func(k string) string {
			if k == "CODEX_HOME" {
				return codexHome
			}
			return ""
		},
		goos: runtime.GOOS,
	}
	cfgPath := filepath.Join(codexHome, "config.toml")
	if err := os.MkdirAll(codexHome, 0755); err != nil {
		t.Fatal(err)
	}

	// Realistic config.toml containing empty [mcp_servers], sibling servers, literal backslash paths, multiline strings, and comments.
	initial := strings.Join([]string{
		`# user top comment`,
		`model = "gpt-5"`,
		`prompt = """`,
		`[mcp_servers.aion]`,
		`not a real header`,
		`"""`,
		``,
		`[projects."/Users/test/Repo"]`,
		`trust_level = "trusted"`,
		``,
		`[mcp_servers]`,
		``,
		`[mcp_servers.node_repl]`,
		`command = "/Applications/ChatGPT.app/node_repl"`,
		`args = ["serve"]`,
		``,
		`[mcp_servers.node_repl.env]`,
		`TRUSTED = '{"a":1}'`,
		``,
		`[marketplaces.curated]`,
		`source = '\\?\/Users/test/.codex/plugins'`,
		``,
	}, "\r\n")
	if err := os.WriteFile(cfgPath, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}

	info1 := MCPCapability{
		ExecutablePath: filepath.Join(home, "Aion App", "Aion"),
		DataDirArg:     filepath.Join(home, "Data 'Aion'"),
	}
	if st := probeLocalIntegration(env, IntegrationCodex, info1); st.Status != IntegrationStatusUnconfigured {
		t.Fatalf("expected unconfigured despite header inside multiline string, got %+v", st)
	}
	if st, err := applyLocalIntegration(env, IntegrationCodex, info1); err != nil || st.Status != IntegrationStatusConfigured {
		t.Fatalf("append apply failed: %+v err=%v", st, err)
	}
	afterAppend, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(afterAppend, []byte("# user top comment\r\n")) {
		t.Fatalf("expected CRLF and top comment preserved:\n%q", string(afterAppend))
	}
	if !bytes.Contains(afterAppend, []byte(`source = '\\?\/Users/test/.codex/plugins'`)) {
		t.Fatalf("expected literal string preserved:\n%s", afterAppend)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(cfgPath)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0600 {
			t.Fatalf("expected 0600 perm preserved, got %o", fi.Mode().Perm())
		}
	}

	// Replace with an outdated section containing multiline args, comments, custom key, stale url/enabled=false, and nested env table.
	outdatedTOML := `# keep header
[mcp_servers.aion]
# custom aion note
command = '/old/Aion'
args = [
  "mcp", # inline comment
  "-data-dir",
  "/old/dir",
]
url = "http://stale.example/mcp"
enabled = false
startup_timeout_sec = 45

[mcp_servers.aion.env]
AION_DEBUG = "1"

[other]
flag = true
`
	if err := os.WriteFile(cfgPath, []byte(outdatedTOML), 0600); err != nil {
		t.Fatal(err)
	}
	if st := probeLocalIntegration(env, IntegrationCodex, info1); st.Status != IntegrationStatusOutdated {
		t.Fatalf("expected outdated for stale url/disabled/path, got %+v", st)
	}

	info2 := MCPCapability{
		ExecutablePath: filepath.Join(home, `O'Brien "Quotes" %TEMP% !`, "Aion"),
		DataDirArg:     filepath.Join(home, "数据目录", "Aion"),
	}
	if st, err := applyLocalIntegration(env, IntegrationCodex, info2); err != nil || st.Status != IntegrationStatusConfigured {
		t.Fatalf("in-place update failed: %+v err=%v", st, err)
	}
	updatedBytes, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	updatedText := string(updatedBytes)
	for _, mustKeep := range []string{"# keep header", "# custom aion note", "startup_timeout_sec = 45", "[mcp_servers.aion.env]", `AION_DEBUG = "1"`, "[other]", "flag = true"} {
		if !strings.Contains(updatedText, mustKeep) {
			t.Fatalf("expected %q preserved in:\n%s", mustKeep, updatedText)
		}
	}
	for _, mustRemove := range []string{"url =", "enabled = false", "/old/Aion", "/old/dir"} {
		if strings.Contains(updatedText, mustRemove) {
			t.Fatalf("expected %q removed in:\n%s", mustRemove, updatedText)
		}
	}
	if st := probeLocalIntegration(env, IntegrationCodex, info2); st.Status != IntegrationStatusConfigured {
		t.Fatalf("re-probe after update = %+v", st)
	}

	// Windows-style backslash path escaping round-trip.
	winCmd := `C:\Users\O'Brien\应用 %TEMP% !\Aion.exe`
	winArgs := []string{"mcp", "-data-dir", `C:\Users\O'Brien\AppData\Roaming\Aion`}
	winOut, err := upsertCodexTOML(nil, winCmd, winArgs)
	if err != nil {
		t.Fatalf("windows TOML upsert: %v", err)
	}
	if st, detail := probeCodexTOML(winOut, winCmd, winArgs); st != IntegrationStatusConfigured {
		t.Fatalf("windows TOML round-trip failed: %v (%s)\n%s", st, detail, winOut)
	}

	// Refuse conflicting inline/dotted/array-table/sub-table definitions, duplicate keys, and malformed TOML without corrupting the file.
	conflictCases := []struct {
		name string
		body string
	}{
		{"inline_mcp_servers", "mcp_servers = { other = { command = \"x\" } }\n"},
		{"dotted_root_aion", "mcp_servers.aion.command = \"/old/Aion\"\n"},
		{"inline_under_mcp_servers", "[mcp_servers]\naion = { command = \"/old/Aion\", args = [\"mcp\"] }\n"},
		{"array_table_mcp_servers", "[[mcp_servers]]\nname = \"other\"\n"},
		{"array_table_aion", "[[mcp_servers.aion]]\ncommand = \"/a\"\n"},
		{"subtable_aion_command", "[mcp_servers.aion.command]\npath = \"/a\"\n"},
		{"subtable_aion_args", "[mcp_servers.aion.args]\nfirst = \"mcp\"\n"},
		{"dotted_aion_command", "[mcp_servers.aion]\ncommand.sub = \"/a\"\n"},
		{"duplicate_aion_command", "[mcp_servers.aion]\ncommand = \"/a\"\ncommand = \"/b\"\nargs = [\"mcp\"]\n"},
		{"duplicate_aion_enabled", "[mcp_servers.aion]\ncommand = \"/a\"\nargs = [\"mcp\"]\nenabled = true\nenabled = true\n"},
		{"duplicate_section", "[mcp_servers.aion]\ncommand = \"/a\"\n[mcp_servers.aion]\ncommand = \"/b\"\n"},
		{"malformed_header", "[mcp_servers.aion\ncommand = \"/a\"\n"},
		{"unclosed_single_line_string", "model = \"gpt-5\n"},
		{"empty_rhs", "model = \n"},
		{"unmatched_closing_bracket", "items = ][\n"},
	}
	for _, tc := range conflictCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(cfgPath, []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			if st := probeLocalIntegration(env, IntegrationCodex, info2); st.Status != IntegrationStatusError {
				t.Fatalf("expected error status for %s, got %+v", tc.name, st)
			}
			if _, err := applyLocalIntegration(env, IntegrationCodex, info2); err == nil {
				t.Fatalf("expected apply refusal for %s", tc.name)
			}
			got, _ := os.ReadFile(cfgPath)
			if string(got) != tc.body {
				t.Fatalf("refused apply mutated config.toml:\ngot:  %q\nwant: %q", got, tc.body)
			}
		})
	}
}

// Config importers refuse symlinks, directories, malformed JSON, and oversized files without modifying them.
func TestIntegrationSafetyRejectsSymlinksOversizedAndMalformedJSON(t *testing.T) {
	home := t.TempDir()
	env := integrationEnv{homeDir: home, getenv: func(string) string { return "" }, goos: runtime.GOOS}
	info := MCPCapability{
		ExecutablePath: filepath.Join(home, "Aion"),
		DataDirArg:     filepath.Join(home, "data"),
	}

	// Malformed JSON must never be overwritten.
	agPath := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	if err := os.MkdirAll(filepath.Dir(agPath), 0755); err != nil {
		t.Fatal(err)
	}
	broken := "{not valid json"
	if err := os.WriteFile(agPath, []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}
	if st := probeLocalIntegration(env, IntegrationAntigravity, info); st.Status != IntegrationStatusError {
		t.Fatalf("expected error on malformed JSON, got %+v", st)
	}
	if _, err := applyLocalIntegration(env, IntegrationAntigravity, info); err == nil {
		t.Fatal("expected apply error on malformed JSON")
	}
	if got, _ := os.ReadFile(agPath); string(got) != broken {
		t.Fatalf("malformed JSON was overwritten: %q", got)
	}

	// Directory at target path must be refused.
	claudePath := filepath.Join(home, ".claude.json")
	if err := os.MkdirAll(claudePath, 0755); err != nil {
		t.Fatal(err)
	}
	if st := probeLocalIntegration(env, IntegrationClaudeCode, info); st.Status != IntegrationStatusError {
		t.Fatalf("expected error on directory target, got %+v", st)
	}
	if _, err := applyLocalIntegration(env, IntegrationClaudeCode, info); err == nil {
		t.Fatal("expected apply error on directory target")
	}

	// Oversized file (> 4 MiB) must be refused.
	codexPath := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(codexPath), 0755); err != nil {
		t.Fatal(err)
	}
	huge := bytes.Repeat([]byte("#"), maxIntegrationConfigBytes+16)
	if err := os.WriteFile(codexPath, huge, 0600); err != nil {
		t.Fatal(err)
	}
	if st := probeLocalIntegration(env, IntegrationCodex, info); st.Status != IntegrationStatusError {
		t.Fatalf("expected error on oversized file, got %+v", st)
	}
	if _, err := applyLocalIntegration(env, IntegrationCodex, info); err == nil {
		t.Fatal("expected apply error on oversized file")
	}

	// Symlink target must be refused (skip only if OS denies symlink creation without privileges).
	outside := filepath.Join(t.TempDir(), "real.json")
	if err := os.WriteFile(outside, []byte(`{"keep":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(agPath)
	if err := os.Symlink(outside, agPath); err == nil {
		if st := probeLocalIntegration(env, IntegrationAntigravity, info); st.Status != IntegrationStatusError {
			t.Fatalf("expected error on symlinked config, got %+v", st)
		}
		if _, err := applyLocalIntegration(env, IntegrationAntigravity, info); err == nil {
			t.Fatal("expected apply error on symlinked config")
		}
		if got, _ := os.ReadFile(outside); string(got) != `{"keep":true}` {
			t.Fatalf("symlink target was modified: %q", got)
		}
	}
}

// Windows user PATH merging normalizes quotes and trailing slashes, deduplicates case-insensitively, and preserves drive roots.
func TestWindowsUserPathNormalizationAndDedup(t *testing.T) {
	dir := `C:\Users\Alice\AppData\Local\Programs\Aion`
	updated, changed := mergeWindowsUserPath("", dir)
	if !changed || updated != dir {
		t.Fatalf("empty merge = (%q, %v)", updated, changed)
	}
	existing := `C:\Windows\System32;"c:\users\alice\appdata\local\programs\aion\";C:\Tools`
	if !windowsPathContainsDir(existing, dir) {
		t.Fatal("expected case-insensitive quoted trailing-slash match")
	}
	if got, changed := mergeWindowsUserPath(existing, dir); changed || got != existing {
		t.Fatalf("expected no-op dedup, got (%q, %v)", got, changed)
	}
	other := `C:\Users\Alice\Bin`
	got, changed := mergeWindowsUserPath(`C:\Windows\System32;`, other)
	if !changed || got != other+`;C:\Windows\System32` {
		t.Fatalf("unexpected merged PATH: (%q, %v)", got, changed)
	}
	if normalizeWindowsPathEntry(`C:\`) != `C:\` {
		t.Fatalf("drive root mangled: %q", normalizeWindowsPathEntry(`C:\`))
	}
}

// Probes and applies reject empty executable paths and relative CODEX_HOME/CLAUDE_CONFIG_DIR env vars without writing fabricated paths.
func TestIntegrationRejectsEmptyExecutableAndRelativeEnvDirs(t *testing.T) {
	home := t.TempDir()
	env := integrationEnv{homeDir: home, getenv: func(string) string { return "" }, goos: runtime.GOOS}
	emptyInfo := MCPCapability{ExecutablePath: "", DataDirArg: filepath.Join(home, "data")}

	for _, target := range allIntegrationTargets {
		if st := probeLocalIntegration(env, target, emptyInfo); st.Status != IntegrationStatusError {
			t.Fatalf("target %s: expected error probe on empty executable, got %+v", target, st)
		}
		if _, err := applyLocalIntegration(env, target, emptyInfo); err == nil {
			t.Fatalf("target %s: expected error apply on empty executable", target)
		}
	}
	if _, err := os.Lstat(filepath.Join(home, ".gemini", "config", "mcp_config.json")); !os.IsNotExist(err) {
		t.Fatalf("empty executable created Antigravity config: %v", err)
	}

	validInfo := MCPCapability{ExecutablePath: filepath.Join(home, "Aion"), DataDirArg: filepath.Join(home, "data")}
	relEnv := integrationEnv{
		homeDir: home,
		getenv: func(k string) string {
			switch k {
			case "CODEX_HOME":
				return ".codex-rel"
			case "CLAUDE_CONFIG_DIR":
				return "../claude-rel"
			default:
				return ""
			}
		},
		goos: runtime.GOOS,
	}
	for _, target := range []IntegrationTarget{IntegrationCodex, IntegrationClaudeCode} {
		if st := probeLocalIntegration(relEnv, target, validInfo); st.Status != IntegrationStatusError {
			t.Fatalf("target %s: expected error probe on relative env dir, got %+v", target, st)
		}
		if _, err := applyLocalIntegration(relEnv, target, validInfo); err == nil {
			t.Fatalf("target %s: expected error apply on relative env dir", target)
		}
	}
}
