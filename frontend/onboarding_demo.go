package frontend

import (
	"fmt"
	"strconv"
	"time"

	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

type tourPreviewTask struct {
	ID          string
	Title       string
	Status      model.Status
	Priority    model.Priority
	Tags        []string
	DueDate     string
	SubtaskDone int
	SubtaskAll  int
}

func tourPreviewTasks(now time.Time) [3][]tourPreviewTask {
	base := now.Local()
	due1 := base.AddDate(0, 0, 1).Format("2006-01-02")
	due3 := base.AddDate(0, 0, 3).Format("2006-01-02")
	return [3][]tourPreviewTask{
		{
			{
				ID:       "preview-drag",
				Title:    "把任务拖到「进行中」推进状态",
				Status:   model.Planned,
				Priority: model.High,
				Tags:     []string{"看板", "效率"},
				DueDate:  due3,
			},
			{
				ID:       "preview-shortcuts",
				Title:    "按 ⌘K 搜索一切，或双击顶部标签改名",
				Status:   model.Planned,
				Priority: model.Medium,
				Tags:     []string{"快捷键"},
			},
		},
		{
			{
				ID:          "preview-detail",
				Title:       "点击卡片：体验 Markdown、子任务与附件",
				Status:      model.InProgress,
				Priority:    model.Urgent,
				Tags:        []string{"详情", "Markdown"},
				DueDate:     due1,
				SubtaskDone: 1,
				SubtaskAll:  3,
			},
		},
		{
			{
				ID:       "preview-done",
				Title:    "完成本季目标复盘与本地备份",
				Status:   model.Done,
				Priority: model.Low,
				Tags:     []string{"里程碑"},
			},
		},
	}
}

// renderTourPreviewBoard renders a read-only in-memory Kanban backdrop during
// the Spotlight Tour when the workspace has no projects yet.
func (w *Workbench) renderTourPreviewBoard(c *ui.Context, tk *uiTokens) {
	columns := tourPreviewTasks(w.now())
	uiCol(c.Key("tour-preview-header"), 0, func() {
		uiRowBetween(c, 16, func() {
			uiRow(c, 8, func() {
				ui.Row(c.Key("tour-preview-proj-pill")).Height(36).Padding(0, 14).Gap(6).Radius(40).AlignItems(ui.Center).Background(tk.FillTertiary).Children(func() {
					uiIconBox(c, iconSparkles(), tk.Primary)
					ui.Text(c, "示例项目").FontSize(14).FontWeight(600).TextColor(tk.Text).SingleLine()
					ui.Text(c, "1/4").Font("monospace").FontSize(13).TextColor(tk.TextSecondary).SingleLine()
				})
			})
			uiRow(c, 8, func() {
				ui.Row(c).Height(28).PaddingX(11).Gap(5).Radius(40).AlignItems(ui.Center).Background(tk.FillTertiary).TextColor(tk.TextSecondary).Children(func() {
					ui.Icon(c, iconArrowDownWideNarrow()).FontSize(13)
					ui.Text(c, "按优先级排序").FontSize(13).SingleLine()
				})
			}).Shrink(0)
		})
	}).Padding(16, 48, 16, 48)

	lanes := ui.Row(c.Key("tour-preview-lanes")).Grow(1).Basis(0).MinWidth(0).Padding(0, 48, 36, 48).Gap(24).AlignItems(ui.Stretch).AlignSelf(ui.Stretch)
	w.recordTourTarget("board-lanes", lanes)
	lanes.Children(func() {
		specs := []boardColumnSpec{
			{model.Planned, "计划"},
			{model.InProgress, "进行中"},
			{model.Done, "已完成"},
		}
		for i, col := range specs {
			tasks := columns[i]
			ui.Column(c.Key("tour-preview-col-"+string(col.Status))).Grow(1).Basis(0).MinWidth(200).AlignSelf(ui.Stretch).Radius(24).Background(tk.FillTertiary).Padding(16, 12).Children(func() {
				uiRow(c, 12, func() {
					uiH2(c, tk, col.Title)
					ui.Text(c, strconv.Itoa(len(tasks))).Font("monospace").FontSize(14).FontWeight(500).TextColor(tk.TextSecondary).SingleLine()
				}).Padding(0, 8, 12, 8)
				uiCol(c, 10, func() {
					for _, t := range tasks {
						cardBg := pick(tk.Dark, tk.FillSecondary, tk.BgElevated)
						card := ui.Column(c.Key("tour-preview-card-"+t.ID)).Padding(16, 18).Gap(10).Radius(16).Background(cardBg).AlignSelf(ui.Stretch)
						if tk.Dark {
							card.Border(1, tk.BorderSecondary)
						}
						if t.ID == "preview-detail" {
							w.recordTourTarget("board-highlight-card", card)
						}
						card.Children(func() {
							ui.Text(c, t.Title).FontSize(15).FontWeight(pick(t.Status == model.Done, 500, 600)).TextColor(pick(t.Status == model.Done, tk.TextSecondary, tk.Text))
							uiRow(c, 6, func() {
								pLabel, pFg, pBg, _ := priorityPillSpec(tk, t.Priority)
								ui.Row(c).Height(22).PaddingX(8).Radius(6).Background(pBg).AlignItems(ui.Center).Children(func() {
									ui.Text(c, pLabel).FontSize(12).FontWeight(500).TextColor(pFg).SingleLine()
								})
								for _, tag := range t.Tags {
									ui.Row(c).Height(22).PaddingX(8).Radius(6).Background(tk.FillTertiary).AlignItems(ui.Center).Children(func() {
										ui.Text(c, "#"+tag).FontSize(12).TextColor(tk.TextSecondary).SingleLine()
									})
								}
							}).Wrap()
							if t.DueDate != "" || t.SubtaskAll > 0 {
								uiRow(c, 12, func() {
									if t.DueDate != "" {
										uiRow(c, 4, func() {
											ui.Icon(c, iconCalendar()).FontSize(12).TextColor(tk.TextSecondary)
											ui.Text(c, t.DueDate).Font("monospace").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
										})
									}
									if t.SubtaskAll > 0 {
										uiRow(c, 4, func() {
											ui.Icon(c, iconSquareCheckBig()).FontSize(12).TextColor(tk.TextSecondary)
											ui.Text(c, fmt.Sprintf("%d/%d", t.SubtaskDone, t.SubtaskAll)).Font("monospace").FontSize(12).TextColor(tk.TextSecondary).SingleLine()
										})
									}
								})
							}
						})
					}
				}).Grow(1).AlignSelf(ui.Stretch)
			})
		}
	})
}
