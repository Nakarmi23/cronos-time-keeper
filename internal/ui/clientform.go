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

// The fields of a Client form, in tab order.
const (
	fieldName = iota
	fieldSlug
	fieldCurrency
	fieldRate
	fieldNotes
	fieldCount
)

var fieldLabels = [fieldCount]string{"Name", "Slug", "Currency", "Default Rate", "Notes"}

// clientForm adds a Client, or edits one when editing is set. It only
// collects text; the service checks it on save, and its errors are shown
// beside the field they are about.
type clientForm struct {
	editing *service.Client
	inputs  [fieldCount]textinput.Model
	focus   int
	// slugChosen is whether the user typed a Slug. Until then, a new
	// Client's Slug follows its name and the service generates it on save.
	slugChosen bool
	fieldErr   [fieldCount]string
	formErr    string
}

func newClientForm(editing *service.Client, defaultCurrency string) clientForm {
	f := clientForm{editing: editing}
	placeholders := [fieldCount]string{"Acme Corp", "acme-corp", "USD", "optional, e.g. 60.50", "optional"}
	for i := range f.inputs {
		in := textinput.New()
		in.Prompt = ""
		in.Placeholder = placeholders[i]
		in.SetWidth(40)
		f.inputs[i] = in
	}
	if editing != nil {
		for i, v := range f.original() {
			f.inputs[i].SetValue(v)
		}
	} else {
		f.inputs[fieldCurrency].SetValue(defaultCurrency)
	}
	f.inputs[fieldName].CursorEnd()
	f.inputs[fieldName].Focus()
	return f
}

// original is what each field held when an edit form opened.
func (f clientForm) original() [fieldCount]string {
	c := f.editing
	rate := ""
	if c.DefaultRate != nil {
		rate = c.DefaultRate.String()
	}
	return [fieldCount]string{c.Name, c.Slug, c.Currency, rate, c.Notes}
}

func (f clientForm) value(field int) string {
	return f.inputs[field].Value()
}

func (f clientForm) Update(msg tea.Msg) (clientForm, tea.Cmd) {
	if msg, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(msg, keys.nextField):
			return f.focusField((f.focus + 1) % fieldCount)
		case key.Matches(msg, keys.prevField):
			return f.focusField((f.focus + fieldCount - 1) % fieldCount)
		}
	}

	before := f.value(f.focus)
	var cmd tea.Cmd
	f.inputs[f.focus], cmd = f.inputs[f.focus].Update(msg)
	if f.value(f.focus) == before {
		return f, cmd
	}
	switch {
	case f.focus == fieldSlug:
		f.slugChosen = true
	case f.focus == fieldName && f.editing == nil && !f.slugChosen:
		f.inputs[fieldSlug].SetValue(service.SuggestClientSlug(f.value(fieldName)))
	}
	return f, cmd
}

func (f clientForm) focusField(field int) (clientForm, tea.Cmd) {
	f.inputs[f.focus].Blur()
	f.focus = field
	f.inputs[field].CursorEnd()
	return f, f.inputs[field].Focus()
}

// newClient is the form's input for CreateClient. A Slug the user never
// typed is left for the service to generate, so it can add a suffix if it
// is taken.
func (f clientForm) newClient() service.NewClient {
	in := service.NewClient{
		Name:        f.value(fieldName),
		Currency:    f.value(fieldCurrency),
		DefaultRate: f.value(fieldRate),
		Notes:       f.value(fieldNotes),
	}
	if f.slugChosen {
		in.Slug = f.value(fieldSlug)
	}
	return in
}

// changes is the form's input for UpdateClient: only the fields that differ
// from the Client as it was, so an untouched Default Rate keeps its number
// through a Currency change, as the service does on the CLI.
func (f clientForm) changes() service.ClientChanges {
	orig := f.original()
	changed := func(field int) *string {
		v := f.value(field)
		if strings.TrimSpace(v) == orig[field] {
			return nil
		}
		return &v
	}
	return service.ClientChanges{
		Name:        changed(fieldName),
		Slug:        changed(fieldSlug),
		Currency:    changed(fieldCurrency),
		DefaultRate: changed(fieldRate),
		Notes:       changed(fieldNotes),
	}
}

// fieldErrors maps the service's validation errors to the field they are
// about.
var fieldErrors = []struct {
	err   error
	field int
}{
	{service.ErrInvalidName, fieldName},
	{service.ErrDuplicateName, fieldName},
	{service.ErrInvalidSlug, fieldSlug},
	{service.ErrDuplicateSlug, fieldSlug},
	{service.ErrInvalidCurrency, fieldCurrency},
	{service.ErrInvalidRate, fieldRate},
}

// showError puts a failed save's error beside its field and moves there,
// or above the form when it is about no field in particular.
func (f clientForm) showError(err error) (clientForm, tea.Cmd) {
	f.fieldErr, f.formErr = [fieldCount]string{}, ""
	for _, fe := range fieldErrors {
		if errors.Is(err, fe.err) {
			f.fieldErr[fe.field] = err.Error()
			return f.focusField(fe.field)
		}
	}
	f.formErr = err.Error()
	return f, nil
}

func (f clientForm) View() string {
	title := "Add client"
	if f.editing != nil {
		title = fmt.Sprintf("Edit client %q", f.editing.Name)
	}
	lines := []string{headerStyle.Render(title), ""}
	if f.formErr != "" {
		lines = append(lines, errorStyle.Render(f.formErr), "")
	}
	for i, in := range f.inputs {
		label := labelStyle.Render(fieldLabels[i])
		if i == f.focus {
			label = selectedStyle.Inherit(labelStyle).Render(fieldLabels[i])
		}
		lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, label, in.View()))
		if f.fieldErr[i] != "" {
			lines = append(lines, labelStyle.Render("")+errorStyle.Render(f.fieldErr[i]))
		}
	}
	return strings.Join(lines, "\n")
}
