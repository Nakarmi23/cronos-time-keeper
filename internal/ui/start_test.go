package ui_test

import (
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// timer is the running Timer, failing the test when none runs.
func (u *tui) timer() service.Entry {
	u.t.Helper()
	e, err := u.svc.Timer(u.t.Context())
	if err != nil || e == nil {
		u.t.Fatalf("Timer() = %v, %v; want one running", e, err)
	}
	return *e
}

func TestSStartsATimerFromThePopup(t *testing.T) {
	svc, c := timerFixture(t)
	u := startTUI(t, svc, c)

	u.press("s")
	u.assertShows("Start Timer", "Description", "Project", "Billable")
	u.assertHintBar("INSERT")

	u.typeText("Fix login bug").press("enter")

	u.assertHides("Start Timer")
	u.assertStatusBar("● 0:00:00 Fix login bug · No Project")
	u.assertMessages(`✓ Started "Fix login bug".`)
	if e := u.timer(); e.Description != "Fix login bug" || e.Project != nil || e.Billable {
		t.Errorf("Timer = %+v, want Fix login bug with no Project, not Billable", e)
	}
}

// timerProjectName is the running Timer's Project's name, or "No Project".
func (u *tui) timerProjectName() string {
	u.t.Helper()
	if p := u.timer().Project; p != nil {
		return p.Name
	}
	return "No Project"
}

// startFixture is timerFixture with Globex's Marketing, whose Slug is mkt,
// added.
func startFixture(t *testing.T) (*service.Service, *clock) {
	t.Helper()
	svc, c := timerFixture(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Marketing", Slug: "mkt", ClientID: mustClient(t, svc, "globex").ID})
	return svc, c
}

func TestSPicksTheProjectFromTheCursorOrTheNarrowing(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []string
		want string
	}{
		{"the Project row in Projects", []string{"2", "j"}, "Marketing"},
		{"the narrowed Project", []string{"2", "j", "enter", "1"}, "Marketing"},
		{"the narrowed Project, from Entries", []string{"2", "j", "enter", "3"}, "Marketing"},
		{"the narrowed Client's first Project", []string{"j", "j", "j", "enter"}, "Marketing"},
		{"a Personal Project", []string{"j", "enter", "4"}, "Blog"},
		{"No Project with nothing narrowed", []string{"3"}, "No Project"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, c := startFixture(t)
			u := startTUI(t, svc, c).press(tc.keys...)

			u.press("s", "enter")

			if got := u.timerProjectName(); got != tc.want {
				t.Errorf("Timer on %q, want %q", got, tc.want)
			}
		})
	}
}

func TestThePickerSearchesByProjectClientAndSlug(t *testing.T) {
	for _, tc := range []struct {
		search string
		keys   []string
		want   string
	}{
		{"portal", nil, "Portal"},
		{"mkt", nil, "Marketing"},
		{"globex", []string{"down"}, "Portal"},
		{"personal", nil, "Blog"},
		{"no proj", nil, "No Project"},
	} {
		t.Run(tc.search, func(t *testing.T) {
			svc, c := startFixture(t)
			u := startTUI(t, svc, c).press("s", "tab").typeText(tc.search).press(tc.keys...)
			u.assertShows("/" + tc.search)

			u.press("enter")

			if got := u.timerProjectName(); got != tc.want {
				t.Errorf("Timer on %q, want %q", got, tc.want)
			}
		})
	}
}

func TestThePickerListsProjectsWithTheirClientAndNoProject(t *testing.T) {
	svc, c := startFixture(t)
	u := startTUI(t, svc, c)

	u.press("s", "tab")

	u.assertShows("▌ No Project", "Marketing  Globex", "Site  Acme", "Blog  Personal")
	u.assertHintBar("↑/↓ pick")
}

func TestBillableFollowsThePickedProjectAndCanBeFlipped(t *testing.T) {
	svc, c := startFixture(t)
	u := startTUI(t, svc, c).press("s", "tab").typeText("site").press("tab")
	u.assertShows("Billable      ← yes →")

	// Picking another Project takes its Billable.
	u.press("shift+tab", "ctrl+u").typeText("blog").press("tab")
	u.assertShows("Billable      ← no →")

	u.press(" ", "enter")

	if e := u.timer(); e.Project == nil || e.Project.Name != "Blog" || !e.Billable {
		t.Errorf("Timer = %+v, want Blog, Billable", e)
	}
	u.assertStatusBar("Personal › Blog $")
}

func TestBillableIsOffAndFixedForNoProject(t *testing.T) {
	svc, c := startFixture(t)
	u := startTUI(t, svc, c).press("s", "tab", "tab")
	u.assertShows("Billable      no  (never with No Project)")

	u.press(" ", "right", "enter")

	if e := u.timer(); e.Billable {
		t.Errorf("Timer = %+v, want it not Billable", e)
	}
}

func TestStartingSwitchesFromTheRunningTimer(t *testing.T) {
	svc, c := startFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "Old"})
	c.now = c.now.Add(10 * time.Minute)
	u := startTUI(t, svc, c)

	u.press("s").typeText("New").press("enter")

	u.assertMessages(`✓ Stopped "Old" after 0:10:00.`, `✓ Started "New".`)
	u.assertStatusBar("● 0:00:00 New")
	u.assertEntries("● New")
}

func TestEscCancelsTheStartPopup(t *testing.T) {
	svc, c := startFixture(t)
	u := startTUI(t, svc, c)

	u.press("s").typeText("Nope").press("esc")

	u.assertHides("Start Timer")
	u.assertHintBar("NORMAL")
	u.assertStatusBar("No Timer")
	u.assertMessagesHide("Started")
	if e, err := svc.Timer(t.Context()); err != nil || e != nil {
		t.Errorf("Timer() = %+v, %v; want none", e, err)
	}
}

func TestStartingOnAnArchivedProjectShowsWhyBesideIt(t *testing.T) {
	svc, c := startFixture(t)
	if _, _, err := svc.ArchiveProject(t.Context(), mustProject(t, svc, "site").ID); err != nil {
		t.Fatal(err)
	}
	u := startTUI(t, svc, c).press("2", ".", "g", "g", "j")

	u.press("s", "enter")

	u.assertShows("Start Timer", "Site (archived)", `project "Site" is archived; restore it first`)
	u.assertStatusBar("No Timer")
}

func TestNothingMatchingThePickersSearchIsAnError(t *testing.T) {
	svc, c := startFixture(t)
	u := startTUI(t, svc, c).press("s", "tab").typeText("zzz")
	u.assertShows("No Project matches.")

	u.press("enter")

	u.assertShows("Start Timer", "nothing matches the search")
	u.assertStatusBar("No Timer")
}

func TestSIsInTheHintBarAndTheHelpPopup(t *testing.T) {
	svc, c := startFixture(t)
	u := startTUI(t, svc, c)
	u.assertHintBar("s start a Timer")
	u.press("3")
	u.assertHintBar("NORMAL  s start a Timer")

	u.press("?")

	u.assertHelpLists("s start a Timer")
}

func TestSPicksTheNarrowedClientsOwnProjectNotOneNamedLikeIt(t *testing.T) {
	svc, c := startFixture(t)
	// Acme's, listed before Globex's Projects, but not Globex's.
	mustCreateProject(t, svc, service.NewProject{Name: "Globex Integration", ClientID: mustClient(t, svc, "acme").ID})
	u := startTUI(t, svc, c).press("j", "j", "j", "enter")

	u.press("s", "enter")

	if got := u.timerProjectName(); got != "Marketing" {
		t.Errorf("Timer on %q, want Globex's Marketing", got)
	}
}

func TestStartingAsksForTheEndedTimersMissingDescription(t *testing.T) {
	svc, c := startFixture(t)
	mustStartTimer(t, svc, service.NewTimer{ProjectID: mustProject(t, svc, "site").ID})
	c.now = c.now.Add(10 * time.Minute)
	u := startTUI(t, svc, c)

	u.press("s")
	u.assertShows("Ended Timer", "Starting ends the running Timer on Acme › Site, running since 09:00, which has no Description.")

	// It can't be left empty.
	u.typeText("New").press("enter")
	u.assertShows("Start Timer", "Type a Description for the Timer this ends.")
	u.assertStatusBar("● 0:10:00 (no description)")

	// enter on the Ended Timer field starts too, once it is filled.
	u.typeText("Fix login bug")
	u.assertShows("Ended Timer   Fix login bug")
	u.press("enter")

	u.assertHides("Start Timer")
	u.assertMessages(`✓ Stopped "Fix login bug" after 0:10:00.`, `✓ Started "New".`)
	u.assertStatusBar("● 0:00:00 New")
}

func TestStartingNamesAnEndedTimerWithNoProjectByWhenItStarted(t *testing.T) {
	svc, c := startFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Start: ptr(c.now.Add(-24 * time.Hour))})
	u := startTUI(t, svc, c)

	u.press("s")

	u.assertShows("Starting ends the running Timer with no Project yet, running since 2026-10-27 09:00, which has no Description.")
	u.assertHides("on No Project")
}

func TestStartingDoesNotAskWhenTheRunningTimerHasADescription(t *testing.T) {
	svc, c := startFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "Old"})
	u := startTUI(t, svc, c)

	u.press("s")

	u.assertHides("Ended Timer")
}
