package ui_test

import (
	"regexp"
	"strings"
	"testing"
)

// hintBar is the bottom line of the screen.
func (u *tui) hintBar() string {
	lines := strings.Split(u.screen(), "\n")
	return lines[len(lines)-1]
}

func (u *tui) assertHintBar(want ...string) {
	u.t.Helper()
	bar := u.hintBar()
	for _, w := range want {
		if !strings.Contains(bar, w) {
			u.t.Errorf("hint bar %q does not show %q", bar, w)
		}
	}
}

func (u *tui) assertHintBarHides(unwanted ...string) {
	u.t.Helper()
	bar := u.hintBar()
	for _, w := range unwanted {
		if strings.Contains(bar, w) {
			u.t.Errorf("hint bar %q shows %q but should not", bar, w)
		}
	}
}

// assertHelpLists checks that the help popup lists each key with its
// action, given as "key action" pairs, as aligned columns.
func (u *tui) assertHelpLists(pairs ...string) {
	u.t.Helper()
	s := u.screen()
	for _, p := range pairs {
		k, action, _ := strings.Cut(p, " ")
		if !regexp.MustCompile(`│\s+` + regexp.QuoteMeta(k) + `\s+` + regexp.QuoteMeta(action) + `\s+│`).MatchString(s) {
			u.t.Errorf("help popup does not list %q:\n%s", p, s)
		}
	}
}

func TestHintBarIsOneLineOfModeKeysAndHelp(t *testing.T) {
	for _, width := range []int{120, 50} {
		u := start(t, newService(t)).resize(width, 40)

		lines := strings.Split(u.screen(), "\n")
		if above := lines[len(lines)-2]; !strings.Contains(above, "╰") {
			t.Errorf("width %d: hint bar is not one line; above it is %q", width, above)
		}
		u.assertHintBar("NORMAL", "? help")
		if !strings.HasSuffix(strings.TrimSpace(u.hintBar()), "? help") {
			t.Errorf("width %d: hint bar %q does not end with ? help", width, u.hintBar())
		}
	}

	u := start(t, newService(t))
	u.assertHintBar("enter narrow projects", "n add", "e edit", "/ search")
	u.assertHintBarHides("a archive", "q quit", "gg/G")
}

func TestModeTagFollowsWhatKeysDo(t *testing.T) {
	u := startOnFirstClient(t, twoClientsAndPersonal(t))

	u.assertHintBar("NORMAL")
	u.press("/")
	u.assertHintBar("FILTER", "enter done", "esc clear search")
	u.assertHintBarHides("NORMAL", "? help")
	u.press("enter")
	u.assertHintBar("NORMAL")
	u.press("n")
	u.assertHintBar("INSERT", "enter save", "esc cancel")
	u.press("esc")
	u.assertHintBar("NORMAL")
	u.press("2", "e")
	u.assertHintBar("INSERT")
	u.press("esc", "3")
	u.assertHintBar("NORMAL", "? help")

	// A confirmation dialog takes keys of its own and has no mode.
	u.press("1", "d")
	u.assertHintBar("y delete")
	u.assertHintBarHides("NORMAL", "FILTER", "INSERT")
}

func TestQuestionMarkShowsEveryKeyForTheFocusedPane(t *testing.T) {
	u := start(t, newService(t))

	u.press("?")
	u.assertShows("Clients keys")
	u.assertHelpLists("a archive", "r restore", "d delete", ". show archived",
		"gg/G top/bottom", "ctrl+d/u half page", "1-4 focus pane", "tab projects", "q quit")
	u.assertHintBar("esc close")

	// The popup takes every key, so they don't act behind it.
	u.press("n", "2")
	u.assertHides("Add client", "Projects keys")
	u.assertShows("Clients keys")

	u.press("?")
	u.assertHides("Clients keys")
	u.assertHintBar("NORMAL")

	u.press("2", "?")
	u.assertShows("Projects keys")
	u.assertHelpLists("enter narrow entries", "tab entries")
	u.press("esc")
	u.assertHides("Projects keys")

	u.press("3", "?")
	u.assertShows("Entries keys")
	u.assertHelpLists("tab messages")
	u.press("esc")

	u.press("4", "?")
	u.assertShows("Messages keys")
	u.assertHelpLists("↑/k up", "gg/G top/bottom", "ctrl+d/u half page", "ctrl+f/b page", "1-4 focus pane", "tab clients")
}

func TestEscPeelsOneLayerAtATimeAndNeverQuits(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))

	u.press("/").typeText("glo").press("enter", "?")
	u.assertShows("Clients keys", "/glo")

	u.press("esc")
	u.assertHides("Clients keys")
	u.assertShows("/glo")

	u.press("esc")
	u.assertHides("/glo")
	u.assertShows("Acme", "Globex")

	u.press("esc")
	if u.quit() {
		t.Error("esc with nothing left to close quit the TUI")
	}

	u.press("/").typeText("glo").press("esc")
	u.assertHides("/glo")
	u.assertHintBar("NORMAL")
	if u.quit() {
		t.Error("esc while typing a search quit the TUI")
	}
}

func TestQQuitsOnlyInNormalMode(t *testing.T) {
	notQuitting := map[string][]string{
		"typing a search": {"/", "q"},
		"in a form":       {"n", "q"},
		"in the help":     {"?", "q"},
	}
	for name, keys := range notQuitting {
		if u := start(t, newService(t)).press(keys...); u.quit() {
			t.Errorf("q %s quit the TUI", name)
		}
		if u := start(t, newService(t)).press(keys...).press("ctrl+c"); !u.quit() {
			t.Errorf("ctrl+c %s did not quit", name)
		}
	}

	u := start(t, newService(t)).press("/").typeText("q")
	u.assertShows("/q")
}
