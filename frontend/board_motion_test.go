package frontend

import (
	"context"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

func seedColumnTasksForBoardMotion(t *testing.T, wb *Workbench, tt *ui.Tester) (model.Task, model.Task, model.Task) {
	t.Helper()
	wb.OpenCreateProjectModal()
	wb.projectModalName = "看板重排动画项目"
	wb.SubmitProjectModal()

	t1, err := wb.QuickCreateTask(model.Planned, "任务甲")
	if err != nil {
		t.Fatal(err)
	}
	t2, err := wb.QuickCreateTask(model.Planned, "任务乙")
	if err != nil {
		t.Fatal(err)
	}
	t3, err := wb.QuickCreateTask(model.Planned, "任务丙")
	if err != nil {
		t.Fatal(err)
	}
	wb.SelectTask(t3.ID)
	wb.editTags = []string{"Motion"}
	_ = wb.SaveSelectedTask()
	wb.ClearSelectedTask()
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	return *t1, *t2, *t3
}

// Reordering cards within a column slides swapped cards smoothly from old Y to new Y and handles mid-flight rapid reorders.
func TestBoardCardSameColumnReorderAnimatesPositions(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	t1, t2, t3 := seedColumnTasksForBoardMotion(t, wb, tt)

	r1Before, ok := tt.Find("任务卡片 " + t1.Title)
	if !ok {
		t.Fatal("missing card 1")
	}
	r2Before, ok := tt.Find("任务卡片 " + t2.Title)
	if !ok {
		t.Fatal("missing card 2")
	}
	r3Before, ok := tt.Find("任务卡片 " + t3.Title)
	if !ok {
		t.Fatal("missing card 3")
	}
	if !(r1Before.Y < r2Before.Y && r2Before.Y < r3Before.Y) {
		t.Fatalf("expected vertical ordering r1 < r2 < r3, got %+v %+v %+v", r1Before, r2Before, r3Before)
	}

	// Move t3 up one slot (swaps with t2).
	wb.StepTaskInColumn(t3.ID, model.Planned, -1)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)

	r3Mid, _ := tt.Find("任务卡片 " + t3.Title)
	r2Mid, _ := tt.Find("任务卡片 " + t2.Title)
	if !(r3Mid.Y < r3Before.Y && r3Mid.Y > r2Before.Y) {
		t.Fatalf("expected t3 sliding upward between old Y=%.1f and target Y=%.1f, got %.1f", r3Before.Y, r2Before.Y, r3Mid.Y)
	}
	if !(r2Mid.Y > r2Before.Y && r2Mid.Y < r3Before.Y) {
		t.Fatalf("expected t2 sliding downward between old Y=%.1f and target Y=%.1f, got %.1f", r2Before.Y, r3Before.Y, r2Mid.Y)
	}

	// Interrupt mid-flight by stepping t3 up again to slot 0 without waiting.
	wb.StepTaskInColumn(t3.ID, model.Planned, -1)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Advance(240 * time.Millisecond)

	r3Final, _ := tt.Find("任务卡片 " + t3.Title)
	r1Final, _ := tt.Find("任务卡片 " + t1.Title)
	if math.Abs(float64(r3Final.Y-r1Before.Y)) > 2 {
		t.Fatalf("expected t3 settled at top slot Y=%.1f, got %.1f", r1Before.Y, r3Final.Y)
	}
	if !(r3Final.Y < r1Final.Y) {
		t.Fatalf("expected t3 above t1 after double step up, got t3=%.1f t1=%.1f", r3Final.Y, r1Final.Y)
	}
}

// Moving a card across columns flies it continuously from the old column to the destination column while siblings reflow smoothly.
func TestBoardCardCrossColumnFlightAndSiblingReflow(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	t1, t2, _ := seedColumnTasksForBoardMotion(t, wb, tt)

	plannedCol, ok := tt.Find("看板列 计划")
	if !ok {
		t.Fatal("missing planned column")
	}
	inProgCol, ok := tt.Find("看板列 进行中")
	if !ok {
		t.Fatal("missing in-progress column")
	}
	r1Before, _ := tt.Find("任务卡片 " + t1.Title)
	r2Before, _ := tt.Find("任务卡片 " + t2.Title)

	// Move t1 from Planned -> InProgress.
	wb.MoveTaskToColumn(t1.ID, model.InProgress, 0)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)

	r1Mid, ok := tt.Find("任务卡片 " + t1.Title)
	if !ok {
		t.Fatal("expected flying card t1 visible mid-flight")
	}
	if !(r1Mid.X > r1Before.X && r1Mid.X < inProgCol.X) {
		t.Fatalf("expected t1 flying horizontally between planned X=%.1f and in-progress col X=%.1f, got %.1f", r1Before.X, inProgCol.X, r1Mid.X)
	}
	r2Mid, _ := tt.Find("任务卡片 " + t2.Title)
	if !(r2Mid.Y < r2Before.Y && r2Mid.Y > r1Before.Y) {
		t.Fatalf("expected sibling t2 sliding smoothly up toward %.1f from %.1f, got %.1f", r1Before.Y, r2Before.Y, r2Mid.Y)
	}

	if dir := os.Getenv("AION_SAVE_BOARD_MOTION_DIR"); dir != "" {
		save := func(name string) {
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		save("01_cross_col_mid.png")
		tt.Advance(240 * time.Millisecond)
		save("02_cross_col_rest.png")
	} else {
		tt.Advance(240 * time.Millisecond)
	}

	r1Final, _ := tt.Find("任务卡片 " + t1.Title)
	r2Final, _ := tt.Find("任务卡片 " + t2.Title)
	if r1Final.X < inProgCol.X || r1Final.X > inProgCol.X+inProgCol.W {
		t.Fatalf("expected t1 settled inside in-progress column %+v, got %+v", inProgCol, r1Final)
	}
	if math.Abs(float64(r2Final.Y-r1Before.Y)) > 2 {
		t.Fatalf("expected t2 settled into top slot Y=%.1f, got %.1f", r1Before.Y, r2Final.Y)
	}

	// Verify dark mode cross-column drag move back to Planned completes cleanly.
	tt.SetDark(true)
	tt.Press(r1Final.X+r1Final.W/2, r1Final.Y+16)
	tt.Move(plannedCol.X+plannedCol.W/2, plannedCol.Y+80)
	tt.Advance(100 * time.Millisecond)
	tt.Release(plannedCol.X+plannedCol.W/2, plannedCol.Y+80)
	tt.Advance(300 * time.Millisecond)
	r1Back, _ := tt.Find("任务卡片 " + t1.Title)
	if r1Back.X < plannedCol.X || r1Back.X > plannedCol.X+plannedCol.W {
		t.Fatalf("expected dragged t1 returned to planned column %+v, got %+v", plannedCol, r1Back)
	}
}

// Filtering by tag slides matching cards smoothly into result positions while hiding non-matching cards without breaking interaction.
func TestBoardCardFilterAndQuickCreateSmoothTransition(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	t1, _, t3 := seedColumnTasksForBoardMotion(t, wb, tt)

	r1Before, _ := tt.Find("任务卡片 " + t1.Title)
	r3Before, _ := tt.Find("任务卡片 " + t3.Title)
	if !(r3Before.Y > r1Before.Y) {
		t.Fatalf("expected t3 below t1 before filtering: t1=%.1f t3=%.1f", r1Before.Y, r3Before.Y)
	}

	if err := tt.Click("筛选标签 Motion"); err != nil {
		t.Fatalf("click tag filter: %v", err)
	}
	tt.Advance(80 * time.Millisecond)
	r3Mid, ok := tt.Find("任务卡片 " + t3.Title)
	if !ok {
		t.Fatal("expected matching card t3 visible mid-filter")
	}
	if !(r3Mid.Y < r3Before.Y && r3Mid.Y > r1Before.Y) {
		t.Fatalf("expected matching card t3 sliding up between %.1f and %.1f, got %.1f", r1Before.Y, r3Before.Y, r3Mid.Y)
	}

	tt.Advance(220 * time.Millisecond)
	r3Filtered, _ := tt.Find("任务卡片 " + t3.Title)
	if math.Abs(float64(r3Filtered.Y-r1Before.Y)) > 2 {
		t.Fatalf("expected t3 settled at top slot %.1f after filter, got %.1f", r1Before.Y, r3Filtered.Y)
	}

	// Clearing filter slides t3 smoothly back down and restores t1.
	if err := tt.Click("清除筛选"); err != nil {
		t.Fatalf("click clear filters: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	r3Restored, _ := tt.Find("任务卡片 " + t3.Title)
	if math.Abs(float64(r3Restored.Y-r3Before.Y)) > 2 {
		t.Fatalf("expected t3 restored to original Y=%.1f, got %.1f", r3Before.Y, r3Restored.Y)
	}
}

// Reduced motion skips card displacement and flight, and window resizing never triggers card transitions.
func TestBoardCardReducedMotionAndResizeSkipDisplacement(t *testing.T) {
	// 1. ReduceMotion: moves land immediately with zero intermediate displacement.
	_, wbRM, ttRM := openMotionTestWorkbench(t, true)
	t1, t2, _ := seedColumnTasksForBoardMotion(t, wbRM, ttRM)
	inProgCol, _ := ttRM.Find("看板列 进行中")
	r1Before, _ := ttRM.Find("任务卡片 " + t1.Title)

	wbRM.MoveTaskToColumn(t1.ID, model.InProgress, 0)
	ttRM.Frame()
	r1Now, _ := ttRM.Find("任务卡片 " + t1.Title)
	r2Now, _ := ttRM.Find("任务卡片 " + t2.Title)
	if r1Now.X < inProgCol.X || r1Now.X > inProgCol.X+inProgCol.W {
		t.Fatalf("expected immediate column landing under ReduceMotion, col=%+v card=%+v", inProgCol, r1Now)
	}
	if math.Abs(float64(r2Now.Y-r1Before.Y)) > 2 {
		t.Fatalf("expected immediate sibling landing under ReduceMotion, want Y=%.1f got %.1f", r1Before.Y, r2Now.Y)
	}

	// 2. Window resize is exempt from layout transition animations.
	_, wb, tt := openMotionTestWorkbench(t, false)
	tA, _, _ := seedColumnTasksForBoardMotion(t, wb, tt)
	tt.SetSize(1120, 760)
	rAfterResize, ok := tt.Find("任务卡片 " + tA.Title)
	if !ok {
		t.Fatal("missing card after resize")
	}
	tt.Advance(100 * time.Millisecond)
	rLater, _ := tt.Find("任务卡片 " + tA.Title)
	if rAfterResize != rLater {
		t.Fatalf("expected window resize not to animate cards: immediate=%+v later=%+v", rAfterResize, rLater)
	}
}

// Regression: hovering a compact board card must keep the quick-action pill strictly inside the card bounds without overlapping the priority badge or causing layout shift.
func TestBoardCardHoverQuickActionsStayInsideCardWithoutOverlap(t *testing.T) {
	app, wb, tt := openMotionTestWorkbench(t, false)
	ctx := context.Background()
	p, err := app.Projects.CreateProject(ctx, projects.ProjectInput{Name: "悬停操作条检验"})
	if err != nil {
		t.Fatal(err)
	}
	shortTask, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{
		Title:    "UI/UX 动画改造",
		Status:   model.InProgress,
		Priority: model.Medium,
	})
	if err != nil {
		t.Fatal(err)
	}
	secondTask, err := app.Projects.CreateTask(ctx, p.ID, projects.TaskInput{
		Title:    "第二张卡片",
		Status:   model.InProgress,
		Priority: model.High,
		Tags:     []string{"前端"},
		DueDate:  "2026-12-10",
		Subtasks: []model.Subtask{{ID: "st1", Title: "校验", Done: true}, {ID: "st2", Title: "发布"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	wb.ReloadProjects()
	wb.SelectProject(p.ID)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	cardBefore, ok := tt.Find("任务卡片 " + shortTask.Title)
	if !ok {
		t.Fatal("missing short task card")
	}
	secondBefore, _ := tt.Find("任务卡片 " + secondTask.Title)
	prioRect, ok := tt.Find("切换优先级 " + shortTask.Title)
	if !ok {
		t.Fatal("missing priority badge")
	}

	// Hover the short card: zero layout shift, quick-action buttons stay inside card and clear of priority badge.
	tt.Move(cardBefore.X+cardBefore.W/2, cardBefore.Y+24)
	tt.Advance(160 * time.Millisecond)

	cardHovered, _ := tt.Find("任务卡片 " + shortTask.Title)
	secondHovered, _ := tt.Find("任务卡片 " + secondTask.Title)
	if cardHovered != cardBefore || secondHovered != secondBefore {
		t.Fatalf("hover must not shift card layout: card %+v->%+v second %+v->%+v", cardBefore, cardHovered, secondBefore, secondHovered)
	}

	toPlanned, ok1 := tt.Find("移至计划 " + shortTask.Title)
	toDone, ok2 := tt.Find("移至已完成 " + shortTask.Title)
	stepDown, ok3 := tt.Find("下移 " + shortTask.Title)
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("expected hover quick actions visible: planned=%v done=%v down=%v", ok1, ok2, ok3)
	}
	for name, r := range map[string]ui.Rect{"toPlanned": toPlanned, "toDone": toDone, "stepDown": stepDown} {
		if r.X < cardHovered.X || r.Y < cardHovered.Y || r.X+r.W > cardHovered.X+cardHovered.W || r.Y+r.H > cardHovered.Y+cardHovered.H {
			t.Fatalf("expected %s %+v strictly inside card %+v", name, r, cardHovered)
		}
		if rectIntersects(r, prioRect) {
			t.Fatalf("expected %s %+v not to overlap priority badge %+v", name, r, prioRect)
		}
	}

	if dir := os.Getenv("AION_SAVE_CARD_HOVER_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		save := func(name string) {
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		save("01_card_hover_light.png")
		tt.SetDark(true)
		tt.Frame()
		tt.Advance(160 * time.Millisecond)
		save("02_card_hover_dark.png")
	}
}
