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

// projectsTab lists Projects, of every Client and Personal ones, and
// archives, restores and deletes them through the service, as clientsTab
// does for Clients.
type projectsTab struct {
	svc *service.Service

	mode         listMode
	projects     []service.Project // as loaded, before the search
	showArchived bool
	search       textinput.Model
	cursor       int // index into visible()
	notices      []notice
	// asking is a question for the root model to put to the user, as on
	// clientsTab.
	asking *confirmDialog
}

// deleteProjectMsg answers the question whether to delete project.
type deleteProjectMsg struct {
	project   service.Project
	confirmed bool
}

func newProjectsTab(svc *service.Service) projectsTab {
	search := textinput.New()
	search.Prompt = "/"
	search.Placeholder = "name or slug"
	t := projectsTab{svc: svc, search: search}
	t.reload(0)
	return t
}

// capturesKeys is whether keys go into a text field, as on clientsTab.
func (t projectsTab) capturesKeys() bool {
	return t.mode == searching || t.mode == editing
}

// reload fetches the Projects again and keeps the one with id selected, if
// it is still listed.
func (t *projectsTab) reload(id int64) {
	projects, err := t.svc.ListProjects(context.Background(), service.ProjectFilter{IncludeArchived: t.showArchived})
	if err != nil {
		t.notices = append(t.notices, notice{err.Error(), noticeError})
		return
	}
	t.projects = projects
	for i, p := range t.visible() {
		if p.ID == id {
			t.cursor = i
			return
		}
	}
	t.cursor = min(t.cursor, max(len(t.visible())-1, 0))
}

// visible is the loaded Projects that match the search, by name or Slug,
// ignoring case.
func (t projectsTab) visible() []service.Project {
	query := strings.ToLower(strings.TrimSpace(t.search.Value()))
	if query == "" {
		return t.projects
	}
	var matches []service.Project
	for _, p := range t.projects {
		if strings.Contains(strings.ToLower(p.Name), query) || strings.Contains(p.Slug, query) {
			matches = append(matches, p)
		}
	}
	return matches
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
	if t.mode == searching {
		return t.updateSearch(msg)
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
	if t.mode == searching {
		return []key.Binding{keys.acceptSearch, keys.clearSearch}
	}
	bindings := []key.Binding{keys.up, keys.down, keys.archive, keys.restore, keys.del, keys.search,
		keys.showArchived}
	if t.search.Value() != "" {
		bindings = append(bindings, keys.clearSearch)
	}
	return bindings
}

func (t projectsTab) View() string {
	var sections []string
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
	switch {
	case len(t.projects) == 0 && t.showArchived:
		return dimStyle.Render("No projects yet.")
	case len(t.projects) == 0:
		return dimStyle.Render("No active projects. Press v to show archived ones.")
	case len(visible) == 0:
		return dimStyle.Render(fmt.Sprintf("No projects match %q.", strings.TrimSpace(t.search.Value())))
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
