package frontend

import "github.com/egoist/mygo/ui"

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
// spring apart as the nav selection's do, so that it stretches on its way
// and wobbles as it lands, then sinks back into the white knob. c must
// carry the switch's key. With Reduce Motion the knob jumps.
func uiGlassSwitch(c *ui.Context, on *bool) ui.Element {
	tk := tokensOf(c)
	const w, h, in, kw = float32(42), float32(24), float32(2), float32(24)
	kh := h - 2*in
	sw := ui.SwitchBase(c, on).Size(w, h).Radius(h / 2).Shrink(0)
	target := pick(*on, w-in-kw, in)
	// The edge the knob moves towards leads.
	l := sw.AnimateTo("l", target, pick(*on, navTrailSpring, navLeadSpring))
	r := sw.AnimateTo("r", target+kw, pick(*on, navLeadSpring, navTrailSpring))
	pos := min(max((l-in)/(w-2*in-kw), 0), 1)
	off := tk.FillBorder().Mix(tk.Text, 0.15)
	sw.Background(off.Mix(tk.Primary, pos))

	traveling := abs32(l-target) > 0.5 || abs32(r-target-kw) > 0.5
	lifted := traveling || sw.Pressed()
	lift := sw.AnimateTo("lift", pick(lifted, float32(1), 0), pick(lifted, navLiftUp, navLiftDown))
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
