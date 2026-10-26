package ui_test

import (
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
)

// tick sends the message the TUI's 1-second ticker sends.
func (u *tui) tick() *tui {
	u.m, u.cmd = u.m.Update(ui.TickMsg{})
	return u
}

// elsewhere opens another service over the TUI's database, as the CLI or
// another TUI would, whose writes the next tick picks up. Writes through
// u.svc are the TUI's own, which ticks leave to the TUI.
func (u *tui) elsewhere() *service.Service {
	u.t.Helper()
	svc, err := service.Open(dbPaths[u.svc])
	if err != nil {
		u.t.Fatalf("Open: %v", err)
	}
	u.t.Cleanup(func() { svc.Close() })
	return svc
}

func TestTickShowsClientsAddedElsewhere(t *testing.T) {
	u := start(t, newService(t))
	other := u.elsewhere()

	mustCreateClient(t, other, service.NewClient{Name: "Initech", Currency: "USD"})
	u.assertHides("Initech")

	u.tick()
	u.assertShows("Initech")
}

func TestTickShowsEditsAndArchivesMadeElsewhere(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	other := u.elsewhere()

	name := "Acme Industries"
	if _, _, err := other.UpdateClient(t.Context(), u.client("acme").ID, service.ClientChanges{Name: &name}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := other.ArchiveClient(t.Context(), u.client("globex").ID); err != nil {
		t.Fatal(err)
	}
	if _, err := other.ArchiveProject(t.Context(), u.project("blog").ID); err != nil {
		t.Fatal(err)
	}
	mustCreateProject(t, other, service.NewProject{Name: "Wiki", Currency: "USD"})

	u.tick()
	u.assertShows("Acme Industries", "Wiki")
	u.assertHides("Globex", "Portal", "Blog")
}

func TestTickKeepsTheCursorOnTheSameClient(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))
	other := u.elsewhere()
	u.press("j")
	u.assertDetail("Globex", "Client")

	mustCreateClient(t, other, service.NewClient{Name: "Aardvark", Currency: "USD"})
	u.tick()

	u.assertShows("Aardvark")
	u.assertDetail("Globex", "Client")
}

func TestTickKeepsTheCursorOnTheSameProject(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	other := u.elsewhere()
	u.press("2", "j")
	u.assertDetail("Portal", "Project")

	mustCreateProject(t, other, service.NewProject{Name: "Docs", Currency: "USD"})
	u.tick()

	u.assertShows("Docs")
	u.assertDetail("Portal", "Project")
}

func TestTickKeepsNarrowingAndFollowsItsRename(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))
	other := u.elsewhere()
	u.press("enter")
	u.assertShows("[2] Projects · Acme")

	name := "Acme Inc"
	if _, _, err := other.UpdateClient(t.Context(), u.client("acme").ID, service.ClientChanges{Name: &name}); err != nil {
		t.Fatal(err)
	}
	mustCreateProject(t, other, service.NewProject{Name: "Portal Two", ClientID: u.client("globex").ID})
	u.tick()

	u.assertShows("[2] Projects · Acme Inc")
	u.assertHides("Portal Two")
}

func TestTickClearsNarrowingToAClientDeletedElsewhere(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Initech", Currency: "USD"})
	u := startOnFirstClient(t, svc)
	other := u.elsewhere()
	u.press("j", "j", "enter")
	u.assertShows("[2] Projects · Initech")

	if _, err := other.DeleteClient(t.Context(), u.client("initech").ID); err != nil {
		t.Fatal(err)
	}
	u.tick()

	u.assertShows("[2] Projects ─", "[3] Entries ─", "Site", "Portal", "Blog")
	u.assertHides("· Initech")
}

func TestTickKeepsAVisualRangeOnTheSameRows(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))
	other := u.elsewhere()
	u.press("V", "j")
	u.assertMarked("Acme", "Globex")

	mustCreateClient(t, other, service.NewClient{Name: "Aardvark", Currency: "USD"})
	u.tick()

	u.assertMarked("Acme", "Globex")
	u.assertUnmarked("Aardvark")
}

func TestAProjectWriteLeavesClientsAsTheyWere(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	other := u.elsewhere()
	mustCreateClient(t, other, service.NewClient{Name: "Initech", Currency: "USD"})

	u.press("2", "a")
	u.assertShows("Archived project")
	u.assertHides("Initech")

	u.tick()
	u.assertShows("Initech")
}

func TestAClientWriteReloadsProjectsAtOnce(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))

	u.press("a", "2")

	u.assertShows(`Archived client "Acme"`, "Portal")
	u.assertHides("Site")
}

func TestATickAfterTheTUIsOwnWriteDoesNotReload(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	// Added through the TUI's own service, Initech is only shown once the
	// panes are reloaded in full, which a write in the TUI does not do.
	mustCreateClient(t, u.svc, service.NewClient{Name: "Initech", Currency: "USD"})

	u.press("2", "a")
	u.assertShows("Archived project")
	u.tick()

	u.assertHides("Initech")
}
