package frontend

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

type jobDetailMotionSnapshot struct {
	AppID        string
	Title        string
	StageLabel   string
	AppliedDate  string
	Channel      string
	Origin       jobRowAnchor
	HasOrigin    bool
	FromKeyboard bool
}

type jobDetailAnimState struct {
	initialized      bool
	activeID         string
	shown            bool
	closing          bool
	measured         bool
	measuredViewport ui.Rect
	progress         float32
	fade             float32
	panelRect        ui.Rect
	titleRect        ui.Rect
	snapshot         jobDetailMotionSnapshot
}

func (w *Workbench) buildJobDetailSnapshot(app model.JobApplication, origin jobRowAnchor, hasOrigin, fromKeyboard bool) jobDetailMotionSnapshot {
	snap := jobDetailMotionSnapshot{
		AppID:        app.ID,
		Origin:       origin,
		HasOrigin:    hasOrigin,
		FromKeyboard: fromKeyboard,
	}
	w.refreshJobDetailSnapshot(&snap, app)
	return snap
}

func (w *Workbench) refreshJobDetailSnapshot(snap *jobDetailMotionSnapshot, app model.JobApplication) {
	company := strings.TrimSpace(w.editJobCompany)
	if company == "" {
		company = app.CompanyName
	}
	position := strings.TrimSpace(w.editJobPosition)
	if position == "" {
		position = app.PositionName
	}
	snap.Title = fmt.Sprintf("%s · %s", company, position)
	snap.StageLabel = app.Stage.Label()
	snap.AppliedDate = app.AppliedDate
	snap.Channel = app.Channel
}

func (w *Workbench) consumeJobOpenOrigin(appID string) (jobRowAnchor, bool) {
	if w.pendingJobOrigin != nil && w.pendingJobOriginID == appID {
		a := *w.pendingJobOrigin
		w.pendingJobOrigin = nil
		w.pendingJobOriginID = ""
		if a.RowRect.W > 0 && a.RowRect.H > 0 {
			return a, true
		}
	}
	w.pendingJobOrigin = nil
	w.pendingJobOriginID = ""
	return w.jobRowAnchorFor(appID, NavJobAll)
}

func resolveJobDetailOrigin(snap jobDetailMotionSnapshot, toRect, viewport ui.Rect) (fromRect ui.Rect, fromRadius float32, hasRowOrigin bool) {
	if snap.HasOrigin && rectIntersects(snap.Origin.RowRect, viewport) {
		r := clampRectToViewport(snap.Origin.RowRect, viewport)
		rad := snap.Origin.Radius
		if rad <= 0 {
			rad = 16
		}
		return r, rad, true
	}
	// Fallback for command-palette opens or scrolled-out rows: subtle near-panel origin.
	w := max(toRect.W*0.94, 1)
	h := max(toRect.H*0.94, 1)
	x := toRect.X + (toRect.W-w)/2
	y := toRect.Y + (toRect.H-h)/2 + 16
	return ui.Rect{X: x, Y: y, W: w, H: h}, 20, false
}

func (w *Workbench) renderJobDetailModal(c *ui.Context, tk *uiTokens) {
	host := ui.Box(c.Key("job-detail-motion-host")).Absolute().Size(0, 0)
	st := ui.Local(host, "anim", func() jobDetailAnimState { return jobDetailAnimState{} })

	open := w.jobDetailModalOpen()
	reduceMotion := c.Preferences().ReduceMotion
	instant := c.Instant()
	firstMount := !st.initialized
	st.initialized = true

	if open {
		app := *w.detailJob
		if !st.shown {
			origin, hasOrigin := w.consumeJobOpenOrigin(app.ID)
			st.snapshot = w.buildJobDetailSnapshot(app, origin, hasOrigin, w.jobDetailOpenByKeyboard)
			w.jobDetailOpenByKeyboard = false
			st.activeID = app.ID
			st.shown = true
			st.closing = false
			if firstMount {
				st.measured = true
				host.Jump("job-progress", 1)
				host.Jump("job-fade", 1)
			} else {
				st.measured = instant || reduceMotion
				host.Jump("job-progress", 0)
				host.Jump("job-fade", 0)
			}
		} else if st.activeID != app.ID {
			origin, hasOrigin := w.consumeJobOpenOrigin(app.ID)
			st.snapshot = w.buildJobDetailSnapshot(app, origin, hasOrigin, w.jobDetailOpenByKeyboard)
			w.jobDetailOpenByKeyboard = false
			st.activeID = app.ID
			st.closing = false
			st.measured = instant || reduceMotion || (st.panelRect.W > 0 && st.panelRect.H > 0 && st.measuredViewport == w.windowBounds)
			host.Jump("job-progress", 0)
			if reduceMotion {
				host.Jump("job-fade", 0)
			}
		} else {
			if st.closing {
				st.closing = false
			}
			w.refreshJobDetailSnapshot(&st.snapshot, app)
			if liveOrigin, ok := w.jobRowAnchorFor(app.ID, NavJobAll); ok {
				st.snapshot.Origin = liveOrigin
				st.snapshot.HasOrigin = true
			}
		}
	} else {
		if !st.shown {
			w.jobDetailMorphingID = ""
			return
		}
		if !st.closing {
			st.closing = true
			stillVisible := isJobNavPage(w.navPage) && slices.ContainsFunc(w.filteredJobApps, func(a model.JobApplication) bool {
				return a.ID == st.activeID
			})
			if stillVisible {
				if liveOrigin, ok := w.jobRowAnchorFor(st.activeID, NavJobAll); ok {
					st.snapshot.Origin = liveOrigin
					st.snapshot.HasOrigin = true
				}
			} else {
				st.snapshot.HasOrigin = false
			}
		}
	}

	measuring := !st.closing && !st.measured && !instant && !reduceMotion

	target := float32(1)
	progressDur := taskDetailOpenDuration
	if st.snapshot.FromKeyboard {
		progressDur = taskDetailKeyboardOpenDuration
	}
	if st.closing {
		target = 0
		progressDur = taskDetailCloseDuration
	}

	var progress, fade float32
	if measuring {
		progress = host.Jump("job-progress", 0)
		fade = host.Jump("job-fade", 0)
	} else {
		progress = host.AnimateTo("job-progress", target, ui.Animation{
			Duration: progressDur,
			Ease:     softEase,
		})
		fadeDur := reducedMotionFadeDuration
		fadeEase := easeOut
		if !reduceMotion {
			fadeDur = progressDur
			fadeEase = softEase
		}
		fade = host.AnimateTo("job-fade", target, ui.Animation{
			Duration:  fadeDur,
			Ease:      fadeEase,
			NonMotion: true,
		})
	}
	st.progress = progress
	st.fade = fade

	if st.closing {
		done := (!reduceMotion && progress <= 0.001) || (reduceMotion && fade <= 0.001)
		if done {
			*st = jobDetailAnimState{initialized: true}
			w.jobDetailMorphingID = ""
			c.Invalidate()
			return
		}
	}

	animating := !reduceMotion && !instant && !measuring && ((st.closing && progress > 0.001) || (!st.closing && progress < 0.999))
	if animating && st.snapshot.HasOrigin && rectIntersects(st.snapshot.Origin.RowRect, w.windowBounds) {
		w.jobDetailMorphingID = st.activeID
	} else {
		w.jobDetailMorphingID = ""
	}

	if st.closing {
		w.renderClosingJobDetailOverlay(c, tk, st, progress, fade, reduceMotion)
		return
	}

	app := *w.detailJob
	var panelDismissed bool
	dialogOpen := true

	ui.DialogBase(c.Key("job-detail-dialog"), &dialogOpen, func(backdrop, panel ui.Element) {
		dimAlpha := progress
		if reduceMotion {
			dimAlpha = fade
		}
		if measuring {
			dimAlpha = 0
		}
		backdrop.Padding(16).Background(ui.RGBA(24, 24, 24, 0.24*dimAlpha))
		panel.Width(960).MaxWidthPercent(100).MaxHeightPercent(100).Radius(24).Clip().
			TextColor(tk.Text).FontSize(tk.FontSize).
			Label("投递详情弹窗")

		if !animating {
			if b := panel.Bounds(); b.W > 0 && b.H > 0 {
				st.panelRect = b
				st.measuredViewport = w.windowBounds
				if measuring {
					st.measured = true
					c.Invalidate()
				}
			} else if measuring {
				c.Invalidate()
			}
		}

		toRect := st.panelRect
		if toRect.W <= 0 || toRect.H <= 0 {
			vp := w.windowBounds
			if vp.W <= 0 || vp.H <= 0 {
				vp = ui.Rect{W: 1320, H: 840}
			}
			pw := min(float32(960), max(vp.W-32, 1))
			ph := min(float32(720), max(vp.H-32, 1))
			toRect = ui.Rect{X: vp.X + (vp.W-pw)/2, Y: vp.Y + (vp.H-ph)/2, W: pw, H: ph}
		}

		fromRect, fromRadius, hasRowOrigin := resolveJobDetailOrigin(st.snapshot, toRect, w.windowBounds)
		curRect := lerpRect(fromRect, toRect, progress)
		curRadius := lerpFloat(fromRadius, 24, progress)
		sx := max(curRect.W/max(toRect.W, 1), 0.01)
		sy := max(curRect.H/max(toRect.H, 1), 0.01)
		dx := curRect.X - toRect.X
		dy := curRect.Y - toRect.Y

		rowMetaAlpha := clampUnit(1 - progress/0.30)
		bodyAlpha := clampUnit((progress - 0.55) / 0.40)

		switch {
		case measuring:
			panel.Background(tk.BgElevated).Opacity(0)
		case reduceMotion:
			panel.Background(tk.BgElevated).Opacity(fade)
			tk.Elevate(panel, boxShadow)
		case animating:
			panel.Background(ui.Transparent).
				TransformOrigin(0, 0).Scale(sx, sy).Translate(dx, dy).Radius(curRadius)
			shellRect, shellRadius, shellStrength := curRect, curRadius, progress
			backdrop.Draw(func(p *ui.Painter, _ ui.Rect) {
				paintElevatedSurface(p, tk, shellRect, shellRadius, boxShadow, shellStrength)
			})
		default:
			panel.Background(tk.BgElevated)
			tk.Elevate(panel, boxShadow)
		}

		if panel.Dismissed() {
			panelDismissed = true
		}

		contentWrap := ui.Column(c.Key("job-detail-content-wrap")).FillWidth().MaxHeightPercent(100)
		if animating {
			contentWrap.TransformOrigin(0, 0).Scale(1/sx, 1/sy)
		}
		contentWrap.Children(func() {
			bodyCol := ui.Column(c.Key("job-detail-body-col")).FillWidth().MaxHeightPercent(100)
			if animating {
				bodyCol.Opacity(bodyAlpha)
			}
			bodyCol.Children(func() {
				// Modal Header Bar (18px bold, zero border noise)
				ui.Row(c).Padding(16, 24, 12, 24).Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).
					AlignSelf(ui.Stretch).Children(func() {
					ui.Row(c).Grow(1).MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Box(c).MinWidth(0).Shrink(1).Children(func() {
							headerTitle := ui.Text(c, fmt.Sprintf("%s · %s", app.CompanyName, app.PositionName)).
								FontSize(18).FontWeight(700).TextColor(tk.Text).SingleLine()
							if animating && hasRowOrigin {
								headerTitle.Opacity(0)
							}
							if !animating {
								if tb := headerTitle.Bounds(); tb.W > 0 && tb.H > 0 {
									st.titleRect = tb
								}
							}
						})
						ui.Box(c).Shrink(0).Children(func() {
							w.renderJobSaveStatusBadge(c)
						})
					})
					ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
						delBtn := uiButton(c, "移入回收站", buttonProps{
							Variant: buttonDefault,
							Size:    sizeSmall,
							Danger:  true,
						})
						if delBtn.Clicked() {
							w.DeleteJobApplication(app.ID)
						}
						if uiActionIcon(c, iconX(), actionIconProps{
							Title: "关闭投递详情",
						}).Clicked() {
							w.CloseJobDetail()
						}
					})
				})

				// Validation / Persistence Error Banner with Retry & Discard
				if w.jobSaveErr != "" && (w.jobSaveState == "validation_error" || w.jobSaveState == "error") {
					ui.Box(c).Padding(10, 22, 0, 22).AlignSelf(ui.Stretch).Children(func() {
						ui.Column(c).Gap(8).AlignSelf(ui.Stretch).Children(func() {
							alertType := alertError
							if w.jobSaveState == "validation_error" {
								alertType = alertWarning
							}
							uiAlert(c, w.jobSaveErr, alertProps{
								Type: alertType,
							})
							ui.Row(c).Gap(8).Justify(ui.End).AlignSelf(ui.Stretch).Children(func() {
								if w.jobSaveState == "error" {
									if uiButton(c, "重试保存", buttonProps{
										Variant: buttonPrimary,
										Size:    sizeSmall,
									}).Clicked() {
										_ = w.SaveSelectedJob()
									}
								}
								if uiButton(c, "放弃修改", buttonProps{
									Variant: buttonDefault,
									Size:    sizeSmall,
								}).Clicked() {
									w.DiscardJobChanges()
								}
							})
						})
					})
				}

				// Scrollable Detail Content Body: full-width workflow stepper + two-column details & timeline
				uiScrollArea(c, scrollAreaProps{Direction: scrollVertical}, func() {
					ui.Column(c).Padding(18, 22, 22, 22).Gap(16).AlignSelf(ui.Stretch).Children(func() {
						w.renderJobWorkflowSection(c, tk, app)
						ui.Row(c).Gap(20).AlignItems(ui.Start).AlignSelf(ui.Stretch).Wrap().Children(func() {
							ui.Column(c).Grow(1).Basis(360).MinWidth(300).Children(func() {
								w.renderJobMetadataSection(c, tk)
							})
							ui.Column(c).Grow(1).Basis(420).MinWidth(320).Children(func() {
								w.renderJobTimelineSection(c, tk, app)
							})
						})
					})
				}).Grow(1).MinHeight(0).MaxHeight(640).AlignSelf(ui.Stretch)
			})
			if animating && hasRowOrigin {
				renderJobDetailSharedLayers(c, tk, st.snapshot, fromRect, toRect, st.titleRect, progress, rowMetaAlpha)
			}
		})
	})

	if panelDismissed {
		w.CloseJobDetail()
		if !w.jobDetailModalOpen() {
			c.Invalidate()
		}
	}
}

func renderJobDetailSharedLayers(c *ui.Context, tk *uiTokens, snap jobDetailMotionSnapshot, fromRect, toRect, measuredTitle ui.Rect, progress, rowMetaAlpha float32) {
	// 1. Origin-only row metadata (stage + applied date) fades out in first 30% of progress.
	if rowMetaAlpha > 0.001 && (snap.StageLabel != "" || snap.AppliedDate != "") {
		metaRightX := max(fromRect.W-240, 200)
		metaY := max((fromRect.H-20)/2, 12)
		ui.Row(c.Key("job-morph-row-meta")).Absolute().Left(metaRightX).Top(metaY).Gap(16).
			AlignItems(ui.Center).Opacity(rowMetaAlpha).IgnoreInput(true).AccessHidden(true).Children(func() {
			if snap.StageLabel != "" {
				ui.Text(c, snap.StageLabel).FontSize(13).TextColor(tk.TextSecondary).SingleLine()
			}
			if snap.AppliedDate != "" {
				ui.Text(c, snap.AppliedDate).Font("monospace").FontSize(13).TextColor(tk.TextSecondary).SingleLine()
			}
		})
	}

	// 2. Single shared "Company · Position" title scaling directly from row font size to 18px header.
	if snap.Title == "" {
		return
	}
	fromTitle := snap.Origin.TitleRect
	if fromTitle.W <= 0 || fromTitle.H <= 0 {
		fromTitle = ui.Rect{X: fromRect.X + 60, Y: fromRect.Y + 18, W: max(fromRect.W-120, 80), H: 20}
	}
	toTitle := measuredTitle
	if toTitle.W <= 0 || toTitle.H <= 0 {
		toTitle = ui.Rect{X: toRect.X + 24, Y: toRect.Y + 18, W: max(toRect.W-200, 120), H: 24}
	}
	fromFont := snap.Origin.TitleFontSize
	if fromFont <= 0 {
		fromFont = 14
	}
	const toFont float32 = 18
	titleScale := lerpFloat(fromFont/toFont, 1, progress)
	tx := lerpFloat(fromTitle.X-fromRect.X, toTitle.X-toRect.X, progress)
	ty := lerpFloat(fromTitle.Y-fromRect.Y, toTitle.Y-toRect.Y, progress)
	titleW := max(lerpFloat(max(fromRect.W-tx-20, 120), max(toTitle.W, 240), progress), 120)

	ui.Text(c.Key("job-detail-shared-title"), snap.Title).
		Absolute().Left(0).Top(0).Width(titleW).
		FontSize(toFont).FontWeight(700).TextColor(tk.Text).SingleLine().
		TransformOrigin(0, 0).Scale(titleScale, titleScale).Translate(tx, ty).
		IgnoreInput(true).AccessHidden(true)
}

func (w *Workbench) renderClosingJobDetailOverlay(c *ui.Context, tk *uiTokens, st *jobDetailAnimState, progress, fade float32, reduceMotion bool) {
	toRect := st.panelRect
	if toRect.W <= 0 || toRect.H <= 0 {
		vp := w.windowBounds
		if vp.W <= 0 || vp.H <= 0 {
			vp = ui.Rect{W: 1320, H: 840}
		}
		pw := min(float32(960), max(vp.W-32, 1))
		ph := min(float32(720), max(vp.H-32, 1))
		toRect = ui.Rect{X: vp.X + (vp.W-pw)/2, Y: vp.Y + (vp.H-ph)/2, W: pw, H: ph}
	}

	dimAlpha := progress
	if reduceMotion {
		dimAlpha = fade
	}

	ui.Overlay(c, func() {
		back := ui.Box(c.Key("job-detail-closing-backdrop")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Background(ui.RGBA(24, 24, 24, 0.24*dimAlpha)).
			IgnoreInput(true).AccessHidden(true)

		if reduceMotion {
			back.Children(func() {
				shell := ui.Column(c.Key("job-detail-closing-panel")).Absolute().
					Left(toRect.X).Top(toRect.Y).Width(toRect.W).Height(toRect.H).
					Radius(24).Clip().Background(tk.BgElevated).Opacity(fade).
					IgnoreInput(true).AccessHidden(true)
				tk.Elevate(shell, boxShadow)
				shell.Children(func() {
					if st.snapshot.Title != "" {
						ui.Row(c).Padding(16, 24, 12, 24).Children(func() {
							ui.Text(c, st.snapshot.Title).FontSize(18).FontWeight(700).TextColor(tk.Text).SingleLine()
						})
					}
				})
			})
			return
		}

		fromRect, fromRadius, hasRowOrigin := resolveJobDetailOrigin(st.snapshot, toRect, w.windowBounds)
		curRect := lerpRect(fromRect, toRect, progress)
		curRadius := lerpFloat(fromRadius, 24, progress)
		sx := max(curRect.W/max(toRect.W, 1), 0.01)
		sy := max(curRect.H/max(toRect.H, 1), 0.01)
		dx := curRect.X - toRect.X
		dy := curRect.Y - toRect.Y
		rowMetaAlpha := clampUnit(1 - progress/0.30)

		shellRect, shellRadius, shellStrength := curRect, curRadius, progress
		back.Draw(func(p *ui.Painter, _ ui.Rect) {
			paintElevatedSurface(p, tk, shellRect, shellRadius, boxShadow, shellStrength)
		})

		back.Children(func() {
			shell := ui.Box(c.Key("job-detail-closing-shell")).Absolute().
				Left(toRect.X).Top(toRect.Y).Width(toRect.W).Height(toRect.H).
				Radius(curRadius).Clip().
				TransformOrigin(0, 0).Scale(sx, sy).Translate(dx, dy).
				IgnoreInput(true).AccessHidden(true)
			shell.Children(func() {
				wrap := ui.Box(c.Key("job-detail-closing-wrap")).Fill().
					TransformOrigin(0, 0).Scale(1/sx, 1/sy).
					IgnoreInput(true).AccessHidden(true)
				wrap.Children(func() {
					if hasRowOrigin {
						renderJobDetailSharedLayers(c, tk, st.snapshot, fromRect, toRect, st.titleRect, progress, rowMetaAlpha)
					} else if st.snapshot.Title != "" {
						bodyAlpha := clampUnit((progress - 0.35) / 0.55)
						ui.Row(c).Padding(16, 24, 12, 24).Opacity(bodyAlpha).Children(func() {
							ui.Text(c, st.snapshot.Title).FontSize(18).FontWeight(700).TextColor(tk.Text).SingleLine()
						})
					}
				})
			})
		})
	})
}

func (w *Workbench) renderJobSaveStatusBadge(c *ui.Context) {
	switch w.jobSaveState {
	case "saving":
		uiTag(c, "正在保存…", tagProps{Color: tagProcessing, Size: sizeSmall})
	case "validation_error":
		uiTag(c, "校验未通过", tagProps{Color: tagWarning, Size: sizeSmall})
	case "error":
		uiTag(c, "保存失败", tagProps{Color: tagError, Size: sizeSmall})
	default:
		label := "已自动保存"
		if !w.jobLastSavedAt.IsZero() {
			label = "已保存 " + w.jobLastSavedAt.In(time.Local).Format("15:04:05")
		}
		uiTag(c, label, tagProps{Color: tagSuccess, Variant: tagBorderless, Size: sizeSmall})
	}
}

func (w *Workbench) renderJobWorkflowSection(c *ui.Context, tk *uiTokens, app model.JobApplication) {
	ui.Column(c).Padding(16).Gap(12).Radius(16).Background(tk.FillTertiary).AlignSelf(ui.Stretch).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Justify(ui.SpaceBetween).Wrap().AlignSelf(ui.Stretch).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, "当前阶段").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
				stageOpts := make([]selectOption, 0, len(model.AllJobStages()))
				for _, st := range model.AllJobStages() {
					stageOpts = append(stageOpts, selectOption{Value: string(st), Label: st.Label()})
				}
				ui.Box(c).Width(155).Children(func() {
					stageVal := string(app.Stage)
					uiSelect(c.Key("detail-stage"), &stageVal, selectProps{
						Options: stageOpts,
						Size:    sizeSmall,
					}).Label("详情阶段")
					if stageVal != string(app.Stage) {
						w.ChangeJobStage(app.ID, model.JobStage(stageVal))
					}
				})
				if app.Lifecycle == model.JobLifecycleActive {
					uiTag(c, app.Lifecycle.Label(), tagProps{Color: tagProcessing, Size: sizeSmall})
				} else {
					uiTag(c, app.Lifecycle.Label(), tagProps{Color: tagGray, Size: sizeSmall})
					uiTag(c, app.Outcome.Label(), tagProps{Color: jobOutcomeTagColor(app.Outcome), Size: sizeSmall})
				}
			})

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if app.Lifecycle == model.JobLifecycleActive {
					rejBtn := uiButton(c, "标为未通过", buttonProps{
						Variant: buttonDefault,
						Size:    sizeSmall,
						Danger:  true,
					}).Label("快速标为未通过")
					if rejBtn.Clicked() {
						w.QuickCloseJobApplication(app.ID, model.JobOutcomeRejected)
					}
					closeBtn := uiButton(c, "结束流程", buttonProps{Variant: buttonDefault, Size: sizeSmall})
					if closeBtn.Clicked() {
						w.OpenJobCloseModal(app.ID)
					}
				} else {
					reopenBtn := uiButton(c, "重新开启", buttonProps{Variant: buttonPrimary, Size: sizeSmall})
					if reopenBtn.Clicked() {
						w.OpenJobReopenModal(app.ID)
					}
				}
			})
		})

		// Interactive Horizontal Stage Stepper
		w.renderJobStageStepper(c, tk, app)

		if app.Lifecycle == model.JobLifecycleClosed {
			closedText := "流程已结束：调整阶段仅作记录更正，不会自动重新开启；若继续推进请点击「重新开启」。"
			if app.ClosedAt != nil {
				closedText = fmt.Sprintf("结束时间：%s · %s", app.ClosedAt.In(time.Local).Format("2006-01-02 15:04"), closedText)
			}
			ui.Text(c, closedText).FontSize(12).TextColor(tk.TextSecondary)

			ui.Column(c).Gap(4).AlignSelf(ui.Stretch).Children(func() {
				ui.Text(c, "结束原因").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
				area := uiTextArea(c.Key("detail-closure-reason"), &w.editJobClosureReason, textAreaProps{
					Placeholder: "补充或编辑结束原因（重新开启后会保留在历史事件中）...",
					MinRows:     2,
					MaxRows:     4,
				})
				area.Label("详情结束原因")
				if area.Changed() {
					w.editJobReasonDirty = true
					w.TouchJobDetailField()
				}
			})
		}
	})
}

var stepperColorTransition = ui.ElementTransition{
	Duration: 180 * time.Millisecond,
	Ease:     softEase,
	Colors:   true,
}

func (w *Workbench) renderJobStageStepper(c *ui.Context, tk *uiTokens, app model.JobApplication) {
	stages := model.AllJobStages()
	currentIdx := -1
	for i, st := range stages {
		if st == app.Stage {
			currentIdx = i
			break
		}
	}

	pillBg, pillBorder := tk.Primary, tk.Primary
	switch {
	case app.Lifecycle == model.JobLifecycleClosed && app.Outcome == model.JobOutcomeRejected:
		pillBg, pillBorder = tk.ErrorBg, tk.Error
	case app.Stage == model.JobStageOffer || app.Outcome == model.JobOutcomeOfferAccepted:
		pillBg, pillBorder = tk.SuccessBg, tk.Success
	}

	track := ui.Row(c.Key("job-stepper-" + app.ID)).Gap(4).Wrap().AlignItems(ui.Center).AlignSelf(ui.Stretch)
	pillState := ui.Local(track, "elastic-pill", func() elasticPillState { return elasticPillState{} })
	pillSpec := elasticPillSpec{
		Background: pillBg,
		Border:     pillBorder,
		Radius:     tk.BorderRadiusSM,
	}
	useStaticPill := !pillState.initialized || c.Instant()
	var activeRect ui.Rect
	activeKey := ""

	track.Children(func() {
		for i, st := range stages {
			isCurrent := i == currentIdx
			isPast := currentIdx >= 0 && i < currentIdx
			node := ui.ButtonBase(c.Key("stepper-"+string(st))).Padding(5, 10).Radius(tk.BorderRadiusSM).
				Gap(5).AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Transition(stepperColorTransition).
				Label("推进阶段至 " + st.Label())

			fg := tk.TextTertiary
			fontWeight := 400
			switch {
			case isCurrent && app.Lifecycle == model.JobLifecycleClosed && app.Outcome == model.JobOutcomeRejected:
				node.Border(1, ui.Transparent)
				fg = tk.Error
				fontWeight = 600
			case isCurrent && (st == model.JobStageOffer || app.Outcome == model.JobOutcomeOfferAccepted):
				node.Border(1, ui.Transparent)
				fg = tk.Success
				fontWeight = 600
			case isCurrent:
				node.Border(1, ui.Transparent)
				fg = tk.BgContainer
				fontWeight = 600
			case isPast:
				if node.Hovered() {
					node.Background(tk.FillTertiary).Border(1, tk.Primary)
				} else {
					node.Background(tk.PrimaryFillQuaternary).Border(1, tk.Primary.Alpha(0.35))
				}
				fg = tk.Primary
				fontWeight = 500
			default:
				if node.Hovered() {
					node.Background(tk.FillTertiary).Border(1, tk.Border)
					fg = tk.TextSecondary
				} else {
					node.Background(tk.FillQuaternary).Border(1, tk.BorderSecondary)
				}
			}

			node.TextColor(fg)
			node.Children(func() {
				if isCurrent && useStaticPill {
					renderStaticFallbackPill(c, pillSpec)
				}
				if isPast {
					ui.Icon(c, iconCheck()).FontSize(11)
				}
				ui.Text(c, st.Label()).FontSize(12).FontWeight(fontWeight).SingleLine()
			})
			if isCurrent {
				activeKey = string(st)
				activeRect = node.Bounds()
			}
			if node.Clicked() && !isCurrent {
				w.ChangeJobStage(app.ID, st)
			}

			if i < len(stages)-1 {
				lineColor := tk.BorderSecondary
				if isPast {
					lineColor = tk.Primary.Alpha(0.45)
				}
				ui.Box(c.Key("step-conn-" + string(st))).Width(8).Height(2).Shrink(0).
					Background(lineColor).Transition(stepperColorTransition)
			}
		}
	})
	applyElasticPill(c, track, pillState, activeKey, activeRect, pillSpec)
}

func (w *Workbench) renderJobMetadataSection(c *ui.Context, tk *uiTokens) {
	ui.Column(c).Padding(4, 0).Gap(12).AlignSelf(ui.Stretch).Children(func() {
		ui.Text(c, "基本信息与备注").FontSize(15).FontWeight(600).TextColor(tk.Text)

		ui.Column(c).Gap(4).AlignSelf(ui.Stretch).Children(func() {
			ui.Text(c, "公司名称 *").FontSize(12).TextColor(tk.TextSecondary)
			in := uiInput(c.Key("detail-company"), &w.editJobCompany, inputProps{
				Placeholder: "公司名称",
				Invalid:     strings.TrimSpace(w.editJobCompany) == "",
			})
			in.Label("详情公司名称")
			if w.jobDetailFocusFirst {
				in.Focus()
				w.jobDetailFocusFirst = false
			}
			if in.Changed() {
				w.TouchJobDetailField()
			}
		})

		ui.Column(c).Gap(4).AlignSelf(ui.Stretch).Children(func() {
			ui.Text(c, "岗位名称 *").FontSize(12).TextColor(tk.TextSecondary)
			in := uiInput(c.Key("detail-position"), &w.editJobPosition, inputProps{
				Placeholder: "岗位名称",
				Invalid:     strings.TrimSpace(w.editJobPosition) == "",
			})
			in.Label("详情岗位名称")
			if in.Changed() {
				w.TouchJobDetailField()
			}
		})

		ui.Row(c).Gap(12).AlignSelf(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, "投递日期 *").FontSize(12).TextColor(tk.TextSecondary)
				prev := formatCalendarDate(w.editJobAppliedDate)
				dp := uiDatePicker(c.Key("detail-applied-date"), &w.editJobAppliedDate, datePickerProps{
					Placeholder: "选择投递日期",
				})
				dp.Label("详情投递日期")
				if formatCalendarDate(w.editJobAppliedDate) != prev {
					w.TouchJobDetailField()
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, "投递渠道").FontSize(12).TextColor(tk.TextSecondary)
				in := uiInput(c.Key("detail-channel"), &w.editJobChannel, inputProps{
					Placeholder: "官网 / 内推 / 招聘平台",
				})
				in.Label("详情投递渠道")
				if in.Changed() {
					w.TouchJobDetailField()
				}
			})
		})

		ui.Column(c).Gap(4).AlignSelf(ui.Stretch).Children(func() {
			ui.Text(c, "投递链接").FontSize(12).TextColor(tk.TextSecondary)
			ui.Row(c).Gap(8).AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					_, urlErr := model.ValidateJobURL(w.editJobURL)
					in := uiInput(c.Key("detail-url"), &w.editJobURL, inputProps{
						Placeholder: "https://...",
						Invalid:     urlErr != nil,
					})
					in.Label("详情投递链接")
					if in.Changed() {
						w.TouchJobDetailField()
					}
				})
				copyBtn := uiButton(c, "复制链接", buttonProps{Variant: buttonDefault, Size: sizeSmall})
				if strings.TrimSpace(w.editJobURL) == "" {
					copyBtn.Disabled(true)
				} else if copyBtn.Clicked() {
					c.Services().WriteClipboard(strings.TrimSpace(w.editJobURL))
				}
				openBtn := uiButton(c, "打开链接", buttonProps{Variant: buttonDefault, Size: sizeSmall})
				if strings.TrimSpace(w.editJobURL) == "" {
					openBtn.Disabled(true)
				} else if openBtn.Clicked() {
					w.OpenJobURL(w.editJobURL)
				}
			})
		})

		ui.Column(c).Gap(4).AlignSelf(ui.Stretch).Children(func() {
			ui.Text(c, "通用备注").FontSize(12).TextColor(tk.TextSecondary)
			area := uiTextArea(c.Key("detail-notes"), &w.editJobNotes, textAreaProps{
				Placeholder: "记录岗位详情、面试题目或谈薪信息（自动保存，不产生冗余时间线事件）...",
				MinRows:     3,
				MaxRows:     8,
			})
			area.Label("详情通用备注")
			if area.Changed() {
				w.TouchJobDetailField()
			}
		})
	})
}

func formatTimelineSummary(ev model.JobApplicationEvent, app model.JobApplication) (string, string) {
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
		return fmt.Sprintf("补录阶段：%s", ev.ToStage.Label()), ev.Note
	case model.JobEventClosed:
		title := fmt.Sprintf("流程结束：%s", ev.Outcome.Label())
		if ev.ToStage != "" {
			title += fmt.Sprintf("（结束阶段：%s）", ev.ToStage.Label())
		}
		var parts []string
		if ev.Reason != "" {
			parts = append(parts, "原因："+ev.Reason)
		}
		if ev.Note != "" {
			parts = append(parts, ev.Note)
		}
		return title, strings.Join(parts, " · ")
	case model.JobEventReopened:
		title := "重新开启流程"
		if ev.Outcome != "" {
			title += fmt.Sprintf("（原结果：%s）", ev.Outcome.Label())
		}
		var parts []string
		if ev.Reason != "" {
			parts = append(parts, "原原因："+ev.Reason)
		}
		if ev.Note != "" {
			parts = append(parts, ev.Note)
		}
		return title, strings.Join(parts, " · ")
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
		switch ev.Outcome {
		case model.JobOutcomeOfferAccepted:
			dot.Background(tk.Success)
		case model.JobOutcomeRejected:
			dot.Background(tk.Error)
		default:
			dot.Background(tk.Warning)
		}
	case model.JobEventReopened, model.JobEventCreated, model.JobEventStageChanged:
		if ev.EventType == model.JobEventReopened || ev.ToStage == model.JobStageOffer {
			dot.Background(tk.Success)
		} else {
			dot.Background(tk.Primary)
		}
	case model.JobEventNoteAdded:
		dot.Background(tk.Warning)
	default:
		dot.Background(tk.Border)
	}
}

func canDeleteTimelineEvent(ev model.JobApplicationEvent) bool {
	return ev.EventType != model.JobEventCreated
}

func (w *Workbench) renderJobTimelineSection(c *ui.Context, tk *uiTokens, app model.JobApplication) {
	showBackfill := w.jobBackfillExpanded || w.jobBackfillErr != ""
	ui.Column(c).Padding(12).Gap(8).Radius(16).Background(tk.FillTertiary).AlignSelf(ui.Stretch).Children(func() {
		// Timeline Header & Toolbar (Sort Order + Collapsible Backfill)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Wrap().AlignSelf(ui.Stretch).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "流程时间线").FontSize(13).FontWeight(600).TextColor(tk.Text)
				uiTag(c, fmt.Sprintf("共 %d 条", len(w.detailJobEvents)), tagProps{
					Variant: tagOutlined,
					Size:    sizeSmall,
				})
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				orderLabel := "排序：最新优先 ↓"
				if !w.jobTimelineDesc {
					orderLabel = "排序：时间正序 ↑"
				}
				orderBtn := uiButton(c.Key("toggle-timeline-order"), "", buttonProps{
					Variant: buttonText,
					Size:    sizeSmall,
				}).AlignItems(ui.Center).Label("切换时间线排序")
				orderBtn.Children(func() {
					ui.Icon(c, iconArrowUpDown()).FontSize(12)
					ui.Text(c, orderLabel).SingleLine()
				})
				if orderBtn.Clicked() {
					w.jobTimelineDesc = !w.jobTimelineDesc
				}

				backfillLabel := "+ 补录历史节点"
				if showBackfill {
					backfillLabel = "收起补录"
				}
				backfillBtn := uiButton(c.Key("toggle-backfill-panel"), backfillLabel, buttonProps{
					Variant: buttonDefault,
					Size:    sizeSmall,
				}).Label("切换补录历史节点")
				if backfillBtn.Clicked() {
					w.jobBackfillExpanded = !w.jobBackfillExpanded
				}
			})
		})

		// Compact Top Quick-Note Bar
		ui.Column(c).Gap(6).AlignSelf(ui.Stretch).Children(func() {
			if w.jobNoteErr != "" {
				uiAlert(c, w.jobNoteErr, alertProps{Type: alertError})
			}
			ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
				ui.Box(c).Grow(1).MinWidth(150).Children(func() {
					uiInput(c.Key("timeline-note-input"), &w.jobNoteInput, inputProps{
						Placeholder: "记录沟通结果或面试反馈...",
						Size:        sizeSmall,
						Variant:     inputElevated,
					}).Label("时间线备注输入")
				})
				ui.Box(c).Width(128).Shrink(0).Children(func() {
					uiDatePicker(c.Key("timeline-note-date"), &w.jobNoteDate, datePickerProps{
						Size: sizeSmall,
					}).Label("时间线备注日期")
				})
				if uiButton(c.Key("add-timeline-note"), "添加备注", buttonProps{
					Variant: buttonDefault,
					Size:    sizeSmall,
				}).Clicked() {
					w.AddJobTimelineNote(app.ID)
				}
			})
		})

		// Collapsible Backfill Historical Stage Form (never overwrites current stage or lifecycle)
		reduceMotion := c.Preferences().ReduceMotion
		if showBackfill {
			ui.Column(c.Key("backfill-panel")).Padding(10).Gap(8).Radius(tk.BorderRadiusSM).Background(tk.FillQuaternary.Alpha(0.55)).
				Border(1, tk.BorderSecondary).AlignSelf(ui.Stretch).
				Transition(collapsiblePanelTransition(reduceMotion)).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Wrap().AlignSelf(ui.Stretch).Children(func() {
					ui.Text(c, "补录历史阶段事件").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
					ui.Text(c, "仅记录过去经历，不会更改当前阶段与流程状态").FontSize(11).TextColor(tk.TextTertiary)
				})
				if w.jobBackfillErr != "" {
					uiAlert(c, w.jobBackfillErr, alertProps{Type: alertError})
				}
				stageOpts := make([]selectOption, 0, len(model.AllJobStages()))
				for _, st := range model.AllJobStages() {
					stageOpts = append(stageOpts, selectOption{Value: string(st), Label: st.Label()})
				}
				ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
					ui.Box(c).Width(130).Children(func() {
						uiSelect(c.Key("backfill-stage"), &w.jobBackfillStage, selectProps{
							Options: stageOpts,
							Size:    sizeSmall,
						}).Label("补录阶段")
					})
					ui.Box(c).Width(132).Children(func() {
						uiDatePicker(c.Key("backfill-date"), &w.jobBackfillDate, datePickerProps{
							Size: sizeSmall,
						}).Label("补录发生日期")
					})
					ui.Box(c).Grow(1).MinWidth(130).Children(func() {
						uiInput(c.Key("backfill-note"), &w.jobBackfillNote, inputProps{
							Placeholder: "可选说明...",
							Size:        sizeSmall,
						}).Label("补录说明")
					})
					if uiButton(c.Key("submit-backfill"), "补录历史事件", buttonProps{
						Variant: buttonDefault,
						Size:    sizeSmall,
					}).Clicked() {
						w.BackfillJobStageEvent(app.ID)
					}
				})
			})
		}

		// Keep this frame on one slice when a row action replaces the timeline.
		events := w.detailJobEvents
		evRowTrans := listRowTransition(reduceMotion)
		ui.Column(c.Key("timeline-events-list")).Gap(0).Padding(4, 0, 0, 0).AlignSelf(ui.Stretch).
			Transition(listShiftTransition(reduceMotion)).Children(func() {
			for i := range events {
				index := i
				if w.jobTimelineDesc {
					index = len(events) - 1 - i
				}
				ev := events[index]
				isLast := i == len(events)-1
				headline, sub := formatTimelineSummary(ev, app)
				ui.Row(c.Key("ev-" + ev.ID)).Gap(10).AlignItems(ui.Stretch).AlignSelf(ui.Stretch).
					Transition(evRowTrans).Children(func() {
					// Left Rail: semantic dot + vertical connector line
					ui.Column(c).Width(16).Shrink(0).AlignItems(ui.Center).Children(func() {
						timelineEventDot(c, tk, ev)
						if !isLast {
							ui.Box(c).Width(2).Grow(1).MinHeight(16).Margin(3, 0, 0, 0).Background(tk.BorderSecondary)
						}
					})

					// Right Rail: compact node header + editable note/detail box
					ui.Column(c).Grow(1).MinWidth(0).Padding(0, 0, 12, 0).Gap(4).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
							ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
								ui.Text(c, ev.OccurredAt.In(time.Local).Format("2006-01-02")).
									FontSize(12).TextColor(tk.TextTertiary).Shrink(0)
								ui.Text(c, headline).FontSize(13).FontWeight(500).TextColor(tk.Text)
								if ev.EventType == model.JobEventStageBackfilled {
									uiTag(c, "补录", tagProps{Size: sizeSmall, Variant: tagOutlined})
								}
							})

							ui.Row(c).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
								if uiActionIcon(c.Key("edit-ev-"+ev.ID), iconPencil(), actionIconProps{
									Title: "编辑时间线备注 " + ev.ID,
								}).Clicked() {
									w.StartEditJobTimelineEvent(ev)
								}
								if canDeleteTimelineEvent(ev) {
									if uiActionIcon(c.Key("del-ev-"+ev.ID), iconTrash2(), actionIconProps{
										Title: "删除时间线节点 " + ev.ID,
									}).Clicked() {
										w.DeleteJobTimelineEvent(app.ID, ev.ID)
									}
								}
							})
						})

						if w.editingJobEventID == ev.ID {
							ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
								ui.Box(c).Grow(1).MinWidth(160).Children(func() {
									uiInput(c.Key("edit-ev-input-"+ev.ID), &w.editingJobEventNote, inputProps{
										Placeholder: "输入节点备注...",
										Size:        sizeSmall,
									}).Label("编辑事件备注输入")
								})
								if uiButton(c.Key("save-edit-ev-"+ev.ID), "保存备注", buttonProps{
									Variant: buttonPrimary,
									Size:    sizeSmall,
								}).Clicked() {
									w.SaveJobTimelineEventNote(app.ID, ev.ID)
								}
								if uiButton(c.Key("cancel-edit-ev-"+ev.ID), "取消", buttonProps{
									Variant: buttonDefault,
									Size:    sizeSmall,
								}).Clicked() {
									w.CancelEditJobTimelineEvent()
								}
							})
						} else if sub != "" {
							ui.Box(c).Padding(6, 10).Radius(tk.BorderRadiusSM).Background(tk.FillQuaternary.Alpha(0.45)).AlignSelf(ui.Stretch).Children(func() {
								ui.Text(c, sub).FontSize(12).TextColor(tk.TextSecondary)
							})
						}
					})
				})
			}
		})
	})
}

func (w *Workbench) renderJobCloseModal(c *ui.Context, tk *uiTokens) {
	m := modalTransition()
	reduceMotion := c.Preferences().ReduceMotion
	dialogPresent(c.Key("job-close-modal"), &w.jobCloseOpen, motionOfDialog(m), func(backdrop, panel ui.Element, shown, dim float32, closing bool) {
		currentStage := w.currentStageForJob(w.jobCloseAppID)
		outcome := model.JobOutcome(w.jobCloseOutcome)
		needsOfferConfirm := outcome.RequiresOfferStage() && currentStage != model.JobStageOffer

		backdrop.Padding(32, 24).Background(ui.RGBA(24, 24, 24, 0.24*dim))
		from := m.Enter.Scale
		if closing {
			from = m.Exit.Scale
		}
		panel.Width(480).MaxWidthPercent(100).Radius(24).Clip().
			Background(tk.BgElevated).TextColor(tk.Text).FontSize(tk.FontSize).
			Label("结束流程弹窗")
		applyDialogPanelMotion(panel, reduceMotion, closing, shown, dim, from, 0, 0)
		tk.Elevate(panel, boxShadow)

		ui.Column(c).FillWidth().Padding(24).Gap(16).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
				ui.Text(c, "结束求职流程").FontSize(18).FontWeight(700).TextColor(tk.Text)
				if uiActionIcon(c, iconX(), actionIconProps{Title: "关闭结束流程弹窗"}).Clicked() && !closing {
					w.jobCloseOpen = false
				}
			})

			ui.Text(c, fmt.Sprintf("当前阶段为「%s」。结束流程会保留当前阶段并写入一条不可变历史事件。", currentStage.Label())).
				FontSize(12).TextColor(tk.TextSecondary)

			if w.jobCloseErr != "" {
				uiAlert(c, w.jobCloseErr, alertProps{Type: alertError})
			}

			ui.Column(c).Gap(4).AlignSelf(ui.Stretch).Children(func() {
				ui.Text(c, "结束结果 *").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
				opts := make([]selectOption, 0, len(model.AllJobOutcomes()))
				for _, o := range model.AllJobOutcomes() {
					opts = append(opts, selectOption{Value: string(o), Label: o.Label()})
				}
				uiSelect(c.Key("close-outcome"), &w.jobCloseOutcome, selectProps{
					Options: opts,
				}).Label("选择结束结果")
			})

			if needsOfferConfirm {
				uiAlert(c, "当前阶段尚未处于 Offer", alertProps{
					Type:        alertWarning,
					Description: fmt.Sprintf("选择「%s」要求阶段为 Offer，请勾选确认后随结果一并提交。", outcome.Label()),
				})
				uiCheckbox(c, &w.jobCloseConfirmOffer, "确认同步将当前阶段调整为 Offer").
					Label("确认同步将当前阶段调整为 Offer")
			}

			ui.Column(c).Gap(4).AlignSelf(ui.Stretch).Children(func() {
				ui.Text(c, "结束原因（可选）").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
				uiTextArea(c, &w.jobCloseReason, textAreaProps{
					Placeholder: "记录失败复盘、放弃理由或薪资差异...",
					MinRows:     3,
					MaxRows:     6,
				}).Label("输入结束原因")
			})

			ui.Row(c).Gap(10).Justify(ui.End).AlignSelf(ui.Stretch).Children(func() {
				if uiButton(c, "取消", buttonProps{Variant: buttonDefault}).Clicked() && !closing {
					w.jobCloseOpen = false
				}
				confirmBtn := uiButton(c, "确认结束流程", buttonProps{Variant: buttonPrimary}).Disabled(closing)
				if confirmBtn.Clicked() && !closing {
					w.SubmitJobCloseModal()
				}
			})
		})
	})
}

func (w *Workbench) renderJobReopenModal(c *ui.Context, tk *uiTokens) {
	m := modalTransition()
	reduceMotion := c.Preferences().ReduceMotion
	dialogPresent(c.Key("job-reopen-modal"), &w.jobReopenOpen, motionOfDialog(m), func(backdrop, panel ui.Element, shown, dim float32, closing bool) {
		backdrop.Padding(32, 24).Background(ui.RGBA(24, 24, 24, 0.24*dim))
		from := m.Enter.Scale
		if closing {
			from = m.Exit.Scale
		}
		panel.Width(440).MaxWidthPercent(100).Radius(24).Clip().
			Background(tk.BgElevated).TextColor(tk.Text).FontSize(tk.FontSize).
			Label("重新开启流程弹窗")
		applyDialogPanelMotion(panel, reduceMotion, closing, shown, dim, from, 0, 0)
		tk.Elevate(panel, boxShadow)

		ui.Column(c).FillWidth().Padding(24).Gap(16).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
				ui.Text(c, "重新开启流程").FontSize(18).FontWeight(700).TextColor(tk.Text)
				if uiActionIcon(c, iconX(), actionIconProps{Title: "关闭重新开启弹窗"}).Clicked() && !closing {
					w.jobReopenOpen = false
				}
			})

			ui.Column(c).Gap(6).AlignSelf(ui.Stretch).Children(func() {
				ui.Text(c, "重启备注（可选）").FontSize(14).FontWeight(500).TextColor(tk.TextSecondary)
				uiTextArea(c.Key("reopen-note"), &w.jobReopenNote, textAreaProps{
					Placeholder: "例如：HR 捞起、转岗继续推进...",
					MinRows:     3,
					MaxRows:     5,
				}).Label("输入重新开启备注")
			})

			ui.Row(c).Gap(12).Justify(ui.End).AlignSelf(ui.Stretch).Children(func() {
				if uiButton(c, "取消", buttonProps{Variant: buttonDefault}).Clicked() && !closing {
					w.jobReopenOpen = false
				}
				if uiButton(c, "确认重新开启", buttonProps{Variant: buttonPrimary}).Disabled(closing).Clicked() && !closing {
					w.SubmitJobReopenModal()
				}
			})
		})
	})
}
