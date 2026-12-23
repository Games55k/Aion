package frontend

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func displayVersionNumber(v string) string { return strings.TrimPrefix(strings.TrimSpace(v), "v") }
func formatMegabytes(bytes int64) string   { return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024)) }
func versionBadge(ver string) string       { return pick(ver == "", "", "v"+ver) }

func hasSidebarUpdateIndicator(info UpdateCapability) bool {
	return !info.IsDev && info.CanSelfUpdate && (info.Status == UpdateDownloading || info.Status == UpdateInstalling || info.Status == UpdateReady ||
		displayVersionNumber(info.AvailableVersion) != "" || displayVersionNumber(info.InstalledVersion) != "")
}

func sidebarUpdateTooltip(info UpdateCapability) string {
	inst, avail := displayVersionNumber(info.InstalledVersion), displayVersionNumber(info.AvailableVersion)
	switch {
	case info.Status == UpdateReady || inst != "":
		return pick(textOr(inst, avail) != "", fmt.Sprintf("v%s 已安装，点击重启更新", textOr(inst, avail)), "更新已就绪，点击重启更新")
	case info.Status == UpdateInstalling:
		return pick(avail != "", "正在安装更新 v"+avail, "正在安装更新")
	case info.Status == UpdateDownloading:
		lbl := pick(avail != "", "正在下载更新 v"+avail, "正在下载更新")
		return pick(info.TotalBytes > 0, fmt.Sprintf("%s (%d%%)", lbl, min(max(int(info.DownloadedBytes*100/max(info.TotalBytes, 1)), 0), 100)), lbl)
	case info.Status == UpdateError && avail != "":
		return fmt.Sprintf("更新 v%s 失败，点击重试", avail)
	case avail != "":
		return fmt.Sprintf("发现新版本 v%s，点击查看更新", avail)
	default:
		return "软件更新"
	}
}

func (w *Workbench) renderSidebarUpdateButton(c *ui.Context, tk *uiTokens, info UpdateCapability) {
	tip := sidebarUpdateTooltip(info)
	b := ui.ButtonBase(c.Key("sidebar-update-btn")).Size(32, 32).Radius(40).Center().Shrink(0).Cursor(ui.CursorPointer).Label(tip)
	fg := pick(info.Status == UpdateDownloading || info.Status == UpdateInstalling, tk.Primary, pick(info.Status == UpdateError, tk.Warning, tk.Success))
	bg := pick(b.Hovered() || b.Pressed(), tk.Tint(fg, 0.14, 0.18), tk.Tint(fg, 0.08, 0.12))
	b.Background(bg).TextColor(fg).Children(func() { uiIconBox(c, iconCircleArrowUp(), fg) })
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

type updateModalHeaderSpec struct {
	icon         *ui.SVG
	color        ui.Color
	title, badge string
}

func resolveUpdateModalHeader(info UpdateCapability, curVer, availVer, instVer string, tk *uiTokens) updateModalHeaderSpec {
	switch {
	case info.IsDev || curVer == "":
		return updateModalHeaderSpec{iconInfo(), tk.TextSecondary, "当前为开发构建", ""}
	case !info.CanSelfUpdate:
		return updateModalHeaderSpec{iconTriangleAlert(), tk.Warning, "当前安装位置不可写", ""}
	case info.Status == UpdateReady || instVer != "":
		return updateModalHeaderSpec{iconCircleCheck(), tk.Green, "更新已准备就绪", versionBadge(textOr(instVer, availVer))}
	case info.Status == UpdateDownloading:
		return updateModalHeaderSpec{iconCircleArrowUp(), tk.Primary, "正在下载更新…", versionBadge(availVer)}
	case info.Status == UpdateInstalling:
		return updateModalHeaderSpec{iconCircleArrowUp(), tk.Primary, "正在安装更新…", versionBadge(availVer)}
	case info.Status == UpdateChecking:
		return updateModalHeaderSpec{iconCircleArrowUp(), tk.Primary, "正在检查更新…", versionBadge(curVer)}
	case info.Status == UpdateError:
		return updateModalHeaderSpec{iconCircleX(), tk.Error, "更新未能完成", versionBadge(availVer)}
	case availVer != "":
		return updateModalHeaderSpec{iconCircleArrowUp(), tk.Primary, "发现新版本", versionBadge(availVer)}
	case info.Status == UpdateUpToDate:
		return updateModalHeaderSpec{iconCircleCheck(), tk.Green, "当前已是最新版本", versionBadge(curVer)}
	default:
		return updateModalHeaderSpec{iconCircleArrowUp(), tk.TextSecondary, "检查软件更新", versionBadge(curVer)}
	}
}

func (w *Workbench) renderUpdateModal(c *ui.Context, tk *uiTokens) {
	wasOpen := w.updateModalOpen
	info := w.UpdateCapability()
	curVer, availVer, instVer := displayVersionNumber(info.Version), displayVersionNumber(info.AvailableVersion), displayVersionNumber(info.InstalledVersion)
	notes := strings.TrimSpace(info.AvailableNotes)
	busyOrReady := info.Status == UpdateReady || instVer != "" || info.Status == UpdateDownloading || info.Status == UpdateInstalling || info.Status == UpdateChecking
	showNotes := !info.IsDev && curVer != "" && info.CanSelfUpdate && !busyOrReady && info.Status != UpdateError && availVer != "" && notes != ""

	width := pick(info.Status == UpdateError && availVer != "", float32(560), pick(showNotes, float32(520), 460))
	uiDialogShell(c.Key("update-modal"), &w.updateModalOpen, modalProps{Width: width}, func(panel ui.Element) {
		h := w.hostSnapshot()
		canCheck, canOpenURL := h.CheckForUpdates != nil, h.OpenURL != nil
		hdr := resolveUpdateModalHeader(info, curVer, availVer, instVer, tk)
		fbtn := func(key, label string, primary, disabled bool, fn func()) {
			onClick(uiButton(c.Key(key), label, buttonProps{Variant: pick(primary, buttonPrimary, buttonDefault), Disabled: disabled}).Radius(10), fn)
		}

		panel.Children(func() {
			uiRowBetween(c.Key("update-modal-header"), 12, func() {
				uiRow(c, 10, func() {
					ui.Icon(c, hdr.icon).FontSize(20).TextColor(hdr.color).Shrink(0)
					ui.Text(c, hdr.title).FontSize(16).FontWeight(600).TextColor(tk.Text).SingleLine()
					if hdr.badge != "" {
						uiRow(c, 0, func() {
							ui.Text(c, hdr.badge).Font("monospace").FontSize(12).FontWeight(500).TextColor(tk.TextSecondary).SingleLine()
						}).
							Height(22).PaddingX(8).Radius(6).Shrink(0).Background(tk.FillSecondary).Border(1, tk.BorderSecondary)
					}
				}).Grow(1).MinWidth(0)
				onClick(dialogCloseButton(c.Key("update-modal-close"), tk, 16), w.CloseUpdateModal)
			}).Padding(20, 18, 0, 24)

			body := func() {
				uiCol(c.Key("update-modal-body"), 12, func() {
					desc := func(msg string) { ui.Text(c, msg).FontSize(14).LineHeight(22.0 / 14).TextColor(tk.TextSecondary) }
					switch {
					case info.IsDev || curVer == "":
						desc("开发构建不支持应用内更新。请使用正式打包的 .dmg 安装包，或前往 Releases 页面手动获取最新版本。")
					case !info.CanSelfUpdate:
						desc("请将 Aion.app 移动到当前用户有写入权限的“应用程序”目录后重试，或前往 Releases 页面手动下载。")
					case info.Status == UpdateReady || instVer != "":
						v := textOr(instVer, availVer)
						desc(pick(v != "", fmt.Sprintf("Aion v%s 已安装完成，重启应用即可生效。", v), "新版本已安装完成，重启应用即可生效。"))
					case info.Status == UpdateDownloading:
						prog := pick(info.TotalBytes > 0, min(max(float64(info.DownloadedBytes)/float64(max(info.TotalBytes, 1)), 0), 1), -1.0)
						ui.Progress(c.Key("update-download-progress"), prog).AlignSelf(ui.Stretch)
						if info.TotalBytes > 0 {
							ui.Text(c, fmt.Sprintf("%s / %s", formatMegabytes(info.DownloadedBytes), formatMegabytes(info.TotalBytes))).Font("monospace").FontSize(12).TextColor(tk.TextSecondary)
						}
						ui.Text(c, "关闭此窗口不会中断下载，完成后可从顶部栏或此处重启应用。").FontSize(12).TextColor(tk.TextTertiary)
					case info.Status == UpdateInstalling:
						ui.Progress(c.Key("update-install-progress"), -1).AlignSelf(ui.Stretch)
						desc("正在校验签名并准备新版本，请稍候…")
					case info.Status == UpdateChecking:
						ui.Progress(c.Key("update-check-progress"), -1).AlignSelf(ui.Stretch)
						desc(fmt.Sprintf("当前版本 v%s，正在获取最新版本信息…", curVer))
					case info.Status == UpdateError:
						desc(textOr(strings.TrimSpace(info.LastError), "请检查网络连接后重试，或前往 Releases 页面手动下载。"))
					case availVer != "":
						ui.Text(c, fmt.Sprintf("当前版本 v%s → 新版本 v%s", curVer, availVer)).FontSize(13).TextColor(tk.TextSecondary)
						if notes != "" {
							ui.Text(c, "更新说明").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
							ui.Scroll(c.Key("update-notes-scroll")).MaxHeight(240).AlignSelf(ui.Stretch).Radius(tk.BorderRadius).Background(tk.FillTertiary).Border(1, tk.BorderSecondary).Children(func() {
								uiCol(c, 0, func() { uiMarkdown(c, notes) }).Padding(14, 16)
							})
						}
					case info.Status == UpdateUpToDate:
						desc(fmt.Sprintf("Aion v%s 是目前可用的最新版本。", curVer))
					default:
						desc(fmt.Sprintf("当前版本为 Aion v%s，点击“检查更新”以获取最新版本信息。", curVer))
					}
				}).Padding(8, 24, 0, 54)
			}
			if showNotes {
				ui.Scroll(c).Shrink(1).Children(body)
			} else {
				body()
			}

			uiRowBetween(c.Key("update-modal-footer"), 12, func() {
				uiRow(c, 8, func() {
					if !info.IsDev && info.CanSelfUpdate && availVer != "" && !busyOrReady {
						onClick(uiButton(c.Key("update-skip-btn"), "跳过此版本", buttonProps{Variant: buttonText, Disabled: h.SkipUpdateVersion == nil}).Radius(10).PaddingX(8), func() { w.SkipUpdateVersion(info.AvailableVersion) })
					}
					if info.IsDev || curVer == "" || !info.CanSelfUpdate || info.Status == UpdateError {
						fbtn("update-modal-releases-btn", "前往 Releases 下载", false, !canOpenURL, w.OpenReleasesPage)
					}
				})
				uiRow(c, 8, func() {
					switch {
					case info.IsDev || curVer == "" || !info.CanSelfUpdate:
						fbtn("update-close-btn", "关闭", true, false, w.CloseUpdateModal)
					case info.Status == UpdateReady || instVer != "":
						fbtn("update-later-relaunch-btn", "稍后", false, false, w.CloseUpdateModal)
						fbtn("update-relaunch-btn", "立即重启", true, h.RelaunchToUpdate == nil, w.RelaunchToUpdate)
					case info.Status == UpdateDownloading:
						fbtn("update-cancel-download-btn", "取消下载", false, h.CancelUpdate == nil, w.CancelUpdate)
						fbtn("update-bg-download-btn", "后台下载", true, false, w.CloseUpdateModal)
					case info.Status == UpdateInstalling:
						fbtn("update-bg-install-btn", "后台继续", true, false, w.CloseUpdateModal)
					case info.Status == UpdateChecking:
						fbtn("update-cancel-check-btn", "取消", false, false, func() { w.CancelUpdate(); w.CloseUpdateModal() })
					case info.Status == UpdateError && availVer != "" && h.InstallUpdate != nil:
						fbtn("update-error-recheck-btn", "重新检查", false, !canCheck, w.CheckForUpdates)
						fbtn("update-retry-install-btn", "重试安装", true, false, w.InstallUpdate)
					case info.Status == UpdateError:
						fbtn("update-retry-btn", "重试", false, !canCheck, w.CheckForUpdates)
						fbtn("update-error-close-btn", "关闭", true, false, w.CloseUpdateModal)
					case availVer != "":
						fbtn("update-remind-later-btn", "稍后提醒", false, false, w.CloseUpdateModal)
						fbtn("update-install-btn", "下载并安装", true, h.InstallUpdate == nil, w.InstallUpdate)
					case info.Status == UpdateUpToDate:
						fbtn("update-recheck-btn", "重新检查", false, !canCheck, w.CheckForUpdates)
						fbtn("update-ok-btn", "好", true, false, w.CloseUpdateModal)
					default:
						fbtn("update-idle-close-btn", "关闭", false, false, w.CloseUpdateModal)
						fbtn("update-idle-check-btn", "检查更新", true, !canCheck, w.CheckForUpdates)
					}
				})
			}).Padding(24, 24, 20, 24)
		})
	})
	if wasOpen && !w.updateModalOpen && w.updateModalFromBadge {
		w.updateModalRestoreFocus, w.updateModalFromBadge = true, false
	}
}
