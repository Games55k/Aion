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
