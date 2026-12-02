package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Shared continuous-motion timing and easing constants for desktop.
var (
	motionEase = ui.CubicBezier(0.32, 0.72, 0, 1)
	reflowEase = ui.EaseInOut
)

const (
	durExpandMouse     = 280 * time.Millisecond
	durExpandKey       = 220 * time.Millisecond
	durPanelMouse      = 260 * time.Millisecond
	durPanelKey        = 200 * time.Millisecond
	durPillMouse       = 270 * time.Millisecond
	durPillKey         = 200 * time.Millisecond
	durReflowMouse     = 260 * time.Millisecond
	durReflowKey       = 200 * time.Millisecond
	durViewerStepMouse = 250 * time.Millisecond
	durViewerStepKey   = 180 * time.Millisecond
	durReduceMotion    = 150 * time.Millisecond
	staggerStep        = 25 * time.Millisecond
)

// reducedMotion reports whether the user asked for reduced motion in desktop preferences.
func reducedMotion(c *ui.Context) bool {
	return c != nil && c.Preferences().ReduceMotion
}

// instantMotion reports whether animations should settle immediately this frame.
func instantMotion(c *ui.Context) bool {
	return c != nil && c.Instant()
}

func clamp01f(v float32) float32 {
	return clamp32(v, 0, 1)
}

func lerp32(a, b, t float32) float32 {
	return a + (b-a)*t
}

func rectLerp(a, b ui.Rect, t float32) ui.Rect {
	return ui.Rect{
		X: lerp32(a.X, b.X, t),
		Y: lerp32(a.Y, b.Y, t),
		W: lerp32(a.W, b.W, t),
		H: lerp32(a.H, b.H, t),
	}
}

// fadeOutEarly fades origin-only content out in the first 25%-35% of progress.
func fadeOutEarly(p float32) float32 {
	return clamp01f(1 - p/0.30)
}

// fadeInLate fades destination-only content in after 45%-55% of motion completes.
func fadeInLate(p float32) float32 {
	if p <= 0.48 {
		return 0
	}
	return clamp01f((p - 0.48) / 0.52)
}

// relRect converts an element's previous-frame layout bounds into container-local coordinates.
func relRect(el ui.Element, container ui.Rect) (ui.Rect, bool) {
	b := el.LayoutBounds()
	if b.W <= 0 || b.H <= 0 || container.W <= 0 || container.H <= 0 {
		return ui.Rect{}, false
	}
	return ui.Rect{
		X: b.X - container.X,
		Y: b.Y - container.Y,
		W: b.W,
		H: b.H,
	}, true
}

// pillTrack drives a single shared selection capsule across tabs, segmented controls,
// sidebar items, or command rows with lead/trail stretch and ~15% cross-axis compression.
type pillTrack struct {
	horizontal   bool
	activeKey    string
	rects        map[string]ui.Rect
	fromRect     ui.Rect
	toRect       ui.Rect
	curRect      ui.Rect
	startedAt    time.Time
	duration     time.Duration
	animating    bool
	nextKeyboard bool
}

func (pt *pillTrack) markKeyboard() {
	pt.nextKeyboard = true
}

func (pt *pillTrack) record(key string, el ui.Element, container ui.Rect) {
	if key == "" {
		return
	}
	r, ok := relRect(el, container)
	if !ok {
		return
	}
	if pt.rects == nil {
		pt.rects = make(map[string]ui.Rect)
	}
	pt.rects[key] = r
}

func (pt *pillTrack) sync(c *ui.Context, activeKey string) {
	if activeKey == pt.activeKey {
		pt.nextKeyboard = false
		if pt.animating {
			if r, ok := pt.rects[activeKey]; ok && r.W > 0 && r.H > 0 {
				pt.toRect = r
			}
		}
		return
	}
	oldKey := pt.activeKey
	pt.activeKey = activeKey
	kb := pt.nextKeyboard
	pt.nextKeyboard = false

	if activeKey == "" || instantMotion(c) {
		pt.animating = false
		if r, ok := pt.rects[activeKey]; ok {
			pt.curRect = r
		}
		return
	}
	newR, hasNew := pt.rects[activeKey]
	if !hasNew || newR.W <= 0 || newR.H <= 0 {
		pt.animating = false
		return
	}
	var startR ui.Rect
	hasStart := false
	if pt.animating && pt.curRect.W > 0 && pt.curRect.H > 0 {
		startR = pt.curRect
		hasStart = true
	} else if oldKey != "" {
		if r, ok := pt.rects[oldKey]; ok && r.W > 0 && r.H > 0 {
			startR = r
			hasStart = true
		}
	}
	if !hasStart {
		pt.animating = false
		pt.curRect = newR
		return
	}
	dur := durPillMouse
	if kb {
		dur = durPillKey
	}
	pt.fromRect = startR
	pt.toRect = newR
	pt.curRect = startR
	pt.startedAt = c.Now()
	pt.duration = dur
	pt.animating = true
}

// willDraw reports whether the capsule is actively animating this frame.
// When resting, each control draws its own native resting background so idle
// frames remain pixel-identical to the un-animated UI.
func (pt *pillTrack) willDraw() bool {
	return pt.animating && pt.activeKey != "" && pt.toRect.W > 0 && pt.toRect.H > 0
}

// draw renders the shared selection capsule behind siblings (ZIndex(-1)) while animating.
// Call draw at the end of the container's Children only when willDraw() was true.
func (pt *pillTrack) draw(c *ui.Context, bg, border ui.Color, borderW, radius float32) bool {
	if !pt.willDraw() {
		return false
	}

	now := c.Now()
	if pt.startedAt.IsZero() {
		pt.startedAt = now
	}
	dur := pt.duration
	if reducedMotion(c) {
		dur = durReduceMotion
	}
	p := float32(now.Sub(pt.startedAt)) / float32(dur)
	if p >= 1 || instantMotion(c) {
		pt.animating = false
		r := pt.toRect
		if latest, ok := pt.rects[pt.activeKey]; ok && latest.W > 0 && latest.H > 0 {
			r = latest
		}
		pt.curRect = r
		b := ui.Box(c.Key("pill-track")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Radius(radius).
			Background(bg).ZIndex(-1).IgnoreInput(true).AccessHidden(true)
		if borderW > 0 {
			b.Border(borderW, border)
		}
		return true
	}

	p = clamp01f(p)
	c.AnimationFrame()

	if reducedMotion(c) {
		outB := ui.Box(c.Key("pill-track-out")).Absolute().Left(pt.fromRect.X).Top(pt.fromRect.Y).
			Size(pt.fromRect.W, pt.fromRect.H).Radius(radius).Background(bg).
			Opacity(1 - p).ZIndex(-1).IgnoreInput(true).AccessHidden(true)
		inB := ui.Box(c.Key("pill-track")).Absolute().Left(pt.toRect.X).Top(pt.toRect.Y).
			Size(pt.toRect.W, pt.toRect.H).Radius(radius).Background(bg).
			Opacity(p).ZIndex(-1).IgnoreInput(true).AccessHidden(true)
		if borderW > 0 {
			outB.Border(borderW, border)
			inB.Border(borderW, border)
		}
		pt.curRect = pt.toRect
		return true
	}

	leadT := motionEase(clamp01f(p * 1.28))
	trailT := motionEase(clamp01f((p - 0.14) / 0.86))
	eased := motionEase(p)
	compress := float32(1.0 - 0.15*math.Sin(math.Pi*float64(p)))

	var r ui.Rect
	var sx, sy float32 = 1, 1
	if pt.horizontal {
		forward := pt.toRect.X >= pt.fromRect.X
		var left, right float32
		if forward {
			left = lerp32(pt.fromRect.X, pt.toRect.X, trailT)
			right = lerp32(pt.fromRect.X+pt.fromRect.W, pt.toRect.X+pt.toRect.W, leadT)
		} else {
			left = lerp32(pt.fromRect.X, pt.toRect.X, leadT)
			right = lerp32(pt.fromRect.X+pt.fromRect.W, pt.toRect.X+pt.toRect.W, trailT)
		}
		minW := min(pt.fromRect.W, pt.toRect.W)
		if right-left < minW {
			right = left + minW
		}
		r = ui.Rect{
			X: left,
			Y: lerp32(pt.fromRect.Y, pt.toRect.Y, eased),
			W: right - left,
			H: lerp32(pt.fromRect.H, pt.toRect.H, eased),
		}
		sy = compress
	} else {
		down := pt.toRect.Y >= pt.fromRect.Y
		var top, bottom float32
		if down {
			top = lerp32(pt.fromRect.Y, pt.toRect.Y, trailT)
			bottom = lerp32(pt.fromRect.Y+pt.fromRect.H, pt.toRect.Y+pt.toRect.H, leadT)
		} else {
			top = lerp32(pt.fromRect.Y, pt.toRect.Y, leadT)
			bottom = lerp32(pt.fromRect.Y+pt.fromRect.H, pt.toRect.Y+pt.toRect.H, trailT)
		}
		minH := min(pt.fromRect.H, pt.toRect.H)
		if bottom-top < minH {
			bottom = top + minH
		}
		r = ui.Rect{
			X: lerp32(pt.fromRect.X, pt.toRect.X, eased),
			Y: top,
			W: lerp32(pt.fromRect.W, pt.toRect.W, eased),
			H: bottom - top,
		}
		sx = compress
	}

	pt.curRect = r
	b := ui.Box(c.Key("pill-track")).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Radius(radius).
		Background(bg).TransformOrigin(0.5, 0.5).Scale(sx, sy).
		ZIndex(-1).IgnoreInput(true).AccessHidden(true)
	if borderW > 0 {
		b.Border(borderW, border)
	}
	return true
}

// heroTransition tracks card <-> viewer or card <-> one-up continuous geometry transitions.
type heroTransition struct {
	active     bool
	closing    bool
	path       string
	fromRect   ui.Rect
	curRect    ui.Rect
	fromRadius float32
	toRadius   float32
	startedAt  time.Time
	duration   time.Duration
}

func (h *heroTransition) startOpen(path string, from ui.Rect, fromRad, toRad float32, keyboard bool) {
	dur := durExpandMouse
	if keyboard {
		dur = durExpandKey
	}
	*h = heroTransition{
		active:     true,
		closing:    false,
		path:       path,
		fromRect:   from,
		curRect:    from,
		fromRadius: fromRad,
		toRadius:   toRad,
		duration:   dur,
	}
}

func (h *heroTransition) startClose(path string, from ui.Rect, fromRad, toRad float32, keyboard bool) {
	dur := durExpandMouse
	if keyboard {
		dur = durExpandKey
	}
	*h = heroTransition{
		active:     true,
		closing:    true,
		path:       path,
		fromRect:   from,
		curRect:    from,
		fromRadius: fromRad,
		toRadius:   toRad,
		duration:   dur,
	}
}

func (h *heroTransition) progress(c *ui.Context) (raw, eased float32, done bool) {
	if !h.active {
		return 1, 1, true
	}
	if instantMotion(c) {
		h.active = false
		return 1, 1, true
	}
	now := c.Now()
	if h.startedAt.IsZero() {
		h.startedAt = now
	}
	dur := h.duration
	if reducedMotion(c) {
		dur = durReduceMotion
	}
	if dur <= 0 {
		h.active = false
		return 1, 1, true
	}
	raw = clamp01f(float32(now.Sub(h.startedAt)) / float32(dur))
	if raw >= 1 {
		h.active = false
		return 1, 1, true
	}
	c.AnimationFrame()
	return raw, motionEase(raw), false
}

// viewerStepAnim drives directional photo stepping inside the lightbox and one-up views.
type viewerStepAnim struct {
	active    bool
	dir       int
	prevPath  string
	startedAt time.Time
	duration  time.Duration
}

func (s *viewerStepAnim) start(prevPath string, dir int, keyboard bool) {
	if prevPath == "" {
		return
	}
	dur := durViewerStepMouse
	if keyboard {
		dur = durViewerStepKey
	}
	*s = viewerStepAnim{
		active:   true,
		dir:      dir,
		prevPath: prevPath,
		duration: dur,
	}
}

func (s *viewerStepAnim) progress(c *ui.Context) (raw, eased float32, done bool) {
	if !s.active {
		return 1, 1, true
	}
	if instantMotion(c) {
		s.active = false
		return 1, 1, true
	}
	now := c.Now()
	if s.startedAt.IsZero() {
		s.startedAt = now
	}
	dur := s.duration
	if reducedMotion(c) {
		dur = durReduceMotion
	}
	if dur <= 0 {
		s.active = false
		return 1, 1, true
	}
	raw = clamp01f(float32(now.Sub(s.startedAt)) / float32(dur))
	if raw >= 1 {
		s.active = false
		return 1, 1, true
	}
	c.AnimationFrame()
	return raw, motionEase(raw), false
}

// reflowGhost holds a card leaving the visible viewport during a library reflow.
type reflowGhost struct {
	card flowCard
	from ui.Rect
}

// flowReflowState tracks FLIP geometry for photo wall arrangement, sort, filter, and search changes.
type flowReflowState struct {
	prevKey       string
	prevInnerW    int
	prevThumbSize int
	sizeChange    bool
	prevCards     map[string]ui.Rect
	fromCards     map[string]ui.Rect
	curCards      map[string]ui.Rect
	exiting       []reflowGhost
	active        bool
	startedAt     time.Time
	duration      time.Duration
	nextKeyboard  bool
}

// heroBitmap returns an already-cached bitmap for p without triggering heavy
// full-resolution decodes during active hero open/close animation frames.
func (a *app) heroBitmap(c *ui.Context, p *Photo, want int) (*ui.Bitmap, bool) {
	if b := a.gifFrame(c, p, want); b != nil {
		return b, true
	}
	st := a.viewEdit(p)
	if b, ok := a.thumbs.Peek(p.Path, p.ModUnix, want, st); ok {
		return b, true
	}
	if b, _, ok := a.thumbs.LatestBitmap(p.Path, p.ModUnix, st); ok {
		return b, true
	}
	return a.previewBitmap(p, want)
}

func (a *app) recordPhotoRect(path string, el ui.Element) {
	r := el.LayoutBounds()
	if r.W <= 0 || r.H <= 0 {
		return
	}
	if a.photoRects == nil {
		a.photoRects = make(map[string]ui.Rect)
	}
	a.photoRects[path] = r
}

func (a *app) photoByPath(path string) *Photo {
	if p := a.lib.Get(path); p != nil {
		return p
	}
	if a.external != nil && a.external.Path == path {
		return a.external
	}
	for _, p := range a.externalList {
		if p.Path == path {
			return p
		}
	}
	return nil
}

func (a *app) setModalOrigin(el ui.Element, keyboard bool) {
	a.modalKeyboard = keyboard
	if keyboard {
		a.modalOrigin = ui.Rect{}
		return
	}
	if r := el.Bounds(); r.W > 0 && r.H > 0 {
		a.modalOrigin = r
	} else {
		a.modalOrigin = ui.Rect{}
	}
}

// modalContainer wraps modal content with a control-anchored expand/collapse transition.
func (a *app) modalContainer(c *ui.Context, key string, width float32, fn func()) {
	col := ui.Column(c).Key(key).Width(width).Gap(10)
	if a.hasRendered {
		dur := durPanelMouse
		if a.modalKeyboard {
			dur = durPanelKey
		}
		var ox, oy float32 = 0, -10
		if !a.modalKeyboard && a.modalOrigin.W > 0 && a.modalOrigin.H > 0 {
			winW, winH := c.Size()
			ox = clamp32((a.modalOrigin.X+a.modalOrigin.W/2)-winW/2, -180, 180)
			oy = clamp32((a.modalOrigin.Y+a.modalOrigin.H/2)-winH/2, -140, 140)
		}
		col = col.Transition(ui.ElementTransition{
			Duration:     dur,
			Ease:         motionEase,
			Enter:        &ui.Motion{X: ox, Y: oy, Scale: 0.92, Opacity: 0},
			Exit:         &ui.Motion{X: ox * 0.6, Y: oy * 0.6, Scale: 0.95, Opacity: 0},
			ExitDuration: 160 * time.Millisecond,
		})
	}
	col.Children(fn)
}

func (a *app) openPhotoFrom(path string, keyboard bool) {
	var src ui.Rect
	if a.oneUpHero.active && a.oneUpHero.closing && a.oneUpHero.curRect.W > 0 {
		src = a.oneUpHero.curRect
	} else if r, ok := a.photoRects[path]; ok && r.W > 0 {
		src = r
	}
	a.current = path
	a.mode = 2
	a.editOpen = false
	a.oneUpStep = viewerStepAnim{}
	if a.hasRendered && src.W > 0 && src.H > 0 {
		a.oneUpHero.startOpen(path, src, 4, 0, keyboard)
	} else {
		a.oneUpHero.active = false
	}
}

func (a *app) closeOneUp(keyboard bool) {
	closingPath := a.current
	startRect := a.oneUpDispRect
	if a.oneUpHero.active && !a.oneUpHero.closing && a.oneUpHero.curRect.W > 0 {
		startRect = a.oneUpHero.curRect
	}
	a.mode = 0
	a.editOpen = false
	a.draftFor = ""
	a.oneUpStep = viewerStepAnim{}
	if a.hasRendered && startRect.W > 0 && startRect.H > 0 && closingPath != "" {
		a.oneUpHero.startClose(closingPath, startRect, 0, 4, keyboard)
	} else {
		a.oneUpHero.active = false
	}
}

func (a *app) lightboxCloseOverlay(c *ui.Context) {
	if !a.lightHero.active || !a.lightHero.closing || a.lightbox {
		return
	}
	raw, eased, done := a.lightHero.progress(c)
	if done {
		return
	}
	p := a.photoByPath(a.lightHero.path)
	if p == nil {
		a.lightHero.active = false
		return
	}
	w, h := c.Size()
	bmp, ready := a.heroBitmap(c, p, previewFor(w, h, 1))
	from := a.lightHero.fromRect

	bgOp := fadeOutEarly(raw)
	if reducedMotion(c) {
		bgOp = 1 - raw
	}
	ui.Box(c).Absolute().Left(0).Top(0).Size(w, h).
		Background(viewerBgColor.Alpha(bgOp)).
		IgnoreInput(true).AccessHidden(true).Children(func() {
		if !ready {
			return
		}
		if reducedMotion(c) {
			ui.Image(c, bmp).Absolute().Left(from.X).Top(from.Y).
				Size(from.W, from.H).Opacity(1 - raw)
			a.lightHero.curRect = from
			return
		}
		targetRect, hasTarget := a.photoRects[a.lightHero.path]
		hasVisibleTarget := hasTarget && targetRect.W > 0 && targetRect.H > 0 &&
			targetRect.Y+targetRect.H > titlebarHeight &&
			targetRect.Y < h-statusbarHeight
		if hasVisibleTarget {
			cur := rectLerp(from, targetRect, eased)
			rad := lerp32(a.lightHero.fromRadius, a.lightHero.toRadius, eased)
			a.lightHero.curRect = cur
			ui.Box(c).Absolute().Left(cur.X).Top(cur.Y).Size(cur.W, cur.H).
				Radius(rad).Clip().Children(func() {
				ui.Image(c, bmp).Fit(ui.Cover).Fill()
			})
		} else {
			s := lerp32(1, 0.86, eased)
			op := 1 - raw
			a.lightHero.curRect = from
			ui.Image(c, bmp).Absolute().Left(from.X).Top(from.Y).Size(from.W, from.H).
				TransformOrigin(0.5, 0.5).Scale(s, s).Radius(4 * eased).Opacity(op)
		}
	})
}

func (a *app) oneUpCloseOverlay(c *ui.Context) {
	if !a.oneUpHero.active || !a.oneUpHero.closing || a.mode == 2 {
		return
	}
	raw, eased, done := a.oneUpHero.progress(c)
	if done {
		return
	}
	p := a.photoByPath(a.oneUpHero.path)
	if p == nil {
		a.oneUpHero.active = false
		return
	}
	box := c.Resolve(a.contentBoxRef).LayoutBounds()
	if box.W <= 0 || box.H <= 0 {
		return
	}
	bmp, ready := a.photoBitmap(c, p, previewFor(box.W, box.H, 1))
	if !ready {
		return
	}
	from := a.oneUpHero.fromRect
	fromLocal := ui.Rect{X: from.X - box.X, Y: from.Y - box.Y, W: from.W, H: from.H}
	if reducedMotion(c) {
		ui.Image(c, bmp).Absolute().Left(fromLocal.X).Top(fromLocal.Y).
			Size(fromLocal.W, fromLocal.H).Opacity(1 - raw).
			IgnoreInput(true).AccessHidden(true)
		a.oneUpHero.curRect = from
		return
	}
	targetRect, hasTarget := a.photoRects[a.oneUpHero.path]
	hasVisibleTarget := hasTarget && targetRect.W > 0 && targetRect.H > 0 &&
		targetRect.Y+targetRect.H > box.Y && targetRect.Y < box.Y+box.H
	if hasVisibleTarget {
		dstLocal := ui.Rect{
			X: targetRect.X - box.X,
			Y: targetRect.Y - box.Y,
			W: targetRect.W,
			H: targetRect.H,
		}
		curLocal := rectLerp(fromLocal, dstLocal, eased)
		rad := lerp32(a.oneUpHero.fromRadius, a.oneUpHero.toRadius, eased)
		a.oneUpHero.curRect = ui.Rect{
			X: box.X + curLocal.X,
			Y: box.Y + curLocal.Y,
			W: curLocal.W,
			H: curLocal.H,
		}
		ui.Box(c).Absolute().Left(curLocal.X).Top(curLocal.Y).Size(curLocal.W, curLocal.H).
			Radius(rad).Clip().IgnoreInput(true).AccessHidden(true).Children(func() {
			ui.Image(c, bmp).Fit(ui.Cover).Fill()
		})
	} else {
		s := lerp32(1, 0.88, eased)
		a.oneUpHero.curRect = from
		ui.Image(c, bmp).Absolute().Left(fromLocal.X).Top(fromLocal.Y).Size(fromLocal.W, fromLocal.H).
			TransformOrigin(0.5, 0.5).Scale(s, s).Radius(4 * eased).Opacity(1 - raw).
			IgnoreInput(true).AccessHidden(true)
	}
}
