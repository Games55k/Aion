package frontend

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func displayVersionNumber(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

func formatMegabytes(bytes int64) string {
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
}

func hasSidebarUpdateIndicator(info UpdateCapability) bool {
	if info.IsDev || !info.CanSelfUpdate {
		return false
	}
	switch info.Status {
	case UpdateDownloading, UpdateInstalling, UpdateReady:
		return true
	}
	return displayVersionNumber(info.AvailableVersion) != "" || displayVersionNumber(info.InstalledVersion) != ""
}

func sidebarUpdateTooltip(info UpdateCapability) string {
	installedVer := displayVersionNumber(info.InstalledVersion)
	availVer := displayVersionNumber(info.AvailableVersion)
	switch {
	case info.Status == UpdateReady || installedVer != "":
		ver := installedVer
		if ver == "" {
			ver = availVer
		}
		if ver != "" {
			return fmt.Sprintf("v%s 已安装，点击重启更新", ver)
		}
		return "更新已就绪，点击重启更新"
	case info.Status == UpdateInstalling:
		if availVer != "" {
			return fmt.Sprintf("正在安装更新 v%s", availVer)
		}
		return "正在安装更新"
	case info.Status == UpdateDownloading:
		label := "正在下载更新"
		if availVer != "" {
			label = fmt.Sprintf("正在下载更新 v%s", availVer)
		}
		if info.TotalBytes > 0 {
			pct := min(max(int(info.DownloadedBytes*100/info.TotalBytes), 0), 100)
			return fmt.Sprintf("%s (%d%%)", label, pct)
		}
		return label
	case info.Status == UpdateError && availVer != "":
		return fmt.Sprintf("更新 v%s 失败，点击重试", availVer)
	case availVer != "":
		return fmt.Sprintf("发现新版本 v%s，点击查看更新", availVer)
	default:
		return "软件更新"
	}
}

func (w *Workbench) renderSidebarUpdateButton(c *ui.Context, tk *uiTokens, info UpdateCapability) {
	tip := sidebarUpdateTooltip(info)
	b := ui.ButtonBase(c.Key("sidebar-update-btn")).Size(32, 32).Radius(40).
		Center().Shrink(0).Cursor(ui.CursorPointer).Transition(buttonTransition).
		Label(tip)

	isProgress := info.Status == UpdateDownloading || info.Status == UpdateInstalling
	isError := info.Status == UpdateError
	state := stateOfButton(b)
	fg, bg := tk.Success, tk.SuccessFillQuaternary
	if isProgress {
		fg, bg = tk.Primary, tk.PrimaryFillQuaternary
	} else if isError {
		fg, bg = tk.Warning, tk.WarningFillQuaternary
	}
	switch state {
	case buttonHover, buttonActive:
		switch {
		case isProgress:
			bg = tk.PrimaryFillTertiary
		case isError:
			bg = tk.WarningFillTertiary
		default:
			bg = tk.SuccessFillTertiary
		}
	}
	b.Background(bg).TextColor(fg)
	b.Children(func() {
		uiIconBox(c, iconCircleArrowUp(), fg)
	})
	if rect := b.Bounds(); rect.W > 0 && rect.H > 0 {
		w.updateBtnRect = rect
	}
	if !w.updateModalOpen && w.updateModalRestoreFocus {
		w.updateModalRestoreFocus = false
		b.Focus()
	}
	uiTooltip(c, b, tip)
	if b.Clicked() {
		w.updateModalFromBadge = true
		w.OpenUpdateModal()
	}
}

type updateModalOriginState struct {
	wasOpen   bool
	fromBadge bool
}

type updateModalHeaderSpec struct {
	icon  *ui.SVG
	color ui.Color
	title string
	badge string
}

func resolveUpdateModalHeader(info UpdateCapability, curVer, availVer, installedVer string, tk *uiTokens) updateModalHeaderSpec {
	switch {
	case info.IsDev || curVer == "":
		return updateModalHeaderSpec{
			icon:  iconInfoMedium(),
			color: tk.TextSecondary,
			title: "当前为开发构建",
		}
	case !info.CanSelfUpdate:
		return updateModalHeaderSpec{
			icon:  iconTriangleAlertMedium(),
			color: tk.Warning,
			title: "当前安装位置不可写",
		}
	case info.Status == UpdateReady || installedVer != "":
		ver := installedVer
		if ver == "" {
			ver = availVer
		}
		badge := ""
		if ver != "" {
			badge = "v" + ver
		}
		return updateModalHeaderSpec{
			icon:  iconCircleCheckMedium(),
			color: tk.Green,
			title: "更新已准备就绪",
			badge: badge,
		}
	case info.Status == UpdateDownloading:
		badge := ""
		if availVer != "" {
			badge = "v" + availVer
		}
		return updateModalHeaderSpec{
			icon:  iconCircleArrowUpMedium(),
			color: tk.Primary,
			title: "正在下载更新…",
			badge: badge,
		}
	case info.Status == UpdateInstalling:
		badge := ""
		if availVer != "" {
			badge = "v" + availVer
		}
		return updateModalHeaderSpec{
			icon:  iconCircleArrowUpMedium(),
			color: tk.Primary,
			title: "正在安装更新…",
			badge: badge,
		}
	case info.Status == UpdateChecking:
		badge := ""
		if curVer != "" {
			badge = "v" + curVer
		}
		return updateModalHeaderSpec{
			icon:  iconCircleArrowUpMedium(),
			color: tk.Primary,
			title: "正在检查更新…",
			badge: badge,
		}
	case info.Status == UpdateError:
		badge := ""
		if availVer != "" {
			badge = "v" + availVer
		}
		return updateModalHeaderSpec{
			icon:  iconCircleXMedium(),
			color: tk.Error,
			title: "更新未能完成",
			badge: badge,
		}
	case availVer != "":
		return updateModalHeaderSpec{
			icon:  iconCircleArrowUpMedium(),
			color: tk.Primary,
			title: "发现新版本",
			badge: "v" + availVer,
		}
	case info.Status == UpdateUpToDate:
		badge := ""
		if curVer != "" {
			badge = "v" + curVer
		}
		return updateModalHeaderSpec{
			icon:  iconCircleCheckMedium(),
			color: tk.Green,
			title: "当前已是最新版本",
			badge: badge,
		}
	default:
		badge := ""
		if curVer != "" {
			badge = "v" + curVer
		}
		return updateModalHeaderSpec{
			icon:  iconCircleArrowUpMedium(),
			color: tk.TextSecondary,
			title: "检查软件更新",
			badge: badge,
		}
	}
}

func (w *Workbench) renderUpdateModal(c *ui.Context, tk *uiTokens) {
	m := modalTransition()
	reduceMotion := c.Preferences().ReduceMotion
	originHost := ui.Box(c.Key("update-modal-origin")).Absolute().Size(0, 0)
	originSt := ui.Local(originHost, "origin", func() updateModalOriginState { return updateModalOriginState{} })
	if w.updateModalOpen && !originSt.wasOpen {
		originSt.fromBadge = w.updateModalFromBadge
	}
	originSt.wasOpen = w.updateModalOpen

	wasOpen := w.updateModalOpen
	dialogPresent(c.Key("update-modal"), &w.updateModalOpen, motionOfDialog(m), func(backdrop, panel ui.Element, shown, dim float32, closing bool) {
		info := w.UpdateCapability()
		canCheck, canOpenURL := w.updateActionsReady()
		curVer := displayVersionNumber(info.Version)
		availVer := displayVersionNumber(info.AvailableVersion)
		installedVer := displayVersionNumber(info.InstalledVersion)
		hdr := resolveUpdateModalHeader(info, curVer, availVer, installedVer, tk)
		notes := strings.TrimSpace(info.AvailableNotes)
		showReleaseNotes := !info.IsDev && curVer != "" && info.CanSelfUpdate &&
			info.Status != UpdateReady && installedVer == "" &&
			info.Status != UpdateDownloading && info.Status != UpdateInstalling &&
			info.Status != UpdateChecking && info.Status != UpdateError &&
			availVer != "" && notes != ""

		const (
			modalPadX      float32 = 24
			headerIconSize float32 = 20
			headerIconGap  float32 = 10
			bodyLeftInset          = modalPadX + headerIconSize + headerIconGap
		)

		backdrop.Padding(32, 16).Background(tk.BgContainer.Alpha(0.55 * dim))
		from := m.Enter.Scale
		if closing {
			from = m.Exit.Scale
		}
		var dx, dy float32
		if originSt.fromBadge && w.updateBtnRect.W > 0 && w.updateBtnRect.H > 0 && w.windowBounds.W > 0 && w.windowBounds.H > 0 {
			btnCX := w.updateBtnRect.X + w.updateBtnRect.W/2
			btnCY := w.updateBtnRect.Y + w.updateBtnRect.H/2
			winCX := w.windowBounds.X + w.windowBounds.W/2
			winCY := w.windowBounds.Y + w.windowBounds.H/2
			dx = max(-180, min(180, (btnCX-winCX)*0.38))
			dy = max(-140, min(140, (btnCY-winCY)*0.38))
			if !closing {
				from = 0.88
			}
		}
		panelWidth := float32(460)
		switch {
		case info.Status == UpdateError && availVer != "":
			panelWidth = 560
		case showReleaseNotes:
			panelWidth = 520
		}
		panel.Width(panelWidth).MaxWidthPercent(100).MaxHeightPercent(100).Radius(tk.BorderRadiusLG).Clip().
			Background(tk.BgElevated).TextColor(tk.Text).FontSize(tk.FontSize)
		applyDialogPanelMotion(panel, reduceMotion, closing, shown, dim, from, dx, dy)
		tk.Elevate(panel, boxShadow)

		panel.Children(func() {
			// Header: single semantic icon + merged status title + neutral version badge + centered close button
			ui.Row(c.Key("update-modal-header")).Padding(20, 18, 0, modalPadX).Gap(12).
				AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
				ui.Row(c).Gap(headerIconGap).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
					ui.Box(c).Size(headerIconSize, headerIconSize).Center().Shrink(0).Children(func() {
						ui.Icon(c, hdr.icon).FontSize(headerIconSize).TextColor(hdr.color)
					})
					ui.Text(c, hdr.title).FontSize(16).FontWeight(600).TextColor(tk.Text).SingleLine()
					if hdr.badge != "" {
						ui.Row(c).Height(22).PaddingX(8).Radius(6).AlignItems(ui.Center).Shrink(0).
							Background(tk.FillSecondary).Border(1, tk.BorderSecondary).Children(func() {
							ui.Text(c, hdr.badge).Font("monospace").FontSize(12).FontWeight(500).
								TextColor(tk.TextSecondary).SingleLine()
						})
					}
				})

				closeBtn := ui.ButtonBase(c.Key("update-modal-close")).Label("Close").Size(28, 28).Radius(8).
					Center().Shrink(0).Transition(dialogCloseTransition)
				if closing {
					closeBtn.Disabled(true)
				}
				closeBtn.Cursor(interactiveCursor(closeBtn.IsDisabled()))
				if closeBtn.Hovered() {
					closeBtn.Background(tk.FillSecondary).TextColor(tk.Text)
				} else {
					closeBtn.TextColor(tk.TextTertiary)
				}
				closeBtn.Children(func() { ui.Icon(c, iconXMedium()).FontSize(16) })
				if closeBtn.Clicked() && !closing {
					w.CloseUpdateModal()
				}
			})

			// Body: rendered directly on modal surface, left-aligned with title text
			bodyContent := func() {
				ui.Column(c.Key("update-modal-body")).Padding(8, modalPadX, 0, bodyLeftInset).Gap(12).AlignSelf(ui.Stretch).Children(func() {
					switch {
					case info.IsDev || curVer == "":
						ui.Text(c, "开发构建不支持应用内更新。请使用正式打包的 .dmg 安装包，或前往 Releases 页面手动获取最新版本。").
							FontSize(14).LineHeight(22.0 / 14).TextColor(tk.TextSecondary)
					case !info.CanSelfUpdate:
						ui.Text(c, "请将 Aion.app 移动到当前用户有写入权限的“应用程序”目录后重试，或前往 Releases 页面手动下载。").
							FontSize(14).LineHeight(22.0 / 14).TextColor(tk.TextSecondary)
					case info.Status == UpdateReady || installedVer != "":
						ver := installedVer
						if ver == "" {
							ver = availVer
						}
						msg := "新版本已安装完成，重启应用即可生效。"
						if ver != "" {
							msg = fmt.Sprintf("Aion v%s 已安装完成，重启应用即可生效。", ver)
						}
						ui.Text(c, msg).FontSize(14).LineHeight(22.0 / 14).TextColor(tk.TextSecondary)
					case info.Status == UpdateDownloading:
						progress := -1.0
						if info.TotalBytes > 0 {
							progress = min(max(float64(info.DownloadedBytes)/float64(info.TotalBytes), 0), 1)
						}
						ui.Progress(c.Key("update-download-progress"), progress).AlignSelf(ui.Stretch)
						if info.TotalBytes > 0 {
							ui.Text(c, fmt.Sprintf("%s / %s", formatMegabytes(info.DownloadedBytes), formatMegabytes(info.TotalBytes))).
								Font("monospace").FontSize(12).TextColor(tk.TextSecondary)
						}
						ui.Text(c, "关闭此窗口不会中断下载，完成后可从顶部栏或此处重启应用。").
							FontSize(12).LineHeight(18.0 / 12).TextColor(tk.TextTertiary)
					case info.Status == UpdateInstalling:
						ui.Progress(c.Key("update-install-progress"), -1).AlignSelf(ui.Stretch)
						ui.Text(c, "正在校验签名并准备新版本，请稍候…").
							FontSize(13).LineHeight(20.0 / 13).TextColor(tk.TextSecondary)
					case info.Status == UpdateChecking:
						ui.Progress(c.Key("update-check-progress"), -1).AlignSelf(ui.Stretch)
						ui.Text(c, fmt.Sprintf("当前版本 v%s，正在获取最新版本信息…", curVer)).
							FontSize(13).LineHeight(20.0 / 13).TextColor(tk.TextSecondary)
					case info.Status == UpdateError:
						desc := strings.TrimSpace(info.LastError)
						if desc == "" {
							desc = "请检查网络连接后重试，或前往 Releases 页面手动下载。"
						}
						ui.Text(c, desc).FontSize(14).LineHeight(22.0 / 14).TextColor(tk.TextSecondary)
					case availVer != "":
						ui.Text(c, fmt.Sprintf("当前版本 v%s → 新版本 v%s", curVer, availVer)).
							FontSize(13).TextColor(tk.TextSecondary)
						if notes != "" {
							ui.Column(c).Gap(6).AlignSelf(ui.Stretch).Children(func() {
								ui.Text(c, "更新说明").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
								ui.Scroll(c.Key("update-notes-scroll")).MaxHeight(240).AlignSelf(ui.Stretch).
									Radius(tk.BorderRadius).Background(tk.FillTertiary).Border(1, tk.BorderSecondary).Children(func() {
									ui.Column(c).Padding(14, 16).AlignSelf(ui.Stretch).Children(func() {
										uiMarkdown(c, notes)
									})
								})
							})
						}
					case info.Status == UpdateUpToDate:
						ui.Text(c, fmt.Sprintf("Aion v%s 是目前可用的最新版本。", curVer)).
							FontSize(14).LineHeight(22.0 / 14).TextColor(tk.TextSecondary)
					default:
						ui.Text(c, fmt.Sprintf("当前版本为 Aion v%s，点击“检查更新”以获取最新版本信息。", curVer)).
							FontSize(14).LineHeight(22.0 / 14).TextColor(tk.TextSecondary)
					}
				})
			}
			if showReleaseNotes {
				ui.Scroll(c).Shrink(1).Children(bodyContent)
			} else {
				bodyContent()
			}

			// Footer: consistent 24px gap below body, unified button radius hierarchy
			ui.Row(c.Key("update-modal-footer")).Gap(12).Padding(24, modalPadX, 20, modalPadX).
				AlignItems(ui.Center).Justify(ui.SpaceBetween).AlignSelf(ui.Stretch).Children(func() {
				// Left auxiliary action
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if !info.IsDev && info.CanSelfUpdate && availVer != "" &&
						info.Status != UpdateDownloading && info.Status != UpdateInstalling &&
						info.Status != UpdateReady && installedVer == "" &&
						info.Status != UpdateChecking {
						skipBtn := uiButton(c.Key("update-skip-btn"), "跳过此版本", buttonProps{
							Variant:  buttonText,
							Disabled: !w.canSkipUpdate() || closing,
						}).Radius(10).PaddingX(8)
						if !skipBtn.Hovered() && !skipBtn.Pressed() {
							skipBtn.TextColor(tk.TextSecondary)
						}
						if skipBtn.Clicked() && !closing {
							w.SkipUpdateVersion(info.AvailableVersion)
						}
					}
					if info.IsDev || curVer == "" || !info.CanSelfUpdate || info.Status == UpdateError {
						if uiButton(c.Key("update-modal-releases-btn"), "前往 Releases 下载", buttonProps{
							Variant:  buttonDefault,
							Disabled: !canOpenURL || closing,
						}).Radius(10).Clicked() && !closing {
							w.OpenReleasesPage()
						}
					}
				})

				// Right primary actions
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					switch {
					case info.IsDev || curVer == "" || !info.CanSelfUpdate:
						if uiButton(c.Key("update-close-btn"), "关闭", buttonProps{
							Variant:  buttonPrimary,
							Disabled: closing,
						}).Radius(10).Clicked() && !closing {
							w.CloseUpdateModal()
						}
					case info.Status == UpdateReady || installedVer != "":
						if uiButton(c.Key("update-later-relaunch-btn"), "稍后", buttonProps{
							Variant:  buttonDefault,
							Disabled: closing,
						}).Radius(10).Clicked() && !closing {
							w.CloseUpdateModal()
						}
						if uiButton(c.Key("update-relaunch-btn"), "立即重启", buttonProps{
							Variant:  buttonPrimary,
							Disabled: !w.canRelaunchUpdate() || closing,
						}).Radius(10).Clicked() && !closing {
							w.RelaunchToUpdate()
						}
					case info.Status == UpdateDownloading:
						if uiButton(c.Key("update-cancel-download-btn"), "取消下载", buttonProps{
							Variant:  buttonDefault,
							Disabled: !w.canCancelUpdate() || closing,
						}).Radius(10).Clicked() && !closing {
							w.CancelUpdate()
						}
						if uiButton(c.Key("update-bg-download-btn"), "后台下载", buttonProps{
							Variant:  buttonPrimary,
							Disabled: closing,
						}).Radius(10).Clicked() && !closing {
							w.CloseUpdateModal()
						}
					case info.Status == UpdateInstalling:
						if uiButton(c.Key("update-bg-install-btn"), "后台继续", buttonProps{
							Variant:  buttonPrimary,
							Disabled: closing,
						}).Radius(10).Clicked() && !closing {
							w.CloseUpdateModal()
						}
					case info.Status == UpdateChecking:
						if uiButton(c.Key("update-cancel-check-btn"), "取消", buttonProps{
							Variant:  buttonDefault,
							Disabled: closing,
						}).Radius(10).Clicked() && !closing {
							w.CancelUpdate()
							w.CloseUpdateModal()
						}
					case info.Status == UpdateError:
						if availVer != "" && w.canInstallUpdate() {
							if uiButton(c.Key("update-error-recheck-btn"), "重新检查", buttonProps{
								Variant:  buttonDefault,
								Disabled: !canCheck || closing,
							}).Radius(10).Clicked() && !closing {
								w.CheckForUpdates()
							}
							if uiButton(c.Key("update-retry-install-btn"), "重试安装", buttonProps{
								Variant:  buttonPrimary,
								Disabled: closing,
							}).Radius(10).Clicked() && !closing {
								w.InstallUpdate()
							}
						} else {
							if uiButton(c.Key("update-retry-btn"), "重试", buttonProps{
								Variant:  buttonDefault,
								Disabled: !canCheck || closing,
							}).Radius(10).Clicked() && !closing {
								w.CheckForUpdates()
							}
							if uiButton(c.Key("update-error-close-btn"), "关闭", buttonProps{
								Variant:  buttonPrimary,
								Disabled: closing,
							}).Radius(10).Clicked() && !closing {
								w.CloseUpdateModal()
							}
						}
					case availVer != "":
						if uiButton(c.Key("update-remind-later-btn"), "稍后提醒", buttonProps{
							Variant:  buttonDefault,
							Disabled: closing,
						}).Radius(10).Clicked() && !closing {
							w.CloseUpdateModal()
						}
						if uiButton(c.Key("update-install-btn"), "下载并安装", buttonProps{
							Variant:  buttonPrimary,
							Disabled: !w.canInstallUpdate() || closing,
						}).Radius(10).Clicked() && !closing {
							w.InstallUpdate()
						}
					case info.Status == UpdateUpToDate:
						if uiButton(c.Key("update-recheck-btn"), "重新检查", buttonProps{
							Variant:  buttonDefault,
							Disabled: !canCheck || closing,
						}).Radius(10).Clicked() && !closing {
							w.CheckForUpdates()
						}
						if uiButton(c.Key("update-ok-btn"), "好", buttonProps{
							Variant:  buttonPrimary,
							Disabled: closing,
						}).Radius(10).Clicked() && !closing {
							w.CloseUpdateModal()
						}
					default:
						if uiButton(c.Key("update-idle-close-btn"), "关闭", buttonProps{
							Variant:  buttonDefault,
							Disabled: closing,
						}).Radius(10).Clicked() && !closing {
							w.CloseUpdateModal()
						}
						if uiButton(c.Key("update-idle-check-btn"), "检查更新", buttonProps{
							Variant:  buttonPrimary,
							Disabled: !canCheck || closing,
						}).Radius(10).Clicked() && !closing {
							w.CheckForUpdates()
						}
					}
				})
			})
		})
	})
	if wasOpen && !w.updateModalOpen && w.updateModalFromBadge {
		w.updateModalRestoreFocus = true
		w.updateModalFromBadge = false
	}
}
