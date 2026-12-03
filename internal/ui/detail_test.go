package ui_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// detailLines is the text of each line inside the Detail pane, trimmed.
func (u *tui) detailLines() []string {
	u.t.Helper()
	return u.paneLines("Detail")
}

// assertDetail checks that a line of the Detail pane shows cells in order.
func (u *tui) assertDetail(cells ...string) {
	u.t.Helper()
	for _, line := range u.detailLines() {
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
	u.t.Errorf("no Detail line shows %q:\n%s", cells, strings.Join(u.detailLines(), "\n"))
}

// assertDetailHides checks that the Detail pane does not show any of
// unwanted.
func (u *tui) assertDetailHides(unwanted ...string) {
	u.t.Helper()
	text := strings.Join(u.detailLines(), "\n")
	for _, w := range unwanted {
		if strings.Contains(text, w) {
			u.t.Errorf("Detail shows %q but should not:\n%s", w, text)
		}
	}
}

// assertDetailNotBlank checks that the Detail pane has something in it.
func (u *tui) assertDetailNotBlank() {
	u.t.Helper()
	if strings.TrimSpace(strings.Join(u.detailLines(), "")) == "" {
		u.t.Errorf("Detail is blank:\n%s", u.screen())
	}
}

// detailLine is the index of the first Detail line that shows text, or -1.
func (u *tui) detailLine(text string) int {
	for i, line := range u.detailLines() {
		if strings.Contains(line, text) {
			return i
		}
	}
	return -1
}

// detailTerminalWidth is a terminal width that gives Detail, beside Messages, the
// 90 columns that it had to itself in a 120-column terminal.
const detailTerminalWidth = 220

// resize gives the TUI a new terminal size.
func (u *tui) resize(width, height int) *tui {
	u.m, u.cmd = u.m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return u
}

func TestDetailDescribesTheFocusedClient(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{
		Name: "Acme", Slug: "acme-corp", Currency: "USD", DefaultRate: "60", Notes: "Pays on the 1st",
	})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "App", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "NPR"})
	u := startOnFirstClient(t, svc).resize(detailTerminalWidth, 40)

	u.assertDetail("Acme", "Client", "acme-corp", fmt.Sprintf("#%d", acme.ID))
	u.assertDetail("Currency", "USD", "Status", "active")
	u.assertDetail("Default Rate", "60.00", "Created")
	u.assertDetail("Pays on the 1st")
	u.assertDetail("Projects (2)")
	u.assertDetail("App")
	u.assertDetail("Site")
	u.assertDetailHides("Blog")
}

func TestDetailShowsNotesBelowTheFields(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", Notes: "Pays on the 1st"})
	u := startOnFirstClient(t, svc)

	if notes, fields := u.detailLine("Pays on the 1st"), u.detailLine("Default Rate"); notes <= fields {
		t.Errorf("notes are on line %d, not below the fields on line %d:\n%s",
			notes, fields, strings.Join(u.detailLines(), "\n"))
	}
}

func TestDetailOfAClientWithoutADefaultRateOrNotes(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	u.assertDetail("Default Rate", "none")
	u.assertDetail("Projects (0)")
	u.assertDetail("No Projects yet.")
	u.assertDetailHides("Notes")
}

func TestDetailListsAClientsArchivedProjectsLast(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	old := mustCreateProject(t, svc, service.NewProject{Name: "Old", ClientID: acme.ID})
	if _, _, err := svc.ArchiveProject(t.Context(), old.ID); err != nil {
		t.Fatal(err)
	}
	u := startOnFirstClient(t, svc)

	u.assertDetail("Projects (2, 1 archived)")
	text := strings.Join(u.detailLines(), "\n")
	if strings.Index(text, "Old") < strings.Index(text, "Site") {
		t.Errorf("archived Old comes before active Site:\n%s", text)
	}
}

// clientWithProjects makes Client Acme with n Projects, "Project 01" up.
func clientWithProjects(t *testing.T, n int) *service.Service {
	t.Helper()
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", Notes: "Pays on the 1st"})
	for i := 1; i <= n; i++ {
		mustCreateProject(t, svc, service.NewProject{Name: fmt.Sprintf("Project %02d", i), ClientID: acme.ID})
	}
	return svc
}

func TestDetailListsOnlyAFewProjects(t *testing.T) {
	u := startOnFirstClient(t, clientWithProjects(t, 80)).resize(detailTerminalWidth, 40)

	u.assertDetail("Projects (80)")
	u.assertDetail("Project 01", "Project 0") // in columns side by side
	u.assertDetail("Project 05")
	u.assertDetailHides("Project 06")
	u.assertDetail("and 75 more Projects")
	u.assertDetail("Pays on the 1st")
}

func TestDetailFitsTheCountOfTheRestInAWidePane(t *testing.T) {
	u := startOnFirstClient(t, clientWithProjects(t, 80))

	for width := 190; width <= 360; width += 5 { // Detail from 75 to 160 columns
		u.resize(width, 40)
		u.assertDetail("and 75 more Projects")
	}
}

func TestDetailListsAFewProjectsInFull(t *testing.T) {
	u := startOnFirstClient(t, clientWithProjects(t, 5)).resize(detailTerminalWidth, 40)

	u.assertDetail("Project 05")
	u.assertDetailHides("more")
}

func TestDetailCountsOneMoreProject(t *testing.T) {
	u := startOnFirstClient(t, clientWithProjects(t, 6)).resize(detailTerminalWidth, 40)

	u.assertDetail("and 1 more Project")
	u.assertDetailHides("more Projects")
}

func TestDetailListsFewerProjectsInAShortPane(t *testing.T) {
	u := startOnFirstClient(t, clientWithProjects(t, 80)).resize(detailTerminalWidth, 36)

	u.assertDetail("Projects (80)")
	u.assertDetailHides("Project 05")
	shown := strings.Count(strings.Join(u.detailLines(), "\n"), "Project ")
	u.assertDetail(fmt.Sprintf("and %d more Projects", 80-shown))
}

func TestDetailDescribesAProjectWithItsOwnRate(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", Slug: "acme-site", ClientID: acme.ID, Rate: "80"})
	u := start(t, svc).resize(detailTerminalWidth, 40)

	u.press("2")

	u.assertDetail("Site", "Project", "acme-site", fmt.Sprintf("#%d", site.ID))
	u.assertDetail("Client", "Acme", "Currency", "USD")
	u.assertDetail("Billable", "yes", "Status", "active")
	u.assertDetail("Rate", "80.00", "Created")
	u.assertDetail("own Rate")
}

func TestDetailOfAProjectUsingItsClientsDefaultRate(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	u := start(t, svc)

	u.press("2")

	u.assertDetail("Rate", "60.00")
	u.assertDetail("from Acme's Default Rate")
}

func TestDetailOfAProjectNotBillableYet(t *testing.T) {
	svc := newService(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "NPR"})
	u := start(t, svc).resize(detailTerminalWidth, 40)

	u.press("2")

	u.assertDetail("Client", "Personal", "Currency", "NPR")
	u.assertDetail("Billable", "no")
	u.assertDetail("Rate", "not billable yet")
}

func TestDetailUsesOneColumnWhenNarrow(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	u := startOnFirstClient(t, svc).resize(70, 40)

	u.assertDetail("Currency", "USD")
	u.assertDetail("Default Rate", "60.00")
	if u.detailLine("Default Rate") == u.detailLine("Currency") {
		t.Errorf("fields share a line in a narrow pane:\n%s", strings.Join(u.detailLines(), "\n"))
	}
}

func TestDetailFollowsTheCursorAndTheFocusedPane(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))

	u.assertDetail("Currency", "USD")
	u.press("j")
	u.assertDetail("Currency", "EUR")
	u.assertDetailHides("USD")

	u.press("2")
	u.assertDetail("Site")
	u.assertDetail("Client", "Acme")
	u.press("G")
	u.assertDetail("Blog")
	u.assertDetail("Client", "Personal")

	u.press("3")
	u.assertDetailHides("Blog", "Personal")
	u.assertDetailNotBlank()
}

func TestDetailIsNeverBlank(t *testing.T) {
	u := start(t, newService(t))

	for _, pane := range []string{"1", "2", "3"} {
		u.press(pane)
		u.assertDetailNotBlank()
	}

	u = start(t, twoClientsAndPersonal(t))
	u.press("/").typeText("nothing")
	u.assertDetailNotBlank()
	u.press("esc", "2", "/").typeText("nothing")
	u.assertDetailNotBlank()
}

func TestDetailProjectsFollowChangesInProjects(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))

	u.press("2", "a", "1")

	u.assertDetail("Projects (1, 1 archived)")
}

func TestDetailSumsUpOnlyWhatIsListed(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("/").typeText("glo").press("enter", "2", "/").typeText("nothing")

	u.assertDetail("1 Client and 0 Projects listed")
}

func TestDetailCutsOffLongProjectNames(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Customer Self-Service Portal Rebuild", ClientID: acme.ID})
	u := startOnFirstClient(t, svc)

	u.assertDetail("Customer Self-Ser", "…")
	u.assertDetailHides("Rebuild")
}

func TestDetailShowsWhenAClientOrProjectWasCreated(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	u := startOnFirstClient(t, svc)

	u.assertDetail("Created", acme.CreatedAt.Local().Format("2006-01-02"))
	u.press("2")
	u.assertDetail("Created", site.CreatedAt.Local().Format("2006-01-02"))
}

func TestDetailShowsDatesInTheConfiguredFormatWithTheTime(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})

	for format, layout := range map[string]string{"iso": "2006-01-02 15:04", "dmy": "02/01/2006 15:04", "mdy": "01/02/2006 15:04"} {
		u := startWith(t, svc, config.Config{DefaultCurrency: "EUR", DateFormat: format}).press("j", "j")
		u.assertDetail("Created", acme.CreatedAt.Local().Format(layout))
	}
}

func TestDetailShowsWhetherAClientOrProjectIsArchived(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "NPR"})
	u := startOnFirstClient(t, svc)

	u.assertDetail("Status", "active")
	u.press("2")
	u.assertDetail("Status", "active")

	archived, _, _, err := svc.ArchiveClient(t.Context(), acme.ID)
	if err != nil {
		t.Fatal(err)
	}
	blog, _, err = svc.ArchiveProject(t.Context(), blog.ID)
	if err != nil {
		t.Fatal(err)
	}
	u = startOnFirstClient(t, svc)
	on := func(at *time.Time) string { return "on " + at.Local().Format("2006-01-02 15:04") }

	u.press(".", "G")
	u.assertDetail("Status", "archived")
	u.assertDetail(on(archived.ArchivedAt))
	u.press("2", ".", "j") // off No Project, where the cursor stayed with no active Projects
	u.assertDetail("Site")
	u.assertDetail("Status", "archived")
	u.assertDetail(on(archived.ArchivedAt))
	u.assertDetail("with Acme")
	u.press("j")
	u.assertDetail("Blog")
	u.assertDetail("Status", "archived")
	u.assertDetail(on(blog.ArchivedAt))
	u.assertDetailHides("with Acme")
}

func TestDetailProjectsFollowAProjectAddedOrDeleted(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))

	u.press("2", "n").typeText("Docs").press("tab", "tab", "right", "enter", "1")
	u.assertDetail("Docs")
	u.assertDetail("Site")

	u.press("2", "/").typeText("Site").press("enter", "d", "y", "esc", "1")
	u.assertDetail("Docs")
	u.assertDetailHides("Site")
}
