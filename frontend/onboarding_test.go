package frontend

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"aion/backend"
	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"
	"aion/backend/store"

	"github.com/egoist/mygo/ui"
)

func openTestWorkbenchWithOnboarding(t *testing.T, dataDir string, host Host) (*backend.App, *Workbench, *ui.Tester) {
	t.Helper()
	ctx := context.Background()
	app, err := backend.Open(ctx, backend.Options{
		DataDir:          dataDir,
		DisableScheduler: true,
	})
	if err != nil {
		t.Fatalf("backend.Open: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Close()
	})
	host.SkipAutoOnboarding = false
	wb := New(app, host)
	tt := ui.NewTesterWith(wb.View, 1440, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	return app, wb, tt
}

func assertEmptyOnboardingDB(t *testing.T, app *backend.App) {
	t.Helper()
	ctx := context.Background()
	projs, err := app.Projects.ListProjects(ctx, projects.ProjectFilter{})
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projs) != 0 {
		t.Fatalf("expected 0 projects in DB, got %d: %+v", len(projs), projs)
	}
	tasks, err := app.Projects.SearchTasks(ctx, projects.SearchTasksFilter{IncludeArchived: true})
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(tasks) != 0 {
		t.Fatalf("expected 0 tasks in DB, got %d: %+v", len(tasks), tasks)
	}
	jobs, err := app.JobApplications.List(ctx)
	if err != nil {
		t.Fatalf("JobApplications.List: %v", err)
	}
	if len(jobs) != 0 {
		t.Fatalf("expected 0 jobs in DB, got %d: %+v", len(jobs), jobs)
	}
	trash, err := app.ListTrash(ctx)
	if err != nil {
		t.Fatalf("ListTrash: %v", err)
	}
	if len(trash) != 0 {
		t.Fatalf("expected 0 trash items in DB, got %d: %+v", len(trash), trash)
	}
}

func clickHoverActionOnDemoCard(t *testing.T, tt *ui.Tester, cardLabel, actionLabel string) {
	t.Helper()
	rect, ok := tt.Find(cardLabel)
	if !ok {
		t.Fatalf("could not find demo card %q; texts=%v", cardLabel, tt.Texts())
	}
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
	if err := tt.Click(actionLabel); err != nil {
		t.Fatalf("click %q after hovering %q: %v", actionLabel, cardLabel, err)
	}
	tt.Frame()
}

// Fresh DB launch auto-starts the 6-step Spotlight Arrow Tour without any inline Quick Start card on Today, uses temporary in-memory demo Kanban for 0-project users, persists dismissal on finish, and skips auto-tour on reopen.
func TestOnboardingSpotlightTourFreshLaunchAndFullFlow(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	app, wb, tt := openTestWorkbenchWithOnboarding(t, dataDir, Host{})
	tt.Frame()
	tt.Frame()

	if !wb.isTourActive() || wb.tourStep != 0 || wb.navPage != NavFocus || wb.onboarding.Dismissed {
		t.Fatalf("fresh launch tour state mismatch: active=%v step=%d page=%q state=%+v", wb.isTourActive(), wb.tourStep, wb.navPage, wb.onboarding)
	}
	if !tt.HasText("今天总览") || !tt.HasText("1 / 6") || !tt.HasText("⌘1") {
		t.Fatalf("expected Step 1 spotlight card content, got %v", tt.Texts())
	}
	if _, ok := wb.tourTargets["top-tab-focus"]; !ok {
		t.Fatalf("expected top-tab-focus target bounds recorded, got %+v", wb.tourTargets)
	}

	// Step 1 -> Step 2 (projects): 0-project user temporarily enters pure in-memory demo board.
	if err := tt.Click("下一步"); err != nil {
		t.Fatalf("click 下一步 to Step 2: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if wb.tourStep != 1 || !wb.tourUsingDemo || !wb.isDemoModeActive() {
		t.Fatalf("Step 2 state mismatch: step=%d tourUsingDemo=%v demoActive=%v", wb.tourStep, wb.tourUsingDemo, wb.isDemoModeActive())
	}
	if !tt.HasText("多项目三列看板") || !tt.HasText("2 / 6") {
		t.Fatalf("expected Step 2 content, got %v", tt.Texts())
	}

	// Step 2 -> Step 3 (task-card): spotlights rich demo-task-detail card.
	if err := tt.Click("下一步"); err != nil {
		t.Fatalf("click 下一步 to Step 3: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if wb.tourStep != 2 || !wb.tourUsingDemo || !wb.isDemoModeActive() {
		t.Fatalf("Step 3 state mismatch: step=%d tourUsingDemo=%v demoActive=%v", wb.tourStep, wb.tourUsingDemo, wb.isDemoModeActive())
	}
	if !tt.HasText("任务详情与子任务") || !tt.HasText("3 / 6") {
		t.Fatalf("expected Step 3 content, got %v", tt.Texts())
	}
	if _, ok := wb.tourTargets["board-highlight-card"]; !ok {
		t.Fatalf("expected board-highlight-card target recorded on Step 3, got %+v", wb.tourTargets)
	}

	// Step 3 -> Step 4 (jobs): exits temporary demo board and switches to NavJobAll.
	if err := tt.Click("下一步"); err != nil {
		t.Fatalf("click 下一步 to Step 4: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if wb.tourStep != 3 || wb.tourUsingDemo || wb.demoMode || wb.navPage != NavJobAll {
		t.Fatalf("Step 4 state mismatch: step=%d usingDemo=%v demoMode=%v page=%q", wb.tourStep, wb.tourUsingDemo, wb.demoMode, wb.navPage)
	}
	if !tt.HasText("求职投递追踪") || !tt.HasText("4 / 6") {
		t.Fatalf("expected Step 4 content, got %v", tt.Texts())
	}

	// Step 4 -> Step 3 via 上一步 re-enters temporary demo Kanban cleanly.
	if err := tt.Click("上一步"); err != nil {
		t.Fatalf("click 上一步 back to Step 3: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if wb.tourStep != 2 || !wb.tourUsingDemo || !wb.isDemoModeActive() {
		t.Fatalf("back-navigation to Step 3 failed: step=%d usingDemo=%v demoActive=%v", wb.tourStep, wb.tourUsingDemo, wb.isDemoModeActive())
	}

	// Advance Step 3 -> Step 4 -> Step 5 -> Step 6 via keyboard Right arrow.
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Frame()
	if wb.tourStep != 4 || !tt.HasText("全局命令面板") || !tt.HasText("5 / 6") {
		t.Fatalf("Step 5 mismatch: step=%d texts=%v", wb.tourStep, tt.Texts())
	}
	if _, ok := wb.tourTargets["topbar-cmd-palette"]; !ok {
		t.Fatalf("expected topbar-cmd-palette target recorded")
	}

	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Frame()
	if wb.tourStep != 5 || !tt.HasText("随时快速新建") || !tt.HasText("6 / 6") {
		t.Fatalf("Step 6 mismatch: step=%d texts=%v", wb.tourStep, tt.Texts())
	}
	if !tt.HasText("试玩示例看板") || !tt.HasText("完成引导") {
		t.Fatalf("expected final step buttons 试玩示例看板 and 完成引导, got %v", tt.Texts())
	}
	if _, ok := wb.tourTargets["topbar-create-menu"]; !ok {
		t.Fatalf("expected topbar-create-menu target recorded")
	}

	// Finish tour -> persists dismissal, exits tour, returns to clean Today view (no inline Quick Start card).
	if err := tt.Click("完成引导"); err != nil {
		t.Fatalf("click 完成引导: %v", err)
	}
	tt.Frame()

	if wb.isTourActive() || wb.tourActive || wb.demoMode || wb.navPage != NavFocus || !wb.onboarding.Dismissed {
		t.Fatalf("post-finish state mismatch: active=%v demo=%v page=%q state=%+v", wb.tourActive, wb.demoMode, wb.navPage, wb.onboarding)
	}
	if tt.HasText("快速开始") {
		t.Fatalf("Today view must not render inline Quick Start card")
	}
	assertEmptyOnboardingDB(t, app)

	persisted, present, err := app.Settings.Onboarding(ctx)
	if err != nil || !present || !persisted.Dismissed || persisted.Version != backend.OnboardingVersion {
		t.Fatalf("unexpected persisted onboarding state: state=%+v present=%v err=%v", persisted, present, err)
	}

	// Reopen a brand-new Workbench on the same DB and verify the tour does NOT auto-start again.
	if err := app.Close(); err != nil {
		t.Fatalf("close first app before reopen: %v", err)
	}
	_, wb2, tt2 := openTestWorkbenchWithOnboarding(t, dataDir, Host{})
	tt2.Frame()
	if wb2.isTourActive() || !wb2.onboarding.Dismissed {
		t.Fatalf("expected reopened workbench to skip tour, got active=%v state=%+v", wb2.isTourActive(), wb2.onboarding)
	}
	if wb2.navPage != NavAllProjects {
		t.Fatalf("expected reopened empty workspace without tour to land on NavAllProjects, got %q", wb2.navPage)
	}
}

// Clicking 试玩示例看板 on the final step dismisses onboarding and leaves the user in the interactive pure in-memory Demo Board with zero SQLite writes.
func TestOnboardingSpotlightTourTryDemoOnFinalStep(t *testing.T) {
	ctx := context.Background()
	app, wb, tt := openTestWorkbenchWithOnboarding(t, t.TempDir(), Host{})
	tt.Frame()

	steps := wb.buildTourSteps()
	for range len(steps) - 1 {
		wb.NextTourStep()
	}
	tt.Frame()
	tt.Frame()

	if err := tt.Click("试玩示例看板"); err != nil {
		t.Fatalf("click 试玩示例看板 on final step: %v", err)
	}
	tt.Frame()

	if wb.tourActive || !wb.isDemoModeActive() || !wb.onboarding.Dismissed {
		t.Fatalf("expected tour closed and demo board active: tourActive=%v demoActive=%v dismissed=%v", wb.tourActive, wb.isDemoModeActive(), wb.onboarding.Dismissed)
	}
	if !tt.HasText("欢迎使用 Aion（示例）") {
		t.Fatalf("expected demo board rendered after 试玩示例看板")
	}
	if st, present, err := app.Settings.Onboarding(ctx); err != nil || !present || !st.Dismissed {
		t.Fatalf("expected dismissed persisted after 试玩示例看板: state=%+v present=%v err=%v", st, present, err)
	}
	assertEmptyOnboardingDB(t, app)
}

// Existing-user upgrade with hidden job_applications auto-starts the spotlight tour once, skips the hidden jobs step, spotlights the real project board without entering demo mode, preserves all workspace data, and returns to the project board on finish.
func TestOnboardingExistingUserUpgradePreservesWorkspace(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()

	// Seed pre-existing user data directly through backend without setting app.onboarding.
	seedApp, err := backend.Open(ctx, backend.Options{DataDir: dataDir, DisableScheduler: true})
	if err != nil {
		t.Fatalf("seed backend.Open: %v", err)
	}
	proj1, err := seedApp.Projects.CreateProject(ctx, projects.ProjectInput{Name: "核心研发", Icon: "code"})
	if err != nil {
		t.Fatalf("CreateProject 1: %v", err)
	}
	if _, err := seedApp.Projects.CreateProject(ctx, projects.ProjectInput{Name: "学习清单", Icon: "book"}); err != nil {
		t.Fatalf("CreateProject 2: %v", err)
	}
	if _, err := seedApp.Projects.CreateTask(ctx, proj1.ID, projects.TaskInput{
		Title:    "既有核心任务",
		Status:   model.InProgress,
		Priority: model.High,
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if _, err := seedApp.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "LegacyCorp",
		PositionName: "Go Engineer",
		AppliedDate:  "2026-12-20",
		Stage:        model.JobStageInterview1,
	}); err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	if err := seedApp.Settings.SetHiddenModules(ctx, []string{"job_applications"}); err != nil {
		t.Fatalf("SetHiddenModules: %v", err)
	}
	if _, present, err := seedApp.Settings.Onboarding(ctx); err != nil || present {
		t.Fatalf("expected no app.onboarding key before upgrade, got present=%v err=%v", present, err)
	}
	if err := seedApp.Close(); err != nil {
		t.Fatalf("seed close: %v", err)
	}

	// Launch upgraded Workbench with auto-onboarding enabled.
	app, wb, tt := openTestWorkbenchWithOnboarding(t, dataDir, Host{})
	tt.Frame()
	tt.Frame()

	if !wb.isTourActive() || wb.tourReturnPage != NavProjectBoard {
		t.Fatalf("expected auto tour remembering NavProjectBoard, got active=%v returnPage=%q", wb.isTourActive(), wb.tourReturnPage)
	}
	// Hidden job_applications is skipped -> 5 steps total instead of 6.
	if !tt.HasText("1 / 5") {
		t.Fatalf("expected 5 steps when job_applications is hidden, got %v", tt.Texts())
	}

	// Step 2 & Step 3 use the real project board (NOT demo mode) and spotlight the real first card.
	wb.NextTourStep()
	tt.Frame()
	if wb.demoMode || wb.tourUsingDemo || wb.navPage != NavProjectBoard || wb.activeProjectID != proj1.ID {
		t.Fatalf("Step 2 for existing user must show real board: demo=%v usingDemo=%v page=%q active=%q", wb.demoMode, wb.tourUsingDemo, wb.navPage, wb.activeProjectID)
	}
	wb.NextTourStep()
	tt.Frame()
	tt.Frame()
	if _, ok := wb.tourTargets["board-highlight-card"]; !ok {
		t.Fatalf("expected real board-highlight-card recorded on Step 3, got %+v", wb.tourTargets)
	}

	// Skip via Esc -> returns right back to the user's preserved project board.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if wb.isTourActive() || wb.navPage != NavProjectBoard || wb.activeProjectID != proj1.ID || wb.lastProjectPage != NavProjectBoard {
		t.Fatalf("post-Esc state mismatch: active=%v page=%q activeProj=%q lastProjPage=%q", wb.isTourActive(), wb.navPage, wb.activeProjectID, wb.lastProjectPage)
	}
	if wb.IsModuleVisible("job_applications") || !wb.IsModuleVisible("projects") {
		t.Fatalf("hiddenModules altered on upgrade: hidden=%+v", wb.hiddenModules)
	}
	if len(wb.activeProjects) != 2 || len(wb.jobApps) != 1 || len(wb.focusTasks) != 1 {
		t.Fatalf("workspace records altered on upgrade: projects=%d jobs=%d tasks=%d", len(wb.activeProjects), len(wb.jobApps), len(wb.focusTasks))
	}

	// Subsequent launch skips tour and lands directly on preserved project board.
	if err := app.Close(); err != nil {
		t.Fatalf("close after dismiss: %v", err)
	}
	_, wb2, tt2 := openTestWorkbenchWithOnboarding(t, dataDir, Host{})
	tt2.Frame()
	if wb2.isTourActive() || wb2.navPage != NavProjectBoard || wb2.activeProjectID != proj1.ID {
		t.Fatalf("post-dismiss reopen mismatch: active=%v page=%q activeProj=%q", wb2.isTourActive(), wb2.navPage, wb2.activeProjectID)
	}
}

// Unified zero-project task creation across Today empty CTA, topbar +, and ⌘K validates input without orphan projects, cancels cleanly on Esc, and atomically creates project+task landing on board with detail collapsed.
func TestOnboardingZeroProjectUnifiedTaskCreation(t *testing.T) {
	ctx := context.Background()
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{})
	wb.NavigateTo(NavFocus)
	tt.Frame()

	// 1. Entry point: Today zero-task empty CTA.
	if err := tt.Click("新建第一条任务"); err != nil {
		t.Fatalf("click 新建第一条任务: %v", err)
	}
	tt.Frame()
	if !wb.taskModalOpen || !tt.HasText("所属项目 *") {
		t.Fatalf("expected zero-project create task modal with 所属项目 *, open=%v texts=%v", wb.taskModalOpen, tt.Texts())
	}

	// Validation error: blank project name keeps modal open, preserves draft, creates 0 projects.
	wb.taskModalProjectName = "   "
	wb.taskModalTitle = "搭建项目骨架"
	wb.taskModalDesc = "保留这段草稿描述"
	wb.taskModalTags = "MVP, 前端"
	tt.Frame()
	if err := tt.Click("创建任务"); err != nil {
		t.Fatalf("submit with blank project name: %v", err)
	}
	tt.Frame()
	if !wb.taskModalOpen || wb.taskModalErr != "项目名称不能为空" {
		t.Fatalf("expected modal open with blank project error, open=%v err=%q", wb.taskModalOpen, wb.taskModalErr)
	}
	if wb.taskModalTitle != "搭建项目骨架" || wb.taskModalDesc != "保留这段草稿描述" || wb.taskModalTags != "MVP, 前端" {
		t.Fatalf("draft fields were lost on validation error: title=%q desc=%q tags=%q", wb.taskModalTitle, wb.taskModalDesc, wb.taskModalTags)
	}
	assertEmptyOnboardingDB(t, app)

	// Validation error: blank task title keeps modal open, preserves project name, creates 0 projects.
	wb.taskModalProjectName = "我的第一个项目"
	wb.taskModalTitle = "   "
	tt.Frame()
	if err := tt.Click("创建任务"); err != nil {
		t.Fatalf("submit with blank task title: %v", err)
	}
	tt.Frame()
	if !wb.taskModalOpen || wb.taskModalErr != "任务标题不能为空" {
		t.Fatalf("expected modal open with blank title error, open=%v err=%q", wb.taskModalOpen, wb.taskModalErr)
	}
	if wb.taskModalProjectName != "我的第一个项目" || wb.taskModalDesc != "保留这段草稿描述" {
		t.Fatalf("draft fields were lost on blank title validation: proj=%q desc=%q", wb.taskModalProjectName, wb.taskModalDesc)
	}
	assertEmptyOnboardingDB(t, app)

	// Canceling via Esc closes modal and creates 0 projects.
	wb.taskModalTitle = "不会保存的任务"
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if wb.taskModalOpen {
		t.Fatalf("expected Esc to close zero-project task modal")
	}
	assertEmptyOnboardingDB(t, app)

	// 2. Entry point: Topbar + create menu -> 新建任务, then cancel via button.
	if err := tt.Click("快速新建"); err != nil {
		t.Fatalf("click topbar 快速新建: %v", err)
	}
	tt.Frame()
	if err := tt.Click("新建任务"); err != nil {
		t.Fatalf("click 新建任务 in topbar menu: %v", err)
	}
	tt.Frame()
	if !wb.taskModalOpen || !tt.HasText("所属项目 *") {
		t.Fatalf("expected topbar + 新建任务 to open zero-project modal, open=%v", wb.taskModalOpen)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click 取消: %v", err)
	}
	tt.Frame()
	if wb.taskModalOpen {
		t.Fatalf("expected 取消 to close modal")
	}
	assertEmptyOnboardingDB(t, app)

	// 3. Entry point: ⌘K command palette -> 新建任务, then valid submission.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !wb.cmdPaletteOpen {
		t.Fatalf("expected ⌘K to open command palette")
	}
	tt.Type("新建任务")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !wb.taskModalOpen || !tt.HasText("所属项目 *") {
		t.Fatalf("expected ⌘K 新建任务 to open zero-project modal, open=%v", wb.taskModalOpen)
	}

	wb.taskModalProjectName = "Aion 启动计划"
	wb.taskModalTitle = "完成首条看板任务"
	wb.taskModalTags = "启动, 看板"
	tt.Frame()
	if err := tt.Click("创建任务"); err != nil {
		t.Fatalf("submit valid zero-project task: %v", err)
	}
	tt.Frame()

	if wb.taskModalOpen {
		t.Fatalf("expected modal closed after valid submission, err=%q", wb.taskModalErr)
	}
	if wb.navPage != NavProjectBoard {
		t.Fatalf("expected navigation to NavProjectBoard after atomic creation, got %q", wb.navPage)
	}
	if wb.detailExpanded || wb.detailModalOpen() {
		t.Fatalf("expected detailExpanded == false after creation, got detailExpanded=%v", wb.detailExpanded)
	}
	if !tt.HasText("完成首条看板任务") {
		t.Fatalf("expected created task card visible on board, got %v", tt.Texts())
	}

	projs, err := app.Projects.ListProjects(ctx, projects.ProjectFilter{})
	if err != nil || len(projs) != 1 || projs[0].Name != "Aion 启动计划" || projs[0].Icon != defaultProjectIcon {
		t.Fatalf("unexpected created project in DB: %+v err=%v", projs, err)
	}
	tasks, err := app.Projects.ListTasks(ctx, projs[0].ID, projects.TaskFilter{})
	if err != nil || len(tasks) != 1 || tasks[0].Title != "完成首条看板任务" || tasks[0].DueDate != "" || tasks[0].Status != model.Planned {
		t.Fatalf("unexpected created task in DB: %+v err=%v", tasks, err)
	}
}

// Today view stays clean without any inline onboarding card while preserving contextual empty states for zero tasks, zero actionable tasks, and empty jobs.
func TestOnboardingFocusEmptyStatesRemainClean(t *testing.T) {
	ctx := context.Background()
	fixedNow := func() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, time.Local) }
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{Now: fixedNow})
	wb.NavigateTo(NavFocus)
	tt.Frame()

	// 1. Zero tasks empty state hides filter tabs, renders no inline onboarding card, and shows 还没有任务.
	if tt.HasText("快速开始") {
		t.Fatalf("did not expect inline Quick Start card on Today view")
	}
	if !tt.HasText("还没有任务") {
		t.Fatalf("expected 还没有任务 in zero-task Focus view, got %v", tt.Texts())
	}
	if tt.HasText("待推进") || tt.HasText("全部未完成") {
		t.Fatalf("expected empty filter tabs hidden when total tasks == 0")
	}

	// 2. Empty jobs state shows 新增投递 and opens job create modal.
	if !tt.HasText("暂无进行中的投递") {
		t.Fatalf("expected 暂无进行中的投递 in Focus jobs card")
	}
	if err := tt.Click("新增投递"); err != nil {
		t.Fatalf("click Focus empty 新增投递: %v", err)
	}
	tt.Frame()
	if !wb.jobCreateOpen {
		t.Fatalf("expected jobCreateOpen == true after clicking 新增投递")
	}
	wb.jobCreateOpen = false
	tt.Frame()

	// 3. Tasks exist but none qualify for 待推进 -> 查看全部未完成 switches filter to all.
	proj, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "常规待办"})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if _, err := app.Projects.CreateTask(ctx, proj.ID, projects.TaskInput{
		Title:    "普通未截止任务",
		Status:   model.Planned,
		Priority: model.Low,
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	wb.ReloadAll()
	wb.NavigateTo(NavFocus)
	tt.Frame()

	if !tt.HasText("今天暂无待推进任务") {
		t.Fatalf("expected 今天暂无待推进任务 when tasks exist outside 待推进, got %v", tt.Texts())
	}
	if err := tt.Click("查看全部未完成"); err != nil {
		t.Fatalf("click 查看全部未完成: %v", err)
	}
	tt.Frame()
	if wb.focusFilter != "all" || !tt.HasText("普通未截止任务") {
		t.Fatalf("expected focusFilter == all with 普通未截止任务 visible, got filter=%q texts=%v", wb.focusFilter, tt.Texts())
	}
}

// Replaying the Spotlight Tour via ⌘K (开始功能引导) and Settings (开始功能引导) runs cleanly without writing DB data or altering hiddenModules, and restores the originating page on exit.
func TestOnboardingReentryViaCommandPaletteAndSettings(t *testing.T) {
	ctx := context.Background()
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{})
	wb.SetModuleVisible("job_applications", false)
	wb.DismissOnboarding()
	wb.NavigateTo(NavAllProjects)
	tt.Frame()

	// 1. Re-entry via ⌘K (开始功能引导).
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("开始功能引导")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()

	if !wb.isTourActive() || wb.navPage != NavFocus || !tt.HasText("今天总览") {
		t.Fatalf("⌘K tour re-entry failed: active=%v page=%q texts=%v", wb.isTourActive(), wb.navPage, tt.Texts())
	}
	assertEmptyOnboardingDB(t, app)
	if wb.IsModuleVisible("job_applications") {
		t.Fatalf("⌘K tour re-entry unexpectedly altered hiddenModules")
	}
	// Closing returns to originating NavAllProjects.
	if err := tt.Click("跳过引导"); err != nil {
		t.Fatalf("click 跳过引导: %v", err)
	}
	tt.Frame()
	if wb.isTourActive() || wb.navPage != NavAllProjects {
		t.Fatalf("expected return to NavAllProjects after skip, got active=%v page=%q", wb.isTourActive(), wb.navPage)
	}

	// 2. Re-entry via Settings (开始功能引导).
	wb.NavigateTo(NavSettings)
	tt.Frame()
	for range 6 {
		tt.Scroll(600, 450, 0, 400)
		tt.Frame()
	}
	if err := tt.Click("开始功能引导"); err != nil {
		t.Fatalf("click Settings 开始功能引导: %v", err)
	}
	tt.Frame()
	tt.Frame()

	if !wb.isTourActive() || wb.navPage != NavFocus || !tt.HasText("今天总览") {
		t.Fatalf("Settings tour re-entry failed: active=%v page=%q", wb.isTourActive(), wb.navPage)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if wb.isTourActive() || wb.navPage != NavSettings {
		t.Fatalf("expected return to NavSettings after Esc, got active=%v page=%q", wb.isTourActive(), wb.navPage)
	}
	assertEmptyOnboardingDB(t, app)
	if wb.IsModuleVisible("job_applications") {
		t.Fatalf("Settings tour re-entry unexpectedly altered hiddenModules")
	}
	if st, present, err := app.Settings.Onboarding(ctx); err != nil || !present || !st.Dismissed {
		t.Fatalf("Settings tour re-entry unexpectedly altered persisted dismissed flag: state=%+v present=%v err=%v", st, present, err)
	}
}

// Mock Demo Kanban supports reorder, cross-column move, priority change, tag/search filtering, detail drawer subtasks & Markdown preview/source toggle, reset, and exit with zero SQLite writes.
func TestOnboardingDemoKanbanInteractionsAndZeroPersistence(t *testing.T) {
	fixedNow := func() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, time.Local) }
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{Now: fixedNow})
	tt.Frame()

	assertEmptyOnboardingDB(t, app)

	// Enter demo mode via ⌘K command palette.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("查看示例看板")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !wb.isDemoModeActive() || wb.demoBoard == nil {
		t.Fatalf("expected demo mode active after ⌘K 查看示例看板")
	}
	if !tt.HasText("欢迎使用 Aion（示例）") || !tt.HasText("示例看板（Mock 预览）· 纯内存试玩，退出后不保存任何数据") {
		t.Fatalf("expected demo banner & project pill visible, got %v", tt.Texts())
	}

	// Step reorder within Planned column.
	planned := wb.demoBoard.filteredByStatus[columnOrder(model.Planned)]
	if len(planned) != 2 || planned[0].ID != "demo-task-drag" || planned[1].ID != "demo-task-shortcuts" {
		t.Fatalf("unexpected initial planned demo tasks: %+v", planned)
	}
	clickHoverActionOnDemoCard(t, tt, "示例任务卡片 试试把我拖到「进行中」", "示例下移 试试把我拖到「进行中」")
	planned = wb.demoBoard.filteredByStatus[columnOrder(model.Planned)]
	if len(planned) != 2 || planned[0].ID != "demo-task-shortcuts" || planned[1].ID != "demo-task-drag" {
		t.Fatalf("expected step reorder to swap Planned tasks, got %+v", planned)
	}

	// Quick-move card across columns (Planned -> InProgress).
	clickHoverActionOnDemoCard(t, tt, "示例任务卡片 试试把我拖到「进行中」", "示例移至进行中 试试把我拖到「进行中」")
	inProg := wb.demoBoard.filteredByStatus[columnOrder(model.InProgress)]
	if len(inProg) != 2 || !slices.ContainsFunc(inProg, func(task model.Task) bool { return task.ID == "demo-task-drag" }) {
		t.Fatalf("expected demo-task-drag moved to InProgress, got %+v", inProg)
	}

	// Change priority via card priority dropdown.
	if err := tt.Click("切换示例优先级 试试把我拖到「进行中」"); err != nil {
		t.Fatalf("open demo priority menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("紧急"); err != nil {
		t.Fatalf("choose 紧急 priority in demo menu: %v", err)
	}
	tt.Frame()
	if got := wb.demoBoard.taskPriorityByID("demo-task-drag"); got != model.Urgent {
		t.Fatalf("expected demo-task-drag priority updated to urgent, got %q", got)
	}

	// Tag filter and clear.
	if err := tt.Click("筛选示例标签 引导"); err != nil {
		t.Fatalf("click demo tag filter 引导: %v", err)
	}
	tt.Frame()
	totalFiltered := len(wb.demoBoard.filteredByStatus[0]) + len(wb.demoBoard.filteredByStatus[1]) + len(wb.demoBoard.filteredByStatus[2])
	if totalFiltered != 1 || !tt.HasText("试试把我拖到「进行中」") || tt.HasText("退出示例后不会留下任何残留数据") {
		t.Fatalf("demo tag filter mismatch: count=%d", totalFiltered)
	}
	if err := tt.Click("清除示例筛选"); err != nil {
		t.Fatalf("click 清除示例筛选 after tag filter: %v", err)
	}
	tt.Frame()

	// Search filter and clear.
	if err := tt.Click("搜索示例任务"); err != nil {
		t.Fatalf("click 搜索示例任务: %v", err)
	}
	tt.Type("Markdown")
	tt.Frame()
	totalFiltered = len(wb.demoBoard.filteredByStatus[0]) + len(wb.demoBoard.filteredByStatus[1]) + len(wb.demoBoard.filteredByStatus[2])
	if totalFiltered != 1 || !tt.HasText("点开我：体验 Markdown 与子任务") {
		t.Fatalf("demo search filter mismatch: count=%d", totalFiltered)
	}
	if err := tt.Click("清除示例筛选"); err != nil {
		t.Fatalf("click 清除示例筛选 after search: %v", err)
	}
	tt.Frame()

	// Open detail drawer, toggle subtask checkbox, and toggle 预览 / 源码.
	if err := tt.Click("示例任务卡片 点开我：体验 Markdown 与子任务"); err != nil {
		t.Fatalf("open demo task detail drawer: %v", err)
	}
	tt.Frame()
	if !wb.demoBoard.detailOpen() || !tt.HasText("子任务 (1/3)") || !tt.HasText("33%") {
		t.Fatalf("expected demo detail drawer open with 1/3 (33%%), open=%v texts=%v", wb.demoBoard.detailOpen(), tt.Texts())
	}
	if err := tt.Click("勾选示例子任务 勾选这条子任务看看进度条变化"); err != nil {
		t.Fatalf("toggle demo subtask checkbox: %v", err)
	}
	tt.Frame()
	if !tt.HasText("子任务 (2/3)") || !tt.HasText("67%") {
		t.Fatalf("expected subtask progress updated to 2/3 (67%%), got %v", tt.Texts())
	}

	if err := tt.Click("源码"); err != nil {
		t.Fatalf("switch demo markdown to 源码: %v", err)
	}
	tt.Frame()
	if wb.demoBoard.mdMode != 1 || !slices.ContainsFunc(tt.Texts(), func(s string) bool { return strings.Contains(s, "## 任务详情支持完整 Markdown") }) {
		t.Fatalf("expected raw markdown source in 源码 mode, mdMode=%d", wb.demoBoard.mdMode)
	}
	if err := tt.Click("预览"); err != nil {
		t.Fatalf("switch demo markdown back to 预览: %v", err)
	}
	tt.Frame()
	if wb.demoBoard.mdMode != 0 {
		t.Fatalf("expected mdMode == 0 after switching back to 预览, got %d", wb.demoBoard.mdMode)
	}
	if err := tt.Click("关闭示例任务详情"); err != nil {
		t.Fatalf("close demo task detail drawer: %v", err)
	}
	tt.Frame()
	if wb.demoBoard.detailOpen() {
		t.Fatalf("expected demo detail drawer closed")
	}

	// Reset demo restores initial state.
	if err := tt.Click("重置示例"); err != nil {
		t.Fatalf("click 重置示例: %v", err)
	}
	tt.Frame()
	if len(wb.demoBoard.filteredByStatus[columnOrder(model.Planned)]) != 2 ||
		len(wb.demoBoard.filteredByStatus[columnOrder(model.InProgress)]) != 1 ||
		len(wb.demoBoard.filteredByStatus[columnOrder(model.Done)]) != 1 ||
		wb.demoBoard.taskPriorityByID("demo-task-drag") != model.High {
		t.Fatalf("demo reset did not restore initial board state")
	}

	// Exit demo via 退出示例 button.
	if err := tt.Click("退出示例"); err != nil {
		t.Fatalf("click 退出示例: %v", err)
	}
	tt.Frame()
	if wb.isDemoModeActive() || wb.demoMode || wb.navPage != NavFocus {
		t.Fatalf("exit demo via 退出示例 mismatch: active=%v mode=%v page=%q", wb.isDemoModeActive(), wb.demoMode, wb.navPage)
	}

	// Re-enter demo and exit via topbar navigation.
	wb.EnterDemoBoard()
	tt.Frame()
	if !wb.isDemoModeActive() {
		t.Fatalf("expected demo active before topbar exit")
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click topbar 设置 to exit demo: %v", err)
	}
	tt.Frame()
	if wb.isDemoModeActive() || wb.demoMode || wb.navPage != NavSettings {
		t.Fatalf("exit demo via topbar nav mismatch: active=%v mode=%v page=%q", wb.isDemoModeActive(), wb.demoMode, wb.navPage)
	}

	// Verify 100% pure in-memory isolation: 0 records written to SQLite.
	assertEmptyOnboardingDB(t, app)
}

// Programmatic actions and bumpDataEpoch cleanly cancel an active tour and temporary demo mode, stale taskModalOpenEpoch is rejected, and corrupt or future app.onboarding values safely degrade to dismissed.
func TestOnboardingRestoreEpochCancellationAndCorruptDegradationSafety(t *testing.T) {
	ctx := context.Background()

	// 1. Programmatic cancellation (OpenCreateProjectModal, OpenCreateTaskModal, OpenJobCreateModal, SelectProject, bumpDataEpoch).
	app, wb, tt := openTestWorkbenchWithOnboarding(t, t.TempDir(), Host{})
	tt.Frame()
	wb.NextTourStep() // enters temporary demo board
	tt.Frame()
	if !wb.isTourActive() || !wb.tourUsingDemo || !wb.demoMode {
		t.Fatalf("expected active tour with temporary demo before cancellation")
	}
	wb.OpenCreateProjectModal()
	if wb.tourActive || wb.tourUsingDemo || wb.demoMode || !wb.projectModalOpen {
		t.Fatalf("OpenCreateProjectModal did not cleanly cancel tour: tour=%v usingDemo=%v demo=%v modal=%v", wb.tourActive, wb.tourUsingDemo, wb.demoMode, wb.projectModalOpen)
	}
	wb.projectModalOpen = false

	wb.StartTour()
	wb.NextTourStep()
	wb.OpenJobCreateModal()
	if wb.tourActive || wb.tourUsingDemo || wb.demoMode || !wb.jobCreateOpen {
		t.Fatalf("OpenJobCreateModal did not cleanly cancel tour")
	}
	wb.jobCreateOpen = false

	// Stale tourOpenEpoch after bumpDataEpoch exits tour & temporary demo cleanly.
	wb.StartTour()
	wb.NextTourStep()
	tt.Frame()
	wb.bumpDataEpoch()
	if wb.isTourActive() || wb.isDemoModeActive() {
		t.Fatalf("expected tour and demo inactive immediately after bumpDataEpoch")
	}
	tt.Frame()
	if wb.tourActive || wb.demoMode || tt.HasText("欢迎使用 Aion（示例）") {
		t.Fatalf("expected View to cancel stale tour/demo after bumpDataEpoch, tour=%v demo=%v", wb.tourActive, wb.demoMode)
	}

	// Stale taskModalOpenEpoch rejected.
	wb.OpenCreateTaskModal(model.Planned)
	wb.taskModalProjectName = "不应创建的项目"
	wb.taskModalTitle = "不应创建的任务"
	wb.bumpDataEpoch()
	if wb.SubmitTaskModal() {
		t.Fatalf("expected SubmitTaskModal rejected after bumpDataEpoch")
	}
	assertEmptyOnboardingDB(t, app)

	// 2. Corrupt JSON in app.onboarding degrades safely to dismissed (no auto-tour).
	corruptDir := t.TempDir()
	seedApp, err := backend.Open(ctx, backend.Options{DataDir: corruptDir, DisableScheduler: true})
	if err != nil {
		t.Fatalf("open corruptDir app: %v", err)
	}
	if err := seedApp.Settings.SetTheme(ctx, ThemeDark); err != nil {
		t.Fatalf("SetTheme: %v", err)
	}
	if err := seedApp.Close(); err != nil {
		t.Fatalf("close seedApp: %v", err)
	}
	u := store.SQLiteFileURL(filepath.Join(corruptDir, "aion.sqlite"))
	rawDB, err := sql.Open("sqlite", u.String())
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := rawDB.Exec(`INSERT INTO settings(key,value) VALUES('app.onboarding','{corrupt') ON CONFLICT(key) DO UPDATE SET value=excluded.value`); err != nil {
		_ = rawDB.Close()
		t.Fatalf("inject corrupt onboarding json: %v", err)
	}
	_ = rawDB.Close()

	_, wbCorrupt, ttCorrupt := openTestWorkbenchWithOnboarding(t, corruptDir, Host{})
	ttCorrupt.Frame()
	if !wbCorrupt.onboarding.Dismissed || wbCorrupt.isTourActive() || wbCorrupt.themeSetting != ThemeDark {
		t.Fatalf("corrupt onboarding JSON degradation failed: state=%+v tour=%v theme=%q", wbCorrupt.onboarding, wbCorrupt.isTourActive(), wbCorrupt.themeSetting)
	}

	// 3. Unknown higher version (version: 99) degrades safely to dismissed (no auto-tour).
	futureDir := t.TempDir()
	futureApp, err := backend.Open(ctx, backend.Options{DataDir: futureDir, DisableScheduler: true})
	if err != nil {
		t.Fatalf("open futureDir app: %v", err)
	}
	if err := futureApp.Settings.Set(ctx, "app.onboarding", map[string]any{"version": 99, "dismissed": false, "extra": true}); err != nil {
		t.Fatalf("set future onboarding: %v", err)
	}
	if err := futureApp.Close(); err != nil {
		t.Fatalf("close futureApp: %v", err)
	}

	_, wbFuture, ttFuture := openTestWorkbenchWithOnboarding(t, futureDir, Host{})
	ttFuture.Frame()
	if !wbFuture.onboarding.Dismissed || wbFuture.isTourActive() || wbFuture.onboarding.Version != 99 {
		t.Fatalf("future onboarding version degradation failed: state=%+v tour=%v", wbFuture.onboarding, wbFuture.isTourActive())
	}
}

// Narrow 900x700 viewport with ReduceMotion enabled renders every Spotlight Arrow Tour step, zero-project modal, Demo Kanban, and Demo Detail drawer cleanly in both Light and Dark themes without panic or horizontal overflow.
func TestOnboardingNarrowViewportReduceMotionAndThemesRenderSafely(t *testing.T) {
	fixedNow := func() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, time.Local) }
	const viewW, viewH = 900, 700

	for _, theme := range []string{ThemeLight, ThemeDark} {
		t.Run(theme, func(t *testing.T) {
			_, wb, tt := openTestWorkbenchWithOnboarding(t, t.TempDir(), Host{Now: fixedNow})
			tt.SetSize(viewW, viewH)
			tt.SetTitleBar(ui.TitleBar{Height: 38, Left: 78})
			wb.ApplyThemeSetting(theme)

			assertInViewport := func(stage string, labels ...string) {
				t.Helper()
				tt.Frame()
				tt.Advance(250 * time.Millisecond)
				tt.Frame()
				img := tt.Image()
				if img.Bounds().Dx() != viewW || img.Bounds().Dy() != viewH {
					t.Fatalf("%s (%s): unexpected frame size %dx%d", stage, theme, img.Bounds().Dx(), img.Bounds().Dy())
				}
				for _, lbl := range labels {
					r, ok := tt.Find(lbl)
					if !ok {
						t.Fatalf("%s (%s): missing element %q", stage, theme, lbl)
					}
					if r.W <= 0 || r.H <= 0 || r.X < -1 || r.X+r.W > viewW+1 || r.Y < -1 || r.Y+r.H > viewH+1 {
						t.Fatalf("%s (%s): element %q has invalid/overflowing bounds %+v", stage, theme, lbl, r)
					}
				}
			}

			// 1. All 6 Spotlight Arrow Tour steps stay inside 900x700 viewport.
			steps := wb.buildTourSteps()
			for i, step := range steps {
				assertInViewport("tour-"+step.ID, "功能引导 "+step.Title, "跳过引导")
				if i < len(steps)-1 {
					wb.NextTourStep()
				}
			}
			wb.FinishTour(false)
			tt.Frame()

			// 2. Zero-project Create Task modal.
			wb.OpenCreateTaskModal(model.Planned)
			assertInViewport("zero-project-modal", "所属项目 *", "任务标题 *", "创建任务")
			wb.taskModalOpen = false
			tt.Frame()

			// 3. Mock Demo Kanban board.
			wb.EnterDemoBoard()
			assertInViewport("demo-board", "欢迎使用 Aion（示例）", "创建我的项目", "退出示例", "示例任务卡片 试试把我拖到「进行中」")

			// 4. Demo Task Detail drawer.
			wb.demoBoard.selectedTaskID = "demo-task-detail"
			assertInViewport("demo-detail", "示例任务详情", "子任务 (1/3)", "源码")
		})
	}
}
