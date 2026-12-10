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
	bounds ui.Rect
}

func (*motionLayer) EffectMargin() ui.Point { return ui.Point{X: 4, Y: 4} }

func (l *motionLayer) PaintEffect(p *ui.Painter, box ui.Rect, bitmap *ui.Bitmap, inset ui.Point) {
	l.bitmap, l.bounds = bitmap, box
	l.pixels = ui.Rect{X: inset.X, Y: inset.Y, W: box.W * p.Scale(), H: box.H * p.Scale()}
}

func (l *motionLayer) draw(p *ui.Painter, box ui.Rect) {
	l.drawAlpha(p, box, 1)
}

func (l *motionLayer) drawAlpha(p *ui.Painter, box ui.Rect, alpha float32) {
	if alpha <= 0 || l.bitmap == nil || l.pixels.W <= 0 || l.pixels.H <= 0 {
		return
	}
	// Include the focus ring and sample from the same pixel phase as the live
	// element. The texture belongs to MyGo's renderer, including on Retina.
	w, h := l.bitmap.Size()
	sx, sy := box.W/l.pixels.W, box.H/l.pixels.H
	dst := ui.Rect{X: box.X - l.pixels.X*sx, Y: box.Y - l.pixels.Y*sy, W: float32(w) * sx, H: float32(h) * sy}
	p.ImageRegion(l.bitmap, ui.Rect{}, dst, ui.ImageOptions{Tint: ui.RGB(255, 255, 255).Alpha(alpha)})
}

func motionDecoration(c *ui.Context) ui.Element {
	return ui.Box(c).IgnoreInput(true).PassThrough().AccessHidden(true)
}

// Paint the live panel around its attachment point without transforming its
// hit region. MyGo can transform the native Exit since that copy is inert.
type popupProjection struct {
	anchor   ui.Rect
	progress float32
}

func (popupProjection) EffectMargin() ui.Point { return ui.Point{X: 72, Y: 72} }
func (fx popupProjection) PaintEffect(p *ui.Painter, box ui.Rect, bitmap *ui.Bitmap, inset ui.Point) {
	scale := .90 + .10*fx.progress
	ax := box.X
	if abs32(box.X+box.W-fx.anchor.X-fx.anchor.W) < abs32(box.X-fx.anchor.X) {
		ax += box.W
	}
	ay, dy := box.Y, -4*(1-fx.progress)
	if box.Y+box.H/2 < fx.anchor.Y+fx.anchor.H/2 {
		ay, dy = box.Y+box.H, -dy
	}
	layer := motionLayer{}
	layer.PaintEffect(p, box, bitmap, inset)
	layer.draw(p, ui.Rect{X: ax + (box.X-ax)*scale, Y: ay + (box.Y-ay)*scale + dy, W: box.W * scale, H: box.H * scale})
}

type popupMotion struct {
	open                   bool
	duration               time.Duration
	anchor                 ui.Rect
	phase, position, cover float32
	window                 ui.Point
}

func popupAnimation(c *ui.Context, trigger ui.Element, open, atPointer bool) *popupMotion {
	m := ui.Local(trigger, "popup-motion", func() popupMotion { return popupMotion{} })
	// Closed triggers are ubiquitous on a board. Allocate channels only for
	// a trigger which has actually opened its popup.
	if !open && !m.open && m.phase == 0 {
		return m
	}
	w, h := c.Size()
	resized := m.window != (ui.Point{}) && m.window != (ui.Point{X: w, Y: h})
	m.window = ui.Point{X: w, Y: h}
	if open && !m.open {
		keyboard := trigger.FocusVisible()
		m.duration = pick(keyboard, 195*time.Millisecond, 260*time.Millisecond)
		m.anchor = trigger.Bounds()
		if atPointer && !keyboard {
			x, y, _ := trigger.PointerPosition()
			m.anchor.X, m.anchor.Y = trigger.LocalToWindow(x, y)
			m.anchor.W, m.anchor.H = 0, 0
		}
		if m.phase == 0 {
			trigger.Jump("popup-phase", 0)
			trigger.Jump("popup-position", 0)
		}
	}
	m.open = open
	target := pick(open, float32(1), 0)
	if resized {
		m.phase = trigger.Jump("popup-phase", target)
		m.position = trigger.Jump("popup-position", target)
		m.cover = trigger.Jump("popup-cover", 1-target)
		return m
	}
	if c.Preferences().ReduceMotion {
		m.phase = trigger.AnimateTo("popup-phase", target, reducedFade)
		m.position = trigger.Jump("popup-position", target)
	} else {
		m.cover = trigger.AnimateTo("popup-cover", 1-target, ui.Animation{Duration: m.duration * 3 / 10, Ease: ui.EaseInOut, NonMotion: true})
		m.phase = trigger.AnimateTo("popup-phase", target, ui.Animation{Duration: m.duration, Ease: ui.Linear})
		m.position = trigger.AnimateTo("popup-position", target, ui.Animation{Duration: m.duration, Ease: continuityEase})
	}
	return m
}

func (m *popupMotion) panel(c *ui.Context, panel ui.Element, radius float32) {
	if c.Preferences().ReduceMotion {
		// The native exit starts from the current group opacity. On a quick
		// reopen the trigger channel still holds the interrupted fade.
		panel.Opacity(m.phase).Transition(ui.ElementTransition{Colors: true, Duration: -1, Exit: &ui.Motion{}, ExitDuration: reducedFade.Duration})
		return
	}
	if m.position < 1 {
		panel.Effect(popupProjection{m.anchor, m.position})
	}
	surface := tokensOf(c).BgElevated
	// Exit retains the native panel and this paint callback after the menu
	// releases focus. Cover outgoing rows before the opaque shell lands.
	panel.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if m.cover > 0 {
			p.Fill(r, surface.Alpha(m.cover), radius)
		}
	})
	scale := .90 + .10*m.position
	panel.AttachedOrigin().Transition(ui.ElementTransition{Colors: true, Duration: -1, ExitDuration: m.duration, ExitEase: continuityEase,
		Exit: &ui.Motion{Scale: .90 / scale, Y: -4 * m.position, Opacity: 1, Flip: true}})
}

func (m *popupMotion) item(c *ui.Context, row ui.Element, index int, opacity float32) {
	if c.Preferences().ReduceMotion {
		row.Opacity(opacity)
		return
	}
	stagger := min(time.Duration(min(index, 3))*25*time.Millisecond, m.duration/2-45*time.Millisecond)
	delay := m.duration/2 + stagger
	elapsed := time.Duration(float32(m.duration) * m.phase)
	fade := min(1, max(0, float32(elapsed-delay)/float32(m.duration-delay)))
	row.Opacity(opacity * ui.EaseInOut(fade))
}

// Only the selected row owns the painted highlight. Its Match is local to
// the list and survives a change of row; all option hit regions stay put.
type rowHighlightMatch uint64

func slidingHighlight(c *ui.Context, list, row ui.Element, color ui.Color, radius float32) {
	if !row.Valid() {
		return
	}
	row.Children(func() {
		motionDecoration(c.Key("row-highlight")).Absolute().Top(0).Left(0).Right(0).Bottom(0).ZIndex(-1).Radius(radius).Background(color).
			Transition(ui.ElementTransition{Colors: true, Duration: 160 * time.Millisecond, Ease: ui.EaseInOut, Match: rowHighlightMatch(list.ID()), ScaleContent: true})
	})
}

type paneSlide float32

func (paneSlide) EffectMargin() ui.Point { return ui.Point{} }
func (dx paneSlide) PaintEffect(p *ui.Painter, r ui.Rect, bitmap *ui.Bitmap, inset ui.Point) {
	layer := motionLayer{}
	layer.PaintEffect(p, r, bitmap, inset)
	p.Clip(r, 0, func() {
		r.X += float32(dx)
		layer.draw(p, r)
	})
}

type paneExit struct {
	offset float32
	until  time.Time
}

type paneSelection struct {
	offset       float32
	exitDuration time.Duration
	exits        map[int]paneExit
	index        int
	window       ui.Point
}

// Animate only the keyed content inside its existing column. Exit retains
// the old pixels without retaining controls. The incoming page can receive
// input at its final position even during the delayed reveal.
func tabPane(c *ui.Context, host, pane ui.Element, index int, keyboard bool) ui.Element {
	w, h := c.Size()
	window := ui.Point{X: w, Y: h}
	st := ui.Local(host, "pane-selection", func() paneSelection { return paneSelection{index: index, window: window} })
	duration := pick(keyboard, 200*time.Millisecond, 280*time.Millisecond)
	changed := index != st.index
	if changed && window == st.window && !c.Preferences().ReduceMotion {
		if st.exits == nil {
			st.exits = make(map[int]paneExit)
		}
		st.exits[st.index] = paneExit{st.offset, c.Now().Add(st.exitDuration)}
		start := pick(index > st.index, float32(20), -20)
		// A quick return can reclaim an outgoing, still-visible pane.
		if old := st.exits[index]; c.Now().Before(old.until) {
			start = old.offset
		}
		pane.Jump("pane-offset", start)
	}
	if window != st.window {
		pane.Jump("pane-offset", 0)
	}
	st.index, st.window, st.exitDuration = index, window, duration*3/10
	if c.Preferences().ReduceMotion {
		return pane.Transition(fadeTransition())
	}
	dx := pane.AnimateTo("pane-offset", 0, ui.Animation{Duration: duration, Ease: continuityEase})
	st.offset = dx
	if dx != 0 {
		pane.Effect(paneSlide(dx))
	}
	return pane.Transition(ui.ElementTransition{Colors: true,
		Animation: &ui.Animation{Duration: duration / 2, Delay: duration / 2, Ease: continuityEase, NonMotion: true},
		Enter:     &ui.Motion{}, Exit: &ui.Motion{}, ExitDuration: duration * 3 / 10, ExitDelay: -1})
}

// modalMotion lives on the permanent workspace, so dismissing a modal
// releases its controls immediately and reversing it resumes the same tracks.
type modalMotion struct {
	open, reduced                       bool
	position, phase, outgoing, incoming float32
	duration                            time.Duration
	window                              ui.Point
}

func (m *modalMotion) update(c *ui.Context, driver ui.Element, key string, open bool, duration time.Duration) {
	target := pick(open, float32(1), 0)
	w, h := c.Size()
	window := ui.Point{X: w, Y: h}
	resized := m.window != (ui.Point{}) && window != m.window
	if open != m.open || m.duration == 0 {
		m.duration = max(time.Millisecond, time.Duration(float32(duration)*abs32(target-m.phase)))
	}
	m.open, m.reduced, m.window = open, c.Preferences().ReduceMotion, window
	if resized {
		m.position = driver.Jump(key+"-position", target)
		m.phase = driver.Jump(key+"-phase", target)
		m.incoming = driver.Jump(key+"-incoming", target)
		m.outgoing = driver.Jump(key+"-outgoing", 1-target)
		return
	}
	if m.reduced {
		m.position = driver.Jump(key+"-position", target)
		m.phase = driver.AnimateTo(key+"-phase", target, reducedFade)
		m.incoming, m.outgoing = m.phase, 1-m.phase
		driver.Jump(key+"-incoming", m.incoming)
		driver.Jump(key+"-outgoing", m.outgoing)
		return
	}
	m.phase = driver.AnimateTo(key+"-phase", target, ui.Animation{Duration: m.duration, Ease: ui.Linear, NonMotion: true})
	m.position = driver.AnimateTo(key+"-position", target, ui.Animation{Duration: m.duration, Ease: continuityEase})
	in, out := ui.Animation{Duration: m.duration / 2, Delay: m.duration / 2, Ease: ui.EaseInOut, NonMotion: true}, ui.Animation{Duration: m.duration * 3 / 10, Ease: ui.EaseInOut, NonMotion: true}
	if !open {
		in, out = out, in
	}
	m.incoming = driver.AnimateTo(key+"-incoming", target, in)
	m.outgoing = driver.AnimateTo(key+"-outgoing", 1-target, out)
}

func (m *modalMotion) moving() bool {
	target := pick(m.open, float32(1), 0)
	return m.phase != target || m.position != target || m.incoming != target || m.outgoing != 1-target
}

func mixRect(a, b ui.Rect, k float32) ui.Rect {
	return ui.Rect{X: a.X + (b.X-a.X)*k, Y: a.Y + (b.Y-a.Y)*k, W: a.W + (b.W-a.W)*k, H: a.H + (b.H-a.H)*k}
}

func paintModalSurface(p *ui.Painter, tk *uiTokens, r ui.Rect, radius, elevation, opacity float32) {
	shadow := shadowLayers[boxShadow]
	p.Shadow(r, radius, 0, shadow.y*elevation, shadow.blur*elevation, 0, ui.RGBA(0, 0, 0, pick(tk.Dark, shadow.dark, shadow.light)*elevation*opacity))
	p.Shadow(r, radius, 0, 0, 0, 1, pick(tk.Dark, ui.RGBA(255, 255, 255, .18), ui.RGBA(0, 0, 0, .05)).Alpha(elevation*opacity))
	p.Fill(r, tk.BgElevated.Alpha(opacity), radius)
}
