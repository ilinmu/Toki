package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The viewer keeps its neutral dark stage in both appearances, so a photo is
// seen against the same black and its chrome stays out of the way.
var (
	viewerText     = s.RGBA(238, 241, 246, 0.95)
	viewerMuted    = s.RGBA(238, 241, 246, 0.62)
	viewerDisabled = s.RGBA(238, 241, 246, 0.32)
	viewerBgColor  = s.RGB(12, 12, 12)
	viewerChromeC  = s.RGB(23, 23, 23)
	viewerLineC    = s.RGB(42, 42, 42)
	viewerRatingC  = s.RGB(241, 178, 74)
	viewerLoveC    = s.RGB(242, 122, 155)
)

// openViewer shows a photo over the window's stage, full screen.
func (a *app) openViewer(path string) {
	a.openViewerFrom(path, false)
}

func (a *app) openViewerFrom(path string, keyboard bool) {
	if p := a.lib.Get(path); p != nil {
		a.leaveOneOff()
		a.showInViewer(p)
	} else if p := a.oneOffPhoto(path); p != nil {
		a.showInViewer(p)
	} else {
		return
	}
	var src ui.Rect
	if a.lightHero.active && a.lightHero.closing && a.lightHero.curRect.W > 0 {
		src = a.lightHero.curRect
	} else if r, ok := a.photoRect(path); ok {
		src = r
	}
	a.lightbox.Set(true)
	a.slideshow.Set(false)
	a.lightDragging = false
	a.lightMoved = false
	a.viewerStep = viewerStepAnim{}
	if a.hasRendered && src.W > 0 && src.H > 0 {
		a.lightHero.startOpen(path, src, 4, 0, keyboard, a.now())
		a.kickAnim()
	} else {
		a.lightHero.active = false
	}
}

// showInViewer shows one photo of the ones being browsed, fitted and unzoomed.
func (a *app) showInViewer(p *Photo) {
	a.current.Set(p.Path)
	if a.externalFor != "" {
		if a.lib.Get(p.Path) != nil {
			a.external = nil
		} else {
			a.enrichOneOff(p)
			a.external = p
		}
	}
	a.lightZoom = 1
	a.lightZoomShown = 1
	a.lightX, a.lightY = 0, 0
	a.lightXShown, a.lightYShown = 0, 0
	a.lightAnimating = false
	a.wheelDelta = 0
	a.draftFor = ""
	a.filmReveal = true
	a.bumpLight()
}

func (a *app) openLightbox(path string) { a.openViewer(path) }

func (a *app) closeLightbox() {
	a.closeLightboxInput(false)
}

func (a *app) closeLightboxInput(keyboard bool) {
	closingPath := a.current.Peek()
	startRect := a.lightDispRect
	if a.lightHero.active && !a.lightHero.closing && a.lightHero.curRect.W > 0 {
		startRect = a.lightHero.curRect
	}

	a.lightbox.Set(false)
	a.lightZoom = 1
	a.lightZoomShown = 1
	a.lightX, a.lightY = 0, 0
	a.lightXShown, a.lightYShown = 0, 0
	a.lightAnimating = false
	a.slideshow.Set(false)
	a.wheelDelta = 0
	a.filmReveal = false
	a.viewerStep = viewerStepAnim{}
	if a.externalFor != "" {
		if a.lib.Get(a.current.Peek()) == nil {
			a.current.Set("")
		}
		a.leaveOneOff()
	}
	if a.hasRendered && startRect.W > 0 && startRect.H > 0 && closingPath != "" {
		a.lightHero.startClose(closingPath, startRect, 0, 4, keyboard, a.now())
		a.kickAnim()
	} else {
		a.lightHero.active = false
	}
	a.bumpLight()
}

// viewerShortcuts handles the keys that work while a photo shows over the stage.
func (a *app) viewerShortcuts() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		a.closeLightboxInput(true)
	})
	ui.Shortcut(0, ui.KeyLeft, func() {
		a.stepInput(-1, true)
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		a.stepInput(1, true)
	})
	ui.Shortcut(0, ui.KeySpace, func() {
		if a.slideshow.Peek() {
			a.slideshowPaused.Set(!a.slideshowPaused.Peek())
		} else {
			a.stepInput(1, true)
		}
	})
	ui.Shortcut(0, ui.Key0, func() {
		a.resetZoom()
	})
	ui.Shortcut(ui.Shift, ui.Key1, func() {
		a.resetZoom()
	})
	ui.Shortcut(0, ui.KeyF, func() {
		if p := a.shownPhoto(); p != nil {
			a.setFavorite(p, !p.Favorite)
			a.viewKey = ""
			a.save()
			if p.Favorite {
				a.celebrateHere(ui.Element{})
			}
		}
	})
	ui.Shortcut(0, ui.KeyP, func() {
		a.slideshow.Set(!a.slideshow.Peek())
		a.slideshowPaused.Set(false)
	})
	for n := 1; n <= 5; n++ {
		n := n
		key := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5}[n-1]
		ui.Shortcut(0, key, func() {
			if p := a.shownPhoto(); p != nil {
				if p.Stars == n {
					a.setStars(p, 0)
				} else {
					a.setStars(p, n)
				}
			}
		})
	}
}

type slideshowState struct {
	lightbox bool
	running  bool
	paused   bool
}

// setupSlideshow manages the 3-second slideshow timer reactively.
func (a *app) setupSlideshow() {
	c := ui.Current()
	var schedule func()
	schedule = func() {
		if a.slideCancel != nil {
			a.slideCancel()
			a.slideCancel = nil
		}
		if !a.lightbox.Peek() || !a.slideshow.Peek() || a.slideshowPaused.Peek() {
			return
		}
		a.slideCancel = c.After(3*time.Second, func() {
			a.slideCancel = nil
			if a.lightbox.Peek() && a.slideshow.Peek() && !a.slideshowPaused.Peek() {
				a.step(1)
				schedule()
			}
		})
	}
	ui.Watch(func() slideshowState {
		return slideshowState{
			lightbox: a.lightbox.Get(),
			running:  a.slideshow.Get(),
			paused:   a.slideshowPaused.Get(),
		}
	}, func(st, _ slideshowState) {
		if st.lightbox && st.running && !st.paused {
			schedule()
		} else if a.slideCancel != nil {
			a.slideCancel()
			a.slideCancel = nil
		}
	})
	ui.OnCleanup(func() {
		if a.slideCancel != nil {
			a.slideCancel()
			a.slideCancel = nil
		}
	})
}

func (a *app) shownPhotoReactive() *Photo {
	_ = a.current.Get()
	_ = a.libRev.Get()
	return a.shownPhoto()
}

// viewViewer builds the stage, the chrome above and below it and the filmstrip.
func (a *app) viewViewer() {
	c := ui.Current()
	size := c.Size()
	const barTop, barBottom float32 = 48, 112

	areaDims := func() (float32, float32) {
		sz := size.Get()
		return sz.Width - 2*48 - 32, sz.Height - barTop - barBottom - 32
	}
	areaDimsPeek := func() (float32, float32) {
		sz := size.Peek()
		return sz.Width - 2*48 - 32, sz.Height - barTop - barBottom - 32
	}

	chromeOpacity := func() float32 {
		_ = a.animTick.Get()
		if !a.lightHero.active || a.lightHero.closing {
			return 1
		}
		if reducedMotion() {
			return a.lightHero.raw
		}
		return fadeInLate(a.lightHero.raw)
	}

	bgColorFn := func() s.Color {
		_ = a.animTick.Get()
		if !a.lightHero.active || a.lightHero.closing {
			return viewerBgColor
		}
		if reducedMotion() {
			return viewerBgColor.Alpha(a.lightHero.raw)
		}
		return viewerBgColor.Alpha(clamp01f(a.lightHero.raw / 0.45))
	}

	// Reactive bitmap of the currently shown photo.
	bmpMemo := ui.NewMemoFunc(func() *ui.Bitmap {
		_ = a.thumbRev.Get()
		_ = a.lightTick.Get()
		_ = a.draftRev.Get()
		_ = a.libRev.Get()
		p := a.shownPhotoReactive()
		if p == nil {
			return nil
		}
		areaW, areaH := areaDims()
		if a.lightHero.active && !a.lightHero.closing {
			b, _ := a.heroBitmap(p, previewFor(areaW, areaH, 1))
			return b
		}
		b, _ := a.lightboxBitmap(p, areaW, areaH)
		return b
	}, func(x, y *ui.Bitmap) bool { return x == y })

	// Compute displayed rectangle and clamped pan on any zoom/pan/size/bitmap change.
	type stageGeom struct {
		dispW, dispH float32
		px, py       float64
		areaBoxH     float32
	}
	geomMemo := ui.NewMemo(func() stageGeom {
		_ = a.animTick.Get()
		_ = a.lightTick.Get()
		_ = a.draftRev.Get()
		bmp := bmpMemo.Get()
		p := a.shownPhotoReactive()
		sz := size.Get()
		areaW := sz.Width - 2*48 - 32
		areaH := sz.Height - barTop - barBottom - 32
		areaBoxH := sz.Height - barTop - 1 - barBottom - 1
		if bmp == nil {
			return stageGeom{areaBoxH: areaBoxH}
		}
		bw, bh := a.effectivePhotoSize(p, bmp)
		zoom := a.lightZoomShown
		if zoom <= 0 {
			zoom = a.lightZoom
		}
		dispW, dispH := lightboxFit(bw, bh, areaW, areaH, zoom)
		a.lightDispW, a.lightDispH = dispW, dispH
		tw, th := lightboxFit(bw, bh, areaW, areaH, a.lightZoom)
		a.clampPan(tw, th, areaW, areaH)
		px, py := clampPanXY(a.lightXShown, a.lightYShown, dispW, dispH, areaW, areaH)
		cx := sz.Width/2 + float32(px)
		cy := barTop + 1 + areaBoxH/2 + float32(py)
		a.lightDispRect = ui.Rect{X: cx - dispW/2, Y: cy - dispH/2, W: dispW, H: dispH}
		return stageGeom{dispW: dispW, dispH: dispH, px: px, py: py, areaBoxH: areaBoxH}
	})

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bgColorFn)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), ui.LiveOpacity(chromeOpacity)).Children(func() {
			a.viewerTop()
			ui.Box().Style(s.Height(1), s.Background(viewerLineC))
		})

		// Stage: arrows on left and right, picture in middle.
		ui.Row().Style(s.Grow(1), s.Align(s.Stretch)).Children(func() {
			ui.Box().Style(ui.LiveOpacity(chromeOpacity)).Children(func() {
				a.viewerArrow(icons.chevronLeft, "‹ 上一张", "上一张 (←)", -1)
			})

			area := ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip))
			area.OnPinch(func(ev ui.Pinch) {
				areaW, areaH := areaDimsPeek()
				a.zoomAround(float64(ev.Scale), ev.X, ev.Y, areaW, areaH)
			})
			area.OnScroll(func(ev ui.ScrollEvent) bool {
				areaW, areaH := areaDimsPeek()
				return a.lightboxScroll(ev, areaW, areaH)
			})
			area.OnPointer(func(ev ui.PointerEvent) {
				areaW, areaH := areaDimsPeek()
				a.lightboxPointer(ev, areaW, areaH)
			})

			area.Children(func() {
				ui.Show(func() bool { return bmpMemo.Get() == nil }, func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text("载入中…").Style(s.FontSize(12), s.TextColor(viewerMuted))
					})
				}, func() {
					ui.Show(func() bool {
						_ = a.animTick.Get()
						return !(a.lightHero.active && !a.lightHero.closing && !reducedMotion())
					}, func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							// Outgoing step ghost.
							ui.Show(func() bool {
								_ = a.animTick.Get()
								cur := a.current.Get()
								return a.viewerStep.active && a.viewerStep.prevPath != "" && a.viewerStep.prevPath != cur
							}, func() {
								prev := a.photoByPath(a.viewerStep.prevPath)
								if prev == nil {
									return
								}
								areaW, areaH := areaDimsPeek()
								prevBmp, ok := a.photoBitmap(prev, previewFor(areaW, areaH, 1))
								if !ok || prevBmp == nil {
									return
								}
								pw, ph := a.effectivePhotoSize(prev, prevBmp)
								pdw, pdh := lightboxFit(pw, ph, areaW, areaH, 1)
								sz := size.Peek()
								areaBoxH := sz.Height - barTop - 1 - barBottom - 1
								ui.Image(prevBmp).Style(
									s.Position(s.Absolute),
									s.Left((sz.Width-96-pdw)/2), s.Top((areaBoxH-pdh)/2),
									s.Width(pdw), s.Height(pdh),
									ui.LiveOpacity(func() float32 {
										_ = a.animTick.Get()
										if reducedMotion() {
											return 1 - a.viewerStep.raw
										}
										return fadeOutEarly(a.viewerStep.raw)
									}),
									ui.LivePose(func() s.Transform {
										_ = a.animTick.Get()
										if reducedMotion() {
											return s.Transform{}
										}
										return s.Transform{X: float32(-a.viewerStep.dir) * 32 * a.viewerStep.eased}
									}),
								).IgnoreInput(true).AccessHidden(true)
							})

							// Active stage image.
							ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Style(
								s.Width(func() s.Length { return s.Px(geomMemo.Get().dispW) }),
								s.Height(func() s.Length { return s.Px(geomMemo.Get().dispH) }),
								ui.LivePose(func() s.Transform {
									_ = a.animTick.Get()
									g := geomMemo.Get()
									dx := float32(g.px)
									if a.viewerStep.active && !reducedMotion() {
										dx += float32(a.viewerStep.dir) * 32 * (1 - a.viewerStep.eased)
									}
									return s.Transform{X: dx, Y: float32(g.py)}
								}),
								ui.LiveOpacity(func() float32 {
									_ = a.animTick.Get()
									if a.lightHero.active && !a.lightHero.closing {
										return a.lightHero.raw
									}
									if a.viewerStep.active {
										if reducedMotion() {
											return a.viewerStep.raw
										}
										return clamp01f(a.viewerStep.raw / 0.65)
									}
									return 1
								}),
							)
						})
					})
				})
			})

			ui.Box().Style(ui.LiveOpacity(chromeOpacity)).Children(func() {
				a.viewerArrow(icons.chevronRight, "下一张 ›", "下一张 (→)", 1)
			})
		})

		ui.Box().Style(s.Width(s.Fill), ui.LiveOpacity(chromeOpacity)).Children(func() {
			ui.Box().Style(s.Height(1), s.Background(viewerLineC))
			a.viewerFooter(areaDimsPeek)
		})
	})

	// Opening hero flying overlay.
	ui.Show(func() bool {
		_ = a.animTick.Get()
		_ = geomMemo.Get()
		return a.lightHero.active && !a.lightHero.closing && !reducedMotion() && bmpMemo.Get() != nil && a.lightDispRect.W > 0
	}, func() {
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Left(func() s.Length {
				_ = a.animTick.Get()
				cur := rectLerp(a.lightHero.fromRect, a.lightDispRect, a.lightHero.eased)
				a.lightHero.curRect = cur
				return s.Offset(cur.X)
			}),
			s.Top(func() s.Length {
				_ = a.animTick.Get()
				cur := rectLerp(a.lightHero.fromRect, a.lightDispRect, a.lightHero.eased)
				return s.Offset(cur.Y)
			}),
			s.Width(func() s.Length {
				_ = a.animTick.Get()
				cur := rectLerp(a.lightHero.fromRect, a.lightDispRect, a.lightHero.eased)
				return s.Px(cur.W)
			}),
			s.Height(func() s.Length {
				_ = a.animTick.Get()
				cur := rectLerp(a.lightHero.fromRect, a.lightDispRect, a.lightHero.eased)
				return s.Px(cur.H)
			}),
			s.Radius(func() float32 {
				_ = a.animTick.Get()
				return lerp32(a.lightHero.fromRadius, a.lightHero.toRadius, a.lightHero.eased)
			}),
			s.Overflow(s.Clip),
		).IgnoreInput(true).AccessHidden(true).Children(func() {
			ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	})
}

// viewerTop is the bar over the stage: the way out, what is shown, and what
// can be done with it without leaving.
func (a *app) viewerTop() {
	// The window keeps its traffic lights over the viewer's top bar, so
	// leave the room they take before the close button and the file info.
	c := ui.Current()
	bar := c.TitleBar()
	ui.Row().Style(
		s.Height(titlebarHeight),
		s.PaddingStart(func() float32 { return max(bar.Get().Left+12, float32(16)) }),
		s.PaddingEnd(16), s.Gap(12), s.Align(s.Center),
		s.Background(viewerChromeC),
	).Children(func() {
		a.viewerIconButton(icons.x, "关闭 (esc)", nil).OnClick(func() {
			a.closeLightbox()
		})
		ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
			ui.Text(func() string {
				if p := a.shownPhotoReactive(); p != nil {
					return p.Name
				}
				return ""
			}).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(viewerText), s.SingleLine(true))
			ui.Text(func() string {
				if p := a.shownPhotoReactive(); p != nil {
					return fmt.Sprintf("%s · %d × %d", p.Taken().Format("2006-01-02 15:04"), p.Width, p.Height)
				}
				return ""
			}).Style(s.FontSize(11), s.TextColor(viewerMuted), s.SingleLine(true))
		})
		ui.Show(a.slideshow, func() {
			ui.Text(func() string {
				if a.slideshowPaused.Get() {
					return "已暂停"
				}
				return "自动放映"
			}).Style(s.FontSize(11), s.TextColor(viewerMuted))
		})
		ui.Text(func() string {
			_ = a.current.Get()
			_ = a.photosRev.Get()
			return a.lightboxCounter()
		}).Style(s.FontSize(11), s.TextColor(viewerMuted)).
			ContentTransition(ui.ContentTransition{Numeric: true})

		// Rating stars.
		ui.Row().Style(s.Gap(0), s.Align(s.Center)).Children(func() {
			for n := 1; n <= 5; n++ {
				n := n
				isOn := func() bool {
					p := a.shownPhotoReactive()
					return p != nil && p.Stars >= n
				}
				b := ui.ButtonBase().Group().Style(
					s.Width(controlCompact), s.Height(controlCompact), s.Padding(0), s.Radius(4),
					s.Background(s.Transparent),
					s.Hover(s.Background(s.RGBA(255, 255, 255, 0.08))),
				).Label(itoa(n) + " 星").Tooltip(itoa(n) + " 星")
				b.Children(func() {
					ui.Icon(func() *ui.SVG {
						if isOn() {
							return icons.starFilled
						}
						return icons.star
					}).Style(
						s.FontSize(16),
						s.TextColor(func() s.Color {
							if isOn() {
								return viewerRatingC
							}
							return viewerDisabled
						}),
						s.When(func() bool { return !isOn() }, s.GroupHover(s.TextColor(viewerMuted))),
					)
				})
				b.OnClick(func() {
					if p := a.shownPhoto(); p != nil {
						if p.Stars == n {
							a.setStars(p, 0)
						} else {
							a.setStars(p, n)
						}
					}
				})
			}
		})
		ui.Box().Style(s.Width(1), s.Height(20), s.Background(viewerLineC), s.Margin(0, 4, 0, 4))

		// Favorite heart.
		heart := a.viewerIconButtonTint(
			func() *ui.SVG {
				if p := a.shownPhotoReactive(); p != nil && p.Favorite {
					return icons.heartFilled
				}
				return icons.heart
			},
			func() string {
				fav := false
				if p := a.shownPhotoReactive(); p != nil {
					fav = p.Favorite
				}
				return favoriteLabel(fav) + " (F)"
			},
			func() s.Color {
				if p := a.shownPhotoReactive(); p != nil && p.Favorite {
					return viewerLoveC
				}
				return viewerMuted
			},
		)
		heart.OnClick(func() {
			if p := a.shownPhoto(); p != nil {
				a.setFavorite(p, !p.Favorite)
				a.viewKey = ""
				a.save()
				if p.Favorite {
					a.celebrateHere(heart)
				}
			}
		})

		a.viewerIconButton(icons.download, "导出", nil).OnClick(func() {
			if p := a.shownPhoto(); p != nil {
				if q := a.keepInLibrary(p); q != nil {
					a.sel.Replace(q.Path)
					a.openExport()
				}
			}
		})
		a.viewerIconButton(icons.sliders, "编辑", nil).OnClick(func() {
			if p := a.shownPhoto(); p != nil {
				if q := a.keepInLibrary(p); q != nil {
					a.closeLightbox()
					a.openPhoto(q.Path)
					a.openEditPanel(q)
				}
			}
		})
		ui.Box().Style(s.Width(1), s.Height(20), s.Background(viewerLineC), s.Margin(0, 4, 0, 4))

		playTip := func() string {
			if a.slideshow.Get() {
				return "暂停放映 (P)"
			}
			return "幻灯片放映 (P)"
		}
		ui.ButtonBase().Group().Style(
			s.Width(controlCompact), s.Height(controlCompact), s.Radius(6), s.Padding(0),
			s.Background(func() s.Color {
				if a.slideshow.Get() {
					return s.RGBA(255, 255, 255, 0.12)
				}
				return s.Transparent
			}),
			s.Hover(s.Background(s.RGBA(255, 255, 255, 0.08))),
		).Label(playTip).Tooltip(playTip).OnClick(func() {
			if !a.slideshow.Peek() {
				a.slideshow.Set(true)
				a.slideshowPaused.Set(false)
			} else {
				a.slideshowPaused.Set(!a.slideshowPaused.Peek())
			}
		}).Children(func() {
			ui.Icon(func() *ui.SVG {
				if a.slideshow.Get() {
					return icons.pause
				}
				return icons.play
			}).Style(
				s.FontSize(16),
				s.TextColor(func() s.Color {
					if a.slideshow.Get() {
						return viewerText
					}
					return viewerMuted
				}),
				s.GroupHover(s.TextColor(viewerText)),
			)
		})
	})
}

func (a *app) viewerArrow(ic *ui.SVG, name, tip string, delta int) {
	ui.Box().Style(s.Width(48), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		b := ui.ButtonBase().Style(
			s.Width(32), s.Height(32), s.Radius(6), s.Padding(0),
			s.Background(s.Transparent),
			s.Hover(s.Background(s.RGBA(255, 255, 255, 0.08))),
		).Label(name).Tooltip(tip)
		b.Children(func() { glyph(ic, 20, viewerMuted) })
		b.OnClick(func() {
			a.step(delta)
		})
	})
}

func (a *app) viewerIconButton(ic *ui.SVG, tip string, on func() bool) ui.Element {
	isOn := func() bool { return on != nil && on() }
	b := ui.ButtonBase().Group().Style(
		s.Width(controlCompact), s.Height(controlCompact), s.Radius(6), s.Padding(0),
		s.Background(func() s.Color {
			if isOn() {
				return s.RGBA(255, 255, 255, 0.12)
			}
			return s.Transparent
		}),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.08))),
	).Label(tip).Tooltip(tip)
	return b.Children(func() {
		ui.Icon(ic).Style(
			s.FontSize(16),
			s.TextColor(func() s.Color {
				if isOn() {
					return viewerText
				}
				return viewerMuted
			}),
			s.GroupHover(s.TextColor(viewerText)),
		)
	})
}

func (a *app) viewerIconButtonTint(ic func() *ui.SVG, tip func() string, col func() s.Color) ui.Element {
	b := ui.ButtonBase().Style(
		s.Width(controlCompact), s.Height(controlCompact), s.Radius(6), s.Padding(0),
		s.Background(s.Transparent),
		s.Hover(s.Background(s.RGBA(255, 255, 255, 0.08))),
	).Label(tip).Tooltip(tip)
	return b.Children(func() {
		ui.Icon(ic).Style(s.FontSize(16), s.TextColor(col))
	})
}

type filmItem struct {
	idx  int
	path string
}

// viewerFooter is the bar under the stage: metadata, virtualized filmstrip, and zoom controls.
func (a *app) viewerFooter(areaDimsPeek func() (float32, float32)) {
	c := ui.Current()
	const filmStep float32 = 72

	photosMemo := ui.NewMemoFunc(func() []*Photo {
		_ = a.photosRev.Get()
		_ = a.current.Get()
		return a.shownPhotos()
	}, nil)

	totalWMemo := ui.NewMemo(func() float32 {
		w := float32(len(photosMemo.Get()))*filmStep - 8
		if w < 1 {
			return 64
		}
		return w
	})

	// Scroll filmstrip to keep the active photo visible whenever current changes.
	revealFilm := func(path string) {
		if path == "" {
			return
		}
		i, ok := a.shownIndex(path)
		if !ok {
			return
		}
		viewport := float32(800)
		if a.filmScrollEl.Valid() {
			if w := a.filmScrollEl.Bounds().W; w > 0 {
				viewport = w
			}
		}
		totalW := totalWMemo.Peek()
		oldX := a.filmScroll.X()
		targetX := filmStripOffset(i, viewport, totalW)
		a.filmScroll.ScrollTo(targetX, 0)
		if a.hasRendered && !reducedMotion() && !instantMotion() && oldX != targetX {
			a.filmGlideStart = clamp32(oldX-targetX, -72, 72)
			a.filmGlideX = a.filmGlideStart
			a.filmGlideAt = c.Now()
			a.kickAnim()
		}
		a.filmReveal = false
	}

	ui.Watch(a.current.Get, func(path, _ string) {
		revealFilm(path)
		a.filmPill.sync(path, a.kickAnim)
	})

	visibleFilmMemo := ui.NewMemoFunc(func() []filmItem {
		photos := photosMemo.Get()
		left := a.filmScroll.X()
		viewport := float32(800)
		if a.filmScrollEl.Valid() {
			if w := a.filmScrollEl.Bounds().W; w > 0 {
				viewport = w
			}
		}
		first := int(left/filmStep) - 1
		if first < 0 {
			first = 0
		}
		last := int((left+viewport)/filmStep) + 2
		if last > len(photos) {
			last = len(photos)
		}
		out := make([]filmItem, 0, max(last-first, 0))
		for i := first; i < last; i++ {
			out = append(out, filmItem{idx: i, path: photos[i].Path})
		}
		return out
	}, func(x, y []filmItem) bool {
		if len(x) != len(y) {
			return false
		}
		for i := range x {
			if x[i] != y[i] {
				return false
			}
		}
		return true
	})

	pillDrawn := func() bool {
		_ = a.animTick.Get()
		return a.filmPill.willDraw()
	}

	ui.Row().Style(s.Height(112), s.Padding(0, 16), s.Gap(16), s.Align(s.Center), s.Background(viewerChromeC)).Children(func() {
		ui.Column().Style(s.Gap(2), s.Width(200), s.NoShrink(true)).Children(func() {
			ui.Text(func() string {
				p := a.shownPhotoReactive()
				if p == nil {
					return ""
				}
				if title := strings.Join(p.Tags, " · "); title != "" {
					return title
				}
				return p.Name
			}).Style(s.FontSize(12), s.TextColor(viewerText), s.SingleLine(true))
			ui.Text(func() string {
				p := a.shownPhotoReactive()
				if p == nil {
					return ""
				}
				sub := p.Taken().Format("2006 年 1 月 2 日")
				if !p.Edit.IsZero() {
					sub += " · 已编辑"
				}
				if a.externalFor != "" {
					if a.lib.Get(p.Path) == nil {
						sub += " · 库外照片"
					} else {
						sub += " · 已加入资料库"
					}
				}
				return sub
			}).Style(s.FontSize(11), s.TextColor(viewerMuted), s.SingleLine(true))
		})

		ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1)).TrackScroll(a.filmScroll).Ref(&a.filmScrollEl).Children(func() {
			filmBox := ui.Box().Style(
				s.Width(func() s.Length { return s.Px(totalWMemo.Get()) }),
				s.Height(74),
			).Ref(&a.filmBoxEl)
			a.filmPill.setContainer(filmBox)

			filmBox.Children(func() {
				ui.For(visibleFilmMemo, func(it filmItem) string { return it.path }, func(it filmItem) {
					ph := a.photoByPath(it.path)
					if ph == nil {
						return
					}
					isActive := func() bool { return a.current.Get() == it.path }
					slotX := func() float32 {
						if idx, ok := a.shownIndex(it.path); ok {
							return float32(idx) * filmStep
						}
						return float32(it.idx) * filmStep
					}

					thumb := ui.ButtonBase().Style(
						s.Position(s.Absolute),
						s.Left(func() s.Length {
							if isActive() {
								return s.Offset(slotX())
							}
							return s.Offset(slotX() + 4)
						}),
						s.Top(func() s.Length {
							if isActive() {
								return s.Offset(0)
							}
							return s.Offset(4)
						}),
						s.Width(func() s.Length {
							if isActive() {
								return s.Px(64)
							}
							return s.Px(56)
						}),
						s.Height(func() s.Length {
							if isActive() {
								return s.Px(64)
							}
							return s.Px(56)
						}),
						s.Padding(func() s.Edges {
							if isActive() {
								return s.Pad(2)
							}
							return s.Pad(0)
						}),
						s.Radius(func() float32 {
							if isActive() {
								return 5
							}
							return 4
						}),
						s.Overflow(s.Clip),
						s.Background(func() s.Color {
							if isActive() {
								return viewerBgColor
							}
							return s.RGB(16, 21, 28)
						}),
						s.BorderWidth(func() float32 {
							if isActive() {
								if pillDrawn() {
									return 0
								}
								return 2
							}
							return 1
						}),
						s.BorderColor(func() s.Color {
							if isActive() {
								if pillDrawn() {
									return s.Transparent
								}
								return s.RGB(255, 255, 255)
							}
							return s.RGBA(255, 255, 255, 0.14)
						}),
						s.Opacity(func() float32 {
							if isActive() {
								return 1
							}
							return 0.45
						}),
						s.When(func() bool { return !isActive() }, s.Hover(s.Opacity(0.85), s.BorderColor(s.RGBA(255, 255, 255, 0.45)))),
					).Label(ph.Name).Tooltip(ph.Name)

					thumb.Children(func() {
						bmpMemo := ui.NewMemoFunc(func() *ui.Bitmap {
							_ = a.thumbRev.Get()
							_ = a.libRev.Get()
							b, _ := a.thumbs.Bitmap(ph.Path, ph.ModUnix, 360, ph.Edit)
							return b
						}, func(x, y *ui.Bitmap) bool { return x == y })
						ui.Show(func() bool { return bmpMemo.Get() != nil }, func() {
							ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Fit(ui.Cover).Style(
								s.Width(s.Fill), s.Height(s.Fill), s.Radius(3),
								ui.LivePose(func() s.Transform {
									_ = a.animTick.Get()
									if a.filmGlideX == 0 {
										return s.Transform{}
									}
									return s.Transform{X: a.filmGlideX}
								}),
							)
						})
					})

					a.filmPill.register(it.path, thumb)
					thumb.OnClick(func() {
						prevPath := a.current.Peek()
						dir := 1
						if oldIdx, ok1 := a.shownIndex(prevPath); ok1 {
							if newIdx, ok2 := a.shownIndex(it.path); ok2 && newIdx < oldIdx {
								dir = -1
							}
						}
						a.showInViewer(ph)
						if a.hasRendered && prevPath != ph.Path {
							a.viewerStep.start(prevPath, dir, false, a.now())
							a.kickAnim()
						}
					})
				})

				// Active photo indicator bar under the active thumbnail.
				ui.Show(func() bool {
					_, ok := a.shownIndex(a.current.Get())
					return ok
				}, func() {
					ui.Box().Key("film-active-dot").Style(
						s.Position(s.Absolute),
						s.Left(func() s.Length {
							idx, _ := a.shownIndex(a.current.Get())
							return s.Offset(float32(idx)*filmStep + 18)
						}),
						s.Top(68), s.Width(28), s.Height(3), s.Radius(2),
						s.Background(tok.accent),
					).IgnoreInput(true).AccessHidden(true)
				})

				a.filmPill.view(a.animTick, s.Transparent, s.RGB(255, 255, 255), 2, 5)
			})
		})

		ui.Row().Style(s.Gap(4), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			a.viewerIconButton(icons.minus, "缩小", nil).OnClick(func() {
				areaW, areaH := areaDimsPeek()
				a.zoomAround(1/1.15, areaW/2, areaH/2, areaW, areaH)
			})
			ui.Text(func() string {
				_ = a.lightTick.Get()
				return fmt.Sprintf("%.0f%%", a.lightZoom*100)
			}).Style(s.FontSize(11), s.TextColor(viewerMuted), s.Width(44), s.TextAlign(s.Center))
			a.viewerIconButton(icons.plus, "放大", nil).OnClick(func() {
				areaW, areaH := areaDimsPeek()
				a.zoomAround(1.15, areaW/2, areaH/2, areaW, areaH)
			})
			fit := ui.ButtonBase().Style(
				s.Height(controlCompact), s.Padding(0, 10), s.Radius(6),
				s.BorderWidth(1), s.BorderColor(viewerLineC),
				s.Background(s.Transparent),
				s.Hover(s.Background(s.RGBA(255, 255, 255, 0.08))),
			).Label("适应窗口").Tooltip("滚轮缩放 · 0 复位")
			fit.Children(func() { ui.Text("适应窗口").Style(s.FontSize(12), s.TextColor(viewerText)) })
			fit.OnClick(func() {
				a.resetZoom()
			})
		})
	})
}

func filmStripOffset(i int, viewport, totalW float32) float32 {
	const filmStep, filmThumb float32 = 72, 64
	x := float32(i)*filmStep + (filmThumb-viewport)/2
	if maxX := totalW - viewport; x > maxX {
		x = maxX
	}
	return max(0, x)
}

func (a *app) lightboxScroll(ev ui.ScrollEvent, areaW, areaH float32) bool {
	if ev.Momentum {
		return false
	}
	dy := float64(ev.DY)
	if math.Abs(dy) < 0.1 || math.Abs(float64(ev.DX)) > math.Abs(dy)*1.5 {
		return false
	}
	if !ev.Precise {
		a.wheelDelta = 0
		if dy < 0 {
			a.zoomAround(1.15, ev.X, ev.Y, areaW, areaH)
		} else {
			a.zoomAround(1/1.15, ev.X, ev.Y, areaW, areaH)
		}
		return true
	}
	a.wheelDelta += dy
	mods := ev.Mods & (ui.Cmd | ui.Ctrl)
	threshold := 24.0
	if mods != 0 {
		threshold = 1
	}
	if math.Abs(a.wheelDelta) < threshold {
		return true
	}
	d := a.wheelDelta
	a.wheelDelta = 0
	factor := math.Exp(-d / 120)
	if factor > 1.35 {
		factor = 1.35
	}
	if factor < 1/1.35 {
		factor = 1 / 1.35
	}
	a.zoomAround(factor, ev.X, ev.Y, areaW, areaH)
	return true
}

func (a *app) lightboxPointer(ev ui.PointerEvent, areaW, areaH float32) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		a.settleZoom()
		a.lightDragging = true
		a.lightMoved = false
		a.lightDragX, a.lightDragY = ev.X, ev.Y
	case ui.PointerMove:
		if !a.lightDragging {
			return
		}
		dx, dy := ev.X-a.lightDragX, ev.Y-a.lightDragY
		if math.Abs(float64(dx))+math.Abs(float64(dy)) > 2 {
			a.lightMoved = true
		}
		a.lightX += float64(dx)
		a.lightY += float64(dy)
		a.lightXShown, a.lightYShown = a.lightX, a.lightY
		a.lightDragX, a.lightDragY = ev.X, ev.Y
		a.bumpLight()
	case ui.PointerRelease, ui.PointerCancel:
		if !a.lightDragging {
			return
		}
		a.lightDragging = false
		if ev.Kind == ui.PointerRelease && !a.lightMoved && a.lightZoom <= 1 {
			if !insidePhoto(ev.X, ev.Y, areaW, areaH, a.lightDispW, a.lightDispH, a.lightX, a.lightY) {
				a.closeLightbox()
			}
		}
	}
}

func (a *app) zoomAround(factor float64, x, y, areaW, areaH float32) {
	if a.lightZoom <= 0 {
		a.lightZoom = 1
	}
	z := a.lightZoom * factor
	if z > lightboxMaxZoom {
		z = lightboxMaxZoom
	}
	if z < lightboxMinZoom {
		z = lightboxMinZoom
	}
	if z == a.lightZoom {
		return
	}
	if !a.lightAnimating {
		a.lightAnimLast = a.now()
	}
	a.lightAnimating = true
	cx := float64(x) - float64(areaW)/2
	cy := float64(y) - float64(areaH)/2
	ratio := z / a.lightZoom
	a.lightX = cx + (a.lightX-cx)*ratio
	a.lightY = cy + (a.lightY-cy)*ratio
	a.lightZoom = z
	if z <= 1 {
		a.lightX, a.lightY = 0, 0
	}
	a.bumpLight()
	a.kickAnim()
}

const lightboxMinZoom = 0.1
const lightboxMaxZoom = 8

func lightboxFit(photoW, photoH int, areaW, areaH float32, zoom float64) (float32, float32) {
	if photoW <= 0 || photoH <= 0 || areaW <= 0 || areaH <= 0 {
		return 0, 0
	}
	f := math.Min(float64(areaW)/float64(photoW), float64(areaH)/float64(photoH))
	if f > 1 {
		f = 1
	}
	return float32(float64(photoW) * f * zoom), float32(float64(photoH) * f * zoom)
}

// effectivePhotoSize returns the photo's display pixel dimensions after EXIF
// orientation and non-destructive geometric edits. Using the original size
// prevents a large photo from rendering small while only a lower-resolution
// grid thumbnail stand-in is cached.
func (a *app) effectivePhotoSize(p *Photo, bmp *ui.Bitmap) (int, int) {
	if p == nil || p.Width <= 0 || p.Height <= 0 {
		if bmp != nil {
			return bmp.Size()
		}
		return 0, 0
	}
	w, h := p.Width, p.Height
	if p.Orientation >= 5 && p.Orientation <= 8 {
		w, h = h, w
	}
	st := a.viewEdit(p)
	if rot := ((st.Rotate % 360) + 360) % 360; rot == 90 || rot == 270 {
		w, h = h, w
	}
	if st.Angle != 0 {
		rad := st.Angle * math.Pi / 180
		cos, sin := math.Abs(math.Cos(rad)), math.Abs(math.Sin(rad))
		nw := int(math.Ceil(float64(w)*cos + float64(h)*sin))
		nh := int(math.Ceil(float64(w)*sin + float64(h)*cos))
		if nw > 0 && nh > 0 {
			w, h = nw, nh
		}
	}
	if st.HasCrop {
		w = max(1, int(math.Round(clamp01(st.CropW)*float64(w))))
		h = max(1, int(math.Round(clamp01(st.CropH)*float64(h))))
	}
	return w, h
}

func (a *app) clampPan(dispW, dispH float32, areaW, areaH float32) {
	maxX := float64(max(dispW-areaW, 0)) / 2
	maxY := float64(max(dispH-areaH, 0)) / 2
	a.lightX = clamp(a.lightX, -maxX, maxX)
	a.lightY = clamp(a.lightY, -maxY, maxY)
}

func clampPanXY(x, y float64, dispW, dispH, areaW, areaH float32) (float64, float64) {
	maxX := float64(max(dispW-areaW, 0)) / 2
	maxY := float64(max(dispH-areaH, 0)) / 2
	return clamp(x, -maxX, maxX), clamp(y, -maxY, maxY)
}

func (a *app) settleZoom() {
	if !a.lightAnimating {
		return
	}
	a.lightAnimating = false
	a.lightZoom = a.lightZoomShown
	a.lightX, a.lightY = a.lightXShown, a.lightYShown
}

func (a *app) resetZoom() {
	a.lightZoom, a.lightX, a.lightY = 1, 0, 0
	if reducedMotion() || instantMotion() {
		a.lightZoomShown, a.lightXShown, a.lightYShown = 1, 0, 0
		a.lightZoomVel, a.lightXVel, a.lightYVel = 0, 0, 0
		a.lightAnimating = false
		a.bumpLight()
		return
	}
	if a.lightZoomShown != 1 || a.lightXShown != 0 || a.lightYShown != 0 {
		a.lightAnimating = true
		a.lightAnimLast = a.now()
		a.kickAnim()
	}
	a.bumpLight()
}

func (a *app) stepZoomSpring(now time.Time, instant, reduced bool) (wasActive, stillRunning bool) {
	if !a.lightAnimating {
		return false, false
	}
	if reduced || instant {
		a.lightZoomShown = a.lightZoom
		a.lightXShown, a.lightYShown = a.lightX, a.lightY
		a.lightZoomVel, a.lightXVel, a.lightYVel = 0, 0, 0
		a.lightAnimating = false
		return true, false
	}
	dt := now.Sub(a.lightAnimLast).Seconds()
	a.lightAnimLast = now
	z, zv := springStep(a.lightZoomShown, a.lightZoom, a.lightZoomVel, dt, zoomSpringK, zoomSpringC)
	x, xv := springStep(a.lightXShown, a.lightX, a.lightXVel, dt, zoomSpringK, zoomSpringC)
	y, yv := springStep(a.lightYShown, a.lightY, a.lightYVel, dt, zoomSpringK, zoomSpringC)
	a.lightZoomShown, a.lightZoomVel = z, zv
	a.lightXShown, a.lightXVel = x, xv
	a.lightYShown, a.lightYVel = y, yv
	if springAtRest(z, a.lightZoom, zv) && springAtRest(x, a.lightX, xv) && springAtRest(y, a.lightY, yv) {
		a.lightZoomShown = a.lightZoom
		a.lightXShown, a.lightYShown = a.lightX, a.lightY
		a.lightZoomVel, a.lightXVel, a.lightYVel = 0, 0, 0
		a.lightAnimating = false
		return true, false
	}
	return true, true
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func insidePhoto(x, y, areaW, areaH, dispW, dispH float32, panX, panY float64) bool {
	cx, cy := areaW/2+float32(panX), areaH/2+float32(panY)
	return x >= cx-dispW/2 && x <= cx+dispW/2 && y >= cy-dispH/2 && y <= cy+dispH/2
}

func (a *app) lightboxBitmap(p *Photo, areaW, areaH float32) (*ui.Bitmap, bool) {
	want := previewFor(areaW, areaH, a.lightZoom)
	a.prefetchNeighbors(p, want)
	return a.photoBitmap(p, want)
}

func (a *app) photoBitmap(p *Photo, want int) (*ui.Bitmap, bool) {
	if b := a.gifFrame(p, want); b != nil {
		return b, true
	}
	return a.previewBitmap(p, want)
}

func (a *app) lightboxCounter() string {
	if i, ok := a.shownIndex(a.current.Peek()); ok {
		return fmt.Sprintf("%d / %d", i+1, len(a.shownPhotos()))
	}
	return ""
}

// oneUp shows one photo alone with the editor beside it.
func (a *app) oneUp() {
	a.oneUpShortcuts()

	activePath := func() string {
		_ = a.photosRev.Get()
		cur := a.current.Get()
		if a.lib.Get(cur) != nil {
			return cur
		}
		if len(a.photos) > 0 {
			return a.photos[0].Path
		}
		return ""
	}

	chromeOp := func() float32 {
		_ = a.animTick.Get()
		if !a.oneUpHero.active || a.oneUpHero.closing {
			return 1
		}
		if reducedMotion() {
			return a.oneUpHero.raw
		}
		return fadeInLate(a.oneUpHero.raw)
	}

	ui.DynamicOn(activePath, func(path string) {
		p := a.lib.Get(path)
		if p == nil {
			a.emptyLibrary()
			return
		}
		ui.Column().Style(s.Grow(1), s.Background(tok.stage)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), ui.LiveOpacity(chromeOp)).Children(func() {
				a.oneUpHeader(p)
				a.hairline(false)
			})
			ui.Row().Style(s.Grow(1), s.Align(s.Stretch)).Children(func() {
				a.oneUpPicture(p, chromeOp)
				ui.Show(a.editOpen, func() {
					a.editPanel(p)
				})
			})
		})
	})
}

func (a *app) oneUpShortcuts() {
	c := ui.Current()
	ui.Shortcut(0, ui.KeyLeft, func() {
		if !c.FocusTakesText() {
			a.stepInput(-1, true)
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if !c.FocusTakesText() {
			a.stepInput(1, true)
		}
	})
}

func (a *app) step(delta int) {
	a.stepInput(delta, false)
}

func (a *app) stepInput(delta int, keyboard bool) {
	photos := a.shownPhotos()
	if len(photos) == 0 {
		return
	}
	prev := a.current.Peek()
	i, ok := a.shownIndex(prev)
	if !ok {
		return
	}
	i = (i + delta + len(photos)) % len(photos)
	dir := 1
	if delta < 0 {
		dir = -1
	}
	a.showInViewer(photos[i])
	if a.hasRendered && prev != photos[i].Path {
		if a.lightbox.Peek() {
			a.viewerStep.start(prev, dir, keyboard, a.now())
			a.kickAnim()
		} else if a.mode.Peek() == 2 {
			a.oneUpStep.start(prev, dir, keyboard, a.now())
			a.kickAnim()
		}
	}
}

func (a *app) oneUpHeader(p *Photo) {
	ui.Row().Style(s.Height(titlebarHeight), s.Padding(0, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
		a.iconButton(icons.arrowLeft, "回到网格 (esc)", nil).OnClick(func() {
			a.closeOneUp(false)
		})
		ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
			ui.Text(p.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Textf("%s · %d × %d", p.Taken().Format("2006-01-02 15:04"), p.Width, p.Height).
				Style(s.FontSize(11), s.TextColor(tok.textSecondary), s.SingleLine(true))
		})
		a.ratingRow(p, 15)
		heart := a.iconButtonTint(
			func() *ui.SVG {
				_ = a.libRev.Get()
				if p.Favorite {
					return icons.heartFilled
				}
				return icons.heart
			},
			func() string {
				_ = a.libRev.Get()
				return favoriteLabel(p.Favorite)
			},
			func() s.Color {
				_ = a.libRev.Get()
				if p.Favorite {
					return tok.favorite
				}
				return tok.textSecondary
			},
		)
		heart.OnClick(func() {
			a.setFavorite(p, !p.Favorite)
			a.viewKey = ""
			a.save()
			if p.Favorite {
				a.celebrateHere(heart)
			}
		})
		ui.Box().Style(s.Width(1), s.Height(20), s.Background(tok.borderSubtle), s.Margin(0, 4, 0, 4))
		a.iconButton(icons.sliders, "编辑这张照片", a.editOpen.Get).OnClick(func() {
			a.editKeyboard = false
			if a.editOpen.Peek() && a.draftFor == p.Path {
				a.editOpen.Set(false)
				a.draftFor = ""
			} else {
				a.openEditPanel(p)
			}
		})
		a.iconButton(icons.expand, "在全屏查看中打开", nil).OnClick(func() {
			a.openViewer(p.Path)
		})
	})
}

func (a *app) oneUpPicture(p *Photo, ctrlOp func() float32) {
	c := ui.Current()
	size := c.Size()

	bmpMemo := ui.NewMemoFunc(func() *ui.Bitmap {
		_ = a.thumbRev.Get()
		_ = a.draftRev.Get()
		_ = a.libRev.Get()
		sz := size.Get()
		want := previewFor(sz.Width, sz.Height, 1)
		a.prefetchNeighbors(p, want)
		b, _ := a.photoBitmap(p, want)
		return b
	}, func(x, y *ui.Bitmap) bool { return x == y })

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(24), s.Gap(12)).Children(func() {
		ui.Show(func() bool { return bmpMemo.Get() == nil }, func() {
			ui.Text("载入中…").Style(s.TextColor(tok.textSecondary))
		}, func() {
			ui.Show(func() bool { return a.zoom.Get() == 0 }, func() {
				var imEl ui.Element
				imEl = ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Fit(ui.Contain).Style(
					s.Grow(1),
					s.Radius(func() float32 {
						_ = a.animTick.Get()
						if a.oneUpHero.active && !a.oneUpHero.closing && !reducedMotion() {
							return lerp32(a.oneUpHero.fromRadius, a.oneUpHero.toRadius, a.oneUpHero.eased)
						}
						return 0
					}),
					ui.LivePose(func() s.Transform {
						_ = a.animTick.Get()
						if imEl.Valid() {
							if lb := imEl.LayoutBounds(); lb.W > 0 && lb.H > 0 {
								a.oneUpDispRect = lb
							}
						}
						if a.oneUpHero.active && !a.oneUpHero.closing && !reducedMotion() && a.oneUpDispRect.W > 0 && a.oneUpDispRect.H > 0 {
							from := a.oneUpHero.fromRect
							dst := a.oneUpDispRect
							dx := (from.X + from.W/2) - (dst.X + dst.W/2)
							dy := (from.Y + from.H/2) - (dst.Y + dst.H/2)
							sx := from.W / max(dst.W, 1)
							sy := from.H / max(dst.H, 1)
							tx := dx * (1 - a.oneUpHero.eased)
							ty := dy * (1 - a.oneUpHero.eased)
							csx := lerp32(sx, 1, a.oneUpHero.eased)
							csy := lerp32(sy, 1, a.oneUpHero.eased)
							a.oneUpHero.curRect = ui.Rect{
								X: dst.X + tx + (dst.W*(1-csx))/2,
								Y: dst.Y + ty + (dst.H*(1-csy))/2,
								W: dst.W * csx,
								H: dst.H * csy,
							}
							return s.Transform{
								X: tx, Y: ty, ScaleX: csx, ScaleY: csy,
								OriginX: s.Frac(0.5), OriginY: s.Frac(0.5),
							}
						}
						if a.oneUpStep.active && !reducedMotion() {
							return s.Transform{X: float32(a.oneUpStep.dir) * 28 * (1 - a.oneUpStep.eased)}
						}
						return s.Transform{}
					}),
					ui.LiveOpacity(func() float32 {
						_ = a.animTick.Get()
						if a.oneUpHero.active && !a.oneUpHero.closing && reducedMotion() {
							return a.oneUpHero.raw
						}
						if a.oneUpStep.active {
							if reducedMotion() {
								return a.oneUpStep.raw
							}
							return clamp01f(a.oneUpStep.raw / 0.65)
						}
						return 1
					}),
				).Ref(&imEl)
			}, func() {
				ui.ScrollView().Style(s.Overflow(s.ScrollBoth), s.Grow(1)).Children(func() {
					ui.Image(func() ui.ImageSource { return bmpMemo.Get() })
				})
			})
		})

		ui.Row().Style(s.Gap(8), s.Align(s.Center), ui.LiveOpacity(ctrlOp)).Children(func() {
			a.iconButton(icons.chevronLeft, "上一张 (←)", nil).OnClick(func() {
				a.step(-1)
			})
			a.iconButton(icons.chevronRight, "下一张 (→)", nil).OnClick(func() {
				a.step(1)
			})
			a.actionButtonDyn(func() string {
				if a.zoom.Get() != 0 {
					return "原始大小"
				}
				return "适应窗口"
			}, icons.expand).OnClick(func() {
				a.zoom.Set((a.zoom.Peek() + 1) % 2)
			})
		})
	})
}

func (a *app) viewEdit(p *Photo) EditState {
	if a.draftFor == p.Path {
		return a.draft
	}
	return p.Edit
}

func (a *app) loadDraftSignals(p *Photo) {
	aspectName := "原始比例"
	for _, ar := range aspectRatios {
		if a.draft.HasCrop && a.draft.CropW > 0 && a.draft.CropH > 0 {
			shape := a.draft.CropW * float64(max(p.Width, 1)) / (a.draft.CropH * float64(max(p.Height, 1)))
			if ar.W != 0 && abs(shape-ar.W/ar.H) < 0.02 {
				aspectName = ar.Name
			}
		}
	}
	a.draftAspect.Set(aspectName)
	a.draftCropW.Set(a.draft.CropW)
	a.draftCropH.Set(a.draft.CropH)
	a.draftCropX.Set(a.draft.CropX)
	a.draftCropY.Set(a.draft.CropY)
	a.draftAngle.Set(a.draft.Angle)
	a.draftExposure.Set(a.draft.Exposure)
	a.draftContrast.Set(a.draft.Contrast)
	a.draftSaturation.Set(a.draft.Saturation)
	a.draftTemp.Set(a.draft.Temp)
	a.draftVignette.Set(a.draft.Vignette)
	a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
}

func (a *app) openEditPanel(p *Photo) {
	a.draft = p.Edit.Clone()
	if !a.draft.HasCrop {
		a.draft.CropW, a.draft.CropH = 1, 1
	}
	a.draftFor = p.Path
	a.loadDraftSignals(p)
	a.editOpen.Set(true)
	a.status.Set("")
}

func (a *app) applyEdit(p *Photo) {
	a.pushUndo(p)
	p.Edit = a.draft.Clone()
	a.draftFor = ""
	a.save()
	a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
	a.status.Set("已应用编辑")
}

func (a *app) pushUndo(p *Photo) {
	p.Undo = append(p.Undo, p.Edit.Clone())
	if len(p.Undo) > 50 {
		p.Undo = p.Undo[len(p.Undo)-50:]
	}
	p.Redo = nil
}

func (a *app) undoEdit(p *Photo) bool {
	if len(p.Undo) == 0 {
		return false
	}
	p.Redo = append(p.Redo, p.Edit.Clone())
	p.Edit = p.Undo[len(p.Undo)-1]
	p.Undo = p.Undo[:len(p.Undo)-1]
	a.draftFor = ""
	a.save()
	return true
}

func (a *app) redoEdit(p *Photo) bool {
	if len(p.Redo) == 0 {
		return false
	}
	p.Undo = append(p.Undo, p.Edit.Clone())
	p.Edit = p.Redo[len(p.Redo)-1]
	p.Redo = p.Redo[:len(p.Redo)-1]
	a.draftFor = ""
	a.save()
	return true
}

// editPanel is the panel that crops, straightens, turns and colors photos.
func (a *app) editPanel(p *Photo) {
	panelDur := durPanelMouse
	if a.editKeyboard {
		panelDur = durPanelKey
	}
	a.editKeyboard = false

	attrs := []s.Attr{
		s.Width(300), s.NoShrink(true), s.Padding(16), s.Gap(12),
		s.Background(tok.chrome), s.BorderWidth(1), s.BorderColor(tok.borderSubtle),
	}
	if a.hasRendered {
		attrs = append(attrs,
			s.Enter(s.TranslatePercent(100, 0), s.Opacity(0)),
			s.Exit(s.TranslatePercent(100, 0), s.Opacity(0)),
			ui.Animate(&ui.Transition{
				Animation:    ui.Animation{Duration: panelDur, Ease: motionEase},
				Pose:         true,
				Opacity:      true,
				ExitDuration: 180 * time.Millisecond,
			}),
		)
	}

	ui.Column().Key("edit-pane").Style(attrs...).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text("编辑").Style(s.FontSize(15), s.FontWeight(s.Bold), s.Grow(1))
			a.iconButton(icons.undo, "撤销 (⌘Z)", nil).OnClick(func() {
				a.undoEdit(p)
				a.draft = p.Edit.Clone()
				a.draftFor = p.Path
				a.loadDraftSignals(p)
			})
			a.iconButton(icons.redo, "重做 (⇧⌘Z)", nil).OnClick(func() {
				a.redoEdit(p)
				a.draft = p.Edit.Clone()
				a.draftFor = p.Path
				a.loadDraftSignals(p)
			})
			a.iconButton(icons.x, "关闭编辑器", nil).OnClick(func() {
				a.draftFor = ""
				a.editOpen.Set(false)
			})
		})
		ui.Text(func() string {
			_ = a.libRev.Get()
			return fmt.Sprintf("撤销 %d · 重做 %d", len(p.Undo), len(p.Redo))
		}).Style(s.FontSize(11), s.TextColor(tok.textSecondary))

		tabNames := []string{"裁剪拉直", "旋转翻转", "色彩"}
		tabs := ui.TabsBase(a.editTab)
		tabList := tabs.List.Style(
			s.Padding(2), s.Gap(4), s.Radius(6),
			s.BorderWidth(1), s.BorderColor(tok.borderSubtle),
			s.Background(tok.stage),
		)
		a.editTabPill.setContainer(tabList)

		ui.Watch(a.editTab.Get, func(tab, prev int) {
			if tab != a.lastEditTab {
				if tab > a.lastEditTab {
					a.editTabDir = 1
				} else {
					a.editTabDir = -1
				}
				a.lastEditTab = tab
			}
			a.editTabPill.sync(itoa(tab), a.kickAnim)
		})
		pillDrawn := func() bool {
			_ = a.animTick.Get()
			return a.editTabPill.willDraw()
		}

		tabList.Children(func() {
			for i, name := range tabNames {
				i, name := i, name
				isOn := func() bool { return a.editTab.Get() == i }
				tab := tabs.Tab().Group().Style(
					s.Height(controlCompact-4), s.Padding(0, 10), s.Radius(4),
					s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
					s.Background(func() s.Color {
						if isOn() && !pillDrawn() {
							return tok.selected
						}
						return s.Transparent
					}),
					s.When(func() bool { return !isOn() }, s.Hover(s.Background(tok.hover))),
				)
				tab.Children(func() {
					ui.Text(name).Style(
						s.FontSize(12), s.SingleLine(true),
						s.TextColor(func() s.Color {
							if isOn() {
								return tok.textPrimary
							}
							return tok.textSecondary
						}),
						s.GroupHover(s.TextColor(tok.textPrimary)),
					)
				})
				a.editTabPill.register(itoa(i), tab)
			}
			a.editTabPill.view(a.animTick, tok.selected, s.Transparent, 0, 4)
		})

		ui.DynamicOn(a.editTab.Get, func(tab int) {
			bodyAttrs := []s.Attr{s.Grow(1), s.Gap(10)}
			if a.hasRendered && a.editTabDir != 0 {
				bodyAttrs = append(bodyAttrs,
					s.Enter(s.X(float32(a.editTabDir)*16), s.Opacity(0)),
					s.Exit(s.Opacity(0)),
					ui.Animate(&ui.Transition{
						Animation:    ui.Animation{Duration: 220 * time.Millisecond, Ease: motionEase},
						Pose:         true,
						Opacity:      true,
						ExitDuration: 90 * time.Millisecond,
					}),
				)
			}
			ui.Column().Key(tab).Style(bodyAttrs...).Children(func() {
				switch tab {
				case 1:
					a.rotateControls(p)
				case 2:
					a.colorControls(p)
				default:
					a.cropControls(p)
				}
			})
		})

		a.hairline(false)
		ui.Row().Style(s.Gap(6)).Children(func() {
			a.actionButton("还原", icons.undo).OnClick(func() {
				a.pushUndo(p)
				p.Edit = EditState{}
				a.draft = EditState{CropW: 1, CropH: 1}
				a.draftFor = p.Path
				a.loadDraftSignals(p)
				a.save()
			})
			ui.Spacer().Style(s.Grow(1))
			a.quietButton("取消", nil).OnClick(func() {
				a.draftFor = ""
				a.editOpen.Set(false)
			})
			a.primaryAction("应用", icons.check).OnClick(func() {
				a.applyEdit(p)
			})
		})
		ui.Text("编辑只记录在库里，原文件不被修改").Style(s.FontSize(10), s.TextColor(tok.textDisabled))
	})
}

func (a *app) cropControls(p *Photo) {
	var names []string
	for _, ar := range aspectRatios {
		names = append(names, ar.Name)
	}
	a.sliderField("比例", func() {
		ui.Select(a.draftAspect, names).OnChange(func() {
			chosen := a.draftAspect.Peek()
			for _, ar := range aspectRatios {
				if ar.Name == chosen {
					x, y, w, h := cropForShape(p.Width, p.Height, ar)
					a.draft.CropX, a.draft.CropY, a.draft.CropW, a.draft.CropH = x, y, w, h
					a.draft.HasCrop = ar.W != 0
					a.draftCropX.Set(x)
					a.draftCropY.Set(y)
					a.draftCropW.Set(w)
					a.draftCropH.Set(h)
					a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
				}
			}
		})
	})
	a.sliderField("宽度", func() {
		ui.Slider(a.draftCropW, 0.15, 1).OnChange(func() {
			a.draft.CropW = a.draftCropW.Peek()
			a.draft.HasCrop = true
			a.draft.CropX = min(a.draft.CropX, 1-a.draft.CropW)
			a.draftCropX.Set(a.draft.CropX)
			a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
		})
	})
	a.sliderField("高度", func() {
		ui.Slider(a.draftCropH, 0.15, 1).OnChange(func() {
			a.draft.CropH = a.draftCropH.Peek()
			a.draft.HasCrop = true
			a.draft.CropY = min(a.draft.CropY, 1-a.draft.CropH)
			a.draftCropY.Set(a.draft.CropY)
			a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
		})
	})
	a.sliderField("水平位置", func() {
		ui.Slider(a.draftCropX, 0, 0.99).OnChange(func() {
			a.draft.HasCrop = true
			a.draft.CropX = min(a.draftCropX.Peek(), 1-a.draft.CropW)
			a.draftCropX.Set(a.draft.CropX)
			a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
		})
	})
	a.sliderField("垂直位置", func() {
		ui.Slider(a.draftCropY, 0, 0.99).OnChange(func() {
			a.draft.HasCrop = true
			a.draft.CropY = min(a.draftCropY.Peek(), 1-a.draft.CropH)
			a.draftCropY.Set(a.draft.CropY)
			a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
		})
	})
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text("拉直").Style(s.FontSize(11), s.TextColor(tok.textSecondary), s.Width(56))
		ui.Slider(a.draftAngle, -15, 15).OnChange(func() {
			a.draft.Angle = a.draftAngle.Peek()
			if a.draft.Angle != 0 {
				a.draft.HasCrop = true
			}
			a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
		}).Style(s.Grow(1))
		ui.Text(func() string { return fmt.Sprintf("%.1f°", a.draftAngle.Get()) }).Style(s.FontSize(11), s.TextColor(tok.textSecondary), s.Width(44))
	})
}

func (a *app) rotateControls(p *Photo) {
	ui.Row().Style(s.Gap(8)).Children(func() {
		a.actionButton("左转 90°", icons.rotateLeft).Style(s.Grow(1)).OnClick(func() {
			a.draft.Rotate = (a.draft.Rotate + 270) % 360
			a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
		})
		a.actionButton("右转 90°", icons.rotateRight).Style(s.Grow(1)).OnClick(func() {
			a.draft.Rotate = (a.draft.Rotate + 90) % 360
			a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
		})
	})
	ui.Row().Style(s.Gap(8)).Children(func() {
		a.chip("水平翻转", func() bool { _ = a.draftRev.Get(); return a.draft.FlipH }).OnClick(func() {
			a.draft.FlipH = !a.draft.FlipH
			a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
		})
		a.chip("垂直翻转", func() bool { _ = a.draftRev.Get(); return a.draft.FlipV }).OnClick(func() {
			a.draft.FlipV = !a.draft.FlipV
			a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
		})
	})
	ui.Text(func() string {
		_ = a.draftRev.Get()
		return fmt.Sprintf("当前：旋转 %d°%s%s", a.draft.Rotate, flippedText(a.draft.FlipH, " · 水平翻转"), flippedText(a.draft.FlipV, " · 垂直翻转"))
	}).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
}

func (a *app) colorControls(p *Photo) {
	a.valueSlider("曝光", a.draftExposure, &a.draft.Exposure, -1, 1)
	a.valueSlider("对比度", a.draftContrast, &a.draft.Contrast, -1, 1)
	a.valueSlider("饱和度", a.draftSaturation, &a.draft.Saturation, -1, 1)
	a.valueSlider("色温", a.draftTemp, &a.draft.Temp, -1, 1)
	a.valueSlider("暗角", a.draftVignette, &a.draft.Vignette, 0, 1)
	ui.Row().Style(s.Gap(6)).Children(func() {
		a.chip("重置色彩", nil).OnClick(func() {
			a.draft.Exposure = 0
			a.draft.Contrast = 0
			a.draft.Saturation = 0
			a.draft.Temp = 0
			a.draft.Vignette = 0
			a.draftExposure.Set(0)
			a.draftContrast.Set(0)
			a.draftSaturation.Set(0)
			a.draftTemp.Set(0)
			a.draftVignette.Set(0)
			a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
		})
	})
	ui.Text("预览与导出一致，改动只存在库里").Style(s.FontSize(10), s.TextColor(tok.textDisabled))
}

func (a *app) sliderField(label string, fn func()) {
	ui.Column().Style(s.Gap(2)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
		fn()
	})
}

func (a *app) valueSlider(label string, sig *ui.Signal[float64], dst *float64, lo, hi float64) {
	ui.Column().Style(s.Gap(2)).Children(func() {
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			ui.Text(label).Style(s.FontSize(11), s.TextColor(tok.textSecondary), s.Grow(1))
			ui.Text(func() string {
				return fmt.Sprintf("%+.0f", sig.Get()*100)
			}).Style(s.FontSize(11), s.TextColor(tok.textPrimary))
		})
		ui.Slider(sig, lo, hi).OnChange(func() {
			*dst = sig.Peek()
			a.draftRev.Update(func(n uint64) uint64 { return n + 1 })
		})
	})
}

func flippedText(on bool, text string) string {
	if on {
		return text
	}
	return ""
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return itoa(int(n)) + " B"
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}

// abs is the absolute value of a float.
func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
