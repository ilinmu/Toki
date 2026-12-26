package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func motionTestApp(t *testing.T, count int) (*app, *ui.Tester, []string) {
	t.Helper()
	a := testApp(t)
	dir := t.TempDir()
	var paths []string
	for i := 0; i < count; i++ {
		p := writePNG(t, dir, fmt.Sprintf("pic-%02d.png", i), 120, 80+((i%3)*20), uint8(20+i*15))
		paths = append(paths, p)
	}
	a.lib.AddFolder(dir)
	a.scanFolder(dir, nil)
	for i, ph := range a.lib.Snapshot() {
		ph.TakenUnix -= int64(i * 3600)
		if i == 0 {
			ph.Favorite = true
		}
		if i == 1 {
			ph.Stars = 5
		}
		key := thumbKey(ph.Path, ph.ModUnix, 480, ph.Edit)
		a.thumbs.make(thumbJob{key: key, path: ph.Path, mod: ph.ModUnix, size: 480, edit: ph.Edit})
	}
	a.rebuild()
	view := ui.NewTester(a.view, 1180, 760)
	view.Frame()
	view.Frame()
	return a, view, paths
}

// Item 1: Sidebar, toolbar filter, arrangement, and thumb size capsules + rapid interruption + ReduceMotion.
func TestMotionItem1PillCapsules(t *testing.T) {
	a, view, _ := motionTestApp(t, 4)

	// Sidebar navigation click starts vertical capsule with lead/trail stretch & ~15% x-compression.
	if err := view.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !a.sidebarPill.animating {
		t.Fatal("sidebar pill did not animate on nav change")
	}
	view.Advance(durPillMouse / 2)
	view.Frame()
	if !a.sidebarPill.animating {
		t.Fatal("sidebar pill settled too early")
	}
	// Interrupt mid-flight by clicking another nav item.
	if err := view.Click("星标照片"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !a.sidebarPill.animating || a.nav.Peek() != "stars" {
		t.Fatalf("mid-flight interruption failed: animating=%v nav=%q", a.sidebarPill.animating, a.nav.Peek())
	}
	view.Advance(durPillMouse + 40*time.Millisecond)
	view.Frame()
	if a.sidebarPill.animating {
		t.Fatal("sidebar pill did not settle after duration")
	}

	// Toolbar filter chips horizontal pill.
	if err := view.Click("全部照片"); err != nil {
		t.Fatal(err)
	}
	view.Advance(durPillMouse + 40*time.Millisecond)
	view.Frame()
	if err := view.Click("四星以上"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !a.filterPill.animating {
		t.Fatal("filter pill did not animate")
	}
	view.Advance(durPillMouse + 40*time.Millisecond)
	view.Frame()
	if a.filterPill.animating {
		t.Fatal("filter pill did not settle")
	}

	// Keyboard arrangement shortcut (⌘2) uses shorter keyboard duration (200ms).
	view.Key(ui.Cmd, ui.Key2)
	view.Frame()
	if !a.arrangePill.animating || a.arrangePill.duration != durPillKey {
		t.Fatalf("keyboard arrangement pill animating=%v dur=%v, want %v", a.arrangePill.animating, a.arrangePill.duration, durPillKey)
	}
	view.Advance(durPillKey + 30*time.Millisecond)
	view.Frame()
	if a.arrangePill.animating {
		t.Fatal("arrangement pill did not settle")
	}

	// Wait for reflow before clicking thumb size segmented control.
	view.Advance(durReflowKey + 30*time.Millisecond)
	view.Frame()

	// Thumb size segmented control pill.
	if err := view.Click("大"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !a.thumbSizePill.animating {
		t.Fatal("thumbSizePill did not animate")
	}
	view.Advance(durPillMouse + 40*time.Millisecond)
	view.Frame()
	if a.thumbSizePill.animating {
		t.Fatal("thumbSizePill did not settle")
	}

	// ReduceMotion: capsule completes within 150ms fade without displacement.
	view.SetPreferences(ui.Preferences{ReduceMotion: true})
	if err := view.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !a.sidebarPill.animating {
		t.Fatal("ReduceMotion sidebar switch should run 150ms fade")
	}
	view.Advance(durReduceMotion + 20*time.Millisecond)
	view.Frame()
	if a.sidebarPill.animating {
		t.Fatal("ReduceMotion sidebar fade did not settle in 150ms")
	}
}

// Item 2: Card <-> Lightbox hero open, Esc close, interruption, scrolled fallback, light/dark, ReduceMotion.
func TestMotionItem2CardToLightbox(t *testing.T) {
	a, view, paths := motionTestApp(t, 6)

	// Open via double-click on first card.
	rect, ok := view.Find("pic-00.png")
	if !ok {
		t.Fatal("missing first card")
	}
	view.ClickCount(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2}, 2)
	view.Frame()
	if !a.lightbox.Peek() || !a.lightHero.active || a.lightHero.closing {
		t.Fatalf("expected opening hero transition: lightbox=%v active=%v closing=%v", a.lightbox.Peek(), a.lightHero.active, a.lightHero.closing)
	}

	// Interrupt mid-open with Esc (keyboard close duration).
	view.Advance(durExpandMouse / 2)
	view.Frame()
	view.Key(0, ui.KeyEscape)
	view.Frame()
	if a.lightbox.Peek() || !a.lightHero.active || !a.lightHero.closing || a.lightHero.duration != durExpandKey {
		t.Fatalf("expected closing hero after Esc: lightbox=%v active=%v closing=%v dur=%v", a.lightbox.Peek(), a.lightHero.active, a.lightHero.closing, a.lightHero.duration)
	}
	view.Advance(durExpandKey + 30*time.Millisecond)
	view.Frame()
	if a.lightHero.active {
		t.Fatal("closing hero did not settle")
	}

	// Light mode & ReduceMotion fallback + scrolled/missing target fallback.
	a.toggleTheme()
	view.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.openViewer(paths[5])
	view.Frame()
	if !a.lightHero.active {
		t.Fatal("ReduceMotion lightbox open should run 150ms fade")
	}
	view.Advance(durReduceMotion + 20*time.Millisecond)
	view.Frame()
	if a.lightHero.active {
		t.Fatal("ReduceMotion lightbox open did not settle in 150ms")
	}
	// Delete card rect to simulate offscreen card on close.
	delete(a.photoEls, paths[5])
	delete(a.photoRects, paths[5])
	view.Key(0, ui.KeyEscape)
	view.Frame()
	view.Advance(durReduceMotion + 20*time.Millisecond)
	view.Frame()
	if a.lightHero.active {
		t.Fatal("ReduceMotion lightbox close did not settle")
	}
}

// Item 3: Viewer directional stepping, rapid interruption, filmstrip pill, and zoom reset spring.
func TestMotionItem3ViewerSteppingAndZoom(t *testing.T) {
	a, view, paths := motionTestApp(t, 6)
	a.openViewer(paths[0])
	view.Advance(durExpandMouse + 40*time.Millisecond)
	view.Frame()

	// Keyboard right step.
	view.Key(0, ui.KeyRight)
	view.Frame()
	if !a.viewerStep.active || a.viewerStep.dir != 1 || a.viewerStep.duration != durViewerStepKey {
		t.Fatalf("viewer step unexpected: %+v", a.viewerStep)
	}
	if !a.filmPill.animating {
		t.Fatal("filmPill did not start animating on step")
	}
	// Rapid consecutive stepping mid-transition without locking input.
	view.Advance(40 * time.Millisecond)
	view.Frame()
	view.Key(0, ui.KeyRight)
	view.Frame()
	if a.current.Peek() != paths[2] || !a.viewerStep.active {
		t.Fatalf("rapid step failed: current=%q active=%v", a.current.Peek(), a.viewerStep.active)
	}
	view.Advance(durViewerStepKey + 150*time.Millisecond)
	view.Frame()
	if a.viewerStep.active {
		t.Fatal("viewer step did not settle")
	}

	// Zoom in with wheel, then reset smoothly with Key0.
	view.Wheel(ui.Point{X: 590, Y: 380}, 0, -1, false, 0)
	view.Frame()
	if a.lightZoom <= 1 {
		t.Fatalf("wheel did not zoom in: %v", a.lightZoom)
	}
	view.Advance(500 * time.Millisecond)
	view.Frame()
	view.Key(0, ui.Key0)
	view.Frame()
	if a.lightZoom != 1 || !a.lightAnimating {
		t.Fatalf("Key0 should spring zoom back smoothly: zoom=%v animating=%v", a.lightZoom, a.lightAnimating)
	}
	view.Advance(800 * time.Millisecond)
	view.Frame()

	// Under ReduceMotion, Key0 snaps immediately.
	view.Wheel(ui.Point{X: 590, Y: 380}, 0, -1, false, 0)
	view.Frame()
	view.SetPreferences(ui.Preferences{ReduceMotion: true})
	view.Key(0, ui.Key0)
	view.Frame()
	if a.lightAnimating || a.lightZoomShown != 1 {
		t.Fatalf("ReduceMotion zoom reset did not snap: animating=%v shown=%v", a.lightAnimating, a.lightZoomShown)
	}
}

// Item 4: Layout reflow (grid<->masonry, search filter) and static window-resize exemption.
func TestMotionItem4ReflowAndResizeExemption(t *testing.T) {
	a, view, _ := motionTestApp(t, 8)

	// Static window resize must NOT trigger layout reflow animation.
	view.Resize(960, 760)
	view.Frame()
	if a.flowReflow.active {
		t.Fatal("window resize triggered reflow animation (violates static exemption)")
	}
	view.Resize(1180, 760)
	view.Frame()
	if a.flowReflow.active {
		t.Fatal("window resize back triggered reflow animation")
	}

	// Grid -> Masonry via ⌘2 triggers reflow.
	view.Key(ui.Cmd, ui.Key2)
	view.Frame()
	if !a.flowReflow.active || a.flowReflow.duration != durReflowKey {
		t.Fatalf("masonry switch did not trigger reflow: active=%v dur=%v", a.flowReflow.active, a.flowReflow.duration)
	}
	view.Advance(durReflowKey / 2)
	view.Frame()
	if len(a.flowReflow.curCards) == 0 {
		t.Fatal("curCards empty mid-reflow")
	}
	view.Advance(durReflowKey)
	view.Frame()
	if a.flowReflow.active {
		t.Fatal("reflow did not settle")
	}

	// Live query filtering produces exiting ghosts and settles.
	a.query.Set("pic-00")
	view.Frame()
	if !a.flowReflow.active || len(a.flowReflow.exiting) == 0 {
		t.Fatalf("query filter did not track exiting cards: active=%v exiting=%d", a.flowReflow.active, len(a.flowReflow.exiting))
	}
	view.Advance(durReflowMouse + 40*time.Millisecond)
	view.Frame()
	if a.flowReflow.active {
		t.Fatal("filter reflow did not settle")
	}
}

// Item 5: Command palette (⌘⇧K) open, arrow navigation, highlight pill, and live query reflow.
func TestMotionItem5CommandPalette(t *testing.T) {
	a, view, _ := motionTestApp(t, 5)

	view.Key(ui.Cmd|ui.Shift, ui.KeyK)
	view.Frame()
	if !a.commandOpen.Peek() {
		t.Fatal("⌘⇧K did not open command palette")
	}
	view.Advance(durPanelKey + 40*time.Millisecond)
	view.Frame()

	view.Key(0, ui.KeyDown)
	view.Frame()
	if a.commandSel.Peek() != 1 || !a.commandPill.animating {
		t.Fatalf("KeyDown did not advance commandPill: sel=%d animating=%v", a.commandSel.Peek(), a.commandPill.animating)
	}
	view.Advance(durPillKey + 30*time.Millisecond)
	view.Frame()

	view.Type("pic-03")
	view.Frame()
	if a.commandSel.Peek() != 0 {
		t.Fatalf("typing query did not reset commandSel: %d", a.commandSel.Peek())
	}
	view.Key(0, ui.KeyEscape)
	view.Frame()
	if a.commandOpen.Peek() {
		t.Fatal("Escape did not close command palette")
	}
}

// Item 6: Card <-> One-Up detail view within center pane.
func TestMotionItem6CardToOneUp(t *testing.T) {
	a, view, paths := motionTestApp(t, 4)

	a.openPhotoFrom(paths[0], false)
	view.Frame()
	if a.mode.Peek() != 2 || !a.oneUpHero.active || a.oneUpHero.closing {
		t.Fatalf("oneUp did not start opening hero: mode=%d hero=%+v", a.mode.Peek(), a.oneUpHero)
	}
	view.Advance(durExpandMouse + 40*time.Millisecond)
	view.Frame()
	if a.oneUpHero.active {
		t.Fatal("oneUp open hero did not settle")
	}

	// Return via Esc.
	view.Key(0, ui.KeyEscape)
	view.Frame()
	if a.mode.Peek() != 0 || !a.oneUpHero.active || !a.oneUpHero.closing {
		t.Fatalf("Esc did not trigger oneUp close hero: mode=%d hero=%+v", a.mode.Peek(), a.oneUpHero)
	}
	view.Advance(durExpandKey + 40*time.Millisecond)
	view.Frame()
	if a.oneUpHero.active {
		t.Fatal("oneUp close hero did not settle")
	}
}

// Item 7: Right inspector toggle, edit panel toggle, and <1000px responsive breakpoint static exemption.
func TestMotionItem7InspectorAndEditPanel(t *testing.T) {
	a, view, paths := motionTestApp(t, 3)

	// Toggle inspector via ⇧⌘I.
	view.Key(ui.Cmd|ui.Shift, ui.KeyI)
	view.Frame()
	if a.inspectorOpen.Peek() {
		t.Fatal("⇧⌘I did not hide inspector")
	}
	view.Advance(durPanelKey + 40*time.Millisecond)
	view.Frame()
	view.Key(ui.Cmd|ui.Shift, ui.KeyI)
	view.Frame()
	if !a.inspectorOpen.Peek() {
		t.Fatal("⇧⌘I did not reopen inspector")
	}
	view.Advance(durPanelKey + 40*time.Millisecond)
	view.Frame()

	// Crossing 1000px breakpoint hides inspector statically with zero frame-pending animation.
	view.Resize(960, 760)
	view.Frame()
	if view.HasText("选择一张照片") {
		t.Fatal("narrow window still showed inspector")
	}
	if view.FrameRequested() {
		t.Fatal("breakpoint resize triggered pending animation frames")
	}
	view.Resize(1180, 760)
	view.Frame()
	if !view.HasText("选择一张照片") {
		t.Fatal("wide window did not restore inspector")
	}

	// Open edit panel inside one-up.
	a.openPhotoFrom(paths[0], false)
	view.Advance(durExpandMouse + 40*time.Millisecond)
	view.Frame()
	if err := view.Click("编辑这张照片"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !a.editOpen.Peek() {
		t.Fatal("clicking edit button did not open edit panel")
	}
	view.Advance(durPanelMouse + 40*time.Millisecond)
	view.Frame()
}

// Item 8: Statusbar batch actions, inspector tri-state switch, and tag add/remove reflow.
func TestMotionItem8StatusbarAndInspector(t *testing.T) {
	a, view, paths := motionTestApp(t, 3)

	// Empty selection -> 1 selection -> 2 selections -> add/remove tag -> clear.
	a.choosePhoto(paths[0], false)
	view.Frame()
	if !view.HasText("打星") || !view.HasText("文件名") {
		t.Fatalf("single selection did not show batch bar and inspector photo: %q", view.Texts())
	}
	a.choosePhoto(paths[1], true)
	view.Frame()
	if !view.HasText("批量操作") {
		t.Fatalf("multi selection did not switch inspector to batch panel: %q", view.Texts())
	}

	// Switch back to single, add and remove a tag.
	a.choosePhoto(paths[0], false)
	view.Frame()
	ph := a.lib.Get(paths[0])
	ph.Tags = append(ph.Tags, "风景", "海边")
	a.save()
	a.viewKey = ""
	view.Frame()
	if !view.HasText("风景") || !view.HasText("海边") {
		t.Fatal("added tags not visible in inspector")
	}
	a.removeTag(ph, 0)
	view.Frame()
	view.Advance(250 * time.Millisecond)
	view.Frame()
	if view.HasText("风景") || !view.HasText("海边") {
		t.Fatal("tag removal did not reflow cleanly")
	}
}

// Item 9: Control-anchored modals & update pill -> update dialog.
func TestMotionItem9ControlAnchoredModals(t *testing.T) {
	a, view, _ := motionTestApp(t, 2)

	// Seed an available update so updatePill appears in titlebar.
	a.updAvail = &remoteUpdate{Version: "9.9.9", Notes: "## 更新\n- 优化过渡"}
	a.updPhase.Set(updateFound)
	view.Frame()

	if err := view.Click("有新版本 9.9.9"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !a.updOpen.Peek() || a.modalOrigin.W <= 0 {
		t.Fatalf("update pill did not capture modalOrigin: open=%v origin=%+v", a.updOpen.Peek(), a.modalOrigin)
	}
	view.Advance(durPanelMouse + 40*time.Millisecond)
	view.Frame()
	view.Key(0, ui.KeyEscape)
	view.Frame()
	if a.updOpen.Peek() {
		t.Fatal("Esc did not close update modal")
	}

	// Open settings modal from gear button and close via 完成.
	if err := view.Click("设置"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !a.settingsOpen.Peek() || a.modalOrigin.W <= 0 {
		t.Fatalf("settings button did not capture modalOrigin: open=%v origin=%+v", a.settingsOpen.Peek(), a.modalOrigin)
	}
	view.Advance(durPanelMouse + 40*time.Millisecond)
	view.Frame()
	if err := view.Click("完成"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if a.settingsOpen.Peek() {
		t.Fatal("完成 did not close settings modal")
	}
}

// Item 10: Edit panel sub-tabs capsule & directional switch + screen reader accessibility.
func TestMotionItem10EditTabsAndAccessibility(t *testing.T) {
	a, view, paths := motionTestApp(t, 2)
	view.UseScreenReader()
	a.openPhotoFrom(paths[0], false)
	a.openEditPanel(a.lib.Get(paths[0]))
	view.Advance(durExpandMouse + 40*time.Millisecond)
	view.Frame()

	if err := view.Click("色彩"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if a.editTab.Peek() != 2 || a.editTabDir != 1 || !a.editTabPill.animating {
		t.Fatalf("edit tab switch failed: tab=%d dir=%d pillAnim=%v", a.editTab.Peek(), a.editTabDir, a.editTabPill.animating)
	}
	if !view.HasText("曝光") {
		t.Fatal("color controls did not appear")
	}
	view.Advance(durPillMouse + 40*time.Millisecond)
	view.Frame()

	// Keyboard left arrow moves back to 旋转翻转.
	view.Key(0, ui.KeyLeft)
	view.Frame()
	if a.editTab.Peek() != 1 || a.editTabDir != -1 {
		t.Fatalf("keyboard left arrow on edit tabs failed: tab=%d dir=%d", a.editTab.Peek(), a.editTabDir)
	}
	if !view.HasText("左转 90°") {
		t.Fatal("rotate controls did not appear")
	}

	// Verify accessibility roles stay intact.
	if _, ok := view.AccessByRole(ui.RoleTab, "旋转翻转"); !ok {
		t.Fatal("missing RoleTab accessibility node for edit tab")
	}
}

// Section 5 edge cases: empty list, long/short text, missing thumbnails, first/last item, scrolled list, dark/light, ReduceMotion, screen reader.
func TestMotionSection5EdgeCases(t *testing.T) {
	// 1. Empty library: nav/filter/command/inspector/resize do not panic or hang.
	empty := testApp(t)
	emptyView := ui.NewTester(empty.view, 1180, 760)
	emptyView.UseScreenReader()
	emptyView.Frame()
	emptyView.Frame()
	if err := emptyView.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	emptyView.Advance(durPillMouse + 40*time.Millisecond)
	emptyView.Frame()
	emptyView.Key(ui.Cmd|ui.Shift, ui.KeyK)
	emptyView.Frame()
	emptyView.Key(0, ui.KeyEscape)
	emptyView.Frame()
	emptyView.Resize(900, 700)
	emptyView.Frame()

	// 2. Long & short text, missing thumbnails (no prebuilt cache), first/last wrap-around, scrolled list, light/dark.
	a := testApp(t)
	dir := t.TempDir()
	shortPath := writePNG(t, dir, "a.png", 60, 40, 20)
	longPath := writePNG(t, dir, "very-long-photo-name-for-continuous-transition-edge-case-check.png", 60, 40, 200)
	a.lib.AddFolder(dir)
	a.scanFolder(dir, nil)
	a.lib.CreateAlbumWith("这是一个很长的相册名称用来测试侧边栏胶囊过渡边界", "desc")
	a.lib.CreateAlbumWith("X", "")
	for i, ph := range a.lib.Snapshot() {
		ph.TakenUnix -= int64(i * 1000)
		ph.Tags = append(ph.Tags, "a", "这是一个非常长的标签名称用于测试胶囊重排")
	}
	a.rebuild()

	view := ui.NewTester(a.view, 1180, 760)
	view.UseScreenReader()
	view.Frame()
	view.Frame()

	// Switch between short and long album names in sidebar.
	if err := view.Click("这是一个很长的相册名称用来测试侧边栏胶囊过渡边界"); err != nil {
		t.Fatal(err)
	}
	view.Advance(durPillMouse + 40*time.Millisecond)
	view.Frame()
	if err := view.Click("X"); err != nil {
		t.Fatal(err)
	}
	view.Advance(durPillMouse + 40*time.Millisecond)
	view.Frame()
	if err := view.Click("全部照片"); err != nil {
		t.Fatal(err)
	}
	view.Advance(durPillMouse + 40*time.Millisecond)
	view.Frame()

	// Open first item (missing/uncached preview) in lightbox, step backward to last item (wrap-around), then Esc.
	a.openViewer(shortPath)
	view.Advance(durExpandMouse + 40*time.Millisecond)
	view.Frame()
	view.Key(0, ui.KeyLeft)
	view.Advance(durViewerStepKey + 40*time.Millisecond)
	view.Frame()
	if a.current.Peek() != longPath {
		t.Fatalf("wrapping left from first item gave %q, want %q", a.current.Peek(), longPath)
	}
	view.Key(0, ui.KeyEscape)
	view.Advance(durExpandKey + 40*time.Millisecond)
	view.Frame()

	// Scrolled list + light mode + ReduceMotion.
	a.libScroll.ScrollTo(0, 300)
	a.toggleTheme()
	view.SetDark(false)
	view.SetPreferences(ui.Preferences{ReduceMotion: true})
	view.Frame()
	a.openViewer(longPath)
	view.Advance(durReduceMotion + 20*time.Millisecond)
	view.Frame()
	view.Key(0, ui.KeyEscape)
	view.Advance(durReduceMotion + 20*time.Millisecond)
	view.Frame()
	if a.lightHero.active || a.lightbox.Peek() {
		t.Fatalf("scrolled light/ReduceMotion close did not settle: active=%v lightbox=%v", a.lightHero.active, a.lightbox.Peek())
	}
}

// Covers Issues 1, 3, 6, 7, 8 fixes:
// - Short-side-aware sharp thumbnails & high-res LatestBitmap reuse
// - Inline update checking inside Settings without opening a second modal
// - Local file deletion sync/pruneIn & titlebar sync button
func TestFixesSharpThumbsInlineUpdateAndSync(t *testing.T) {
	// Issue 8: short-side-aware thumbFitSize keeps portrait & wide photos >= 360px on short side.
	w1, h1 := thumbFitSize(4000, 2250, 360)
	if w1 != 640 || h1 != 360 {
		t.Fatalf("16:9 thumbFitSize(4000,2250,360) = %dx%d, want 640x360", w1, h1)
	}
	w2, h2 := thumbFitSize(2250, 4000, 360)
	if w2 != 360 || h2 != 640 {
		t.Fatalf("9:16 thumbFitSize(2250,4000,360) = %dx%d, want 360x640", w2, h2)
	}

	a, view, paths := motionTestApp(t, 3)
	a.setThumbSize(0)
	if got := a.thumbPixels(); got != 360 {
		t.Fatalf("small thumbPixels() = %d, want 360", got)
	}
	// Cached 480px bitmap satisfies small (360px) request immediately via LatestBitmap.
	if bmp, ok := a.thumbs.BitmapMode(paths[0], a.lib.Get(paths[0]).ModUnix, 360, EditState{}, true); !ok || bmp == nil {
		t.Fatal("expected sharper 480px cached bitmap to satisfy small 360px request")
	}

	// Issue 6: Clicking 检查更新… inside Settings keeps Settings open and updOpen closed.
	a.upd = &fakeUpdates{enabled: true, up: &remoteUpdate{Version: "0.9.9", Notes: "- 同步与画质优化"}}
	a.dispatch = func(fn func()) { fn() }
	if err := view.Click("设置"); err != nil {
		t.Fatal(err)
	}
	view.Advance(durPanelMouse + 30*time.Millisecond)
	view.Frame()
	if err := view.Click("检查更新…"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !a.settingsOpen.Peek() || a.updOpen.Peek() {
		t.Fatalf("inline update check opened separate modal: settingsOpen=%v updOpen=%v", a.settingsOpen.Peek(), a.updOpen.Peek())
	}
	if !view.HasText("发现新版本 0.9.9") {
		t.Fatalf("inline update result not shown inside settings: %q", view.Texts())
	}
	if err := view.Click("完成"); err != nil {
		t.Fatal(err)
	}
	view.Frame()

	// Issue 7: Deleting a local file and running pruneIn removes it from library and view.
	dir := a.lib.FolderList()[0]
	if err := os.Remove(paths[0]); err != nil {
		t.Fatal(err)
	}
	if gone := a.pruneIn(dir); gone != 1 {
		t.Fatalf("pruneIn(%q) = %d, want 1", dir, gone)
	}
	a.rebuild()
	view.Frame()
	if a.lib.Get(paths[0]) != nil || len(a.photos) != 2 {
		t.Fatalf("deleted photo still in library: len(photos)=%d", len(a.photos))
	}
	// Titlebar sync button exists and is clickable.
	if _, ok := view.AccessNamed("同步本地文件夹 (⌘R)"); !ok {
		t.Fatalf("titlebar sync button missing: %q", view.Texts())
	}
}

// TestMyGo10ReactiveHygiene verifies that mounting and interacting with all major
// views produces zero untracked signal reads, zero static effects, and zero owned writes.
func TestMyGo10ReactiveHygiene(t *testing.T) {
	a, view, paths := motionTestApp(t, 4)

	check := func(stage string) {
		t.Helper()
		if u := view.Untracked(); len(u) > 0 {
			t.Fatalf("%s: untracked signal reads: %v", stage, u)
		}
		if se := view.StaticEffects(); len(se) > 0 {
			t.Fatalf("%s: static effects: %v", stage, se)
		}
		if ow := view.OwnedWrites(); len(ow) > 0 {
			t.Fatalf("%s: owned writes: %v", stage, ow)
		}
	}

	check("initial grid")

	// Switch to masonry and select a photo.
	view.Key(ui.Cmd, ui.Key2)
	view.Advance(durReflowKey + 50*time.Millisecond)
	view.Frame()
	a.choosePhoto(paths[0], false)
	view.Frame()
	check("masonry + single selection")

	// Open settings modal and close.
	a.settingsOpen.Set(true)
	view.Frame()
	check("settings modal")
	a.settingsOpen.Set(false)
	view.Frame()

	// Open command palette and close.
	view.Key(ui.Cmd|ui.Shift, ui.KeyK)
	view.Frame()
	check("command palette")
	view.Key(0, ui.KeyEscape)
	view.Frame()

	// Open one-up + edit panel, switch tabs, close.
	a.openPhotoFrom(paths[0], false)
	a.openEditPanel(a.lib.Get(paths[0]))
	view.Advance(durExpandMouse + 50*time.Millisecond)
	view.Frame()
	if err := view.Click("色彩"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	check("one-up + edit panel")
	a.closeOneUp(true)
	view.Advance(durExpandKey + 50*time.Millisecond)
	view.Frame()

	// Open lightbox, step, zoom, close.
	a.openViewer(paths[0])
	view.Advance(durExpandMouse + 50*time.Millisecond)
	view.Frame()
	view.Key(0, ui.KeyRight)
	view.Advance(durViewerStepKey + 50*time.Millisecond)
	view.Frame()
	view.Wheel(ui.Point{X: 590, Y: 380}, 0, -1, false, 0)
	view.Advance(200 * time.Millisecond)
	view.Frame()
	check("lightbox")
	view.Key(0, ui.KeyEscape)
	view.Advance(durExpandKey + 50*time.Millisecond)
	view.Frame()
	check("back to grid")
}
