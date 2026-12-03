package ui_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// wideCards is entriesFixture's Clients, Projects and Entries, with Acme
// charging a Default Rate, in a terminal wide enough for whole cards. The
// clock is on Wednesday 28 October, so the Week, from Monday, has 1:30 on
// Site, 1:00 on Blog and 0:30 with no Project, and Portal's Entry is last
// Week's.
func wideCards(t *testing.T) (*tui, *clock) {
	t.Helper()
	svc, c := entriesFixture(t)
	acme := mustClient(t, svc, "acme")
	if _, _, err := svc.UpdateClient(context.Background(), acme.ID, service.ClientChanges{DefaultRate: ptr("80")}); err != nil {
		t.Fatal(err)
	}
	return startTUI(t, svc, c).resize(160, 40), c
}

func TestClientCardsShowTheirRateProjectsAndWeek(t *testing.T) {
	u, _ := wideCards(t)

	u.assertRow("All", "3:00:00")
	u.assertCard("All", "2 clients · 3 projects")
	u.assertRow("Personal", "1:00:00")
	u.assertCard("Personal", "1 project")
	u.assertRow("Acme", "1:30:00")
	u.assertCard("Acme", "80.00 USD · 1 project")
	u.assertCard("Globex", "EUR · no default rate · 1 project")
	for _, line := range u.paneLines("[1] Clients") {
		if strings.HasPrefix(line, "Globex") && strings.Contains(line, ":") {
			t.Errorf("Globex has no time this Week, yet its card shows one: %q", line)
		}
	}
}

func TestProjectCardsShowTheirClientRateBillableAndWeek(t *testing.T) {
	u, _ := wideCards(t)

	u.press("2")

	u.assertRow("No Project", "0:30:00")
	u.assertCard("No Project", "Entries to sort later")
	u.assertRow("Site", "1:30:00")
	u.assertCard("Site", "Acme · 80.00 USD · $")
	u.assertCard("Portal", "Globex · not billable yet · $")
	u.assertCard("Blog", "Personal · not billable yet")
	u.assertRow("Blog", "1:00:00")
}

func TestTheTimerTicksOnItsCardsWithADot(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{ProjectID: mustProject(t, svc, "site").ID})
	u := startTUI(t, svc, c).resize(160, 40)
	c.now = c.now.Add(5 * time.Second)
	u.tick()

	u.assertRow("All", "● 3:00:05")
	u.assertRow("Acme", "● 1:30:05")
	u.assertRow("Personal", "1:00:00")
	u.assertHides("● 1:00:00")
	u.press("2")
	u.assertRow("Site", "● 1:30:05")
	u.assertHides("● 0:30:00")

	c.now = c.now.Add(time.Second)
	u.tick()
	u.assertRow("Site", "● 1:30:06")
}

func TestCardsDropWholeDetailsAtTheNarrowestColumn(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).resize(80, 30)

	u.press("2")

	// 24 columns, 20 inside the border: no room for the Rate.
	u.assertCard("Site", "Acme  ")
	projects := strings.Join(u.paneLines("[2] Projects"), "\n")
	for _, cut := range []string{"not bil", "Acme ·", "Acme…"} {
		if strings.Contains(projects, cut) {
			t.Errorf("Projects shows %q, want whole details dropped:\n%s", cut, projects)
		}
	}
}

func TestArchivedCardsAreDimmedAndKeepTheirWeek(t *testing.T) {
	u, _ := wideCards(t)
	acme := mustClient(t, u.svc, "acme")
	if _, _, _, err := u.svc.ArchiveClient(context.Background(), acme.ID); err != nil {
		t.Fatal(err)
	}
	u.tick() // no reload: the TUI's own service wrote it
	u.press(".")

	u.assertRow("◌ Acme", "1:30:00")
	u.assertCard("◌ Acme", "80.00 USD · 0 projects")
	u.press("2", ".")
	u.assertRow("◌ Site", "1:30:00")
	u.assertCard("◌ Site", "Acme · 80.00 USD · $")
}

func TestClickingACardsSecondLineMovesTheCursorToIt(t *testing.T) {
	u, _ := wideCards(t)

	u.click("EUR · no default rate")

	u.assertRow("▌ Globex")
	u.assertShows("4 of 4")
}

func TestTheCursorCoversBothLinesOfItsCard(t *testing.T) {
	u, _ := wideCards(t)
	u.paintBackground().press("G")

	u.assertCursorFocused("Globex")
	bar, text := u.cursorOn("EUR · no default rate")
	if bar.fg != accentSGR || text.fg != dimSGR || !text.fill {
		t.Errorf("Globex's second line drawn with bar %+v and text %+v, want an accent bar and dim text, filled", bar, text)
	}

	u.press("2")
	u.assertCursorDimmed("Globex")
	if bar, text := u.cursorOn("EUR · no default rate"); bar.fg != dimSGR || text.fill {
		t.Errorf("Globex's second line drawn with bar %+v and text %+v without focus, want a dim bar, unfilled", bar, text)
	}
}

func TestArchivedCardsAreDimOnBothLines(t *testing.T) {
	u, _ := wideCards(t)
	acme := mustClient(t, u.svc, "acme")
	if _, _, _, err := u.svc.ArchiveClient(context.Background(), acme.ID); err != nil {
		t.Fatal(err)
	}
	u.press(".")

	for _, text := range []string{"◌ Acme", "80.00 USD · 0 projects"} {
		if s := u.styleOf(text); s.fg != dimSGR {
			t.Errorf("%q drawn in %+v, want dim", text, s)
		}
	}
	if s := u.styleOf("Globex"); s.fg == dimSGR {
		t.Errorf("active Globex drawn dim")
	}
}

func TestVisualModeMarksBothLinesOfACard(t *testing.T) {
	u, _ := wideCards(t)

	u.press("j", "j", "V")

	u.assertMarked("Acme")
	if name, details := u.styleOf("+Acme"), u.styleOf(" 80.00 USD · 1 project"); details != name || name.fg == "" {
		t.Errorf("Acme's second line drawn in %+v, want it marked as its first, %+v", details, name)
	}
}

func TestTheTimerTicksOnPersonal(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{ProjectID: mustProject(t, svc, "blog").ID})
	u := startTUI(t, svc, c).resize(160, 40)
	c.now = c.now.Add(5 * time.Second)
	u.tick()

	u.assertRow("Personal", "● 1:00:05")
	u.press("2")
	u.assertRow("Blog", "● 1:00:05")
	u.assertRow("No Project", "0:30:00")
	u.assertHides("● 0:30:00")
}

func TestTheTimerTicksOnNoProject(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{})
	u := startTUI(t, svc, c).resize(160, 40)
	c.now = c.now.Add(5 * time.Second)
	u.tick()

	u.assertRow("All", "● 3:00:05")
	u.assertRow("Personal", "1:00:00")
	u.press("2")
	u.assertRow("No Project", "● 0:30:05")
}
