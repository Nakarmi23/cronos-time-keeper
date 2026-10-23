package ui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// clientsMode is what the Clients tab is doing.
type clientsMode int

const (
	browsing clientsMode = iota
	searching
	editing
)

// noticeKind is how a notice reads: as news, a warning or an error.
type noticeKind int

const (
	noticeInfo noticeKind = iota
	noticeWarning
	noticeError
)

// notice is a line telling the user what their last action did.
type notice struct {
	text string
	kind noticeKind
}

// clientsTab lists Clients and adds, edits, archives, restores and deletes
// them through the service. Calls to the service are quick reads and writes
// of the local database, so they run inside Update.
type clientsTab struct {
	svc             *service.Service
	defaultCurrency string

	mode         clientsMode
	clients      []service.Client // as loaded, before the search
	showArchived bool
	search       textinput.Model
	cursor       int // index into visible()
	form         clientForm
	notices      []notice
	// asking is a question for the root model to put to the user. It is
	// answered with a message to Update.
	asking *confirmDialog
}

// deleteClientMsg answers the question whether to delete client.
type deleteClientMsg struct {
	client    service.Client
	confirmed bool
}

func newClientsTab(svc *service.Service, defaultCurrency string) clientsTab {
	search := textinput.New()
	search.Prompt = "/"
	search.Placeholder = "name or slug"
	t := clientsTab{svc: svc, defaultCurrency: defaultCurrency, search: search}
	t.reload(0)
	return t
}

// capturesKeys is whether keys go into a text field, so letters like q are
// text rather than commands.
func (t clientsTab) capturesKeys() bool {
	return t.mode == searching || t.mode == editing
}

// reload fetches the Clients again and keeps the one with id selected, if
// it is still listed.
func (t *clientsTab) reload(id int64) {
	clients, err := t.svc.ListClients(context.Background(), service.ClientFilter{IncludeArchived: t.showArchived})
	if err != nil {
		t.notices = append(t.notices, notice{err.Error(), noticeError})
		return
	}
	t.clients = clients
	for i, c := range t.visible() {
		if c.ID == id {
			t.cursor = i
			return
		}
	}
	t.cursor = min(t.cursor, max(len(t.visible())-1, 0))
}

// visible is the loaded Clients that match the search, by name or Slug,
// ignoring case.
func (t clientsTab) visible() []service.Client {
	query := strings.ToLower(strings.TrimSpace(t.search.Value()))
	if query == "" {
		return t.clients
	}
	var matches []service.Client
	for _, c := range t.clients {
		if strings.Contains(strings.ToLower(c.Name), query) || strings.Contains(c.Slug, query) {
			matches = append(matches, c)
		}
	}
	return matches
}

func (t clientsTab) selected() (service.Client, bool) {
	visible := t.visible()
	if len(visible) == 0 {
		return service.Client{}, false
	}
	return visible[t.cursor], true
}

func (t clientsTab) Update(msg tea.Msg) (clientsTab, tea.Cmd) {
	if msg, ok := msg.(deleteClientMsg); ok {
		t.delete(msg)
		return t, nil
	}
	switch t.mode {
	case searching:
		return t.updateSearch(msg)
	case editing:
		return t.updateForm(msg)
	}
	return t.updateBrowse(msg)
}

func (t clientsTab) updateBrowse(msg tea.Msg) (clientsTab, tea.Cmd) {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return t, nil
	}
	c, hasSelection := t.selected()
	switch {
	case key.Matches(press, keys.up):
		t.cursor = max(t.cursor-1, 0)
	case key.Matches(press, keys.down):
		t.cursor = min(t.cursor+1, max(len(t.visible())-1, 0))
	case key.Matches(press, keys.search):
		t.mode, t.notices = searching, nil
		return t, t.search.Focus()
	case key.Matches(press, keys.clearSearch):
		t.search.SetValue("")
		t.reload(c.ID)
	case key.Matches(press, keys.showArchived):
		t.showArchived = !t.showArchived
		t.notices = nil
		t.reload(c.ID)
	case key.Matches(press, keys.add):
		t.mode, t.notices = editing, nil
		t.form = newClientForm(nil, t.defaultCurrency)
	case key.Matches(press, keys.edit) && hasSelection:
		t.mode, t.notices = editing, nil
		t.form = newClientForm(&c, t.defaultCurrency)
	case key.Matches(press, keys.archive) && hasSelection:
		t.archive(c)
	case key.Matches(press, keys.restore) && hasSelection:
		t.restore(c)
	case key.Matches(press, keys.del) && hasSelection:
		t.notices = nil
		t.asking = &confirmDialog{
			question: fmt.Sprintf("Delete client %q permanently?", c.Name),
			action:   "delete",
			yes:      deleteClientMsg{client: c, confirmed: true},
			no:       deleteClientMsg{client: c},
		}
	}
	return t, nil
}

func (t clientsTab) updateSearch(msg tea.Msg) (clientsTab, tea.Cmd) {
	if press, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(press, keys.acceptSearch):
			t.mode = browsing
			t.search.Blur()
			return t, nil
		case key.Matches(press, keys.clearSearch):
			t.mode = browsing
			t.search.Blur()
			t.search.SetValue("")
			t.cursor = 0
			return t, nil
		}
	}
	before := t.search.Value()
	var cmd tea.Cmd
	t.search, cmd = t.search.Update(msg)
	if t.search.Value() != before {
		t.cursor = 0
	}
	return t, cmd
}

func (t clientsTab) updateForm(msg tea.Msg) (clientsTab, tea.Cmd) {
	if press, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(press, keys.cancel):
			t.mode = browsing
			return t, nil
		case key.Matches(press, keys.save):
			return t.save()
		}
	}
	var cmd tea.Cmd
	t.form, cmd = t.form.Update(msg)
	return t, cmd
}

// save sends the form to the service. On success the form closes with the
// result and any warnings; on failure it stays open with the error shown.
func (t clientsTab) save() (clientsTab, tea.Cmd) {
	ctx := context.Background()
	var (
		c        service.Client
		warnings []service.Warning
		err      error
		done     string
	)
	if t.form.editing == nil {
		c, err = t.svc.CreateClient(ctx, t.form.newClient())
		done = "Added"
	} else {
		ch := t.form.changes()
		if ch == (service.ClientChanges{}) {
			t.mode = browsing
			t.notices = []notice{{"No changes.", noticeInfo}}
			return t, nil
		}
		c, warnings, err = t.svc.UpdateClient(ctx, t.form.editing.ID, ch)
		done = "Updated"
	}
	if err != nil {
		var cmd tea.Cmd
		t.form, cmd = t.form.showError(err)
		return t, cmd
	}

	t.mode = browsing
	t.notices = []notice{{fmt.Sprintf("%s client %q with slug %s.", done, c.Name, c.Slug), noticeInfo}}
	for _, w := range warnings {
		t.notices = append(t.notices, notice{w.Message, noticeWarning})
	}
	t.reload(c.ID)
	return t, nil
}

func (t *clientsTab) archive(c service.Client) {
	if c.Archived() {
		t.notices = []notice{{fmt.Sprintf("Client %q is already archived.", c.Name), noticeInfo}}
		return
	}
	c, n, err := t.svc.ArchiveClient(context.Background(), c.ID)
	if err != nil {
		t.notices = []notice{{err.Error(), noticeError}}
		return
	}
	t.notices = []notice{{fmt.Sprintf("Archived client %q%s.", c.Name, withProjects(n)), noticeInfo}}
	t.reload(c.ID)
}

func (t *clientsTab) restore(c service.Client) {
	if !c.Archived() {
		t.notices = []notice{{fmt.Sprintf("Client %q is not archived.", c.Name), noticeInfo}}
		return
	}
	c, n, err := t.svc.RestoreClient(context.Background(), c.ID)
	if err != nil {
		t.notices = []notice{{err.Error(), noticeError}}
		return
	}
	t.notices = []notice{{fmt.Sprintf("Restored client %q%s.", c.Name, withProjects(n)), noticeInfo}}
	t.reload(c.ID)
}

func (t *clientsTab) delete(msg deleteClientMsg) {
	if !msg.confirmed {
		t.notices = []notice{{"Nothing was deleted.", noticeInfo}}
		return
	}
	c, err := t.svc.DeleteClient(context.Background(), msg.client.ID)
	if err != nil {
		t.notices = []notice{{"Can't delete: " + err.Error(), noticeError}}
		return
	}
	t.notices = []notice{{fmt.Sprintf("Deleted client %q.", c.Name), noticeInfo}}
	t.reload(0)
}

// withProjects describes the n Projects archived or restored along with a
// Client, for notices.
func withProjects(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(" and %d of its projects", n)
}

// help is the keys that apply to what is on screen.
func (t clientsTab) help() []key.Binding {
	switch t.mode {
	case searching:
		return []key.Binding{keys.acceptSearch, keys.clearSearch}
	case editing:
		return []key.Binding{keys.save, keys.nextField, keys.prevField, keys.cancel}
	}
	bindings := []key.Binding{keys.up, keys.down, keys.add, keys.edit, keys.archive, keys.restore,
		keys.del, keys.search, keys.showArchived}
	if t.search.Value() != "" {
		bindings = append(bindings, keys.clearSearch)
	}
	return bindings
}

func (t clientsTab) View() string {
	if t.mode == editing {
		return t.form.View()
	}

	var sections []string
	if t.mode == searching || t.search.Value() != "" {
		sections = append(sections, t.search.View())
	}
	sections = append(sections, t.table())
	if len(t.notices) > 0 {
		lines := make([]string, len(t.notices))
		for i, n := range t.notices {
			switch n.kind {
			case noticeWarning:
				lines[i] = warningStyle.Render("Warning: " + n.text)
			case noticeError:
				lines[i] = errorStyle.Render(n.text)
			default:
				lines[i] = successStyle.Render(n.text)
			}
		}
		sections = append(sections, strings.Join(lines, "\n"))
	}
	return strings.Join(sections, "\n\n")
}

// table renders the visible Clients, one per row, with the selected one
// marked and archived ones dimmed.
func (t clientsTab) table() string {
	visible := t.visible()
	switch {
	case len(t.clients) == 0 && t.showArchived:
		return dimStyle.Render("No clients yet. Press n to add one.")
	case len(t.clients) == 0:
		return dimStyle.Render("No active clients. Press n to add one, or v to show archived ones.")
	case len(visible) == 0:
		return dimStyle.Render(fmt.Sprintf("No clients match %q.", strings.TrimSpace(t.search.Value())))
	}

	header := []string{"NAME", "SLUG", "CURRENCY", "DEFAULT RATE"}
	if t.showArchived {
		header = append(header, "STATUS")
	}
	rows := [][]string{header}
	for _, c := range visible {
		rate := "—"
		if c.DefaultRate != nil {
			rate = c.DefaultRate.String()
		}
		row := []string{c.Name, c.Slug, c.Currency, rate}
		if t.showArchived {
			status := "active"
			if c.Archived() {
				status = "archived"
			}
			row = append(row, status)
		}
		rows = append(rows, row)
	}

	widths := make([]int, len(header))
	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], lipgloss.Width(cell))
		}
	}
	lines := make([]string, len(rows))
	for r, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = cell + strings.Repeat(" ", widths[i]-lipgloss.Width(cell))
		}
		line := strings.Join(cells, "  ")
		switch {
		case r == 0:
			lines[r] = "  " + headerStyle.Render(line)
		case r-1 == t.cursor && t.mode != searching:
			lines[r] = selectedStyle.Render("> " + line)
		case visible[r-1].Archived():
			lines[r] = "  " + dimStyle.Render(line)
		default:
			lines[r] = "  " + line
		}
	}
	return strings.Join(lines, "\n")
}
