package main

import (
	"fmt"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// updatePill is the title bar's notice that a newer version was found, or
// that a downloaded one waits for a restart. Clicking it opens the update
// panel.
func (a *app) updatePill() {
	ui.Show(func() bool {
		ph := a.updPhase.Get()
		return ph == updateFound || ph == updateInstalled
	}, func() {
		labelFn := func() string {
			if a.updPhase.Get() == updateInstalled {
				return "重启以更新"
			}
			if a.updAvail != nil {
				return "有新版本 " + a.updAvail.Version
			}
			return "有新版本"
		}
		tipFn := func() string {
			if a.updPhase.Get() == updateInstalled {
				return "新版本已下载，重启应用后生效"
			}
			return "查看并安装新版本"
		}
		b := ui.ButtonBase().Style(
			s.Height(controlCompact), s.Padding(0, 8), s.Gap(6), s.Radius(6),
			s.BorderWidth(1), s.BorderColor(tok.accent),
			s.Background(s.Transparent),
			s.Hover(s.Background(tok.selected)),
			s.FocusVisible(s.Background(tok.selected)),
		).Label(labelFn).Tooltip(tipFn)
		b.Children(func() {
			glyph(icons.download, 14, tok.accent)
			ui.Text(labelFn).Style(s.FontSize(12), s.TextColor(tok.accent), s.SingleLine(true))
		})
		b.OnClick(func() {
			a.setModalOrigin(b, false)
			a.updOpen.Set(true)
		})
	})
}

// updateDialog is the panel that says where a check stands.
func (a *app) updateDialog() {
	ui.Dialog(a.updOpen, func(panel ui.Element) {
		a.modalContainer("modal-update", 460, func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("软件更新").Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1))
				ui.Textf("当前版本 %s", appVersion()).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
			})
			ui.DynamicOn(a.updPhase.Get, func(phase updatePhase) {
				a.updatePanel(phase)
			})
		})
	})
}

// updatePanel is the body of the update dialog, by phase.
func (a *app) updatePanel(phase updatePhase) {
	switch phase {
	case updateChecking:
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Spinner().Label("正在检查更新")
			ui.Text("正在检查更新…").Style(s.FontSize(13), s.TextColor(tok.textSecondary))
		})
		a.updateButtons("关闭", func() { a.updOpen.Set(false) }, "", nil)

	case updateLatest:
		ui.Text("已是最新版本。").Style(s.FontSize(13), s.TextColor(tok.textPrimary))
		ui.Text(func() string { return checkedAtText(a.updCheckedAt.Get()) }).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
		a.updateButtons("关闭", func() { a.updOpen.Set(false) }, "", nil)

	case updateFound, updateDownloading, updateInstalled:
		a.updateRelease(phase)

	case updateFailed:
		title, hint := "检查更新失败", "可以稍后再试；网络恢复后自动检查也会继续。"
		if a.updAvail != nil {
			title, hint = "下载失败", "新版本还没有下载完，可以重试。"
		}
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(tok.danger))
		ui.Show(func() bool { return a.updErr.Get() != "" }, func() {
			ui.Text(a.updErr).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
		})
		ui.Text(hint).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
		retry := func() { a.checkForUpdates(true) }
		if a.updAvail != nil {
			retry = func() {
				a.updPhase.Set(updateFound)
				a.installUpdate()
			}
		}
		a.updateButtons("关闭", func() { a.updOpen.Set(false) }, "重试", retry)

	case updateUnavailable:
		ui.Text("这个构建不能自动更新。").Style(s.FontSize(13), s.TextColor(tok.textPrimary))
		ui.Text("开发版，或安装位置不允许写入（例如包管理器安装到 /opt）。"+
			"可以到发布页下载安装包，替换现在的版本。").Style(s.FontSize(11), s.TextColor(tok.textSecondary))
		a.updateButtons("关闭", func() { a.updOpen.Set(false) }, "打开发布页", func() {
			_ = mygo.Shell.OpenExternal(releasesURL)
		})

	default:
		ui.Text(func() string { return checkedAtText(a.updCheckedAt.Get()) }).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
		a.updateButtons("关闭", func() { a.updOpen.Set(false) }, "检查更新", func() { a.checkForUpdates(true) })
	}
}

// updateRelease is the panel of a newer version.
func (a *app) updateRelease(phase updatePhase) {
	up := a.updAvail
	if up == nil {
		ui.Text("正在获取新版本…").Style(s.FontSize(13), s.TextColor(tok.textSecondary))
		a.updateButtons("关闭", func() { a.updOpen.Set(false) }, "", nil)
		return
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text("新版本 "+up.Version).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(tok.textPrimary), s.Grow(1))
		if !up.Date.IsZero() {
			ui.Text(up.Date.Format("2006-01-02")).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
		}
	})
	if notes := noteLines(up.Notes); len(notes) > 0 {
		ui.ScrollView().Style(s.Height(180)).Children(func() {
			ui.Column().Style(s.Padding(0, 4), s.Gap(2)).Children(func() {
				for _, line := range notes {
					switch {
					case line.text == "":
						ui.Box().Style(s.Height(4))
					case line.heading:
						ui.Text(line.text).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(tok.textPrimary), s.Padding(0, 2))
					default:
						ui.Text(line.text).Style(s.FontSize(12), s.TextColor(tok.textSecondary))
					}
				}
			})
		})
	}

	switch phase {
	case updateDownloading:
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.ProgressBar(a.updProgress).Style(s.Height(6), s.Grow(1))
			ui.Text(func() string {
				return fmt.Sprintf("%d%%", int(a.updProgress.Get()*100))
			}).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
		})
		ui.Text("正在下载并校验签名，不会影响现在的照片库。").Style(s.FontSize(11), s.TextColor(tok.textSecondary))
		a.updateButtons("关闭", func() { a.updOpen.Set(false) }, "", nil)

	case updateInstalled:
		ui.Text("新版本已下载，重启应用后运行它。资料库、设置与缩略图都在原处。").Style(s.FontSize(12), s.TextColor(tok.textSecondary))
		a.updateButtons("稍后", func() { a.updOpen.Set(false) }, "立即重启", restartForUpdate)

	default:
		ui.Text("更新会下载并校验签名的安装包，然后在原位置替换应用；原文件与资料库不会被改动。").
			Style(s.FontSize(11), s.TextColor(tok.textSecondary))
		a.updateButtons("稍后", func() { a.updOpen.Set(false) }, "立即更新", func() { a.installUpdate() })
	}
}

// updateButtons is the row of actions at the foot of the update panel.
func (a *app) updateButtons(quiet string, onQuiet func(), primary string, onPrimary func()) {
	ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
		ui.Button(quiet).OnClick(func() {
			onQuiet()
		})
		if primary != "" {
			ui.PrimaryButton(primary).OnClick(func() {
				if onPrimary != nil {
					onPrimary()
				}
			})
		}
	})
}

// settingsUpdateSection renders the inline software-update check, progress, and
// release notes inside the settings modal.
func (a *app) settingsUpdateSection() {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text("软件更新").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(tok.textSecondary), s.Grow(1))
		ui.Textf("当前版本 %s", appVersion()).Style(s.FontSize(11), s.TextColor(tok.textDisabled))
	})
	ui.Checkbox(a.autoCheckUpdate, "自动检查更新（每 24 小时）").OnChange(func() {
		a.set.AutoCheckUpdate = a.autoCheckUpdate.Peek()
		a.saveSettings()
		a.startUpdates()
	})

	ui.DynamicOn(a.updPhase.Get, func(phase updatePhase) {
		switch phase {
		case updateChecking:
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner().Label("正在检查更新")
				ui.Text("正在检查更新…").Style(s.FontSize(11), s.TextColor(tok.textSecondary), s.Grow(1))
			})

		case updateFound:
			up := a.updAvail
			if up == nil {
				ui.Text("正在获取新版本…").Style(s.FontSize(11), s.TextColor(tok.textSecondary))
				return
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text("发现新版本 "+up.Version).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(tok.textPrimary), s.Grow(1))
				if !up.Date.IsZero() {
					ui.Text(up.Date.Format("2006-01-02")).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
				}
			})
			if notes := noteLines(up.Notes); len(notes) > 0 {
				ui.ScrollView().Style(s.Height(110)).Children(func() {
					ui.Column().Style(s.Padding(0, 4), s.Gap(2)).Children(func() {
						for _, line := range notes {
							switch {
							case line.text == "":
								ui.Box().Style(s.Height(4))
							case line.heading:
								ui.Text(line.text).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(tok.textPrimary), s.Padding(0, 2))
							default:
								ui.Text(line.text).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
							}
						}
					})
				})
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text("下载并校验签名后替换应用，资料库不变。").Style(s.FontSize(11), s.TextColor(tok.textDisabled), s.Grow(1))
				ui.Button("检查更新…").OnClick(func() {
					a.checkForUpdatesInline()
				})
				ui.PrimaryButton("立即更新").OnClick(func() {
					a.installUpdate()
				})
			})

		case updateDownloading:
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.ProgressBar(a.updProgress).Style(s.Height(6), s.Grow(1))
				ui.Text(func() string {
					return fmt.Sprintf("%d%%", int(a.updProgress.Get()*100))
				}).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
			})
			ui.Text("正在下载并校验签名，不会影响现在的照片库。").Style(s.FontSize(11), s.TextColor(tok.textSecondary))

		case updateInstalled:
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("新版本已下载，重启应用后运行它。").Style(s.FontSize(11), s.TextColor(tok.success), s.Grow(1))
				ui.PrimaryButton("立即重启").OnClick(func() {
					restartForUpdate()
				})
			})

		case updateFailed:
			title := "检查更新失败"
			retry := func() { a.checkForUpdatesInline() }
			if a.updAvail != nil {
				title = "下载失败"
				retry = func() {
					a.updPhase.Set(updateFound)
					a.installUpdate()
				}
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
					ui.Text(title).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(tok.danger))
					ui.Show(func() bool { return a.updErr.Get() != "" }, func() {
						ui.Text(a.updErr).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
					})
				})
				ui.Button("重试").OnClick(func() {
					retry()
				})
			})

		case updateUnavailable:
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(a.updateSummaryReactive).Style(s.FontSize(11), s.TextColor(tok.textSecondary), s.Grow(1))
				ui.Button("打开发布页").OnClick(func() {
					_ = mygo.Shell.OpenExternal(releasesURL)
				})
			})

		default:
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(a.updateSummaryReactive).Style(s.FontSize(11), s.TextColor(tok.textSecondary), s.Grow(1))
				ui.Button("检查更新…").OnClick(func() {
					a.checkForUpdatesInline()
				})
			})
		}
	})
}
