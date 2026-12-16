package ui_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/cli"
	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
	"github.com/Nakarmi23/cronos-time-keeper/internal/update/updatetest"
)

// checkReleaseNotes runs the look for Release Notes the TUI starts when
// it opens, and delivers its result.
func (u *tui) checkReleaseNotes() *tui {
	u.t.Helper()
	if msg := ui.ReleaseNotesCheck(u.m); msg != nil {
		u.m, u.cmd = u.m.Update(msg)
	}
	return u
}

// launchVersion opens the TUI over svc as the build version, finding
// releases on the GitHub at api.
func launchVersion(t *testing.T, svc *service.Service, version, api string) *tui {
	t.Helper()
	return launchAs(t, svc, version, api, install(t).path, config.Config{DefaultCurrency: "EUR"})
}

// inUse gives svc a Client, as a database someone has used, last opened
// as version, or never recorded when version is "".
func inUse(t *testing.T, svc *service.Service, version string) *service.Service {
	t.Helper()
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "EUR"})
	if version != "" {
		if err := svc.RecordVersionOpened(context.Background(), version); err != nil {
			t.Fatal(err)
		}
	}
	return svc
}

// releasesWithNotes publishes v0.2.0 to v0.6.0, each with Release Notes
// saying "news of" its version, and a pre-release after them.
func releasesWithNotes(t *testing.T) *updatetest.GitHub {
	t.Helper()
	var releases []updatetest.Release
	for _, tag := range []string{"v0.2.0", "v0.3.0", "v0.4.0", "v0.5.0", "v0.6.0"} {
		releases = append(releases, updatetest.Release{
			Tag: tag, Binary: tag + " binary",
			Notes: "### Features\n\n* **ui:** news of " + tag + " ([abc1234](https://example.com/c))",
		})
	}
	releases = append(releases, updatetest.Release{Tag: "v0.7.0-rc.1", Binary: "rc", Prerelease: true, Notes: "* news of the rc"})
	return updatetest.Serve(t, releases...)
}

func TestReleaseNotesShowEveryReleaseSinceTheVersionLastOpened(t *testing.T) {
	svc := inUse(t, newService(t), "v0.3.0")
	u := launchVersion(t, svc, "0.6.0", releasesWithNotes(t).URL)

	u.checkReleaseNotes()

	u.assertShows("Release Notes", "v0.6.0", "• ui: news of v0.6.0 (abc1234)", "news of v0.5.0", "news of v0.4.0")
	u.assertHides("news of v0.3.0", "news of v0.2.0", "news of the rc", "**", "###", "](")
	s := u.screen()
	if i, j := strings.Index(s, "news of v0.6.0"), strings.Index(s, "news of v0.4.0"); i > j {
		t.Errorf("Release Notes aren't newest first:\n%s", s)
	}
	if st := mustUpdateStateOf(t, svc); st.LastOpenedVersion != "v0.6.0" {
		t.Errorf("last version opened = %q once the Release Notes showed, want v0.6.0", st.LastOpenedVersion)
	}

	u.press("esc")
	u.assertHides("Release Notes")
	u.assertFocus("Entries")

	again := launchVersion(t, svc, "0.6.0", releasesWithNotes(t).URL).checkReleaseNotes()
	again.assertHides("Release Notes")
}

func TestAFreshInstallShowsNoReleaseNotes(t *testing.T) {
	svc, gh := newService(t), releasesWithNotes(t)
	u := launchVersion(t, svc, "0.6.0", gh.URL)

	u.checkReleaseNotes()

	u.assertHides("Release Notes")
	if st := mustUpdateStateOf(t, svc); st.LastOpenedVersion != "v0.6.0" {
		t.Errorf("last version opened = %q on a fresh install, want v0.6.0", st.LastOpenedVersion)
	}
	if gh.Hits() != 0 {
		t.Errorf("GitHub was asked %d times on a fresh install, want never", gh.Hits())
	}
}

func TestADatabaseFromBeforeReleaseNotesShowsThisVersionsOnly(t *testing.T) {
	svc := inUse(t, newService(t), "")
	u := launchVersion(t, svc, "0.4.0", releasesWithNotes(t).URL)

	u.checkReleaseNotes()

	u.assertShows("Release Notes", "news of v0.4.0")
	u.assertHides("news of v0.3.0", "news of v0.5.0")
}

func TestReleaseNotesThatCantBeFetchedAreTriedAgainNextLaunch(t *testing.T) {
	svc := inUse(t, newService(t), "v0.3.0")
	u := launchVersion(t, svc, "0.4.0", updatetest.Failing(t, http.StatusInternalServerError).URL)

	u.checkReleaseNotes()

	u.assertHides("Release Notes")
	u.assertMessagesHide("Release Notes", "GitHub")
	if st := mustUpdateStateOf(t, svc); st.LastOpenedVersion != "v0.3.0" {
		t.Errorf("last version opened = %q after a failed fetch, want v0.3.0 kept", st.LastOpenedVersion)
	}

	again := launchVersion(t, svc, "0.4.0", releasesWithNotes(t).URL).checkReleaseNotes()
	again.assertShows("Release Notes", "news of v0.4.0")
}

func TestReleaseNotesStayAwayFromVersionlessBuildsAndOlderVersions(t *testing.T) {
	gh := releasesWithNotes(t)
	dev := inUse(t, newService(t), "v0.3.0")
	launchVersion(t, dev, "", gh.URL).checkReleaseNotes().assertHides("Release Notes")
	if st := mustUpdateStateOf(t, dev); st.LastOpenedVersion != "v0.3.0" {
		t.Errorf("a dev build recorded %q as last opened", st.LastOpenedVersion)
	}

	older := inUse(t, newService(t), "v0.5.0")
	launchVersion(t, older, "0.4.0", gh.URL).checkReleaseNotes().assertHides("Release Notes")
	if gh.Hits() != 0 {
		t.Errorf("GitHub was asked %d times, want never", gh.Hits())
	}
}

func TestAnInAppUpdateSavesTheReleaseNotesForAnOfflineRelaunch(t *testing.T) {
	svc, in := inUse(t, newService(t), "v0.3.0"), install(t)
	gh := updatetest.Serve(t,
		updatetest.Release{Tag: "v0.3.0", Binary: "v0.3.0 binary", Notes: "* news of v0.3.0"},
		updatetest.Release{Tag: "v0.4.0", Binary: "v0.4.0 binary", Notes: "* news of v0.4.0"},
	)
	u := launchV030(t, svc, gh, in).checkForUpdate()
	u.press("y")
	for !strings.Contains(u.screen(), "Getting its Release Notes") {
		if !u.downloadStep() {
			t.Fatal("the Update never said it was getting the Release Notes")
		}
	}
	u.assertShows("Installed v0.4.0. Getting its Release Notes…")
	u.press("esc")
	u.assertHides("Cancel the Update?")
	u.finishDownload()
	if !u.quit() || !slices.Equal(u.relaunched, []string{"v0.4.0"}) {
		t.Fatalf("relaunched %v, want v0.4.0", u.relaunched)
	}

	relaunched := launchWith(t, svc, config.Config{DefaultCurrency: "EUR"})
	relaunched.m = relaunched.m.(ui.Model).WithUpdates(ui.Updates{
		Version: "0.4.0", GitHubAPI: updatetest.Offline(t), Executable: in.path, UpdatedTo: "v0.4.0",
	})
	relaunched.checkReleaseNotes()

	relaunched.assertShows("Release Notes", "news of v0.4.0")
	relaunched.assertHides("news of v0.3.0")
	relaunched.press("enter")
	relaunched.assertHides("Release Notes")
	relaunched.assertMessages("✓ Updated to v0.4.0")
	if st := mustUpdateStateOf(t, svc); st.LastOpenedVersion != "v0.4.0" || st.ReleaseNotes != "" {
		t.Errorf("Update state once shown = %+v, want v0.4.0 opened and the saved Release Notes cleared", st)
	}
}

func TestReleaseNotesWaitWhileAFormIsOpenAndComeBeforeAnUpdateOffer(t *testing.T) {
	svc, in := inUse(t, newService(t), "v0.2.0"), install(t)
	gh := releasesWithNotes(t)
	u := launchAs(t, svc, "0.3.0", gh.URL, in.path, config.Config{DefaultCurrency: "EUR"})
	u.press("n")

	u.checkReleaseNotes().checkForUpdate()
	u.assertShows("Add Entry")
	u.assertHides("Release Notes", "Update available")
	if st := mustUpdateStateOf(t, svc); st.LastOpenedVersion != "v0.2.0" {
		t.Errorf("last version opened = %q before the Release Notes showed, want v0.2.0", st.LastOpenedVersion)
	}

	u.press("esc")
	u.assertShows("Release Notes", "news of v0.3.0")
	u.assertHides("Update available")
	u.press("s")
	u.assertShows("Release Notes")
	u.assertHides("Start Timer")

	u.press("esc")
	u.assertShows("Update available", "v0.3.0 → v0.6.0")
}

func TestLongReleaseNotesScroll(t *testing.T) {
	u := longReleaseNotes(t, inUse(t, newService(t), ""))

	u.assertShows("change number 1 ", "lines 1–")
	u.assertHides("change number 60")

	u.press("G")
	u.assertShows("change number 60")
	u.assertHides("change number 1 ")

	u.press("g", "g")
	u.assertShows("change number 1 ")
}

// longReleaseNotes opens the TUI over svc as v0.4.0, last opened as
// v0.3.0, showing Release Notes of 60 changes.
func longReleaseNotes(t *testing.T, svc *service.Service) *tui {
	t.Helper()
	var notes strings.Builder
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&notes, "* change number %d\n", i)
	}
	gh := updatetest.Serve(t, updatetest.Release{Tag: "v0.4.0", Binary: "v0.4.0 binary", Notes: notes.String()})
	if err := svc.RecordVersionOpened(context.Background(), "v0.3.0"); err != nil {
		t.Fatal(err)
	}
	return launchVersion(t, svc, "0.4.0", gh.URL).checkReleaseNotes()
}

func TestTheWheelScrollsTheReleaseNotes(t *testing.T) {
	u := longReleaseNotes(t, inUse(t, newService(t), ""))
	u.assertShows("change number 1 ", "lines 1–")

	u.wheel("change number 5 ", 1)
	u.assertShows("lines 4–")
	u.wheel("change number 5 ", 2)
	u.assertShows("lines 10–")
	u.assertHides("change number 5 ")

	u.wheel("change number 12 ", -1)
	u.assertShows("lines 7–")
}

func TestTheWheelStopsAtTheEndsOfTheReleaseNotes(t *testing.T) {
	u := longReleaseNotes(t, inUse(t, newService(t), ""))

	u.wheel("change number 5 ", -2)
	u.assertShows("change number 1 ", "lines 1–")

	u.wheel("change number 5 ", 30)
	u.assertShows("change number 60", "lines 35–62 of 62")
	u.wheel("change number 60", 1)
	u.assertShows("lines 35–62 of 62")

	u.wheel("change number 50", -1)
	u.assertShows("lines 32–59 of 62")
}

func TestTheWheelScrollsTheReleaseNotesNotTheListsBehindThem(t *testing.T) {
	u := longReleaseNotes(t, thirtyClients(t))

	// The pointer over Clients, beside the dialog.
	u.wheel("Client 03", 2)
	u.assertShows("lines 7–")
	u.click("Client 02")

	u.press("esc")
	u.assertShows("Client 01", "1 of 32")
	u.assertFocus("Entries")
	u.assertRow("▌▸All")
}

func TestTheTUIShowsReleaseNotesOfflineAfterCronosUpdate(t *testing.T) {
	svc, in := inUse(t, newService(t), "v0.3.0"), install(t)
	gh := updatetest.Serve(t,
		updatetest.Release{Tag: "v0.3.0", Binary: "v0.3.0 binary", Notes: "* news of v0.3.0"},
		updatetest.Release{Tag: "v0.4.0", Binary: "v0.4.0 binary", Notes: "* news of v0.4.0"},
	)
	var stdout, stderr bytes.Buffer
	code := cli.Run([]string{"update"}, cli.Env{
		Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
		DBPath: dbPaths[svc], ConfigPath: filepath.Join(t.TempDir(), "config.toml"),
		Version: "v0.3.0", GitHubAPI: gh.URL, Executable: in.path,
	})
	if code != 0 || stdout.String() != "Updated to v0.4.0\n" {
		t.Fatalf("cronos update = %d, %q (stderr %q), want it to install v0.4.0", code, stdout.String(), stderr.String())
	}

	u := launchAs(t, svc, "0.4.0", updatetest.Offline(t), in.path, config.Config{DefaultCurrency: "EUR"}).checkReleaseNotes()

	u.assertShows("Release Notes", "news of v0.4.0")
	u.assertHides("news of v0.3.0")
}
