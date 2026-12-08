package frontend

import (
	"context"
	"slices"
	"testing"
	"time"

	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"
)

// Toggling module visibility in Settings hides the module from the sidebar switcher without deleting data, prevents hiding the last module, and persists across reopen.
func TestModuleVisibilityTogglePersistsAndPreservesData(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	app, wb, tt := openTestWorkbench(t, dataDir, Host{})

	if _, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "KeepCo",
		PositionName: "Go Engineer",
		AppliedDate:  "2026-11-26",
	}); err != nil {
		t.Fatal(err)
	}
	wb.ReloadJobApplications()

	wb.NavigateTo(NavSettings)
	tt.Frame()
	tt.Scroll(500, 300, 0, 500)
	tt.Frame()

	// Hide 求职 module via Settings switch.
	if err := tt.Click("显示模块 求职"); err != nil {
		t.Fatalf("toggle hide 求职: %v", err)
	}
	tt.Frame()

	if wb.IsModuleVisible("job_applications") {
		t.Fatal("expected job_applications module to be hidden")
	}
	if len(wb.VisibleModules()) != 1 || wb.VisibleModules()[0].ID != "projects" {
		t.Fatalf("unexpected visible modules: %+v", wb.VisibleModules())
	}

	// Attempting to hide the last remaining visible module (项目) must be blocked.
	wb.SetModuleVisible("projects", false)
	if !wb.IsModuleVisible("projects") {
		t.Fatal("must not allow hiding the last remaining visible module")
	}

	// Verify persistence in SQLite and that job data was not deleted.
	hidden, err := app.Settings.HiddenModules(ctx)
	if err != nil || !slices.Equal(hidden, []string{"job_applications"}) {
		t.Fatalf("expected persisted hidden modules [job_applications], got %v err=%v", hidden, err)
	}
	jobs, err := app.JobApplications.List(ctx)
	if err != nil || len(jobs) != 1 || jobs[0].CompanyName != "KeepCo" {
		t.Fatalf("hiding module unexpectedly altered job records: %+v err=%v", jobs, err)
	}

	// Re-enabling restores visibility immediately.
	if err := tt.Click("显示模块 求职"); err != nil {
		t.Fatalf("toggle show 求职: %v", err)
	}
	tt.Frame()
	if !wb.IsModuleVisible("job_applications") {
		t.Fatal("expected job_applications module visible again")
	}
}

// Focus overview aggregates overdue/in-progress/high-priority tasks and active jobs, adapts to hidden modules, and navigates directly into clicked records.
func TestFocusOverviewAggregatesAndNavigates(t *testing.T) {
	ctx := context.Background()
	fixedNow := func() time.Time { return time.Date(2026, 11, 26, 9, 0, 0, 0, time.Local) }
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{Now: fixedNow})

	proj, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "Core"})
	if err != nil {
		t.Fatal(err)
	}
	overdueTask, err := app.Projects.CreateTask(ctx, proj.ID, projects.TaskInput{
		Title:    "Fix overdue bug",
		Status:   model.Planned,
		Priority: model.Medium,
		DueDate:  "2026-11-24",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Projects.CreateTask(ctx, proj.ID, projects.TaskInput{
		Title:    "Low backlog item",
		Status:   model.Planned,
		Priority: model.Low,
	}); err != nil {
		t.Fatal(err)
	}
	job, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "FocusCorp",
		PositionName: "Systems Engineer",
		AppliedDate:  "2026-11-25",
		Stage:        model.JobStageInterview1,
	})
	if err != nil {
		t.Fatal(err)
	}

	wb.ReloadAll()
	if err := tt.Click("聚焦"); err != nil {
		t.Fatalf("click 聚焦 in sidebar: %v", err)
	}
	tt.Frame()

	if wb.navPage != NavFocus {
		t.Fatalf("expected NavFocus, got %q", wb.navPage)
	}
	if !tt.HasText("Fix overdue bug") {
		t.Fatal("expected overdue task visible in Focus overview")
	}
	if tt.HasText("Low backlog item") {
		t.Fatal("did not expect low-priority undated planned task in Focus overview")
	}
	if !tt.HasText("FocusCorp") {
		t.Fatal("expected active job visible in Focus overview")
	}

	// Clicking a focus task opens its project board and detail modal.
	if err := tt.Click("打开聚焦任务 Fix overdue bug"); err != nil {
		t.Fatalf("click focus task: %v", err)
	}
	tt.Frame()
	if wb.navPage != NavProjectBoard || wb.activeProjectID != proj.ID || wb.selectedTaskID != overdueTask.ID || !wb.detailExpanded {
		t.Fatalf("focus task navigation mismatch: page=%q proj=%q task=%q expanded=%v", wb.navPage, wb.activeProjectID, wb.selectedTaskID, wb.detailExpanded)
	}

	// Go back to Focus and open the active job directly.
	wb.NavigateTo(NavFocus)
	tt.Frame()
	if err := tt.Click("打开聚焦投递 FocusCorp · Systems Engineer"); err != nil {
		t.Fatalf("click focus job: %v", err)
	}
	tt.Frame()
	if wb.navPage != NavJobActive || wb.selectedJobID != job.ID || !wb.jobDetailOpen {
		t.Fatalf("focus job navigation mismatch: page=%q job=%q open=%v", wb.navPage, wb.selectedJobID, wb.jobDetailOpen)
	}

	// Hiding job_applications hides the job section in Focus overview.
	wb.CloseJobDetail()
	wb.SetModuleVisible("job_applications", false)
	wb.NavigateTo(NavFocus)
	tt.Frame()
	if tt.HasText("进行中的求职投递") {
		t.Fatal("expected hidden job_applications module section removed from Focus overview")
	}
}

// Regression: Focus view previously read stale host.MCPInfo, hid low-priority tasks across all filter tabs, and routed closed jobs opened via OpenFocusJob to NavJobActive.
func TestFocusSyncStatusFilterConsistencyAndClosedJobRouting(t *testing.T) {
	ctx := context.Background()
	fixedNow := func() time.Time { return time.Date(2026, 11, 26, 9, 0, 0, 0, time.Local) }
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{Now: fixedNow})

	proj, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "Backlog"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Projects.CreateTask(ctx, proj.ID, projects.TaskInput{
		Title:    "Ordinary planned task",
		Status:   model.Planned,
		Priority: model.NoPriority,
	}); err != nil {
		t.Fatal(err)
	}
	closedJob, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "ClosedCo",
		PositionName: "Staff Engineer",
		AppliedDate:  "2026-11-20",
		Stage:        model.JobStageInterview1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.JobApplications.Close(ctx, jobapplications.CloseInput{
		ID:      closedJob.ID,
		Outcome: model.JobOutcomeRejected,
	}); err != nil {
		t.Fatal(err)
	}

	wb.ReloadAll()
	wb.NavigateTo(NavFocus)
	tt.Frame()

	// 1. Live SetMCPCapability updates Focus sync text without recreating Workbench.
	if !tt.HasText("离线工作模式") {
		t.Fatalf("expected offline sync text initially, got %v", tt.Texts())
	}
	wb.SetMCPCapability(MCPCapability{Ready: true})
	tt.Frame()
	if !tt.HasText("本地 MCP 已就绪 · aion.sock") {
		t.Fatalf("expected live MCP ready text in Focus after SetMCPCapability, got %v", tt.Texts())
	}

	// 2. Ordinary planned task is hidden in default 待推进 filter, then visible under 全部未完成.
	if tt.HasText("Ordinary planned task") {
		t.Fatal("ordinary planned task should not appear in default 待推进 focus filter")
	}
	if err := tt.Click("聚焦筛选 全部未完成"); err != nil {
		t.Fatalf("click 聚焦筛选 全部未完成: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Ordinary planned task") {
		t.Fatal("ordinary planned task must appear when switching to 全部未完成")
	}

	// 3. Opening a closed job via OpenFocusJob navigates to NavJobClosed instead of NavJobActive.
	wb.OpenFocusJob(closedJob.ID)
	tt.Frame()
	if wb.navPage != NavJobClosed || wb.selectedJobID != closedJob.ID || !wb.jobDetailOpen {
		t.Fatalf("expected closed job to route to NavJobClosed with detail open, got page=%q id=%q open=%v", wb.navPage, wb.selectedJobID, wb.jobDetailOpen)
	}
}

// Regression: top-nav 今天 badge must match 待推进 tasks only, excluding active job applications and avoiding double-counting overdue in-progress tasks.
func TestFocusBadgeCountMatchesActionableTasksOnly(t *testing.T) {
	ctx := context.Background()
	fixedNow := func() time.Time { return time.Date(2026, 11, 26, 9, 0, 0, 0, time.Local) }
	app, wb, _ := openTestWorkbench(t, t.TempDir(), Host{Now: fixedNow})

	proj, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "Core"})
	if err != nil {
		t.Fatal(err)
	}
	// Active job + ordinary undated planned task + done task should not add to 今天 badge.
	if _, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "ActiveCo",
		PositionName: "Engineer",
		AppliedDate:  "2026-11-25",
		Stage:        model.JobStageApplied,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Projects.CreateTask(ctx, proj.ID, projects.TaskInput{
		Title:    "Ordinary planned",
		Status:   model.Planned,
		Priority: model.Low,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Projects.CreateTask(ctx, proj.ID, projects.TaskInput{
		Title:    "Finished urgent",
		Status:   model.Done,
		Priority: model.Urgent,
	}); err != nil {
		t.Fatal(err)
	}

	wb.ReloadAll()
	if wb.jobStats.Active != 1 {
		t.Fatalf("expected 1 active job, got %d", wb.jobStats.Active)
	}
	if got := wb.focusBadgeCount(); got != 0 {
		t.Fatalf("expected focus badge 0 with no actionable tasks, got %d", got)
	}

	// Overdue + in-progress task counts once; due-soon and high-priority planned tasks each count once.
	for _, in := range []projects.TaskInput{
		{Title: "Overdue and active", Status: model.InProgress, Priority: model.Medium, DueDate: "2026-11-24"},
		{Title: "Due soon", Status: model.Planned, Priority: model.Low, DueDate: "2026-11-28"},
		{Title: "High priority", Status: model.Planned, Priority: model.High},
	} {
		if _, err := app.Projects.CreateTask(ctx, proj.ID, in); err != nil {
			t.Fatal(err)
		}
	}

	wb.ReloadAll()
	if got := wb.focusBadgeCount(); got != 3 {
		t.Fatalf("expected focus badge 3 (matching 待推进 items), got %d", got)
	}

	// Hiding projects module clears the focus task badge even when active jobs remain visible.
	wb.SetModuleVisible("projects", false)
	if got := wb.focusBadgeCount(); got != 0 {
		t.Fatalf("expected focus badge 0 when projects module is hidden, got %d", got)
	}
}
