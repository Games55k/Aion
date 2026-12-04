package frontend

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"aion/backend/jobapplications"
	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

var (
	jobStageFilterOptions    = buildJobStageFilterOptions()
	jobOutcomeFilterOptions  = buildJobOutcomeFilterOptions()
	jobCreateStageOptions    = buildJobCreateStageOptions()
	jobRowStageOptionsActive = buildJobRowStageOptions(true)
	jobRowStageOptionsClosed = buildJobRowStageOptions(false)

	jobSortOptionsOnce = sync.OnceValue(func() []selectOption {
		return []selectOption{
			{Value: string(jobapplications.SortAppliedDesc), Label: "排序：投递日期 ↓", Icon: iconArrowDownWideNarrow()},
			{Value: string(jobapplications.SortAppliedAsc), Label: "排序：投递日期 ↑", Icon: iconArrowUpNarrowWide()},
			{Value: string(jobapplications.SortUpdatedDesc), Label: "排序：最近更新 ↓", Icon: iconArrowDownWideNarrow()},
			{Value: string(jobapplications.SortUpdatedAsc), Label: "排序：最近更新 ↑", Icon: iconArrowUpNarrowWide()},
		}
	})
	jobStatusMenuActiveOnce = sync.OnceValue(func() []menuItem {
		return []menuItem{
			{Key: "reject", Label: "标为未通过（当前阶段挂）", Icon: iconCircleX(), Danger: true},
			{Key: "withdrawn", Label: "标为主动放弃", Icon: iconBan()},
			{Divider: true},
			{Key: "close_modal", Label: "结束流程（填写原因 / Offer 结果）…", Icon: iconFileText()},
		}
	})
	jobStatusMenuClosedOnce = sync.OnceValue(func() []menuItem {
		return []menuItem{
			{Key: "reopen", Label: "重新开启流程", Icon: iconRotateCcw()},
			{Key: "detail", Label: "查看 / 编辑结束原因…", Icon: iconFileText()},
		}
	})
)

func buildJobStageFilterOptions() []selectOption {
	stages := model.AllJobStages()
	opts := make([]selectOption, 0, len(stages)+1)
	opts = append(opts, selectOption{Value: "", Label: "全部阶段"})
	for _, st := range stages {
		opts = append(opts, selectOption{Value: string(st), Label: st.Label()})
	}
	return opts
}

func buildJobOutcomeFilterOptions() []selectOption {
	outcomes := model.AllJobOutcomes()
	opts := make([]selectOption, 0, len(outcomes)+1)
	opts = append(opts, selectOption{Value: "", Label: "全部结果"})
	for _, out := range outcomes {
		opts = append(opts, selectOption{Value: string(out), Label: out.Label()})
	}
	return opts
}

func buildJobCreateStageOptions() []selectOption {
	stages := model.AllJobStages()
	opts := make([]selectOption, 0, len(stages))
	for _, st := range stages {
		opts = append(opts, selectOption{Value: string(st), Label: st.Label()})
	}
	return opts
}

func buildJobRowStageOptions(active bool) []selectOption {
	stages := model.AllJobStages()
	opts := make([]selectOption, 0, len(stages)+3)
	for _, st := range stages {
		opts = append(opts, selectOption{Value: string(st), Label: st.Label()})
	}
	if active {
		opts = append(opts,
			selectOption{Value: "__divider__", Label: "── 快捷结束流程 ──", Disabled: true},
			selectOption{Value: "__quick_reject__", Label: "标为未通过（当前阶段挂）"},
			selectOption{Value: "__open_close_modal__", Label: "更多结束结果 / 原因…"},
		)
	} else {
		opts = append(opts,
			selectOption{Value: "__divider__", Label: "── 流程状态操作 ──", Disabled: true},
			selectOption{Value: "__reopen__", Label: "重新开启流程"},
		)
	}
	return opts
}

func jobOutcomeTagColor(outcome model.JobOutcome) tagColor {
	switch outcome {
	case model.JobOutcomeOfferAccepted:
		return tagSuccess
	case model.JobOutcomeOfferDeclined:
		return tagWarning
	case model.JobOutcomeRejected:
		return tagError
	default:
		return tagGray
	}
}

func briefSingleLineSummary(app model.JobApplication) string {
	if app.ClosureReason != "" {
		if strings.IndexByte(app.ClosureReason, '\n') < 0 {
			return "原因：" + app.ClosureReason
		}
		return "原因：" + strings.ReplaceAll(app.ClosureReason, "\n", " ")
	}
	if app.Notes != "" {
		if strings.IndexByte(app.Notes, '\n') < 0 {
			return app.Notes
		}
		return strings.ReplaceAll(app.Notes, "\n", " ")
	}
	return ""
}

func (w *Workbench) renderJobApplicationsView(c *ui.Context, tk *uiTokens) {
	ui.Column(c).Fill().MinWidth(0).MinHeight(0).Background(tk.BgLayout).Children(func() {
		// Top Minimal View Tabs + Key Metric + Filter Bar (Apple Minimalist — zero subtitles/borders)
		ui.Column(c).Padding(24, 48, 20, 48).Gap(20).AlignSelf(ui.Stretch).Children(func() {
			ui.Row(c).Gap(16).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Wrap().Children(func() {
				// View Tabs with Shared Elastic Pill (preserving exact labels: 全部投递 / 进行中 / 已获 Offer / 已结束)
				tabTrack := ui.Row(c.Key("job-view-tabs")).Gap(4).AlignItems(ui.Center)
				tabPillState := ui.Local(tabTrack, "elastic-pill", func() elasticPillState { return elasticPillState{} })
				tabPillSpec := elasticPillSpec{
					Background: tk.FillTertiary,
					Radius:     40,
				}
				useStaticJobPill := !tabPillState.initialized || c.Instant()
				var activeJobTabRect ui.Rect
				activeJobTabKey := ""
				tabTrack.Children(func() {
					views := []struct {
						page  NavPage
						label string
						count int
					}{
						{NavJobAll, "全部投递", w.jobStats.Total},
						{NavJobActive, "进行中", w.jobStats.Active},
						{NavJobOffer, "已获 Offer", w.jobStats.Offered},
						{NavJobClosed, "已结束", w.jobStats.Closed},
					}
					for _, v := range views {
						active := w.navPage == v.page
						btn := ui.ButtonBase(c.Key("job-tab-"+string(v.page))).Height(32).Padding(4, 12).Gap(6).Radius(40).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(v.label)
						if active {
							btn.TextColor(tk.Text).FontWeight(700)
						} else if btn.Hovered() {
							btn.TextColor(tk.Text).FontWeight(500)
						} else {
							btn.TextColor(tk.TextSecondary).FontWeight(500)
						}
						btn.Children(func() {
							if active && useStaticJobPill {
								renderStaticFallbackPill(c, tabPillSpec)
							}
							ui.Text(c, v.label).FontSize(14).SingleLine()
							ui.Text(c, strconv.Itoa(v.count)).Font("monospace").FontSize(14).TextColor(tk.TextSecondary).SingleLine()
						})
						if active {
							activeJobTabKey = string(v.page)
							activeJobTabRect = btn.Bounds()
						}
						if btn.Clicked() {
							w.navOpenedByKeyboard = false
							w.NavigateTo(v.page)
						}
					}
				})
				applyElasticPill(c, tabTrack, tabPillState, activeJobTabKey, activeJobTabRect, tabPillSpec)

				rightBar := ui.Row(c.Key("job-topbar-metrics")).Gap(16).AlignItems(ui.Center).Shrink(0)
				rightBar.Children(func() {
					if w.jobStats.Total > 0 {
						pct := float32(w.jobStats.Offered) * 100 / float32(w.jobStats.Total)
						shownPct, fadePct := animateMetricValue(c, rightBar, "offer-pct", pct)
						ui.Text(c, fmt.Sprintf("%.1f%% Offer", shownPct)).Font("monospace").FontFeatures("tnum").
							FontSize(14).FontWeight(600).TextColor(tk.Primary).Opacity(fadePct).SingleLine()
					}
					createBtn := uiButton(c, "新增投递", buttonProps{Variant: buttonPrimary})
					createBtn.Label("新增投递")
					if createBtn.Clicked() {
						w.OpenJobCreateModal()
					}
				})
			})

			// Filter & Sort Bar
			w.renderJobFilterBar(c, tk)
		})

		// Open Borderless Table Area / Empty State (enters from selected job tab's side)
		ui.Column(c.Key("job-view-content-"+string(w.navPage))).Grow(1).MinWidth(0).MinHeight(0).Padding(0, 48, 24, 48).Gap(16).
			AlignSelf(ui.Stretch).Transition(directionalTabContentTransition(w.jobTabDir, 16, false)).Children(func() {
			if len(w.filteredJobApps) == 0 {
				w.renderJobEmptyState(c)
				return
			}
			w.renderJobTable(c, tk)
			w.renderJobPaginationBar(c, tk)
		})
	})
}

func (w *Workbench) renderJobFilterBar(c *ui.Context, tk *uiTokens) {
	ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
		// Keyword search (company & position)
		searchWrap := ui.Box(c).Width(220).MinWidth(160)
		searchWrap.Children(func() {
			search := uiSearchBar(c, &w.jobSearchQuery, searchBarProps{
				Placeholder: "搜索公司或岗位...",
				ShortKey:    "mod+f",
				Size:        sizeSmall,
			})
			search.Label("搜索投递记录")
			if search.Changed() {
				w.jobPage = 0
				w.rebuildJobDerived()
			}
		})

		// Stage filter
		ui.Box(c).Width(140).Children(func() {
			prev := w.jobStageFilter
			sel := uiSelect(c.Key("job-filter-stage"), &w.jobStageFilter, selectProps{
				Options:     jobStageFilterOptions,
				Placeholder: "全部阶段",
				Size:        sizeSmall,
			})
			sel.Label("筛选阶段")
			if w.jobStageFilter != prev {
				w.jobPage = 0
				w.rebuildJobDerived()
			}
		})

		// Outcome filter
		ui.Box(c).Width(140).Children(func() {
			prev := w.jobOutcomeFilter
			sel := uiSelect(c.Key("job-filter-outcome"), &w.jobOutcomeFilter, selectProps{
				Options:     jobOutcomeFilterOptions,
				Placeholder: "全部结果",
				Size:        sizeSmall,
			})
			sel.Label("筛选结果")
			if w.jobOutcomeFilter != prev {
				w.jobPage = 0
				w.rebuildJobDerived()
			}
		})

		// Applied date filter
		ui.Box(c).Width(150).Children(func() {
			prevDate := formatCalendarDate(w.jobAppliedDateFilter)
			dp := uiDatePicker(c.Key("job-filter-applied"), &w.jobAppliedDateFilter, datePickerProps{
				Placeholder: "投递日期筛选",
				AllowClear:  true,
				Size:        sizeSmall,
			})
			dp.Label("筛选投递日期")
			if formatCalendarDate(w.jobAppliedDateFilter) != prevDate {
				w.jobPage = 0
				w.rebuildJobDerived()
			}
		})

		// Sort selector (visually separated from filters with explicit sort icon & prefix)
		ui.Box(c).Width(1).Height(16).Background(tk.BorderSecondary)
		sortVal := string(w.jobSortBy)
		if sortVal == "" {
			sortVal = string(jobapplications.SortAppliedDesc)
		}
		ui.Box(c).Width(188).Children(func() {
			prevSort := sortVal
			sel := uiSelect(c.Key("job-sort"), &sortVal, selectProps{
				Options: jobSortOptionsOnce(),
				Size:    sizeSmall,
			})
			sel.Label("排序方式")
			if sortVal != prevSort {
				w.jobSortBy = jobapplications.JobSort(sortVal)
				w.jobPage = 0
				w.rebuildJobDerived()
			}
		})

		if w.hasJobFilters() {
			clearBtn := uiButton(c, "清除筛选", buttonProps{Variant: buttonText, Size: sizeSmall})
			if clearBtn.Clicked() {
				w.ClearJobFilters()
			}
		}
	})
}

func (w *Workbench) hasJobFilters() bool {
	return strings.TrimSpace(w.jobSearchQuery) != "" || w.jobStageFilter != "" || w.jobOutcomeFilter != "" || !w.jobAppliedDateFilter.IsZero()
}

func (w *Workbench) renderJobEmptyState(c *ui.Context) {
	empty := emptyProps{Icon: iconBriefcase(), Title: "暂无投递记录"}
	switch {
	case w.hasJobFilters():
		empty.Title = "没有符合筛选条件的记录"
		empty.Description = "请调整关键词、阶段、结束结果或投递日期筛选条件。"
		empty.Action = func() {
			if uiButton(c, "清空筛选条件", buttonProps{Variant: buttonDefault}).Clicked() {
				w.ClearJobFilters()
			}
		}
	case len(w.jobApps) == 0:
		empty.Description = "创建第一条投递，开始跟踪求职进度。"
		empty.Action = func() {
			if uiButton(c, "立即新增投递", buttonProps{Variant: buttonPrimary}).Clicked() {
				w.OpenJobCreateModal()
			}
		}
	case w.navPage == NavJobActive:
		empty.Title = "暂无进行中的投递"
		empty.Description = "新增或重新开启投递后，可以在这里跟进。"
	case w.navPage == NavJobOffer:
		empty.Title = "暂无获得 Offer 的投递"
		empty.Description = "收到 Offer 后，可在投递详情中更新阶段。"
	case w.navPage == NavJobClosed:
		empty.Title = "暂无已结束的投递"
		empty.Description = "可在投递详情中结束流程并填写结果。"
	}
	ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		uiEmpty(c, empty)
	})
}

const (
	jobColCompanyWidth  float32 = 260
	jobColPositionWidth float32 = 360
	jobColStageWidth    float32 = 152
	jobColStatusWidth   float32 = 124
	jobColDateWidth     float32 = 124
	jobColLinkWidth     float32 = 112
)

func jobStatusMenuItems(app model.JobApplication) []menuItem {
	if app.Lifecycle == model.JobLifecycleActive {
		return jobStatusMenuActiveOnce()
	}
	return jobStatusMenuClosedOnce()
}

func (w *Workbench) renderJobTable(c *ui.Context, tk *uiTokens) {
	rows, _, _ := w.pagedJobApps()

	// Open borderless table (zero outer border cage, flat hover rows)
	tableContainer := ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).AlignSelf(ui.Stretch).
		Background(tk.BgLayout).Clip()

	tableContainer.Children(func() {
		uiScrollArea(c, scrollAreaProps{
			Direction: scrollBoth,
			State:     &w.jobTableScroll,
		}, func() {
			ui.Column(c).MinWidth(1240).FillWidth().Gap(4).Children(func() {
				// Table Header Row (flat neutral bar, left-aligned typography)
				ui.Row(c).Padding(12, 16).Gap(16).Radius(12).AlignItems(ui.Center).AlignSelf(ui.Stretch).
					Background(tk.FillTertiary).Children(func() {
					tableHeaderCell(c, tk, "公司", jobColCompanyWidth)
					tableHeaderCell(c, tk, "岗位", jobColPositionWidth)
					tableHeaderCell(c, tk, "当前阶段", jobColStageWidth)
					tableHeaderCell(c, tk, "状态 / 结果", jobColStatusWidth)
					tableHeaderCell(c, tk, "投递日期", jobColDateWidth)
					tableHeaderCell(c, tk, "链接与操作", jobColLinkWidth)
				})

				// Visible Paginated Rows
				for idx, app := range rows {
					w.renderJobTableRow(c, tk, app, idx)
				}
			})
		}).Fill()
	})
}

func tableHeaderCell(c *ui.Context, tk *uiTokens, title string, width float32) {
	ui.Row(c).Width(width).Shrink(0).Justify(ui.Start).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(500).TextColor(tk.TextSecondary).SingleLine()
	})
}

func (w *Workbench) renderJobTableRow(c *ui.Context, tk *uiTokens, app model.JobApplication, idx int) {
	row := ui.Row(c.Key("job-row-"+app.ID)).Padding(12, 16).Gap(16).MinHeight(60).Radius(16).AlignSelf(ui.Stretch).
		AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(tk.FillTertiary)
	}
	if !c.Preferences().ReduceMotion && w.jobDetailMorphingID == app.ID {
		row.Opacity(0)
	}
	var titleEl ui.Element
	row.Children(func() {
		// 1. Company (favicon / company-initial avatar + name + channel; clickable to open detail modal)
		compBtn := ui.ButtonBase(c.Key("open-comp-" + app.ID)).Width(jobColCompanyWidth).Shrink(0).
			Justify(ui.Start).AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Label("查看详情 " + app.CompanyName + " " + app.PositionName)
		if !w.jobDetailModalOpen() && w.jobDetailRestoreFocusID == app.ID {
			compBtn.Focus(ui.FocusOptions{PreventScroll: true})
			w.jobDetailRestoreFocusID = ""
		}
		compBtn.Children(func() {
			ui.Row(c).MinWidth(0).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				w.renderJobAvatar(c, tk, app, 32)
				ui.Column(c).MinWidth(0).Grow(1).AlignItems(ui.Start).Gap(4).Children(func() {
					titleEl = ui.Text(c, app.CompanyName).FontSize(14).FontWeight(600).TextColor(tk.Text).SingleLine()
					if app.Channel != "" {
						ui.Text(c, app.Channel).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
					}
				})
			})
		})
		if !w.jobDetailModalOpen() && (compBtn.Shortcut(0, ui.KeyEnter) || compBtn.Shortcut(0, ui.KeySpace)) {
			w.pendingJobOrigin = nil
			w.pendingJobOriginID = ""
			w.SelectJobApplicationFromKeyboard(app.ID)
		} else if compBtn.Clicked() {
			w.pendingJobOrigin = nil
			w.pendingJobOriginID = ""
			w.jobDetailOpenByKeyboard = false
			w.SelectJobApplication(app.ID)
		}

		// 2. Position + brief 1-line summary (closure reason / notes never expand row height)
		posBtn := ui.ButtonBase(c.Key("open-pos-" + app.ID)).Width(jobColPositionWidth).Shrink(0).
			Justify(ui.Start).AlignItems(ui.Center).Cursor(ui.CursorPointer).
			Label("打开投递详情 " + app.PositionName)
		posBtn.Children(func() {
			ui.Column(c).MinWidth(0).FillWidth().AlignItems(ui.Start).Gap(4).Children(func() {
				ui.Text(c, app.PositionName).FontSize(14).FontWeight(500).TextColor(tk.Text).SingleLine()
				if summary := briefSingleLineSummary(app); summary != "" {
					ui.Text(c, summary).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
				}
			})
		})
		if !w.jobDetailModalOpen() && (posBtn.Shortcut(0, ui.KeyEnter) || posBtn.Shortcut(0, ui.KeySpace)) {
			w.pendingJobOrigin = nil
			w.pendingJobOriginID = ""
			w.SelectJobApplicationFromKeyboard(app.ID)
		} else if posBtn.Clicked() {
			w.pendingJobOrigin = nil
			w.pendingJobOriginID = ""
			w.jobDetailOpenByKeyboard = false
			w.SelectJobApplication(app.ID)
		}

		// 3. Inline Stage Selector (with quick close / reopen actions)
		stageOpts := jobRowStageOptionsClosed
		if app.Lifecycle == model.JobLifecycleActive {
			stageOpts = jobRowStageOptionsActive
		}
		ui.Box(c).Width(jobColStageWidth).Shrink(0).Children(func() {
			selectedStage := string(app.Stage)
			sel := uiSelect(c.Key("row-stage-"+app.ID), &selectedStage, selectProps{
				Options: stageOpts,
				Size:    sizeSmall,
			})
			sel.Label("阶段 " + app.CompanyName + " " + app.PositionName)
			if selectedStage != string(app.Stage) {
				switch selectedStage {
				case "__quick_reject__":
					w.QuickCloseJobApplication(app.ID, model.JobOutcomeRejected)
				case "__open_close_modal__":
					w.OpenJobCloseModal(app.ID)
				case "__reopen__":
					w.OpenJobReopenModal(app.ID)
				default:
					w.ChangeJobStage(app.ID, model.JobStage(selectedStage))
				}
			}
		})

		// 4. Lifecycle / Outcome Tag with Quick Close / Reopen Menu
		ui.Row(c).Width(jobColStatusWidth).Shrink(0).Justify(ui.Start).AlignItems(ui.Center).Children(func() {
			statusOpen := ui.Local(row, "statusMenuOpen", func() bool { return false })
			statusMenuFn := jobStatusMenuClosedOnce
			if app.Lifecycle == model.JobLifecycleActive {
				statusMenuFn = jobStatusMenuActiveOnce
			}
			chosen := uiDropdownMenu(c.Key("status-menu-"+app.ID), statusOpen, dropdownMenuProps{
				ItemsFunc: statusMenuFn,
			}, func(trig ui.Element) {
				trig.Cursor(ui.CursorPointer).Radius(tk.BorderRadiusSM).Padding(3, 5).
					Justify(ui.Center).AlignItems(ui.Center).
					Label("状态操作 " + app.CompanyName + " " + app.PositionName)
				if trig.Hovered() || *statusOpen {
					trig.Background(tk.FillTertiary)
				}
				trig.Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						if app.Lifecycle == model.JobLifecycleActive {
							uiTag(c, app.Lifecycle.Label(), tagProps{
								Color: tagProcessing,
								Size:  sizeSmall,
							})
						} else {
							uiTag(c, app.Outcome.Label(), tagProps{
								Color: jobOutcomeTagColor(app.Outcome),
								Size:  sizeSmall,
							})
						}
						ui.Icon(c, iconChevronDown()).FontSize(10).TextColor(tk.TextTertiary)
					})
				})
			})
			switch chosen {
			case "reject":
				w.QuickCloseJobApplication(app.ID, model.JobOutcomeRejected)
			case "withdrawn":
				w.QuickCloseJobApplication(app.ID, model.JobOutcomeWithdrawn)
			case "close_modal":
				w.OpenJobCloseModal(app.ID)
			case "reopen":
				w.OpenJobReopenModal(app.ID)
			case "detail":
				w.SelectJobApplication(app.ID)
			}
		})

		// 5. Applied Date
		ui.Row(c).Width(jobColDateWidth).Shrink(0).Justify(ui.Start).AlignItems(ui.Center).Children(func() {
			ui.Text(c, app.AppliedDate).Font("monospace").FontSize(13).TextColor(tk.TextSecondary).SingleLine()
		})

		// 6. Application URL Copy / Open & Detail Trigger
		ui.Row(c).Width(jobColLinkWidth).Shrink(0).Gap(4).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			if app.ApplicationURL != "" {
				if uiActionIcon(c.Key("copy-url-"+app.ID), iconCopy(), actionIconProps{
					Title: "复制链接: " + app.CompanyName + " " + app.PositionName,
				}).Clicked() {
					c.Services().WriteClipboard(app.ApplicationURL)
				}
				if uiActionIcon(c.Key("open-url-"+app.ID), iconExternalLink(), actionIconProps{
					Title: "打开链接: " + app.CompanyName + " " + app.PositionName,
				}).Clicked() {
					w.OpenJobURL(app.ApplicationURL)
				}
			} else {
				ui.Text(c, "无链接").FontSize(11).TextColor(tk.TextQuaternary).SingleLine()
			}
		})
	})
	if rowRect := row.Bounds(); rowRect.W > 0 && rowRect.H > 0 {
		w.recordJobRowAnchor(app.ID, jobRowAnchor{
			RowRect:       rowRect,
			TitleRect:     titleEl.Bounds(),
			TitleFontSize: 14,
			Radius:        16,
			Page:          NavJobAll,
		})
	}
}

func (w *Workbench) renderJobPaginationBar(c *ui.Context, tk *uiTokens) {
	_, page, totalPages := w.pagedJobApps()
	if totalPages <= 1 {
		return
	}
	ui.Row(c).AlignSelf(ui.Stretch).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		ui.Text(c, fmt.Sprintf("第 %d / %d 页 · 共 %d 条记录", page+1, totalPages, len(w.filteredJobApps))).
			FontSize(12).TextColor(tk.TextSecondary).SingleLine()
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			prevDisabled := page <= 0
			prevBtn := uiButton(c, "上一页", buttonProps{Variant: buttonDefault, Size: sizeSmall, Disabled: prevDisabled})
			if !prevDisabled && prevBtn.Clicked() {
				w.SetJobPage(page - 1)
			}
			nextDisabled := page >= totalPages-1
			nextBtn := uiButton(c, "下一页", buttonProps{Variant: buttonDefault, Size: sizeSmall, Disabled: nextDisabled})
			if !nextDisabled && nextBtn.Clicked() {
				w.SetJobPage(page + 1)
			}
		})
	})
}

func (w *Workbench) renderJobCreateModal(c *ui.Context, tk *uiTokens) {
	m := modalTransition()
	reduceMotion := c.Preferences().ReduceMotion
	dialogPresent(c.Key("job-create-modal"), &w.jobCreateOpen, motionOfDialog(m), func(backdrop, panel ui.Element, shown, dim float32, closing bool) {
		backdrop.Padding(32, 24).Background(tk.BgContainer.Alpha(0.6 * dim))
		from := m.Enter.Scale
		if closing {
			from = m.Exit.Scale
		}
		panel.Width(560).MaxWidthPercent(100).MaxHeightPercent(100).Radius(12).Clip().
			Background(tk.BgElevated).Border(1, tk.BorderSecondary).TextColor(tk.Text).FontSize(tk.FontSize).
			Label("新增投递弹窗")
		applyDialogPanelMotion(panel, reduceMotion, closing, shown, dim, from, 0, 0)
		tk.Elevate(panel, boxShadow)

		ui.Column(c).FillWidth().Padding(20, 24).Gap(14).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
				ui.Text(c, "新增投递记录").FontSize(17).FontWeight(700).TextColor(tk.Text)
				if uiActionIcon(c, iconX(), actionIconProps{Title: "关闭新增投递弹窗"}).Clicked() && !closing {
					w.jobCreateOpen = false
				}
			})

			// Non-blocking warning if an active application already matches company + position
			if dupes := w.activeDuplicateMatches(w.jobCreateCompany, w.jobCreatePosition); len(dupes) > 0 {
				uiAlert(c, fmt.Sprintf("检测到 %d 条同公司同岗位的进行中记录", len(dupes)), alertProps{
					Type:        alertWarning,
					Description: "仍可继续创建独立记录（例如同一岗位再次投递或区分不同渠道）。",
				})
			}

			if w.jobCreateErr != "" {
				uiAlert(c, w.jobCreateErr, alertProps{Type: alertError})
			}

			uiScrollArea(c, scrollAreaProps{Direction: scrollVertical}, func() {
				ui.Column(c).Gap(12).AlignSelf(ui.Stretch).Children(func() {
					ui.Row(c).Gap(12).AlignSelf(ui.Stretch).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
							ui.Text(c, "公司名称 *").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
							uiInput(c, &w.jobCreateCompany, inputProps{Placeholder: "如：示例科技"}).Label("创建公司名称")
						})
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
							ui.Text(c, "岗位名称 *").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
							uiInput(c, &w.jobCreatePosition, inputProps{Placeholder: "如：Go 后端工程师"}).Label("创建岗位名称")
						})
					})

					ui.Row(c).Gap(12).AlignSelf(ui.Stretch).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
							ui.Text(c, "投递日期 *").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
							uiDatePicker(c.Key("create-applied-date"), &w.jobCreateAppliedDate, datePickerProps{
								Placeholder: "选择投递日期",
							}).Label("创建投递日期")
						})
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
							ui.Text(c, "当前阶段").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
							uiSelect(c.Key("create-stage"), &w.jobCreateStage, selectProps{
								Options: jobCreateStageOptions,
							}).Label("创建当前阶段")
						})
					})

					ui.Column(c).Gap(4).AlignSelf(ui.Stretch).Children(func() {
						ui.Text(c, "投递渠道").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
						uiInput(c, &w.jobCreateChannel, inputProps{Placeholder: "官网 / 内推 / 招聘平台"}).Label("创建投递渠道")
					})

					ui.Column(c).Gap(4).AlignSelf(ui.Stretch).Children(func() {
						ui.Text(c, "投递链接").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
						uiInput(c, &w.jobCreateURL, inputProps{Placeholder: "https://..."}).Label("创建投递链接")
					})

					ui.Column(c).Gap(4).AlignSelf(ui.Stretch).Children(func() {
						ui.Text(c, "通用备注").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
						uiTextArea(c, &w.jobCreateNotes, textAreaProps{
							Placeholder: "记录岗位亮点、面试要求或个人备忘...",
							MinRows:     3,
							MaxRows:     6,
						}).Label("创建通用备注")
					})
				})
			}).MaxHeight(400)

			ui.Row(c).Gap(10).Justify(ui.End).AlignSelf(ui.Stretch).Children(func() {
				if uiButton(c, "取消", buttonProps{Variant: buttonDefault}).Clicked() && !closing {
					w.jobCreateOpen = false
				}
				submit := uiButton(c, "确认创建", buttonProps{Variant: buttonPrimary, Disabled: w.jobCreatePending || closing})
				if submit.Clicked() && !closing {
					w.SubmitJobCreateModal()
				}
			})
		})
	})
}
