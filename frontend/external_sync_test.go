package frontend

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

func drainTestWorkbench(w *Workbench, queue chan func()) {
	for {
		w.WaitForTasks()
		select {
		case fn := <-queue:
			fn()
		default:
			return
		}
	}
}

// External task mutations refresh the active Kanban board and clean task detail live, while never overwriting an unsaved user task draft.
func TestExternalChangeRefreshesTasksAndProtectsDirtyDraft(t *testing.T) {
	ctx := context.Background()
	queue := make(chan func(), 64)
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{
		Dispatch: func(fn func()) { queue <- fn },
	})

	proj, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "MCP Board"})
	if err != nil {
		t.Fatal(err)
	}
	task, err := app.Projects.CreateTask(ctx, proj.ID, projects.TaskInput{
		Title:    "Original Task",
		Status:   model.Planned,
		Priority: model.Medium,
	})
	if err != nil {
		t.Fatal(err)
	}

	wb.HandleExternalChange(ExternalChange{Scope: "projects", ProjectID: proj.ID})
	drainTestWorkbench(wb, queue)
	wb.SelectProject(proj.ID)
	drainTestWorkbench(wb, queue)
	wb.SelectTask(task.ID)
	drainTestWorkbench(wb, queue)
	tt.Frame()

	// Clean open detail updates live when an external client modifies the task.
	if _, err := app.Projects.UpdateTask(ctx, task.ID, projects.TaskInput{
		Title:       "Updated By AI",
		Description: "Added notes",
		Status:      model.InProgress,
		Priority:    model.High,
	}); err != nil {
		t.Fatal(err)
	}
	wb.HandleExternalChange(ExternalChange{Scope: "tasks", ProjectID: proj.ID, TaskID: task.ID})
	drainTestWorkbench(wb, queue)
	if wb.editTitle != "Updated By AI" || wb.editDescription != "Added notes" {
		t.Fatalf("clean task detail did not sync external update: title=%q desc=%q", wb.editTitle, wb.editDescription)
	}

	// Simulate user typing an invalid/unsaved draft (whitespace title stays unsaved and dirty).
	if err := tt.Click("任务详情标题"); err != nil {
		t.Fatalf("focus task title: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("   ")
	tt.Frame()
	if !wb.hasActiveTaskDraft() {
		t.Fatal("expected active dirty task draft")
	}

	// External update arrives while draft is dirty: board reloads, but user draft must remain intact.
	if _, err := app.Projects.CreateTask(ctx, proj.ID, projects.TaskInput{
		Title:    "Second AI Task",
		Status:   model.Planned,
		Priority: model.Low,
	}); err != nil {
		t.Fatal(err)
	}
	wb.HandleExternalChange(ExternalChange{Scope: "tasks", ProjectID: proj.ID})
	drainTestWorkbench(wb, queue)

	if len(wb.boardTasks) != 2 {
		t.Fatalf("expected board to refresh with 2 tasks, got %d", len(wb.boardTasks))
	}
	if wb.editTitle != "   " || !wb.dirty {
		t.Fatalf("external change overwrote dirty task draft: title=%q dirty=%v", wb.editTitle, wb.dirty)
	}

	// Even if the selected task is externally trashed while dirty, do not silently discard the user's draft.
	if err := app.Projects.DeleteTask(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	wb.HandleExternalChange(ExternalChange{Scope: "trash", ProjectID: proj.ID, TaskID: task.ID})
	drainTestWorkbench(wb, queue)
	if wb.selectedTaskID != task.ID || wb.editTitle != "   " {
		t.Fatalf("external trash discarded dirty task draft: selected=%q title=%q", wb.selectedTaskID, wb.editTitle)
	}
}

// External job application updates refresh the jobs list, stats, and open timeline live without overwriting an unsaved job draft.
func TestExternalChangeRefreshesJobsAndProtectsDirtyDraft(t *testing.T) {
	ctx := context.Background()
	queue := make(chan func(), 64)
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{
		Dispatch: func(fn func()) { queue <- fn },
	})

	created, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "Linear",
		PositionName: "Product Engineer",
		AppliedDate:  "2026-11-25",
		Notes:        "Initial note",
	})
	if err != nil {
		t.Fatal(err)
	}

	wb.HandleExternalChange(ExternalChange{Scope: "job_applications", JobID: created.ID})
	drainTestWorkbench(wb, queue)
	if wb.jobStats.Total != 1 || len(wb.jobApps) != 1 {
		t.Fatalf("expected job list refreshed with 1 item, got total=%d len=%d", wb.jobStats.Total, len(wb.jobApps))
	}

	wb.NavigateTo(NavJobAll)
	drainTestWorkbench(wb, queue)
	wb.SelectJobApplication(created.ID)
	drainTestWorkbench(wb, queue)
	tt.Frame()

	// Clean open job detail refreshes stage and timeline live on external change.
	if _, err := app.JobApplications.ChangeStage(ctx, jobapplications.ChangeStageInput{
		ID:      created.ID,
		ToStage: model.JobStageInterview1,
		Note:    "AI recorded interview invite",
	}); err != nil {
		t.Fatal(err)
	}
	wb.HandleExternalChange(ExternalChange{Scope: "job_applications", JobID: created.ID})
	drainTestWorkbench(wb, queue)
	if wb.detailJob == nil || wb.detailJob.Stage != model.JobStageInterview1 {
		t.Fatalf("clean job detail did not update stage: %+v", wb.detailJob)
	}
	if len(wb.detailJobEvents) < 2 {
		t.Fatalf("expected updated timeline events, got %d", len(wb.detailJobEvents))
	}

	// Make job draft invalid/dirty (empty company name) so auto-save retains local draft.
	if err := tt.Click("详情公司名称"); err != nil {
		t.Fatalf("focus job company input: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("   ")
	tt.Frame()
	if !wb.hasActiveJobDraft() {
		t.Fatal("expected active dirty job draft")
	}

	// External timeline note added while user draft is dirty: timeline updates, draft input stays untouched.
	if _, err := app.JobApplications.AddNoteEvent(ctx, jobapplications.AddNoteInput{
		ApplicationID: created.ID,
		Note:          "Follow-up note from AI",
	}); err != nil {
		t.Fatal(err)
	}
	wb.HandleExternalChange(ExternalChange{Scope: "job_applications", JobID: created.ID})
	drainTestWorkbench(wb, queue)

	if wb.editJobCompany != "   " || !wb.jobDirty {
		t.Fatalf("external change overwrote dirty job draft: company=%q dirty=%v", wb.editJobCompany, wb.jobDirty)
	}
	if len(wb.detailJobEvents) < 3 {
		t.Fatalf("expected live timeline append while preserving draft, got %d events", len(wb.detailJobEvents))
	}
}

// Settings MCP card copies valid Antigravity JSON, Codex, Claude Code, CLI, and launch commands with immediate visual feedback.
func TestSettingsMCPCardCopiesAntigravityAndCodexConfig(t *testing.T) {
	info := MCPCapability{
		Ready:          true,
		SocketPath:     "/tmp/aion-custom/aion.sock",
		ExecutablePath: "/Applications/My Apps/Aion.app/Contents/MacOS/Aion",
		DataDirArg:     "/tmp/aion data",
	}
	_, wb, tt := openTestWorkbench(t, t.TempDir(), Host{
		MCPInfo: info,
	})
	wb.NavigateTo(NavSettings)
	tt.Frame()

	// Data directory copy button also shows immediate copied confirmation.
	if err := tt.Click("复制路径"); err != nil {
		t.Fatalf("click 复制路径: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != wb.app.DataDir() {
		t.Fatalf("unexpected data dir clipboard: got %q want %q", got, wb.app.DataDir())
	}
	if !tt.HasText("已复制") {
		t.Fatal("expected copied visual feedback after clicking 复制路径")
	}

	tt.Scroll(500, 300, 0, 750)
	tt.Frame()

	if err := tt.Click("复制命令"); err != nil {
		t.Fatalf("click 复制命令: %v", err)
	}
	tt.Frame()
	if got, want := tt.Clipboard(), FormatMCPLaunchCommand(info); got != want {
		t.Fatalf("unexpected launch command:\ngot:  %s\nwant: %s", got, want)
	}
	if !tt.HasText("已复制 MCP 启动命令") {
		t.Fatal("expected inline feedback after copying MCP launch command")
	}

	if err := tt.Click("复制 Antigravity 配置"); err != nil {
		t.Fatalf("click 复制 Antigravity 配置: %v", err)
	}
	tt.Frame()
	var parsed struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(tt.Clipboard()), &parsed); err != nil {
		t.Fatalf("copied Antigravity JSON is invalid: %v\n%s", err, tt.Clipboard())
	}
	aionCfg, ok := parsed.MCPServers["aion"]
	if !ok {
		t.Fatalf("missing mcpServers.aion entry: %+v", parsed)
	}
	if aionCfg.Command != info.ExecutablePath {
		t.Fatalf("unexpected command: got %q want %q", aionCfg.Command, info.ExecutablePath)
	}
	wantArgs := []string{"mcp", "-data-dir", "/tmp/aion data"}
	if strings.Join(aionCfg.Args, "|") != strings.Join(wantArgs, "|") {
		t.Fatalf("unexpected args: got %v want %v", aionCfg.Args, wantArgs)
	}
	if !tt.HasText("已复制 Antigravity 配置") {
		t.Fatal("expected inline feedback after copying Antigravity config")
	}

	if err := tt.Click("复制 Codex 命令"); err != nil {
		t.Fatalf("click 复制 Codex 命令: %v", err)
	}
	tt.Frame()
	wantCmd := "codex mcp add aion -- '/Applications/My Apps/Aion.app/Contents/MacOS/Aion' mcp -data-dir '/tmp/aion data'"
	if runtime.GOOS == "windows" {
		wantCmd = formatCodexMCPCommand(info, "windows")
	}
	if got := tt.Clipboard(); got != wantCmd {
		t.Fatalf("unexpected Codex command:\ngot:  %s\nwant: %s", got, wantCmd)
	}
	if !tt.HasText("已复制 Codex 注册命令") {
		t.Fatal("expected inline feedback after copying Codex command")
	}

	if err := tt.Click("复制 Claude Code 命令"); err != nil {
		t.Fatalf("click 复制 Claude Code 命令: %v", err)
	}
	tt.Frame()
	wantClaude := "claude mcp add --scope user aion -- '/Applications/My Apps/Aion.app/Contents/MacOS/Aion' mcp -data-dir '/tmp/aion data'"
	if runtime.GOOS == "windows" {
		wantClaude = formatClaudeCodeMCPCommand(info, "windows")
	}
	if got := tt.Clipboard(); got != wantClaude {
		t.Fatalf("unexpected Claude Code command:\ngot:  %s\nwant: %s", got, wantClaude)
	}
	if !tt.HasText("已复制 Claude Code 注册命令") {
		t.Fatal("expected inline feedback after copying Claude Code command")
	}

	if err := tt.Click(cliInstallButtonLabel()); err != nil {
		t.Fatalf("click CLI install copy: %v", err)
	}
	tt.Frame()
	wantLink := "mkdir -p ~/.local/bin && ln -sf '/Applications/My Apps/Aion.app/Contents/MacOS/Aion' ~/.local/bin/aion"
	if runtime.GOOS == "windows" {
		wantLink = formatCLIInstallCommand(info, "windows")
	}
	if got := tt.Clipboard(); got != wantLink {
		t.Fatalf("unexpected CLI symlink command:\ngot:  %s\nwant: %s", got, wantLink)
	}
	if !tt.HasText("已复制 CLI 安装命令") {
		t.Fatal("expected inline feedback after copying CLI command")
	}

	// Clicking import without a configured host writer surfaces a clear non-destructive warning.
	if err := tt.Click("导入到 Antigravity"); err != nil {
		t.Fatalf("click 导入到 Antigravity without host writer: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Antigravity 暂不支持自动导入") {
		t.Fatal("expected fallback warning when Host.ApplyLocalIntegration is nil")
	}
}

// Settings MCP card probes and applies integrations asynchronously without Store locks, deduplicates in-flight clicks, prevents stale probes from overwriting newer imports, and reports failures.
func TestSettingsMCPCardOneClickImportAndAsyncConcurrency(t *testing.T) {
	info := MCPCapability{
		Ready:          true,
		ExecutablePath: "/Applications/Aion.app/Contents/MacOS/Aion",
		DataDirArg:     "/tmp/aion-data",
	}

	probeGate := make(chan struct{})
	probeStarted := make(chan int, 4)
	var probeCalls atomic.Int32
	codexApplyStarted := make(chan struct{})
	codexApplyRelease := make(chan struct{})
	var codexApplyCalls atomic.Int32

	s, wb, tt, queue, _, _ := asyncTestWorkbench(t)
	wb.ClearSelectedTask()
	wb.SetHost(Host{
		Dispatch: func(fn func()) { queue <- fn },
		MCPInfo:  info,
		ProbeLocalIntegrations: func(MCPCapability) []IntegrationState {
			n := int(probeCalls.Add(1))
			probeStarted <- n
			if n == 2 {
				<-probeGate
			}
			return []IntegrationState{
				{Target: IntegrationAntigravity, Status: IntegrationStatusConfigured, DisplayPath: "~/.gemini/config/mcp_config.json"},
				{Target: IntegrationCodex, Status: IntegrationStatusOutdated, DisplayPath: "~/.codex/config.toml", Detail: "当前指向 /old/Aion"},
				{Target: IntegrationClaudeCode, Status: IntegrationStatusUnconfigured, DisplayPath: "~/.claude.json"},
				{Target: IntegrationCLI, Status: IntegrationStatusUnconfigured, DisplayPath: "~/.local/bin/aion"},
			}
		},
		ApplyLocalIntegration: func(target IntegrationTarget, gotInfo MCPCapability) (IntegrationState, error) {
			if gotInfo.ExecutablePath != info.ExecutablePath || gotInfo.DataDirArg != info.DataDirArg {
				t.Errorf("unexpected MCPInfo passed to apply: %+v", gotInfo)
			}
			switch target {
			case IntegrationCodex:
				if codexApplyCalls.Add(1) == 1 {
					close(codexApplyStarted)
					<-codexApplyRelease
				}
				return IntegrationState{
					Target:      IntegrationCodex,
					Status:      IntegrationStatusConfigured,
					ConfigPath:  "/Users/test/.codex/config.toml",
					DisplayPath: "~/.codex/config.toml",
				}, nil
			case IntegrationClaudeCode:
				return IntegrationState{
					Target:      IntegrationClaudeCode,
					Status:      IntegrationStatusError,
					DisplayPath: "~/.claude.json",
					Detail:      "JSON 语法无效",
				}, errors.New("现有 JSON 配置解析失败")
			default:
				return IntegrationState{
					Target:      target,
					Status:      IntegrationStatusConfigured,
					ConfigPath:  "/Users/test/.local/bin/aion",
					DisplayPath: "~/.local/bin/aion",
				}, nil
			}
		},
	})

	wb.NavigateTo(NavSettings)
	<-probeStarted
	drainTestWorkbench(wb, queue)
	tt.Frame()
	tt.Scroll(500, 300, 0, 750)
	tt.Frame()

	if wb.IntegrationState(IntegrationCodex).Status != IntegrationStatusOutdated {
		t.Fatalf("expected initial Codex status outdated, got %+v", wb.IntegrationState(IntegrationCodex))
	}

	// Start a slow refresh probe, then hold Store exclusively while clicking Codex import to prove zero Store lock dependency.
	if err := tt.Click("重新检测接入状态"); err != nil {
		t.Fatalf("click 重新检测接入状态: %v", err)
	}
	<-probeStarted
	tt.Frame()

	unlockStore := holdTestStore(t, s)
	if err := tt.Click("导入到 Codex"); err != nil {
		unlockStore()
		t.Fatalf("click 导入到 Codex: %v", err)
	}
	<-codexApplyStarted
	tt.Frame()

	// Duplicate click while Codex import is in-flight must be ignored.
	_ = tt.Click("导入到 Codex")
	tt.Frame()
	if got := codexApplyCalls.Load(); got != 1 {
		unlockStore()
		t.Fatalf("duplicate click triggered %d applies, want 1", got)
	}

	// Complete Codex import first, then release the older background probe that still reports Codex as Outdated.
	close(codexApplyRelease)
	// Drain only Codex's queued UI callback while probe #2 is still blocked.
	fn := <-queue
	fn()
	tt.Frame()

	if wb.IntegrationState(IntegrationCodex).Status != IntegrationStatusConfigured {
		unlockStore()
		t.Fatalf("expected Codex configured after import, got %+v", wb.IntegrationState(IntegrationCodex))
	}
	if !tt.HasText("已导入到 Codex") {
		unlockStore()
		t.Fatal("expected inline success feedback after Codex import")
	}

	close(probeGate)
	drainTestWorkbench(wb, queue)
	unlockStore()
	tt.Frame()

	// Stale probe #2 must NOT roll back Codex's newer Configured status.
	if wb.IntegrationState(IntegrationCodex).Status != IntegrationStatusConfigured {
		t.Fatalf("stale probe overwrote newer Codex import: %+v", wb.IntegrationState(IntegrationCodex))
	}

	// Claude Code import failure surfaces an inline error alert and preserves the error status.
	if err := tt.Click("导入到 Claude Code"); err != nil {
		t.Fatalf("click 导入到 Claude Code: %v", err)
	}
	drainTestWorkbench(wb, queue)
	tt.Frame()
	if wb.IntegrationState(IntegrationClaudeCode).Status != IntegrationStatusError {
		t.Fatalf("expected Claude Code error status, got %+v", wb.IntegrationState(IntegrationClaudeCode))
	}
	if !tt.HasText("导入 Claude Code 配置失败") {
		t.Fatal("expected inline error alert after failed Claude Code import")
	}

	// Local CLI one-click install succeeds and shows feedback.
	if err := tt.Click("安装本地 CLI"); err != nil {
		t.Fatalf("click 安装本地 CLI: %v", err)
	}
	drainTestWorkbench(wb, queue)
	tt.Frame()
	if wb.IntegrationState(IntegrationCLI).Status != IntegrationStatusConfigured {
		t.Fatalf("expected CLI configured after install, got %+v", wb.IntegrationState(IntegrationCLI))
	}
	if !tt.HasText("已安装本地 CLI") {
		t.Fatal("expected inline success feedback after CLI install")
	}
}

// A refresh queued before a detail edit must not roll back the saved company or contaminate the next auto-save.
func TestExternalJobRefreshCannotRollBackSavedDraft(t *testing.T) {
	_, w, tt, queue, job, _ := asyncJobTestWorkbench(t)
	w.reloadSelectedJobExternal(job.ID)
	w.WaitForTasks()
	stale := <-queue

	typeJobDetailField(t, tt, "详情公司名称", "最新公司")
	drainTestUI(w, queue)
	stale()
	if w.editJobCompany != "最新公司" || w.detailJob.CompanyName != "最新公司" {
		t.Fatalf("stale refresh rolled back saved draft: %q, %+v", w.editJobCompany, w.detailJob)
	}
	typeJobDetailField(t, tt, "详情通用备注", "之后的备注")
	drainTestUI(w, queue)
	got, err := w.app.JobApplications.Get(context.Background(), job.ID)
	if err != nil || got.CompanyName != "最新公司" || got.Notes != "之后的备注" {
		t.Fatalf("next save persisted stale data: %+v, %v", got, err)
	}
}

// Reads begun before or during a queued workflow write cannot replace its acknowledged stage and timeline.
func TestExternalJobRefreshCannotRollBackWorkflow(t *testing.T) {
	for _, duringWrite := range []bool{false, true} {
		name := "before_write"
		if duringWrite {
			name = "during_write"
		}
		t.Run(name, func(t *testing.T) {
			s, w, tt, queue, job, _ := asyncJobTestWorkbench(t)
			var stale func()
			if !duringWrite {
				w.reloadSelectedJobExternal(job.ID)
				w.WaitForTasks()
				stale = <-queue
			} else {
				// Keep the actual stage mutation queued behind a worker until the read has completed.
				started, release := make(chan struct{}), make(chan struct{})
				w.runJobWorker(func() error { close(started); <-release; return nil }, func(error) {})
				<-started
				chooseSelectOption(t, tt, "详情阶段", "一面")
				w.reloadSelectedJobExternal(job.ID)
				stale = <-queue
				close(release)
			}
			if !duringWrite {
				unlock := holdTestStore(t, s)
				chooseSelectOption(t, tt, "详情阶段", "一面")
				unlock()
			}
			drainTestUI(w, queue)
			stale()
			got, err := w.app.JobApplications.Get(context.Background(), job.ID)
			events, eventsErr := w.app.JobApplications.ListEvents(context.Background(), job.ID)
			if err != nil || eventsErr != nil || got.Stage != model.JobStageInterview1 {
				t.Fatalf("stage write failed: %+v, %v, %v", got, err, eventsErr)
			}
			if w.detailJob.Stage != got.Stage || len(w.detailJobEvents) != len(events) || len(events) != 2 {
				t.Fatalf("stale refresh rolled back workflow: detail=%+v events=%+v", w.detailJob, w.detailJobEvents)
			}
		})
	}
}
