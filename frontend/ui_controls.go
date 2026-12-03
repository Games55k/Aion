package frontend

import (
	"math"
	"strconv"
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
	if disabled {
		return ui.CursorDefault
	}
	return ui.CursorPointer
}

type buttonMetrics struct {
	height, paddingX, fontSize float32
}

var buttonTransition = ui.ElementTransition{
	Duration: 160 * time.Millisecond,
	Ease:     ui.CubicBezier(0.32, 0.72, 0, 1),
	Colors:   true,
}

func uiButton(c *ui.Context, label string, p buttonProps) ui.Element {
	return styleButton(c, ui.ButtonBase(c), label, p)
}

func styleButton(c *ui.Context, b ui.Element, label string, p buttonProps) ui.Element {
	tk := tokensOf(c)
	m, radius := buttonSize(tk, p.Size)

	if p.Disabled {
		b.Disabled(true)
	}
	b.Height(m.height).PaddingX(m.paddingX).Gap(6).Radius(radius).
		FontSize(m.fontSize).FontWeight(500).
		Cursor(interactiveCursor(b.IsDisabled())).Transition(buttonTransition)

	bg, border, fg := buttonColors(tk, p.Variant, stateOfButton(b))
	if p.Danger {
		bg, border, fg = dangerButtonColors(tk, p.Variant, stateOfButton(b))
	}
	b.Background(bg).Border(1, border).TextColor(fg)

	if label != "" {
		b.Children(func() { ui.Text(c, label).SingleLine() })
	}
	return b
}

func buttonSize(tk *uiTokens, s uiSize) (buttonMetrics, float32) {
	if s == sizeSmall {
		return buttonMetrics{28, 12, 14}, tk.BorderRadiusSM
	}
	return buttonMetrics{36, 16, 14}, tk.BorderRadius
}

type buttonState int

const (
	buttonRest buttonState = iota
	buttonHover
	buttonActive
)

func stateOfButton(e ui.Element) buttonState {
	switch {
	case e.Pressed():
		return buttonActive
	case e.Hovered():
		return buttonHover
	}
	return buttonRest
}

func buttonColors(tk *uiTokens, v buttonVariant, s buttonState) (bg, border, fg ui.Color) {
	pick := func(rest, hover, active ui.Color) ui.Color {
		switch s {
		case buttonActive:
			return active
		case buttonHover:
			return hover
		}
		return rest
	}
	switch v {
	case buttonPrimary:
		c := pick(tk.Primary, tk.PrimaryHover, tk.PrimaryActive)
		return c, ui.Transparent, ui.RGB(255, 255, 255)
	case buttonText:
		return pick(ui.Transparent, tk.FillTertiary, tk.FillSecondary), ui.Transparent, tk.Text
	default:
		bg = pick(tk.FillTertiary, tk.FillSecondary, tk.Fill)
		border = pick(tk.BorderSecondary, tk.Border, tk.Border)
		return bg, border, tk.Text
	}
}

func dangerButtonColors(tk *uiTokens, v buttonVariant, s buttonState) (bg, border, fg ui.Color) {
	pick := func(rest, hover, active ui.Color) ui.Color {
		switch s {
		case buttonActive:
			return active
		case buttonHover:
			return hover
		}
		return rest
	}
	fg = pick(tk.ErrorText, tk.ErrorTextHover, tk.ErrorTextActive)
	switch v {
	case buttonPrimary:
		c := pick(tk.Error, tk.ErrorHover, tk.ErrorActive)
		return c, ui.Transparent, ui.RGB(255, 255, 255)
	case buttonText:
		return pick(ui.Transparent, tk.ErrorBgHover, tk.ErrorBgActive), ui.Transparent, fg
	default:
		return pick(tk.FillTertiary, tk.ErrorBgHover, tk.ErrorBgActive),
			ui.Transparent,
			fg
	}
}

type actionIconProps struct {
	Active   bool
	Danger   bool
	Disabled bool
	Title    string
}

func uiActionIcon(c *ui.Context, svg *ui.SVG, p actionIconProps) ui.Element {
	return styleActionIcon(c, ui.ButtonBase(c), svg, p)
}

func styleActionIcon(c *ui.Context, b ui.Element, svg *ui.SVG, p actionIconProps) ui.Element {
	tk := tokensOf(c)
	const (
		box    float32 = 28
		radius float32 = 8
		glyph  float32 = 18
	)

	if p.Disabled {
		b.Disabled(true)
	}
	b.Size(box, box).Radius(radius).
		Cursor(interactiveCursor(b.IsDisabled())).Transition(buttonTransition)
	if p.Title != "" {
		b.Label(p.Title)
		uiTooltip(c, b, p.Title)
	}

	state := stateOfButton(b)
	bg, _, _ := buttonColors(tk, buttonText, state)
	if p.Active {
		bg = tk.FillSecondary
	}
	b.Background(bg).TextColor(actionIconGlyphColor(tk, p.Danger, state))

	b.Children(func() { ui.Icon(c, svg).FontSize(glyph) })
	return b
}

func actionIconGlyphColor(tk *uiTokens, danger bool, s buttonState) ui.Color {
	if danger {
		switch s {
		case buttonActive:
			return tk.ErrorActive
		case buttonHover:
			return tk.Error
		}
		return tk.Error.Alpha(0.66)
	}
	switch s {
	case buttonActive:
		return tk.Text
	case buttonHover:
		return tk.TextSecondary
	}
	return tk.TextTertiary
}

const copiedFor = 2 * time.Second

func uiCopyButton(c *ui.Context, content string) ui.Element {
	b := ui.ButtonBase(c)
	if b.Clicked() {
		c.WriteClipboard(content)
		b.Jump("copied", 1)
	}
	copied := b.AnimateTo("copied", 0, ui.Animation{Duration: copiedFor}) > 0
	icon, title := iconCopy(), "Copy"
	if copied {
		icon, title = iconCheck(), "Copied"
	}
	return styleActionIcon(c, b, icon, actionIconProps{Title: title, Active: copied})
}

type segmentedOption struct {
	Label string
	Icon  *ui.SVG
}

type segmentedProps struct {
	Size uiSize
}

type elasticPillSpec struct {
	Background   ui.Color
	Border       ui.Color
	Radius       float32
	Shadow       bool
	FromKeyboard bool
}

type elasticPillState struct {
	initialized   bool
	lastKey       string
	lastTrackSize [2]float32
	lastTop       float32
	movingRight   bool
	fromW         float32
	travelDist    float32
	curLeft       float32
	curRight      float32
	curScaleY     float32
}

func directionalTabContentTransition(dir int, offset float32, fromKeyboard bool) ui.ElementTransition {
	if dir == 0 {
		return ui.ElementTransition{Duration: -1}
	}
	dur := tabContentSlideDuration
	if fromKeyboard {
		dur = tabContentKeyboardSlideDuration
	}
	return ui.ElementTransition{
		Duration: dur,
		Ease:     softEase,
		Enter:    &ui.Motion{X: float32(dir) * offset},
	}
}

func renderStaticFallbackPill(c *ui.Context, spec elasticPillSpec) {
	ind := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Radius(spec.Radius).Background(spec.Background).ZIndex(-1)
	if spec.Border.A > 0 {
		ind.Border(1, spec.Border)
	}
	if spec.Shadow {
		ind.Shadow(0, 2, 8, 0, ui.RGBA(24, 24, 24, 0.08))
	}
}

func applyElasticPill(c *ui.Context, track ui.Element, st *elasticPillState, activeKey string, activeRect ui.Rect, spec elasticPillSpec) {
	if c.Instant() {
		return
	}
	trackRect := track.Bounds()
	if trackRect.W <= 0 || trackRect.H <= 0 {
		return
	}

	reduceMotion := c.Preferences().ReduceMotion
	resized := st.initialized && (math.Abs(float64(trackRect.W-st.lastTrackSize[0])) > 0.5 || math.Abs(float64(trackRect.H-st.lastTrackSize[1])) > 0.5)

	if activeKey == "" || activeRect.W <= 0 || activeRect.H <= 0 {
		if !st.initialized {
			return
		}
		st.lastKey = ""
		st.lastTrackSize = [2]float32{trackRect.W, trackRect.H}
		fade := track.AnimateTo("pill-fade", 0, ui.Animation{
			Duration:  reducedMotionFadeDuration,
			Ease:      easeOut,
			NonMotion: true,
		})
		if fade <= 0.001 {
			return
		}
		curW := max(st.curRight-st.curLeft, 1)
		curTop := track.AnimateTo("pill-top", st.lastTop, ui.Animation{Duration: tabPillLeadDuration, Ease: softEase})
		curH := track.AnimateTo("pill-h", 32, ui.Animation{Duration: tabPillLeadDuration, Ease: softEase})
		paintElasticPill(track, st.curLeft, curTop, curW, curH, 1, fade, spec)
		return
	}

	localLeft := activeRect.X - trackRect.X
	localRight := localLeft + activeRect.W
	localTop := activeRect.Y - trackRect.Y
	localH := activeRect.H
	localW := activeRect.W

	if !st.initialized {
		st.initialized = true
		st.lastKey = activeKey
		st.lastTop = localTop
		st.lastTrackSize = [2]float32{trackRect.W, trackRect.H}
		st.fromW = localW
		st.travelDist = 0
		st.curLeft = track.Jump("pill-left", localLeft)
		st.curRight = track.Jump("pill-right", localRight)
		st.curScaleY = 1
		track.Jump("pill-top", localTop)
		track.Jump("pill-h", localH)
		track.Jump("pill-fade", 1)
		return
	}

	if resized {
		// Window or container resize is statically exempt from pill transition.
		st.lastTrackSize = [2]float32{trackRect.W, trackRect.H}
		st.lastKey = activeKey
		st.lastTop = localTop
		st.fromW = localW
		st.travelDist = 0
		st.curLeft = track.Jump("pill-left", localLeft)
		st.curRight = track.Jump("pill-right", localRight)
		st.curScaleY = 1
		track.Jump("pill-top", localTop)
		track.Jump("pill-h", localH)
		track.Jump("pill-fade", 1)
		paintElasticPill(track, st.curLeft, localTop, max(st.curRight-st.curLeft, 1), localH, 1, 1, spec)
		return
	}

	if activeKey != st.lastKey {
		wrappedRow := st.lastKey != "" && math.Abs(float64(localTop-st.lastTop)) > 4
		appearedFromNone := st.lastKey == ""
		if wrappedRow || appearedFromNone {
			// Avoid diagonal slash across wrapped lines; fade cleanly into new row.
			st.fromW = localW
			st.travelDist = 0
			st.curLeft = track.Jump("pill-left", localLeft)
			st.curRight = track.Jump("pill-right", localRight)
			track.Jump("pill-top", localTop)
			track.Jump("pill-h", localH)
			track.Jump("pill-fade", 0)
		} else {
			curCenter := (st.curLeft + st.curRight) / 2
			targetCenter := (localLeft + localRight) / 2
			st.movingRight = targetCenter >= curCenter
			st.fromW = max(st.curRight-st.curLeft, 1)
			st.travelDist = float32(math.Abs(float64(targetCenter - curCenter)))
			if reduceMotion {
				track.Jump("pill-fade", 0)
			}
		}
		st.lastKey = activeKey
		st.lastTop = localTop
	}

	leadDur, trailDur := tabPillLeadDuration, tabPillTrailDuration
	if spec.FromKeyboard {
		leadDur, trailDur = tabPillKeyboardLeadDuration, tabPillKeyboardTrailDuration
	}
	leftDur, rightDur := leadDur, trailDur
	if st.movingRight {
		leftDur, rightDur = trailDur, leadDur
	}

	curLeft := track.AnimateTo("pill-left", localLeft, ui.Animation{Duration: leftDur, Ease: softEase})
	curRight := track.AnimateTo("pill-right", localRight, ui.Animation{Duration: rightDur, Ease: softEase})
	curTop := track.AnimateTo("pill-top", localTop, ui.Animation{Duration: leadDur, Ease: softEase})
	curH := track.AnimateTo("pill-h", localH, ui.Animation{Duration: leadDur, Ease: softEase})
	curFade := track.AnimateTo("pill-fade", 1, ui.Animation{
		Duration:  reducedMotionFadeDuration,
		Ease:      easeOut,
		NonMotion: true,
	})

	curW := max(curRight-curLeft, 1)
	scaleY := float32(1)
	if !reduceMotion && st.travelDist > 1 {
		baseW := max(st.fromW, localW)
		excess := max(curW-baseW, 0)
		peakExcess := max(0.15*st.travelDist, 6)
		stretch := clampUnit(excess / peakExcess)
		scaleY = 1 - 0.15*stretch
	}

	st.curLeft = curLeft
	st.curRight = curRight
	st.curScaleY = scaleY

	paintElasticPill(track, curLeft, curTop, curW, curH, scaleY, curFade, spec)
}

func paintElasticPill(track ui.Element, left, top, w, h, scaleY, fade float32, spec elasticPillSpec) {
	if fade <= 0.001 || w <= 0 || h <= 0 {
		return
	}
	baseAlpha := float32(spec.Background.A) / 255
	bg := spec.Background.Alpha(baseAlpha * fade)
	borderAlpha := float32(spec.Border.A) / 255
	border := spec.Border.Alpha(borderAlpha * fade)
	track.Draw(func(p *ui.Painter, tr ui.Rect) {
		drawH := max(h*scaleY, 1)
		drawY := tr.Y + top + (h-drawH)/2
		r := ui.Rect{X: tr.X + left, Y: drawY, W: w, H: drawH}
		rad := min(spec.Radius, drawH/2)
		if spec.Shadow {
			p.Shadow(r, rad, 0, 2, 8, 0, ui.RGBA(24, 24, 24, 0.08*fade))
		}
		p.Fill(r, bg, rad)
		if spec.Border.A > 0 {
			p.Stroke(r, border, rad, 1)
		}
	})
}

type metricAnimState struct {
	initialized bool
	lastTarget  float32
}

var metricValueAnim = ui.Animation{Duration: 240 * time.Millisecond, Ease: softEase}

func animateMetricValue(c *ui.Context, host ui.Element, key string, target float32) (shown, fade float32) {
	st := ui.Local(host, "metric-"+key, func() metricAnimState { return metricAnimState{} })
	if !st.initialized || c.Instant() {
		st.initialized = true
		st.lastTarget = target
		host.Jump("mval-"+key, target)
		host.Jump("mfade-"+key, 1)
		return target, 1
	}
	if math.Abs(float64(target-st.lastTarget)) > 1e-4 {
		st.lastTarget = target
		if c.Preferences().ReduceMotion {
			host.Jump("mfade-"+key, 0.6)
		}
	}
	shown = host.AnimateTo("mval-"+key, target, metricValueAnim)
	fade = host.AnimateTo("mfade-"+key, 1, ui.Animation{
		Duration:  reducedMotionFadeDuration,
		Ease:      easeOut,
		NonMotion: true,
	})
	return shown, fade
}

var segmentPress = ui.Animation{Duration: 120 * time.Millisecond, Ease: easeOut}

func uiSegmented(c *ui.Context, selected *int, options []segmentedOption, p segmentedProps) ui.Element {
	tk := tokensOf(c)
	height, padding, fontSize, iconSize, gap := float32(32), float32(12), float32(13), float32(14), float32(6)
	if p.Size == sizeSmall {
		height, padding, fontSize, iconSize, gap = 26, 10, 12, 13, 5
	}

	parts := ui.SegmentedBase(c, selected, len(options))
	track := parts.Track.Padding(4).Gap(4).Radius(40).
		Background(tk.FillTertiary)
	pillState := ui.Local(track, "elastic-pill", func() elasticPillState { return elasticPillState{} })
	pillSpec := elasticPillSpec{
		Background: tk.BgElevated,
		Radius:     40,
		Shadow:     !tk.Dark,
	}
	useStatic := !pillState.initialized || c.Instant()

	var activeRect ui.Rect
	activeKey := ""
	track.Children(func() {
		for i, option := range options {
			seg := parts.Segment(i).Height(height).PaddingX(padding).Gap(gap).Radius(40).
				FontSize(fontSize).FontWeight(500)
			seg.Cursor(interactiveCursor(seg.IsDisabled()))
			text := tk.TextSecondary
			if i == *selected || seg.Hovered() {
				text = tk.Text
			}
			pose := ui.Pose{}
			if seg.Pressed() {
				pose.Scale = 0.98
			}
			seg.TextColor(text).AnimatePose(pose, segmentPress)
			seg.Children(func() {
				if i == *selected && useStatic {
					renderStaticFallbackPill(c, pillSpec)
				}
				if option.Icon != nil {
					ui.Icon(c, option.Icon).FontSize(iconSize).Shrink(0)
				}
				if option.Label != "" {
					ui.Text(c, option.Label).SingleLine()
				}
			})
			if i == *selected {
				activeKey = strconv.Itoa(i)
				activeRect = seg.Bounds()
			}
		}
	})
	applyElasticPill(c, track, pillState, activeKey, activeRect, pillSpec)
	return track
}

var (
	checkGlyph         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg>`))
	checkboxTransition = ui.ElementTransition{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(0.215, 0.61, 0.355, 1), Colors: true}
)

func uiCheckbox(c *ui.Context, checked *bool, label string) ui.Element {
	tk := tokensOf(c)
	const size float32 = 20

	state := ui.CheckOff
	if *checked {
		state = ui.CheckOn
	}
	row := ui.CheckboxStateBase(c, &state).Gap(12)
	row.Cursor(interactiveCursor(row.IsDisabled()))
	if row.Changed() {
		*checked = state == ui.CheckOn
	}

	filled := state != ui.CheckOff
	border, bg := tk.Border, ui.Transparent
	switch {
	case filled:
		border, bg = tk.Primary, tk.Primary
	case row.Hovered():
		border = tk.Primary
	}

	row.Children(func() {
		box := ui.Box(c).Size(size, size).Radius(40).Border(1.5, border).Background(bg).
			TextColor(ui.RGB(255, 255, 255)).Center().Transition(checkboxTransition)
		box.Children(func() {
			if state == ui.CheckOn {
				ui.Icon(c, checkGlyph).FontSize(12)
			}
		})
		if label != "" {
			ui.Text(c, label).SingleLine()
		}
	})
	return row
}

var switchTransition = ui.ElementTransition{Duration: 200 * time.Millisecond, Ease: easeOut, Colors: true}

type switchProps struct {
	Disabled bool
}

func uiSwitch(c *ui.Context, on *bool, p switchProps) ui.Element {
	tk := tokensOf(c)
	const (
		w               float32 = 44
		h               float32 = 24
		thumbSize       float32 = 20
		checkedX        float32 = 20
		pressedCheckedX float32 = 16
		pressedWidth    float32 = 24
	)

	track := ui.SwitchBase(c, on).Size(w, h).Padding(2).Radius(40).
		Transition(switchTransition)
	if p.Disabled {
		track.Disabled(true)
	}
	disabled := track.IsDisabled()
	track.Cursor(interactiveCursor(disabled))

	hovered, pressed := track.Hovered() && !disabled, track.Pressed()
	bg := tk.Fill
	switch {
	case *on && hovered:
		bg = tk.PrimaryHover
	case *on:
		bg = tk.Primary
	case hovered:
		bg = tk.FillSecondary
	}
	track.Background(bg)

	targetX, targetW := float32(0), thumbSize
	if pressed {
		targetW = pressedWidth
	}
	if *on {
		targetX = checkedX
		if pressed {
			targetX = pressedCheckedX
		}
	}

	track.Children(func() {
		thumb := ui.Box(c).Height(thumbSize).Radius(40).Background(ui.RGB(255, 255, 255))
		thumb.Width(thumb.AnimateTo("w", targetW, switchThumbAnim))
		thumb.Translate(thumb.AnimateTo("x", targetX, switchThumbAnim), 0)
	})
	return track
}
