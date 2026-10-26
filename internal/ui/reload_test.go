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

func TestTickShowsClientsAddedElsewhere(t *testing.T) {
	u := start(t, newService(t))

	mustCreateClient(t, u.svc, service.NewClient{Name: "Initech", Currency: "USD"})
	u.assertHides("Initech")

	u.tick()
	u.assertShows("Initech")
}

func TestTickShowsEditsAndArchivesMadeElsewhere(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	name := "Acme Industries"
	if _, _, err := u.svc.UpdateClient(t.Context(), u.client("acme").ID, service.ClientChanges{Name: &name}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := u.svc.ArchiveClient(t.Context(), u.client("globex").ID); err != nil {
		t.Fatal(err)
	}
	if _, err := u.svc.ArchiveProject(t.Context(), u.project("blog").ID); err != nil {
		t.Fatal(err)
	}
	mustCreateProject(t, u.svc, service.NewProject{Name: "Wiki", Currency: "USD"})

	u.tick()
	u.assertShows("Acme Industries", "Wiki")
	u.assertHides("Globex", "Portal", "Blog")
}

func TestTickKeepsTheCursorOnTheSameClient(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))
	u.press("j")
	u.assertDetail("Globex", "Client")

	mustCreateClient(t, u.svc, service.NewClient{Name: "Aardvark", Currency: "USD"})
	u.tick()

	u.assertShows("Aardvark")
	u.assertDetail("Globex", "Client")
}

func TestTickKeepsTheCursorOnTheSameProject(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	u.press("2", "j")
	u.assertDetail("Portal", "Project")

	mustCreateProject(t, u.svc, service.NewProject{Name: "Docs", Currency: "USD"})
	u.tick()

	u.assertShows("Docs")
	u.assertDetail("Portal", "Project")
}

func TestTickKeepsNarrowingAndFollowsItsRename(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))
	u.press("enter")
	u.assertShows("[2] Projects · Acme")

	name := "Acme Inc"
	if _, _, err := u.svc.UpdateClient(t.Context(), u.client("acme").ID, service.ClientChanges{Name: &name}); err != nil {
		t.Fatal(err)
	}
	mustCreateProject(t, u.svc, service.NewProject{Name: "Portal Two", ClientID: u.client("globex").ID})
	u.tick()

	u.assertShows("[2] Projects · Acme Inc")
	u.assertHides("Portal Two")
}

func TestTickClearsNarrowingToAClientDeletedElsewhere(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Initech", Currency: "USD"})
	u := startOnFirstClient(t, svc)
	u.press("j", "j", "enter")
	u.assertShows("[2] Projects · Initech")

	if _, err := u.svc.DeleteClient(t.Context(), u.client("initech").ID); err != nil {
		t.Fatal(err)
	}
	u.tick()

	u.assertShows("[2] Projects ─", "[3] Entries ─", "Site", "Portal", "Blog")
	u.assertHides("· Initech")
}

func TestTickKeepsAVisualRangeOnTheSameRows(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))
	u.press("V", "j")
	u.assertMarked("Acme", "Globex")

	mustCreateClient(t, u.svc, service.NewClient{Name: "Aardvark", Currency: "USD"})
	u.tick()

	u.assertMarked("Acme", "Globex")
	u.assertUnmarked("Aardvark")
}

func TestAProjectWriteLeavesClientsAsTheyWere(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	mustCreateClient(t, u.svc, service.NewClient{Name: "Initech", Currency: "USD"})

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
