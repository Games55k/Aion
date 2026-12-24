package frontend

import (
	"context"

	"aion/backend"
	"aion/backend/model"

	"github.com/egoist/mygo/ui"
)

const defaultProjectIcon = "folder"

func (w *Workbench) DismissOnboarding() {
	if w.IsRestoring() {
		return
	}
	next := backend.OnboardingState{
		Version:   backend.OnboardingVersion,
		Dismissed: true,
	}
	w.onboarding = next
	w.onboardingVisible = false
	_ = w.app.Settings.SetOnboarding(context.Background(), next)
}

func (w *Workbench) ExitDemoBoardOnly() {
	w.demoMode = false
	if w.demoBoard != nil {
		w.demoBoard.closeDetail()
	}
}

func (w *Workbench) OpenQuickStart() {
	if w.IsRestoring() {
		return
	}
	w.ExitDemoBoardOnly()
	w.onboardingVisible = true
	w.NavigateTo(NavFocus)
}

func (w *Workbench) EnterDemoBoard() {
	if w.IsRestoring() || w.hasOpenModal() {
		return
	}
	if w.demoBoard == nil {
		w.demoBoard = newDemoBoardState(w.now())
	}
	w.demoMode = true
	w.demoModeEpoch = w.currentDataEpoch()
}

func (w *Workbench) isDemoModeActive() bool {
	return w.demoMode && w.demoBoard != nil && w.demoModeEpoch == w.currentDataEpoch()
}

func (w *Workbench) ExitDemoBoard() {
	w.ExitDemoBoardOnly()
	if !w.onboarding.Dismissed {
		w.onboardingVisible = true
	}
	w.NavigateTo(NavFocus)
}

func (w *Workbench) OpenJobQuickStart() {
	if w.IsRestoring() {
		return
	}
	w.ExitDemoBoardOnly()
	if !w.IsModuleVisible("job_applications") {
		w.SetModuleVisible("job_applications", true)
	}
	w.SwitchModule("job_applications")
	w.OpenJobCreateModal()
}

func (w *Workbench) renderOnboardingCard(c *ui.Context, tk *uiTokens) {
	isEmptyWorkspace := len(w.activeProjects) == 0 && len(w.jobApps) == 0
	subtitle := pick(isEmptyWorkspace,
		"从第一条任务开始，或打开纯内存示例看板熟悉操作",
		"快速回顾 Aion 核心操作，随时可打开纯内存示例看板试玩",
	)
	taskBtnLabel := pick(len(w.focusTasks) > 0, "新建任务", "新建第一条任务")
	jobBtnLabel := pick(w.IsModuleVisible("job_applications"), "记录求职投递", "启用并追踪求职")

	ui.Column(c.Key("onboarding-card")).Padding(20, 24).Gap(16).Radius(20).Background(tk.FillTertiary).Border(1, tk.BorderSecondary).AlignSelf(ui.Stretch).Children(func() {
		uiRowBetween(c.Key("onboarding-header"), 12, func() {
			uiCol(c, 4, func() {
				uiRow(c, 8, func() {
					ui.Icon(c, iconSparkles()).FontSize(17).TextColor(tk.Primary).Shrink(0)
					ui.Text(c, "快速开始").FontSize(17).FontWeight(700).TextColor(tk.Text).SingleLine()
				})
				ui.Text(c, subtitle).FontSize(13).TextColor(tk.TextSecondary)
			}).Grow(1).MinWidth(0)
			onClick(uiButton(c.Key("onboarding-dismiss"), "关闭", buttonProps{Variant: buttonText, Size: sizeSmall}).Label("关闭快速开始引导"), w.DismissOnboarding)
		})

		ui.Row(c.Key("onboarding-tips")).Gap(12).Wrap().AlignSelf(ui.Stretch).Children(func() {
			for _, tip := range []struct {
				key, title, desc string
				icon             *ui.SVG
			}{
				{"board", "项目看板", "拖拽推进状态、悬停快捷移动、双击标签改名", iconFolderKanban()},
				{"detail", "任务详情", "点击卡片编辑 Markdown、子任务与本地附件", iconSquarePen()},
				{"keyboard", "键盘优先", "⌘K 全局命令面板、⌘1/2/3/, 切页、⌘F 筛选", iconTerminal()},
			} {
				ui.Column(c.Key("onboarding-tip-"+tip.key)).Grow(1).Basis(0).MinWidth(220).Padding(12, 14).Gap(6).Radius(14).Background(pick(tk.Dark, tk.FillSecondary, tk.BgElevated)).Border(1, tk.BorderSecondary).Children(func() {
					uiRow(c, 6, func() {
						ui.Icon(c, tip.icon).FontSize(14).TextColor(tk.Primary).Shrink(0)
						ui.Text(c, tip.title).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
					})
					ui.Text(c, tip.desc).FontSize(12).LineHeight(1.5).TextColor(tk.TextSecondary)
				})
			}
		})

		ui.Row(c.Key("onboarding-actions")).Gap(8).Wrap().AlignItems(ui.Center).AlignSelf(ui.Stretch).Children(func() {
			onClick(uiButton(c.Key("onboarding-new-task"), taskBtnLabel, buttonProps{Variant: buttonPrimary, Size: sizeSmall}), func() {
				w.OpenCreateTaskModal(model.Planned)
			})
			onClick(uiButton(c.Key("onboarding-demo-board"), "查看示例看板", buttonProps{Size: sizeSmall}), w.EnterDemoBoard)
			onClick(uiButton(c.Key("onboarding-new-project"), "新建项目", buttonProps{Size: sizeSmall}), w.OpenCreateProjectModal)
			onClick(uiButton(c.Key("onboarding-new-job"), jobBtnLabel, buttonProps{Size: sizeSmall}), w.OpenJobQuickStart)
			onClick(uiButton(c.Key("onboarding-restore-backup"), "从备份恢复", buttonProps{Variant: buttonText, Size: sizeSmall}), func() {
				w.NavigateTo(NavSettings)
			})
		})
	})
}
