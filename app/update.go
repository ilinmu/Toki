package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const (
	updateCheckInterval  = 24 * time.Hour
	updateCheckTimeout   = 30 * time.Second
	updateInstallTimeout = 10 * time.Minute
	releasesURL          = "https://github.com/ilinmu/Toki/releases/latest"
)

// updatePhase is what the app knows about updates right now.
type updatePhase int

const (
	updateNever updatePhase = iota
	updateChecking
	updateLatest
	updateFound
	updateDownloading
	updateInstalled
	updateFailed
	updateUnavailable
)

var errUpdateUnavailable = errors.New("这个构建不能自动更新")

type remoteUpdate struct {
	Version string
	Notes   string
	Date    time.Time
	install func(ctx context.Context, progress func(downloaded, total int64)) error
}

type updateEngine interface {
	Enabled() bool
	Check(ctx context.Context) (*remoteUpdate, error)
}

type signedUpdates struct{}

func (signedUpdates) Enabled() bool { return mygo.Updater.Enabled() }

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

func appVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return "开发版"
}

func updateDue(checkedAt int64, now time.Time) bool {
	return nextUpdateWait(checkedAt, now) == 0
}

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

func (a *app) startUpdates() {
	if !a.set.AutoCheckUpdate {
		a.scheduleUpdateCheck()
		return
	}
	if updateDue(a.set.UpdateCheckedAt, time.Now()) {
		a.checkForUpdates(false)
		return
	}
	a.scheduleUpdateCheck()
}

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
		a.dispatch(func() {
			if a.set.AutoCheckUpdate && updateDue(a.set.UpdateCheckedAt, time.Now()) {
				a.checkForUpdates(false)
			}
		})
	})
}

func (a *app) checkForUpdates(manual bool) {
	if manual && a.lightbox.Peek() {
		a.closeLightbox()
	}
	if manual && a.updPhase.Peek() == updateInstalled {
		a.updOpen.Set(true)
		return
	}
	if manual {
		a.updManual = true
		a.updOpen.Set(true)
		a.updErr.Set("")
		if !a.updRunning.Load() {
			a.updPhase.Set(updateChecking)
		}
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

func (a *app) checkForUpdatesInline() {
	if a.updPhase.Peek() == updateInstalled {
		return
	}
	a.updManual = true
	a.updErr.Set("")
	if !a.updRunning.Load() {
		a.updPhase.Set(updateChecking)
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

func requestUpdate(engine updateEngine) (*remoteUpdate, error) {
	if engine == nil || !engine.Enabled() {
		return nil, errUpdateUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
	defer cancel()
	return engine.Check(ctx)
}

func (a *app) finishUpdateCheck(up *remoteUpdate, err error) {
	a.updRunning.Store(false)
	a.updAvail = nil
	open, manual := a.updOpen.Peek(), a.updManual
	switch {
	case errors.Is(err, errUpdateUnavailable):
		a.updPhase.Set(updateUnavailable)
		a.updErr.Set("")
	case err != nil:
		a.updPhase.Set(updateFailed)
		a.updErr.Set(err.Error())
		if a.updManual {
			a.status.Set("检查更新失败")
		}
	case up == nil:
		a.updPhase.Set(updateLatest)
		a.updErr.Set("")
		if a.updManual {
			a.status.Set("已经是最新版本")
		}
	default:
		a.updAvail = up
		a.updPhase.Set(updateFound)
		a.updErr.Set("")
		if open || (!manual && !a.otherDialogOpen()) {
			a.updOpen.Set(true)
		}
		a.status.Set("发现新版本 " + up.Version)
	}
	nowUnix := time.Now().Unix()
	a.set.UpdateCheckedAt = nowUnix
	a.updCheckedAt.Set(nowUnix)
	a.saveSettings()
	a.updManual = false
	a.scheduleUpdateCheck()
}

func (a *app) otherDialogOpen() bool {
	return a.exportOpen.Peek() || a.settingsOpen.Peek() || a.albumOpen.Peek() ||
		a.newAlbumOpen.Peek() || a.tagOpen.Peek() || a.commandOpen.Peek()
}

func (a *app) installUpdate() {
	up := a.updAvail
	phase := a.updPhase.Peek()
	if up == nil || up.install == nil || phase == updateDownloading || phase == updateInstalled {
		return
	}
	a.updPhase.Set(updateDownloading)
	a.updProgress.Set(0)
	a.updErr.Set("")
	a.status.Set("正在下载新版本…")
	go a.stageUpdate(up)
}

func (a *app) stageUpdate(up *remoteUpdate) {
	ctx, cancel := context.WithTimeout(context.Background(), updateInstallTimeout)
	defer cancel()
	err := up.install(ctx, func(downloaded, total int64) {
		if total <= 0 {
			return
		}
		progress := float64(downloaded) / float64(total)
		a.dispatch(func() {
			a.updProgress.Set(progress)
		})
	})
	a.dispatch(func() { a.finishUpdateInstall(err) })
}

func (a *app) finishUpdateInstall(err error) {
	if err != nil {
		a.updPhase.Set(updateFailed)
		a.updErr.Set(err.Error())
		a.status.Set("更新失败")
	} else {
		a.updPhase.Set(updateInstalled)
		a.updErr.Set("")
		a.status.Set("新版本已下载，重启后生效")
	}
}

func restartForUpdate() { mygo.App.Relaunch() }

func checkedAtText(checkedAt int64) string {
	if checkedAt <= 0 {
		return "还没有检查过"
	}
	return "上次检查：" + time.Unix(checkedAt, 0).Format("2006-01-02 15:04")
}

type noteLine struct {
	heading bool
	text    string
}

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

func (a *app) updateSummary() string {
	return a.updateSummaryFor(a.updPhase.Peek(), a.set.UpdateCheckedAt)
}

func (a *app) updateSummaryReactive() string {
	return a.updateSummaryFor(a.updPhase.Get(), a.updCheckedAt.Get())
}

func (a *app) updateSummaryFor(phase updatePhase, checkedAt int64) string {
	switch phase {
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
		return "已是最新版本 · " + checkedAtText(checkedAt)
	case updateFailed:
		return "上次检查失败 · " + checkedAtText(checkedAt)
	case updateUnavailable:
		return "这个构建不能自动更新（开发版，或安装位置不允许写入）"
	}
	return checkedAtText(checkedAt)
}
