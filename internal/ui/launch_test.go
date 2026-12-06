package ui_test

import (
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
)

// The TUI opens on Entries, where most of the work happens, with the left
// column remembering Clients for h.

// launchTUI opens the TUI over svc as a person would, reading the time
// from c.
func launchTUI(t *testing.T, svc *service.Service, c *clock) *tui {
	t.Helper()
	u := launch(t, svc)
	u.m = ui.SetClock(u.m, c.read)
	return u
}

func TestTheTUIOpensOnEntries(t *testing.T) {
	svc, c := entriesFixture(t)
	u := launchTUI(t, svc, c)

	u.assertFocus("Entries")
	u.assertCursorOn("(no description)", "1 of 4")

	u.press("?")
	u.assertShows("Entries keys")
	u.assertHelpLists("tab messages")
}

func TestTheTUIOpensOnTheRunningTimer(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "Old"})
	c.now = c.now.Add(10 * time.Minute)
	u := launchTUI(t, svc, c)

	u.assertFocus("Entries")
	u.assertCursorOn("● Old", "1 of 5")
}

func TestTheTUIOpensOnEntriesWithNoEntries(t *testing.T) {
	u := launch(t, twoClientsAndPersonal(t))

	u.assertFocus("Entries")
	u.assertShows("No Entries yet. Press s to start a Timer")
}

func TestHAfterLaunchFocusesClientsAndLKeepsEntries(t *testing.T) {
	u := launch(t, twoClientsAndPersonal(t))
	u.press("l")
	u.assertFocus("Entries")

	u.press("h")
	u.assertFocus("Clients")
}

func TestLaunchingLoadsNoClientPreviewUntilClientsHasFocus(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	u := launch(t, svc)

	if id := ui.PreviewedClient(u.m); id != 0 {
		t.Errorf("preview loaded for Client %d at launch, want none", id)
	}
	u.assertDetailHides("Projects (")

	u.press("1", "j", "j")
	u.assertFocus("Clients")
	if id, want := ui.PreviewedClient(u.m), mustClient(t, svc, "acme").ID; id != want {
		t.Errorf("preview loaded for Client %d, want Acme's %d", id, want)
	}
	u.assertDetail("Projects (1)")
}

func TestTheAccordionHidesDetailUntilTheLeftColumnHasFocus(t *testing.T) {
	u := launch(t, twoClientsAndPersonal(t)).resize(80, 30)

	u.assertShows("[1] Clients", "[2] Projects", "[3] Entries", "No Entries yet. Press s to start a Timer")
	u.assertHides("Detail")

	u.press("h")
	u.assertShows("Detail")
}

func TestTheNarrowLayoutOpensOnEntries(t *testing.T) {
	u := launch(t, twoClientsAndPersonal(t)).resize(50, 30)

	u.assertShows("[3] Entries", "No Entries yet. Press s to start a Timer")
	u.assertHides("[1] Clients", "[2] Projects", "Detail")
}
