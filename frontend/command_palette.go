package frontend

import (
	"context"
	"slices"
	"strconv"
	"strings"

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

	addCmd("focus", "打开聚焦总览", "focus today home 聚焦 总览 今日", "⌘1", iconTarget(), func() { w.NavigateTo(NavFocus) })
	if showProjects {
		addCmd("projects", "切换到项目工作区", "projects board kanban 项目 看板", "⌘2", iconFolderKanban(), func() { w.SwitchModule("projects") })
		addCmd("new-project", "新建项目", "create new project 新建 创建 项目", "", iconFolderPlus(), func() { w.SwitchModule("projects"); w.OpenCreateProjectModal() })
		if len(w.activeProjects) > 0 {
			addCmd("new-task", "新建任务", "create new task 新建 创建 任务", "", iconPlus(), func() {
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
		addCmd("jobs", "切换到求职工作区", "jobs career applications 求职 投递 面试", "⌘3", iconBriefcase(), func() { w.SwitchModule("job_applications") })
		addCmd("new-job", "新增求职投递", "create new job application 新增 投递 求职", "", iconPlus(), func() { w.SwitchModule("job_applications"); w.OpenJobCreateModal() })
	}
	addCmd("trash", "打开回收站", "trash recycle restore 回收站 恢复", "", iconTrash2(), func() { w.NavigateTo(NavTrash) })
	addCmd("settings", "打开全局设置", "settings preferences backup mcp 设置 备份", "⌘,", iconSettings(), func() { w.NavigateTo(NavSettings) })
	addCmd("feedback", "反馈与建议 (GitHub Issues)", "feedback issue bug github 反馈 建议 报错", "", iconMessageSquare(), w.OpenFeedbackPage)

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
	w.cmdPaletteOpen, w.cmdPaletteNeedFocus, w.cmdPaletteRestoreFocus = false, false, false
	if it.Run != nil {
		it.Run()
	}
}

func (w *Workbench) renderCommandPaletteModal(c *ui.Context, tk *uiTokens) {
	wasOpen := w.cmdPaletteOpen
	ui.DialogBase(c.Key("command-palette"), &w.cmdPaletteOpen, func(backdrop, panel ui.Element) {
		items := w.buildCommandPaletteItems(w.cmdPaletteQuery)
		if len(items) == 0 {
			w.cmdPaletteIndex = 0
		} else {
			w.cmdPaletteIndex = min(max(w.cmdPaletteIndex, 0), len(items)-1)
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

		backdrop.Padding(72, 16, 32, 16).AlignItems(ui.Center).Justify(ui.Start).Background(tk.BgContainer.Alpha(0.45))
		tk.Elevate(panel.Width(640).MaxWidthPercent(100).MaxHeight(540).Radius(24).Clip().Background(tk.BgElevated).TextColor(tk.Text).FontSize(tk.FontSize), boxShadow)
		panel.Children(func() {
			uiRow(c, 12, func() {
				uiIconBox(c, iconSearch(), tk.TextSecondary)
				onChange(&w.cmdPaletteQuery, func() {
					inp := ui.TextInputBase(c.Key("cmd-palette-input"), &w.cmdPaletteQuery).FocusRing(false).Placeholder("搜索项目、任务、投递或命令").Label("全局命令面板搜索").Grow(1).MinWidth(0).FontSize(16).TextColor(tk.Text)
					if w.cmdPaletteNeedFocus {
						inp.Focus()
						w.cmdPaletteNeedFocus = false
					}
					if inp.Submitted() && len(items) > 0 {
						w.executePaletteItem(items[w.cmdPaletteIndex])
					}
				}, func() { w.cmdPaletteIndex = 0 })
				uiTag(c, "Esc", tagProps{Size: sizeSmall, Color: tagGray})
			}).Padding(16, 20).AlignSelf(ui.Stretch)

			ui.Scroll(c.Key("cmd-palette-scroll")).Shrink(1).MaxHeight(400).AlignSelf(ui.Stretch).Children(func() {
				uiCol(c.Key("cmd-palette-list"), 4, func() {
					if len(items) == 0 {
						ui.Column(c.Key("palette-empty")).Padding(40, 16).AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
							ui.Text(c, "无匹配结果").FontSize(14).FontWeight(500).TextColor(tk.TextSecondary)
						})
						return
					}
					lastGroup := ""
					for i, item := range items {
						if item.Group != lastGroup {
							lastGroup = item.Group
							ui.Row(c.Key("grp-"+item.Group)).Padding(pick(i == 0, float32(4), 12), 12, 4, 12).AlignSelf(ui.Stretch).Children(func() {
								ui.Text(c, item.Group).FontSize(12).FontWeight(600).TextColor(tk.TextSecondary).SingleLine()
							})
						}
						selected := i == w.cmdPaletteIndex
						btn := ui.ButtonBase(c.Key(item.Key)).Padding(12, 12).Gap(12).Radius(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Cursor(ui.CursorPointer).Label("命令面板项 " + item.Title)
						if selected {
							btn.Background(tk.FillQuaternary)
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
						if btn.Hovered() && w.cmdPaletteIndex != i {
							w.cmdPaletteIndex = i
						}
						onClick(btn, func() { w.executePaletteItem(item) })
					}
				}).Padding(4, 12, 12, 12)
			})

			uiRowBetween(c, 16, func() {
				ui.Text(c, "↑↓ 选择  ·  ↵ 执行  ·  Esc 关闭").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
				ui.Text(c, strconv.Itoa(len(items))+" 项").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
			}).Padding(12, 20).Background(tk.FillQuaternary)
		})
	})
	if wasOpen && !w.cmdPaletteOpen && !w.cmdPaletteFromKeyboard {
		w.cmdPaletteRestoreFocus = true
	}
}
