package frontend

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Mouse and keyboard openings use their respective origins, and typing plus Return works before the opening finishes.
func TestPaletteFlightAndImmediateReturn(t *testing.T) {
	_, w, _ := openTestWorkbench(t, t.TempDir(), Host{})
	var f *paletteFlight
	tt := ui.NewTester(func(c *ui.Context) { w.View(c); f = commandPaletteFlight(c) }, 1200, 800)
	search := "打开全局命令面板"
	btn := motionRect(t, tt, search)
	if err := tt.Click(search); err != nil {
		t.Fatal(err)
	}
	tt.Advance(70 * time.Millisecond)
	if f.fromKeyboard || f.anchor != btn || f.duration != 280*time.Millisecond || f.position <= 0 || f.position >= 1 || !tt.Focused("全局命令面板搜索") {
		t.Fatalf("mouse opening at %v, anchor=%v duration=%s progress=%.2f", btn, f.anchor, f.duration, f.position)
	}
	tt.Key(0, ui.KeyEscape)
	if !tt.Focused(search) {
		t.Fatal("Escape did not restore the search button during exit")
	}
	tt.Advance(350 * time.Millisecond)
	tt.Key(ui.Cmd, ui.KeyK)
	if !f.fromKeyboard || f.duration != 200*time.Millisecond {
		t.Fatalf("keyboard opening uses %s, keyboard=%v", f.duration, f.fromKeyboard)
	}
	tt.Type("设")
	tt.Type("置")
	tt.Key(0, ui.KeyEnter)
	if w.cmdPaletteOpen || w.navPage != NavSettings {
		t.Fatalf("immediate Return ran a stale result: page=%s", w.navPage)
	}
	tt.Advance(350 * time.Millisecond)
	if err := tt.Click(search); err != nil {
		t.Fatal(err)
	}
	if f.fromKeyboard {
		t.Fatal("prior shortcut leaked into pointer opening")
	}
	tt.Advance(350 * time.Millisecond)
	row := motionRect(t, tt, "命令面板项 打开聚焦总览")
	tt.Move(row.X+10, row.Y+10)
	tt.Key(0, ui.KeyDown)
	tt.Advance(80 * time.Millisecond)
	if w.cmdPaletteIndex != 1 {
		t.Fatalf("stationary pointer replaced keyboard selection: %d", w.cmdPaletteIndex)
	}
	tt.Key(ui.Cmd, ui.KeyK)
	if w.cmdPaletteOpen || !tt.Focused(search) {
		t.Fatalf("closing shortcut: open=%v focused=%v restoring=%v keyboard=%v executed=%v motionOpen=%v", w.cmdPaletteOpen, tt.Focused(search), w.cmdPaletteRestoreFocus, f.fromKeyboard, f.executed, f.open)
	}
}

// Reduced motion fades the palette at its final geometry while input and accessibility remain live.
func TestPaletteReducedMotionFadeAndFilteredHit(t *testing.T) {
	_, w, _ := openTestWorkbench(t, t.TempDir(), Host{})
	var f *paletteFlight
	tt := ui.NewTesterWith(func(c *ui.Context) { w.View(c); f = commandPaletteFlight(c) }, 1100, 760, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	if err := tt.Click("打开全局命令面板"); err != nil {
		t.Fatal(err)
	}
	input := motionRect(t, tt, "全局命令面板搜索")
	tt.Advance(75 * time.Millisecond)
	if f.position != 1 || f.phase <= 0 || f.phase >= 1 || motionRect(t, tt, "全局命令面板搜索") != input {
		t.Fatalf("reduced motion moved the input or skipped its fade: position=%v phase=%v", f.position, f.phase)
	}
	if a, ok := tt.AccessByRole(ui.RoleTextField, "全局命令面板搜索"); !ok || !a.Focused {
		t.Fatalf("search accessibility node: %+v found=%v", a, ok)
	}
	tt.Advance(90 * time.Millisecond)
	if f.phase != 1 {
		t.Fatalf("reduced motion fade did not finish near 150ms: %v", f.phase)
	}
	tt.Type("项目")
	if err := tt.Click("命令面板项 切换到项目工作区"); err != nil || w.cmdPaletteOpen || !isProjectNavPage(w.navPage) {
		t.Fatalf("filtered hit did not execute immediately: page=%v err=%v", w.navPage, err)
	}
}

// A filtered result can be clicked in its new slot before its image gets there.
func TestPaletteResultHitDuringReorder(t *testing.T) {
	_, w, tt := openTestWorkbench(t, t.TempDir(), Host{})
	tt.SetPreferences(ui.Preferences{})
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Advance(time.Second)
	label := "命令面板项 打开全局设置"
	before := motionRect(t, tt, label)
	tt.Type("设")
	after := motionRect(t, tt, label)
	tt.Advance(50 * time.Millisecond)
	if after.Y >= before.Y || after != motionRect(t, tt, label) {
		t.Fatalf("unexpected filtered hit geometry: %v -> %v", before, after)
	}
	if err := tt.Click(label); err != nil || w.navPage != NavSettings || w.cmdPaletteOpen {
		t.Fatalf("click during reorder: page=%v err=%v", w.navPage, err)
	}
}
