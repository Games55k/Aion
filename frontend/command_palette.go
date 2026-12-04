package frontend

import (
	"context"
	"strconv"
	"strings"
	"time"

	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

const (
	paletteOpenDuration         = 240 * time.Millisecond
	paletteKeyboardOpenDuration = 180 * time.Millisecond
	paletteCloseDuration        = 140 * time.Millisecond
)

var paletteRowTransition = ui.ElementTransition{
	Duration:     180 * time.Millisecond,
	Ease:         ui.EaseInOut,
	ExitDuration: 60 * time.Millisecond,
	ExitEase:     exitEase,
	Position:     true,
	Enter:        &ui.Motion{},
	Exit:         &ui.Motion{},
}

type cmdPaletteAnimState struct {
	initialized  bool
	shown        bool
	closing      bool
	fromKeyboard bool
	panelRect    ui.Rect
	progress     float32
	fade         float32
	lastQuery    string
	lastCount    int
}

type commandPaletteCacheKey struct {
	query              string
	projectsVer        uint64
	focusTasksVer      uint64
	paletteArchivedVer uint64
	jobAppsVer         uint64
	hiddenModulesVer   uint64
	activeProjLen      int
	archivedProjLen    int
	focusTasksLen      int
	archivedTasksLen   int
	jobAppsLen         int
	activeProjectID    string
	navPage            NavPage
}

type commandPaletteCache struct {
	valid bool
	key   commandPaletteCacheKey
	items []paletteItem
}

type paletteItem struct {
	Key      string
	Group    string
	Title    string
	Subtitle string
	Badge    string
	BadgeCol tagColor
	Icon     *ui.SVG
	Shortcut string
	Run      func()
}

// OpenCommandPalette opens the global ⌘K command palette unless another modal is open
// or a backup restore is running.
func (w *Workbench) OpenCommandPalette() {
	if w.IsRestoring() || w.hasOpenModal() {
		return
	}
	w.cmdPaletteOpen = true
	w.cmdPaletteQuery = ""
	w.cmdPaletteIndex = 0
	w.cmdPaletteNeedFocus = true
	if !w.IsBusy() {
		w.reloadFocusTasks(true)
		w.reloadProjects(true)
		w.reloadPaletteArchivedTasks(true)
		w.reloadJobApplications(true)
	}
}

func (w *Workbench) reloadPaletteArchivedTasks(async bool) {
	service := w.app.Projects
	w.loadUI("palette-archived", async, func() func() {
		allTasks, err := service.SearchTasks(context.Background(), projects.SearchTasksFilter{
			IncludeArchived: true,
		})
		return func() {
			if err != nil {
				return
			}
			archivedSet := make(map[string]bool, len(w.archivedProjects))
			for _, ap := range w.archivedProjects {
				archivedSet[ap.ID] = true
			}
			archivedTasks := make([]model.Task, 0)
			for _, t := range allTasks {
				if archivedSet[t.ProjectID] {
					archivedTasks = append(archivedTasks, t)
				}
			}
			w.paletteArchivedTasks = archivedTasks
			w.paletteArchivedVer++
		}
	})
}

// CloseCommandPalette closes the global command palette.
func (w *Workbench) CloseCommandPalette() {
	if w.cmdPaletteOpen && !w.cmdPaletteFromKeyboard {
		w.cmdPaletteRestoreFocus = true
	}
	w.cmdPaletteOpen = false
	w.cmdPaletteNeedFocus = false
}

// ToggleCommandPalette toggles the global ⌘K command palette.
func (w *Workbench) ToggleCommandPalette() {
	if w.cmdPaletteOpen {
		w.CloseCommandPalette()
		return
	}
	w.OpenCommandPalette()
}

// CommandPaletteOpen reports whether the global command palette is open.
func (w *Workbench) CommandPaletteOpen() bool {
	return w.cmdPaletteOpen
}

func (w *Workbench) buildCommandPaletteItems(rawQuery string) []paletteItem {
	cacheKey := commandPaletteCacheKey{
		query:              rawQuery,
		projectsVer:        w.projectsVer,
		focusTasksVer:      w.focusTasksVer,
		paletteArchivedVer: w.paletteArchivedVer,
		jobAppsVer:         w.jobAppsVer,
		hiddenModulesVer:   w.hiddenModulesVer,
		activeProjLen:      len(w.activeProjects),
		archivedProjLen:    len(w.archivedProjects),
		focusTasksLen:      len(w.focusTasks),
		archivedTasksLen:   len(w.paletteArchivedTasks),
		jobAppsLen:         len(w.jobApps),
		activeProjectID:    w.activeProjectID,
		navPage:            w.navPage,
	}
	if w.paletteCache.valid && w.paletteCache.key == cacheKey {
		return w.paletteCache.items
	}

	q := strings.ToLower(strings.TrimSpace(rawQuery))
	match := func(fields ...string) bool {
		if q == "" {
			return true
		}
		for _, f := range fields {
			if model.ContainsFold(f, q) {
				return true
			}
		}
		return false
	}

	showProjects := w.IsModuleVisible("projects")
	showJobs := w.IsModuleVisible("job_applications")

	items := make([]paletteItem, 0, 24)

	// 1. Quick Commands
	addCmd := func(key, title, subtitle, keywords, shortcut string, icon *ui.SVG, run func()) {
		if match(title, subtitle, keywords) {
			items = append(items, paletteItem{
				Key:      "cmd:" + key,
				Group:    "快捷操作",
				Title:    title,
				Subtitle: subtitle,
				Icon:     icon,
				Shortcut: shortcut,
				Run:      run,
			})
		}
	}

	addCmd("focus", "打开聚焦总览", "", "focus today home 聚焦 总览 今日", "⌘1", iconTarget(), func() {
		w.NavigateTo(NavFocus)
	})
	if showProjects {
		addCmd("projects", "切换到项目工作区", "", "projects board kanban 项目 看板", "⌘2", iconFolderKanban(), func() {
			w.SwitchModule("projects")
		})
		addCmd("new-project", "新建项目", "", "create new project 新建 创建 项目", "", iconFolderPlus(), func() {
			w.SwitchModule("projects")
			w.OpenCreateProjectModal()
		})
		if len(w.activeProjects) > 0 {
			addCmd("new-task", "新建任务", "", "create new task 新建 创建 任务", "", iconPlus(), func() {
				if w.activeProjectID == "" {
					w.SelectProject(w.activeProjects[0].ID)
				} else if w.navPage != NavProjectBoard {
					w.NavigateTo(NavProjectBoard)
				}
				w.OpenCreateTaskModal(model.Planned)
			})
		}
	}
	if showJobs {
		addCmd("jobs", "切换到求职工作区", "", "jobs career applications 求职 投递 面试", "⌘3", iconBriefcase(), func() {
			w.SwitchModule("job_applications")
		})
		addCmd("new-job", "新增求职投递", "", "create new job application 新增 投递 求职", "", iconPlus(), func() {
			w.SwitchModule("job_applications")
			w.OpenJobCreateModal()
		})
	}
	addCmd("trash", "打开回收站", "", "trash recycle restore 回收站 恢复", "", iconTrash2(), func() {
		w.NavigateTo(NavTrash)
	})
	addCmd("settings", "打开全局设置", "", "settings preferences backup mcp 设置 备份", "⌘,", iconSettings(), func() {
		w.NavigateTo(NavSettings)
	})
	addCmd("feedback", "反馈与建议 (GitHub Issues)", "", "feedback issue bug github 反馈 建议 报错", "", iconMessageSquare(), func() {
		w.OpenFeedbackPage()
	})

	// 2. Projects
	if showProjects {
		maxProj := 4
		if q != "" {
			maxProj = 8
		}
		added := 0
		for _, proj := range w.activeProjects {
			p := proj
			if q != "" && !model.ContainsFold(p.Name, q) && !model.ContainsFold(p.Description, q) {
				continue
			}
			sum := w.projectSummaries[p.ID]
			badge := ""
			if sum.Total > 0 {
				badge = strconv.Itoa(sum.Done) + "/" + strconv.Itoa(sum.Total)
			}
			items = append(items, paletteItem{
				Key:      "proj:" + p.ID,
				Group:    "项目",
				Title:    p.Name,
				Subtitle: p.Description,
				Badge:    badge,
				BadgeCol: tagGray,
				Icon:     ProjectIconSVG(p.Icon),
				Run: func() {
					w.SelectProject(p.ID)
				},
			})
			added++
			if added >= maxProj {
				break
			}
		}
		if q != "" {
			archivedMatchesExtra := model.ContainsFold("归档 archived", q)
			for _, proj := range w.archivedProjects {
				p := proj
				if !archivedMatchesExtra && !model.ContainsFold(p.Name, q) && !model.ContainsFold(p.Description, q) {
					continue
				}
				items = append(items, paletteItem{
					Key:      "arch-proj:" + p.ID,
					Group:    "已归档项目",
					Title:    p.Name,
					Subtitle: p.Description,
					Badge:    "已归档",
					BadgeCol: tagGray,
					Icon:     ProjectIconSVG(p.Icon),
					Run: func() {
						w.SelectProject(p.ID)
					},
				})
				added++
				if added >= maxProj+4 {
					break
				}
			}
		}
	}

	// 3. Tasks across active projects (and archived projects when searching)
	if showProjects {
		maxTasks := 4
		if q != "" {
			maxTasks = 10
		}
		added := 0
		archivedMatchesExtra := q != "" && model.ContainsFold("已归档 archived", q)
		appendTask := func(task model.Task, archived bool) {
			projName := w.projectNames[task.ProjectID]
			if q != "" {
				matched := (archived && archivedMatchesExtra) ||
					model.ContainsFold(task.Title, q) ||
					model.ContainsFold(task.Description, q) ||
					model.ContainsFold(projName, q)
				if !matched {
					for _, tag := range task.Tags {
						if model.ContainsFold(tag, q) {
							matched = true
							break
						}
					}
					if !matched && len(task.Tags) > 1 && strings.ContainsRune(q, ' ') {
						matched = model.ContainsFold(strings.Join(task.Tags, " "), q)
					}
				}
				if !matched {
					return
				}
			}
			sub := projName
			if archived {
				if sub != "" {
					sub += " · "
				}
				sub += "已归档"
			}
			if task.DueDate != "" {
				if sub != "" {
					sub += " · "
				}
				sub += "截止 " + task.DueDate
			}
			badge, badgeCol := taskStatusBadge(task.Status)
			items = append(items, paletteItem{
				Key:      "task:" + task.ID,
				Group:    "任务",
				Title:    task.Title,
				Subtitle: sub,
				Badge:    badge,
				BadgeCol: badgeCol,
				Icon:     iconSquareCheckBig(),
				Run: func() {
					w.OpenFocusTask(task)
				},
			})
			added++
		}
		for _, t := range w.focusTasks {
			if q == "" && t.Status == model.Done {
				continue
			}
			appendTask(t, false)
			if added >= maxTasks {
				break
			}
		}
		if q != "" && added < maxTasks {
			for _, t := range w.paletteArchivedTasks {
				appendTask(t, true)
				if added >= maxTasks {
					break
				}
			}
		}
	}

	// 4. Job Applications
	if showJobs {
		maxJobs := 4
		if q != "" {
			maxJobs = 10
		}
		added := 0
		for _, a := range w.jobApps {
			app := a
			if q == "" && app.Lifecycle != model.JobLifecycleActive {
				continue
			}
			if q != "" &&
				!model.ContainsFold(app.CompanyName, q) &&
				!model.ContainsFold(app.PositionName, q) &&
				!model.ContainsFold(app.Channel, q) &&
				!model.ContainsFold(app.Notes, q) &&
				!model.ContainsFold(app.Stage.Label(), q) {
				continue
			}
			stageCol := tagProcessing
			if app.Lifecycle == model.JobLifecycleClosed {
				stageCol = tagGray
			} else if app.Stage == model.JobStageOffer {
				stageCol = tagGreen
			}
			items = append(items, paletteItem{
				Key:      "job:" + app.ID,
				Group:    "求职投递",
				Title:    app.CompanyName + " · " + app.PositionName,
				Subtitle: "投递于 " + app.AppliedDate,
				Badge:    app.Stage.Label(),
				BadgeCol: stageCol,
				Icon:     iconBriefcase(),
				Run: func() {
					w.OpenFocusJob(app.ID)
				},
			})
			added++
			if added >= maxJobs {
				break
			}
		}
	}

	w.paletteCache = commandPaletteCache{
		valid: true,
		key:   cacheKey,
		items: items,
	}
	return items
}

func taskStatusBadge(st model.Status) (string, tagColor) {
	switch st {
	case model.InProgress:
		return "进行中", tagProcessing
	case model.Done:
		return "已完成", tagGreen
	default:
		return "计划中", tagGray
	}
}

func (w *Workbench) executePaletteItem(it paletteItem) {
	w.cmdPaletteOpen = false
	w.cmdPaletteNeedFocus = false
	w.cmdPaletteRestoreFocus = false
	if it.Run != nil {
		it.Run()
	}
}

func (w *Workbench) paletteTransformOffset(panelRect ui.Rect, fromKeyboard bool) (dx, dy, fromScale float32) {
	if !fromKeyboard && w.cmdPaletteTriggerRect.W > 0 && panelRect.W > 0 {
		panelCX := panelRect.X + panelRect.W/2
		trigCX := w.cmdPaletteTriggerRect.X + w.cmdPaletteTriggerRect.W/2
		// Nudge origin subtly toward the topbar search trigger without excessive cross-screen flight.
		dx = min(max((trigCX-panelCX)*0.22, -72), 72)
		dy = min(max((w.cmdPaletteTriggerRect.Y-panelRect.Y)*0.5, -32), -8)
		return dx, dy, 0.94
	}
	return 0, -12, 0.96
}

func (w *Workbench) renderCommandPaletteModal(c *ui.Context, tk *uiTokens) {
	host := ui.Box(c.Key("cmd-palette-motion-host")).Absolute().Size(0, 0)
	st := ui.Local(host, "anim", func() cmdPaletteAnimState { return cmdPaletteAnimState{} })

	reduceMotion := c.Preferences().ReduceMotion
	instant := c.Instant()
	firstMount := !st.initialized
	st.initialized = true

	if w.cmdPaletteOpen {
		if !st.shown {
			st.shown = true
			st.closing = false
			st.fromKeyboard = w.cmdPaletteFromKeyboard
			if firstMount {
				host.Jump("pal-progress", 1)
				host.Jump("pal-fade", 1)
			} else {
				host.Jump("pal-progress", 0)
				host.Jump("pal-fade", 0)
			}
		} else if st.closing {
			// Reopened mid-close: smoothly reverse from current frame.
			st.closing = false
			st.fromKeyboard = w.cmdPaletteFromKeyboard
		}
	} else {
		if !st.shown {
			return
		}
		if !st.closing {
			st.closing = true
		}
	}

	target := float32(1)
	dur := paletteOpenDuration
	ease := softEase
	if st.fromKeyboard {
		dur = paletteKeyboardOpenDuration
	}
	if st.closing {
		target = 0
		dur = paletteCloseDuration
		ease = exitEase
	}

	progress := host.AnimateTo("pal-progress", target, ui.Animation{
		Duration: dur,
		Ease:     ease,
	})
	fadeDur := reducedMotionFadeDuration
	fadeEase := easeOut
	if !reduceMotion {
		fadeDur = dur
		fadeEase = ease
	}
	fade := host.AnimateTo("pal-fade", target, ui.Animation{
		Duration:  fadeDur,
		Ease:      fadeEase,
		NonMotion: true,
	})
	st.progress = progress
	st.fade = fade

	if st.closing {
		done := (!reduceMotion && progress <= 0.001) || (reduceMotion && fade <= 0.001)
		if done {
			*st = cmdPaletteAnimState{initialized: true}
			c.Invalidate()
			return
		}
		w.renderClosingCommandPaletteOverlay(c, tk, st, progress, fade, reduceMotion)
		return
	}

	var dismissed bool
	dialogOpen := true
	ui.DialogBase(c.Key("command-palette"), &dialogOpen, func(backdrop, panel ui.Element) {
		items := w.buildCommandPaletteItems(w.cmdPaletteQuery)
		st.lastQuery = w.cmdPaletteQuery
		st.lastCount = len(items)
		if len(items) == 0 {
			w.cmdPaletteIndex = 0
		} else {
			if w.cmdPaletteIndex < 0 {
				w.cmdPaletteIndex = 0
			}
			if w.cmdPaletteIndex >= len(items) {
				w.cmdPaletteIndex = len(items) - 1
			}
		}

		switch {
		case panel.OverlayShortcut(0, ui.KeyEscape):
			w.CloseCommandPalette()
		case panel.OverlayShortcut(0, ui.KeyDown) && len(items) > 0:
			w.cmdPaletteIndex = (w.cmdPaletteIndex + 1) % len(items)
		case panel.OverlayShortcut(0, ui.KeyUp) && len(items) > 0:
			w.cmdPaletteIndex = (w.cmdPaletteIndex - 1 + len(items)) % len(items)
		case panel.OverlayShortcut(0, ui.KeyEnter) && len(items) > 0:
			w.executePaletteItem(items[w.cmdPaletteIndex])
		}

		if panel.Dismissed() {
			dismissed = true
		}

		dimAlpha := progress
		if reduceMotion {
			dimAlpha = fade
		}
		backdrop.Padding(72, 16, 32, 16).AlignItems(ui.Center).Justify(ui.Start).
			Background(tk.BgContainer.Alpha(0.45 * dimAlpha))

		panel.Width(640).MaxWidthPercent(100).MaxHeight(540).Radius(24).Clip().
			Background(tk.BgElevated).TextColor(tk.Text).FontSize(tk.FontSize)
		tk.Elevate(panel, boxShadow)

		animating := !reduceMotion && !instant && progress < 0.999
		if !animating {
			if b := panel.Bounds(); b.W > 0 && b.H > 0 {
				st.panelRect = b
			}
		}
		if reduceMotion {
			panel.Opacity(fade)
		} else if animating {
			refRect := st.panelRect
			if refRect.W <= 0 {
				vp := w.windowBounds
				if vp.W <= 0 {
					vp = ui.Rect{W: 1320, H: 840}
				}
				pw := min(float32(640), max(vp.W-32, 1))
				refRect = ui.Rect{X: vp.X + (vp.W-pw)/2, Y: vp.Y + 72, W: pw, H: 480}
			}
			dx, dy, fromScale := w.paletteTransformOffset(refRect, st.fromKeyboard)
			sc := lerpFloat(fromScale, 1, progress)
			panel.TransformOrigin(0.5, 0).Scale(sc, sc).Translate(dx*(1-progress), dy*(1-progress))
		}

		panel.Children(func() {
			// Search Bar Header
			ui.Row(c).Padding(16, 20).Gap(12).AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
				uiIconBox(c, iconSearch(), tk.TextSecondary)
				beforeQ := w.cmdPaletteQuery
				inp := ui.TextInputBase(c.Key("cmd-palette-input"), &w.cmdPaletteQuery).
					FocusRing(false).
					Placeholder("搜索项目、任务、投递或命令").
					Label("全局命令面板搜索").
					Grow(1).MinWidth(0).FontSize(16).TextColor(tk.Text)
				if w.cmdPaletteNeedFocus {
					inp.Focus()
					w.cmdPaletteNeedFocus = false
				}
				if w.cmdPaletteQuery != beforeQ {
					w.cmdPaletteIndex = 0
				}
				if inp.Submitted() && len(items) > 0 {
					w.executePaletteItem(items[w.cmdPaletteIndex])
				}
				escWrap := ui.Box(c.Key("cmd-palette-esc"))
				if animating {
					escWrap.Translate(14*(1-progress), 0).Opacity(progress)
				}
				escWrap.Children(func() {
					uiTag(c, "Esc", tagProps{
						Size:    sizeSmall,
						Variant: tagFilled,
						Color:   tagGray,
					})
				})
			})

			// Results List with Smooth Filter Reflow and Single Sliding Highlight
			ui.Scroll(c.Key("cmd-palette-scroll")).Shrink(1).MaxHeight(400).AlignSelf(ui.Stretch).Children(func() {
				listCol := ui.Column(c.Key("cmd-palette-list")).Padding(4, 12, 12, 12).Gap(4).AlignSelf(ui.Stretch)
				hlState := ui.Local(listCol, "palette-hl", func() slidingHighlightState { return slidingHighlightState{} })
				useStaticHL := instant || listCol.Bounds().W <= 0
				hlKey := ""
				var hlRect ui.Rect

				listCol.Children(func() {
					if len(items) == 0 {
						ui.Column(c.Key("palette-empty")).Padding(40, 16).Gap(8).AlignItems(ui.Center).AlignSelf(ui.Stretch).
							Transition(paletteRowTransition).Children(func() {
							ui.Text(c, "无匹配结果").FontSize(14).FontWeight(500).TextColor(tk.TextSecondary)
						})
						return
					}
					lastGroup := ""
					for i, it := range items {
						item := it
						idx := i
						if item.Group != lastGroup {
							lastGroup = item.Group
							topPad := float32(12)
							if idx == 0 {
								topPad = 4
							}
							ui.Row(c.Key("grp-"+item.Group)).Padding(topPad, 12, 4, 12).AlignSelf(ui.Stretch).
								Transition(paletteRowTransition).Children(func() {
								ui.Text(c, item.Group).FontSize(12).FontWeight(600).TextColor(tk.TextSecondary).SingleLine()
							})
						}
						selected := idx == w.cmdPaletteIndex
						btn := ui.ButtonBase(c.Key(item.Key)).Padding(12, 12).Gap(12).Radius(12).
							AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).
							Cursor(ui.CursorPointer).Label("命令面板项 " + item.Title).
							Transition(paletteRowTransition)
						if selected && useStaticHL {
							btn.Background(tk.FillQuaternary)
						}
						btn.Children(func() {
							ui.Row(c).Gap(12).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
								iconCol := tk.TextSecondary
								if selected {
									iconCol = tk.Primary
								}
								uiIconBox(c, item.Icon, iconCol)
								ui.Column(c).Gap(4).Grow(1).MinWidth(0).Children(func() {
									ui.Text(c, item.Title).FontSize(14).FontWeight(500).TextColor(tk.Text).SingleLine()
									if item.Subtitle != "" {
										ui.Text(c, item.Subtitle).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
									}
								})
							})
							ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
								if item.Badge != "" {
									uiTag(c, item.Badge, tagProps{
										Size:    sizeSmall,
										Variant: tagFilled,
										Color:   item.BadgeCol,
									})
								}
								if item.Shortcut != "" {
									uiTag(c, item.Shortcut, tagProps{
										Size:    sizeSmall,
										Variant: tagFilled,
										Color:   tagGray,
									})
								}
							})
						})
						if selected {
							hlKey = item.Key
							hlRect = btn.Bounds()
						}
						if btn.Hovered() && w.cmdPaletteIndex != idx {
							w.cmdPaletteIndex = idx
						}
						if btn.Clicked() {
							w.executePaletteItem(item)
						}
					}
				})
				applySlidingHighlight(c, listCol, hlState, hlKey, hlRect, tk.FillQuaternary, 12)
			})

			// Footer Status
			ui.Row(c).Padding(12, 20).Gap(16).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).
				Background(tk.FillQuaternary).Children(func() {
				ui.Text(c, "↑↓ 选择  ·  ↵ 执行  ·  Esc 关闭").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
				ui.Text(c, strconv.Itoa(len(items))+" 项").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
			})
		})
	})

	if dismissed && w.cmdPaletteOpen {
		w.CloseCommandPalette()
		c.Invalidate()
	}
}

func (w *Workbench) renderClosingCommandPaletteOverlay(c *ui.Context, tk *uiTokens, st *cmdPaletteAnimState, progress, fade float32, reduceMotion bool) {
	dimAlpha := progress
	if reduceMotion {
		dimAlpha = fade
	}
	ui.Overlay(c, func() {
		back := ui.Box(c.Key("cmd-palette-closing-backdrop")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Padding(72, 16, 32, 16).AlignItems(ui.Center).Justify(ui.Start).
			Background(tk.BgContainer.Alpha(0.45 * dimAlpha)).
			IgnoreInput(true).AccessHidden(true)
		back.Children(func() {
			h := st.panelRect.H
			if h <= 0 {
				h = 360
			}
			shell := ui.Column(c.Key("cmd-palette-closing-panel")).Width(640).MaxWidthPercent(100).Height(h).
				Radius(24).Clip().Background(tk.BgElevated).TextColor(tk.Text).
				IgnoreInput(true).AccessHidden(true)
			tk.Elevate(shell, boxShadow)
			if reduceMotion {
				shell.Opacity(fade)
			} else {
				dx, dy, fromScale := w.paletteTransformOffset(st.panelRect, st.fromKeyboard)
				sc := lerpFloat(fromScale, 1, progress)
				shell.TransformOrigin(0.5, 0).Scale(sc, sc).Translate(dx*(1-progress), dy*(1-progress)).Opacity(progress)
			}
			shell.Children(func() {
				ui.Row(c).Padding(16, 20).Gap(12).AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
					uiIconBox(c, iconSearch(), tk.TextSecondary)
					q := st.lastQuery
					if q == "" {
						ui.Text(c, "搜索项目、任务、投递或命令").FontSize(16).TextColor(tk.TextPlaceholder).SingleLine()
					} else {
						ui.Text(c, q).FontSize(16).TextColor(tk.Text).SingleLine()
					}
				})
			})
		})
	})
}
