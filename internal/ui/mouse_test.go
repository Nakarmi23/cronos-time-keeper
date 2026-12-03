package ui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// locate is the column and line of the first place on screen that shows
// text, failing the test when none does.
func (u *tui) locate(text string) (x, y int) {
	u.t.Helper()
	for y, line := range strings.Split(u.screen(), "\n") {
		if i := strings.Index(line, text); i >= 0 {
			return ansi.StringWidth(line[:i]), y
		}
	}
	u.t.Fatalf("screen does not show %q:\n%s", text, u.screen())
	return 0, 0
}

// click clicks the left button on the first place on screen showing text.
func (u *tui) click(text string) *tui {
	u.t.Helper()
	x, y := u.locate(text)
	u.m, u.cmd = u.m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	return u
}

// wheel turns the wheel n notches, down or, for a negative n, up, with the
// pointer over the first place on screen showing text.
func (u *tui) wheel(text string, n int) *tui {
	u.t.Helper()
	x, y := u.locate(text)
	button := tea.MouseWheelDown
	if n < 0 {
		button, n = tea.MouseWheelUp, -n
	}
	for range n {
		u.m, u.cmd = u.m.Update(tea.MouseWheelMsg{X: x, Y: y, Button: button})
	}
	return u
}

func TestTheTUITurnsOnTheMouse(t *testing.T) {
	u := start(t, newService(t))

	if got := u.m.View().MouseMode; got != tea.MouseModeCellMotion {
		t.Errorf("MouseMode = %v, want MouseModeCellMotion", got)
	}
}

func TestClickingAPaneFocusesIt(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.click("[2] Projects")
	u.assertFocus("Projects")
	u.click("No Entries yet. Press s to start a Timer")
	u.assertFocus("Entries")
	u.click("[1] Clients")
	u.assertFocus("Clients")
}

func TestClickingDetailKeepsFocus(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).press("2")

	u.click("Detail")

	u.assertFocus("Projects")
}

func TestClickingARowMovesTheCursorToIt(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.click("Globex")

	u.assertRow("▌ Globex")
	u.assertShows("4 of 4")
	u.assertFocus("Clients")
}

func TestClickingARowInAnotherPaneFocusesItAndMovesTheCursor(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.click("Portal")

	u.assertFocus("Projects")
	u.assertRow("▌ Portal")
	u.assertShows("1 of 4", "3 of 4")
}

func TestClickingTheRuleOrBelowTheRowsKeepsTheCursor(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).press("2", "j")

	x, y := u.locate("│ ───")
	u.m, u.cmd = u.m.Update(tea.MouseClickMsg{X: x + 4, Y: y, Button: tea.MouseLeft})
	u.assertShows("1 of 4")
	u.assertFocus("Clients")

	u.press("2")
	_, y = u.locate("▌ Portal")
	// The blank line between Portal's card and Blog's, and one below Blog.
	for _, below := range []int{2, 6} {
		u.m, u.cmd = u.m.Update(tea.MouseClickMsg{X: 3, Y: y + below, Button: tea.MouseLeft})
		u.assertShows("3 of 4")
		u.assertFocus("Projects")
	}
}

func TestClickingARowOfAScrolledListMovesTheCursorToThatRow(t *testing.T) {
	u := start(t, thirtyClients(t)).press("G")

	u.click("Client 28")

	u.assertRow("▌ Client 28")
	u.assertShows("30 of 32")
}

func TestTheWheelScrollsTheListUnderThePointerWithoutFocusingIt(t *testing.T) {
	u := start(t, thirtyClients(t))

	// A notch scrolls a card.
	u.wheel("Project 01", 2)

	u.assertFocus("Clients")
	u.assertShows("1 of 32")
	u.assertHides("Project 01 ")
	u.assertShows("Project 06", "3 of 31")
}

func TestTheWheelMovesTheCursorOnlyWhenItWouldLeaveTheView(t *testing.T) {
	u := start(t, thirtyClients(t)).press("j", "j", "j", "j", "j", "j")
	u.assertShows("7 of 32", "Client 01")

	u.wheel("Client 05", 1)
	u.assertShows("7 of 32")
	u.assertHides("Client 01 ")

	u.wheel("Client 05", -1)
	u.assertShows("7 of 32", "Client 01")
}

func TestTheWheelStopsAtTheEndsOfTheList(t *testing.T) {
	u := start(t, thirtyClients(t))

	u.wheel("Client 01", -3)
	u.assertShows("1 of 32", "All")

	u.wheel("Client 01", 40)
	u.assertShows("Client 30")
	u.wheel("Client 30", 5)
	u.assertShows("Client 30")
}

func TestClickingACollapsedPaneExpandsAndFocusesIt(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).resize(80, 30)

	u.click("[2] Projects")

	u.assertFocus("Projects")
	u.assertShows("Portal")
}

func TestClicksLandOnTheOnlyPaneShownInANarrowTerminal(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).resize(50, 30).press("2")

	u.click("Portal")

	u.assertFocus("Projects")
	u.assertRow("▌ Portal")
}

func TestTheMouseDoesNothingWhileKeysAreText(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("n")
	u.click("Name")
	u.assertShows("INSERT")
	u.press("esc", "/")
	u.click("[2] Projects")
	u.assertShows("FILTER")
	u.press("esc", ":")
	u.click("[2] Projects")
	u.assertShows("COMMAND")
	u.press("esc")
	u.assertFocus("Clients")
}

func TestTheMouseDoesNothingUnderAPopup(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).press("?")

	u.click("[2] Projects")

	u.assertShows("Clients keys")
	u.press("esc")
	u.assertFocus("Clients")
}

func TestInVisualModeClicksMoveTheCursorButNotFocus(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).press("j", "j", "V")

	u.click("Portal")
	u.assertShows("VISUAL (1)", "3 of 4")
	u.click("Globex")

	u.assertShows("VISUAL (2)", "4 of 4")
	u.assertMarked("Acme", "Globex")
}

func TestClickingARowBelowTheSearchLineMovesTheCursorToIt(t *testing.T) {
	u := start(t, thirtyClients(t))

	u.press("/").typeText("Client 1").press("enter")
	u.click("Client 11")
	u.assertRow("▌ Client 11")
	u.assertFocus("Clients")

	u.press("2", "/").typeText("Project 2").press("enter")
	u.click("Project 21")
	u.assertRow("▌ Project 21")
	u.assertFocus("Projects")
}

func TestTheWheelScrollsClientsWhileAnotherPaneHasFocus(t *testing.T) {
	u := start(t, thirtyClients(t)).press("2")

	u.wheel("Client 01", 3)

	u.assertFocus("Projects")
	u.assertHides("Client 01 ")
	u.assertShows("▌ Client 02", "4 of 32", "2 of 31")
}

func TestTheWheelOverACollapsedPaneDoesNothing(t *testing.T) {
	u := start(t, thirtyClients(t)).resize(80, 30).press("2")

	u.wheel("[1] Clients", 3)

	u.assertFocus("Projects")
	u.press("1")
	u.assertShows("Client 01", "1 of 32")
}

func TestClickingAPaneTitleFocusesItInEveryTier(t *testing.T) {
	panes := []struct{ key, title, name string }{
		{"1", "[1] Clients", "Clients"},
		{"2", "[2] Projects", "Projects"},
		{"3", "[3] Entries", "Entries"},
	}
	for _, width := range []int{120, 80, 50} {
		t.Run(fmt.Sprintf("%d columns", width), func(t *testing.T) {
			clicked := map[string]bool{}
			for _, from := range panes {
				for _, to := range panes {
					u := start(t, twoClientsAndPersonal(t)).resize(width, 30).press(from.key)
					if !strings.Contains(u.screen(), to.title) {
						continue
					}
					u.click(to.title)
					u.assertFocus(to.name)
					clicked[to.name] = true
				}
			}
			for _, p := range panes {
				if !clicked[p.name] {
					t.Errorf("%s was never shown to click", p.name)
				}
			}
		})
	}
}

func TestClicksDoNothingInATooSmallTerminal(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).press("2").resize(30, 8)

	for y := range 8 {
		for x := range 30 {
			u.m, u.cmd = u.m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		}
	}

	u.resize(120, 40)
	u.assertFocus("Projects")
	u.assertShows("2 of 4")
}
