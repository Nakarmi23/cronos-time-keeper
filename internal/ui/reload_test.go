package ui_test

import (
	"errors"
	"strings"
	"testing"
	"time"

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
	if _, _, _, err := other.ArchiveClient(t.Context(), u.client("globex").ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := other.ArchiveProject(t.Context(), u.project("blog").ID); err != nil {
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

	u.assertShows("[2] Projects ─", "[3] Entries · week", "Site", "Portal", "Blog")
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

func TestAProjectWriteReloadsClientsAtOnce(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	other := u.elsewhere()
	mustCreateClient(t, other, service.NewClient{Name: "Initech", Currency: "USD"})

	// Clients count their active Projects.
	u.press("2", "a")

	u.assertShows("Archived project", "Initech")
}

func TestAClientWriteReloadsProjectsAtOnce(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))

	u.press("a", "2")

	u.assertShows(`Archived client "Acme"`, "Portal")
	u.assertHides("Site")
}

func TestATickAfterTheTUIsOwnWriteDoesNotReload(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	mustCreateEntry(t, svc, service.NewEntry{Description: "Draft", Start: time.Now().Add(-time.Hour), End: time.Now()})
	u := start(t, svc)
	// Added through the TUI's own service, Initech is only shown once the
	// panes are reloaded in full, which an Entry write in the TUI does not
	// do.
	mustCreateClient(t, u.svc, service.NewClient{Name: "Initech", Currency: "USD"})

	u.press("3", "d", "y")
	u.assertShows("Deleted")
	u.tick()

	u.assertHides("Initech")
}

// checkFails makes each tick's check for changes fail with why, or work
// again, finding no changes, when why is "".
func (u *tui) checkFails(why string) *tui {
	u.m = ui.SetChangeCheck(u.m, func() (bool, error) {
		if why == "" {
			return false, nil
		}
		return false, errors.New(why)
	})
	return u
}

// count is how many times text appears in the Messages pane.
func (u *tui) count(text string) int {
	return strings.Count(strings.Join(u.messages(), "\n"), text)
}

func TestAReloadErrorIsLoggedAndAlertedOnceWhileItLasts(t *testing.T) {
	u := start(t, newService(t)).at("12:00:00").checkFails("disk on fire")

	u.tick()
	u.assertShows("Error", "disk on fire")
	u.press("enter")
	for range 5 {
		u.tick()
		u.assertHides("Error")
	}

	u.assertMessages("12:00:00", "✗ disk on fire")
	if n := u.count("disk on fire"); n != 1 {
		t.Errorf("reload error logged %d times, want once:\n%s", n, strings.Join(u.messages(), "\n"))
	}
	u.assertMessagesHide("×")
}

func TestADifferentReloadErrorIsLoggedToo(t *testing.T) {
	u := start(t, newService(t)).at("12:00:00").checkFails("disk on fire")
	u.tick().press("enter")

	u.at("12:00:05").checkFails("disk melted").tick()
	u.assertShows("Error", "disk melted")
	u.press("enter")

	u.assertMessages("12:00:00", "✗ disk on fire", "12:00:05", "✗ disk melted")
}

func TestReloadingWorkingAgainIsLoggedOnce(t *testing.T) {
	u := start(t, newService(t)).at("12:00:00").checkFails("disk on fire")
	u.tick().press("enter")

	u.at("12:00:09").checkFails("").tick().tick().tick()

	u.assertMessages("12:00:00", "✗ disk on fire", "12:00:09", "✓ Reloading works again.")
	if n := u.count("Reloading works again"); n != 1 {
		t.Errorf("recovery logged %d times, want once:\n%s", n, strings.Join(u.messages(), "\n"))
	}
	u.assertHides("Error")
}

func TestTicksThatWorkLogNothing(t *testing.T) {
	u := start(t, newService(t)).checkFails("")

	u.tick().tick()

	u.assertMessages("No Messages yet.")
}
