package frontend

import (
	"github.com/egoist/mygo/ui"
	"strconv"
)

func uiTooltip(_ *ui.Context, anchor ui.Element, text string) ui.Element {
	if text != "" {
		anchor.Description(text).Tooltip(text)
	}
	return anchor
}

type menuItem struct {
	Key, Label, Extra         string
	Icon                      *ui.SVG
	Danger, Disabled, Divider bool
}

type dropdownMenuProps struct {
	Items     []menuItem
	ItemsFunc func() []menuItem
}

func (p dropdownMenuProps) resolveItems() []menuItem {
	return pick(p.ItemsFunc != nil, p.ItemsFunc, func() []menuItem { return p.Items })()
}

func uiDropdownMenu(c *ui.Context, open *bool, p dropdownMenuProps, trigger func(t ui.Element)) string {
	m := ui.MenuBase(c, open)
	trigger(m.Trigger)
	return renderMenuPopup(c, m, p.resolveItems(), 6)
}

func uiContextMenu(c *ui.Context, target ui.Element, p dropdownMenuProps) string {
	open := ui.Local(target, "contextMenu", func() bool { return false })
	return renderMenuPopup(c, ui.ContextMenuBase(c, target, open), p.resolveItems(), 0)
}

func renderMenuPopup(c *ui.Context, m ui.MenuParts, items []menuItem, topMargin float32) string {
	tk, chosen := tokensOf(c), ""
	motion := popupAnimation(c, m.Trigger, m.Open(), topMargin == 0)
	m.Popup(func(panel ui.Element) {
		motion.panel(c, panel)
		observeMotionInput(c, panel)
		var highlighted ui.Element
		var fill ui.Color
		if topMargin > 0 {
			panel.Margin(topMargin, 0, 0, 0)
		}
		tk.Elevate(panel.Padding(4).Radius(tk.BorderRadius).MinWidth(220).Background(tk.BgElevated), boxShadowSecondary)
		panel.Children(func() {
			for i, it := range items {
				if it.Divider {
					ui.Box(c.Key(i)).Height(1).Margin(4, 0).AlignSelf(ui.Stretch).Background(tk.Border)
					continue
				}
				el := m.Item().Disabled(it.Disabled).Padding(6, 12).MinHeight(32).Radius(tk.BorderRadiusSM).AlignSelf(ui.Stretch).FontSize(14)
				fg, icon := pick(it.Danger, tk.Error, tk.Text), pick(it.Danger, tk.Error, tk.TextSecondary)
				if it.Disabled {
					fg, icon = tk.TextDisabled, tk.TextDisabled
					el.Opacity(.5)
				} else if el.Pressed() || el.Highlighted() {
					highlighted, fill = el, pick(el.Pressed(), tk.FillSecondary, pick(it.Danger, tk.ErrorBg, tk.FillTertiary))
				}
				el.TextColor(fg).Children(func() {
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
				if el.Clicked() && !it.Disabled {
					chosen = it.Key
				}
			}
			slidingHighlight(c, panel, highlighted, fill, tk.BorderRadiusSM)
		})
	})
	return chosen
}

type alertType int

const (
	alertInfo alertType = iota
	alertSuccess
	alertWarning
	alertError
)

type alertProps struct {
	Type        alertType
	Description string
}

func uiAlert(c *ui.Context, title string, p alertProps) ui.Element {
	tk := tokensOf(c)
	accent, icon := tk.Info, iconInfo
	switch p.Type {
	case alertSuccess:
		accent, icon = tk.Success, iconCircleCheck
	case alertWarning:
		accent, icon = tk.Warning, iconTriangleAlert
	case alertError:
		accent, icon = tk.Error, iconCircleX
	}
	hasDesc := p.Description != ""
	padY, padX, glyph := pick(hasDesc, float32(12), 10), pick(hasDesc, float32(14), 12), pick(hasDesc, float32(18), 16)
	return ui.Row(c).Gap(10).Padding(padY, padX).AlignSelf(ui.Stretch).AlignItems(ui.Start).Radius(tk.BorderRadius).FontSize(14).TextColor(tk.Text).Background(accent.Alpha(0.08)).InsetShadow(0, 0, 0, 1, accent.Alpha(0.14)).Children(func() {
		uiRow(c, 0, func() { ui.Icon(c, icon()).FontSize(glyph).TextColor(accent) }).Height(20).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, title).FontWeight(500).LineHeight(20.0 / 14)
			if hasDesc {
				ui.Text(c, p.Description).FontSize(13).LineHeight(20.0 / 13).TextColor(tk.TextSecondary)
			}
		})
	})
}

type modalProps struct {
	Title, OkText, CancelText, CloseLabel string
	Width                                 float32
	OkDisabled                            bool
	MotionOrigin                          *ui.Rect // nil for no transition, empty for a centered entrance
}

func uiDialogShell(c *ui.Context, open *bool, props modalProps, content func(panel ui.Element)) {
	tk := tokensOf(c)
	ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
		layoutDialogBackdrop(c, backdrop.Background(tk.BgContainer.Alpha(0.6)), props.MotionOrigin)
		tk.Elevate(panel.Width(pick(props.Width == 0, float32(520), props.Width)).MaxWidthPercent(100).MaxHeightPercent(100).Radius(24).Clip().Background(tk.BgElevated).TextColor(tk.Text).FontSize(tk.FontSize), boxShadow)
		content(panel)
	})
}

func uiModal(c *ui.Context, open *bool, p modalProps, content, onOk func()) {
	tk := tokensOf(c)
	uiDialogShell(c, open, p, func(panel ui.Element) {
		panel.Children(func() {
			if p.Title != "" {
				ui.Row(c).MinHeight(56).Padding(20, 64, 12, 24).Children(func() { ui.Text(c, p.Title).FontSize(18).FontWeight(700) })
			}
			ui.Scroll(c).Shrink(1).Children(func() {
				col := ui.Column(c).Padding(0, 24, 20, 24)
				if p.Title == "" {
					col.Padding(24)
				}
				col.Children(content)
			})
			ui.Row(c).Gap(12).Padding(16, 24, 24, 24).Justify(ui.End).Children(func() {
				uiClickBtn(c, textOr(p.CancelText, "Cancel"), buttonProps{}, func() { *open = false })
				uiClickBtn(c, textOr(p.OkText, "OK"), buttonProps{Variant: buttonPrimary, Disabled: p.OkDisabled}, onOk)
			})
			onClick(dialogCloseButton(c, tk, 18).Label(textOr(p.CloseLabel, "Close")).Absolute().Top(16).Right(16).Radius(12), func() { *open = false })
		})
	})
}

func dialogCloseButton(c *ui.Context, tk *uiTokens, glyph float32) ui.Element {
	b := hoverBg(ui.ButtonBase(c).Label("Close").Size(32, 32).Radius(8).Cursor(ui.CursorPointer), tk.FillSecondary)
	return b.TextColor(pick(b.Hovered(), tk.Text, tk.TextTertiary)).Children(func() { ui.Icon(c, iconX()).FontSize(glyph) })
}

func pick[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}

func onChange[T comparable](v *T, render, fn func()) {
	before := *v
	render()
	if *v != before {
		fn()
	}
}

func onClick(el ui.Element, fn func()) {
	if el.Clicked() {
		fn()
	}
}

func onSubmit(el ui.Element, fn func()) {
	if el.Submitted() {
		fn()
	}
}

func onChanged(el ui.Element, fn func()) {
	if el.Changed() {
		fn()
	}
}

func uiClickBtn(c *ui.Context, label string, p buttonProps, fn func()) {
	onClick(uiButton(c, label, p), fn)
}

func uiClickIcon(c *ui.Context, svg *ui.SVG, p actionIconProps, fn func()) {
	onClick(uiActionIcon(c, svg, p), fn)
}

func hoverBg(el ui.Element, bg ui.Color) ui.Element {
	if el.Hovered() {
		el.Background(bg)
	}
	return el
}

func uiAlertIf(cond bool, c *ui.Context, title string, p alertProps) {
	if cond {
		uiAlert(c, title, p)
	}
}

func onSelect(c *ui.Context, val *string, p selectProps, label string, fn func()) {
	onChange(val, func() { uiSelect(c, val, p).Label(label) }, fn)
}

func onSwitch(c *ui.Context, val *bool, label string, fn func()) {
	onChange(val, func() { uiGlassSwitch(c, val).Cursor(ui.CursorPointer).Label(label) }, fn)
}

func textOr(s, fallback string) string { return pick(s == "", fallback, s) }

func uiCol(c *ui.Context, gap float32, fn func()) ui.Element {
	return ui.Column(c).Gap(gap).AlignSelf(ui.Stretch).Children(fn)
}

func uiRow(c *ui.Context, gap float32, fn func()) ui.Element {
	return ui.Row(c).Gap(gap).AlignItems(ui.Center).Children(fn)
}

func moduleFocusRequest(c *ui.Context) *bool {
	return ui.Local(c.Root(), "module-landing-focus", func() bool { return false })
}

func takeModuleFocus(c *ui.Context, el ui.Element) {
	request := moduleFocusRequest(c)
	if *request {
		el.Focus(ui.FocusOptions{PreventScroll: true})
		*request = false
	}
}

func uiH2(c *ui.Context, tk *uiTokens, s string) ui.Element {
	heading := ui.Text(c, s).FontSize(18).FontWeight(700).TextColor(tk.Text).SingleLine().Role(ui.RoleHeading).Level(2).TabStop(false).FocusRing(false)
	takeModuleFocus(c, heading)
	return heading
}

func uiField(c *ui.Context, tk *uiTokens, label string, body func()) {
	ui.Column(c).Gap(4).FillWidth().Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(tk.TextSecondary)
		body()
	})
}

func uiFieldInput(c *ui.Context, tk *uiTokens, title string, v *string, p inputProps, a11y string) (el ui.Element) {
	uiField(c, tk, title, func() { el = uiInput(c, v, p).Label(a11y) })
	return el
}

func uiFieldTextArea(c *ui.Context, tk *uiTokens, title string, v *string, p textAreaProps, a11y string) (el ui.Element) {
	uiField(c, tk, title, func() { el = uiTextArea(c, v, p).Label(a11y) })
	return el
}

func uiFieldSelect(c *ui.Context, tk *uiTokens, title string, v *string, p selectProps, a11y string) (el ui.Element) {
	uiField(c, tk, title, func() { el = uiSelect(c, v, p).Label(a11y) })
	return el
}

func uiRowBetween(c *ui.Context, gap float32, content func()) ui.Element {
	return uiRow(c, gap, content).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch)
}

func uiWidthBox(c *ui.Context, w float32, content func()) ui.Element {
	return ui.Box(c).Width(w).Children(content)
}

func uiGrowCol(c *ui.Context, content func()) ui.Element {
	return ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(content)
}

type uiFieldSpec struct {
	label string
	body  func()
}

func uiFieldCols(c *ui.Context, tk *uiTokens, gap float32, cols ...uiFieldSpec) ui.Element {
	return ui.Row(c).Gap(gap).AlignItems(ui.Start).AlignSelf(ui.Stretch).Children(func() {
		for _, col := range cols {
			uiGrowCol(c, func() { uiField(c, tk, col.label, col.body) })
		}
	})
}

func uiBusyBanner(c *ui.Context, tk *uiTokens, key string, w *Workbench, fs float32) {
	if !w.IsBusy() {
		return
	}
	uiRowBetween(c.Key(key), 12, func() {
		ui.Text(c, w.BusyLabel()).FontSize(fs).FontWeight(500).TextColor(tk.Text).Grow(1).SingleLine()
		uiClickBtn(c, "取消操作", buttonProps{Size: sizeSmall}, w.CancelBusyTask)
	}).Padding(12, 16).Radius(12).Background(tk.PrimaryBg)
}

type countTab struct {
	key, label, name string
	count            int
}

// The row owns one selection. Buttons keep their original layout and focus
// order even while the two edges of the selection are travelling.
func uiCountTabs(c *ui.Context, tk *uiTokens, track ui.Element, tabs []countTab, selected string, h, px float32, weight int, keyboard bool, choose func(string)) int {
	index := 0
	base := track.LayoutBounds()
	var sel ui.Rect
	track.Gap(4).AlignItems(ui.Center).Children(func() {
		for i, tab := range tabs {
			active := tab.key == selected
			btn := ui.ButtonBase(c.Key(tab.key)).Height(h).Padding(4, px).Gap(6).Radius(40).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(tab.name)
			if active {
				takeModuleFocus(c, btn)
				index = i
				if b := btn.LayoutBounds(); b.W > 0 && base.W > 0 {
					sel = ui.Rect{X: b.X - base.X, Y: b.Y - base.Y, W: b.W, H: b.H}
				} else {
					btn.Background(tk.FillTertiary)
					c.Invalidate()
				}
			}
			btn.TextColor(pick(active || btn.Hovered(), tk.Text, tk.TextSecondary)).FontWeight(pick(active, weight, 500)).Children(func() {
				ui.Text(c, tab.label).FontSize(14).SingleLine()
				ui.Text(c, strconv.Itoa(tab.count)).Font("monospace").FontSize(14).TextColor(tk.TextSecondary).SingleLine()
			})
			if btn.Clicked() {
				choose(tab.key)
			}
		}
		if sel.W > 0 {
			countTabSelection(c, tk, sel, index, keyboard)
		}
	})
	return index
}
