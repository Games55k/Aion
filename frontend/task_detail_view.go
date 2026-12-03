package frontend

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

var markdownTools = []struct {
	Key     string
	Label   string
	Snippet string
}{
	{Key: "h1", Label: "H1", Snippet: "# 一级标题\n"},
	{Key: "h2", Label: "H2", Snippet: "## 二级标题\n"},
	{Key: "bold", Label: "粗体", Snippet: "**粗体文本**"},
	{Key: "italic", Label: "斜体", Snippet: "*斜体文本*"},
	{Key: "list", Label: "列表", Snippet: "- 列表项\n"},
	{Key: "todo", Label: "待办", Snippet: "- [ ] 待办事项\n"},
	{Key: "code", Label: "代码", Snippet: "`inline_code`"},
	{Key: "codeblock", Label: "代码块", Snippet: "```go\n// 代码示例\n```\n"},
	{Key: "quote", Label: "引用", Snippet: "> 引用说明\n"},
	{Key: "link", Label: "链接", Snippet: "[链接文字](https://example.com)"},
}

type taskDetailMotionSnapshot struct {
	TaskID        string
	Title         string
	Priority      model.Priority
	DueDate       string
	Tags          []string
	SubtaskDone   int
	SubtaskTotal  int
	AttachmentCnt int
	Done          bool
	Origin        taskCardAnchor
	HasOrigin     bool
	FromKeyboard  bool
}

type taskDetailAnimState struct {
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
	snapshot         taskDetailMotionSnapshot
}

func lerpFloat(a, b, t float32) float32 { return a + (b-a)*t }

func clampUnit(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func rectIntersects(a, b ui.Rect) bool {
	if a.W <= 0 || a.H <= 0 {
		return false
	}
	if b.W <= 0 || b.H <= 0 {
		return true
	}
	return a.X+a.W > b.X && a.X < b.X+b.W && a.Y+a.H > b.Y && a.Y < b.Y+b.H
}

func clampRectToViewport(r, vp ui.Rect) ui.Rect {
	if vp.W <= 0 || vp.H <= 0 {
		return r
	}
	x0 := max(r.X, vp.X)
	y0 := max(r.Y, vp.Y)
	x1 := min(r.X+r.W, vp.X+vp.W)
	y1 := min(r.Y+r.H, vp.Y+vp.H)
	if x1 <= x0 || y1 <= y0 {
		return r
	}
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func (w *Workbench) buildTaskDetailSnapshot(t model.Task, origin taskCardAnchor, hasOrigin, fromKeyboard bool) taskDetailMotionSnapshot {
	snap := taskDetailMotionSnapshot{
		TaskID:       t.ID,
		Origin:       origin,
		HasOrigin:    hasOrigin,
		FromKeyboard: fromKeyboard,
	}
	w.refreshTaskDetailSnapshot(&snap, t)
	return snap
}

func (w *Workbench) refreshTaskDetailSnapshot(snap *taskDetailMotionSnapshot, t model.Task) {
	title := strings.TrimSpace(w.editTitle)
	if title == "" {
		title = t.Title
	}
	snap.Title = title
	snap.Priority = t.Priority
	if p := model.Priority(w.editPriority); p != "" {
		snap.Priority = p
	}
	snap.Done = t.Status == model.Done || w.editStatus == string(model.Done)
	snap.DueDate = strings.TrimSpace(t.DueDate)
	if !w.editDueDate.IsZero() {
		snap.DueDate = w.editDueDate.Format("2006-01-02")
	}
	if len(w.editTags) > 0 {
		snap.Tags = slices.Clone(w.editTags)
	} else {
		snap.Tags = slices.Clone(t.Tags)
	}
	subtasks := w.editSubtasks
	if len(subtasks) == 0 {
		subtasks = t.Subtasks
	}
	done := 0
	for _, s := range subtasks {
		if s.Done {
			done++
		}
	}
	snap.SubtaskDone = done
	snap.SubtaskTotal = len(subtasks)
	snap.AttachmentCnt = len(w.detailAttachments)
	if snap.AttachmentCnt == 0 {
		snap.AttachmentCnt = len(w.taskAttachments[t.ID])
	}
}

func (w *Workbench) consumeTaskOpenOrigin(taskID string) (taskCardAnchor, bool) {
	if w.pendingTaskOrigin != nil && w.pendingTaskOriginID == taskID {
		a := *w.pendingTaskOrigin
		w.pendingTaskOrigin = nil
		w.pendingTaskOriginID = ""
		if a.CardRect.W > 0 && a.CardRect.H > 0 {
			return a, true
		}
	}
	w.pendingTaskOrigin = nil
	w.pendingTaskOriginID = ""
	return w.taskCardAnchorFor(taskID, NavProjectBoard)
}

func resolveTaskDetailOrigin(snap taskDetailMotionSnapshot, toRect, viewport ui.Rect) (fromRect ui.Rect, fromRadius float32, hasCardOrigin bool) {
	if snap.HasOrigin && rectIntersects(snap.Origin.CardRect, viewport) {
		r := clampRectToViewport(snap.Origin.CardRect, viewport)
		rad := snap.Origin.Radius
		if rad <= 0 {
			rad = 16
		}
		return r, rad, true
	}
	// Fallback when opened from command palette or scrolled off-screen: subtle near-panel origin.
	w := max(toRect.W*0.94, 1)
	h := max(toRect.H*0.96, 1)
	x := toRect.X + (toRect.W - w) + 20
	if viewport.W > 0 && x+w > viewport.X+viewport.W {
		x = max(viewport.X, viewport.X+viewport.W-w)
	}
	y := toRect.Y + (toRect.H-h)/2
	return ui.Rect{X: x, Y: y, W: w, H: h}, 20, false
}

func (w *Workbench) renderTaskDetailModal(c *ui.Context, tk *uiTokens) {
	host := ui.Box(c.Key("task-detail-motion-host")).Absolute().Size(0, 0)
	st := ui.Local(host, "anim", func() taskDetailAnimState { return taskDetailAnimState{} })

	open := w.detailModalOpen()
	reduceMotion := c.Preferences().ReduceMotion
	instant := c.Instant()
	firstMount := !st.initialized
	st.initialized = true

	if open {
		t := *w.detailTask
		if !st.shown {
			origin, hasOrigin := w.consumeTaskOpenOrigin(t.ID)
			st.snapshot = w.buildTaskDetailSnapshot(t, origin, hasOrigin, w.taskDetailOpenByKeyboard)
			w.taskDetailOpenByKeyboard = false
			st.activeID = t.ID
			st.shown = true
			st.closing = false
			if firstMount {
				// Modal was already open before the view first mounted; settle immediately.
				st.measured = true
				host.Jump("detail-progress", 1)
				host.Jump("detail-fade", 1)
			} else {
				st.measured = instant || reduceMotion
				host.Jump("detail-progress", 0)
				host.Jump("detail-fade", 0)
			}
		} else if st.activeID != t.ID {
			origin, hasOrigin := w.consumeTaskOpenOrigin(t.ID)
			st.snapshot = w.buildTaskDetailSnapshot(t, origin, hasOrigin, w.taskDetailOpenByKeyboard)
			w.taskDetailOpenByKeyboard = false
			st.activeID = t.ID
			st.closing = false
			st.measured = instant || reduceMotion || (st.panelRect.W > 0 && st.panelRect.H > 0 && st.measuredViewport == w.windowBounds)
			host.Jump("detail-progress", 0)
			if reduceMotion {
				host.Jump("detail-fade", 0)
			}
		} else {
			if st.closing {
				// Interrupt closing mid-flight: reverse smoothly from current progress.
				st.closing = false
			}
			w.refreshTaskDetailSnapshot(&st.snapshot, t)
			if liveOrigin, ok := w.taskCardAnchorFor(t.ID, NavProjectBoard); ok {
				st.snapshot.Origin = liveOrigin
				st.snapshot.HasOrigin = true
			}
		}
	} else {
		if !st.shown {
			w.taskDetailMorphingID = ""
			return
		}
		if !st.closing {
			st.closing = true
			stillVisible := w.navPage == NavProjectBoard && slices.ContainsFunc(w.filteredTasks, func(t model.Task) bool {
				return t.ID == st.activeID
			})
			if stillVisible {
				if liveOrigin, ok := w.taskCardAnchorFor(st.activeID, NavProjectBoard); ok {
					st.snapshot.Origin = liveOrigin
					st.snapshot.HasOrigin = true
				}
			} else {
				st.snapshot.HasOrigin = false
			}
		}
	}

	// On the very first non-instant, non-reduced-motion mount frame, let DialogBase lay out
	// once invisibly to measure the exact resting panel & title rects before starting t: 0 -> 1.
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
		progress = host.Jump("detail-progress", 0)
		fade = host.Jump("detail-fade", 0)
	} else {
		progress = host.AnimateTo("detail-progress", target, ui.Animation{
			Duration: progressDur,
			Ease:     softEase,
		})
		fadeDur := reducedMotionFadeDuration
		fadeEase := easeOut
		if !reduceMotion {
			fadeDur = progressDur
			fadeEase = softEase
		}
		fade = host.AnimateTo("detail-fade", target, ui.Animation{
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
			*st = taskDetailAnimState{initialized: true}
			w.taskDetailMorphingID = ""
			c.Invalidate()
			return
		}
	}

	animating := !reduceMotion && !instant && !measuring && ((st.closing && progress > 0.001) || (!st.closing && progress < 0.999))
	if animating && st.snapshot.HasOrigin && rectIntersects(st.snapshot.Origin.CardRect, w.windowBounds) {
		w.taskDetailMorphingID = st.activeID
	} else {
		w.taskDetailMorphingID = ""
	}

	if st.closing {
		w.renderClosingTaskDetailOverlay(c, tk, st, progress, fade, reduceMotion)
		return
	}

	t := *w.detailTask
	deleting := w.deletingTaskID == t.ID

	var panelDismissed bool
	dialogOpen := true
	ui.DialogBase(c.Key("task-detail-dialog"), &dialogOpen, func(backdrop, panel ui.Element) {
		dimAlpha := progress
		if reduceMotion {
			dimAlpha = fade
		}
		if measuring {
			dimAlpha = 0
		}
		backdrop.Padding(20).Background(ui.RGBA(24, 24, 24, 0.24*dimAlpha)).Justify(ui.End).AlignItems(ui.Stretch)
		panel.Width(580).MaxWidthPercent(100).MaxHeightPercent(100).Radius(24).Clip().
			TextColor(tk.Text).FontSize(tk.FontSize).
			Label("任务详情弹窗")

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
			pw := min(float32(580), max(vp.W-40, 1))
			ph := max(vp.H-40, 1)
			toRect = ui.Rect{X: vp.X + vp.W - 20 - pw, Y: vp.Y + 20, W: pw, H: ph}
		}

		fromRect, fromRadius, hasCardOrigin := resolveTaskDetailOrigin(st.snapshot, toRect, w.windowBounds)
		curRect := lerpRect(fromRect, toRect, progress)
		curRadius := lerpFloat(fromRadius, 24, progress)
		sx := max(curRect.W/max(toRect.W, 1), 0.01)
		sy := max(curRect.H/max(toRect.H, 1), 0.01)
		dx := curRect.X - toRect.X
		dy := curRect.Y - toRect.Y

		cardMetaAlpha := clampUnit(1 - progress/0.30)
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

		// Allow dropping files anywhere on the task detail modal or its attachment zone
		if dropped := panel.DroppedFiles(); !deleting && len(dropped) > 0 {
			w.ImportAttachmentsToSelectedTask(dropped)
		}

		panel.Children(func() {
			contentWrap := ui.Column(c.Key("detail-content-wrap")).FillWidth().Shrink(1).MaxHeightPercent(100)
			if animating {
				contentWrap.TransformOrigin(0, 0).Scale(1/sx, 1/sy)
			}
			contentWrap.Children(func() {
				bodyCol := ui.Column(c.Key("detail-body-col")).FillWidth().Shrink(1).MaxHeightPercent(100)
				if animating {
					bodyCol.Opacity(bodyAlpha)
				}
				bodyCol.Children(func() {
					// 1. Top Header Bar: Save status + Delete + Close (zero bottom divider clutter)
					ui.Row(c).Padding(20, 24, 12, 24).Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).
						AlignSelf(ui.Stretch).Shrink(0).Children(func() {
						// Save status indicator
						ui.Row(c).Gap(6).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
							if deleting {
								ui.Text(c, "正在移入回收站…").FontSize(12).TextColor(tk.TextSecondary)
								return
							}
							switch w.saveState {
							case "saving":
								ui.Text(c, "正在保存…").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
							case "validation_error":
								ui.Icon(c, iconTriangleAlert()).FontSize(14).TextColor(tk.Warning)
								ui.Text(c, w.saveErr).FontSize(12).TextColor(tk.Warning).SingleLine()
								if uiButton(c, "放弃修改", buttonProps{
									Variant: buttonDefault,
									Size:    sizeSmall,
								}).Clicked() {
									w.DiscardSelectedTaskDraft()
								}
							case "error":
								ui.Icon(c, iconCircleX()).FontSize(14).TextColor(tk.Error)
								ui.Text(c, "保存失败: "+w.saveErr).FontSize(12).TextColor(tk.Error).SingleLine()
								if uiButton(c, "重试保存", buttonProps{
									Variant: buttonDefault,
									Size:    sizeSmall,
								}).Clicked() {
									_ = w.SaveSelectedTask()
								}
								if uiButton(c, "放弃修改", buttonProps{
									Variant: buttonDefault,
									Size:    sizeSmall,
								}).Clicked() {
									w.DiscardSelectedTaskDraft()
								}
							default:
								ui.Icon(c, iconCircleCheck()).FontSize(14).TextColor(tk.Success)
								saveText := "已自动保存"
								if !w.lastSavedAt.IsZero() {
									saveText = "已自动保存 · " + w.lastSavedAt.Local().Format("15:04:05")
								}
								ui.Text(c, saveText).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
							}
						})

						// Delete & Close Buttons
						ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
							if uiButton(c, "移入回收站", buttonProps{
								Variant:  buttonDefault,
								Size:     sizeSmall,
								Danger:   true,
								Disabled: deleting,
							}).Label("将任务移入回收站").Clicked() {
								w.SoftDeleteTask(t.ID)
								return
							}
							if uiActionIcon(c, iconX(), actionIconProps{
								Title: "关闭详情弹窗",
							}).Clicked() {
								w.ClearSelectedTask()
							}
						})
					})
					if deleting || w.detailTask == nil {
						return
					}

					// 2. Scrollable Detail Body
					ui.Scroll(c.Key("detail-scroll-" + t.ID)).Shrink(1).AlignSelf(ui.Stretch).Children(func() {
						ui.Column(c).Padding(16, 18, 20, 18).Gap(18).AlignSelf(ui.Stretch).Children(func() {
							// Background Operation Banner
							if w.IsBusy() {
								ui.Row(c.Key("detail-busy-banner")).Padding(12, 16).Gap(12).Radius(12).
									Background(tk.PrimaryFillQuaternary).
									AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
									ui.Text(c, w.BusyLabel()).FontSize(12).TextColor(tk.Text).Grow(1).SingleLine()
									if uiButton(c, "取消操作", buttonProps{
										Variant: buttonDefault,
										Size:    sizeSmall,
									}).Clicked() {
										w.CancelBusyTask()
									}
								})
							}

							if w.attachmentOpenTaskID == t.ID && w.attachmentOpenErr != "" {
								uiAlert(c.Key("attachment-open-error"), "附件打开失败", alertProps{Type: alertError, Description: w.attachmentOpenErr})
							}
							if w.attachmentExportTaskID == t.ID && w.attachmentExportErr != "" {
								uiAlert(c.Key("attachment-export-error"), "附件导出失败", alertProps{Type: alertError, Description: w.attachmentExportErr})
							}

							// Validation Alert Banner if title is empty
							if w.saveState == "validation_error" {
								uiAlert(c.Key("detail-validation-alert"), "任务标题不能为空，请输入有效标题以完成自动保存，或点击顶部“放弃修改”恢复原内容", alertProps{
									Type: alertWarning,
								})
							}

							// Section A: Task Title
							ui.Column(c.Key("detail-sec-title")).Gap(6).AlignSelf(ui.Stretch).Children(func() {
								ui.Text(c, "任务标题").FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
								beforeTitle := w.editTitle
								titleInp := uiInput(c.Key("detail-title-"+t.ID), &w.editTitle, inputProps{
									Placeholder: "输入任务标题（必填）",
									Size:        sizeLarge,
									Invalid:     strings.TrimSpace(w.editTitle) == "",
								}).Label("任务详情标题")
								if animating && hasCardOrigin {
									titleInp.Opacity(0)
								}
								if !animating {
									if tb := titleInp.Bounds(); tb.W > 0 && tb.H > 0 {
										st.titleRect = ui.Rect{X: tb.X, Y: tb.Y + max((tb.H-20)/2, 0), W: tb.W, H: 20}
									}
								}
								if w.taskDetailFocusTitle && !deleting {
									titleInp.Focus()
									w.taskDetailFocusTitle = false
								}
								if w.editTitle != beforeTitle {
									w.dirty = true
									_ = w.SaveSelectedTask()
								}
							})

							// Section B: Status, Priority, Due Date
							ui.Row(c.Key("detail-sec-meta")).Gap(10).AlignItems(ui.Start).AlignSelf(ui.Stretch).Children(func() {
								// Status
								ui.Column(c).Gap(6).Grow(1).Basis(0).Children(func() {
									ui.Text(c, "状态").FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
									beforeStatus := w.editStatus
									uiSelect(c.Key("detail-status-"+t.ID), &w.editStatus, selectProps{
										Size:    sizeSmall,
										Options: taskStatusOptions,
									}).Label("任务详情状态")
									if w.editStatus != beforeStatus {
										w.dirty = true
										_ = w.SaveSelectedTask()
									}
								})

								// Priority
								ui.Column(c).Gap(6).Grow(1).Basis(0).Children(func() {
									ui.Text(c, "优先级").FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
									beforePriority := w.editPriority
									uiSelect(c.Key("detail-priority-"+t.ID), &w.editPriority, selectProps{
										Size:    sizeSmall,
										Options: taskPriorityOptions,
									}).Label("任务详情优先级")
									if w.editPriority != beforePriority {
										w.dirty = true
										_ = w.SaveSelectedTask()
									}
								})

								// Due Date
								ui.Column(c).Gap(6).Grow(1).Basis(0).Children(func() {
									ui.Text(c, "截止日期").FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
									beforeDue := w.editDueDate
									uiDatePicker(c.Key("detail-due-"+t.ID), &w.editDueDate, datePickerProps{
										Placeholder: "未设置截止日期",
										AllowClear:  true,
										Size:        sizeSmall,
									}).Label("任务详情截止日期")
									if !w.editDueDate.Equal(beforeDue) {
										w.dirty = true
										_ = w.SaveSelectedTask()
									}
								})
							})

							// Section C: Tags
							ui.Column(c.Key("detail-sec-tags")).Gap(8).AlignSelf(ui.Stretch).Children(func() {
								ui.Text(c, "分类标签").FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
								ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
									// Structural edits run after the pass: deleting rows
									// mid-render re-renders a row in the same frame and can
									// panic the renderer on a duplicate key.
									removeTagAt := -1
									chipTrans := tagChipTransition(c.Preferences().ReduceMotion)
									for i, tag := range w.editTags {
										idx := i
										tagVal := tag
										ui.Row(c.Key("edit-tag-"+tagVal)).Gap(4).Padding(2, 8).Radius(tk.BorderRadiusSM).
											Background(tk.FillTertiary).AlignItems(ui.Center).
											Transition(chipTrans).Children(func() {
											ui.Text(c, "#"+tagVal).FontSize(12).TextColor(tk.Text).SingleLine()
											rmBtn := ui.ButtonBase(c).Size(14, 14).Radius(7).Center().
												Cursor(ui.CursorPointer).TextColor(tk.TextTertiary).
												Label("移除标签 " + tagVal)
											rmBtn.Children(func() { ui.Icon(c, iconX()).FontSize(11) })
											if rmBtn.Clicked() {
												removeTagAt = idx
											}
										})
									}
									if removeTagAt >= 0 && removeTagAt < len(w.editTags) {
										w.editTags = slices.Delete(w.editTags, removeTagAt, removeTagAt+1)
										_ = w.SaveSelectedTask()
									}

									// Add Tag Input + Button
									ui.Row(c.Key("add-tag-wrap-" + t.ID)).Gap(6).AlignItems(ui.Center).
										Transition(listShiftTransition(c.Preferences().ReduceMotion)).Children(func() {
										ui.Box(c).Width(150).Children(func() {
											inp := uiInput(c.Key("new-tag-"+t.ID), &w.newTagInput, inputProps{
												Placeholder: "+ 添加新标签...",
												Size:        sizeSmall,
											}).Label("添加标签输入框")
											if inp.Submitted() {
												w.addTagFromInput()
											}
										})
										if strings.TrimSpace(w.newTagInput) != "" {
											if uiButton(c, "添加标签", buttonProps{
												Variant: buttonDefault,
												Size:    sizeSmall,
											}).Clicked() {
												w.addTagFromInput()
											}
										}
									})
								})
							})

							// Section D: Markdown Description Editor & Preview
							w.renderMarkdownSection(c, tk, t)

							// Section E: Subtask List
							w.renderSubtasksSection(c, tk, t)

							// Section F: Local Attachments
							w.renderAttachmentsSection(c, tk)

							// Section G: Metadata Timestamps (Created / Updated / Completed)
							ui.Row(c.Key("detail-sec-timestamps")).Padding(8, 0, 0, 0).Gap(12).Wrap().AlignItems(ui.Center).
								AlignSelf(ui.Stretch).Children(func() {
								ui.Text(c, "创建于 "+t.CreatedAt.Local().Format("2006-01-02 15:04")).
									Font("monospace").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
								ui.Text(c, "·").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
								ui.Text(c, "更新于 "+t.UpdatedAt.Local().Format("2006-01-02 15:04")).
									Font("monospace").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
								if t.CompletedAt != nil {
									ui.Text(c, "·").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
									ui.Text(c, "完成于 "+t.CompletedAt.Local().Format("2006-01-02 15:04")).
										Font("monospace").FontSize(12).FontWeight(500).TextColor(tk.Primary).SingleLine()
								}
							})
						})
					})
				})
				if animating && hasCardOrigin {
					renderTaskDetailSharedLayers(c, tk, st.snapshot, fromRect, toRect, st.titleRect, progress, cardMetaAlpha)
				}
			})
		})
	})
	if panelDismissed {
		w.ClearSelectedTask()
		if !w.detailModalOpen() {
			c.Invalidate()
		}
	}
}

func renderTaskDetailSharedLayers(c *ui.Context, tk *uiTokens, snap taskDetailMotionSnapshot, fromRect, toRect, measuredTitle ui.Rect, progress, cardMetaAlpha float32) {
	// 1. Origin-only card metadata fades out in the first 30% of progress.
	if cardMetaAlpha > 0.001 && snap.Origin.Page == NavProjectBoard {
		metaTop := float32(52)
		if snap.Origin.TitleRect.H > 0 && snap.Origin.TitleRect.Y >= fromRect.Y {
			metaTop = (snap.Origin.TitleRect.Y - fromRect.Y) + snap.Origin.TitleRect.H + 12
		}
		metaW := max(fromRect.W-40, 40)
		ui.Column(c.Key("detail-morph-card-meta")).Absolute().Left(20).Top(metaTop).Width(metaW).Gap(12).
			Opacity(cardMetaAlpha).IgnoreInput(true).AccessHidden(true).Children(func() {
			ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
				pLabel, pFg, pBg, _ := priorityPillSpec(tk, snap.Priority)
				ui.Row(c).Height(24).PaddingX(8).Gap(4).Radius(8).AlignItems(ui.Center).
					Background(pBg).TextColor(pFg).FontSize(13).FontWeight(500).Children(func() {
					ui.Text(c, pLabel).SingleLine()
					ui.Icon(c, iconChevronDown()).FontSize(10).TextColor(pFg.Alpha(0.75))
				})
				for _, tag := range snap.Tags {
					uiTag(c.Key("morph-tag-"+tag), "#"+tag, tagProps{
						Size:    sizeSmall,
						Variant: tagOutlined,
					})
				}
			})
			if snap.DueDate != "" || snap.SubtaskTotal > 0 || snap.AttachmentCnt > 0 {
				ui.Row(c).Gap(12).Wrap().AlignItems(ui.Center).AlignSelf(ui.Stretch).
					Padding(4, 0, 0, 0).Children(func() {
					if snap.DueDate != "" {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconCalendar()).FontSize(12).TextColor(tk.TextTertiary)
							ui.Text(c, snap.DueDate).FontSize(11).FontFeatures("tnum").TextColor(tk.TextSecondary).SingleLine()
						})
					}
					if snap.SubtaskTotal > 0 {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconSquareCheckBig()).FontSize(12).TextColor(tk.TextTertiary)
							ui.Text(c, fmt.Sprintf("%d/%d", snap.SubtaskDone, snap.SubtaskTotal)).
								FontSize(11).FontFeatures("tnum").TextColor(tk.TextSecondary).SingleLine()
						})
					}
					if snap.AttachmentCnt > 0 {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconPaperclip()).FontSize(12).TextColor(tk.TextTertiary)
							ui.Text(c, fmt.Sprint(snap.AttachmentCnt)).
								FontSize(11).FontFeatures("tnum").TextColor(tk.TextSecondary).SingleLine()
						})
					}
				})
			}
		})
	}

	// 2. Single shared title element scaling directly between card and detail title (no duplicate crossfade).
	titleStr := snap.Title
	if titleStr == "" {
		return
	}
	fromTitle := snap.Origin.TitleRect
	if fromTitle.W <= 0 || fromTitle.H <= 0 {
		fromTitle = ui.Rect{X: fromRect.X + 20, Y: fromRect.Y + 20, W: max(fromRect.W-40, 40), H: 20}
	}
	toTitle := measuredTitle
	if toTitle.W <= 0 || toTitle.H <= 0 {
		toTitle = ui.Rect{X: toRect.X + 30, Y: toRect.Y + 104, W: max(toRect.W-60, 40), H: 22}
	}
	fromFont := snap.Origin.TitleFontSize
	if fromFont <= 0 {
		fromFont = 14
	}
	const toFont float32 = 16
	titleScale := lerpFloat(fromFont/toFont, 1, progress)
	tx := lerpFloat(fromTitle.X-fromRect.X, toTitle.X-toRect.X, progress)
	ty := lerpFloat(fromTitle.Y-fromRect.Y, toTitle.Y-toRect.Y, progress)
	titleW := max(lerpFloat(fromTitle.W/max(fromFont/toFont, 0.5), toTitle.W, progress), 40)

	titleColor := tk.Text
	if snap.Done && progress < 0.5 {
		titleColor = tk.TextSecondary
	}
	ui.Text(c.Key("detail-shared-title"), titleStr).
		Absolute().Left(0).Top(0).Width(titleW).
		FontSize(toFont).FontWeight(600).TextColor(titleColor).SingleLine().
		TransformOrigin(0, 0).Scale(titleScale, titleScale).Translate(tx, ty).
		IgnoreInput(true).AccessHidden(true)
}

func (w *Workbench) renderClosingTaskDetailOverlay(c *ui.Context, tk *uiTokens, st *taskDetailAnimState, progress, fade float32, reduceMotion bool) {
	toRect := st.panelRect
	if toRect.W <= 0 || toRect.H <= 0 {
		vp := w.windowBounds
		if vp.W <= 0 || vp.H <= 0 {
			vp = ui.Rect{W: 1320, H: 840}
		}
		pw := min(float32(580), max(vp.W-40, 1))
		ph := max(vp.H-40, 1)
		toRect = ui.Rect{X: vp.X + vp.W - 20 - pw, Y: vp.Y + 20, W: pw, H: ph}
	}

	dimAlpha := progress
	if reduceMotion {
		dimAlpha = fade
	}

	ui.Overlay(c, func() {
		back := ui.Box(c.Key("task-detail-closing-backdrop")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Background(ui.RGBA(24, 24, 24, 0.24*dimAlpha)).
			IgnoreInput(true).AccessHidden(true)

		if reduceMotion {
			back.Children(func() {
				shell := ui.Column(c.Key("task-detail-closing-panel")).Absolute().
					Left(toRect.X).Top(toRect.Y).Width(toRect.W).Height(toRect.H).
					Radius(24).Clip().Background(tk.BgElevated).Opacity(fade).
					IgnoreInput(true).AccessHidden(true)
				tk.Elevate(shell, boxShadow)
				shell.Children(func() {
					if st.snapshot.Title != "" {
						ui.Column(c).Padding(76, 30, 20, 30).Children(func() {
							ui.Text(c, st.snapshot.Title).FontSize(16).FontWeight(600).TextColor(tk.Text).SingleLine()
						})
					}
				})
			})
			return
		}

		fromRect, fromRadius, hasCardOrigin := resolveTaskDetailOrigin(st.snapshot, toRect, w.windowBounds)
		curRect := lerpRect(fromRect, toRect, progress)
		curRadius := lerpFloat(fromRadius, 24, progress)
		sx := max(curRect.W/max(toRect.W, 1), 0.01)
		sy := max(curRect.H/max(toRect.H, 1), 0.01)
		dx := curRect.X - toRect.X
		dy := curRect.Y - toRect.Y
		cardMetaAlpha := clampUnit(1 - progress/0.30)

		shellRect, shellRadius, shellStrength := curRect, curRadius, progress
		back.Draw(func(p *ui.Painter, _ ui.Rect) {
			paintElevatedSurface(p, tk, shellRect, shellRadius, boxShadow, shellStrength)
		})

		back.Children(func() {
			shell := ui.Box(c.Key("task-detail-closing-shell")).Absolute().
				Left(toRect.X).Top(toRect.Y).Width(toRect.W).Height(toRect.H).
				Radius(curRadius).Clip().
				TransformOrigin(0, 0).Scale(sx, sy).Translate(dx, dy).
				IgnoreInput(true).AccessHidden(true)
			shell.Children(func() {
				wrap := ui.Box(c.Key("task-detail-closing-wrap")).Fill().
					TransformOrigin(0, 0).Scale(1/sx, 1/sy).
					IgnoreInput(true).AccessHidden(true)
				wrap.Children(func() {
					if hasCardOrigin {
						renderTaskDetailSharedLayers(c, tk, st.snapshot, fromRect, toRect, st.titleRect, progress, cardMetaAlpha)
					} else if st.snapshot.Title != "" {
						bodyAlpha := clampUnit((progress - 0.35) / 0.55)
						ui.Column(c).Padding(76, 30, 20, 30).Opacity(bodyAlpha).Children(func() {
							ui.Text(c, st.snapshot.Title).FontSize(16).FontWeight(600).TextColor(tk.Text).SingleLine()
						})
					}
				})
			})
		})
	})
}

func (w *Workbench) addTagFromInput() {
	tag := strings.TrimSpace(w.newTagInput)
	if tag == "" {
		return
	}
	if !slices.Contains(w.editTags, tag) {
		w.editTags = append(w.editTags, tag)
		_ = w.SaveSelectedTask()
	}
	w.newTagInput = ""
}

func (w *Workbench) appendMarkdownSnippet(snippet string) {
	if w.editDescription != "" && !strings.HasSuffix(w.editDescription, "\n") {
		w.editDescription += "\n"
	}
	w.editDescription += snippet
	_ = w.SaveSelectedTask()
}

func (w *Workbench) renderMarkdownSection(c *ui.Context, tk *uiTokens, t model.Task) {
	sec := ui.Column(c.Key("detail-sec-markdown")).Gap(8).AlignSelf(ui.Stretch)
	mdTrack := ui.Local(sec, "md-dir", func() struct{ lastMode, dir int } { return struct{ lastMode, dir int }{lastMode: w.mdMode} })
	if w.mdMode != mdTrack.lastMode {
		if w.mdMode > mdTrack.lastMode {
			mdTrack.dir = 1
		} else {
			mdTrack.dir = -1
		}
		mdTrack.lastMode = w.mdMode
	}
	mdTrans := directionalTabContentTransition(mdTrack.dir, 14, false)

	sec.Children(func() {
		// Header + Edit/Preview/Split Segmented Switcher
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconFileText()).FontSize(14).TextColor(tk.TextSecondary)
				ui.Text(c, "任务描述 (Markdown)").FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
			})
			uiSegmented(c.Key("md-mode-"+t.ID), &w.mdMode, []segmentedOption{
				{Label: "编辑"},
				{Label: "预览"},
				{Label: "分栏"},
			}, segmentedProps{
				Size: sizeSmall,
			}).Label("Markdown 模式切换")
		})

		// Formatting Toolbar (shown when editing or split)
		if w.mdMode == 0 || w.mdMode == 2 {
			ui.Row(c.Key("md-toolbar")).Gap(4).Wrap().Padding(4, 6).Radius(tk.BorderRadiusSM).
				Background(tk.FillQuaternary).Border(1, tk.BorderSecondary).AlignSelf(ui.Stretch).Children(func() {
				for _, tool := range markdownTools {
					btn := ui.ButtonBase(c.Key("md-tool-" + tool.Key)).Height(22).PaddingX(6).Radius(4).
						FontSize(11).TextColor(tk.TextSecondary).Cursor(ui.CursorPointer).
						Label("格式 " + tool.Label)
					if btn.Hovered() {
						btn.Background(tk.FillSecondary).TextColor(tk.Text)
					}
					btn.Children(func() { ui.Text(c, tool.Label).SingleLine() })
					if btn.Clicked() {
						w.appendMarkdownSnippet(tool.Snippet)
					}
				}
			})
		}

		// Editor / Preview Content (enters from selected segment's side)
		switch w.mdMode {
		case 0: // 编辑
			ui.Box(c.Key("md-edit-wrap")).AlignSelf(ui.Stretch).Transition(mdTrans).Children(func() {
				beforeDesc := w.editDescription
				uiTextArea(c.Key("detail-desc-"+t.ID), &w.editDescription, textAreaProps{
					Placeholder: "输入任务详细说明，支持 Markdown 标题、列表、代码块、引用、链接...",
					MinRows:     5,
					MaxRows:     12,
				}).Label("任务详情描述输入框")
				if w.editDescription != beforeDesc {
					_ = w.SaveSelectedTask()
				}
			})

		case 1: // 预览
			ui.Box(c.Key("md-preview-wrap")).Padding(12, 14).Radius(tk.BorderRadius).Background(tk.FillQuaternary).
				Border(1, tk.BorderSecondary).AlignSelf(ui.Stretch).Transition(mdTrans).Children(func() {
				if strings.TrimSpace(w.editDescription) == "" {
					ui.Text(c, "暂无任务描述，切换到“编辑”模式可输入 Markdown 内容。").
						FontSize(13).TextColor(tk.TextTertiary)
				} else {
					uiMarkdown(c.Key("md-preview-"+t.ID), w.editDescription)
				}
			})

		case 2: // 分栏
			ui.Row(c.Key("md-split-wrap")).Gap(10).AlignItems(ui.Stretch).AlignSelf(ui.Stretch).Transition(mdTrans).Children(func() {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
					beforeDesc := w.editDescription
					uiTextArea(c.Key("detail-desc-split-"+t.ID), &w.editDescription, textAreaProps{
						Placeholder: "输入 Markdown 内容...",
						MinRows:     6,
						MaxRows:     12,
					}).Label("任务详情描述输入框")
					if w.editDescription != beforeDesc {
						_ = w.SaveSelectedTask()
					}
				})
				ui.Box(c).Grow(1).Basis(0).MinWidth(0).Padding(10, 12).Radius(tk.BorderRadius).
					Background(tk.FillQuaternary).Border(1, tk.BorderSecondary).Children(func() {
					if strings.TrimSpace(w.editDescription) == "" {
						ui.Text(c, "实时预览区域").FontSize(12).TextColor(tk.TextTertiary)
					} else {
						uiMarkdown(c.Key("md-split-preview-"+t.ID), w.editDescription)
					}
				})
			})
		}
	})
}

func (w *Workbench) renderSubtasksSection(c *ui.Context, tk *uiTokens, t model.Task) {
	doneCount := 0
	for _, st := range w.editSubtasks {
		if st.Done {
			doneCount++
		}
	}
	totalCount := len(w.editSubtasks)
	pct := float32(0)
	if totalCount > 0 {
		pct = float32(doneCount) * 100 / float32(totalCount)
	}

	ui.Column(c.Key("detail-sec-subtasks")).Gap(8).AlignSelf(ui.Stretch).Children(func() {
		// Header Row
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconSquareCheckBig()).FontSize(14).TextColor(tk.TextSecondary)
				ui.Text(c, fmt.Sprintf("子任务 (%d/%d)", doneCount, totalCount)).
					FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
			})
			if totalCount > 0 && doneCount == totalCount {
				uiTag(c, "子任务已全部完成", tagProps{
					Size:    sizeSmall,
					Variant: tagFilled,
					Color:   tagGreen,
				})
			}
		})

		// Progress Bar
		if totalCount > 0 {
			uiProgress(c, pct, progressProps{
				ShowInfo: true,
				Format:   formatProgressPercent,
			})
		}

		// Subtask Rows
		reduceMotion := c.Preferences().ReduceMotion
		rowTrans := listRowTransition(reduceMotion)
		if totalCount > 0 {
			ui.Column(c.Key("subtask-list-" + t.ID)).Gap(6).AlignSelf(ui.Stretch).Children(func() {
				// Structural edits are deferred to the end of the pass: swapping or
				// deleting rows mid-render re-renders a row in the same frame and
				// panics the renderer on a duplicate key.
				moveFrom, moveTo, deleteAt := -1, -1, -1
				for i, st := range w.editSubtasks {
					idx := i
					sub := st
					keyID := sub.ID
					if keyID == "" {
						keyID = fmt.Sprintf("idx-%d", idx)
					}
					ui.Row(c.Key("subtask-"+keyID)).Padding(6, 10).Gap(8).Radius(tk.BorderRadiusSM).
						Background(tk.FillQuaternary).Border(1, tk.BorderSecondary).
						AlignItems(ui.Center).AlignSelf(ui.Stretch).Transition(rowTrans).Children(func() {
						// Checkbox
						done := sub.Done
						uiCheckbox(c.Key("cb-"+keyID), &done, "").
							Label("勾选子任务 " + sub.Title)
						if done != sub.Done {
							w.editSubtasks[idx].Done = done
							// Strictly per PRD 6.5: checking all subtasks does NOT auto-complete parent task
							_ = w.SaveSelectedTask()
						}

						if w.editingSubtaskID != "" && w.editingSubtaskID == keyID {
							saveEdited := func() {
								trimmed := strings.TrimSpace(w.editingSubtaskTitle)
								if trimmed == "" {
									return
								}
								w.editSubtasks[idx].Title = trimmed
								w.editingSubtaskID = ""
								w.editingSubtaskTitle = ""
								_ = w.SaveSelectedTask()
							}
							ui.Box(c.Key("edit-sub-wrap-" + keyID)).Grow(1).MinWidth(0).Children(func() {
								inp := uiInput(c.Key("edit-sub-inp-"+keyID), &w.editingSubtaskTitle, inputProps{
									Size:    sizeSmall,
									Invalid: strings.TrimSpace(w.editingSubtaskTitle) == "",
								}).Label("编辑子任务输入框")
								if inp.Submitted() {
									saveEdited()
								}
							})
							if uiButton(c.Key("save-sub-"+keyID), "保存", buttonProps{
								Variant:  buttonPrimary,
								Size:     sizeSmall,
								Disabled: strings.TrimSpace(w.editingSubtaskTitle) == "",
							}).Label("保存子任务 " + sub.Title).Clicked() {
								saveEdited()
							}
							if uiButton(c.Key("cancel-sub-"+keyID), "取消", buttonProps{
								Variant: buttonDefault,
								Size:    sizeSmall,
							}).Clicked() {
								w.editingSubtaskID = ""
								w.editingSubtaskTitle = ""
							}
						} else {
							txt := ui.Text(c, sub.Title).FontSize(13).Grow(1)
							if sub.Done {
								txt.TextColor(tk.TextTertiary)
							} else {
								txt.TextColor(tk.Text)
							}

							// Subtask Actions: Edit, Up, Down, Delete
							ui.Row(c).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
								if uiActionIcon(c.Key("edit-btn-"+keyID), iconPencil(), actionIconProps{
									Title: "编辑子任务 " + sub.Title,
								}).Clicked() {
									w.editingSubtaskID = keyID
									w.editingSubtaskTitle = sub.Title
								}
								if idx > 0 {
									if uiActionIcon(c.Key("up-btn-"+keyID), iconArrowUp(), actionIconProps{
										Title: "上移子任务 " + sub.Title,
									}).Clicked() {
										moveFrom, moveTo = idx, idx-1
									}
								}
								if idx < totalCount-1 {
									if uiActionIcon(c.Key("down-btn-"+keyID), iconArrowDown(), actionIconProps{
										Title: "下移子任务 " + sub.Title,
									}).Clicked() {
										moveFrom, moveTo = idx, idx+1
									}
								}
								if uiActionIcon(c.Key("del-btn-"+keyID), iconTrash2(), actionIconProps{
									Danger: true,
									Title:  "删除子任务 " + sub.Title,
								}).Clicked() {
									deleteAt = idx
								}
							})
						}
					})
				}
				if deleteAt >= 0 && deleteAt < len(w.editSubtasks) {
					w.editSubtasks = slices.Delete(w.editSubtasks, deleteAt, deleteAt+1)
					_ = w.SaveSelectedTask()
				} else if moveFrom >= 0 && moveFrom < len(w.editSubtasks) && moveTo >= 0 && moveTo < len(w.editSubtasks) {
					w.editSubtasks[moveFrom], w.editSubtasks[moveTo] = w.editSubtasks[moveTo], w.editSubtasks[moveFrom]
					_ = w.SaveSelectedTask()
				}
			})
		}

		// Add New Subtask Row
		ui.Row(c.Key("add-subtask-row-" + t.ID)).Gap(8).AlignItems(ui.Center).AlignSelf(ui.Stretch).
			Transition(listShiftTransition(reduceMotion)).Children(func() {
			var submitted bool
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				inp := uiInput(c.Key("new-subtask-"+t.ID), &w.newSubtaskTitle, inputProps{
					Placeholder: "+ 输入新子任务标题...",
					Size:        sizeSmall,
				}).Label("新子任务输入框")
				submitted = inp.Submitted()
			})
			addSubtask := func() {
				title := strings.TrimSpace(w.newSubtaskTitle)
				if title == "" {
					return
				}
				w.editSubtasks = append(w.editSubtasks, model.Subtask{
					ID:    "sub-" + model.NewID(),
					Title: title,
					Done:  false,
				})
				w.newSubtaskTitle = ""
				_ = w.SaveSelectedTask()
			}
			if submitted {
				addSubtask()
			}
			if uiButton(c, "添加子任务", buttonProps{
				Variant:  buttonDefault,
				Size:     sizeSmall,
				Disabled: strings.TrimSpace(w.newSubtaskTitle) == "",
			}).Clicked() {
				addSubtask()
			}
		})
	})
}

func (w *Workbench) renderAttachmentsSection(c *ui.Context, tk *uiTokens) {
	atts := w.detailAttachments

	ui.Column(c.Key("detail-sec-attachments")).Gap(10).AlignSelf(ui.Stretch).Children(func() {
		// Header Row
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconPaperclip()).FontSize(14).TextColor(tk.TextSecondary)
				ui.Text(c, fmt.Sprintf("附件 (%d)", len(atts))).
					FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
			})

			if uiButton(c, "+ 导入附件", buttonProps{
				Variant:  buttonDefault,
				Size:     sizeSmall,
				Disabled: w.IsBusy(),
			}).Clicked() {
				w.PickAndImportAttachmentsToSelectedTask()
			}
		})

		// File Drag-and-Drop Zone
		dropzone := ui.Column(c).Padding(12).Gap(4).Radius(tk.BorderRadius).
			Background(tk.FillQuaternary).Border(1, tk.BorderSecondary).BorderStyle(ui.BorderDashed).
			AlignItems(ui.Center).AlignSelf(ui.Stretch).Label("附件拖拽上传区")
		if dropzone.FileDragOver() {
			dropzone.Border(2, tk.Primary).Background(tk.PrimaryFillQuaternary)
		}
		if dropped := dropzone.DroppedFiles(); len(dropped) > 0 {
			w.ImportAttachmentsToSelectedTask(dropped)
		}
		dropzone.Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconUpload()).FontSize(14).TextColor(tk.TextTertiary)
				ui.Text(c, "将文件或图片拖拽到此处添加附件（单文件 ≤ 256 MB）").
					FontSize(12).TextColor(tk.TextTertiary)
			})
		})

		if len(atts) == 0 {
			return
		}

		// Image Thumbnails Preview Grid (with built-in Zoom / Rotate / Lightbox via uiImageGroup)
		hasImages := false
		for _, att := range atts {
			if IsImageAttachment(att) {
				hasImages = true
				break
			}
		}
		if hasImages {
			uiImageGroup(c, func(gallery *imageGallery) {
				for _, att := range atts {
					if !IsImageAttachment(att) {
						continue
					}
					thumb := ui.Column(c.Key("img-thumb-" + att.ID)).Gap(4).Width(116)
					thumb.Children(func() {
						bmp := w.bitmapCache[att.ID]
						inView := w.host.Dispatch == nil || thumb.InViewMargin(100)
						// Decode only images near the viewport, so scrolling through
						// a long attachment list does not churn the bounded cache.
						if inView {
							bmp = w.AttachmentBitmap(att)
						} else if bmp == nil && !w.bitmapFailed[att.ID] && thumb.Bounds().W == 0 {
							// Trigger one post-layout pass so newly mounted thumbnails inside the viewport are detected.
							c.Invalidate()
						}
						if bmp == nil && !w.bitmapFailed[att.ID] && !inView {
							uiSkeleton(c, skeletonProps{
								Width:     116,
								Height:    84,
								Animation: skeletonStatic,
							}).Label("图片预览 " + att.Name)
						} else {
							uiImage(c, bmp, imageProps{
								Width:   116,
								Height:  84,
								Gallery: gallery,
								Alt:     att.Name,
								Loading: bmp == nil && !w.bitmapFailed[att.ID],
								Failed:  w.bitmapFailed[att.ID],
							}).Label("图片预览 " + att.Name)
						}
						ui.Text(c, att.Name).FontSize(11).TextColor(tk.TextSecondary).SingleLine()
					})
				}
			}).Row().Wrap().Gap(10).AlignSelf(ui.Stretch)
		}

		// Attachment List Rows with Open / Finder / Export / Remove actions
		ui.Column(c).Gap(6).AlignSelf(ui.Stretch).Children(func() {
			for _, att := range atts {
				ui.Row(c.Key("att-row-"+att.ID)).Padding(12, 12).Gap(12).Radius(12).
					Background(tk.FillTertiary).
					AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
						iconSVG := iconFile()
						if IsImageAttachment(att) {
							iconSVG = iconImage()
						}
						ui.Icon(c, iconSVG).FontSize(16).TextColor(tk.Primary).Shrink(0)
						ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, att.Name).FontSize(13).FontWeight(500).TextColor(tk.Text).SingleLine()
							ui.Text(c, fmt.Sprintf("%s · %s", formatByteSize(att.Size), att.MediaType)).
								FontSize(11).TextColor(tk.TextTertiary).SingleLine()
						})
					})

					// Attachment Action Buttons
					ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
						if uiButton(c.Key("open-att-"+att.ID), "打开", buttonProps{
							Variant: buttonDefault,
							Size:    sizeSmall,
						}).Label("打开附件 " + att.Name).Clicked() {
							w.openAttachment(att)
						}

						if uiButton(c.Key("reveal-att-"+att.ID), "Finder", buttonProps{
							Variant: buttonDefault,
							Size:    sizeSmall,
						}).Label("在 Finder 中显示 " + att.Name).Clicked() {
							w.openOrRevealAttachment(w.host.RevealPath, att)
						}

						if uiButton(c.Key("export-att-"+att.ID), "另存为", buttonProps{
							Variant:  buttonDefault,
							Size:     sizeSmall,
							Disabled: w.IsBusy(),
						}).Label("导出附件 " + att.Name).Clicked() {
							w.PickAndExportAttachment(att)
						}

						if uiActionIcon(c.Key("rm-att-"+att.ID), iconTrash2(), actionIconProps{
							Danger: true,
							Title:  "移除附件 " + att.Name,
						}).Clicked() {
							w.RemoveAttachmentFromSelectedTask(att.ID)
						}
					})
				})
			}
		})
	})
}

func (w *Workbench) openAttachment(att model.Attachment) {
	if !w.host.AttachmentOpenCopy {
		w.openOrRevealAttachment(w.host.OpenPath, att)
		return
	}
	if w.host.OpenPath == nil || w.IsBusy() || w.IsRestoring() {
		return
	}
	w.attachmentOpenErr = ""
	w.attachmentOpenTaskID = att.TaskID
	service, open := w.app.Attachments, w.host.OpenPath
	w.runAsyncTask("正在打开附件...", func(ctx context.Context) func() {
		err := service.OpenCopy(ctx, att.ID, open)
		return func() { w.attachmentOpenErr = operationError(err) }
	})
}

func (w *Workbench) openOrRevealAttachment(actionFn func(string) error, att model.Attachment) {
	if actionFn == nil {
		return
	}
	managedPath := w.AttachmentManagedPath(att)
	if managedPath == "" {
		return
	}
	_ = actionFn(managedPath)
}

func formatByteSize(b int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
	)
	switch {
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.1f KB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
