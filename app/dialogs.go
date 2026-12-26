package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dialogs draws the panels the user opens over the window.
func (a *app) dialogs() {
	a.exportDialog()
	a.settingsDialog()
	a.newAlbumDialog()
	a.albumDialog()
	a.tagDialog()
	a.updateDialog()
}

// newAlbumDialog names a new album and gives it a line of description.
func (a *app) newAlbumDialog() {
	ui.Dialog(a.newAlbumOpen, func(panel ui.Element) {
		a.modalContainer("modal-new-album", 400, func() {
			ui.Text("新相册").Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Text("为一组照片命名，之后可以把照片放进它").Style(s.FontSize(12), s.TextColor(tok.textSecondary))
			ui.Field("相册名称", func() {
				ui.TextInput(a.albumName).Placeholder("例如：海边的周末").MaxLength(24).AutoFocus()
			})
			ui.Field("简短说明（可选）", func() {
				ui.TextArea(a.albumDesc).Placeholder("这组照片的共同记忆").MaxLength(80).Style(s.Height(64))
			})
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button("取消").OnClick(func() {
					a.newAlbumOpen.Set(false)
				})
				ui.PrimaryButton("创建相册").Disabled(func() bool {
					return strings.TrimSpace(a.albumName.Get()) == ""
				}).OnClick(func() {
					a.createAlbum()
				})
			})
		})
	})
}

// createAlbum makes the album the dialog names, and shows it.
func (a *app) createAlbum() {
	name := strings.TrimSpace(a.albumName.Peek())
	if name == "" {
		return
	}
	al := a.lib.CreateAlbumWith(name, strings.TrimSpace(a.albumDesc.Peek()))
	a.albumName.Set("")
	a.albumDesc.Set("")
	a.newAlbumOpen.Set(false)
	a.viewKey = ""
	a.save()
	a.navigate("album:" + al.ID)
	a.status.Set("已创建相册「" + al.Name + "」")
}

// exportDialog asks where to export the chosen photos and how.
func (a *app) exportDialog() {
	var qualityNames []string
	for _, q := range exportQualities {
		qualityNames = append(qualityNames, q.Name)
	}
	ui.Dialog(a.exportOpen, func(panel ui.Element) {
		a.modalContainer("modal-export", 460, func() {
			ui.Text("导出照片").Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Text(func() string {
				return fmt.Sprintf("%d 张照片，编辑会一起应用，原文件不动", len(a.targetReactive()))
			}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

			ui.Field("导出位置", func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(a.formDir).Style(s.FontSize(11), s.SingleLine(true), s.Grow(1), s.TextColor(s.Palette.TextMuted))
					ui.Button("浏览…").OnClick(func() {
						if paths, err := dialogOpenDir(a.win, "选择导出位置"); err == nil && len(paths) > 0 {
							a.form.Dir = paths[0]
							a.formDir.Set(paths[0])
						}
					})
				})
			})
			ui.Field("文件夹名", func() {
				ui.TextInput(a.formFolder).Placeholder("libra-export").OnChange(func() {
					a.form.Folder = a.formFolder.Peek()
				})
			})
			ui.Field("图像尺寸", func() {
				ui.Select(a.formSizeName, exportSizeNames).OnChange(func() {
					chosen := a.formSizeName.Peek()
					for i, n := range exportSizeNames {
						if n == chosen {
							a.form.Size = i
						}
					}
				})
			})
			ui.Field("JPEG 质量", func() {
				ui.Select(a.formQualityName, qualityNames).OnChange(func() {
					chosen := a.formQualityName.Peek()
					for i, n := range qualityNames {
						if n == chosen {
							a.set.ExportQuality = i
							a.saveSettings()
						}
					}
				})
			})
			ui.Field("水印文字", func() {
				ui.TextInput(a.formWatermark).Placeholder("姓名、网址或版权声明，留空则不加").OnChange(func() {
					a.form.Watermark = a.formWatermark.Peek()
				})
			})
			ui.Checkbox(a.formNumbers, "文件名加序号以保持顺序").OnChange(func() {
				a.form.Numbers = a.formNumbers.Peek()
			})
			ui.Divider()
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button("取消").OnClick(func() {
					a.exportOpen.Set(false)
				})
				ui.PrimaryButton("导出").OnClick(func() {
					photos := a.target()
					form := exportForm{
						Dir:       a.formDir.Peek(),
						Folder:    a.formFolder.Peek(),
						Size:      a.form.Size,
						Numbers:   a.formNumbers.Peek(),
						Watermark: a.formWatermark.Peek(),
					}
					a.form = form
					a.runExport(photos, form)
				})
			})
		})
	})
}

// settingsDialog changes the preferences.
func (a *app) settingsDialog() {
	ui.Dialog(a.settingsOpen, func(panel ui.Element) {
		cacheRev := ui.NewSignal(0)
		a.modalContainer("modal-settings", 440, func() {
			ui.Text("设置").Style(s.FontSize(16), s.FontWeight(s.Bold))

			ui.Field("照片排序", func() {
				ui.Select(a.sortOrder, sortNames)
			})
			ui.Text("尺寸与排序在工具栏右侧。").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			ui.Checkbox(a.dedupe, "扫描时跳过内容重复的照片").OnChange(func() {
				a.set.Dedupe = a.dedupe.Peek()
				a.saveSettings()
			})
			ui.Checkbox(a.confirmForget, "把照片移出库前确认").OnChange(func() {
				a.set.ConfirmForget = a.confirmForget.Peek()
				a.saveSettings()
			})
			ui.Checkbox(a.confirmUnwatch, "把文件夹移出资料库前确认").OnChange(func() {
				a.set.ConfirmUnwatch = a.confirmUnwatch.Peek()
				a.saveSettings()
			})
			ui.Checkbox(a.showNames, "在缩略图下显示文件名").OnChange(func() {
				a.set.ShowNames = a.showNames.Peek()
				a.saveSettings()
			})
			ui.Checkbox(a.writeMetadata, "更改说明或标签时同时写入文件元数据").OnChange(func() {
				a.set.WriteMetadata = a.writeMetadata.Peek()
				a.saveSettings()
			})
			ui.Divider()
			a.settingsUpdateSection()
			ui.Divider()
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(func() string {
					_ = cacheRev.Get()
					return fmt.Sprintf("缩略图缓存：%.1f MB", float64(a.thumbs.size())/(1<<20))
				}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1))
				ui.Button("清空").OnClick(func() {
					if err := a.thumbs.clearDisk(); err == nil {
						cacheRev.Update(func(n int) int { return n + 1 })
						a.status.Set("缩略图缓存已清空")
					}
				})
			})
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				ui.PrimaryButton("完成").OnClick(func() {
					a.settingsOpen.Set(false)
				})
			})
		})
	})
}

// albumDialog adds the chosen photos to an album.
func (a *app) albumDialog() {
	ui.Dialog(a.albumOpen, func(panel ui.Element) {
		albumsMemo := ui.NewMemoFunc(func() []albumRow {
			_ = a.libRev.Get()
			return a.library().albums
		}, nil)
		a.modalContainer("modal-album", 380, func() {
			ui.Text("加入相册").Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Text(func() string {
				return fmt.Sprintf("选中 %d 张", len(a.targetReactive()))
			}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

			ui.For(albumsMemo, func(al albumRow) string { return al.id }, func(al albumRow) {
				ui.Button(al.name + "  ·  " + itoa(al.count) + " 张").OnClick(func() {
					a.lib.AddToAlbum(al.id, a.target())
					a.save()
					a.albumOpen.Set(false)
					a.status.Set("已加入相册「" + al.name + "」")
				})
			})
			ui.Divider()
			ui.Field("新建相册", func() {
				createAndAdd := func() {
					name := strings.TrimSpace(a.albumName.Peek())
					if name == "" {
						return
					}
					al := a.lib.CreateAlbum(name)
					a.lib.AddToAlbum(al.ID, a.target())
					a.albumName.Set("")
					a.save()
					a.albumOpen.Set(false)
					a.status.Set("已创建相册「" + al.Name + "」")
				}
				ui.Row().Style(s.Gap(6)).Children(func() {
					ui.TextInput(a.albumName).Placeholder("相册名").OnSubmit(createAndAdd).Style(s.Grow(1))
					ui.PrimaryButton("创建并加入").OnClick(createAndAdd)
				})
			})
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				ui.Button("取消").OnClick(func() {
					a.albumOpen.Set(false)
				})
			})
		})
	})
}

// tagDialog tags the chosen photos.
func (a *app) tagDialog() {
	ui.Dialog(a.tagOpen, func(panel ui.Element) {
		tagsMemo := ui.NewMemoFunc(func() []tagRow {
			_ = a.libRev.Get()
			return a.library().tags
		}, nil)
		a.modalContainer("modal-tag", 400, func() {
			ui.Text("添加标签").Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Text(func() string {
				return fmt.Sprintf("选中 %d 张", len(a.targetReactive()))
			}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

			apply := func() {
				tag := strings.TrimSpace(a.tagText.Peek())
				if tag == "" {
					return
				}
				for _, p := range a.target() {
					if !p.HasTag(tag) {
						p.Tags = append(p.Tags, tag)
					}
				}
				a.lib.LearnTag(tag)
				a.tagText.Set("")
				a.viewKey = ""
				a.save()
				a.status.Set("已加标签「" + tag + "」")
			}
			ui.Row().Style(s.Gap(6)).Children(func() {
				ui.TextInput(a.tagText).Placeholder("标签名，例如 家庭").OnSubmit(apply).Style(s.Grow(1)).AutoFocus()
				ui.PrimaryButton("添加").OnClick(apply)
			})
			ui.Show(func() bool { return len(tagsMemo.Get()) > 0 }, func() {
				ui.Text("已有标签").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
					ui.For(tagsMemo, func(row tagRow) string { return row.name }, func(row tagRow) {
						tag := row.name
						ui.Button(tag).OnClick(func() {
							for _, p := range a.target() {
								if !p.HasTag(tag) {
									p.Tags = append(p.Tags, tag)
								}
							}
							a.viewKey = ""
							a.save()
							a.status.Set("已加标签「" + tag + "」")
						})
					})
				})
			})
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				ui.PrimaryButton("完成").OnClick(func() {
					a.tagOpen.Set(false)
				})
			})
		})
	})
}

// dialogOpenDir asks for one folder.
func dialogOpenDir(parent *mygo.Window, title string) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: title, Directory: true})
}
