package frontend

import (
	"context"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"aion/backend/backup"
	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

func saveListFrameIfRequested(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("AION_SAVE_LIST_MOTION_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode %s: %v", name, err)
	}
}

// Reordering, deleting, and interrupting subtasks and tags smoothly FLIP-translates sibling items without layout jumps.
func TestSubtaskAndTagListReflowAndRapidInterrupt(t *testing.T) {
	app, wb, tt := openMotionTestWorkbench(t, false)
	ctx := context.Background()
	p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "列表重排项目"})
	if err != nil {
		t.Fatal(err)
	}
	task, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{
		Title:  "带子任务与标签的任务",
		Status: model.InProgress,
		Tags:   []string{"前端", "动画"},
		Subtasks: []model.Subtask{
			{ID: "s1", Title: "第一项子任务"},
			{ID: "s2", Title: "第二项子任务"},
			{ID: "s3", Title: "第三项子任务"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	wb.ReloadProjects()
	wb.SelectProject(p.ID)
	wb.SelectTask(task.ID)
	tt.Frame()
	tt.Advance(340 * time.Millisecond)

	s1Before, ok1 := tt.Find("勾选子任务 第一项子任务")
	s2Before, ok2 := tt.Find("勾选子任务 第二项子任务")
	s3Before, ok3 := tt.Find("勾选子任务 第三项子任务")
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("expected all 3 subtasks visible, ok=(%v,%v,%v)", ok1, ok2, ok3)
	}
	if !(s1Before.Y < s2Before.Y && s2Before.Y < s3Before.Y) {
		t.Fatalf("expected vertical ordering s1<s2<s3, got %.1f, %.1f, %.1f", s1Before.Y, s2Before.Y, s3Before.Y)
	}

	// Swap s1 down: s1 moves downward and s2 moves upward smoothly mid-flight.
	if err := tt.Click("下移子任务 第一项子任务"); err != nil {
		t.Fatalf("click move down: %v", err)
	}
	tt.Advance(80 * time.Millisecond)
	s1Mid, _ := tt.Find("勾选子任务 第一项子任务")
	s2Mid, _ := tt.Find("勾选子任务 第二项子任务")
	saveListFrameIfRequested(t, tt, "01_subtask_swap_mid.png")
	if !(s1Mid.Y > s1Before.Y+1 && s1Mid.Y < s2Before.Y-1) {
		t.Fatalf("expected s1 gliding down between %.1f and %.1f, got %.1f", s1Before.Y, s2Before.Y, s1Mid.Y)
	}
	if !(s2Mid.Y < s2Before.Y-1 && s2Mid.Y > s1Before.Y+1) {
		t.Fatalf("expected s2 gliding up between %.1f and %.1f, got %.1f", s1Before.Y, s2Before.Y, s2Mid.Y)
	}

	// Mid-flight rapid reverse swap (interrupt): s1 moves back up without jumping or panicking.
	if err := tt.Click("上移子任务 第一项子任务"); err != nil {
		t.Fatalf("click rapid reverse up: %v", err)
	}
	tt.Advance(240 * time.Millisecond)
	s1Restored, _ := tt.Find("勾选子任务 第一项子任务")
	if math.Abs(float64(s1Restored.Y-s1Before.Y)) > 1 {
		t.Fatalf("expected s1 restored cleanly to %.1f, got %.1f", s1Before.Y, s1Restored.Y)
	}

	// Delete middle subtask s2: s3 glides smoothly upward relative to s1 into s2's slot.
	gapS2 := s2Before.Y - s1Before.Y
	gapS3 := s3Before.Y - s1Before.Y
	if err := tt.Click("删除子任务 第二项子任务"); err != nil {
		t.Fatalf("click delete s2: %v", err)
	}
	tt.Advance(80 * time.Millisecond)
	s1DelMid, _ := tt.Find("勾选子任务 第一项子任务")
	s3Mid, _ := tt.Find("勾选子任务 第三项子任务")
	gapMid := s3Mid.Y - s1DelMid.Y
	if !(gapMid < gapS3-1 && gapMid > gapS2+1) {
		t.Fatalf("expected s3 gliding up toward s1 (gap between %.1f and %.1f), got %.1f", gapS2, gapS3, gapMid)
	}
	tt.Advance(160 * time.Millisecond)
	s1DelEnd, _ := tt.Find("勾选子任务 第一项子任务")
	s3End, _ := tt.Find("勾选子任务 第三项子任务")
	gapEnd := s3End.Y - s1DelEnd.Y
	if math.Abs(float64(gapEnd-gapS2)) > 1 {
		t.Fatalf("expected s3 settled at s2's relative slot %.1f, got %.1f", gapS2, gapEnd)
	}

	// Remove first tag chip: second tag chip glides smoothly left.
	tag1Before, okT1 := tt.Find("移除标签 前端")
	tag2Before, okT2 := tt.Find("移除标签 动画")
	if !okT1 || !okT2 || !(tag2Before.X > tag1Before.X) {
		t.Fatalf("expected tag2 right of tag1: tag1=%+v tag2=%+v", tag1Before, tag2Before)
	}
	if err := tt.Click("移除标签 前端"); err != nil {
		t.Fatalf("click remove tag: %v", err)
	}
	tt.Advance(70 * time.Millisecond)
	tag2Mid, _ := tt.Find("移除标签 动画")
	if !(tag2Mid.X < tag2Before.X-1 && tag2Mid.X > tag1Before.X+1) {
		t.Fatalf("expected tag2 gliding left between %.1f and %.1f, got %.1f", tag1Before.X, tag2Before.X, tag2Mid.X)
	}
	tt.Advance(150 * time.Millisecond)
	tag2End, _ := tt.Find("移除标签 动画")
	if math.Abs(float64(tag2End.X-tag1Before.X)) > 2 {
		t.Fatalf("expected tag2 settled near tag1 X %.1f, got %.1f", tag1Before.X, tag2End.X)
	}

	// Drain async task saves before returning.
	wb.WaitForTasks()
}

// Completing a focus task or restoring a trash item smoothly slides remaining rows upward into freed slots.
func TestFocusStreamAndTrashListReflow(t *testing.T) {
	app, wb, tt := openMotionTestWorkbench(t, false)
	ctx := context.Background()
	p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "聚焦与回收站项目"})
	if err != nil {
		t.Fatal(err)
	}
	t1, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{Title: "聚焦任务甲", Status: model.InProgress, Priority: model.High})
	if err != nil {
		t.Fatal(err)
	}
	t2, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{Title: "聚焦任务乙", Status: model.InProgress, Priority: model.Medium})
	if err != nil {
		t.Fatal(err)
	}
	t3, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{Title: "聚焦任务丙", Status: model.InProgress, Priority: model.Low})
	if err != nil {
		t.Fatal(err)
	}
	wb.ReloadProjects()
	wb.NavigateTo(NavFocus)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	r1Before, ok1 := tt.Find("打开聚焦任务 聚焦任务甲")
	r2Before, ok2 := tt.Find("打开聚焦任务 聚焦任务乙")
	if !ok1 || !ok2 || !(r2Before.Y > r1Before.Y) {
		t.Fatalf("expected focus task 2 below task 1: r1=%+v r2=%+v", r1Before, r2Before)
	}

	if err := tt.Click("完成任务 聚焦任务甲"); err != nil {
		t.Fatalf("click complete task 1: %v", err)
	}
	wb.WaitForTasks()
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	r2Mid, ok := tt.Find("打开聚焦任务 聚焦任务乙")
	if !ok {
		t.Fatal("expected focus task 2 visible mid-reflow")
	}
	if !(r2Mid.Y < r2Before.Y-1 && r2Mid.Y > r1Before.Y+1) {
		t.Fatalf("expected focus task 2 gliding upward between %.1f and %.1f, got %.1f", r1Before.Y, r2Before.Y, r2Mid.Y)
	}
	tt.Advance(180 * time.Millisecond)
	r2End, _ := tt.Find("打开聚焦任务 聚焦任务乙")
	if math.Abs(float64(r2End.Y-r1Before.Y)) > 1 {
		t.Fatalf("expected focus task 2 settled at slot 0 %.1f, got %.1f", r1Before.Y, r2End.Y)
	}

	// Move t1, t2, t3 to trash and verify smooth row reflow on restore.
	for _, id := range []string{t1.ID, t2.ID, t3.ID} {
		if err := app.Projects.DeleteTask(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	wb.NavigateTo(NavTrash)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	if len(wb.trashItems) < 3 {
		t.Fatalf("expected 3 trash items, got %d", len(wb.trashItems))
	}
	firstTrash := wb.trashItems[0]
	secondTrash := wb.trashItems[1]
	tr1Before, okT1 := tt.Find("恢复 " + firstTrash.Name)
	tr2Before, okT2 := tt.Find("恢复 " + secondTrash.Name)
	if !okT1 || !okT2 || !(tr2Before.Y > tr1Before.Y) {
		t.Fatalf("expected second trash row below first: r1=%+v r2=%+v", tr1Before, tr2Before)
	}

	if err := tt.Click("恢复 " + firstTrash.Name); err != nil {
		t.Fatalf("click restore first trash item: %v", err)
	}
	wb.WaitForTasks()
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tr2Mid, ok := tt.Find("恢复 " + secondTrash.Name)
	if !ok {
		t.Fatal("expected second trash row visible mid-reflow")
	}
	if !(tr2Mid.Y < tr2Before.Y-1 && tr2Mid.Y > tr1Before.Y+1) {
		t.Fatalf("expected second trash row gliding upward between %.1f and %.1f, got %.1f", tr1Before.Y, tr2Before.Y, tr2Mid.Y)
	}
	tt.Advance(180 * time.Millisecond)
	tr2End, _ := tt.Find("恢复 " + secondTrash.Name)
	if math.Abs(float64(tr2End.Y-tr1Before.Y)) > 1 {
		t.Fatalf("expected second trash row settled at %.1f, got %.1f", tr1Before.Y, tr2End.Y)
	}
}

// Job timeline sort toggles glide events smoothly, and both the backfill form and settings backup history collapse/expand smoothly while shifting sibling content below.
func TestTimelineSortBackfillAndSettingsCollapsibleMotion(t *testing.T) {
	app, wb, tt := openMotionTestWorkbench(t, false)
	ctx := context.Background()
	created, err := app.JobApplications.Create(ctx, jobapplications.CreateInput{
		CompanyName:  "时间线动画公司",
		PositionName: "架构师",
		Stage:        model.JobStageInterview1,
		AppliedDate:  "2026-03-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.JobApplications.AddNoteEvent(ctx, jobapplications.AddNoteInput{
		ApplicationID: created.ID,
		Note:          "一面反馈很好",
		OccurredDate:  "2026-03-05",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.JobApplications.AddNoteEvent(ctx, jobapplications.AddNoteInput{
		ApplicationID: created.ID,
		Note:          "约了终面时间",
		OccurredDate:  "2026-03-10",
	}); err != nil {
		t.Fatal(err)
	}
	wb.ReloadJobApplications()
	wb.SwitchModule("job_applications")
	wb.SelectJobApplication(created.ID)
	tt.Frame()
	tt.Advance(340 * time.Millisecond)

	if len(wb.detailJobEvents) < 3 {
		t.Fatalf("expected >=3 timeline events, got %d", len(wb.detailJobEvents))
	}
	oldestEv := wb.detailJobEvents[0]
	newestEv := wb.detailJobEvents[len(wb.detailJobEvents)-1]
	oldestLabel := "编辑时间线备注 " + oldestEv.ID
	newestLabel := "编辑时间线备注 " + newestEv.ID

	newestBefore, okN := tt.Find(newestLabel)
	oldestBefore, okO := tt.Find(oldestLabel)
	if !okN || !okO || !(newestBefore.Y < oldestBefore.Y) {
		t.Fatalf("expected newest event above oldest in desc mode: newest=%+v oldest=%+v", newestBefore, oldestBefore)
	}

	// Toggle sort desc -> asc: newest glides down and oldest glides up.
	if err := tt.Click("切换时间线排序"); err != nil {
		t.Fatalf("click toggle timeline sort: %v", err)
	}
	tt.Advance(80 * time.Millisecond)
	newestMid, _ := tt.Find(newestLabel)
	oldestMid, _ := tt.Find(oldestLabel)
	saveListFrameIfRequested(t, tt, "02_timeline_sort_mid.png")
	if !(newestMid.Y > newestBefore.Y+1 && newestMid.Y < oldestBefore.Y-1) {
		t.Fatalf("expected newest event gliding down between %.1f and %.1f, got %.1f", newestBefore.Y, oldestBefore.Y, newestMid.Y)
	}
	if !(oldestMid.Y < oldestBefore.Y-1 && oldestMid.Y > newestBefore.Y+1) {
		t.Fatalf("expected oldest event gliding up between %.1f and %.1f, got %.1f", newestBefore.Y, oldestBefore.Y, oldestMid.Y)
	}
	tt.Advance(180 * time.Millisecond)
	oldestAsc, _ := tt.Find(oldestLabel)

	// Toggle collapsible backfill panel open: timeline list below glides downward smoothly.
	if err := tt.Click("切换补录历史节点"); err != nil {
		t.Fatalf("click expand backfill: %v", err)
	}
	tt.Advance(80 * time.Millisecond)
	oldestShiftMid, _ := tt.Find(oldestLabel)
	saveListFrameIfRequested(t, tt, "03_backfill_expand_mid.png")
	tt.Advance(180 * time.Millisecond)
	oldestExpanded, _ := tt.Find(oldestLabel)
	if !(oldestExpanded.Y > oldestAsc.Y+30) {
		t.Fatalf("expected timeline pushed down after backfill expanded: asc=%.1f expanded=%.1f", oldestAsc.Y, oldestExpanded.Y)
	}
	if !(oldestShiftMid.Y > oldestAsc.Y+1 && oldestShiftMid.Y < oldestExpanded.Y-1) {
		t.Fatalf("expected timeline gliding down mid-expand between %.1f and %.1f, got %.1f", oldestAsc.Y, oldestExpanded.Y, oldestShiftMid.Y)
	}

	// Collapse backfill panel back: timeline returns cleanly to its original Y.
	if err := tt.Click("切换补录历史节点"); err != nil {
		t.Fatalf("click collapse backfill: %v", err)
	}
	tt.Advance(260 * time.Millisecond)
	oldestCollapsed, _ := tt.Find(oldestLabel)
	if math.Abs(float64(oldestCollapsed.Y-oldestAsc.Y)) > 1 {
		t.Fatalf("expected timeline returned to %.1f after backfill collapsed, got %.1f", oldestAsc.Y, oldestCollapsed.Y)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(260 * time.Millisecond)

	// Settings page: expanding/collapsing backup history smoothly shifts the manual backup card below.
	wb.OpenSettings()
	wb.WaitForTasks()
	now := time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC)
	wb.managedBackups = []backup.ManagedBackup{
		{Path: filepath.Join(t.TempDir(), "aion-auto-20260315-100000.zip"), Kind: "auto", CreatedAt: now},
		{Path: filepath.Join(t.TempDir(), "aion-safety-20260314-090000.zip"), Kind: "safety", CreatedAt: now.Add(-24 * time.Hour)},
	}
	wb.backupHistoryExpanded = false
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	exportBtnBefore, okExp := tt.Find("导出完整备份 (.zip)")
	if !okExp {
		t.Fatal("expected manual export button visible in settings")
	}

	if err := tt.Click("切换历史备份记录"); err != nil {
		t.Fatalf("click expand backup history: %v", err)
	}
	tt.Advance(80 * time.Millisecond)
	exportBtnMid, _ := tt.Find("导出完整备份 (.zip)")
	saveListFrameIfRequested(t, tt, "04_settings_backup_expand_mid.png")
	tt.Advance(180 * time.Millisecond)
	exportBtnExpanded, _ := tt.Find("导出完整备份 (.zip)")
	if !(exportBtnExpanded.Y > exportBtnBefore.Y+40) {
		t.Fatalf("expected manual backup card shifted down when history expanded: before=%.1f expanded=%.1f", exportBtnBefore.Y, exportBtnExpanded.Y)
	}
	if !(exportBtnMid.Y > exportBtnBefore.Y+1 && exportBtnMid.Y < exportBtnExpanded.Y-1) {
		t.Fatalf("expected manual backup card gliding down mid-expand between %.1f and %.1f, got %.1f", exportBtnBefore.Y, exportBtnExpanded.Y, exportBtnMid.Y)
	}

	// Dark mode collapse restores exact resting Y.
	tt.SetDark(true)
	tt.Frame()
	if err := tt.Click("切换历史备份记录"); err != nil {
		t.Fatalf("click collapse backup history: %v", err)
	}
	tt.Advance(260 * time.Millisecond)
	exportBtnCollapsed, _ := tt.Find("导出完整备份 (.zip)")
	if math.Abs(float64(exportBtnCollapsed.Y-exportBtnBefore.Y)) > 1 {
		t.Fatalf("expected manual backup card restored to %.1f after collapse, got %.1f", exportBtnBefore.Y, exportBtnCollapsed.Y)
	}
}

// Under ReduceMotion, list reorders and collapsible panels remove displacement while preserving 150ms fade transitions.
func TestListAndCollapsibleReducedMotionNoDisplacement(t *testing.T) {
	app, wb, tt := openMotionTestWorkbench(t, true)
	ctx := context.Background()
	p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "减弱动态列表项目"})
	if err != nil {
		t.Fatal(err)
	}
	task, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{
		Title:  "减弱动态子任务",
		Status: model.InProgress,
		Subtasks: []model.Subtask{
			{ID: "rm1", Title: "子项一"},
			{ID: "rm2", Title: "子项二"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	wb.ReloadProjects()
	wb.SelectProject(p.ID)
	wb.SelectTask(task.ID)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)

	r1Before, _ := tt.Find("勾选子任务 子项一")
	r2Before, _ := tt.Find("勾选子任务 子项二")

	if err := tt.Click("下移子任务 子项一"); err != nil {
		t.Fatalf("click move down under ReduceMotion: %v", err)
	}
	// At t=0 under ReduceMotion, coordinates switch immediately with zero mid-flight displacement.
	r1After, _ := tt.Find("勾选子任务 子项一")
	r2After, _ := tt.Find("勾选子任务 子项二")
	if math.Abs(float64(r1After.Y-r2Before.Y)) > 0.5 || math.Abs(float64(r2After.Y-r1Before.Y)) > 0.5 {
		t.Fatalf("expected zero displacement lag under ReduceMotion: r1=%.1f (want %.1f) r2=%.1f (want %.1f)",
			r1After.Y, r2Before.Y, r2After.Y, r1Before.Y)
	}

	// Collapsible backup history under ReduceMotion: lower card lands immediately with zero displacement while history panel fades in over 150ms.
	tt.Key(0, ui.KeyEscape)
	tt.Advance(200 * time.Millisecond)
	wb.OpenSettings()
	wb.WaitForTasks()
	wb.managedBackups = []backup.ManagedBackup{
		{Path: filepath.Join(t.TempDir(), "aion-auto-rm.zip"), Kind: "auto", CreatedAt: time.Now().UTC()},
	}
	wb.backupHistoryExpanded = false
	tt.Frame()
	tt.Advance(200 * time.Millisecond)

	expBefore, _ := tt.Find("导出完整备份 (.zip)")
	if err := tt.Click("切换历史备份记录"); err != nil {
		t.Fatalf("expand backup history under ReduceMotion: %v", err)
	}
	expAt0, _ := tt.Find("导出完整备份 (.zip)")
	tt.Advance(200 * time.Millisecond)
	expSettled, _ := tt.Find("导出完整备份 (.zip)")
	if !(expSettled.Y > expBefore.Y+20) {
		t.Fatalf("expected settings card shifted down when expanded: before=%.1f settled=%.1f", expBefore.Y, expSettled.Y)
	}
	if math.Abs(float64(expAt0.Y-expSettled.Y)) > 0.5 {
		t.Fatalf("expected zero displacement lag on settings card under ReduceMotion: t0=%.1f settled=%.1f", expAt0.Y, expSettled.Y)
	}
	wb.WaitForTasks()
}
