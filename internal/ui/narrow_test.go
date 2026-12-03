package ui_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// rowLine is the index of the screen line with a Clients or Projects row
// whose first cell is name, or -1. The row may have the cursor's bar and
// the mark of the row narrowed to in its gutter.
func (u *tui) rowLine(name string) int {
	for i, line := range strings.Split(u.screen(), "\n") {
		for _, gutter := range []string{"  ", "▌ ", " ▸", "▌▸"} {
			if strings.Contains(line, "│ "+gutter+name+" ") {
				return i
			}
		}
	}
	return -1
}

func TestClientsShowsAllAndPersonalAboveTheClients(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	all, personal, acme := u.rowLine("All"), u.rowLine("Personal"), u.rowLine("Acme")
	if !(all < personal && personal < acme) {
		t.Errorf("rows All, Personal and Acme on lines %d, %d and %d, want All first, then Personal, then Acme:\n%s",
			all, personal, acme, u.screen())
	}
	u.assertShows("1 of 4")
	u.assertRow("▌▸All")
}

func TestEnterOnAClientNarrowsProjectsAndEntriesAndKeepsFocus(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("j", "j", "j", "enter")

	u.assertShows("[2] Projects · Globex", "[3] Entries · Globex", "Portal")
	u.assertHides("Site", "Blog")
	u.assertFocus("Clients")
}

func TestEnterOnPersonalNarrowsToPersonalProjects(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("j", "enter")

	u.assertShows("[2] Projects · Personal", "[3] Entries · Personal", "Blog")
	u.assertHides("Site", "Portal")
	u.assertFocus("Clients")
}

func TestEnterOnAllClearsTheNarrowing(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("j", "j", "enter", "2", "enter", "1", "g", "g", "enter")

	u.assertShows("[2] Projects ─", "[3] Entries · week", "Site", "Portal", "Blog")
	u.assertHides("· All", "x clear narrowing")
	u.assertFocus("Clients")
}

func TestEnterOnAProjectNarrowsEntriesAndKeepsFocus(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("j", "j", "enter", "2", "enter")

	u.assertShows("[2] Projects · Acme", "[3] Entries · Acme › Site")
	u.assertFocus("Projects")
	u.assertHides(`Edit project`)

	u.press("2", "x", "G", "enter")
	u.assertShows("[3] Entries · Personal › Blog")
}

func TestMovingTheCursorChangesNoOtherPane(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("j", "k", "k", "k")
	u.assertShows("[2] Projects ─", "[3] Entries · week", "Site", "Portal", "Blog")

	u.press("j", "j", "enter", "2", "j", "k")
	u.assertShows("[2] Projects · Acme", "[3] Entries · Acme · week")
}

func TestXInEntriesWidensOneLevelAtATime(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("j", "j", "enter", "2", "enter", "3")
	u.assertShows("[3] Entries · Acme › Site", "x widen to Acme")

	u.press("x")
	u.assertShows("[3] Entries · Acme · week", "[2] Projects · Acme", "x clear narrowing")

	u.press("x")
	u.assertShows("[3] Entries · week", "[2] Projects · Acme")
	u.assertHides("x clear narrowing", "x widen")
}

func TestXInProjectsClearsEntriesToo(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("j", "j", "enter", "2", "enter")
	u.assertShows("x clear narrowing")
	u.press("x")

	u.assertShows("[2] Projects ─", "[3] Entries · week", "Site", "Portal", "Blog")
	u.assertHides("x clear narrowing")
}

func TestNarrowingToAnArchivedClientShowsItsArchivedProjects(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	if _, _, _, err := svc.ArchiveClient(context.Background(), mustClient(t, svc, "acme").ID); err != nil {
		t.Fatal(err)
	}
	u := start(t, svc)

	u.press(".", "g", "g", "j", "j", "enter", "2")
	u.assertShows("[2] Projects · Acme")
	u.assertCard("◌ Site", "Acme")

	u.press("x")
	u.assertHides("Site")
	u.assertShows("[2] Projects ─", "Portal", "Blog")
}

func TestNarrowingElsewhereAfterAnArchivedClientHidesArchivedProjectsAgain(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	if _, _, _, err := svc.ArchiveClient(context.Background(), mustClient(t, svc, "acme").ID); err != nil {
		t.Fatal(err)
	}
	u := start(t, svc)

	u.press(".", "g", "g", "j", "j", "enter", "1", "g", "g", "enter")

	u.assertShows("[2] Projects ─", "Portal", "Blog")
	u.assertHides("Site")
}

func TestClearingKeepsArchivedProjectsShownIfTheyWereAlready(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	if _, _, _, err := svc.ArchiveClient(context.Background(), mustClient(t, svc, "acme").ID); err != nil {
		t.Fatal(err)
	}
	u := start(t, svc)

	u.press("2", ".", "1", ".", "g", "g", "j", "j", "enter", "2", "x")

	u.assertCard("◌ Site", "Acme")
}

func TestAnEmptyNarrowedPaneSaysWhatItIsNarrowedTo(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	site, err := svc.ResolveProject(context.Background(), "site", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.ArchiveProject(context.Background(), site.ID); err != nil {
		t.Fatal(err)
	}
	u := start(t, svc)

	u.press("j", "j", "enter", "2")
	u.assertShows(`No active Projects for "Acme". Press n to add one, or x to show every Project.`)

	u.press("/").typeText("zz").press("enter")
	u.assertShows(`No Projects for "Acme" match "zz". Press esc to clear the search, or x to show every Project.`)

	u.press("1", "j", "enter", "2", "enter")
	u.assertShows(`No Entries for "Globex › Portal" yet. Press s to start a Timer, or x to widen to Globex.`)
}

func TestProjectsAnswerToEOnlyForEditing(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).press("2")

	u.assertShows("e edit", "enter narrow entries")
	u.assertHides("e/enter", "c client filter")

	u.press("c")
	u.assertShows("[2] Projects ─", "Site", "Portal", "Blog")
	u.press("e")
	u.assertShows(`Edit project "Site"`)
}

func TestNarrowingFollowsARenamedClientAndForgetsADeletedProject(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("j", "j", "j", "enter", "2", "enter", "1", "e").typeText(" Corp").press("enter")
	u.assertShows("[2] Projects · Globex Corp", "[3] Entries · Globex Corp › Portal")

	u.press("2", "d", "y")
	u.assertShows("[3] Entries · Globex Corp · week")
}

func TestDeletingTheNarrowedClientClearsTheNarrowing(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Initech", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	u.press("j", "j", "enter")
	u.assertShows("[2] Projects · Initech", "[3] Entries · Initech")

	u.press("d", "y")
	u.assertShows(`Deleted client "Initech"`, "[2] Projects ─", "[3] Entries · week", "Site", "Portal", "Blog")
	u.assertHides("· Initech")
}

func TestShiftXClearsAllNarrowingFromAnyPane(t *testing.T) {
	for _, pane := range []string{"1", "2", "3", "4"} {
		u := start(t, twoClientsAndPersonal(t))
		u.press("j", "j", "enter", "2", "enter")
		u.assertShows("[2] Projects · Acme", "[3] Entries · Acme › Site")

		u.press(pane, "X")

		u.assertShows("[2] Projects ─", "[3] Entries · week", "Site", "Portal", "Blog")
		u.assertHides("· Acme")
		u.press("1")
		u.assertRow("▌▸All")
	}
}

func TestShiftXKeepsSearchesAndTheProjectsCursor(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	u.press("j", "j", "j", "enter", "2", "/").typeText("o").press("enter")
	u.assertShows("[2] Projects · Globex", "Portal")

	u.press("X")

	u.assertShows("[2] Projects ─", "/o", "Portal", "Blog")
	u.assertHides("Site")
	u.assertRow("▌ Portal")
}

func TestShiftXIsTypedInASearch(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	u.press("j", "j", "enter", "2", "/").typeText("X")

	u.assertShows("[2] Projects · Acme", "/X")
}

func TestShiftXDoesNothingWithNothingNarrowed(t *testing.T) {
	for _, pane := range []string{"1", "2", "3", "4"} {
		u := start(t, twoClientsAndPersonal(t))
		u.press(pane, "j")
		before := u.screen()

		u.press("X")

		if after := u.screen(); after != before {
			t.Errorf("pane %s: X with nothing narrowed changed the screen from\n%s\nto\n%s", pane, before, after)
		}
	}
}

func TestShiftXHidesAnArchivedClientsProjectsAgain(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	if _, _, _, err := svc.ArchiveClient(context.Background(), mustClient(t, svc, "acme").ID); err != nil {
		t.Fatal(err)
	}
	u := start(t, svc)
	u.press(".", "g", "g", "j", "j", "enter", "2")
	u.assertCard("◌ Site", "Acme")

	u.press("X")

	u.assertHides("Site")
	u.assertShows("[2] Projects ─", "Portal", "Blog")
}

func TestHelpListsShiftXOnlyWhileNarrowed(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	u.press("3", "?")
	u.assertHides("clear all narrowing")

	u.press("esc", "1", "j", "j", "enter", "3", "?")
	u.assertHelpLists("X clear all narrowing")
	u.press("esc")
	u.assertHintBarHides("X ")
}

func TestXInClientsClearsAllNarrowing(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	u.assertHintBarHides("x clear narrowing")

	u.press("j", "j", "enter", "2", "enter", "1")
	u.assertHintBar("x clear narrowing")
	u.press("?")
	u.assertHelpLists("x clear narrowing")

	u.press("esc", "x")

	u.assertShows("[2] Projects ─", "[3] Entries · week", "Site", "Portal", "Blog")
	u.assertHides("· Acme")
	u.assertRow("▌▸All")
	u.assertHintBarHides("x clear narrowing")
	u.press("?")
	u.assertHides("clear narrowing")
}
