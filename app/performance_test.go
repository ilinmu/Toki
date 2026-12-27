package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// manyPhotosApp makes a library of n photos without touching the disk: the
// views only need their metadata.
func manyPhotosApp(t *testing.T, n int) *app {
	t.Helper()
	a := testApp(t)
	base := time.Now().Unix()
	for i := 0; i < n; i++ {
		a.lib.Upsert(&Photo{
			Path:      fmt.Sprintf("/tmp/toki-%05d.jpg", i),
			Name:      fmt.Sprintf("photo-%05d.jpg", i),
			Root:      "/tmp",
			TakenUnix: base - int64(i*3600),
			Width:     1200,
			Height:    800,
		})
	}
	a.rebuild()
	return a
}

func countNamed(view *ui.Tester, prefix string) int {
	n := 0
	for _, s := range view.Texts() {
		if strings.HasPrefix(s, prefix) {
			n++
		}
	}
	return n
}

// TestALargeGridBuildsOnlyVisibleCards guards the virtualised flow: thousands
// of photos must not become thousands of elements in one frame.
func TestALargeGridBuildsOnlyVisibleCards(t *testing.T) {
	a := manyPhotosApp(t, 5000)
	view := ui.NewTester(a.view, 1180, 760)
	view.Frame()
	view.Frame()
	if got := countNamed(view, "photo-"); got > 80 {
		t.Fatalf("a grid of 5000 photos built %d card labels, want only the visible ones", got)
	}
	// Scrolling to the end must stay just as small.
	a.libScroll.ScrollTo(0, a.libScroll.MaxY())
	view.Frame()
	if got := countNamed(view, "photo-"); got > 80 {
		t.Fatalf("the end of the grid built %d card labels", got)
	}
}

// TestALargeFilmstripBuildsOnlyVisibleThumbs keeps the viewer's filmstrip
// from building one button per photo of the library.
func TestALargeFilmstripBuildsOnlyVisibleThumbs(t *testing.T) {
	a := manyPhotosApp(t, 5000)
	a.openLightbox(a.photos[0].Path)
	view := ui.NewTester(a.view, 1180, 760)
	view.Frame()
	if got := countNamed(view, "photo-"); got > 60 {
		t.Fatalf("the filmstrip built %d thumbnails, want only the visible ones", got)
	}
}

// TestTheSidebarIsIndexedOnce checks the cached library index: a redraw reads
// the same data until something changes.
func TestTheSidebarIsIndexedOnce(t *testing.T) {
	a := manyPhotosApp(t, 200)
	first := a.library()
	if again := a.library(); again != first {
		t.Fatal("the library index was rebuilt without a change")
	}
	a.save()
	if third := a.library(); third == first {
		t.Fatal("a saved change did not invalidate the library index")
	}
}

// TestTheThumbnailSizeEases checks the small / medium / large switch: cards
// transition smoothly via FLIP without rebuilding the flow layout on each frame.
func TestTheThumbnailSizeEases(t *testing.T) {
	a := manyPhotosApp(t, 40)
	a.setThumbSize(0)
	view := ui.NewTester(a.view, 1180, 760)
	view.Frame()
	view.Frame()
	a.setThumbSize(2)
	view.Frame()
	if !a.flowReflow.active || !a.flowReflow.sizeChange {
		t.Fatalf("thumb size change did not start FLIP reflow: %+v", a.flowReflow)
	}
	cachePtr := a.flowCache
	view.Advance(durReflowMouse / 2)
	view.Frame()
	if !a.flowReflow.active {
		t.Fatal("thumb size FLIP reflow finished too early")
	}
	if a.flowCache != cachePtr {
		t.Fatal("flowCache was rebuilt mid-FLIP animation")
	}
	view.Advance(durReflowMouse)
	view.Frame()
	if a.flowReflow.active || a.reflowOn.Peek() {
		t.Fatal("thumb size FLIP reflow did not settle")
	}
}

// TestNavigateBatchesAndPreservesScrolledFLIPOrigin ensures switching sidebar
// items while scrolled with an active toolbar filter rebuilds once, scrolls to
// the top in the same turn, and keeps zero mid-animation node remakes.
func TestNavigateBatchesAndPreservesScrolledFLIPOrigin(t *testing.T) {
	a := manyPhotosApp(t, 400)
	for i, p := range a.lib.Snapshot() {
		if i%2 == 0 {
			p.Favorite = true
		}
		if i%3 == 0 {
			p.Stars = 5
		}
	}
	a.save()
	a.rebuild()

	view := ui.NewTester(a.view, 1180, 760)
	view.Frame()
	view.Frame()

	// Set a toolbar filter and scroll down before clicking a sidebar item.
	if err := view.Click("四星以上"); err != nil {
		t.Fatal(err)
	}
	view.Advance(durReflowMouse + 40*time.Millisecond)
	view.Frame()
	a.libScroll.ScrollTo(0, 600)
	view.Frame()

	revBefore := a.photoRev
	if err := view.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	view.Frame()

	if got := a.photoRev - revBefore; got != 1 {
		t.Fatalf("sidebar navigation with active filter rebuilt %d times, want 1", got)
	}
	if !a.flowReflow.active || !a.reflowOn.Peek() {
		t.Fatal("sidebar navigation did not start FLIP reflow")
	}
	if y := a.libScrollY(); y != 0 {
		t.Fatalf("sidebar navigation scroll target = %v, want 0", y)
	}

	// Steady FLIP animation frames must create zero new nodes and zero text shapes.
	// Advance past numeric ContentTransition settling first, or test thumb size switch too.
	before := view.Stats()
	view.Advance(16 * time.Millisecond)
	view.Frame()
	after := view.Stats()
	if made := after.Made - before.Made; made != 0 {
		t.Fatalf("mid-reflow frame created %d nodes, want 0", made)
	}

	view.Advance(durReflowMouse + 40*time.Millisecond)
	view.Frame()
	if a.flowReflow.active || a.reflowOn.Peek() {
		t.Fatal("sidebar reflow did not settle")
	}

	// Small -> Medium -> Large switches must create zero nodes and zero text shapes mid-flight.
	if err := view.Click("大"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	before = view.Stats()
	for i := 0; i < 6; i++ {
		view.Advance(16 * time.Millisecond)
		view.Frame()
	}
	after = view.Stats()
	if made := after.Made - before.Made; made != 0 {
		t.Fatalf("thumb size reflow frames created %d nodes, want 0", made)
	}
	if shaped := after.Shaped - before.Shaped; shaped != 0 {
		t.Fatalf("thumb size reflow frames shaped %d texts, want 0", shaped)
	}
	view.Advance(durReflowMouse)
	view.Frame()

	if u := view.Untracked(); len(u) > 0 {
		t.Fatalf("untracked signal reads: %v", u)
	}
	if ow := view.OwnedWrites(); len(ow) > 0 {
		t.Fatalf("owned writes: %v", ow)
	}
}
