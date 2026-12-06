package ui_test

import (
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// onReviewPR is the TUI over entriesFixture with the cursor on Yesterday's
// "Review PR", on Acme's Site and Billable, in Entries.
func onReviewPR(t *testing.T, svc *service.Service, c *clock) *tui {
	t.Helper()
	u := startTUI(t, svc, c).press("3", "j")
	u.assertCursorOn("Review PR", "2 of 4")
	return u
}

func TestCContinuesTheEntryUnderTheCursor(t *testing.T) {
	svc, c := entriesFixture(t)
	u := onReviewPR(t, svc, c)

	u.press("c", "y")

	u.assertHides("Start Timer")
	u.assertStatusBar("● 0:00:00 Review PR · Acme › Site $")
	u.assertMessages(`✓ Started "Review PR".`)
	if e := u.timer(); e.Description != "Review PR" || e.Project == nil || e.Project.Name != "Site" || !e.Billable {
		t.Errorf("Timer = %+v, want Review PR on Site, Billable", e)
	}
	// The past Entry is left as it was, beside the new Timer.
	u.assertEntries("● Review PR 0:00:00", "Acme › Site · 09:00 – now · $ billable",
		"Today · Wed 2026-10-28")
	u.assertShows("Acme › Site · 14:00 – 15:30 · $ billable")
	u.assertCursorOn("● Review PR", "1 of 5")
}

func TestContinuingKeepsTheEntrysBillableNotTheProjects(t *testing.T) {
	svc, c := entriesFixture(t)
	site := mustProject(t, svc, "site")
	mustCreateEntry(t, svc, service.NewEntry{Start: at(t, 28, "07:00"), End: at(t, 28, "07:30"),
		ProjectID: site.ID, Description: "Unbilled", Billable: ptr(false)})
	u := startTUI(t, svc, c).press("3", "j")
	u.assertCursorOn("Unbilled", "2 of 5")

	u.press("c", "y")

	if e := u.timer(); e.Description != "Unbilled" || e.Billable {
		t.Errorf("Timer = %+v, want Unbilled, not Billable", e)
	}
}

func TestContinuingTakesTheProjectsRateAsItIsNow(t *testing.T) {
	svc, c := entriesFixture(t)
	u := onReviewPR(t, svc, c)
	if _, _, err := svc.UpdateProject(t.Context(), mustProject(t, svc, "site").ID,
		service.ProjectChanges{Rate: ptr("120")}); err != nil {
		t.Fatal(err)
	}

	u.press("c", "y")

	e := u.timer()
	if e.Rate == nil || e.Rate.String() != "120.00" {
		t.Errorf("Timer's Rate = %v, want the Project's 120.00 now", e.Rate)
	}
	entries, err := svc.ListEntries(t.Context(), service.EntryFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, old := range entries {
		if old.Description == "Review PR" && old.End != nil && old.Rate != nil {
			t.Errorf("past Entry's Rate = %v, want it left with none", old.Rate)
		}
	}
}

func TestContinuingSwitchesFromTheRunningTimer(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "Old"})
	c.now = c.now.Add(10 * time.Minute)
	u := startTUI(t, svc, c).press("3", "j", "j")
	u.assertCursorOn("Review PR", "3 of 5")

	u.press("c", "y")

	u.assertMessages(`✓ Stopped "Old" after 0:10:00.`, `✓ Started "Review PR".`)
	u.assertStatusBar("● 0:00:00 Review PR")
}

func TestContinuingAnEntryOnAnArchivedProjectIsAnError(t *testing.T) {
	svc, c := entriesFixture(t)
	if _, _, err := svc.ArchiveProject(t.Context(), mustProject(t, svc, "site").ID); err != nil {
		t.Fatal(err)
	}
	u := onReviewPR(t, svc, c)

	u.press("c", "y")

	u.assertShows("Error", `project "Site" is archived; restore it first`)
	u.assertStatusBar("No Timer")
}

func TestCOnTheRunningTimerDoesNothing(t *testing.T) {
	svc, c := entriesFixture(t)
	running := mustStartTimer(t, svc, service.NewTimer{Description: "Old"})
	c.now = c.now.Add(10 * time.Minute)
	u := startTUI(t, svc, c).press("3")
	u.assertCursorOn("● Old", "1 of 5")
	u.assertHintBar("s start a Timer")
	u.assertHintBarHides("continue")

	u.press("c")

	u.assertHides("Continue Entry", "Start Timer")
	u.assertStatusBar("● 0:10:00 Old")
	if e := u.timer(); e.ID != running.ID {
		t.Errorf("Timer = %+v, want %+v still running", e, running)
	}
}

func TestSOnAFinishedEntryOpensTheStartPopup(t *testing.T) {
	svc, c := entriesFixture(t)
	u := onReviewPR(t, svc, c)

	u.press("s")

	u.assertHides("Continue Entry")
	u.assertShows("Start Timer")
	u.assertHides("Description   Review PR")
	u.assertStatusBar("No Timer")
}

func TestSOnAFinishedEntryStartsFromTheNarrowingNotTheEntry(t *testing.T) {
	svc, c := entriesFixture(t)
	// Nothing is narrowed, so No Project, not the Entry's Site.
	u := onReviewPR(t, svc, c)

	u.press("s", "enter")

	if e := u.timer(); e.Description != "" || e.Project != nil || e.Billable {
		t.Errorf("Timer = %+v, want one on No Project, not Review PR on Site", e)
	}
}

func TestCDoesNothingInVisualMode(t *testing.T) {
	svc, c := entriesFixture(t)
	u := onReviewPR(t, svc, c)

	u.press("V", "c")

	u.assertHides("Continue Entry", "Start Timer")
	u.assertStatusBar("No Timer")
}

func TestCDoesNothingInOtherPanes(t *testing.T) {
	for _, pane := range []string{"1", "2", "4"} {
		t.Run(pane, func(t *testing.T) {
			svc, c := entriesFixture(t)
			u := startTUI(t, svc, c).press("3", "j", pane)

			u.press("c")

			u.assertHides("Continue Entry", "Start Timer")
			u.assertStatusBar("No Timer")
		})
	}
}

func TestContinuingAsksForTheEndedTimersMissingDescription(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{})
	c.now = c.now.Add(10 * time.Minute)
	u := startTUI(t, svc, c).press("3", "j", "j")
	u.assertCursorOn("Review PR", "3 of 5")

	u.press("c", "y")

	// The Start popup opens with the Entry filled in, on the Ended Timer.
	u.assertShows("Start Timer", "Description   Review PR", "Billable      yes", "Ended Timer")
	u.typeText("Fix login bug").press("enter")

	u.assertMessages(`✓ Stopped "Fix login bug" after 0:10:00.`, `✓ Started "Review PR".`)
	if e := u.timer(); e.Description != "Review PR" || e.Project == nil || e.Project.Name != "Site" || !e.Billable {
		t.Errorf("Timer = %+v, want Review PR on Site, Billable", e)
	}
}

func TestStartAndContinueAreInTheEntriesHintBarAndHelp(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3")

	u.assertHintBar("NORMAL  s start a Timer • c continue")
	u.press("?")
	u.assertHelpLists("s start a Timer", "c continue")
}

func TestContinueIsNotInTheHintBarOrHelpOnTheRunningTimer(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "Old"})
	u := startTUI(t, svc, c).press("3")
	u.assertCursorOn("● Old", "1 of 5")

	u.assertHintBarHides("continue")
	u.press("?")
	u.assertHelpLists("s start a Timer")
	u.assertHides("c continue")
}

func TestContinueIsNotInTheHintBarOrHelpOfOtherPanes(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "2")

	u.assertHintBarHides("continue")
	u.press("?")
	u.assertHides("c continue")
}

func TestContinuingOnAnArchivedProjectIsAnErrorEvenWhenTheTimerNeedsADescription(t *testing.T) {
	svc, c := entriesFixture(t)
	if _, _, err := svc.ArchiveProject(t.Context(), mustProject(t, svc, "site").ID); err != nil {
		t.Fatal(err)
	}
	mustStartTimer(t, svc, service.NewTimer{})
	u := startTUI(t, svc, c).press("3", "j", "j")
	u.assertCursorOn("Review PR", "3 of 5")

	u.press("c", "y")

	u.assertHides("Start Timer")
	u.assertShows("Error", `project "Site" is archived; restore it first`)
	u.assertStatusBar("● 0:00:00 (no description)")
}

func TestContinuingAsksFirst(t *testing.T) {
	svc, c := entriesFixture(t)
	u := onReviewPR(t, svc, c)

	u.press("c")

	u.assertShows("Continue Entry", `Start a new Timer for "Review PR" on Acme › Site?`,
		"Cancel (n)", "Continue (y)")
	u.assertHintBar("y continue")
	u.assertStatusBar("No Timer")
}

func TestContinuingAsksFirstNamingTheTimerItStops(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "Old"})
	u := startTUI(t, svc, c).press("3", "j", "j")

	u.press("c")

	u.assertShows(`Start a new Timer for "Review PR" on Acme › Site? This stops "Old".`)
}

func TestCancellingContinueLeavesEverythingAsItWas(t *testing.T) {
	for _, cancel := range []string{"n", "esc", "enter"} {
		t.Run(cancel, func(t *testing.T) {
			svc, c := entriesFixture(t)
			u := onReviewPR(t, svc, c)

			u.press("c", cancel)

			u.assertHides("Continue Entry")
			u.assertStatusBar("No Timer")
			u.assertMessagesHide("Started")
			u.assertCursorOn("Review PR", "2 of 4")
		})
	}
}
