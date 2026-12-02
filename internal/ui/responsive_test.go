package ui_test

import (
	"testing"
)

// The Track layout has four tiers by terminal size: both columns from 100
// columns, an accordion from 60, the focused pane alone below that, and a
// message instead of the layout below 40×10.

func TestWideTerminalShowsBothColumnsInFull(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).resize(100, 30)

	u.assertShows("[1] Clients", "[2] Projects", "[3] Entries", "Detail", "Globex", "Portal", "No Entries yet. Press s to start a Timer")
	u.press("3")
	u.assertShows("[1] Clients", "[2] Projects", "Detail", "Globex", "Portal")
}

func TestMediumTerminalCollapsesTheLeftPaneWithoutFocus(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).resize(80, 30)

	u.assertShows("[1] Clients", "[2] Projects", "[3] Entries", "Detail", "Globex")
	u.assertHides("Portal")

	u.press("2")
	u.assertShows("[1] Clients", "[2] Projects", "[3] Entries", "Detail", "Portal")
	if u.rowLine("Globex") >= 0 {
		t.Errorf("Clients rows shown while Clients is collapsed:\n%s", u.screen())
	}
}

func TestMediumTerminalShowsDetailOnlyBesideTheLeftColumn(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).resize(80, 30)

	u.press("2", "3")

	u.assertShows("[1] Clients", "[2] Projects", "[3] Entries", "No Entries yet. Press s to start a Timer", "Portal")
	u.assertHides("Detail")
	if u.rowLine("Globex") >= 0 {
		t.Errorf("Clients rows shown while Projects was the last left pane focused:\n%s", u.screen())
	}

	u.press("1")
	u.assertShows("Detail", "Globex")
	u.assertHides("No Entries yet. Press s to start a Timer")
}

func TestNarrowTerminalShowsOnlyTheFocusedPane(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).resize(50, 30)

	u.assertShows("Cronos · Track", "[1] Clients", "Globex", "NORMAL")
	u.assertHides("[2] Projects", "[3] Entries", "Detail", "Portal")

	u.press("2")
	u.assertShows("[2] Projects", "Portal")
	u.assertHides("[1] Clients", "[3] Entries", "Detail")

	u.press("3")
	u.assertShows("[3] Entries", "No Entries yet. Press s to start a Timer")
	u.assertHides("[1] Clients", "[2] Projects", "Detail")
}

func TestFocusKeysReachEveryPaneInEveryTier(t *testing.T) {
	for _, width := range []int{120, 80, 50} {
		u := start(t, newService(t)).resize(width, 30)

		u.press("2")
		u.assertFocus("Projects")
		u.press("3")
		u.assertFocus("Entries")
		u.press("1")
		u.assertFocus("Clients")
		u.press("tab")
		u.assertFocus("Projects")
		u.press("l")
		u.assertFocus("Entries")
		u.press("h")
		u.assertFocus("Projects")
		u.assertShows("[2] Projects")
	}
}

func TestTinyTerminalSaysItIsTooSmall(t *testing.T) {
	for _, size := range [][2]int{{39, 30}, {120, 9}, {20, 5}} {
		u := start(t, twoClientsAndPersonal(t)).resize(size[0], size[1])

		u.assertShows("too small")
		u.assertHides("Cronos · Track", "Clients", "Projects", "Entries", "NORMAL")
	}

	u := start(t, twoClientsAndPersonal(t)).resize(40, 10)
	u.assertShows("[1] Clients")
	u.assertHides("too small")
}

func TestResizingKeepsFocusAndTheCursor(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("j", "j", "2", "j")
	for _, size := range [][2]int{{80, 30}, {50, 30}, {30, 8}, {50, 30}, {80, 30}, {120, 40}} {
		u.resize(size[0], size[1])
		if size[0] < 40 {
			continue
		}
		u.assertFocus("Projects")
		u.assertShows("3 of 4") // below No Project and Site
		u.assertRow("▌ Portal")
	}

	u.press("1")
	u.assertShows("3 of 4")
	u.assertRow("▌ Acme")
}

func TestTinyTerminalIgnoresKeysItCannotShow(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).resize(30, 8)

	u.press("j", "n", "2", "q")
	if u.quit() {
		t.Fatal("q quit while the terminal was too small to show it")
	}
	u.resize(120, 40)

	u.assertFocus("Clients")
	u.assertShows("1 of 4")
	u.assertHides("Add client")
}

func TestTiersChangeAtTheirExactWidths(t *testing.T) {
	for _, tc := range []struct {
		width        int
		shows, hides []string
	}{
		{59, []string{"[1] Clients"}, []string{"[2] Projects", "Detail"}},
		{60, []string{"[1] Clients", "[2] Projects", "Detail"}, []string{"Portal"}},
		{99, []string{"[1] Clients", "[2] Projects", "Detail"}, []string{"Portal"}},
		{100, []string{"[1] Clients", "[2] Projects", "Detail", "Portal"}, nil},
	} {
		u := start(t, twoClientsAndPersonal(t)).resize(tc.width, 30)

		u.assertShows(tc.shows...)
		u.assertHides(tc.hides...)
	}
}
