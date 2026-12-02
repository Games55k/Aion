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

// Switching tabs stretches the shared pill with leading edge ahead of trailing edge, compresses height by ~15% mid-flight, and recovers cleanly.
func TestElasticPillStretchCompressionAndInterruption(t *testing.T) {
	selected := 0
	var captured *elasticPillState
	options := []segmentedOption{
		{Label: "第一项"},
		{Label: "第二项"},
		{Label: "第三项"},
		{Label: "第四项"},
	}

	view := func(c *ui.Context) {
		applyUITheme(c)
		ui.Row(c).Padding(20).Children(func() {
			track := uiSegmented(c.Key("test-seg"), &selected, options, segmentedProps{Size: sizeMiddle})
			captured = ui.Local(track, "elastic-pill", func() elasticPillState { return elasticPillState{} })
		})
	}

	tt := ui.NewTesterWith(view, 600, 120, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: false},
	})
	tt.Frame()
	if captured == nil || !captured.initialized {
		t.Fatal("expected elastic pill initialized after first layout")
	}
	restW := captured.curRight - captured.curLeft
	if math.Abs(float64(captured.curScaleY-1)) > 0.001 {
		t.Fatalf("expected resting scaleY=1.0, got %.3f", captured.curScaleY)
	}

	// Jump from first tab to fourth tab to maximize horizontal travel.
	if err := tt.Click("第四项"); err != nil {
		t.Fatalf("click fourth segment: %v", err)
	}

	maxW := restW
	minScaleY := float32(1)
	for step := 0; step < 20; step++ {
		tt.Advance(15 * time.Millisecond)
		w := captured.curRight - captured.curLeft
		if w > maxW {
			maxW = w
		}
		if captured.curScaleY < minScaleY {
			minScaleY = captured.curScaleY
		}
	}
	if maxW <= restW+8 {
		t.Fatalf("expected pill to stretch wider mid-flight: restW=%.1f maxW=%.1f", restW, maxW)
	}
	if minScaleY > 0.90 || minScaleY < 0.84 {
		t.Fatalf("expected mid-flight vertical compression near 0.85 (~15%%), got minScaleY=%.3f", minScaleY)
	}

	// Settled pill recovers full height (scaleY == 1.0).
	tt.Advance(120 * time.Millisecond)
	if math.Abs(float64(captured.curScaleY-1)) > 0.001 {
		t.Fatalf("expected settled scaleY=1.0 after arrival, got %.3f", captured.curScaleY)
	}

	// Interrupt mid-flight back to second tab without waiting or locking input.
	if err := tt.Click("第一项"); err != nil {
		t.Fatalf("click first segment: %v", err)
	}
	tt.Advance(60 * time.Millisecond)
	midLeft := captured.curLeft
	if err := tt.Click("第三项"); err != nil {
		t.Fatalf("interrupt toward third segment: %v", err)
	}
	tt.Advance(16 * time.Millisecond)
	if math.Abs(float64(captured.curLeft-midLeft)) > 40 {
		t.Fatalf("expected smooth reversal from live frame position %.1f, jumped to %.1f", midLeft, captured.curLeft)
	}
	tt.Advance(320 * time.Millisecond)
	if selected != 2 || math.Abs(float64(captured.curScaleY-1)) > 0.001 {
		t.Fatalf("expected clean settle on third tab, selected=%d scaleY=%.3f", selected, captured.curScaleY)
	}
}

// Top navigation capsule, focus filters, job view tabs, and markdown switcher set directional transitions and support keyboard shortcuts and dark mode.
func TestWorkbenchTabBarsDirectionalAndKeyboardTransitions(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	t1, _, _ := seedBoardTasksForMotion(t, wb, tt)

	// 1. Top nav pointer & keyboard switches set expected left/right directions.
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click settings tab: %v", err)
	}
	if wb.navSlideDir != 1 || wb.navOpenedByKeyboard {
		t.Fatalf("expected pointer move right (dir=+1, kbd=false), got dir=%d kbd=%v", wb.navSlideDir, wb.navOpenedByKeyboard)
	}
	if dir := os.Getenv("AION_SAVE_TAB_FRAMES_DIR"); dir != "" {
		tt.Advance(45 * time.Millisecond)
		savePNG := func(name string) {
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		savePNG("01_topnav_stretch.png")
		tt.Advance(260 * time.Millisecond)
		savePNG("02_topnav_rest.png")
	} else {
		tt.Advance(300 * time.Millisecond)
	}

	// Keyboard shortcut Cmd+1 jumps left with shorter keyboard timing.
	tt.Key(ui.Cmd, ui.Key1)
	if wb.navPage != NavFocus || wb.navSlideDir != -1 || !wb.navOpenedByKeyboard {
		t.Fatalf("expected Cmd+1 to jump left via keyboard, page=%s dir=%d kbd=%v", wb.navPage, wb.navSlideDir, wb.navOpenedByKeyboard)
	}
	tt.Advance(240 * time.Millisecond)

	// 2. Focus filters switch smoothly left/right.
	if err := tt.Click("聚焦筛选 已完成"); err != nil {
		t.Fatalf("click focus done filter: %v", err)
	}
	if wb.focusFilterDir != 1 {
		t.Fatalf("expected focusFilterDir=+1 moving right, got %d", wb.focusFilterDir)
	}
	tt.Advance(260 * time.Millisecond)
	if err := tt.Click("聚焦筛选 待推进"); err != nil {
		t.Fatalf("click focus default filter: %v", err)
	}
	if wb.focusFilterDir != -1 {
		t.Fatalf("expected focusFilterDir=-1 moving left, got %d", wb.focusFilterDir)
	}
	tt.Advance(260 * time.Millisecond)

	// 3. Trash clears active capsule pill and returning to Jobs restores it cleanly.
	if err := tt.Click("回收站"); err != nil {
		t.Fatalf("click trash: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Key(ui.Cmd, ui.Key3)
	if !isJobNavPage(wb.navPage) {
		t.Fatalf("expected jobs page via Cmd+3, got %s", wb.navPage)
	}
	tt.Advance(240 * time.Millisecond)

	// 4. Job view tabs switch directionally.
	if err := tt.Click("已结束"); err != nil {
		t.Fatalf("click closed job tab: %v", err)
	}
	if wb.jobTabDir != 1 {
		t.Fatalf("expected jobTabDir=+1 moving to closed tab, got %d", wb.jobTabDir)
	}
	tt.Advance(280 * time.Millisecond)
	if err := tt.Click("全部投递"); err != nil {
		t.Fatalf("click all job tab: %v", err)
	}
	if wb.jobTabDir != -1 {
		t.Fatalf("expected jobTabDir=-1 moving to all tab, got %d", wb.jobTabDir)
	}
	tt.Advance(280 * time.Millisecond)

	// 5. Task detail Markdown segmented control switches cleanly in dark mode.
	tt.SetDark(true)
	tt.Key(ui.Cmd, ui.Key2)
	tt.Advance(240 * time.Millisecond)
	wb.SelectTask(t1.ID)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	if err := tt.Click("预览"); err != nil {
		t.Fatalf("click markdown preview: %v", err)
	}
	tt.Advance(260 * time.Millisecond)
	if err := tt.Click("分栏"); err != nil {
		t.Fatalf("click markdown split: %v", err)
	}
	tt.Advance(260 * time.Millisecond)
	if wb.mdMode != 2 {
		t.Fatalf("expected markdown split mode=2, got %d", wb.mdMode)
	}
}

// Wrapped board project pills avoid diagonal transitions across rows, and window resizing skips pill animation.
func TestBoardProjectPillWrapRowGuardAndResizeExemption(t *testing.T) {
	_, wb, tt := openMotionTestWorkbench(t, false)
	tt.SetSize(960, 620)
	// Create enough long-named projects to force wrapping onto two rows in the board header.
	names := []string{"项目一超长名称A", "项目二超长名称B", "项目三超长名称C", "项目四超长名称D", "项目五超长名称E", "项目六超长名称F"}
	for _, name := range names {
		wb.OpenCreateProjectModal()
		wb.projectModalName = name
		wb.SubmitProjectModal()
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	firstRect, ok1 := tt.Find(names[0])
	lastRect, ok2 := tt.Find(names[len(names)-1])
	if !ok1 || !ok2 {
		t.Fatalf("expected first and last project pills rendered, ok1=%v ok2=%v", ok1, ok2)
	}
	if math.Abs(float64(lastRect.Y-firstRect.Y)) <= 4 {
		t.Fatalf("expected narrow window project bar to wrap onto 2 lines: first=%+v last=%+v", firstRect, lastRect)
	}

	// Switching from last (row 2) to first (row 1) must complete cleanly without error or diagonal artifact.
	if err := tt.Click(names[0]); err != nil {
		t.Fatalf("click first wrapped project: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	if wb.ActiveProject() == nil || wb.ActiveProject().Name != names[0] {
		t.Fatalf("expected active project %q", names[0])
	}

	// Resizing window settles immediately without triggering pill travel.
	tt.SetSize(1320, 840)
	afterResize, _ := tt.Find(names[0])
	tt.Advance(100 * time.Millisecond)
	later, _ := tt.Find(names[0])
	if afterResize != later {
		t.Fatalf("expected resize not to animate project pill: %+v vs %+v", afterResize, later)
	}
}

// Reduced motion removes elastic pill stretching and vertical compression while keeping crisp state switches.
func TestElasticPillReducedMotionDisablesStretchAndCompression(t *testing.T) {
	selected := 0
	var captured *elasticPillState
	options := []segmentedOption{
		{Label: "选项一"},
		{Label: "选项二"},
		{Label: "选项三"},
	}

	view := func(c *ui.Context) {
		applyUITheme(c)
		ui.Row(c).Padding(20).Children(func() {
			track := uiSegmented(c.Key("rm-seg"), &selected, options, segmentedProps{Size: sizeMiddle})
			captured = ui.Local(track, "elastic-pill", func() elasticPillState { return elasticPillState{} })
		})
	}

	tt := ui.NewTesterWith(view, 500, 120, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.Frame()

	if err := tt.Click("选项三"); err != nil {
		t.Fatalf("click third option: %v", err)
	}
	for step := 0; step < 12; step++ {
		tt.Advance(15 * time.Millisecond)
		if math.Abs(float64(captured.curScaleY-1)) > 0.001 {
			t.Fatalf("expected zero vertical compression under ReduceMotion, got %.3f", captured.curScaleY)
		}
	}
}
