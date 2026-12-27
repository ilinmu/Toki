package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	brandName      = "時"
	brandNameLatin = "Toki"
)

func brandTitle() string { return brandName }

// titlebar is the window's own title bar, drawn under the system's window
// controls: the mark, the name of what is shown, the search, the appearance,
// the import and the inspector.
func (a *app) titlebar() {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Row().Style(
		s.Height(func() s.Length {
			h := titlebarHeight
			if bh := bar.Get().Height; bh > h {
				h = bh
			}
			return s.Px(h)
		}),
		s.PaddingStart(func() float32 { return bar.Get().Left + 12 }),
		s.PaddingEnd(12), s.Gap(12), s.Align(s.Center),
		s.Background(tok.chrome),
	).DragWindow().Children(func() {
		ui.Row().Style(s.Width(sidebarWidth-12), s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
			glyph(brandMark, 20, tok.accent)
			ui.Text(brandTitle()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.SingleLine(true))
		})

		ui.Text(a.windowSubtitleReactive).Style(
			s.FontSize(12), s.TextColor(tok.textSecondary),
			s.Grow(1), s.TextAlign(s.Center), s.SingleLine(true),
		)

		ui.Row().Style(s.Gap(8), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			a.searchField()
			a.updatePill()

			// Theme toggle button follows c.Theme().Dark reactively.
			themeTip := func() string {
				if c.Theme().Dark {
					return "切换为浅色外观 (⇧⌘L)"
				}
				return "切换为深色外观 (⇧⌘L)"
			}
			ui.ButtonBase().Group().Style(
				s.Width(controlCompact), s.Height(controlCompact), s.Radius(6), s.Padding(0),
				s.Background(s.Transparent),
				s.Hover(s.Background(tok.hover)),
				s.FocusVisible(s.Background(tok.hover)),
			).Label(themeTip).Tooltip(themeTip).OnClick(func() {
				a.toggleTheme()
			}).Children(func() {
				ui.Icon(func() *ui.SVG {
					if c.Theme().Dark {
						return icons.moon
					}
					return icons.sun
				}).Style(
					s.FontSize(16),
					s.TextColor(tok.textSecondary),
					s.GroupHover(s.TextColor(tok.textPrimary)),
				)
			})

			a.iconButton(icons.refresh, "同步本地文件夹 (⌘R)", a.scanning.Get).OnClick(func() {
				a.refresh()
			})
			a.primaryAction("导入", icons.importFile).OnClick(func() {
				a.addFolder()
			})
			a.iconButton(icons.sidebar, "显示或隐藏照片信息 (⇧⌘I)", a.inspectorOpen.Get).OnClick(func() {
				a.bpChanged = false
				a.inspectorKeyboard = false
				a.inspectorOpen.Set(!a.inspectorOpen.Peek())
			})
			gearBtn := a.iconButton(icons.gear, "设置", nil)
			gearBtn.OnClick(func() {
				a.setModalOrigin(gearBtn, false)
				a.settingsOpen.Set(true)
			})
		})
	})
	ui.Box().Style(s.Height(1), s.Background(tok.borderSubtle))
}

// searchField is the title bar's search: typing filters the library at once.
func (a *app) searchField() {
	ui.Row().Style(s.Width(220), s.Height(controlCompact), s.Gap(4), s.Align(s.Center)).Children(func() {
		input := ui.TextInput(a.query).Placeholder("搜索照片、标签、说明").OnChange(func() {
			if a.mode.Peek() == 2 {
				a.mode.Set(0)
			}
			a.libScroll.ScrollTo(0, 0)
		})
		a.searchInput = input
		input.Style(s.Grow(1)).Label("搜索照片")

		badgeAnim := s.Of(
			s.Enter(s.Opacity(0), s.Scale(0.9)),
			s.Exit(s.Opacity(0), s.Scale(0.9)),
			ui.Animate(&ui.Transition{
				Animation:    ui.Animation{Duration: 150 * time.Millisecond, Ease: motionEase},
				Opacity:      true,
				Pose:         true,
				ExitDuration: 120 * time.Millisecond,
			}),
		)
		ui.Show(func() bool { return a.query.Get() != "" }, func() {
			a.iconButton(icons.x, "清除搜索", nil).Key("search-clear").Style(badgeAnim).OnClick(func() {
				a.query.Set("")
				if a.searchInput != nil && a.searchInput.Valid() {
					a.searchInput.Focus()
				}
			})
		}, func() {
			ui.Text("⌘K").Key("search-hint").Style(s.FontSize(11), s.TextColor(tok.textDisabled), badgeAnim)
		})
	})
}

// windowSubtitleReactive is the name of the place the window shows, in the middle of the title bar.
func (a *app) windowSubtitleReactive() string {
	_ = a.libRev.Get()
	switch {
	case a.lightbox.Get():
		if p := a.lib.Get(a.current.Get()); p != nil {
			return p.Name
		}
		return "照片"
	case a.mode.Get() == 2:
		if a.editOpen.Get() {
			return "编辑照片"
		}
		return "查看详情"
	}
	if q := strings.TrimSpace(a.query.Get()); q != "" {
		return "搜索 · “" + q + "”"
	}
	nav := a.nav.Get()
	switch {
	case nav == "" || nav == "all":
		return "照片图库"
	case nav == "stars":
		return "星标照片"
	case nav == "recent":
		return "最近添加"
	case nav == "favorites":
		return "收藏"
	case nav == "edited":
		return "已编辑"
	case strings.HasPrefix(nav, "album:"):
		if al := a.lib.Album(strings.TrimPrefix(nav, "album:")); al != nil {
			return al.Name
		}
		return "相册"
	case strings.HasPrefix(nav, "tag:"):
		return "标签 · " + strings.TrimPrefix(nav, "tag:")
	case strings.HasPrefix(nav, "folder:"):
		return filepath.Base(strings.TrimPrefix(nav, "folder:"))
	case strings.HasPrefix(nav, "year:"):
		return strings.TrimPrefix(nav, "year:") + " 年"
	}
	return "照片图库"
}

// sidebar is the column of places: the library, the albums, the tags, the
// folders and the years.
func (a *app) sidebar() {
	libMemo := ui.NewMemoFunc(func() *libraryData {
		_ = a.libRev.Get()
		return a.library()
	}, func(x, y *libraryData) bool { return x == y })

	activeNav := func() string {
		n := a.nav.Get()
		m := a.mode.Get()
		if m != 0 && n == "all" {
			return ""
		}
		if n == "" && m == 0 {
			return "all"
		}
		return n
	}

	pillDrawn := func() bool {
		_ = a.animTick.Get()
		return a.sidebarPill.willDraw()
	}

	ui.Column().Style(s.Width(sidebarWidth), s.NoShrink(true), s.Background(tok.chrome)).Children(func() {
		ui.ScrollView().Style(s.Grow(1)).Children(func() {
			col := ui.Column().Style(s.Padding(16, 8), s.Gap(8))
			a.sidebarPill.setContainer(col)
			ui.Watch(activeNav, func(k, _ string) {
				a.sidebarPill.sync(k, a.kickAnim)
			})
			col.Children(func() {
				navItem := func(key, label string, ic *ui.SVG, count func() int, on func() bool) {
					b := a.navButtonPill(label, ic, count, on, pillDrawn)
					a.sidebarPill.register(key, b)
					b.OnClick(func() {
						a.navigate(key)
					})
				}
				ui.Column().Style(s.Gap(4)).Children(func() {
					navItem("all", "全部照片", icons.image,
						func() int { return libMemo.Get().counts.all },
						func() bool { return a.mode.Get() == 0 && a.nav.Get() == "all" })
					navItem("recent", "最近添加", icons.clock,
						func() int { return libMemo.Get().counts.recent },
						func() bool { return a.nav.Get() == "recent" })
					navItem("favorites", "收藏", icons.heart,
						func() int { return libMemo.Get().counts.favorites },
						func() bool { return a.nav.Get() == "favorites" })
					navItem("stars", "星标照片", icons.star,
						func() int { return libMemo.Get().counts.stars },
						func() bool { return a.nav.Get() == "stars" })
					navItem("edited", "已编辑", icons.edit,
						func() int { return libMemo.Get().counts.edited },
						func() bool { return a.nav.Get() == "edited" })
				})

				// Albums.
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					a.sectionLabel("我的相册")
					ui.Spacer().Style(s.Grow(1))
					plusBtn := a.iconButton(icons.plus, "新建相册", nil)
					plusBtn.OnClick(func() {
						a.setModalOrigin(plusBtn, false)
						a.albumName.Set("")
						a.albumDesc.Set("")
						a.newAlbumOpen.Set(true)
					})
				})
				albumsMemo := ui.NewMemoFunc(func() []albumRow {
					return libMemo.Get().albums
				}, nil)
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Show(func() bool { return len(albumsMemo.Get()) == 0 }, func() {
						ui.Text("还没有相册").Style(s.FontSize(12), s.TextColor(tok.textDisabled), s.Padding(0, 8))
					})
					ui.For(albumsMemo, func(al albumRow) string { return al.id }, func(al albumRow) {
						key := "album:" + al.id
						b := a.albumButtonPill(al.name, al.tint, func() int {
							for _, cur := range albumsMemo.Get() {
								if cur.id == al.id {
									return cur.count
								}
							}
							return al.count
						}, func() bool { return a.nav.Get() == key }, pillDrawn)
						a.sidebarPill.register(key, b)
						b.OnClick(func() {
							a.navigate(key)
						})
						b.ContextMenu(func(m *ui.Menu) {
							m.Item("从中移出选中的照片").Disabled(a.sel.PeekLen() == 0).OnClick(func() {
								a.removeFromAlbum(al.id)
							})
							m.Separator()
							m.Item("删除相册「" + al.name + "」").OnClick(func() {
								a.deleteAlbum(al.id)
							})
						})
					})
				})

				// Tags.
				tagsMemo := ui.NewMemoFunc(func() []tagRow {
					return libMemo.Get().tags
				}, nil)
				ui.Show(func() bool { return len(tagsMemo.Get()) > 0 }, func() {
					a.sectionLabel("标签")
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.For(tagsMemo, func(row tagRow) string { return row.name }, func(row tagRow) {
							key := "tag:" + row.name
							b := a.navButtonPill(row.name, icons.tag, func() int {
								for _, cur := range tagsMemo.Get() {
									if cur.name == row.name {
										return cur.count
									}
								}
								return row.count
							}, func() bool { return a.nav.Get() == key }, pillDrawn)
							a.sidebarPill.register(key, b)
							b.OnClick(func() {
								a.navigate(key)
							})
							b.ContextMenu(func(m *ui.Menu) {
								m.Item("删除标签「" + row.name + "」").OnClick(func() {
									a.confirmDeleteTag(row.name)
								})
							})
						})
					})
				})

				// Folders.
				foldersMemo := ui.NewMemoFunc(func() []folderRow {
					return libMemo.Get().folders
				}, nil)
				ui.Show(func() bool { return len(foldersMemo.Get()) > 0 }, func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						a.sectionLabel("文件夹")
						ui.Spacer().Style(s.Grow(1))
						a.iconButton(icons.refresh, "同步文件夹", a.scanning.Get).OnClick(func() {
							a.refresh()
						})
						a.iconButton(icons.plus, "导入文件夹 (⌘O)", nil).OnClick(func() {
							a.addFolder()
						})
					})
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.For(foldersMemo, func(row folderRow) string { return row.path }, func(row folderRow) {
							key := "folder:" + row.path
							b := a.navButtonPill(filepath.Base(row.path), icons.folder, func() int {
								for _, cur := range foldersMemo.Get() {
									if cur.path == row.path {
										return cur.count
									}
								}
								return row.count
							}, func() bool { return a.nav.Get() == key }, pillDrawn)
							a.sidebarPill.register(key, b)
							b.OnClick(func() {
								a.navigate(key)
							})
							b.ContextMenu(func(m *ui.Menu) {
								m.Item("移除文件夹「" + filepath.Base(row.path) + "」…").OnClick(func() {
									a.confirmRemoveFolder(row.path)
								})
							})
						})
					})
				})

				// Years.
				yearsMemo := ui.NewMemoFunc(func() []yearRow {
					return libMemo.Get().years
				}, nil)
				ui.Show(func() bool { return len(yearsMemo.Get()) > 0 }, func() {
					a.sectionLabel("年份")
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.For(yearsMemo, func(row yearRow) string { return row.year }, func(row yearRow) {
							key := "year:" + row.year
							b := a.navButtonPill(row.year+" 年", icons.camera, func() int {
								for _, cur := range yearsMemo.Get() {
									if cur.year == row.year {
										return cur.count
									}
								}
								return row.count
							}, func() bool { return a.nav.Get() == key }, pillDrawn)
							a.sidebarPill.register(key, b)
							b.OnClick(func() {
								a.navigate(key)
							})
						})
					})
				})

				a.sidebarPill.view(a.animTick, tok.selected, s.Transparent, 0, 6)
			})
		})

		a.hairline(false)
		ui.Column().Style(s.Padding(12, 16), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text("本地资料库").Style(s.FontSize(12), s.TextColor(tok.textSecondary), s.Grow(1))
				ui.Text(func() string { return humanSize(libMemo.Get().counts.bytes) }).Style(s.FontSize(12), s.TextColor(tok.textPrimary))
			})
			ui.Text(func() string {
				return fmt.Sprintf("%d 张照片 · 不会自动上传", libMemo.Get().counts.all)
			}).Style(s.FontSize(11), s.TextColor(tok.textDisabled))
		})
	})
}

// libraryCounts are the numbers the sidebar shows.
type libCounts struct {
	all, recent, favorites, stars, edited int
	bytes                                 int64
}

// navigate shows one place of the library, from the top.
func (a *app) navigate(nav string) {
	needFilter := a.filter.Peek() != "all"
	needNav := a.nav.Peek() != nav
	a.switching = true
	a.libScroll.ScrollTo(0, 0)
	a.mode.Set(0)
	a.railDrag.Set(false)
	a.viewKey = ""
	if needFilter && needNav {
		a.filter.Set("all")
		a.switching = false
		a.nav.Set(nav)
		return
	}
	a.switching = false
	if needFilter {
		a.filter.Set("all")
	} else if needNav {
		a.nav.Set(nav)
	} else {
		a.rebuild()
	}
}

// statusbar is the line under the photos: how many, what is chosen and what
// the batch actions are.
func (a *app) statusbar() {
	ui.Row().Style(s.Height(statusbarHeight), s.Padding(0, 16), s.Gap(10), s.Align(s.Center), s.Background(tok.chrome)).Children(func() {
		ui.Text(func() string {
			_ = a.photosRev.Get()
			n := len(a.photos)
			chosen := len(a.selectedReactive())
			if chosen > 0 {
				return fmt.Sprintf("%d 张照片 · 已选 %d 张", n, chosen)
			}
			return fmt.Sprintf("%d 张照片", n)
		}).Style(s.FontSize(12), s.TextColor(tok.textSecondary)).
			ContentTransition(ui.ContentTransition{Numeric: true})

		ui.Show(a.scanning, func() {
			ui.Textf("正在扫描… %s", a.scanMsg).Style(s.FontSize(12), s.TextColor(tok.accent))
		})
		ui.Show(a.preparing, func() {
			ui.Text(func() string {
				total := a.prepareTotal.Get()
				if total > 0 {
					return fmt.Sprintf("正在后台准备缩略图… %d/%d", a.prepareDone.Get(), total)
				}
				return "正在后台准备缩略图…"
			}).Style(s.FontSize(12), s.TextColor(tok.accent))
		})
		ui.Show(func() bool { return a.status.Get() != "" }, func() {
			ui.Text(a.status).Style(s.FontSize(12), s.TextColor(tok.textDisabled), s.SingleLine(true))
		})
		ui.Spacer().Style(s.Grow(1))

		ui.Show(func() bool { return len(a.selectedReactive()) > 0 }, func() {
			batchAnim := func(i int) s.Attr {
				return s.Of(
					s.Enter(s.X(12), s.Opacity(0)),
					s.Exit(s.Opacity(0)),
					ui.Animate(&ui.Transition{
						Animation: ui.Animation{
							Duration: 220 * time.Millisecond,
							Ease:     motionEase,
							Delay:    time.Duration(i) * staggerStep,
						},
						Pose:         true,
						Opacity:      true,
						ExitDuration: 120 * time.Millisecond,
						ExitDelay:    -1,
					}),
				)
			}
			starBtn := a.quietButton("打星", icons.star).Key("batch-star").Style(batchAnim(0))
			starBtn.OnClick(func() {
				a.starSelection(1)
			})
			tagBtn := a.quietButton("标签", icons.tag).Key("batch-tag").Style(batchAnim(1))
			tagBtn.OnClick(func() {
				a.setModalOrigin(tagBtn, false)
				a.tagOpen.Set(true)
			})
			albumBtn := a.quietButton("加入相册", icons.albums).Key("batch-album").Style(batchAnim(2))
			albumBtn.OnClick(func() {
				a.setModalOrigin(albumBtn, false)
				a.albumOpen.Set(true)
			})
			exportBtn := a.quietButton("导出", icons.download).Key("batch-export").Style(batchAnim(3))
			exportBtn.OnClick(func() {
				a.setModalOrigin(exportBtn, false)
				a.openExport()
			})
			forgetBtn := a.quietButton("移出库", icons.trash).Key("batch-forget").Style(batchAnim(4))
			forgetBtn.OnClick(func() {
				a.forgetSelected()
			})
		})
	})
}

// toggleFavoriteCurrent flips the heart of the photo shown, or of the chosen photos.
func (a *app) toggleFavoriteCurrent() {
	target := a.target()
	if len(target) == 0 {
		return
	}
	on := !target[0].Favorite
	for _, p := range target {
		a.setFavorite(p, on)
	}
	a.viewKey = ""
	a.save()
	if on {
		a.celebrateHere(ui.Element{})
		a.status.Set(fmt.Sprintf("已收藏 %d 张", len(target)))
	}
}

// removeFromAlbum takes the chosen photos out of an album.
func (a *app) removeFromAlbum(id string) {
	for _, p := range a.selected() {
		p.Albums = without(p.Albums, id)
	}
	a.viewKey = ""
	a.save()
}

// deleteAlbum removes an album and takes it off its photos.
func (a *app) deleteAlbum(id string) {
	a.lib.DeleteAlbum(id)
	if a.nav.Peek() == "album:"+id {
		a.navigate("all")
	}
	a.viewKey = ""
	a.save()
	a.status.Set("相册已删除")
}

// openCommandFrom opens the command palette with an empty query.
func (a *app) openCommandFrom(keyboard bool) {
	a.commandQuery.Set("")
	a.commandSel.Set(0)
	a.commandPill = pillTrack{}
	a.modalKeyboard = keyboard
	a.commandOpen.Set(true)
}

// commandPalette is the search over photos, albums, tags and folders, over a
// dimmed window.
func (a *app) commandPalette() {
	ui.Dialog(a.commandOpen, func(panel ui.Element) {
		resultsMemo := ui.NewMemoFunc(func() []commandResult {
			_ = a.libRev.Get()
			return a.commandResults(a.commandQuery.Get())
		}, nil)

		// Clamp selection when query changes results count.
		ui.Watch(func() int { return len(resultsMemo.Get()) }, func(n, _ int) {
			if sel := a.commandSel.Peek(); sel >= n {
				a.commandSel.Set(max(0, n-1))
			}
		})

		ui.Shortcut(0, ui.KeyDown, func() {
			n := len(resultsMemo.Peek())
			if cur := a.commandSel.Peek(); cur+1 < n {
				a.commandPill.markKeyboard()
				a.commandSel.Set(cur + 1)
			}
		})
		ui.Shortcut(0, ui.KeyUp, func() {
			if cur := a.commandSel.Peek(); cur > 0 {
				a.commandPill.markKeyboard()
				a.commandSel.Set(cur - 1)
			}
		})
		runSelected := func() {
			res := resultsMemo.Peek()
			sel := a.commandSel.Peek()
			if sel >= 0 && sel < len(res) {
				a.runCommand(res[sel])
			}
		}
		ui.Shortcut(0, ui.KeyEnter, runSelected)

		panelAttrs := []s.Attr{
			s.Width(560), s.Padding(0), s.Gap(0), s.Radius(10),
			s.BorderWidth(1), s.BorderColor(tok.borderStrong),
			s.Background(tok.elevated), s.Overflow(s.Clip),
		}
		if a.hasRendered {
			panelAttrs = append(panelAttrs,
				s.Enter(s.Y(-10), s.Scale(0.97), s.Opacity(0)),
				s.Exit(s.Y(-6), s.Scale(0.98), s.Opacity(0)),
				ui.Animate(&ui.Transition{
					Animation:    ui.Animation{Duration: durPanelKey, Ease: motionEase},
					Pose:         true,
					Opacity:      true,
					ExitDuration: 140 * time.Millisecond,
				}),
			)
		}
		panel.Key("command-palette").Style(panelAttrs...)

		ui.Row().Style(s.Height(48), s.Padding(0, 12), s.Gap(8), s.Align(s.Center)).Children(func() {
			glyph(icons.search, 18, tok.textSecondary)
			ui.TextInput(a.commandQuery).
				Placeholder("搜索照片、相册、标签或文件夹").
				OnChange(func() { a.commandSel.Set(0) }).
				OnSubmit(runSelected).
				Style(s.Grow(1)).AutoFocus().Label("搜索")
			ui.Text("esc").Style(s.FontSize(11), s.TextColor(tok.textDisabled))
		})
		a.hairline(false)

		listCol := ui.Column().Style(s.Gap(2), s.Padding(8))
		a.commandPill.setContainer(listCol)

		activeKey := func() string {
			res := resultsMemo.Get()
			sel := a.commandSel.Get()
			if sel >= 0 && sel < len(res) {
				return res[sel].key
			}
			return ""
		}
		ui.Watch(activeKey, func(k, _ string) {
			a.commandPill.sync(k, a.kickAnim)
		})
		pillDrawn := func() bool {
			_ = a.animTick.Get()
			return a.commandPill.willDraw()
		}

		listCol.Children(func() {
			ui.Show(func() bool { return len(resultsMemo.Get()) == 0 }, func() {
				ui.Column().Style(s.Padding(16), s.Gap(4)).Children(func() {
					ui.Text("没有找到匹配的内容").Style(s.FontSize(13))
					ui.Text("试试更短的关键词，或搜一个标签名").Style(s.FontSize(11), s.TextColor(tok.textDisabled))
				})
			}, func() {
				ui.For(resultsMemo, func(r commandResult) string { return r.key }, func(r commandResult) {
					isSelected := func() bool {
						res := resultsMemo.Get()
						sel := a.commandSel.Get()
						return sel >= 0 && sel < len(res) && res[sel].key == r.key
					}
					row := ui.ButtonBase().Style(
						s.Height(44), s.Padding(0, 8), s.Gap(10), s.Radius(6),
						s.Background(func() s.Color {
							if isSelected() && !pillDrawn() {
								return tok.selected
							}
							return s.Transparent
						}),
						s.Enter(s.Y(6), s.Opacity(0)),
						s.Exit(s.Opacity(0)),
						ui.Animate(&ui.Transition{
							Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseInOut},
							Position:     true,
							Pose:         true,
							Opacity:      true,
							ExitDuration: 90 * time.Millisecond,
						}),
					).Label(r.title)
					row.OnHover(func(in bool) {
						if !in {
							return
						}
						for i, cur := range resultsMemo.Peek() {
							if cur.key == r.key {
								a.commandSel.Set(i)
								break
							}
						}
					})
					row.Children(func() {
						ui.Box().Style(s.Width(28), s.Height(28), s.Radius(4), s.Background(tok.chrome), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							glyph(r.icon, 15, tok.textSecondary)
						})
						ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
							ui.Text(r.title).Style(s.FontSize(13), s.TextColor(tok.textPrimary), s.SingleLine(true))
							ui.Text(r.sub).Style(s.FontSize(11), s.TextColor(tok.textSecondary), s.SingleLine(true))
						})
					})
					a.commandPill.register(r.key, row)
					row.OnClick(func() {
						a.runCommand(r)
					})
				})
				a.commandPill.view(a.animTick, tok.selected, s.Transparent, 0, 6)
			})
		})
		a.hairline(false)
		ui.Row().Style(s.Height(32), s.Padding(0, 12), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Text("↵ 打开").Style(s.FontSize(11), s.TextColor(tok.textDisabled))
			ui.Text("⌘K 搜索").Style(s.FontSize(11), s.TextColor(tok.textDisabled))
		})
	})
}

// commandResult is one row of the palette.
type commandResult struct {
	key        string
	title, sub string
	icon       *ui.SVG
	run        func()
}

// commandResults matches the query against the photos, the albums, the tags
// and the folders.
func (a *app) commandResults(rawQuery string) []commandResult {
	q := strings.ToLower(strings.TrimSpace(rawQuery))
	var out []commandResult
	add := func(r commandResult) {
		if len(out) < 9 {
			out = append(out, r)
		}
	}
	match := func(str string) bool {
		return q == "" || strings.Contains(strings.ToLower(str), q)
	}
	d := a.library()
	for _, p := range d.all {
		if len(out) >= 6 {
			break
		}
		if !match(p.Name) && !match(p.Caption) && !containsTag(p.Tags, q) {
			continue
		}
		p := p
		add(commandResult{
			key:   "photo:" + p.Path,
			title: p.Name,
			sub:   p.Taken().Format("2006-01-02 15:04") + " · " + filepath.Base(filepath.Dir(p.Path)),
			icon:  icons.image,
			run: func() {
				a.commandOpen.Set(false)
				a.sel.Replace(p.Path)
				a.current.Set(p.Path)
				a.openViewer(p.Path)
			},
		})
	}
	for _, al := range d.albums {
		if !match(al.name) {
			continue
		}
		al := al
		add(commandResult{
			key:   "album:" + al.id,
			title: al.name,
			sub:   "相册",
			icon:  icons.albums,
			run: func() {
				a.commandOpen.Set(false)
				a.navigate("album:" + al.id)
			},
		})
	}
	for _, row := range d.tags {
		if !match(row.name) {
			continue
		}
		tag := row.name
		add(commandResult{
			key:   "tag:" + tag,
			title: tag,
			sub:   "标签",
			icon:  icons.tag,
			run: func() {
				a.commandOpen.Set(false)
				a.navigate("tag:" + tag)
			},
		})
	}
	for _, row := range d.folders {
		if !match(filepath.Base(row.path)) {
			continue
		}
		dir := row.path
		add(commandResult{
			key:   "folder:" + dir,
			title: filepath.Base(dir),
			sub:   dir,
			icon:  icons.folder,
			run: func() {
				a.commandOpen.Set(false)
				a.navigate("folder:" + dir)
			},
		})
	}
	return out
}

// runCommand carries out the row of the palette that was chosen.
func (a *app) runCommand(r commandResult) {
	if r.run != nil {
		r.run()
	}
}

// containsTag reports whether tags holds a tag matching the query.
func containsTag(tags []string, q string) bool {
	if q == "" {
		return len(tags) > 0
	}
	for _, t := range tags {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return false
}
