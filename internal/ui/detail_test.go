package ui_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// detailLines is the text of each line inside the Detail pane, trimmed.
func (u *tui) detailLines() []string {
	u.t.Helper()
	lines := strings.Split(u.screen(), "\n")
	for row, line := range lines {
		col := strings.Index(line, "╭─ Detail ")
		if col < 0 {
			continue
		}
		left := len([]rune(line[:col]))
		var text []string
		for _, inner := range lines[row+1:] {
			r := []rune(inner)
			if left >= len(r) || r[left] == '╰' {
				break
			}
			text = append(text, strings.TrimSpace(strings.Trim(string(r[left:]), "│ ")))
		}
		return text
	}
	u.t.Fatalf("no Detail pane on screen:\n%s", u.screen())
	return nil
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

func TestDetailDescribesTheFocusedClient(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{
		Name: "Acme", Slug: "acme-corp", Currency: "USD", DefaultRate: "60", Notes: "Pays on the 1st",
	})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "App", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "NPR"})
	u := start(t, svc)

	u.assertDetail("Acme")
	u.assertDetail("Currency", "USD")
	u.assertDetail("Default Rate", "60.00")
	u.assertDetail("Notes", "Pays on the 1st")
	u.assertDetail("Slug", "acme-corp")
	u.assertDetail("ID", fmt.Sprint(acme.ID))
	u.assertDetail("Projects", "2")
}

func TestDetailOfAClientWithoutADefaultRateSaysNone(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := start(t, svc)

	u.assertDetail("Default Rate", "none")
	u.assertDetail("Projects", "0")
}

func TestDetailCountsAClientsArchivedProjects(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	old := mustCreateProject(t, svc, service.NewProject{Name: "Old", ClientID: acme.ID})
	if _, err := svc.ArchiveProject(t.Context(), old.ID); err != nil {
		t.Fatal(err)
	}
	u := start(t, svc)

	u.assertDetail("Projects", "2", "1 archived")
}

func TestDetailDescribesAProjectWithItsOwnRate(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", Slug: "acme-site", ClientID: acme.ID, Rate: "80"})
	u := start(t, svc)

	u.press("2")

	u.assertDetail("Site")
	u.assertDetail("Client", "Acme")
	u.assertDetail("Rate", "80.00", "its own Rate")
	u.assertDetail("Billable", "yes")
	u.assertDetail("Currency", "USD")
	u.assertDetail("Slug", "acme-site")
	u.assertDetail("ID", fmt.Sprint(site.ID))
}

func TestDetailOfAProjectUsingItsClientsDefaultRate(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	u := start(t, svc)

	u.press("2")

	u.assertDetail("Rate", "60.00", "Acme's Default Rate")
}

func TestDetailOfAProjectNotBillableYet(t *testing.T) {
	svc := newService(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "NPR"})
	u := start(t, svc)

	u.press("2")

	u.assertDetail("Client", "Personal")
	u.assertDetail("Rate", "not billable yet")
	u.assertDetail("Billable", "no")
	u.assertDetail("Currency", "NPR")
}

func TestDetailFollowsTheCursorAndTheFocusedPane(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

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

func TestDetailProjectCountFollowsChangesInProjects(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("2", "a", "1")

	u.assertDetail("Projects", "1", "1 archived")
}

func TestDetailSumsUpOnlyWhatIsListed(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("/").typeText("glo").press("enter", "2", "/").typeText("nothing")

	u.assertDetail("1 Client and 0 Projects listed")
}

// assertDetailOrder checks that the Detail pane's fields come in the order
// of labels, one per line after the title.
func (u *tui) assertDetailOrder(labels ...string) {
	u.t.Helper()
	var got []string
	for _, line := range u.detailLines()[1:] {
		for _, l := range labels {
			if strings.HasPrefix(line, l+"  ") {
				got = append(got, l)
			}
		}
	}
	if strings.Join(got, ", ") != strings.Join(labels, ", ") {
		u.t.Errorf("Detail fields are in the order %q, want %q:\n%s", got, labels, strings.Join(u.detailLines(), "\n"))
	}
}

func TestDetailListsReferencesFirstAndNotesLast(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", Notes: "Pays on the 1st"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	u := start(t, svc)

	u.assertDetailOrder("ID", "Slug", "Currency", "Default Rate", "Projects", "Notes")
	u.press("2")
	u.assertDetailOrder("ID", "Slug", "Client", "Billable", "Rate", "Currency")
}
