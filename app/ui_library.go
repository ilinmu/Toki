package main

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// One card is a square picture over a 28px name bar, as the prototype draws
// it; the flow model places them, so the view draws only what is in sight.
const (
	cardLabelHeight float32 = 28
	cardGap         float32 = 8
	groupHeadHeight float32 = 26
	flowPaddingX    float32 = 24
)

// flowCard is where one photo shows in the flow.
type flowCard struct {
	p      *Photo
	x, y   float32
	w, h   float32
	imageH float32
}

// flowHeader is a date heading of the grid, and where it starts.
type flowHeader struct {
	label string
	count int
	y     float32
}

// railGroup is one date of the date rail: its heading, how many photos it
// holds and how far down the flow it starts.
type railGroup struct {
	label string
	count int
	y     float32
}

// flowModel is the layout of the library. order indexes cards by their y,
// so a frame can find the visible cards with a binary search instead of
// walking every photo. maxH bounds how far above the viewport a card can
// start and still overlap it.
type flowModel struct {
	width, height float32
	cards         []flowCard
	headers       []flowHeader
	groups        []railGroup
	order         []int
	maxH          float32
}

// flowCache and railCache keep the O(n) layout and the O(days) rail geometry
// out of the per-frame path: they only change when the photos, the width or
// the arrangement change.
type flowCache struct {
	key   string
	model flowModel
}

type railCache struct {
	key    string
	tops   []float32
	travel float32
}

// computeFlow places the photos in columns: a grid of squares under date
// headings, or a masonry of the photos at their own shapes, each in the
// shortest column.
func computeFlow(photos []*Photo, width float32, masonry bool, target float32, showNames bool) flowModel {
	labelH := cardLabelHeight
	if !showNames {
		labelH = 0
	}
	if width < 80 {
		width = 80
	}
	if target < 80 {
		target = 188
	}
	cols := int((width + cardGap) / (target + cardGap))
	if cols < 1 {
		cols = 1
	}
	cardW := (width - cardGap*float32(cols-1)) / float32(cols)
	m := flowModel{width: width}

	if masonry {
		colY := make([]float32, cols)
		for _, p := range photos {
			col := 0
			for i := 1; i < cols; i++ {
				if colY[i] < colY[col]-0.01 {
					col = i
				}
			}
			imageH := cardW / clampRatio(p)
			card := flowCard{
				p:      p,
				x:      float32(col) * (cardW + cardGap),
				y:      colY[col],
				w:      cardW,
				imageH: imageH,
				h:      imageH + labelH,
			}
			m.cards = append(m.cards, card)
			colY[col] = card.y + card.h + cardGap
		}
		var tallest float32
		for _, y := range colY {
			tallest = max(tallest, y)
		}
		if tallest > 0 {
			m.height = tallest - cardGap
		}
		// The date rail reads the flow by the scroll offset: a date sits where
		// its first photo does. A map keeps this linear even with thousands of
		// different days.
		seen := map[string]int{}
		for _, card := range m.cards {
			label := dayLabel(card.p.Taken())
			if i, ok := seen[label]; ok {
				m.groups[i].count++
				continue
			}
			seen[label] = len(m.groups)
			m.groups = append(m.groups, railGroup{label: label, count: 1, y: card.y})
		}
		sort.Slice(m.groups, func(i, j int) bool { return m.groups[i].y < m.groups[j].y })
		m.indexCards()
		return m
	}

	// The grid: days under headings, each day a wall of squares.
	type daySet struct {
		label  string
		photos []*Photo
	}
	var days []daySet
	for _, p := range photos {
		label := dayLabel(p.Taken())
		if n := len(days); n > 0 && days[n-1].label == label {
			days[n-1].photos = append(days[n-1].photos, p)
			continue
		}
		days = append(days, daySet{label: label, photos: []*Photo{p}})
	}
	cellBox := cardW + labelH
	var y float32
	for gi, day := range days {
		if gi > 0 {
			y += 32
		}
		m.headers = append(m.headers, flowHeader{label: day.label, y: y, count: len(day.photos)})
		y += groupHeadHeight + 12
		m.groups = append(m.groups, railGroup{label: day.label, y: y, count: len(day.photos)})
		for i, p := range day.photos {
			row, col := i/cols, i%cols
			m.cards = append(m.cards, flowCard{
				p:      p,
				x:      float32(col) * (cardW + cardGap),
				y:      y + float32(row)*(cellBox+cardGap),
				w:      cardW,
				imageH: cardW,
				h:      cellBox,
			})
		}
		rows := (len(day.photos) + cols - 1) / cols
		y += float32(rows) * (cellBox + cardGap)
	}
	if n := len(m.cards); n > 0 {
		last := m.cards[n-1]
		m.height = last.y + last.h
	}
	m.indexCards()
	return m
}

// indexCards prepares the spatial lookup used by every frame.
func (m *flowModel) indexCards() {
	m.order = make([]int, len(m.cards))
	for i := range m.cards {
		m.order[i] = i
		if m.cards[i].h > m.maxH {
			m.maxH = m.cards[i].h
		}
	}
	sort.Slice(m.order, func(i, j int) bool {
		return m.cards[m.order[i]].y < m.cards[m.order[j]].y
	})
}

// firstVisible is the first card that can overlap the top of a viewport.
func (m *flowModel) firstVisible(top float32) int {
	return sort.Search(len(m.order), func(i int) bool {
		return m.cards[m.order[i]].y >= top-m.maxH
	})
}

// firstHeader is the first date heading that can overlap the viewport.
func (m *flowModel) firstHeader(top float32) int {
	return sort.Search(len(m.headers), func(i int) bool {
		return m.headers[i].y+groupHeadHeight >= top
	})
}

// animatedThumbTarget springs the card width when the small / medium / large
// choice changes, so the wall rearranges as a motion instead of a jump.
func (a *app) animatedThumbTarget(c *ui.Context) float32 {
	target := a.thumbTarget()
	if reducedMotion(c) || instantMotion(c) {
		a.thumbShown, a.thumbVel = target, 0
		a.thumbAnimating = false
		return target
	}
	now := c.Now()
	if a.thumbShown == 0 {
		a.thumbShown, a.thumbVel = target, 0
		a.thumbAnimLast = now
		return target
	}
	if !a.thumbAnimating {
		if a.thumbShown == target {
			return target
		}
		a.thumbAnimating = true
		a.thumbAnimLast = now
		a.thumbs.SetLimitFor(int(target))
	}
	dt := now.Sub(a.thumbAnimLast).Seconds()
	a.thumbAnimLast = now
	v, vel := springStep(float64(a.thumbShown), float64(target), a.thumbVel, dt, thumbSpringK, thumbSpringC)
	a.thumbShown, a.thumbVel = float32(v), vel
	if springAtRest(float64(a.thumbShown), float64(target), a.thumbVel) {
		a.thumbShown, a.thumbVel = target, 0
		a.thumbAnimating = false
		return target
	}
	c.After(16 * time.Millisecond)
	return a.thumbShown
}

// prefetchFlow queues the thumbnails of the screens around the viewport, so a
// fast scroll usually finds them in memory before they are drawn. The margin
// is kept in check so a jump never floods the worker queue.
func (a *app) prefetchFlow(model *flowModel, top, bottom float32) {
	if bottom <= top {
		return
	}
	margin := (bottom - top) * 1.5
	from, to := top-margin, bottom+margin
	size := a.thumbPixels()
	count := 0
	for k := model.firstVisible(from); k < len(model.order) && count < 120; k++ {
		card := model.cards[model.order[k]]
		if card.y > to {
			break
		}
		if card.y+card.h < from {
			continue
		}
		a.thumbs.Request(card.p.Path, card.p.ModUnix, size, card.p.Edit)
		count++
	}
}

// flowFor returns the layout of the current photos, rebuilding it only when
// the photos, the arrangement, the card size or the width changes.
func (a *app) flowFor(innerW, target float32) *flowModel {
	key := fmt.Sprintf("%d|%d|%d|%t|%d", a.photoRev, a.layout,
		int(innerW), a.set.ShowNames, int(target))
	if a.flowCache != nil && a.flowCache.key == key {
		return &a.flowCache.model
	}
	m := computeFlow(a.photos, innerW, a.layout == 1,
		target, a.set.ShowNames)
	a.flowCache = &flowCache{key: key, model: m}
	return &a.flowCache.model
}

// clampRatio is a photo's width over its height, kept from making a column
// card too tall or too flat.
func clampRatio(p *Photo) float32 {
	if p.Width <= 0 || p.Height <= 0 {
		return 1
	}
	r := float32(p.Width) / float32(p.Height)
	if r < 0.5 {
		return 0.5
	}
	if r > 2.2 {
		return 2.2
	}
	return r
}

// dayLabel names the day a photo was taken, as the prototype's headings do.
func dayLabel(t time.Time) string {
	now := time.Now()
	startOf := func(v time.Time) time.Time {
		return time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, v.Location())
	}
	diff := int(startOf(now).Sub(startOf(t)).Hours() / 24)
	switch diff {
	case 0:
		return "今天"
	case 1:
		return "昨天"
	}
	weekdays := [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
	if t.Year() == now.Year() {
		return fmt.Sprintf("%d月%d日 %s", int(t.Month()), t.Day(), weekdays[int(t.Weekday())])
	}
	return fmt.Sprintf("%d年%d月%d日", t.Year(), int(t.Month()), t.Day())
}

// thumbTarget is how wide a card is wanted, by the preference.
func (a *app) thumbTarget() float32 {
	switch a.set.ThumbSize {
	case 0:
		return 140
	case 2:
		return 228
	}
	return 180
}

// libraryView is the photo library: the view's heading, the filters, and the
// photos in the arrangement chosen.
func (a *app) libraryView(c *ui.Context) {
	p := a.paletteNow()
	winW, winH := c.Size()
	contentW := winW - sidebarWidth - 1
	if a.inspectorOpen {
		contentW -= inspectorWidth + 1
	}
	if contentW < 200 {
		contentW = 200
	}
	innerW := contentW - flowPaddingX*2
	if a.layout == 1 {
		// The date rail takes its own 24px at the right of the masonry.
		innerW -= 24
	} else {
		a.railDrag = false
	}
	target := a.animatedThumbTarget(c)
	model := a.flowFor(innerW, target)
	reflowRaw, reflowEased, reflowActive := a.stepFlowReflow(c, model, innerW, a.libScroll.Y, winH)

	ui.Column(c).Grow(1).Background(p.stage).Children(func() {
		ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
			ui.Scroll(c).Grow(1).TrackScroll(&a.libScroll).Ref(&a.scrollRef).Children(func() {
				ui.Column(c).Padding(24, flowPaddingX).Children(func() {
					a.viewHeader(c)
					a.libraryToolbar(c)
					if len(a.photos) == 0 {
						a.emptyLibrary(c)
						return
					}
					scrollY := a.libScroll.Y
					viewport := winH
					top, bottom := scrollY-200, scrollY+viewport
					a.prefetchFlow(model, top, bottom)
					ui.Box(c).Width(model.width).Height(model.height).Ref(&a.flowRef).Children(func() {
						if a.layout == 0 {
							for i := model.firstHeader(top); i < len(model.headers); i++ {
								hd := model.headers[i]
								if hd.y > bottom {
									break
								}
								a.groupHeading(c, hd, model.width)
							}
						}
						if reflowActive && len(a.flowReflow.exiting) > 0 {
							a.drawReflowGhosts(c, reflowRaw, reflowEased)
						}
						nextPrev := make(map[string]ui.Rect, 64)
						if a.flowReflow.curCards == nil {
							a.flowReflow.curCards = make(map[string]ui.Rect, 64)
						}
						for k := model.firstVisible(top); k < len(model.order); k++ {
							card := model.cards[model.order[k]]
							if card.y > bottom {
								break
							}
							if card.y+card.h < top {
								continue
							}
							nextPrev[card.p.Path] = ui.Rect{X: card.x, Y: card.y, W: card.w, H: card.h}
							a.photoCard(c, card, reflowActive, reflowRaw, reflowEased)
						}
						a.flowReflow.prevCards = nextPrev
					})
				})
			})
			// The date rail belongs to the masonry, as the design has it: a
			// single continuous flow is what it can read.
			if a.layout == 1 && len(model.groups) > 1 {
				a.dateRail(c, model.groups, winH, a.flowCache.key)
			}
		})
	})
}

// stepFlowReflow detects layout/sort/filter/search changes (while ignoring static window resizes)
// and computes the current frame's FLIP interpolation progress.
func (a *app) stepFlowReflow(c *ui.Context, model *flowModel, innerW, scrollY, winH float32) (raw, eased float32, active bool) {
	sig := fmt.Sprintf("%d|%d|%s|%s|%s|%d", a.photoRev, a.layout, a.set.Sort, a.filter, a.query, a.set.ThumbSize)
	rf := &a.flowReflow
	if rf.prevKey == "" {
		rf.prevKey = sig
		rf.prevInnerW = int(innerW)
		return 1, 1, false
	}
	if sig == rf.prevKey {
		if int(innerW) != rf.prevInnerW {
			// Window resize / breakpoint change: static exemption, never animate.
			rf.active = false
			rf.exiting = nil
			rf.prevInnerW = int(innerW)
		}
	} else {
		rf.prevKey = sig
		rf.prevInnerW = int(innerW)
		kb := rf.nextKeyboard
		rf.nextKeyboard = false
		if a.hasRendered && !instantMotion(c) && len(rf.prevCards) > 0 {
			from := make(map[string]ui.Rect, len(rf.prevCards))
			for k, v := range rf.prevCards {
				from[k] = v
			}
			if rf.active {
				for k, v := range rf.curCards {
					from[k] = v
				}
			}
			rf.fromCards = from
			// Identify previously visible cards no longer in the visible range as exiting ghosts.
			top, bottom := scrollY-200, scrollY+winH
			visible := make(map[string]bool, 64)
			for k := model.firstVisible(top); k < len(model.order); k++ {
				card := model.cards[model.order[k]]
				if card.y > bottom {
					break
				}
				if card.y+card.h >= top {
					visible[card.p.Path] = true
				}
			}
			rf.exiting = rf.exiting[:0]
			data := a.library()
			for path, r := range from {
				if visible[path] || len(rf.exiting) >= 24 {
					continue
				}
				if ph := data.byPath[path]; ph != nil {
					rf.exiting = append(rf.exiting, reflowGhost{
						card: flowCard{p: ph, x: r.X, y: r.Y, w: r.W, h: r.H, imageH: r.H},
						from: r,
					})
				}
			}
			rf.curCards = make(map[string]ui.Rect, 64)
			rf.startedAt = c.Now()
			rf.duration = durReflowMouse
			if kb {
				rf.duration = durReflowKey
			}
			rf.active = true
		} else {
			rf.active = false
			rf.exiting = nil
		}
	}

	if !rf.active {
		return 1, 1, false
	}
	if instantMotion(c) {
		rf.active = false
		rf.exiting = nil
		return 1, 1, false
	}
	dur := rf.duration
	if reducedMotion(c) {
		dur = durReduceMotion
	}
	raw = clamp01f(float32(c.Now().Sub(rf.startedAt)) / float32(dur))
	if raw >= 1 {
		rf.active = false
		rf.exiting = nil
		return 1, 1, false
	}
	c.AnimationFrame()
	return raw, reflowEase(raw), true
}

// drawReflowGhosts fades out cards that left the visible viewport during filtering or reflow.
func (a *app) drawReflowGhosts(c *ui.Context, raw, eased float32) {
	op := fadeOutEarly(raw)
	if reducedMotion(c) {
		op = 1 - raw
	}
	if op <= 0.01 {
		return
	}
	p := a.paletteNow()
	for _, g := range a.flowReflow.exiting {
		box := ui.Box(c).Absolute().Left(g.from.X).Top(g.from.Y).Size(g.from.W, g.from.H).
			Radius(4).Clip().Background(p.imageMat).Opacity(op).
			IgnoreInput(true).AccessHidden(true)
		if !reducedMotion(c) {
			s := lerp32(1, 0.92, eased)
			box = box.TransformOrigin(0.5, 0.5).Scale(s, s)
		}
		box.Children(func() {
			if bmp, ready := a.thumbs.Bitmap(g.card.p.Path, g.card.p.ModUnix, a.thumbPixels(), g.card.p.Edit); ready {
				ui.Image(c, bmp).Fit(ui.Cover).Fill()
			}
		})
	}
}

// viewHeader is the heading of the view: where it is, what it holds and what
// can be done with it.
func (a *app) viewHeader(c *ui.Context) {
	p := a.paletteNow()
	eyebrow, title, subtitle := a.scopeInfo()
	ui.Row(c).AlignItems(ui.End).Justify(ui.SpaceBetween).Gap(24).Children(func() {
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Text(c, eyebrow).FontSize(11).Bold().TextColor(p.textSecondary)
			ui.Text(c, title).FontSize(15).Bold().SingleLine()
			ui.Text(c, subtitle).FontSize(12).TextColor(p.textSecondary).SingleLine()
		})
		ui.Row(c).Gap(8).Shrink(0).Children(func() {
			newAlbumBtn := a.actionButton(c, "新建相册", icons.plus)
			if newAlbumBtn.Clicked() {
				a.setModalOrigin(newAlbumBtn, false)
				a.albumName = ""
				a.albumDesc = ""
				a.newAlbumOpen = true
			}
			if (a.lightbox || len(a.photos) > 0) && a.primaryAction(c, "导入照片", icons.importFile).Clicked() {
				a.addFolder()
			}
		})
	})
	ui.Box(c).Height(24)
}

// scopeInfo names the place the library shows.
func (a *app) scopeInfo() (eyebrow, title, subtitle string) {
	n := len(a.photos)
	if a.mode == 1 {
		return "时间轴", "时间轴", fmt.Sprintf("%d 张照片 · 每行一张，最新的在上", n)
	}
	if q := strings.TrimSpace(a.query); q != "" {
		return "搜索", "“" + q + "”", fmt.Sprintf("%d 张匹配照片", n)
	}
	switch {
	case a.nav == "recent":
		return "图库", "最近添加", "过去 30 天进入图库的照片"
	case a.nav == "favorites":
		return "图库", "收藏", "被标记为喜欢的照片"
	case a.nav == "stars":
		return "图库", "星标照片", "打过星的照片"
	case a.nav == "edited":
		return "图库", "已编辑", "经过调整的照片"
	case strings.HasPrefix(a.nav, "album:"):
		if al := a.lib.Album(strings.TrimPrefix(a.nav, "album:")); al != nil {
			sub := al.Description
			if sub == "" {
				sub = fmt.Sprintf("%d 张照片", n)
			}
			return "相册", al.Name, sub
		}
		return "相册", "相册", fmt.Sprintf("%d 张照片", n)
	case strings.HasPrefix(a.nav, "tag:"):
		return "标签", strings.TrimPrefix(a.nav, "tag:"), fmt.Sprintf("%d 张照片", n)
	case strings.HasPrefix(a.nav, "folder:"):
		return "文件夹", filepath.Base(strings.TrimPrefix(a.nav, "folder:")), fmt.Sprintf("%d 张照片", n)
	case strings.HasPrefix(a.nav, "year:"):
		return "年份", strings.TrimPrefix(a.nav, "year:") + " 年", fmt.Sprintf("%d 张照片", n)
	}
	return "图库", "全部照片", fmt.Sprintf("%d 张照片 · 本地资料库", n)
}

// libraryToolbar is the row of filters and arrangements under the heading.
func (a *app) libraryToolbar(c *ui.Context) {
	p := a.paletteNow()
	ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Padding(0, 0, 0, 16).Children(func() {
		filters := []struct{ id, label string }{
			{"all", "全部"}, {"favorite", "收藏"}, {"edited", "已编辑"}, {"rated", "四星以上"},
		}
		filterRow := ui.Row(c).Gap(8).AlignItems(ui.Center).Ref(&a.filterRowRef)
		filterBox := c.Resolve(a.filterRowRef).LayoutBounds()
		filterRow.Children(func() {
			a.filterPill.sync(c, a.filter)
			pillDrawn := a.filterPill.willDraw()
			for _, f := range filters {
				f := f
				b := a.chipPill(c, f.label, a.filter == f.id, pillDrawn)
				a.filterPill.record(f.id, b, filterBox)
				if b.Clicked() {
					a.filter = f.id
					a.viewKey = ""
					a.libScroll.ScrollTo(0, 0, ui.Smooth)
				}
			}
			a.filterPill.draw(c, p.selected, p.accent, 1, 6)
		})
		ui.Box(c).Width(1).Height(20).Background(p.borderSubtle).MarginX(4)
		ui.Spacer(c).Grow(1)

		// The order, the arrangement and the size of the cards.
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			name := sortName(a.set.Sort)
			if ui.Select(c, &name, sortNames).Width(150).Tooltip("照片排序").Changed() {
				a.set.Sort = sortKey(name)
				a.saveSettings()
				a.viewKey = ""
			}
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "排列").FontSize(12).TextColor(p.textSecondary)
				arrangeKey := "grid"
				if a.mode == 1 {
					arrangeKey = "timeline"
				} else if a.layout == 1 {
					arrangeKey = "masonry"
				}
				arrRow := ui.Row(c).Gap(4).AlignItems(ui.Center).Ref(&a.arrangeRowRef)
				arrBox := c.Resolve(a.arrangeRowRef).LayoutBounds()
				arrRow.Children(func() {
					a.arrangePill.sync(c, arrangeKey)
					pillDrawn := a.arrangePill.willDraw()

					gridBtn := a.iconButtonPill(c, icons.grid, "网格排列 (⌘1)", arrangeKey == "grid", pillDrawn)
					a.arrangePill.record("grid", gridBtn, arrBox)
					if gridBtn.Clicked() {
						a.mode, a.layout = 0, 0
						a.saveLayout()
					}
					masonryBtn := a.iconButtonPill(c, icons.masonry, "瀑布流排列 (⌘2)", arrangeKey == "masonry", pillDrawn)
					a.arrangePill.record("masonry", masonryBtn, arrBox)
					if masonryBtn.Clicked() {
						a.mode, a.layout = 0, 1
						a.saveLayout()
					}
					timeBtn := a.iconButtonPill(c, icons.clock, "时间轴列表 (⌘3)", arrangeKey == "timeline", pillDrawn)
					a.arrangePill.record("timeline", timeBtn, arrBox)
					if timeBtn.Clicked() {
						a.mode = 1
					}
					a.arrangePill.draw(c, p.selected, ui.Transparent, 0, 6)
				})
			})
			a.thumbSizeSegmented(c)
		})
		ui.Textf(c, "%d 张", len(a.photos)).FontSize(12).TextColor(p.textSecondary).
			ContentTransition(ui.ContentTransition{Numeric: true})
	})
	ui.Box(c).Height(16)
}

// thumbSizeSegmented renders the small/medium/large segmented control with a sliding capsule.
func (a *app) thumbSizeSegmented(c *ui.Context) {
	p := a.paletteNow()
	labels := []string{"小", "中", "大"}
	seg := ui.SegmentedBase(c, &a.set.ThumbSize, len(labels))
	track := seg.Track.Height(controlCompact).Padding(2).Gap(2).Radius(6).
		Border(1, p.borderSubtle).Background(p.chrome).Tooltip("缩略图尺寸").Ref(&a.thumbSegRef)
	trackBox := c.Resolve(a.thumbSegRef).LayoutBounds()
	if track.Changed() {
		a.saveSettings()
	}
	track.Children(func() {
		activeKey := itoa(a.set.ThumbSize)
		a.thumbSizePill.sync(c, activeKey)
		pillDrawn := a.thumbSizePill.willDraw()
		for i, lbl := range labels {
			on := a.set.ThumbSize == i
			item := seg.Segment(i).Height(controlCompact-4).Padding(0, 8).Radius(4).Center()
			col := p.textSecondary
			if on {
				col = p.textPrimary
				if !pillDrawn {
					item = item.Background(p.selected)
				}
			} else if item.Hovered() {
				item = item.Background(p.hover)
				col = p.textPrimary
			}
			item.Children(func() {
				ui.Text(c, lbl).FontSize(12).TextColor(col)
			})
			a.thumbSizePill.record(itoa(i), item, trackBox)
		}
		a.thumbSizePill.draw(c, p.selected, ui.Transparent, 0, 4)
	})
}

// groupHeading is the date over a group of the grid.
func (a *app) groupHeading(c *ui.Context, hd flowHeader, width float32) {
	p := a.paletteNow()
	ui.Row(c).Absolute().Left(0).Top(hd.y).Width(width).Height(groupHeadHeight).
		AlignItems(ui.End).Children(func() {
		ui.Text(c, hd.label).FontSize(13).Bold().Grow(1)
		ui.Textf(c, "%d 张", hd.count).FontSize(11).TextColor(p.textSecondary)
	})
}

// photoCard draws one photo of the flow: the picture, its name, the heart
// that favors it and the mark that shows it is chosen.
func (a *app) photoCard(c *ui.Context, card flowCard, reflowActive bool, reflowRaw, reflowEased float32) {
	p := a.paletteNow()
	ph := card.p
	chosen := a.sel.Has(ph.Path)
	rad := float32(4)

	box := ui.Box(c).Key(ph.Path).Absolute().Left(card.x).Top(card.y).
		Width(card.w).Height(card.h).Clip()

	if reflowActive {
		from, hadFrom := a.flowReflow.fromCards[ph.Path]
		if reducedMotion(c) {
			if !hadFrom {
				box = box.Opacity(reflowRaw)
			}
			a.flowReflow.curCards[ph.Path] = ui.Rect{X: card.x, Y: card.y, W: card.w, H: card.h}
		} else if hadFrom {
			dx := from.X - card.x
			dy := from.Y - card.y
			sx := from.W / max(card.w, 1)
			sy := from.H / max(card.h, 1)
			crossRow := abs32(dy) > card.h*0.5 && abs32(dx) > card.w*1.2
			var tx, ty float32
			var curSX, curSY float32 = 1, 1
			op := float32(1)
			if crossRow {
				// Exit horizontally past old row edge, then enter horizontally from new row edge (never diagonal).
				if reflowRaw < 0.45 {
					p1 := reflowEase(clamp01f(reflowRaw / 0.45))
					dir := float32(1)
					if dy < 0 {
						dir = -1
					}
					tx = dx + dir*card.w*0.45*p1
					ty = dy
					curSX, curSY = sx, sy
					op = fadeOutEarly(reflowRaw / 0.45)
				} else {
					p2 := reflowEase(clamp01f((reflowRaw - 0.45) / 0.55))
					dir := float32(-1)
					if dy < 0 {
						dir = 1
					}
					tx = dir * card.w * 0.45 * (1 - p2)
					ty = 0
					curSX = lerp32(sx, 1, p2)
					curSY = lerp32(sy, 1, p2)
					op = p2
				}
			} else {
				tx = dx * (1 - reflowEased)
				ty = dy * (1 - reflowEased)
				curSX = lerp32(sx, 1, reflowEased)
				curSY = lerp32(sy, 1, reflowEased)
			}
			box = box.TransformOrigin(0, 0).Translate(tx, ty).Scale(curSX, curSY).Opacity(op)
			a.flowReflow.curCards[ph.Path] = ui.Rect{
				X: card.x + tx,
				Y: card.y + ty,
				W: card.w * curSX,
				H: card.h * curSY,
			}
		} else {
			op := fadeInLate(reflowRaw)
			s := lerp32(0.96, 1, reflowEased)
			box = box.TransformOrigin(0.5, 0.5).Scale(s, s).Opacity(op)
			a.flowReflow.curCards[ph.Path] = ui.Rect{X: card.x, Y: card.y, W: card.w, H: card.h}
		}
	}

	labelH := float32(0)
	if a.set.ShowNames {
		labelH = cardLabelHeight
	}
	// The card keeps its own size: the picture over the name bar, both as tall
	// as the flow laid them out, so a cell never draws over the next.
	box.Children(func() {
		btn := ui.ButtonBase(c).FillWidth().Height(card.h).Padding(0).Gap(0).Radius(rad).Clip()
		border := ui.Transparent
		if chosen {
			border = p.accent
		}
		btn = btn.Background(p.chrome).Border(2, border)
		if btn.Hovered() && !chosen {
			btn = btn.Border(2, p.borderStrong)
		}
		btn = btn.Label(ph.Name)
		btn.Children(func() {
			ui.Column(c).Width(card.w - 4).Height(card.h - 4).Children(func() {
				// The picture, cropped to the card.
				pic := ui.Box(c).FillWidth().Height(card.h - 4 - labelH).Clip().Background(p.imageMat)
				pic.Children(func() {
					if bmp, ready := a.thumbs.Bitmap(ph.Path, ph.ModUnix, a.thumbPixels(), ph.Edit); ready {
						ui.Image(c, bmp).Fit(ui.Cover).FillWidth().Height(card.h - 4 - labelH)
					} else {
						ui.Box(c).Fill().Center().Children(func() {
							glyph(c, icons.image, 20, p.textDisabled)
						})
					}
				})
				a.recordPhotoRect(ph.Path, pic)
				hovered := box.Hovered() || box.FocusWithin()
				if a.set.ShowNames {
					ui.Row(c).Height(cardLabelHeight).Shrink(0).Padding(0, 8).Gap(8).
						AlignItems(ui.Center).Background(p.chrome).Children(func() {
						label := ui.Text(c, ph.Name).FontSize(12).SingleLine().Grow(1)
						if hovered || chosen {
							label.TextColor(p.textPrimary)
						} else {
							label.TextColor(p.textSecondary)
						}
						if !ph.Edit.IsZero() {
							ui.Text(c, "已编辑").FontSize(11).TextColor(p.textDisabled)
						} else if ph.Favorite {
							glyph(c, icons.heartFilled, 12, p.favorite)
						}
					})
				}
			})
		})

		if btn.Clicked() {
			a.choosePhoto(ph.Path, c.Modifiers()&ui.Cmd != 0 || c.Modifiers()&ui.Shift != 0)
		}
		if btn.DoubleClicked() {
			a.sel.Clear()
			a.sel.Add(ph.Path)
			a.current = ph.Path
			a.openViewer(ph.Path)
		}

		// The heart shows on the card that is chosen or under the pointer, and
		// always on one that is a favorite. The whole card counts as under the
		// pointer, so the heart stays while the pointer is on it.
		cardHovered := box.Hovered() || box.FocusWithin()
		showHeart := ph.Favorite || chosen || cardHovered
		if showHeart {
			heartLabel := "收藏这张照片"
			if ph.Favorite {
				heartLabel = "取消收藏"
			}
			heart := ui.ButtonBase(c).Absolute().Top(4).Right(4).Size(26, 26).Radius(4).
				Padding(0).Border(1, p.borderSubtle).Background(p.chrome).
				Label(heartLabel).Tooltip("收藏 (F)")
			if heart.Hovered() {
				heart = heart.Background(p.hover)
			}
			ic := icons.heart
			col := p.textSecondary
			if ph.Favorite {
				ic, col = icons.heartFilled, p.favorite
			}
			heart.Children(func() { glyph(c, ic, 14, col) })
			if heart.Clicked() {
				ph.Favorite = !ph.Favorite
				a.save()
				a.viewKey = ""
				if ph.Favorite {
					a.celebrate(c, heart, box.Bounds())
				}
			}
		}

		// The mark of a chosen photo. It is a check box: a click adds the
		// photo to the choice or takes it out, and leaves the others chosen,
		// which is what choosing several photos is for.
		if chosen || cardHovered {
			label := "选择这张照片"
			if chosen {
				label = "取消选择"
			}
			mark := ui.ButtonBase(c).Absolute().Top(4).Left(4).Size(20, 20).Radius(4).
				Padding(0).Label(label).Tooltip(label).
				Border(1, p.borderStrong).Background(p.chrome)
			if chosen {
				mark = mark.Border(1, p.accent).Background(p.accent)
			} else if mark.Hovered() {
				mark = mark.Border(1, p.accent).Background(p.hover)
			}
			mark.Children(func() {
				if chosen {
					glyph(c, icons.check, 13, p.accentContrast)
				}
			})
			if mark.Clicked() {
				if a.sel.Has(ph.Path) {
					a.sel.Remove(ph.Path)
				} else {
					a.sel.Add(ph.Path)
				}
				a.current = ph.Path
				a.viewKey = ""
			}
		}
	})

	box.ContextMenu(func(m *ui.Menu) {
		if m.Item("全屏查看").Chosen() {
			a.sel.Clear()
			a.sel.Add(ph.Path)
			a.openViewer(ph.Path)
		}
		if m.Item("查看详情（带信息面板）").Chosen() {
			a.openPhoto(ph.Path)
		}
		m.Separator()
		if m.Item("收藏").Checked(ph.Favorite).Chosen() {
			ph.Favorite = !ph.Favorite
			a.save()
			a.viewKey = ""
		}
		for n := 1; n <= 5; n++ {
			if m.Item(starString(n)).Checked(ph.Stars == n).Chosen() {
				ph.Stars = n
				a.save()
			}
		}
		if m.Item("清除星标").Checked(ph.Stars == 0).Chosen() {
			ph.Stars = 0
			a.save()
		}
		m.Separator()
		if m.Item("在 Finder 中显示").Chosen() {
			revealInFinder(ph.Path)
		}
		if m.Item("移出库…").Chosen() {
			a.sel.Clear()
			a.sel.Add(ph.Path)
			a.forgetSelected()
		}
	})
}

// favoriteLabel is what the heart's tooltip says.
func favoriteLabel(on bool) string {
	if on {
		return "取消收藏"
	}
	return "收藏"
}

// choosePhoto chooses a photo of the grid, adding it to the choice when a
// modifier is held.
func (a *app) choosePhoto(path string, additive bool) {
	if additive {
		if a.sel.Has(path) {
			a.sel.Remove(path)
		} else {
			a.sel.Add(path)
		}
	} else {
		a.sel.Clear()
		a.sel.Add(path)
	}
	a.current = path
}

// emptyLibrary is what the library shows when nothing matches.
func (a *app) emptyLibrary(c *ui.Context) {
	p := a.paletteNow()
	searching := strings.TrimSpace(a.query) != ""
	filtered := a.filter != "all"
	heading := "这里还没有照片"
	body := "导入一个文件夹开始 · 支持 JPEG、PNG、GIF、BMP、WebP"
	switch {
	case searching:
		heading = "这里还没有照片"
		body = "没有找到匹配的照片。试试更短的关键词，或清除搜索。"
	case filtered:
		heading = "这里还没有照片"
		body = "这个筛选下还没有照片。清除筛选可以查看全部。"
	case a.nav == "favorites":
		body = "在照片上按 F，或点缩略图上的心形，就能收藏它。"
	case strings.HasPrefix(a.nav, "album:"):
		body = "选中照片后，把相册加入所选，或把照片拖进相册。"
	}
	ui.Column(c).Width(520).MaxWidthPercent(100).Center().Padding(32).Gap(8).
		Border(1, p.borderStrong).Radius(10).Children(func() {
		ui.Box(c).Size(48, 48).Radius(10).Border(1, p.borderSubtle).Background(p.chrome).
			Center().Children(func() { glyph(c, icons.image, 22, p.textSecondary) })
		ui.Text(c, heading).FontSize(15).Bold()
		ui.Text(c, body).FontSize(13).TextColor(p.textSecondary).TextAlign(ui.Center).Wrap()
		ui.Box(c).Height(8)
		if ui.PrimaryButton(c, "导入文件夹").Clicked() {
			a.addFolder()
		}
	})
}

// dateRail is the slider on the right edge that reads the flow by date. The
// handle can be dragged, a tick jumps to its day, and the wheel over the rail
// scrolls the flow. The handle's centre stays on the tick of the current
// scroll position, so the two never move in different directions.
func (a *app) dateRail(c *ui.Context, groups []railGroup, winH float32, flowKey string) {
	p := a.paletteNow()
	railH := winH * 0.56
	if railH > 520 {
		railH = 520
	}
	if railH < 240 {
		railH = 240
	}
	const thumbH float32 = 28

	// Where the flow starts inside what scrolls, from the last frame's boxes.
	scrollBox := c.Resolve(a.scrollRef).Bounds()
	flowBox := c.Resolve(a.flowRef).Bounds()
	if scrollBox.H <= 0 || flowBox.H <= 0 {
		// The first frame has no bounds yet: keep the rail's room, draw it
		// once the boxes are known.
		ui.Spacer(c).Width(24).Shrink(0)
		return
	}
	flowTop := flowBox.Y - scrollBox.Y + a.libScroll.Y
	maxScroll := a.libScroll.MaxY
	if maxScroll < 1 {
		maxScroll = 1
	}
	travel := railH - 8
	scrollY := clamp(float64(a.libScroll.Y), 0, float64(maxScroll))

	// The y of a day inside the content, as the scroll offset that shows it.
	topOf := func(groupY float32) float32 {
		return clamp32((flowTop+groupY)/maxScroll, 0, 1) * travel
	}

	// Tick positions only change with the layout and the window, not with the
	// scroll: build them once per geometry instead of once per frame.
	key := fmt.Sprintf("%s|%d|%d|%d|%d", flowKey,
		int(flowTop), int(maxScroll), int(railH), len(groups))
	if a.railCache == nil || a.railCache.key != key {
		tops := make([]float32, len(groups))
		gap := clamp32(travel/float32(max(len(groups)-1, 1)), 2, 8)
		for i := range groups {
			tops[i] = 4 + topOf(groups[i].y)
			if i > 0 && tops[i] < tops[i-1]+gap {
				tops[i] = tops[i-1] + gap
			}
		}
		if last := tops[len(tops)-1]; last > railH-4 {
			k := travel / (last - 4)
			for i := range tops {
				tops[i] = 4 + (tops[i]-4)*k
			}
		}
		a.railCache = &railCache{key: key, tops: tops, travel: travel}
	}
	tops := a.railCache.tops

	// The active date is found by a binary search over the days, and the handle
	// is centred on the same fraction of the track as the active tick.
	target := float32(scrollY) + 8 - flowTop
	active := sort.Search(len(groups), func(i int) bool { return groups[i].y > target }) - 1
	if active < 0 {
		active = 0
	}
	frac := clamp32(float32(scrollY)/maxScroll, 0, 1)
	thumbTop := clamp32(frac*travel-thumbH/2, 0, railH-thumbH)

	nearest := func(y float32) int {
		i := sort.Search(len(tops), func(i int) bool { return tops[i] >= y })
		if i <= 0 {
			return 0
		}
		if i >= len(tops) {
			return len(tops) - 1
		}
		if y-tops[i-1] <= tops[i]-y {
			return i - 1
		}
		return i
	}
	setScroll := func(y float32) {
		// Set the offset directly: a zero-duration ScrollTo does not move the
		// container, and a smooth one would fight the drag.
		a.libScroll.Y = clamp32(y, 0, maxScroll)
	}

	ui.Column(c).Width(24).Shrink(0).Justify(ui.Center).Children(func() {
		rail := ui.Box(c).Width(24).Height(railH).
			Label("时间轴").Description("按日期跳到照片，或拖动手柄")
		hovered := -1
		if rail.Hovered() || rail.FocusWithin() {
			if _, y, ok := rail.PointerPosition(); ok {
				hovered = nearest(y)
			}
		}
		rail = rail.HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputPointerDown:
				if ev.Button != 0 {
					return false
				}
				// Pressing the handle starts a drag; it must not jump to a tick.
				if ev.Y >= thumbTop && ev.Y <= thumbTop+thumbH {
					a.railDrag = true
					a.railGrabY = ev.Y - (thumbTop + thumbH/2)
					return true
				}
				i := nearest(ev.Y)
				setScroll(flowTop + groups[i].y)
				return true
			case ui.InputPointerMove:
				if !a.railDrag {
					return false
				}
				// The handle stays under the pointer: down the rail means down
				// the content, in the same direction as the wheel.
				f := clamp32((ev.Y-a.railGrabY)/travel, 0, 1)
				setScroll(f * maxScroll)
				return true
			case ui.InputPointerUp:
				if !a.railDrag {
					return false
				}
				a.railDrag = false
				return true
			case ui.InputScroll:
				if math.Abs(float64(ev.DY)) < 0.01 {
					return false
				}
				setScroll(a.libScroll.Y + ev.DY*6)
				return true
			}
			return false
		})
		rail.Children(func() {
			ui.Box(c).Absolute().Left(11).Top(4).Width(2).Height(railH - 8).
				Background(p.railTrack)
			for i := range groups {
				isActive := i == active
				w, h := float32(8), float32(1)
				col := p.railTick
				if isActive {
					w, h, col = 14, 2, p.accent
				}
				ui.Box(c).Absolute().Left(12-w/2).Top(tops[i]).Size(w, h).Background(col)
				if i == hovered {
					ui.Box(c).Absolute().Left(2).Top(tops[i]-1).Size(20, 2).Background(p.textPrimary)
				}
			}
			// The handle is drawn last, over the date it sits on.
			thumb := ui.Box(c).Absolute().Left(4).Top(thumbTop).Size(16, thumbH).Radius(8).
				Border(1, p.railBorder).Background(p.railThumb).
				Label("滚动手柄").Description("拖动以滚动照片")
			if a.railDrag {
				thumb.Border(2, p.accent)
			}
		})
		// Resting on the rail names the date under the pointer.
		ui.TooltipBase(c, rail, func(tip ui.Element) {
			i := active
			if _, y, ok := rail.PointerPosition(); ok {
				i = nearest(y)
			}
			tip.AttachTo(rail, ui.AnchorStart, ui.AnchorEnd).MarginEnd(8)
			tip.Height(28).Padding(0, 10).AlignItems(ui.Center).Radius(6).
				Border(1, p.railBorder).Background(p.chrome)
			tip.Children(func() {
				ui.Text(c, groups[i].label).FontSize(12).Bold().SingleLine()
			})
		})
	})
}

// clamp32 keeps v within lo..hi.
func clamp32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// timelineView is the one-column timeline, newest first, with the month over
// the first photo of each month. Only the rows in sight are built: a spacer
// gives the scroll container its full height.
func (a *app) timelineView(c *ui.Context) {
	p := a.paletteNow()
	n := len(a.photos)
	if n == 0 {
		a.emptyLibrary(c)
		return
	}
	const rowH float32 = 64
	const rowStep float32 = rowH + 8
	rowsH := float32(n)*rowStep - 8
	winW, _ := c.Size()
	contentW := winW - sidebarWidth - 1
	if a.inspectorOpen {
		contentW -= inspectorWidth + 1
	}
	if contentW < 200 {
		contentW = 200
	}
	rowsW := contentW - flowPaddingX*2

	// The rows box's committed position tells us which part of the timeline is
	// on screen, whatever the height of the header above it is.
	rowsBox := c.Resolve(a.timelineRef).Bounds()
	scrollBox := c.Resolve(a.timelineScrollRef).Bounds()
	top, bottom := float32(0), float32(900)
	if rowsBox.H > 0 && scrollBox.H > 0 {
		top = clamp32(scrollBox.Y-rowsBox.Y, 0, rowsH)
		bottom = top + scrollBox.H
	}
	first := int(top/rowStep) - 1
	if first < 0 {
		first = 0
	}
	last := int(bottom/rowStep) + 2
	if last > n {
		last = n
	}

	ui.Column(c).Grow(1).Background(p.stage).Children(func() {
		ui.Scroll(c).Grow(1).TrackScroll(&a.timelineScroll).Ref(&a.timelineScrollRef).Children(func() {
			ui.Column(c).Padding(24, flowPaddingX).Gap(8).Children(func() {
				a.viewHeader(c)
				ui.Box(c).Width(rowsW).Height(rowsH).Ref(&a.timelineRef).Children(func() {
					for i := first; i < last; i++ {
						ph := a.photos[i]
						startOfMonth := i == 0 || monthLabel(a.photos[i-1]) != monthLabel(ph)
						row := ui.ButtonBase(c).Absolute().Left(0).Top(float32(i)*rowStep).
							Width(rowsW).Height(rowH).Padding(8, 12).Gap(12).Radius(6).
							AlignItems(ui.Center).Label(ph.Name)
						if a.sel.Has(ph.Path) {
							row = row.Background(p.selected)
						} else if row.Hovered() {
							row = row.Background(p.hover)
						}
						row.Children(func() {
							if startOfMonth {
								ui.Text(c, monthLabel(ph)).FontSize(13).Bold().Width(96)
							} else {
								ui.Spacer(c).Width(96)
							}
							var thumb ui.Element
							if bmp, ready := a.thumbs.Bitmap(ph.Path, ph.ModUnix, 160, ph.Edit); ready {
								thumb = ui.Image(c, bmp).Size(56, 56).Fit(ui.Cover).Radius(4)
							} else {
								thumb = ui.Box(c).Size(56, 56).Radius(4).Background(p.imageMat)
							}
							a.recordPhotoRect(ph.Path, thumb)
							ui.Column(c).Gap(2).Grow(1).Children(func() {
								ui.Text(c, ph.Name).FontSize(13).SingleLine()
								sub := ph.Taken().Format("2006-01-02 15:04")
								if len(ph.Tags) > 0 {
									sub += " · " + strings.Join(ph.Tags, ", ")
								}
								ui.Text(c, sub).FontSize(11).TextColor(p.textSecondary).SingleLine()
							})
							if ph.Favorite {
								glyph(c, icons.heartFilled, 14, p.favorite)
							}
							if ph.Stars > 0 {
								ui.Row(c).Gap(1).Children(func() {
									for s := 0; s < ph.Stars; s++ {
										glyph(c, icons.starFilled, 11, p.rating)
									}
								})
							}
						})
						if row.Clicked() {
							a.choosePhoto(ph.Path, false)
						}
						if row.DoubleClicked() {
							a.sel.Clear()
							a.sel.Add(ph.Path)
							a.current = ph.Path
							a.openViewer(ph.Path)
						}
					}
				})
			})
		})
	})
}
