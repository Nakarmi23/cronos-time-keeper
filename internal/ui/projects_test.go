package ui_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// project finds the Project ref names, in any Client or none.
func (u *tui) project(ref string) service.Project {
	u.t.Helper()
	p, err := u.svc.ResolveProject(context.Background(), ref, 0)
	if err != nil {
		u.t.Fatalf("ResolveProject(%q): %v", ref, err)
	}
	return p
}

// assertRow checks that one line of the screen shows every cell, in order.
func (u *tui) assertRow(cells ...string) {
	u.t.Helper()
	for _, line := range strings.Split(u.screen(), "\n") {
		rest, found := line, true
		for _, c := range cells {
			i := strings.Index(rest, c)
			if i < 0 {
				found = false
				break
			}
			rest = rest[i+len(c):]
		}
		if found {
			return
		}
	}
	u.t.Errorf("no line shows %q:\n%s", cells, u.screen())
}

func TestTabSwitchesBetweenClientsAndProjects(t *testing.T) {
	u := start(t, newService(t))

	u.press("tab")
	u.assertShows("No active projects", "tab clients")

	u.press("shift+tab")
	u.assertShows("No active clients")

	u.press("tab", "tab")
	u.assertShows("No active clients")
}

func TestProjectsListShowsClientEffectiveRateAndBillable(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "EUR"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Audit", ClientID: acme.ID, Rate: "95"})
	mustCreateProject(t, svc, service.NewProject{Name: "Portal", ClientID: globex.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "NPR", Rate: "1500"})
	old := mustCreateProject(t, svc, service.NewProject{Name: "Legacy", ClientID: acme.ID})
	if _, err := svc.ArchiveProject(context.Background(), old.ID); err != nil {
		t.Fatal(err)
	}

	u := start(t, svc).press("tab")

	u.assertRow("Site", "Acme", "USD", "60.00", "yes")
	u.assertRow("Audit", "Acme", "USD", "95.00", "yes")
	u.assertRow("Portal", "Globex", "EUR", "not billable yet", "yes")
	u.assertRow("Blog", "—", "NPR", "1500.00", "no")
	u.assertHides("Legacy")
}

func TestProjectsSearchFiltersTheList(t *testing.T) {
	svc := newService(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Site", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Slug: "bg", Currency: "USD"})
	u := start(t, svc).press("tab")

	u.press("/").typeText("BG")
	u.assertShows("Blog")
	u.assertHides("Site")

	u.press("esc")
	u.assertShows("Blog", "Site")
}

func TestProjectsArchivedToggleArchiveAndRestore(t *testing.T) {
	svc := newService(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Site", Currency: "USD"})
	u := start(t, svc).press("tab")

	u.press("a")
	if !u.project("site").Archived() {
		t.Fatal("a did not archive the project")
	}
	u.assertShows(`Archived project "Site"`)
	u.assertHides("USD")

	u.press("v")
	u.assertRow("Site", "archived")

	u.press("r")
	if u.project("site").Archived() {
		t.Fatal("r did not restore the project")
	}
	u.assertShows(`Restored project "Site"`)
}

func TestRestoreProjectUnderArchivedClientShowsTheError(t *testing.T) {
	svc := newService(t)
	c := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: c.ID})
	if _, _, err := svc.ArchiveClient(context.Background(), c.ID); err != nil {
		t.Fatal(err)
	}
	u := start(t, svc).press("tab")

	u.press("v", "r")

	u.assertShows("restore the client first")
	if !u.project("site").Archived() {
		t.Error("project was restored under an archived client")
	}
}

func TestDeleteProjectAsksInADialog(t *testing.T) {
	svc := newService(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Site", Currency: "USD"})
	u := start(t, svc).press("tab")

	u.press("d")
	u.assertShows(`Delete project "Site" permanently?`, "Cancel (n)", "Delete (y)")

	u.press("enter")
	u.assertShows("Nothing was deleted")
	u.project("site")

	u.press("d", "y")
	if _, err := svc.ResolveProject(context.Background(), "site", 0); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("project still there after confirming delete: %v", err)
	}
	u.assertShows(`Deleted project "Site"`)
}
