package ui_test

import (
	"testing"
)

func TestProjectsPinsNoProjectAboveTheProjects(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("2")

	noProject, site := u.rowLine("No Project"), u.rowLine("Site")
	if noProject < 0 || site != noProject+3 { // its details and a rule between them
		t.Errorf("No Project on line %d and Site on line %d, want No Project above a rule above Site:\n%s",
			noProject, site, u.screen())
	}
	u.assertShows("1 of 4")
}

func TestEnterOnNoProjectNarrowsEntriesToEntriesWithNoProject(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c)

	u.press("2", "g", "g", "enter")

	u.assertShows("[3] Entries · No Project · week 0:30:00")
	u.assertFocus("Projects")
	u.assertEntries(
		"Today · Wed 2026-10-28 0:30:00",
		"(no description) 0:30:00",
		"No Project · 08:00 – 08:30",
	)
	u.assertHides("Review PR", "Write post", "Deploy")
}

func TestXInEntriesWidensFromNoProjectToEverything(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c)

	u.press("2", "g", "g", "enter", "3", "x")

	u.assertShows("[3] Entries · week 3:00:00", "Review PR", "Write post")
	u.assertHides("· No Project ·")
}

func TestXInProjectsClearsNoProject(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c)

	u.press("2", "g", "g", "enter", "x")

	u.assertShows("[3] Entries · week 3:00:00", "Review PR")
	u.assertHides("· No Project ·")
}

func TestPersonalLeavesOutEntriesWithNoProject(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c)

	u.press("j", "enter") // Personal, in Clients

	u.assertShows("[3] Entries · Personal", "Write post")
	u.assertHides("(no description)", "08:00 – 08:30")
}

func TestNoProjectIsPinnedOnlyWhileProjectsIsNotNarrowed(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("j", "j", "enter") // Acme, in Clients

	u.assertShows("[2] Projects · Acme", "1 of 1")
	if u.rowLine("No Project") >= 0 {
		t.Errorf("Projects narrowed to Acme still lists No Project:\n%s", u.screen())
	}
}

func TestNoProjectIsNotAProject(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	u.press("2", "g", "g")

	for _, k := range []string{"e", "a", "r", "d", "V", " "} {
		u.press(k)
		u.assertHides("Edit project", "Delete project", "Archived", "Restored", "VISUAL")
		u.assertRow("▌ No Project")
	}
}

func TestEntriesNarrowedToNoProjectSaysSoWhenEmpty(t *testing.T) {
	svc, c := timerFixture(t)
	u := startTUI(t, svc, c)

	u.press("2", "g", "g", "enter")

	u.assertShows(`No Entries for "No Project" yet`, "x to show every Entry")
}
