package ui

import (
	"context"
	"fmt"
	"image/color"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// listMode is what a pane with a list is doing.
type listMode int

const (
	browsing  listMode = iota
	selecting          // in visual mode, picking rows to act on together
	searching
	editing
)

// inputMode is what keys mean in this listMode: text while a search is
// being typed or a form is open, and commands otherwise.
func (l listMode) inputMode() inputMode {
	switch l {
	case selecting:
		return visualMode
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
	dateLayout      string            // how warnings date the Entries they name
	timeLayout      config.TimeLayout // how warnings time the Entries they name

	mode         listMode
	clients      []service.Client // as loaded, before the search
	showArchived bool
	hasArchived  bool // whether any Client is archived, when none are shown
	// narrowed is whether Projects or Entries is narrowed, a read-only
	// copy only trackData writes.
	narrowed bool
	// projectsNarrowing is what Projects is narrowed to, whose row is
	// marked, a read-only copy only trackData writes.
	projectsNarrowing narrowing
	// week is each row's time this Week, a read-only copy only trackData
	// writes.
	week service.WeekTotals
	// projectCounts is how many active Projects each Client has, and
	// personalProjects how many active Personal Projects there are.
	projectCounts    map[int64]int
	personalProjects int
	// activeClients and activeProjects count every active Client and
	// Project, for All.
	activeClients, activeProjects int
	search                        textinput.Model
	scroll                        scroller    // the cursor, an index into rows(), and the rows in view
	selection                     selection   // the rows picked while selecting
	form                          *clientForm // the add or edit form, set when it opens: held by pointer, as Bubble Tea copies the model on every update
}

// deleteClientMsg answers the question whether to delete client.
type deleteClientMsg struct {
	client    service.Client
	confirmed bool
}

// deleteClientsMsg answers the question whether to delete the Clients
// selected in visual mode.
type deleteClientsMsg struct {
	clients   []service.Client
	confirmed bool
}

// saveClientMsg answers the question whether to save the edit form despite
// the warnings saving it brings.
type saveClientMsg struct {
	confirmed bool
}

// newClientsPane is the pane over svc, with the Clients loaded, or the
// error loading them.
func newClientsPane(svc *service.Service) (clientsPane, error) {
	search := textinput.New()
	search.Prompt = "/"
	search.Placeholder = "name or slug"
	t := clientsPane{svc: svc, search: search}
	return t, t.reload(0)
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

// toAll puts the cursor on All, for when every narrowing ends.
func (t *clientsPane) toAll() {
	t.scroll.moveTo(allRow)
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
func (t *clientsPane) reload(id int64) error {
	anchor := t.selection.anchorID(t.rowIDs())
	clients, err := t.svc.ListClients(context.Background(), service.ClientFilter{IncludeArchived: t.showArchived})
	if err != nil {
		return err
	}
	active, err := t.svc.ListProjects(context.Background(), service.ProjectFilter{})
	if err != nil {
		return err
	}
	t.clients = clients
	t.projectCounts, t.personalProjects = map[int64]int{}, 0
	for _, p := range active {
		if p.Personal() {
			t.personalProjects++
		} else {
			t.projectCounts[p.Client.ID]++
		}
	}
	t.activeClients, t.activeProjects = 0, len(active)
	for _, c := range clients {
		if !c.Archived() {
			t.activeClients++
		}
	}
	t.hasArchived = false
	if len(clients) == 0 && !t.showArchived {
		hasArchived, err := t.svc.HasArchivedClients(context.Background())
		if err != nil {
			return err
		}
		t.hasArchived = hasArchived
	}
	for i, c := range t.visible() {
		if c.ID == id {
			t.scroll.moveTo(pinnedRows + i)
			break
		}
	}
	t.selection.reanchor(t.rowIDs(), anchor)
	// Keep the cursor on a row, as selected depends on it, until the
	// next fit.
	t.scroll.fit(t.rows(), t.scroll.height)
	return nil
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

// narrowIntent is what the row the cursor is on narrows to: Personal or a
// Client, or nothing on All, which clears the narrowing.
func (t clientsPane) narrowIntent() narrowIntent {
	switch t.scroll.cursor {
	case allRow:
		return narrowIntent{act: clearNarrowing}
	case personalRow:
		return narrowIntent{act: narrowIn, to: narrowToClient(nil)}
	}
	c, _ := t.selected()
	return narrowIntent{act: narrowIn, to: narrowToClient(&c)}
}

// rowIDs is the ID of each row's Client, or 0 for the pinned rows, for
// the selection.
func (t clientsPane) rowIDs() []int64 {
	ids := make([]int64, pinnedRows, t.rows())
	for _, c := range t.visible() {
		ids = append(ids, c.ID)
	}
	return ids
}

// picked is the Clients selected in visual mode, in list order.
func (t clientsPane) picked() []service.Client {
	if t.mode != selecting {
		return nil
	}
	visible := t.visible()
	var picked []service.Client
	for _, r := range t.selection.rows(t.rowIDs(), t.scroll.cursor) {
		picked = append(picked, visible[r-pinnedRows])
	}
	return picked
}

func (t clientsPane) Update(msg tea.Msg) (clientsPane, tea.Cmd, effects) {
	switch msg := msg.(type) {
	case deleteClientMsg:
		return t, nil, t.delete(msg)
	case deleteClientsMsg:
		return t, nil, t.deleteAll(msg)
	case saveClientMsg:
		if msg.confirmed {
			return t.commit()
		}
		return t, nil, effects{}
	}
	switch t.mode {
	case searching:
		return t.updateSearch(msg)
	case editing:
		return t.updateForm(msg)
	case selecting:
		return t.updateSelect(msg)
	}
	return t.updateBrowse(msg)
}

func (t clientsPane) updateBrowse(msg tea.Msg) (clientsPane, tea.Cmd, effects) {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return t, nil, effects{}
	}
	c, hasSelection := t.selected()
	if t.scroll.update(press, t.rows()) {
		return t, nil, effects{}
	}
	var e effects
	switch {
	case key.Matches(press, keys.search):
		t.mode = searching
		return t, t.search.Focus(), effects{}
	case key.Matches(press, keys.clearSearch):
		t.search.SetValue("")
		e.noteErr(t.reload(c.ID))
	case key.Matches(press, keys.showArchived):
		t.showArchived = !t.showArchived
		e.noteErr(t.reload(c.ID))
	case key.Matches(press, keys.add):
		t.mode = editing
		t.form = new(newClientForm(nil, t.defaultCurrency))
	case key.Matches(press, keys.edit) && hasSelection:
		t.mode = editing
		t.form = new(newClientForm(&c, t.defaultCurrency))
	case key.Matches(press, keys.narrowProjects):
		e.narrow = t.narrowIntent()
	case key.Matches(press, keys.clearNarrowing) && t.narrowed:
		e.narrow = narrowIntent{act: clearAllNarrowing}
	case key.Matches(press, keys.selectRange) && hasSelection, key.Matches(press, keys.toggleSelected) && hasSelection:
		t.mode, t.selection = selecting, newSelection()
		return t.updateSelect(msg)
	case key.Matches(press, keys.archive) && hasSelection:
		e = t.archive(c)
	case key.Matches(press, keys.restore) && hasSelection:
		e = t.restore(c)
	case key.Matches(press, keys.del) && hasSelection:
		e.ask = &confirmDialog{
			question: fmt.Sprintf("Delete client %q permanently?", c.Name),
			action:   "Delete",
			yes:      deleteClientMsg{client: c, confirmed: true},
			no:       deleteClientMsg{client: c},
		}
	}
	return t, nil, e
}

// updateSelect handles a key in visual mode: moving the cursor, picking
// rows, or acting on the rows picked.
func (t clientsPane) updateSelect(msg tea.Msg) (clientsPane, tea.Cmd, effects) {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok || t.scroll.update(press, t.rows()) {
		return t, nil, effects{}
	}
	ids, cursor := t.rowIDs(), t.scroll.cursor
	picked := t.picked()
	var e effects
	switch {
	case key.Matches(press, keys.clearSelection):
		t.mode = browsing
	case key.Matches(press, keys.selectRange):
		t.selection.startRange(ids, cursor)
	case key.Matches(press, keys.toggleSelected):
		t.selection.toggle(ids, cursor)
	case key.Matches(press, keys.archive) && len(picked) > 0:
		t.mode = browsing
		e = t.archiveAll(picked)
	case key.Matches(press, keys.restore) && len(picked) > 0:
		t.mode = browsing
		e = t.restoreAll(picked)
	case key.Matches(press, keys.del) && len(picked) > 0:
		e.ask = &confirmDialog{
			question: fmt.Sprintf("Delete %s permanently?", count(len(picked), "client")),
			action:   "Delete",
			yes:      deleteClientsMsg{clients: picked, confirmed: true},
			no:       deleteClientsMsg{clients: picked},
		}
	}
	return t, nil, e
}

func (t clientsPane) updateSearch(msg tea.Msg) (clientsPane, tea.Cmd, effects) {
	if press, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(press, keys.acceptSearch):
			t.mode = browsing
			t.search.Blur()
			return t, nil, effects{}
		case key.Matches(press, keys.clearSearch):
			t.mode = browsing
			t.search.Blur()
			t.search.SetValue("")
			t.scroll.moveTo(allRow)
			return t, nil, effects{}
		}
	}
	before := t.search.Value()
	var cmd tea.Cmd
	t.search, cmd = t.search.Update(msg)
	if t.search.Value() != before {
		t.toFirstClient()
	}
	return t, cmd, effects{}
}

func (t clientsPane) updateForm(msg tea.Msg) (clientsPane, tea.Cmd, effects) {
	if press, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(press, keys.cancel):
			t.mode = browsing
			return t, nil, effects{}
		case key.Matches(press, keys.save):
			return t.save()
		}
	}
	var cmd tea.Cmd
	var updated clientForm
	updated, cmd = t.form.Update(msg)
	t.form = &updated
	return t, cmd, effects{}
}

// save saves the form, unless it changes nothing, first asking whether to
// go ahead if saving an edit brings warnings. An error saving would fail
// with is shown in the form, which stays open.
func (t clientsPane) save() (clientsPane, tea.Cmd, effects) {
	if t.form.editing != nil {
		ch := t.form.changes()
		if ch == (service.ClientChanges{}) {
			t.mode = browsing
			return t, nil, messageEffects("No changes.", messageInfo)
		}
		warnings, err := t.svc.CheckUpdateClient(context.Background(), t.form.editing.ID, ch)
		if err != nil {
			var cmd tea.Cmd
			var updated clientForm
			updated, cmd = t.form.showError(err)
			t.form = &updated
			return t, cmd, effects{}
		}
		if len(warnings) > 0 {
			return t, nil, effects{ask: warningsDialog(warnings, t.dateLayout, t.timeLayout, saveClientMsg{confirmed: true}, saveClientMsg{})}
		}
	}
	return t.commit()
}

// commit sends the form to the service. On success the form closes with
// the result; on failure it stays open with the error shown in it.
func (t clientsPane) commit() (clientsPane, tea.Cmd, effects) {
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
		var updated clientForm
		updated, cmd = t.form.showError(err)
		t.form = &updated
		return t, cmd, effects{}
	}

	t.mode = browsing
	e := messageEffects(fmt.Sprintf("%s client %q with slug %s.", done, c.Name, c.Slug), messageInfo)
	e.wrote = wroteClients
	e.noteErr(t.reload(c.ID))
	return t, nil, e
}

func (t *clientsPane) archive(c service.Client) effects {
	if c.Archived() {
		return messageEffects(fmt.Sprintf("Client %q is already archived.", c.Name), messageWarning)
	}
	c, n, warnings, err := t.svc.ArchiveClient(context.Background(), c.ID)
	if err != nil {
		return messageEffects(err.Error(), messageError)
	}
	e := messageEffects(fmt.Sprintf("Archived client %q%s.", c.Name, withProjects(n)), messageInfo)
	e.messages = append(e.messages, warningMessages(warnings, t.dateLayout, t.timeLayout)...)
	e.wrote = wroteClients
	e.noteErr(t.reload(c.ID))
	return e
}

func (t *clientsPane) restore(c service.Client) effects {
	if !c.Archived() {
		return messageEffects(fmt.Sprintf("Client %q is not archived.", c.Name), messageWarning)
	}
	c, n, err := t.svc.RestoreClient(context.Background(), c.ID)
	if err != nil {
		return messageEffects(err.Error(), messageError)
	}
	e := messageEffects(fmt.Sprintf("Restored client %q%s.", c.Name, withProjects(n)), messageInfo)
	e.wrote = wroteClients
	e.noteErr(t.reload(c.ID))
	return e
}

func (t *clientsPane) delete(msg deleteClientMsg) effects {
	if !msg.confirmed {
		return messageEffects("Nothing was deleted.", messageInfo)
	}
	c, err := t.svc.DeleteClient(context.Background(), msg.client.ID)
	if err != nil {
		return messageEffects("Can't delete: "+err.Error(), messageError)
	}
	e := messageEffects(fmt.Sprintf("Deleted client %q.", c.Name), messageInfo)
	e.wrote = wroteClients
	e.noteErr(t.reload(0))
	return e
}

// archiveAll archives each of cs that isn't archived already, along with
// their active Projects.
func (t *clientsPane) archiveAll(cs []service.Client) effects {
	var outcome bulkOutcome
	projects := 0
	for _, c := range cs {
		if c.Archived() {
			outcome.fail("Client %q is already archived.", c.Name)
			continue
		}
		_, n, warnings, err := t.svc.ArchiveClient(context.Background(), c.ID)
		if err != nil {
			outcome.fail("Can't archive client %q: %v", c.Name, err)
			continue
		}
		outcome.warnings = append(outcome.warnings, warningMessages(warnings, t.dateLayout, t.timeLayout)...)
		outcome.done++
		projects += n
	}
	return t.finishAll(outcome, fmt.Sprintf("Archived %s%s.", count(outcome.done, "client"), withTheirProjects(projects)))
}

// restoreAll restores each of cs that is archived, along with the
// Projects archived with them.
func (t *clientsPane) restoreAll(cs []service.Client) effects {
	var outcome bulkOutcome
	projects := 0
	for _, c := range cs {
		if !c.Archived() {
			outcome.fail("Client %q is not archived.", c.Name)
			continue
		}
		_, n, err := t.svc.RestoreClient(context.Background(), c.ID)
		if err != nil {
			outcome.fail("Can't restore client %q: %v", c.Name, err)
			continue
		}
		outcome.done++
		projects += n
	}
	return t.finishAll(outcome, fmt.Sprintf("Restored %s%s.", count(outcome.done, "client"), withTheirProjects(projects)))
}

// deleteAll deletes each of the Clients msg asked about, once confirmed,
// leaving visual mode. Unconfirmed, the selection stays.
func (t *clientsPane) deleteAll(msg deleteClientsMsg) effects {
	if !msg.confirmed {
		return messageEffects("Nothing was deleted.", messageInfo)
	}
	t.mode = browsing
	var outcome bulkOutcome
	for _, c := range msg.clients {
		if _, err := t.svc.DeleteClient(context.Background(), c.ID); err != nil {
			outcome.fail("Can't delete client %q: %v", c.Name, err)
			continue
		}
		outcome.done++
	}
	return t.finishAll(outcome, fmt.Sprintf("Deleted %s.", count(outcome.done, "client")))
}

// finishAll reports what a bulk action came to, with news of what it did,
// and reloads if it changed anything.
func (t *clientsPane) finishAll(outcome bulkOutcome, news string) effects {
	e := effects{messages: outcome.messages(news)}
	if outcome.done > 0 {
		e.wrote = wroteClients
		c, _ := t.selected()
		e.noteErr(t.reload(c.ID))
	}
	return e
}

// withTheirProjects describes the n Projects archived or restored along
// with several Clients, for messages.
func withTheirProjects(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(" and %d of their projects", n)
}

// withProjects describes the n Projects archived or restored along with a
// Client, for messages.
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
	case selecting:
		return selectingHelp()
	}
	bindings := []key.Binding{keys.narrowProjects, keys.add, keys.edit, keys.search}
	if t.narrowed {
		return append(bindings, keys.clearNarrowing)
	}
	return append(bindings, keys.showArchived)
}

// fullHelp is every key that applies to what is on screen, for the help
// popup.
func (t clientsPane) fullHelp() []key.Binding {
	if t.mode == selecting {
		return append(motionHelp(), selectingHelp()...)
	}
	bindings := append(motionHelp(),
		keys.add, keys.edit, keys.narrowProjects, keys.archive,
		keys.restore, keys.del, keys.selectRange, keys.toggleSelected, keys.search, keys.showArchived)
	if t.narrowed {
		bindings = append(bindings, keys.clearNarrowing)
	}
	if t.search.Value() != "" {
		bindings = append(bindings, keys.clearSearch)
	}
	return bindings
}

// View is the pane's content, width columns wide: the search, the list
// and what to say when it lists no Clients, with the times this Week
// worked out by now and the cursor's card, while the pane is focused,
// filled with fill. The form, while open, is shown in a popup by
// formView.
func (t clientsPane) View(width int, now time.Time, focused bool, fill color.Color) string {
	above, below := t.sections(width)
	return stackList(above, t.list(width, now, focused, fill), below)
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
	t.scroll.fit(t.rows(), listCards(height, above, below))
}

// click moves the cursor to the card on line of the pane's content, width
// columns wide, if either line of a card is on that line.
func (t *clientsPane) click(width, line int) {
	above, _ := t.sections(width)
	if r, ok := listRowAt(line, above, t.scroll, t.rows(), t.ruleAt()); ok {
		t.scroll.moveTo(r)
	}
}

// wheel scrolls the list by about n lines down, or up when n is
// negative: by whole cards, at least one.
func (t *clientsPane) wheel(n int) {
	t.scroll.scrollBy(wheelItems(n, cardHeight), t.rows())
}

// bar is the pane's scrollbar over its rows.
func (t clientsPane) bar() scrollbar {
	return t.scroll.bar(t.rows())
}

// position is the footer for the pane, such as "12 of 240".
func (t clientsPane) position() string {
	return t.scroll.position(t.rows())
}

func (t clientsPane) formView() string {
	return t.form.View()
}

// ruleAt is the row the rule setting the pinned rows apart is drawn
// above: the first Client, or none (0) when no Clients are listed.
func (t clientsPane) ruleAt() int {
	if len(t.visible()) == 0 {
		return 0
	}
	return pinnedRows
}

// list renders the pinned cards, then the visible Clients, with the row
// Projects is narrowed to marked and archived ones dimmed.
func (t clientsPane) list(width int, now time.Time, focused bool, fill color.Color) string {
	n := t.projectsNarrowing
	rows := []listRow{
		{name: "All", week: t.week.All, narrowedTo: !n.on(),
			details: []string{count(t.activeClients, "client"), count(t.activeProjects, "project")}},
		{name: "Personal", week: t.week.Personal, narrowedTo: n.to == narrowPersonal,
			details: []string{count(t.personalProjects, "project")}},
	}
	for _, c := range t.visible() {
		rows = append(rows, listRow{name: c.Name, details: t.clientDetails(c), week: t.week.Clients[c.ID],
			archived: c.Archived(), narrowedTo: n.to == narrowClient && n.client.ID == c.ID})
	}
	cursor := t.scroll.cursor
	if t.mode == searching {
		cursor = -1
	}
	from, to := t.scroll.window(len(rows))
	ids := t.rowIDs()
	marked := func(r int) bool { return t.mode == selecting && t.selection.has(ids, r, t.scroll.cursor) }
	return renderList(rows, from, to, width, now, cursor, t.ruleAt(), marked, focused, fill)
}

// clientDetails is what c's card says under its name: its Default Rate,
// which names its Currency, and how many active Projects it has.
func (t clientsPane) clientDetails(c service.Client) []string {
	projects := count(t.projectCounts[c.ID], "project")
	if c.DefaultRate == nil {
		return []string{c.Currency, "no default rate", projects}
	}
	return []string{c.DefaultRate.String() + " " + c.Currency, projects}
}
