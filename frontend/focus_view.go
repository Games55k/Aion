package frontend

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

// ReloadFocusTasks reloads active cross-project tasks used by the Focus overview.
func (w *Workbench) ReloadFocusTasks() { w.reloadFocusTasks(false) }

func (w *Workbench) reloadFocusTasks(async bool) {
	service := w.app.Projects
	w.loadUI("focus", async, func() func() {
		tasks, err := service.SearchTasks(context.Background(), projects.SearchTasksFilter{
			IncludeArchived: false,
		})
		return func() {
			if err != nil {
				return
			}
			w.focusTasks = tasks
			w.focusTasksVer++
		}
	})
}

type focusTaskSummary struct {
	Items         []model.Task
	OverdueCount  int
	DueSoonCount  int
	InProgressCnt int
}

type focusDerivedCache struct {
	valid           bool
	focusTasksVer   uint64
	focusTasksLen   int
	jobAppsVer      uint64
	jobAppsLen      int
	todayYear       int
	todayMonth      time.Month
	todayDay        int
	todayStr        string
	soonCutoff      string
	summary         focusTaskSummary
	unfinishedTasks []model.Task
	doneList        []model.Task
	inProgressTasks []model.Task
	activeJobs      []model.JobApplication
	projectBadge    int
}

func (w *Workbench) ensureFocusDerived() *focusDerivedCache {
	nowLocal := w.now().Local()
	y, m, d := nowLocal.Date()
	c := &w.focusCache
	if c.valid &&
		c.focusTasksVer == w.focusTasksVer &&
		c.focusTasksLen == len(w.focusTasks) &&
		c.jobAppsVer == w.jobAppsVer &&
		c.jobAppsLen == len(w.jobApps) &&
		c.todayYear == y && c.todayMonth == m && c.todayDay == d {
		return c
	}

	today := nowLocal.Format("2006-01-02")
	soonCutoff := nowLocal.AddDate(0, 0, 7).Format("2006-01-02")

	var out focusTaskSummary
	var unfinishedTasks, doneList []model.Task
	projectBadge := 0

	for _, t := range w.focusTasks {
		if t.Status == model.Done {
			doneList = append(doneList, t)
			continue
		}
		unfinishedTasks = append(unfinishedTasks, t)
		isOverdue := t.DueDate != "" && t.DueDate < today
		isDueSoon := t.DueDate != "" && t.DueDate >= today && t.DueDate <= soonCutoff
		isInProgress := t.Status == model.InProgress
		isHighPriority := t.Priority == model.Urgent || t.Priority == model.High

		if isOverdue {
			out.OverdueCount++
			projectBadge++
		} else if isDueSoon {
			out.DueSoonCount++
		}
		if isInProgress {
			out.InProgressCnt++
			projectBadge++
		}
		if isOverdue || isDueSoon || isInProgress || isHighPriority {
			out.Items = append(out.Items, t)
		}
	}

	taskRank := func(t model.Task) int {
		if t.DueDate != "" && t.DueDate < today {
			return 0
		}
		if t.DueDate != "" && t.DueDate <= soonCutoff {
			return 1
		}
		if t.Status == model.InProgress {
			return 2
		}
		if t.Priority == model.Urgent {
			return 3
		}
		return 4
	}
	priorityRank := func(p model.Priority) int {
		switch p {
		case model.Urgent:
			return 0
		case model.High:
			return 1
		case model.Medium:
			return 2
		case model.Low:
			return 3
		default:
			return 4
		}
	}
	slices.SortFunc(out.Items, func(a, b model.Task) int {
		if cmpVal := cmp.Compare(taskRank(a), taskRank(b)); cmpVal != 0 {
			return cmpVal
		}
		if a.DueDate != "" && b.DueDate != "" {
			if cmpVal := cmp.Compare(a.DueDate, b.DueDate); cmpVal != 0 {
				return cmpVal
			}
		} else if a.DueDate != "" {
			return -1
		} else if b.DueDate != "" {
			return 1
		}
		if cmpVal := cmp.Compare(priorityRank(a.Priority), priorityRank(b.Priority)); cmpVal != 0 {
			return cmpVal
		}
		if cmpVal := b.UpdatedAt.Compare(a.UpdatedAt); cmpVal != 0 {
			return cmpVal
		}
		return cmp.Compare(a.ID, b.ID)
	})

	inProgressTasks := make([]model.Task, 0, out.InProgressCnt)
	for _, t := range out.Items {
		if t.Status == model.InProgress {
			inProgressTasks = append(inProgressTasks, t)
		}
	}

	activeJobs := jobapplications.FilterApplications(w.jobApps, jobapplications.Filter{
		View: jobapplications.ViewActive,
	}, jobapplications.SortUpdatedDesc)
	if len(activeJobs) > 10 {
		activeJobs = activeJobs[:10]
	}

	*c = focusDerivedCache{
		valid:           true,
		focusTasksVer:   w.focusTasksVer,
		focusTasksLen:   len(w.focusTasks),
		jobAppsVer:      w.jobAppsVer,
		jobAppsLen:      len(w.jobApps),
		todayYear:       y,
		todayMonth:      m,
		todayDay:        d,
		todayStr:        today,
		soonCutoff:      soonCutoff,
		summary:         out,
		unfinishedTasks: unfinishedTasks,
		doneList:        doneList,
		inProgressTasks: inProgressTasks,
		activeJobs:      activeJobs,
		projectBadge:    projectBadge,
	}
	return c
}

func (w *Workbench) computeFocusTasks() focusTaskSummary {
	return w.ensureFocusDerived().summary
}

func (w *Workbench) focusActiveJobs() []model.JobApplication {
	return w.ensureFocusDerived().activeJobs
}

func (w *Workbench) focusBadgeCount() int {
	total := 0
	if w.IsModuleVisible("projects") {
		total += w.ensureFocusDerived().projectBadge
	}
	if w.IsModuleVisible("job_applications") {
		total += w.jobStats.Active
	}
	return total
}

// OpenFocusTask jumps from the Focus overview directly into the task's project board and detail modal.
func (w *Workbench) OpenFocusTask(task model.Task) {
	if w.IsRestoring() || task.ID == "" || task.ProjectID == "" {
		return
	}
	if !w.IsModuleVisible("projects") {
		return
	}
	if w.navPage == NavFocus {
		if anchor, ok := w.taskCardAnchorFor(task.ID, NavFocus); ok {
			copyAnchor := anchor
			w.pendingTaskOrigin = &copyAnchor
			w.pendingTaskOriginID = task.ID
			w.taskDetailOpenByKeyboard = false
		}
	} else {
		w.pendingTaskOrigin = nil
		w.pendingTaskOriginID = ""
		w.taskDetailOpenByKeyboard = true
	}
	w.SelectProject(task.ProjectID)
	w.SelectTask(task.ID)
}

// OpenFocusJob jumps from the Focus overview or command palette into the job application's matching list view and detail modal.
func (w *Workbench) OpenFocusJob(appID string) {
	if w.IsRestoring() || appID == "" {
		return
	}
	if !w.IsModuleVisible("job_applications") {
		return
	}
	if w.navPage == NavFocus {
		if anchor, ok := w.jobRowAnchorFor(appID, NavFocus); ok {
			copyAnchor := anchor
			w.pendingJobOrigin = &copyAnchor
			w.pendingJobOriginID = appID
			w.jobDetailOpenByKeyboard = false
		}
	} else {
		w.pendingJobOrigin = nil
		w.pendingJobOriginID = ""
		w.jobDetailOpenByKeyboard = true
	}
	targetPage := NavJobActive
	if idx := slices.IndexFunc(w.jobApps, func(a model.JobApplication) bool { return a.ID == appID }); idx >= 0 {
		if w.jobApps[idx].Lifecycle == model.JobLifecycleClosed {
			targetPage = NavJobClosed
		}
	}
	w.NavigateTo(targetPage)
	w.SelectJobApplication(appID)
}

// QuickSetFocusTaskStatus moves a task directly from the Focus overview without blocking on Store locks.
func (w *Workbench) QuickSetFocusTaskStatus(task model.Task, targetStatus model.Status) {
	if w.IsRestoring() || task.ID == "" || !targetStatus.Valid() || task.Status == targetStatus {
		return
	}
	service := w.app.Projects
	_, _ = runRecordWrite(w, func() (model.Task, error) {
		return service.MoveTask(context.Background(), task.ID, targetStatus, 0)
	}, func(moved model.Task, err error) {
		if err != nil {
			return
		}
		w.reloadFocusTasks(true)
		w.reloadProjects(true)
		if w.activeProjectID == moved.ProjectID {
			w.reloadBoardTasks(true)
		}
	})
}

func nextJobStage(cur model.JobStage) (model.JobStage, bool) {
	stages := model.AllJobStages()
	for i, st := range stages {
		if st == cur && i+1 < len(stages) {
			return stages[i+1], true
		}
	}
	return "", false
}

func (w *Workbench) renderFocusView(c *ui.Context, tk *uiTokens) {
	showProjects := w.IsModuleVisible("projects")
	showJobs := w.IsModuleVisible("job_applications")
	fc := w.ensureFocusDerived()
	todayStr := fc.todayStr
	soonCutoff := fc.soonCutoff

	focusTasks := fc.summary
	activeJobs := fc.activeJobs

	totalTasks := len(w.focusTasks)
	doneTasks := len(fc.doneList)
	unfinishedTasks := fc.unfinishedTasks
	pct := 0
	if totalTasks > 0 {
		pct = doneTasks * 100 / totalTasks
	}

	// Build filtered task list from cached slices
	var displayTasks []model.Task
	switch w.focusFilter {
	case "in_progress":
		displayTasks = fc.inProgressTasks
	case "all":
		displayTasks = unfinishedTasks
	case "done":
		displayTasks = fc.doneList
	default:
		displayTasks = focusTasks.Items
	}

	ui.Scroll(c.Key("focus-scroll")).Fill().Background(tk.BgLayout).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Row(c).Padding(40, 48, 56, 48).Gap(64).WidthPercent(100).MaxWidth(1200).AlignItems(ui.Start).Children(func() {
				// Left Main Column: Today Task Stream
				if showProjects {
					ui.Column(c.Key("focus-tasks-card")).Grow(1).Basis(0).MinWidth(0).Gap(20).Children(func() {
						// Section Header: Title + Completion Metric (aligned with row padding)
						ui.Row(c).PaddingX(16).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
							ui.Text(c, "今天").FontSize(18).FontWeight(700).TextColor(tk.Text).SingleLine()
							metricRow := ui.Row(c.Key("focus-today-metrics")).Gap(16).AlignItems(ui.Center)
							shownDone, fadeDone := animateMetricValue(c, metricRow, "done", float32(doneTasks))
							shownPct, fadePct := animateMetricValue(c, metricRow, "pct", float32(pct))
							metricRow.Children(func() {
								ui.Text(c, fmt.Sprintf("%d / %d", int(math.Round(float64(shownDone))), totalTasks)).
									Font("monospace").FontFeatures("tnum").FontSize(14).TextColor(tk.TextSecondary).Opacity(fadeDone).SingleLine()
								ui.Text(c, fmt.Sprintf("%d%%", int(math.Round(float64(shownPct))))).
									Font("monospace").FontFeatures("tnum").FontSize(16).FontWeight(600).TextColor(tk.Primary).Opacity(fadePct).SingleLine()
							})
						})

						// Minimal Typographic Filter Row with Shared Elastic Pill
						filterTrack := ui.Row(c.Key("focus-filters")).PaddingX(6).Gap(4).AlignItems(ui.Center)
						filterPillState := ui.Local(filterTrack, "elastic-pill", func() elasticPillState { return elasticPillState{} })
						filterPillSpec := elasticPillSpec{
							Background: tk.FillTertiary,
							Radius:     40,
						}
						useStaticFilterPill := !filterPillState.initialized || c.Instant()
						var activeFilterRect ui.Rect
						activeFilterKey := ""
						filterOrder := func(k string) int {
							switch k {
							case "in_progress":
								return 1
							case "all":
								return 2
							case "done":
								return 3
							default:
								return 0
							}
						}
						filterTrack.Children(func() {
							for _, f := range []struct {
								key, label string
								count      int
							}{
								{"", "待推进", len(focusTasks.Items)},
								{"in_progress", "进行中", focusTasks.InProgressCnt},
								{"all", "全部未完成", len(unfinishedTasks)},
								{"done", "已完成", doneTasks},
							} {
								active := w.focusFilter == f.key
								btn := ui.ButtonBase(c.Key("focus-f-"+f.label)).Height(30).Padding(4, 10).Gap(6).Radius(40).
									AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("聚焦筛选 " + f.label)
								if active {
									btn.TextColor(tk.Text).FontWeight(600)
								} else if btn.Hovered() {
									btn.TextColor(tk.Text).FontWeight(500)
								} else {
									btn.TextColor(tk.TextSecondary).FontWeight(500)
								}
								btn.Children(func() {
									if active && useStaticFilterPill {
										renderStaticFallbackPill(c, filterPillSpec)
									}
									ui.Text(c, f.label).FontSize(14).SingleLine()
									ui.Text(c, strconv.Itoa(f.count)).Font("monospace").FontSize(14).TextColor(tk.TextSecondary).SingleLine()
								})
								if active {
									activeFilterKey = f.label
									activeFilterRect = btn.Bounds()
								}
								if btn.Clicked() && !active {
									if filterOrder(f.key) > filterOrder(w.focusFilter) {
										w.focusFilterDir = 1
									} else {
										w.focusFilterDir = -1
									}
									w.focusFilter = f.key
								}
							}
						})
						applyElasticPill(c, filterTrack, filterPillState, activeFilterKey, activeFilterRect, filterPillSpec)

						// Borderless Task Stream (enters from selected filter tab's side)
						ui.Column(c.Key("focus-stream-" + w.focusFilter)).AlignSelf(ui.Stretch).
							Transition(directionalTabContentTransition(w.focusFilterDir, 16, false)).Children(func() {
							if len(displayTasks) == 0 {
								ui.Column(c).Padding(48, 0).AlignItems(ui.Start).Children(func() {
									ui.Text(c, "暂无待推进任务").FontSize(16).TextColor(tk.TextSecondary)
								})
							} else {
								limit := min(len(displayTasks), 16)
								ui.Column(c).Gap(8).AlignSelf(ui.Stretch).Children(func() {
									for i := 0; i < limit; i++ {
										w.renderFocusTaskRow(c, tk, displayTasks[i], todayStr, soonCutoff)
									}
								})
							}
						})
					})
				}

				// Right Open Column: Active Jobs + Local Sync (Zero Boxed Cards)
				if showJobs || !showProjects {
					rightCol := ui.Column(c).Gap(48)
					if showProjects {
						rightCol.Width(320).Shrink(0)
					} else {
						rightCol.Grow(1).Basis(0).MinWidth(0)
					}
					rightCol.Children(func() {
						if showJobs {
							jobSec := ui.Column(c.Key("focus-jobs-card")).Gap(20).AlignSelf(ui.Stretch)
							jobSec.Children(func() {
								ui.Row(c).PaddingX(16).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
									ui.Text(c, "求职").FontSize(18).FontWeight(700).TextColor(tk.Text).SingleLine()
									allBtn := ui.ButtonBase(c.Key("focus-jobs-all")).Gap(4).AlignItems(ui.Center).
										Cursor(ui.CursorPointer).TextColor(tk.Primary).Label("查看全部投递")
									allBtn.Children(func() {
										ui.Text(c, "全部").FontSize(14).FontWeight(500).SingleLine()
										uiIconBox(c, iconChevronRight(), tk.Primary)
									})
									if allBtn.Clicked() {
										w.NavigateTo(NavJobActive)
									}
								})

								if len(activeJobs) == 0 {
									ui.Text(c, "暂无进行中的投递").FontSize(14).TextColor(tk.TextSecondary)
								} else {
									limit := min(len(activeJobs), 6)
									ui.Column(c).Gap(8).AlignSelf(ui.Stretch).Children(func() {
										for i := 0; i < limit; i++ {
											w.renderFocusJobRow(c, tk, activeJobs[i])
										}
									})
								}
							})
						}

						// Local Sync Status Section
						ui.Column(c.Key("focus-sync-sec")).PaddingX(16).Gap(16).AlignSelf(ui.Stretch).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
								ui.Text(c, "同步").FontSize(18).FontWeight(700).TextColor(tk.Text).SingleLine()
								setBtn := ui.ButtonBase(c.Key("focus-sync-settings")).Gap(4).AlignItems(ui.Center).
									Cursor(ui.CursorPointer).TextColor(tk.Primary)
								setBtn.Children(func() {
									ui.Text(c, "设置").FontSize(14).FontWeight(500).SingleLine()
									uiIconBox(c, iconChevronRight(), tk.Primary)
								})
								if setBtn.Clicked() {
									w.NavigateTo(NavSettings)
								}
							})
							if w.MCPCapability().Ready {
								ui.Text(c, "本地 MCP 已就绪 · aion.sock").FontSize(14).TextColor(tk.TextSecondary)
							} else {
								ui.Text(c, "离线工作模式").FontSize(14).TextColor(tk.TextSecondary)
							}
						})
					})
				}
			})
		})
	})
}

func (w *Workbench) renderFocusTaskRow(c *ui.Context, tk *uiTokens, task model.Task, todayStr, soonCutoff string) {
	projName := w.projectNames[task.ProjectID]
	if projName == "" {
		projName = "未命名项目"
	}
	isDone := task.Status == model.Done

	wrap := ui.Row(c.Key("focus-task-wrap-"+task.ID)).Padding(12, 16).Gap(16).Radius(16).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).
		Transition(listRowTransition(c.Preferences().ReduceMotion))
	if wrap.Hovered() {
		wrap.Background(tk.FillTertiary)
	}
	if isDone {
		wrap.Opacity(0.5)
	}

	wrap.Children(func() {
		// Circular Check Button
		chk := ui.ButtonBase(c.Key("focus-done-"+task.ID)).Size(24, 24).Radius(40).
			Center().Shrink(0).Disabled(w.recordWritePending).
			Label("完成任务 " + task.Title)
		chk.Cursor(interactiveCursor(chk.IsDisabled()))
		if isDone {
			chk.Background(tk.Primary).Border(1.5, tk.Primary)
		} else if chk.Hovered() {
			chk.Border(1.5, tk.Primary)
		} else {
			chk.Border(1.5, tk.Border)
		}
		chk.Children(func() {
			if isDone {
				ui.Icon(c, checkGlyph).FontSize(12).TextColor(ui.RGB(255, 255, 255))
			}
		})
		if chk.Clicked() {
			if isDone {
				w.QuickSetFocusTaskStatus(task, model.InProgress)
			} else {
				w.QuickSetFocusTaskStatus(task, model.Done)
			}
		}

		// Task Title + Project Name
		var titleEl ui.Element
		row := ui.ButtonBase(c.Key("focus-task-" + task.ID)).Grow(1).MinWidth(0).
			AlignItems(ui.Start).Justify(ui.Start).Cursor(ui.CursorPointer).
			Label("打开聚焦任务 " + task.Title)
		row.Children(func() {
			ui.Column(c).Gap(4).Grow(1).MinWidth(0).AlignSelf(ui.Stretch).Children(func() {
				titleColor := tk.Text
				if isDone {
					titleColor = tk.TextSecondary
				}
				titleEl = ui.Text(c, task.Title).FontSize(16).FontWeight(500).TextColor(titleColor).SingleLine()
				ui.Text(c, projName).FontSize(14).TextColor(tk.TextSecondary).SingleLine()
			})
		})
		if row.Clicked() {
			w.OpenFocusTask(task)
		}

		if cardRect := wrap.Bounds(); cardRect.W > 0 && cardRect.H > 0 {
			w.recordTaskCardAnchor(task.ID, taskCardAnchor{
				CardRect:      cardRect,
				TitleRect:     titleEl.Bounds(),
				TitleFontSize: 16,
				Radius:        16,
				Page:          NavFocus,
			})
		}

		// Right: Due Date + Intent-Revealed Actions
		ui.Row(c).Gap(12).AlignItems(ui.Center).Shrink(0).Children(func() {
			if task.DueDate != "" {
				dueColor := tk.TextSecondary
				if !isDone && (task.DueDate <= todayStr || task.DueDate <= soonCutoff) {
					dueColor = tk.Primary
				}
				ui.Text(c, task.DueDate).Font("monospace").FontSize(14).TextColor(dueColor).SingleLine()
			}
			if task.Status == model.Planned {
				startBtn := uiActionIcon(c.Key("focus-start-"+task.ID), iconArrowRight(), actionIconProps{
					Title:    "开始任务 " + task.Title,
					Disabled: w.recordWritePending,
				})
				if !wrap.Hovered() {
					startBtn.Opacity(0)
				}
				if startBtn.Clicked() {
					w.QuickSetFocusTaskStatus(task, model.InProgress)
				}
			}
		})
	})
}

func (w *Workbench) renderFocusJobRow(c *ui.Context, tk *uiTokens, app model.JobApplication) {
	title := strings.TrimSpace(app.CompanyName + " · " + app.PositionName)
	wrap := ui.Row(c.Key("focus-job-wrap-"+app.ID)).Padding(12, 16).Gap(12).Radius(16).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch)
	if wrap.Hovered() {
		wrap.Background(tk.FillTertiary)
	}

	var titleEl ui.Element
	wrap.Children(func() {
		row := ui.ButtonBase(c.Key("focus-job-" + app.ID)).Grow(1).MinWidth(0).
			AlignItems(ui.Center).Justify(ui.SpaceBetween).Cursor(ui.CursorPointer).
			Label("打开聚焦投递 " + title)
		row.Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).Grow(1).MinWidth(0).AlignSelf(ui.Stretch).Children(func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
					w.renderJobAvatar(c, tk, app, 28)
					titleEl = ui.Text(c, app.CompanyName).FontSize(16).FontWeight(500).TextColor(tk.Text).SingleLine()
				})
				stColor := tk.TextSecondary
				if app.Stage == model.JobStageOffer {
					stColor = tk.Primary
				}
				ui.Text(c, app.Stage.Label()).FontSize(14).FontWeight(500).TextColor(stColor).SingleLine().Shrink(0)
			})
		})
		if row.Clicked() {
			w.OpenFocusJob(app.ID)
		}

		if rowRect := wrap.Bounds(); rowRect.W > 0 && rowRect.H > 0 {
			w.recordJobRowAnchor(app.ID, jobRowAnchor{
				RowRect:       rowRect,
				TitleRect:     titleEl.Bounds(),
				TitleFontSize: 16,
				Radius:        16,
				Page:          NavFocus,
			})
		}

		if nextStage, ok := nextJobStage(app.Stage); ok {
			nextBtn := uiActionIcon(c.Key("focus-job-next-"+app.ID), iconArrowRight(), actionIconProps{
				Title: "推进阶段至 " + nextStage.Label() + " " + app.CompanyName,
			})
			if !wrap.Hovered() {
				nextBtn.Opacity(0)
			}
			if nextBtn.Clicked() {
				w.ChangeJobStage(app.ID, nextStage)
			}
		} else {
			ui.Box(c).Size(28, 28).Shrink(0)
		}
	})
}
