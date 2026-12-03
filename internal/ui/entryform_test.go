package ui_test

import (
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// entry is the Entry described as description, failing the test unless
// exactly one is.
func (u *tui) entry(description string) service.Entry {
	u.t.Helper()
	entries, err := u.svc.ListEntries(u.t.Context(), service.EntryFilter{})
	if err != nil {
		u.t.Fatal(err)
	}
	var found []service.Entry
	for _, e := range entries {
		if e.Description == description {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		u.t.Fatalf("%d Entries described %q, want 1", len(found), description)
	}
	return found[0]
}

// assertNoEntry checks that no Entry is described as description.
func (u *tui) assertNoEntry(description string) {
	u.t.Helper()
	entries, err := u.svc.ListEntries(u.t.Context(), service.EntryFilter{})
	if err != nil {
		u.t.Fatal(err)
	}
	for _, e := range entries {
		if e.Description == description {
			u.t.Fatalf("Entry %q exists: %+v", description, e)
		}
	}
}

func TestNAddsAnEntryUnderItsDay(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3")

	u.press("n")
	u.assertShows("Add Entry", "Description", "Project", "Date          2026-10-28", "Start", "End", "Billable")
	u.assertHintBar("INSERT", "enter save")

	u.typeText("Standup").press("tab").typeText("site").press("tab", "tab").typeText("07:00").
		press("tab").typeText("+15m").press("enter")

	u.assertHides("Add Entry")
	u.assertMessages(`✓ Added "Standup".`)
	u.assertCursorOn("Standup", "2 of 5")
	u.assertEntries("Today · Wed 2026-10-28 0:45:00", "(no description) 0:30:00", "No Project · 08:00 – 08:30",
		"Standup 0:15:00", "Acme › Site · 07:00 – 07:15 · $ billable")
	if e := u.entry("Standup"); e.Project == nil || e.Project.Name != "Site" || !e.Billable {
		t.Errorf("Entry = %+v, want on Site, Billable", e)
	}
}

func TestTheEntryFormParsesDatesAndTimesAsTheCLIDoes(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "n")

	u.typeText("Late").press("tab", "tab", "ctrl+u").typeText("yesterday").press("tab").typeText("23:30:15").
		press("tab").typeText("+1h30m").press("enter")

	e := u.entry("Late")
	start := time.Date(2026, 10, 27, 23, 30, 15, 0, time.Local)
	if !e.Start.Equal(start) || e.End == nil || !e.End.Equal(start.Add(90*time.Minute)) {
		t.Errorf("Entry runs %v – %v, want from %v for 1h30m", e.Start, e.End, start)
	}
}

func TestTheEntryFormTakesTheTwelveHourClock(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "n")

	u.typeText("Evening").press("tab", "tab", "ctrl+u").typeText("yesterday").press("tab").typeText("9:15 PM").
		press("tab").typeText("11:30pm").press("enter")

	e := u.entry("Evening")
	start, end := time.Date(2026, 10, 27, 21, 15, 0, 0, time.Local), time.Date(2026, 10, 27, 23, 30, 0, 0, time.Local)
	if !e.Start.Equal(start) || e.End == nil || !e.End.Equal(end) {
		t.Errorf("Entry runs %v – %v, want %v – %v", e.Start, e.End, start, end)
	}
}

func TestEEditsTheEntryUnderTheCursor(t *testing.T) {
	svc, c := entriesFixture(t)
	u := onReviewPR(t, svc, c)

	u.press("e")
	u.assertShows(`Edit Entry`, "Description   Review PR", "Project       Site  Acme", "Date          2026-10-27",
		"Start         14:00", "End           15:30", "Billable      yes")

	u.clearField().typeText("Review the PR").press("tab", "tab", "tab", "tab").clearField().typeText("16:00").press("enter")

	u.assertHides("Edit Entry")
	u.assertMessages(`✓ Updated "Review the PR".`)
	u.assertCursorOn("Review the PR", "2 of 4")
	u.assertShows("Acme › Site · 14:00 – 16:00 · $ billable")
}

func TestEditingAnEntryPastMidnightKeepsItsEnd(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "G")
	u.assertCursorOn("Deploy", "4 of 4")

	u.press("e")
	u.assertShows("End           +2h")

	u.typeText(" again").press("enter")

	e := u.entry("Deploy again")
	if e.End == nil || !e.End.Equal(at(t, 25, "01:00")) {
		t.Errorf("End = %v, want 01:00 the next day still", e.End)
	}
}

func TestEMovesAnEntryToAnotherProjectSayingTheRateChanges(t *testing.T) {
	svc, c := entriesFixture(t)
	u := onReviewPR(t, svc, c)

	u.press("e", "tab").clearField().typeText("blog").press("enter")

	u.assertShows("Warning", `Moving it to "Blog" changes its Rate from no Rate in USD to no Rate in NPR`)
	u.press("y")

	u.assertHides("Edit Entry")
	e := u.entry("Review PR")
	if e.Project == nil || e.Project.Name != "Blog" || e.Billable || e.Currency != "NPR" {
		t.Errorf("Entry = %+v, want on Blog, not Billable, in NPR", e)
	}
}

func TestEMovesAnEntryToNoProject(t *testing.T) {
	svc, c := entriesFixture(t)
	u := onReviewPR(t, svc, c)

	u.press("e", "tab").clearField().typeText("no proj").press("enter", "y")

	if e := u.entry("Review PR"); e.Project != nil || e.Billable {
		t.Errorf("Entry = %+v, want no Project, not Billable", e)
	}
	u.assertShows("No Project · 14:00 – 15:30")
}

func TestEditingTheRunningTimerHidesEndAndMovesItsStart(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "Fix login bug", Start: ptr(at(t, 28, "08:45"))})
	u := startTUI(t, svc, c).press("3")
	u.assertCursorOn("● Fix login bug", "1 of 5")

	u.press("e")
	u.assertShows("Edit Timer", "Start         08:45", "The Timer is running, so it has no End yet.")
	u.assertHides("End           ")

	u.press("tab", "tab", "tab").clearField().typeText("08:35").press("enter")

	u.assertHides("Edit Timer")
	u.assertStatusBar("● 0:25:00 Fix login bug")
	if e := u.timer(); !e.Start.Equal(at(t, 28, "08:35")) || !e.Running() {
		t.Errorf("Timer = %+v, want running since 08:35", e)
	}
}

func TestEntryFormErrorsShowBesideTheirField(t *testing.T) {
	for _, tc := range []struct {
		name, date, start, end, want string
	}{
		{"a date that isn't one", "someday", "07:00", "08:00", `"someday" is not a date`},
		{"a start that isn't a time", "today", "7xm", "08:00", `"7xm" is not a time`},
		{"an end that isn't a time", "today", "07:00", "soon", `"soon" is not a time`},
		{"no start", "today", "", "08:00", "type when it started"},
		{"no end", "today", "07:00", "", "type when it ended"},
		{"an end before the start", "today", "07:00", "06:00", "the end, 2026-10-28 06:00:00, is before the start"},
		{"a start in the future", "today", "10:00", "11:00", "an Entry can't start in the future"},
		{"an end in the future", "today", "08:30", "09:30", "an Entry can't end in the future"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, c := entriesFixture(t)
			u := startTUI(t, svc, c).press("3", "n")

			u.typeText("Bad").press("tab", "tab", "ctrl+u").typeText(tc.date).press("tab").typeText(tc.start).
				press("tab").typeText(tc.end).press("enter")

			u.assertShows("Add Entry", tc.want)
			u.assertNoEntry("Bad")
		})
	}
}

func TestAddingOnAnArchivedProjectShowsWhyBesideIt(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "n")
	u.typeText("Late").press("tab").typeText("site").press("tab", "tab").typeText("07:00").press("tab").typeText("08:00")
	if _, _, err := svc.ArchiveProject(t.Context(), mustProject(t, svc, "site").ID); err != nil {
		t.Fatal(err)
	}

	u.press("enter")

	u.assertShows("Add Entry", `project "Site" is archived; restore it first`)
	u.assertNoEntry("Late")
}

func TestOverlapsWarnBeforeSavingWithCancelAndContinue(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "n")
	u.typeText("Overlap").press("tab", "tab", "tab").typeText("07:45").press("tab").typeText("08:15").press("enter")

	u.assertShows("Warning", "Overlaps entry 4", "Save anyway?")
	u.assertNoEntry("Overlap")

	// Cancel goes back to the form, with the edits kept.
	u.press("n")
	u.assertShows("Add Entry", "Description   Overlap", "Start         07:45")
	u.assertHides("Save anyway?")

	u.press("enter", "y")

	u.assertHides("Add Entry")
	u.entry("Overlap")
}

func TestOverlapWarningUsesDateFormat(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).command("set date_format dmy").press("3", "n")
	u.typeText("Overlap").press("tab", "tab", "tab").typeText("07:45").press("tab").typeText("08:15").press("enter")

	u.assertShows("Warning", "Overlaps entry 4, 28/10/2026 08:00–08:30")
}

func TestEscCancelsTheEntryForm(t *testing.T) {
	svc, c := entriesFixture(t)
	u := onReviewPR(t, svc, c)

	u.press("e").clearField().typeText("Nope").press("esc")

	u.assertHides("Edit Entry")
	u.assertHintBar("NORMAL")
	u.entry("Review PR")
}

func TestDDeletesTheEntryAfterConfirming(t *testing.T) {
	svc, c := entriesFixture(t)
	u := onReviewPR(t, svc, c)

	u.press("d")
	u.assertShows(`Delete "Review PR" on Acme › Site, Tue 2026-10-27 14:00 – 15:30`)
	u.press("n")
	u.assertMessages("✓ Nothing was deleted.")
	u.entry("Review PR")

	u.press("d", "y")

	u.assertMessages(`✓ Deleted "Review PR".`)
	u.assertNoEntry("Review PR")
	u.assertCursorOn("Write post", "2 of 3")
}

func TestDeletingTheRunningTimerStopsShowingIt(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "Fix login bug", Start: ptr(at(t, 28, "08:45"))})
	u := startTUI(t, svc, c).press("3")

	u.press("d")
	u.assertShows(`Delete the running Timer "Fix login bug" on No Project,`, "since 08:45 permanently?")
	u.press("y")

	u.assertStatusBar("No Timer")
	u.assertNoEntry("Fix login bug")
}

func TestEntryKeysAreInTheHintBarAndTheHelpPopup(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3")

	u.assertHintBar("n add", "e edit")

	u.press("?")

	u.assertHelpLists("n add", "e edit", "d delete")
}
