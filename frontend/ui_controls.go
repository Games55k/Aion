package frontend

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type buttonVariant int

const (
	buttonDefault buttonVariant = iota
	buttonPrimary
	buttonText
)

type buttonProps struct {
	Variant  buttonVariant
	Size     uiSize
	Danger   bool
	Disabled bool
}

func interactiveCursor(disabled bool) ui.Cursor {
	return pick(disabled, ui.CursorDefault, ui.CursorPointer)
}

func pickStateColor(e ui.Element, rest, hover, active ui.Color) ui.Color {
	return pick(e.Pressed(), active, pick(e.Hovered(), hover, rest))
}

func uiButton(c *ui.Context, label string, p buttonProps) ui.Element {
	return styleButton(c, ui.ButtonBase(c), label, p)
}

func styleButton(c *ui.Context, b ui.Element, label string, p buttonProps) ui.Element {
	tk := tokensOf(c)
	h, px, rad := float32(36), float32(16), tk.BorderRadius
	if p.Size == sizeSmall {
		h, px, rad = 28, 12, tk.BorderRadiusSM
	}
	b.Disabled(p.Disabled).Height(h).PaddingX(px).Gap(6).Radius(rad).FontSize(14).FontWeight(500).Cursor(interactiveCursor(p.Disabled))
	bg, border, fg := pickStateColor(b, tk.FillTertiary, tk.FillSecondary, tk.Fill), pickStateColor(b, tk.BorderSecondary, tk.Border, tk.Border), tk.Text
	switch {
	case p.Danger && p.Variant == buttonPrimary:
		bg, border, fg = pickStateColor(b, tk.Error, tk.ErrorHover, tk.ErrorActive), ui.Transparent, ui.RGB(255, 255, 255)
	case p.Danger:
		bg, border, fg = pickStateColor(b, pick(p.Variant == buttonText, ui.Transparent, tk.FillTertiary), tk.Error.Alpha(0.14), tk.Error.Alpha(0.20)), ui.Transparent, pickStateColor(b, tk.Error, tk.ErrorHover, tk.ErrorActive)
	case p.Variant == buttonPrimary:
		bg, border, fg = pickStateColor(b, tk.Primary, tk.PrimaryHover, tk.PrimaryActive), ui.Transparent, ui.RGB(255, 255, 255)
	case p.Variant == buttonText:
		bg, border = pickStateColor(b, ui.Transparent, tk.FillTertiary, tk.FillSecondary), ui.Transparent
	}
	b.Background(bg).Border(1, border).TextColor(fg)
	if label != "" {
		b.Children(func() { ui.Text(c, label).SingleLine() })
	}
	return b
}

type actionIconProps struct {
	Active, Danger, Disabled bool
	Title                    string
}

func uiActionIcon(c *ui.Context, svg *ui.SVG, p actionIconProps) ui.Element {
	return styleActionIcon(c, ui.ButtonBase(c), svg, p)
}

func styleActionIcon(c *ui.Context, b ui.Element, svg *ui.SVG, p actionIconProps) ui.Element {
	tk := tokensOf(c)
	b.Disabled(p.Disabled).Size(28, 28).Radius(8).Cursor(interactiveCursor(b.IsDisabled()))
	if p.Title != "" {
		b.Label(p.Title).Description(p.Title).Tooltip(p.Title)
	}
	bg, fg := pickStateColor(b, ui.Transparent, tk.FillTertiary, tk.FillSecondary), pickStateColor(b, tk.TextTertiary, tk.TextSecondary, tk.Text)
	if p.Active {
		bg = tk.FillSecondary
	}
	if p.Danger {
		fg = pickStateColor(b, tk.Error.Alpha(0.66), tk.Error, tk.ErrorActive)
	}
	return b.Background(bg).TextColor(fg).Children(func() { ui.Icon(c, svg).FontSize(18) })
}

// uiGlassSwitch is a switch toggling *on whose knob is Liquid Glass, as
// iOS 26's: at rest a white knob on the track, tinted with the accent
// while on. Pressed, or travelling, the knob lifts into an enlarged lens
// of clear glass, past the track, bending what is under it; its edges
// spring apart as a liquid selection's do (uiGlassSelection), so that it stretches on its way
// and wobbles as it lands, then sinks back into the white knob. c must
// carry the switch's key. With Reduce Motion the knob jumps.
func uiGlassSwitch(c *ui.Context, on *bool) ui.Element {
	tk := tokensOf(c)
	const w, h, in, kw = float32(42), float32(24), float32(2), float32(24)
	kh := h - 2*in
	sw := ui.SwitchBase(c, on).Size(w, h).Radius(h / 2).Shrink(0)
	target := pick(*on, w-in-kw, in)
	// The edge the knob moves towards leads.
	l := sw.AnimateTo("l", target, pick(*on, liquidTrailSpring, liquidLeadSpring))
	r := sw.AnimateTo("r", target+kw, pick(*on, liquidLeadSpring, liquidTrailSpring))
	pos := min(max((l-in)/(w-2*in-kw), 0), 1)
	off := tk.FillBorder().Mix(tk.Text, 0.15)
	sw.Background(off.Mix(tk.Primary, pos))

	traveling := abs32(l-target) > 0.5 || abs32(r-target-kw) > 0.5
	lifted := traveling || sw.Pressed()
	lift := sw.AnimateTo("lift", pick(lifted, float32(1), 0), pick(lifted, liquidLiftUp, liquidLiftDown))
	stretch := min(max((r-l)/kw-1, 0), 1)
	sx := 1 + 0.4*lift
	sy := (1 + 0.5*lift) * (1 - 0.25*stretch)
	shown := min(max(lift*3, 0), 1)

	sw.Children(func() {
		knob := ui.Box(c).Absolute().Left(l).Top(in).Width(max(r-l, 8)).Height(kh).PassThrough()
		knob.Children(func() {
			ui.Box(c).Absolute().Fill().Radius(kh/2).Background(ui.RGB(255, 255, 255)).
				Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.25)).Opacity(1 - shown)
			if shown > 0.01 {
				lens := ui.Box(c).Absolute().Fill().Radius(kh/2).TransformOrigin(0.5, 0.5).Scale(sx, max(sy, 0.6)).
					Opacity(shown).Material(glassLens())
				if !tk.Dark {
					lens.Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.16*shown))
				}
			}
		})
	})
	return sw
}

// Springs of a liquid selection's edges: the leading edge goes quickly,
// the trailing one follows late and overshoots, so that the selection
// stretches as it travels and wobbles as it lands, as a drop of liquid.
var (
	liquidLeadSpring  = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.12}}
	liquidTrailSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.3}}
	// The lens rises at once and sinks back with a jelly bounce.
	liquidLiftUp   = ui.Animation{Spring: ui.SpringOptions{Duration: 180 * time.Millisecond}}
	liquidLiftDown = ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.35}}
)

// liquidSelection is where a liquid selection is going.
type liquidSelection struct {
	window ui.Point
	x      float32 // the x of the item it goes to
	right  bool    // whether it last moved right
	landed bool    // whether it has reached that item since it left
}

// uiGlassSelection draws the selection of a row of items on glass, as
// the top nav's and a segmented control's, over sel, the selected item's
// last frame's box in the row's padding box; the row builds it among its
// items. At rest it is a translucent pill under the labels. Pressed, or
// travelling to another item, it lifts into a lens of clear Liquid Glass,
// enlarged; travelling, it passes over the labels, bending them, and its
// edges spring apart so that it stretches along its way and flattens as
// it does; then it lands under the labels with a wobble and sinks back
// into the pill. With Reduce Motion the selection jumps.
func uiGlassSelection(c *ui.Context, sel ui.Rect, pressed bool) {
	tk := tokensOf(c)
	ind := ui.Box(c.Key("liquid-selection")).Absolute().PassThrough()
	st := ui.Local(ind, "liquid", func() liquidSelection { return liquidSelection{} })
	width, height := c.Size()
	window := ui.Point{X: width, Y: height}
	if st.window != window {
		st.window = window
		ind.Jump("l", sel.X)
		ind.Jump("r", sel.X+sel.W)
		ind.Jump("lift", 0)
	}
	if sel.X != st.x {
		// The edge the selection moves towards leads.
		if st.x != 0 {
			st.right = sel.X > st.x
		}
		st.x, st.landed = sel.X, false
	}
	l := ind.AnimateTo("l", sel.X, pick(st.right, liquidTrailSpring, liquidLeadSpring))
	r := ind.AnimateTo("r", sel.X+sel.W, pick(st.right, liquidLeadSpring, liquidTrailSpring))
	if r-l < 8 {
		l, r = (l+r)/2-4, (l+r)/2+4
	}
	// Once it first reaches the item it has landed, though its wobble may
	// carry it past again, until it leaves for another.
	if abs32(l-sel.X) <= 1.5 && abs32(r-sel.X-sel.W) <= 1.5 {
		st.landed = true
	}
	traveling := !st.landed
	lifted := traveling || pressed
	lift := ind.AnimateTo("lift", pick(lifted, float32(1), 0), pick(lifted, liquidLiftUp, liquidLiftDown))
	// Stretched, the drop flattens, keeping about its volume.
	stretch := min(max((r-l)/sel.W-1, 0), 1)
	sx := 1 + 0.08*lift
	sy := (1 + 0.24*lift) * (1 - 0.22*stretch)
	shown := min(max(lift*3, 0), 1)

	// Travelling, the lens passes over the labels, bending them; landed, it
	// wobbles and sinks under them, which stay sharp.
	ind.Left(l).Width(r - l).Top(sel.Y).Height(sel.H).ZIndex(pick(traveling && shown > 0.05, 2, -1))
	ind.Children(func() {
		ui.Box(c).Absolute().Fill().Radius(40).TransformOrigin(0.5, 0.5).Scale(1, max(sy, 0.6)/(1+0.24*lift)).
			Background(tk.GlassSelection()).Opacity(1 - shown)
		if shown > 0.01 {
			lens := ui.Box(c).Absolute().Fill().Radius(40).TransformOrigin(0.5, 0.5).Scale(sx, max(sy, 0.6)).
				Opacity(shown).Material(glassLens())
			if !tk.Dark {
				// Clear glass over a white capsule: a shadow shows the lens lifted.
				lens.Shadow(0, 3, 12, 0, ui.RGBA(0, 0, 0, 0.14*shown))
			}
		}
	})
}

// liftGlass lifts a capsule of glass off the white light layout, over
// which the glass is nearly white, with a soft shadow.
func liftGlass(e ui.Element, tk *uiTokens) ui.Element {
	if !tk.Dark {
		e.Shadow(0, 2, 12, 0, ui.RGBA(0, 0, 0, 0.08))
	}
	return e
}

// uiGlassSegmented is a segmented control choosing *selected among
// labels, on a capsule of glass whose selection is liquid
// (uiGlassSelection). c must carry its key; it returns the track.
func uiGlassSegmented(c *ui.Context, selected *int, labels ...string) ui.Element {
	tk := tokensOf(c)
	seg := ui.SegmentedBase(c, selected, len(labels))
	track := seg.Track
	base := track.LayoutBounds()
	var sel ui.Rect
	pressed := false
	track.Gap(2).Padding(3).Radius(40).AlignItems(ui.Center).Material(glassBar()).Shrink(0).Children(func() {
		for i, label := range labels {
			s := seg.Segment(i).Height(28).PaddingX(14).Radius(40).Center().Cursor(ui.CursorPointer)
			active := i == *selected
			pressed = pressed || s.Pressed()
			if active {
				if b := s.LayoutBounds(); b.W > 0 && base.W > 0 {
					sel = ui.Rect{X: b.X - base.X, Y: b.Y - base.Y, W: b.W, H: b.H}
				} else {
					// Laid out for the first time: the pill stays on the segment.
					s.Background(tk.GlassSelection())
					c.Invalidate()
				}
			}
			fg := pick(active || s.Hovered(), tk.Text, tk.TextSecondary)
			s.TextColor(fg).Children(func() {
				ui.Text(c, label).FontSize(14).FontWeight(500).SingleLine()
			})
		}
		if sel.W > 0 {
			uiGlassSelection(c, sel, pressed)
		}
	})
	return liftGlass(track, tk)
}

// Springs of a bouncy glass button, by angular speed (rad/s) and damping
// ratio: the press, and the swell's width and height, which spring out of
// step so that the glass wobbles as a drop of jelly.
var (
	bouncePress  = omegaSpring(16, 0.6)
	bounceSwellX = omegaSpring(17, 0.42)
	bounceSwellY = omegaSpring(12, 0.34)
)

// omegaSpring is the spring of angular speed omega, in rad/s, and damping
// ratio zeta, below 1 bouncing, of a unit mass.
func omegaSpring(omega, zeta float64) ui.Animation {
	return ui.Animation{Spring: ui.SpringOptions{Stiffness: omega * omega, Damping: 2 * zeta * omega}}
}

// uiBouncyGlass builds e, a button, as bouncy glass filled with m, around
// content: the pointer over it grows it to 104%, and held (pressed, or its
// menu open) to 108%, at most 6 DIPs a side; its glass swells besides by
// 8% of its height, its width and height springing out of step, so that it
// wobbles like jelly as it grows and settles. Content scales evenly with
// the button and never distorts. The shadow under the glass deepens as it
// is held. With Reduce Motion it stays put.
func uiBouncyGlass(c *ui.Context, e ui.Element, m ui.Material, hovered, held bool, content func()) ui.Element {
	b := e.LayoutBounds()
	w, h := max(b.W, 1), max(b.H, 1)
	most := 1 + 12/w
	target := float32(1)
	switch {
	case held:
		target = min(1.08, most)
	case hovered:
		target = min(1.04, most)
	}
	s := e.AnimateTo("bounce-scale", target, bouncePress)
	p := e.AnimateTo("bounce-press", pick(held, float32(1), 0), bouncePress)
	swell := pick(hovered || held, float32(1), 0)
	grow := h * 0.08
	gx := e.AnimateTo("bounce-swell-x", swell, bounceSwellX) * grow
	gy := e.AnimateTo("bounce-swell-y", swell, bounceSwellY) * grow
	return e.TransformOrigin(0.5, 0.5).Scale(s, s).Children(func() {
		ui.Box(c).Absolute().Top(-gy).Bottom(-gy).Left(-gx).Right(-gx).Radius(max(h/2+gy, 1)).
			ZIndex(-1).PassThrough().Material(m).
			Shadow(0, 1.5+1.5*p, 5+4*p, 0, ui.RGBA(0, 0, 0, 0.066+0.054*p))
		content()
	})
}

type countSelection struct {
	fromWidth, fromCenter, shownWidth, shownCenter float32
	target                                         ui.Rect
	window                                         ui.Point
	index                                          int
	right                                          bool
	travel                                         float32
	duration                                       time.Duration
}

var selectionTrailEase = ui.CubicBezier(.5, .1, .25, 1)

func countTabSelection(c *ui.Context, tk *uiTokens, target ui.Rect, index int, keyboard bool) {
	pill := motionDecoration(c.Key("count-selection")).Absolute().ZIndex(-1).Radius(40).Background(tk.FillTertiary)
	st := ui.Local(pill, "selection", func() countSelection { return countSelection{index: index} })
	w, h := c.Size()
	window := ui.Point{X: w, Y: h}
	changed := index != st.index
	if changed {
		center := target.X + target.W/2
		st.fromWidth, st.fromCenter = st.shownWidth, st.shownCenter
		st.index, st.right, st.travel = index, center > st.fromCenter, max(1, abs32(center-st.fromCenter))
		st.duration = pick(keyboard, 200*time.Millisecond, 280*time.Millisecond)
	}
	if c.Preferences().ReduceMotion {
		if changed {
			pill.Jump("selection-opacity", 0)
		}
		pill.Opacity(pill.AnimateTo("selection-opacity", 1, reducedFade))
	}
	l, r := target.X, target.X+target.W
	// A different window or changed counters can give the same selection a
	// new box. Only choosing a different tab starts a flight.
	if st.target.W == 0 || window != st.window || c.Preferences().ReduceMotion ||
		!changed && target != st.target && pill.Settled("lead-left") && pill.Settled("lead-right") {
		pill.Jump("lead-left", l)
		pill.Jump("lead-right", r)
	}
	if st.duration > 0 {
		lead := ui.Animation{Duration: st.duration, Ease: continuityEase}
		trail := ui.Animation{Duration: st.duration, Ease: selectionTrailEase}
		l = pill.AnimateTo("lead-left", l, pick(st.right, trail, lead))
		r = pill.AnimateTo("lead-right", r, pick(st.right, lead, trail))
	}
	st.target, st.window = target, window
	width := max(1, r-l)
	st.shownWidth, st.shownCenter = width, (l+r)/2
	// A change in label width is part of the destination geometry. Only
	// the extra width between the travelling edges compresses the pill.
	progress := min(1, abs32(st.shownCenter-st.fromCenter)/max(1, st.travel))
	restWidth := st.fromWidth + (target.W-st.fromWidth)*progress
	stretch := min(1, max(0, width-restWidth)/max(1, .4*st.travel))
	if st.travel == 0 || width == target.W && l == target.X {
		stretch = 0
	}
	pill.Left(target.X).Top(target.Y).Size(target.W, target.H).TransformOrigin(0, .5).
		Transform(ui.Scaling(width/target.W, 1-.15*stretch).Then(ui.Translation(l-target.X, 0)))
}
