package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// Updates are signed releases that `mygo build` publishes from the tag of a
// version: MyGo's updater downloads the archive of this platform (or the
// delta from the version running), checks its signature against the key in
// the app, and replaces the app in place. The app only keeps the policy:
// when to look, what it found and what to tell the user. Everything the
// dialog shows is a phase below, so the panel can be built in tests without
// a network or a signed build.

const (
	// updateCheckInterval is how often the app looks for a newer version
	// when automatic checks are on.
	updateCheckInterval = 24 * time.Hour
	// updateCheckTimeout bounds one check, so a connection that stalls
	// cannot leave the dialog waiting forever; the download of an update
	// gets longer, being a few megabytes.
	updateCheckTimeout   = 30 * time.Second
	updateInstallTimeout = 10 * time.Minute
	// releasesURL is where a build that cannot update itself sends the
	// user: the newest published version, with its installers.
	releasesURL = "https://github.com/ilinmu/Toki/releases/latest"
)

// updatePhase is what the app knows about updates right now.
type updatePhase int

const (
	updateNever       updatePhase = iota // no check has finished yet
	updateChecking                       // a check is in flight
	updateLatest                         // the running version is the newest
	updateFound                          // a newer version is published
	updateDownloading                    // its archive is being downloaded
	updateInstalled                      // it is staged, and runs after a restart
	updateFailed                         // the check, or the download, failed
	updateUnavailable                    // this build cannot update itself
)

// errUpdateUnavailable says the running build cannot update itself: a
// development build, or an app installed where it cannot write.
var errUpdateUnavailable = errors.New("这个构建不能自动更新")

// remoteUpdate is a newer version an updateEngine found.
type remoteUpdate struct {
	Version string
	Notes   string // release notes in Markdown, as the feed has them
	Date    time.Time
	// install downloads the update and stages it to replace the app. It
	// runs off the main thread, and calls progress with the bytes of the
	// download.
	install func(ctx context.Context, progress func(downloaded, total int64)) error
}

// updateEngine is where updates come from. The app ships MyGo's signed
// updater; tests give the app a scripted one, so the phases and the panel
// are covered without a network.
type updateEngine interface {
	// Enabled reports whether this build can update itself at all.
	Enabled() bool
	// Check returns the newer version, or nil when the app is up to date.
	Check(ctx context.Context) (*remoteUpdate, error)
}

// signedUpdates is the engine the app ships: the feed of signed releases
// that `mygo build` publishes for the key in mygo.json.
type signedUpdates struct{}

// Enabled reports whether the build was made with updates and can write
// where it is installed.
func (signedUpdates) Enabled() bool { return mygo.Updater.Enabled() }

// Check asks the feed of the platform this build was made for.
func (signedUpdates) Check(ctx context.Context) (*remoteUpdate, error) {
	up, err := mygo.Updater.Check(ctx)
	if err != nil || up == nil {
		return nil, err
	}
	return &remoteUpdate{
		Version: up.Version,
		Notes:   up.Notes,
		Date:    up.Date,
		install: up.Install,
	}, nil
}

// appVersion is the version this build runs, which the about of the update
// panel shows. A build without one shows 开发版.
func appVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return "开发版"
}

// updateDue reports whether the interval since the last check has passed,
// with no check yet counting as due.
func updateDue(checkedAt int64, now time.Time) bool {
	return nextUpdateWait(checkedAt, now) == 0
}

// nextUpdateWait is how long the next automatic check waits: the rest of the
// interval since the last attempt, and zero when that is over.
func nextUpdateWait(checkedAt int64, now time.Time) time.Duration {
	if checkedAt <= 0 {
		return 0
	}
	due := time.Unix(checkedAt, 0).Add(updateCheckInterval)
	if !due.After(now) {
		return 0
	}
	return due.Sub(now)
}

// startUpdates begins the automatic checks: one at launch when the interval
// has passed, then one every updateCheckInterval while the app runs. Without
// the preference it only stops the timer. It runs on the main thread.
func (a *app) startUpdates() {
	if !a.set.AutoCheckUpdate {
		a.scheduleUpdateCheck()
		return
	}
	if updateDue(a.set.UpdateCheckedAt, time.Now()) {
		a.checkForUpdates(false)
		// finishUpdateCheck arms the timer for the next one.
		return
	}
	a.scheduleUpdateCheck()
}

// scheduleUpdateCheck arms the timer of the next automatic check, stopping
// the one armed before: none without the preference, none before the first
// frame, and none for a check that is already due, which the caller runs
// rather than waits for. It runs on the main thread.
func (a *app) scheduleUpdateCheck() {
	if a.updTimer != nil {
		a.updTimer.Stop()
		a.updTimer = nil
	}
	if !a.set.AutoCheckUpdate || !winReady.Load() {
		return
	}
	wait := nextUpdateWait(a.set.UpdateCheckedAt, time.Now())
	if wait <= 0 {
		return
	}
	a.updTimer = time.AfterFunc(wait, func() {
		mygo.RunOnMain(func() {
			if a.set.AutoCheckUpdate && updateDue(a.set.UpdateCheckedAt, time.Now()) {
				a.checkForUpdates(false)
			}
		})
	})
}

// checkForUpdates asks the update feed for a newer version, unless a check is
// already running. manual opens the panel at once, so the user sees the check
// and its answer; an automatic check opens it only when there is a newer
// version to install.
func (a *app) checkForUpdates(manual bool) {
	if manual && a.lightbox {
		// The viewer covers the window and draws no dialogs: leave it so the
		// answer to the check is visible.
		a.closeLightbox()
	}
	if manual && a.updPhase == updateInstalled {
		// The newer version is already downloaded: the panel offers the
		// restart, not another check.
		a.updOpen = true
		a.refreshUI()
		return
	}
	if manual {
		a.updManual = true
		a.updOpen = true
		a.updErr = ""
		if !a.updRunning.Load() {
			a.updPhase = updateChecking
		}
		a.refreshUI()
	}
	if a.updRunning.Swap(true) {
		return
	}
	engine := a.upd
	go func() {
		up, err := requestUpdate(engine)
		a.dispatch(func() { a.finishUpdateCheck(up, err) })
	}()
}

// checkForUpdatesInline starts a manual check while keeping the settings dialog
// open and displaying progress and results inline instead of opening a second modal.
func (a *app) checkForUpdatesInline() {
	if a.updPhase == updateInstalled {
		return
	}
	a.updManual = true
	a.updErr = ""
	if !a.updRunning.Load() {
		a.updPhase = updateChecking
	}
	a.refreshUI()
	if a.updRunning.Swap(true) {
		return
	}
	engine := a.upd
	go func() {
		up, err := requestUpdate(engine)
		a.dispatch(func() { a.finishUpdateCheck(up, err) })
	}()
}

// requestUpdate asks the engine for a newer version. It runs off the main
// thread, as the check's network requests do.
func requestUpdate(engine updateEngine) (*remoteUpdate, error) {
	if engine == nil || !engine.Enabled() {
		return nil, errUpdateUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
	defer cancel()
	return engine.Check(ctx)
}

// finishUpdateCheck records what a check found and opens the panel when there
// is something to say. It runs on the main thread.
func (a *app) finishUpdateCheck(up *remoteUpdate, err error) {
	a.updRunning.Store(false)
	a.updAvail = nil
	// A panel that is still open keeps showing the answer; one the user
	// closed during the check stays closed, and the title bar and status bar
	// carry the result instead.
	open, manual := a.updOpen, a.updManual
	switch {
	case errors.Is(err, errUpdateUnavailable):
		a.updPhase, a.updErr = updateUnavailable, ""
	case err != nil:
		a.updPhase, a.updErr = updateFailed, err.Error()
		if a.updManual {
			// An automatic check that cannot reach the feed stays quiet:
			// the settings say when it last failed.
			a.status = "检查更新失败"
		}
	case up == nil:
		a.updPhase, a.updErr = updateLatest, ""
		if a.updManual {
			a.status = "已经是最新版本"
		}
	default:
		a.updAvail = up
		a.updPhase, a.updErr = updateFound, ""
		// An automatic check opens the panel unless one is already up; a
		// panel the user closed waits for the title bar's pill.
		if open || (!manual && !a.otherDialogOpen()) {
			a.updOpen = true
		}
		a.status = "发现新版本 " + up.Version
	}
	// The interval counts from the attempt, so an unreachable feed waits a
	// day rather than retrying every minute.
	a.set.UpdateCheckedAt = time.Now().Unix()
	a.saveSettings()
	a.updManual = false
	a.scheduleUpdateCheck()
	a.refreshUI()
}

// otherDialogOpen reports whether a panel other than the update one is over
// the window.
func (a *app) otherDialogOpen() bool {
	return a.exportOpen || a.settingsOpen || a.albumOpen || a.newAlbumOpen ||
		a.tagOpen || a.commandOpen
}

// installUpdate downloads the newer version and stages it to replace the app;
// the version runs after a restart.
func (a *app) installUpdate() {
	up := a.updAvail
	if up == nil || up.install == nil || a.updPhase == updateDownloading || a.updPhase == updateInstalled {
		return
	}
	a.updPhase, a.updProgress, a.updErr = updateDownloading, 0, ""
	a.status = "正在下载新版本…"
	a.refreshUI()
	go a.stageUpdate(up)
}

// stageUpdate downloads and stages the newer version, reporting its progress
// and then the end of the download on the main thread. It runs in one
// goroutine of its own, so the window keeps drawing while the archive
// arrives.
func (a *app) stageUpdate(up *remoteUpdate) {
	ctx, cancel := context.WithTimeout(context.Background(), updateInstallTimeout)
	defer cancel()
	err := up.install(ctx, func(downloaded, total int64) {
		if total <= 0 {
			return
		}
		progress := float64(downloaded) / float64(total)
		a.dispatch(func() {
			a.updProgress = progress
			a.refreshUI()
		})
	})
	a.dispatch(func() { a.finishUpdateInstall(err) })
}

// finishUpdateInstall records how the download ended. It runs on the main
// thread.
func (a *app) finishUpdateInstall(err error) {
	if err != nil {
		a.updPhase, a.updErr = updateFailed, err.Error()
		a.status = "更新失败"
	} else {
		a.updPhase, a.updErr = updateInstalled, ""
		a.status = "新版本已下载，重启后生效"
	}
	a.refreshUI()
}

// restartForUpdate reopens the app, which starts the staged version.
func restartForUpdate() { mygo.App.Relaunch() }

// checkedAtText says when the last check ran.
func checkedAtText(checkedAt int64) string {
	if checkedAt <= 0 {
		return "还没有检查过"
	}
	return "上次检查：" + time.Unix(checkedAt, 0).Format("2006-01-02 15:04")
}

// noteLine is a line of release notes the panel shows: a heading, a bullet or
// a paragraph.
type noteLine struct {
	heading bool
	text    string
}

// noteLines turns the Markdown of release notes into the lines the panel
// shows: headings without their marks, bullets with one, no emphasis marks,
// and blank lines between paragraphs. The notes are Markdown for other
// readers too (the release page), so they stay Markdown in the manifest.
func noteLines(notes string) []noteLine {
	var out []noteLine
	for _, raw := range strings.Split(strings.TrimSpace(notes), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			if n := len(out); n > 0 && out[n-1].text != "" {
				out = append(out, noteLine{})
			}
			continue
		}
		heading := false
		if strings.HasPrefix(line, "#") {
			if rest := strings.TrimLeft(line, "#"); strings.HasPrefix(rest, " ") {
				if text := strings.TrimSpace(rest); text != "" {
					line, heading = text, true
				}
			}
		}
		if !heading {
			for _, mark := range []string{"- ", "* ", "+ "} {
				if rest, ok := strings.CutPrefix(line, mark); ok {
					line = "· " + strings.TrimSpace(rest)
					break
				}
			}
		}
		out = append(out, noteLine{heading: heading, text: strings.ReplaceAll(line, "**", "")})
	}
	return out
}

// updateSummary is the line under the preference in the settings panel: what
// the last check found, in one sentence.
func (a *app) updateSummary() string {
	switch a.updPhase {
	case updateChecking:
		return "正在检查更新…"
	case updateFound:
		if a.updAvail != nil {
			return "有新版本 " + a.updAvail.Version + "，点标题栏的提示即可安装"
		}
		return "有新版本可以安装"
	case updateDownloading:
		return "正在下载新版本…"
	case updateInstalled:
		return "新版本已下载，重启后生效"
	case updateLatest:
		return "已是最新版本 · " + checkedAtText(a.set.UpdateCheckedAt)
	case updateFailed:
		return "上次检查失败 · " + checkedAtText(a.set.UpdateCheckedAt)
	case updateUnavailable:
		return "这个构建不能自动更新（开发版，或安装位置不允许写入）"
	}
	return checkedAtText(a.set.UpdateCheckedAt)
}
