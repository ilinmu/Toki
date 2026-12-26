package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// fakeUpdates is the update feed of a test: what it answers, and how often it
// was asked. Its install downloads nothing; the panel's copy of it is given
// to the app as a remoteUpdate.
type fakeUpdates struct {
	enabled bool
	up      *remoteUpdate
	err     error
	checks  int
}

func (f *fakeUpdates) Enabled() bool { return f.enabled }

func (f *fakeUpdates) Check(context.Context) (*remoteUpdate, error) {
	f.checks++
	return f.up, f.err
}

// updateApp is an app whose updates come from a scripted feed, and whose work
// off the main thread comes back at once instead of through an event loop.
func updateApp(t *testing.T, f *fakeUpdates) *app {
	t.Helper()
	a := testApp(t)
	a.upd = f
	a.dispatch = func(fn func()) { fn() }
	return a
}

// checked runs one check of the scripted feed, as the app's goroutine does:
// the request, then what it found.
func checked(t *testing.T, a *app) {
	t.Helper()
	up, err := requestUpdate(a.upd)
	a.finishUpdateCheck(up, err)
}

// TestTheIntervalDecidesWhenTheAutomaticCheckRuns is the schedule: a day
// after the last attempt, not at every launch.
func TestTheIntervalDecidesWhenTheAutomaticCheckRuns(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	if !updateDue(0, now) {
		t.Fatal("an app that never checked is not due")
	}
	if updateDue(now.Add(-23*time.Hour).Unix(), now) {
		t.Fatal("a check 23 hours old is due again")
	}
	if wait := nextUpdateWait(now.Add(-23*time.Hour).Unix(), now); wait != time.Hour {
		t.Fatalf("the next check waits %v after 23 hours, want 1h", wait)
	}
	if !updateDue(now.Add(-updateCheckInterval).Unix(), now) {
		t.Fatal("a check a whole interval old is not due")
	}
	if wait := nextUpdateWait(now.Add(-25*time.Hour).Unix(), now); wait != 0 {
		t.Fatalf("a check 25 hours old waits %v, want 0", wait)
	}
}

// TestAutomaticChecksAreOffUntilChosen keeps the app local: a fresh
// installation sends nothing, and turning the preference off disarms the
// timer.
func TestAutomaticChecksAreOffUntilChosen(t *testing.T) {
	f := &fakeUpdates{enabled: true}
	a := updateApp(t, f)

	if a.set.AutoCheckUpdate {
		t.Fatal("a new installation checks for updates by itself")
	}
	a.startUpdates()
	if a.updTimer != nil {
		t.Fatal("a timer was armed without the preference")
	}
	if f.checks != 0 {
		t.Fatalf("the feed was asked %d times with automatic checks off", f.checks)
	}

	// The preference is remembered.
	a.set.AutoCheckUpdate = false
	a.saveSettings()
	if b := newAppAt(a.dataDir); b.set.AutoCheckUpdate {
		t.Fatal("automatic checks came back on after a restart")
	}
}

// TestABuildThatCannotUpdateItselfSaysSo is the development build: there is
// nothing to install, so the feed is not even asked.
func TestABuildThatCannotUpdateItselfSaysSo(t *testing.T) {
	f := &fakeUpdates{enabled: false}
	a := updateApp(t, f)

	up, err := requestUpdate(a.upd)
	if up != nil {
		t.Fatalf("a build that cannot update returned %+v", up)
	}
	if !errors.Is(err, errUpdateUnavailable) {
		t.Fatalf("the check returned %v, want errUpdateUnavailable", err)
	}
	if f.checks != 0 {
		t.Fatalf("the feed of a build that cannot update was asked %d times", f.checks)
	}

	a.finishUpdateCheck(up, err)
	if a.updPhase.Peek() != updateUnavailable {
		t.Fatalf("phase %v after the check, want updateUnavailable", a.updPhase.Peek())
	}
	if !strings.Contains(a.updateSummary(), "不能自动更新") {
		t.Fatalf("the settings say %q", a.updateSummary())
	}

	// Even a failed attempt counts as one, so an offline app does not ask
	// again a minute later.
	if a.set.UpdateCheckedAt == 0 {
		t.Fatal("the attempt did not record when it ran")
	}
	if b := newAppAt(a.dataDir); b.set.UpdateCheckedAt != a.set.UpdateCheckedAt {
		t.Fatalf("the settings saved %d, want %d", b.set.UpdateCheckedAt, a.set.UpdateCheckedAt)
	}
}

// TestTheNotesLoseTheirMarkdownMarks is what the panel reads: the changelog's
// headings and bullets without the marks, in a column of their own.
func TestTheNotesLoseTheirMarkdownMarks(t *testing.T) {
	notes := "## 0.1.6\n\n这一版让 Toki 能自己更新。\n\n### 新增\n\n- 检查**更新**：菜单里查询\n  - 嵌套的条目\n* 自动检查\n\n### 修复\n\n- 从 Finder 打开的照片\n"
	want := []noteLine{
		{heading: true, text: "0.1.6"},
		{},
		{text: "这一版让 Toki 能自己更新。"},
		{},
		{heading: true, text: "新增"},
		{},
		{text: "· 检查更新：菜单里查询"},
		{text: "· 嵌套的条目"},
		{text: "· 自动检查"},
		{},
		{heading: true, text: "修复"},
		{},
		{text: "· 从 Finder 打开的照片"},
	}
	got := noteLines(notes)
	if len(got) != len(want) {
		t.Fatalf("the notes read %d lines, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d reads %+v, want %+v", i, got[i], want[i])
		}
	}
	if lines := noteLines(""); len(lines) != 0 {
		t.Fatalf("empty notes read %+v", lines)
	}
}

// TestANewerVersionOpensThePanelByItself is what an automatic check does when
// it finds a release: the panel waits with the notes and the install button,
// whether the user asked for the check or not.
func TestANewerVersionOpensThePanelByItself(t *testing.T) {
	up := &remoteUpdate{
		Version: "0.2.0",
		Notes:   "## 新增\n- 时间轴按月份分组",
		Date:    time.Date(2026, 5, 2, 9, 0, 0, 0, time.UTC),
		install: func(context.Context, func(int64, int64)) error { return nil },
	}
	a := updateApp(t, &fakeUpdates{enabled: true, up: up})

	checked(t, a)
	if a.updPhase.Peek() != updateFound {
		t.Fatalf("phase %v after a newer version, want updateFound", a.updPhase.Peek())
	}
	if !a.updOpen.Peek() {
		t.Fatal("the panel did not open on a newer version")
	}
	if a.updAvail == nil || a.updAvail.Version != "0.2.0" {
		t.Fatalf("the panel offers %+v", a.updAvail)
	}
	if !strings.Contains(a.status.Peek(), "0.2.0") {
		t.Fatalf("the status bar says %q", a.status.Peek())
	}

	view := ui.NewTester(a.view, 1000, 700)
	view.Frame()
	for _, want := range []string{"软件更新", "新版本 0.2.0", "立即更新", "稍后", "时间轴按月份分组"} {
		if !view.HasText(want) {
			t.Fatalf("the panel lacks %q: %q", want, view.Texts())
		}
	}
	if err := view.Click("稍后"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if a.updOpen.Peek() {
		t.Fatal("稍后 did not close the panel")
	}
}

// TestTheTitleBarCarriesTheNewVersion keeps the notice reachable after the
// panel is dismissed: a pill that reopens it.
func TestTheTitleBarCarriesTheNewVersion(t *testing.T) {
	a := updateApp(t, &fakeUpdates{enabled: true})
	a.updAvail = &remoteUpdate{Version: "0.2.0", install: func(context.Context, func(int64, int64)) error { return nil }}
	a.updPhase.Set(updateFound)

	view := ui.NewTester(a.view, 1100, 720)
	view.Frame()
	if !view.HasText("有新版本 0.2.0") {
		t.Fatalf("the title bar offers no update: %q", view.Texts())
	}
	if err := view.Click("有新版本 0.2.0"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !a.updOpen.Peek() {
		t.Fatal("the pill did not open the update panel")
	}
}

// TestAnUpToDateCheckOnlyOpensThePanelWhenAsked is the quiet case: an
// automatic check that finds nothing changes nothing on screen.
func TestAnUpToDateCheckOnlyOpensThePanelWhenAsked(t *testing.T) {
	a := updateApp(t, &fakeUpdates{enabled: true})
	a.finishUpdateCheck(nil, nil)
	if a.updPhase.Peek() != updateLatest {
		t.Fatalf("phase %v after an up-to-date check, want updateLatest", a.updPhase.Peek())
	}
	if a.updOpen.Peek() {
		t.Fatal("an automatic check that found nothing opened the panel")
	}
	if !strings.Contains(a.updateSummary(), "已是最新版本") {
		t.Fatalf("the settings say %q", a.updateSummary())
	}

	// The user asked: the panel says the same thing and stays to be read.
	a.updManual = true
	a.updOpen.Set(true)
	a.finishUpdateCheck(nil, nil)
	if !a.updOpen.Peek() {
		t.Fatal("the panel did not stay open when the user asked for the check")
	}
}

// TestAFailedCheckOffersARetry is a check that could not reach the feed: the
// panel says why and offers to try again.
func TestAFailedCheckOffersARetry(t *testing.T) {
	a := updateApp(t, &fakeUpdates{enabled: true})
	a.updManual = true
	a.updOpen.Set(true)
	a.finishUpdateCheck(nil, errors.New("dial tcp: no route to host"))

	if a.updPhase.Peek() != updateFailed {
		t.Fatalf("phase %v after a failed check, want updateFailed", a.updPhase.Peek())
	}
	if !strings.Contains(a.updErr.Peek(), "no route") {
		t.Fatalf("the failure reads %q", a.updErr.Peek())
	}
	if !strings.Contains(a.updateSummary(), "上次检查失败") {
		t.Fatalf("the settings say %q", a.updateSummary())
	}

	view := ui.NewTester(a.view, 1000, 700)
	view.Frame()
	for _, want := range []string{"检查更新失败", "no route", "重试"} {
		if !view.HasText(want) {
			t.Fatalf("the panel lacks %q: %q", want, view.Texts())
		}
	}
}

// TestInstallingReportsProgressAndWaitsForARestart is the download: the
// bar fills, the phase waits, and the panel offers the restart that runs the
// new version.
func TestInstallingReportsProgressAndWaitsForARestart(t *testing.T) {
	up := &remoteUpdate{Version: "0.2.0", install: func(_ context.Context, progress func(int64, int64)) error {
		progress(25, 100)
		progress(100, 100)
		return nil
	}}
	a := updateApp(t, &fakeUpdates{enabled: true})
	a.updAvail = up
	a.updPhase.Set(updateFound)

	a.stageUpdate(up)
	if a.updProgress.Peek() != 1 {
		t.Fatalf("the download reports %v, want 1", a.updProgress.Peek())
	}
	if a.updPhase.Peek() != updateInstalled {
		t.Fatalf("phase %v after the download, want updateInstalled", a.updPhase.Peek())
	}
	if !strings.Contains(a.status.Peek(), "重启") {
		t.Fatalf("the status bar says %q", a.status.Peek())
	}

	a.updOpen.Set(true)
	view := ui.NewTester(a.view, 1000, 700)
	view.Frame()
	for _, want := range []string{"新版本 0.2.0", "重启应用后运行它", "立即重启"} {
		if !view.HasText(want) {
			t.Fatalf("the panel lacks %q: %q", want, view.Texts())
		}
	}

	// The pill says the same until the restart.
	view.Frame()
	if !view.HasText("重启以更新") {
		t.Fatalf("the title bar has no restart: %q", view.Texts())
	}
}

// TestADownloadedVersionOffersTheRestart keeps a check from throwing away a
// download that already finished: asking again shows the restart.
func TestADownloadedVersionOffersTheRestart(t *testing.T) {
	f := &fakeUpdates{enabled: true, up: &remoteUpdate{Version: "0.2.0"}}
	a := updateApp(t, f)
	a.updAvail = f.up
	a.updPhase.Set(updateInstalled)
	// The viewer draws no dialogs, so asking from it leaves it first.
	a.lightbox.Set(true)

	a.checkForUpdates(true)
	if a.lightbox.Peek() {
		t.Fatal("a check asked for in the lightbox did not leave it")
	}
	if f.checks != 0 {
		t.Fatalf("the feed was asked %d times with a download waiting", f.checks)
	}
	if a.updPhase.Peek() != updateInstalled || !a.updOpen.Peek() {
		t.Fatalf("the panel shows phase %v, open %v", a.updPhase.Peek(), a.updOpen.Peek())
	}
}

// TestAFailedDownloadKeepsTheVersionToRetry is an install that broke off: the
// newer version stays known, so the panel's retry downloads it rather than
// checking again.
func TestAFailedDownloadKeepsTheVersionToRetry(t *testing.T) {
	up := &remoteUpdate{Version: "0.2.0", install: func(context.Context, func(int64, int64)) error {
		return errors.New("connection reset")
	}}
	a := updateApp(t, &fakeUpdates{enabled: true})
	a.updAvail = up
	a.updPhase.Set(updateFound)

	a.stageUpdate(up)
	if a.updPhase.Peek() != updateFailed {
		t.Fatalf("phase %v after a broken download, want updateFailed", a.updPhase.Peek())
	}
	if !strings.Contains(a.updErr.Peek(), "connection reset") {
		t.Fatalf("the failure reads %q", a.updErr.Peek())
	}

	a.updOpen.Set(true)
	view := ui.NewTester(a.view, 1000, 700)
	view.Frame()
	for _, want := range []string{"下载失败", "重试"} {
		if !view.HasText(want) {
			t.Fatalf("the panel lacks %q: %q", want, view.Texts())
		}
	}
}

// TestClosedCheckingPanelStaysClosed is dismissing the panel while a check
// runs: the answer goes to the title bar, not back into a modal window.
func TestClosedCheckingPanelStaysClosed(t *testing.T) {
	a := updateApp(t, &fakeUpdates{enabled: true})
	a.updManual = true
	a.updOpen.Set(true)
	a.updPhase.Set(updateChecking)
	a.updOpen.Set(false) // the user closed it

	a.finishUpdateCheck(&remoteUpdate{Version: "0.2.0"}, nil)
	if a.updOpen.Peek() {
		t.Fatal("the panel came back after the user closed it")
	}
	if a.updPhase.Peek() != updateFound {
		t.Fatalf("phase %v, want updateFound", a.updPhase.Peek())
	}

	view := ui.NewTester(a.view, 1100, 720)
	view.Frame()
	if !view.HasText("有新版本 0.2.0") {
		t.Fatalf("the title bar lost the version: %q", view.Texts())
	}
}

// TestTheSettingsOfferTheUpdatePreference is the checkbox and the state line:
// choosing automatic checks writes the preference.
func TestTheSettingsOfferTheUpdatePreference(t *testing.T) {
	a := updateApp(t, &fakeUpdates{enabled: true})
	a.updPhase.Set(updateLatest)
	// A check just ran, so turning the preference on arms the timer instead
	// of starting a check of its own.
	nowUnix := time.Now().Unix()
	a.set.UpdateCheckedAt = nowUnix
	a.updCheckedAt.Set(nowUnix)
	a.settingsOpen.Set(true)

	view := ui.NewTester(a.view, 1180, 780)
	view.Frame()
	for _, want := range []string{"软件更新", "自动检查更新（每 24 小时）", "已是最新版本", "检查更新…"} {
		if !view.HasText(want) {
			t.Fatalf("the settings lack %q: %q", want, view.Texts())
		}
	}

	if err := view.Click("自动检查更新（每 24 小时）"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !a.set.AutoCheckUpdate {
		t.Fatal("ticking the box did not turn automatic checks on")
	}
	if b := newAppAt(a.dataDir); !b.set.AutoCheckUpdate {
		t.Fatal("the preference was not saved")
	}
}
