package frontend

import (
	"testing"
	"time"

	"aion/backend/model"
	"github.com/egoist/mygo/ui"
)

// A scrolled card opens into the right-hand dialog and Escape reverses it while returning focus immediately.
func TestTaskDetailFlightFromScrolledCard(t *testing.T) {
	_, w, tt := openTestWorkbench(t, t.TempDir(), Host{})
	w.OpenCreateProjectModal()
	w.projectModalName = "Flight"
	w.SubmitProjectModal()
	for i := 0; i < 10; i++ {
		if _, err := w.QuickCreateTask(model.Planned, "Preceding task"); err != nil {
			t.Fatal(err)
		}
	}
	task, err := w.QuickCreateTask(model.Planned, "Last card")
	if err != nil {
		t.Fatal(err)
	}
	w.ClearSelectedTask()
	tt.SetPreferences(ui.Preferences{})
	tt.Frame()
	tt.Advance(time.Second)
	col := motionRect(t, tt, "看板列 计划")
	tt.Scroll(col.X+50, col.Y+100, 0, 1600)
	tt.Advance(time.Second)
	label := "任务卡片 Last card"
	from := motionRect(t, tt, label)
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	panel := motionRect(t, tt, "任务详情弹窗")
	f := &w.taskFlight
	if panel.X+panel.W != 1420 || panel.W != 580 || f.source != from || !tt.Focused("任务详情标题") {
		t.Fatalf("source=%v want=%v panel=%v focus=%v", f.source, from, panel, tt.Focused("任务详情标题"))
	}
	tt.Advance(100 * time.Millisecond)
	pos := f.position
	if pos <= 0 || pos >= 1 || f.incoming != 0 || f.title.bitmap == nil {
		t.Fatalf("early detail at %v, form=%v title=%v", pos, f.incoming, f.title.bitmap != nil)
	}
	tt.Key(0, ui.KeyEscape)
	if w.detailModalOpen() || !tt.Focused(label) || abs32(pos-f.position) > .08 {
		t.Fatalf("interrupted close jumped or lost focus: %.2f -> %.2f focus=%v", pos, f.position, tt.Focused(label))
	}
	tt.Key(0, ui.KeySpace)
	if !w.detailModalOpen() || w.selectedTaskID != task.ID || !tt.Focused("任务详情标题") {
		t.Fatal("card could not reopen during its return flight")
	}
	tt.Advance(time.Second)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	w.SelectTask(task.ID)
	tt.Frame()
	if f.sourceID != "" {
		t.Fatal("programmatic open reused a card from an earlier visit")
	}
}

// A new board card is reachable with Tab and opens with Enter without a previous pointer visit.
func TestBoardCardKeyboardEntry(t *testing.T) {
	_, w, tt := openTestWorkbench(t, t.TempDir(), Host{})
	w.OpenCreateProjectModal()
	w.projectModalName = "Keyboard"
	w.SubmitProjectModal()
	if _, err := w.QuickCreateTask(model.Planned, "Keyboard card"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	label := "任务卡片 Keyboard card"
	if a, ok := tt.Access(label); !ok || !a.Focusable {
		t.Fatal("new card is not accessible by keyboard")
	}
	for i := 0; i < 60 && !tt.Focused(label); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused(label) {
		t.Fatal("Tab did not reach the card")
	}
	tt.Key(0, ui.KeyEnter)
	if !tt.Focused("任务详情标题") {
		t.Fatal("Enter did not move focus into the title field")
	}
	tt.Key(0, ui.KeyEscape)
	if !tt.Focused(label) {
		t.Fatal("Escape did not restore the card")
	}
}
