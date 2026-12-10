package frontend

import (
	"time"

	"github.com/egoist/mygo/ui"
)

var (
	continuityEase = ui.CubicBezier(.32, .72, 0, 1)
	reducedFade    = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseInOut, NonMotion: true}
)

// Menu choices and board controls can be in different overlay trees. Keep
// the input modality in the window so a keyboard move uses the shorter trip.
func observeMotionInput(c *ui.Context, region ui.Element) *bool {
	keyboard := ui.Local(c.Root(), "motion-input-keyboard", func() bool { return false })
	region.ObserveInput(func(e ui.InputEvent) {
		switch e.Kind {
		case ui.InputKeyDown:
			*keyboard = true
		case ui.InputPointerDown:
			*keyboard = false
		}
	})
	return keyboard
}

func arrivingEase(progress float32) float32 {
	return ui.EaseInOut(max(0, 2*progress-1))
}

func fadeTransition() ui.ElementTransition {
	return ui.ElementTransition{Colors: true, Animation: &reducedFade, Enter: &ui.Motion{}, Exit: &ui.Motion{}}
}

// A motionLayer lets a passive element present the live controls in another
// element. MyGo normally hit-tests a Fly at its painted position. Only the
// presentation flies here; input, labels, focus and drag slots stay in layout.
type motionLayer struct {
	bitmap *ui.Bitmap
	pixels ui.Rect
}

func (*motionLayer) EffectMargin() ui.Point { return ui.Point{X: 4, Y: 4} }

func (l *motionLayer) PaintEffect(p *ui.Painter, box ui.Rect, bitmap *ui.Bitmap, inset ui.Point) {
	l.bitmap = bitmap
	l.pixels = ui.Rect{X: inset.X, Y: inset.Y, W: box.W * p.Scale(), H: box.H * p.Scale()}
}

func (l *motionLayer) draw(p *ui.Painter, box ui.Rect) {
	if l.bitmap == nil || l.pixels.W <= 0 || l.pixels.H <= 0 {
		return
	}
	// Include the focus ring and sample from the same pixel phase as the live
	// element. The texture belongs to MyGo's renderer, including on Retina.
	w, h := l.bitmap.Size()
	sx, sy := box.W/l.pixels.W, box.H/l.pixels.H
	dst := ui.Rect{X: box.X - l.pixels.X*sx, Y: box.Y - l.pixels.Y*sy, W: float32(w) * sx, H: float32(h) * sy}
	p.ImageRegion(l.bitmap, ui.Rect{}, dst, ui.ImageOptions{})
}

func motionDecoration(c *ui.Context) ui.Element {
	return ui.Box(c).IgnoreInput(true).PassThrough().AccessHidden(true)
}
