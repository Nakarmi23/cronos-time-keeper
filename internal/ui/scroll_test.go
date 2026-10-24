package ui_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// thirtyClients makes Clients "Client 01" to "Client 30" and Personal
// Projects "Project 01" to "Project 30", more than fit in their panes. The
// Clients pane lists 32 rows, with All and Personal above the Clients, and
// starts on the third, Client 01.
func thirtyClients(t *testing.T) *service.Service {
	t.Helper()
	svc := newService(t)
	for i := 1; i <= 30; i++ {
		mustCreateClient(t, svc, service.NewClient{Name: fmt.Sprintf("Client %02d", i), Currency: "USD"})
		mustCreateProject(t, svc, service.NewProject{Name: fmt.Sprintf("Project %02d", i), Currency: "USD"})
	}
	return svc
}

func TestListsShowTheirPositionInAFooter(t *testing.T) {
	u := start(t, thirtyClients(t))

	u.assertShows("3 of 32", "gg/G top/bottom", "ctrl+d/u half page", "ctrl+f/b page")
	u.press("j", "j")
	u.assertShows("5 of 32")
}

func TestALongListScrollsToKeepTheCursorInView(t *testing.T) {
	u := start(t, thirtyClients(t))
	u.assertShows("Client 01")
	u.assertHides("Client 30")

	for range 20 {
		u.press("j")
	}

	u.assertShows("23 of 32", "Client 21")
	u.assertHides("Client 01")
}

func TestScrollingBackUpKeepsTheWindowUntilTheCursorLeavesIt(t *testing.T) {
	u := start(t, thirtyClients(t))
	page := u.rowsShown("Client ") + 2 // All and Personal

	u.press("G", "k", "k")

	first := 31 - page // the window still ends at the bottom of the list
	u.assertShows("30 of 32", fmt.Sprintf("Client %02d", first), "Client 30")
	u.assertHides(fmt.Sprintf("Client %02d", first-1))
}

func TestGgAndGJumpToTheEnds(t *testing.T) {
	u := start(t, thirtyClients(t))

	u.press("G")
	u.assertShows("32 of 32", "Client 30")
	u.assertHides("Client 01")

	u.press("g", "g")
	u.assertShows("1 of 32", "All", "Client 01")
	u.assertHides("Client 30")
}

func TestGFollowedByAnotherKeyIsJustThatKey(t *testing.T) {
	u := start(t, thirtyClients(t))

	u.press("g", "j")

	u.assertShows("4 of 32")
}

func TestPageMotions(t *testing.T) {
	u := start(t, thirtyClients(t))
	page := u.rowsShown("Client ") + 2 // All and Personal

	u.press("ctrl+d")
	u.assertShows(fmt.Sprintf("%d of 32", 3+page/2))
	u.press("ctrl+u")
	u.assertShows("3 of 32")

	u.press("ctrl+f")
	u.assertShows(fmt.Sprintf("%d of 32", 3+page), fmt.Sprintf("Client %02d", 1+page))
	u.press("ctrl+f", "ctrl+f")
	u.assertShows("32 of 32")
	u.press("ctrl+b")
	u.assertShows(fmt.Sprintf("%d of 32", 32-page))
	u.press("ctrl+b", "ctrl+b")
	u.assertShows("1 of 32", "Client 01")
}

func TestProjectsScrollTheSameWay(t *testing.T) {
	u := start(t, thirtyClients(t))

	u.press("2", "G")
	u.assertShows("30 of 30", "Project 30")
	u.assertHides("Project 01")

	page := u.rowsShown("Project ")
	u.press("g", "g", "ctrl+f")
	u.assertShows(fmt.Sprintf("%d of 30", 1+page), fmt.Sprintf("Project %02d", 1+page))
	u.press("ctrl+b", "ctrl+d")
	u.assertShows(fmt.Sprintf("%d of 30", 1+page/2))
	u.press("ctrl+u")
	u.assertShows("1 of 30")
}

func TestScrollingLeavesTheOtherPaneAlone(t *testing.T) {
	u := start(t, thirtyClients(t))

	u.press("G")

	u.assertShows("32 of 32", "1 of 30", "Project 01")
}

func TestTheFooterCountsWhatTheSearchMatches(t *testing.T) {
	u := start(t, thirtyClients(t))

	u.press("/").typeText("client 1").press("enter", "G")

	u.assertShows("12 of 12", "Client 19")
}

func TestTheCursorStaysInViewWhenANoticeTakesRoom(t *testing.T) {
	u := start(t, thirtyClients(t))

	u.press("G", "a")

	u.assertShows(`Archived client "Client 30"`, "31 of 31", "Client 29")
}

func TestDeletingTheLastRowMovesTheCursorUp(t *testing.T) {
	u := start(t, thirtyClients(t))

	u.press("G", "d", "y")

	u.assertShows(`Deleted client "Client 30"`, "31 of 31")
}

func TestAGLeftPendingIsForgottenWhenFocusMoves(t *testing.T) {
	u := start(t, thirtyClients(t))

	u.press("j", "j", "j", "g", "tab", "shift+tab", "g")

	u.assertShows("6 of 32")
}

func TestColumnsKeepTheirWidthWhileScrolling(t *testing.T) {
	svc := thirtyClients(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Client 31 Longer", Currency: "USD"})
	u := start(t, svc)
	header := u.lineWith("NAME", "CURRENCY")

	u.press("G")

	if got := u.lineWith("NAME", "CURRENCY"); got != header {
		t.Errorf("header moved while scrolling:\n%s\n%s", header, got)
	}
}

// rowsShown counts the list rows on screen whose name starts with prefix,
// selected or not, leaving out the same name in the Detail pane.
func (u *tui) rowsShown(prefix string) int {
	s := u.screen()
	return strings.Count(s, "│   "+prefix) + strings.Count(s, "│ > "+prefix)
}

// lineWith is the first line of the screen that shows every one of want.
func (u *tui) lineWith(want ...string) string {
	u.t.Helper()
	for _, line := range strings.Split(u.screen(), "\n") {
		found := true
		for _, w := range want {
			found = found && strings.Contains(line, w)
		}
		if found {
			return line
		}
	}
	u.t.Fatalf("no line shows %q:\n%s", want, u.screen())
	return ""
}
