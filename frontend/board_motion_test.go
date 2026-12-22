package frontend

import (
	"testing"
	"time"

	"aion/backend/model"
	"github.com/egoist/mygo/ui"
)

func motionRect(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok || r.W <= 0 || r.H <= 0 {
		t.Fatalf("missing %q: %v", label, r)
	}
	return r
}

// A moving card remains visible between columns and accepts input in its destination slot.
func TestBoardFlightKeepsDestinationInteractive(t *testing.T) {
	_, w, tt := openTestWorkbench(t, t.TempDir(), Host{})
	w.OpenCreateProjectModal()
	w.projectModalName = "Motion"
	w.SubmitProjectModal()
	task, err := w.QuickCreateTask(model.Planned, "Moving card")
	if err != nil {
		t.Fatal(err)
	}
	w.ClearSelectedTask()
	tt.SetPreferences(ui.Preferences{})
	tt.Frame()
	tt.Advance(time.Second)
	label := "任务卡片 Moving card"
	start := motionRect(t, tt, label)
	pixel := func(r ui.Rect) [3]uint8 {
		v := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H-11))
		return [3]uint8{v.R, v.G, v.B}
	}
	cardColor := pixel(start)
	w.MoveTaskToColumn(task.ID, model.Done, 0)
	tt.Frame()
	end := motionRect(t, tt, label)
	if end.X <= start.X+start.W || pixel(start) != cardColor || pixel(end) == cardColor {
		t.Fatalf("expected the card at the source and its hit box at the destination: start=%v end=%v colors=%v/%v/%v", start, end, cardColor, pixel(start), pixel(end))
	}
	tt.Advance(90 * time.Millisecond)
	between := start
	between.X += (end.X - start.X) * continuityEase(90.0/290)
	if pixel(between) != cardColor {
		t.Fatalf("missing flying card at %v, got %v, want %v", between, pixel(between), cardColor)
	}
	if err := tt.Click(label); err != nil || !w.detailModalOpen() {
		t.Fatalf("click during flight: open=%v err=%v", w.detailModalOpen(), err)
	}
}

// Dropping takes over at the pointer and a later filter reveal uses its own entrance.
func TestBoardDragHandOffEndsBeforeNextFilter(t *testing.T) {
	_, w, tt := openTestWorkbench(t, t.TempDir(), Host{})
	w.OpenCreateProjectModal()
	w.projectModalName = "Drag"
	w.SubmitProjectModal()
	if _, err := w.QuickCreateTask(model.Planned, "Dragged"); err != nil {
		t.Fatal(err)
	}
	w.ClearSelectedTask()
	tt.SetPreferences(ui.Preferences{})
	tt.Frame()
	tt.Advance(time.Second)
	card := motionRect(t, tt, "任务卡片 Dragged")
	lane := motionRect(t, tt, "看板列 已完成")
	x, y := lane.X+lane.W/2, lane.Y+300
	previewY := int(y - 16 + card.H - 13)
	pixel := func() uint8 { return tt.Image().RGBAAt(int(x), previewY).R }
	empty := pixel()
	tt.Press(card.X+card.W/2, card.Y+16)
	tt.Move(x, y)
	tt.Advance(80 * time.Millisecond)
	tt.Release(x, y)
	if pixel() <= empty {
		t.Fatal("card jumped away from the drag image on release")
	}
	tt.Advance(time.Second)
	card = motionRect(t, tt, "任务卡片 Dragged")
	x, previewY = card.X+card.W/2, int(card.Y+card.H-10)
	w.searchQuery = "absent"
	w.applyBoardFilters()
	tt.Frame()
	tt.Advance(time.Second)
	empty = pixel()
	w.ClearBoardFilters()
	tt.Frame()
	if pixel() != empty {
		t.Fatal("a previous drop overrode the filtered card's entrance")
	}
	tt.Advance(250 * time.Millisecond)
	if pixel() <= empty {
		t.Fatal("filtered card did not settle")
	}
}

func TestBoardDragSpringPhysics(t *testing.T) {
	// Underdamped spring inherits velocity, overshoots smoothly, and settles cleanly.
	s := spring1D{val: 0, vel: 420}
	if !s.step(100, 18.5, 0.72, 0.016, 0.01) {
		t.Fatal("expected spring to still be moving after 16ms")
	}
	if s.val <= 0 {
		t.Fatalf("expected positive displacement with positive velocity, got %v", s.val)
	}
	// Exact closed-form solution settles cleanly even on a single large dt step.
	if s.step(100, 18.5, 0.72, 1.5, 0.01) {
		t.Fatalf("expected spring to settle within 1.5s, got val=%v vel=%v", s.val, s.vel)
	}
	if s.val != 100 || s.vel != 0 {
		t.Fatalf("expected exact settled state (100, 0), got (%v, %v)", s.val, s.vel)
	}

	// Critically damped spring approaches monotonically without overshoot from rest.
	crit := spring1D{val: 0, vel: 0}
	for range 20 {
		crit.step(1, 20, 1.0, 0.016, 0.001)
		if crit.val < 0 || crit.val > 1.0001 {
			t.Fatalf("critically damped spring overshot: %v", crit.val)
		}
	}
}

// Dragging across columns lifts an opaque overlay card, hides the source card
// behind a recessed slot, and springs smoothly home even when canceled/missed.
func TestBoardDragCancelReturnsGracefullyAndRespectsReduceMotion(t *testing.T) {
	_, w, tt := openTestWorkbench(t, t.TempDir(), Host{})
	w.OpenCreateProjectModal()
	w.projectModalName = "DragPhysics"
	w.SubmitProjectModal()
	t1, err := w.QuickCreateTask(model.Planned, "Floating card")
	if err != nil {
		t.Fatal(err)
	}
	w.ClearSelectedTask()
	tt.SetPreferences(ui.Preferences{})
	tt.Frame()
	tt.Advance(time.Second)

	card := motionRect(t, tt, "任务卡片 Floating card")
	startX, startY := card.X+card.W/2, card.Y+18
	midX, midY := card.X+card.W+120, card.Y+140

	tt.Press(startX, startY)
	tt.Move(midX, midY)
	tt.Advance(60 * time.Millisecond)

	// Releasing outside any drop zone cancels the move and returns the card smoothly.
	tt.Release(card.X-30, card.Y-30)
	tt.Advance(time.Second)

	planned := w.TasksInColumn(model.Planned)
	if len(planned) != 1 || planned[0].ID != t1.ID {
		t.Fatalf("expected canceled drag to stay in Planned, got %+v", planned)
	}
	settled := motionRect(t, tt, "任务卡片 Floating card")
	if settled != card {
		t.Fatalf("expected card layout unchanged after cancel: got %v want %v", settled, card)
	}

	// ReduceMotion still completes cross-column drag cleanly without lingering motion.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	doneLane := motionRect(t, tt, "看板列 已完成")
	tt.Press(card.X+card.W/2, card.Y+18)
	tt.Move(doneLane.X+doneLane.W/2, doneLane.Y+120)
	tt.Release(doneLane.X+doneLane.W/2, doneLane.Y+120)
	tt.Frame()
	if done := w.TasksInColumn(model.Done); len(done) != 1 || done[0].ID != t1.ID {
		t.Fatalf("expected ReduceMotion drag to move task to Done, got %+v", done)
	}
}
