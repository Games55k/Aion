package frontend

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

func (w *Workbench) renderProjectsView(c *ui.Context, tk *uiTokens, archived bool) {
	list := pick(archived, w.archivedProjects, w.activeProjects)
	title, pageKey := pick(archived, "已归档项目", "所有项目"), pick(archived, "projects-page-archived", "projects-page-all")

	ui.Scroll(c.Key(pageKey)).Fill().Background(tk.BgLayout).PaddingTop(w.contentTopInset).ScrollbarInsets(w.contentTopInset, 0, 0, 0).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Padding(40, 48, 56, 48).Gap(32).WidthPercent(100).MaxWidth(1120).Children(func() {
				uiRowBetween(c, 16, func() {
					uiH2(c.Key("projects-title-"+pageKey), tk, title)
					uiRow(c, 12, func() {
						if archived {
							uiClickBtn(c, "返回所有项目", buttonProps{}, func() { w.NavigateTo(NavAllProjects) })
							return
						}
						if len(w.archivedProjects) > 0 {
							onClick(uiButton(c, fmt.Sprintf("已归档 (%d)", len(w.archivedProjects)), buttonProps{}).Label("已归档项目"), func() { w.NavigateTo(NavArchivedProjects) })
						}
						uiClickBtn(c, "新建项目", buttonProps{Variant: buttonPrimary}, w.OpenCreateProjectModal)
					}).Shrink(0)
				})

				if len(list) == 0 {
					ui.Column(c).Padding(48, 0).Gap(16).AlignItems(ui.Start).Children(func() {
						ui.Text(c, pick(archived, "暂无已归档项目", "还没有任何项目")).FontSize(16).TextColor(tk.TextSecondary)
						uiClickBtn(c, pick(archived, "查看所有活跃项目", "创建第一个项目"), buttonProps{Variant: pick(archived, buttonDefault, buttonPrimary)}, pick(archived, func() { w.NavigateTo(NavAllProjects) }, w.OpenCreateProjectModal))
					})
					return
				}

				uiCol(c.Key("projects-cards-list-"+pageKey), 12, func() {
					for _, proj := range list {
						w.renderProjectCard(c.Key(proj.ID), tk, proj, archived)
					}
				})
			})
		})
	})
}

func (w *Workbench) renderProjectCard(c *ui.Context, tk *uiTokens, p model.Project, archived bool) {
	sum := w.projectSummaries[p.ID]
	card := hoverBg(ui.Column(c).Padding(20, 24).Gap(16).Radius(20).Background(tk.FillTertiary).AlignSelf(ui.Stretch).Cursor(ui.CursorPointer).Focusable().Label("项目卡片 "+p.Name), tk.FillSecondary)
	if w.projectsRestoreFocusID == p.ID {
		w.projectsRestoreFocusID = ""
		card.Focus()
	}

	actionClicked := false
	card.Children(func() {
		uiRowBetween(c, 16, func() {
			uiRow(c, 16, func() {
				ui.Box(c).Size(40, 40).Radius(12).Background(tk.BgElevated).Center().Shrink(0).Children(func() { uiIconBox(c, ProjectIconSVG(p.Icon), tk.Text) })
				uiGrowCol(c, func() {
					uiRow(c, 8, func() {
						ui.Text(c.Key("proj-card-title-"+p.ID), p.Name).FontSize(16).FontWeight(600).TextColor(tk.Text).SingleLine()
						if p.Archived {
							ui.Text(c, "已归档").FontSize(14).FontWeight(500).TextColor(tk.Primary).SingleLine()
						}
					})
					if desc := strings.TrimSpace(p.Description); desc != "" {
						ui.Text(c, desc).FontSize(14).TextColor(tk.TextSecondary).SingleLine()
					}
				}).Gap(4)
			}).Grow(1).MinWidth(0)
			uiRow(c, 8, func() {
				if uiButton(c.Key("edit-"+p.ID), "编辑", buttonProps{Variant: buttonText, Size: sizeSmall}).Label("编辑项目 " + p.Name).Clicked() {
					actionClicked = true
					w.OpenEditProjectModal(p)
				}
				if uiButton(c.Key(pick(archived, "unarchive-", "archive-")+p.ID), pick(archived, "恢复归档", "归档"), buttonProps{Variant: buttonText, Size: sizeSmall}).Label(pick(archived, "恢复归档 ", "归档项目 ") + p.Name).Clicked() {
					actionClicked = true
					w.setProjectArchived(p.ID, !archived)
				}
				if uiButton(c.Key("trash-"+p.ID), "移入回收站", buttonProps{Variant: buttonText, Size: sizeSmall, Danger: true}).Label("移入回收站 " + p.Name).Clicked() {
					actionClicked = true
					w.SoftDeleteProject(p.ID)
				}
			}).Shrink(0)
		})
		uiRowBetween(c, 16, func() {
			ui.Text(c, fmt.Sprintf("计划 %d · 进行中 %d · 已完成 %d", sum.Planned, sum.InProgress, sum.Done)).Font("monospace").FontSize(14).TextColor(tk.TextSecondary).SingleLine()
			uiRow(c, 16, func() {
				if sum.Total > 0 {
					ui.Text(c, fmt.Sprintf("%d%%", sum.Done*100/sum.Total)).Font("monospace").FontSize(14).FontWeight(600).TextColor(tk.Primary).SingleLine()
				}
				ui.Text(c, p.UpdatedAt.Local().Format("2006-01-02 15:04")).Font("monospace").FontSize(14).TextColor(tk.TextSecondary).SingleLine()
			}).Shrink(0)
		})
	})

	if (card.Clicked() && !actionClicked) || (card.Focused() && (card.Shortcut(0, ui.KeyEnter) || card.Shortcut(0, ui.KeySpace))) {
		w.SelectProject(p.ID)
	}
}

func (w *Workbench) renderProjectModal(c *ui.Context, tk *uiTokens) {
	if !w.projectModalOpen {
		return
	}
	editing := w.projectModalEditID != ""
	uiModal(c.Key("project-modal"), &w.projectModalOpen, modalProps{
		Title: pick(editing, "编辑项目", "新建项目"), Width: 480, MotionOrigin: &w.projectModalAnchor,
		OkText: pick(editing, "保存修改", "创建项目"), CancelText: "取消",
	}, func() {
		uiCol(c, 14, func() {
			uiAlertIf(w.projectModalErr != "", c.Key("project-modal-err"), w.projectModalErr, alertProps{Type: alertError})
			name := uiFieldInput(c.Key("project-modal-name-sec"), tk, "项目名称 *", &w.projectModalName, inputProps{
				Placeholder: "输入项目名称（例如：Aion 桌面端研发）",
				Invalid:     w.projectModalErr != "" && strings.TrimSpace(w.projectModalName) == "",
			}, "项目名称输入框")
			if w.projectModalSelectName {
				name.Focus().SetTextSelection(0, utf8.RuneCountInString(w.projectModalName))
				w.projectModalSelectName = false
			}
			onChanged(name, func() { w.projectModalErr = "" })
			onSubmit(name, func() { w.SubmitProjectModal() })
			uiField(c.Key("project-modal-icon-sec"), tk, "项目图标", func() {
				ui.Row(c).Gap(6).Wrap().AlignSelf(ui.Stretch).Children(func() {
					for _, opt := range ProjectIconOptions {
						active := w.projectModalIcon == opt.Key
						btn := ui.ButtonBase(c.Key("icon-"+opt.Key)).Padding(8, 12).Gap(8).Radius(12).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("图标 " + opt.Label).
							Background(pick(active, tk.PrimaryBg, tk.FillTertiary)).TextColor(pick(active, tk.Primary, tk.TextSecondary))
						btn.Children(func() {
							ui.Icon(c, opt.SVG()).FontSize(14)
							ui.Text(c, opt.Label).FontSize(12).SingleLine()
						})
						onClick(btn, func() { w.projectModalIcon = opt.Key })
					}
				})
			})
			uiFieldTextArea(c.Key("project-modal-desc-sec"), tk, "项目简介", &w.projectModalDesc, textAreaProps{Placeholder: "补充项目目标、交付物或备注说明（可选）", MinRows: 3, MaxRows: 5}, "项目简介输入框")
		})
	}, func() { w.SubmitProjectModal() })
}
