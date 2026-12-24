package frontend

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"aion/backend"
	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

type paletteItem struct {
	Key, Group, Title, Subtitle, Badge, Shortcut string
	BadgeCol                                     tagColor
	Icon                                         *ui.SVG
	Run                                          func()
}

func (w *Workbench) OpenCommandPalette() {
	if w.IsRestoring() || w.hasOpenModal() {
		return
	}
	w.CancelRecordingShortcut()
	w.cmdPaletteOpen, w.cmdPaletteQuery, w.cmdPaletteIndex, w.cmdPaletteNeedFocus = true, "", 0, true
	if !w.IsBusy() {
		w.ReloadFocusTasks()
		w.ReloadProjects()
		w.reloadPaletteArchivedTasks()
		w.ReloadJobApplications()
	}
}

func (w *Workbench) reloadPaletteArchivedTasks() {
	allTasks, err := w.app.Projects.SearchTasks(context.Background(), projects.SearchTasksFilter{IncludeArchived: true})
	if err != nil {
		return
	}
	w.paletteArchivedTasks = slices.DeleteFunc(allTasks, func(t model.Task) bool {
		return !slices.ContainsFunc(w.archivedProjects, func(ap model.Project) bool { return ap.ID == t.ProjectID })
	})
}

func (w *Workbench) CloseCommandPalette() {
	if w.cmdPaletteOpen && !w.cmdPaletteFromKeyboard {
		w.cmdPaletteRestoreFocus = true
	}
	w.cmdPaletteOpen, w.cmdPaletteNeedFocus = false, false
}

func (w *Workbench) ToggleCommandPalette() {
	if w.cmdPaletteOpen {
		w.CloseCommandPalette()
		return
	}
	w.OpenCommandPalette()
}

func (w *Workbench) CommandPaletteOpen() bool { return w.cmdPaletteOpen }

func (w *Workbench) buildCommandPaletteItems(rawQuery string) []paletteItem {
	q := strings.ToLower(strings.TrimSpace(rawQuery))
	match := func(fields ...string) bool {
		return q == "" || slices.ContainsFunc(fields, func(f string) bool { return model.ContainsFold(f, q) })
	}

	showProjects, showJobs := w.IsModuleVisible("projects"), w.IsModuleVisible("job_applications")
	items := make([]paletteItem, 0, 24)
	addCmd := func(key, title, kw, sc string, icon *ui.SVG, run func()) {
		if match(title, kw) {
			items = append(items, paletteItem{Key: "cmd:" + key, Group: "快捷操作", Title: title, Icon: icon, Shortcut: sc, Run: run})
		}
	}

	addCmd("focus", "打开聚焦总览", "focus today home 聚焦 总览 今日", w.shortcutLabel(backend.ShortcutNavFocus), iconTarget(), func() { w.NavigateTo(NavFocus) })
	if showProjects {
		addCmd("projects", "切换到项目工作区", "projects board kanban 项目 看板", w.shortcutLabel(backend.ShortcutNavProjects), iconFolderKanban(), func() { w.SwitchModule("projects") })
		addCmd("new-project", "新建项目", "create new project 新建 创建 项目", "", iconFolderPlus(), func() { w.SwitchModule("projects"); w.OpenCreateProjectModal() })
		addCmd("new-task", "新建任务", "create new task 新建 创建 任务", "", iconPlus(), func() {
			if len(w.activeProjects) > 0 {
				if w.activeProjectID == "" {
					w.SelectProject(w.activeProjects[0].ID)
				} else if w.navPage != NavProjectBoard {
					w.NavigateTo(NavProjectBoard)
				}
			}
			w.OpenCreateTaskModal(model.Planned)
		})
	}
	if showJobs {
		addCmd("jobs", "切换到求职工作区", "jobs career applications 求职 投递 面试", w.shortcutLabel(backend.ShortcutNavJobs), iconBriefcase(), func() { w.SwitchModule("job_applications") })
		addCmd("new-job", "新增求职投递", "create new job application 新增 投递 求职", "", iconPlus(), func() { w.SwitchModule("job_applications"); w.OpenJobCreateModal() })
	}
	addCmd("trash", "打开回收站", "trash recycle restore 回收站 恢复", "", iconTrash2(), func() { w.NavigateTo(NavTrash) })
	addCmd("settings", "打开全局设置", "settings preferences backup mcp 设置 备份", w.shortcutLabel(backend.ShortcutNavSettings), iconSettings(), func() { w.NavigateTo(NavSettings) })
	addCmd("feedback", "反馈与建议 (GitHub Issues)", "feedback issue bug github 反馈 建议 报错", "", iconMessageSquare(), w.OpenFeedbackPage)
	addCmd("tour", "开始功能引导", "tour guide quick start onboarding help 功能引导 引导 快速开始 新手 帮助", "", iconSparkles(), w.StartTour)

	if showProjects {
		maxProj, maxTasks := pick(q != "", 8, 4), pick(q != "", 10, 4)
		added := 0
		for _, p := range w.activeProjects {
			if !match(p.Name, p.Description) {
				continue
			}
			s := w.projectSummaries[p.ID]
			id := p.ID
			items = append(items, paletteItem{Key: "proj:" + id, Group: "项目", Title: p.Name, Subtitle: p.Description, Badge: pick(s.Total > 0, strconv.Itoa(s.Done)+"/"+strconv.Itoa(s.Total), ""), BadgeCol: tagGray, Icon: ProjectIconSVG(p.Icon), Run: func() { w.SelectProject(id) }})
			if added++; added >= maxProj {
				break
			}
		}
		if q != "" {
			archHit := model.ContainsFold("归档 archived", q)
			for _, p := range w.archivedProjects {
				if !archHit && !match(p.Name, p.Description) {
					continue
				}
				id := p.ID
				items = append(items, paletteItem{Key: "arch-proj:" + id, Group: "已归档项目", Title: p.Name, Subtitle: p.Description, Badge: "已归档", BadgeCol: tagGray, Icon: ProjectIconSVG(p.Icon), Run: func() { w.SelectProject(id) }})
				if added++; added >= maxProj+4 {
					break
				}
			}
		}

		added = 0
		archHit := q != "" && model.ContainsFold("已归档 archived", q)
		appendTask := func(task model.Task, archived bool) {
			projName := w.projectNames[task.ProjectID]
			if q != "" && !(archived && archHit) && !match(task.Title, task.Description, projName, strings.Join(task.Tags, " ")) {
				return
			}
			parts := slices.DeleteFunc([]string{projName, pick(archived, "已归档", ""), pick(task.DueDate != "", "截止 "+task.DueDate, "")}, func(s string) bool { return s == "" })
			badge, badgeCol := pick(task.Status == model.InProgress, "进行中", pick(task.Status == model.Done, "已完成", "计划中")), pick(task.Status == model.InProgress, tagProcessing, pick(task.Status == model.Done, tagGreen, tagGray))
			items = append(items, paletteItem{Key: "task:" + task.ID, Group: "任务", Title: task.Title, Subtitle: strings.Join(parts, " · "), Badge: badge, BadgeCol: badgeCol, Icon: iconSquareCheckBig(), Run: func() { w.OpenFocusTask(task) }})
			added++
		}
		for _, t := range w.focusTasks {
			if q == "" && t.Status == model.Done {
				continue
			}
			if appendTask(t, false); added >= maxTasks {
				break
			}
		}
		if q != "" && added < maxTasks {
			for _, t := range w.paletteArchivedTasks {
				if appendTask(t, true); added >= maxTasks {
					break
				}
			}
		}
	}

	if showJobs {
		maxJobs, added := pick(q != "", 10, 4), 0
		for _, a := range w.jobApps {
			if (q == "" && a.Lifecycle != model.JobLifecycleActive) || !match(a.CompanyName, a.PositionName, a.Channel, a.Notes, a.Stage.Label()) {
				continue
			}
			col := pick(a.Lifecycle == model.JobLifecycleClosed, tagGray, pick(a.Stage == model.JobStageOffer, tagGreen, tagProcessing))
			id := a.ID
			items = append(items, paletteItem{Key: "job:" + id, Group: "求职投递", Title: a.CompanyName + " · " + a.PositionName, Subtitle: "投递于 " + a.AppliedDate, Badge: a.Stage.Label(), BadgeCol: col, Icon: iconBriefcase(), Run: func() { w.OpenFocusJob(id) }})
			if added++; added >= maxJobs {
				break
			}
		}
	}
	return items
}

func (w *Workbench) executePaletteItem(it paletteItem) {
	if !w.cmdPaletteOpen {
		return
	}
	w.cmdPaletteOpen, w.cmdPaletteNeedFocus, w.cmdPaletteRestoreFocus = false, false, false
	if it.Run != nil {
		it.Run()
	}
}

type paletteFlight struct {
	modalMotion
	steps                  int
	stepQuery              string
	anchor, panelLocal     ui.Rect
	panel, icon            motionLayer
	fromKeyboard, executed bool
	refresh                int
	lastQuery              string
	lastIndex              int
	scroll                 ui.ScrollState
	capturedScroll         float32
	pointer                ui.Point
	havePointer            bool
}

func commandPaletteFlight(c *ui.Context) *paletteFlight {
	return ui.Local(c.Root(), "command-palette-motion", func() paletteFlight { return paletteFlight{} })
}

func (f *paletteFlight) paint(p *ui.Painter, tk *uiTokens) {
	end := f.panel.bounds
	if end.W <= 0 || end.H <= 0 {
		return
	}
	start := f.anchor
	keyboard := f.fromKeyboard || start.W == 0
	if keyboard {
		start = ui.Rect{X: end.X + .02*end.W, Y: end.Y - 8, W: end.W * .96, H: end.H * .96}
	}
	pos, alpha := f.position, float32(1)
	if f.reduced {
		pos, alpha = 1, f.phase
	}
	box := mixRect(start, end, pos)
	radius := 16 + 8*pos
	paintModalSurface(p, tk, box, radius, pos, alpha)
	p.Clip(box, radius, func() {
		content := end
		content.X, content.Y = box.X, box.Y
		f.panel.drawAlpha(p, content, f.incoming)
		dest := f.icon.bounds
		dest.X += end.X - f.panelLocal.X
		dest.Y += end.Y - f.panelLocal.Y
		source := dest
		if keyboard {
			source.X += start.X - end.X
			source.Y += start.Y - end.Y
		} else {
			source.X = start.X + (start.W-dest.W)/2
			source.Y = start.Y + (start.H-dest.H)/2
		}
		f.icon.drawAlpha(p, mixRect(source, dest, pos), alpha)
	})
}

type paletteRows struct {
	query         string
	visible, next map[string]int
}
type paletteRowLayer struct {
	motionLayer
	selected bool
}

// The button and its pass-through presentation share a grid cell. Only
// the presentation changes position when filtering reorders the cells.
func (rows *paletteRows) present(c *ui.Context, btn ui.Element, key string, index int, changed, selected bool) {
	layer := ui.Local(btn, "result-layer", func() paletteRowLayer { return paletteRowLayer{} })
	v := motionDecoration(c.Key("presentation-" + key)).ColumnStart(1).RowStart(index).AlignSelf(ui.Stretch)
	tr := ui.ElementTransition{Position: true, Duration: 200 * time.Millisecond, Ease: ui.EaseInOut, Enter: &ui.Motion{}, Exit: &ui.Motion{}, ExitDuration: 60 * time.Millisecond}
	if rows.visible[key] == 0 {
		tr.Ease = arrivingEase
	}
	if c.Preferences().ReduceMotion {
		tr = fadeTransition()
	}
	moving := v.Transitioning()
	v.Transition(tr)
	project := changed || rows.visible[key] != index || moving || selected != layer.selected
	layer.selected = selected
	if project {
		btn.Effect(&layer.motionLayer)
		v.ZIndex(1)
		c.AnimationFrame()
	}
	v.Draw(func(p *ui.Painter, box ui.Rect) {
		if project || rows.visible[key] == 0 {
			layer.draw(p, box)
		}
	})
}

func (w *Workbench) renderCommandPaletteModal(c *ui.Context, tk *uiTokens) {
	f := commandPaletteFlight(c)
	wasOpen := w.cmdPaletteOpen
	if wasOpen && !f.open {
		f.fromKeyboard, f.executed = w.cmdPaletteFromKeyboard, false
	}
	f.update(c, c.Root(), "palette", wasOpen, pick(f.fromKeyboard, 200*time.Millisecond, 280*time.Millisecond))
	mask := tk.BgContainer.Alpha(.45)
	if !wasOpen {
		w.cmdPaletteFromKeyboard = false
		if f.moving() && f.panel.bitmap != nil {
			ui.Overlay(c, func() {
				motionDecoration(c.Key("palette-exit")).Absolute().Left(0).Right(0).Top(0).Bottom(0).ZIndex(-1).
					Background(mask.Alpha(f.phase)).Draw(func(p *ui.Painter, _ ui.Rect) { f.paint(p, tk) })
			})
		} else if !f.moving() {
			*f = paletteFlight{modalMotion: f.modalMotion, anchor: f.anchor}
		}
		return
	}
	ui.DialogBase(c.Key("command-palette"), &w.cmdPaletteOpen, func(backdrop, panel ui.Element) {
		if mods, key, ok := w.shortcutBinding(backend.ShortcutCommandPalette); ok && panel.OverlayShortcut(mods, key) && !c.ShortcutRepeated() {
			w.CloseCommandPalette()
		}
		backdrop.Padding(72, 16, 32, 16).AlignItems(ui.Center).Justify(ui.Start).Background(mask.Alpha(f.phase))
		tk.Elevate(panel.Width(640).MaxWidthPercent(100).MaxHeight(540).Radius(24).Clip().Background(tk.BgElevated).TextColor(tk.Text).FontSize(tk.FontSize), boxShadow)
		backdrop.ObserveInput(func(ui.InputEvent) { f.refresh = 2 })
		capture := f.moving() || f.refresh > 0 || f.lastQuery != w.cmdPaletteQuery || f.lastIndex != w.cmdPaletteIndex || f.capturedScroll != f.scroll.Y || f.panel.bounds != panel.LayoutBounds()
		if capture {
			f.refresh = max(0, f.refresh-1)
			f.lastQuery, f.lastIndex, f.capturedScroll = w.cmdPaletteQuery, w.cmdPaletteIndex, f.scroll.Y
			panel.NoShadow().Background(ui.Transparent).Effect(&f.panel).Draw(func(_ *ui.Painter, r ui.Rect) { f.panelLocal = r })
			backdrop.DrawOver(func(p *ui.Painter, _ ui.Rect) { f.paint(p, tk) })
			c.AnimationFrame()
		}
		panel.Children(func() {
			submit := false
			uiRow(c, 12, func() {
				search := uiIconBox(c, iconSearch(), tk.TextSecondary)
				if capture {
					search.Effect(&f.icon)
				}
				onChange(&w.cmdPaletteQuery, func() {
					inp := ui.TextInputBase(c.Key("cmd-palette-input"), &w.cmdPaletteQuery).FocusRing(false).Placeholder("搜索项目、任务、投递或命令").Label("全局命令面板搜索").Grow(1).MinWidth(0).FontSize(16).TextColor(tk.Text)
					if w.cmdPaletteNeedFocus {
						inp.Focus()
						w.cmdPaletteNeedFocus = false
					}
					inp.OnTextKey(func(k ui.TextKey) bool {
						if k.Mods != 0 || k.Key != ui.KeyDown && k.Key != ui.KeyUp {
							return false
						}
						query := k.Text()
						if query != f.stepQuery {
							f.steps = 0
						}
						f.stepQuery = query
						f.steps += pick(k.Key == ui.KeyDown, 1, -1)
						return true
					})
					submit = inp.Submitted()
				}, func() { w.cmdPaletteIndex = 0 })
				uiTag(c, "Esc", tagProps{Size: sizeSmall, Color: tagGray})
			}).Padding(16, 20).AlignSelf(ui.Stretch)

			// Read the text input before resolving Enter. A text edit and Return
			// delivered together must execute the newly filtered result.
			items := w.buildCommandPaletteItems(w.cmdPaletteQuery)
			w.cmdPaletteIndex = max(0, min(w.cmdPaletteIndex, len(items)-1))
			down, up := panel.OverlayShortcut(0, ui.KeyDown), panel.OverlayShortcut(0, ui.KeyUp)
			steps := pick(f.stepQuery == w.cmdPaletteQuery, f.steps, 0)
			f.steps = 0
			if down {
				steps++
			}
			if up {
				steps--
			}
			if n := len(items); n > 0 {
				w.cmdPaletteIndex = (w.cmdPaletteIndex + steps%n + n) % n
				if (submit || panel.OverlayShortcut(0, ui.KeyEnter)) && w.cmdPaletteOpen {
					f.executed = true
					w.executePaletteItem(items[w.cmdPaletteIndex])
				}
			}
			x, y, _ := panel.PointerPosition()
			x, y = panel.LocalToWindow(x, y)
			point := ui.Point{X: x, Y: y}
			moved := f.havePointer && point != f.pointer && steps == 0
			f.pointer, f.havePointer = point, true
			w.renderPaletteResults(c, tk, f, items, moved, steps != 0)

			uiRowBetween(c, 16, func() {
				ui.Text(c, "↑↓ 选择  ·  ↵ 执行  ·  Esc 关闭").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
				ui.Text(c, strconv.Itoa(len(items))+" 项").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
			}).Padding(12, 20).Background(tk.FillQuaternary)
		})
	})
	if wasOpen && !w.cmdPaletteOpen {
		if !f.executed && !f.fromKeyboard {
			w.cmdPaletteRestoreFocus = true
		}
		w.cmdPaletteFromKeyboard = false
		c.Invalidate()
	}
}

func (w *Workbench) renderPaletteResults(c *ui.Context, tk *uiTokens, f *paletteFlight, items []paletteItem, moved, reveal bool) {
	ui.Scroll(c.Key("cmd-palette-scroll")).TrackScroll(&f.scroll).Shrink(1).MaxHeight(400).AlignSelf(ui.Stretch).Children(func() {
		grid := ui.Grid(c.Key("cmd-palette-list")).Columns(1).Gap(4).AlignSelf(ui.Stretch)
		rows := ui.Local(grid, "results", func() paletteRows { return paletteRows{} })
		changed := rows.visible == nil || rows.query != w.cmdPaletteQuery
		if rows.next == nil {
			rows.next = make(map[string]int, len(items))
		} else {
			clear(rows.next)
		}
		grid.Children(func() {
			if len(items) == 0 {
				ui.Column(c.Key("palette-empty")).Padding(40, 16).AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
					ui.Text(c, "无匹配结果").FontSize(14).FontWeight(500).TextColor(tk.TextSecondary)
				})
				return
			}
			lastGroup := ""
			gridRow := 0
			activeRow := 0
			for i, item := range items {
				if item.Group != lastGroup {
					lastGroup = item.Group
					gridRow++
					tr := ui.ElementTransition{Position: true, Duration: 200 * time.Millisecond, Ease: ui.EaseInOut, Exit: &ui.Motion{}, ExitDuration: 60 * time.Millisecond}
					if c.Preferences().ReduceMotion {
						tr = fadeTransition()
					}
					ui.Row(c.Key("grp-"+item.Group)).ColumnStart(1).RowStart(gridRow).Transition(tr).Padding(pick(i == 0, float32(4), 12), 12, 4, 12).AlignSelf(ui.Stretch).Children(func() {
						ui.Text(c, item.Group).FontSize(12).FontWeight(600).TextColor(tk.TextSecondary).SingleLine()
					})
				}
				gridRow++
				btn := ui.ButtonBase(c.Key(item.Key)).RowStart(gridRow).ColumnStart(1).Padding(12, 12).Gap(12).Radius(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Cursor(ui.CursorPointer).Label("命令面板项 " + item.Title)
				if moved && btn.Hovered() && w.cmdPaletteIndex != i {
					w.cmdPaletteIndex = i
					c.Invalidate()
				}
				selected := w.cmdPaletteIndex == i
				if selected {
					activeRow = gridRow
					if reveal {
						btn.ScrollIntoView()
					}
				}
				btn.Children(func() {
					uiRow(c, 12, func() {
						uiIconBox(c, item.Icon, pick(selected, tk.Primary, tk.TextSecondary))
						uiGrowCol(c, func() {
							ui.Text(c, item.Title).FontSize(14).FontWeight(500).TextColor(tk.Text).SingleLine()
							if item.Subtitle != "" {
								ui.Text(c, item.Subtitle).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
							}
						}).Gap(4)
					}).Grow(1).MinWidth(0)
					uiRow(c, 8, func() {
						if item.Badge != "" {
							uiTag(c, item.Badge, tagProps{Size: sizeSmall, Color: item.BadgeCol})
						}
						if item.Shortcut != "" {
							uiTag(c, item.Shortcut, tagProps{Size: sizeSmall, Color: tagGray})
						}
					}).Shrink(0)
				})
				rows.next[item.Key] = gridRow
				rows.present(c, btn, item.Key, gridRow, changed, selected)
				onClick(btn, func() {
					f.executed = true
					w.executePaletteItem(item)
				})
			}
			if activeRow > 0 {
				motionDecoration(c.Key("palette-selection")).ColumnStart(1).RowStart(activeRow).AlignSelf(ui.Stretch).ZIndex(-1).Radius(12).Background(tk.FillQuaternary).
					Transition(ui.ElementTransition{Position: true, Size: true, ScaleContent: true, Duration: 160 * time.Millisecond, Ease: ui.EaseInOut})
			}
		}).Padding(4, 12, 12, 12)
		rows.visible, rows.next = rows.next, rows.visible
		rows.query = w.cmdPaletteQuery
	})
}
