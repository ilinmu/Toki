package main

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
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
func reducedMotion() bool {
	c := ui.Current()
	if c == nil {
		return false
	}
	return ui.Untrack(func() bool { return c.Preferences().ReduceMotion })
}

// instantMotion reports whether animations should settle immediately this frame.
func instantMotion() bool {
	c := ui.Current()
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

// relRect converts an element's layout bounds into container-local coordinates.
func relRect(el ui.Element, container ui.Rect) (ui.Rect, bool) {
	if !el.Valid() {
		return ui.Rect{}, false
	}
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
	container    ui.Element
	els          map[string]ui.Element
	fromRect     ui.Rect
	toRect       ui.Rect
	curRect      ui.Rect
	sx, sy       float32
	raw          float32
	reduced      bool
	startedAt    time.Time
	duration     time.Duration
	animating    bool
	nextKeyboard bool
}

func (pt *pillTrack) markKeyboard() {
	pt.nextKeyboard = true
}

func (pt *pillTrack) setContainer(el ui.Element) {
	pt.container = el
}

func (pt *pillTrack) register(key string, el ui.Element) {
	if key == "" {
		return
	}
	if pt.els == nil {
		pt.els = make(map[string]ui.Element)
	}
	pt.els[key] = el
	ui.OnCleanup(func() {
		if pt.els[key] == el {
			delete(pt.els, key)
		}
	})
}

func (pt *pillTrack) rectOf(key string) (ui.Rect, bool) {
	if key == "" || !pt.container.Valid() {
		return ui.Rect{}, false
	}
	el, ok := pt.els[key]
	if !ok {
		return ui.Rect{}, false
	}
	return relRect(el, pt.container.LayoutBounds())
}

func (pt *pillTrack) sync(activeKey string, kick func()) {
	c := ui.Current()
	if activeKey == pt.activeKey {
		pt.nextKeyboard = false
		if pt.animating {
			if r, ok := pt.rectOf(activeKey); ok {
				pt.toRect = r
			}
		}
		return
	}
	oldKey := pt.activeKey
	pt.activeKey = activeKey
	kb := pt.nextKeyboard
	pt.nextKeyboard = false

	if activeKey == "" || instantMotion() {
		pt.animating = false
		if r, ok := pt.rectOf(activeKey); ok {
			pt.curRect = r
		}
		return
	}
	newR, hasNew := pt.rectOf(activeKey)
	if !hasNew {
		pt.animating = false
		return
	}
	var startR ui.Rect
	hasStart := false
	if pt.animating && pt.curRect.W > 0 && pt.curRect.H > 0 {
		startR = pt.curRect
		hasStart = true
	} else if oldKey != "" {
		if r, ok := pt.rectOf(oldKey); ok {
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
	pt.sx, pt.sy = 1, 1
	pt.raw = 0
	pt.reduced = reducedMotion()
	if c != nil {
		pt.startedAt = c.Now()
	} else {
		pt.startedAt = time.Now()
	}
	pt.duration = dur
	pt.animating = true
	if kick != nil {
		kick()
	}
}

func (pt *pillTrack) step(now time.Time, instant, reduced bool) (wasActive, stillRunning bool) {
	if !pt.animating {
		return false, false
	}
	pt.reduced = reduced
	if pt.startedAt.IsZero() {
		pt.startedAt = now
	}
	dur := pt.duration
	if reduced {
		dur = durReduceMotion
	}
	p := float32(now.Sub(pt.startedAt)) / float32(dur)
	if p >= 1 || instant {
		pt.animating = false
		pt.raw = 1
		r := pt.toRect
		if latest, ok := pt.rectOf(pt.activeKey); ok {
			r = latest
		}
		pt.curRect = r
		pt.sx, pt.sy = 1, 1
		return true, false
	}
	p = clamp01f(p)
	pt.raw = p
	if reduced {
		pt.curRect = pt.toRect
		pt.sx, pt.sy = 1, 1
		return true, true
	}
	leadT := motionEase(clamp01f(p * 1.28))
	trailT := motionEase(clamp01f((p - 0.14) / 0.86))
	eased := motionEase(p)
	compress := float32(1.0 - 0.15*math.Sin(math.Pi*float64(p)))

	var r ui.Rect
	sx, sy := float32(1), float32(1)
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
	pt.sx, pt.sy = sx, sy
	return true, true
}

// drawRect returns the capsule's bounds with cross-axis compression folded
// into geometry rather than a non-translation ScaleX/ScaleY transform, so the
// GPU draws it on the fast plain/fill shader with circular corners.
func (pt *pillTrack) drawRect() ui.Rect {
	r := pt.curRect
	if pt.sx != 1 && pt.sx > 0 {
		dw := r.W * (1 - pt.sx)
		r.X += dw * 0.5
		r.W -= dw
	}
	if pt.sy != 1 && pt.sy > 0 {
		dh := r.H * (1 - pt.sy)
		r.Y += dh * 0.5
		r.H -= dh
	}
	return r
}

// willDraw reports whether the capsule is actively animating.
func (pt *pillTrack) willDraw() bool {
	return pt.animating && pt.activeKey != "" && pt.toRect.W > 0 && pt.toRect.H > 0
}

// view mounts the reactive capsule overlay behind siblings (ZIndex(-1)) while animating.
func (pt *pillTrack) view(tick *ui.Signal[uint64], bg, border s.Color, borderW, radius float32) {
	borderAttr := s.Attr{}
	if borderW > 0 {
		borderAttr = s.Of(s.BorderWidth(borderW), s.BorderColor(border))
	}
	ui.Show(func() bool {
		_ = tick.Get()
		return pt.willDraw()
	}, func() {
		ui.Show(func() bool {
			_ = tick.Get()
			return pt.reduced
		}, func() {
			ui.Box().Key("pill-track-out").Style(
				s.Position(s.Absolute),
				s.Left(func() s.Length { _ = tick.Get(); return s.Offset(pt.fromRect.X) }),
				s.Top(func() s.Length { _ = tick.Get(); return s.Offset(pt.fromRect.Y) }),
				s.Width(func() s.Length { _ = tick.Get(); return s.Px(pt.fromRect.W) }),
				s.Height(func() s.Length { _ = tick.Get(); return s.Px(pt.fromRect.H) }),
				s.Radius(radius), s.Background(bg), borderAttr, s.ZIndex(-1),
				ui.LiveOpacity(func() float32 { _ = tick.Get(); return 1 - pt.raw }),
			).IgnoreInput(true).AccessHidden(true)
			ui.Box().Key("pill-track").Style(
				s.Position(s.Absolute),
				s.Left(func() s.Length { _ = tick.Get(); return s.Offset(pt.toRect.X) }),
				s.Top(func() s.Length { _ = tick.Get(); return s.Offset(pt.toRect.Y) }),
				s.Width(func() s.Length { _ = tick.Get(); return s.Px(pt.toRect.W) }),
				s.Height(func() s.Length { _ = tick.Get(); return s.Px(pt.toRect.H) }),
				s.Radius(radius), s.Background(bg), borderAttr, s.ZIndex(-1),
				ui.LiveOpacity(func() float32 { _ = tick.Get(); return pt.raw }),
			).IgnoreInput(true).AccessHidden(true)
		}, func() {
			ui.Box().Key("pill-track").Style(
				s.Position(s.Absolute), s.Left(0), s.Top(0),
				s.Width(func() s.Length { _ = tick.Get(); return s.Px(pt.drawRect().W) }),
				s.Height(func() s.Length { _ = tick.Get(); return s.Px(pt.drawRect().H) }),
				s.Radius(radius), s.Background(bg), borderAttr, s.ZIndex(-1),
				ui.LivePose(func() s.Transform {
					_ = tick.Get()
					r := pt.drawRect()
					return s.Transform{X: r.X, Y: r.Y}
				}),
			).IgnoreInput(true).AccessHidden(true)
		})
	})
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
	raw        float32
	eased      float32
}

func (h *heroTransition) startOpen(path string, from ui.Rect, fromRad, toRad float32, keyboard bool, now time.Time) {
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
		startedAt:  now,
		duration:   dur,
	}
}

func (h *heroTransition) startClose(path string, from ui.Rect, fromRad, toRad float32, keyboard bool, now time.Time) {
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
		startedAt:  now,
		duration:   dur,
	}
}

func (h *heroTransition) step(now time.Time, instant, reduced bool) (wasActive, stillRunning bool) {
	if !h.active {
		return false, false
	}
	if instant {
		h.active = false
		h.raw, h.eased = 1, 1
		return true, false
	}
	if h.startedAt.IsZero() {
		h.startedAt = now
	}
	dur := h.duration
	if reduced {
		dur = durReduceMotion
	}
	if dur <= 0 {
		h.active = false
		h.raw, h.eased = 1, 1
		return true, false
	}
	raw := clamp01f(float32(now.Sub(h.startedAt)) / float32(dur))
	if raw >= 1 {
		h.active = false
		h.raw, h.eased = 1, 1
		return true, false
	}
	h.raw = raw
	h.eased = motionEase(raw)
	return true, true
}

// viewerStepAnim drives directional photo stepping inside the lightbox and one-up views.
type viewerStepAnim struct {
	active    bool
	dir       int
	prevPath  string
	startedAt time.Time
	duration  time.Duration
	raw       float32
	eased     float32
}

func (st *viewerStepAnim) start(prevPath string, dir int, keyboard bool, now time.Time) {
	if prevPath == "" {
		return
	}
	dur := durViewerStepMouse
	if keyboard {
		dur = durViewerStepKey
	}
	*st = viewerStepAnim{
		active:    true,
		dir:       dir,
		prevPath:  prevPath,
		startedAt: now,
		duration:  dur,
	}
}

func (st *viewerStepAnim) step(now time.Time, instant, reduced bool) (wasActive, stillRunning bool) {
	if !st.active {
		return false, false
	}
	if instant {
		st.active = false
		st.raw, st.eased = 1, 1
		return true, false
	}
	if st.startedAt.IsZero() {
		st.startedAt = now
	}
	dur := st.duration
	if reduced {
		dur = durReduceMotion
	}
	if dur <= 0 {
		st.active = false
		st.raw, st.eased = 1, 1
		return true, false
	}
	raw := clamp01f(float32(now.Sub(st.startedAt)) / float32(dur))
	if raw >= 1 {
		st.active = false
		st.raw, st.eased = 1, 1
		return true, false
	}
	st.raw = raw
	st.eased = motionEase(raw)
	return true, true
}

// reflowGhost holds a card leaving the visible viewport during a library reflow.
type reflowGhost struct {
	card flowCard
	from ui.Rect
}

// flowSnapshot is the cards of the visible window as one arrangement laid
// them out (content coordinates), and where the library was scrolled.
type flowSnapshot struct {
	sig     reflowSig
	cards   map[string]ui.Rect
	scrollY float32
	ok      bool
}

// flowReflowState tracks FLIP geometry for photo wall arrangement, sort, filter, and search changes.
type flowReflowState struct {
	prevInnerW    int
	prevThumbSize int
	sizeChange    bool
	// shown is the last arrangement the visible window laid out outside a
	// reflow, before the one it laid out under another sig: the window may
	// lay out the new arrangement in the same flush, before the reflow's
	// Watch reads what was on screen.
	shown, before flowSnapshot
	fromCards     map[string]ui.Rect
	curCards      map[string]ui.Rect
	scrollY       float32 // where the library was scrolled as this reflow began
	exiting       []reflowGhost
	active        bool
	startedAt     time.Time
	duration      time.Duration
	nextKeyboard  bool
	raw           float32
	eased         float32
}

// remember keeps the arrangement on screen, and the one before it when the
// sig changed.
func (rf *flowReflowState) remember(snap flowSnapshot) {
	if rf.shown.ok && rf.shown.sig != snap.sig {
		rf.before = rf.shown
	}
	rf.shown = snap
}

func (rf *flowReflowState) step(now time.Time, instant, reduced bool) (wasActive, stillRunning bool) {
	if !rf.active {
		return false, false
	}
	if instant {
		rf.active = false
		rf.exiting = nil
		rf.raw, rf.eased = 1, 1
		return true, false
	}
	if rf.startedAt.IsZero() {
		rf.startedAt = now
	}
	dur := rf.duration
	if reduced {
		dur = durReduceMotion
	}
	if dur <= 0 {
		rf.active = false
		rf.exiting = nil
		rf.raw, rf.eased = 1, 1
		return true, false
	}
	raw := clamp01f(float32(now.Sub(rf.startedAt)) / float32(dur))
	if raw >= 1 {
		rf.active = false
		rf.exiting = nil
		rf.raw, rf.eased = 1, 1
		return true, false
	}
	rf.raw = raw
	if rf.sizeChange {
		rf.eased = motionEase(raw)
	} else {
		rf.eased = reflowEase(raw)
	}
	return true, true
}

// heroBitmap returns an already-cached bitmap for p without triggering heavy
// full-resolution decodes during active hero open/close animation frames.
func (a *app) heroBitmap(p *Photo, want int) (*ui.Bitmap, bool) {
	if b := a.gifFrame(p, want); b != nil {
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

// registerPhotoEl remembers the mounted picture box of path so hero transitions
// can read its live screen bounds on demand.
func (a *app) registerPhotoEl(path string, el ui.Element) {
	if a.photoEls == nil {
		a.photoEls = make(map[string]ui.Element)
	}
	a.photoEls[path] = el
	ui.OnCleanup(func() {
		if a.photoEls[path] == el {
			delete(a.photoEls, path)
		}
	})
}

// photoRect returns the live screen bounds of a card's picture box, if mounted.
func (a *app) photoRect(path string) (ui.Rect, bool) {
	if el, ok := a.photoEls[path]; ok && el.Valid() {
		if r := el.LayoutBounds(); r.W > 0 && r.H > 0 {
			return r, true
		}
	}
	if r, ok := a.photoRects[path]; ok && r.W > 0 && r.H > 0 {
		return r, true
	}
	return ui.Rect{}, false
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
	if keyboard || !el.Valid() {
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
func (a *app) modalContainer(key string, width float32, fn func()) {
	c := ui.Current()
	attrs := []s.Attr{s.Width(width), s.Gap(10)}
	if a.hasRendered {
		dur := durPanelMouse
		if a.modalKeyboard {
			dur = durPanelKey
		}
		var ox, oy float32 = 0, -10
		if !a.modalKeyboard && a.modalOrigin.W > 0 && a.modalOrigin.H > 0 && c != nil {
			sz := c.Size().Peek()
			ox = clamp32((a.modalOrigin.X+a.modalOrigin.W/2)-sz.Width/2, -180, 180)
			oy = clamp32((a.modalOrigin.Y+a.modalOrigin.H/2)-sz.Height/2, -140, 140)
		}
		attrs = append(attrs,
			s.Enter(s.X(ox), s.Y(oy), s.Scale(0.92), s.Opacity(0)),
			s.Exit(s.X(ox*0.6), s.Y(oy*0.6), s.Scale(0.95), s.Opacity(0)),
			ui.Animate(&ui.Transition{
				Animation:    ui.Animation{Duration: dur, Ease: motionEase},
				Pose:         true,
				Opacity:      true,
				ExitDuration: 160 * time.Millisecond,
			}),
		)
	}
	ui.Column().Key(key).Style(attrs...).Children(fn)
}

func (a *app) openPhotoFrom(path string, keyboard bool) {
	var src ui.Rect
	if a.oneUpHero.active && a.oneUpHero.closing && a.oneUpHero.curRect.W > 0 {
		src = a.oneUpHero.curRect
	} else if r, ok := a.photoRect(path); ok {
		src = r
	}
	a.current.Set(path)
	a.mode.Set(2)
	a.editOpen.Set(false)
	a.oneUpStep = viewerStepAnim{}
	if a.hasRendered && src.W > 0 && src.H > 0 {
		a.oneUpHero.startOpen(path, src, 4, 0, keyboard, a.now())
		a.kickAnim()
	} else {
		a.oneUpHero.active = false
	}
}

func (a *app) closeOneUp(keyboard bool) {
	closingPath := a.current.Peek()
	startRect := a.oneUpDispRect
	if a.oneUpHero.active && !a.oneUpHero.closing && a.oneUpHero.curRect.W > 0 {
		startRect = a.oneUpHero.curRect
	}
	a.mode.Set(0)
	a.editOpen.Set(false)
	a.draftFor = ""
	a.oneUpStep = viewerStepAnim{}
	if a.hasRendered && startRect.W > 0 && startRect.H > 0 && closingPath != "" {
		a.oneUpHero.startClose(closingPath, startRect, 0, 4, keyboard, a.now())
		a.kickAnim()
	} else {
		a.oneUpHero.active = false
	}
}

func (a *app) lightboxCloseOverlay() {
	c := ui.Current()
	size := c.Size()
	ui.Show(func() bool {
		_ = a.animTick.Get()
		return a.lightHero.active && a.lightHero.closing && !a.lightbox.Get()
	}, func() {
		path := a.lightHero.path
		p := a.photoByPath(path)
		if p == nil {
			return
		}
		from := a.lightHero.fromRect

		ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0),
			s.Width(func() s.Length { return s.Px(size.Get().Width) }),
			s.Height(func() s.Length { return s.Px(size.Get().Height) }),
			s.Background(func() s.Color {
				_ = a.animTick.Get()
				bgOp := fadeOutEarly(a.lightHero.raw)
				if reducedMotion() {
					bgOp = 1 - a.lightHero.raw
				}
				return viewerBgColor.Alpha(bgOp)
			}),
		).IgnoreInput(true).AccessHidden(true).Children(func() {
			bmpMemo := ui.NewMemoFunc(func() *ui.Bitmap {
				_ = a.thumbRev.Get()
				sz := size.Get()
				b, _ := a.heroBitmap(p, previewFor(sz.Width, sz.Height, 1))
				return b
			}, func(x, y *ui.Bitmap) bool { return x == y })

			ui.Show(func() bool { return bmpMemo.Get() != nil }, func() {
				reduced := reducedMotion()
				targetRect, hasTarget := a.photoRect(path)
				winH := size.Peek().Height
				hasVisibleTarget := !reduced && hasTarget && targetRect.W > 0 && targetRect.H > 0 &&
					targetRect.Y+targetRect.H > titlebarHeight &&
					targetRect.Y < winH-statusbarHeight

				if reduced {
					ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Style(
						s.Position(s.Absolute), s.Left(from.X), s.Top(from.Y), s.Width(from.W), s.Height(from.H),
						ui.LiveOpacity(func() float32 {
							_ = a.animTick.Get()
							a.lightHero.curRect = from
							return 1 - a.lightHero.raw
						}),
					)
				} else if hasVisibleTarget {
					ui.Box().Style(
						s.Position(s.Absolute),
						s.Left(func() s.Length {
							_ = a.animTick.Get()
							cur := rectLerp(from, targetRect, a.lightHero.eased)
							a.lightHero.curRect = cur
							return s.Offset(cur.X)
						}),
						s.Top(func() s.Length {
							_ = a.animTick.Get()
							cur := rectLerp(from, targetRect, a.lightHero.eased)
							return s.Offset(cur.Y)
						}),
						s.Width(func() s.Length {
							_ = a.animTick.Get()
							cur := rectLerp(from, targetRect, a.lightHero.eased)
							return s.Px(cur.W)
						}),
						s.Height(func() s.Length {
							_ = a.animTick.Get()
							cur := rectLerp(from, targetRect, a.lightHero.eased)
							return s.Px(cur.H)
						}),
						s.Radius(func() float32 {
							_ = a.animTick.Get()
							return lerp32(a.lightHero.fromRadius, a.lightHero.toRadius, a.lightHero.eased)
						}),
						s.Overflow(s.Clip),
					).Children(func() {
						ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				} else {
					ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Style(
						s.Position(s.Absolute), s.Left(from.X), s.Top(from.Y), s.Width(from.W), s.Height(from.H),
						s.Radius(func() float32 { _ = a.animTick.Get(); return 4 * a.lightHero.eased }),
						ui.LiveOpacity(func() float32 {
							_ = a.animTick.Get()
							a.lightHero.curRect = from
							return 1 - a.lightHero.raw
						}),
						ui.LivePose(func() s.Transform {
							_ = a.animTick.Get()
							sc := lerp32(1, 0.86, a.lightHero.eased)
							return s.Transform{Scale: sc, OriginX: s.Frac(0.5), OriginY: s.Frac(0.5)}
						}),
					)
				}
			})
		})
	})
}

func (a *app) oneUpCloseOverlay() {
	ui.Show(func() bool {
		_ = a.animTick.Get()
		return a.oneUpHero.active && a.oneUpHero.closing && a.mode.Get() != 2
	}, func() {
		path := a.oneUpHero.path
		p := a.photoByPath(path)
		if p == nil || !a.contentBoxEl.Valid() {
			return
		}
		box := a.contentBoxEl.LayoutBounds()
		if box.W <= 0 || box.H <= 0 {
			return
		}
		bmpMemo := ui.NewMemoFunc(func() *ui.Bitmap {
			_ = a.thumbRev.Get()
			b, _ := a.photoBitmap(p, previewFor(box.W, box.H, 1))
			return b
		}, func(x, y *ui.Bitmap) bool { return x == y })

		ui.Show(func() bool { return bmpMemo.Get() != nil }, func() {
			from := a.oneUpHero.fromRect
			fromLocal := ui.Rect{X: from.X - box.X, Y: from.Y - box.Y, W: from.W, H: from.H}
			reduced := reducedMotion()
			targetRect, hasTarget := a.photoRect(path)
			hasVisibleTarget := !reduced && hasTarget && targetRect.W > 0 && targetRect.H > 0 &&
				targetRect.Y+targetRect.H > box.Y && targetRect.Y < box.Y+box.H

			if reduced {
				ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Style(
					s.Position(s.Absolute), s.Left(fromLocal.X), s.Top(fromLocal.Y), s.Width(fromLocal.W), s.Height(fromLocal.H),
					ui.LiveOpacity(func() float32 {
						_ = a.animTick.Get()
						a.oneUpHero.curRect = from
						return 1 - a.oneUpHero.raw
					}),
				).IgnoreInput(true).AccessHidden(true)
			} else if hasVisibleTarget {
				dstLocal := ui.Rect{
					X: targetRect.X - box.X,
					Y: targetRect.Y - box.Y,
					W: targetRect.W,
					H: targetRect.H,
				}
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Left(func() s.Length {
						_ = a.animTick.Get()
						curLocal := rectLerp(fromLocal, dstLocal, a.oneUpHero.eased)
						a.oneUpHero.curRect = ui.Rect{X: box.X + curLocal.X, Y: box.Y + curLocal.Y, W: curLocal.W, H: curLocal.H}
						return s.Offset(curLocal.X)
					}),
					s.Top(func() s.Length {
						_ = a.animTick.Get()
						curLocal := rectLerp(fromLocal, dstLocal, a.oneUpHero.eased)
						return s.Offset(curLocal.Y)
					}),
					s.Width(func() s.Length {
						_ = a.animTick.Get()
						curLocal := rectLerp(fromLocal, dstLocal, a.oneUpHero.eased)
						return s.Px(curLocal.W)
					}),
					s.Height(func() s.Length {
						_ = a.animTick.Get()
						curLocal := rectLerp(fromLocal, dstLocal, a.oneUpHero.eased)
						return s.Px(curLocal.H)
					}),
					s.Radius(func() float32 {
						_ = a.animTick.Get()
						return lerp32(a.oneUpHero.fromRadius, a.oneUpHero.toRadius, a.oneUpHero.eased)
					}),
					s.Overflow(s.Clip),
				).IgnoreInput(true).AccessHidden(true).Children(func() {
					ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			} else {
				ui.Image(func() ui.ImageSource { return bmpMemo.Get() }).Style(
					s.Position(s.Absolute), s.Left(fromLocal.X), s.Top(fromLocal.Y), s.Width(fromLocal.W), s.Height(fromLocal.H),
					s.Radius(func() float32 { _ = a.animTick.Get(); return 4 * a.oneUpHero.eased }),
					ui.LiveOpacity(func() float32 {
						_ = a.animTick.Get()
						a.oneUpHero.curRect = from
						return 1 - a.oneUpHero.raw
					}),
					ui.LivePose(func() s.Transform {
						_ = a.animTick.Get()
						sc := lerp32(1, 0.88, a.oneUpHero.eased)
						return s.Transform{Scale: sc, OriginX: s.Frac(0.5), OriginY: s.Frac(0.5)}
					}),
				).IgnoreInput(true).AccessHidden(true)
			}
		})
	})
}
