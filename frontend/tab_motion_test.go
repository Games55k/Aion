package frontend

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The shared capsule stretches across the gap, can reverse, and snaps to its resized tab.
func TestCountTabSelectionReversesAndResizes(t *testing.T) {
	selected := "a"
	tt := ui.NewTester(func(c *ui.Context) {
		tk := tokensOf(c)
		uiCountTabs(c, tk, ui.Row(c).WidthPercent(100).Justify(ui.SpaceBetween), []countTab{
			{"a", "A", "First", 2}, {"b", "B", "Last", 1},
		}, selected, 32, 12, 600, false, func(key string) { selected = key })
	}, 460, 100)
	first, last := motionRect(t, tt, "First"), motionRect(t, tt, "Last")
	shade := func(x, y float32) uint32 { r, _, _, _ := tt.Image().At(int(x), int(y)).RGBA(); return r }
	y := first.Y + first.H/2
	mid := (first.X + first.W + last.X) / 2
	rest := shade(mid, y)
	if err := tt.Click("Last"); err != nil {
		t.Fatal(err)
	}
	last = motionRect(t, tt, "Last")
	tt.Advance(78 * time.Millisecond)
	if shade(mid, y) == rest || motionRect(t, tt, "Last") != last {
		t.Fatalf("capsule did not span gap independently of its hit targets")
	}
	if err := tt.Click("First"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(350 * time.Millisecond)
	if selected != "a" || shade(mid, y) != rest {
		t.Fatal("reversed capsule did not land")
	}
	if err := tt.Click("Last"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(350 * time.Millisecond)
	tt.SetSize(580, 100)
	tt.Frame()
	b := motionRect(t, tt, "Last")
	if shade(last.X+last.W/2, y) != rest || shade(b.X+8, y) == rest {
		t.Fatalf("resize moved capsule separately from its tab: %v -> %v", last, b)
	}
}
