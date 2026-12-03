package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/timeinput"
)

// The fields of the Entry form, in tab order. Project and Billable are
// choices rather than text; End is hidden for the running Timer.
const (
	entryFieldDescription = iota
	entryFieldProject
	entryFieldDate
	entryFieldStart
	entryFieldEnd
	entryFieldBillable
	entryFieldCount
)

var entryFieldLabels = [entryFieldCount]string{"Description", "Project", "Date", "Start", "End", "Billable"}

// entryForm adds an Entry, or edits one when editing is set. Its Project
// is picked with a projectPicker, and its Billable follows the Project
// picked, as on the Start popup. Its Date, Start and End are read as the
// CLI reads them; whether they make sense is left to the service.
type entryForm struct {
	editing *service.Entry
	// inputs holds the text fields; those of Project and Billable are
	// unused.
	inputs     [entryFieldCount]textinput.Model
	picker     projectPicker
	billable   bool
	billableOf int64 // as on startForm
	dateLayout string
	timeLayout config.TimeLayout
	focus      int
	fieldErr   [entryFieldCount]string
	formErr    string
}

// fieldError is a value typed into a field that can't be read.
type fieldError struct {
	field int
	err   error
}

func (e fieldError) Error() string { return e.err.Error() }

// newEntryForm opens a form for editing, or for a new Entry when it is
// nil, with picker set up. Dates are shown in dateLayout and times in
// timeLayout, and a new Entry is on now's day.
func newEntryForm(editing *service.Entry, picker projectPicker, dateLayout string, timeLayout config.TimeLayout, now time.Time) (entryForm, tea.Cmd) {
	f := entryForm{editing: editing, picker: picker, dateLayout: dateLayout, timeLayout: timeLayout, billableOf: -1}
	placeholders := [entryFieldCount]string{
		entryFieldDescription: "what you did, e.g. Fix login bug",
		entryFieldDate:        "today, yesterday or " + now.Local().Format(dateLayout),
		entryFieldStart:       f.startHint(),
		entryFieldEnd:         f.endHint(),
	}
	for i := range f.inputs {
		in := textinput.New()
		in.Prompt = ""
		in.Placeholder = placeholders[i]
		in.SetWidth(40)
		f.inputs[i] = in
	}
	if editing == nil {
		f.inputs[entryFieldDate].SetValue(now.Local().Format(dateLayout))
		f = f.followProject()
	} else {
		for i, v := range f.original() {
			f.inputs[i].SetValue(v)
		}
		f.billable, f.billableOf = editing.Billable, entryProjectID(*editing)
	}
	f.inputs[entryFieldDescription].CursorEnd()
	return f, f.inputs[entryFieldDescription].Focus()
}

// entryProjectID is the ID of e's Project, or 0 when it has none.
func entryProjectID(e service.Entry) int64 {
	if e.Project == nil {
		return 0
	}
	return e.Project.ID
}

// original is what each text field held when an edit form opened. An
// End on a later day than the Start is shown as +duration, so it reads
// back the same.
func (f entryForm) original() [entryFieldCount]string {
	e := f.editing
	start := e.Start.Local()
	var v [entryFieldCount]string
	v[entryFieldDescription] = e.Description
	v[entryFieldDate] = start.Format(f.dateLayout)
	v[entryFieldStart] = timeText(start, f.timeLayout)
	if e.End != nil {
		end := e.End.Local()
		v[entryFieldEnd] = timeText(end, f.timeLayout)
		if y, m, d := end.Date(); y != start.Year() || m != start.Month() || d != start.Day() {
			v[entryFieldEnd] = "+" + durationText(end.Sub(start))
		}
	}
	return v
}

// startHint is how to type a Start: an example in the format times are
// shown in, and in 12h, the 24-hour format too, which is always read.
func (f entryForm) startHint() string {
	if f.timeLayout.TwelveHour {
		return "9:15 AM or 21:15"
	}
	return "HH:MM or 9:15 PM, e.g. 09:00"
}

// endHint is how to type an End, as startHint, or as a duration.
func (f entryForm) endHint() string {
	if f.timeLayout.TwelveHour {
		return "9:15 AM, 21:15 or +duration, e.g. +1h30m"
	}
	return "HH:MM, 9:15 PM or +duration, e.g. +1h30m"
}

// timeText is t's time of day in timeLayout: to the minute, or to the
// second when it has seconds.
func timeText(t time.Time, timeLayout config.TimeLayout) string {
	if t.Second() != 0 {
		return t.Format(timeLayout.Second)
	}
	return t.Format(timeLayout.Minute)
}

// durationText is d with units, as timeinput.Duration reads it, such as
// 2h, 1h30m or 45s.
func durationText(d time.Duration) string {
	d = d.Round(time.Second)
	h, m, s := int(d/time.Hour), int(d/time.Minute)%60, int(d/time.Second)%60
	var text string
	for _, part := range []struct {
		n    int
		unit string
	}{{h, "h"}, {m, "m"}, {s, "s"}} {
		if part.n > 0 {
			text += fmt.Sprintf("%d%s", part.n, part.unit)
		}
	}
	if text == "" {
		return "0m"
	}
	return text
}

// running is whether the form edits the running Timer, which has no End.
func (f entryForm) running() bool {
	return f.editing != nil && f.editing.Running()
}

// shown is whether field is on the form: End is not, for the running
// Timer.
func (f entryForm) shown(field int) bool {
	return field != entryFieldEnd || !f.running()
}

// followProject sets Billable to the picked Project's, when another is
// picked than the one it was set for.
func (f entryForm) followProject() entryForm {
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
func (f entryForm) billableFixed() bool {
	p, _ := f.picker.chosen()
	return p == nil
}

func (f entryForm) Update(msg tea.Msg) (entryForm, tea.Cmd) {
	press, isKey := msg.(tea.KeyPressMsg)
	if isKey {
		switch {
		case key.Matches(press, keys.nextField) && !(f.focus == entryFieldProject && key.Matches(press, keys.pickNext)):
			return f.focusField(f.step(1))
		case key.Matches(press, keys.prevField) && !(f.focus == entryFieldProject && key.Matches(press, keys.pickPrev)):
			return f.focusField(f.step(-1))
		}
	}
	var cmd tea.Cmd
	switch f.focus {
	case entryFieldProject:
		f.picker, cmd = f.picker.Update(msg)
		f = f.followProject()
	case entryFieldBillable:
		if isKey && !f.billableFixed() && (key.Matches(press, keys.prevChoice) ||
			key.Matches(press, keys.nextChoice) || key.Matches(press, keys.toggleChoice)) {
			f.billable = !f.billable
		}
	default:
		f.inputs[f.focus], cmd = f.inputs[f.focus].Update(msg)
	}
	return f, cmd
}

// step is the shown field dir fields away from the focused one, wrapping
// around.
func (f entryForm) step(dir int) int {
	field := f.focus
	for {
		field = (field + dir + entryFieldCount) % entryFieldCount
		if f.shown(field) {
			return field
		}
	}
}

func (f entryForm) focusField(field int) (entryForm, tea.Cmd) {
	f.inputs[f.focus].Blur()
	f.picker.blur()
	f.focus = field
	switch field {
	case entryFieldProject:
		return f, f.picker.focus()
	case entryFieldBillable:
		return f, nil
	}
	f.inputs[field].CursorEnd()
	return f, f.inputs[field].Focus()
}

// times reads the Start, on the Date, and the End, which is nil for the
// running Timer, as the CLI reads them, at now. A value that can't be
// read is a fieldError.
func (f entryForm) times(now time.Time) (start time.Time, end *time.Time, err error) {
	day, err := timeinput.Date(f.inputs[entryFieldDate].Value(), f.dateLayout, now)
	if err != nil {
		return time.Time{}, nil, fieldError{entryFieldDate, err}
	}
	if strings.TrimSpace(f.inputs[entryFieldStart].Value()) == "" {
		return time.Time{}, nil, fieldError{entryFieldStart, errors.New("type when it started, as " + f.startHint())}
	}
	if start, err = timeinput.TimeOfDay(f.inputs[entryFieldStart].Value(), day); err != nil {
		return time.Time{}, nil, fieldError{entryFieldStart, err}
	}
	if f.running() {
		return start, nil, nil
	}
	if strings.TrimSpace(f.inputs[entryFieldEnd].Value()) == "" {
		return time.Time{}, nil, fieldError{entryFieldEnd, errors.New("type when it ended, as " + f.endHint())}
	}
	e, err := timeinput.End(f.inputs[entryFieldEnd].Value(), start)
	if err != nil {
		return time.Time{}, nil, fieldError{entryFieldEnd, err}
	}
	return start, &e, nil
}

// project is the ID of the Project picked, 0 for No Project, or
// errNothingPicked.
func (f entryForm) project() (int64, error) {
	p, ok := f.picker.chosen()
	switch {
	case !ok:
		return 0, fieldError{entryFieldProject, errNothingPicked}
	case p == nil:
		return 0, nil
	}
	return p.ID, nil
}

// newEntry is the form's input for CreateEntry, read at now.
func (f entryForm) newEntry(now time.Time) (service.NewEntry, error) {
	projectID, err := f.project()
	if err != nil {
		return service.NewEntry{}, err
	}
	start, end, err := f.times(now)
	if err != nil {
		return service.NewEntry{}, err
	}
	return service.NewEntry{
		ProjectID:   projectID,
		Description: f.inputs[entryFieldDescription].Value(),
		Billable:    &f.billable,
		Start:       start,
		End:         *end,
	}, nil
}

// changes is the form's input for UpdateEntry, read at now: only what
// differs from the Entry as it was. A move to another Project sends
// Billable too, as the form shows it.
func (f entryForm) changes(now time.Time) (service.EntryChanges, error) {
	e := f.editing
	projectID, err := f.project()
	if err != nil {
		return service.EntryChanges{}, err
	}
	start, end, err := f.times(now)
	if err != nil {
		return service.EntryChanges{}, err
	}
	var ch service.EntryChanges
	if d := f.inputs[entryFieldDescription].Value(); strings.TrimSpace(d) != e.Description {
		ch.Description = &d
	}
	moved := projectID != entryProjectID(*e)
	if moved {
		ch.ProjectID = &projectID
	}
	if moved || f.billable != e.Billable {
		ch.Billable = &f.billable
	}
	if !start.Equal(e.Start) {
		ch.Start = &start
	}
	if end != nil && (e.End == nil || !end.Equal(*e.End)) {
		ch.End = end
	}
	return ch, nil
}

// entryFieldErrors maps the service's errors to the field they are about.
var entryFieldErrors = []struct {
	err   error
	field int
}{
	{service.ErrArchived, entryFieldProject},
	{service.ErrNotFound, entryFieldProject},
	{service.ErrNotBillable, entryFieldBillable},
}

// showError puts a failed save's error beside its field and moves there,
// or above the form when it is about no field in particular.
func (f entryForm) showError(err error) (entryForm, tea.Cmd) {
	f.fieldErr, f.formErr = [entryFieldCount]string{}, ""
	field := -1
	var fe fieldError
	var te *service.TimeError
	switch {
	case errors.As(err, &fe):
		field = fe.field
	case errors.As(err, &te) && te.End:
		field = entryFieldEnd
	case errors.As(err, &te):
		field = entryFieldStart
	default:
		for _, m := range entryFieldErrors {
			if errors.Is(err, m.err) {
				field = m.field
				break
			}
		}
	}
	if field < 0 || !f.shown(field) {
		f.formErr = err.Error()
		return f, nil
	}
	f.fieldErr[field] = err.Error()
	return f.focusField(field)
}

// help is the keys that apply to the focused field.
func (f entryForm) help() []key.Binding {
	bindings := []key.Binding{keys.save, keys.nextField, keys.prevField}
	switch {
	case f.focus == entryFieldProject:
		bindings = append(bindings, f.picker.help()...)
	case f.focus == entryFieldBillable && !f.billableFixed():
		bindings = append(bindings, keys.prevChoice, keys.nextChoice)
	}
	return append(bindings, keys.cancel)
}

func (f entryForm) View() string {
	title := "Add Entry"
	switch {
	case f.running():
		title = "Edit Timer"
	case f.editing != nil:
		title = "Edit Entry"
	}
	lines := []string{headerStyle.Render(title), ""}
	if f.running() {
		lines = append(lines, dimStyle.Render("The Timer is running, so it has no End yet."), "")
	}
	if f.formErr != "" {
		lines = append(lines, errorStyle.Render(f.formErr), "")
	}
	for i := range entryFieldCount {
		if !f.shown(i) {
			continue
		}
		label := labelStyle.Render(entryFieldLabels[i])
		if i == f.focus {
			label = selectedStyle.Inherit(labelStyle).Render(entryFieldLabels[i])
		}
		lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, label, f.fieldView(i)))
		if f.fieldErr[i] != "" {
			lines = append(lines, labelStyle.Render("")+errorStyle.Render(f.fieldErr[i]))
		}
	}
	return strings.Join(lines, "\n")
}

// fieldView renders a field's value.
func (f entryForm) fieldView(field int) string {
	switch field {
	case entryFieldProject:
		return f.picker.View(f.focus == field)
	case entryFieldBillable:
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
	return f.inputs[field].View()
}
