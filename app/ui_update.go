package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// updatePill is the title bar's notice that a newer version was found, or
// that a downloaded one waits for a restart. Clicking it opens the update
// panel.
func (a *app) updatePill(c *ui.Context) {
	if a.updPhase != updateFound && a.updPhase != updateInstalled {
		return
	}
	p := a.paletteNow()
	label, tip := "有新版本", "查看并安装新版本"
	if a.updAvail != nil {
		label = "有新版本 " + a.updAvail.Version
	}
	if a.updPhase == updateInstalled {
		label, tip = "重启以更新", "新版本已下载，重启应用后生效"
	}
	b := ui.ButtonBase(c).Height(controlCompact).Padding(0, 8).Gap(6).Radius(6).Label(label).Tooltip(tip)
	b = b.Border(1, p.accent)
	if b.Hovered() || b.FocusVisible() {
		b = b.Background(p.selected)
	}
	b = b.Children(func() {
		glyph(c, icons.download, 14, p.accent)
		ui.Text(c, label).FontSize(12).TextColor(p.accent).SingleLine()
	})
	if b.Clicked() {
		a.setModalOrigin(b, false)
		a.updOpen = true
	}
}

// updateDialog is the panel that says where a check stands: the release notes
// of a newer version and the button that installs it, the progress of the
// download, and the restart that runs it.
func (a *app) updateDialog(c *ui.Context) {
	if !a.updOpen {
		return
	}
	p := a.paletteNow()
	ui.Modal(c, &a.updOpen, func() {
		a.modalContainer(c, "modal-update", 460, func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "软件更新").FontSize(16).Bold().Grow(1)
				ui.Textf(c, "当前版本 %s", appVersion()).FontSize(11).TextColor(p.textSecondary)
			})
			a.updatePanel(c, p)
		})
	})
}

// updatePanel is the body of the update dialog, by phase.
func (a *app) updatePanel(c *ui.Context, p *palette) {
	switch a.updPhase {
	case updateChecking:
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c).Label("正在检查更新")
			ui.Text(c, "正在检查更新…").FontSize(13).TextColor(p.textSecondary)
		})
		a.updateButtons(c, "关闭", func() { a.updOpen = false }, "", nil)

	case updateLatest:
		ui.Text(c, "已是最新版本。").FontSize(13).TextColor(p.textPrimary)
		ui.Text(c, checkedAtText(a.set.UpdateCheckedAt)).FontSize(11).TextColor(p.textSecondary)
		a.updateButtons(c, "关闭", func() { a.updOpen = false }, "", nil)

	case updateFound, updateDownloading, updateInstalled:
		a.updateRelease(c, p)

	case updateFailed:
		title, hint := "检查更新失败", "可以稍后再试；网络恢复后自动检查也会继续。"
		if a.updAvail != nil {
			// The download broke off, not the check: the newer version is
			// still the one to install.
			title, hint = "下载失败", "新版本还没有下载完，可以重试。"
		}
		ui.Text(c, title).FontSize(13).Bold().TextColor(p.danger)
		if a.updErr != "" {
			ui.Text(c, a.updErr).FontSize(11).TextColor(p.textSecondary).Wrap()
		}
		ui.Text(c, hint).FontSize(11).TextColor(p.textSecondary)
		retry := func() { a.checkForUpdates(true) }
		if a.updAvail != nil {
			// The download failed, not the check: the newer version is
			// still the one to install.
			retry = func() {
				a.updPhase = updateFound
				a.installUpdate()
			}
		}
		a.updateButtons(c, "关闭", func() { a.updOpen = false }, "重试", retry)

	case updateUnavailable:
		ui.Text(c, "这个构建不能自动更新。").FontSize(13).TextColor(p.textPrimary)
		ui.Text(c, "开发版，或安装位置不允许写入（例如包管理器安装到 /opt）。"+
			"可以到发布页下载安装包，替换现在的版本。").FontSize(11).TextColor(p.textSecondary).Wrap()
		a.updateButtons(c, "关闭", func() { a.updOpen = false }, "打开发布页", func() {
			_ = mygo.Shell.OpenExternal(releasesURL)
		})

	default:
		ui.Text(c, checkedAtText(a.set.UpdateCheckedAt)).FontSize(11).TextColor(p.textSecondary)
		a.updateButtons(c, "关闭", func() { a.updOpen = false }, "检查更新", func() { a.checkForUpdates(true) })
	}
}

// updateRelease is the panel of a newer version: its name, its notes and
// where the download stands.
func (a *app) updateRelease(c *ui.Context, p *palette) {
	up := a.updAvail
	if up == nil {
		ui.Text(c, "正在获取新版本…").FontSize(13).TextColor(p.textSecondary)
		a.updateButtons(c, "关闭", func() { a.updOpen = false }, "", nil)
		return
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "新版本 "+up.Version).FontSize(13).Bold().TextColor(p.textPrimary).Grow(1)
		if !up.Date.IsZero() {
			ui.Text(c, up.Date.Format("2006-01-02")).FontSize(11).TextColor(p.textSecondary)
		}
	})
	if notes := noteLines(up.Notes); len(notes) > 0 {
		ui.Scroll(c).Height(180).Children(func() {
			ui.Column(c).Padding(0, 4).Gap(2).Children(func() {
				for _, line := range notes {
					switch {
					case line.text == "":
						ui.Box(c).Height(4)
					case line.heading:
						ui.Text(c, line.text).FontSize(12).Bold().TextColor(p.textPrimary).Padding(0, 2)
					default:
						ui.Text(c, line.text).FontSize(12).TextColor(p.textSecondary).Wrap()
					}
				}
			})
		})
	}

	switch a.updPhase {
	case updateDownloading:
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Progress(c, a.updProgress).Height(6).Grow(1)
			ui.Textf(c, "%d%%", int(a.updProgress*100)).FontSize(11).TextColor(p.textSecondary)
		})
		ui.Text(c, "正在下载并校验签名，不会影响现在的照片库。").FontSize(11).TextColor(p.textSecondary)
		a.updateButtons(c, "关闭", func() { a.updOpen = false }, "", nil)

	case updateInstalled:
		ui.Text(c, "新版本已下载，重启应用后运行它。资料库、设置与缩略图都在原处。").FontSize(12).TextColor(p.textSecondary).Wrap()
		a.updateButtons(c, "稍后", func() { a.updOpen = false }, "立即重启", restartForUpdate)

	default:
		ui.Text(c, "更新会下载并校验签名的安装包，然后在原位置替换应用；原文件与资料库不会被改动。").
			FontSize(11).TextColor(p.textSecondary).Wrap()
		a.updateButtons(c, "稍后", func() { a.updOpen = false }, "立即更新", func() { a.installUpdate() })
	}
}

// updateButtons is the row of actions at the foot of the update panel: the
// quiet one first, the accent one when there is something to do.
func (a *app) updateButtons(c *ui.Context, quiet string, onQuiet func(), primary string, onPrimary func()) {
	ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
		if ui.Button(c, quiet).Clicked() {
			onQuiet()
		}
		if primary != "" && ui.PrimaryButton(c, primary).Clicked() {
			onPrimary()
		}
	})
}

// settingsUpdateSection renders the inline software-update check, progress, and
// release notes inside the settings modal so checking updates never opens a second modal.
func (a *app) settingsUpdateSection(c *ui.Context) {
	p := a.paletteNow()
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, "软件更新").FontSize(11).Bold().TextColor(p.textSecondary).Grow(1)
		ui.Textf(c, "当前版本 %s", appVersion()).FontSize(11).TextColor(p.textDisabled)
	})
	if ui.Checkbox(c, &a.set.AutoCheckUpdate, "自动检查更新（每 24 小时）").Changed() {
		a.saveSettings()
		a.startUpdates()
	}

	switch a.updPhase {
	case updateChecking:
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c).Label("正在检查更新")
			ui.Text(c, "正在检查更新…").FontSize(11).TextColor(p.textSecondary).Grow(1)
		})

	case updateFound:
		up := a.updAvail
		if up == nil {
			ui.Text(c, "正在获取新版本…").FontSize(11).TextColor(p.textSecondary)
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "发现新版本 "+up.Version).FontSize(12).Bold().TextColor(p.textPrimary).Grow(1)
			if !up.Date.IsZero() {
				ui.Text(c, up.Date.Format("2006-01-02")).FontSize(11).TextColor(p.textSecondary)
			}
		})
		if notes := noteLines(up.Notes); len(notes) > 0 {
			ui.Scroll(c).Height(110).Children(func() {
				ui.Column(c).Padding(0, 4).Gap(2).Children(func() {
					for _, line := range notes {
						switch {
						case line.text == "":
							ui.Box(c).Height(4)
						case line.heading:
							ui.Text(c, line.text).FontSize(11).Bold().TextColor(p.textPrimary).Padding(0, 2)
						default:
							ui.Text(c, line.text).FontSize(11).TextColor(p.textSecondary).Wrap()
						}
					}
				})
			})
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "下载并校验签名后替换应用，资料库不变。").FontSize(11).TextColor(p.textDisabled).Grow(1).Wrap()
			if ui.Button(c, "检查更新…").Clicked() {
				a.checkForUpdatesInline()
			}
			if ui.PrimaryButton(c, "立即更新").Clicked() {
				a.installUpdate()
			}
		})

	case updateDownloading:
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Progress(c, a.updProgress).Height(6).Grow(1)
			ui.Textf(c, "%d%%", int(a.updProgress*100)).FontSize(11).TextColor(p.textSecondary)
		})
		ui.Text(c, "正在下载并校验签名，不会影响现在的照片库。").FontSize(11).TextColor(p.textSecondary)

	case updateInstalled:
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "新版本已下载，重启应用后运行它。").FontSize(11).TextColor(p.success).Grow(1).Wrap()
			if ui.PrimaryButton(c, "立即重启").Clicked() {
				restartForUpdate()
			}
		})

	case updateFailed:
		title := "检查更新失败"
		retry := func() { a.checkForUpdatesInline() }
		if a.updAvail != nil {
			title = "下载失败"
			retry = func() {
				a.updPhase = updateFound
				a.installUpdate()
			}
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, title).FontSize(11).Bold().TextColor(p.danger)
				if a.updErr != "" {
					ui.Text(c, a.updErr).FontSize(11).TextColor(p.textSecondary).Wrap()
				}
			})
			if ui.Button(c, "重试").Clicked() {
				retry()
			}
		})

	case updateUnavailable:
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, a.updateSummary()).FontSize(11).TextColor(p.textSecondary).Grow(1).Wrap()
			if ui.Button(c, "打开发布页").Clicked() {
				_ = mygo.Shell.OpenExternal(releasesURL)
			}
		})

	default:
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, a.updateSummary()).FontSize(11).TextColor(p.textSecondary).Grow(1).Wrap()
			if ui.Button(c, "检查更新…").Clicked() {
				a.checkForUpdatesInline()
			}
		})
	}
}
