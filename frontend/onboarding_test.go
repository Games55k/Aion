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

// Fresh DB launch lands on NavFocus with Quick Start visible; dismissing persists app.onboarding.dismissed=true and reopening skips the card.
func TestOnboardingFreshLaunchAndDismissPersists(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	app, wb, tt := openTestWorkbench(t, dataDir, Host{})
	tt.Frame()

	if wb.navPage != NavFocus || !wb.onboardingVisible || wb.onboarding.Dismissed {
		t.Fatalf("fresh launch state mismatch: page=%q visible=%v state=%+v", wb.navPage, wb.onboardingVisible, wb.onboarding)
	}
	for _, want := range []string{"快速开始", "新建第一条任务", "查看示例看板"} {
		if !tt.HasText(want) {
			t.Fatalf("expected Quick Start text %q on fresh launch, got %v", want, tt.Texts())
		}
	}

	if err := tt.Click("关闭快速开始引导"); err != nil {
		t.Fatalf("click dismiss onboarding: %v", err)
	}
	tt.Frame()

	if wb.onboardingVisible || !wb.onboarding.Dismissed {
		t.Fatalf("expected onboarding dismissed after click, got visible=%v state=%+v", wb.onboardingVisible, wb.onboarding)
	}
	if tt.HasText("快速开始") {
		t.Fatalf("expected Quick Start card hidden after dismiss")
	}

	persisted, present, err := app.Settings.Onboarding(ctx)
	if err != nil || !present || !persisted.Dismissed || persisted.Version != backend.OnboardingVersion {
		t.Fatalf("unexpected persisted onboarding state: state=%+v present=%v err=%v", persisted, present, err)
	}

	// Reopen a brand-new Workbench on the same database and verify Quick Start stays skipped.
	if err := app.Close(); err != nil {
		t.Fatalf("close first app before reopen: %v", err)
	}
	_, wb2, tt2 := openTestWorkbench(t, dataDir, Host{})
	tt2.Frame()
	if wb2.onboardingVisible || !wb2.onboarding.Dismissed {
		t.Fatalf("expected reopened workbench to skip onboarding, got visible=%v state=%+v", wb2.onboardingVisible, wb2.onboarding)
	}
	if wb2.navPage != NavAllProjects {
		t.Fatalf("expected reopened empty workspace without onboarding to land on NavAllProjects, got %q", wb2.navPage)
	}
	if tt2.HasText("快速开始") {
		t.Fatalf("did not expect Quick Start card visible after reopen")
	}
}

// Existing-user upgrade with no app.onboarding key lands on 今天 once with Quick Start visible while preserving projects, jobs, activeProjectID, lastProjectPage, and hiddenModules.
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

	// Launch upgraded Workbench.
	app, wb, tt := openTestWorkbench(t, dataDir, Host{})
	tt.Frame()

	if wb.navPage != NavFocus || !wb.onboardingVisible {
		t.Fatalf("expected existing-user upgrade to land on NavFocus with Quick Start visible, got page=%q visible=%v", wb.navPage, wb.onboardingVisible)
	}
	if !tt.HasText("快速回顾 Aion 核心操作，随时可打开纯内存示例看板试玩") {
		t.Fatalf("expected existing-workspace Quick Start subtitle, got %v", tt.Texts())
	}
	if !tt.HasText("启用并追踪求职") {
		t.Fatalf("expected hidden job module CTA label 启用并追踪求职, got %v", tt.Texts())
	}
	if wb.activeProjectID != proj1.ID || wb.lastProjectPage != NavProjectBoard {
		t.Fatalf("activeProjectID/lastProjectPage not preserved: active=%q want=%q lastProjectPage=%q", wb.activeProjectID, proj1.ID, wb.lastProjectPage)
	}
	if wb.IsModuleVisible("job_applications") || !wb.IsModuleVisible("projects") {
		t.Fatalf("hiddenModules not preserved: hidden=%+v", wb.hiddenModules)
	}
	if len(wb.activeProjects) != 2 || len(wb.jobApps) != 1 || len(wb.focusTasks) != 1 {
		t.Fatalf("workspace records altered on upgrade: projects=%d jobs=%d tasks=%d", len(wb.activeProjects), len(wb.jobApps), len(wb.focusTasks))
	}

	// Dismissing persists and subsequent launch lands directly on the preserved project board.
	wb.DismissOnboarding()
	if err := app.Close(); err != nil {
		t.Fatalf("close after dismiss: %v", err)
	}
	_, wb2, tt2 := openTestWorkbench(t, dataDir, Host{})
	tt2.Frame()
	if wb2.onboardingVisible || wb2.navPage != NavProjectBoard || wb2.activeProjectID != proj1.ID {
		t.Fatalf("post-dismiss reopen mismatch: visible=%v page=%q active=%q", wb2.onboardingVisible, wb2.navPage, wb2.activeProjectID)
	}
	if wb2.IsModuleVisible("job_applications") || len(wb2.activeProjects) != 2 || len(wb2.jobApps) != 1 {
		t.Fatalf("post-dismiss reopen altered workspace data/modules: jobVis=%v projects=%d jobs=%d", wb2.IsModuleVisible("job_applications"), len(wb2.activeProjects), len(wb2.jobApps))
	}
}

// Unified zero-project task creation across Quick Start, topbar +, and ⌘K validates input without orphan projects, cancels cleanly on Esc, and atomically creates project+task landing on board with detail collapsed.
func TestOnboardingZeroProjectUnifiedTaskCreation(t *testing.T) {
	ctx := context.Background()
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{})
	tt.Frame()

	// 1. Entry point: Quick Start card primary CTA.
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

// Today view contextual empty states handle zero tasks, zero actionable tasks with 查看全部未完成 switch, empty jobs with 新增投递, and OpenJobQuickStart auto-enabling hidden job_applications.
func TestOnboardingFocusEmptyStatesAndJobQuickStart(t *testing.T) {
	ctx := context.Background()
	fixedNow := func() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, time.Local) }
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{Now: fixedNow})
	tt.Frame()

	// 1. Zero tasks empty state hides filter tabs and shows 还没有任务.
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

	// 4. OpenJobQuickStart when job_applications is hidden: 1-click enables it and opens create-job modal.
	wb.SetModuleVisible("job_applications", false)
	wb.OpenQuickStart()
	tt.Frame()
	if wb.IsModuleVisible("job_applications") {
		t.Fatalf("expected job_applications hidden before OpenJobQuickStart")
	}
	if err := tt.Click("启用并追踪求职"); err != nil {
		t.Fatalf("click 启用并追踪求职: %v", err)
	}
	tt.Frame()
	if !wb.IsModuleVisible("job_applications") || !isJobNavPage(wb.navPage) || !wb.jobCreateOpen {
		t.Fatalf("OpenJobQuickStart failed: jobVis=%v page=%q modalOpen=%v", wb.IsModuleVisible("job_applications"), wb.navPage, wb.jobCreateOpen)
	}
	hidden, err := app.Settings.HiddenModules(ctx)
	if err != nil || slices.Contains(hidden, "job_applications") {
		t.Fatalf("expected job_applications persisted visible after OpenJobQuickStart, got hidden=%v err=%v", hidden, err)
	}
}

// Re-entering Quick Start via both ⌘K and Settings navigates to 今天 and re-expands the card without creating DB data or altering module preferences.
func TestOnboardingReentryViaCommandPaletteAndSettings(t *testing.T) {
	ctx := context.Background()
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{})
	tt.Frame()

	wb.SetModuleVisible("job_applications", false)
	wb.DismissOnboarding()
	wb.NavigateTo(NavAllProjects)
	tt.Frame()

	if wb.onboardingVisible || wb.navPage != NavAllProjects {
		t.Fatalf("precondition mismatch: visible=%v page=%q", wb.onboardingVisible, wb.navPage)
	}

	// 1. Re-entry via ⌘K (打开快速开始).
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("打开快速开始")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	if wb.navPage != NavFocus || !wb.onboardingVisible || !tt.HasText("快速开始") {
		t.Fatalf("⌘K re-entry failed: page=%q visible=%v hasText=%v", wb.navPage, wb.onboardingVisible, tt.HasText("快速开始"))
	}
	assertEmptyOnboardingDB(t, app)
	if wb.IsModuleVisible("job_applications") {
		t.Fatalf("⌘K re-entry unexpectedly altered hiddenModules")
	}
	if st, present, err := app.Settings.Onboarding(ctx); err != nil || !present || !st.Dismissed {
		t.Fatalf("⌘K re-entry unexpectedly altered persisted dismissed flag: state=%+v present=%v err=%v", st, present, err)
	}

	// 2. Re-entry via Settings (打开快速开始).
	wb.onboardingVisible = false
	wb.NavigateTo(NavSettings)
	tt.Frame()
	for range 6 {
		tt.Scroll(600, 450, 0, 400)
		tt.Frame()
	}
	if err := tt.Click("打开快速开始"); err != nil {
		t.Fatalf("click Settings 打开快速开始: %v", err)
	}
	tt.Frame()

	if wb.navPage != NavFocus || !wb.onboardingVisible || !tt.HasText("快速开始") {
		t.Fatalf("Settings re-entry failed: page=%q visible=%v hasText=%v", wb.navPage, wb.onboardingVisible, tt.HasText("快速开始"))
	}
	assertEmptyOnboardingDB(t, app)
	if wb.IsModuleVisible("job_applications") {
		t.Fatalf("Settings re-entry unexpectedly altered hiddenModules")
	}
	if st, present, err := app.Settings.Onboarding(ctx); err != nil || !present || !st.Dismissed {
		t.Fatalf("Settings re-entry unexpectedly altered persisted dismissed flag: state=%+v present=%v err=%v", st, present, err)
	}
}

// Mock Demo Kanban supports reorder, cross-column move, priority change, tag/search filtering, detail drawer subtasks & Markdown preview/source toggle, reset, and exit with zero SQLite writes.
func TestOnboardingDemoKanbanInteractionsAndZeroPersistence(t *testing.T) {
	fixedNow := func() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, time.Local) }
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{Now: fixedNow})
	tt.Frame()

	assertEmptyOnboardingDB(t, app)

	// Enter demo mode from Quick Start card.
	if err := tt.Click("查看示例看板"); err != nil {
		t.Fatalf("click 查看示例看板: %v", err)
	}
	tt.Frame()
	if !wb.isDemoModeActive() || wb.demoBoard == nil {
		t.Fatalf("expected demo mode active after clicking 查看示例看板")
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
	if wb.isDemoModeActive() || wb.demoMode || wb.navPage != NavFocus || !wb.onboardingVisible {
		t.Fatalf("exit demo via 退出示例 mismatch: active=%v mode=%v page=%q visible=%v", wb.isDemoModeActive(), wb.demoMode, wb.navPage, wb.onboardingVisible)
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

// Stale taskModalOpenEpoch is rejected after bumpDataEpoch, bumpDataEpoch exits demoMode, and corrupt JSON or unknown higher app.onboarding versions safely degrade to dismissed.
func TestOnboardingRestoreEpochAndCorruptDegradationSafety(t *testing.T) {
	ctx := context.Background()

	// 1. Stale taskModalOpenEpoch rejected and bumpDataEpoch exits demoMode.
	app, wb, tt := openTestWorkbench(t, t.TempDir(), Host{})
	tt.Frame()

	wb.OpenCreateTaskModal(model.Planned)
	wb.taskModalProjectName = "不应创建的项目"
	wb.taskModalTitle = "不应创建的任务"
	wb.bumpDataEpoch()
	if wb.SubmitTaskModal() {
		t.Fatalf("expected SubmitTaskModal rejected after bumpDataEpoch")
	}
	assertEmptyOnboardingDB(t, app)

	wb.taskModalOpen = false
	wb.EnterDemoBoard()
	tt.Frame()
	if !wb.isDemoModeActive() {
		t.Fatalf("expected demo mode active before bumpDataEpoch")
	}
	wb.bumpDataEpoch()
	if wb.isDemoModeActive() {
		t.Fatalf("expected isDemoModeActive == false immediately after bumpDataEpoch")
	}
	tt.Frame()
	if wb.demoMode || tt.HasText("欢迎使用 Aion（示例）") {
		t.Fatalf("expected View to exit demo mode after bumpDataEpoch, demoMode=%v", wb.demoMode)
	}

	// 2. Corrupt JSON in app.onboarding degrades safely to dismissed.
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

	_, wbCorrupt, ttCorrupt := openTestWorkbench(t, corruptDir, Host{})
	ttCorrupt.Frame()
	if !wbCorrupt.onboarding.Dismissed || wbCorrupt.onboardingVisible || wbCorrupt.themeSetting != ThemeDark {
		t.Fatalf("corrupt onboarding JSON degradation failed: state=%+v visible=%v theme=%q", wbCorrupt.onboarding, wbCorrupt.onboardingVisible, wbCorrupt.themeSetting)
	}

	// 3. Unknown higher version (version: 99) degrades safely to dismissed.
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

	_, wbFuture, ttFuture := openTestWorkbench(t, futureDir, Host{})
	ttFuture.Frame()
	if !wbFuture.onboarding.Dismissed || wbFuture.onboardingVisible || wbFuture.onboarding.Version != 99 {
		t.Fatalf("future onboarding version degradation failed: state=%+v visible=%v", wbFuture.onboarding, wbFuture.onboardingVisible)
	}
}

// Narrow 900x700 viewport with ReduceMotion enabled renders Quick Start, zero-project modal, Demo Kanban, and Demo Detail drawer cleanly in both Light and Dark themes without panic or horizontal overflow.
func TestOnboardingNarrowViewportReduceMotionAndThemesRenderSafely(t *testing.T) {
	fixedNow := func() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, time.Local) }
	const viewW, viewH = 900, 700

	for _, theme := range []string{ThemeLight, ThemeDark} {
		t.Run(theme, func(t *testing.T) {
			_, wb, tt := openTestWorkbench(t, t.TempDir(), Host{Now: fixedNow})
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
					if r.W <= 0 || r.H <= 0 || r.X < -1 || r.X+r.W > viewW+1 {
						t.Fatalf("%s (%s): element %q has invalid/overflowing bounds %+v", stage, theme, lbl, r)
					}
				}
			}

			// 1. Today view with Quick Start card.
			assertInViewport("today-quickstart", "快速开始", "新建第一条任务", "查看示例看板", "关闭快速开始引导")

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
