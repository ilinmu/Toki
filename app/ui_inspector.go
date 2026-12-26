package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type inspectorPreviewMatch struct{}

type inspectorStateKey struct {
	kind string
	path string
}

// inspectorPanel is the column on the right: what is chosen, its properties, its
// tags, its albums and what can be done with it.
func (a *app) inspectorPanel(bpChanged bool) {
	attrs := []s.Attr{s.Width(inspectorWidth), s.NoShrink(true), s.Background(tok.chrome)}
	if bpChanged {
		attrs = append(attrs, ui.Animate(nil))
	} else if a.hasRendered {
		dur := durPanelMouse
		if a.inspectorKeyboard {
			dur = durPanelKey
		}
		attrs = append(attrs,
			s.Enter(s.TranslatePercent(100, 0), s.Opacity(0)),
			s.Exit(s.TranslatePercent(100, 0), s.Opacity(0)),
			ui.Animate(&ui.Transition{
				Animation:    ui.Animation{Duration: dur, Ease: motionEase},
				Pose:         true,
				Opacity:      true,
				ExitDuration: 180 * time.Millisecond,
			}),
		)
	}
	a.inspectorKeyboard = false

	ui.Column().Key("inspector-pane").Style(attrs...).Children(func() {
		ui.Row().Style(s.Height(titlebarHeight), s.Padding(0, 12), s.Gap(8), s.Align(s.Center)).Children(func() {
			a.inspectorHeading("信息")
			ui.Spacer().Style(s.Grow(1))
			a.iconButton(icons.x, "隐藏照片信息 (⇧⌘I)", nil).OnClick(func() {
				a.bpChanged = false
				a.inspectorKeyboard = false
				a.inspectorOpen.Set(false)
			})
		})
		a.hairline(false)
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			stateKey := func() inspectorStateKey {
				selected := a.selectedReactive()
				switch {
				case len(selected) > 1:
					return inspectorStateKey{kind: "insp-many"}
				case len(selected) == 1:
					return inspectorStateKey{kind: "insp-photo", path: selected[0].Path}
				default:
					cur := a.current.Get()
					if a.mode.Get() == 2 && a.lib.Get(cur) != nil {
						return inspectorStateKey{kind: "insp-photo", path: cur}
					}
					return inspectorStateKey{kind: "insp-overview"}
				}
			}

			ui.DynamicOn(stateKey, func(k inspectorStateKey) {
				bodyAttrs := []s.Attr{s.Padding(16), s.Gap(4)}
				if a.hasRendered {
					bodyAttrs = append(bodyAttrs,
						s.Enter(s.Y(6), s.Opacity(0)),
						s.Exit(s.Opacity(0)),
						ui.Animate(&ui.Transition{
							Animation:    ui.Animation{Duration: 240 * time.Millisecond, Ease: motionEase},
							Pose:         true,
							Opacity:      true,
							ExitDuration: 100 * time.Millisecond,
						}),
					)
				}
				ui.Column().Key(k.kind).Style(bodyAttrs...).Children(func() {
					switch k.kind {
					case "insp-many":
						a.inspectorMany()
					case "insp-photo":
						if ph := a.lib.Get(k.path); ph != nil {
							a.inspectorPhoto(ph)
						} else {
							a.inspectorOverview()
						}
					default:
						a.inspectorOverview()
					}
				})
			})
		})
	})
}

// inspectorSection is a titled part of the inspector, under a hairline.
func (a *app) inspectorSection(title string, fn func()) {
	ui.Box().Style(s.Height(8))
	a.hairline(false)
	ui.Column().Style(s.Padding(10, 0, 10, 0), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			a.inspectorHeading(title)
			ui.Spacer().Style(s.Grow(1))
		})
		fn()
	})
}

// inspectorOverview is what the inspector shows when no photo is chosen: what
// the library holds.
func (a *app) inspectorOverview() {
	libMemo := ui.NewMemoFunc(func() *libraryData {
		_ = a.libRev.Get()
		return a.library()
	}, func(x, y *libraryData) bool { return x == y })

	ui.Column().Style(s.Gap(8), s.Padding(12, 0, 12, 0)).Children(func() {
		ui.Box().Style(s.Width(44), s.Height(44), s.Radius(10), s.BorderWidth(1), s.BorderColor(tok.borderSubtle), s.Background(tok.elevated), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			glyph(icons.info, 20, tok.textSecondary)
		})
		ui.Text("选择一张照片").Style(s.FontSize(15), s.FontWeight(s.Bold))
		ui.Text("在照片上单击可查看拍摄信息、评分、标签和所属相册。").
			Style(s.FontSize(12), s.TextColor(tok.textSecondary))
	})
	a.hairline(false)
	ui.Column().Style(s.Padding(12, 0), s.Gap(2)).Children(func() {
		a.inspectorHeading("资料库")
		ui.Box().Style(s.Height(4))
		a.overviewRow("照片", func() string { return itoa(libMemo.Get().counts.all) })
		a.overviewRow("收藏", func() string { return itoa(libMemo.Get().counts.favorites) })
		a.overviewRow("已编辑", func() string { return itoa(libMemo.Get().counts.edited) })
		a.overviewRow("相册", func() string { return itoa(len(libMemo.Get().albums)) })
		a.overviewRow("标签", func() string { return itoa(len(libMemo.Get().tags)) })
		a.overviewRow("占用空间", func() string { return humanSize(libMemo.Get().counts.bytes) })
	})
}

// overviewRow is one line of the library overview.
func (a *app) overviewRow(label string, value func() string) {
	ui.Row().Style(s.Gap(8), s.Padding(4, 0)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(tok.textSecondary), s.Grow(1))
		ui.Text(value).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(tok.textPrimary))
	})
}

// inspectorPhoto is the inspector for one photo.
func (a *app) inspectorPhoto(ph *Photo) {
	bmpMemo := ui.NewMemoFunc(func() *ui.Bitmap {
		_ = a.thumbRev.Get()
		_ = a.draftRev.Get()
		_ = a.libRev.Get()
		b, _ := a.previewBitmap(ph, 480)
		return b
	}, func(x, y *ui.Bitmap) bool { return x == y })

	preview := ui.Box().Style(
		s.Width(s.Fill), s.AspectRatio(4.0/3.0), s.Radius(4), s.Overflow(s.Clip), s.Background(tok.imageMat),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 240 * time.Millisecond, Ease: motionEase},
			Position:     true,
			Size:         true,
			Colors:       true,
			Shadow:       true,
			Match:        inspectorPreviewMatch{},
			ScaleContent: true,
		}),
	).Children(func() {
		ui.Show(func() bool { return bmpMemo.Get() != nil }, func() {
			ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	})

	ui.Column().Style(s.Padding(10, 0, 10, 0), s.Gap(2)).Children(func() {
		ui.Text(ph.Name).Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text(func() string {
			_ = a.libRev.Get()
			meta := ph.Taken().Format("2006-01-02 15:04")
			if !ph.Edit.IsZero() {
				meta += " · 已编辑"
			}
			return meta
		}).Style(s.FontSize(12), s.TextColor(tok.textSecondary))
	})

	// Rating and favorite heart.
	ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
		a.ratingRow(ph, 16)
		ui.Spacer().Style(s.Grow(1))
		heart := a.iconButtonTint(
			func() *ui.SVG {
				_ = a.libRev.Get()
				if ph.Favorite {
					return icons.heartFilled
				}
				return icons.heart
			},
			func() string {
				_ = a.libRev.Get()
				if ph.Favorite {
					return "取消收藏 (F)"
				}
				return "收藏 (F)"
			},
			func() s.Color {
				_ = a.libRev.Get()
				if ph.Favorite {
					return tok.favorite
				}
				return tok.textSecondary
			},
		)
		heart.OnClick(func() {
			ph.Favorite = !ph.Favorite
			a.viewKey = ""
			a.save()
			if ph.Favorite {
				a.celebrate(heart, preview.Bounds())
			}
		})
	})

	a.inspectorSection("照片信息", func() {
		a.infoRowStatic("文件名", ph.Name)
		a.infoRowStatic("尺寸", fmt.Sprintf("%d × %d", ph.Width, ph.Height))
		a.infoRowStatic("文件大小", humanSize(ph.Size))
		a.infoRowStatic("拍摄时间", ph.Taken().Format("2006-01-02 15:04:05"))
		a.infoRowStatic("文件夹", filepath.Base(filepath.Dir(ph.Path)))
		a.infoRow("相册", func() string {
			_ = a.libRev.Get()
			return a.albumNames(ph)
		})
		if ph.Make != "" || ph.Model != "" {
			a.infoRowStatic("相机", strings.TrimSpace(ph.Make+" "+ph.Model))
		}
		if ph.ISO > 0 {
			a.infoRowStatic("ISO", itoa(ph.ISO))
		}
		if ph.FNumber > 0 {
			a.infoRowStatic("光圈", fmt.Sprintf("f/%.1f", ph.FNumber))
		}
		if ph.ExposureTime != "" {
			a.infoRowStatic("曝光", ph.ExposureTime)
		}
		if ph.FocalLength > 0 {
			a.infoRowStatic("焦距", itoa(ph.FocalLength)+" mm")
		}
		if ph.HasGPS {
			a.infoRowStatic("位置", fmt.Sprintf("%.5f, %.5f", ph.Lat, ph.Lon))
		}
	})

	a.inspectorSection("标签", func() {
		tagsMemo := ui.NewMemoFunc(func() []string {
			_ = a.libRev.Get()
			return append([]string(nil), ph.Tags...)
		}, nil)
		ui.Show(func() bool { return len(tagsMemo.Get()) == 0 }, func() {
			ui.Text("还没有标签").Style(s.FontSize(11), s.TextColor(tok.textDisabled))
		})
		ui.Row().Style(s.Wrap(true), s.Gap(4)).Children(func() {
			ui.For(tagsMemo, func(tag string) string { return tag }, func(tag string) {
				chip := a.cardChip(tag, true).Style(
					s.Enter(s.Scale(0.85), s.Opacity(0)),
					s.Exit(s.Scale(0.85), s.Opacity(0)),
					ui.Animate(&ui.Transition{
						Animation:    ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseInOut},
						Position:     true,
						Pose:         true,
						Opacity:      true,
						ExitDuration: 120 * time.Millisecond,
					}),
				)
				chip.OnClick(func() {
					a.removeTagByName(ph, tag)
				})
			})
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			apply := func() {
				tag := strings.TrimSpace(a.tagEntry.Peek())
				if tag == "" {
					return
				}
				if !ph.HasTag(tag) {
					ph.Tags = append(ph.Tags, tag)
				}
				a.lib.LearnTag(tag)
				a.tagEntry.Set("")
				a.viewKey = ""
				a.save()
				if a.set.WriteMetadata {
					go writeMetadata(ph.Path, ph.Caption, ph.Tags, ph.Stars)
				}
			}
			ui.TextInput(a.tagEntry).Placeholder("添加标签").OnSubmit(apply).Style(s.Grow(1)).Label("添加标签")
			a.iconButton(icons.plus, "添加标签", nil).OnClick(apply)
		})
	})

	a.inspectorSection("所属相册", func() {
		albumsMemo := ui.NewMemoFunc(func() []albumRow {
			_ = a.libRev.Get()
			return a.library().albums
		}, nil)
		albumNamesMemo := ui.NewMemoFunc(func() []string {
			albums := albumsMemo.Get()
			names := make([]string, 0, len(albums))
			for _, al := range albums {
				names = append(names, al.name)
			}
			return names
		}, nil)
		ui.Watch(func() int { return len(albumsMemo.Get()) }, func(n, _ int) {
			if n > 0 && a.albumPick.Peek() == "" {
				a.albumPick.Set(albumsMemo.Peek()[0].name)
			}
		})
		ui.Show(func() bool { return len(albumsMemo.Get()) == 0 }, func() {
			ui.Text("还没有相册").Style(s.FontSize(11), s.TextColor(tok.textDisabled))
		}, func() {
			ui.Row().Style(s.Gap(6)).Children(func() {
				ui.Select(a.albumPick, albumNamesMemo).Style(s.Grow(1)).Label("相册")
				a.actionButton("加入", icons.plus).OnClick(func() {
					pick := a.albumPick.Peek()
					for _, al := range albumsMemo.Peek() {
						if al.name == pick {
							a.lib.AddToAlbum(al.id, []*Photo{ph})
							a.viewKey = ""
							a.save()
							a.status.Set("已加入相册「" + al.name + "」")
						}
					}
				})
			})
		})
	})

	a.inspectorSection("操作", func() {
		ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
			a.actionButton("大图查看", icons.expand).OnClick(func() {
				a.openViewer(ph.Path)
			})
			a.actionButton("编辑", icons.sliders).OnClick(func() {
				a.openPhoto(ph.Path)
				a.openEditPanel(ph)
			})
			expBtn := a.actionButton("导出", icons.download)
			expBtn.OnClick(func() {
				a.setModalOrigin(expBtn, false)
				a.sel.Replace(ph.Path)
				a.openExport()
			})
			a.actionButton("在 Finder 中显示", icons.folder).OnClick(func() {
				revealInFinder(ph.Path)
			})
			a.actionButton("移出库", icons.trash).OnClick(func() {
				a.sel.Replace(ph.Path)
				a.forgetSelected()
			})
		})
	})
}

// albumNames lists the albums a photo is in, for the metadata grid.
func (a *app) albumNames(ph *Photo) string {
	var names []string
	for _, al := range a.library().albums {
		if ph.InAlbum(al.id) {
			names = append(names, al.name)
		}
	}
	if len(names) == 0 {
		return "未加入相册"
	}
	return strings.Join(names, "、")
}

// removeTag takes one tag off a photo by index.
func (a *app) removeTag(ph *Photo, i int) {
	if i < 0 || i >= len(ph.Tags) {
		return
	}
	ph.Tags = append(ph.Tags[:i:i], ph.Tags[i+1:]...)
	a.viewKey = ""
	a.save()
}

// removeTagByName removes the first occurrence of tag from ph.
func (a *app) removeTagByName(ph *Photo, tag string) {
	for i, t := range ph.Tags {
		if t == tag {
			a.removeTag(ph, i)
			return
		}
	}
}

// inspectorMany is the inspector for a choice of several photos.
func (a *app) inspectorMany() {
	chosenMemo := ui.NewMemoFunc(func() []*Photo {
		_ = a.libRev.Get()
		return a.selectedReactive()
	}, nil)

	bmpMemo := ui.NewMemoFunc(func() *ui.Bitmap {
		_ = a.thumbRev.Get()
		chosen := chosenMemo.Get()
		if len(chosen) == 0 {
			return nil
		}
		first := chosen[0]
		b, _ := a.thumbs.Bitmap(first.Path, first.ModUnix, 480, first.Edit)
		return b
	}, func(x, y *ui.Bitmap) bool { return x == y })

	ui.Box().Style(
		s.Width(s.Fill), s.AspectRatio(4.0/3.0), s.Radius(4), s.Overflow(s.Clip), s.Background(tok.imageMat),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 240 * time.Millisecond, Ease: motionEase},
			Position:     true,
			Size:         true,
			Colors:       true,
			Shadow:       true,
			Match:        inspectorPreviewMatch{},
			ScaleContent: true,
		}),
	).Children(func() {
		ui.Show(func() bool { return bmpMemo.Get() != nil }, func() {
			ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	})

	ui.Column().Style(s.Padding(10, 0, 10, 0), s.Gap(2)).Children(func() {
		ui.Text(func() string {
			return fmt.Sprintf("%d 张照片", len(chosenMemo.Get()))
		}).Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text(func() string {
			favorites := 0
			for _, ph := range chosenMemo.Get() {
				if ph.Favorite {
					favorites++
				}
			}
			return fmt.Sprintf("已选 %d 张收藏 · 可一起打星、加标签或加入相册", favorites)
		}).Style(s.FontSize(12), s.TextColor(tok.textSecondary))
	})

	a.inspectorSection("批量操作", func() {
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			a.chip("★ 打星", nil).OnClick(func() {
				a.starSelection(1)
			})
			a.chip("收藏", nil).OnClick(func() {
				a.toggleFavoriteCurrent()
			})
			tagBtn := a.chip("标签…", nil)
			tagBtn.OnClick(func() {
				a.setModalOrigin(tagBtn, false)
				a.tagOpen.Set(true)
			})
			albumBtn := a.chip("加入相册…", nil)
			albumBtn.OnClick(func() {
				a.setModalOrigin(albumBtn, false)
				a.albumOpen.Set(true)
			})
			ui.Show(func() bool { return strings.HasPrefix(a.nav.Get(), "album:") }, func() {
				a.chip("从当前相册移出", nil).OnClick(func() {
					a.removeFromAlbum(strings.TrimPrefix(a.nav.Peek(), "album:"))
				})
			})
			a.chip("取消选择", nil).OnClick(func() {
				a.sel.Clear()
			})
		})
	})

	a.inspectorSection("选中的照片", func() {
		headMemo := ui.NewMemoFunc(func() []*Photo {
			chosen := chosenMemo.Get()
			if len(chosen) > 8 {
				return chosen[:8]
			}
			return chosen
		}, nil)
		ui.Row().Style(s.Wrap(true), s.Gap(4)).Children(func() {
			ui.For(headMemo, func(ph *Photo) string { return ph.Path }, func(ph *Photo) {
				ui.Text(ph.Name).Style(
					s.FontSize(11), s.TextColor(tok.textPrimary), s.Padding(4, 8), s.Radius(4),
					s.BorderWidth(1), s.BorderColor(tok.borderSubtle), s.Background(tok.elevated),
					s.MaxWidth(150), s.SingleLine(true),
				)
			})
			ui.Show(func() bool { return len(chosenMemo.Get()) > 8 }, func() {
				ui.Text(func() string { return fmt.Sprintf("+%d", len(chosenMemo.Get())-8) }).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
			})
		})
	})

	a.inspectorSection("操作", func() {
		ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
			expBtn := a.actionButton("导出", icons.download)
			expBtn.OnClick(func() {
				a.setModalOrigin(expBtn, false)
				a.openExport()
			})
			a.actionButton("写入元数据", icons.tag).OnClick(func() {
				a.writeMetadataForSelection()
			})
			a.actionButton("移出库", icons.trash).OnClick(func() {
				a.forgetSelected()
			})
		})
	})
}
