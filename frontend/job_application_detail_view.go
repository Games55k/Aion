package frontend

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

func (w *Workbench) renderJobDetailModal(c *ui.Context, tk *uiTokens) {
	if !w.jobDetailModalOpen() {
		return
	}
	app, dialogOpen := *w.detailJob, true
	ui.DialogBase(c.Key("job-detail-dialog"), &dialogOpen, func(backdrop, panel ui.Element) {
		backdrop.Padding(16).Background(ui.RGBA(24, 24, 24, 0.24))
		tk.Elevate(panel.Width(960).MaxWidthPercent(100).MaxHeightPercent(100).Radius(24).Clip().Background(tk.BgElevated).TextColor(tk.Text).FontSize(tk.FontSize).Label("投递详情弹窗"), boxShadow)
		panel.Children(func() {
			uiRowBetween(c, 12, func() {
				uiRow(c, 12, func() {
					uiH2(c, tk, app.CompanyName+" · "+app.PositionName)
					w.renderJobSaveStatusBadge(c)
				}).Grow(1).MinWidth(0)
				uiRow(c, 8, func() {
					uiClickBtn(c, "移入回收站", buttonProps{Size: sizeSmall, Danger: true}, func() { w.DeleteJobApplication(app.ID) })
					uiClickIcon(c, iconX(), actionIconProps{Title: "关闭投递详情"}, w.CloseJobDetail)
				}).Shrink(0)
			}).Padding(16, 24, 12, 24)
			if w.jobSaveErr != "" && (w.jobSaveState == "validation_error" || w.jobSaveState == "error") {
				uiCol(c, 8, func() {
					uiAlert(c, w.jobSaveErr, alertProps{Type: pick(w.jobSaveState == "validation_error", alertWarning, alertError)})
					ui.Row(c).Gap(8).Justify(ui.End).AlignSelf(ui.Stretch).Children(func() {
						if w.jobSaveState == "error" {
							uiClickBtn(c, "重试保存", buttonProps{Variant: buttonPrimary, Size: sizeSmall}, func() { _ = w.SaveSelectedJob() })
						}
						uiClickBtn(c, "放弃修改", buttonProps{Size: sizeSmall}, w.DiscardJobChanges)
					})
				}).Padding(10, 22, 0, 22)
			}
			ui.Scroll(c).Children(func() {
				uiCol(c, 16, func() {
					w.renderJobWorkflowSection(c, tk, app)
					ui.Row(c).Gap(20).AlignItems(ui.Start).AlignSelf(ui.Stretch).Wrap().Children(func() {
						ui.Column(c).Grow(1).Basis(360).MinWidth(300).Children(func() { w.renderJobMetadataSection(c, tk) })
						ui.Column(c).Grow(1).Basis(420).MinWidth(320).Children(func() { w.renderJobTimelineSection(c, tk, app) })
					})
				}).Padding(18, 22, 22, 22)
			}).Grow(1).MinHeight(0).MaxHeight(640).AlignSelf(ui.Stretch)
		})
	})
	if !dialogOpen {
		w.CloseJobDetail()
	}
}

func (w *Workbench) renderJobSaveStatusBadge(c *ui.Context) {
	switch w.jobSaveState {
	case "validation_error":
		uiTag(c, "校验未通过", tagProps{Color: tagWarning, Size: sizeSmall})
	case "error":
		uiTag(c, "保存失败", tagProps{Color: tagError, Size: sizeSmall})
	default:
		uiTag(c, pick(w.jobLastSavedAt.IsZero(), "已自动保存", "已保存 "+w.jobLastSavedAt.In(time.Local).Format("15:04:05")), tagProps{Color: tagSuccess, Variant: tagBorderless, Size: sizeSmall})
	}
}

func (w *Workbench) renderJobWorkflowSection(c *ui.Context, tk *uiTokens, app model.JobApplication) {
	uiCol(c, 12, func() {
		uiRowBetween(c, 10, func() {
			uiRow(c, 8, func() {
				ui.Text(c, "当前阶段").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
				uiWidthBox(c, 155, func() {
					sv := string(app.Stage)
					onSelect(c.Key("detail-stage"), &sv, selectProps{Options: jobCreateStageOptions, Size: sizeSmall}, "详情阶段", func() { w.ChangeJobStage(app.ID, model.JobStage(sv)) })
				})
				if app.Lifecycle == model.JobLifecycleActive {
					uiTag(c, app.Lifecycle.Label(), tagProps{Color: tagProcessing, Size: sizeSmall})
				} else {
					uiTag(c, app.Lifecycle.Label(), tagProps{Color: tagGray, Size: sizeSmall})
					uiTag(c, app.Outcome.Label(), tagProps{Color: jobOutcomeTagColor(app.Outcome), Size: sizeSmall})
				}
			}).Wrap()
			uiRow(c, 8, func() {
				if app.Lifecycle == model.JobLifecycleActive {
					onClick(uiButton(c, "标为未通过", buttonProps{Size: sizeSmall, Danger: true}).Label("快速标为未通过"), func() { w.QuickCloseJobApplication(app.ID, model.JobOutcomeRejected) })
					uiClickBtn(c, "结束流程", buttonProps{Size: sizeSmall}, func() { w.OpenJobCloseModal(app.ID) })
				} else {
					uiClickBtn(c, "重新开启", buttonProps{Variant: buttonPrimary, Size: sizeSmall}, func() { w.OpenJobReopenModal(app.ID) })
				}
			})
		}).Wrap()

		stages := model.AllJobStages()
		curIdx := slices.Index(stages, app.Stage)
		uiRow(c.Key("job-stepper-"+app.ID), 4, func() {
			for i, st := range stages {
				isCur, isPast := i == curIdx, curIdx >= 0 && i < curIdx
				node := ui.ButtonBase(c.Key("stepper-"+string(st))).Padding(5, 10).Radius(tk.BorderRadiusSM).Gap(5).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("推进阶段至 " + st.Label())
				fg, fw := tk.TextTertiary, 400
				switch {
				case isCur && app.Lifecycle == model.JobLifecycleClosed && app.Outcome == model.JobOutcomeRejected:
					node.Background(tk.ErrorBg).Border(1, tk.Error)
					fg, fw = tk.Error, 600
				case isCur && (st == model.JobStageOffer || app.Outcome == model.JobOutcomeOfferAccepted):
					node.Background(tk.PrimaryBg).Border(1, tk.Success)
					fg, fw = tk.Success, 600
				case isCur:
					node.Background(tk.Primary).Border(1, tk.Primary)
					fg, fw = tk.BgContainer, 600
				case isPast:
					node.Background(tk.PrimaryBg).Border(1, tk.Primary.Alpha(0.35))
					fg, fw = tk.Primary, 500
				default:
					node.Background(tk.FillQuaternary).Border(1, tk.BorderSecondary)
				}
				node.TextColor(fg).Children(func() {
					if isPast {
						ui.Icon(c, iconCheck()).FontSize(11)
					}
					ui.Text(c, st.Label()).FontSize(12).FontWeight(fw).SingleLine()
				})
				if node.Clicked() && !isCur {
					w.ChangeJobStage(app.ID, st)
				}
				if i < len(stages)-1 {
					ui.Box(c.Key("step-conn-" + string(st))).Width(8).Height(2).Shrink(0).Background(pick(isPast, tk.Primary.Alpha(0.45), tk.BorderSecondary))
				}
			}
		}).Wrap().AlignSelf(ui.Stretch)

		if app.Lifecycle == model.JobLifecycleClosed {
			closedText := "流程已结束：调整阶段仅作记录更正，不会自动重新开启；若继续推进请点击「重新开启」。"
			if app.ClosedAt != nil {
				closedText = fmt.Sprintf("结束时间：%s · %s", app.ClosedAt.In(time.Local).Format("2006-01-02 15:04"), closedText)
			}
			ui.Text(c, closedText).FontSize(12).TextColor(tk.TextSecondary)
			onChanged(uiFieldTextArea(c.Key("detail-closure-reason"), tk, "结束原因", &w.editJobClosureReason, textAreaProps{Placeholder: "补充或编辑结束原因（重新开启后会保留在历史事件中）...", MinRows: 2, MaxRows: 4}, "详情结束原因"), func() { w.editJobReasonDirty = true; w.TouchJobDetailField() })
		}
	}).Padding(16).Radius(16).Background(tk.FillTertiary)
}

func (w *Workbench) renderJobMetadataSection(c *ui.Context, tk *uiTokens) {
	uiCol(c, 12, func() {
		ui.Text(c, "基本信息与备注").FontSize(15).FontWeight(600).TextColor(tk.Text)
		in := uiFieldInput(c.Key("detail-company"), tk, "公司名称 *", &w.editJobCompany, inputProps{Placeholder: "公司名称", Invalid: strings.TrimSpace(w.editJobCompany) == ""}, "详情公司名称")
		if w.jobDetailFocusFirst {
			in.Focus()
			w.jobDetailFocusFirst = false
		}
		onChanged(in, w.TouchJobDetailField)
		onChanged(uiFieldInput(c.Key("detail-position"), tk, "岗位名称 *", &w.editJobPosition, inputProps{Placeholder: "岗位名称", Invalid: strings.TrimSpace(w.editJobPosition) == ""}, "详情岗位名称"), w.TouchJobDetailField)
		uiFieldCols(c, tk, 12,
			uiFieldSpec{"投递日期 *", func() {
				prev := formatCalendarDate(w.editJobAppliedDate)
				uiDatePicker(c.Key("detail-applied-date"), &w.editJobAppliedDate, datePickerProps{Placeholder: "选择投递日期"}).Label("详情投递日期")
				if formatCalendarDate(w.editJobAppliedDate) != prev {
					w.TouchJobDetailField()
				}
			}},
			uiFieldSpec{"投递渠道", func() {
				onChanged(uiInput(c.Key("detail-channel"), &w.editJobChannel, inputProps{Placeholder: "官网 / 内推 / 招聘平台"}).Label("详情投递渠道"), w.TouchJobDetailField)
			}},
		)
		uiField(c, tk, "投递链接", func() {
			uiRow(c, 8, func() {
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					_, urlErr := model.ValidateJobURL(w.editJobURL)
					onChanged(uiInput(c.Key("detail-url"), &w.editJobURL, inputProps{Placeholder: "https://...", Invalid: urlErr != nil}).Label("详情投递链接"), w.TouchJobDetailField)
				})
				empty := strings.TrimSpace(w.editJobURL) == ""
				uiClickBtn(c, "复制链接", buttonProps{Size: sizeSmall, Disabled: empty}, func() { c.Services().WriteClipboard(strings.TrimSpace(w.editJobURL)) })
				uiClickBtn(c, "打开链接", buttonProps{Size: sizeSmall, Disabled: empty}, func() { w.OpenJobURL(w.editJobURL) })
			}).AlignSelf(ui.Stretch)
		})
		onChanged(uiFieldTextArea(c.Key("detail-notes"), tk, "通用备注", &w.editJobNotes, textAreaProps{Placeholder: "记录岗位详情、面试题目或谈薪信息（自动保存，不产生冗余时间线事件）...", MinRows: 3, MaxRows: 8}, "详情通用备注"), w.TouchJobDetailField)
	}).Padding(4, 0)
}

func formatTimelineSummary(ev model.JobApplicationEvent, app model.JobApplication) (string, string) {
	join := func(prefix, reason, note string) string {
		if reason != "" && note != "" {
			return prefix + reason + " · " + note
		}
		if reason != "" {
			return prefix + reason
		}
		return note
	}
	switch ev.EventType {
	case model.JobEventCreated:
		title := fmt.Sprintf("创建投递：%s / %s", app.CompanyName, app.PositionName)
		if ev.ToStage != "" {
			title += fmt.Sprintf("（初始阶段：%s）", ev.ToStage.Label())
		}
		return title, ev.Note
	case model.JobEventStageChanged:
		return fmt.Sprintf("%s → %s", ev.FromStage.Label(), ev.ToStage.Label()), ev.Note
	case model.JobEventStageBackfilled:
		return "补录阶段：" + ev.ToStage.Label(), ev.Note
	case model.JobEventClosed:
		title := "流程结束：" + ev.Outcome.Label()
		if ev.ToStage != "" {
			title += fmt.Sprintf("（结束阶段：%s）", ev.ToStage.Label())
		}
		return title, join("原因：", ev.Reason, ev.Note)
	case model.JobEventReopened:
		title := "重新开启流程"
		if ev.Outcome != "" {
			title += fmt.Sprintf("（原结果：%s）", ev.Outcome.Label())
		}
		return title, join("原原因：", ev.Reason, ev.Note)
	case model.JobEventNoteAdded:
		return "跟进备注", ev.Note
	default:
		return ev.EventType.Label(), ev.Note
	}
}

func timelineEventDot(c *ui.Context, tk *uiTokens, ev model.JobApplicationEvent) {
	dot := ui.Box(c).Size(10, 10).Radius(5).Margin(5, 0, 0, 0).Shrink(0)
	switch ev.EventType {
	case model.JobEventStageBackfilled:
		dot.Background(tk.BgElevated).Border(2, tk.Primary)
	case model.JobEventClosed:
		dot.Background(pick(ev.Outcome == model.JobOutcomeOfferAccepted, tk.Success, pick(ev.Outcome == model.JobOutcomeRejected, tk.Error, tk.Warning)))
	case model.JobEventReopened, model.JobEventCreated, model.JobEventStageChanged:
		dot.Background(pick(ev.EventType == model.JobEventReopened || ev.ToStage == model.JobStageOffer, tk.Success, tk.Primary))
	case model.JobEventNoteAdded:
		dot.Background(tk.Warning)
	default:
		dot.Background(tk.Border)
	}
}

func (w *Workbench) renderJobTimelineSection(c *ui.Context, tk *uiTokens, app model.JobApplication) {
	showBackfill := w.jobBackfillExpanded || w.jobBackfillErr != ""
	uiCol(c, 8, func() {
		uiRowBetween(c, 8, func() {
			uiRow(c, 8, func() {
				ui.Text(c, "流程时间线").FontSize(13).FontWeight(600).TextColor(tk.Text)
				uiTag(c, fmt.Sprintf("共 %d 条", len(w.detailJobEvents)), tagProps{Variant: tagOutlined, Size: sizeSmall})
			})
			uiRow(c, 6, func() {
				ordBtn := uiButton(c.Key("toggle-timeline-order"), "", buttonProps{Variant: buttonText, Size: sizeSmall}).AlignItems(ui.Center).Label("切换时间线排序")
				ordBtn.Children(func() {
					ui.Icon(c, iconArrowUpDown()).FontSize(12)
					ui.Text(c, pick(w.jobTimelineDesc, "排序：最新优先 ↓", "排序：时间正序 ↑")).SingleLine()
				})
				onClick(ordBtn, func() { w.jobTimelineDesc = !w.jobTimelineDesc })
				onClick(uiButton(c.Key("toggle-backfill-panel"), pick(showBackfill, "收起补录", "+ 补录历史节点"), buttonProps{Size: sizeSmall}).Label("切换补录历史节点"), func() { w.jobBackfillExpanded = !w.jobBackfillExpanded })
			})
		}).Wrap()

		uiAlertIf(w.jobNoteErr != "", c, w.jobNoteErr, alertProps{Type: alertError})
		uiRow(c, 6, func() {
			ui.Box(c).Grow(1).MinWidth(150).Children(func() {
				uiInput(c.Key("timeline-note-input"), &w.jobNoteInput, inputProps{Placeholder: "记录沟通结果或面试反馈...", Size: sizeSmall}).Label("时间线备注输入")
			})
			uiWidthBox(c, 128, func() {
				uiDatePicker(c.Key("timeline-note-date"), &w.jobNoteDate, datePickerProps{Size: sizeSmall}).Label("时间线备注日期")
			}).Shrink(0)
			uiClickBtn(c.Key("add-timeline-note"), "添加备注", buttonProps{Size: sizeSmall}, func() { w.AddJobTimelineNote(app.ID) })
		}).Wrap().AlignSelf(ui.Stretch)
		if showBackfill {
			uiCol(c.Key("backfill-panel"), 8, func() {
				uiRowBetween(c, 8, func() {
					ui.Text(c, "补录历史阶段事件").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
					ui.Text(c, "仅记录过去经历，不会更改当前阶段与流程状态").FontSize(11).TextColor(tk.TextTertiary)
				}).Wrap()
				uiAlertIf(w.jobBackfillErr != "", c, w.jobBackfillErr, alertProps{Type: alertError})
				uiRow(c, 8, func() {
					uiWidthBox(c, 130, func() {
						uiSelect(c.Key("backfill-stage"), &w.jobBackfillStage, selectProps{Options: jobCreateStageOptions, Size: sizeSmall}).Label("补录阶段")
					})
					uiWidthBox(c, 132, func() {
						uiDatePicker(c.Key("backfill-date"), &w.jobBackfillDate, datePickerProps{Size: sizeSmall}).Label("补录发生日期")
					})
					ui.Box(c).Grow(1).MinWidth(130).Children(func() {
						uiInput(c.Key("backfill-note"), &w.jobBackfillNote, inputProps{Placeholder: "可选说明...", Size: sizeSmall}).Label("补录说明")
					})
					uiClickBtn(c.Key("submit-backfill"), "补录历史事件", buttonProps{Size: sizeSmall}, func() { w.BackfillJobStageEvent(app.ID) })
				}).Wrap().AlignSelf(ui.Stretch)
			}).Padding(10).Radius(tk.BorderRadiusSM).Background(tk.FillQuaternary.Alpha(0.55)).Border(1, tk.BorderSecondary)
		}

		events := w.detailJobEvents
		uiCol(c.Key("timeline-events-list"), 0, func() {
			for i := range events {
				ev := events[pick(w.jobTimelineDesc, len(events)-1-i, i)]
				headline, sub := formatTimelineSummary(ev, app)
				ui.Row(c.Key("ev-" + ev.ID)).Gap(10).AlignItems(ui.Stretch).AlignSelf(ui.Stretch).Children(func() {
					ui.Column(c).Width(16).Shrink(0).AlignItems(ui.Center).Children(func() {
						timelineEventDot(c, tk, ev)
						if i < len(events)-1 {
							ui.Box(c).Width(2).Grow(1).MinHeight(16).Margin(3, 0, 0, 0).Background(tk.BorderSecondary)
						}
					})
					ui.Column(c).Grow(1).MinWidth(0).Padding(0, 0, 12, 0).Gap(4).Children(func() {
						uiRowBetween(c, 8, func() {
							uiRow(c, 8, func() {
								ui.Text(c, ev.OccurredAt.In(time.Local).Format("2006-01-02")).FontSize(12).TextColor(tk.TextTertiary).Shrink(0)
								ui.Text(c, headline).FontSize(13).FontWeight(500).TextColor(tk.Text)
								if ev.EventType == model.JobEventStageBackfilled {
									uiTag(c, "补录", tagProps{Size: sizeSmall, Variant: tagOutlined})
								}
							}).Grow(1).MinWidth(0).Wrap()
							uiRow(c, 2, func() {
								uiClickIcon(c.Key("edit-ev-"+ev.ID), iconPencil(), actionIconProps{Title: "编辑时间线备注 " + ev.ID}, func() { w.StartEditJobTimelineEvent(ev) })
								if ev.EventType != model.JobEventCreated {
									uiClickIcon(c.Key("del-ev-"+ev.ID), iconTrash2(), actionIconProps{Title: "删除时间线节点 " + ev.ID}, func() { w.DeleteJobTimelineEvent(app.ID, ev.ID) })
								}
							}).Shrink(0)
						})
						if w.editingJobEventID == ev.ID {
							uiRow(c, 6, func() {
								ui.Box(c).Grow(1).MinWidth(160).Children(func() {
									uiInput(c.Key("edit-ev-input-"+ev.ID), &w.editingJobEventNote, inputProps{Placeholder: "输入节点备注...", Size: sizeSmall}).Label("编辑事件备注输入")
								})
								uiClickBtn(c.Key("save-edit-ev-"+ev.ID), "保存备注", buttonProps{Variant: buttonPrimary, Size: sizeSmall}, func() { w.SaveJobTimelineEventNote(app.ID, ev.ID) })
								uiClickBtn(c.Key("cancel-edit-ev-"+ev.ID), "取消", buttonProps{Size: sizeSmall}, w.CancelEditJobTimelineEvent)
							}).Wrap().AlignSelf(ui.Stretch)
						} else if sub != "" {
							ui.Box(c).Padding(6, 10).Radius(tk.BorderRadiusSM).Background(tk.FillQuaternary.Alpha(0.45)).AlignSelf(ui.Stretch).Children(func() {
								ui.Text(c, sub).FontSize(12).TextColor(tk.TextSecondary)
							})
						}
					})
				})
			}
		}).Padding(4, 0, 0, 0)
	}).Padding(12).Radius(16).Background(tk.FillTertiary)
}

func (w *Workbench) renderJobCloseModal(c *ui.Context, tk *uiTokens) {
	uiModal(c.Key("job-close-modal"), &w.jobCloseOpen, modalProps{Title: "结束求职流程", Width: 480, OkText: "确认结束流程", CancelText: "取消"}, func() {
		curStage, outcome := w.currentStageForJob(w.jobCloseAppID), model.JobOutcome(w.jobCloseOutcome)
		uiCol(c, 12, func() {
			ui.Text(c, fmt.Sprintf("当前阶段为「%s」。结束流程会保留当前阶段并写入一条不可变历史事件。", curStage.Label())).FontSize(12).TextColor(tk.TextSecondary)
			uiAlertIf(w.jobCloseErr != "", c, w.jobCloseErr, alertProps{Type: alertError})
			uiFieldSelect(c.Key("close-outcome"), tk, "结束结果 *", &w.jobCloseOutcome, selectProps{Options: jobOutcomeFilterOptions[1:]}, "选择结束结果")
			if outcome.RequiresOfferStage() && curStage != model.JobStageOffer {
				uiAlert(c, "当前阶段尚未处于 Offer", alertProps{Type: alertWarning, Description: fmt.Sprintf("选择「%s」要求阶段为 Offer，请勾选确认后随结果一并提交。", outcome.Label())})
				ui.Checkbox(c, &w.jobCloseConfirmOffer, "确认同步将当前阶段调整为 Offer").Label("确认同步将当前阶段调整为 Offer")
			}
			uiFieldTextArea(c, tk, "结束原因（可选）", &w.jobCloseReason, textAreaProps{Placeholder: "记录失败复盘、放弃理由或薪资差异...", MinRows: 3, MaxRows: 6}, "输入结束原因")
		})
	}, w.SubmitJobCloseModal)
}

func (w *Workbench) renderJobReopenModal(c *ui.Context, tk *uiTokens) {
	uiModal(c.Key("job-reopen-modal"), &w.jobReopenOpen, modalProps{Title: "重新开启流程", Width: 440, OkText: "确认重新开启", CancelText: "取消"}, func() {
		uiFieldTextArea(c, tk, "重启备注（可选）", &w.jobReopenNote, textAreaProps{Placeholder: "例如：HR 捞起、转岗继续推进...", MinRows: 3, MaxRows: 5}, "输入重新开启备注")
	}, w.SubmitJobReopenModal)
}
