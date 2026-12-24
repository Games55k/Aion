package frontend

import (
	"context"
	"fmt"
	"time"

	"aion/backend"

	"github.com/egoist/mygo/ui"
)

const defaultProjectIcon = "folder"

type tourStepSpec struct {
	ID        string
	Target    string
	Fallbacks []string
	Pad       float32
	Radius    float32
	Title     string
	Shortcut  string
	Body      string
	OnEnter   func()
}

type tourArrowDir int

const (
	tourArrowNone tourArrowDir = iota
	tourArrowUp
	tourArrowDown
	tourArrowLeft
	tourArrowRight
)

type tourSpotlightAnim struct {
	initialized   bool
	from, to, cur ui.Rect
	fromR, toR    float32
	curR          float32
	startTime     time.Time
	lastStepID    string
	missingFrames int
	cardHeight    float32
}

func (w *Workbench) DismissOnboarding() {
	if w.IsRestoring() {
		return
	}
	next := backend.OnboardingState{
		Version:   backend.OnboardingVersion,
		Dismissed: true,
	}
	w.onboarding = next
	_ = w.app.Settings.SetOnboarding(context.Background(), next)
}

func (w *Workbench) ExitDemoBoardOnly() {
	w.demoMode = false
	if w.demoBoard != nil {
		w.demoBoard.closeDetail()
	}
}

func (w *Workbench) EnterDemoBoard() {
	if w.IsRestoring() || w.hasOpenModal() {
		return
	}
	if w.demoBoard == nil {
		w.demoBoard = newDemoBoardState(w.now())
	}
	w.demoMode = true
	w.demoModeEpoch = w.currentDataEpoch()
}

func (w *Workbench) isDemoModeActive() bool {
	return w.demoMode && w.demoBoard != nil && w.demoModeEpoch == w.currentDataEpoch()
}

func (w *Workbench) ExitDemoBoard() {
	w.ExitDemoBoardOnly()
	w.NavigateTo(NavFocus)
}

func (w *Workbench) isTourActive() bool {
	return w.tourActive && w.tourOpenEpoch == w.currentDataEpoch()
}

func (w *Workbench) recordTourTarget(id string, el ui.Element) {
	if !w.isTourActive() || id == "" {
		return
	}
	if r := el.Bounds(); r.W > 0 && r.H > 0 {
		if w.tourTargets == nil {
			w.tourTargets = make(map[string]ui.Rect)
		}
		w.tourTargets[id] = r
	}
}

func (w *Workbench) cancelTour() {
	if !w.tourActive {
		return
	}
	w.tourActive = false
	if w.tourUsingDemo {
		w.ExitDemoBoardOnly()
		w.tourUsingDemo = false
	}
	w.tourTargets = nil
}

func (w *Workbench) isTourPageValid(p NavPage) bool {
	switch {
	case p == NavFocus || p == NavTrash || p == NavSettings:
		return true
	case p == NavProjectBoard:
		return w.IsModuleVisible("projects") && w.ActiveProject() != nil
	case p == NavAllProjects || p == NavArchivedProjects:
		return w.IsModuleVisible("projects")
	case isJobNavPage(p):
		return w.IsModuleVisible("job_applications")
	default:
		return false
	}
}

func (w *Workbench) tourShowPage(page NavPage) {
	w.navPage = page
	if isProjectNavPage(page) {
		w.activeModule = "projects"
	} else if isJobNavPage(page) {
		w.activeModule = "job_applications"
		w.rebuildJobDerived()
	}
	if w.IsBusy() {
		return
	}
	switch page {
	case NavFocus:
		w.ReloadFocusTasks()
		w.ReloadProjects()
		w.ReloadJobApplications()
	case NavAllProjects, NavArchivedProjects:
		w.ReloadProjects()
	case NavProjectBoard:
		w.ReloadBoardTasks()
	case NavJobAll, NavJobActive, NavJobOffer, NavJobClosed:
		w.ReloadJobApplications()
	case NavTrash:
		w.ReloadTrash()
	case NavSettings:
		w.ReloadSettings()
	}
}

func (w *Workbench) enterTourKanban() {
	if len(w.activeProjects) > 0 {
		w.ExitDemoBoardOnly()
		w.tourUsingDemo = false
		if w.ActiveProject() == nil || w.ActiveProject().Archived {
			w.activeProjectID = w.activeProjects[0].ID
		}
		w.tourShowPage(NavProjectBoard)
		return
	}
	w.tourUsingDemo = true
	if w.demoBoard == nil {
		w.demoBoard = newDemoBoardState(w.now())
	} else {
		w.demoBoard.closeDetail()
		if w.demoBoard.hasFilters() {
			w.demoBoard.clearFilters()
		}
	}
	w.demoMode = true
	w.demoModeEpoch = w.currentDataEpoch()
}

func (w *Workbench) buildTourSteps() []tourStepSpec {
	steps := make([]tourStepSpec, 0, 6)
	steps = append(steps, tourStepSpec{
		ID:       "focus",
		Target:   "top-tab-focus",
		Pad:      3,
		Radius:   19,
		Title:    "今天总览",
		Shortcut: "⌘1",
		Body:     "汇总所有项目的待推进任务与进行中投递，每天打开先从这里看重点。",
		OnEnter: func() {
			if w.tourUsingDemo || w.demoMode {
				w.ExitDemoBoardOnly()
				w.tourUsingDemo = false
			}
			w.tourShowPage(NavFocus)
		},
	})
	if w.IsModuleVisible("projects") {
		steps = append(steps,
			tourStepSpec{
				ID:       "projects",
				Target:   "top-tab-projects",
				Pad:      3,
				Radius:   19,
				Title:    "多项目三列看板",
				Shortcut: "⌘2",
				Body:     "按计划、进行中、已完成流转任务；支持跨列拖拽、悬停快捷移动，双击顶部项目标签即可改名。",
				OnEnter:  w.enterTourKanban,
			},
			tourStepSpec{
				ID:        "task-card",
				Target:    "board-highlight-card",
				Fallbacks: []string{"board-lanes", "top-tab-projects"},
				Pad:       6,
				Radius:    22,
				Title:     "任务详情与子任务",
				Body:      "点击任意卡片打开右侧详情抽屉，支持 Markdown 实时分栏预览、子任务拆解与本地附件拖拽归档。",
				OnEnter:   w.enterTourKanban,
			},
		)
	}
	if w.IsModuleVisible("job_applications") {
		steps = append(steps, tourStepSpec{
			ID:       "jobs",
			Target:   "top-tab-jobs",
			Pad:      3,
			Radius:   19,
			Title:    "求职投递追踪",
			Shortcut: "⌘3",
			Body:     "集中管理投递阶段流转、面试时间线与 Offer 转化率，支持补录历史阶段；不需要时可在设置中无损隐藏。",
			OnEnter: func() {
				if w.tourUsingDemo || w.demoMode {
					w.ExitDemoBoardOnly()
					w.tourUsingDemo = false
				}
				w.tourShowPage(NavJobAll)
			},
		})
	}
	steps = append(steps,
		tourStepSpec{
			ID:       "cmd",
			Target:   "topbar-cmd-palette",
			Pad:      3,
			Radius:   19,
			Title:    "全局命令面板",
			Shortcut: "⌘K",
			Body:     "随时按 ⌘K 搜索项目、任务、投递记录或直达常用命令，全程键盘高效操作。",
		},
		tourStepSpec{
			ID:     "create",
			Target: "topbar-create-menu",
			Pad:    4,
			Radius: 24,
			Title:  "随时快速新建",
			Body:   "从这里随处新建任务、项目或投递（零项目也能一步连带建项目）。随时可在 ⌘K 或「设置」中重放本引导。",
		},
	)
	return steps
}

func (w *Workbench) applyTourStep() {
	steps := w.buildTourSteps()
	if len(steps) == 0 {
		w.cancelTour()
		return
	}
	w.tourStep = min(max(w.tourStep, 0), len(steps)-1)
	if fn := steps[w.tourStep].OnEnter; fn != nil {
		fn()
	}
}

func (w *Workbench) StartTour() {
	if w.IsRestoring() {
		return
	}
	if w.tourActive {
		w.tourStep = 0
		w.tourOpenEpoch = w.currentDataEpoch()
		w.tourTargets = make(map[string]ui.Rect)
		w.applyTourStep()
		return
	}
	if w.hasOpenModal() || w.flushPendingOrRevealDraft() != nil {
		return
	}
	w.tourReturnPage = w.navPage
	w.tourReturnDemo = w.isDemoModeActive()
	w.tourActive = true
	w.tourStep = 0
	w.tourUsingDemo = false
	w.tourOpenEpoch = w.currentDataEpoch()
	w.tourTargets = make(map[string]ui.Rect)
	w.applyTourStep()
}

func (w *Workbench) NextTourStep() {
	if !w.isTourActive() {
		return
	}
	steps := w.buildTourSteps()
	if w.tourStep+1 >= len(steps) {
		w.FinishTour(false)
		return
	}
	w.tourStep++
	w.applyTourStep()
}

func (w *Workbench) PrevTourStep() {
	if !w.isTourActive() || w.tourStep <= 0 {
		return
	}
	w.tourStep--
	w.applyTourStep()
}

func (w *Workbench) FinishTour(openDemo bool) {
	if !w.tourActive {
		return
	}
	sameEpoch := w.tourOpenEpoch == w.currentDataEpoch()
	returnPage := w.tourReturnPage
	returnDemo := w.tourReturnDemo
	usedDemo := w.tourUsingDemo

	w.tourActive = false
	w.tourUsingDemo = false
	w.tourTargets = nil

	if sameEpoch && !w.IsRestoring() {
		w.DismissOnboarding()
	}

	if openDemo {
		if sameEpoch && !w.IsRestoring() {
			w.EnterDemoBoard()
		}
		return
	}

	if usedDemo {
		w.ExitDemoBoardOnly()
	}
	if returnDemo && sameEpoch && !w.IsRestoring() {
		w.EnterDemoBoard()
		return
	}
	if !w.isTourPageValid(returnPage) {
		returnPage = NavFocus
	}
	if !w.IsRestoring() {
		w.tourShowPage(returnPage)
	}
}

func clampF(v, lo, hi float32) float32 {
	if hi < lo {
		return lo
	}
	return min(max(v, lo), hi)
}

func addRoundRect(p *ui.Path, r ui.Rect, radius float32) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	rad := min(max(radius, 0), min(r.W, r.H)/2)
	if rad <= 0.01 {
		p.MoveTo(r.X, r.Y).
			LineTo(r.X+r.W, r.Y).
			LineTo(r.X+r.W, r.Y+r.H).
			LineTo(r.X, r.Y+r.H).
			Close()
		return
	}
	const kappa float32 = 0.55228475
	c := rad * kappa
	x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
	p.MoveTo(x0+rad, y0).
		LineTo(x1-rad, y0).
		CubeTo(x1-rad+c, y0, x1, y0+rad-c, x1, y0+rad).
		LineTo(x1, y1-rad).
		CubeTo(x1, y1-rad+c, x1-rad+c, y1, x1-rad, y1).
		LineTo(x0+rad, y1).
		CubeTo(x0+rad-c, y1, x0, y1-rad+c, x0, y1-rad).
		LineTo(x0, y0+rad).
		CubeTo(x0, y0+rad-c, x0+rad-c, y0, x0+rad, y0).
		Close()
}

func computeTourCardLayout(winW, winH, cardW, cardH float32, hole ui.Rect, hasSpotlight bool) (cardX, cardY float32, dir tourArrowDir, arrowAnchor float32) {
	const (
		margin     float32 = 12
		gap        float32 = 16
		sideMinGap float32 = 34
		cornerSafe float32 = 24
	)
	if !hasSpotlight {
		return clampF((winW-cardW)/2, margin, winW-cardW-margin),
			clampF((winH-cardH)/2, margin, winH-cardH-margin),
			tourArrowNone, 0
	}

	cx := hole.X + hole.W/2
	cy := hole.Y + hole.H/2

	placeBelow := func() (float32, float32, tourArrowDir, float32) {
		x := clampF(cx-cardW/2, margin, winW-cardW-margin)
		y := clampF(hole.Y+hole.H+gap, margin, winH-cardH-margin)
		ax := clampF(cx, x+cornerSafe, x+cardW-cornerSafe)
		return x, y, tourArrowUp, ax
	}
	placeAbove := func() (float32, float32, tourArrowDir, float32) {
		x := clampF(cx-cardW/2, margin, winW-cardW-margin)
		y := clampF(hole.Y-gap-cardH, margin, winH-cardH-margin)
		ax := clampF(cx, x+cornerSafe, x+cardW-cornerSafe)
		return x, y, tourArrowDown, ax
	}
	placeRight := func() (float32, float32, tourArrowDir, float32) {
		x := clampF(hole.X+hole.W+gap, margin, winW-cardW-margin)
		y := clampF(cy-cardH/2, margin, winH-cardH-margin)
		ay := clampF(cy, y+cornerSafe, y+cardH-cornerSafe)
		return x, y, tourArrowLeft, ay
	}
	placeLeft := func() (float32, float32, tourArrowDir, float32) {
		x := clampF(hole.X-gap-cardW, margin, winW-cardW-margin)
		y := clampF(cy-cardH/2, margin, winH-cardH-margin)
		ay := clampF(cy, y+cornerSafe, y+cardH-cornerSafe)
		return x, y, tourArrowRight, ay
	}

	if hole.Y < 130 {
		return placeBelow()
	}
	if winW-(hole.X+hole.W) >= cardW+sideMinGap {
		return placeRight()
	}
	if hole.X >= cardW+sideMinGap {
		return placeLeft()
	}
	if winH-(hole.Y+hole.H) >= cardH+sideMinGap {
		return placeBelow()
	}
	if hole.Y >= cardH+sideMinGap {
		return placeAbove()
	}
	return clampF(cx-cardW/2, margin, winW-cardW-margin),
		clampF(hole.Y+24, margin, winH-cardH-margin),
		tourArrowNone, 0
}

func paintTourArrow(p *ui.Painter, cardRect ui.Rect, dir tourArrowDir, anchor float32, cardBg, borderColor ui.Color) {
	if dir == tourArrowNone || cardRect.W <= 0 || cardRect.H <= 0 {
		return
	}
	const (
		arrowH     float32 = 9.5
		arrowHalfW float32 = 8
		overlap    float32 = 1.5
		cornerSafe float32 = 24
	)

	var fill, stroke ui.Path
	stroke.Join(ui.RoundJoin).Cap(ui.RoundCap)

	switch dir {
	case tourArrowUp:
		ax := clampF(anchor, cardRect.X+cornerSafe, cardRect.X+cardRect.W-cornerSafe)
		y := cardRect.Y
		fill.MoveTo(ax-arrowHalfW, y+overlap).LineTo(ax-arrowHalfW, y+0.5).LineTo(ax, y-arrowH).LineTo(ax+arrowHalfW, y+0.5).LineTo(ax+arrowHalfW, y+overlap).Close()
		stroke.MoveTo(ax-arrowHalfW, y+0.5).LineTo(ax, y-arrowH).LineTo(ax+arrowHalfW, y+0.5)
	case tourArrowDown:
		ax := clampF(anchor, cardRect.X+cornerSafe, cardRect.X+cardRect.W-cornerSafe)
		y := cardRect.Y + cardRect.H
		fill.MoveTo(ax-arrowHalfW, y-overlap).LineTo(ax-arrowHalfW, y-0.5).LineTo(ax, y+arrowH).LineTo(ax+arrowHalfW, y-0.5).LineTo(ax+arrowHalfW, y-overlap).Close()
		stroke.MoveTo(ax-arrowHalfW, y-0.5).LineTo(ax, y+arrowH).LineTo(ax+arrowHalfW, y-0.5)
	case tourArrowLeft:
		ay := clampF(anchor, cardRect.Y+cornerSafe, cardRect.Y+cardRect.H-cornerSafe)
		x := cardRect.X
		fill.MoveTo(x+overlap, ay-arrowHalfW).LineTo(x+0.5, ay-arrowHalfW).LineTo(x-arrowH, ay).LineTo(x+0.5, ay+arrowHalfW).LineTo(x+overlap, ay+arrowHalfW).Close()
		stroke.MoveTo(x+0.5, ay-arrowHalfW).LineTo(x-arrowH, ay).LineTo(x+0.5, ay+arrowHalfW)
	case tourArrowRight:
		ay := clampF(anchor, cardRect.Y+cornerSafe, cardRect.Y+cardRect.H-cornerSafe)
		x := cardRect.X + cardRect.W
		fill.MoveTo(x-overlap, ay-arrowHalfW).LineTo(x-0.5, ay-arrowHalfW).LineTo(x+arrowH, ay).LineTo(x-0.5, ay+arrowHalfW).LineTo(x-overlap, ay+arrowHalfW).Close()
		stroke.MoveTo(x-0.5, ay-arrowHalfW).LineTo(x+arrowH, ay).LineTo(x-0.5, ay+arrowHalfW)
	}

	p.FillPath(&fill, cardBg)
	p.StrokePath(&stroke, 1, borderColor)
}

func (w *Workbench) resolveTourTarget(step tourStepSpec) (rect ui.Rect, found bool, primaryFound bool) {
	if r, ok := w.tourTargets[step.Target]; ok && r.W > 0 && r.H > 0 {
		return r, true, true
	}
	for _, fb := range step.Fallbacks {
		if r, ok := w.tourTargets[fb]; ok && r.W > 0 && r.H > 0 {
			return r, true, false
		}
	}
	return ui.Rect{}, false, false
}

func (w *Workbench) renderOnboardingTour(c *ui.Context, tk *uiTokens) {
	if !w.isTourActive() {
		return
	}
	steps := w.buildTourSteps()
	if len(steps) == 0 {
		w.cancelTour()
		return
	}
	if w.tourStep < 0 {
		w.tourStep = 0
	}
	if w.tourStep >= len(steps) {
		w.tourStep = len(steps) - 1
	}
	idx := w.tourStep
	total := len(steps)
	step := steps[idx]

	ui.Overlay(c.Key("onboarding-tour-overlay"), func() {
		rootBox := ui.Box(c.Key("tour-scrim-root")).Fill().Modal()
		if !c.ShortcutRepeated() {
			switch {
			case rootBox.OverlayShortcut(0, ui.KeyEscape):
				w.FinishTour(false)
			case rootBox.OverlayShortcut(0, ui.KeyRight), rootBox.OverlayShortcut(0, ui.KeyEnter):
				w.NextTourStep()
			case rootBox.OverlayShortcut(0, ui.KeyLeft):
				w.PrevTourStep()
			}
		}

		win := rootBox.Bounds()
		winW, winH := win.W, win.H
		if winW <= 0 || winH <= 0 {
			winW, winH = 1280, 800
			c.Invalidate()
		}

		anim := ui.Local(rootBox, "tour-spotlight-anim", func() tourSpotlightAnim { return tourSpotlightAnim{} })
		if anim.lastStepID != step.ID {
			anim.lastStepID = step.ID
			anim.missingFrames = 0
		}

		rawRect, hasTarget, primaryOK := w.resolveTourTarget(step)
		if !primaryOK && anim.missingFrames < 2 {
			anim.missingFrames++
			c.Invalidate()
		}

		var targetHole ui.Rect
		targetR := step.Radius
		if hasTarget {
			pad := step.Pad
			x0 := clampF(rawRect.X-pad, 4, winW-8)
			y0 := clampF(rawRect.Y-pad, 4, winH-8)
			x1 := clampF(rawRect.X+rawRect.W+pad, x0+8, winW-4)
			y1 := clampF(rawRect.Y+rawRect.H+pad, y0+8, winH-4)
			targetHole = ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}

			now := c.Now()
			if !anim.initialized || c.Preferences().ReduceMotion {
				anim.from, anim.to, anim.cur = targetHole, targetHole, targetHole
				anim.fromR, anim.toR, anim.curR = targetR, targetR, targetR
				anim.startTime = now
				anim.initialized = true
			} else {
				if targetHole != anim.to || targetR != anim.toR {
					anim.from, anim.to = anim.cur, targetHole
					anim.fromR, anim.toR = anim.curR, targetR
					anim.startTime = now
				}
				const dur = 240 * time.Millisecond
				elapsed := now.Sub(anim.startTime)
				if elapsed >= dur {
					anim.cur, anim.curR = anim.to, anim.toR
				} else {
					k := continuityEase(float32(elapsed) / float32(dur))
					anim.cur = mixRect(anim.from, anim.to, k)
					anim.curR = anim.fromR + (anim.toR-anim.fromR)*k
					c.AnimationFrame()
				}
			}
		}

		curHole := anim.cur
		curR := anim.curR
		hasSpotlight := hasTarget && curHole.W > 0 && curHole.H > 0

		cardW := min(float32(368), max(240, winW-32))
		cardH := anim.cardHeight
		if cardH <= 0 {
			cardH = 188
		}
		cardX, cardY, arrowDir, arrowAnchor := computeTourCardLayout(winW, winH, cardW, cardH, curHole, hasSpotlight)

		cardBg := pick(tk.Dark, ui.RGB(36, 36, 38), ui.RGB(255, 255, 255))
		cardBorder := pick(tk.Dark, ui.RGBA(255, 255, 255, 0.14), ui.RGBA(24, 24, 24, 0.10))
		scrimAlpha := pick(tk.Dark, float32(0.64), 0.48)

		rootBox.Draw(func(p *ui.Painter, r ui.Rect) {
			var scrim ui.Path
			scrim.FillRule(ui.EvenOdd)
			scrim.MoveTo(r.X, r.Y).
				LineTo(r.X+r.W, r.Y).
				LineTo(r.X+r.W, r.Y+r.H).
				LineTo(r.X, r.Y+r.H).
				Close()
			if hasSpotlight {
				addRoundRect(&scrim, curHole, curR)
			}
			p.FillPath(&scrim, ui.RGBA(0, 0, 0, scrimAlpha))

			if hasSpotlight {
				var ring ui.Path
				addRoundRect(&ring, curHole, curR)
				p.StrokePath(&ring, 6, tk.Primary.Alpha(0.28))
				p.StrokePath(&ring, 2, tk.Primary)
			}
		})

		var cardBox ui.Element
		rootBox.Children(func() {
			cardBox = ui.Column(c.Key("tour-coachmark-card")).
				Absolute().Left(cardX).Top(cardY).Width(cardW).
				Padding(18, 20).Gap(12).Radius(16).
				Background(cardBg).Border(1, cardBorder).
				Shadow(0, 14, 34, 0, ui.RGBA(0, 0, 0, pick(tk.Dark, float32(0.50), 0.16))).
				Label("功能引导 " + step.Title)
			cardBox.Children(func() {
				// Row 1: Step counter + optional shortcut + Skip button
				uiRowBetween(c.Key("tour-header"), 8, func() {
					uiRow(c, 6, func() {
						ui.Row(c.Key("tour-step-badge")).Padding(3, 9).Radius(999).Background(tk.PrimaryBg).AlignItems(ui.Center).Children(func() {
							ui.Text(c, fmt.Sprintf("%d / %d", idx+1, total)).Font("monospace").FontSize(12).FontWeight(600).TextColor(tk.Primary).SingleLine()
						})
						if step.Shortcut != "" {
							ui.Row(c.Key("tour-shortcut-badge")).Padding(2, 7).Radius(6).Background(pick(tk.Dark, tk.Fill, tk.FillTertiary)).Border(1, tk.BorderSecondary).AlignItems(ui.Center).Children(func() {
								ui.Text(c, step.Shortcut).Font("monospace").FontSize(11.5).FontWeight(500).TextColor(tk.TextSecondary).SingleLine()
							})
						}
					})
					skipBtn := uiButton(c.Key("tour-skip"), "跳过", buttonProps{Variant: buttonText, Size: sizeSmall}).Label("跳过引导").PaddingX(8).FontSize(13)
					skipBtn.TextColor(pick(skipBtn.Hovered(), tk.Text, tk.TextSecondary))
					onClick(skipBtn, func() {
						w.FinishTour(false)
					})
				})

				// Row 2: Title
				ui.Text(c.Key("tour-title"), step.Title).FontSize(16).FontWeight(700).TextColor(tk.Text)

				// Row 3: Body
				ui.Text(c.Key("tour-body"), step.Body).FontSize(13.5).LineHeight(1.55).TextColor(tk.TextSecondary)

				// Row 4: Step dots + navigation buttons
				uiRowBetween(c.Key("tour-footer"), 10, func() {
					uiRow(c.Key("tour-dots"), 4, func() {
						for i := range total {
							dot := ui.Box(c.Key(fmt.Sprintf("tour-dot-%d", i))).Height(6).Radius(3)
							if i == idx {
								dot.Width(16).Background(tk.Primary)
							} else {
								dot.Width(6).Background(pick(tk.Dark, ui.RGBA(255, 255, 255, 0.22), tk.Border))
							}
						}
					}).Shrink(0)

					uiRow(c.Key("tour-actions"), 6, func() {
						if idx > 0 {
							prevBtn := uiButton(c.Key("tour-prev"), "上一步", buttonProps{Variant: buttonText, Size: sizeSmall}).PaddingX(10).FontSize(13)
							prevBtn.TextColor(pick(prevBtn.Hovered(), tk.Text, tk.TextSecondary))
							onClick(prevBtn, w.PrevTourStep)
						}
						if idx == total-1 {
							onClick(uiButton(c.Key("tour-try-demo"), "试玩示例看板", buttonProps{Size: sizeSmall}).PaddingX(10).FontSize(13), func() {
								w.FinishTour(true)
							})
							onClick(uiButton(c.Key("tour-finish"), "完成引导", buttonProps{Variant: buttonPrimary, Size: sizeSmall}).PaddingX(10).FontSize(13), func() {
								w.FinishTour(false)
							})
						} else {
							onClick(uiButton(c.Key("tour-next"), "下一步", buttonProps{Variant: buttonPrimary, Size: sizeSmall}).PaddingX(10).FontSize(13), w.NextTourStep)
						}
					}).Shrink(0)
				}).PaddingTop(4)
			})
		})

		measuredCard := cardBox.Bounds()
		if measuredCard.H > 0 {
			if abs32(measuredCard.H-anim.cardHeight) > 1 {
				anim.cardHeight = measuredCard.H
				c.Invalidate()
			}
		} else {
			measuredCard = ui.Rect{X: cardX, Y: cardY, W: cardW, H: cardH}
		}

		rootBox.DrawOver(func(p *ui.Painter, _ ui.Rect) {
			paintTourArrow(p, measuredCard, arrowDir, arrowAnchor, cardBg, cardBorder)
		})
	})
}
