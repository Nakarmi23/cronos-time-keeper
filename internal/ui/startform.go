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

// The fields of the Start popup, in tab order.
const (
	startFieldDescription = iota
	startFieldProject
	startFieldBillable
	startFieldCount
)

var startFieldLabels = [startFieldCount]string{"Description", "Project", "Billable"}

// errNothingPicked is the Start popup's error when the Project picker's
// search matches nothing, not even No Project.
var errNothingPicked = errors.New("nothing matches the search; change it, or pick No Project")

// startForm is the Start popup: a Description, a Project picked with a
// projectPicker, and Billable, which starts as the picked Project's and
// is off, and fixed, for No Project. Like the other forms, it only
// collects input and leaves checking it to the service.
type startForm struct {
	description textinput.Model
	picker      projectPicker
	billable    bool
	// billableOf is the Project, by ID, or 0 for No Project, whose
	// Billable billable started as, so picking another resets it.
	billableOf int64
	focus      int
	fieldErr   [startFieldCount]string
	formErr    string
}

// newStartForm opens the popup with picker set up, its Billable the
// picked Project's.
func newStartForm(picker projectPicker) (startForm, tea.Cmd) {
	in := textinput.New()
	in.Prompt = ""
	in.Placeholder = "what you are working on (optional)"
	in.SetWidth(40)
	f := startForm{description: in, picker: picker, billableOf: -1}
	f = f.followProject()
	return f, f.description.Focus()
}

// followProject sets Billable to the picked Project's, when another is
// picked than the one it was set for.
func (f startForm) followProject() startForm {
	p, _ := f.picker.chosen()
	id := int64(0)
	if p != nil {
		id = p.ID
	}
	if id != f.billableOf {
		f.billable, f.billableOf = p != nil && p.Billable, id
	}
	return f
}

// billableFixed is whether Billable can't be changed: with No Project,
// or nothing, picked.
func (f startForm) billableFixed() bool {
	p, _ := f.picker.chosen()
	return p == nil
}

func (f startForm) Update(msg tea.Msg) (startForm, tea.Cmd) {
	press, isKey := msg.(tea.KeyPressMsg)
	if isKey {
		switch {
		case key.Matches(press, keys.nextField) && !(f.focus == startFieldProject && key.Matches(press, keys.pickNext)):
			return f.focusField((f.focus + 1) % startFieldCount)
		case key.Matches(press, keys.prevField) && !(f.focus == startFieldProject && key.Matches(press, keys.pickPrev)):
			return f.focusField((f.focus + startFieldCount - 1) % startFieldCount)
		}
	}
	var cmd tea.Cmd
	switch f.focus {
	case startFieldDescription:
		f.description, cmd = f.description.Update(msg)
	case startFieldProject:
		f.picker, cmd = f.picker.Update(msg)
		f = f.followProject()
	case startFieldBillable:
		if isKey && !f.billableFixed() && (key.Matches(press, keys.prevChoice) ||
			key.Matches(press, keys.nextChoice) || key.Matches(press, keys.toggleChoice)) {
			f.billable = !f.billable
		}
	}
	return f, cmd
}

func (f startForm) focusField(field int) (startForm, tea.Cmd) {
	f.description.Blur()
	f.picker.blur()
	f.focus = field
	switch field {
	case startFieldDescription:
		f.description.CursorEnd()
		return f, f.description.Focus()
	case startFieldProject:
		return f, f.picker.focus()
	}
	return f, nil
}

// newTimer is the form's input for StartTimer, or errNothingPicked.
func (f startForm) newTimer() (service.NewTimer, error) {
	p, ok := f.picker.chosen()
	if !ok {
		return service.NewTimer{}, errNothingPicked
	}
	in := service.NewTimer{Description: f.description.Value(), Billable: &f.billable}
	if p != nil {
		in.ProjectID = p.ID
	}
	return in, nil
}

// startFieldErrors maps the errors starting a Timer meets to the field
// they are about.
var startFieldErrors = []struct {
	err   error
	field int
}{
	{errNothingPicked, startFieldProject},
	{service.ErrArchived, startFieldProject},
	{service.ErrNotFound, startFieldProject},
	{service.ErrNotBillable, startFieldBillable},
}

// showError puts a failed start's error beside its field and moves there,
// or above the form when it is about no field in particular.
func (f startForm) showError(err error) (startForm, tea.Cmd) {
	f.fieldErr, f.formErr = [startFieldCount]string{}, ""
	for _, fe := range startFieldErrors {
		if errors.Is(err, fe.err) {
			f.fieldErr[fe.field] = err.Error()
			return f.focusField(fe.field)
		}
	}
	f.formErr = err.Error()
	return f, nil
}

// help is the keys that apply to the focused field.
func (f startForm) help() []key.Binding {
	start := keys.save
	start.SetHelp("enter", "start")
	bindings := []key.Binding{start, keys.nextField, keys.prevField}
	switch {
	case f.focus == startFieldProject:
		bindings = append(bindings, f.picker.help()...)
	case f.focus == startFieldBillable && !f.billableFixed():
		bindings = append(bindings, keys.prevChoice, keys.nextChoice)
	}
	return append(bindings, keys.cancel)
}

func (f startForm) View() string {
	lines := []string{headerStyle.Render("Start Timer"), ""}
	if f.formErr != "" {
		lines = append(lines, errorStyle.Render(f.formErr), "")
	}
	for i := range startFieldCount {
		label := labelStyle.Render(startFieldLabels[i])
		if i == f.focus {
			label = selectedStyle.Inherit(labelStyle).Render(startFieldLabels[i])
		}
		lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, label, f.fieldView(i)))
		if f.fieldErr[i] != "" {
			lines = append(lines, labelStyle.Render("")+errorStyle.Render(f.fieldErr[i]))
		}
	}
	return strings.Join(lines, "\n")
}

// fieldView renders a field's value.
func (f startForm) fieldView(field int) string {
	switch field {
	case startFieldProject:
		return f.picker.View(f.focus == field)
	case startFieldBillable:
		choice := "no"
		if f.billable {
			choice = "yes"
		}
		switch {
		case f.billableFixed():
			return choice + dimStyle.Render(fmt.Sprintf("  (never with %s)", noProjectChoice))
		case f.focus == field:
			return "← " + choice + " →"
		}
		return choice
	}
	return f.description.View()
}
