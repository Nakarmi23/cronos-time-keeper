package ui

import (
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// The fields of a Project form, in tab order. Client and Billable are
// choices rather than text; Currency is shown only for a Personal Project.
const (
	projectFieldName = iota
	projectFieldSlug
	projectFieldClient
	projectFieldCurrency
	projectFieldRate
	projectFieldBillable
	projectFieldCount
)

var projectFieldLabels = [projectFieldCount]string{"Name", "Slug", "Client", "Currency", "Rate", "Billable"}

// personalChoice is the Client picker's option for a Personal Project.
const personalChoice = "No client (Personal)"

// projectForm adds a Project, or edits one when editing is set. Like
// clientForm, it only collects input and leaves checking it to the service.
type projectForm struct {
	editing *service.Project
	// inputs holds the text fields; those of the Client and Billable
	// choices are unused.
	inputs [projectFieldCount]textinput.Model
	// clients are the Client picker's options after Personal, and client
	// is the chosen one's index in them, or -1 for Personal.
	clients    []service.Client
	client     int
	billable   bool
	focus      int
	slugChosen bool // as on clientForm
	// billableChosen is whether the user set Billable. Until then, a new
	// Project's Billable follows its Client, as the service's default does.
	billableChosen bool
	fieldErr       [projectFieldCount]string
	formErr        string
}

// newProjectForm opens a form for editing, or for a new Project when it is
// nil. clients are the active Clients a Project can belong to.
func newProjectForm(editing *service.Project, clients []service.Client, defaultCurrency string) projectForm {
	f := projectForm{editing: editing, client: -1}
	placeholders := [projectFieldCount]string{"Website Redesign", "website-redesign", "", "USD", "", ""}
	for i := range f.inputs {
		in := textinput.New()
		in.Prompt = ""
		in.Placeholder = placeholders[i]
		in.SetWidth(40)
		f.inputs[i] = in
	}

	if editing == nil {
		f.clients = clients
		f.inputs[projectFieldCurrency].SetValue(defaultCurrency)
	} else {
		f.clients = clientsWith(clients, editing.Client)
		for i, v := range f.original() {
			f.inputs[i].SetValue(v)
		}
		f.client = f.indexOf(editing.Client)
		f.billable, f.billableChosen = editing.Billable, true
	}
	f = f.chooseClient(f.client)
	f.inputs[projectFieldName].CursorEnd()
	f.inputs[projectFieldName].Focus()
	return f
}

// clientsWith is clients with c added, when it is a Client that is not
// among them, such as an edited Project's archived Client.
func clientsWith(clients []service.Client, c *service.Client) []service.Client {
	if c == nil {
		return clients
	}
	for _, other := range clients {
		if other.ID == c.ID {
			return clients
		}
	}
	return append(clients[:len(clients):len(clients)], *c)
}

func (f projectForm) indexOf(c *service.Client) int {
	if c != nil {
		for i, other := range f.clients {
			if other.ID == c.ID {
				return i
			}
		}
	}
	return -1
}

// chosenClient is the Client picked, or nil for Personal.
func (f projectForm) chosenClient() *service.Client {
	if f.client < 0 {
		return nil
	}
	return &f.clients[f.client]
}

// chooseClient picks the Client at index i, or Personal for -1, and
// updates what depends on it.
func (f projectForm) chooseClient(i int) projectForm {
	f.client = i
	c := f.chosenClient()
	if !f.billableChosen {
		f.billable = c != nil
	}
	f.inputs[projectFieldRate].Placeholder = "optional, e.g. 80"
	if c != nil && c.DefaultRate != nil {
		f.inputs[projectFieldRate].Placeholder = fmt.Sprintf("optional, else the client's %s", c.DefaultRate)
	}
	return f
}

// original is what each text field held when an edit form opened.
func (f projectForm) original() [projectFieldCount]string {
	p := f.editing
	rate := ""
	if p.Rate != nil {
		rate = p.Rate.String()
	}
	var v [projectFieldCount]string
	v[projectFieldName], v[projectFieldSlug], v[projectFieldCurrency], v[projectFieldRate] = p.Name, p.Slug, p.Currency, rate
	return v
}

func (f projectForm) value(field int) string {
	return f.inputs[field].Value()
}

// shown is whether field is on the form: Currency is only for a Personal
// Project.
func (f projectForm) shown(field int) bool {
	return field != projectFieldCurrency || f.chosenClient() == nil
}

// choosing is whether the focused field is a choice rather than text.
func (f projectForm) choosing() bool {
	return f.focus == projectFieldClient || f.focus == projectFieldBillable
}

func (f projectForm) Update(msg tea.Msg) (projectForm, tea.Cmd) {
	if msg, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(msg, keys.nextField):
			return f.focusField(f.step(1))
		case key.Matches(msg, keys.prevField):
			return f.focusField(f.step(-1))
		}
		if f.choosing() {
			return f.updateChoice(msg), nil
		}
	}

	before := f.value(f.focus)
	var cmd tea.Cmd
	f.inputs[f.focus], cmd = f.inputs[f.focus].Update(msg)
	if f.value(f.focus) == before {
		return f, cmd
	}
	switch {
	case f.focus == projectFieldSlug:
		f.slugChosen = true
	case f.focus == projectFieldName && f.editing == nil && !f.slugChosen:
		f.inputs[projectFieldSlug].SetValue(service.SuggestProjectSlug(f.value(projectFieldName)))
	}
	return f, cmd
}

// updateChoice changes the focused choice on a left, right or space press.
func (f projectForm) updateChoice(press tea.KeyPressMsg) projectForm {
	step := 0
	switch {
	case key.Matches(press, keys.prevChoice):
		step = -1
	case key.Matches(press, keys.nextChoice), key.Matches(press, keys.toggleChoice):
		step = 1
	default:
		return f
	}
	if f.focus == projectFieldBillable {
		f.billable, f.billableChosen = !f.billable, true
		return f
	}
	// The picker's options are Personal, at -1, then the Clients.
	n := len(f.clients) + 1
	return f.chooseClient((f.client+1+step+n)%n - 1)
}

// step is the shown field dir fields away from the focused one, wrapping
// around.
func (f projectForm) step(dir int) int {
	field := f.focus
	for {
		field = (field + dir + projectFieldCount) % projectFieldCount
		if f.shown(field) {
			return field
		}
	}
}

func (f projectForm) focusField(field int) (projectForm, tea.Cmd) {
	f.inputs[f.focus].Blur()
	f.focus = field
	if f.choosing() {
		return f, nil
	}
	f.inputs[field].CursorEnd()
	return f, f.inputs[field].Focus()
}

// newProject is the form's input for CreateProject. A Slug the user never
// typed is left for the service to generate, and a Billable never set for
// it to default.
func (f projectForm) newProject() service.NewProject {
	in := service.NewProject{
		Name: f.value(projectFieldName),
		Rate: f.value(projectFieldRate),
	}
	if c := f.chosenClient(); c != nil {
		in.ClientID = c.ID
	} else {
		in.Currency = f.value(projectFieldCurrency)
	}
	if f.slugChosen {
		in.Slug = f.value(projectFieldSlug)
	}
	if f.billableChosen {
		in.Billable = &f.billable
	}
	return in
}

// changes is the form's input for UpdateProject: only what differs from the
// Project as it was. A Currency is only sent for a Project that ends up
// Personal, and when unchanged it is left out, so a Project made Personal
// keeps its old Client's Currency, as the service does.
func (f projectForm) changes() service.ProjectChanges {
	orig := f.original()
	changed := func(field int) *string {
		v := f.value(field)
		if strings.TrimSpace(v) == orig[field] {
			return nil
		}
		return &v
	}
	ch := service.ProjectChanges{
		Name: changed(projectFieldName),
		Slug: changed(projectFieldSlug),
		Rate: changed(projectFieldRate),
	}
	c := f.chosenClient()
	if c == nil {
		ch.Currency = changed(projectFieldCurrency)
	}
	if f.indexOf(c) != f.indexOf(f.editing.Client) {
		id := int64(0)
		if c != nil {
			id = c.ID
		}
		ch.ClientID = &id
	}
	if f.billable != f.editing.Billable {
		ch.Billable = &f.billable
	}
	return ch
}

// projectFieldErrors maps the service's validation errors to the field
// they are about.
var projectFieldErrors = []struct {
	err   error
	field int
}{
	{service.ErrInvalidName, projectFieldName},
	{service.ErrDuplicateName, projectFieldName},
	{service.ErrInvalidSlug, projectFieldSlug},
	{service.ErrDuplicateSlug, projectFieldSlug},
	{service.ErrArchived, projectFieldClient},
	{service.ErrNotFound, projectFieldClient},
	{service.ErrInvalidCurrency, projectFieldCurrency},
	{service.ErrInvalidRate, projectFieldRate},
}

// showError puts a failed save's error beside its field and moves there,
// or above the form when it is about no field in particular.
func (f projectForm) showError(err error) (projectForm, tea.Cmd) {
	f.fieldErr, f.formErr = [projectFieldCount]string{}, ""
	for _, fe := range projectFieldErrors {
		if errors.Is(err, fe.err) && f.shown(fe.field) {
			f.fieldErr[fe.field] = err.Error()
			return f.focusField(fe.field)
		}
	}
	f.formErr = err.Error()
	return f, nil
}

// help is the keys that apply to the focused field.
func (f projectForm) help() []key.Binding {
	bindings := []key.Binding{keys.save, keys.nextField, keys.prevField}
	if f.choosing() {
		bindings = append(bindings, keys.prevChoice, keys.nextChoice)
	}
	return append(bindings, keys.cancel)
}

func (f projectForm) View() string {
	title := "Add project"
	if f.editing != nil {
		title = fmt.Sprintf("Edit project %q", f.editing.Name)
	}
	lines := []string{headerStyle.Render(title), ""}
	if f.formErr != "" {
		lines = append(lines, errorStyle.Render(f.formErr), "")
	}
	for i := range projectFieldCount {
		if !f.shown(i) {
			continue
		}
		label := labelStyle.Render(projectFieldLabels[i])
		if i == f.focus {
			label = selectedStyle.Inherit(labelStyle).Render(projectFieldLabels[i])
		}
		lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, label, f.fieldView(i)))
		if f.fieldErr[i] != "" {
			lines = append(lines, labelStyle.Render("")+errorStyle.Render(f.fieldErr[i]))
		}
	}
	return strings.Join(lines, "\n")
}

// fieldView renders a field's value: a text input, or a choice between
// arrows when it has focus.
func (f projectForm) fieldView(field int) string {
	var choice string
	switch field {
	case projectFieldClient:
		choice = personalChoice
		if c := f.chosenClient(); c != nil {
			choice = c.Name
			if c.Archived() {
				choice += " (archived)"
			}
		}
	case projectFieldBillable:
		choice = "no"
		if f.billable {
			choice = "yes"
		}
	default:
		return f.inputs[field].View()
	}
	if field == f.focus {
		return "← " + choice + " →"
	}
	return choice
}
