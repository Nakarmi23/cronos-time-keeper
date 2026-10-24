package ui_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
)

// tui is the TUI running in-process against a temp database, driven by key
// presses the way a person would.
type tui struct {
	t   *testing.T
	svc *service.Service
	m   tea.Model
	cmd tea.Cmd // the command returned by the last update
}

func newService(t *testing.T) *service.Service {
	t.Helper()
	svc, err := service.Open(filepath.Join(t.TempDir(), "cronos.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { svc.Close() })
	return svc
}

// start opens the TUI over svc, configured with EUR as default_currency.
func start(t *testing.T, svc *service.Service) *tui {
	t.Helper()
	m, _ := ui.New(svc, config.Config{DefaultCurrency: "EUR"}).Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return &tui{t: t, svc: svc, m: m}
}

// startOnFirstClient is start with the cursor moved off All and Personal,
// where Clients starts, onto the first Client.
func startOnFirstClient(t *testing.T, svc *service.Service) *tui {
	t.Helper()
	return start(t, svc).press("j", "j")
}

func mustCreateClient(t *testing.T, svc *service.Service, in service.NewClient) service.Client {
	t.Helper()
	c, err := svc.CreateClient(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateClient(%+v): %v", in, err)
	}
	return c
}

func mustCreateProject(t *testing.T, svc *service.Service, in service.NewProject) service.Project {
	t.Helper()
	p, err := svc.CreateProject(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateProject(%+v): %v", in, err)
	}
	return p
}

var specialKeys = map[string]tea.Key{
	"enter":     {Code: tea.KeyEnter},
	"tab":       {Code: tea.KeyTab},
	"shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
	"esc":       {Code: tea.KeyEscape},
	"up":        {Code: tea.KeyUp},
	"down":      {Code: tea.KeyDown},
	"backspace": {Code: tea.KeyBackspace},
	"ctrl+c":    {Code: 'c', Mod: tea.ModCtrl},
	"ctrl+u":    {Code: 'u', Mod: tea.ModCtrl},
	"ctrl+d":    {Code: 'd', Mod: tea.ModCtrl},
	"ctrl+f":    {Code: 'f', Mod: tea.ModCtrl},
	"ctrl+b":    {Code: 'b', Mod: tea.ModCtrl},
	"left":      {Code: tea.KeyLeft},
	"right":     {Code: tea.KeyRight},
	" ":         {Code: tea.KeySpace, Text: " "},
}

// press sends each key, named as in specialKeys or as a single character.
func (u *tui) press(keys ...string) *tui {
	u.t.Helper()
	for _, k := range keys {
		key, ok := specialKeys[k]
		if !ok {
			r := []rune(k)
			if len(r) != 1 {
				u.t.Fatalf("press: unknown key %q", k)
			}
			key = tea.Key{Code: r[0], Text: k}
		}
		u.m, u.cmd = u.m.Update(tea.KeyPressMsg(key))
	}
	return u
}

// typeText types s one character at a time.
func (u *tui) typeText(s string) *tui {
	u.t.Helper()
	for _, r := range s {
		u.press(string(r))
	}
	return u
}

// clearField empties the focused form field.
func (u *tui) clearField() *tui {
	u.t.Helper()
	return u.press("ctrl+u")
}

// screen is the rendered view as plain text.
func (u *tui) screen() string {
	return ansi.Strip(u.m.View().Content)
}

// assertShows checks that the screen shows each of want, either as it is
// drawn or in a pane's text with its wrapping undone.
func (u *tui) assertShows(want ...string) {
	u.t.Helper()
	s := u.screen()
	panes := paneTexts(s)
	for _, w := range want {
		if !strings.Contains(s, w) && !strings.Contains(panes, w) {
			u.t.Errorf("screen does not show %q:\n%s", w, s)
		}
	}
}

// paneTexts is the text inside each pane's box on screen, one pane per
// line, with the lines that wrapped joined back up.
func paneTexts(screen string) string {
	var grid [][]rune
	for _, line := range strings.Split(screen, "\n") {
		grid = append(grid, []rune(line))
	}
	var panes []string
	for row, line := range grid {
		for left, r := range line {
			if r != '╭' {
				continue
			}
			right := left + 1
			for right < len(line) && line[right] != '╮' {
				right++
			}
			text := ""
			for _, inner := range grid[row+1:] {
				if right >= len(inner) || inner[left] == '╰' {
					break
				}
				part := strings.TrimSpace(string(inner[left+1 : right]))
				switch {
				case part == "":
				case text == "" || strings.HasSuffix(text, "-"):
					text += part
				default:
					text += " " + part
				}
			}
			panes = append(panes, text)
		}
	}
	return strings.Join(panes, "\n")
}

func (u *tui) assertHides(unwanted ...string) {
	u.t.Helper()
	s := u.screen()
	for _, w := range unwanted {
		if strings.Contains(s, w) {
			u.t.Errorf("screen shows %q but should not:\n%s", w, s)
		}
	}
}

func (u *tui) client(ref string) service.Client {
	u.t.Helper()
	c, err := u.svc.ResolveClient(context.Background(), ref)
	if err != nil {
		u.t.Fatalf("ResolveClient(%q): %v", ref, err)
	}
	return c
}

func (u *tui) quit() bool {
	if u.cmd == nil {
		return false
	}
	_, ok := u.cmd().(tea.QuitMsg)
	return ok
}

func TestListShowsActiveClientsWithTheirCurrency(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme Corp", Currency: "USD"})
	mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "JPY"})
	old := mustCreateClient(t, svc, service.NewClient{Name: "Initech", Currency: "USD"})
	if _, _, err := svc.ArchiveClient(context.Background(), old.ID); err != nil {
		t.Fatal(err)
	}

	u := start(t, svc)

	u.assertRow("Acme Corp", "USD")
	u.assertRow("Globex", "JPY")
	u.assertHides("Initech")
}

func TestQuitKeys(t *testing.T) {
	if u := start(t, newService(t)).press("q"); !u.quit() {
		t.Error("q did not quit")
	}
	if u := start(t, newService(t)).press("ctrl+c"); !u.quit() {
		t.Error("ctrl+c did not quit")
	}
}

func TestHelpLineWrapsInsteadOfCuttingKeysOff(t *testing.T) {
	u := start(t, newService(t))

	u.m, _ = u.m.Update(tea.WindowSizeMsg{Width: 50, Height: 40})

	u.assertShows("↑/k up", "v show archived", "q quit")
	lines := strings.Split(u.screen(), "\n")
	for i := len(lines) - 1; i >= 0 && !strings.Contains(lines[i], "╰"); i-- {
		if strings.Contains(lines[i], "…") {
			t.Errorf("help line cut off: %q", lines[i])
		}
	}
}

func TestAddClientPrefillsSlugAndCurrency(t *testing.T) {
	u := start(t, newService(t))

	u.press("n").typeText("Acme Corp")

	u.assertShows("Add client", "acme-corp", "EUR")
	if u.quit() {
		t.Error("typing q in the form quit the TUI")
	}
}

func TestAddClientSavesItWithTheGeneratedSlug(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme, Corp.", Currency: "USD"})
	u := start(t, svc)

	u.press("n").typeText("Acme Corp").
		press("tab", "tab", "tab").typeText("60.5").
		press("tab").typeText("Net 30").
		press("enter")

	c := u.client("Acme Corp")
	if c.Slug != "acme-corp-2" || c.Currency != "EUR" || c.DefaultRate.String() != "60.50" || c.Notes != "Net 30" {
		t.Errorf("client = %+v, want slug acme-corp-2, EUR, 60.50, notes Net 30", c)
	}
	u.assertShows(`Added client "Acme Corp"`, "acme-corp-2")
	u.assertHides("Add client")
}

func TestAddClientKeepsAChosenSlug(t *testing.T) {
	u := start(t, newService(t))

	u.press("n").typeText("Acme Corp").
		press("tab").clearField().typeText("ac").
		press("shift+tab").typeText(" Inc").
		press("enter")

	if c := u.client("Acme Corp Inc"); c.Slug != "ac" {
		t.Errorf("slug = %q, want ac", c.Slug)
	}
}

func TestAddClientShowsServiceErrorsInline(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := start(t, svc)

	u.press("n").typeText("acme").press("enter")
	u.assertShows("Add client", "name already in use")

	u.typeText(" Two").press("tab", "tab").clearField().typeText("XYZ").press("enter")
	u.assertShows("Add client", "invalid currency")
	u.assertHides("name already in use")

	u.press("esc")
	u.assertHides("Add client")
	if _, err := svc.ResolveClient(context.Background(), "acme two"); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("cancelled form saved a client: %v", err)
	}
}

func TestEditClientChangesOnlyWhatChanged(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	u := startOnFirstClient(t, svc)

	u.press("e")
	u.assertShows("Edit client", "acme", "USD", "60.00")
	u.typeText(" Inc").press("tab", "tab", "tab", "tab").typeText("Net 15").press("enter")

	c := u.client("acme")
	if c.Name != "Acme Inc" || c.Notes != "Net 15" || c.DefaultRate.String() != "60.00" {
		t.Errorf("client = %+v, want Acme Inc, notes Net 15, rate 60.00", c)
	}
	u.assertShows(`Updated client "Acme Inc"`)
}

func TestEditClientCurrencyChangeShowsWarningAfterSaving(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60.50"})
	u := startOnFirstClient(t, svc)

	u.press("e", "tab", "tab").clearField().typeText("JPY").press("enter")

	if c := u.client("acme"); c.DefaultRate.String() != "61" {
		t.Errorf("rate = %s, want 61", c.DefaultRate)
	}
	u.assertShows("Currency changed from USD to JPY")
	u.assertHides("Edit client")
}

func TestEditClientShowsServiceErrorsInline(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	u.press("e", "tab").clearField().typeText("Bad Slug").press("enter")

	u.assertShows("Edit client", "invalid slug")
}

func TestSearchFiltersTheList(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateClient(t, svc, service.NewClient{Name: "Globex", Slug: "gx", Currency: "USD"})
	u := start(t, svc)

	u.press("/").typeText("GX")
	u.assertShows("Globex")
	u.assertHides("Acme")

	u.press("enter", "e")
	u.assertShows(`Edit client "Globex"`)

	u.press("esc", "esc")
	u.assertShows("Acme", "Globex")
}

func TestArchivedToggleArchiveAndRestore(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	u.press("a")
	if !u.client("acme").Archived() {
		t.Fatal("a did not archive the client")
	}
	u.assertShows(`Archived client "Acme"`)
	u.assertHides("USD")

	u.press("v", "G")
	u.assertShows("Acme", "archived")

	u.press("r")
	if u.client("acme").Archived() {
		t.Fatal("r did not restore the client")
	}
	u.assertShows(`Restored client "Acme"`)

	u.press("v")
	u.assertShows("Acme")
}

func (u *tui) assertDeleted(ref string) {
	u.t.Helper()
	if _, err := u.svc.ResolveClient(context.Background(), ref); !errors.Is(err, service.ErrNotFound) {
		u.t.Errorf("client %q still there after confirming delete: %v", ref, err)
	}
}

func TestDeleteAsksInADialogWithCancelAndDeleteButtons(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	u.press("d")
	u.assertShows(`Delete client "Acme" permanently?`, "Cancel (n)", "Delete (y)", "←/h left", "→/l right", "enter press")

	u.press("enter")
	u.assertShows("Nothing was deleted")
	u.client("acme")

	u.press("d", "tab", "enter")
	u.assertDeleted("acme")
	u.assertShows(`Deleted client "Acme"`)
}

func TestDeleteDialogMovesBetweenButtons(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	u.press("d", "right", "left", "enter")
	u.client("acme")

	u.press("d", "l", "h", "l", " ")
	u.assertDeleted("acme")
}

func TestDeleteDialogShortcuts(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	for _, cancel := range []string{"n", "esc"} {
		u.press("d", "tab", cancel)
		u.assertShows("Nothing was deleted")
		u.client("acme")
	}

	u.press("d", "y")
	u.assertDeleted("acme")
}

func TestDeleteDialogIgnoresOtherKeys(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	u.press("d", "q", "e", "j")
	if u.quit() {
		t.Error("q in the delete dialog quit the TUI")
	}
	u.assertShows(`Delete client "Acme" permanently?`)
	u.assertHides("Edit client")
	u.client("acme")
}

func TestDeleteBlockedShowsWhy(t *testing.T) {
	svc := newService(t)
	c := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: c.ID})
	u := startOnFirstClient(t, svc)

	u.press("d", "y")

	u.client("acme")
	u.assertShows("has 1 project")
}
