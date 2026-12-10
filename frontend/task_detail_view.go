package frontend

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

var markdownTools = []struct{ Key, Label, Snippet string }{
	{"h1", "H1", "# 一级标题\n"}, {"h2", "H2", "## 二级标题\n"}, {"bold", "粗体", "**粗体文本**"},
	{"italic", "斜体", "*斜体文本*"}, {"list", "列表", "- 列表项\n"}, {"todo", "待办", "- [ ] 待办事项\n"},
	{"code", "代码", "`inline_code`"}, {"codeblock", "代码块", "```go\n// 代码示例\n```\n"},
	{"quote", "引用", "> 引用说明\n"}, {"link", "链接", "[链接文字](https://example.com)"},
}

type taskDetailFlight struct {
	modalMotion
	sourceID                           string
	source, sourceTitle, panelLocal    ui.Rect
	sourceBody, sourceInk, form, title motionLayer
	caption                            string
	shapedWidth                        float32
	lines                              []ui.TextLine
	unwrapped                          *ui.TextLayout
	scroll                             ui.ScrollState
	capturedScroll                     float32
	seen, keyboard                     bool
	refresh                            int
	version                            time.Time
}

func (f *taskDetailFlight) captureCard(card ui.Element, id string, launching bool) bool {
	if id != f.sourceID {
		return false
	}
	f.seen = card.InView()
	if b := card.Bounds(); b.W > 0 && (!f.open || !f.moving()) {
		f.source = b
	}
	if !f.seen || !launching && !f.moving() || f.reduced {
		return false
	}
	if f.phase > .7 {
		// The selected card remains behind the settled dialog. Restore it
		// under the scrim once the shared surface has cleared its slot.
		card.Opacity(ui.EaseInOut((f.phase - .7) / .3))
	} else {
		card.Effect(&f.sourceBody)
	}
	return true
}

func (f *taskDetailFlight) takeTitle(title ui.Element, value string) {
	title.Effect(&f.sourceInk)
	b := title.Bounds()
	if b.W <= 0 || f.caption == value && f.shapedWidth == b.W {
		return
	}
	f.caption, f.shapedWidth = value, b.W
	font := ui.Font{Size: 14, Weight: 600}
	f.lines = ui.ShapeText(value, font, b.W).Lines()
	if len(f.lines) > 1 {
		f.unwrapped = ui.ShapeText(value, ui.Font{Size: 14}, 0)
	}
}

// Move the original wrapped lines into their positions in the single-line
// editor. Each line samples the one source texture, including for CJK text.
func (f *taskDetailFlight) paintWrappedTitle(p *ui.Painter, dest ui.Rect, k float32) {
	layer := &f.sourceInk
	sx, sy := layer.pixels.W/layer.bounds.W, layer.pixels.H/layer.bounds.H
	for _, line := range f.lines {
		r := line.Rect
		from := ui.Rect{X: f.sourceTitle.X + r.X, Y: f.sourceTitle.Y + r.Y, W: r.W, H: r.H}
		first, last := f.unwrapped.Caret(line.Start), f.unwrapped.Caret(line.End)
		to := ui.Rect{X: dest.X + min(first.X, last.X), Y: dest.Y + (dest.H-first.H)/2, W: abs32(last.X - first.X), H: first.H}
		src := ui.Rect{X: layer.pixels.X + r.X*sx, Y: layer.pixels.Y + r.Y*sy, W: r.W * sx, H: r.H * sy}
		p.ImageRegion(layer.bitmap, src, mixRect(from, to, k), ui.ImageOptions{})
	}
}

func (f *taskDetailFlight) paint(p *ui.Painter, tk *uiTokens) {
	end := f.form.bounds
	if end.W <= 0 || end.H <= 0 {
		return
	}
	shared := f.sourceID != "" && f.seen && f.source.W > 0 && !f.reduced
	start := end
	start.X += 28
	if shared {
		start = f.source
	}
	pos := f.position
	if f.reduced {
		pos = 1
	}
	box := mixRect(start, end, pos)
	radius := float32(24)
	if shared {
		radius = 16 + 8*pos
	}
	opacity := float32(1)
	if f.reduced {
		opacity = f.phase
	}
	paintModalSurface(p, tk, box, radius, pos, opacity)
	p.Clip(box, radius, func() {
		if shared && f.outgoing > 0 {
			parts := f.source
			parts.X, parts.Y = box.X, box.Y
			f.sourceBody.drawAlpha(p, parts, f.outgoing)
		}
		content := end
		content.X, content.Y = box.X, box.Y
		f.form.drawAlpha(p, content, f.incoming)
		// The focused editor supplies the one title image, including edits
		// made in flight. Keep its glyph aspect ratio independent of the
		// card-to-panel scale and reveal its line within the growing box.
		r := f.title.bounds
		r.X += end.X - f.panelLocal.X
		r.Y += end.Y - f.panelLocal.Y
		if shared && f.sourceTitle.W > 0 {
			dest := r
			r = mixRect(f.sourceTitle, dest, pos)
			glyphBox := dest
			glyphBox.X, glyphBox.Y = r.X, r.Y
			p.Clip(r, 0, func() {
				if len(f.lines) > 1 && f.sourceInk.bitmap != nil && pos < .999 {
					f.paintWrappedTitle(p, dest, pos)
				} else if f.title.bitmap != nil {
					f.title.draw(p, glyphBox)
				} else {
					f.sourceInk.drawAlpha(p, ui.Rect{X: r.X, Y: r.Y, W: f.sourceTitle.W, H: f.sourceTitle.H}, f.outgoing)
				}
			})
		} else {
			r.X += box.X - end.X
			r.Y += box.Y - end.Y
			f.title.drawAlpha(p, r, f.incoming)
		}
	})
}

func (w *Workbench) renderTaskDetailModal(c *ui.Context, tk *uiTokens, driver ui.Element) {
	f := &w.taskFlight
	f.update(c, driver, "task-detail", w.detailModalOpen(), pick(f.keyboard, 260*time.Millisecond, 350*time.Millisecond))
	mask := ui.RGBA(24, 24, 24, .24)
	if !w.detailModalOpen() {
		if f.moving() && f.form.bitmap != nil {
			ui.Overlay(c, func() {
				motionDecoration(c.Key("task-detail-exit")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
					Background(mask.Alpha(f.phase)).Draw(func(p *ui.Painter, _ ui.Rect) { f.paint(p, tk) })
			})
		} else if !f.moving() {
			*f = taskDetailFlight{modalMotion: f.modalMotion}
		}
		return
	}
	t, dialogOpen := *w.detailTask, true
	ui.DialogBase(c.Key("task-detail-dialog"), &dialogOpen, func(backdrop, panel ui.Element) {
		backdrop.Padding(20).Background(mask.Alpha(f.phase)).Justify(ui.End).AlignItems(ui.End)
		backdrop.ObserveInput(func(e ui.InputEvent) {
			f.refresh = 2
			if e.Kind == ui.InputPointerDown {
				f.keyboard = false
			} else if e.Kind == ui.InputKeyDown && e.Key == ui.KeyEscape {
				f.keyboard = true
			}
		})
		tk.Elevate(panel.Width(580).MaxWidthPercent(100).MaxHeightPercent(100).Radius(24).Clip().Background(tk.BgElevated).TextColor(tk.Text).FontSize(tk.FontSize).Label("任务详情弹窗"), boxShadow)
		capture := f.moving() || f.refresh > 0 || f.form.bounds != panel.LayoutBounds() || f.version != t.UpdatedAt || f.scroll.Y != f.capturedScroll
		if capture {
			f.refresh = max(0, f.refresh-1)
			f.version, f.capturedScroll = t.UpdatedAt, f.scroll.Y
			f.title.bitmap = nil
			panel.NoShadow().Background(ui.Transparent).Effect(&f.form).Draw(func(_ *ui.Painter, r ui.Rect) { f.panelLocal = r })
			backdrop.DrawOver(func(p *ui.Painter, _ ui.Rect) { f.paint(p, tk) })
			c.AnimationFrame()
		}
		if dropped := panel.DroppedFiles(); len(dropped) > 0 {
			w.ImportAttachmentsToSelectedTask(dropped)
		}
		panel.Children(func() {
			uiRowBetween(c, 12, func() {
				uiRow(c, 6, func() {
					switch w.saveState {
					case "validation_error":
						ui.Icon(c, iconTriangleAlert()).FontSize(14).TextColor(tk.Warning)
						ui.Text(c, w.saveErr).FontSize(12).TextColor(tk.Warning).SingleLine()
						uiClickBtn(c, "放弃修改", buttonProps{Size: sizeSmall}, w.DiscardSelectedTaskDraft)
					case "error":
						ui.Icon(c, iconCircleX()).FontSize(14).TextColor(tk.Error)
						ui.Text(c, "保存失败: "+w.saveErr).FontSize(12).TextColor(tk.Error).SingleLine()
						uiClickBtn(c, "重试保存", buttonProps{Size: sizeSmall}, func() { _ = w.SaveSelectedTask() })
						uiClickBtn(c, "放弃修改", buttonProps{Size: sizeSmall}, w.DiscardSelectedTaskDraft)
					default:
						ui.Icon(c, iconCircleCheck()).FontSize(14).TextColor(tk.Success)
						ui.Text(c, "已自动保存"+pick(w.lastSavedAt.IsZero(), "", " · "+w.lastSavedAt.Local().Format("15:04:05"))).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
					}
				}).Grow(1).MinWidth(0)
				uiRow(c, 6, func() {
					if uiButton(c, "移入回收站", buttonProps{Size: sizeSmall, Danger: true}).Label("将任务移入回收站").Clicked() {
						w.SoftDeleteTask(t.ID)
						return
					}
					uiClickIcon(c, iconX(), actionIconProps{Title: "关闭详情弹窗"}, func() { dialogOpen = false })
				}).Shrink(0)
			}).Padding(20, 24, 12, 24).Shrink(0)
			if w.detailTask == nil {
				return
			}

			saveDirty := func() { w.dirty = true; _ = w.SaveSelectedTask() }
			ui.Scroll(c.Key("detail-scroll-" + t.ID)).TrackScroll(&f.scroll).Shrink(1).AlignSelf(ui.Stretch).Children(func() {
				uiCol(c, 18, func() {
					uiBusyBanner(c, tk, "detail-busy-banner", w, 12)
					uiAlertIf(w.attachmentOpenTaskID == t.ID && w.attachmentOpenErr != "", c.Key("attachment-open-error"), "附件打开失败", alertProps{Type: alertError, Description: w.attachmentOpenErr})
					uiAlertIf(w.attachmentExportTaskID == t.ID && w.attachmentExportErr != "", c.Key("attachment-export-error"), "附件导出失败", alertProps{Type: alertError, Description: w.attachmentExportErr})
					uiAlertIf(w.saveState == "validation_error", c.Key("detail-validation-alert"), "任务标题不能为空，请输入有效标题以完成自动保存，或点击顶部“放弃修改”恢复原内容", alertProps{Type: alertWarning})
					uiField(c.Key("detail-sec-title"), tk, "任务标题", func() {
						onChange(&w.editTitle, func() {
							inp := uiInput(c.Key("detail-title-"+t.ID), &w.editTitle, inputProps{Placeholder: "输入任务标题（必填）", Size: sizeLarge, Invalid: strings.TrimSpace(w.editTitle) == ""}).Label("任务详情标题")
							if capture {
								if f.sourceID != "" && !f.reduced {
									inp.FontWeight(600 - int(200*f.position))
								}
								inp.Effect(&f.title)
							}
							if w.taskDetailFocusTitle {
								inp.Focus()
								w.taskDetailFocusTitle = false
							}
						}, saveDirty)
					})
					uiFieldCols(c.Key("detail-sec-meta"), tk, 10,
						uiFieldSpec{"状态", func() {
							onSelect(c.Key("detail-status-"+t.ID), &w.editStatus, selectProps{Size: sizeSmall, Options: taskStatusOptions}, "任务详情状态", saveDirty)
						}},
						uiFieldSpec{"优先级", func() {
							onSelect(c.Key("detail-priority-"+t.ID), &w.editPriority, selectProps{Size: sizeSmall, Options: taskPriorityOptions}, "任务详情优先级", saveDirty)
						}},
						uiFieldSpec{"截止日期", func() {
							before := w.editDueDate
							uiDatePicker(c.Key("detail-due-"+t.ID), &w.editDueDate, datePickerProps{Placeholder: "未设置截止日期", AllowClear: true, Size: sizeSmall}).Label("任务详情截止日期")
							if !w.editDueDate.Equal(before) {
								saveDirty()
							}
						}},
					)

					uiField(c.Key("detail-sec-tags"), tk, "分类标签", func() {
						uiRow(c, 6, func() {
							removeAt := -1
							for i, tag := range w.editTags {
								uiRow(c.Key("edit-tag-"+tag), 4, func() {
									ui.Text(c, "#"+tag).FontSize(12).TextColor(tk.Text).SingleLine()
									rm := ui.ButtonBase(c).Size(14, 14).Radius(7).Center().Cursor(ui.CursorPointer).TextColor(tk.TextTertiary).Label("移除标签 " + tag)
									rm.Children(func() { ui.Icon(c, iconX()).FontSize(11) })
									onClick(rm, func() { removeAt = i })
								}).Padding(2, 8).Radius(tk.BorderRadiusSM).Background(tk.FillTertiary)
							}
							if removeAt >= 0 && removeAt < len(w.editTags) {
								w.editTags = slices.Delete(w.editTags, removeAt, removeAt+1)
								_ = w.SaveSelectedTask()
							}
							uiRow(c.Key("add-tag-wrap-"+t.ID), 6, func() {
								uiWidthBox(c, 150, func() {
									onSubmit(uiInput(c.Key("new-tag-"+t.ID), &w.newTagInput, inputProps{Placeholder: "+ 添加新标签...", Size: sizeSmall}).Label("添加标签输入框"), w.addTagFromInput)
								})
								if strings.TrimSpace(w.newTagInput) != "" {
									uiClickBtn(c, "添加标签", buttonProps{Size: sizeSmall}, w.addTagFromInput)
								}
							})
						}).Wrap().AlignSelf(ui.Stretch)
					})

					w.renderMarkdownSection(c, tk, t)
					w.renderSubtasksSection(c, tk, t)
					w.renderAttachmentsSection(c, tk)

					uiRow(c.Key("detail-sec-timestamps"), 12, func() {
						ui.Text(c, fmt.Sprintf("创建于 %s · 更新于 %s", t.CreatedAt.Local().Format("2006-01-02 15:04"), t.UpdatedAt.Local().Format("2006-01-02 15:04"))).Font("monospace").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
						if t.CompletedAt != nil {
							ui.Text(c, "· 完成于 "+t.CompletedAt.Local().Format("2006-01-02 15:04")).Font("monospace").FontSize(12).FontWeight(500).TextColor(tk.Primary).SingleLine()
						}
					}).Padding(8, 0, 0, 0).Wrap().AlignSelf(ui.Stretch)
				}).Padding(16, 18, 20, 18)
			})
		})
	})
	if !dialogOpen {
		w.ClearSelectedTask()
		c.Invalidate()
	}
}

func (w *Workbench) addTagFromInput() {
	if tag := strings.TrimSpace(w.newTagInput); tag != "" && !slices.Contains(w.editTags, tag) {
		w.editTags = append(w.editTags, tag)
		_ = w.SaveSelectedTask()
	}
	w.newTagInput = ""
}

func (w *Workbench) renderMarkdownSection(c *ui.Context, tk *uiTokens, t model.Task) {
	editArea := func(key, placeholder string, minRows int) {
		onChange(&w.editDescription, func() {
			uiTextArea(c.Key(key), &w.editDescription, textAreaProps{Placeholder: placeholder, MinRows: minRows, MaxRows: 12}).Label("任务详情描述输入框")
		}, func() { _ = w.SaveSelectedTask() })
	}
	previewBox := func(key, emptyMsg string) {
		if strings.TrimSpace(w.editDescription) == "" {
			ui.Text(c, emptyMsg).FontSize(13).TextColor(tk.TextTertiary)
		} else {
			uiMarkdown(c.Key(key), w.editDescription)
		}
	}
	uiCol(c.Key("detail-sec-markdown"), 8, func() {
		uiRowBetween(c, 8, func() {
			uiRow(c, 6, func() {
				ui.Icon(c, iconFileText()).FontSize(14).TextColor(tk.TextSecondary)
				ui.Text(c, "任务描述 (Markdown)").FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
			})
			ui.Segmented(c.Key("md-mode-"+t.ID), &w.mdMode, "编辑", "预览", "分栏").Label("Markdown 模式切换")
		})
		if w.mdMode == 0 || w.mdMode == 2 {
			ui.Row(c.Key("md-toolbar")).Gap(4).Wrap().Padding(4, 6).Radius(tk.BorderRadiusSM).Background(tk.FillQuaternary).Border(1, tk.BorderSecondary).AlignSelf(ui.Stretch).Children(func() {
				for _, tool := range markdownTools {
					btn := hoverBg(ui.ButtonBase(c.Key("md-tool-"+tool.Key)).Height(22).PaddingX(6).Radius(4).FontSize(11).Cursor(ui.CursorPointer).Label("格式 "+tool.Label), tk.FillSecondary)
					btn.TextColor(pick(btn.Hovered(), tk.Text, tk.TextSecondary)).Children(func() { ui.Text(c, tool.Label).SingleLine() })
					onClick(btn, func() {
						w.editDescription += pick(w.editDescription != "" && !strings.HasSuffix(w.editDescription, "\n"), "\n", "") + tool.Snippet
						_ = w.SaveSelectedTask()
					})
				}
			})
		}
		switch w.mdMode {
		case 0:
			editArea("detail-desc-"+t.ID, "输入任务详细说明，支持 Markdown 标题、列表、代码块、引用、链接...", 5)
		case 1:
			ui.Box(c.Key("md-preview-wrap")).Padding(12, 14).Radius(tk.BorderRadius).Background(tk.FillQuaternary).Border(1, tk.BorderSecondary).AlignSelf(ui.Stretch).Children(func() {
				previewBox("md-preview-"+t.ID, "暂无任务描述，切换到“编辑”模式可输入 Markdown 内容。")
			})
		case 2:
			ui.Row(c.Key("md-split-wrap")).Gap(10).AlignItems(ui.Stretch).AlignSelf(ui.Stretch).Children(func() {
				uiGrowCol(c, func() { editArea("detail-desc-split-"+t.ID, "输入 Markdown 内容...", 6) })
				ui.Box(c).Grow(1).Basis(0).MinWidth(0).Padding(10, 12).Radius(tk.BorderRadius).Background(tk.FillQuaternary).Border(1, tk.BorderSecondary).Children(func() {
					previewBox("md-split-preview-"+t.ID, "实时预览区域")
				})
			})
		}
	})
}

func (w *Workbench) renderSubtasksSection(c *ui.Context, tk *uiTokens, t model.Task) {
	doneCount, totalCount := 0, len(w.editSubtasks)
	for _, st := range w.editSubtasks {
		if st.Done {
			doneCount++
		}
	}
	uiCol(c.Key("detail-sec-subtasks"), 8, func() {
		uiRowBetween(c, 8, func() {
			uiRow(c, 6, func() {
				ui.Icon(c, iconSquareCheckBig()).FontSize(14).TextColor(tk.TextSecondary)
				ui.Text(c, fmt.Sprintf("子任务 (%d/%d)", doneCount, totalCount)).FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
			})
			if totalCount > 0 && doneCount == totalCount {
				uiTag(c, "子任务已全部完成", tagProps{Size: sizeSmall, Color: tagGreen})
			}
		})
		if totalCount > 0 {
			ui.Column(c).Gap(6).FillWidth().Children(func() {
				ui.Row(c).Justify(ui.End).Children(func() {
					ui.Text(c, fmt.Sprintf("%.0f%%", float32(doneCount)*100/float32(totalCount))).Font("monospace").FontSize(12).TextColor(tk.Text).SingleLine()
				})
				ui.Progress(c, float64(doneCount)/float64(totalCount)).FillWidth().Height(2).Background(tk.FillTertiary).TextColor(tk.Primary)
			})
			uiCol(c.Key("subtask-list-"+t.ID), 6, func() {
				moveFrom, moveTo, deleteAt := -1, -1, -1
				for i, sub := range w.editSubtasks {
					keyID := textOr(sub.ID, fmt.Sprintf("idx-%d", i))
					uiRow(c.Key("subtask-"+keyID), 8, func() {
						done := sub.Done
						ui.Checkbox(c.Key("cb-"+keyID), &done, "").Label("勾选子任务 " + sub.Title)
						if done != sub.Done {
							w.editSubtasks[i].Done = done
							_ = w.SaveSelectedTask()
						}
						if w.editingSubtaskID != "" && w.editingSubtaskID == keyID {
							saveEdited := func() {
								if tr := strings.TrimSpace(w.editingSubtaskTitle); tr != "" {
									w.editSubtasks[i].Title, w.editingSubtaskID, w.editingSubtaskTitle = tr, "", ""
									_ = w.SaveSelectedTask()
								}
							}
							ui.Box(c.Key("edit-sub-wrap-" + keyID)).Grow(1).MinWidth(0).Children(func() {
								onSubmit(uiInput(c.Key("edit-sub-inp-"+keyID), &w.editingSubtaskTitle, inputProps{Size: sizeSmall, Invalid: strings.TrimSpace(w.editingSubtaskTitle) == ""}).Label("编辑子任务输入框"), saveEdited)
							})
							onClick(uiButton(c.Key("save-sub-"+keyID), "保存", buttonProps{Variant: buttonPrimary, Size: sizeSmall, Disabled: strings.TrimSpace(w.editingSubtaskTitle) == ""}).Label("保存子任务 "+sub.Title), saveEdited)
							uiClickBtn(c.Key("cancel-sub-"+keyID), "取消", buttonProps{Size: sizeSmall}, func() { w.editingSubtaskID, w.editingSubtaskTitle = "", "" })
						} else {
							ui.Text(c, sub.Title).FontSize(13).TextColor(pick(sub.Done, tk.TextTertiary, tk.Text)).Grow(1)
							uiRow(c, 2, func() {
								uiClickIcon(c.Key("edit-btn-"+keyID), iconPencil(), actionIconProps{Title: "编辑子任务 " + sub.Title}, func() { w.editingSubtaskID, w.editingSubtaskTitle = keyID, sub.Title })
								if i > 0 {
									uiClickIcon(c.Key("up-btn-"+keyID), iconArrowUp(), actionIconProps{Title: "上移子任务 " + sub.Title}, func() { moveFrom, moveTo = i, i-1 })
								}
								if i < totalCount-1 {
									uiClickIcon(c.Key("down-btn-"+keyID), iconArrowDown(), actionIconProps{Title: "下移子任务 " + sub.Title}, func() { moveFrom, moveTo = i, i+1 })
								}
								uiClickIcon(c.Key("del-btn-"+keyID), iconTrash2(), actionIconProps{Danger: true, Title: "删除子任务 " + sub.Title}, func() { deleteAt = i })
							}).Shrink(0)
						}
					}).Padding(6, 10).Radius(tk.BorderRadiusSM).Background(tk.FillQuaternary).Border(1, tk.BorderSecondary).AlignSelf(ui.Stretch)
				}
				if deleteAt >= 0 && deleteAt < len(w.editSubtasks) {
					w.editSubtasks = slices.Delete(w.editSubtasks, deleteAt, deleteAt+1)
					_ = w.SaveSelectedTask()
				} else if moveFrom >= 0 && moveTo >= 0 && moveFrom < len(w.editSubtasks) && moveTo < len(w.editSubtasks) {
					w.editSubtasks[moveFrom], w.editSubtasks[moveTo] = w.editSubtasks[moveTo], w.editSubtasks[moveFrom]
					_ = w.SaveSelectedTask()
				}
			})
		}
		uiRow(c.Key("add-subtask-row-"+t.ID), 8, func() {
			addSub := func() {
				if title := strings.TrimSpace(w.newSubtaskTitle); title != "" {
					w.editSubtasks = append(w.editSubtasks, model.Subtask{ID: "sub-" + model.NewID(), Title: title})
					w.newSubtaskTitle = ""
					_ = w.SaveSelectedTask()
				}
			}
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				onSubmit(uiInput(c.Key("new-subtask-"+t.ID), &w.newSubtaskTitle, inputProps{Placeholder: "+ 输入新子任务标题...", Size: sizeSmall}).Label("新子任务输入框"), addSub)
			})
			uiClickBtn(c, "添加子任务", buttonProps{Size: sizeSmall, Disabled: strings.TrimSpace(w.newSubtaskTitle) == ""}, addSub)
		}).AlignSelf(ui.Stretch)
	})
}

func (w *Workbench) renderAttachmentsSection(c *ui.Context, tk *uiTokens) {
	atts := w.detailAttachments
	uiCol(c.Key("detail-sec-attachments"), 10, func() {
		uiRowBetween(c, 8, func() {
			uiRow(c, 6, func() {
				ui.Icon(c, iconPaperclip()).FontSize(14).TextColor(tk.TextSecondary)
				ui.Text(c, fmt.Sprintf("附件 (%d)", len(atts))).FontSize(12).FontWeight(600).TextColor(tk.TextTertiary)
			})
			uiClickBtn(c, "+ 导入附件", buttonProps{Size: sizeSmall, Disabled: w.IsBusy()}, w.PickAndImportAttachmentsToSelectedTask)
		})
		drop := ui.Column(c).Padding(12).Gap(4).Radius(tk.BorderRadius).Background(tk.FillQuaternary).Border(1, tk.BorderSecondary).BorderStyle(ui.BorderDashed).AlignItems(ui.Center).AlignSelf(ui.Stretch).Label("附件拖拽上传区")
		if drop.FileDragOver() {
			drop.Border(2, tk.Primary).Background(tk.PrimaryBg)
		}
		if dropped := drop.DroppedFiles(); len(dropped) > 0 {
			w.ImportAttachmentsToSelectedTask(dropped)
		}
		drop.Children(func() {
			uiRow(c, 6, func() {
				ui.Icon(c, iconUpload()).FontSize(14).TextColor(tk.TextTertiary)
				ui.Text(c, "将文件或图片拖拽到此处添加附件（单文件 ≤ 256 MB）").FontSize(12).TextColor(tk.TextTertiary)
			})
		})
		if len(atts) == 0 {
			return
		}
		if slices.ContainsFunc(atts, IsImageAttachment) {
			uiImageGroup(c, func(gallery *imageGallery) {
				for _, att := range atts {
					if !IsImageAttachment(att) {
						continue
					}
					thumb := ui.Column(c.Key("img-thumb-" + att.ID)).Gap(4).Width(116)
					thumb.Children(func() {
						bmp, inView := w.bitmapCache[att.ID], w.host.Dispatch == nil || thumb.InViewMargin(100)
						if inView {
							bmp = w.AttachmentBitmap(att)
						} else if bmp == nil && !w.bitmapFailed[att.ID] && thumb.Bounds().W == 0 {
							c.Invalidate()
						}
						if bmp == nil && !w.bitmapFailed[att.ID] && !inView {
							ui.Box(c).Width(116).Height(84).Background(tk.FillSecondary).Radius(tk.BorderRadius).Shrink(0).Label("图片预览 " + att.Name)
						} else {
							uiImage(c, bmp, imageProps{Width: 116, Height: 84, Gallery: gallery, Alt: att.Name, Loading: bmp == nil && !w.bitmapFailed[att.ID], Failed: w.bitmapFailed[att.ID]}).Label("图片预览 " + att.Name)
						}
						ui.Text(c, att.Name).FontSize(11).TextColor(tk.TextSecondary).SingleLine()
					})
				}
			}).Row().Wrap().Gap(10).AlignSelf(ui.Stretch)
		}
		uiCol(c, 6, func() {
			for _, att := range atts {
				uiRowBetween(c.Key("att-row-"+att.ID), 12, func() {
					uiRow(c, 8, func() {
						ui.Icon(c, pick(IsImageAttachment(att), iconImage(), iconFile())).FontSize(16).TextColor(tk.Primary).Shrink(0)
						ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, att.Name).FontSize(13).FontWeight(500).TextColor(tk.Text).SingleLine()
							ui.Text(c, fmt.Sprintf("%s · %s", formatByteSize(att.Size), att.MediaType)).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
						})
					}).Grow(1).MinWidth(0)
					uiRow(c, 4, func() {
						onClick(uiButton(c.Key("open-att-"+att.ID), "打开", buttonProps{Size: sizeSmall}).Label("打开附件 "+att.Name), func() { w.openAttachment(att) })
						onClick(uiButton(c.Key("reveal-att-"+att.ID), "Finder", buttonProps{Size: sizeSmall}).Label("在 Finder 中显示 "+att.Name), func() { w.openOrRevealAttachment(w.host.RevealPath, att) })
						onClick(uiButton(c.Key("export-att-"+att.ID), "另存为", buttonProps{Size: sizeSmall, Disabled: w.IsBusy()}).Label("导出附件 "+att.Name), func() { w.PickAndExportAttachment(att) })
						uiClickIcon(c.Key("rm-att-"+att.ID), iconTrash2(), actionIconProps{Danger: true, Title: "移除附件 " + att.Name}, func() { w.RemoveAttachmentFromSelectedTask(att.ID) })
					}).Shrink(0)
				}).Padding(12).Radius(12).Background(tk.FillTertiary)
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
	w.attachmentOpenErr, w.attachmentOpenTaskID = "", att.TaskID
	service, open := w.app.Attachments, w.host.OpenPath
	w.runAsyncTask("正在打开附件...", func(ctx context.Context) func() {
		err := service.OpenCopy(ctx, att.ID, open)
		return func() { w.attachmentOpenErr = operationError(err) }
	})
}

func (w *Workbench) openOrRevealAttachment(actionFn func(string) error, att model.Attachment) {
	if actionFn != nil {
		if p := w.AttachmentManagedPath(att); p != "" {
			_ = actionFn(p)
		}
	}
}

func formatByteSize(b int64) string {
	switch {
	case b >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(b)/(1024*1024))
	case b >= 1024:
		return fmt.Sprintf("%.1f KB", float64(b)/1024)
	default:
		return fmt.Sprintf("%d B", b)
	}
}
