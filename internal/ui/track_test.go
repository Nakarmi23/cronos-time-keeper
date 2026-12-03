package ui_test

import (
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// Which pane has focus shows in the hint bar: only Clients offers to open
// a Client's Projects, only Projects offers to narrow Entries, only
// Messages offers to scroll, and Entries offers to add with none of those.
const (
	clientsFocused  = "enter narrow projects"
	projectsFocused = "enter narrow entries"
	messagesFocused = "↑/k up"
)

func (u *tui) assertFocus(pane string) {
	u.t.Helper()
	switch pane {
	case "Clients":
		u.assertShows(clientsFocused)
		u.assertHides(projectsFocused)
	case "Projects":
		u.assertShows(projectsFocused)
		u.assertHides(clientsFocused)
	case "Entries":
		u.assertHintBar("n add")
		u.assertHides(clientsFocused, projectsFocused, messagesFocused)
	case "Messages":
		u.assertHintBar(messagesFocused)
		u.assertHides(clientsFocused, projectsFocused, "n add")
	default:
		u.t.Fatalf("assertFocus: unknown pane %q", pane)
	}
}

func TestOpensOnTheTrackView(t *testing.T) {
	u := start(t, newService(t))

	u.assertShows("Cronos · Track · No Timer", "[1] Clients", "[2] Projects", "[3] Entries", "Detail", "NORMAL", "? help")
	u.assertFocus("Clients")
}

func TestEmptyPanesSayWhatToDoNext(t *testing.T) {
	u := start(t, newService(t))

	u.assertShows("No Clients yet. Press n to add one.", "No Projects yet. Press n to add one.", "No Entries yet. Press s to start a Timer")
}

func TestEmptyPanesMentionArchivedItems(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	for _, c := range []string{"acme", "globex"} {
		if _, _, _, err := svc.ArchiveClient(t.Context(), mustClient(t, svc, c).ID); err != nil {
			t.Fatal(err)
		}
	}
	blog, err := svc.ResolveProject(t.Context(), "blog", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.ArchiveProject(t.Context(), blog.ID); err != nil {
		t.Fatal(err)
	}

	u := start(t, svc)

	u.assertShows("No active Clients. Press n to add one, or . to show archived ones.",
		"No active Projects. Press n to add one, or . to show archived ones.")
}

func TestNumberKeysFocusPanes(t *testing.T) {
	u := start(t, newService(t))

	u.press("2")
	u.assertFocus("Projects")
	u.press("3")
	u.assertFocus("Entries")
	u.press("1")
	u.assertFocus("Clients")
}

func TestTabCyclesPanes(t *testing.T) {
	u := start(t, newService(t))

	u.press("tab")
	u.assertFocus("Projects")
	u.press("tab")
	u.assertFocus("Entries")
	u.press("tab")
	u.assertFocus("Messages")
	u.press("tab")
	u.assertFocus("Clients")

	u.press("shift+tab")
	u.assertFocus("Messages")
	u.press("shift+tab")
	u.assertFocus("Entries")
	u.press("shift+tab")
	u.assertFocus("Projects")
}

func TestHAndLMoveBetweenColumnsToTheLastUsedPane(t *testing.T) {
	u := start(t, newService(t))

	u.press("l")
	u.assertFocus("Entries")
	u.press("h")
	u.assertFocus("Clients")

	u.press("2", "l", "h")
	u.assertFocus("Projects")
	u.press("h")
	u.assertFocus("Projects")

	u.press("1", "l", "l")
	u.assertFocus("Entries")
	u.press("h")
	u.assertFocus("Clients")
}

func TestPaneKeysAreTextWhileSearching(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme 2", Currency: "USD"})
	mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	u := start(t, svc)

	u.press("/").typeText("2").press("tab", "h", "l")

	u.assertShows("/2hl")
	u.press("enter")
	u.assertFocus("Clients")
}

func TestPaneKeysWorkInTheFocusedPaneOnly(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("3", "n", "a", "d")

	u.assertHides("Add client", "Add project", "Archived", "permanently?")
	if c := mustClient(t, u.svc, "acme"); c.Archived() {
		t.Error("a in Entries archived a Client")
	}
}

func TestChangesInOnePaneShowInTheOther(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))

	u.press("a")

	u.assertShows(`Archived client "Acme" and 1 of its projects`)
	u.assertHides("Site")
	u.assertCard("Portal", "Globex")
}

func TestListsFitBesideTheWideEntriesPane(t *testing.T) {
	svc := newService(t)
	c := mustCreateClient(t, svc, service.NewClient{Name: "Initech", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Portal", ClientID: c.ID})
	if _, _, _, err := svc.ArchiveClient(t.Context(), c.ID); err != nil {
		t.Fatal(err)
	}
	u := start(t, svc)

	u.press(".")
	u.assertRow("◌ Initech")
	u.press("2", ".")
	u.assertCard("◌ Portal", "Initech")
}

func TestLongRowsAreCutOffInsideTheirPane(t *testing.T) {
	svc := newService(t)
	c := mustCreateClient(t, svc, service.NewClient{Name: "Initech Holdings International Group", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Customer Self-Service Portal", ClientID: c.ID})
	u := start(t, svc)

	u.assertRow("Initech Holdings Inter", "…", "││")
	u.press("2")
	// A detail too long to fit is left out whole, not cut off.
	u.assertRow("Customer Self", "…", "││")
	u.assertHides("Initech Holdings International Group")
}

func TestDotTogglesArchivedItemsAndVDoesNot(t *testing.T) {
	svc := newService(t)
	c := mustCreateClient(t, svc, service.NewClient{Name: "Initech", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Portal", ClientID: c.ID})
	if _, _, _, err := svc.ArchiveClient(t.Context(), c.ID); err != nil {
		t.Fatal(err)
	}
	u := start(t, svc)

	u.press("v")
	u.assertHides("Initech")
	u.press(".")
	u.assertRow("◌ Initech")
	u.press(".")
	u.assertHides("Initech")

	u.press("2", "v")
	u.assertHides("Portal")
	u.press(".")
	u.assertCard("◌ Portal", "Initech")
}
