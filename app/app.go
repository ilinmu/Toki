package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settings are the preferences the settings window changes, saved beside the
// library.
type settings struct {
	ThumbSize      int    `json:"thumb_size"`   // 0 small, 1 medium, 2 large
	Sort           string `json:"sort"`         // date, dateasc, name, stars
	DefaultView    string `json:"default_view"` // grid, timeline
	Theme          string `json:"theme"`        // "", dark, light
	Layout         string `json:"layout"`       // grid, masonry
	Dedupe         bool   `json:"dedupe"`       // skip pictures seen under another path
	ConfirmForget  bool   `json:"confirm_forget"`
	ConfirmUnwatch bool   `json:"confirm_unwatch"` // ask before a folder leaves the library
	WriteMetadata  bool   `json:"write_metadata"`  // write captions, tags and stars into the files
	ShowNames      bool   `json:"show_names"`
	ExportSize     int    `json:"export_size"`
	ExportQuality  int    `json:"export_quality"`

	// Looking for a newer version, and when it last happened.
	AutoCheckUpdate bool  `json:"auto_check_update"`
	UpdateCheckedAt int64 `json:"update_checked_at"` // Unix seconds
}

// defaultSettings are the preferences a new installation starts with.
func defaultSettings() settings {
	return settings{
		ThumbSize:      1,
		Sort:           "date",
		DefaultView:    "grid",
		Theme:          "",
		Layout:         "grid",
		Dedupe:         true,
		ConfirmForget:  true,
		ConfirmUnwatch: true,
		WriteMetadata:  false,
		ShowNames:      true,
		ExportSize:     0,
		ExportQuality:  1,
		// Automatic update checks are opt-in: the library stays local, and
		// looking for a version is the app's only network request.
		AutoCheckUpdate: false,
	}
}

// exportForm holds the choices of an export.
type exportForm struct {
	Dir       string
	Folder    string
	Size      int
	Numbers   bool
	Watermark string
}

// app is the whole application: its library, what the window shows and the
// choices the user is making.
type app struct {
	lib     *Library
	thumbs  *thumbCache
	win     *mygo.Window
	ctx     *ui.Context
	set     settings
	dataDir string

	// Theme state.
	systemDark  bool
	themeChoice *ui.Signal[string]

	// What the library shows (reactive signals).
	nav      *ui.Signal[string] // all, stars, recent, favorites, edited, album:<id>, folder:<path>, tag:<tag>, year:<year>
	mode     *ui.Signal[int]    // 0 library, 2 one photo
	layout   *ui.Signal[int]    // 0 grid, 1 masonry
	filter   *ui.Signal[string] // all, favorite, edited, rated
	query    *ui.Signal[string]
	minStars *ui.Signal[int]
	sel      *ui.Set[string]
	photos   []*Photo
	viewKey  string

	// Settings signals mirrored with a.set.
	thumbSize       *ui.Signal[int]
	sortOrder       *ui.Signal[string] // display label from sortNames
	showNames       *ui.Signal[bool]
	dedupe          *ui.Signal[bool]
	confirmForget   *ui.Signal[bool]
	confirmUnwatch  *ui.Signal[bool]
	writeMetadata   *ui.Signal[bool]
	autoCheckUpdate *ui.Signal[bool]

	// Revision signals waking derived UI bindings.
	libRev    *ui.Signal[uint64]
	photosRev *ui.Signal[uint64]
	thumbRev  *ui.Signal[uint64]
	gifTick   *ui.Signal[uint64]
	animTick  *ui.Signal[uint64]
	lightTick *ui.Signal[uint64]
	draftRev  *ui.Signal[uint64]

	// Derived data.
	dataRev    atomic.Uint64
	libData    *libraryData
	photoRev   uint64
	photoIndex map[string]int
	flowCache  *flowCache
	railCache  *railCache

	// The date rail's drag and the filmstrip's scroll.
	railDrag     *ui.Signal[bool]
	railGrabY    float32
	filmScroll   *ui.ScrollState
	filmScrollEl ui.Element
	filmBoxEl    ui.Element
	// The filmstrip scrolls to the photo shown, once per switch.
	filmReveal bool

	// The lightbox: one photo over a dark mask, zoomed with the wheel.
	lightbox      *ui.Signal[bool]
	lightZoom     float64
	lightX        float64
	lightY        float64
	lightDragging bool
	lightMoved    bool
	lightDragX    float32
	lightDragY    float32
	lightDispW    float32
	lightDispH    float32

	// The zoom actually drawn, eased toward the target set by the wheel and
	// the buttons, so a notch never snaps the picture.
	lightZoomShown float64
	lightXShown    float64
	lightYShown    float64
	lightZoomVel   float64
	lightXVel      float64
	lightYVel      float64
	lightAnimLast  time.Time
	lightAnimating bool

	// The animated picture playing, if the photo shown is a GIF.
	anim gifShow

	// The confetti of the last favorite, while it flies.
	fetti *confettiBurst

	// The photo shown alone, and how.
	current         *ui.Signal[string]
	zoom            *ui.Signal[int] // 0 fit, 1 own size
	draft           EditState
	draftFor        string
	draftAspect     *ui.Signal[string]
	draftCropW      *ui.Signal[float64]
	draftCropH      *ui.Signal[float64]
	draftCropX      *ui.Signal[float64]
	draftCropY      *ui.Signal[float64]
	draftAngle      *ui.Signal[float64]
	draftExposure   *ui.Signal[float64]
	draftContrast   *ui.Signal[float64]
	draftSaturation *ui.Signal[float64]
	draftTemp       *ui.Signal[float64]
	draftVignette   *ui.Signal[float64]
	editOpen        *ui.Signal[bool]
	editTab         *ui.Signal[int]
	slideshow       *ui.Signal[bool]
	slideshowPaused *ui.Signal[bool]
	slideCancel     func()

	// The shell and the command palette.
	inspectorOpen *ui.Signal[bool]
	commandOpen   *ui.Signal[bool]
	commandQuery  *ui.Signal[string]
	commandSel    *ui.Signal[int]
	searchInput   *ui.TextInputElement
	libScroll     *ui.ScrollState
	scrollEl      ui.Element
	flowEl        ui.Element

	// Dialogs.
	exportOpen      *ui.Signal[bool]
	settingsOpen    *ui.Signal[bool]
	albumOpen       *ui.Signal[bool]
	newAlbumOpen    *ui.Signal[bool]
	albumName       *ui.Signal[string]
	albumDesc       *ui.Signal[string]
	tagEntry        *ui.Signal[string]
	albumPick       *ui.Signal[string]
	tagOpen         *ui.Signal[bool]
	tagText         *ui.Signal[string]
	form            exportForm
	formDir         *ui.Signal[string]
	formFolder      *ui.Signal[string]
	formSizeName    *ui.Signal[string]
	formQualityName *ui.Signal[string]
	formWatermark   *ui.Signal[string]
	formNumbers     *ui.Signal[bool]

	// A photo opened from the file manager but not in the library, the folder
	// it came from and the photos in it.
	external      *Photo
	externalList  []*Photo
	externalIndex map[string]int
	externalFor   string
	openMu        sync.Mutex
	pendingOpen   []string

	// A precise (high-resolution) wheel accumulates deltas until one notch.
	wheelDelta float64

	// Updates: the feed of signed releases, what the last check found and
	// the phase the panel shows.
	upd          updateEngine
	updPhase     *ui.Signal[updatePhase]
	updAvail     *remoteUpdate
	updProgress  *ui.Signal[float64]
	updErr       *ui.Signal[string]
	updCheckedAt *ui.Signal[int64]
	updOpen      *ui.Signal[bool] // the update panel is open
	updManual    bool             // the check running was asked for by the user
	updRunning   atomic.Bool
	updTimer     *time.Timer
	// dispatch runs work on the main thread: win.Update / mygo.RunOnMain in the
	// app, and the function itself in tests, which have no event loop.
	dispatch func(func())

	// Animation & continuous transition state.
	animLoop       *ui.FrameLoop
	hasRendered    bool
	lastWinW       float32
	bpChanged      bool
	photoRects     map[string]ui.Rect
	photoEls       map[string]ui.Element
	sidebarPill    pillTrack
	filterPill     pillTrack
	arrangePill    pillTrack
	thumbSizePill  pillTrack
	filmPill       pillTrack
	filmGlideStart float32
	filmGlideX     float32
	filmGlideAt    time.Time
	commandPill    pillTrack
	editTabPill    pillTrack
	lastEditTab    int
	editTabDir     int
	lightHero      heroTransition
	lightDispRect  ui.Rect
	viewerStep     viewerStepAnim
	oneUpHero      heroTransition
	oneUpDispRect  ui.Rect
	contentBoxEl   ui.Element
	oneUpStep      viewerStepAnim
	flowReflow     flowReflowState
	// switching holds rebuild and reflow until a multi-signal navigation
	// finishes updating nav, filter and scroll together.
	switching bool
	// reflowOn mirrors flowReflow.active for bindings that defer work while
	// cards move; thumbsHeld says thumbnails arrived meanwhile, shown as the
	// reflow ends.
	reflowOn   *ui.Signal[bool]
	thumbsHeld bool
	// refreshQueued coalesces the wake-ups of thumbnails arriving together
	// into one redraw.
	refreshQueued     atomic.Bool
	inspectorKeyboard bool
	editKeyboard      bool
	modalOrigin       ui.Rect
	modalKeyboard     bool

	// Work in progress.
	scanning       *ui.Signal[bool]
	scanMsg        *ui.Signal[string]
	preparing      *ui.Signal[bool]
	prepareDone    *ui.Signal[int]
	prepareTotal   *ui.Signal[int]
	prewarmRunning atomic.Bool
	status         *ui.Signal[string]
}

// newApp makes the app with its library loaded.
func newApp() *app { return newAppAt(appDataDir()) }

// newAppAt makes the app keeping its library, settings and thumbnails in dir.
func newAppAt(dataDir string) *app {
	a := &app{
		lib:             NewLibrary(filepath.Join(dataDir, "library.json")),
		dataDir:         dataDir,
		set:             defaultSettings(),
		themeChoice:     ui.NewSignal(""),
		nav:             ui.NewSignal("all"),
		mode:            ui.NewSignal(0),
		layout:          ui.NewSignal(0),
		filter:          ui.NewSignal("all"),
		query:           ui.NewSignal(""),
		minStars:        ui.NewSignal(0),
		sel:             ui.NewSet[string](),
		thumbSize:       ui.NewSignal(1),
		sortOrder:       ui.NewSignal(sortNames[0]),
		showNames:       ui.NewSignal(true),
		dedupe:          ui.NewSignal(true),
		confirmForget:   ui.NewSignal(true),
		confirmUnwatch:  ui.NewSignal(true),
		writeMetadata:   ui.NewSignal(false),
		autoCheckUpdate: ui.NewSignal(false),
		libRev:          ui.NewSignal[uint64](0),
		photosRev:       ui.NewSignal[uint64](0),
		thumbRev:        ui.NewSignal[uint64](0),
		gifTick:         ui.NewSignal[uint64](0),
		animTick:        ui.NewSignal[uint64](0),
		reflowOn:        ui.NewSignal(false),
		lightTick:       ui.NewSignal[uint64](0),
		draftRev:        ui.NewSignal[uint64](0),
		railDrag:        ui.NewSignal(false),
		filmScroll:      ui.NewScrollState(),
		lightbox:        ui.NewSignal(false),
		current:         ui.NewSignal(""),
		zoom:            ui.NewSignal(0),
		draftAspect:     ui.NewSignal("原始比例"),
		draftCropW:      ui.NewSignal(1.0),
		draftCropH:      ui.NewSignal(1.0),
		draftCropX:      ui.NewSignal(0.0),
		draftCropY:      ui.NewSignal(0.0),
		draftAngle:      ui.NewSignal(0.0),
		draftExposure:   ui.NewSignal(0.0),
		draftContrast:   ui.NewSignal(0.0),
		draftSaturation: ui.NewSignal(0.0),
		draftTemp:       ui.NewSignal(0.0),
		draftVignette:   ui.NewSignal(0.0),
		editOpen:        ui.NewSignal(false),
		editTab:         ui.NewSignal(0),
		slideshow:       ui.NewSignal(false),
		slideshowPaused: ui.NewSignal(false),
		inspectorOpen:   ui.NewSignal(true),
		commandOpen:     ui.NewSignal(false),
		commandQuery:    ui.NewSignal(""),
		commandSel:      ui.NewSignal(0),
		libScroll:       ui.NewScrollState(),
		exportOpen:      ui.NewSignal(false),
		settingsOpen:    ui.NewSignal(false),
		albumOpen:       ui.NewSignal(false),
		newAlbumOpen:    ui.NewSignal(false),
		albumName:       ui.NewSignal(""),
		albumDesc:       ui.NewSignal(""),
		tagEntry:        ui.NewSignal(""),
		albumPick:       ui.NewSignal(""),
		tagOpen:         ui.NewSignal(false),
		tagText:         ui.NewSignal(""),
		formDir:         ui.NewSignal(""),
		formFolder:      ui.NewSignal("libra-export"),
		formSizeName:    ui.NewSignal(exportSizeNames[0]),
		formQualityName: ui.NewSignal(exportQualities[1].Name),
		formWatermark:   ui.NewSignal(""),
		formNumbers:     ui.NewSignal(false),
		upd:             signedUpdates{},
		updPhase:        ui.NewSignal(updateNever),
		updProgress:     ui.NewSignal(0.0),
		updErr:          ui.NewSignal(""),
		updCheckedAt:    ui.NewSignal[int64](0),
		updOpen:         ui.NewSignal(false),
		photoRects:      make(map[string]ui.Rect),
		photoEls:        make(map[string]ui.Element),
		filterPill:      pillTrack{horizontal: true},
		arrangePill:     pillTrack{horizontal: true},
		thumbSizePill:   pillTrack{horizontal: true},
		filmPill:        pillTrack{horizontal: true},
		editTabPill:     pillTrack{horizontal: true},
		scanning:        ui.NewSignal(false),
		scanMsg:         ui.NewSignal(""),
		preparing:       ui.NewSignal(false),
		prepareDone:     ui.NewSignal(0),
		prepareTotal:    ui.NewSignal(0),
		status:          ui.NewSignal(""),
	}
	a.dispatch = func(fn func()) {
		if a.win != nil && winReady.Load() {
			a.win.Update(fn)
		} else {
			mygo.RunOnMain(fn)
		}
	}
	if err := a.lib.Load(); err != nil {
		log.Printf("library: %v", err)
	}
	a.loadSettings()
	a.syncSettingsSignals()
	a.form.Size = a.set.ExportSize
	a.form.Dir = filepath.Join(homeDir(), "Pictures", "Toki Export")
	a.form.Folder = "libra-export"
	a.formDir.Set(a.form.Dir)
	a.formFolder.Set(a.form.Folder)
	if a.form.Size >= 0 && a.form.Size < len(exportSizeNames) {
		a.formSizeName.Set(exportSizeNames[a.form.Size])
	}
	a.formQualityName.Set(exportQualities[a.set.ExportQuality%len(exportQualities)].Name)

	a.thumbs = newThumbCache(filepath.Join(dataDir, "thumbs"), a.refreshUI)
	if a.set.Layout == "masonry" {
		a.layout.Set(1)
	}
	a.systemDark = true
	seed := os.Getenv("TOKI_SEED")
	if seed == "" {
		seed = os.Getenv("LIBRA_SEED")
	}
	if seed != "" && len(a.lib.FolderList()) == 0 {
		if a.lib.AddFolder(seed) {
			a.save()
			a.refresh()
		}
	}
	return a
}

// syncSettingsSignals copies a.set fields into their corresponding signals.
func (a *app) syncSettingsSignals() {
	a.themeChoice.Set(a.set.Theme)
	a.thumbSize.Set(a.set.ThumbSize)
	a.sortOrder.Set(sortName(a.set.Sort))
	a.showNames.Set(a.set.ShowNames)
	a.dedupe.Set(a.set.Dedupe)
	a.confirmForget.Set(a.set.ConfirmForget)
	a.confirmUnwatch.Set(a.set.ConfirmUnwatch)
	a.writeMetadata.Set(a.set.WriteMetadata)
	a.autoCheckUpdate.Set(a.set.AutoCheckUpdate)
	a.updCheckedAt.Set(a.set.UpdateCheckedAt)
}

// setThumbSize updates both a.set.ThumbSize and its reactive signal.
func (a *app) setThumbSize(sz int) {
	a.set.ThumbSize = sz
	a.thumbSize.Set(sz)
}

// now returns the window's monotonic clock when mounted, or time.Now() in
// headless unit tests that have not opened a view.
func (a *app) now() time.Time {
	if a.ctx != nil {
		return a.ctx.Now()
	}
	return time.Now()
}

// kickAnim ensures the window's frame loop is running while custom animations move.
func (a *app) kickAnim() {
	a.animTick.Update(func(n uint64) uint64 { return n + 1 })
	if a.animLoop != nil && !a.animLoop.Running() {
		a.animLoop.Start()
	}
}

// bumpLight signals that lightbox zoom/pan/photo state changed.
func (a *app) bumpLight() {
	a.lightTick.Update(func(n uint64) uint64 { return n + 1 })
}

// stepAnimations advances all active custom animations in one FrameLoop tick.
func (a *app) stepAnimations(f ui.Frame) bool {
	instant := instantMotion()
	reduced := reducedMotion()
	now := f.Now

	anyWas := false
	anyStill := false
	track := func(was, still bool) {
		if was {
			anyWas = true
		}
		if still {
			anyStill = true
		}
	}

	track(a.sidebarPill.step(now, instant, reduced))
	track(a.filterPill.step(now, instant, reduced))
	track(a.arrangePill.step(now, instant, reduced))
	track(a.thumbSizePill.step(now, instant, reduced))
	track(a.filmPill.step(now, instant, reduced))
	track(a.commandPill.step(now, instant, reduced))
	track(a.editTabPill.step(now, instant, reduced))
	track(a.lightHero.step(now, instant, reduced))
	track(a.oneUpHero.step(now, instant, reduced))
	track(a.viewerStep.step(now, instant, reduced))
	track(a.oneUpStep.step(now, instant, reduced))
	reflowWas, reflowStill := a.flowReflow.step(now, instant, reduced)
	track(reflowWas, reflowStill)
	if reflowWas && !reflowStill {
		a.endFlowReflow()
	}
	track(a.stepZoomSpring(now, instant, reduced))
	track(a.stepFilmGlide(now, instant, reduced))
	track(a.stepConfetti(now, instant, reduced))

	if anyWas {
		a.animTick.Update(func(n uint64) uint64 { return n + 1 })
	}
	return anyStill
}

func (a *app) stepConfetti(now time.Time, instant, reduced bool) (wasActive, stillRunning bool) {
	if a.fetti == nil {
		return false, false
	}
	if reduced || instant || now.Sub(a.fetti.at) > confettiLife {
		a.fetti = nil
		return true, false
	}
	a.fetti.now = now
	return true, true
}

func (a *app) stepFilmGlide(now time.Time, instant, reduced bool) (wasActive, stillRunning bool) {
	if a.filmGlideStart == 0 {
		return false, false
	}
	if reduced || instant {
		a.filmGlideStart = 0
		a.filmGlideX = 0
		return true, false
	}
	gp := clamp01f(float32(now.Sub(a.filmGlideAt)) / float32(220*time.Millisecond))
	if gp >= 1 {
		a.filmGlideStart = 0
		a.filmGlideX = 0
		return true, false
	}
	a.filmGlideX = a.filmGlideStart * (1 - motionEase(gp))
	return true, true
}

// appDataDir is where the library, the settings and the thumbnails live.
func appDataDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "Toki")
	}
	dir := filepath.Join(base, "Toki")
	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	// The app used to be called Libra: a library made then keeps working
	// where it is, instead of starting empty under the new name.
	legacy := filepath.Join(base, "Libra")
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	return dir
}

// homeDir is the user's home folder.
func homeDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "."
}

// settingsPath is where the preferences are saved.
func (a *app) settingsPath() string { return filepath.Join(a.dataDir, "settings.json") }

// loadSettings reads the preferences, keeping the defaults for what is missing.
func (a *app) loadSettings() {
	b, err := os.ReadFile(a.settingsPath())
	if err != nil {
		return
	}
	s := defaultSettings()
	if json.Unmarshal(b, &s) == nil {
		if s.Sort == "" {
			s.Sort = defaultSettings().Sort
		}
		a.set = s
	}
}

// saveSettings writes the preferences.
func (a *app) saveSettings() {
	b, err := json.MarshalIndent(a.set, "", "  ")
	if err != nil {
		return
	}
	os.MkdirAll(a.dataDir, 0o755)
	os.WriteFile(a.settingsPath(), b, 0o644)
}

// save writes the library and invalidates every derived view of it.
func (a *app) save() {
	if err := a.lib.Save(); err != nil {
		a.status.Set("保存失败: " + err.Error())
	}
	a.dataRev.Add(1)
	a.libRev.Update(func(n uint64) uint64 { return n + 1 })
}

// invalidateView forces a.rebuild() on the next reactive flush.
func (a *app) invalidateView() {
	a.viewKey = ""
	a.libRev.Update(func(n uint64) uint64 { return n + 1 })
}

// winReady says whether the window exists and the app loop runs.
var winReady atomic.Bool

// refreshUI wakes the window on the main thread when background work
// finishes. Thumbnails finishing together wake it once. While the photo
// wall reflows, their redraw waits for the reflow's end, so pictures do
// not swap and upload under moving cards.
func (a *app) refreshUI() {
	if a.win == nil || !winReady.Load() {
		return
	}
	if a.refreshQueued.Swap(true) {
		return
	}
	a.win.Update(func() {
		a.refreshQueued.Store(false)
		if a.reflowOn.Peek() {
			a.thumbsHeld = true
		} else {
			a.thumbRev.Update(func(n uint64) uint64 { return n + 1 })
		}
		a.drainOpenedFiles()
	})
}

// sortNames and sortKeys are the orders the toolbar and the settings offer,
// in the same order.
var sortNames = []string{"按日期（新→旧）", "按日期（旧→新）", "按名称", "按星标"}
var sortKeys = []string{"date", "dateasc", "name", "stars"}

// sortName is the label of an order.
func sortName(key string) string {
	for i, k := range sortKeys {
		if k == key {
			return sortNames[i]
		}
	}
	return sortNames[0]
}

// sortKey is the order a label names.
func sortKey(name string) string {
	for i, n := range sortNames {
		if n == name {
			return sortKeys[i]
		}
	}
	return sortKeys[0]
}

// thumbPixels is the pixel size of a thumbnail, by the preference.
func (a *app) thumbPixels() int {
	switch a.thumbSize.Peek() {
	case 0:
		return 360
	case 2:
		return 640
	}
	return 480
}

// rebuild refreshes the list of photos shown, when what decides it changed.
func (a *app) rebuild() {
	nav := a.nav.Peek()
	query := a.query.Peek()
	minStars := a.minStars.Peek()
	filter := a.filter.Peek()
	key := strings.Join([]string{nav, query, itoa(minStars), a.set.Sort, filter, itoa(len(a.lib.Photos))}, "\x00")
	if key == a.viewKey {
		return
	}
	a.viewKey = key
	a.dataRev.Add(1)
	all := a.library().all
	out := make([]*Photo, 0, len(all))
	for _, p := range all {
		if !a.inNav(p) || !a.matches(p) || !a.inFilter(p) {
			continue
		}
		out = append(out, p)
	}
	switch a.set.Sort {
	case "name":
		sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	case "stars":
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].Stars != out[j].Stars {
				return out[i].Stars > out[j].Stars
			}
			return out[i].TakenUnix > out[j].TakenUnix
		})
	case "dateasc":
		sort.SliceStable(out, func(i, j int) bool { return out[i].TakenUnix < out[j].TakenUnix })
	}
	a.photos = out
	a.photoRev++
	a.photoIndex = make(map[string]int, len(out))
	for i, p := range out {
		a.photoIndex[p.Path] = i
	}
	for _, path := range a.sel.PeekKeys() {
		if _, ok := a.photoIndex[path]; !ok {
			a.sel.Delete(path)
		}
	}
	if cur := a.current.Peek(); cur != "" && a.externalFor == "" && a.lib.Get(cur) == nil {
		a.current.Set("")
		if a.lightbox.Peek() {
			a.lightbox.Set(false)
		}
		if a.mode.Peek() == 2 {
			a.mode.Set(0)
			a.editOpen.Set(false)
			a.draftFor = ""
		}
	}
	if a.ctx == nil || a.hasRendered {
		a.photosRev.Update(func(n uint64) uint64 { return n + 1 })
	}
}

// inNav reports whether the photo belongs to the place chosen in the sidebar.
func (a *app) inNav(p *Photo) bool {
	nav := a.nav.Peek()
	switch {
	case nav == "" || nav == "all":
		return true
	case nav == "stars":
		return p.Stars > 0
	case nav == "recent":
		return p.TakenUnix >= time.Now().AddDate(0, 0, -30).Unix()
	case nav == "favorites":
		return p.Favorite
	case nav == "edited":
		return !p.Edit.IsZero()
	case strings.HasPrefix(nav, "album:"):
		return p.InAlbum(strings.TrimPrefix(nav, "album:"))
	case strings.HasPrefix(nav, "folder:"):
		return strings.HasPrefix(p.Path, strings.TrimPrefix(nav, "folder:")+string(filepath.Separator))
	case strings.HasPrefix(nav, "tag:"):
		return p.HasTag(strings.TrimPrefix(nav, "tag:"))
	case strings.HasPrefix(nav, "year:"):
		return itoa(p.Year()) == strings.TrimPrefix(nav, "year:")
	}
	return true
}

// inFilter reports whether the photo passes the filter chosen in the toolbar.
func (a *app) inFilter(p *Photo) bool {
	switch a.filter.Peek() {
	case "favorite":
		return p.Favorite
	case "edited":
		return !p.Edit.IsZero()
	case "rated":
		return p.Stars >= 4
	}
	return true
}

// matches reports whether the photo passes the search and the star filter.
func (a *app) matches(p *Photo) bool {
	if p.Stars < a.minStars.Peek() {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(a.query.Peek()))
	if q == "" {
		return true
	}
	if strings.Contains(strings.ToLower(p.Name), q) || strings.Contains(strings.ToLower(p.Caption), q) {
		return true
	}
	for _, t := range p.Tags {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(filepath.Dir(p.Path)), q)
}

// containsPhoto reports whether paths holds path.
func containsPhoto(photos []*Photo, path string) bool {
	for _, p := range photos {
		if p.Path == path {
			return true
		}
	}
	return false
}

// selected returns the photos the user chose, in the order they show.
// Callers inside reactive bindings read a.sel.Len() / a.sel.Keys() first or
// use selectedReactive.
func (a *app) selected() []*Photo {
	return a.selectedFromKeys(a.sel.PeekKeys())
}

// selectedReactive subscribes to selection changes and returns the chosen photos.
func (a *app) selectedReactive() []*Photo {
	_ = a.photosRev.Get()
	return a.selectedFromKeys(a.sel.Keys())
}

func (a *app) selectedFromKeys(keys []string) []*Photo {
	if len(keys) == 0 {
		return nil
	}
	data := a.library()
	out := make([]*Photo, 0, len(keys))
	for _, path := range keys {
		if _, ok := a.photoIndex[path]; !ok {
			continue
		}
		if p := data.byPath[path]; p != nil {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return a.photoIndex[out[i].Path] < a.photoIndex[out[j].Path]
	})
	return out
}

// target returns the photos an action applies to: the chosen ones, or the
// photo shown alone.
func (a *app) target() []*Photo {
	if sel := a.selected(); len(sel) > 0 {
		return sel
	}
	if p := a.shownPhoto(); p != nil {
		return []*Photo{p}
	}
	return nil
}

// targetReactive subscribes to selection and current photo changes.
func (a *app) targetReactive() []*Photo {
	if sel := a.selectedReactive(); len(sel) > 0 {
		return sel
	}
	_ = a.current.Get()
	if p := a.shownPhoto(); p != nil {
		return []*Photo{p}
	}
	return nil
}

type rebuildDeps struct {
	nav      string
	query    string
	minStars int
	sort     string
	filter   string
	libRev   uint64
}

// view builds the window once in MyGo 1.0's retained signal architecture.
func (a *app) view() {
	c := ui.Current()
	a.ctx = c
	ui.OnCleanup(func() {
		if a.ctx == c {
			a.ctx = nil
		}
	})
	a.hasRendered = false
	a.lastWinW = c.Size().Peek().Width
	a.bpChanged = false

	a.applyTheme()
	a.drainOpenedFiles()
	a.rebuild()

	// Keep a.photos synchronized whenever navigation, query, sort, filter, or library changes.
	ui.Watch(func() rebuildDeps {
		return rebuildDeps{
			nav:      a.nav.Get(),
			query:    a.query.Get(),
			minStars: a.minStars.Get(),
			sort:     a.sortOrder.Get(),
			filter:   a.filter.Get(),
			libRev:   a.libRev.Get(),
		}
	}, func(d, prev rebuildDeps) {
		if d.sort != prev.sort && prev.sort != "" {
			if k := sortKey(d.sort); k != a.set.Sort {
				a.set.Sort = k
				a.saveSettings()
			}
		}
		if a.switching {
			return
		}
		a.viewKey = ""
		a.rebuild()
	})

	// Window resize & responsive breakpoint detection (static exemption: no animations on resize).
	size := c.Size()
	ui.Watch(func() float32 { return size.Get().Width }, func(winW, prevW float32) {
		if prevW > 0 && winW != prevW {
			c.DisableAnimations()
			a.bpChanged = (prevW >= 1000) != (winW >= 1000)
			a.endFlowReflow()
		} else {
			a.bpChanged = false
		}
		a.lastWinW = winW
	})

	// Shared frame loop for custom continuous animations (pills, hero, step, reflow, zoom spring, confetti).
	a.animLoop = ui.OnFrame(a.stepAnimations)

	// Slideshow timer controller.
	a.setupSlideshow()

	// Main window surface: either full-window lightbox or three-column shell.
	ui.Show(a.lightbox, func() {
		a.viewerShortcuts()
		a.viewViewer()
	}, func() {
		a.shortcuts()
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			a.titlebar()
			showInspector := func() bool {
				return a.inspectorOpen.Get() && size.Get().Width >= 1000 && !(a.mode.Get() == 2 && a.editOpen.Get())
			}
			ui.Row().Style(style.Grow(1), style.Align(style.Stretch)).Children(func() {
				a.sidebar()
				a.hairline(true)
				ui.Column().Style(style.Grow(1), style.Overflow(style.Clip)).Ref(&a.contentBoxEl).Children(func() {
					a.content()
					a.oneUpCloseOverlay()
				})
				ui.Show(showInspector, func() {
					a.hairline(true)
					a.inspectorPanel(a.bpChanged)
				})
			})
			a.statusbar()
		})
		a.dialogs()
		a.commandPalette()
		a.lightboxCloseOverlay()
	})
	a.confettiLayer()
	a.hasRendered = true
}

// content is the middle column: the library or one photo.
func (a *app) content() {
	ui.Show(func() bool { return a.mode.Get() == 2 }, func() {
		a.oneUp()
	}, func() {
		a.libraryView()
	})
}

// shortcuts handles the keyboard: the menu shows the same keys beside its
// items, where they apply to the whole app.
func (a *app) shortcuts() {
	c := ui.Current()
	ui.Shortcut(ui.Cmd, ui.KeyO, func() {
		a.addFolder()
	})
	ui.Shortcut(ui.Cmd, ui.KeyR, func() {
		a.refresh()
	})
	ui.Shortcut(ui.Cmd, ui.KeyE, func() {
		a.setModalOrigin(ui.Element{}, true)
		a.openExport()
	})
	ui.Shortcut(ui.Cmd, ui.KeyK, func() {
		if a.mode.Peek() == 2 {
			a.closeOneUp(true)
		}
		if a.searchInput != nil && a.searchInput.Valid() {
			a.searchInput.Focus()
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyK, func() {
		a.openCommandFrom(true)
	})
	ui.Shortcut(ui.Cmd, ui.Key1, func() {
		a.arrangePill.markKeyboard()
		a.flowReflow.nextKeyboard = true
		a.mode.Set(0)
		a.layout.Set(0)
		a.saveLayout()
	})
	ui.Shortcut(ui.Cmd, ui.Key2, func() {
		a.arrangePill.markKeyboard()
		a.flowReflow.nextKeyboard = true
		a.mode.Set(0)
		a.layout.Set(1)
		a.saveLayout()
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyL, func() {
		a.toggleTheme()
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyI, func() {
		a.bpChanged = false
		a.inspectorKeyboard = true
		a.inspectorOpen.Set(!a.inspectorOpen.Peek())
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.query.Peek() != "" {
			a.flowReflow.nextKeyboard = true
			a.query.Set("")
		} else if a.mode.Peek() == 2 {
			a.closeOneUp(true)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyA, func() {
		if a.mode.Peek() != 2 {
			a.selectAll()
		}
	})
	ui.Shortcut(0, ui.KeyF, func() {
		if a.mode.Peek() != 2 && !c.FocusTakesText() {
			a.toggleFavoriteCurrent()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		a.toggleFullScreen()
	})
}

// saveLayout keeps the arrangement the user chose.
func (a *app) saveLayout() {
	name := "grid"
	if a.layout.Peek() == 1 {
		name = "masonry"
	}
	if a.set.Layout != name {
		a.set.Layout = name
		a.saveSettings()
	}
}

// starString draws n stars.
func starString(n int) string {
	return strings.Repeat("★", n)
}

func main() {
	a := newApp()
	a.registerOpenFiles()
	mygo.App.WhenReady(func() {
		uiReady.Store(true)
		mygo.App.SetMenu(a.menu())
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:                "Toki",
			Width:                1180,
			Height:               760,
			MinWidth:             780,
			MinHeight:            520,
			StateKey:             "main",
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 18, Y: 18},
			Content:              ui.View(a.view),
		})
		winReady.Store(true)
		a.startUpdates()
		a.watchAll()
		if len(a.lib.FolderList()) > 0 {
			a.refresh()
		}
		a.prewarm(a.lib.Snapshot())
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
