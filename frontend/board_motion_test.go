package frontend

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"aion/backend/model"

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
