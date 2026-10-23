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

func TestAddProjectIsPersonalByDefaultWithTheDefaultCurrency(t *testing.T) {
	u := start(t, newService(t)).press("tab")

	u.press("n").typeText("My Blog")
	u.assertShows("Add project", "my-blog", "No client (Personal)", "EUR")
	u.assertRow("Billable", "no")

	u.press("tab", "tab", "tab", "tab").typeText("15").press("enter")

	p := u.project("my-blog")
	if !p.Personal() || p.Currency != "EUR" || p.Rate.String() != "15.00" || p.Billable {
		t.Errorf("project = %+v, want Personal, EUR, rate 15.00, not billable", p)
	}
	u.assertShows(`Added project "My Blog"`)
	u.assertHides("Add project")
}

func TestAddProjectForAClientUsesItsCurrencyAndIsBillable(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	u := start(t, svc).press("tab")

	u.press("n").typeText("Site").press("tab", "tab", "right")
	u.assertShows("Acme", "60.00")
	u.assertRow("Billable", "yes")
	u.assertHides("Currency", "EUR")

	u.press("enter")

	p := u.project("site")
	if p.Personal() || p.Client.Name != "Acme" || p.Currency != "USD" || p.Rate != nil || !p.Billable {
		t.Errorf("project = %+v, want Acme's, USD, no own rate, billable", p)
	}
}

func TestAddProjectBillableCanBeChosen(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := start(t, svc).press("tab")

	u.press("n").typeText("Internal").press("tab", "tab", "right", "tab", "tab", " ")
	u.assertRow("Billable", "no")
	u.press("shift+tab", "shift+tab", "left", "right")
	u.assertRow("Billable", "no")
	u.press("enter")

	if p := u.project("internal"); p.Billable || p.Personal() {
		t.Errorf("project = %+v, want Acme's and not billable", p)
	}
}

func TestAddProjectShowsServiceErrorsInline(t *testing.T) {
	svc := newService(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	u := start(t, svc).press("tab")

	u.press("n").typeText("blog").press("enter")
	u.assertShows("Add project", "name already in use")

	u.typeText(" Two").press("tab", "tab", "tab", "tab").typeText("abc").press("enter")
	u.assertShows("Add project", "invalid rate")
	u.assertHides("name already in use")

	u.press("esc")
	u.assertHides("Add project")
	if _, err := svc.ResolveProject(context.Background(), "blog two", 0); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("cancelled form saved a project: %v", err)
	}
}

func TestEditProjectChangesOnlyWhatChanged(t *testing.T) {
	svc := newService(t)
	c := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: c.ID, Rate: "80"})
	u := start(t, svc).press("tab")

	u.press("e")
	u.assertShows(`Edit project "Site"`, "site", "Acme", "80.00")
	u.typeText(" v2").press("enter")

	p := u.project("site")
	if p.Name != "Site v2" || p.Rate.String() != "80.00" || p.Client.Name != "Acme" || !p.Billable {
		t.Errorf("project = %+v, want Site v2, rate 80.00, Acme's, billable", p)
	}
	u.assertShows(`Updated project "Site v2"`)

	u.press("enter", "enter")
	u.assertShows("No changes.")
}

func TestMoveProjectToAnotherCurrencyWarnsAfterSaving(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "EUR"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID, Rate: "80"})
	u := start(t, svc).press("tab")

	u.press("e", "tab", "tab", "right").press("enter")

	if p := u.project("site"); p.Client.Name != "Globex" || p.Rate != nil {
		t.Errorf("project = %+v, want moved to Globex with its rate cleared", p)
	}
	u.assertShows("Rate 80.00 USD was cleared")
	u.assertHides("Edit project")
}

func TestMoveProjectToPersonalKeepsItsCurrencyUnlessChanged(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Docs", ClientID: acme.ID})
	u := start(t, svc).press("tab")

	u.press("e", "tab", "tab", "left")
	u.assertShows("No client (Personal)", "USD")
	u.press("enter")
	if p := u.project("docs"); !p.Personal() || p.Currency != "USD" {
		t.Errorf("project = %+v, want Personal in USD", p)
	}

	u.press("k", "e", "tab", "tab", "left", "tab").clearField().typeText("NPR").press("enter")
	if p := u.project("site"); !p.Personal() || p.Currency != "NPR" {
		t.Errorf("project = %+v, want Personal in NPR", p)
	}
}

func TestMoveProjectFromPersonalToAClient(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD", Rate: "20"})
	u := start(t, svc).press("tab")

	u.press("e", "tab", "tab", "right", "enter")

	if p := u.project("blog"); p.Personal() || p.Rate.String() != "20.00" {
		t.Errorf("project = %+v, want Acme's with its rate kept", p)
	}
}

// twoClientsAndPersonal makes Acme with Site, Globex with Portal and a
// Personal Blog.
func twoClientsAndPersonal(t *testing.T) *service.Service {
	t.Helper()
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "EUR"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Portal", ClientID: globex.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "NPR"})
	return svc
}

func TestEnterOnAClientOpensItsProjects(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("j", "enter")

	u.assertShows("Client: Globex", "Portal", "x clear filter")
	u.assertHides("Site", "Blog", "Edit client")

	u.press("x")
	u.assertShows("Site", "Portal", "Blog")
	u.assertHides("Client: Globex")
}

func TestEnterOnAClientWithoutProjectsSaysSo(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := start(t, svc)

	u.press("enter")

	u.assertShows("Client: Acme", `No active projects for "Acme"`)
}

func TestClientFilterCyclesThroughClientsAndPersonal(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).press("tab")

	u.press("c")
	u.assertShows("Client: Acme", "Site")
	u.assertHides("Portal", "Blog")

	u.press("c")
	u.assertShows("Client: Globex", "Portal")
	u.assertHides("Site", "Blog")

	u.press("c")
	u.assertShows("Client: — (Personal)", "Blog")
	u.assertHides("Site", "Portal")

	u.press("c")
	u.assertShows("Site", "Portal", "Blog")
	u.assertHides("Client:")
}

func TestClientFilterSkipsArchivedClientsUnlessShown(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	if _, _, err := svc.ArchiveClient(context.Background(), mustClient(t, svc, "acme").ID); err != nil {
		t.Fatal(err)
	}
	u := start(t, svc).press("tab")

	u.press("c")
	u.assertShows("Client: Globex")

	u.press("x", "v", "c")
	u.assertShows("Client: Acme", "Site", "archived")
}

func TestAddProjectStartsWithTheFilteredClient(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("j", "enter", "n").typeText("Shop").press("enter")

	if p := u.project("shop"); p.Personal() || p.Client.Name != "Globex" {
		t.Errorf("project = %+v, want Globex's", p)
	}
	u.assertShows("Client: Globex", "Shop")
}

func TestClientsTabEditsOnE(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := start(t, svc)

	u.assertShows("e edit", "enter projects")
	u.press("e")
	u.assertShows(`Edit client "Acme"`)
}

func mustClient(t *testing.T, svc *service.Service, ref string) service.Client {
	t.Helper()
	c, err := svc.ResolveClient(context.Background(), ref)
	if err != nil {
		t.Fatalf("ResolveClient(%q): %v", ref, err)
	}
	return c
}

func TestEnterOnAnArchivedClientShowsItsArchivedProjects(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	if _, _, err := svc.ArchiveClient(context.Background(), mustClient(t, svc, "acme").ID); err != nil {
		t.Fatal(err)
	}
	u := start(t, svc).press("v", "k", "enter")

	u.assertShows("Client: Acme", "Site", "archived")

	u.press("v", "c")
	u.assertShows("Client: Globex")
}
