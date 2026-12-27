package main

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	cardLabelHeight float32 = 28
	cardGap         float32 = 8
	groupHeadHeight float32 = 26
	flowPaddingX    float32 = 24
)

type flowCard struct {
	p      *Photo
	x, y   float32
	w, h   float32
	imageH float32
}

type flowHeader struct {
	label string
	count int
	y     float32
}

type railGroup struct {
	label string
	count int
	y     float32
}

type flowModel struct {
	width, height float32
	cards         []flowCard
	byPath        map[string]flowCard
	headers       []flowHeader
	groups        []railGroup
	order         []int
	maxH          float32
}

type flowCache struct {
	key   string
	model flowModel
}

type railCache struct {
	key    string
	tops   []float32
	travel float32
}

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

func (m *flowModel) indexCards() {
	m.order = make([]int, len(m.cards))
	m.byPath = make(map[string]flowCard, len(m.cards))
	for i := range m.cards {
		m.order[i] = i
		m.byPath[m.cards[i].p.Path] = m.cards[i]
		if m.cards[i].h > m.maxH {
			m.maxH = m.cards[i].h
		}
	}
	sort.Slice(m.order, func(i, j int) bool {
		return m.cards[m.order[i]].y < m.cards[m.order[j]].y
	})
}

func (m *flowModel) firstVisible(top float32) int {
	return sort.Search(len(m.order), func(i int) bool {
		return m.cards[m.order[i]].y >= top-m.maxH
	})
}

func (m *flowModel) firstHeader(top float32) int {
	return sort.Search(len(m.headers), func(i int) bool {
		return m.headers[i].y+groupHeadHeight >= top
	})
}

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

func (a *app) flowFor(innerW, target float32, layout int, showNames bool) *flowModel {
	key := fmt.Sprintf("%d|%d|%d|%t|%d", a.photoRev, layout, int(innerW), showNames, int(target))
	if a.flowCache != nil && a.flowCache.key == key {
		return &a.flowCache.model
	}
	m := computeFlow(a.photos, innerW, layout == 1, target, showNames)
	a.flowCache = &flowCache{key: key, model: m}
	return &a.flowCache.model
}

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

func thumbTargetFor(sz int) float32 {
	switch sz {
	case 0:
		return 140
	case 2:
		return 228
	}
	return 180
}

type reflowSig struct {
	photosRev uint64
	layout    int
	sort      string
	filter    string
	query     string
	thumbSize int
	showNames bool
}

// peekReflowSig reads what decides a reflow without subscribing to it.
func (a *app) peekReflowSig() reflowSig {
	return reflowSig{
		photosRev: a.photosRev.Peek(),
		layout:    a.layout.Peek(),
		sort:      a.sortOrder.Peek(),
		filter:    a.filter.Peek(),
		query:     a.query.Peek(),
		thumbSize: a.thumbSize.Peek(),
		showNames: a.showNames.Peek(),
	}
}

// deferFlowWork reports whether a FLIP reflow is running or about to start in
// this reactive flush, so memos evaluated before the reflow Watch do not
// queue thumbnail decodes or overwrite the pre-reflow geometry snapshot.
func (a *app) deferFlowWork() bool {
	if a.switching || a.reflowOn.Get() {
		return true
	}
	return a.hasRendered && !instantMotion() && a.flowReflow.shown.ok && a.peekReflowSig() != a.flowReflow.shown.sig
}

// libScrollY is where the library is scrolled or, while an instant ScrollTo
// waits for the next layout, where it is going: a switch that jumps to the top
// mounts the cards it shows there, not those of the place it leaves, and
// its FLIP starts from what was on screen.
func (a *app) libScrollY() float32 {
	y := a.libScroll.Y()
	if !a.libScroll.Scrolling() {
		if _, ty, ok := a.libScroll.Target(); ok {
			return ty
		}
	}
	return y
}

// setReflowOn mirrors flowReflow.active in a signal, so that what defers
// work during a reflow (thumbnail decodes, prefetch, geometry snapshots)
// runs again as it ends.
func (a *app) setReflowOn(on bool) {
	if a.reflowOn.Peek() != on {
		a.reflowOn.Set(on)
	}
}

// endFlowReflow settles the reflow: the cards ask for the thumbnails they
// deferred, and thumbnails that arrived meanwhile show.
func (a *app) endFlowReflow() {
	a.flowReflow.active = false
	a.flowReflow.exiting = nil
	a.thumbs.SetAnimating(false)
	a.setReflowOn(false)
	if a.thumbsHeld {
		a.thumbsHeld = false
		a.thumbRev.Update(func(n uint64) uint64 { return n + 1 })
	}
}

// libraryView is the photo library: the view's heading, the filters, and the
// photos in the arrangement chosen.
func (a *app) libraryView() {
	c := ui.Current()
	size := c.Size()

	innerWMemo := ui.NewMemo(func() float32 {
		winW := size.Get().Width
		contentW := winW - sidebarWidth - 1
		if a.inspectorOpen.Get() && winW >= 1000 {
			contentW -= inspectorWidth + 1
		}
		if contentW < 200 {
			contentW = 200
		}
		innerW := contentW - flowPaddingX*2
		if a.layout.Get() == 1 {
			innerW -= 24
		}
		return innerW
	})

	modelMemo := ui.NewMemoFunc(func() *flowModel {
		_ = a.photosRev.Get()
		layout := a.layout.Get()
		showNames := a.showNames.Get()
		target := thumbTargetFor(a.thumbSize.Get())
		innerW := innerWMemo.Get()
		return a.flowFor(innerW, target, layout, showNames)
	}, func(x, y *flowModel) bool { return x == y })

	// Detect layout/sort/filter/search/thumbSize changes to trigger FLIP reflow
	// (window resize alone is ignored — static exemption).
	ui.Watch(func() reflowSig {
		return reflowSig{
			photosRev: a.photosRev.Get(),
			layout:    a.layout.Get(),
			sort:      a.sortOrder.Get(),
			filter:    a.filter.Get(),
			query:     a.query.Get(),
			thumbSize: a.thumbSize.Get(),
			showNames: a.showNames.Get(),
		}
	}, func(sig, prev reflowSig) {
		if prev == (reflowSig{}) {
			a.flowReflow.prevInnerW = int(innerWMemo.Peek())
			a.flowReflow.prevThumbSize = sig.thumbSize
			return
		}
		if a.switching {
			return
		}
		a.startFlowReflow(modelMemo.Peek(), prev, innerWMemo.Peek(), a.libScrollY(), size.Peek().Height, sig.thumbSize)
	})

	// Keep railDrag off when switching back to grid.
	ui.Watch(a.layout.Get, func(l, _ int) {
		if l != 1 {
			a.railDrag.Set(false)
		}
	})

	// Visible viewport window of paths and headers.
	visiblePathsMemo := ui.NewMemoFunc(func() []string {
		model := modelMemo.Get()
		scrollY := a.libScrollY()
		winH := size.Get().Height
		top, bottom := scrollY-200, scrollY+winH
		reflowing := a.deferFlowWork()
		if !reflowing {
			a.prefetchFlow(model, top, bottom)
		}
		out := make([]string, 0, 64)
		var shown map[string]ui.Rect
		if !reflowing {
			shown = make(map[string]ui.Rect, 64)
		}
		for k := model.firstVisible(top); k < len(model.order); k++ {
			card := model.cards[model.order[k]]
			if card.y > bottom {
				break
			}
			if card.y+card.h < top {
				continue
			}
			out = append(out, card.p.Path)
			if shown != nil {
				shown[card.p.Path] = ui.Rect{X: card.x, Y: card.y, W: card.w, H: card.h}
			}
		}
		if !reflowing {
			a.flowReflow.remember(flowSnapshot{sig: a.peekReflowSig(), cards: shown, scrollY: scrollY, ok: true})
		}
		return out
	}, func(x, y []string) bool {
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

	visibleHeadersMemo := ui.NewMemoFunc(func() []flowHeader {
		if a.layout.Get() != 0 {
			return nil
		}
		model := modelMemo.Get()
		scrollY := a.libScrollY()
		winH := size.Get().Height
		top, bottom := scrollY-200, scrollY+winH
		var out []flowHeader
		for i := model.firstHeader(top); i < len(model.headers); i++ {
			hd := model.headers[i]
			if hd.y > bottom {
				break
			}
			out = append(out, hd)
		}
		return out
	}, nil)

	ui.Column().Style(s.Grow(1), s.Background(tok.stage)).Children(func() {
		ui.Row().Style(s.Grow(1), s.Align(s.Stretch)).Children(func() {
			ui.ScrollView().Style(s.Grow(1)).TrackScroll(a.libScroll).Ref(&a.scrollEl).Children(func() {
				ui.Column().Style(s.Padding(24, flowPaddingX)).Children(func() {
					a.viewHeader()
					a.libraryToolbar()
					ui.Show(func() bool {
						_ = a.photosRev.Get()
						return len(a.photos) == 0
					}, func() {
						a.emptyLibrary()
					}, func() {
						ui.Box().Style(
							s.Width(func() s.Length { return s.Px(modelMemo.Get().width) }),
							s.Height(func() s.Length { return s.Px(modelMemo.Get().height) }),
						).Ref(&a.flowEl).Children(func() {
							ui.For(visibleHeadersMemo, func(hd flowHeader) string { return hd.label }, func(hd flowHeader) {
								a.groupHeading(hd, modelMemo)
							})
							a.reflowGhostsLayer()
							ui.For(visiblePathsMemo, func(path string) string { return path }, func(path string) {
								a.photoCard(path, modelMemo)
							})
						})
					})
				})
			})
			ui.Show(func() bool {
				return a.layout.Get() == 1 && len(modelMemo.Get().groups) > 1
			}, func() {
				a.dateRail(modelMemo)
			})
		})
	})
}

// startFlowReflow captures the previous card geometry and starts a FLIP
// transition. prev is what decided the arrangement that was on screen.
func (a *app) startFlowReflow(model *flowModel, prev reflowSig, innerW, scrollY, winH float32, thumbSize int) {
	c := ui.Current()
	rf := &a.flowReflow
	rf.sizeChange = thumbSize != rf.prevThumbSize
	if rf.sizeChange {
		a.thumbs.SetLimitFor(a.thumbPixels())
	}
	rf.prevInnerW = int(innerW)
	rf.prevThumbSize = thumbSize
	kb := rf.nextKeyboard
	rf.nextKeyboard = false

	// The cards as they were on screen: the visible window may already have
	// laid out the new arrangement in this flush, before this Watch ran.
	snap := rf.shown
	if snap.sig != prev && rf.before.ok && rf.before.sig == prev {
		snap = rf.before
	}
	if !a.hasRendered || instantMotion() || len(snap.cards) == 0 {
		a.endFlowReflow()
		return
	}
	// FLIP in screen space: a switch that also scrolls (to the top, as a
	// new place does) moves each card from where it was seen.
	from := make(map[string]ui.Rect, len(snap.cards))
	shift := scrollY - snap.scrollY
	for k, v := range snap.cards {
		v.Y += shift
		from[k] = v
	}
	if rf.active {
		shift := scrollY - rf.scrollY
		for k, v := range rf.curCards {
			v.Y += shift
			from[k] = v
		}
	}
	rf.fromCards = from
	rf.scrollY = scrollY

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
		// Off screen, a ghost would only cost a mount.
		if r.Y+r.H < scrollY || r.Y > scrollY+winH {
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
	if c != nil {
		rf.startedAt = c.Now()
	} else {
		rf.startedAt = time.Now()
	}
	rf.duration = durReflowMouse
	if kb {
		rf.duration = durReflowKey
	}
	rf.raw, rf.eased = 0, 0
	rf.active = true
	a.thumbs.SetAnimating(true)
	a.setReflowOn(true)
	a.kickAnim()
}

// cardFlip is how a card shows in a frame of a reflow: moved by tx, ty
// from its slot, laid out at w×h, at opacity op.
type cardFlip struct {
	tx, ty, w, h, op float32
}

// cardFlipOf computes the card's FLIP frame and records where it shows,
// for a reflow that interrupts this one.
func (a *app) cardFlipOf(path string, card flowCard) cardFlip {
	rf := &a.flowReflow
	f := cardFlip{w: card.w, h: card.h, op: 1}
	if !rf.active {
		return f
	}
	slot := ui.Rect{X: card.x, Y: card.y, W: card.w, H: card.h}
	from, hadFrom := rf.fromCards[path]
	if reducedMotion() {
		if !hadFrom {
			f.op = rf.raw
		}
		rf.curCards[path] = slot
		return f
	}
	if !hadFrom {
		// A card arriving fades in late, rising a little into its slot.
		f.op = fadeInLate(rf.raw)
		f.ty = 8 * (1 - rf.eased)
		rf.curCards[path] = slot
		return f
	}
	dx := from.X - card.x
	dy := from.Y - card.y
	crossRow := !rf.sizeChange && abs32(dy) > card.h*0.5 && abs32(dx) > card.w*1.2
	if crossRow {
		if rf.raw < 0.45 {
			p1 := reflowEase(clamp01f(rf.raw / 0.45))
			dir := float32(1)
			if dy < 0 {
				dir = -1
			}
			f.tx = dx + dir*card.w*0.45*p1
			f.ty = dy
			f.w, f.h = from.W, from.H
			f.op = fadeOutEarly(rf.raw / 0.45)
		} else {
			p2 := reflowEase(clamp01f((rf.raw - 0.45) / 0.55))
			dir := float32(-1)
			if dy < 0 {
				dir = 1
			}
			f.tx = dir * card.w * 0.45 * (1 - p2)
			f.w = lerp32(from.W, card.w, p2)
			f.h = lerp32(from.H, card.h, p2)
			f.op = p2
		}
	} else {
		e := rf.eased
		f.tx = dx * (1 - e)
		f.ty = dy * (1 - e)
		f.w = lerp32(from.W, card.w, e)
		f.h = lerp32(from.H, card.h, e)
	}
	rf.curCards[path] = ui.Rect{X: card.x + f.tx, Y: card.y + f.ty, W: f.w, H: f.h}
	return f
}

// reflowGhostsLayer fades out cards that left the visible viewport during
// filtering or reflow. Each ghost is a single leaf element (no parent fill
// under a child image), so MyGo fades it flat in the main GPU pass without
// allocating offscreen group-opacity render textures.
func (a *app) reflowGhostsLayer() {
	ui.Show(func() bool {
		_ = a.animTick.Get()
		return a.flowReflow.active && len(a.flowReflow.exiting) > 0
	}, func() {
		labelH := cardLabelHeight
		if !a.showNames.Peek() {
			labelH = 0
		}
		ghostOpacity := func() float32 {
			_ = a.animTick.Get()
			if reducedMotion() {
				return 1 - a.flowReflow.raw
			}
			return fadeOutEarly(a.flowReflow.raw)
		}
		ghosts := append([]reflowGhost(nil), a.flowReflow.exiting...)
		for _, g := range ghosts {
			g := g
			imgH := g.from.H - labelH
			if imgH <= 4 {
				imgH = g.from.H
			}
			// What is in memory only: a ghost never queues a decode.
			if bmp, ready := a.thumbs.BitmapMode(g.card.p.Path, g.card.p.ModUnix, a.thumbPixels(), g.card.p.Edit, true); ready {
				ui.Image(bmp).Fit(ui.Cover).Style(
					s.Position(s.Absolute),
					s.Left(g.from.X), s.Top(g.from.Y), s.Width(g.from.W), s.Height(imgH),
					s.Radius(4),
					ui.LiveOpacity(ghostOpacity),
				).IgnoreInput(true).AccessHidden(true)
			} else {
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Left(g.from.X), s.Top(g.from.Y), s.Width(g.from.W), s.Height(imgH),
					s.Radius(4), s.Background(tok.imageMat),
					ui.LiveOpacity(ghostOpacity),
				).IgnoreInput(true).AccessHidden(true)
			}
		}
	})
}

// viewHeader is the heading of the view: where it is, what it holds and what
// can be done with it.
func (a *app) viewHeader() {
	scopeMemo := ui.NewMemo(func() [3]string {
		_ = a.photosRev.Get()
		_ = a.libRev.Get()
		eb, t, sub := a.scopeInfo(a.nav.Get(), a.query.Get())
		return [3]string{eb, t, sub}
	})
	ui.Row().Style(s.Align(s.End), s.Justify(s.SpaceBetween), s.Gap(24)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
			ui.Text(func() string { return scopeMemo.Get()[0] }).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(tok.textSecondary))
			ui.Text(func() string { return scopeMemo.Get()[1] }).Style(s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(func() string { return scopeMemo.Get()[2] }).Style(s.FontSize(12), s.TextColor(tok.textSecondary), s.SingleLine(true))
		})
		ui.Row().Style(s.Gap(8), s.NoShrink(true)).Children(func() {
			newAlbumBtn := a.actionButton("新建相册", icons.plus)
			newAlbumBtn.OnClick(func() {
				a.setModalOrigin(newAlbumBtn, false)
				a.albumName.Set("")
				a.albumDesc.Set("")
				a.newAlbumOpen.Set(true)
			})
			ui.Show(func() bool {
				_ = a.photosRev.Get()
				return a.lightbox.Get() || len(a.photos) > 0
			}, func() {
				a.primaryAction("导入照片", icons.importFile).OnClick(func() {
					a.addFolder()
				})
			})
		})
	})
	ui.Box().Style(s.Height(24))
}

func (a *app) scopeInfo(nav, query string) (eyebrow, title, subtitle string) {
	n := len(a.photos)
	if q := strings.TrimSpace(query); q != "" {
		return "搜索", "“" + q + "”", fmt.Sprintf("%d 张匹配照片", n)
	}
	switch {
	case nav == "recent":
		return "图库", "最近添加", "过去 30 天进入图库的照片"
	case nav == "favorites":
		return "图库", "收藏", "被标记为喜欢的照片"
	case nav == "stars":
		return "图库", "星标照片", "打过星的照片"
	case nav == "edited":
		return "图库", "已编辑", "经过调整的照片"
	case strings.HasPrefix(nav, "album:"):
		if al := a.lib.Album(strings.TrimPrefix(nav, "album:")); al != nil {
			sub := al.Description
			if sub == "" {
				sub = fmt.Sprintf("%d 张照片", n)
			}
			return "相册", al.Name, sub
		}
		return "相册", "相册", fmt.Sprintf("%d 张照片", n)
	case strings.HasPrefix(nav, "tag:"):
		return "标签", strings.TrimPrefix(nav, "tag:"), fmt.Sprintf("%d 张照片", n)
	case strings.HasPrefix(nav, "folder:"):
		return "文件夹", filepath.Base(strings.TrimPrefix(nav, "folder:")), fmt.Sprintf("%d 张照片", n)
	case strings.HasPrefix(nav, "year:"):
		return "年份", strings.TrimPrefix(nav, "year:") + " 年", fmt.Sprintf("%d 张照片", n)
	}
	return "图库", "全部照片", fmt.Sprintf("%d 张照片 · 本地资料库", n)
}

// libraryToolbar is the row of filters and arrangements under the heading.
func (a *app) libraryToolbar() {
	ui.Row().Style(s.Wrap(true), s.Gap(8), s.Align(s.Center), s.Padding(0, 0, 0, 16)).Children(func() {
		filters := []struct{ id, label string }{
			{"all", "全部"}, {"favorite", "收藏"}, {"edited", "已编辑"}, {"rated", "四星以上"},
		}
		filterRow := ui.Row().Style(s.Gap(8), s.Align(s.Center))
		a.filterPill.setContainer(filterRow)
		ui.Watch(a.filter.Get, func(f, _ string) {
			a.filterPill.sync(f, a.kickAnim)
		})
		filterPillDrawn := func() bool {
			_ = a.animTick.Get()
			return a.filterPill.willDraw()
		}
		filterRow.Children(func() {
			for _, f := range filters {
				f := f
				b := a.chipPill(f.label, func() bool { return a.filter.Get() == f.id }, filterPillDrawn)
				a.filterPill.register(f.id, b)
				b.OnClick(func() {
					if a.filter.Peek() == f.id {
						a.libScroll.ScrollTo(0, 0)
						return
					}
					a.switching = true
					a.libScroll.ScrollTo(0, 0)
					a.switching = false
					a.filter.Set(f.id)
				})
			}
			a.filterPill.view(a.animTick, tok.selected, tok.accent, 1, 6)
		})

		ui.Box().Style(s.Width(1), s.Height(20), s.Background(tok.borderSubtle), s.Margin(0, 4, 0, 4))
		ui.Spacer().Style(s.Grow(1))

		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Select(a.sortOrder, sortNames).Style(s.Width(150)).Tooltip("照片排序")
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.Text("排列").Style(s.FontSize(12), s.TextColor(tok.textSecondary))
				arrangeKey := func() string {
					if a.layout.Get() == 1 {
						return "masonry"
					}
					return "grid"
				}
				arrRow := ui.Row().Style(s.Gap(4), s.Align(s.Center))
				a.arrangePill.setContainer(arrRow)
				ui.Watch(arrangeKey, func(k, _ string) {
					a.arrangePill.sync(k, a.kickAnim)
				})
				arrPillDrawn := func() bool {
					_ = a.animTick.Get()
					return a.arrangePill.willDraw()
				}
				arrRow.Children(func() {
					gridBtn := a.iconButtonPill(icons.grid, "网格排列 (⌘1)", func() bool { return arrangeKey() == "grid" }, arrPillDrawn)
					a.arrangePill.register("grid", gridBtn)
					gridBtn.OnClick(func() {
						a.mode.Set(0)
						a.layout.Set(0)
						a.saveLayout()
					})
					masonryBtn := a.iconButtonPill(icons.masonry, "瀑布流排列 (⌘2)", func() bool { return arrangeKey() == "masonry" }, arrPillDrawn)
					a.arrangePill.register("masonry", masonryBtn)
					masonryBtn.OnClick(func() {
						a.mode.Set(0)
						a.layout.Set(1)
						a.saveLayout()
					})
					a.arrangePill.view(a.animTick, tok.selected, s.Transparent, 0, 6)
				})
			})
			a.thumbSizeSegmented()
		})
		ui.Text(func() string {
			_ = a.photosRev.Get()
			return fmt.Sprintf("%d 张", len(a.photos))
		}).Style(s.FontSize(12), s.TextColor(tok.textSecondary)).
			ContentTransition(ui.ContentTransition{Numeric: true})
	})
	ui.Box().Style(s.Height(16))
}

// thumbSizeSegmented renders the small/medium/large segmented control with a sliding capsule.
func (a *app) thumbSizeSegmented() {
	labels := []string{"小", "中", "大"}
	seg := ui.SegmentedBase(a.thumbSize)
	track := seg.Group.Style(
		s.Height(controlCompact), s.Padding(2), s.Gap(2), s.Radius(6),
		s.BorderWidth(1), s.BorderColor(tok.borderSubtle), s.Background(tok.chrome),
	).Tooltip("缩略图尺寸")
	a.thumbSizePill.setContainer(track)

	ui.Watch(a.thumbSize.Get, func(sz, prev int) {
		a.set.ThumbSize = sz
		if a.hasRendered && sz != prev {
			a.saveSettings()
		}
		a.thumbSizePill.sync(itoa(sz), a.kickAnim)
	})
	pillDrawn := func() bool {
		_ = a.animTick.Get()
		return a.thumbSizePill.willDraw()
	}

	track.Children(func() {
		for i, lbl := range labels {
			i, lbl := i, lbl
			isOn := func() bool { return a.thumbSize.Get() == i }
			item := seg.Segment().Group().Style(
				s.Height(controlCompact-4), s.Padding(0, 8), s.Radius(4),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(func() s.Color {
					if isOn() && !pillDrawn() {
						return tok.selected
					}
					return s.Transparent
				}),
				s.When(func() bool { return !isOn() }, s.Hover(s.Background(tok.hover))),
			)
			item.Children(func() {
				ui.Text(lbl).Style(
					s.FontSize(12),
					s.TextColor(func() s.Color {
						if isOn() {
							return tok.textPrimary
						}
						return tok.textSecondary
					}),
					s.GroupHover(s.TextColor(tok.textPrimary)),
				)
			})
			a.thumbSizePill.register(itoa(i), item)
		}
		a.thumbSizePill.view(a.animTick, tok.selected, s.Transparent, 0, 4)
	})
}

// groupHeading is the date over a group of the grid.
func (a *app) groupHeading(hd flowHeader, modelMemo *ui.Memo[*flowModel]) {
	ui.Row().Style(
		s.Position(s.Absolute), s.Left(0), s.Top(hd.y),
		s.Width(func() s.Length { return s.Px(modelMemo.Get().width) }),
		s.Height(groupHeadHeight), s.Align(s.End),
	).Children(func() {
		ui.Text(hd.label).Style(s.FontSize(13), s.FontWeight(s.Bold), s.Grow(1))
		ui.Textf("%d 张", hd.count).Style(s.FontSize(11), s.TextColor(tok.textSecondary))
	})
}

// photoCard draws one photo of the flow: the picture, its name, the heart
// that favors it and the mark that shows it is chosen.
func (a *app) photoCard(path string, modelMemo *ui.Memo[*flowModel]) {
	c := ui.Current()
	ph := a.lib.Get(path)
	if ph == nil {
		return
	}
	cardOf := func() flowCard {
		if card, ok := modelMemo.Get().byPath[path]; ok {
			return card
		}
		return flowCard{p: ph}
	}
	chosen := func() bool { return a.sel.Has(path) }
	cardHovered := ui.NewSignal(false)
	const rad float32 = 4

	// FLIP during a reflow: the card moves by a translation, which the
	// renderer folds into its geometry, and changes size by laying out at
	// the size it eases through. A scale would put every picture, border
	// and rounded clip of every card on the GPU's general shader with clip
	// masks rasterized anew each frame, which is what made switches stutter.
	// Outside a reflow none of these read the frame tick.
	flip := func() cardFlip {
		card := cardOf()
		if !a.reflowOn.Get() {
			return cardFlip{w: card.w, h: card.h, op: 1}
		}
		_ = a.animTick.Get()
		return a.cardFlipOf(path, card)
	}
	flipPose := func() s.Transform {
		f := flip()
		return s.Transform{X: f.tx, Y: f.ty}
	}
	flipOpacity := func() float32 { return flip().op }
	shownW := func() float32 { return flip().w }
	shownH := func() float32 { return flip().h }

	box := ui.Box().Group().Style(
		s.Position(s.Absolute),
		s.Left(func() s.Length { return s.Offset(cardOf().x) }),
		s.Top(func() s.Length { return s.Offset(cardOf().y) }),
		s.Width(func() s.Length { return s.Px(shownW()) }),
		s.Height(func() s.Length { return s.Px(shownH()) }),
		ui.LivePose(flipPose),
		ui.LiveOpacity(flipOpacity),
	).OnHover(func(in bool) {
		cardHovered.Set(in)
	})

	box.Children(func() {
		labelH := func() float32 {
			if a.showNames.Get() {
				return cardLabelHeight
			}
			return 0
		}

		btn := ui.ButtonBase().Style(
			s.Width(s.Fill),
			s.Height(func() s.Length { return s.Px(shownH()) }),
			s.Padding(0), s.Gap(0), s.Radius(rad), s.Overflow(s.Clip),
			s.Background(s.Transparent), s.BorderWidth(2),
			s.BorderColor(func() s.Color {
				if chosen() {
					return tok.accent
				}
				return s.Transparent
			}),
			s.When(func() bool { return !chosen() }, s.Hover(s.BorderColor(tok.borderStrong))),
		).Label(ph.Name)

		btn.Children(func() {
			ui.Column().Style(
				s.Width(func() s.Length { return s.Px(max(shownW()-4, 0)) }),
				s.Height(func() s.Length { return s.Px(max(shownH()-4, 0)) }),
			).Children(func() {
				picH := func() s.Length { return s.Px(max(shownH()-4-labelH(), 0)) }
				pic := ui.Box().Style(
					s.Width(s.Fill), s.Height(picH),
					s.Overflow(s.Clip),
					s.Background(func() s.Color {
						if a.reflowOn.Get() {
							return s.Transparent
						}
						return tok.imageMat
					}),
				)
				a.registerPhotoEl(path, pic)
				pic.Children(func() {
					bmpMemo := ui.NewMemoFunc(func() *ui.Bitmap {
						_ = a.thumbRev.Get()
						_ = a.libRev.Get()
						_ = a.thumbSize.Get()
						// During a reflow only what is in memory shows: no
						// decode competes with the motion. Its end runs this
						// again, asking for what is missing.
						b, _ := a.thumbs.BitmapMode(ph.Path, ph.ModUnix, a.thumbPixels(), ph.Edit, a.deferFlowWork())
						return b
					}, func(x, y *ui.Bitmap) bool { return x == y })
					ui.Show(func() bool { return bmpMemo.Get() != nil }, func() {
						ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(picH))
					}, func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(tok.imageMat), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							glyph(icons.image, 20, tok.textDisabled)
						})
					})
				})

				ui.Show(a.showNames, func() {
					ui.Row().Style(
						s.Height(cardLabelHeight), s.NoShrink(true),
						s.Padding(0, 8), s.Gap(8), s.Align(s.Center),
						s.Background(tok.chrome),
					).Children(func() {
						ui.Text(ph.Name).Style(
							s.FontSize(12), s.SingleLine(true), s.Grow(1),
							s.TextColor(func() s.Color {
								if chosen() || cardHovered.Get() || box.FocusWithin() {
									return tok.textPrimary
								}
								return tok.textSecondary
							}),
						)
						ui.Show(func() bool {
							_ = a.libRev.Get()
							return !ph.Edit.IsZero()
						}, func() {
							ui.Text("已编辑").Style(s.FontSize(11), s.TextColor(tok.textDisabled))
						}, func() {
							ui.Show(func() bool {
								_ = a.libRev.Get()
								return ph.Favorite
							}, func() {
								glyph(icons.heartFilled, 12, tok.favorite)
							})
						})
					})
				})
			})
		})

		btn.OnClick(func() {
			mods := c.Modifiers()
			a.choosePhoto(path, mods&ui.Cmd != 0 || mods&ui.Shift != 0)
		})
		btn.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
				a.sel.Replace(path)
				a.current.Set(path)
				a.openViewer(path)
			}
		})

		// Favorite heart overlay.
		showHeart := func() bool {
			_ = a.libRev.Get()
			return ph.Favorite || chosen() || cardHovered.Get() || box.FocusWithin()
		}
		ui.Show(showHeart, func() {
			heartLabel := func() string {
				_ = a.libRev.Get()
				if ph.Favorite {
					return "取消收藏"
				}
				return "收藏这张照片"
			}
			heart := ui.ButtonBase().Style(
				s.Position(s.Absolute), s.Top(4), s.Right(4),
				s.Width(26), s.Height(26), s.Radius(4), s.Padding(0),
				s.BorderWidth(1), s.BorderColor(tok.borderSubtle),
				s.Background(tok.chrome),
				s.Hover(s.Background(tok.hover)),
			).Label(heartLabel).Tooltip("收藏 (F)")
			heart.Children(func() {
				ui.Icon(func() *ui.SVG {
					_ = a.libRev.Get()
					if ph.Favorite {
						return icons.heartFilled
					}
					return icons.heart
				}).Style(
					s.FontSize(14),
					s.TextColor(func() s.Color {
						_ = a.libRev.Get()
						if ph.Favorite {
							return tok.favorite
						}
						return tok.textSecondary
					}),
				)
			})
			heart.OnClick(func() {
				ph.Favorite = !ph.Favorite
				a.viewKey = ""
				a.save()
				if ph.Favorite {
					a.celebrate(heart, box.Bounds())
				}
			})
		})

		// Selection checkbox overlay.
		showMark := func() bool {
			return chosen() || cardHovered.Get() || box.FocusWithin()
		}
		ui.Show(showMark, func() {
			markLabel := func() string {
				if chosen() {
					return "取消选择"
				}
				return "选择这张照片"
			}
			mark := ui.ButtonBase().Style(
				s.Position(s.Absolute), s.Top(4), s.Left(4),
				s.Width(20), s.Height(20), s.Radius(4), s.Padding(0),
				s.BorderWidth(1),
				s.BorderColor(func() s.Color {
					if chosen() {
						return tok.accent
					}
					return tok.borderStrong
				}),
				s.Background(func() s.Color {
					if chosen() {
						return tok.accent
					}
					return tok.chrome
				}),
				s.When(func() bool { return !chosen() }, s.Hover(s.BorderColor(tok.accent), s.Background(tok.hover))),
			).Label(markLabel).Tooltip(markLabel)
			mark.Children(func() {
				ui.Show(chosen, func() {
					glyph(icons.check, 13, tok.accentContrast)
				})
			})
			mark.OnClick(func() {
				a.sel.Toggle(path)
				a.current.Set(path)
			})
		})
	})

	box.ContextMenu(func(m *ui.Menu) {
		m.Item("全屏查看").OnClick(func() {
			a.sel.Replace(path)
			a.openViewer(path)
		})
		m.Item("查看详情（带信息面板）").OnClick(func() {
			a.openPhoto(path)
		})
		m.Separator()
		m.Item("收藏").Checked(ph.Favorite).OnClick(func() {
			ph.Favorite = !ph.Favorite
			a.viewKey = ""
			a.save()
		})
		for n := 1; n <= 5; n++ {
			n := n
			m.Item(starString(n)).Checked(ph.Stars == n).OnClick(func() {
				ph.Stars = n
				a.save()
			})
		}
		m.Item("清除星标").Checked(ph.Stars == 0).OnClick(func() {
			ph.Stars = 0
			a.save()
		})
		m.Separator()
		m.Item("在 Finder 中显示").OnClick(func() {
			revealInFinder(ph.Path)
		})
		m.Item("移出库…").OnClick(func() {
			a.sel.Replace(path)
			a.forgetSelected()
		})
	})
}

func favoriteLabel(on bool) string {
	if on {
		return "取消收藏"
	}
	return "收藏"
}

func (a *app) choosePhoto(path string, additive bool) {
	if additive {
		a.sel.Toggle(path)
	} else {
		a.sel.Replace(path)
	}
	a.current.Set(path)
}

func (a *app) emptyLibrary() {
	bodyFn := func() string {
		q := strings.TrimSpace(a.query.Get())
		f := a.filter.Get()
		nav := a.nav.Get()
		switch {
		case q != "":
			return "没有找到匹配的照片。试试更短的关键词，或清除搜索。"
		case f != "all":
			return "这个筛选下还没有照片。清除筛选可以查看全部。"
		case nav == "favorites":
			return "在照片上按 F，或点缩略图上的心形，就能收藏它。"
		case strings.HasPrefix(nav, "album:"):
			return "选中照片后，把相册加入所选，或把照片拖进相册。"
		}
		return "导入一个文件夹开始 · 支持 JPEG、PNG、GIF、BMP、WebP"
	}
	ui.Column().Style(
		s.Width(520), s.MaxWidth(s.Percent(100)),
		s.Align(s.Center), s.Justify(s.Center),
		s.Padding(32), s.Gap(8),
		s.BorderWidth(1), s.BorderColor(tok.borderStrong), s.Radius(10),
	).Children(func() {
		ui.Box().Style(s.Width(48), s.Height(48), s.Radius(10), s.BorderWidth(1), s.BorderColor(tok.borderSubtle), s.Background(tok.chrome), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			glyph(icons.image, 22, tok.textSecondary)
		})
		ui.Text("这里还没有照片").Style(s.FontSize(15), s.FontWeight(s.Bold))
		ui.Text(bodyFn).Style(s.FontSize(13), s.TextColor(tok.textSecondary), s.TextAlign(s.Center))
		ui.Box().Style(s.Height(8))
		ui.PrimaryButton("导入文件夹").OnClick(func() {
			a.addFolder()
		})
	})
}

type railGeometry struct {
	ready     bool
	railH     float32
	flowTop   float32
	maxScroll float32
	travel    float32
	tops      []float32
	groups    []railGroup
}

// dateRail is the slider on the right edge that reads the flow by date.
func (a *app) dateRail(modelMemo *ui.Memo[*flowModel]) {
	c := ui.Current()
	size := c.Size()
	const thumbH float32 = 28

	hoverIdx := ui.NewSignal(-1)

	geomMemo := ui.NewMemoFunc(func() railGeometry {
		model := modelMemo.Get()
		groups := model.groups
		winH := size.Get().Height
		_ = a.libScroll.MaxY()
		railH := clamp32(winH*0.56, 240, 520)

		scrollBox := a.scrollEl.Bounds()
		flowBox := a.flowEl.Bounds()
		if scrollBox.H <= 0 || flowBox.H <= 0 || len(groups) == 0 {
			// Fall back to estimated flowTop so the rail mounts immediately even on frame 1.
			maxScroll := max(a.libScroll.MaxY(), max(model.height-winH+200, 1))
			travel := railH - 8
			tops := computeRailTops(groups, 0, maxScroll, railH, travel)
			return railGeometry{ready: len(groups) > 0, railH: railH, flowTop: 0, maxScroll: maxScroll, travel: travel, tops: tops, groups: groups}
		}
		flowTop := flowBox.Y - scrollBox.Y + a.libScroll.Y()
		maxScroll := max(a.libScroll.MaxY(), 1)
		travel := railH - 8
		flowKey := ""
		if a.flowCache != nil {
			flowKey = a.flowCache.key
		}
		key := fmt.Sprintf("%s|%d|%d|%d|%d", flowKey, int(flowTop), int(maxScroll), int(railH), len(groups))
		var tops []float32
		if a.railCache != nil && a.railCache.key == key {
			tops = a.railCache.tops
		} else {
			tops = computeRailTops(groups, flowTop, maxScroll, railH, travel)
			a.railCache = &railCache{key: key, tops: tops, travel: travel}
		}
		return railGeometry{
			ready:     true,
			railH:     railH,
			flowTop:   flowTop,
			maxScroll: maxScroll,
			travel:    travel,
			tops:      tops,
			groups:    groups,
		}
	}, nil)

	nearest := func(g railGeometry, y float32) int {
		if len(g.tops) == 0 {
			return 0
		}
		i := sort.Search(len(g.tops), func(i int) bool { return g.tops[i] >= y })
		if i <= 0 {
			return 0
		}
		if i >= len(g.tops) {
			return len(g.tops) - 1
		}
		if y-g.tops[i-1] <= g.tops[i]-y {
			return i - 1
		}
		return i
	}

	activeIdx := func() int {
		g := geomMemo.Get()
		if len(g.groups) == 0 {
			return 0
		}
		scrollY := clamp32(a.libScroll.Y(), 0, g.maxScroll)
		target := scrollY + 8 - g.flowTop
		active := sort.Search(len(g.groups), func(i int) bool { return g.groups[i].y > target }) - 1
		if active < 0 {
			return 0
		}
		return active
	}

	thumbTopFn := func() float32 {
		g := geomMemo.Get()
		scrollY := clamp32(a.libScroll.Y(), 0, g.maxScroll)
		frac := clamp32(scrollY/g.maxScroll, 0, 1)
		return clamp32(frac*g.travel-thumbH/2, 0, g.railH-thumbH)
	}

	setScroll := func(g railGeometry, y float32) {
		a.libScroll.ScrollTo(0, clamp32(y, 0, g.maxScroll))
	}

	ui.Column().Style(s.Width(24), s.NoShrink(true), s.Justify(s.Center)).Children(func() {
		rail := ui.Box().Style(
			s.Width(24),
			s.Height(func() s.Length { return s.Px(geomMemo.Get().railH) }),
		).Label("时间轴").Description("按日期跳到照片，或拖动手柄")

		rail.OnHover(func(in bool) {
			if !in {
				hoverIdx.Set(-1)
			}
		})
		rail.OnPointerMove(func(_, y float32) {
			g := geomMemo.Peek()
			hoverIdx.Set(nearest(g, y))
		})
		rail.OnPointer(func(ev ui.PointerEvent) {
			g := geomMemo.Peek()
			if len(g.groups) == 0 {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				tt := thumbTopFn()
				if ev.Y >= tt && ev.Y <= tt+thumbH {
					a.railDrag.Set(true)
					a.railGrabY = ev.Y - (tt + thumbH/2)
					return
				}
				i := nearest(g, ev.Y)
				setScroll(g, g.flowTop+g.groups[i].y)
			case ui.PointerMove:
				if !a.railDrag.Peek() {
					return
				}
				f := clamp32((ev.Y-a.railGrabY)/max(g.travel, 1), 0, 1)
				setScroll(g, f*g.maxScroll)
			case ui.PointerRelease, ui.PointerCancel:
				if a.railDrag.Peek() {
					a.railDrag.Set(false)
				}
			}
		})
		rail.OnScroll(func(ev ui.ScrollEvent) bool {
			if math.Abs(float64(ev.DY)) < 0.01 {
				return false
			}
			g := geomMemo.Peek()
			setScroll(g, a.libScroll.Y()+ev.DY*6)
			return true
		})

		rail.Children(func() {
			// Track line.
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(11), s.Top(4), s.Width(2),
				s.Height(func() s.Length { return s.Px(max(geomMemo.Get().railH-8, 0)) }),
				s.Background(tok.railTrack),
			)
			// Ticks drawn in one lightweight painter so changing scroll or hover updates smoothly.
			var ticksEl ui.Element
			ticksEl = ui.Box().Ref(&ticksEl).Style(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill),
			).IgnoreInput(true).AccessHidden(true).Draw(func(p *ui.Painter, r ui.Rect) {
				g := geomMemo.Peek()
				act := ui.Untrack(activeIdx)
				hov := hoverIdx.Peek()
				t := ui.Untrack(func() *ui.Theme { return c.Theme() })
				tickCol := t.Resolve(tok.railTick)
				accentCol := t.Resolve(tok.accent)
				primaryCol := t.Resolve(tok.textPrimary)
				for i := range g.tops {
					w, h := float32(8), float32(1)
					col := tickCol
					if i == act {
						w, h, col = 14, 2, accentCol
					}
					p.Fill(ui.Rect{X: r.X + 12 - w/2, Y: r.Y + g.tops[i], W: w, H: h}, col, 0)
					if i == hov {
						p.Fill(ui.Rect{X: r.X + 2, Y: r.Y + g.tops[i] - 1, W: 20, H: 2}, primaryCol, 0)
					}
				}
			})
			ui.Effect(func() {
				_ = geomMemo.Get()
				_ = activeIdx()
				_ = hoverIdx.Get()
				_ = c.Theme()
				ticksEl.Repaint()
			})

			// Scroll thumb.
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(4),
				s.Top(func() s.Length { return s.Offset(thumbTopFn()) }),
				s.Width(16), s.Height(thumbH), s.Radius(8),
				s.BorderWidth(func() float32 {
					if a.railDrag.Get() {
						return 2
					}
					return 1
				}),
				s.BorderColor(func() s.Color {
					if a.railDrag.Get() {
						return tok.accent
					}
					return tok.railBorder
				}),
				s.Background(tok.railThumb),
			).Label("滚动手柄").Description("拖动以滚动照片")
		})

		tipLabel := func() string {
			g := geomMemo.Get()
			if len(g.groups) == 0 {
				return ""
			}
			i := hoverIdx.Get()
			if i < 0 || i >= len(g.groups) {
				i = activeIdx()
			}
			if i < 0 || i >= len(g.groups) {
				return ""
			}
			return g.groups[i].label
		}
		rail.TooltipPlacement(ui.Placement{Side: ui.SideLeft, Align: s.Center, Offset: 8})
		ui.TooltipBase(rail, tipLabel, func(tip ui.Element) {
			tip.Style(
				s.Height(28), s.Padding(0, 10), s.Align(s.Center), s.Radius(6),
				s.BorderWidth(1), s.BorderColor(tok.railBorder), s.Background(tok.chrome),
			)
			tip.Children(func() {
				ui.Text(tipLabel).Style(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true))
			})
		})
	})
}

func computeRailTops(groups []railGroup, flowTop, maxScroll, railH, travel float32) []float32 {
	if len(groups) == 0 {
		return nil
	}
	tops := make([]float32, len(groups))
	gap := clamp32(travel/float32(max(len(groups)-1, 1)), 2, 8)
	for i := range groups {
		tops[i] = 4 + clamp32((flowTop+groups[i].y)/max(maxScroll, 1), 0, 1)*travel
		if i > 0 && tops[i] < tops[i-1]+gap {
			tops[i] = tops[i-1] + gap
		}
	}
	if last := tops[len(tops)-1]; last > railH-4 && last > 4 {
		k := travel / (last - 4)
		for i := range tops {
			tops[i] = 4 + (tops[i]-4)*k
		}
	}
	return tops
}

func clamp32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
