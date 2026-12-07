package frontend

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

type tagVariant int

const (
	tagFilled tagVariant = iota
	tagOutlined
	tagBorderless
)

type tagColor string

const (
	tagOrange     tagColor = "orange"
	tagGreen      tagColor = "green"
	tagCyan       tagColor = "cyan"
	tagBlue       tagColor = "blue"
	tagPurple     tagColor = "purple"
	tagGray       tagColor = "gray"
	tagError      tagColor = "error"
	tagWarning    tagColor = "warning"
	tagSuccess    tagColor = "success"
	tagProcessing tagColor = "processing"
)

type tagProps struct {
	Variant tagVariant
	Color   tagColor
	Size    uiSize
	Round   bool
}

func tagToneColor(tk *uiTokens, color tagColor) (ui.Color, bool) {
	c, ok := map[tagColor]ui.Color{
		tagError: tk.Error, tagWarning: tk.Orange, tagOrange: tk.Orange, tagSuccess: tk.Success,
		tagProcessing: tk.Blue, tagBlue: tk.Blue, tagGreen: tk.Green, tagCyan: tk.Cyan, tagPurple: tk.Purple, tagGray: tk.TextSecondary,
	}[color]
	return c, ok
}

func uiTag(c *ui.Context, label string, p tagProps) ui.Element {
	tk := tokensOf(c)
	h, px, rad := pick(p.Size == sizeSmall, float32(24), 28), pick(p.Round, float32(12), pick(p.Size == sizeSmall, float32(8), 12)), pick(p.Round, float32(40), 8)
	tag := ui.Row(c).Gap(5).FontSize(tk.FontSizeSM).Height(h).PaddingX(px).Radius(rad)
	fg, tinted := tagToneColor(tk, p.Color)
	bg := pick(tinted, tk.Tint(fg, 0.11, 0.18), tk.FillTertiary)
	if !tinted {
		fg = tk.TextSecondary
	}
	if p.Variant == tagOutlined {
		tag.Background(pick(tinted, bg, tk.BgContainer)).Border(1, pick(tinted, bg, tk.BorderSecondary))
	} else if p.Variant != tagBorderless {
		tag.Background(bg)
	}
	return tag.TextColor(fg).Children(func() { ui.Text(c, label).SingleLine() })
}

type emptyProps struct {
	Icon               *ui.SVG
	Title, Description string
	Action             func()
}

func uiEmpty(c *ui.Context, p emptyProps) ui.Element {
	tk := tokensOf(c)
	return ui.Column(c).Gap(4).Padding(16, 8).AlignItems(ui.Center).FillWidth().Children(func() {
		if p.Icon != nil {
			ui.Icon(c, p.Icon).FontSize(32).TextColor(tk.TextQuaternary)
		}
		if p.Title != "" {
			ui.Text(c, p.Title).FontWeight(500).TextColor(tk.Text).TextAlign(ui.Center).Margin(8, 0, 0, 0)
		}
		if p.Description != "" {
			ui.Text(c, p.Description).FontSize(13).TextColor(tk.TextTertiary).TextAlign(ui.Center).MaxWidth(240)
		}
		if p.Action != nil {
			ui.Row(c).Margin(8, 0, 0, 0).Children(p.Action)
		}
	})
}

type imageProps struct {
	Width, Height   float32
	Loading, Failed bool
	Alt             string
	Gallery         *imageGallery
}

type imageViewer struct {
	open           bool
	index, quarter int
	scale          float32
}

type imageGallery struct {
	items  []ui.ImageSource
	viewer imageViewer
}

func uiImageGroup(c *ui.Context, content func(g *imageGallery)) ui.Element {
	root := ui.Box(c)
	g := ui.Local(root, "gallery", func() imageGallery { return imageGallery{} })
	g.items = g.items[:0]
	root.Children(func() { content(g) })
	g.viewer.render(c, tokensOf(c), g.items)
	return root
}

func uiImage(c *ui.Context, src ui.ImageSource, p imageProps) ui.Element {
	tk := tokensOf(c)
	if p.Loading {
		return ui.Box(c).Width(p.Width).Height(p.Height).Background(tk.FillSecondary).Radius(tk.BorderRadius).Shrink(0)
	}
	previewable := src != nil && !p.Failed
	root := pick(previewable, func() ui.Element { return ui.ButtonBase(c).Column().Cursor(ui.CursorZoomIn) }, func() ui.Element { return ui.Box(c) })()
	root.Width(p.Width).Height(p.Height).Radius(tk.BorderRadius).Clip().Shrink(0).Unselectable().Border(1, tk.BorderSecondary).Background(tk.FillTertiary)
	if p.Alt != "" {
		root.Label(p.Alt)
	}
	if p.Gallery != nil {
		idx := len(p.Gallery.items)
		p.Gallery.items = append(p.Gallery.items, src)
		if previewable && root.Clicked() {
			p.Gallery.viewer = imageViewer{open: true, index: idx, scale: 1}
		}
	}
	return root.Children(func() {
		if !previewable {
			ui.Row(c).Fill().Center().Background(tk.FillSecondary).TextColor(tk.TextTertiary).Children(func() { ui.Icon(c, iconImage()).FontSize(24) })
			return
		}
		ui.Image(c, src).Fit(ui.Cover).Fill()
	})
}

func (v *imageViewer) render(c *ui.Context, tk *uiTokens, items []ui.ImageSource) {
	if !v.open || len(items) == 0 {
		return
	}
	v.index, v.scale = min(max(v.index, 0), len(items)-1), max(v.scale, 1)
	step := func(d int) { v.index, v.scale, v.quarter = v.index+d, 1, 0 }
	ui.DialogBase(c, &v.open, func(backdrop, panel ui.Element) {
		backdrop.Padding(24).Background(tk.BgLayout.Alpha(0.9))
		if backdrop.OverlayShortcut(0, ui.KeyLeft) && v.index > 0 {
			step(-1)
		}
		if backdrop.OverlayShortcut(0, ui.KeyRight) && v.index < len(items)-1 {
			step(1)
		}
		panel.Column().Gap(12).AlignItems(ui.Center).MaxWidthPercent(95).MaxHeightPercent(95).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 10).Radius(999).Background(tk.BgElevated).Children(func() {
				if len(items) > 1 {
					uiClickIcon(c, iconChevronLeft(), actionIconProps{Title: "Previous", Disabled: v.index == 0}, func() { step(-1) })
					ui.Text(c, fmt.Sprintf("%d / %d", v.index+1, len(items))).FontSize(13).TextColor(tk.TextSecondary)
					uiClickIcon(c, iconChevronRight(), actionIconProps{Title: "Next", Disabled: v.index >= len(items)-1}, func() { step(1) })
				}
				uiClickIcon(c, iconRotateCcw(), actionIconProps{Title: "Rotate left"}, func() { v.quarter-- })
				uiClickIcon(c, iconRotateCw(), actionIconProps{Title: "Rotate right"}, func() { v.quarter++ })
				uiClickBtn(c, "-", buttonProps{Variant: buttonText, Size: sizeSmall, Disabled: v.scale <= 1}, func() { v.scale = max(1, v.scale/1.5) })
				uiClickBtn(c, "+", buttonProps{Variant: buttonText, Size: sizeSmall, Disabled: v.scale >= 6}, func() { v.scale = min(6, v.scale*1.5) })
				onClick(dialogCloseButton(c, tk, 16), func() { v.open = false })
			})
			ui.Image(c.Key(v.index), items[v.index]).MaxWidth(960).MaxHeight(680).Fit(ui.Contain).Scale(v.scale, v.scale).Rotate(float32(v.quarter * 90)).Label("Image preview")
		})
	})
}
