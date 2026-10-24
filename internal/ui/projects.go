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

// projectsPane lists Projects, of every Client and Personal ones, and adds,
// edits, archives, restores and deletes them through the service, as
// clientsPane does for Clients.
type projectsPane struct {
	svc             *service.Service
	defaultCurrency string

	mode         listMode
	projects     []service.Project // as loaded, before the narrowing and search
	narrowing    narrowing
	showArchived bool
	// archivedForNarrowing is whether archived Projects were shown only for
	// a narrowing to an archived Client, so are hidden again when it ends.
	archivedForNarrowing bool
	hasArchived          bool // whether any Project is archived, when none are shown
	search               textinput.Model
	scroll               scroller // the cursor, an index into visible(), and the rows in view
	form                 projectForm
	// notices is what the last update did, as on clientsPane.
	notices []notice
	// asking is a question for the root model to put to the user, as on
	// clientsPane.
	asking *confirmDialog
	// changed tells the root model that Projects were written, as on
	// clientsPane.
	changed bool
	// narrow asks the root model to narrow Entries to this.
	narrow *narrowing
	// cleared tells the root model the narrowing was cleared with x, so
	// Entries', which came from it, is cleared too.
	cleared bool
}

// deleteProjectMsg answers the question whether to delete project.
type deleteProjectMsg struct {
	project   service.Project
	confirmed bool
}

// saveProjectMsg answers the question whether to save the edit form, as
// saveClientMsg does.
type saveProjectMsg struct {
	confirmed bool
}

func newProjectsPane(svc *service.Service, defaultCurrency string) projectsPane {
	search := textinput.New()
	search.Prompt = "/"
	search.Placeholder = "name or slug"
	t := projectsPane{svc: svc, defaultCurrency: defaultCurrency, search: search}
	t.reload(0)
	return t
}

// inputMode is what keys mean in the pane.
func (t projectsPane) inputMode() inputMode {
	return t.mode.inputMode()
}

// editing is whether the add or edit form is open.
func (t projectsPane) editing() bool {
	return t.mode == editing
}

// reload fetches the narrowing's Client and the Projects again and keeps
// the Project with id selected, if it is still listed. A narrowing to a
// Client that is gone ends.
func (t *projectsPane) reload(id int64) {
	ctx := context.Background()
	n, err := t.narrowing.refresh(t.svc)
	if err != nil {
		t.notices = append(t.notices, notice{err.Error(), noticeError})
		return
	}
	if t.narrowing.on() && !n.on() {
		t.endNarrowing()
	} else {
		t.narrowing = n
	}
	projects, err := t.svc.ListProjects(ctx, service.ProjectFilter{IncludeArchived: t.showArchived})
	if err != nil {
		t.notices = append(t.notices, notice{err.Error(), noticeError})
		return
	}
	t.projects = projects
	t.hasArchived = false
	if len(projects) == 0 && !t.showArchived {
		all, err := t.svc.ListProjects(ctx, service.ProjectFilter{IncludeArchived: true})
		if err != nil {
			t.notices = append(t.notices, notice{err.Error(), noticeError})
			return
		}
		t.hasArchived = len(all) > 0
	}
	for i, p := range t.visible() {
		if p.ID == id {
			t.scroll.moveTo(i)
			break
		}
	}
	// Keep the cursor on a row, as selected depends on it, until the
	// next fit.
	t.scroll.fit(len(t.visible()), t.scroll.height)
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

// narrowTo narrows the pane to n, with no search. For an archived Client,
// whose Projects are archived too, archived Projects are shown until the
// narrowing ends.
func (t *projectsPane) narrowTo(n narrowing) {
	t.mode = browsing
	t.scroll.moveTo(0)
	t.search.SetValue("")
	t.endNarrowing()
	if n.archived() && !t.showArchived {
		t.showArchived, t.archivedForNarrowing = true, true
	}
	t.narrowing = n
	t.reload(0)
}

// endNarrowing ends the narrowing, hiding archived Projects again if it
// was what showed them. The caller reloads.
func (t *projectsPane) endNarrowing() {
	if t.archivedForNarrowing {
		t.showArchived, t.archivedForNarrowing = false, false
	}
	t.narrowing = narrowing{}
}

func (t projectsPane) selected() (service.Project, bool) {
	visible := t.visible()
	if len(visible) == 0 {
		return service.Project{}, false
	}
	return visible[t.scroll.cursor], true
}

func (t projectsPane) Update(msg tea.Msg) (projectsPane, tea.Cmd) {
	switch msg := msg.(type) {
	case deleteProjectMsg:
		t.delete(msg)
		return t, nil
	case saveProjectMsg:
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

func (t projectsPane) updateBrowse(msg tea.Msg) (projectsPane, tea.Cmd) {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return t, nil
	}
	p, hasSelection := t.selected()
	if t.scroll.update(press, len(t.visible())) {
		return t, nil
	}
	switch {
	case key.Matches(press, keys.search):
		t.mode = searching
		return t, t.search.Focus()
	case key.Matches(press, keys.clearSearch):
		t.search.SetValue("")
		t.reload(p.ID)
	case key.Matches(press, keys.showArchived):
		t.showArchived, t.archivedForNarrowing = !t.showArchived, false
		t.reload(p.ID)
	case key.Matches(press, keys.narrowEntries) && hasSelection:
		n := narrowToProject(p)
		t.narrow = &n
	case key.Matches(press, keys.clearNarrowing) && t.narrowing.on():
		t.cleared = true
		t.endNarrowing()
		t.reload(p.ID)
	case key.Matches(press, keys.add):
		t.openForm(nil)
	case key.Matches(press, keys.edit) && hasSelection:
		t.openForm(&p)
	case key.Matches(press, keys.archive) && hasSelection:
		t.archive(p)
	case key.Matches(press, keys.restore) && hasSelection:
		t.restore(p)
	case key.Matches(press, keys.del) && hasSelection:
		t.asking = &confirmDialog{
			question: fmt.Sprintf("Delete project %q permanently?", p.Name),
			action:   "Delete",
			yes:      deleteProjectMsg{project: p, confirmed: true},
			no:       deleteProjectMsg{project: p},
		}
	}
	return t, nil
}

func (t projectsPane) updateSearch(msg tea.Msg) (projectsPane, tea.Cmd) {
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

// openForm opens the form to edit p, or to add a Project when p is nil.
func (t *projectsPane) openForm(p *service.Project) {
	clients, err := t.svc.ListClients(context.Background(), service.ClientFilter{})
	if err != nil {
		t.notices = []notice{{err.Error(), noticeError}}
		return
	}
	t.mode = editing
	t.form = newProjectForm(p, clients, t.defaultCurrency)
	if n := t.narrowing; p == nil && n.to == narrowClient {
		t.form = t.form.chooseClient(t.form.indexOf(&n.client))
	}
}

func (t projectsPane) updateForm(msg tea.Msg) (projectsPane, tea.Cmd) {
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

// save saves the form, as clientsPane.save does.
func (t projectsPane) save() (projectsPane, tea.Cmd) {
	if t.form.editing != nil {
		ch := t.form.changes()
		if ch == (service.ProjectChanges{}) {
			t.mode = browsing
			t.notices = []notice{{"No changes.", noticeInfo}}
			return t, nil
		}
		warnings, err := t.svc.CheckUpdateProject(context.Background(), t.form.editing.ID, ch)
		if err != nil {
			var cmd tea.Cmd
			t.form, cmd = t.form.showError(err)
			return t, cmd
		}
		if len(warnings) > 0 {
			t.asking = warningsDialog(warnings, saveProjectMsg{confirmed: true}, saveProjectMsg{})
			return t, nil
		}
	}
	return t.commit()
}

// commit sends the form to the service, as clientsPane.commit does.
func (t projectsPane) commit() (projectsPane, tea.Cmd) {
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
		t.form, cmd = t.form.showError(err)
		return t, cmd
	}

	t.mode, t.changed = browsing, true
	t.notices = []notice{{fmt.Sprintf("%s project %q with slug %s.", done, p.Name, p.Slug), noticeInfo}}
	t.reload(p.ID)
	return t, nil
}

func (t *projectsPane) archive(p service.Project) {
	if p.Archived() {
		t.notices = []notice{{fmt.Sprintf("Project %q is already archived.", p.Name), noticeInfo}}
		return
	}
	p, err := t.svc.ArchiveProject(context.Background(), p.ID)
	if err != nil {
		t.notices = []notice{{err.Error(), noticeError}}
		return
	}
	t.changed = true
	t.notices = []notice{{fmt.Sprintf("Archived project %q.", p.Name), noticeInfo}}
	t.reload(p.ID)
}

func (t *projectsPane) restore(p service.Project) {
	if !p.Archived() {
		t.notices = []notice{{fmt.Sprintf("Project %q is not archived.", p.Name), noticeInfo}}
		return
	}
	p, err := t.svc.RestoreProject(context.Background(), p.ID)
	if err != nil {
		t.notices = []notice{{"Can't restore: " + err.Error(), noticeError}}
		return
	}
	t.changed = true
	t.notices = []notice{{fmt.Sprintf("Restored project %q.", p.Name), noticeInfo}}
	t.reload(p.ID)
}

func (t *projectsPane) delete(msg deleteProjectMsg) {
	if !msg.confirmed {
		t.notices = []notice{{"Nothing was deleted.", noticeInfo}}
		return
	}
	p, err := t.svc.DeleteProject(context.Background(), msg.project.ID)
	if err != nil {
		t.notices = []notice{{"Can't delete: " + err.Error(), noticeError}}
		return
	}
	t.changed = true
	t.notices = []notice{{fmt.Sprintf("Deleted project %q.", p.Name), noticeInfo}}
	t.reload(0)
}

// shortHelp is the few keys most worth showing in the hint bar.
func (t projectsPane) shortHelp() []key.Binding {
	switch t.mode {
	case searching:
		return []key.Binding{keys.acceptSearch, keys.clearSearch}
	case editing:
		return t.form.help()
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
	bindings := []key.Binding{keys.up, keys.down, keys.top, keys.halfPageDown, keys.pageDown,
		keys.add, keys.edit, keys.narrowEntries, keys.archive, keys.restore, keys.del,
		keys.search, keys.showArchived}
	if t.narrowing.on() {
		bindings = append(bindings, keys.clearNarrowing)
	}
	if t.search.Value() != "" {
		bindings = append(bindings, keys.clearSearch)
	}
	return bindings
}

// View is the pane's content, as on clientsPane.
func (t projectsPane) View(width int) string {
	return stackList(t.above(), t.table(width), nil)
}

// above is what the pane shows above its list.
func (t projectsPane) above() []string {
	if t.mode == searching || t.search.Value() != "" {
		return []string{t.search.View()}
	}
	return nil
}

// fit scrolls the list to fit a pane with room for content height lines
// tall.
func (t *projectsPane) fit(height int) {
	t.scroll.fit(len(t.visible()), tableRows(height, t.above(), nil))
}

// position is the footer for the pane, such as "12 of 240".
func (t projectsPane) position() string {
	return t.scroll.position(len(t.visible()))
}

func (t projectsPane) formView() string {
	return t.form.View()
}

// table renders the visible Projects, one per row, with the selected one
// marked and archived ones dimmed.
func (t projectsPane) table(width int) string {
	visible := t.visible()
	query := strings.TrimSpace(t.search.Value())
	narrowed := t.narrowing.on()
	var empty string // what to say instead of an empty list
	switch {
	case len(visible) == 0 && narrowed && query == "" && t.showArchived:
		empty = fmt.Sprintf("No Projects for %q. Press n to add one, or x to show every Project.", t.narrowing.label())
	case len(visible) == 0 && narrowed && query == "":
		empty = fmt.Sprintf("No active Projects for %q. Press n to add one, or x to show every Project.", t.narrowing.label())
	case len(visible) == 0 && narrowed && len(t.projects) > 0:
		empty = fmt.Sprintf("No Projects for %q match %q. Press esc to clear the search, or x to show every Project.", t.narrowing.label(), query)
	case len(t.projects) == 0 && (t.showArchived || !t.hasArchived):
		empty = "No Projects yet. Press n to add one."
	case len(t.projects) == 0:
		empty = "No active Projects. Press n to add one, or . to show archived ones."
	case len(visible) == 0:
		empty = fmt.Sprintf("No Projects match %q.", query)
	}
	if empty != "" {
		return dimStyle.Render(wrap(empty, width))
	}

	const clientColumn = 1 // dimmed, so the Project names stand out
	header := []string{"NAME", "CLIENT"}
	if t.showArchived {
		header = append(header, "STATUS")
	}
	var rows [][]string
	for _, p := range visible {
		client := "Personal"
		if !p.Personal() {
			client = p.Client.Name
		}
		row := []string{p.Name, client}
		if t.showArchived {
			status := "active"
			if p.Archived() {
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
	return renderTable(header, rows, from, to, cursor, func(r int) bool { return visible[r].Archived() }, clientColumn)
}
