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

// projectsPane lists Projects, of every Client and Personal ones, and adds,
// edits, archives, restores and deletes them through the service, as
// clientsPane does for Clients. While it isn't narrowed, a No Project row
// is pinned above them, to narrow Entries to those with no Project.
type projectsPane struct {
	svc             *service.Service
	defaultCurrency string
	dateLayout      string            // how warnings date the Entries they name
	timeLayout      config.TimeLayout // how warnings time the Entries they name

	mode      listMode
	projects  []service.Project // as loaded, before the narrowing and search
	narrowing narrowing
	// entriesNarrowing is what Entries is narrowed to, whose Project or No
	// Project row is marked, a read-only copy only trackData writes.
	entriesNarrowing narrowing
	// week is each row's time this Week, a read-only copy only trackData
	// writes.
	week         service.WeekTotals
	showArchived bool
	// archivedForNarrowing is whether archived Projects were shown only for
	// a narrowing to an archived Client, so are hidden again when it ends.
	archivedForNarrowing bool
	hasArchived          bool // whether any Project is archived, when none are shown
	search               textinput.Model
	scroll               scroller     // the cursor, an index into the rows, and the rows in view
	selection            selection    // the rows picked while selecting
	form                 *projectForm // the add or edit form, set when it opens: held by pointer, as Bubble Tea copies the model on every update
}

// deleteProjectMsg answers the question whether to delete project.
type deleteProjectMsg struct {
	project   service.Project
	confirmed bool
}

// deleteProjectsMsg answers the question whether to delete the Projects
// selected in visual mode.
type deleteProjectsMsg struct {
	projects  []service.Project
	confirmed bool
}

// saveProjectMsg answers the question whether to save the edit form, as
// saveClientMsg does.
type saveProjectMsg struct {
	confirmed bool
}

// noProjectRow is the No Project row, pinned above the Projects while the
// pane isn't narrowed.
const noProjectRow = 0

// pinnedRows is how many rows are pinned above the Projects: the No
// Project row, while the pane isn't narrowed, or none.
func (t projectsPane) pinnedRows() int {
	if t.narrowing.on() {
		return 0
	}
	return 1
}

// rows is how many rows the pane lists: any pinned ones and the visible
// Projects.
func (t projectsPane) rows() int {
	return t.pinnedRows() + len(t.visible())
}

// onNoProject is whether the cursor is on the No Project row.
func (t projectsPane) onNoProject() bool {
	return t.pinnedRows() > 0 && t.scroll.cursor == noProjectRow
}

// newProjectsPane is the pane over svc, with the Projects loaded, or the
// error loading them.
func newProjectsPane(svc *service.Service) (projectsPane, error) {
	search := textinput.New()
	search.Prompt = "/"
	search.Placeholder = "name or slug"
	t := projectsPane{svc: svc, search: search}
	err := t.reload(0)
	t.toFirstProject()
	return t, err
}

// inputMode is what keys mean in the pane.
func (t projectsPane) inputMode() inputMode {
	return t.mode.inputMode()
}

// editing is whether the add or edit form is open.
func (t projectsPane) editing() bool {
	return t.mode == editing
}

// reload fetches the Projects again and keeps the Project with id
// selected, if it is still listed.
func (t *projectsPane) reload(id int64) error {
	ctx := context.Background()
	anchor := t.selection.anchorID(t.rowIDs())
	projects, err := t.svc.ListProjects(ctx, service.ProjectFilter{IncludeArchived: t.showArchived})
	if err != nil {
		return err
	}
	t.projects = projects
	t.hasArchived = false
	if len(projects) == 0 && !t.showArchived {
		hasArchived, err := t.svc.HasArchivedProjects(ctx)
		if err != nil {
			return err
		}
		t.hasArchived = hasArchived
	}
	for i, p := range t.visible() {
		if p.ID == id {
			t.scroll.moveTo(t.pinnedRows() + i)
			break
		}
	}
	t.selection.reanchor(t.rowIDs(), anchor)
	// Keep the cursor on a row, as selected depends on it, until the
	// next fit.
	t.scroll.fit(t.rows(), t.scroll.height)
	return nil
}

// visible is the loaded Projects that pass the narrowing and match the
// search, by name or Slug, ignoring case.
func (t projectsPane) visible() []service.Project {
	query := strings.ToLower(strings.TrimSpace(t.search.Value()))
	var matches []service.Project
	for _, p := range t.projects {
		if t.narrowing.matches(p) &&
			(strings.Contains(strings.ToLower(p.Name), query) || strings.Contains(p.Slug, query)) {
			matches = append(matches, p)
		}
	}
	return matches
}

// narrowTo narrows the pane to n, with no search and the cursor on its
// first Project. For an archived Client, whose Projects are archived too,
// archived Projects are shown until the narrowing ends.
func (t *projectsPane) narrowTo(n narrowing) error {
	t.mode = browsing
	t.scroll.moveTo(0)
	t.search.SetValue("")
	t.endNarrowing()
	if n.archived() && !t.showArchived {
		t.showArchived, t.archivedForNarrowing = true, true
	}
	t.narrowing = n
	err := t.reload(0)
	t.toFirstProject()
	return err
}

// clearNarrowing ends the narrowing, keeping the selected Project
// selected, if it is still listed.
func (t *projectsPane) clearNarrowing() error {
	p, _ := t.selected()
	t.endNarrowing()
	return t.reload(p.ID)
}

// renarrow takes n, the narrowing fetched again, ending the narrowing if
// n is off, as when its Client is gone. The caller reloads.
func (t *projectsPane) renarrow(n narrowing) {
	if t.narrowing.on() && !n.on() {
		t.endNarrowing()
		return
	}
	t.narrowing = n
}

// endNarrowing ends the narrowing, hiding archived Projects again if it
// was what showed them. The caller reloads.
func (t *projectsPane) endNarrowing() {
	if t.archivedForNarrowing {
		t.showArchived, t.archivedForNarrowing = false, false
	}
	t.narrowing = narrowing{}
}

// selected is the Project the cursor is on, if it is on one rather than
// the No Project row.
func (t projectsPane) selected() (service.Project, bool) {
	visible, i := t.visible(), t.scroll.cursor-t.pinnedRows()
	if i < 0 || i >= len(visible) {
		return service.Project{}, false
	}
	return visible[i], true
}

// rowIDs is the ID of each row's Project, or 0 for the No Project row,
// which is never selected, for the selection.
func (t projectsPane) rowIDs() []int64 {
	ids := make([]int64, t.pinnedRows(), t.rows())
	for _, p := range t.visible() {
		ids = append(ids, p.ID)
	}
	return ids
}

// picked is the Projects selected in visual mode, in list order.
func (t projectsPane) picked() []service.Project {
	if t.mode != selecting {
		return nil
	}
	visible := t.visible()
	var picked []service.Project
	for _, r := range t.selection.rows(t.rowIDs(), t.scroll.cursor) {
		picked = append(picked, visible[r-t.pinnedRows()])
	}
	return picked
}

func (t projectsPane) Update(msg tea.Msg) (projectsPane, tea.Cmd, effects) {
	switch msg := msg.(type) {
	case deleteProjectMsg:
		return t, nil, t.delete(msg)
	case deleteProjectsMsg:
		return t, nil, t.deleteAll(msg)
	case saveProjectMsg:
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

func (t projectsPane) updateBrowse(msg tea.Msg) (projectsPane, tea.Cmd, effects) {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return t, nil, effects{}
	}
	p, hasSelection := t.selected()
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
		e.noteErr(t.reload(p.ID))
	case key.Matches(press, keys.showArchived):
		t.showArchived, t.archivedForNarrowing = !t.showArchived, false
		e.noteErr(t.reload(p.ID))
	case key.Matches(press, keys.narrowEntries) && t.onNoProject():
		e.narrow = narrowIntent{act: narrowIn, to: narrowToNoProject()}
	case key.Matches(press, keys.narrowEntries) && hasSelection:
		e.narrow = narrowIntent{act: narrowIn, to: narrowToProject(p)}
	case key.Matches(press, keys.clearNarrowing):
		// Clears Entries' narrowing too, such as to No Project, even when
		// Projects isn't narrowed itself.
		e.narrow = narrowIntent{act: clearNarrowing}
	case key.Matches(press, keys.selectRange) && hasSelection, key.Matches(press, keys.toggleSelected) && hasSelection:
		t.mode, t.selection = selecting, newSelection()
		return t.updateSelect(msg)
	case key.Matches(press, keys.add):
		e = t.openForm(nil)
	case key.Matches(press, keys.edit) && hasSelection:
		e = t.openForm(&p)
	case key.Matches(press, keys.archive) && hasSelection:
		e = t.archive(p)
	case key.Matches(press, keys.restore) && hasSelection:
		e = t.restore(p)
	case key.Matches(press, keys.del) && hasSelection:
		e.ask = &confirmDialog{
			question: fmt.Sprintf("Delete project %q permanently?", p.Name),
			action:   "Delete",
			yes:      deleteProjectMsg{project: p, confirmed: true},
			no:       deleteProjectMsg{project: p},
		}
	}
	return t, nil, e
}

// updateSelect handles a key in visual mode, as clientsPane.updateSelect
// does.
func (t projectsPane) updateSelect(msg tea.Msg) (projectsPane, tea.Cmd, effects) {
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
			question: fmt.Sprintf("Delete %s permanently?", count(len(picked), "project")),
			action:   "Delete",
			yes:      deleteProjectsMsg{projects: picked, confirmed: true},
			no:       deleteProjectsMsg{projects: picked},
		}
	}
	return t, nil, e
}

func (t projectsPane) updateSearch(msg tea.Msg) (projectsPane, tea.Cmd, effects) {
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
			t.scroll.moveTo(0)
			return t, nil, effects{}
		}
	}
	before := t.search.Value()
	var cmd tea.Cmd
	t.search, cmd = t.search.Update(msg)
	if t.search.Value() != before {
		t.toFirstProject()
	}
	return t, cmd, effects{}
}

// toFirstProject puts the cursor on the first visible Project, or on No
// Project when there is none, as when the list starts or the search
// changes.
func (t *projectsPane) toFirstProject() {
	if len(t.visible()) == 0 {
		t.scroll.moveTo(0)
		return
	}
	t.scroll.moveTo(t.pinnedRows())
}

// openForm opens the form to edit p, or to add a Project when p is nil.
func (t *projectsPane) openForm(p *service.Project) effects {
	clients, err := t.svc.ListClients(context.Background(), service.ClientFilter{})
	if err != nil {
		return messageEffects(err.Error(), messageError)
	}
	t.mode = editing
	t.form = new(newProjectForm(p, clients, t.defaultCurrency))
	if n := t.narrowing; p == nil && n.to == narrowClient {
		t.form = new(t.form.chooseClient(t.form.indexOf(&n.client)))
	}
	return effects{}
}

func (t projectsPane) updateForm(msg tea.Msg) (projectsPane, tea.Cmd, effects) {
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
	var updated projectForm
	updated, cmd = t.form.Update(msg)
	t.form = &updated
	return t, cmd, effects{}
}

// save saves the form, as clientsPane.save does.
func (t projectsPane) save() (projectsPane, tea.Cmd, effects) {
	if t.form.editing != nil {
		ch := t.form.changes()
		if ch == (service.ProjectChanges{}) {
			t.mode = browsing
			return t, nil, messageEffects("No changes.", messageInfo)
		}
		warnings, err := t.svc.CheckUpdateProject(context.Background(), t.form.editing.ID, ch)
		if err != nil {
			var cmd tea.Cmd
			var updated projectForm
			updated, cmd = t.form.showError(err)
			t.form = &updated
			return t, cmd, effects{}
		}
		if len(warnings) > 0 {
			return t, nil, effects{ask: warningsDialog(warnings, t.dateLayout, t.timeLayout, saveProjectMsg{confirmed: true}, saveProjectMsg{})}
		}
	}
	return t.commit()
}

// commit sends the form to the service, as clientsPane.commit does.
func (t projectsPane) commit() (projectsPane, tea.Cmd, effects) {
	ctx := context.Background()
	var (
		p    service.Project
		err  error
		done string
	)
	if t.form.editing == nil {
		p, err = t.svc.CreateProject(ctx, t.form.newProject())
		done = "Added"
	} else {
		// Any warnings were confirmed before saving.
		p, _, err = t.svc.UpdateProject(ctx, t.form.editing.ID, t.form.changes())
		done = "Updated"
	}
	if err != nil {
		var cmd tea.Cmd
		var updated projectForm
		updated, cmd = t.form.showError(err)
		t.form = &updated
		return t, cmd, effects{}
	}

	t.mode = browsing
	e := messageEffects(fmt.Sprintf("%s project %q with slug %s.", done, p.Name, p.Slug), messageInfo)
	e.wrote = wroteProjects
	e.noteErr(t.reload(p.ID))
	return t, nil, e
}

func (t *projectsPane) archive(p service.Project) effects {
	if p.Archived() {
		return messageEffects(fmt.Sprintf("Project %q is already archived.", p.Name), messageWarning)
	}
	p, warnings, err := t.svc.ArchiveProject(context.Background(), p.ID)
	if err != nil {
		return messageEffects(err.Error(), messageError)
	}
	e := messageEffects(fmt.Sprintf("Archived project %q.", p.Name), messageInfo)
	e.messages = append(e.messages, warningMessages(warnings, t.dateLayout, t.timeLayout)...)
	e.wrote = wroteProjects
	e.noteErr(t.reload(p.ID))
	return e
}

func (t *projectsPane) restore(p service.Project) effects {
	if !p.Archived() {
		return messageEffects(fmt.Sprintf("Project %q is not archived.", p.Name), messageWarning)
	}
	p, err := t.svc.RestoreProject(context.Background(), p.ID)
	if err != nil {
		return messageEffects("Can't restore: "+err.Error(), messageError)
	}
	e := messageEffects(fmt.Sprintf("Restored project %q.", p.Name), messageInfo)
	e.wrote = wroteProjects
	e.noteErr(t.reload(p.ID))
	return e
}

func (t *projectsPane) delete(msg deleteProjectMsg) effects {
	if !msg.confirmed {
		return messageEffects("Nothing was deleted.", messageInfo)
	}
	p, err := t.svc.DeleteProject(context.Background(), msg.project.ID)
	if err != nil {
		return messageEffects("Can't delete: "+err.Error(), messageError)
	}
	e := messageEffects(fmt.Sprintf("Deleted project %q.", p.Name), messageInfo)
	e.wrote = wroteProjects
	e.noteErr(t.reload(0))
	return e
}

// archiveAll archives each of ps that isn't archived already.
func (t *projectsPane) archiveAll(ps []service.Project) effects {
	var outcome bulkOutcome
	for _, p := range ps {
		if p.Archived() {
			outcome.fail("Project %q is already archived.", p.Name)
			continue
		}
		_, warnings, err := t.svc.ArchiveProject(context.Background(), p.ID)
		if err != nil {
			outcome.fail("Can't archive project %q: %v", p.Name, err)
			continue
		}
		outcome.warnings = append(outcome.warnings, warningMessages(warnings, t.dateLayout, t.timeLayout)...)
		outcome.done++
	}
	return t.finishAll(outcome, fmt.Sprintf("Archived %s.", count(outcome.done, "project")))
}

// restoreAll restores each of ps that is archived.
func (t *projectsPane) restoreAll(ps []service.Project) effects {
	var outcome bulkOutcome
	for _, p := range ps {
		if !p.Archived() {
			outcome.fail("Project %q is not archived.", p.Name)
			continue
		}
		if _, err := t.svc.RestoreProject(context.Background(), p.ID); err != nil {
			outcome.fail("Can't restore project %q: %v", p.Name, err)
			continue
		}
		outcome.done++
	}
	return t.finishAll(outcome, fmt.Sprintf("Restored %s.", count(outcome.done, "project")))
}

// deleteAll deletes each of the Projects msg asked about, as
// clientsPane.deleteAll does.
func (t *projectsPane) deleteAll(msg deleteProjectsMsg) effects {
	if !msg.confirmed {
		return messageEffects("Nothing was deleted.", messageInfo)
	}
	t.mode = browsing
	var outcome bulkOutcome
	for _, p := range msg.projects {
		if _, err := t.svc.DeleteProject(context.Background(), p.ID); err != nil {
			outcome.fail("Can't delete project %q: %v", p.Name, err)
			continue
		}
		outcome.done++
	}
	return t.finishAll(outcome, fmt.Sprintf("Deleted %s.", count(outcome.done, "project")))
}

// finishAll reports what a bulk action came to, as clientsPane.finishAll
// does.
func (t *projectsPane) finishAll(outcome bulkOutcome, news string) effects {
	e := effects{messages: outcome.messages(news)}
	if outcome.done > 0 {
		e.wrote = wroteProjects
		p, _ := t.selected()
		e.noteErr(t.reload(p.ID))
	}
	return e
}

// shortHelp is the few keys most worth showing in the hint bar.
func (t projectsPane) shortHelp() []key.Binding {
	switch t.mode {
	case searching:
		return []key.Binding{keys.acceptSearch, keys.clearSearch}
	case editing:
		return t.form.help()
	case selecting:
		return selectingHelp()
	}
	bindings := []key.Binding{keys.narrowEntries, keys.add, keys.edit, keys.search}
	if t.narrowing.on() {
		return append(bindings, keys.clearNarrowing)
	}
	return append(bindings, keys.showArchived)
}

// fullHelp is every key that applies to what is on screen, for the help
// popup.
func (t projectsPane) fullHelp() []key.Binding {
	if t.mode == selecting {
		return append(motionHelp(), selectingHelp()...)
	}
	bindings := append(motionHelp(),
		keys.add, keys.edit, keys.narrowEntries, keys.archive, keys.restore, keys.del,
		keys.selectRange, keys.toggleSelected, keys.search, keys.showArchived)
	if t.narrowing.on() {
		bindings = append(bindings, keys.clearNarrowing)
	}
	if t.search.Value() != "" {
		bindings = append(bindings, keys.clearSearch)
	}
	return bindings
}

// View is the pane's content: any search, the cards, and what to say
// when no Projects are listed, with the times this Week worked out by now
// and the cursor's card, while the pane is focused, filled with fill.
func (t projectsPane) View(width int, now time.Time, focused bool, fill color.Color) string {
	if t.rows() == 0 {
		return stackList(t.above(), dimStyle.Render(wrap(t.empty(), width)), nil)
	}
	return stackList(t.above(), t.list(width, now, focused, fill), t.below(width))
}

// above is what the pane shows above its list.
func (t projectsPane) above() []string {
	if t.mode == searching || t.search.Value() != "" {
		return []string{t.search.View()}
	}
	return nil
}

// below is what the pane shows below its rows: what to say when no
// Projects are listed under the No Project row.
func (t projectsPane) below(width int) []string {
	if empty := t.empty(); empty != "" && t.rows() > 0 {
		return []string{dimStyle.Render(wrap(empty, width))}
	}
	return nil
}

// fit scrolls the list to fit a pane with room for content width columns
// wide and height lines tall.
func (t *projectsPane) fit(width, height int) {
	t.scroll.fit(t.rows(), listCards(height, t.above(), t.below(width)))
}

// click moves the cursor to the card on line of the pane's content, if
// either line of a card is on that line. What is above the cards doesn't
// depend on the pane's width.
func (t *projectsPane) click(_, line int) {
	if r, ok := listRowAt(line, t.above(), t.scroll, t.rows(), t.ruleAt()); ok {
		t.scroll.moveTo(r)
	}
}

// wheel scrolls the list by about n lines down, or up when n is
// negative: by whole cards, at least one.
func (t *projectsPane) wheel(n int) {
	t.scroll.scrollBy(wheelItems(n, cardHeight), t.rows())
}

// bar is the pane's scrollbar over its rows.
func (t projectsPane) bar() scrollbar {
	return t.scroll.bar(t.rows())
}

// position is the footer for the pane, such as "12 of 240", counting the
// No Project row.
func (t projectsPane) position() string {
	return t.scroll.position(t.rows())
}

func (t projectsPane) formView() string {
	return t.form.View()
}

// ruleAt is the row the rule setting the No Project row apart is drawn
// above: the first Project, or none (0) when there is no such row or no
// Projects are listed.
func (t projectsPane) ruleAt() int {
	if len(t.visible()) == 0 {
		return 0
	}
	return t.pinnedRows()
}

// empty is what to say when no Projects are listed, or nothing.
func (t projectsPane) empty() string {
	visible := t.visible()
	query := strings.TrimSpace(t.search.Value())
	narrowed := t.narrowing.on()
	switch {
	case len(visible) == 0 && narrowed && query == "" && t.showArchived:
		return fmt.Sprintf("No Projects for %q. Press n to add one, or x to show every Project.", t.narrowing.label())
	case len(visible) == 0 && narrowed && query == "":
		return fmt.Sprintf("No active Projects for %q. Press n to add one, or x to show every Project.", t.narrowing.label())
	case len(visible) == 0 && narrowed && len(t.projects) > 0:
		return fmt.Sprintf("No Projects for %q match %q. Press esc to clear the search, or x to show every Project.", t.narrowing.label(), query)
	case len(t.projects) == 0 && (t.showArchived || !t.hasArchived):
		return "No Projects yet. Press n to add one."
	case len(t.projects) == 0:
		return "No active Projects. Press n to add one, or . to show archived ones."
	case len(visible) == 0:
		return fmt.Sprintf("No Projects match %q.", query)
	}
	return ""
}

// list renders any No Project card, then the visible Projects, with the
// row Entries is narrowed to marked and archived ones dimmed.
func (t projectsPane) list(width int, now time.Time, focused bool, fill color.Color) string {
	n := t.entriesNarrowing
	var rows []listRow
	if t.pinnedRows() > 0 {
		rows = append(rows, listRow{name: noProjectChoice, details: []string{"Entries to sort later"},
			week: t.week.NoProject, narrowedTo: n.to == narrowNoProject})
	}
	for _, p := range t.visible() {
		rows = append(rows, listRow{name: p.Name, details: projectDetails(p), week: t.week.Projects[p.ID],
			archived: p.Archived(), narrowedTo: n.project != nil && n.project.ID == p.ID})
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

// projectDetails is what p's card says under its name: its Client, or
// Personal, the Rate new time is charged at, and $ when it is Billable.
func projectDetails(p service.Project) []string {
	details := []string{projectOwner(p), "not billable yet"}
	if rate := p.EffectiveRate(); rate != nil {
		details[1] = rate.String() + " " + p.Currency
	}
	if p.Billable {
		details = append(details, "$")
	}
	return details
}
