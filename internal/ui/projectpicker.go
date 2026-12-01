package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// noProjectChoice is the Project picker's option for no Project.
const noProjectChoice = "No Project"

// pickerRows is how many of the picker's options it shows at once.
const pickerRows = 5

// projectPicker picks a Project, or No Project, for time to be tracked
// against, searching the active Projects by name, Slug and Client name
// as it is typed into. It is a field of a form: the form passes it keys
// while it has focus, and shows its View beside the field's label. The
// Start popup uses it, and so can any form that puts an Entry on a
// Project.
type projectPicker struct {
	projects []service.Project // the options after No Project
	query    textinput.Model
	cursor   int // the chosen option, an index into options()
}

// newProjectPicker is a picker over projects, the active ones, with chosen
// picked, or No Project when it is nil, and the search set to query. A
// chosen Project that is not among projects, such as an archived one, is
// added to them, so the service can say why it can't be used.
func newProjectPicker(projects []service.Project, chosen *service.Project, query string) projectPicker {
	in := textinput.New()
	in.Prompt = "/"
	in.Placeholder = "project, client or slug"
	in.SetWidth(30)
	in.SetValue(query)
	p := projectPicker{projects: projects, query: in}
	if chosen != nil {
		found := false
		for _, other := range projects {
			found = found || other.ID == chosen.ID
		}
		if !found {
			p.projects = append(projects[:len(projects):len(projects)], *chosen)
		}
	}
	for i, o := range p.options() {
		if (o == nil) == (chosen == nil) && (o == nil || o.ID == chosen.ID) {
			p.cursor = i
			break
		}
	}
	return p
}

// options is what the search matches: No Project, then the Projects,
// in their order.
func (p projectPicker) options() []*service.Project {
	query := strings.ToLower(strings.TrimSpace(p.query.Value()))
	var options []*service.Project
	if strings.Contains(strings.ToLower(noProjectChoice), query) {
		options = append(options, nil)
	}
	for i := range p.projects {
		pr := &p.projects[i]
		for _, name := range []string{pr.Name, pr.Slug, projectOwner(*pr)} {
			if strings.Contains(strings.ToLower(name), query) {
				options = append(options, pr)
				break
			}
		}
	}
	return options
}

// projectOwner is a Project's Client's name, or Personal.
func projectOwner(p service.Project) string {
	if p.Personal() {
		return "Personal"
	}
	return p.Client.Name
}

// chosen is the Project picked, nil for No Project, and whether anything
// is: nothing is when nothing matches the search.
func (p projectPicker) chosen() (*service.Project, bool) {
	options := p.options()
	if p.cursor >= len(options) {
		return nil, false
	}
	return options[p.cursor], true
}

// focus focuses the search, for typing into.
func (p *projectPicker) focus() tea.Cmd {
	p.query.CursorEnd()
	return p.query.Focus()
}

// blur stops the search taking keys.
func (p *projectPicker) blur() {
	p.query.Blur()
}

// Update moves the choice on ↑/↓ (or ctrl+p/ctrl+n) and searches on any
// other key, choosing the first match.
func (p projectPicker) Update(msg tea.Msg) (projectPicker, tea.Cmd) {
	if press, ok := msg.(tea.KeyPressMsg); ok {
		n := len(p.options())
		switch {
		case key.Matches(press, keys.pickPrev):
			p.cursor = max(p.cursor-1, 0)
			return p, nil
		case key.Matches(press, keys.pickNext):
			p.cursor = min(p.cursor+1, max(n-1, 0))
			return p, nil
		}
	}
	before := p.query.Value()
	var cmd tea.Cmd
	p.query, cmd = p.query.Update(msg)
	if p.query.Value() != before {
		p.cursor = 0
	}
	return p, cmd
}

// help is the picker's own keys.
func (p projectPicker) help() []key.Binding {
	return []key.Binding{keys.pickNext}
}

// View is the chosen option, with its Client dim, or with focus the search
// and below it a few of the options around the chosen one.
func (p projectPicker) View(focused bool) string {
	if !focused {
		chosen, ok := p.chosen()
		if !ok {
			return dimStyle.Render("nothing matches")
		}
		return optionLabel(chosen, false)
	}
	options := p.options()
	lines := []string{p.query.View()}
	if len(options) == 0 {
		return strings.Join(append(lines, dimStyle.Render("No Project matches.")), "\n")
	}
	from := min(max(p.cursor-pickerRows/2, 0), max(len(options)-pickerRows, 0))
	for i := from; i < min(from+pickerRows, len(options)); i++ {
		bar := "  "
		if i == p.cursor {
			bar = selectedStyle.Render("▌ ")
		}
		lines = append(lines, bar+optionLabel(options[i], i == p.cursor))
	}
	if rest := len(options) - from - pickerRows; rest > 0 {
		lines = append(lines, dimStyle.Render("  …"))
	}
	return strings.Join(lines, "\n")
}

// optionLabel is a picker option: the Project's name, marked when it is
// archived, with its Client or Personal dim, or No Project.
func optionLabel(p *service.Project, chosen bool) string {
	style := lipgloss.NewStyle()
	if chosen {
		style = selectedStyle
	}
	if p == nil {
		return style.Render(noProjectChoice)
	}
	name := p.Name
	if p.Archived() {
		name += " (archived)"
	}
	return style.Render(name) + dimStyle.Render("  "+projectOwner(*p))
}
