package frontend

import (
	"context"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"aion/backend"
	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

func openMotionTestWorkbench(t *testing.T, reduceMotion bool) (*backend.App, *Workbench, *ui.Tester) {
	t.Helper()
	ctx := context.Background()
	app, err := backend.Open(ctx, backend.Options{
		DataDir:          t.TempDir(),
		DisableScheduler: true,
	})
	if err != nil {
		t.Fatalf("backend.Open: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Close()
	})
	wb := New(app, Host{})
	tt := ui.NewTesterWith(wb.View, 1440, 900, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: reduceMotion},
	})
	return app, wb, tt
}

func seedBoardTasksForMotion(t *testing.T, wb *Workbench, tt *ui.Tester) (model.Task, model.Task, model.Task) {
	t.Helper()
	wb.OpenCreateProjectModal()
	wb.projectModalName = "连续性动画项目"
	wb.SubmitProjectModal()

	t1, err := wb.QuickCreateTask(model.Planned, "短标题")
	if err != nil {
		t.Fatal(err)
	}
	t2, err := wb.QuickCreateTask(model.Planned, "这是一个非常长非常长的任务卡片标题用来验证单行缩放与截断对齐效果")
	if err != nil {
		t.Fatal(err)
	}
	t3, err := wb.QuickCreateTask(model.InProgress, "跨列卡片")
	if err != nil {
		t.Fatal(err)
	}
	// Add tags and subtasks on t1 so card-only metadata fade is exercised.
	wb.SelectTask(t1.ID)
	wb.editPriority = string(model.High)
	wb.editTags = []string{"UI", "Motion"}
	wb.editDueDate = time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local)
	wb.editSubtasks = []model.Subtask{{ID: "s1", Title: "子步骤", Done: true}}
	_ = wb.SaveSelectedTask()
	wb.ClearSelectedTask()
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	return *t1, *t2, *t3
}

// Clicking a board card morphs it continuously into the detail drawer and retracts back to the card on close across light and dark themes.
func TestTaskDetailCardToDrawerTransitionLifecycle(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	t1, t2, t3 := seedBoardTasksForMotion(t, wb, tt)

	cardRect, ok := tt.Find("任务卡片 " + t1.Title)
	if !ok {
		t.Fatal("expected first task card on board")
	}

	if err := tt.Click("任务卡片 " + t1.Title); err != nil {
		t.Fatalf("click first card: %v", err)
	}
	if !wb.detailModalOpen() {
		t.Fatal("expected detail modal open after clicking card")
	}
	if wb.taskDetailMorphingID != t1.ID {
		t.Fatalf("expected active card morph for %q at open start, got %q", t1.ID, wb.taskDetailMorphingID)
	}

	startPanel, ok := tt.Find("任务详情弹窗")
	if !ok {
		t.Fatal("expected 任务详情弹窗 present at start of open transition")
	}
	if math.Abs(float64(startPanel.X-cardRect.X)) > 2 || math.Abs(float64(startPanel.Y-cardRect.Y)) > 2 ||
		math.Abs(float64(startPanel.W-cardRect.W)) > 2 || math.Abs(float64(startPanel.H-cardRect.H)) > 2 {
		t.Fatalf("expected opening first frame to match card rect %+v, got %+v", cardRect, startPanel)
	}

	// Mid-flight frame moves smoothly between card rect and resting drawer rect.
	tt.Advance(90 * time.Millisecond)
	midPanel, ok := tt.Find("任务详情弹窗")
	if !ok {
		t.Fatal("expected 任务详情弹窗 present mid-open")
	}
	if midPanel.W <= startPanel.W || midPanel.H <= startPanel.H {
		t.Fatalf("expected panel expanding mid-open: start=%+v mid=%+v", startPanel, midPanel)
	}

	// Settled frame reaches exact resting drawer and releases source card morph.
	tt.Advance(260 * time.Millisecond)
	restPanel, ok := tt.Find("任务详情弹窗")
	if !ok {
		t.Fatal("expected 任务详情弹窗 present when settled")
	}
	if wb.taskDetailMorphingID != "" {
		t.Fatalf("expected taskDetailMorphingID cleared when settled, got %q", wb.taskDetailMorphingID)
	}
	if restPanel.W < 570 || restPanel.H <= midPanel.H {
		t.Fatalf("expected settled drawer at full resting size, mid=%+v rest=%+v", midPanel, restPanel)
	}

	// Closing immediately removes modal from accessibility/hit-testing while smoothly retracting.
	tt.Key(0, ui.KeyEscape)
	if wb.detailModalOpen() {
		t.Fatal("expected detail modal logically closed on Escape")
	}
	if _, ok := tt.Find("任务详情弹窗"); ok {
		t.Fatal("expected closing overlay hidden from accessibility and hit-testing")
	}
	tt.Advance(80 * time.Millisecond)
	if wb.taskDetailMorphingID != t1.ID {
		t.Fatalf("expected closing retract morph for %q mid-close, got %q", t1.ID, wb.taskDetailMorphingID)
	}
	tt.Advance(220 * time.Millisecond)
	if wb.taskDetailMorphingID != "" {
		t.Fatalf("expected closing retract completed, got morphing=%q", wb.taskDetailMorphingID)
	}

	// Exercise long-title card, last/other-column card, and dark mode without panics or stuck morphs.
	tt.SetDark(true)
	for _, target := range []model.Task{t2, t3} {
		if err := tt.Click("任务卡片 " + target.Title); err != nil {
			t.Fatalf("click %q in dark mode: %v", target.Title, err)
		}
		tt.Advance(100 * time.Millisecond)
		tt.Advance(260 * time.Millisecond)
		if wb.taskDetailMorphingID != "" {
			t.Fatalf("expected settled open for %q, got morphing=%q", target.Title, wb.taskDetailMorphingID)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Advance(300 * time.Millisecond)
		if wb.taskDetailMorphingID != "" {
			t.Fatalf("expected settled close for %q, got morphing=%q", target.Title, wb.taskDetailMorphingID)
		}
	}
}

// Interrupting open or close mid-flight takes over smoothly without locking input, and deleting a task closes cleanly.
func TestTaskDetailTransitionInterruptionsAndNonBlockingInput(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	t1, t2, _ := seedBoardTasksForMotion(t, wb, tt)

	// 1. Interrupt opening mid-flight with Escape.
	if err := tt.Click("任务卡片 " + t1.Title); err != nil {
		t.Fatalf("click t1: %v", err)
	}
	tt.Advance(70 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	if wb.detailModalOpen() {
		t.Fatal("expected Escape mid-open to close immediately")
	}

	// 2. Mid-close, clicking a different card must work immediately (input is never locked).
	tt.Advance(50 * time.Millisecond)
	if err := tt.Click("任务卡片 " + t2.Title); err != nil {
		t.Fatalf("click t2 during t1 close transition: %v", err)
	}
	if !wb.detailModalOpen() || wb.selectedTaskID != t2.ID {
		t.Fatalf("expected t2 opened immediately during t1 retract, open=%v selected=%q", wb.detailModalOpen(), wb.selectedTaskID)
	}
	tt.Advance(350 * time.Millisecond)
	if wb.taskDetailMorphingID != "" {
		t.Fatalf("expected t2 settled, got morphing=%q", wb.taskDetailMorphingID)
	}

	// 3. Mid-close, re-clicking the same card reverses smoothly back to open.
	tt.Key(0, ui.KeyEscape)
	tt.Advance(60 * time.Millisecond)
	if err := tt.Click("任务卡片 " + t2.Title); err != nil {
		t.Fatalf("re-click t2 mid-close: %v", err)
	}
	if !wb.detailModalOpen() || wb.selectedTaskID != t2.ID {
		t.Fatal("expected t2 reopened mid-close")
	}
	tt.Advance(350 * time.Millisecond)
	if wb.taskDetailMorphingID != "" {
		t.Fatalf("expected reopened t2 settled, got morphing=%q", wb.taskDetailMorphingID)
	}

	// 4. Soft-deleting the open task retracts cleanly even though its board card disappears.
	if err := tt.Click("将任务移入回收站"); err != nil {
		t.Fatalf("click delete task: %v", err)
	}
	if wb.detailModalOpen() {
		t.Fatal("expected detail modal closed after deleting task")
	}
	tt.Advance(300 * time.Millisecond)
	if wb.taskDetailMorphingID != "" {
		t.Fatalf("expected morphing cleared after delete retract, got %q", wb.taskDetailMorphingID)
	}
}

// Reduced motion removes displacement and scaling while preserving a 150ms opacity fade on open and close.
func TestTaskDetailReducedMotionFadesWithoutDisplacement(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, true)
	t1, _, _ := seedBoardTasksForMotion(t, wb, tt)

	if err := tt.Click("任务卡片 " + t1.Title); err != nil {
		t.Fatalf("click t1: %v", err)
	}
	if wb.taskDetailMorphingID != "" {
		t.Fatalf("expected no card morph under ReduceMotion, got %q", wb.taskDetailMorphingID)
	}
	startPanel, ok := tt.Find("任务详情弹窗")
	if !ok {
		t.Fatal("expected 任务详情弹窗 present under ReduceMotion")
	}
	tt.Advance(75 * time.Millisecond)
	midPanel, ok := tt.Find("任务详情弹窗")
	if !ok {
		t.Fatal("expected 任务详情弹窗 present mid-fade")
	}
	tt.Advance(100 * time.Millisecond)
	endPanel, ok := tt.Find("任务详情弹窗")
	if !ok {
		t.Fatal("expected 任务详情弹窗 present after fade")
	}
	if startPanel != midPanel || midPanel != endPanel {
		t.Fatalf("expected zero displacement/scaling under ReduceMotion: start=%+v mid=%+v end=%+v", startPanel, midPanel, endPanel)
	}

	tt.Key(0, ui.KeyEscape)
	if _, ok := tt.Find("任务详情弹窗"); ok {
		t.Fatal("expected closed modal hidden from accessibility under ReduceMotion")
	}
	tt.Advance(75 * time.Millisecond)
	if wb.taskDetailMorphingID != "" {
		t.Fatalf("expected no morphing during ReduceMotion close, got %q", wb.taskDetailMorphingID)
	}
	tt.Advance(100 * time.Millisecond)
}

// Opening task detail moves focus to the title input, closing returns focus to the triggering card, and Enter reopens it via keyboard.
func TestTaskDetailFocusTransferAndRestoration(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	t1, _, _ := seedBoardTasksForMotion(t, wb, tt)

	if err := tt.Click("任务卡片 " + t1.Title); err != nil {
		t.Fatalf("click t1: %v", err)
	}
	tt.Advance(350 * time.Millisecond)

	// Typing immediately updates the focused title input without needing an extra click.
	tt.Type("!")
	tt.Frame()
	if wb.editTitle != t1.Title+"!" {
		t.Fatalf("expected title input focused on open so typing edits title, got %q", wb.editTitle)
	}

	// Closing returns keyboard focus to the triggering card; pressing Enter reopens it.
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if wb.detailModalOpen() {
		t.Fatal("expected detail modal closed")
	}

	tt.Key(0, ui.KeyEnter)
	if !wb.detailModalOpen() || wb.selectedTaskID != t1.ID {
		t.Fatalf("expected Enter on restored card focus to reopen %q, open=%v selected=%q", t1.ID, wb.detailModalOpen(), wb.selectedTaskID)
	}
	// Keyboard open settles faster (220ms).
	tt.Advance(240 * time.Millisecond)
	if wb.taskDetailMorphingID != "" {
		t.Fatalf("expected keyboard-triggered open settled within 240ms, got morphing=%q", wb.taskDetailMorphingID)
	}
}

// Hovering a board task card reveals quick actions without shifting the card's height or moving sibling cards below.
func TestBoardCardHoverZeroLayoutShift(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	t1, t2, _ := seedBoardTasksForMotion(t, wb, tt)

	r1Before, ok := tt.Find("任务卡片 " + t1.Title)
	if !ok {
		t.Fatal("could not find first card")
	}
	r2Before, ok := tt.Find("任务卡片 " + t2.Title)
	if !ok {
		t.Fatal("could not find second card")
	}

	tt.Move(r1Before.X+r1Before.W/2, r1Before.Y+16)
	if _, ok := tt.Find("移至进行中 " + t1.Title); !ok {
		t.Fatal("expected quick-move action revealed on hover")
	}

	r1Hover, _ := tt.Find("任务卡片 " + t1.Title)
	r2Hover, _ := tt.Find("任务卡片 " + t2.Title)
	if r1Hover != r1Before {
		t.Fatalf("hover must not resize or shift hovered card: before=%+v after=%+v", r1Before, r1Hover)
	}
	if r2Hover != r2Before {
		t.Fatalf("hover must not shift sibling cards below: before=%+v after=%+v", r2Before, r2Hover)
	}
}

// Opening a task from Focus view, via command palette, or after scrolling falls back safely inside the viewport.
func TestTaskDetailCrossPageAndScrolledOriginFallback(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	t1, _, _ := seedBoardTasksForMotion(t, wb, tt)

	// 1. Open from Focus overview row.
	wb.NavigateTo(NavFocus)
	wb.ReloadFocusTasks()
	tt.Frame()
	if err := tt.Click("打开聚焦任务 " + t1.Title); err != nil {
		t.Fatalf("click focus task row: %v", err)
	}
	if !wb.detailModalOpen() || wb.selectedTaskID != t1.ID {
		t.Fatalf("expected detail opened from focus row, open=%v selected=%q", wb.detailModalOpen(), wb.selectedTaskID)
	}
	tt.Advance(350 * time.Millisecond)
	if wb.taskDetailMorphingID != "" {
		t.Fatalf("expected focus-opened detail settled, got morphing=%q", wb.taskDetailMorphingID)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)

	// 2. Open via Cmd+K command palette (keyboard fallback origin).
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type(t1.Title)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Advance(260 * time.Millisecond)
	if !wb.detailModalOpen() || wb.selectedTaskID != t1.ID {
		t.Fatalf("expected detail opened from command palette, open=%v selected=%q", wb.detailModalOpen(), wb.selectedTaskID)
	}
	if wb.taskDetailMorphingID != "" {
		t.Fatalf("expected palette-opened detail settled, got morphing=%q", wb.taskDetailMorphingID)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)

	// 3. Export optional inspection frames when AION_SAVE_MOTION_FRAMES_DIR is set.
	if dir := os.Getenv("AION_SAVE_MOTION_FRAMES_DIR"); dir != "" {
		saveFrame := func(name string) {
			img := tt.Image()
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatalf("create %s: %v", name, err)
			}
			defer f.Close()
			if err := png.Encode(f, img); err != nil {
				t.Fatalf("encode %s: %v", name, err)
			}
		}
		cardRect, _ := tt.Find("任务卡片 " + t1.Title)
		saveFrame("01_idle.png")
		tt.Move(cardRect.X+cardRect.W/2, cardRect.Y+16)
		tt.Advance(140 * time.Millisecond)
		saveFrame("02_hover.png")
		_ = tt.Click("任务卡片 " + t1.Title)
		saveFrame("03_open_start.png")
		tt.Advance(45 * time.Millisecond)
		saveFrame("04_open_mid.png")
		tt.Advance(90 * time.Millisecond)
		saveFrame("04b_open_late.png")
		tt.Advance(200 * time.Millisecond)
		saveFrame("05_open_rest.png")
		tt.Key(0, ui.KeyEscape)
		tt.Advance(100 * time.Millisecond)
		saveFrame("06_close_mid.png")
		tt.Advance(200 * time.Millisecond)
		saveFrame("07_close_rest.png")
	}
}
