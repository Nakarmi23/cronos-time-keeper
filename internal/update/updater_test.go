package update_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/build"
	"github.com/Nakarmi23/cronos-time-keeper/internal/update"
	"github.com/Nakarmi23/cronos-time-keeper/internal/update/updatetest"
)

// memStore is an in-memory Update state, as the database keeps it.
type memStore struct {
	state   update.State
	hasData bool
	// saveErr, when set, is what saving Release Notes fails with.
	saveErr error
}

func (s *memStore) UpdateState(context.Context) (update.State, error) { return s.state, nil }

func (s *memStore) RecordUpdateCheck(_ context.Context, at time.Time) error {
	s.state.LastChecked = at
	return nil
}

func (s *memStore) SkipUpdate(_ context.Context, version string) error {
	s.state.SkippedVersion = version
	return nil
}

func (s *memStore) RecordVersionOpened(_ context.Context, version string) error {
	s.state.LastOpenedVersion = version
	s.state.ReleaseNotesVersion, s.state.ReleaseNotes = "", ""
	return nil
}

func (s *memStore) SaveReleaseNotes(_ context.Context, version, notes string) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	s.state.ReleaseNotesVersion, s.state.ReleaseNotes = version, notes
	return nil
}

func (s *memStore) HasData(context.Context) (bool, error) { return s.hasData, nil }

var now = time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)

// updater is an Updater for the build version, finding releases on gh and
// keeping its state in store, at now.
func updater(t *testing.T, version string, gh *updatetest.GitHub, store update.Store) update.Updater {
	t.Helper()
	u, ok := update.New(update.Config{
		Version: version, API: gh.URL, Executable: t.TempDir() + "/cronos",
		Store: store, Now: func() time.Time { return now },
	})
	if !ok {
		t.Fatalf("New(%q) reported no release version", version)
	}
	return u
}

func v040(t *testing.T) *updatetest.GitHub {
	t.Helper()
	return updatetest.Serve(t,
		updatetest.Release{Tag: "v0.3.0", Binary: "v0.3.0 binary"},
		updatetest.Release{Tag: "v0.4.0", Binary: "v0.4.0 binary"},
	)
}

func TestABuildWithNoReleaseVersionHasNoUpdater(t *testing.T) {
	for _, version := range []string{"", "dev", "not-a-version"} {
		if _, ok := update.New(update.Config{Version: version}); ok {
			t.Errorf("New(%q) reported a release version", version)
		}
	}
}

func TestADevelopmentBuildHasNoUpdater(t *testing.T) {
	for _, version := range []string{"", "dev", "v0.3.0-27-g3c4ec8e", "v0.3.0"} {
		if _, ok := update.New(update.Config{Build: build.Development, Version: version}); ok {
			t.Errorf("New(build=%v, %q) reported an Updater", build.Development, version)
		}
	}

	// A Release build with a release-looking version still gets one.
	if _, ok := update.New(update.Config{Build: build.Release, Version: "0.3.0"}); !ok {
		t.Error("New(build=Release, \"0.3.0\") reported no Updater")
	}
}

func TestOfferOnLaunchChecksAtMostOnceADay(t *testing.T) {
	gh, store := v040(t), &memStore{}
	store.state.LastChecked = now.Add(-23 * time.Hour)

	offer, err := updater(t, "0.3.0", gh, store).OfferOnLaunch(context.Background())

	if offer != nil || err != nil || gh.Hits() != 0 {
		t.Fatalf("OfferOnLaunch within a day = %v, %v after %d requests, want nothing asked", offer, err, gh.Hits())
	}

	store.state.LastChecked = now.Add(-25 * time.Hour)
	offer, err = updater(t, "0.3.0", gh, store).OfferOnLaunch(context.Background())

	if err != nil || offer == nil || offer.Tag != "v0.4.0" {
		t.Fatalf("OfferOnLaunch a day later = %v, %v, want v0.4.0 offered", offer, err)
	}
	if !store.state.LastChecked.Equal(now) {
		t.Errorf("check recorded at %v, want %v", store.state.LastChecked, now)
	}
}

func TestOfferOnLaunchNeverOffersTheSkippedVersionButANewerOne(t *testing.T) {
	store := &memStore{}
	store.state.SkippedVersion = "v0.4.0"

	offer, err := updater(t, "0.3.0", v040(t), store).OfferOnLaunch(context.Background())
	if offer != nil || err != nil {
		t.Fatalf("OfferOnLaunch = %v, %v, want the skipped v0.4.0 not offered", offer, err)
	}
	if store.state.LastChecked.IsZero() {
		t.Error("a check that found only the skipped version wasn't recorded")
	}

	store.state.LastChecked = time.Time{}
	newer := updatetest.Serve(t,
		updatetest.Release{Tag: "v0.4.0", Binary: "v0.4.0 binary"},
		updatetest.Release{Tag: "v0.5.0", Binary: "v0.5.0 binary"})
	offer, err = updater(t, "0.3.0", newer, store).OfferOnLaunch(context.Background())
	if err != nil || offer == nil || offer.Tag != "v0.5.0" {
		t.Fatalf("OfferOnLaunch = %v, %v, want v0.5.0 offered", offer, err)
	}
}

func TestOfferOnLaunchRecordsOnlyACheckThatWorks(t *testing.T) {
	for name, api := range map[string]func(*testing.T) *updatetest.GitHub{
		"server error": func(t *testing.T) *updatetest.GitHub { return updatetest.Failing(t, http.StatusInternalServerError) },
		"newest":       func(t *testing.T) *updatetest.GitHub { return v040(t) },
	} {
		t.Run(name, func(t *testing.T) {
			store := &memStore{}
			version := "0.4.0"
			_, err := updater(t, version, api(t), store).OfferOnLaunch(context.Background())

			worked := err == nil
			if worked != (name == "newest") {
				t.Fatalf("OfferOnLaunch error = %v", err)
			}
			if recorded := !store.state.LastChecked.IsZero(); recorded != worked {
				t.Errorf("check recorded = %v, want %v", recorded, worked)
			}
		})
	}
}

func TestOfferOnLaunchSaysWhetherTheBinaryCanBeReplaced(t *testing.T) {
	gh := v040(t)
	u, _ := update.New(update.Config{Version: "0.3.0", API: gh.URL, Executable: "", Store: &memStore{}})

	offer, err := u.OfferOnLaunch(context.Background())
	if err != nil || offer == nil || offer.CanReplace {
		t.Errorf("OfferOnLaunch with no binary found = %+v, %v, want v0.4.0 offered and CanReplace false", offer, err)
	}

	offer, err = updater(t, "0.3.0", gh, &memStore{}).OfferOnLaunch(context.Background())
	if err != nil || offer == nil || !offer.CanReplace {
		t.Errorf("OfferOnLaunch in a writable folder = %+v, %v, want CanReplace", offer, err)
	}
}

func TestCheckIgnoresTheIntervalAndSkippedVersionAndRecordsNothing(t *testing.T) {
	store := &memStore{}
	store.state.LastChecked = now.Add(-time.Hour)
	store.state.SkippedVersion = "v0.4.0"
	before := store.state

	rel, err := updater(t, "0.3.0", v040(t), store).Check(context.Background())

	if err != nil || rel == nil || rel.Tag != "v0.4.0" {
		t.Fatalf("Check = %v, %v, want v0.4.0", rel, err)
	}
	if store.state != before {
		t.Errorf("Check changed the Update state to %+v", store.state)
	}
}

// releasesWithNotes publishes v0.2.0 to v0.5.0, each with Release Notes
// saying "news of" its version.
func releasesWithNotes(t *testing.T) *updatetest.GitHub {
	t.Helper()
	var releases []updatetest.Release
	for _, tag := range []string{"v0.2.0", "v0.3.0", "v0.4.0", "v0.5.0"} {
		releases = append(releases, updatetest.Release{Tag: tag, Binary: tag + " binary", Notes: "* news of " + tag})
	}
	return updatetest.Serve(t, releases...)
}

// notesToShow is what NotesToShow says for the build version over store,
// with GitHub at gh.
func notesToShow(t *testing.T, version string, gh *updatetest.GitHub, store update.Store) (string, string, bool) {
	t.Helper()
	return updater(t, version, gh, store).NotesToShow(context.Background())
}

func TestNotesToShowAreEveryReleaseSinceTheVersionLastOpened(t *testing.T) {
	store := &memStore{hasData: true}
	store.state.LastOpenedVersion = "v0.2.0"

	version, notes, ok := notesToShow(t, "0.4.0", releasesWithNotes(t), store)

	if !ok || version != "v0.4.0" {
		t.Fatalf("NotesToShow = %q, %q, %v, want v0.4.0's", version, notes, ok)
	}
	if notes != "## v0.4.0\n\n* news of v0.4.0\n\n## v0.3.0\n\n* news of v0.3.0" {
		t.Errorf("notes = %q, want v0.4.0's then v0.3.0's", notes)
	}
	if store.state.LastOpenedVersion != "v0.2.0" {
		t.Errorf("last opened = %q before the notes were seen, want v0.2.0 kept", store.state.LastOpenedVersion)
	}
}

func TestNotesToShowOnAFirstLaunch(t *testing.T) {
	t.Run("fresh database", func(t *testing.T) {
		gh, store := releasesWithNotes(t), &memStore{}

		if _, _, ok := notesToShow(t, "0.4.0", gh, store); ok {
			t.Error("a fresh install was shown Release Notes")
		}
		if store.state.LastOpenedVersion != "v0.4.0" || gh.Hits() != 0 {
			t.Errorf("last opened = %q after %d requests, want v0.4.0 recorded without asking GitHub",
				store.state.LastOpenedVersion, gh.Hits())
		}
	})
	t.Run("database in use", func(t *testing.T) {
		store := &memStore{hasData: true}

		_, notes, ok := notesToShow(t, "0.4.0", releasesWithNotes(t), store)

		if !ok || notes != "## v0.4.0\n\n* news of v0.4.0" {
			t.Errorf("NotesToShow = %q, %v, want this version's only", notes, ok)
		}
	})
}

func TestNotesToShowPreferTheSavedNotes(t *testing.T) {
	store := &memStore{hasData: true}
	store.state.LastOpenedVersion = "v0.3.0"
	store.state.ReleaseNotesVersion, store.state.ReleaseNotes = "v0.4.0", "saved notes"
	gh := updatetest.Failing(t, http.StatusInternalServerError)

	_, notes, ok := notesToShow(t, "0.4.0", gh, store)

	if !ok || notes != "saved notes" || gh.Hits() != 0 {
		t.Errorf("NotesToShow = %q, %v after %d requests, want the saved notes without asking GitHub", notes, ok, gh.Hits())
	}

	store.state.ReleaseNotesVersion = "v0.3.5"
	if _, notes, ok := notesToShow(t, "0.4.0", releasesWithNotes(t), store); !ok || notes != "## v0.4.0\n\n* news of v0.4.0" {
		t.Errorf("NotesToShow with another version's saved = %q, %v, want v0.4.0's fetched", notes, ok)
	}
}

func TestNoNotesToShow(t *testing.T) {
	tests := map[string]struct {
		lastOpened string
		gh         func(*testing.T) *updatetest.GitHub
		recorded   string
	}{
		"same version":    {lastOpened: "v0.4.0", gh: releasesWithNotes, recorded: "v0.4.0"},
		"older version":   {lastOpened: "v0.5.0", gh: releasesWithNotes, recorded: "v0.5.0"},
		"none published":  {lastOpened: "v0.3.0", gh: func(t *testing.T) *updatetest.GitHub { return updatetest.Serve(t) }, recorded: "v0.4.0"},
		"failed to fetch": {lastOpened: "v0.3.0", gh: func(t *testing.T) *updatetest.GitHub { return updatetest.Failing(t, http.StatusBadGateway) }, recorded: "v0.3.0"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			store := &memStore{hasData: true}
			store.state.LastOpenedVersion = tt.lastOpened

			if _, notes, ok := notesToShow(t, "0.4.0", tt.gh(t), store); ok {
				t.Errorf("NotesToShow = %q, want none", notes)
			}
			if store.state.LastOpenedVersion != tt.recorded {
				t.Errorf("last opened = %q, want %q", store.state.LastOpenedVersion, tt.recorded)
			}
		})
	}
}

func TestSeeingTheNotesAndSkippingAreRecorded(t *testing.T) {
	store := &memStore{}
	store.state.ReleaseNotesVersion, store.state.ReleaseNotes = "v0.4.0", "saved notes"
	u := updater(t, "0.4.0", v040(t), store)

	if err := u.NotesSeen(context.Background(), "v0.4.0"); err != nil {
		t.Fatal(err)
	}
	if err := u.Skip(context.Background(), "v0.5.0"); err != nil {
		t.Fatal(err)
	}

	want := update.State{LastOpenedVersion: "v0.4.0", SkippedVersion: "v0.5.0"}
	if store.state != want {
		t.Errorf("state = %+v, want %+v", store.state, want)
	}
}

// installer is an Updater for the build version installed at a binary of
// its own, which it returns, finding releases on gh and keeping its state
// in store.
func installer(t *testing.T, version string, gh *updatetest.GitHub, store update.Store) (update.Updater, string) {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "cronos")
	if err := os.WriteFile(exe, []byte(version+" binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	u, ok := update.New(update.Config{Version: version, API: gh.URL, Executable: exe, Store: store})
	if !ok {
		t.Fatalf("New(%q) reported no release version", version)
	}
	return u, exe
}

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInstallReplacesTheBinaryThenSavesTheNotesSinceTheVersionLastOpened(t *testing.T) {
	store := &memStore{}
	store.state.LastOpenedVersion = "v0.2.0"
	gh := releasesWithNotes(t)
	u, exe := installer(t, "0.3.0", gh, store)
	rel, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var stages []string
	progress := func(p update.Progress) {
		if p.Stage == update.SavingNotes {
			stages = append(stages, "saving")
			return
		}
		stages = append(stages, p.Amount())
	}

	installed, err := u.Install(context.Background(), *rel, progress)

	if err != nil || installed.NotesErr != nil {
		t.Fatalf("Install = %+v, %v", installed, err)
	}
	if got := content(t, exe); got != "v0.5.0 binary" {
		t.Errorf("binary = %q, want v0.5.0's", got)
	}
	if len(stages) < 3 || stages[0] != "0%" || stages[len(stages)-2] != "100%" || stages[len(stages)-1] != "saving" {
		t.Errorf("progress = %q, want 0%% up to 100%%, then saving", stages)
	}
	for i := 1; i < len(stages); i++ {
		if stages[i] == stages[i-1] {
			t.Errorf("progress = %q, reports %q twice in a row", stages, stages[i])
		}
	}
	want := "## v0.5.0\n\n* news of v0.5.0\n\n## v0.4.0\n\n* news of v0.4.0\n\n## v0.3.0\n\n* news of v0.3.0"
	if store.state.ReleaseNotesVersion != "v0.5.0" || store.state.ReleaseNotes != want {
		t.Errorf("saved notes = %q for %q, want v0.5.0 back to v0.3.0's", store.state.ReleaseNotes, store.state.ReleaseNotesVersion)
	}
}

func TestInstallWithoutAStoreSavesNothing(t *testing.T) {
	u, exe := installer(t, "0.3.0", releasesWithNotes(t), nil)
	rel, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	saving := false

	installed, err := u.Install(context.Background(), *rel, func(p update.Progress) { saving = saving || p.Stage == update.SavingNotes })

	if err != nil || installed.NotesErr != nil || content(t, exe) != "v0.5.0 binary" {
		t.Fatalf("Install = %+v, %v, want v0.5.0 installed", installed, err)
	}
	if saving {
		t.Error("Install with no store reported saving Release Notes")
	}
}

func TestAFailureToSaveTheNotesStillInstalls(t *testing.T) {
	store := &memStore{saveErr: errors.New("disk full")}
	u, exe := installer(t, "0.3.0", releasesWithNotes(t), store)
	rel, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	installed, err := u.Install(context.Background(), *rel, nil)

	if err != nil || content(t, exe) != "v0.5.0 binary" {
		t.Fatalf("Install = %v, want v0.5.0 installed", err)
	}
	if installed.NotesErr == nil || !strings.Contains(installed.NotesErr.Error(), "disk full") {
		t.Errorf("NotesErr = %v, want the failure to save", installed.NotesErr)
	}
}

func TestAFailedInstallSavesNoNotes(t *testing.T) {
	store := &memStore{}
	gh := updatetest.Serve(t, updatetest.Release{Tag: "v0.4.0", Binary: "tampered", Notes: "* news", BadChecksum: true})
	u, exe := installer(t, "0.3.0", gh, store)
	rel, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	_, err = u.Install(context.Background(), *rel, nil)

	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("Install = %v, want a checksum error", err)
	}
	if content(t, exe) != "0.3.0 binary" || store.state.ReleaseNotes != "" {
		t.Errorf("a failed Install left binary %q and saved notes %q", content(t, exe), store.state.ReleaseNotes)
	}
}

func TestProgressAmounts(t *testing.T) {
	for _, tt := range []struct {
		p    update.Progress
		want string
	}{
		{update.Progress{Percent: 0}, "0%"},
		{update.Progress{Percent: 45, Bytes: 450}, "45%"},
		{update.Progress{Percent: -1, Bytes: 1_234_567}, "1.2 MB"},
	} {
		if got := tt.p.Amount(); got != tt.want {
			t.Errorf("%+v.Amount() = %q, want %q", tt.p, got, tt.want)
		}
	}
}
