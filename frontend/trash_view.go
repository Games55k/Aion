package frontend

import (
	"fmt"
	"strings"

	"aion/backend/jobapplications"
	"aion/backend/model"
	"aion/backend/projects"

	"github.com/egoist/mygo/ui"
)

var trashKindOptions = []selectOption{
	{Value: "", Label: "全部类型"},
	{Value: projects.TrashProject, Label: "仅看项目"},
	{Value: projects.TrashTask, Label: "仅看任务"},
	{Value: jobapplications.TrashKind, Label: "仅看求职投递"},
}

type trashDerived struct {
	deletedProjects map[string]string
	filtered        []model.TrashItem
}

func (w *Workbench) ensureTrashDerived() *trashDerived {
	d := &trashDerived{filtered: w.filterTrashItems()}
	if len(w.trashItems) > 0 {
		d.deletedProjects = make(map[string]string)
		for _, it := range w.trashItems {
			if it.Kind == projects.TrashProject {
				d.deletedProjects[it.ID] = it.Name
			}
		}
	}
	return d
}

func (w *Workbench) filterTrashItems() []model.TrashItem {
	query := strings.ToLower(strings.TrimSpace(w.trashSearch))
	if len(w.trashItems) == 0 || (query == "" && w.trashKindFilter == "") {
		return w.trashItems
	}
	out := make([]model.TrashItem, 0, len(w.trashItems))
	for _, it := range w.trashItems {
		if (w.trashKindFilter == "" || it.Kind == w.trashKindFilter) &&
			(query == "" || model.ContainsFold(it.Name, query) || model.ContainsFold(w.projectNames[it.ProjectID], query)) {
			out = append(out, it)
		}
	}
	return out
}

func (w *Workbench) renderTrashView(c *ui.Context, tk *uiTokens) {
	tc := w.ensureTrashDerived()
	deletedProjects, filtered := tc.deletedProjects, tc.filtered

	ui.Scroll(c).Fill().Background(tk.BgLayout).PaddingTop(w.contentTopInset).ScrollbarInsets(w.contentTopInset, 0, 0, 0).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Padding(40, 48, 56, 48).Gap(28).WidthPercent(100).MaxWidth(960).Children(func() {
				uiRowBetween(c, 16, func() {
					uiRow(c, 12, func() {
						uiH2(c, tk, "回收站")
						ui.Text(c, fmt.Sprintf("共 %d 项", len(w.trashItems))).Font("monospace").FontSize(14).TextColor(tk.TextSecondary).SingleLine()
					})
					if len(w.trashItems) > 0 && uiButton(c, "清空回收站", buttonProps{Danger: true, Disabled: w.IsBusy()}).Clicked() {
						w.confirmClearTrashOpen = true
					}
				})

				uiRow(c, 12, func() {
					bSearch, bKind := w.trashSearch, w.trashKindFilter
					uiWidthBox(c, 240, func() {
						uiSearchBar(c, &w.trashSearch, searchBarProps{Placeholder: "搜索", Size: sizeSmall}).Label("搜索回收站")
					})
					uiWidthBox(c, 140, func() {
						uiSelect(c.Key("trash-kind-filter"), &w.trashKindFilter, selectProps{Size: sizeSmall, Options: trashKindOptions}).Label("回收站类型筛选")
					})
					if w.trashSearch != bSearch || w.trashKindFilter != bKind {
						filtered = w.filterTrashItems()
					}
					if strings.TrimSpace(w.trashSearch) != "" || w.trashKindFilter != "" {
						ui.Text(c, fmt.Sprintf("匹配 %d / %d 项", len(filtered), len(w.trashItems))).Font("monospace").FontSize(14).TextColor(tk.TextSecondary).SingleLine()
						if uiButton(c, "清除筛选", buttonProps{Variant: buttonText, Size: sizeSmall}).Clicked() {
							w.trashSearch, w.trashKindFilter = "", ""
							filtered = w.filterTrashItems()
						}
					}
				}).AlignSelf(ui.Stretch)

				if len(filtered) == 0 {
					ui.Column(c).Padding(48, 0).AlignItems(ui.Start).Children(func() {
						ui.Text(c, pick(len(w.trashItems) > 0, "没有匹配的条目", "回收站为空")).FontSize(16).TextColor(tk.TextSecondary)
					})
					return
				}

				uiCol(c, 8, func() {
					for _, item := range filtered {
						_, parentInTrash := deletedProjects[item.ProjectID]
						w.renderTrashRow(c.Key(item.Kind+"-"+item.ID), tk, item, parentInTrash)
					}
				})
			})
		})
	})
}

func (w *Workbench) renderTrashRow(c *ui.Context, tk *uiTokens, item model.TrashItem, parentInTrash bool) {
	iconSVG, tagText, tc, hint := iconFolder(), "项目", tagPurple, "恢复项目将同时恢复随该项目一起删除的任务"
	switch item.Kind {
	case projects.TrashTask:
		iconSVG, tagText, tc, hint = iconCheckCheck(), "任务", tagBlue, ""
		if p := w.projectNames[item.ProjectID]; p != "" {
			hint = "所属项目: " + p
		}
	case jobapplications.TrashKind:
		iconSVG, tagText, tc, hint = iconBriefcase(), "求职投递", tagCyan, "恢复后将保留该投递的完整时间线历史"
	}

	uiRowBetween(c, 16, func() {
		uiRow(c, 12, func() {
			ui.Box(c).Size(36, 36).Radius(tk.BorderRadiusSM).Background(tk.FillTertiary).Center().Shrink(0).Children(func() {
				ui.Icon(c, iconSVG).FontSize(18).TextColor(tk.TextSecondary)
			})
			uiGrowCol(c, func() {
				uiRow(c, 8, func() {
					uiTag(c, tagText, tagProps{Size: sizeSmall, Color: tc})
					ui.Text(c, item.Name).FontSize(15).FontWeight(600).TextColor(tk.Text).SingleLine()
					if item.Kind == projects.TrashTask && parentInTrash {
						uiTag(c, "所属项目也在回收站中", tagProps{Size: sizeSmall, Color: tagWarning})
					}
				}).Wrap()
				meta := "删除于 " + item.DeletedAt.Local().Format("2006-01-02 15:04:05")
				ui.Text(c, pick(hint != "", hint+" · "+meta, meta)).FontSize(12).TextColor(tk.TextTertiary).SingleLine()
			}).Gap(4)
		}).Grow(1).MinWidth(0)
		uiRow(c, 8, func() {
			onClick(uiButton(c.Key("restore-"+item.ID), "恢复", buttonProps{Size: sizeSmall, Disabled: w.IsBusy()}).Label("恢复 "+item.Name), func() { w.RestoreTrashItem(item) })
			onClick(uiButton(c.Key("perm-del-"+item.ID), "彻底删除", buttonProps{Size: sizeSmall, Danger: true, Disabled: w.IsBusy()}).Label("彻底删除 "+item.Name), func() { cp := item; w.confirmPermDeleteItem, w.confirmPermDeleteOpen = &cp, true })
		}).Shrink(0)
	}).Padding(14, 18).Radius(tk.BorderRadius).Background(tk.BgContainer).Border(1, tk.BorderSecondary)
}

func (w *Workbench) renderTrashModals(c *ui.Context, tk *uiTokens) {
	uiModal(c, &w.trashParentErrModalOpen, modalProps{Title: "无法单独恢复任务：所属项目仍在回收站中", Width: 480, OkText: "一并恢复项目与任务", CancelText: "暂不恢复"}, func() {
		taskTitle, projTitle := "", ""
		if w.trashOrphanTask != nil {
			taskTitle, projTitle = w.trashOrphanTask.Name, w.projectNames[w.trashOrphanTask.ProjectID]
		}
		if projTitle == "" && w.trashOrphanParent != nil {
			projTitle = w.trashOrphanParent.Name
		}
		ui.Column(c).Gap(10).AlignSelf(ui.Stretch).Children(func() {
			uiAlert(c, "所属项目处于已删除状态", alertProps{Type: alertWarning, Description: fmt.Sprintf("任务「%s」所属的项目「%s」仍在回收站中，请先恢复所属项目，才能恢复该任务。", taskTitle, projTitle)})
			ui.Text(c, "点击“一并恢复项目与任务”将立即恢复该项目及其关联任务。").FontSize(13).TextColor(tk.TextSecondary)
		})
	}, w.RestoreOrphanTaskWithParent)

	uiModal(c, &w.confirmPermDeleteOpen, modalProps{Title: "彻底删除条目", Width: 460, OkText: "确认彻底删除", CancelText: "取消"}, func() {
		desc := "即将永久删除所选条目及其本地附件，此操作无法恢复。"
		if it := w.confirmPermDeleteItem; it != nil {
			switch it.Kind {
			case projects.TrashProject:
				desc = fmt.Sprintf("即将永久删除项目及其下属所有任务「%s」与本地附件，此操作无法恢复。", it.Name)
			case jobapplications.TrashKind:
				desc = fmt.Sprintf("即将永久删除投递记录「%s」及其全部流程时间线，此操作无法恢复。", it.Name)
			default:
				desc = fmt.Sprintf("即将永久删除任务「%s」及其本地附件，此操作无法恢复。", it.Name)
			}
		}
		uiAlert(c, "此操作不可撤销", alertProps{Type: alertError, Description: desc})
	}, w.ConfirmPermanentDelete)

	uiModal(c, &w.confirmClearTrashOpen, modalProps{Title: "清空回收站确认", Width: 460, OkText: "确认清空回收站", CancelText: "取消"}, func() {
		uiAlert(c, "清空后无法恢复", alertProps{Type: alertError, Description: fmt.Sprintf("即将永久删除回收站中的全部 %d 项内容（包括项目、任务、求职投递及关联数据）。", len(w.trashItems))})
	}, w.ConfirmClearTrash)
}
