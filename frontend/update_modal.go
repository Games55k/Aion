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
		panel.Width(540).MaxWidthPercent(100).MaxHeightPercent(100).Radius(24).Clip().
			Background(tk.BgElevated).TextColor(tk.Text).FontSize(tk.FontSize)
		applyDialogPanelMotion(panel, reduceMotion, closing, shown, dim, from, dx, dy)
		tk.Elevate(panel, boxShadow)

		panel.Children(func() {
			// Header
			ui.Row(c).MinHeight(64).Padding(20, 56, 12, 24).Gap(12).AlignItems(ui.Center).Children(func() {
				uiIconBox(c, iconCircleArrowUp(), tk.Primary)
				ui.Text(c, "软件更新").FontSize(18).FontWeight(700).TextColor(tk.Text).SingleLine()
				if installedVer != "" {
					uiTag(c, "v"+installedVer+" 待重启", tagProps{
						Size:    sizeSmall,
						Variant: tagFilled,
						Color:   tagGreen,
					})
				} else if availVer != "" && !info.IsDev && info.CanSelfUpdate {
					uiTag(c, "v"+availVer, tagProps{
						Size:    sizeSmall,
						Variant: tagFilled,
						Color:   tagGreen,
					})
				}
			})

			// Body
			ui.Scroll(c).Shrink(1).Children(func() {
				ui.Column(c).Padding(8, 24, 20, 24).Gap(16).AlignSelf(ui.Stretch).Children(func() {
					switch {
					case info.IsDev || curVer == "":
						uiAlert(c.Key("update-modal-dev"), "当前为开发构建，不支持应用内更新", alertProps{
							Type:        alertInfo,
							Description: "请使用正式打包的 .dmg 安装包运行 Aion，或前往 Releases 页面手动获取最新版本。",
						})
					case !info.CanSelfUpdate:
						uiAlert(c.Key("update-modal-readonly"), "当前安装位置不可写，无法应用内更新", alertProps{
							Type:        alertWarning,
							Description: "请将 Aion.app 移动到当前用户有写入权限的“应用程序”目录后重试，或前往 Releases 页面手动下载。",
						})
					case info.Status == UpdateReady || installedVer != "":
						ver := installedVer
						if ver == "" {
							ver = availVer
						}
						uiAlert(c.Key("update-modal-ready"), "更新已准备就绪", alertProps{
							Type:        alertSuccess,
							Description: fmt.Sprintf("Aion v%s 已安装完成，立即重启即可使用新版本；若选择稍后，将在下次打开应用时生效。", ver),
						})
					case info.Status == UpdateDownloading:
						title := "正在下载更新…"
						if availVer != "" {
							title = fmt.Sprintf("正在下载 Aion v%s…", availVer)
						}
						ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(tk.Text)
						progress := -1.0
						if info.TotalBytes > 0 {
							progress = min(max(float64(info.DownloadedBytes)/float64(info.TotalBytes), 0), 1)
						}
						ui.Progress(c.Key("update-download-progress"), progress).AlignSelf(ui.Stretch)
						if info.TotalBytes > 0 {
							ui.Text(c, fmt.Sprintf("%s / %s", formatMegabytes(info.DownloadedBytes), formatMegabytes(info.TotalBytes))).
								FontSize(12).TextColor(tk.TextSecondary)
						}
						ui.Text(c, "关闭此窗口不会中断下载，完成后可从顶部栏或此处重启应用。").
							FontSize(12).TextColor(tk.TextTertiary)
					case info.Status == UpdateInstalling:
						title := "正在安装更新…"
						if availVer != "" {
							title = fmt.Sprintf("正在安装 Aion v%s…", availVer)
						}
						ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(tk.Text)
						ui.Progress(c.Key("update-install-progress"), -1).AlignSelf(ui.Stretch)
						ui.Text(c, "正在校验签名并准备新版本，请稍候…").
							FontSize(12).TextColor(tk.TextSecondary)
					case info.Status == UpdateChecking:
						ui.Text(c, "正在检查更新…").FontSize(14).FontWeight(600).TextColor(tk.Text)
						ui.Progress(c.Key("update-check-progress"), -1).AlignSelf(ui.Stretch)
						ui.Text(c, fmt.Sprintf("当前版本: v%s", curVer)).FontSize(12).TextColor(tk.TextSecondary)
					case info.Status == UpdateError:
						desc := strings.TrimSpace(info.LastError)
						if desc == "" {
							desc = "请检查网络连接后重试，或前往 Releases 页面手动下载。"
						}
						uiAlert(c.Key("update-modal-error"), "更新操作未能完成", alertProps{
							Type:        alertError,
							Description: desc,
						})
					case availVer != "":
						ui.Column(c).Gap(4).AlignSelf(ui.Stretch).Children(func() {
							ui.Text(c, fmt.Sprintf("Aion v%s 现已推出", availVer)).
								FontSize(15).FontWeight(600).TextColor(tk.Text)
							ui.Text(c, fmt.Sprintf("当前版本 v%s → 新版本 v%s", curVer, availVer)).
								FontSize(12).TextColor(tk.TextSecondary)
						})
						notes := strings.TrimSpace(info.AvailableNotes)
						if notes != "" {
							ui.Column(c).Gap(6).AlignSelf(ui.Stretch).Children(func() {
								ui.Text(c, "更新说明").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
								ui.Scroll(c.Key("update-notes-scroll")).MaxHeight(240).AlignSelf(ui.Stretch).
									Radius(16).Background(tk.FillTertiary).Children(func() {
									ui.Column(c).Padding(16).AlignSelf(ui.Stretch).Children(func() {
										uiMarkdown(c, notes)
									})
								})
							})
						}
					case info.Status == UpdateUpToDate:
						uiAlert(c.Key("update-modal-uptodate"), "当前已是最新版本", alertProps{
							Type:        alertSuccess,
							Description: fmt.Sprintf("Aion v%s 是目前可用的最新版本。", curVer),
						})
					default:
						uiAlert(c.Key("update-modal-idle"), "尚未检查更新", alertProps{
							Type:        alertInfo,
							Description: fmt.Sprintf("当前版本 v%s，点击“检查更新”以获取最新版本信息。", curVer),
						})
					}
				})
			})

			// Footer
			ui.Row(c).Gap(12).Padding(16, 24, 24, 24).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				// Left auxiliary action
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if !info.IsDev && info.CanSelfUpdate && availVer != "" &&
						info.Status != UpdateDownloading && info.Status != UpdateInstalling &&
						info.Status != UpdateReady && installedVer == "" &&
						info.Status != UpdateChecking {
						if uiButton(c.Key("update-skip-btn"), "跳过此版本", buttonProps{
							Variant:  buttonText,
							Disabled: !w.canSkipUpdate() || closing,
						}).Clicked() && !closing {
							w.SkipUpdateVersion(info.AvailableVersion)
						}
					}
					if info.IsDev || curVer == "" || !info.CanSelfUpdate || info.Status == UpdateError {
						if uiButton(c.Key("update-modal-releases-btn"), "前往 Releases 下载", buttonProps{
							Variant:  buttonDefault,
							Disabled: !canOpenURL || closing,
						}).Clicked() && !closing {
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
						}).Clicked() && !closing {
							w.CloseUpdateModal()
						}
					case info.Status == UpdateReady || installedVer != "":
						if uiButton(c.Key("update-later-relaunch-btn"), "稍后", buttonProps{
							Variant:  buttonDefault,
							Disabled: closing,
						}).Clicked() && !closing {
							w.CloseUpdateModal()
						}
						if uiButton(c.Key("update-relaunch-btn"), "立即重启", buttonProps{
							Variant:  buttonPrimary,
							Disabled: !w.canRelaunchUpdate() || closing,
						}).Clicked() && !closing {
							w.RelaunchToUpdate()
						}
					case info.Status == UpdateDownloading:
						if uiButton(c.Key("update-cancel-download-btn"), "取消下载", buttonProps{
							Variant:  buttonDefault,
							Disabled: !w.canCancelUpdate() || closing,
						}).Clicked() && !closing {
							w.CancelUpdate()
						}
						if uiButton(c.Key("update-bg-download-btn"), "后台下载", buttonProps{
							Variant:  buttonPrimary,
							Disabled: closing,
						}).Clicked() && !closing {
							w.CloseUpdateModal()
						}
					case info.Status == UpdateInstalling:
						if uiButton(c.Key("update-bg-install-btn"), "后台继续", buttonProps{
							Variant:  buttonPrimary,
							Disabled: closing,
						}).Clicked() && !closing {
							w.CloseUpdateModal()
						}
					case info.Status == UpdateChecking:
						if uiButton(c.Key("update-cancel-check-btn"), "取消", buttonProps{
							Variant:  buttonDefault,
							Disabled: closing,
						}).Clicked() && !closing {
							w.CancelUpdate()
							w.CloseUpdateModal()
						}
					case info.Status == UpdateError:
						if availVer != "" && w.canInstallUpdate() {
							if uiButton(c.Key("update-error-recheck-btn"), "重新检查", buttonProps{
								Variant:  buttonDefault,
								Disabled: !canCheck || closing,
							}).Clicked() && !closing {
								w.CheckForUpdates()
							}
							if uiButton(c.Key("update-retry-install-btn"), "重试安装", buttonProps{
								Variant:  buttonPrimary,
								Disabled: closing,
							}).Clicked() && !closing {
								w.InstallUpdate()
							}
						} else {
							if uiButton(c.Key("update-retry-btn"), "重试", buttonProps{
								Variant:  buttonDefault,
								Disabled: !canCheck || closing,
							}).Clicked() && !closing {
								w.CheckForUpdates()
							}
							if uiButton(c.Key("update-error-close-btn"), "关闭", buttonProps{
								Variant:  buttonPrimary,
								Disabled: closing,
							}).Clicked() && !closing {
								w.CloseUpdateModal()
							}
						}
					case availVer != "":
						if uiButton(c.Key("update-remind-later-btn"), "稍后提醒", buttonProps{
							Variant:  buttonDefault,
							Disabled: closing,
						}).Clicked() && !closing {
							w.CloseUpdateModal()
						}
						if uiButton(c.Key("update-install-btn"), "下载并安装", buttonProps{
							Variant:  buttonPrimary,
							Disabled: !w.canInstallUpdate() || closing,
						}).Clicked() && !closing {
							w.InstallUpdate()
						}
					case info.Status == UpdateUpToDate:
						if uiButton(c.Key("update-recheck-btn"), "重新检查", buttonProps{
							Variant:  buttonDefault,
							Disabled: !canCheck || closing,
						}).Clicked() && !closing {
							w.CheckForUpdates()
						}
						if uiButton(c.Key("update-ok-btn"), "好", buttonProps{
							Variant:  buttonPrimary,
							Disabled: closing,
						}).Clicked() && !closing {
							w.CloseUpdateModal()
						}
					default:
						if uiButton(c.Key("update-idle-close-btn"), "关闭", buttonProps{
							Variant:  buttonDefault,
							Disabled: closing,
						}).Clicked() && !closing {
							w.CloseUpdateModal()
						}
						if uiButton(c.Key("update-idle-check-btn"), "检查更新", buttonProps{
							Variant:  buttonPrimary,
							Disabled: !canCheck || closing,
						}).Clicked() && !closing {
							w.CheckForUpdates()
						}
					}
				})
			})

			if dialogCloseButton(c, tk, 18).Absolute().Top(16).Right(16).Radius(12).Clicked() && !closing {
				w.CloseUpdateModal()
			}
		})
	})
	if wasOpen && !w.updateModalOpen && w.updateModalFromBadge {
		w.updateModalRestoreFocus = true
		w.updateModalFromBadge = false
	}
}
