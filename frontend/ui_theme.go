package frontend

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

type uiSize int

const (
	sizeMiddle uiSize = iota
	sizeSmall
	sizeLarge
)

type uiElevation int

const (
	boxShadow uiElevation = iota
	boxShadowSecondary
	boxShadowTertiary
)

var shadowLayers = [3]struct{ y, blur, light, dark float32 }{
	boxShadow:          {12, 32, 0.10, 0.44},
	boxShadowSecondary: {8, 24, 0.08, 0.36},
	boxShadowTertiary:  {2, 8, 0.06, 0.24},
}

type uiTokens struct {
	Dark                                              bool
	BgContainer, BgElevated, BgLayout                 ui.Color
	Fill, FillSecondary, FillTertiary, FillQuaternary ui.Color
	Border, BorderSecondary                           ui.Color
	Text, TextSecondary, TextTertiary                 ui.Color
	TextQuaternary, TextDisabled, TextPlaceholder     ui.Color
	Primary, PrimaryHover, PrimaryActive, PrimaryBg   ui.Color
	Error, ErrorHover, ErrorActive, ErrorBg           ui.Color
	Success, Warning, Info                            ui.Color
	Blue, Cyan, Green, Orange, Purple                 ui.Color
	BorderRadius, BorderRadiusLG, BorderRadiusSM      float32
	FontSize, FontSizeSM                              float32
}

func makeTokens(dark bool) uiTokens {
	c := func(l, d ui.Color) ui.Color { return pick(dark, d, l) }
	bg := c(ui.RGB(255, 255, 255), ui.RGB(18, 18, 18))
	fill3 := c(ui.RGB(245, 245, 247), ui.RGB(28, 28, 30))
	muted, dim := c(ui.RGB(106, 106, 106), ui.RGB(152, 152, 157)), c(ui.RGB(158, 158, 164), ui.RGB(102, 102, 107))
	pri, errC, warn := c(ui.RGB(0, 113, 227), ui.RGB(41, 151, 255)), c(ui.RGB(201, 59, 66), ui.RGB(224, 93, 99)), c(ui.RGB(196, 102, 16), ui.RGB(255, 169, 56))
	return uiTokens{
		Dark: dark, BgContainer: bg, BgElevated: c(bg, fill3), BgLayout: bg,
		Fill: c(ui.RGB(232, 232, 237), ui.RGB(44, 44, 46)), FillSecondary: c(ui.RGB(239, 239, 242), ui.RGB(36, 36, 38)), FillTertiary: fill3, FillQuaternary: fill3,
		Border: c(ui.RGBA(24, 24, 24, 0.14), ui.RGBA(255, 255, 255, 0.16)), BorderSecondary: c(ui.RGBA(24, 24, 24, 0.08), ui.RGBA(255, 255, 255, 0.09)),
		Text: c(ui.RGB(24, 24, 24), ui.RGB(242, 242, 242)), TextSecondary: muted, TextTertiary: muted,
		TextQuaternary: dim, TextDisabled: dim, TextPlaceholder: dim,
		Primary: pri, PrimaryHover: c(ui.RGB(0, 98, 196), ui.RGB(71, 167, 255)), PrimaryActive: c(ui.RGB(0, 85, 172), ui.RGB(10, 132, 255)), PrimaryBg: pri.Alpha(pick(dark, float32(0.14), 0.10)),
		Error: errC, ErrorHover: c(ui.RGB(218, 72, 79), ui.RGB(240, 114, 120)), ErrorActive: c(ui.RGB(172, 44, 50), ui.RGB(201, 70, 76)), ErrorBg: errC.Alpha(pick(dark, float32(0.14), 0.08)),
		Success: pri, Warning: warn, Info: pri, Blue: pri, Cyan: c(ui.RGB(15, 118, 110), ui.RGB(90, 200, 190)), Green: c(ui.RGB(36, 138, 61), ui.RGB(48, 209, 88)), Orange: warn, Purple: muted,
		BorderRadius: 12, BorderRadiusLG: 20, BorderRadiusSM: 8, FontSize: 14, FontSizeSM: 14,
	}
}

var (
	lightTokens  = makeTokens(false)
	darkTokens   = makeTokens(true)
	uiLightTheme = lightTokens.Theme()
	uiDarkTheme  = darkTokens.Theme()
)

func (t *uiTokens) FillBorder() ui.Color { return pick(t.Dark, t.FillSecondary, t.Fill) }
func (t *uiTokens) Tint(c ui.Color, lightAlpha, darkAlpha float32) ui.Color {
	return c.Alpha(pick(t.Dark, darkAlpha, lightAlpha))
}

func (t *uiTokens) Theme() *ui.Theme {
	return &ui.Theme{
		Dark: t.Dark, Background: t.BgLayout, Surface: t.FillTertiary, SurfaceHover: t.FillSecondary, SurfacePressed: t.Fill,
		Border: t.FillBorder(), Text: t.Text, TextMuted: t.TextSecondary, Accent: t.Primary, AccentHover: t.PrimaryHover,
		AccentPressed: t.PrimaryActive, AccentText: t.BgLayout, Danger: t.Error, Warning: t.Warning, Success: t.Success,
		Selection: t.Tint(t.Primary, 0.18, 0.24), Focus: t.Info.Alpha(0.9), FocusRingWidth: 2, FocusRingOffset: 2,
		Scrollbar: t.TextQuaternary, ScrollbarWidth: 6, Radius: t.BorderRadius, Spacing: 4, FontSize: t.FontSize,
	}
}

func (t *uiTokens) Elevate(e ui.Element, level uiElevation) ui.Element {
	l := shadowLayers[level]
	return e.Shadow(0, l.y, l.blur, 0, ui.RGBA(0, 0, 0, pick(t.Dark, l.dark, l.light))).Shadow(0, 0, 0, 1, pick(t.Dark, ui.RGBA(255, 255, 255, 0.18), ui.RGBA(0, 0, 0, 0.05)))
}

func applyUITheme(c *ui.Context)       { c.SetTheme(pick(c.Theme().Dark, uiDarkTheme, uiLightTheme)) }
func tokensOf(c *ui.Context) *uiTokens { return pick(c.Theme().Dark, &darkTokens, &lightTokens) }

// Liquid Glass materials. Glass shows what the window painted under it, so
// it only reads as glass over content (e.g. a bar floating over a scroll).

// glassBar is the material of bars and capsules floating over content.
func glassBar() ui.Material { return glass.Glass{} }

// glassButton is the material of a pressable pane of glass.
func glassButton() ui.Material { return glass.Glass{Interactive: true} }

// glassPrimary is the material of a prominent, accent-tinted glass button.
func glassPrimary(tk *uiTokens) ui.Material {
	return glass.Glass{Tint: tk.Primary, Interactive: true}
}

// glassLens is the material of a selection travelling over glass, as a
// lens lifted off it.
func glassLens() ui.Material { return glass.Glass{Style: glass.Clear} }

// glassSky is the sky blue of a tinted glass button.
var glassSky = ui.Hex("#0ea5e9")

// glassTinted is the material of a glass button tinted with c, a solid
// color, of which a little of the glass shows.
func glassTinted(c ui.Color) ui.Material { return glass.Glass{Tint: c} }

// glassPanel is the material of large panes, clearer than a control's.
func glassPanel() ui.Material { return glass.Glass{Clarity: 0.5} }

// glassScrollEdge fades content scrolling under a top bar into the layout
// background, as macOS's soft scroll edge effect.
func glassScrollEdge(tk *uiTokens) ui.Material { return glass.ScrollEdge{Background: tk.BgLayout} }

// glassSelection is the fill marking the selected item on glass.
func (t *uiTokens) GlassSelection() ui.Color { return t.Text.Alpha(pick(t.Dark, float32(0.14), 0.07)) }
