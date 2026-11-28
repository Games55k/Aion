package frontend

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type scrollDirection int

const (
	scrollVertical scrollDirection = iota
	scrollBoth
)

type scrollAreaProps struct {
	Direction scrollDirection
	State     *ui.ScrollState
}

const (
	scrollBarInset      = 3
	scrollBarHit        = 12
	scrollThumbRest     = 3
	scrollThumbHover    = 6
	scrollThumbMin      = 16
	scrollHoldDuration  = 500 * time.Millisecond
	scrollBarTransition = 150 * time.Millisecond
)

type scrollBars struct{ lastX, lastY float32 }

func uiScrollArea(c *ui.Context, p scrollAreaProps, content func()) ui.Element {
	tk := tokensOf(c)
	root := ui.Box(c)
	bars := ui.Local(root, "bars", func() scrollBars { return scrollBars{} })
	state := p.State
	if state == nil {
		state = ui.Local(root, "scroll", func() ui.ScrollState { return ui.ScrollState{} })
	}
	moved := state.X != bars.lastX || state.Y != bars.lastY
	bars.lastX, bars.lastY = state.X, state.Y
	if moved {
		root.Jump("hold", 1)
	}
	scrolling := root.AnimateTo("hold", 0, ui.Animation{Duration: scrollHoldDuration}) > 0
	size := root.Bounds()

	root.Children(func() {
		var s ui.Element
		if p.Direction == scrollBoth {
			s = ui.ScrollBoth(c)
		} else {
			s = ui.Scroll(c)
		}
		s.Fill().Scrollbars(false).TrackScroll(state).Children(content)
		if state.MaxY > 0 {
			scrollBar(c, tk, root, state, size, moved, scrolling, true)
		}
		if p.Direction != scrollVertical && state.MaxX > 0 {
			scrollBar(c, tk, root, state, size, moved, scrolling, false)
		}
	})
	return root
}

func scrollBar(c *ui.Context, tk *uiTokens, root ui.Element, state *ui.ScrollState, size ui.Rect, moved, scrolling, vertical bool) {
	view, limit, at := size.H, state.MaxY, state.Y
	strip := ui.Box(c.Key(vertical)).Absolute()
	if vertical {
		strip.Top(0).Bottom(0).Right(0).Width(scrollBarHit)
	} else {
		view, limit, at = size.W, state.MaxX, state.X
		strip.Left(0).Right(0).Bottom(0).Height(scrollBarHit)
	}
	track := view - 2*scrollBarInset
	length := min(track, max(scrollThumbMin, track*view/(view+limit)))
	offset := scrollBarInset + (track-length)*at/limit

	strip.Children(func() {
		thumb := ui.ButtonBase(c).Absolute().Label("Scroll").Background(tk.TextQuaternary)
		dx, dy, held := thumb.Dragged()
		if held && track > length {
			if vertical {
				state.Y = clampScroll(state.Y+dy*limit/(track-length), 0, limit)
			} else {
				state.X = clampScroll(state.X+dx*limit/(track-length), 0, limit)
			}
		}

		width := float32(scrollThumbRest)
		if strip.Hovered() || held {
			width = scrollThumbHover
		}
		width = thumb.AnimateTo("width", width, ui.Animation{Duration: scrollBarTransition, Ease: easeOut})
		thumb.Radius(width / 2)
		if vertical {
			thumb.Right(scrollBarInset).Top(offset).Width(width).Height(length)
		} else {
			thumb.Bottom(scrollBarInset).Left(offset).Height(width).Width(length)
		}

		fade := ui.Animation{Duration: scrollBarTransition, Ease: easeOut}
		var shown float32
		switch {
		case moved || held:
			shown = thumb.Jump("shown", 1)
		case scrolling || root.Hovered():
			shown = thumb.AnimateTo("shown", 1, fade)
		default:
			shown = thumb.AnimateTo("shown", 0, fade)
		}
		thumb.Opacity(shown)
		strip.IgnoreInput(shown == 0 && !root.Hovered())
	})
}

func clampScroll(v, lo, hi float32) float32 { return min(max(v, lo), hi) }
