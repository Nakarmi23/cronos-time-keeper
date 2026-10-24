package ui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// listMode is what a pane with a list is doing.
type listMode int

const (
	browsing listMode = iota
	searching
	editing
)

// clientsPane lists Clients and adds, edits, archives, restores and deletes
// them through the service. Calls to the service are quick reads and writes
// of the local database, so they run inside Update.
type clientsPane struct {
	svc             *service.Service
	defaultCurrency string

	mode         listMode
	clients      []service.Client // as loaded, before the search
	showArchived bool
	hasArchived  bool                        // whether any Client is archived, when none are shown
	projectsOf   map[int64][]service.Project // by Client ID, for the Detail pane
	search       textinput.Model
	scroll       scroller // the cursor, an index into visible(), and the rows in view
	form         clientForm
	notices      []notice
	// asking is a question for the root model to put to the user. It is
	// answered with a message to Update.
	asking *confirmDialog
	// openProjects asks the root model to show this Client's Projects.
	openProjects *service.Client
	// changed tells the root model that Clients were written, so other
	// panes may need reloading.
	changed bool
}

// deleteClientMsg answers the question whether to delete client.
type deleteClientMsg struct {
	client    service.Client
	confirmed bool
}

func newClientsPane(svc *service.Service, defaultCurrency string) clientsPane {
	search := textinput.New()
	search.Prompt = "/"
	search.Placeholder = "name or slug"
	t := clientsPane{svc: svc, defaultCurrency: defaultCurrency, search: search}
	t.reload(0)
	return t
}

// capturesKeys is whether keys go into a text field, so letters like q are
// text rather than commands.
func (t clientsPane) capturesKeys() bool {
	return t.mode == searching || t.mode == editing
}

// editing is whether the add or edit form is open.
func (t clientsPane) editing() bool {
	return t.mode == editing
}

// reload fetches the Clients and their Projects again and keeps the
// one with id selected, if it is still listed.
func (t *clientsPane) reload(id int64) {
	clients, err := t.svc.ListClients(context.Background(), service.ClientFilter{IncludeArchived: t.showArchived})
	if err != nil {
		t.notices = append(t.notices, notice{err.Error(), noticeError})
		return
	}
	t.clients = clients
	t.loadProjects()
	t.hasArchived = false
	if len(clients) == 0 && !t.showArchived {
		all, err := t.svc.ListClients(context.Background(), service.ClientFilter{IncludeArchived: true})
		if err != nil {
			t.notices = append(t.notices, notice{err.Error(), noticeError})
			return
		}
		t.hasArchived = len(all) > 0
	}
	for i, c := range t.visible() {
		if c.ID == id {
			t.scroll.moveTo(i)
			break
		}
	}
	// Keep the cursor on a row, as selected depends on it, until the
	// next fit.
	t.scroll.fit(len(t.visible()), t.scroll.height)
}

// loadProjects fetches each Client's Projects, archived ones included,
// active ones first. If they can't be loaded, the Clients still show, with
// an error.
func (t *clientsPane) loadProjects() {
	t.projectsOf = map[int64][]service.Project{}
	projects, err := t.svc.ListProjects(context.Background(), service.ProjectFilter{IncludeArchived: true})
	if err != nil {
		t.notices = append(t.notices, notice{err.Error(), noticeError})
		return
	}
	// Projects come sorted by name, so each group stays so.
	for _, archived := range []bool{false, true} {
		for _, p := range projects {
			if !p.Personal() && p.Archived() == archived {
				t.projectsOf[p.Client.ID] = append(t.projectsOf[p.Client.ID], p)
			}
		}
	}
}

// visible is the loaded Clients that match the search, by name or Slug,
// ignoring case.
func (t clientsPane) visible() []service.Client {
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

func (t clientsPane) selected() (service.Client, bool) {
	visible := t.visible()
	if len(visible) == 0 {
		return service.Client{}, false
	}
	return visible[t.scroll.cursor], true
}

func (t clientsPane) Update(msg tea.Msg) (clientsPane, tea.Cmd) {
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

func (t clientsPane) updateBrowse(msg tea.Msg) (clientsPane, tea.Cmd) {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return t, nil
	}
	c, hasSelection := t.selected()
	if t.scroll.update(press, len(t.visible())) {
		return t, nil
	}
	switch {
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
	case key.Matches(press, keys.editClient) && hasSelection:
		t.mode, t.notices = editing, nil
		t.form = newClientForm(&c, t.defaultCurrency)
	case key.Matches(press, keys.openProjects) && hasSelection:
		t.openProjects = &c
	case key.Matches(press, keys.archive) && hasSelection:
		t.archive(c)
	case key.Matches(press, keys.restore) && hasSelection:
		t.restore(c)
	case key.Matches(press, keys.del) && hasSelection:
		t.notices = nil
		t.asking = &confirmDialog{
			question: fmt.Sprintf("Delete client %q permanently?", c.Name),
			action:   "Delete",
			yes:      deleteClientMsg{client: c, confirmed: true},
			no:       deleteClientMsg{client: c},
		}
	}
	return t, nil
}

func (t clientsPane) updateSearch(msg tea.Msg) (clientsPane, tea.Cmd) {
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
			t.scroll.moveTo(0)
			return t, nil
		}
	}
	before := t.search.Value()
	var cmd tea.Cmd
	t.search, cmd = t.search.Update(msg)
	if t.search.Value() != before {
		t.scroll.moveTo(0)
	}
	return t, cmd
}

func (t clientsPane) updateForm(msg tea.Msg) (clientsPane, tea.Cmd) {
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
func (t clientsPane) save() (clientsPane, tea.Cmd) {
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

	t.mode, t.changed = browsing, true
	t.notices = []notice{{fmt.Sprintf("%s client %q with slug %s.", done, c.Name, c.Slug), noticeInfo}}
	for _, w := range warnings {
		t.notices = append(t.notices, notice{w.Message, noticeWarning})
	}
	t.reload(c.ID)
	return t, nil
}

func (t *clientsPane) archive(c service.Client) {
	if c.Archived() {
		t.notices = []notice{{fmt.Sprintf("Client %q is already archived.", c.Name), noticeInfo}}
		return
	}
	c, n, err := t.svc.ArchiveClient(context.Background(), c.ID)
	if err != nil {
		t.notices = []notice{{err.Error(), noticeError}}
		return
	}
	t.changed = true
	t.notices = []notice{{fmt.Sprintf("Archived client %q%s.", c.Name, withProjects(n)), noticeInfo}}
	t.reload(c.ID)
}

func (t *clientsPane) restore(c service.Client) {
	if !c.Archived() {
		t.notices = []notice{{fmt.Sprintf("Client %q is not archived.", c.Name), noticeInfo}}
		return
	}
	c, n, err := t.svc.RestoreClient(context.Background(), c.ID)
	if err != nil {
		t.notices = []notice{{err.Error(), noticeError}}
		return
	}
	t.changed = true
	t.notices = []notice{{fmt.Sprintf("Restored client %q%s.", c.Name, withProjects(n)), noticeInfo}}
	t.reload(c.ID)
}

func (t *clientsPane) delete(msg deleteClientMsg) {
	if !msg.confirmed {
		t.notices = []notice{{"Nothing was deleted.", noticeInfo}}
		return
	}
	c, err := t.svc.DeleteClient(context.Background(), msg.client.ID)
	if err != nil {
		t.notices = []notice{{"Can't delete: " + err.Error(), noticeError}}
		return
	}
	t.changed = true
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
func (t clientsPane) help() []key.Binding {
	switch t.mode {
	case searching:
		return []key.Binding{keys.acceptSearch, keys.clearSearch}
	case editing:
		return []key.Binding{keys.save, keys.nextField, keys.prevField, keys.cancel}
	}
	bindings := []key.Binding{keys.up, keys.down, keys.top, keys.halfPageDown, keys.pageDown,
		keys.add, keys.editClient, keys.openProjects, keys.archive,
		keys.restore, keys.del, keys.search, keys.showArchived}
	if t.search.Value() != "" {
		bindings = append(bindings, keys.clearSearch)
	}
	return bindings
}

// View is the pane's content: the search, the list and notices. The form,
// while open, is shown on its own by formView.
func (t clientsPane) View(width int) string {
	above, below := t.sections(width)
	return stackList(above, t.table(width), below)
}

// sections is what the pane shows above and below its list.
func (t clientsPane) sections(width int) (above, below []string) {
	if t.mode == searching || t.search.Value() != "" {
		above = append(above, t.search.View())
	}
	if len(t.notices) > 0 {
		below = append(below, wrap(renderNotices(t.notices), width))
	}
	return above, below
}

// fit scrolls the list to fit a pane with room for content width columns
// wide and height lines tall.
func (t *clientsPane) fit(width, height int) {
	above, below := t.sections(width)
	t.scroll.fit(len(t.visible()), tableRows(height, above, below))
}

// position is the footer for the pane, such as "12 of 240".
func (t clientsPane) position() string {
	return t.scroll.position(len(t.visible()))
}

func (t clientsPane) formView() string {
	return t.form.View()
}

// table renders the visible Clients, one per row, with the selected one
// marked and archived ones dimmed.
func (t clientsPane) table(width int) string {
	visible := t.visible()
	var empty string // what to say instead of an empty list
	switch {
	case len(t.clients) == 0 && (t.showArchived || !t.hasArchived):
		empty = "No Clients yet. Press n to add one."
	case len(t.clients) == 0:
		empty = "No active Clients. Press n to add one, or v to show archived ones."
	case len(visible) == 0:
		empty = fmt.Sprintf("No Clients match %q.", strings.TrimSpace(t.search.Value()))
	}
	if empty != "" {
		return dimStyle.Render(wrap(empty, width))
	}

	header := []string{"NAME", "CURRENCY"}
	if t.showArchived {
		header = append(header, "STATUS")
	}
	var rows [][]string
	for _, c := range visible {
		row := []string{c.Name, c.Currency}
		if t.showArchived {
			status := "active"
			if c.Archived() {
				status = "archived"
			}
			row = append(row, status)
		}
		rows = append(rows, row)
	}
	cursor := t.scroll.cursor
	if t.mode == searching {
		cursor = -1
	}
	from, to := t.scroll.window(len(visible))
	return renderTable(header, rows, from, to, cursor, func(r int) bool { return visible[r].Archived() })
}
