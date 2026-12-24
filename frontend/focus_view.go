package frontend

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

func (w *Workbench) ReloadFocusTasks() {
	if tasks, err := w.app.Projects.SearchTasks(context.Background(), projects.SearchTasksFilter{}); err == nil {
		w.focusTasks = tasks
	}
}

type focusTaskSummary struct {
	Items                                     []model.Task
	OverdueCount, DueSoonCount, InProgressCnt int
}

type focusDerivedCache struct {
	todayStr, soonCutoff                       string
	summary                                    focusTaskSummary
	unfinishedTasks, doneList, inProgressTasks []model.Task
	activeJobs                                 []model.JobApplication
}

func (w *Workbench) ensureFocusDerived() *focusDerivedCache {
	nowLocal := w.now().Local()
	today, soonCutoff := nowLocal.Format("2006-01-02"), nowLocal.AddDate(0, 0, 7).Format("2006-01-02")
	var out focusTaskSummary
	var unfinished, done, inProgList []model.Task
	for _, t := range w.focusTasks {
		if t.Status == model.Done {
			done = append(done, t)
			continue
		}
		unfinished = append(unfinished, t)
		overdue, soon, inProg := t.DueDate != "" && t.DueDate < today, t.DueDate != "" && t.DueDate >= today && t.DueDate <= soonCutoff, t.Status == model.InProgress
		if overdue {
			out.OverdueCount++
		} else if soon {
			out.DueSoonCount++
		}
		if inProg {
			out.InProgressCnt++
		}
		if overdue || soon || inProg || t.Priority == model.Urgent || t.Priority == model.High {
			out.Items = append(out.Items, t)
		}
	}
	taskRank := func(t model.Task) int {
		return pick(t.DueDate != "" && t.DueDate < today, 0, pick(t.DueDate != "" && t.DueDate <= soonCutoff, 1, pick(t.Status == model.InProgress, 2, pick(t.Priority == model.Urgent, 3, 4))))
	}
	prioRank := map[model.Priority]int{model.Urgent: 0, model.High: 1, model.Medium: 2, model.Low: 3, model.NoPriority: 4}
	slices.SortFunc(out.Items, func(a, b model.Task) int {
		if r := cmp.Compare(taskRank(a), taskRank(b)); r != 0 {
			return r
		}
		if a.DueDate != b.DueDate {
			return pick(a.DueDate == "", 1, pick(b.DueDate == "", -1, cmp.Compare(a.DueDate, b.DueDate)))
		}
		return cmp.Or(cmp.Compare(prioRank[a.Priority], prioRank[b.Priority]), b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(a.ID, b.ID))
	})
	for _, t := range out.Items {
		if t.Status == model.InProgress {
			inProgList = append(inProgList, t)
		}
	}
	activeJobs := jobapplications.FilterApplications(w.jobApps, jobapplications.Filter{View: jobapplications.ViewActive}, jobapplications.SortUpdatedDesc)
	activeJobs = activeJobs[:min(len(activeJobs), 10)]
	return &focusDerivedCache{
		todayStr: today, soonCutoff: soonCutoff, summary: out,
		unfinishedTasks: unfinished, doneList: done, inProgressTasks: inProgList, activeJobs: activeJobs,
	}
}

func (w *Workbench) computeFocusTasks() focusTaskSummary { return w.ensureFocusDerived().summary }
func (w *Workbench) focusActiveJobs() []model.JobApplication {
	return w.ensureFocusDerived().activeJobs
}

func (w *Workbench) focusBadgeCount() int {
	if !w.IsModuleVisible("projects") {
		return 0
	}
	return len(w.ensureFocusDerived().summary.Items)
}

func (w *Workbench) OpenFocusTask(task model.Task) {
	if !w.IsRestoring() && task.ID != "" && task.ProjectID != "" && w.IsModuleVisible("projects") {
		w.SelectProject(task.ProjectID)
		w.SelectTask(task.ID)
	}
}

func (w *Workbench) OpenFocusJob(appID string) {
	if w.IsRestoring() || appID == "" || !w.IsModuleVisible("job_applications") {
		return
	}
	target := NavJobActive
	if i := slices.IndexFunc(w.jobApps, func(a model.JobApplication) bool { return a.ID == appID }); i >= 0 && w.jobApps[i].Lifecycle == model.JobLifecycleClosed {
		target = NavJobClosed
	}
	w.NavigateTo(target)
	w.SelectJobApplication(appID)
}

func (w *Workbench) QuickSetFocusTaskStatus(task model.Task, targetStatus model.Status) {
	if w.IsRestoring() || task.ID == "" || !targetStatus.Valid() || task.Status == targetStatus {
		return
	}
	if moved, err := w.app.Projects.MoveTask(context.Background(), task.ID, targetStatus, 0); err == nil {
		w.ReloadFocusTasks()
		w.ReloadProjects()
		if w.activeProjectID == moved.ProjectID {
			w.ReloadBoardTasks()
		}
	}
}

func nextJobStage(cur model.JobStage) (model.JobStage, bool) {
	stages := model.AllJobStages()
	if i := slices.Index(stages, cur); i >= 0 && i+1 < len(stages) {
		return stages[i+1], true
	}
	return "", false
}

func (w *Workbench) renderFocusView(c *ui.Context, tk *uiTokens) {
	showProjects, showJobs, fc := w.IsModuleVisible("projects"), w.IsModuleVisible("job_applications"), w.ensureFocusDerived()
	total, done, pct := len(w.focusTasks), len(fc.doneList), 0
	if total > 0 {
		pct = done * 100 / total
	}
	display := fc.summary.Items
	switch w.focusFilter {
	case "in_progress":
		display = fc.inProgressTasks
	case "all":
		display = fc.unfinishedTasks
	case "done":
		display = fc.doneList
	}
	ui.Scroll(c.Key("focus-scroll")).Fill().Background(tk.BgLayout).PaddingTop(w.contentTopInset).ScrollbarInsets(w.contentTopInset, 0, 0, 0).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			if w.onboardingVisible {
				ui.Column(c.Key("focus-onboarding-wrap")).Padding(40, 48, 0, 48).WidthPercent(100).MaxWidth(1200).Children(func() {
					w.renderOnboardingCard(c, tk)
				})
			}
			rowTopPad := pick(w.onboardingVisible, float32(28), 40)
			ui.Row(c).Padding(rowTopPad, 48, 56, 48).Gap(64).WidthPercent(100).MaxWidth(1200).AlignItems(ui.Start).Children(func() {
				if showProjects {
					taskCol := ui.Column(c.Key("focus-tasks-card")).Grow(1).Basis(0).MinWidth(0).Gap(20)
					taskCol.Children(func() {
						uiRowBetween(c, 12, func() {
							uiH2(c, tk, "今天")
							uiRow(c.Key("focus-today-metrics"), 16, func() {
								ui.Text(c, fmt.Sprintf("%d / %d", done, total)).Font("monospace").FontFeatures("tnum").FontSize(14).TextColor(tk.TextSecondary).SingleLine()
								ui.Text(c, fmt.Sprintf("%d%%", pct)).Font("monospace").FontFeatures("tnum").FontSize(16).FontWeight(600).TextColor(tk.Primary).SingleLine()
							})
						}).PaddingX(16)
						if len(w.focusTasks) == 0 {
							ui.Column(c.Key("focus-tasks-empty-zero")).Padding(28, 16).Gap(12).AlignItems(ui.Start).Children(func() {
								ui.Text(c, "还没有任务").FontSize(16).TextColor(tk.TextSecondary)
								uiClickBtn(c.Key("focus-empty-new-task"), "新建第一条任务", buttonProps{Variant: pick(w.onboardingVisible, buttonDefault, buttonPrimary), Size: sizeSmall}, func() {
									w.OpenCreateTaskModal(model.Planned)
								})
							})
							return
						}
						filter := w.focusFilter
						index := uiCountTabs(c, tk, ui.Row(c.Key("focus-filters")).PaddingX(6), []countTab{
							{"", "待推进", "聚焦筛选 待推进", len(fc.summary.Items)},
							{"in_progress", "进行中", "聚焦筛选 进行中", fc.summary.InProgressCnt},
							{"all", "全部未完成", "聚焦筛选 全部未完成", len(fc.unfinishedTasks)},
							{"done", "已完成", "聚焦筛选 已完成", done},
						}, filter, 30, 10, 600, w.navigationKeyboard, func(key string) { w.focusFilter = key })
						pane := ui.Column(c.Key("focus-stream-" + filter)).AlignSelf(ui.Stretch)
						tabPane(c, taskCol, pane, index, w.navigationKeyboard).Children(func() {
							if len(display) == 0 {
								ui.Column(c.Key("focus-tasks-empty-"+filter)).Padding(36, 16).Gap(12).AlignItems(ui.Start).Children(func() {
									switch filter {
									case "":
										ui.Text(c, "今天暂无待推进任务").FontSize(16).TextColor(tk.TextSecondary)
										uiRow(c, 8, func() {
											uiClickBtn(c.Key("focus-empty-add-task"), "添加任务", buttonProps{Variant: buttonPrimary, Size: sizeSmall}, func() {
												w.OpenCreateTaskModal(model.Planned)
											})
											uiClickBtn(c.Key("focus-empty-view-all"), "查看全部未完成", buttonProps{Size: sizeSmall}, func() {
												w.focusFilter = "all"
											})
										})
									case "in_progress":
										ui.Text(c, "暂无进行中的任务").FontSize(16).TextColor(tk.TextSecondary)
										uiClickBtn(c.Key("focus-empty-add-task"), "添加任务", buttonProps{Size: sizeSmall}, func() {
											w.OpenCreateTaskModal(model.InProgress)
										})
									case "all":
										ui.Text(c, "全部任务均已完成").FontSize(16).TextColor(tk.TextSecondary)
										uiClickBtn(c.Key("focus-empty-add-task"), "添加任务", buttonProps{Size: sizeSmall}, func() {
											w.OpenCreateTaskModal(model.Planned)
										})
									default:
										ui.Text(c, "暂无已完成任务").FontSize(16).TextColor(tk.TextSecondary)
									}
								})
								return
							}
							uiCol(c, 8, func() {
								for i := range min(len(display), 16) {
									w.renderFocusTaskRow(c, tk, display[i], fc.todayStr, fc.soonCutoff)
								}
							})
						})
					})
				}
				if showJobs || !showProjects {
					rightCol := ui.Column(c).Gap(48)
					if showProjects {
						rightCol.Width(320).Shrink(0)
					} else {
						rightCol.Grow(1).Basis(0).MinWidth(0)
					}
					navLink := func(key, text, a11y string, page NavPage) {
						btn := ui.ButtonBase(c.Key(key)).Gap(4).AlignItems(ui.Center).Cursor(ui.CursorPointer).TextColor(tk.Primary)
						if a11y != "" {
							btn.Label(a11y)
						}
						btn.Children(func() {
							ui.Text(c, text).FontSize(14).FontWeight(500).SingleLine()
							uiIconBox(c, iconChevronRight(), tk.Primary)
						})
						onClick(btn, func() { w.NavigateTo(page) })
					}
					rightCol.Children(func() {
						if showJobs {
							uiCol(c.Key("focus-jobs-card"), 20, func() {
								uiRowBetween(c, 8, func() {
									uiH2(c, tk, "求职")
									navLink("focus-jobs-all", "全部", "查看全部投递", NavJobActive)
								}).PaddingX(16)
								if len(fc.activeJobs) == 0 {
									uiCol(c.Key("focus-jobs-empty"), 10, func() {
										ui.Text(c, "暂无进行中的投递").FontSize(14).TextColor(tk.TextSecondary)
										uiRow(c, 8, func() {
											uiClickBtn(c.Key("focus-jobs-add"), "新增投递", buttonProps{Size: sizeSmall}, w.OpenJobCreateModal)
										})
									}).PaddingX(16)
								} else {
									uiCol(c, 8, func() {
										for i := range min(len(fc.activeJobs), 6) {
											w.renderFocusJobRow(c, tk, fc.activeJobs[i])
										}
									})
								}
							})
						}
						uiCol(c.Key("focus-sync-sec"), 16, func() {
							uiRowBetween(c, 8, func() {
								uiH2(c, tk, "同步")
								navLink("focus-sync-settings", "前往设置", "同步设置", NavSettings)
							})
							ui.Text(c, pick(w.MCPCapability().Ready, "本地 MCP 已就绪 · aion.sock", "离线工作模式")).FontSize(14).TextColor(tk.TextSecondary)
						}).PaddingX(16)
					})
				}
			})
		})
	})
}

func (w *Workbench) renderFocusTaskRow(c *ui.Context, tk *uiTokens, task model.Task, todayStr, soonCutoff string) {
	projName, isDone := textOr(w.projectNames[task.ProjectID], "未命名项目"), task.Status == model.Done
	wrap := hoverBg(ui.Row(c.Key("focus-task-wrap-"+task.ID)).Padding(12, 16).Gap(16).Radius(16).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch), tk.FillTertiary)
	if isDone {
		wrap.Opacity(0.5)
	}
	wrap.Children(func() {
		chk := ui.ButtonBase(c.Key("focus-done-"+task.ID)).Size(24, 24).Radius(40).Center().Shrink(0).Label("完成任务 " + task.Title)
		chk.Cursor(interactiveCursor(chk.IsDisabled()))
		if isDone {
			chk.Background(tk.Primary)
		}
		chk.Border(1.5, pick(isDone || chk.Hovered(), tk.Primary, tk.Border)).Children(func() {
			if isDone {
				ui.Icon(c, iconCheck()).FontSize(12).TextColor(ui.RGB(255, 255, 255))
			}
		})
		onClick(chk, func() { w.QuickSetFocusTaskStatus(task, pick(isDone, model.InProgress, model.Done)) })
		row := ui.ButtonBase(c.Key("focus-task-" + task.ID)).Grow(1).MinWidth(0).AlignItems(ui.Start).Justify(ui.Start).Cursor(ui.CursorPointer).Label("打开聚焦任务 " + task.Title)
		row.Children(func() {
			uiCol(c, 4, func() {
				ui.Text(c, task.Title).FontSize(16).FontWeight(500).TextColor(pick(isDone, tk.TextSecondary, tk.Text)).SingleLine()
				ui.Text(c, projName).FontSize(14).TextColor(tk.TextSecondary).SingleLine()
			}).Grow(1).MinWidth(0)
		})
		onClick(row, func() { w.OpenFocusTask(task) })
		uiRow(c, 12, func() {
			if task.DueDate != "" {
				ui.Text(c, task.DueDate).Font("monospace").FontSize(14).TextColor(pick(!isDone && (task.DueDate <= todayStr || task.DueDate <= soonCutoff), tk.Primary, tk.TextSecondary)).SingleLine()
			}
			if task.Status == model.Planned {
				btn := uiActionIcon(c.Key("focus-start-"+task.ID), iconArrowRight(), actionIconProps{Title: "开始任务 " + task.Title})
				if !wrap.Hovered() {
					btn.Opacity(0)
				}
				onClick(btn, func() { w.QuickSetFocusTaskStatus(task, model.InProgress) })
			}
		}).Shrink(0)
	})
}

func (w *Workbench) renderFocusJobRow(c *ui.Context, tk *uiTokens, app model.JobApplication) {
	title := strings.TrimSpace(app.CompanyName + " · " + app.PositionName)
	wrap := hoverBg(ui.Row(c.Key("focus-job-wrap-"+app.ID)).Padding(12, 16).Gap(12).Radius(16).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch), tk.FillTertiary)
	wrap.Children(func() {
		row := ui.ButtonBase(c.Key("focus-job-" + app.ID)).Grow(1).MinWidth(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).Cursor(ui.CursorPointer).Label("打开聚焦投递 " + title)
		row.Children(func() {
			uiRowBetween(c, 12, func() {
				uiRow(c, 12, func() {
					w.renderJobAvatar(c, tk, app, 28)
					ui.Text(c, app.CompanyName).FontSize(16).FontWeight(500).TextColor(tk.Text).SingleLine()
				}).Grow(1).MinWidth(0)
				ui.Text(c, app.Stage.Label()).FontSize(14).FontWeight(500).TextColor(pick(app.Stage == model.JobStageOffer, tk.Primary, tk.TextSecondary)).SingleLine().Shrink(0)
			}).Grow(1).MinWidth(0)
		})
		onClick(row, func() { w.OpenFocusJob(app.ID) })
		if nextStage, ok := nextJobStage(app.Stage); ok {
			btn := uiActionIcon(c.Key("focus-job-next-"+app.ID), iconArrowRight(), actionIconProps{Title: "推进阶段至 " + nextStage.Label() + " " + app.CompanyName})
			if !wrap.Hovered() {
				btn.Opacity(0)
			}
			onClick(btn, func() { w.ChangeJobStage(app.ID, nextStage) })
		} else {
			ui.Box(c).Size(28, 28).Shrink(0)
		}
	})
}
