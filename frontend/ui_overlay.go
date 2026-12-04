package frontend

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type overlayPlacement int

const (
	placementTop overlayPlacement = iota
	placementBottom
)

func (p overlayPlacement) side() motionSide {
	if p == placementBottom {
		return sideBottom
	}
	return sideTop
}

func attachOverlay(e, anchor ui.Element, p overlayPlacement, gap float32) {
	if p == placementBottom {
		e.AttachTo(anchor, ui.AnchorBottom, ui.AnchorTop).Margin(gap, 0, 0, 0)
	} else {
		e.AttachTo(anchor, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, gap, 0)
	}
	e.AttachedOrigin()
}

type popoverProps struct {
	Placement overlayPlacement
}

func uiPopover(c *ui.Context, anchor ui.Element, open *bool, p popoverProps, content func()) ui.Element {
	if anchor.Clicked() {
		*open = !*open
	}
	tk := tokensOf(c)
	return ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		attachOverlay(panel, anchor, p.Placement, 6)
		panel.Padding(12).Radius(tk.BorderRadius).MinWidth(120).
			Background(tk.BgElevated).TextColor(tk.Text).FontSize(tk.FontSize).
			Transition(towardSide(popupTransition(), p.Placement.side()))
		tk.Elevate(panel, boxShadowSecondary)
		panel.Children(content)
	})
}

var tipContentTransition = ui.ElementTransition{Duration: 120 * time.Millisecond, Ease: easeOut, Enter: &ui.Motion{}}

func tipTransition(p overlayPlacement) ui.ElementTransition {
	tr := towardSide(tooltipTransition(), p.side())
	tr.Colors = true
	return tr
}

func uiTooltip(c *ui.Context, anchor ui.Element, text string) ui.Element {
	if text == "" {
		return ui.Element{}
	}
	anchor.Description(text)
	tk := tokensOf(c)
	return ui.TooltipBase(c, anchor, func(tip ui.Element) {
		attachOverlay(tip, anchor, placementTop, 6)
		tip.Padding(4, 8).Radius(tk.BorderRadiusSM).MaxWidth(320).
			Background(tk.BgElevated).TextColor(tk.TextLabel).FontSize(tk.FontSizeSM).
			Transition(tipTransition(placementTop))
		tk.Elevate(tip, boxShadowTertiary)
		tip.Children(func() {
			ui.Row(c.Key(text)).Gap(6).Transition(tipContentTransition).Children(func() {
				ui.Text(c, text)
			})
		})
	})
}

type menuItem struct {
	Key      string
	Label    string
	Icon     *ui.SVG
	Extra    string
	Danger   bool
	Disabled bool
	Divider  bool
}

type dropdownMenuProps struct {
	Items     []menuItem
	ItemsFunc func() []menuItem
}

func (p dropdownMenuProps) resolveItems() []menuItem {
	if p.ItemsFunc != nil {
		return p.ItemsFunc()
	}
	return p.Items
}

var menuItemTransition = ui.ElementTransition{Duration: 150 * time.Millisecond, Ease: easeOut, Colors: true}

func staggeredPopupItemTransition(index int) ui.ElementTransition {
	capped := min(max(index, 0), 8)
	anim := ui.Animation{
		Duration:  popupItemFadeDuration,
		Ease:      easeOut,
		Delay:     popupItemStaggerBaseDelay + time.Duration(capped)*popupItemStaggerStep,
		NonMotion: true,
	}
	return ui.ElementTransition{
		Animation:    &anim,
		ExitDuration: -1,
		ExitDelay:    -1,
		Colors:       true,
		Enter:        &ui.Motion{},
	}
}

type slidingHighlightState struct {
	hasTarget bool
	lastKey   string
	curX      float32
	curY      float32
	curW      float32
	curH      float32
	curAlpha  float32
}

func applySlidingHighlight(c *ui.Context, container ui.Element, st *slidingHighlightState, activeKey string, activeRect ui.Rect, color ui.Color, radius float32) {
	if c.Instant() {
		return
	}
	contRect := container.Bounds()
	if contRect.W <= 0 || contRect.H <= 0 {
		return
	}

	fadeAnim := ui.Animation{
		Duration:  120 * time.Millisecond,
		Ease:      easeOut,
		NonMotion: true,
	}
	if activeKey == "" || activeRect.W <= 0 || activeRect.H <= 0 {
		if !st.hasTarget {
			return
		}
		alpha := container.AnimateTo("hl-alpha", 0, fadeAnim)
		st.curAlpha = alpha
		if alpha <= 0.001 {
			st.hasTarget = false
			st.lastKey = ""
			return
		}
		paintSlidingHighlight(container, st.curX, st.curY, st.curW, st.curH, color, alpha, radius)
		return
	}

	localX := activeRect.X - contRect.X
	localY := activeRect.Y - contRect.Y
	localW := activeRect.W
	localH := activeRect.H

	if !st.hasTarget {
		st.hasTarget = true
		st.lastKey = activeKey
		st.curX = container.Jump("hl-x", localX)
		st.curY = container.Jump("hl-y", localY)
		st.curW = container.Jump("hl-w", localW)
		st.curH = container.Jump("hl-h", localH)
		container.Jump("hl-alpha", 0)
	} else if activeKey != st.lastKey {
		st.lastKey = activeKey
	}

	moveAnim := ui.Animation{Duration: popupHighlightMoveDuration, Ease: ui.EaseInOut}
	st.curX = container.AnimateTo("hl-x", localX, moveAnim)
	st.curY = container.AnimateTo("hl-y", localY, moveAnim)
	st.curW = container.AnimateTo("hl-w", localW, moveAnim)
	st.curH = container.AnimateTo("hl-h", localH, moveAnim)
	st.curAlpha = container.AnimateTo("hl-alpha", 1, fadeAnim)

	paintSlidingHighlight(container, st.curX, st.curY, st.curW, st.curH, color, st.curAlpha, radius)
}

func paintSlidingHighlight(container ui.Element, x, y, w, h float32, color ui.Color, alpha, radius float32) {
	if alpha <= 0.001 || w <= 0 || h <= 0 || color.A == 0 {
		return
	}
	fill := color.Alpha(float32(color.A) / 255 * alpha)
	container.Draw(func(p *ui.Painter, cr ui.Rect) {
		p.Fill(ui.Rect{X: cr.X + x, Y: cr.Y + y, W: w, H: h}, fill, radius)
	})
}

func uiDropdownMenu(c *ui.Context, open *bool, p dropdownMenuProps, trigger func(t ui.Element)) string {
	tk := tokensOf(c)
	m := ui.MenuBase(c, open)
	trigger(m.Trigger)
	chosen := ""
	m.Popup(func(panel ui.Element) {
		panel.Margin(6, 0, 0, 0).Padding(4).Radius(tk.BorderRadius).MinWidth(220).
			Background(tk.BgElevated).Transition(popupTransition()).AttachedOrigin()
		tk.Elevate(panel, boxShadowSecondary)
		panel.Children(func() { menuRows(c, tk, panel, m, p.resolveItems(), &chosen) })
	})
	return chosen
}

func renderMenuItem(c *ui.Context, tk *uiTokens, m ui.MenuParts, it menuItem, idx int, useStaticHighlight bool) ui.Element {
	item := m.Item().Disabled(it.Disabled).
		PaddingY(6).PaddingX(12).MinHeight(32).Radius(tk.BorderRadiusSM).AlignSelf(ui.Stretch).
		FontSize(14).Transition(staggeredPopupItemTransition(idx))
	fg, icon := tk.Text, tk.TextSecondary
	if it.Danger {
		fg, icon = tk.Error, tk.Error
	}
	switch {
	case it.Disabled:
		fg, icon = tk.TextDisabled, tk.TextDisabled
		item.Opacity(0.5)
	case item.Pressed():
		item.Background(tk.FillSecondary)
	case useStaticHighlight && item.Highlighted() && it.Danger:
		item.Background(tk.ErrorBg)
	case useStaticHighlight && item.Highlighted():
		item.Background(tk.FillTertiary)
	}
	item.TextColor(fg)
	item.Children(func() {
		ui.Row(c).Grow(1).Children(func() {
			if it.Icon != nil {
				ui.Icon(c, it.Icon).FontSize(14).TextColor(icon).Margin(0, 12, 0, 0)
			}
			ui.Text(c, it.Label).Grow(1).SingleLine()
			if it.Extra != "" {
				ui.Text(c, it.Extra).Font("monospace").FontSize(12).TextColor(tk.TextTertiary).Padding(0, 0, 0, 16).SingleLine()
			}
		})
	})
	return item
}

func uiContextMenu(c *ui.Context, target ui.Element, p dropdownMenuProps) string {
	tk := tokensOf(c)
	open := ui.Local(target, "contextMenu", func() bool { return false })
	m := ui.ContextMenuBase(c, target, open)
	chosen := ""
	m.Popup(func(panel ui.Element) {
		panel.Padding(4).Radius(tk.BorderRadius).MinWidth(220).
			Background(tk.BgElevated).Transition(popupTransition()).AttachedOrigin()
		tk.Elevate(panel, boxShadowSecondary)
		panel.Children(func() { menuRows(c, tk, panel, m, p.resolveItems(), &chosen) })
	})
	return chosen
}

func menuRows(c *ui.Context, tk *uiTokens, container ui.Element, m ui.MenuParts, items []menuItem, chosen *string) {
	hlState := ui.Local(container, "menu-hl", func() slidingHighlightState { return slidingHighlightState{} })
	useStatic := c.Instant() || container.Bounds().W <= 0
	hlKey := ""
	var hlRect ui.Rect
	hlColor := tk.FillTertiary

	rowIdx := 0
	for i, it := range items {
		if it.Divider {
			ui.Box(c.Key(i)).Height(1).Margin(4, 0).AlignSelf(ui.Stretch).Background(tk.Border)
			continue
		}
		el := renderMenuItem(c.Key(i), tk, m, it, rowIdx, useStatic)
		rowIdx++
		if !it.Disabled && el.Highlighted() {
			hlKey = it.Key
			if hlKey == "" {
				hlKey = it.Label
			}
			hlRect = el.Bounds()
			if it.Danger {
				hlColor = tk.ErrorBg
			} else {
				hlColor = tk.FillTertiary
			}
		}
		if el.Clicked() && !it.Disabled {
			*chosen = it.Key
		}
	}
	applySlidingHighlight(c, container, hlState, hlKey, hlRect, hlColor, tk.BorderRadiusSM)
}
