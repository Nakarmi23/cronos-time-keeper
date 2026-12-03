package ui_test

import (
	"context"
	"errors"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// threeClients is a service with the Clients Acme, Globex and Initech.
func threeClients(t *testing.T) *service.Service {
	t.Helper()
	svc := newService(t)
	for _, name := range []string{"Acme", "Globex", "Initech"} {
		mustCreateClient(t, svc, service.NewClient{Name: name, Currency: "USD"})
	}
	return svc
}

// marked is whether a row naming name is drawn as selected, with + before
// it.
func (u *tui) marked(name string) bool {
	return strings.Contains(u.screen(), "+"+name)
}

func (u *tui) assertMarked(names ...string) {
	u.t.Helper()
	for _, n := range names {
		if !u.marked(n) {
			u.t.Errorf("row %q is not selected:\n%s", n, u.screen())
		}
	}
}

func (u *tui) assertUnmarked(names ...string) {
	u.t.Helper()
	for _, n := range names {
		if u.marked(n) {
			u.t.Errorf("row %q is selected but should not be:\n%s", n, u.screen())
		}
	}
}

func TestVStartsARangeThatFollowsTheCursor(t *testing.T) {
	u := startOnFirstClient(t, threeClients(t))

	u.press("V")
	u.assertHintBar("VISUAL (1)")
	u.assertHintBarHides("NORMAL")
	u.assertMarked("Acme")
	u.assertUnmarked("Globex", "Initech")

	u.press("j", "j")
	u.assertHintBar("VISUAL (3)")
	u.assertMarked("Acme", "Globex", "Initech")

	u.press("k")
	u.assertHintBar("VISUAL (2)")
	u.assertUnmarked("Initech")

	// The pinned rows are never selected.
	u.press("k", "k", "k")
	u.assertHintBar("VISUAL (1)")
	u.assertUnmarked("All", "Personal")
}

func TestVisualModeStartsOnlyOnARowThatCanBeSelected(t *testing.T) {
	u := start(t, threeClients(t))

	u.press("V", " ")
	u.assertHintBar("NORMAL")

	u.press("2", "V")
	u.assertHintBar("NORMAL")
}

func TestSpaceTogglesTheCurrentRow(t *testing.T) {
	u := startOnFirstClient(t, threeClients(t))

	u.press(" ")
	u.assertHintBar("VISUAL (1)")
	u.press("j", "j", " ")
	u.assertHintBar("VISUAL (2)")
	u.assertMarked("Acme", "Initech")
	u.assertUnmarked("Globex")

	// Toggling a row in a range ends the range, keeping the rest of it.
	u.press("k", "V", "j", " ")
	u.assertHintBar("VISUAL (2)")
	u.assertMarked("Acme", "Globex")
	u.assertUnmarked("Initech")
	u.press("k")
	u.assertHintBar("VISUAL (2)")

	u.press(" ")
	u.assertHintBar("VISUAL (1)")
	u.assertUnmarked("Globex")
}

func TestSelectedRowsLookDifferentFromTheCursorRow(t *testing.T) {
	u := startOnFirstClient(t, threeClients(t))

	u.press("V", "j")
	u.assertShows("+Acme", "▌+Globex", "  Initech")
}

func TestEscClearsTheSelectionBeforeTheSearch(t *testing.T) {
	u := start(t, threeClients(t))

	u.press("/").typeText("c").press("enter", "V", "j")
	u.assertHintBar("VISUAL (2)")
	u.assertMarked("Acme", "Initech")

	u.press("esc")
	u.assertHintBar("NORMAL")
	u.assertUnmarked("Acme", "Initech")
	u.assertShows("/c")

	u.press("esc")
	u.assertHides("/c")
	if u.quit() {
		t.Error("esc quit the TUI")
	}
}

func TestQuestionMarkInVisualModeListsItsKeys(t *testing.T) {
	u := startOnFirstClient(t, threeClients(t))

	u.press("V")
	u.assertHintBar("a archive", "d delete", "? help")
	u.press("?")
	u.assertHelpLists("V select range", "space select", "a archive", "r restore", "d delete", "esc clear selection")
	u.press("esc")
	u.assertHintBar("VISUAL (1)")

	// q doesn't quit in visual mode.
	if u.press("q"); u.quit() {
		t.Error("q in visual mode quit the TUI")
	}
}

func TestBulkArchiveAndRestoreClients(t *testing.T) {
	svc := threeClients(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: mustClient(t, svc, "acme").ID})
	u := startOnFirstClient(t, svc)

	u.press("V", "j", "a")
	for _, ref := range []string{"acme", "globex"} {
		if !u.client(ref).Archived() {
			t.Errorf("%s was not archived", ref)
		}
	}
	if u.client("initech").Archived() {
		t.Error("initech was archived but was not selected")
	}
	u.assertShows("✓ Archived 2 clients and 1 of their projects.")
	u.assertHintBar("NORMAL")

	u.press(".", "g", "g", "j", "j", "V", "G", "r")
	for _, ref := range []string{"acme", "globex", "initech"} {
		if u.client(ref).Archived() {
			t.Errorf("%s is still archived", ref)
		}
	}
	// Initech was not archived, so is logged in a warning, with no alert.
	u.assertShows("✓ Restored 2 clients and 1 of their projects.")
	u.assertShows(`! Client "Initech" is not archived.`)
	u.assertHides("Warning")
}

func TestBulkDeleteAsksOnceAndListsWhatWasBlocked(t *testing.T) {
	svc := threeClients(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: mustClient(t, svc, "globex").ID})
	u := startOnFirstClient(t, svc)

	u.press("V", "G", "d")
	u.assertShows("Delete 3 clients permanently?", "Delete (y)")

	u.press("n")
	u.assertShows("✓ Nothing was deleted.")
	u.assertHintBar("VISUAL (3)")
	mustClient(t, svc, "acme")

	u.press("d", "y")
	for _, ref := range []string{"acme", "initech"} {
		if _, err := svc.ResolveClient(context.Background(), ref); !errors.Is(err, service.ErrNotFound) {
			t.Errorf("%s still there after the bulk delete: %v", ref, err)
		}
	}
	mustClient(t, svc, "globex")
	u.assertShows("✓ Deleted 2 clients.")
	u.assertShows(`! Can't delete client "Globex"`, "has 1 project")
	u.assertHides("Warning")
	u.assertHintBar("NORMAL")
}

func TestBulkActionsOnProjects(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Portal", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	u := start(t, svc).press("2")

	u.press("V", "G", "a")
	u.assertShows("✓ Archived 3 projects.")
	for _, ref := range []string{"blog", "portal", "site"} {
		if !u.project(ref).Archived() {
			t.Errorf("%s was not archived", ref)
		}
	}

	// A Project of an archived Client can't be restored.
	if _, _, _, err := svc.ArchiveClient(context.Background(), acme.ID); err != nil {
		t.Fatal(err)
	}
	u.press(".", "j", "V", "G", "r") // off No Project, where the cursor stayed
	u.assertShows("✓ Restored 1 project.")
	u.assertShows(`! Can't restore project "Portal"`, `! Can't restore project "Site"`)
	u.assertHides("Warnings")
	if u.project("blog").Archived() {
		t.Error("blog is still archived")
	}

	u.press("g", "g", "j", "V", "G", "d", "y")
	u.assertShows("✓ Deleted 3 projects.")
	listed := strings.Join(u.paneLines("[2] Projects"), "\n")
	for _, name := range []string{"Blog", "Portal", "Site"} {
		if strings.Contains(listed, name) {
			t.Errorf("Projects still lists %s:\n%s", name, listed)
		}
	}
}

// assertNarrowMark checks that, in the pane whose title starts with title,
// the row named name, and no other, has the mark of the row narrowed to,
// or that no row has it when name is "".
func (u *tui) assertNarrowMark(title, name string) {
	u.t.Helper()
	var got []string
	for _, l := range u.paneLines(title) {
		if i := strings.Index(l, narrowedToMark); i >= 0 {
			got = append(got, strings.TrimSpace(strings.TrimPrefix(l[i+len(narrowedToMark):], archivedMarkText)))
		}
	}
	switch {
	case name == "" && len(got) > 0:
		u.t.Errorf("%s marks %q, want no mark:\n%s", title, got, u.screen())
	case name != "" && (len(got) != 1 || !strings.HasPrefix(got[0], name)):
		u.t.Errorf("%s marks %q, want %q:\n%s", title, got, name, u.screen())
	}
}

// archivedMarkText is set before an archived row's name.
const archivedMarkText = "◌ "

func TestClientsMarksTheRowProjectsIsNarrowedTo(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	u.assertNarrowMark("[1] Clients", "All")

	u.press("j", "j", "enter")
	u.assertNarrowMark("[1] Clients", "Acme")

	// Moving the cursor and focus leaves the mark on Acme.
	u.press("j", "2")
	u.assertNarrowMark("[1] Clients", "Acme")

	u.press("1", "k", "k", "enter")
	u.assertNarrowMark("[1] Clients", "Personal")

	u.press("g", "g", "enter")
	u.assertNarrowMark("[1] Clients", "All")

	u.press("j", "j", "j", "enter", "X")
	u.assertNarrowMark("[1] Clients", "All")
}

// narrowedToMark is set in the gutter beside the row a neighbouring pane
// is narrowed to.
const narrowedToMark = "▸"

func TestProjectsMarksTheRowEntriesIsNarrowedTo(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t))
	u.assertNarrowMark("[2] Projects", "")

	u.press("j", "j", "enter")
	u.assertNarrowMark("[2] Projects", "")

	u.press("2", "enter")
	u.assertNarrowMark("[2] Projects", "Site")
	u.assertNarrowMark("[1] Clients", "Acme")

	// Widening Entries to Acme, then to nothing, leaves Projects narrowed
	// to Acme and Entries to no Project.
	u.press("3", "x")
	u.assertNarrowMark("[2] Projects", "")
	u.press("x")
	u.assertNarrowMark("[1] Clients", "Acme")
	u.assertNarrowMark("[2] Projects", "")

	u.press("X", "2", "g", "g", "enter")
	u.assertNarrowMark("[2] Projects", "No Project")
	u.assertNarrowMark("[1] Clients", "All")

	u.press("j", "enter")
	u.assertNarrowMark("[2] Projects", "Site")
	u.press("X")
	u.assertNarrowMark("[2] Projects", "")
}

// cellStyle is how a cell on screen is drawn: its foreground colour as an
// SGR parameter, such as "35", or "" for the terminal's own, whether it is
// bold, and whether it is filled with a background colour.
type cellStyle struct {
	fg   string
	bold bool
	fill bool
}

// styleOf is how the first cell of the first occurrence of text on screen
// is drawn, from the styles set before it on its line, failing the test
// when text isn't on screen.
func (u *tui) styleOf(text string) cellStyle {
	u.t.Helper()
	for _, raw := range strings.Split(u.m.View().Content, "\n") {
		if i := strings.Index(raw, text); i >= 0 {
			return styleAt(raw[:i])
		}
	}
	u.t.Fatalf("no %q on screen:\n%s", text, u.screen())
	return cellStyle{}
}

// styleAt is how the cell after before, the start of a line on screen, is
// drawn, from the styles set in it.
func styleAt(before string) cellStyle {
	var s cellStyle
	for _, m := range sgrParams.FindAllStringSubmatch(before, -1) {
		params := strings.Split(m[1], ";")
		for j := 0; j < len(params); j++ {
			switch p := params[j]; {
			case p == "" || p == "0":
				s = cellStyle{}
			case p == "1":
				s.bold = true
			case p == "22":
				s.bold = false
			case p == "39":
				s.fg = ""
			case p == "49":
				s.fill = false
			case p == "38" || p == "48":
				// An extended colour: 5;n or 2;r;g;b.
				n := 2
				if j+1 < len(params) && params[j+1] == "2" {
					n = 4
				}
				if p == "38" {
					s.fg = strings.Join(params[j:min(j+n+1, len(params))], ";")
				} else {
					s.fill = true
				}
				j += n
			case len(p) == 2 && (p[0] == '3' || p[0] == '9'):
				s.fg = p
			case len(p) == 2 && p[0] == '4', len(p) == 3 && p[:2] == "10":
				s.fill = true
			}
		}
	}
	return s
}

// cursorOn is how the cursor's bar and the name after it are drawn, on
// the row of a list, or the first line of an Entries card, starting with
// name, failing the test when the cursor isn't on such a row.
func (u *tui) cursorOn(name string) (bar, text cellStyle) {
	u.t.Helper()
	for _, raw := range strings.Split(u.m.View().Content, "\n") {
		plain := ansi.Strip(raw)
		for _, gutter := range []string{"▌ ", "▌" + narrowedToMark} {
			if !strings.Contains(plain, gutter+name) {
				continue
			}
			b := strings.Index(raw, "▌")
			n := b + strings.Index(raw[b:], name)
			return styleAt(raw[:b]), styleAt(raw[:n])
		}
	}
	u.t.Fatalf("no cursor on %q:\n%s", name, u.screen())
	return cellStyle{}, cellStyle{}
}

// paintBackground tells the TUI the terminal's background, as the
// terminal answers its request for it, so the cursor's row is filled.
func (u *tui) paintBackground() *tui {
	u.m, u.cmd = u.m.Update(tea.BackgroundColorMsg{Color: color.Black})
	return u
}

// assertCursorFocused checks the cursor on the row starting with name is
// drawn as the focused pane's: an accent bar, and bold accent text,
// filled.
func (u *tui) assertCursorFocused(name string) {
	u.t.Helper()
	bar, text := u.cursorOn(name)
	if bar.fg != accentSGR || text.fg != accentSGR || !text.bold || !text.fill {
		u.t.Errorf("cursor on %q drawn with bar %+v and text %+v, want accent, bold and filled:\n%s", name, bar, text, u.screen())
	}
}

// assertCursorDimmed checks the cursor on the row starting with name is
// drawn as an unfocused pane's: a dim bar, and text neither bold, in the
// accent colour, nor filled.
func (u *tui) assertCursorDimmed(name string) {
	u.t.Helper()
	bar, text := u.cursorOn(name)
	if bar.fg != dimSGR || bar.bold || text.fg == accentSGR || text.bold || text.fill {
		u.t.Errorf("cursor on %q drawn with bar %+v and text %+v, want a dim bar and plain text:\n%s", name, bar, text, u.screen())
	}
}

// dimSGR is the SGR colour parameter of the dim colour, bright black.
const dimSGR = "90"

func TestOnlyTheFocusedPaneDrawsItsCursorInTheAccentColour(t *testing.T) {
	u := start(t, twoClientsAndPersonal(t)).paintBackground()

	u.press("j", "j", "j")
	u.assertCursorFocused("Globex")

	u.press("2", "j")
	u.assertCursorDimmed("Globex")
	u.assertCursorFocused("Portal")

	// Coming back resumes where the cursor was.
	u.press("1")
	u.assertCursorFocused("Globex")
	u.assertCursorDimmed("Portal")

	// The row narrowed to keeps its accent mark under a dimmed cursor.
	u.press("enter", "2")
	u.assertCursorDimmed("Globex")
	if s := u.styleOf(narrowedToMark); s.fg != accentSGR {
		t.Errorf("mark under a dimmed cursor drawn in %+v, want the accent colour", s)
	}
}

func TestTheNarrowMarkSitsInTheGutterInTheAccentColour(t *testing.T) {
	svc := twoClientsAndPersonal(t)
	old := mustCreateClient(t, svc, service.NewClient{Name: "Oldco", Currency: "USD"})
	if _, _, _, err := svc.ArchiveClient(context.Background(), old.ID); err != nil {
		t.Fatal(err)
	}
	u := start(t, svc)

	u.press("j", "j", "enter", "j")
	u.assertShows("│  ▸Acme ")
	if s := u.styleOf(narrowedToMark); s.fg != accentSGR {
		t.Errorf("mark beside Acme drawn in %+v, want the accent colour", s)
	}

	// It stays in the accent colour under the cursor.
	u.press("k")
	u.assertShows("│ ▌▸Acme ")
	if s := u.styleOf(narrowedToMark); s.fg != accentSGR {
		t.Errorf("mark under the cursor drawn in %+v, want the accent colour", s)
	}

	// A row picked in visual mode shows its + instead.
	u.press("V")
	u.assertMarked("Acme")
	u.assertNarrowMark("[1] Clients", "")
	u.press("esc")

	// It goes before an archived row's ◌.
	u.press(".", "G", "enter")
	u.assertShows("▸◌ Oldco")
	u.assertNarrowMark("[1] Clients", "Oldco")
	u.press(".")
	u.assertNarrowMark("[1] Clients", "")

	// A search that hides the row hides the mark.
	u.press("g", "g", "j", "j", "enter", "/")
	u.typeText("glo").press("enter")
	u.assertNarrowMark("[1] Clients", "")
	u.press("esc")
	u.assertNarrowMark("[1] Clients", "Acme")
}
