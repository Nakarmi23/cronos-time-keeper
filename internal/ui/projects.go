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

// projectsTab lists Projects, of every Client and Personal ones, and adds,
// edits, archives, restores and deletes them through the service, as
// clientsTab does for Clients.
type projectsTab struct {
	svc             *service.Service
	defaultCurrency string

	mode         listMode
	projects     []service.Project // as loaded, before the filter and search
	clients      []service.Client  // every Client, for the filter
	filter       projectsFilter
	showArchived bool
	search       textinput.Model
	cursor       int // index into visible()
	form         projectForm
	notices      []notice
	// asking is a question for the root model to put to the user, as on
	// clientsTab.
	asking *confirmDialog
}

// projectsFilter narrows the Projects tab to one Client's Projects, or to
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

func newProjectsTab(svc *service.Service, defaultCurrency string) projectsTab {
	search := textinput.New()
	search.Prompt = "/"
	search.Placeholder = "name or slug"
	t := projectsTab{svc: svc, defaultCurrency: defaultCurrency, search: search}
	t.reload(0)
	return t
}

// capturesKeys is whether keys go into a text field, as on clientsTab.
func (t projectsTab) capturesKeys() bool {
	return t.mode == searching || t.mode == editing
}

// reload fetches the Projects and Clients again and keeps the Project with
// id selected, if it is still listed. A filter on a Client that is gone is
// cleared.
func (t *projectsTab) reload(id int64) {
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
	if t.filter.clientID != 0 && t.filterClient() == nil {
		t.filter = projectsFilter{}
	}
	for i, p := range t.visible() {
		if p.ID == id {
			t.cursor = i
			return
		}
	}
	t.cursor = min(t.cursor, max(len(t.visible())-1, 0))
}

// visible is the loaded Projects that pass the filter and match the
// search, by name or Slug, ignoring case.
func (t projectsTab) visible() []service.Project {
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
func (t projectsTab) filterClient() *service.Client {
	for i, c := range t.clients {
		if t.filter.clientID != 0 && c.ID == t.filter.clientID {
			return &t.clients[i]
		}
	}
	return nil
}

// filterLabel names what the filter is on.
func (t projectsTab) filterLabel() string {
	if c := t.filterClient(); c != nil {
		return c.Name
	}
	return "— (Personal)"
}

// showClient filters the tab to c's Projects, with no search. For an
// archived Client, whose Projects are archived too, archived Projects are
// shown.
func (t *projectsTab) showClient(c service.Client) {
	t.mode, t.notices, t.cursor = browsing, nil, 0
	t.search.SetValue("")
	t.filter = projectsFilter{on: true, clientID: c.ID}
	t.showArchived = t.showArchived || c.Archived()
	t.reload(0)
}

// nextFilter moves the filter on to the next listed Client, then to
// Personal Projects, then off. Archived Clients are skipped unless archived
// Projects are shown, or the filter is on them.
func (t *projectsTab) nextFilter() {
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
	t.filter, t.cursor, t.notices = options[next], 0, nil
}

func (t projectsTab) selected() (service.Project, bool) {
	visible := t.visible()
	if len(visible) == 0 {
		return service.Project{}, false
	}
	return visible[t.cursor], true
}

func (t projectsTab) Update(msg tea.Msg) (projectsTab, tea.Cmd) {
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

func (t projectsTab) updateBrowse(msg tea.Msg) (projectsTab, tea.Cmd) {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return t, nil
	}
	p, hasSelection := t.selected()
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

func (t projectsTab) updateSearch(msg tea.Msg) (projectsTab, tea.Cmd) {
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

// openForm opens the form to edit p, or to add a Project when p is nil.
func (t *projectsTab) openForm(p *service.Project) {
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

func (t projectsTab) updateForm(msg tea.Msg) (projectsTab, tea.Cmd) {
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

// save sends the form to the service, as clientsTab.save does.
func (t projectsTab) save() (projectsTab, tea.Cmd) {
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

	t.mode = browsing
	t.notices = []notice{{fmt.Sprintf("%s project %q with slug %s.", done, p.Name, p.Slug), noticeInfo}}
	for _, w := range warnings {
		t.notices = append(t.notices, notice{w.Message, noticeWarning})
	}
	t.reload(p.ID)
	return t, nil
}

func (t *projectsTab) archive(p service.Project) {
	if p.Archived() {
		t.notices = []notice{{fmt.Sprintf("Project %q is already archived.", p.Name), noticeInfo}}
		return
	}
	p, err := t.svc.ArchiveProject(context.Background(), p.ID)
	if err != nil {
		t.notices = []notice{{err.Error(), noticeError}}
		return
	}
	t.notices = []notice{{fmt.Sprintf("Archived project %q.", p.Name), noticeInfo}}
	t.reload(p.ID)
}

func (t *projectsTab) restore(p service.Project) {
	if !p.Archived() {
		t.notices = []notice{{fmt.Sprintf("Project %q is not archived.", p.Name), noticeInfo}}
		return
	}
	p, err := t.svc.RestoreProject(context.Background(), p.ID)
	if err != nil {
		t.notices = []notice{{"Can't restore: " + err.Error(), noticeError}}
		return
	}
	t.notices = []notice{{fmt.Sprintf("Restored project %q.", p.Name), noticeInfo}}
	t.reload(p.ID)
}

func (t *projectsTab) delete(msg deleteProjectMsg) {
	if !msg.confirmed {
		t.notices = []notice{{"Nothing was deleted.", noticeInfo}}
		return
	}
	p, err := t.svc.DeleteProject(context.Background(), msg.project.ID)
	if err != nil {
		t.notices = []notice{{"Can't delete: " + err.Error(), noticeError}}
		return
	}
	t.notices = []notice{{fmt.Sprintf("Deleted project %q.", p.Name), noticeInfo}}
	t.reload(0)
}

// help is the keys that apply to what is on screen.
func (t projectsTab) help() []key.Binding {
	switch t.mode {
	case searching:
		return []key.Binding{keys.acceptSearch, keys.clearSearch}
	case editing:
		return t.form.help()
	}
	bindings := []key.Binding{keys.up, keys.down, keys.add, keys.editProject, keys.archive, keys.restore, keys.del, keys.search,
		keys.showArchived, keys.filterClient}
	if t.filter.on {
		bindings = append(bindings, keys.clearFilter)
	}
	if t.search.Value() != "" {
		bindings = append(bindings, keys.clearSearch)
	}
	return bindings
}

func (t projectsTab) View() string {
	if t.mode == editing {
		return t.form.View()
	}

	var sections []string
	if t.filter.on {
		sections = append(sections, headerStyle.Render("Client: ")+t.filterLabel())
	}
	if t.mode == searching || t.search.Value() != "" {
		sections = append(sections, t.search.View())
	}
	sections = append(sections, t.table())
	if len(t.notices) > 0 {
		sections = append(sections, renderNotices(t.notices))
	}
	return strings.Join(sections, "\n\n")
}

// table renders the visible Projects, one per row, with the selected one
// marked and archived ones dimmed.
func (t projectsTab) table() string {
	visible := t.visible()
	query := strings.TrimSpace(t.search.Value())
	switch {
	case len(visible) == 0 && t.filter.on && query == "" && t.showArchived:
		return dimStyle.Render(fmt.Sprintf("No projects for %q. Press n to add one.", t.filterLabel()))
	case len(visible) == 0 && t.filter.on && query == "":
		return dimStyle.Render(fmt.Sprintf("No active projects for %q. Press n to add one.", t.filterLabel()))
	case len(t.projects) == 0 && t.showArchived:
		return dimStyle.Render("No projects yet. Press n to add one.")
	case len(t.projects) == 0:
		return dimStyle.Render("No active projects. Press n to add one, or v to show archived ones.")
	case len(visible) == 0:
		return dimStyle.Render(fmt.Sprintf("No projects match %q.", query))
	}

	header := []string{"NAME", "SLUG", "CLIENT", "CURRENCY", "RATE", "BILLABLE"}
	if t.showArchived {
		header = append(header, "STATUS")
	}
	var rows [][]string
	for _, p := range visible {
		client := "—"
		if !p.Personal() {
			client = p.Client.Name
		}
		rate := "not billable yet"
		if r := p.EffectiveRate(); r != nil {
			rate = r.String()
		}
		billable := "no"
		if p.Billable {
			billable = "yes"
		}
		row := []string{p.Name, p.Slug, client, p.Currency, rate, billable}
		if t.showArchived {
			status := "active"
			if p.Archived() {
				status = "archived"
			}
			row = append(row, status)
		}
		rows = append(rows, row)
	}
	cursor := t.cursor
	if t.mode == searching {
		cursor = -1
	}
	return renderTable(header, rows, cursor, func(r int) bool { return visible[r].Archived() })
}
