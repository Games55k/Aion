package frontend

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// An upward-opening select keeps its options clickable throughout entry and gives up input immediately on exit.
func TestAnimatedSelectAtViewportEdge(t *testing.T) {
	selected := "a"
	outside := 0
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Children(func() {
			ui.Box(c).Absolute().Left(10).Bottom(4).Width(150).Children(func() {
				uiSelect(c.Key("select"), &selected, selectProps{Options: []selectOption{{Value: "a", Label: "Alpha"}, {Value: "b", Label: "Beta"}}}).Label("Choice")
			})
			onClick(ui.ButtonBase(c).Absolute().Top(0).Right(0).Size(40, 30).Label("Outside"), func() { outside++ })
		})
	}, 350, 230)
	if err := tt.Click("Choice"); err != nil {
		t.Fatal(err)
	}
	first := motionRect(t, tt, "Beta")
	if first.Y+first.H > motionRect(t, tt, "Choice").Y {
		t.Fatalf("popup did not flip: %v", first)
	}
	tt.Advance(60 * time.Millisecond)
	if next := motionRect(t, tt, "Beta"); next != first {
		t.Fatalf("option moved from %v to %v", first, next)
	}
	if err := tt.Click("Beta"); err != nil || selected != "b" {
		t.Fatalf("selection during entry=%q err=%v", selected, err)
	}
	if err := tt.Click("Outside"); err != nil || outside != 1 {
		t.Fatalf("exit intercepted click: %d, %v", outside, err)
	}
	if err := tt.Click("Choice"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyEnter)
	if selected != "a" {
		t.Fatalf("reopened list ignored keyboard: %q", selected)
	}
}
