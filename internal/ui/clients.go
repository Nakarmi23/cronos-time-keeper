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

// inputMode is what keys mean in this listMode: text while a search is
// being typed or a form is open, and commands otherwise.
func (l listMode) inputMode() inputMode {
	switch l {
	case searching:
		return filterMode
	case editing:
		return insertMode
	}
	return normalMode
}

// clientsPane lists Clients and adds, edits, archives, restores and deletes
// them through the service. Calls to the service are quick reads and writes
// of the local database, so they run inside Update.
type clientsPane struct {
	svc             *service.Service
	defaultCurrency string

	mode         listMode
	clients      []service.Client // as loaded, before the search
	showArchived bool
	hasArchived  bool // whether any Client is archived, when none are shown
	search       textinput.Model
	scroll       scroller // the cursor, an index into rows(), and the rows in view
	form         clientForm
	// notices is what the last update did, for the root model to show.
	notices []notice
	// asking is a question for the root model to put to the user. It is
	// answered with a message to Update.
	asking *confirmDialog
	// narrow asks the root model to narrow Projects and Entries to this.
	narrow *narrowing
	// changed tells the root model that Clients were written, so other
	// panes may need reloading.
	changed bool
}

// deleteClientMsg answers the question whether to delete client.
type deleteClientMsg struct {
	client    service.Client
	confirmed bool
}

// saveClientMsg answers the question whether to save the edit form despite
// the warnings saving it brings.
type saveClientMsg struct {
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

// The rows pinned above the Clients, and how many there are.
const (
	allRow = iota
	personalRow
	pinnedRows
)

// rows is how many rows the pane lists: the pinned ones and the visible
// Clients.
func (t clientsPane) rows() int {
	return pinnedRows + len(t.visible())
}

// toFirstClient puts the cursor on the first visible Client, or on All
// when there is none, for when the search changes.
func (t *clientsPane) toFirstClient() {
	if len(t.visible()) == 0 {
		t.scroll.moveTo(allRow)
		return
	}
	t.scroll.moveTo(pinnedRows)
}

// inputMode is what keys mean in the pane.
func (t clientsPane) inputMode() inputMode {
	return t.mode.inputMode()
}

// editing is whether the add or edit form is open.
func (t clientsPane) editing() bool {
	return t.mode == editing
}

// reload fetches the Clients again and keeps the
// one with id selected, if it is still listed.
func (t *clientsPane) reload(id int64) {
	clients, err := t.svc.ListClients(context.Background(), service.ClientFilter{IncludeArchived: t.showArchived})
	if err != nil {
		t.notices = append(t.notices, notice{err.Error(), noticeError})
		return
	}
	t.clients = clients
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
			t.scroll.moveTo(pinnedRows + i)
			break
		}
	}
	// Keep the cursor on a row, as selected depends on it, until the
	// next fit.
	t.scroll.fit(t.rows(), t.scroll.height)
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

// selected is the Client the cursor is on, if it is on one rather than a
// pinned row.
func (t clientsPane) selected() (service.Client, bool) {
	visible, i := t.visible(), t.scroll.cursor-pinnedRows
	if i < 0 || i >= len(visible) {
		return service.Client{}, false
	}
	return visible[i], true
}

// narrowing is what the row the cursor is on narrows Projects and Entries
// to: Personal or a Client, or nothing on All, which clears the narrowing.
func (t clientsPane) narrowing() narrowing {
	switch t.scroll.cursor {
	case allRow:
		return narrowing{}
	case personalRow:
		return narrowToClient(nil)
	}
	c, _ := t.selected()
	return narrowToClient(&c)
}

func (t clientsPane) Update(msg tea.Msg) (clientsPane, tea.Cmd) {
	switch msg := msg.(type) {
	case deleteClientMsg:
		t.delete(msg)
		return t, nil
	case saveClientMsg:
		if msg.confirmed {
			return t.commit()
		}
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
	if t.scroll.update(press, t.rows()) {
		return t, nil
	}
	switch {
	case key.Matches(press, keys.search):
		t.mode = searching
		return t, t.search.Focus()
	case key.Matches(press, keys.clearSearch):
		t.search.SetValue("")
		t.reload(c.ID)
	case key.Matches(press, keys.showArchived):
		t.showArchived = !t.showArchived
		t.reload(c.ID)
	case key.Matches(press, keys.add):
		t.mode = editing
		t.form = newClientForm(nil, t.defaultCurrency)
	case key.Matches(press, keys.edit) && hasSelection:
		t.mode = editing
		t.form = newClientForm(&c, t.defaultCurrency)
	case key.Matches(press, keys.narrowProjects):
		n := t.narrowing()
		t.narrow = &n
	case key.Matches(press, keys.archive) && hasSelection:
		t.archive(c)
	case key.Matches(press, keys.restore) && hasSelection:
		t.restore(c)
	case key.Matches(press, keys.del) && hasSelection:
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
			t.scroll.moveTo(allRow)
			return t, nil
		}
	}
	before := t.search.Value()
	var cmd tea.Cmd
	t.search, cmd = t.search.Update(msg)
	if t.search.Value() != before {
		t.toFirstClient()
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

// save saves the form, unless it changes nothing, first asking whether to
// go ahead if saving an edit brings warnings. An error saving would fail
// with is shown in the form, which stays open.
func (t clientsPane) save() (clientsPane, tea.Cmd) {
	if t.form.editing != nil {
		ch := t.form.changes()
		if ch == (service.ClientChanges{}) {
			t.mode = browsing
			t.notices = []notice{{"No changes.", noticeInfo}}
			return t, nil
		}
		warnings, err := t.svc.CheckUpdateClient(context.Background(), t.form.editing.ID, ch)
		if err != nil {
			var cmd tea.Cmd
			t.form, cmd = t.form.showError(err)
			return t, cmd
		}
		if len(warnings) > 0 {
			t.asking = warningsDialog(warnings, saveClientMsg{confirmed: true}, saveClientMsg{})
			return t, nil
		}
	}
	return t.commit()
}

// commit sends the form to the service. On success the form closes with
// the result; on failure it stays open with the error shown in it.
func (t clientsPane) commit() (clientsPane, tea.Cmd) {
	ctx := context.Background()
	var (
		c    service.Client
		err  error
		done string
	)
	if t.form.editing == nil {
		c, err = t.svc.CreateClient(ctx, t.form.newClient())
		done = "Added"
	} else {
		// Any warnings were confirmed before saving.
		c, _, err = t.svc.UpdateClient(ctx, t.form.editing.ID, t.form.changes())
		done = "Updated"
	}
	if err != nil {
		var cmd tea.Cmd
		t.form, cmd = t.form.showError(err)
		return t, cmd
	}

	t.mode, t.changed = browsing, true
	t.notices = []notice{{fmt.Sprintf("%s client %q with slug %s.", done, c.Name, c.Slug), noticeInfo}}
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

// shortHelp is the few keys most worth showing in the hint bar.
func (t clientsPane) shortHelp() []key.Binding {
	switch t.mode {
	case searching:
		return []key.Binding{keys.acceptSearch, keys.clearSearch}
	case editing:
		return []key.Binding{keys.save, keys.nextField, keys.prevField, keys.cancel}
	}
	return []key.Binding{keys.narrowProjects, keys.add, keys.edit, keys.search, keys.showArchived}
}

// fullHelp is every key that applies to what is on screen, for the help
// popup.
func (t clientsPane) fullHelp() []key.Binding {
	bindings := []key.Binding{keys.up, keys.down, keys.top, keys.halfPageDown, keys.pageDown,
		keys.add, keys.edit, keys.narrowProjects, keys.archive,
		keys.restore, keys.del, keys.search, keys.showArchived}
	if t.search.Value() != "" {
		bindings = append(bindings, keys.clearSearch)
	}
	return bindings
}

// View is the pane's content: the search, the list and what to say when it
// lists no Clients. The form, while open, is shown in a popup by formView.
func (t clientsPane) View(width int) string {
	above, below := t.sections(width)
	return stackList(above, t.table(), below)
}

// sections is what the pane shows above and below its list.
func (t clientsPane) sections(width int) (above, below []string) {
	if t.mode == searching || t.search.Value() != "" {
		above = append(above, t.search.View())
	}
	if empty := t.empty(); empty != "" {
		below = append(below, dimStyle.Render(wrap(empty, width)))
	}
	return above, below
}

// empty is what to say under the pinned rows when no Clients are listed.
func (t clientsPane) empty() string {
	switch {
	case len(t.clients) == 0 && (t.showArchived || !t.hasArchived):
		return "No Clients yet. Press n to add one."
	case len(t.clients) == 0:
		return "No active Clients. Press n to add one, or . to show archived ones."
	case len(t.visible()) == 0:
		return fmt.Sprintf("No Clients match %q.", strings.TrimSpace(t.search.Value()))
	}
	return ""
}

// fit scrolls the list to fit a pane with room for content width columns
// wide and height lines tall.
func (t *clientsPane) fit(width, height int) {
	above, below := t.sections(width)
	t.scroll.fit(t.rows(), tableRows(height, above, below))
}

// position is the footer for the pane, such as "12 of 240".
func (t clientsPane) position() string {
	return t.scroll.position(t.rows())
}

func (t clientsPane) formView() string {
	return t.form.View()
}

// table renders the pinned rows, then the visible Clients, one per row,
// with the selected one marked and archived ones dimmed.
func (t clientsPane) table() string {
	visible := t.visible()
	header := []string{"NAME", "CURRENCY"}
	if t.showArchived {
		header = append(header, "STATUS")
	}
	rows := [][]string{{"All", ""}, {"Personal", ""}}
	if t.showArchived {
		for i := range rows {
			rows[i] = append(rows[i], "")
		}
	}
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
	from, to := t.scroll.window(len(rows))
	return renderTable(header, rows, from, to, cursor, func(r int) bool {
		return r >= pinnedRows && visible[r-pinnedRows].Archived()
	})
}
