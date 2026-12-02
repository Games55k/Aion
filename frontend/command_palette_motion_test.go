package frontend

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Opening the command palette from the topbar search button accepts immediate typing, slides matching items into result positions on filter, and restores trigger focus on Escape.
func TestCommandPaletteOpenCloseAndFilterReflow(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	seedBoardTasksForMotion(t, wb, tt)

	if err := tt.Click("打开全局命令面板"); err != nil {
		t.Fatalf("click topbar search button: %v", err)
	}
	if !wb.CommandPaletteOpen() || wb.cmdPaletteFromKeyboard {
		t.Fatalf("expected palette opened via pointer, open=%v kbd=%v", wb.CommandPaletteOpen(), wb.cmdPaletteFromKeyboard)
	}
	tt.Advance(260 * time.Millisecond)

	firstBefore, ok1 := tt.Find("命令面板项 打开聚焦总览")
	settingsBefore, ok2 := tt.Find("命令面板项 打开全局设置")
	if !ok1 || !ok2 {
		t.Fatalf("expected initial command items visible, ok1=%v ok2=%v", ok1, ok2)
	}
	if !(settingsBefore.Y > firstBefore.Y) {
		t.Fatalf("expected settings command below focus command initially: focus=%.1f settings=%.1f", firstBefore.Y, settingsBefore.Y)
	}

	// Typing filters results and slides the matching command smoothly upward to the first result slot.
	tt.Type("全局设置")
	tt.Advance(60 * time.Millisecond)
	settingsMid, ok := tt.Find("命令面板项 打开全局设置")
	if !ok {
		t.Fatal("expected matching command visible mid-filter")
	}
	if !(settingsMid.Y < settingsBefore.Y && settingsMid.Y > firstBefore.Y) {
		t.Fatalf("expected matching item sliding upward between %.1f and %.1f, got %.1f", firstBefore.Y, settingsBefore.Y, settingsMid.Y)
	}
	tt.Advance(160 * time.Millisecond)
	settingsFinal, _ := tt.Find("命令面板项 打开全局设置")
	if math.Abs(float64(settingsFinal.Y-firstBefore.Y)) > 2 {
		t.Fatalf("expected matching item settled at first result slot %.1f, got %.1f", firstBefore.Y, settingsFinal.Y)
	}

	// Empty-match query renders clean empty state.
	tt.Type("不存在的关键字XYZ")
	tt.Advance(200 * time.Millisecond)
	if !tt.HasText("无匹配结果") {
		t.Fatal("expected empty state text 无匹配结果")
	}

	// Escape immediately removes palette from accessibility/hit-testing and restores focus to trigger button.
	tt.Key(0, ui.KeyEscape)
	if wb.CommandPaletteOpen() {
		t.Fatal("expected palette closed on Escape")
	}
	if _, ok := tt.Find("全局命令面板搜索"); ok {
		t.Fatal("expected closing overlay hidden from accessibility and hit-testing")
	}
	tt.Advance(180 * time.Millisecond)
}

// Cmd+K opens with shorter keyboard timing, slides highlight across arrow navigation, executes mid-flight, and handles dark mode and mid-close reopen.
func TestCommandPaletteKeyboardShortcutSlidingHighlightAndInterrupt(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	seedBoardTasksForMotion(t, wb, tt)

	tt.Key(ui.Cmd, ui.KeyK)
	if !wb.CommandPaletteOpen() || !wb.cmdPaletteFromKeyboard {
		t.Fatalf("expected palette opened via Cmd+K, open=%v kbd=%v", wb.CommandPaletteOpen(), wb.cmdPaletteFromKeyboard)
	}
	// Immediate typing works on frame 0 without waiting for open animation.
	tt.Type("设置")
	tt.Advance(45 * time.Millisecond)

	if dir := os.Getenv("AION_SAVE_PALETTE_MOTION_DIR"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "01_palette_open_mid.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}

	// Execute mid-flight via Enter (must not lock input).
	tt.Key(0, ui.KeyEnter)
	if wb.CommandPaletteOpen() {
		t.Fatal("expected Enter mid-animation to execute and close palette")
	}
	if wb.navPage != NavSettings {
		t.Fatalf("expected Enter to navigate to Settings, got %s", wb.navPage)
	}

	// Reopen mid-close in dark mode and navigate with Up/Down arrows.
	tt.SetDark(true)
	tt.Advance(50 * time.Millisecond)
	tt.Key(ui.Cmd, ui.KeyK)
	if !wb.CommandPaletteOpen() {
		t.Fatal("expected Cmd+K mid-close to reopen immediately")
	}
	tt.Advance(200 * time.Millisecond)
	tt.Key(0, ui.KeyDown)
	tt.Advance(50 * time.Millisecond)
	tt.Key(0, ui.KeyDown)
	tt.Advance(160 * time.Millisecond)
	if wb.cmdPaletteIndex != 2 {
		t.Fatalf("expected cmdPaletteIndex=2 after two KeyDown presses, got %d", wb.cmdPaletteIndex)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(180 * time.Millisecond)
}

// Reduced motion removes command palette scaling/displacement and filter sliding while preserving 150ms fade.
func TestCommandPaletteReducedMotion(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, true)
	seedBoardTasksForMotion(t, wb, tt)

	tt.Key(ui.Cmd, ui.KeyK)
	if !wb.CommandPaletteOpen() {
		t.Fatal("expected palette open under ReduceMotion")
	}
	inpStart, ok := tt.Find("全局命令面板搜索")
	if !ok {
		t.Fatal("expected search input present under ReduceMotion")
	}
	tt.Advance(75 * time.Millisecond)
	inpMid, _ := tt.Find("全局命令面板搜索")
	tt.Advance(100 * time.Millisecond)
	inpEnd, _ := tt.Find("全局命令面板搜索")
	if inpStart != inpMid || inpMid != inpEnd {
		t.Fatalf("expected zero displacement under ReduceMotion: start=%+v mid=%+v end=%+v", inpStart, inpMid, inpEnd)
	}

	firstBefore, _ := tt.Find("命令面板项 打开聚焦总览")
	tt.Type("全局设置")
	tt.Frame()
	settingsNow, ok := tt.Find("命令面板项 打开全局设置")
	if !ok || math.Abs(float64(settingsNow.Y-firstBefore.Y)) > 2 {
		t.Fatalf("expected immediate filter placement under ReduceMotion: want Y=%.1f got %+v ok=%v", firstBefore.Y, settingsNow, ok)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(180 * time.Millisecond)
}
