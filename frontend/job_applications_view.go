package frontend

import (
	"fmt"
	"strings"
	"sync"

	"aion/backend/jobapplications"
	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

var (
	jobCreateStageOptions    = buildJobStageOptions("")
	jobStageFilterOptions    = buildJobStageOptions("全部阶段")
	jobOutcomeFilterOptions  = buildJobOutcomeFilterOptions()
	jobRowStageOptionsActive = append(append([]selectOption(nil), jobCreateStageOptions...),
		selectOption{Value: "__divider__", Label: "── 快捷结束流程 ──", Disabled: true},
		selectOption{Value: "__quick_reject__", Label: "标为未通过（当前阶段挂）"},
		selectOption{Value: "__open_close_modal__", Label: "更多结束结果 / 原因…"})
	jobRowStageOptionsClosed = append(append([]selectOption(nil), jobCreateStageOptions...),
		selectOption{Value: "__divider__", Label: "── 流程状态操作 ──", Disabled: true},
		selectOption{Value: "__reopen__", Label: "重新开启流程"})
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
			{Key: "withdrawn", Label: "标为主动放弃", Icon: iconBan()}, {Divider: true},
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

func buildJobStageOptions(allLabel string) []selectOption {
	var opts []selectOption
	if allLabel != "" {
		opts = append(opts, selectOption{Value: "", Label: allLabel})
	}
	for _, st := range model.AllJobStages() {
		opts = append(opts, selectOption{Value: string(st), Label: st.Label()})
	}
	return opts
}

func buildJobOutcomeFilterOptions() []selectOption {
	opts := []selectOption{{Value: "", Label: "全部结果"}}
	for _, out := range model.AllJobOutcomes() {
		opts = append(opts, selectOption{Value: string(out), Label: out.Label()})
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
		return "原因：" + strings.ReplaceAll(app.ClosureReason, "\n", " ")
	}
	return strings.ReplaceAll(app.Notes, "\n", " ")
}

func (w *Workbench) renderJobApplicationsView(c *ui.Context, tk *uiTokens) {
	host := ui.Column(c).Fill().MinWidth(0).MinHeight(0).Background(tk.BgLayout)
	page := w.navPage
	index := 0
	host.Children(func() {
		uiCol(c, 20, func() {
			uiRowBetween(c, 16, func() {
				index = uiCountTabs(c, tk, ui.Row(c.Key("job-view-tabs")), []countTab{
					{string(NavJobAll), "全部投递", "全部投递", w.jobStats.Total},
					{string(NavJobActive), "进行中", "进行中", w.jobStats.Active},
					{string(NavJobOffer), "已获 Offer", "已获 Offer", w.jobStats.Offered},
					{string(NavJobClosed), "已结束", "已结束", w.jobStats.Closed},
				}, string(page), 32, 12, 700, w.navigationKeyboard, func(key string) { w.NavigateTo(NavPage(key)) })
				uiRow(c.Key("job-topbar-metrics"), 16, func() {
					if w.jobStats.Total > 0 {
						ui.Text(c, fmt.Sprintf("%.1f%% Offer", float32(w.jobStats.Offered)*100/float32(w.jobStats.Total))).Font("monospace").FontFeatures("tnum").FontSize(14).FontWeight(600).TextColor(tk.Primary).SingleLine()
					}
					onClick(uiButton(c, "新增投递", buttonProps{Variant: buttonPrimary}).Label("新增投递"), w.OpenJobCreateModal)
				}).Shrink(0)
			}).Wrap()
			w.renderJobFilterBar(c, tk)
		}).Padding(24, 48, 20, 48)
		pane := ui.Column(c.Key("job-view-content-" + string(page))).Gap(16).AlignSelf(ui.Stretch)
		tabPane(c, host, pane, index, w.navigationKeyboard).Children(func() {
			if len(w.filteredJobApps) == 0 {
				w.renderJobEmptyState(c)
				return
			}
			w.renderJobTable(c, tk)
			w.renderJobPaginationBar(c, tk)
		}).Grow(1).MinWidth(0).MinHeight(0).Padding(0, 48, 24, 48)
	})
}

func (w *Workbench) renderJobFilterBar(c *ui.Context, tk *uiTokens) {
	resetPage := func() { w.jobPage = 0; w.rebuildJobDerived() }
	uiRow(c, 8, func() {
		uiWidthBox(c, 220, func() {
			searchMods, searchKey := w.activePageSearchShortcut()
			onChanged(uiSearchBar(c, &w.jobSearchQuery, searchBarProps{Placeholder: "搜索公司或岗位...", ShortcutMods: searchMods, ShortcutKey: searchKey, Size: sizeSmall}).Label("搜索投递记录"), resetPage)
		}).MinWidth(160)
		uiWidthBox(c, 140, func() {
			onSelect(c.Key("job-filter-stage"), &w.jobStageFilter, selectProps{Options: jobStageFilterOptions, Placeholder: "全部阶段", Size: sizeSmall}, "筛选阶段", resetPage)
		})
		uiWidthBox(c, 140, func() {
			onSelect(c.Key("job-filter-outcome"), &w.jobOutcomeFilter, selectProps{Options: jobOutcomeFilterOptions, Placeholder: "全部结果", Size: sizeSmall}, "筛选结果", resetPage)
		})
		uiWidthBox(c, 150, func() {
			prev := formatCalendarDate(w.jobAppliedDateFilter)
			uiDatePicker(c.Key("job-filter-applied"), &w.jobAppliedDateFilter, datePickerProps{Placeholder: "投递日期筛选", AllowClear: true, Size: sizeSmall}).Label("筛选投递日期")
			if formatCalendarDate(w.jobAppliedDateFilter) != prev {
				resetPage()
			}
		})
		ui.Box(c).Width(1).Height(16).Background(tk.BorderSecondary)
		sortVal := textOr(string(w.jobSortBy), string(jobapplications.SortAppliedDesc))
		uiWidthBox(c, 188, func() {
			onSelect(c.Key("job-sort"), &sortVal, selectProps{Options: jobSortOptionsOnce(), Size: sizeSmall}, "排序方式", func() {
				w.jobSortBy = jobapplications.JobSort(sortVal)
				resetPage()
			})
		})
		if w.hasJobFilters() {
			uiClickBtn(c, "清除筛选", buttonProps{Variant: buttonText, Size: sizeSmall}, w.ClearJobFilters)
		}
	}).Wrap().AlignSelf(ui.Stretch)
}

func (w *Workbench) hasJobFilters() bool {
	return strings.TrimSpace(w.jobSearchQuery) != "" || w.jobStageFilter != "" || w.jobOutcomeFilter != "" || !w.jobAppliedDateFilter.IsZero()
}

func (w *Workbench) renderJobEmptyState(c *ui.Context) {
	empty := emptyProps{Icon: iconBriefcase(), Title: "暂无投递记录"}
	switch {
	case w.hasJobFilters():
		empty.Title, empty.Description = "没有符合筛选条件的记录", "请调整关键词、阶段、结束结果或投递日期筛选条件。"
		empty.Action = func() { uiClickBtn(c, "清空筛选条件", buttonProps{}, w.ClearJobFilters) }
	case len(w.jobApps) == 0:
		empty.Description = "创建第一条投递，开始跟踪求职进度。"
		empty.Action = func() { uiClickBtn(c, "立即新增投递", buttonProps{Variant: buttonPrimary}, w.OpenJobCreateModal) }
	case w.navPage == NavJobActive:
		empty.Title, empty.Description = "暂无进行中的投递", "新增或重新开启投递后，可以在这里跟进。"
	case w.navPage == NavJobOffer:
		empty.Title, empty.Description = "暂无获得 Offer 的投递", "收到 Offer 后，可在投递详情中更新阶段。"
	case w.navPage == NavJobClosed:
		empty.Title, empty.Description = "暂无已结束的投递", "可在投递详情中结束流程并填写结果。"
	}
	ui.Column(c).Fill().Center().Children(func() { uiEmpty(c, empty) })
}

const (
	jobColCompanyWidth  float32 = 260
	jobColPositionWidth float32 = 360
	jobColStageWidth    float32 = 152
	jobColStatusWidth   float32 = 124
	jobColDateWidth     float32 = 124
	jobColLinkWidth     float32 = 112
)

func (w *Workbench) renderJobTable(c *ui.Context, tk *uiTokens) {
	rows, _, _ := w.pagedJobApps()
	ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).AlignSelf(ui.Stretch).Background(tk.BgLayout).Clip().Children(func() {
		ui.ScrollBoth(c).TrackScroll(&w.jobTableScroll).Children(func() {
			ui.Column(c).MinWidth(1240).FillWidth().Gap(4).Children(func() {
				ui.Row(c).Padding(12, 16).Gap(16).Radius(12).AlignItems(ui.Center).AlignSelf(ui.Stretch).Background(tk.FillTertiary).Children(func() {
					for _, col := range []struct {
						title string
						w     float32
					}{{"公司", jobColCompanyWidth}, {"岗位", jobColPositionWidth}, {"当前阶段", jobColStageWidth}, {"状态 / 结果", jobColStatusWidth}, {"投递日期", jobColDateWidth}, {"链接与操作", jobColLinkWidth}} {
						ui.Row(c).Width(col.w).Shrink(0).AlignItems(ui.Center).Children(func() { ui.Text(c, col.title).FontSize(14).FontWeight(500).TextColor(tk.TextSecondary).SingleLine() })
					}
				})
				for _, app := range rows {
					w.renderJobTableRow(c, tk, app)
				}
			})
		}).Fill()
	})
}

func (w *Workbench) renderJobTableRow(c *ui.Context, tk *uiTokens, app model.JobApplication) {
	row := hoverBg(ui.Row(c.Key("job-row-"+app.ID)).Padding(12, 16).Gap(16).MinHeight(60).Radius(16).AlignSelf(ui.Stretch).AlignItems(ui.Center), tk.FillTertiary)
	openBtn := func(key, label string, width float32, body func()) {
		btn := ui.ButtonBase(c.Key(key)).Width(width).Shrink(0).Justify(ui.Start).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label)
		if key == "open-comp-"+app.ID && !w.jobDetailModalOpen() && w.jobDetailRestoreFocusID == app.ID {
			btn.Focus(ui.FocusOptions{PreventScroll: true})
			w.jobDetailRestoreFocusID = ""
		}
		btn.Children(body)
		if !w.jobDetailModalOpen() && (btn.Shortcut(0, ui.KeyEnter) || btn.Shortcut(0, ui.KeySpace)) {
			w.SelectJobApplication(app.ID)
		} else if btn.Clicked() {
			w.SelectJobApplication(app.ID)
		}
	}
	row.Children(func() {
		openBtn("open-comp-"+app.ID, "查看详情 "+app.CompanyName+" "+app.PositionName, jobColCompanyWidth, func() {
			ui.Row(c).MinWidth(0).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				w.renderJobAvatar(c, tk, app, 32)
				ui.Column(c).MinWidth(0).Grow(1).AlignItems(ui.Start).Gap(4).Children(func() {
					ui.Text(c, app.CompanyName).FontSize(14).FontWeight(600).TextColor(tk.Text).SingleLine()
					if app.Channel != "" {
						ui.Text(c, app.Channel).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
					}
				})
			})
		})
		openBtn("open-pos-"+app.ID, "打开投递详情 "+app.PositionName, jobColPositionWidth, func() {
			ui.Column(c).MinWidth(0).FillWidth().AlignItems(ui.Start).Gap(4).Children(func() {
				ui.Text(c, app.PositionName).FontSize(14).FontWeight(500).TextColor(tk.Text).SingleLine()
				if summary := briefSingleLineSummary(app); summary != "" {
					ui.Text(c, summary).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
				}
			})
		})
		isActive := app.Lifecycle == model.JobLifecycleActive
		uiWidthBox(c, jobColStageWidth, func() {
			sel := string(app.Stage)
			onSelect(c.Key("row-stage-"+app.ID), &sel, selectProps{Options: pick(isActive, jobRowStageOptionsActive, jobRowStageOptionsClosed), Size: sizeSmall}, "阶段 "+app.CompanyName+" "+app.PositionName, func() {
				switch sel {
				case "__quick_reject__":
					w.QuickCloseJobApplication(app.ID, model.JobOutcomeRejected)
				case "__open_close_modal__":
					w.OpenJobCloseModal(app.ID)
				case "__reopen__":
					w.OpenJobReopenModal(app.ID)
				default:
					w.ChangeJobStage(app.ID, model.JobStage(sel))
				}
			})
		}).Shrink(0)
		uiRow(c, 0, func() {
			statusOpen := ui.Local(row, "statusMenuOpen", func() bool { return false })
			switch uiDropdownMenu(c.Key("status-menu-"+app.ID), statusOpen, dropdownMenuProps{ItemsFunc: pick(isActive, jobStatusMenuActiveOnce, jobStatusMenuClosedOnce)}, func(trig ui.Element) {
				trig.Cursor(ui.CursorPointer).Radius(tk.BorderRadiusSM).Padding(3, 5).Center().Label("状态操作 " + app.CompanyName + " " + app.PositionName)
				if trig.Hovered() || *statusOpen {
					trig.Background(tk.FillTertiary)
				}
				trig.Children(func() {
					uiRow(c, 4, func() {
						uiTag(c, pick(isActive, app.Lifecycle.Label(), app.Outcome.Label()), tagProps{Color: pick(isActive, tagProcessing, jobOutcomeTagColor(app.Outcome)), Size: sizeSmall})
						ui.Icon(c, iconChevronDown()).FontSize(10).TextColor(tk.TextTertiary)
					})
				})
			}) {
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
		}).Width(jobColStatusWidth).Shrink(0)
		uiRow(c, 0, func() {
			ui.Text(c, app.AppliedDate).Font("monospace").FontSize(13).TextColor(tk.TextSecondary).SingleLine()
		}).Width(jobColDateWidth).Shrink(0)
		ui.Row(c).Width(jobColLinkWidth).Shrink(0).Gap(4).Center().Children(func() {
			if app.ApplicationURL != "" {
				uiClickIcon(c.Key("copy-url-"+app.ID), iconCopy(), actionIconProps{Title: "复制链接: " + app.CompanyName + " " + app.PositionName}, func() { c.Services().WriteClipboard(app.ApplicationURL) })
				uiClickIcon(c.Key("open-url-"+app.ID), iconExternalLink(), actionIconProps{Title: "打开链接: " + app.CompanyName + " " + app.PositionName}, func() { w.OpenJobURL(app.ApplicationURL) })
			} else {
				ui.Text(c, "无链接").FontSize(11).TextColor(tk.TextQuaternary).SingleLine()
			}
		})
	})
}

func (w *Workbench) renderJobPaginationBar(c *ui.Context, tk *uiTokens) {
	if _, page, totalPages := w.pagedJobApps(); totalPages > 1 {
		uiRowBetween(c, 8, func() {
			ui.Text(c, fmt.Sprintf("第 %d / %d 页 · 共 %d 条记录", page+1, totalPages, len(w.filteredJobApps))).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
			uiRow(c, 8, func() {
				uiClickBtn(c, "上一页", buttonProps{Size: sizeSmall, Disabled: page <= 0}, func() { w.SetJobPage(page - 1) })
				uiClickBtn(c, "下一页", buttonProps{Size: sizeSmall, Disabled: page >= totalPages-1}, func() { w.SetJobPage(page + 1) })
			})
		})
	}
}

func (w *Workbench) renderJobCreateModal(c *ui.Context, tk *uiTokens) {
	uiModal(c.Key("job-create-modal"), &w.jobCreateOpen, modalProps{Title: "新增投递记录", Width: 560, OkText: "确认创建", CancelText: "取消", CloseLabel: "关闭新增投递弹窗"}, func() {
		uiCol(c, 12, func() {
			if dupes := w.activeDuplicateMatches(w.jobCreateCompany, w.jobCreatePosition); len(dupes) > 0 {
				uiAlert(c, fmt.Sprintf("检测到 %d 条同公司同岗位的进行中记录", len(dupes)), alertProps{Type: alertWarning, Description: "仍可继续创建独立记录（例如同一岗位再次投递或区分不同渠道）。"})
			}
			uiAlertIf(w.jobCreateErr != "", c, w.jobCreateErr, alertProps{Type: alertError})
			uiFieldCols(c, tk, 12,
				uiFieldSpec{"公司名称 *", func() {
					uiInput(c, &w.jobCreateCompany, inputProps{Placeholder: "如：示例科技"}).Label("创建公司名称")
				}},
				uiFieldSpec{"岗位名称 *", func() {
					uiInput(c, &w.jobCreatePosition, inputProps{Placeholder: "如：Go 后端工程师"}).Label("创建岗位名称")
				}},
			)
			uiFieldCols(c, tk, 12,
				uiFieldSpec{"投递日期 *", func() {
					uiDatePicker(c.Key("create-applied-date"), &w.jobCreateAppliedDate, datePickerProps{Placeholder: "选择投递日期"}).Label("创建投递日期")
				}},
				uiFieldSpec{"当前阶段", func() {
					uiSelect(c.Key("create-stage"), &w.jobCreateStage, selectProps{Options: jobCreateStageOptions}).Label("创建当前阶段")
				}},
			)
			uiFieldInput(c, tk, "投递渠道", &w.jobCreateChannel, inputProps{Placeholder: "官网 / 内推 / 招聘平台"}, "创建投递渠道")
			uiFieldInput(c, tk, "投递链接", &w.jobCreateURL, inputProps{Placeholder: "https://..."}, "创建投递链接")
			uiFieldTextArea(c, tk, "通用备注", &w.jobCreateNotes, textAreaProps{Placeholder: "记录岗位亮点、面试要求或个人备忘...", MinRows: 3, MaxRows: 6}, "创建通用备注")
		})
	}, w.SubmitJobCreateModal)
}
