package ui_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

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
	u.m = u.m.(ui.Model).WithUpdates(ui.Updates{Version: version, GitHubAPI: api, Executable: exe})
	return u
}

// launchV030 opens the TUI as v0.3.0 installed at in, with GitHub at gh.
func launchV030(t *testing.T, svc *service.Service, gh *updatetest.GitHub, in installed) *tui {
	t.Helper()
	return launchAs(t, svc, "0.3.0", gh.URL, in.path, config.Config{DefaultCurrency: "EUR"})
}

// checkForUpdate runs the check for an Update the TUI starts when it
// opens, and delivers its result.
func (u *tui) checkForUpdate() *tui {
	u.t.Helper()
	if msg := ui.UpdateCheck(u.m); msg != nil {
		u.m, u.cmd = u.m.Update(msg)
	}
	return u
}

// finishDownload runs the Update's download to its end, and delivers its
// result.
func (u *tui) finishDownload() *tui {
	u.t.Helper()
	msg := ui.UpdateDownload(u.m)
	if msg == nil {
		u.t.Fatal("no Update is downloading")
	}
	u.m, u.cmd = u.m.Update(msg)
	return u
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

	u.checkForUpdate()

	u.assertShows("Update available", "v0.3.0 → v0.4.0", updatetest.ReleaseURL("v0.4.0"),
		"Not now (n)", "Skip this version", "Update (y)")
}

func TestTheUpdateOfferWaitsWhileAFormIsOpen(t *testing.T) {
	u := launchV030(t, newService(t), v040(t), install(t))
	u.press("n")
	u.assertShows("Add Entry")

	u.checkForUpdate()
	u.assertHides("Update available")

	u.press("esc")
	u.assertShows("Update available", "v0.3.0 → v0.4.0")
}

func TestTheUpdateOfferSwallowsOtherKeys(t *testing.T) {
	u := launchV030(t, newService(t), v040(t), install(t)).checkForUpdate()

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
			u := launchV030(t, svc, gh, in).checkForUpdate()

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
			launchV030(t, svc, gh, in).checkForUpdate().assertHides("Update available")
			if gh.Hits() != hits {
				t.Error("a launch within a day of the last check asked GitHub again")
			}
		})
	}
}

func TestSkipThisVersionIsNeverOfferedAgainButANewerOneIs(t *testing.T) {
	svc, in := newService(t), install(t)
	u := launchV030(t, svc, v040(t), in).checkForUpdate()

	u.press("tab", "enter")
	u.assertHides("Update available")

	aDayLater(t, svc)
	launchV030(t, svc, v040(t), in).checkForUpdate().assertHides("Update available")

	aDayLater(t, svc)
	newer := updatetest.Serve(t,
		updatetest.Release{Tag: "v0.4.0", Binary: "v0.4.0 binary"},
		updatetest.Release{Tag: "v0.5.0", Binary: "v0.5.0 binary"})
	launchV030(t, svc, newer, in).checkForUpdate().assertShows("v0.3.0 → v0.5.0")
}

func TestUpdateInstallsTheReleaseAndQuits(t *testing.T) {
	in := install(t)
	u := launchV030(t, newService(t), v040(t), in).checkForUpdate()

	u.press("y")
	u.assertShows("Downloading v0.4.0…")
	u.press("n", "esc", "q")
	u.assertShows("Downloading v0.4.0…")

	u.finishDownload()

	if !u.quit() {
		t.Error("the TUI kept running after the Update was installed")
	}
	if got := in.content(); got != "v0.4.0 binary" {
		t.Errorf("binary = %q, want the v0.4.0 one", got)
	}
	if got, want := ui.Farewell(u.m), "Updated to v0.4.0, reopen Cronos"; got != want {
		t.Errorf("Farewell = %q, want %q", got, want)
	}
}

func TestAFailedUpdatePostsAnErrorAndKeepsTheBinary(t *testing.T) {
	svc, in := newService(t), install(t)
	gh := updatetest.Serve(t, updatetest.Release{Tag: "v0.4.0", Binary: "tampered", BadChecksum: true})
	u := launchV030(t, svc, gh, in).checkForUpdate()

	u.press("y").finishDownload()

	if u.quit() {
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

	u.checkForUpdate()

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

			u.checkForUpdate()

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

			u.checkForUpdate()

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

	u.checkForUpdate()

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
