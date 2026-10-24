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
	projects     []service.Project // as loaded, before the filter and search
	clients      []service.Client  // every Client, for the filter
	filter       projectsFilter
	showArchived bool
	hasArchived  bool // whether any Project is archived, when none are shown
	search       textinput.Model
	scroll       scroller // the cursor, an index into visible(), and the rows in view
	form         projectForm
	notices      []notice
	// asking is a question for the root model to put to the user, as on
	// clientsPane.
	asking *confirmDialog
	// changed tells the root model that Projects were written, as on
	// clientsPane.
	changed bool
}

// projectsFilter narrows the Projects pane to one Client's Projects, or to
// Personal ones.
type projectsFilter struct {
	on       bool
	clientID int64 // 0 for Personal Projects
}

func (f projectsFilter) matches(p service.Project) bool {
	switch {
	case !f.on:
		return true
	case f.clientID == 0:
		return p.Personal()
	}
	return !p.Personal() && p.Client.ID == f.clientID
}

// deleteProjectMsg answers the question whether to delete project.
type deleteProjectMsg struct {
	project   service.Project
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

// capturesKeys is whether keys go into a text field, as on clientsPane.
func (t projectsPane) capturesKeys() bool {
	return t.mode == searching || t.mode == editing
}

// editing is whether the add or edit form is open.
func (t projectsPane) editing() bool {
	return t.mode == editing
}

// reload fetches the Projects and Clients again and keeps the Project with
// id selected, if it is still listed. A filter on a Client that is gone is
// cleared.
func (t *projectsPane) reload(id int64) {
	ctx := context.Background()
	projects, err := t.svc.ListProjects(ctx, service.ProjectFilter{IncludeArchived: t.showArchived})
	if err != nil {
		t.notices = append(t.notices, notice{err.Error(), noticeError})
		return
	}
	clients, err := t.svc.ListClients(ctx, service.ClientFilter{IncludeArchived: true})
	if err != nil {
		t.notices = append(t.notices, notice{err.Error(), noticeError})
		return
	}
	t.projects, t.clients = projects, clients
	t.hasArchived = false
	if len(projects) == 0 && !t.showArchived {
		all, err := t.svc.ListProjects(ctx, service.ProjectFilter{IncludeArchived: true})
		if err != nil {
			t.notices = append(t.notices, notice{err.Error(), noticeError})
			return
		}
		t.hasArchived = len(all) > 0
	}
	if t.filter.clientID != 0 && t.filterClient() == nil {
		t.filter = projectsFilter{}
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

// visible is the loaded Projects that pass the filter and match the
// search, by name or Slug, ignoring case.
func (t projectsPane) visible() []service.Project {
	query := strings.ToLower(strings.TrimSpace(t.search.Value()))
	var matches []service.Project
	for _, p := range t.projects {
		if t.filter.matches(p) &&
			(strings.Contains(strings.ToLower(p.Name), query) || strings.Contains(p.Slug, query)) {
			matches = append(matches, p)
		}
	}
	return matches
}

// filterClient is the Client the filter is on, or nil when it is off or on
// Personal Projects.
func (t projectsPane) filterClient() *service.Client {
	for i, c := range t.clients {
		if t.filter.clientID != 0 && c.ID == t.filter.clientID {
			return &t.clients[i]
		}
	}
	return nil
}

// filterLabel names what the filter is on.
func (t projectsPane) filterLabel() string {
	if c := t.filterClient(); c != nil {
		return c.Name
	}
	return "Personal"
}

// showClient filters the pane to c's Projects, with no search. For an
// archived Client, whose Projects are archived too, archived Projects are
// shown.
func (t *projectsPane) showClient(c service.Client) {
	t.mode, t.notices = browsing, nil
	t.scroll.moveTo(0)
	t.search.SetValue("")
	t.filter = projectsFilter{on: true, clientID: c.ID}
	t.showArchived = t.showArchived || c.Archived()
	t.reload(0)
}

// nextFilter moves the filter on to the next listed Client, then to
// Personal Projects, then off. Archived Clients are skipped unless archived
// Projects are shown, or the filter is on them.
func (t *projectsPane) nextFilter() {
	options := []projectsFilter{{}}
	for _, c := range t.clients {
		if t.showArchived || !c.Archived() || c.ID == t.filter.clientID {
			options = append(options, projectsFilter{on: true, clientID: c.ID})
		}
	}
	options = append(options, projectsFilter{on: true})
	next := 0
	for i, f := range options {
		if f == t.filter {
			next = (i + 1) % len(options)
		}
	}
	t.filter, t.notices = options[next], nil
	t.scroll.moveTo(0)
}

func (t projectsPane) selected() (service.Project, bool) {
	visible := t.visible()
	if len(visible) == 0 {
		return service.Project{}, false
	}
	return visible[t.scroll.cursor], true
}

func (t projectsPane) Update(msg tea.Msg) (projectsPane, tea.Cmd) {
	if msg, ok := msg.(deleteProjectMsg); ok {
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
		t.mode, t.notices = searching, nil
		return t, t.search.Focus()
	case key.Matches(press, keys.clearSearch):
		t.search.SetValue("")
		t.reload(p.ID)
	case key.Matches(press, keys.showArchived):
		t.showArchived = !t.showArchived
		t.notices = nil
		t.reload(p.ID)
	case key.Matches(press, keys.filterClient):
		t.nextFilter()
	case key.Matches(press, keys.clearFilter):
		t.filter, t.notices = projectsFilter{}, nil
		t.reload(p.ID)
	case key.Matches(press, keys.add):
		t.openForm(nil)
	case key.Matches(press, keys.editProject) && hasSelection:
		t.openForm(&p)
	case key.Matches(press, keys.archive) && hasSelection:
		t.archive(p)
	case key.Matches(press, keys.restore) && hasSelection:
		t.restore(p)
	case key.Matches(press, keys.del) && hasSelection:
		t.notices = nil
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
	t.mode, t.notices = editing, nil
	t.form = newProjectForm(p, clients, t.defaultCurrency)
	if c := t.filterClient(); p == nil && c != nil {
		t.form = t.form.chooseClient(t.form.indexOf(c))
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

// save sends the form to the service, as clientsPane.save does.
func (t projectsPane) save() (projectsPane, tea.Cmd) {
	ctx := context.Background()
	var (
		p        service.Project
		warnings []service.Warning
		err      error
		done     string
	)
	if t.form.editing == nil {
		p, err = t.svc.CreateProject(ctx, t.form.newProject())
		done = "Added"
	} else {
		ch := t.form.changes()
		if ch == (service.ProjectChanges{}) {
			t.mode = browsing
			t.notices = []notice{{"No changes.", noticeInfo}}
			return t, nil
		}
		p, warnings, err = t.svc.UpdateProject(ctx, t.form.editing.ID, ch)
		done = "Updated"
	}
	if err != nil {
		var cmd tea.Cmd
		t.form, cmd = t.form.showError(err)
		return t, cmd
	}

	t.mode, t.changed = browsing, true
	t.notices = []notice{{fmt.Sprintf("%s project %q with slug %s.", done, p.Name, p.Slug), noticeInfo}}
	for _, w := range warnings {
		t.notices = append(t.notices, notice{w.Message, noticeWarning})
	}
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

// help is the keys that apply to what is on screen.
func (t projectsPane) help() []key.Binding {
	switch t.mode {
	case searching:
		return []key.Binding{keys.acceptSearch, keys.clearSearch}
	case editing:
		return t.form.help()
	}
	bindings := []key.Binding{keys.up, keys.down, keys.top, keys.halfPageDown, keys.pageDown,
		keys.add, keys.editProject, keys.archive, keys.restore, keys.del, keys.search,
		keys.showArchived, keys.filterClient}
	if t.filter.on {
		bindings = append(bindings, keys.clearFilter)
	}
	if t.search.Value() != "" {
		bindings = append(bindings, keys.clearSearch)
	}
	return bindings
}

// View is the pane's content, as on clientsPane.
func (t projectsPane) View(width int) string {
	above, below := t.sections(width)
	return stackList(above, t.table(width), below)
}

// sections is what the pane shows above and below its list.
func (t projectsPane) sections(width int) (above, below []string) {
	if t.filter.on {
		above = append(above, headerStyle.Render("Client: ")+t.filterLabel())
	}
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
func (t *projectsPane) fit(width, height int) {
	above, below := t.sections(width)
	t.scroll.fit(len(t.visible()), tableRows(height, above, below))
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
	var empty string // what to say instead of an empty list
	switch {
	case len(visible) == 0 && t.filter.on && query == "" && t.showArchived:
		empty = fmt.Sprintf("No Projects for %q. Press n to add one.", t.filterLabel())
	case len(visible) == 0 && t.filter.on && query == "":
		empty = fmt.Sprintf("No active Projects for %q. Press n to add one.", t.filterLabel())
	case len(t.projects) == 0 && (t.showArchived || !t.hasArchived):
		empty = "No Projects yet. Press n to add one."
	case len(t.projects) == 0:
		empty = "No active Projects. Press n to add one, or v to show archived ones."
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
