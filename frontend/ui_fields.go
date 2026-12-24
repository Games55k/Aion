package frontend

import (
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type inputProps struct {
	Size        uiSize
	Placeholder string
	Invalid     bool
}

type textAreaProps struct {
	Placeholder      string
	MinRows, MaxRows int
	Invalid          bool
}

type searchBarProps struct {
	Placeholder, ShortKey string
	ShortcutMods          ui.Modifiers
	ShortcutKey           ui.Key
	Size                  uiSize
}

func modKey() ui.Modifiers {
	return pick(runtime.GOOS == "darwin" || runtime.GOOS == "ios", ui.Super, ui.Ctrl)
}

func styleTextInput(c *ui.Context, root, inp ui.Element, placeholder string, invalid bool) ui.Element {
	tk := tokensOf(c)
	inp.Placeholder(placeholder).FocusRing(false)
	focused := inp.Focused()
	inp.PlaceholderColor(pick(focused, ui.Transparent, tk.TextPlaceholder))
	bg := pick(focused, tk.BgContainer, pick(root.Hovered(), tk.FillSecondary, tk.FillTertiary))
	border := pick(invalid, tk.Error, pick(focused, tk.Primary, ui.Transparent))
	root.Radius(tk.BorderRadius).FontSize(14).TextColor(tk.Text).Cursor(ui.CursorText).Background(bg).Border(1, border)
	return inp
}

func uiInput(c *ui.Context, value *string, p inputProps) ui.Element {
	root := ui.Row(c).MinHeight(pick(p.Size == sizeSmall, float32(32), 36)).PaddingX(pick(p.Size == sizeSmall, float32(8), 12)).AlignItems(ui.Center).FillWidth()
	var inp ui.Element
	root.Children(func() { inp = ui.TextInputBase(c, value).Grow(1) })
	return styleTextInput(c, root, inp, p.Placeholder, p.Invalid)
}

func uiTextArea(c *ui.Context, value *string, p textAreaProps) ui.Element {
	root := ui.Column(c).Padding(8, 12).FillWidth()
	var inp ui.Element
	root.Children(func() { inp = ui.TextAreaBase(c, value).Lines(max(p.MinRows, 2), max(p.MaxRows, 8)) })
	return styleTextInput(c, root, inp, p.Placeholder, p.Invalid)
}

func uiSearchBar(c *ui.Context, query *string, p searchBarProps) ui.Element {
	tk := tokensOf(c)
	root := ui.Row(c).MinHeight(pick(p.Size == sizeSmall, float32(32), 36)).PaddingX(pick(p.Size == sizeSmall, float32(8), 12)).Gap(6).AlignItems(ui.Center).FillWidth()
	var inp ui.Element
	root.Children(func() {
		ui.Icon(c, iconSearch()).TextColor(tk.TextPlaceholder).Shrink(0)
		inp = ui.TextInputBase(c, query).Grow(1)
		scMods, scKey := p.ShortcutMods, p.ShortcutKey
		if scKey == 0 && strings.EqualFold(p.ShortKey, "mod+f") {
			scMods, scKey = modKey(), ui.KeyF
		}
		if scKey != 0 {
			if c.Shortcut(scMods, scKey) {
				inp.Focus()
			}
			inp.KeyShortcuts(scMods, scKey)
		}
		if *query != "" {
			if x := ui.ButtonBase(c).Label("Clear").Size(16, 16).Radius(8).Center().Shrink(0).Cursor(ui.CursorPointer).TextColor(tk.TextTertiary).Children(func() { ui.Icon(c, iconCircleX()).FontSize(14) }); x.Clicked() {
				*query = ""
				inp.Focus()
			}
		}
	})
	return styleTextInput(c, root, inp, textOr(p.Placeholder, "Type keywords..."), false)
}

type selectOption struct {
	Value, Label string
	Icon         *ui.SVG
	Disabled     bool
}

type selectProps struct {
	Options     []selectOption
	Placeholder string
	Size        uiSize
	Disabled    bool
}

func uiSelect(c *ui.Context, selected *string, p selectProps) ui.Element {
	tk := tokensOf(c)
	h, fs, rad, px, py := float32(32), float32(14), tk.BorderRadius, float32(11), float32(4)
	if p.Size == sizeSmall {
		h, fs, rad, px, py = 24, 12, tk.BorderRadiusSM, 8, 0
	}
	sel := ui.SelectBase(c, selected)
	tr := sel.Trigger.Disabled(p.Disabled).MinHeight(h).Padding(py, px).Gap(8).Radius(rad).FontSize(fs).AlignItems(ui.Center).TextColor(tk.Text).Unselectable().Cursor(interactiveCursor(p.Disabled))
	tr.Background(pick(sel.Open(), tk.BgContainer, pick(tr.Hovered() && !p.Disabled, tk.FillSecondary, tk.FillTertiary))).Border(1, pick(sel.Open(), tk.Primary, ui.Transparent))
	var cur *selectOption
	if i := slices.IndexFunc(p.Options, func(o selectOption) bool { return o.Value == *selected }); i >= 0 {
		cur = &p.Options[i]
	}
	tr.Children(func() {
		uiRow(c, 8, func() {
			if cur != nil {
				if cur.Icon != nil {
					ui.Icon(c, cur.Icon).TextColor(tk.TextSecondary)
				}
				ui.Text(c, cur.Label).SingleLine()
			} else {
				ui.Text(c, p.Placeholder).TextColor(tk.TextPlaceholder).SingleLine()
			}
		}).Grow(1).MinWidth(0)
		ui.Icon(c, iconChevronDown()).FontSize(16).TextColor(tk.TextSecondary).Shrink(0)
	})
	motion := popupAnimation(c, tr, sel.Open(), false)
	sel.Popup(func(panel ui.Element) {
		motion.panel(c, panel)
		var highlighted ui.Element
		tk.Elevate(panel.Margin(4, 0, 0, 0).Radius(tk.BorderRadius).MinWidth(tr.Bounds().W).Clip().Background(tk.BgElevated), boxShadowSecondary)
		ui.Scroll(c).MaxHeight(384).Padding(4).Children(func() {
			for _, o := range p.Options {
				item := sel.Item(o.Value).Disabled(o.Disabled).Padding(6, 12).MinHeight(32).Gap(8).AlignItems(ui.Center).Radius(tk.BorderRadiusSM).AlignSelf(ui.Stretch).FontSize(14).TextColor(tk.Text).Cursor(interactiveCursor(o.Disabled))
				if o.Disabled {
					item.TextColor(tk.TextDisabled)
				} else if item.Highlighted() {
					highlighted = item
				}
				item.Children(func() {
					if o.Icon != nil {
						ui.Icon(c, o.Icon).FontSize(14).TextColor(tk.TextSecondary)
					}
					ui.Text(c, o.Label).Grow(1).SingleLine()
					if o.Value == *selected {
						ui.Icon(c, iconCheck()).FontSize(14).TextColor(tk.Primary)
					}
				})
			}
			slidingHighlight(c, panel, highlighted, tk.FillTertiary, tk.BorderRadiusSM)
		})
	})
	return tr
}

type datePickerProps struct {
	Placeholder, Format string
	AllowClear          bool
	Size                uiSize
}

func uiDatePicker(c *ui.Context, value *time.Time, p datePickerProps) ui.Element {
	tk := tokensOf(c)
	format, placeholder := textOr(p.Format, "2006-01-02"), textOr(p.Placeholder, "Select date")
	box := ui.Row(c).FillWidth().AlignItems(ui.Center)
	open := ui.Local(box, "open", func() bool { return false })
	var trigger ui.Element
	box.Children(func() {
		h, rad, px := float32(36), tk.BorderRadius, float32(12)
		if p.Size == sizeSmall {
			h, rad, px = 32, tk.BorderRadiusSM, 8
		}
		trigger = ui.ButtonBase(c).MinHeight(h).PaddingX(px).Radius(rad).AlignItems(ui.Center).FontSize(14).TextColor(tk.Text).Grow(1).Gap(8).FocusRing(false).Cursor(ui.CursorPointer)
		clearable := p.AllowClear && !value.IsZero()
		trigger.Children(func() {
			if value.IsZero() {
				ui.Text(c, placeholder).TextColor(tk.TextPlaceholder).Grow(1).SingleLine()
			} else {
				ui.Text(c, value.Format(format)).FontFeatures("tnum").Grow(1).SingleLine()
			}
			if !clearable {
				ui.Icon(c, iconCalendar()).TextColor(tk.TextTertiary).Shrink(0)
			}
		})
		active := *open || trigger.Focused()
		trigger.Background(pick(active, tk.BgContainer, pick(trigger.Hovered(), tk.FillSecondary, tk.FillTertiary))).Border(1, pick(active, tk.Primary, ui.Transparent))
		onClick(trigger, func() { *open = !*open })
		if clearable {
			x := ui.ButtonBase(c).Label("Clear").Absolute().Right(10).Top(0).Bottom(0).Width(16).Radius(8).Center().Cursor(ui.CursorPointer).TextColor(tk.TextTertiary)
			onClick(x, func() { *value = time.Time{} })
			x.Children(func() { ui.Icon(c, iconCircleX()).FontSize(14) })
		}
		motion := popupAnimation(c, trigger, *open, false)
		panel := ui.Popover(c, trigger, open, func() {
			today := dateOf(c.Now())
			calVal := pick(value.IsZero(), today, dateOf(*value))
			cal := ui.Calendar(c, &calVal)
			focused := ui.Local(cal, "focus-on-open", func() bool { return false })
			if !*focused {
				cal.Focus(ui.FocusOptions{PreventScroll: true})
				*focused = true
			}
			onChanged(cal, func() { *value, *open = dateOf(calVal), false })
			ui.Row(c).Justify(ui.Center).Padding(4, 0, 0, 0).FillWidth().Children(func() {
				uiClickBtn(c, "Today", buttonProps{Variant: buttonText, Size: sizeSmall}, func() { *value, *open = today, false })
			})
		})
		if panel.Valid() {
			panel.Background(tk.BgElevated)
			motion.panel(c, panel)
		}
	})
	return trigger
}

func dateOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}
