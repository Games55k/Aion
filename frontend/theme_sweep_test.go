package frontend

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func rgbaLuma(c color.RGBA) float64 {
	return 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
}

func rgbaChroma(c color.RGBA) uint8 {
	hi := max(c.R, max(c.G, c.B))
	lo := min(c.R, min(c.G, c.B))
	return hi - lo
}

// All eight cardinal and diagonal sweep directions start ahead of the viewport and clear every corner at completion.
func TestThemeSweepSignedDistGeometryAllEightDirections(t *testing.T) {
	const w, h float32 = 1320, 840
	feather := 0.5 * themeSweepSoft / float32(math.Sqrt(float64(themeSweepTight)))
	corners := [][2]float32{
		{0, 0}, {w, 0}, {0, h}, {w, h}, {w / 2, h / 2},
	}

	for dir := themeSweepDir(0); dir < themeSweepDirCount; dir++ {
		for _, pt := range corners {
			if d, _, _ := themeSweepSignedDist(dir, pt[0], pt[1], w, h, 0); d <= 0 {
				t.Fatalf("dir %d at progress=0 point %v: expected d > 0 (ahead of crest), got %v", dir, pt, d)
			}
			if d, _, _ := themeSweepSignedDist(dir, pt[0], pt[1], w, h, 1); d >= -feather {
				t.Fatalf("dir %d at progress=1 point %v: expected d < -%v (cleared behind crest), got %v", dir, pt, feather, d)
			}
		}
		ux, uy := dir.travelVector()
		// Probe points near entry and exit along the travel axis.
		entryX, entryY := w*0.5-ux*w*0.42, h*0.5-uy*h*0.42
		exitX, exitY := w*0.5+ux*w*0.42, h*0.5+uy*h*0.42
		dEntry, _, _ := themeSweepSignedDist(dir, entryX, entryY, w, h, 0.45)
		dExit, _, _ := themeSweepSignedDist(dir, exitX, exitY, w, h, 0.45)
		if dEntry >= 0 || dExit <= 0 {
			t.Fatalf("dir %d mid-sweep: expected entry d<0 and exit d>0, got entry=%v exit=%v", dir, dEntry, dExit)
		}
	}
}

// Random direction selection visits all eight directions without repeating the immediately preceding direction.
func TestThemeSweepRandomDirectionCoverageAndNoImmediateRepeat(t *testing.T) {
	var st themeSweepState
	seen := make([]int, themeSweepDirCount)
	var prev themeSweepDir
	for i := range 240 {
		dir := st.pickDirection()
		if dir < 0 || dir >= themeSweepDirCount {
			t.Fatalf("direction out of range: %d", dir)
		}
		if i > 0 && dir == prev {
			t.Fatalf("step %d repeated consecutive direction %d", i, dir)
		}
		seen[dir]++
		prev = dir
	}
	for dir, count := range seen {
		if count == 0 {
			t.Fatalf("direction %d was never chosen in 240 picks: counts=%v", dir, seen)
		}
	}
}

// Each of the eight directions reveals the new theme behind an iridescent liquid-glass band and settles cleanly.
func TestThemeSweepRendersAllEightDirectionsAndIridescentBand(t *testing.T) {
	const w, h = 96, 64
	const testDur = 80 * time.Millisecond
	entryExit := [themeSweepDirCount]struct {
		entry [2]int
		exit  [2]int
	}{
		themeSweepFromTop:         {entry: [2]int{w / 2, 4}, exit: [2]int{w / 2, h - 4}},
		themeSweepFromBottom:      {entry: [2]int{w / 2, h - 4}, exit: [2]int{w / 2, 4}},
		themeSweepFromLeft:        {entry: [2]int{4, h / 2}, exit: [2]int{w - 4, h / 2}},
		themeSweepFromRight:       {entry: [2]int{w - 4, h / 2}, exit: [2]int{4, h / 2}},
		themeSweepFromTopLeft:     {entry: [2]int{4, 4}, exit: [2]int{w - 4, h - 4}},
		themeSweepFromTopRight:    {entry: [2]int{w - 4, 4}, exit: [2]int{4, h - 4}},
		themeSweepFromBottomLeft:  {entry: [2]int{4, h - 4}, exit: [2]int{w - 4, 4}},
		themeSweepFromBottomRight: {entry: [2]int{w - 4, h - 4}, exit: [2]int{4, 4}},
	}

	for dir := themeSweepDir(0); dir < themeSweepDirCount; dir++ {
		dark := false
		var sweep themeSweepState
		sweep.duration = testDur
		sweep.randIntN = func(int) int { return int(dir) }
		sweep.randFloat = func() float32 { return 0.25 }

		tt := ui.NewTester(func(c *ui.Context) {
			visualDark := sweep.prepare(c, dark)
			bg := pick(visualDark, darkTokens.BgLayout, lightTokens.BgLayout)
			root := ui.Box(c).Fill().Background(bg)
			sweep.attachCapture(root)
			root.Children(func() {
				sweep.renderOverlay(c)
			})
		}, w, h)
		tt.SetPreferences(ui.Preferences{})
		tt.Frame()

		// Trigger Light -> Dark.
		dark = true
		tt.Frame() // capture frame
		if sweep.phase != themeSweepRunning {
			t.Fatalf("dir %d: expected running after capture frame, got %d", dir, sweep.phase)
		}
		if sweep.dir != dir {
			t.Fatalf("dir %d: expected picked dir %d, got %d", dir, dir, sweep.dir)
		}

		// Advance past one 60Hz tick (~16.67ms) so raw ≈ 0.21: entry is dark,
		// exit is still light, and the iridescent liquid-glass band crosses the middle.
		tt.Advance(20 * time.Millisecond)
		img := tt.Image()

		ep, xp := entryExit[dir].entry, entryExit[dir].exit
		entryCol := img.RGBAAt(ep[0], ep[1])
		exitCol := img.RGBAAt(xp[0], xp[1])
		if rgbaLuma(entryCol) >= 80 {
			t.Fatalf("dir %d: expected entry pixel %v to have transitioned dark, got %v", dir, ep, entryCol)
		}
		if rgbaLuma(exitCol) <= 170 {
			t.Fatalf("dir %d: expected exit pixel %v to still be light ahead of wave, got %v", dir, xp, exitCol)
		}

		// Scan along the line from entry to exit to confirm the iridescent
		// prism band produces visible chromatic pixels on the boundary.
		var maxChroma uint8
		for step := 1; step < 32; step++ {
			f := float64(step) / 32.0
			sx := int(float64(ep[0])*(1-f) + float64(xp[0])*f)
			sy := int(float64(ep[1])*(1-f) + float64(xp[1])*f)
			if ch := rgbaChroma(img.RGBAAt(sx, sy)); ch > maxChroma {
				maxChroma = ch
			}
		}
		if maxChroma < 25 {
			t.Fatalf("dir %d: expected visible iridescent liquid-glass band along sweep path, max chroma=%d", dir, maxChroma)
		}

		// Settle past duration: pure dark background, idle state.
		tt.Advance(testDur)
		if sweep.phase != themeSweepIdle {
			t.Fatalf("dir %d: expected idle after sweep completes, got %d", dir, sweep.phase)
		}
		settled := tt.Image()
		if got := settled.RGBAAt(xp[0], xp[1]); rgbaLuma(got) >= 40 {
			t.Fatalf("dir %d: expected settled exit pixel dark, got %v", dir, got)
		}
	}
}

// Toggling theme again mid-sweep accepts input immediately and reverses smoothly from a different direction.
func TestThemeSweepDarkToLightAndInterruptMidFlight(t *testing.T) {
	const testDur = 24 * time.Millisecond
	_, wb, tt := openTestWorkbench(t, t.TempDir(), Host{})
	tt.SetSize(560, 220)
	tt.SetPreferences(ui.Preferences{})
	wb.themeSweep.duration = testDur
	wb.themeSweep.randFloat = func() float32 { return 0.1 }
	// Deterministic sequence: first pick dir 4 (TopLeft), second pick (out of 7) -> different dir.
	picks := []int{int(themeSweepFromTopLeft), 2}
	pickIdx := 0
	wb.themeSweep.randIntN = func(n int) int {
		v := picks[min(pickIdx, len(picks)-1)]
		pickIdx++
		return v % n
	}

	// Settle in light mode first.
	wb.ApplyThemeSetting(ThemeLight)
	tt.Frame()
	tt.Advance(testDur + 20*time.Millisecond)
	if wb.themeSweep.phase != themeSweepIdle {
		t.Fatalf("expected idle after initial light setup, got %d", wb.themeSweep.phase)
	}

	// Click topbar theme toggle -> enters dark mode sweep.
	if err := tt.Click("切换深浅外观"); err != nil {
		t.Fatalf("click topbar theme toggle: %v", err)
	}
	if wb.themeSetting != ThemeDark {
		t.Fatalf("expected themeSetting dark immediately, got %q", wb.themeSetting)
	}
	if wb.themeSweep.phase != themeSweepRunning {
		t.Fatalf("expected theme sweep running after click, got %d", wb.themeSweep.phase)
	}
	firstDir := wb.themeSweep.dir

	// Advance mid-sweep and click toggle AGAIN to verify input is never blocked
	// and reverse sweep takes over cleanly from a fresh direction.
	tt.Advance(18 * time.Millisecond)
	if err := tt.Click("切换深浅外观"); err != nil {
		t.Fatalf("mid-sweep click topbar theme toggle failed: %v", err)
	}
	if wb.themeSetting != ThemeLight {
		t.Fatalf("expected themeSetting light after mid-sweep click, got %q", wb.themeSetting)
	}
	if wb.themeSweep.phase != themeSweepRunning {
		t.Fatalf("expected reverse sweep running after interruption, got %d", wb.themeSweep.phase)
	}
	if wb.themeSweep.dir == firstDir {
		t.Fatalf("expected reverse sweep to pick a different direction from %d", firstDir)
	}

	// Let reverse sweep finish and verify pure light background returns.
	tt.Advance(testDur + 20*time.Millisecond)
	if wb.themeSweep.phase != themeSweepIdle {
		t.Fatalf("expected idle after reverse sweep settled, got %d", wb.themeSweep.phase)
	}
	img := tt.Image()
	if c := img.RGBAAt(20, img.Bounds().Dy()-20); rgbaLuma(c) <= 230 {
		t.Fatalf("expected pure light background after reverse sweep, got %v", c)
	}
}

// Reduce Motion skips the liquid-glass sweep and switches themes immediately.
func TestThemeSweepReduceMotionSkipsSweep(t *testing.T) {
	_, wb, tt := openTestWorkbench(t, t.TempDir(), Host{})
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	wb.ApplyThemeSetting(ThemeDark)
	tt.Frame()
	if wb.themeSweep.phase != themeSweepIdle {
		t.Fatalf("expected ReduceMotion to skip theme sweep, got phase=%d", wb.themeSweep.phase)
	}
}

// Resizing the window mid-sweep cancels the frozen snapshot cleanly so the viewport never stretches.
func TestThemeSweepResizeCancelsCleanly(t *testing.T) {
	const testDur = 24 * time.Millisecond
	_, wb, tt := openTestWorkbench(t, t.TempDir(), Host{})
	tt.SetSize(480, 200)
	tt.SetPreferences(ui.Preferences{})
	wb.themeSweep.duration = testDur
	wb.ApplyThemeSetting(ThemeLight)
	tt.Frame()
	tt.Advance(testDur + 20*time.Millisecond)

	wb.ApplyThemeSetting(ThemeDark)
	tt.Frame()
	if wb.themeSweep.phase != themeSweepRunning {
		t.Fatalf("expected running sweep before resize, got %d", wb.themeSweep.phase)
	}

	tt.Advance(18 * time.Millisecond)
	tt.SetSize(520, 220)
	tt.Frame()
	if wb.themeSweep.phase != themeSweepIdle {
		t.Fatalf("expected resize during sweep to cancel cleanly, got phase=%d", wb.themeSweep.phase)
	}
}

// Capture phase requests a full view rebuild so clicking the Focus page theme toggle starts sweeping on the very next frame without waiting for extra input.
func TestThemeSweepCaptureSchedulesRebuildWithoutPointerActivity(t *testing.T) {
	dark := false
	var sweep themeSweepState
	sweep.duration = 64 * time.Millisecond
	sweep.randIntN = func(int) int { return int(themeSweepFromLeft) }
	sweep.randFloat = func() float32 { return 0.2 }

	lastVisualDark := false
	tt := ui.NewTester(func(c *ui.Context) {
		visualDark := sweep.prepare(c, dark)
		lastVisualDark = visualDark
		bg := pick(visualDark, darkTokens.BgLayout, lightTokens.BgLayout)
		root := ui.Box(c).Fill().Background(bg)
		sweep.attachCapture(root)
		root.Children(func() {
			sweep.renderOverlay(c)
		})
	}, 96, 64)
	tt.SetPreferences(ui.Preferences{})
	tt.Frame()

	dark = true
	tt.Frame()
	if sweep.phase != themeSweepRunning {
		t.Fatalf("expected sweep running immediately after capture, got phase=%d", sweep.phase)
	}
	if !lastVisualDark {
		t.Fatalf("expected View to have rebuilt into the new dark theme right after capture")
	}
	if !tt.FramePending() {
		t.Fatalf("expected running sweep to keep requesting animation frames")
	}
	tt.Advance(80 * time.Millisecond)
	if sweep.phase != themeSweepIdle {
		t.Fatalf("expected sweep to settle to idle, got phase=%d", sweep.phase)
	}
	if tt.FramePending() {
		t.Fatalf("expected settled sweep to stop requesting frames")
	}
}
