package ui_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/build"
	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
	"github.com/Nakarmi23/cronos-time-keeper/internal/update/updatetest"
)

// installed is a cronos binary, in a folder of its own, that an Update
// replaces.
type installed struct {
	t    *testing.T
	path string
}

func install(t *testing.T) installed {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cronos")
	if err := os.WriteFile(path, []byte("v0.3.0 binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	return installed{t, path}
}

// content is what the binary holds now.
func (in installed) content() string {
	in.t.Helper()
	b, err := os.ReadFile(in.path)
	if err != nil {
		in.t.Fatal(err)
	}
	return string(b)
}

// launchAs opens the TUI over svc as the build version installed at
// exe, finding releases on the GitHub at api, configured with cfg.
func launchAs(t *testing.T, svc *service.Service, version, api, exe string, cfg config.Config) *tui {
	t.Helper()
	u := launchWith(t, svc, cfg)
	u.m = u.m.(ui.Model).WithUpdates(ui.Updates{
		Version:    version,
		GitHubAPI:  api,
		Executable: exe,
		Relaunch:   func(tag string) { u.relaunched = append(u.relaunched, tag) },
	})
	return u
}

// launchV030 opens the TUI as v0.3.0 installed at in, with GitHub at gh.
func launchV030(t *testing.T, svc *service.Service, gh *updatetest.GitHub, in installed) *tui {
	t.Helper()
	return launchAs(t, svc, "0.3.0", gh.URL, in.path, config.Config{DefaultCurrency: "EUR"})
}

// open runs the commands the TUI starts as it opens, as Bubble Tea
// would, and delivers what they report, among them the checks for an
// Update and for Release Notes. The tick, which reports only after a
// second, is left out: open waits for every command but one, and fails
// if the tick answered first, as when a check took longer.
func (u *tui) open() *tui {
	u.t.Helper()
	batch, ok := u.m.Init()().(tea.BatchMsg)
	if !ok {
		u.t.Fatal("the TUI starts no batch of commands as it opens")
	}
	type answer struct {
		i   int
		msg tea.Msg
	}
	answers := make(chan answer, len(batch))
	for i, cmd := range batch {
		go func() { answers <- answer{i, cmd()} }()
	}
	msgs := make([]tea.Msg, len(batch))
	for range len(batch) - 1 {
		select {
		case a := <-answers:
			if _, tick := a.msg.(ui.TickMsg); tick {
				u.t.Fatal("the tick answered before a command the TUI starts as it opens")
			}
			msgs[a.i] = a.msg
		case <-time.After(15 * time.Second):
			u.t.Fatal("the commands the TUI starts as it opens never answered")
		}
	}
	// In the order the TUI starts them, so tests don't depend on which
	// answers first.
	for _, msg := range msgs {
		if msg != nil {
			u.m, u.cmd = u.m.Update(msg)
		}
	}
	return u
}

// downloadStep waits for the Update's download to move on, by some
// progress or by ending, and delivers what it reports. It reports false
// once the download has nothing more to report.
func (u *tui) downloadStep() bool {
	u.t.Helper()
	msg := ui.UpdateDownloadEvent(u.m)
	if msg == nil {
		return false
	}
	u.m, u.cmd = u.m.Update(msg)
	return true
}

// finishDownload runs the Update's download to its end, delivering what it
// reports on the way, and returns each screen it showed meanwhile.
func (u *tui) finishDownload() []string {
	u.t.Helper()
	var screens []string
	for u.downloadStep() {
		screens = append(screens, u.screen())
	}
	if len(screens) == 0 {
		u.t.Fatal("no Update is downloading")
	}
	return screens
}

// anyShows reports whether any of screens contains want.
func anyShows(screens []string, want string) bool {
	for _, s := range screens {
		if strings.Contains(s, want) {
			return true
		}
	}
	return false
}

func v040(t *testing.T) *updatetest.GitHub {
	t.Helper()
	return updatetest.Serve(t,
		updatetest.Release{Tag: "v0.3.0", Binary: "v0.3.0 binary"},
		updatetest.Release{Tag: "v0.4.0", Binary: "v0.4.0 binary"},
		updatetest.Release{Tag: "v0.5.0-rc.1", Binary: "rc", Prerelease: true},
	)
}

func TestTheTUIOffersANewerRelease(t *testing.T) {
	u := launchV030(t, newService(t), v040(t), install(t))

	u.open()

	u.assertShows("Update available", "v0.3.0 → v0.4.0", updatetest.ReleaseURL("v0.4.0"),
		"Not now (n)", "Skip this version", "Update (y)")
}

func TestTheUpdateOfferWaitsWhileAFormIsOpen(t *testing.T) {
	u := launchV030(t, newService(t), v040(t), install(t))
	u.press("n")
	u.assertShows("Add Entry")

	u.open()
	u.assertHides("Update available")

	u.press("esc")
	u.assertShows("Update available", "v0.3.0 → v0.4.0")
}

func TestTheUpdateOfferSwallowsOtherKeys(t *testing.T) {
	u := launchV030(t, newService(t), v040(t), install(t)).open()

	u.press("s", "q", ":", "1")

	if u.quit() {
		t.Error("q quit the TUI while the Update was offered")
	}
	u.assertShows("Update available")
	u.assertHides("Start a Timer", "COMMAND")
	u.press("esc")
	u.assertFocus("Entries")
}

func TestNotNowDismissesTheOfferUntilTheNextDailyCheck(t *testing.T) {
	for _, keys := range [][]string{{"n"}, {"esc"}, {"enter"}, {"l", "h", "enter"}} {
		t.Run(keys[len(keys)-1], func(t *testing.T) {
			svc, gh, in := newService(t), v040(t), install(t)
			u := launchV030(t, svc, gh, in).open()

			u.press(keys...)

			u.assertHides("Update available")
			if got := in.content(); got != "v0.3.0 binary" {
				t.Errorf("binary = %q after Not now, want it untouched", got)
			}
			st := mustUpdateStateOf(t, svc)
			if st.SkippedVersion != "" || st.LastChecked.IsZero() {
				t.Errorf("Update state = %+v, want the check recorded and nothing skipped", st)
			}
			hits := gh.Hits()
			launchV030(t, svc, gh, in).open().assertHides("Update available")
			if gh.Hits() != hits {
				t.Error("a launch within a day of the last check asked GitHub again")
			}
		})
	}
}

func TestSkipThisVersionIsNeverOfferedAgainButANewerOneIs(t *testing.T) {
	svc, in := newService(t), install(t)
	u := launchV030(t, svc, v040(t), in).open()

	u.press("tab", "enter")
	u.assertHides("Update available")

	aDayLater(t, svc)
	launchV030(t, svc, v040(t), in).open().assertHides("Update available")

	aDayLater(t, svc)
	newer := updatetest.Serve(t,
		updatetest.Release{Tag: "v0.4.0", Binary: "v0.4.0 binary"},
		updatetest.Release{Tag: "v0.5.0", Binary: "v0.5.0 binary"})
	launchV030(t, svc, newer, in).open().assertShows("v0.3.0 → v0.5.0")
}

func TestUpdateShowsProgressInstallsTheReleaseAndRelaunches(t *testing.T) {
	in := install(t)
	u := launchV030(t, newService(t), v040(t), in).open()

	u.press("y")
	u.assertShows("Downloading v0.4.0…")
	if !u.downloadStep() {
		t.Fatal("the download reported nothing")
	}
	u.assertShows("Downloading v0.4.0… 0%")
	u.press("n", "y", "q", ":", "s")
	u.assertShows("Downloading v0.4.0… 0%")
	u.assertHides("Cancel the Update?", "COMMAND", "Start a Timer")
	if u.quit() {
		t.Fatal("q quit the TUI during the download")
	}

	screens := u.finishDownload()

	if !anyShows(screens, "Downloading v0.4.0… 100%") {
		t.Error("the download never showed 100%")
	}
	if !u.quit() {
		t.Error("the TUI kept running after the Update was installed")
	}
	if got := in.content(); got != "v0.4.0 binary" {
		t.Errorf("binary = %q, want the v0.4.0 one", got)
	}
	if want := []string{"v0.4.0"}; !slices.Equal(u.relaunched, want) {
		t.Errorf("relaunched %q, want %q", u.relaunched, want)
	}
}

func TestEscDuringTheDownloadAsksBeforeCancelling(t *testing.T) {
	for _, back := range []string{"n", "esc"} {
		t.Run(back, func(t *testing.T) {
			in := install(t)
			u := launchV030(t, newService(t), v040(t), in).open()
			u.press("y")
			u.downloadStep()

			u.press("esc")
			u.assertShows("Downloading v0.4.0… 0%", "Cancel the Update? (y/n)")
			u.press("s", "q")
			u.assertShows("Cancel the Update? (y/n)")

			u.press(back)
			u.assertShows("Downloading v0.4.0…")
			u.assertHides("Cancel the Update?")

			u.finishDownload()
			if !u.quit() {
				t.Error("the TUI kept running after the Update was installed")
			}
			if got := in.content(); got != "v0.4.0 binary" {
				t.Errorf("binary = %q, want the download to have carried on to v0.4.0", got)
			}
			if want := []string{"v0.4.0"}; !slices.Equal(u.relaunched, want) {
				t.Errorf("relaunched %q, want %q", u.relaunched, want)
			}
		})
	}
}

func TestYesCancelsTheDownloadAndKeepsTheBinary(t *testing.T) {
	svc, in := newService(t), install(t)
	u := launchV030(t, svc, v040(t), in).open()
	u.press("y")
	u.downloadStep()

	u.press("esc", "y")
	u.assertShows("Cancelling…")
	u.assertHides("Cancel the Update?")

	u.finishDownload()

	u.assertHides("Downloading", "Cancelling…", "Update available")
	u.assertShows("Update to v0.4.0 cancelled")
	if got := in.content(); got != "v0.3.0 binary" {
		t.Errorf("binary = %q after cancelling, want it untouched", got)
	}
	if len(u.relaunched) != 0 {
		t.Errorf("relaunched %q after cancelling, want nothing", u.relaunched)
	}
	if u.quit() {
		t.Error("the TUI quit after the Update was cancelled")
	}
	if st := mustUpdateStateOf(t, svc); st.SkippedVersion != "" {
		t.Errorf("cancelling skipped %s, want nothing skipped", st.SkippedVersion)
	}
	u.press("n")
	u.assertShows("Add Entry")
}

func TestTheRelaunchedTUIPostsUpdatedTo(t *testing.T) {
	u := launchWith(t, newService(t), config.Config{DefaultCurrency: "EUR"})
	u.m = u.m.(ui.Model).WithUpdates(ui.Updates{Version: "0.4.0", UpdatedTo: "v0.4.0"})
	u.press("j")

	u.assertMessages("✓ Updated to v0.4.0")
	u.assertFocus("Entries")
}

func TestAFailedUpdatePostsAnErrorAndKeepsTheBinary(t *testing.T) {
	svc, in := newService(t), install(t)
	gh := updatetest.Serve(t, updatetest.Release{Tag: "v0.4.0", Binary: "tampered", BadChecksum: true})
	u := launchV030(t, svc, gh, in).open()

	u.press("y").finishDownload()

	if u.quit() || len(u.relaunched) != 0 {
		t.Error("the TUI quit after a failed Update")
	}
	u.assertShows("Couldn't Update to v0.4.0", "checksum")
	if got := in.content(); got != "v0.3.0 binary" {
		t.Errorf("binary = %q after a failed Update, want it untouched", got)
	}
	if st := mustUpdateStateOf(t, svc); st.SkippedVersion != "" {
		t.Errorf("a failed Update skipped %s, want nothing skipped", st.SkippedVersion)
	}
	u.press("enter")
	u.assertHides("Downloading", "Update available")
}

func TestAnUnwritableFolderGetsAMessageInsteadOfAnOffer(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder this user can't write to")
	}
	in := install(t)
	dir := filepath.Dir(in.path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	u := launchV030(t, newService(t), v040(t), in)

	u.open()

	u.assertHides("Update available")
	u.assertShows("v0.4.0 is available. Run `sudo cronos update` to install it.")
}

func TestAFailedCheckPostsNothingAndIsTriedAgain(t *testing.T) {
	for name, api := range map[string]func(*testing.T) string{
		"offline":      func(t *testing.T) string { return updatetest.Offline(t) },
		"server error": func(t *testing.T) string { return updatetest.Failing(t, http.StatusInternalServerError).URL },
	} {
		t.Run(name, func(t *testing.T) {
			svc := newService(t)
			u := launchAs(t, svc, "0.3.0", api(t), install(t).path, config.Config{DefaultCurrency: "EUR"})
			before := len(u.messages())

			u.open()

			u.assertHides("Update available")
			if got := u.messages(); len(got) != before {
				t.Errorf("a failed check posted Messages: %q", got)
			}
			if st := mustUpdateStateOf(t, svc); !st.LastChecked.IsZero() {
				t.Errorf("a failed check was recorded at %v, want it tried again next launch", st.LastChecked)
			}
		})
	}
}

func TestSomeLaunchesNeverCheck(t *testing.T) {
	tests := map[string]struct {
		version string
		cfg     config.Config
		recent  bool
	}{
		"no version":              {version: "", cfg: config.Config{CheckForUpdates: "true"}},
		"check_for_updates false": {version: "0.3.0", cfg: config.Config{CheckForUpdates: "false"}},
		"checked within a day":    {version: "0.3.0", cfg: config.Config{CheckForUpdates: "true"}, recent: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			svc, gh := newService(t), v040(t)
			if tt.recent {
				if err := svc.RecordUpdateCheck(context.Background(), time.Now().Add(-23*time.Hour)); err != nil {
					t.Fatal(err)
				}
			}
			u := launchAs(t, svc, tt.version, gh.URL, install(t).path, tt.cfg)

			u.open()

			u.assertHides("Update available")
			if gh.Hits() != 0 {
				t.Errorf("GitHub was asked %d times, want never", gh.Hits())
			}
		})
	}
}

func TestTheNewestVersionIsOfferedNothing(t *testing.T) {
	gh := v040(t)
	u := launchAs(t, newService(t), "v0.4.0", gh.URL, install(t).path, config.Config{})

	u.open()

	u.assertHides("Update available")
	if gh.Hits() != 1 {
		t.Errorf("GitHub was asked %d times, want once", gh.Hits())
	}
}

func mustUpdateStateOf(t *testing.T, svc *service.Service) service.UpdateState {
	t.Helper()
	st, err := svc.UpdateState(context.Background())
	if err != nil {
		t.Fatalf("UpdateState: %v", err)
	}
	return st
}

// aDayLater makes the last check for an Update over a day old, so the
// next launch checks again.
func aDayLater(t *testing.T, svc *service.Service) {
	t.Helper()
	if err := svc.RecordUpdateCheck(context.Background(), time.Now().Add(-25*time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func TestADevelopmentBuildOpensWithNoUpdateOfferAndNoReleaseNotes(t *testing.T) {
	gh := releasesWithNotes(t)
	// Last opened at v0.2.0, so a Release build at v0.3.0 would show notes.
	svc := inUse(t, newService(t), "v0.2.0")
	before := mustUpdateStateOf(t, svc)
	u := launchWith(t, svc, config.Config{DefaultCurrency: "EUR"})
	u.m = u.m.(ui.Model).WithUpdates(ui.Updates{
		Build:      build.Development,
		Version:    "0.3.0",
		GitHubAPI:  gh.URL,
		Executable: install(t).path,
		Relaunch:   func(tag string) { u.relaunched = append(u.relaunched, tag) },
	})

	u.open()

	u.assertHides("Update available", "Release Notes")
	if gh.Hits() != 0 {
		t.Errorf("a Development build contacted GitHub %d times", gh.Hits())
	}
	if after := mustUpdateStateOf(t, svc); after != before {
		t.Errorf("a Development build changed the Update state: %+v, was %+v", after, before)
	}
}
