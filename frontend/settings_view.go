package frontend

import (
	"fmt"
	"path/filepath"
	"time"

	"aion/backend"

	"github.com/egoist/mygo/ui"
)

var (
	backupIntervalOptions      = []selectOption{{Value: "6h", Label: "每 6 小时"}, {Value: "12h", Label: "每 12 小时"}, {Value: "24h", Label: "每天 (每 24 小时)"}, {Value: "168h", Label: "每周 (每 7 天)"}}
	backupKeepOptions          = []selectOption{{Value: "3", Label: "保留最近 3 份"}, {Value: "5", Label: "保留最近 5 份"}, {Value: "7", Label: "保留最近 7 份 (默认)"}, {Value: "14", Label: "保留最近 14 份"}, {Value: "30", Label: "保留最近 30 份"}}
	updateCheckIntervalOptions = backupIntervalOptions[:3]
)

func (w *Workbench) renderSettingsView(c *ui.Context, tk *uiTokens) {
	ui.Scroll(c).Fill().Background(tk.BgLayout).PaddingTop(w.contentTopInset).ScrollbarInsets(w.contentTopInset, 0, 0, 0).Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Padding(28, 48, 56, 48).Gap(32).WidthPercent(100).MaxWidth(960).Children(func() {
				uiBusyBanner(c, tk, "settings-busy-banner", w, 14)

				uiRowBetween(c.Key("settings-card-theme"), 16, func() {
					uiH2(c, tk, "外观")
					onChange(&w.themeSegmentIdx, func() {
						uiGlassSegmented(c.Key("theme-segmented"), &w.themeSegmentIdx, "跟随系统", "浅色", "深色").Label("主题模式切换")
					}, func() {
						w.ApplyThemeSetting([3]string{ThemeSystem, ThemeLight, ThemeDark}[min(max(w.themeSegmentIdx, 0), 2)])
					})
				})

				uiCol(c.Key("settings-card-datadir"), 12, func() {
					uiH2(c, tk, "数据目录")
					dataDir := w.app.DataDir()
					uiRowBetween(c, 12, func() {
						ui.Text(c, dataDir).Font("monospace").FontSize(14).TextColor(tk.TextSecondary).Grow(1).SingleLine()
						uiRow(c, 8, func() {
							uiCopyTextButton(c.Key("settings-copy-datadir"), "复制路径", "已复制", dataDir, buttonProps{Variant: buttonText, Size: sizeSmall})
							if uiButton(c, "在 Finder 中打开", buttonProps{Variant: buttonText, Size: sizeSmall}).Clicked() {
								if fn := pick(w.host.OpenPath != nil, w.host.OpenPath, w.host.RevealPath); fn != nil {
									_ = fn(dataDir)
								}
							}
						}).Shrink(0)
					}).Padding(12, 16).Radius(16).Background(tk.FillTertiary)
				})

				w.renderSettingsBackupCard(c, tk)
				w.renderSettingsManualBackupCard(c, tk)
				w.renderSettingsModulesCard(c, tk)
				w.renderSettingsShortcutsCard(c, tk)
				w.renderSettingsMCPCard(c, tk)
				w.renderSettingsUpdatesCard(c, tk)
				w.renderSettingsQuickStartCard(c, tk)
			})
		})
	})
}

func (w *Workbench) renderSettingsBackupCard(c *ui.Context, tk *uiTokens) {
	uiCol(c.Key("settings-card-backup-auto"), 16, func() {
		uiRowBetween(c, 16, func() {
			uiH2(c, tk, "自动备份")
			onSwitch(c.Key("backup-enabled-switch"), &w.backupEnabled, "启用自动备份开关", w.SaveBackupPolicy)
		})
		lastStr := pick(w.backupStatus.LastSuccess.IsZero(), "尚无记录", w.backupStatus.LastSuccess.Local().Format("2006-01-02 15:04:05"))
		uiRowBetween(c, 12, func() {
			ui.Text(c, "最近备份 · "+lastStr).Font("monospace").FontSize(14).TextColor(tk.TextSecondary).SingleLine()
			uiClickBtn(c, "立即检查到期备份", buttonProps{Variant: buttonText, Size: sizeSmall, Disabled: w.IsBusy()}, w.RunDueBackupNow)
		}).Padding(12, 16).Radius(16).Background(tk.FillTertiary)

		errMsg := textOr(w.backupStatus.LastError, w.LastAsyncError())
		uiAlertIf(errMsg != "", c.Key("settings-backup-err"), "最近一次自动备份失败", alertProps{Type: alertError, Description: errMsg})
		uiFieldCols(c.Key("settings-backup-freq-keep"), tk, 20,
			uiFieldSpec{"备份频率", func() {
				onSelect(c.Key("backup-interval-select"), &w.backupIntervalSelect, selectProps{Options: withCurrentOption(backupIntervalOptions, w.backupIntervalSelect, intervalLabel(parseIntervalOption(w.backupIntervalSelect)))}, "自动备份频率选择", w.SaveBackupPolicy)
			}},
			uiFieldSpec{"保留份数", func() {
				onSelect(c.Key("backup-keep-select"), &w.backupKeepSelect, selectProps{Options: withCurrentOption(backupKeepOptions, w.backupKeepSelect, "保留最近 "+w.backupKeepSelect+" 份")}, "自动备份保留份数选择", w.SaveBackupPolicy)
			}},
		)

		uiField(c.Key("settings-backup-dir"), tk, "备份目录", func() {
			uiRow(c, 12, func() {
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					onSubmit(uiInput(c.Key("backup-dir-input"), &w.backupDirInput, inputProps{Placeholder: filepath.Join(w.app.DataDir(), "backups")}).Label("自动备份目录输入框"), w.SaveBackupPolicy)
				})
				if uiButton(c, "选择目录...", buttonProps{Disabled: w.IsBusy()}).Clicked() && w.host.PickDirectory != nil {
					pickFn, curDir := w.host.PickDirectory, w.backupDirInput
					w.runDialog(func() func() {
						dir, err := pickFn("选择自动备份存储目录", curDir)
						if err != nil {
							return func() { w.setSettingError(backupPreference, err) }
						}
						return pick(dir == "", nil, func() { w.backupDirInput = dir; w.SaveBackupPolicy() })
					})
				}
				uiClickBtn(c, "保存策略", buttonProps{}, w.SaveBackupPolicy)
			}).AlignSelf(ui.Stretch)
		})

		if len(w.managedBackups) > 0 {
			uiCol(c.Key("settings-backup-history"), 8, func() {
				btn := ui.ButtonBase(c.Key("toggle-backup-history")).Padding(4, 0).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).TextColor(tk.TextSecondary).Label("切换历史备份记录")
				btn.Children(func() {
					ui.Icon(c, pick(w.backupHistoryExpanded, iconChevronDown(), iconChevronRight())).FontSize(14)
					ui.Text(c, fmt.Sprintf("历史备份记录 (%d)", len(w.managedBackups))).FontSize(14).FontWeight(500).SingleLine()
				})
				onClick(btn, func() { w.backupHistoryExpanded = !w.backupHistoryExpanded })
				if w.backupHistoryExpanded {
					uiCol(c.Key("backup-history-panel"), 8, func() {
						seen := make(map[string]int, len(w.managedBackups))
						for _, b := range w.managedBackups {
							isSafety := b.Kind == "safety"
							base := filepath.Base(b.Path)
							ks := pick(seen[base] > 0, fmt.Sprintf("%s-%d", base, seen[base]), base)
							seen[base]++
							uiRowBetween(c.Key("backup-hist-"+ks), 12, func() {
								uiRow(c, 12, func() {
									ui.Text(c, pick(isSafety, "安全备份", "自动备份")).FontSize(13).FontWeight(600).TextColor(pick(isSafety, tk.Primary, tk.TextSecondary)).SingleLine().Shrink(0)
									ui.Text(c, b.CreatedAt.Local().Format("2006-01-02 15:04:05")).Font("monospace").FontSize(13).TextColor(tk.TextSecondary).SingleLine().Shrink(0)
									ui.Text(c, base).Font("monospace").FontSize(13).TextColor(tk.Text).Grow(1).SingleLine()
								}).Grow(1).MinWidth(0)
								uiRow(c, 8, func() {
									if uiButton(c.Key("reveal-bk-"+ks), "Finder", buttonProps{Variant: buttonText, Size: sizeSmall}).Label("在 Finder 中显示备份 " + base).Clicked() {
										if w.host.RevealPath != nil {
											_ = w.host.RevealPath(b.Path)
										} else if w.host.OpenPath != nil {
											_ = w.host.OpenPath(filepath.Dir(b.Path))
										}
									}
									if uiButton(c.Key("restore-bk-"+ks), "恢复", buttonProps{Variant: buttonText, Size: sizeSmall, Disabled: w.IsBusy()}).Label("恢复备份 "+base).Clicked() && !w.IsBusy() && w.flushPendingOrRevealDraft() == nil {
										w.RequestRestoreBackup(b.Path)
									}
								}).Shrink(0)
							}).Padding(10, 14).Radius(12).Background(tk.FillTertiary)
						}
					})
				}
			})
		}
	})
}

func (w *Workbench) renderSettingsManualBackupCard(c *ui.Context, tk *uiTokens) {
	uiCol(c.Key("settings-card-backup-manual"), 16, func() {
		uiRowBetween(c, 16, func() {
			uiH2(c, tk, "手动备份与恢复")
			uiRow(c.Key("settings-manual-actions"), 12, func() {
				if uiButton(c, "从备份包恢复 (.zip)...", buttonProps{Disabled: w.IsBusy()}).Clicked() && !w.IsBusy() && w.flushPendingOrRevealDraft() == nil && w.host.PickOpenFiles != nil {
					pickFn := w.host.PickOpenFiles
					w.runDialog(func() func() {
						paths, err := pickFn("选择要恢复的 Aion 备份包 (.zip)", false, "zip")
						if err != nil || len(paths) == 0 {
							return nil
						}
						return func() { w.RequestRestoreBackup(paths[0]) }
					})
				}
				uiClickBtn(c, "导出完整备份 (.zip)", buttonProps{Variant: buttonPrimary, Disabled: w.IsBusy()}, w.PickAndExportManualBackup)
			})
		})
		if w.backupExportErr != "" {
			uiAlert(c.Key("settings-export-error"), "备份导出失败", alertProps{Type: alertError, Description: w.backupExportErr})
		} else if w.lastExportedZipPath != "" {
			uiAlert(c.Key("settings-export-alert"), "已导出备份", alertProps{Type: alertSuccess, Description: w.lastExportedZipPath})
		}
		if w.lastRestoreError != "" {
			uiAlert(c.Key("settings-restore-error"), "备份恢复失败", alertProps{Type: alertError, Description: w.lastRestoreError})
		} else if w.lastRestoreResult != nil {
			uiAlert(c.Key("settings-restore-alert"), "数据已完整恢复", alertProps{Type: alertSuccess, Description: "安全备份：" + w.lastRestoreResult.SafetyBackupPath})
		}
	})
}

func (w *Workbench) renderSettingsModulesCard(c *ui.Context, tk *uiTokens) {
	visCount := len(w.VisibleModules())
	uiCol(c.Key("settings-card-modules"), 16, func() {
		uiH2(c, tk, "工作区")
		uiCol(c, 8, func() {
			for _, m := range w.modules {
				visible := w.IsModuleVisible(m.ID)
				locked := visible && visCount <= 1
				hoverBg(uiRowBetween(c.Key("module-toggle-"+m.ID), 16, func() {
					uiRow(c, 12, func() {
						uiIconBox(c, ModuleIconSVG(m), tk.TextSecondary)
						ui.Text(c, m.Name).FontSize(16).FontWeight(500).TextColor(tk.Text).SingleLine()
					}).Grow(1).MinWidth(0)
					uiRow(c, 12, func() {
						if locked {
							ui.Text(c, "至少保留一个模块").FontSize(14).TextColor(tk.TextSecondary).SingleLine()
						}
						checked := visible
						uiGlassSwitch(c.Key("module-switch-"+m.ID), &checked).Disabled(locked).Cursor(interactiveCursor(locked)).Label("显示模块 " + m.Name)
						if checked != visible {
							w.SetModuleVisible(m.ID, checked)
						}
					}).Shrink(0)
				}).Padding(12, 16).Radius(16), tk.FillTertiary)
			}
		})
	})
}

func (w *Workbench) renderSettingsShortcutsCard(c *ui.Context, tk *uiTokens) {
	uiCol(c.Key("settings-card-shortcuts"), 12, func() {
		uiRowBetween(c, 12, func() {
			uiH2(c, tk, "快捷键")
			if w.hasCustomShortcuts() {
				uiClickBtn(c.Key("shortcuts-reset-all"), "恢复默认", buttonProps{Variant: buttonText, Size: sizeSmall, Disabled: w.IsRestoring()}, func() {
					w.ResetAllShortcuts()
				})
			}
		})
		uiAlertIf(w.shortcutEditErr != "", c.Key("settings-shortcuts-err"), "快捷键设置失败", alertProps{Type: alertError, Description: w.shortcutEditErr})

		uiCol(c.Key("settings-shortcuts-list"), 0, func() {
			for i, id := range backend.ShortcutActionOrder() {
				meta := shortcutMeta(id)
				if i > 0 {
					ui.Box(c.Key("shortcut-div-" + id)).FillWidth().Height(1).Background(tk.BorderSecondary)
				}
				uiRowBetween(c.Key("shortcut-row-"+id), 16, func() {
					uiCol(c, 2, func() {
						ui.Text(c, meta.Title).FontSize(15).FontWeight(500).TextColor(tk.Text).SingleLine()
						ui.Text(c, meta.Description).FontSize(13).TextColor(tk.TextSecondary).SingleLine()
					}).Grow(1).MinWidth(0)
					uiRow(c, 8, func() {
						if w.isShortcutCustomized(id) {
							resetBtn := uiButton(c.Key("shortcut-reset-"+id), "重置", buttonProps{Variant: buttonText, Size: sizeSmall, Disabled: w.IsRestoring()}).Label("重置快捷键 " + meta.Title)
							onClick(resetBtn, func() { w.ResetShortcut(id) })
						}
						recording := w.recordingShortcutID == id
						btn := ui.ButtonBase(c.Key("shortcut-bind-" + id)).Height(30).PaddingX(10).Radius(8).Center().Shrink(0).Cursor(interactiveCursor(w.IsRestoring())).Disabled(w.IsRestoring()).Label("修改快捷键 " + meta.Title)
						if recording {
							btn.MinWidth(108).Background(tk.PrimaryBg).Border(1.5, tk.Primary).FocusRing(false)
							if !btn.Focused() {
								btn.Focus(ui.FocusOptions{PreventScroll: true})
							}
							btn.HandleInput(func(ev ui.InputEvent) bool {
								return ev.Kind == ui.InputKeyDown || ev.Kind == ui.InputKeyUp || ev.Kind == ui.InputText
							})
							btn.Children(func() {
								ui.Text(c, "请按下快捷键…").FontSize(12.5).FontWeight(500).TextColor(tk.Primary).SingleLine()
							})
							onClick(btn, w.CancelRecordingShortcut)
						} else {
							btn.MinWidth(68).Background(pick(tk.Dark, tk.FillSecondary, tk.BgElevated)).Border(1, pick(btn.Hovered(), tk.Primary, tk.Border))
							btn.Children(func() {
								ui.Text(c, w.shortcutLabel(id)).Font("monospace").FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
							})
							uiTooltip(c, btn, "点击后按下新快捷键")
							onClick(btn, func() { w.StartRecordingShortcut(id) })
						}
					}).Shrink(0)
				}).Padding(10, 0)
			}
		}).Padding(8, 16).Radius(16).Background(tk.FillTertiary)

		ui.Text(c, "通用操作：Esc 关闭弹窗与抽屉 · ↑ ↓ 切换列表项 · Enter 确认").FontSize(12.5).TextColor(tk.TextSecondary).Padding(0, 4)
	})
}

func (w *Workbench) renderSettingsMCPCard(c *ui.Context, tk *uiTokens) {
	info := w.MCPCapability()
	cmdPreview := FormatMCPLaunchCommand(info)
	uiCol(c.Key("settings-card-mcp"), 16, func() {
		uiRowBetween(c, 12, func() {
			uiH2(c, tk, "本地接入")
			uiRow(c, 8, func() {
				if info.Ready {
					ui.Text(c, "aion.sock").Font("monospace").FontSize(14).FontWeight(500).TextColor(tk.Primary).SingleLine()
				} else if info.LastError != "" {
					ui.Text(c, "离线模式").FontSize(14).TextColor(tk.TextSecondary).SingleLine()
				}
				if w.host.ProbeLocalIntegrations != nil && uiActionIcon(c.Key("settings-mcp-refresh"), iconRotateCw(), actionIconProps{Title: "重新检测接入状态", Disabled: w.integrationProbing}).Clicked() {
					w.RefreshLocalIntegrations()
				}
			}).Shrink(0)
		})
		uiRowBetween(c, 12, func() {
			ui.Text(c, cmdPreview).Font("monospace").FontSize(14).TextColor(tk.TextSecondary).Grow(1).SingleLine()
			if uiCopyTextButton(c.Key("settings-copy-mcp-cmd"), "复制命令", "已复制", cmdPreview, buttonProps{Variant: buttonText, Size: sizeSmall}) {
				w.setIntegrationCopyFeedback("已复制 MCP 启动命令", cmdPreview)
			}
		}).Padding(12, 16).Radius(16).Background(tk.FillTertiary)

		uiCol(c.Key("settings-mcp-targets"), 8, func() {
			for _, s := range integrationTargetSpecs {
				st, applying := w.IntegrationState(s.target), w.integrationApplying[s.target]
				displayPath := s.displayPath(st)
				hoverBg(uiRowBetween(c.Key("mcp-target-"+string(s.target)), 12, func() {
					uiRow(c, 10, func() {
						ui.Text(c, s.name).FontSize(14).FontWeight(600).TextColor(tk.Text).SingleLine().Shrink(0).MinWidth(96)
						if lbl, tone, ok := integrationStatusBadge(s, st.Status, w.integrationProbing); ok {
							uiTooltip(c, uiTag(c, lbl, tagProps{Color: tone, Size: sizeSmall}).Shrink(0), st.Detail)
						}
						ui.Text(c, displayPath).Font("monospace").FontSize(13).TextColor(tk.TextSecondary).Grow(1).SingleLine()
					}).Grow(1).MinWidth(0)
					uiRow(c, 6, func() {
						actionText, variant := s.applyLabel, buttonDefault
						switch {
						case applying:
							actionText = s.applyingLabel
						case st.Status == IntegrationStatusConfigured:
							actionText, variant = s.reapplyLabel, buttonText
						case st.Status == IntegrationStatusOutdated:
							actionText = s.updateLabel
						}
						onClick(uiButton(c.Key("mcp-apply-"+string(s.target)), actionText, buttonProps{Variant: variant, Size: sizeSmall, Disabled: applying}).Label(s.applyActionLabel), func() { w.ApplyLocalIntegration(s.target) })
						if uiCopyActionIcon(c.Key("mcp-copy-"+string(s.target)), s.copyActionLabel(), s.copyContent(info)) {
							w.setIntegrationCopyFeedback(s.copyFeedbackTitle, s.copyFeedbackDesc(displayPath))
						}
					}).Shrink(0)
				}).Padding(10, 14).Radius(12), tk.FillTertiary)
			}
		})
		if fb := w.integrationFeedback; fb != nil {
			uiAlert(c.Key("settings-mcp-feedback"), fb.Title, alertProps{Type: fb.Type, Description: fb.Description})
		}
		uiAlertIf(info.LastError != "", c.Key("settings-mcp-error"), "本地实时联动未启动", alertProps{Type: alertWarning, Description: info.LastError})
	})
}

func integrationStatusBadge(spec integrationTargetSpec, status IntegrationStatus, probing bool) (string, tagColor, bool) {
	switch status {
	case IntegrationStatusConfigured:
		return spec.configuredLabel, tagSuccess, true
	case IntegrationStatusOutdated:
		return "需更新", tagWarning, true
	case IntegrationStatusUnconfigured:
		return spec.unconfiguredLabel, tagGray, true
	case IntegrationStatusError:
		return "配置异常", tagError, true
	default:
		if probing {
			return "检测中", tagGray, true
		}
		return "", "", false
	}
}

func copyButtonState(c *ui.Context, label, content string) (ui.Element, bool, bool) {
	b := ui.ButtonBase(c).Label(label)
	clicked := b.Clicked()
	if clicked {
		c.Services().WriteClipboard(content)
		b.Jump("copied", 1)
	}
	return b, clicked, b.AnimateTo("copied", 0, ui.Animation{Duration: 2 * time.Second, NonMotion: true}) > 0
}

func uiCopyTextButton(c *ui.Context, label, copiedLabel, content string, p buttonProps) bool {
	b, clicked, copied := copyButtonState(c, label, content)
	styleButton(c, b, "", p)
	if copied {
		b.TextColor(tokensOf(c).Success)
	}
	b.Children(func() {
		if copied {
			ui.Icon(c, iconCheck()).FontSize(14)
			ui.Text(c, copiedLabel).SingleLine()
		} else {
			ui.Text(c, label).SingleLine()
		}
	})
	return clicked
}

func uiCopyActionIcon(c *ui.Context, label, content string) bool {
	b, clicked, copied := copyButtonState(c, label, content)
	styleActionIcon(c, b, pick(copied, iconCheck(), iconCopy()), actionIconProps{Active: copied})
	if copied {
		b.TextColor(tokensOf(c).Success)
	}
	uiTooltip(c, b, pick(copied, "已复制", label))
	return clicked
}

func (w *Workbench) renderSettingsUpdatesCard(c *ui.Context, tk *uiTokens) {
	info, h := w.UpdateCapability(), w.hostSnapshot()
	canCheck, canOpenURL := h.CheckForUpdates != nil, h.OpenURL != nil
	curVer, availVer, instVer := displayVersionNumber(info.Version), displayVersionNumber(info.AvailableVersion), displayVersionNumber(info.InstalledVersion)
	verLine := pick(curVer == "", "开发版本", "v"+curVer+pick(info.IsDev, " (dev)", ""))
	lastCheck := pick(info.LastCheck.IsZero(), "尚未检查", info.LastCheck.Local().Format("2006-01-02 15:04:05"))
	uiCol(c.Key("settings-card-updates"), 16, func() {
		uiRowBetween(c, 12, func() {
			uiRow(c, 12, func() {
				uiH2(c, tk, "更新")
				if instVer != "" {
					ui.Text(c, "v"+instVer+" 待重启").Font("monospace").FontSize(14).FontWeight(500).TextColor(tk.Primary).SingleLine()
				} else if availVer != "" {
					ui.Text(c, "发现新版本 v"+availVer).Font("monospace").FontSize(14).FontWeight(500).TextColor(tk.Primary).SingleLine()
				}
			})
			uiRow(c, 12, func() {
				ui.Text(c, "自动检查").FontSize(14).TextColor(tk.TextSecondary)
				onSwitch(c.Key("update-auto-check-switch"), &w.updateCheckEnabled, "自动检查更新开关", w.SaveUpdateCheckPolicy)
			}).Shrink(0)
		})
		uiRowBetween(c, 12, func() {
			ui.Text(c, verLine+" · "+lastCheck).Font("monospace").FontSize(14).TextColor(tk.TextSecondary).SingleLine()
			uiRow(c, 8, func() {
				fbBtn := uiButton(c.Key("settings-feedback-btn"), "", buttonProps{Variant: buttonText, Size: sizeSmall, Disabled: !canOpenURL}).Label("在设置中提交问题反馈")
				fbBtn.Children(func() { ui.Icon(c, iconMessageSquare()).FontSize(14); ui.Text(c, "问题反馈").SingleLine() })
				onClick(fbBtn, w.OpenFeedbackPage)
				uiClickBtn(c, "前往 Releases 下载", buttonProps{Variant: buttonText, Size: sizeSmall, Disabled: !canOpenURL}, w.OpenReleasesPage)
				hasInd := hasSidebarUpdateIndicator(info)
				if hasInd {
					lbl := pick(info.Status == UpdateReady || instVer != "", "立即重启更新", pick(info.Status == UpdateError && availVer != "", "重试更新", "查看更新"))
					uiClickBtn(c, lbl, buttonProps{Variant: buttonPrimary, Size: sizeSmall}, w.OpenUpdateModal)
				}
				uiClickBtn(c, "检查更新", buttonProps{Variant: pick(hasInd, buttonDefault, buttonPrimary), Size: sizeSmall, Disabled: !canCheck}, w.CheckForUpdatesAndShow)
			}).Shrink(0)
		}).Padding(12, 16).Radius(16).Background(tk.FillTertiary)

		uiRow(c.Key("settings-update-interval"), 16, func() {
			ui.Text(c, "检查频率").FontSize(14).TextColor(tk.TextSecondary)
			uiWidthBox(c, 200, func() {
				onSelect(c.Key("update-check-interval-select"), &w.updateCheckIntervalSelect, selectProps{
					Options:  withCurrentOption(updateCheckIntervalOptions, w.updateCheckIntervalSelect, intervalLabel(parseIntervalOption(w.updateCheckIntervalSelect))),
					Disabled: !w.updateCheckEnabled,
				}, "自动检查频率选择", w.SaveUpdateCheckPolicy)
			})
		})
		switch {
		case info.IsDev || curVer == "":
			uiAlert(c.Key("settings-updates-dev"), "当前为开发构建，不支持应用内自动更新", alertProps{Type: alertInfo})
		case !info.CanSelfUpdate:
			uiAlert(c.Key("settings-updates-readonly"), "当前安装位置不可写，无法应用内自动更新", alertProps{Type: alertWarning})
		case info.Status == UpdateReady || instVer != "":
			uiAlert(c.Key("settings-updates-ready"), "v"+textOr(instVer, availVer)+" 已安装，重启生效", alertProps{Type: alertSuccess})
		case info.Status == UpdateError && availVer != "":
			uiAlert(c.Key("settings-updates-error"), "更新 v"+availVer+" 失败", alertProps{Type: alertError, Description: info.LastError})
		}
	})
}

func (w *Workbench) renderSettingsQuickStartCard(c *ui.Context, tk *uiTokens) {
	uiCol(c.Key("settings-card-quickstart"), 12, func() {
		uiH2(c, tk, "快速开始")
		uiRowBetween(c, 12, func() {
			ui.Text(c, "随时重放聚光灯功能引导，快速回顾核心操作与快捷键").FontSize(14).TextColor(tk.TextSecondary).Grow(1)
			uiClickBtn(c.Key("settings-start-tour"), "开始功能引导", buttonProps{Size: sizeSmall}, w.StartTour)
		}).Padding(12, 16).Radius(16).Background(tk.FillTertiary)
	})
}

func (w *Workbench) renderSettingsModals(c *ui.Context, tk *uiTokens) {
	uiModal(c, &w.confirmRestoreOpen, modalProps{Title: "确认从备份包完整恢复数据", Width: 520, OkText: "确认覆盖并恢复", CancelText: "取消"}, func() {
		uiCol(c, 12, func() {
			uiAlert(c, "整包覆盖恢复说明", alertProps{Type: alertWarning, Description: "从备份包恢复将完整替换当前工作区的全部项目、任务、求职投递、附件、回收站及全局设置。恢复仅支持当前数据库版本的备份包。"})
			uiCol(c, 6, func() {
				ui.Text(c, "待恢复备份包:").FontSize(12).FontWeight(600).TextColor(tk.TextSecondary)
				ui.Text(c, w.pendingRestoreZip).Font("monospace").FontSize(12).TextColor(tk.Text)
			}).Padding(10, 12).Radius(tk.BorderRadius).Background(tk.FillQuaternary).Border(1, tk.BorderSecondary)
			ui.Text(c, "• 恢复前会先校验备份包完整性；若文件损坏将自动中止，不会改动现有数据。").FontSize(12).TextColor(tk.TextSecondary)
			ui.Text(c, "• 替换前会自动将当前数据另存为安全备份并保存在备份目录中，以便需要时回滚。").FontSize(12).TextColor(tk.TextSecondary)
		})
	}, w.TriggerRestoreBackup)
}
