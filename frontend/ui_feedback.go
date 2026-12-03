package frontend

import (
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
)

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

var dialogCloseTransition = ui.ElementTransition{Duration: 160 * time.Millisecond, Ease: softEase, Colors: true}

func uiAlert(c *ui.Context, title string, p alertProps) ui.Element {
	tk := tokensOf(c)
	accent, icon := alertTone(tk, p.Type)
	detailed := p.Description != ""

	root := ui.Row(c).Gap(10).AlignSelf(ui.Stretch).AlignItems(ui.Start).Radius(tk.BorderRadius).
		FontSize(14).TextColor(tk.Text).Transition(collapseTransition()).
		Background(mixColor(tk.BgContainer, accent, 0.05)).InsetShadow(0, 0, 0, 1, accent.Alpha(0.14))
	if detailed {
		root.Padding(12, 14)
	} else {
		root.Padding(10, 12)
	}

	root.Children(func() {
		glyph := float32(16)
		if detailed {
			glyph = 18
		}
		ui.Row(c).Height(20).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, icon()).FontSize(glyph).TextColor(accent)
		})
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			ui.Text(c, title).FontWeight(500).LineHeight(20.0 / 14)
			if detailed {
				ui.Text(c, p.Description).FontSize(13).LineHeight(20.0 / 13).TextColor(tk.TextSecondary)
			}
		})
	})
	return root
}

func alertTone(tk *uiTokens, t alertType) (accent ui.Color, icon func() *ui.SVG) {
	switch t {
	case alertSuccess:
		return tk.Success, iconCircleCheck
	case alertWarning:
		return tk.Warning, iconTriangleAlert
	case alertError:
		return tk.Error, iconCircleX
	}
	return tk.Info, iconInfo
}

type dialogState struct{ initialized, shown, closing bool }

type dialogMotion struct{ in, out, fade ui.Animation }

func motionOfDialog(panel ui.ElementTransition) dialogMotion {
	b := backdropTransition()
	return dialogMotion{
		in:   ui.Animation{Duration: panel.Duration, Ease: panel.Ease},
		out:  ui.Animation{Duration: panel.ExitDuration, Ease: panel.ExitEase},
		fade: ui.Animation{Duration: b.Duration, Ease: b.Ease, NonMotion: true},
	}
}

func applyDialogPanelMotion(panel ui.Element, reduceMotion, closing bool, shown, dim, fromScale, dx, dy float32) {
	if reduceMotion {
		panel.Opacity(dim)
		return
	}
	scale := fromScale + (1-fromScale)*shown
	panel.Scale(scale, scale)
	if dx != 0 || dy != 0 {
		panel.Translate(dx*(1-shown), dy*(1-shown))
	}
	if closing {
		panel.Opacity(shown)
	}
}

func dialogPresent(c *ui.Context, open *bool, m dialogMotion, build func(backdrop, panel ui.Element, shown, dim float32, closing bool)) {
	host := ui.Box(c).Absolute().Size(0, 0)
	st := ui.Local(host, "dialog", func() dialogState { return dialogState{} })
	firstMount := !st.initialized
	st.initialized = true

	if *open {
		if !st.shown {
			st.shown, st.closing = true, false
			if firstMount {
				host.Jump("shown", 1)
				host.Jump("dim", 1)
			} else {
				host.Jump("shown", 0)
				host.Jump("dim", 0)
			}
		} else if st.closing {
			st.closing = false
		}
	} else if st.shown {
		st.closing = true
	}
	if !st.shown {
		return
	}

	reduceMotion := c.Preferences().ReduceMotion
	target, anim := float32(1), m.in
	if st.closing {
		target, anim = 0, m.out
	}
	fadeAnim := m.fade
	fadeAnim.NonMotion = true
	if reduceMotion {
		fadeAnim = ui.Animation{Duration: reducedMotionFadeDuration, Ease: easeOut, NonMotion: true}
	}

	shown := host.AnimateTo("shown", target, anim)
	dim := host.AnimateTo("dim", target, fadeAnim)

	if st.closing {
		done := (!reduceMotion && shown <= 0.001 && dim <= 0.001) || (reduceMotion && dim <= 0.001)
		if done {
			*st = dialogState{initialized: true}
			c.Invalidate()
			return
		}
		ui.Overlay(c, func() {
			backdrop := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().
				IgnoreInput(true).AccessHidden(true)
			backdrop.Children(func() {
				panel := ui.Box(c).IgnoreInput(true).AccessHidden(true)
				panel.Children(func() {
					build(backdrop, panel, shown, dim, true)
				})
			})
		})
		return
	}

	dialogOpen := true
	ui.DialogBase(c, &dialogOpen, func(backdrop, panel ui.Element) {
		build(backdrop, panel, shown, dim, false)
	})
	if !dialogOpen {
		*open, st.closing = false, true
		c.Invalidate()
	}
}

type modalProps struct {
	Title      string
	Width      float32
	OkText     string
	CancelText string
	OkDisabled bool
}

func uiModal(c *ui.Context, open *bool, p modalProps, content func()) bool {
	tk := tokensOf(c)
	m := modalTransition()
	reduceMotion := c.Preferences().ReduceMotion
	ok := false
	dialogPresent(c, open, motionOfDialog(m), func(backdrop, panel ui.Element, shown, dim float32, closing bool) {
		backdrop.Padding(32, 16).Background(tk.BgContainer.Alpha(0.6 * dim))
		width := p.Width
		if width == 0 {
			width = 520
		}
		from := m.Enter.Scale
		if closing {
			from = m.Exit.Scale
		}
		panel.Width(width).MaxWidthPercent(100).MaxHeightPercent(100).Radius(24).Clip().
			Background(tk.BgElevated).TextColor(tk.Text).FontSize(tk.FontSize)
		applyDialogPanelMotion(panel, reduceMotion, closing, shown, dim, from, 0, 0)
		tk.Elevate(panel, boxShadow)
		panel.Children(func() {
			if p.Title != "" {
				ui.Row(c).MinHeight(56).Padding(20, 64, 12, 24).Children(func() {
					ui.Text(c, p.Title).FontSize(18).FontWeight(700)
				})
			}
			ui.Scroll(c).Shrink(1).Children(func() {
				col := ui.Column(c).Padding(0, 24, 20, 24)
				if p.Title == "" {
					col.Padding(24)
				}
				col.Children(content)
			})
			ui.Row(c).Gap(12).Padding(16, 24, 24, 24).Justify(ui.End).Children(func() {
				if uiButton(c, textOr(p.CancelText, "Cancel"), buttonProps{}).Clicked() && !closing {
					*open = false
				}
				if uiButton(c, textOr(p.OkText, "OK"), buttonProps{Variant: buttonPrimary, Disabled: p.OkDisabled || closing}).Clicked() && !closing {
					ok = true
				}
			})
			if dialogCloseButton(c, tk, 18).Absolute().Top(16).Right(16).Radius(12).Clicked() && !closing {
				*open = false
			}
		})
	})
	return ok
}

func dialogCloseButton(c *ui.Context, tk *uiTokens, glyph float32) ui.Element {
	b := ui.ButtonBase(c).Label("Close").Size(32, 32).Radius(8).Cursor(ui.CursorPointer).Transition(dialogCloseTransition)
	if b.Hovered() {
		b.Background(tk.FillSecondary).TextColor(tk.Text)
	} else {
		b.TextColor(tk.TextTertiary)
	}
	b.Children(func() { ui.Icon(c, iconX()).FontSize(glyph) })
	return b
}

func textOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

type progressProps struct {
	ShowInfo bool
	Format   func(percent float32) string
}

var progressMove = ui.Animation{Duration: 260 * time.Millisecond, Ease: softEase}

type progressInitState struct{ initialized bool }

func uiProgress(c *ui.Context, percent float32, p progressProps) ui.Element {
	tk := tokensOf(c)
	pct := min(max(percent, 0), 100)
	const thick = float32(2)

	root := ui.Column(c).Gap(6).FillWidth().Role(ui.RoleProgress).Range(0, 100, float64(pct))
	st := ui.Local(root, "prog-init", func() progressInitState { return progressInitState{} })
	if !st.initialized || c.Instant() {
		st.initialized = true
		root.Jump("pct", pct)
	}
	shownPct := root.AnimateTo("pct", pct, progressMove)
	shown := clampUnit(shownPct / 100)
	root.Children(func() {
		if p.ShowInfo {
			rounded := float32(math.Round(float64(shownPct)))
			text := strconv.Itoa(int(rounded)) + "%"
			if p.Format != nil {
				text = p.Format(rounded)
			}
			ui.Row(c).Justify(ui.End).FontSize(12).Font("monospace").TextColor(tk.Text).Children(func() {
				ui.Text(c, text).SingleLine().FontFeatures("tnum")
			})
		}
		track := ui.Box(c).FillWidth().Height(thick).Radius(thick / 2).Clip().Background(tk.FillTertiary)
		track.Children(func() {
			ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(thick/2).Background(tk.Primary).
				TransformOrigin(0, 0.5).Scale(shown, 1)
		})
	})
	return root
}
