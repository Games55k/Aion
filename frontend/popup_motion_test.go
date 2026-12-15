package frontend

import (
	"image"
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

func darkestInRect(img *image.RGBA, r ui.Rect) uint8 {
	var lo uint8 = 255
	x0, y0 := max(0, int(r.X)+2), max(0, int(r.Y)+2)
	x1, y1 := min(img.Bounds().Max.X, int(r.X+r.W)-2), min(img.Bounds().Max.Y, int(r.Y+r.H)-2)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.RGBAAt(x, y)
			if m := min(c.R, min(c.G, c.B)); m < lo {
				lo = m
			}
		}
	}
	return lo
}

// Opening a select fades the surface and all options in together without a blank white shell,
// and closing fades the panel out cleanly instead of covering rows or snapping away at full opacity.
func TestAnimatedSelectFadesSurfaceAndOptionsTogether(t *testing.T) {
	selected := "a"
	bg := ui.RGB(210, 215, 224)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(bg).Children(func() {
			ui.Box(c).Absolute().Left(24).Top(20).Width(140).Children(func() {
				uiSelect(c.Key("select"), &selected, selectProps{
					Size: sizeSmall,
					Options: []selectOption{
						{Value: "a", Label: "First Option"},
						{Value: "b", Label: "Second Option"},
						{Value: "c", Label: "Third Option"},
						{Value: "d", Label: "Fourth Option"},
					},
				}).Label("Priority")
			})
		})
	}, 240, 240)
	tt.SetPreferences(ui.Preferences{})
	tt.Frame()

	// Closed state: background below trigger should be untouched.
	if err := tt.Click("Priority"); err != nil {
		t.Fatal(err)
	}
	firstRow := motionRect(t, tt, "First Option")
	lastRow := motionRect(t, tt, "Fourth Option")
	surfaceSample := ui.Point{X: lastRow.X + lastRow.W - 6, Y: lastRow.Y + lastRow.H/2}
	bgPixel := bg.R

	// Frame 0 starts faded out rather than slamming an opaque box onto screen.
	if got := tt.Image().RGBAAt(int(surfaceSample.X), int(surfaceSample.Y)).R; got != bgPixel {
		t.Fatalf("frame 0 painted opaque popup surface: R=%d want bg %d", got, bgPixel)
	}

	// Early in entry (40ms): both the surface AND the first & last options must already be visible.
	tt.Advance(40 * time.Millisecond)
	earlyImg := tt.Image()
	earlySurface := earlyImg.RGBAAt(int(surfaceSample.X), int(surfaceSample.Y)).R
	if earlySurface <= bgPixel+10 || earlySurface >= 253 {
		t.Fatalf("expected translucent popup surface at 40ms, got R=%d (bg=%d)", earlySurface, bgPixel)
	}
	if dark := darkestInRect(earlyImg, firstRow); dark >= earlySurface-40 {
		t.Fatalf("first option missing at 40ms (blank box): darkest=%d surface=%d", dark, earlySurface)
	}
	if dark := darkestInRect(earlyImg, lastRow); dark >= earlySurface-40 {
		t.Fatalf("last option missing at 40ms (blank box): darkest=%d surface=%d", dark, earlySurface)
	}

	// Settled open state.
	tt.Advance(200 * time.Millisecond)
	settledImg := tt.Image()
	settledSurface := settledImg.RGBAAt(int(surfaceSample.X), int(surfaceSample.Y)).R
	if settledSurface < 252 {
		t.Fatalf("popup did not settle to opaque surface: R=%d", settledSurface)
	}
	settledText := darkestInRect(settledImg, lastRow)
	if settledText > 90 {
		t.Fatalf("settled option text not crisp: darkest=%d", settledText)
	}

	// Close: mid-exit must fade out gradually AND keep option text visible (no whiteout cover).
	tt.Key(0, ui.KeyEscape)
	tt.Advance(35 * time.Millisecond)
	exitImg := tt.Image()
	exitSurface := exitImg.RGBAAt(int(surfaceSample.X), int(surfaceSample.Y)).R
	if exitSurface >= settledSurface-8 || exitSurface <= bgPixel+2 {
		t.Fatalf("exit did not fade out smoothly at 35ms: R=%d (settled=%d bg=%d)", exitSurface, settledSurface, bgPixel)
	}
	if dark := darkestInRect(exitImg, lastRow); dark >= exitSurface-15 {
		t.Fatalf("exit wiped option text with white cover at 35ms: darkest=%d surface=%d", dark, exitSurface)
	}

	// After exit duration, popup must be completely gone.
	tt.Advance(150 * time.Millisecond)
	if got := tt.Image().RGBAAt(int(surfaceSample.X), int(surfaceSample.Y)).R; got != bgPixel {
		t.Fatalf("popup ghost remained after exit: R=%d want %d", got, bgPixel)
	}
}

// Closing mid-entry and reopening mid-exit both transition smoothly without stuck ghosts or blank flashes.
func TestAnimatedSelectInterruptions(t *testing.T) {
	selected := "a"
	bg := ui.RGB(210, 215, 224)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(bg).Children(func() {
			ui.Box(c).Absolute().Left(24).Top(20).Width(140).Children(func() {
				uiSelect(c.Key("select"), &selected, selectProps{
					Size: sizeSmall,
					Options: []selectOption{
						{Value: "a", Label: "Alpha"},
						{Value: "b", Label: "Beta"},
					},
				}).Label("Choice")
			})
		})
	}, 240, 200)
	tt.SetPreferences(ui.Preferences{})
	tt.Frame()

	// Open, then close mid-entry while popupProjection effect is active.
	if err := tt.Click("Choice"); err != nil {
		t.Fatal(err)
	}
	row := motionRect(t, tt, "Beta")
	sampleX, sampleY := int(row.X+row.W-6), int(row.Y+row.H/2)
	tt.Advance(45 * time.Millisecond)
	midOpen := tt.Image().RGBAAt(sampleX, sampleY).R
	if midOpen <= bg.R+5 {
		t.Fatalf("expected visible popup at 45ms, got R=%d", midOpen)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(40 * time.Millisecond)
	midExit := tt.Image().RGBAAt(sampleX, sampleY).R
	if midExit >= midOpen {
		t.Fatalf("mid-entry close did not fade toward background: midOpen=%d midExit=%d", midOpen, midExit)
	}
	tt.Advance(150 * time.Millisecond)
	if got := tt.Image().RGBAAt(sampleX, sampleY).R; got != bg.R {
		t.Fatalf("mid-entry close left residual pixels: R=%d want %d", got, bg.R)
	}

	// Open to settle, close, then reopen mid-exit and ensure options remain visible and selectable.
	if err := tt.Click("Choice"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(220 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(30 * time.Millisecond)
	if err := tt.Click("Choice"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(30 * time.Millisecond)
	reopenImg := tt.Image()
	reopenSurface := reopenImg.RGBAAt(sampleX, sampleY).R
	if dark := darkestInRect(reopenImg, row); dark >= reopenSurface-25 {
		t.Fatalf("reopen mid-exit showed blank surface: darkest=%d surface=%d", dark, reopenSurface)
	}
	if err := tt.Click("Beta"); err != nil || selected != "b" {
		t.Fatalf("selection after mid-exit reopen failed: selected=%q err=%v", selected, err)
	}
}

// Reduced motion fades the popup in and out in place while keeping options visible and clickable.
func TestAnimatedSelectReducedMotion(t *testing.T) {
	selected := "a"
	bg := ui.RGB(210, 215, 224)
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Box(c).Fill().Background(bg).Children(func() {
			ui.Box(c).Absolute().Left(24).Top(20).Width(140).Children(func() {
				uiSelect(c.Key("select"), &selected, selectProps{
					Size: sizeSmall,
					Options: []selectOption{
						{Value: "a", Label: "Alpha"},
						{Value: "b", Label: "Beta"},
					},
				}).Label("Choice")
			})
		})
	}, 240, 200, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()

	if err := tt.Click("Choice"); err != nil {
		t.Fatal(err)
	}
	row := motionRect(t, tt, "Beta")
	sampleX, sampleY := int(row.X+row.W-6), int(row.Y+row.H/2)
	tt.Advance(75 * time.Millisecond)
	mid := tt.Image()
	midSurface := mid.RGBAAt(sampleX, sampleY).R
	if midSurface <= bg.R+5 || midSurface >= 253 {
		t.Fatalf("expected reduced-motion fade at 75ms, got R=%d (bg=%d)", midSurface, bg.R)
	}
	if dark := darkestInRect(mid, row); dark >= midSurface-25 {
		t.Fatalf("reduced-motion entry hid option text: darkest=%d surface=%d", dark, midSurface)
	}
	tt.Advance(120 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	tt.Advance(75 * time.Millisecond)
	exitSurface := tt.Image().RGBAAt(sampleX, sampleY).R
	if exitSurface <= bg.R+5 || exitSurface >= 253 {
		t.Fatalf("expected reduced-motion exit fade at 75ms, got R=%d (bg=%d)", exitSurface, bg.R)
	}
	tt.Advance(120 * time.Millisecond)
	if got := tt.Image().RGBAAt(sampleX, sampleY).R; got != bg.R {
		t.Fatalf("reduced-motion exit left residual pixels: R=%d want %d", got, bg.R)
	}
}
