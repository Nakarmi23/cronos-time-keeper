package ui_test

import (
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

func TestVAndSpaceSelectEntriesButNeverDayHeaders(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3")

	u.press("V")
	u.assertHintBar("VISUAL (1)")
	u.assertMarked("(no description)")

	// The cursor skips Yesterday's header, which is never selected.
	u.press("j")
	u.assertHintBar("VISUAL (2)")
	u.assertMarked("(no description)", "Review PR")
	u.press("G")
	u.assertHintBar("VISUAL (4)")
	u.assertMarked("Write post", "Deploy")
	u.assertUnmarked("Today", "Yesterday", "Sat")

	u.press("esc")
	u.assertHintBar("NORMAL")
	u.assertUnmarked("Deploy")

	u.press("g", "g", " ", "j", "j", " ")
	u.assertHintBar("VISUAL (2)")
	u.assertMarked("(no description)", "Write post")
	u.assertUnmarked("Review PR", "Deploy")
}

func TestDDeletesTheSelectedEntriesAfterOneConfirmation(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "j", "V", "j", "d")
	u.assertShows("Delete 2 entries permanently?", "Delete (y)")

	u.press("n")
	u.assertMessages("✓ Nothing was deleted.")
	u.assertHintBar("VISUAL (2)")
	u.entry("Review PR")

	u.press("d", "y")

	u.assertMessages("✓ Deleted 2 entries.")
	u.assertHintBar("NORMAL")
	u.assertNoEntry("Review PR")
	u.assertNoEntry("Write post")
	u.entry("Deploy")
}

func TestBFlipsBillableOnEachSelectedEntrySkippingThoseWithNoProject(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "V", "G")

	u.press("b")

	u.assertMessages("✓ Flipped Billable on 3 entries.", "! Skipped the Entry on No Project at")
	u.assertShows("08:00: an Entry with no Project is", "never Billable.")
	u.assertHintBar("NORMAL")
	for description, want := range map[string]bool{"Review PR": false, "Write post": true, "Deploy": false} {
		if got := u.entry(description).Billable; got != want {
			t.Errorf("%s: Billable = %v, want %v", description, got, want)
		}
	}
}

func TestMMovesTheSelectionToThePickedProjectWithFreshSnapshots(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "V", "j", "j")

	u.press("m")
	u.assertShows("Move 3 Entries", "Project", "▌ No Project")
	u.assertMarked("Review PR")
	u.assertHintBar("INSERT", "enter move", "↑/↓ pick")

	u.typeText("portal").press("enter")

	u.assertHides("Move 3 Entries")
	u.assertMessages(`✓ Moved 3 entries to "Portal".`)
	u.assertHintBar("NORMAL")
	for _, description := range []string{"Review PR", "Write post"} {
		e := u.entry(description)
		if e.Project == nil || e.Project.Name != "Portal" || e.Currency != "EUR" || !e.Billable {
			t.Errorf("%s = %+v, want on Portal in EUR, Billable", description, e)
		}
	}
	u.assertShows("Globex › Portal · 08:00 – 08:30")
}

func TestMMovesTheSelectionToNoProject(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "j", "V", "j")

	u.press("m").typeText("no proj").press("enter")

	u.assertMessages("✓ Moved 2 entries to No Project.")
	for _, description := range []string{"Review PR", "Write post"} {
		if e := u.entry(description); e.Project != nil || e.Billable || e.Currency != "" {
			t.Errorf("%s = %+v, want no Project, not Billable", description, e)
		}
	}
}

func TestEscInTheMovePopupKeepsTheSelection(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "V", "j")

	u.press("m", "esc")

	u.assertHides("Move 2 Entries")
	u.assertHintBar("VISUAL (2)")
	if e := u.entry("Review PR"); e.Project == nil || e.Project.Name != "Site" {
		t.Errorf("Review PR = %+v, want still on Site", e)
	}
}

func TestEntriesThatCantBeMovedAreLoggedAndTheRestMove(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "j", "V", "j")
	if _, err := svc.DeleteEntry(t.Context(), u.entry("Review PR").ID); err != nil {
		t.Fatal(err)
	}

	u.press("m").typeText("site").press("enter")

	u.assertMessages(`✓ Moved 1 entry to "Site".`, `! Can't move "Review PR": not found: no`, "entry has id 3")
	if e := u.entry("Write post"); e.Project == nil || e.Project.Name != "Site" {
		t.Errorf("Write post = %+v, want on Site", e)
	}
}

func TestMovingToAProjectArchivedMeanwhileLogsEachEntry(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "j", " ", "G", " ", "m").typeText("blog")
	if _, _, err := svc.ArchiveProject(t.Context(), mustProject(t, svc, "blog").ID); err != nil {
		t.Fatal(err)
	}

	u.press("enter")

	u.assertMessages(`! Can't move "Review PR": archived:`)
	u.assertMessages(`! Can't move "Deploy": archived: project`)
	u.assertMessagesHide("Moved")
	if e := u.entry("Review PR"); e.Project == nil || e.Project.Name != "Site" {
		t.Errorf("Review PR = %+v, want still on Site", e)
	}
}

func TestVisualModeKeysInEntriesAreInTheHintBarAndHelp(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3")
	u.press("?")
	u.assertHelpLists("V select range", "space select")
	u.press("esc")

	u.press("V")
	u.assertHintBar("d delete", "b flip Billable", "m move")
	u.press("?")
	u.assertHelpLists("V select range", "space select", "d delete", "b flip Billable", "m move", "esc clear selection")
}

// The running Timer is an Entry like any other, so it can be selected.
func TestTheRunningTimerCanBeSelected(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "Fix login bug", Start: ptr(at(t, 28, "08:45"))})
	u := startTUI(t, svc, c).press("3")

	u.press("V", "d", "y")

	u.assertMessages("✓ Deleted 1 entry.")
	u.assertStatusBar("No Timer")
}

func TestEntriesDimsItsCursorWithoutFocus(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).paintBackground().press("3", "j")
	u.assertCursorFocused("Review PR")

	u.press("2")
	u.assertCursorDimmed("Review PR")

	u.press("3")
	u.assertCursorFocused("Review PR")
}
