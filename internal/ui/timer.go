package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// timerTickMsg moves the Timer in the status bar on to its next second.
// It is sent only while a Timer runs, and reads nothing from the database:
// the time shown is worked out from the Timer's start and the clock.
type timerTickMsg struct{}

// scheduleTimerTick returns the tick that moves the Timer on, due as its
// elapsed time reaches its next whole second, and marks it due, while a
// Timer runs and no tick is already due. Otherwise it returns nil.
func (m *Model) scheduleTimerTick() tea.Cmd {
	if m.timer == nil || m.timerTicking {
		return nil
	}
	m.timerTicking = true
	next := time.Second - m.timer.Duration(m.now())%time.Second
	return tea.Tick(next, func(time.Time) tea.Msg { return timerTickMsg{} })
}

// loadTimer reads the running Timer again, or that none runs, keeping the
// one it had when that fails, with the error as a message.
func (m *Model) loadTimer() {
	t, err := m.svc.Timer(context.Background())
	if err != nil {
		m.messages = noteErr(m.messages, err)
		return
	}
	m.timer = t
}

// stopTimer stops the running Timer now, logging news of it, or a
// warning when none runs. A Timer with no Description can't stop, so the
// Stop popup opens to ask for one, to stop it where it is now.
func (m Model) stopTimer() (Model, tea.Cmd) {
	end := m.now()
	e, err := m.svc.StopTimer(context.Background(), service.Stop{})
	if errors.Is(err, service.ErrNoDescription) {
		m.loadTimer()
		if m.timer != nil {
			f, cmd := newStopForm(*m.timer, end, m.timeLayout)
			m.timerForm = f
			return m, cmd
		}
	}
	return m.stopped(e, err), nil
}

// stopped logs news of the Timer e that stopping ended, a warning when
// err says none runs, or err.
func (m Model) stopped(e service.Entry, err error) Model {
	if err != nil && !errors.Is(err, service.ErrNoTimer) {
		m.messages = noteErr(m.messages, err)
		return m
	}
	m.timer = nil
	m.messages = noteErr(m.messages, m.track.entries.reloadKeeping())
	if err != nil {
		m.messages = append(m.messages, message{"No Timer is running.", messageWarning})
		return m
	}
	m.messages = append(m.messages, message{
		fmt.Sprintf("Stopped %s after %s.", timerLabel(e), formatElapsed(e.Duration(*e.End))), messageInfo,
	})
	return m
}

// stopWith stops the Timer as the Stop popup says, closing it, or shows
// why it can't beside the Description. A Timer gone meanwhile closes it
// with a warning.
func (m Model) stopWith(f stopForm) Model {
	e, err := m.svc.StopTimer(context.Background(), f.stop())
	if err != nil && !errors.Is(err, service.ErrNoTimer) {
		m.timerForm = f.showError(err)
		return m
	}
	m.timerForm = nil
	return m.stopped(e, err)
}

// timerLabel names a Timer in Messages: by its Description, as in
// `"Fix login bug"`, or else by its Project, as in `the Timer on "Site"`.
func timerLabel(e service.Entry) string {
	switch {
	case e.Description != "":
		return fmt.Sprintf("%q", e.Description)
	case e.Project != nil:
		return fmt.Sprintf("the Timer on %q", e.Project.Name)
	}
	return "the Timer"
}

// timerStatus is the running Timer for the status bar, as in
// "● 1:23:45 Fix login bug · Acme › Site $", or "No Timer".
func (m Model) timerStatus() string {
	t := m.timer
	if t == nil {
		return dimStyle.Render("No Timer")
	}
	description := t.Description
	if description == "" {
		description = dimStyle.Render("(no description)")
	}
	s := successStyle.Render("●") + " " + headerStyle.Render(formatElapsed(t.Duration(m.now()))) +
		" " + description + dimStyle.Render(" · "+timerProject(*t))
	if t.Billable {
		s += " " + successStyle.Render("$")
	}
	return s
}

// timerProject is the Timer's Client and Project, as in "Acme › Site",
// "Personal › Blog" or "No Project".
func timerProject(t service.Entry) string {
	if p := t.Project; p != nil {
		return projectOwner(*p) + " › " + p.Name
	}
	return noProjectChoice
}

// formatElapsed is d as h:mm:ss, e.g. 1:23:45, to the second.
func formatElapsed(d time.Duration) string {
	secs := max(int64(d/time.Second), 0)
	return fmt.Sprintf("%d:%02d:%02d", secs/3600, secs/60%60, secs%60)
}

// openStart opens the Start popup, with the Project picked that the
// cursor or the Entries narrowing is on: the Project row in Projects, or
// else the narrowing's Project, or the first of its Client's or Personal
// Projects, or No Project with nothing narrowed.
func (m Model) openStart() (Model, tea.Cmd) {
	projects, err := m.svc.ListProjects(context.Background(), service.ProjectFilter{})
	if err != nil {
		m.messages = noteErr(m.messages, err)
		return m, nil
	}
	chosen := narrowedProject(m.track.entriesNarrowing, projects)
	if p, onProject := m.track.projects.selected(); m.focus == projectsPaneID && onProject {
		chosen = &p
	}
	f, cmd := m.openStartWith(projects, chosen)
	m.timerForm = f
	return m, cmd
}

// openStartWith opens the Start popup over projects with chosen picked,
// asking for a Description for the running Timer it ends if that has none.
func (m *Model) openStartWith(projects []service.Project, chosen *service.Project) (startForm, tea.Cmd) {
	// Starting ends the running Timer, which needs a Description to end.
	m.loadTimer()
	var (
		ends  *service.Entry
		since string
	)
	if m.timer != nil && m.timer.Description == "" {
		ends, since = m.timer, timerSince(*m.timer, m.now(), m.dateLayout, m.timeLayout)
	}
	return newStartForm(newProjectPicker(projects, chosen), ends, since)
}

// narrowedProject is the Project of projects that time tracked under n
// goes to by default: n's Project, or else the first of its Client's or
// Personal Projects, or nil, for No Project, with nothing narrowed.
func narrowedProject(n narrowing, projects []service.Project) *service.Project {
	switch {
	case n.project != nil:
		return n.project
	case n.on():
		for i := range projects {
			if n.matches(projects[i]) {
				return &projects[i]
			}
		}
	}
	return nil
}

// timerForm is a popup the root model opens over the panes to start or
// stop the Timer: the Start or Stop popup. It takes every key while open.
type timerForm interface {
	View() string
	help() []key.Binding
}

// updateTimerForm passes msg to the open timerForm, carrying it out on
// enter and closing it on esc.
func (m Model) updateTimerForm(msg tea.Msg) (Model, tea.Cmd) {
	press, isKey := msg.(tea.KeyPressMsg)
	if isKey && key.Matches(press, keys.cancel) {
		m.timerForm = nil
		return m, nil
	}
	submit := isKey && key.Matches(press, keys.save)
	var cmd tea.Cmd
	switch f := m.timerForm.(type) {
	case startForm:
		if submit {
			return m.startWith(f)
		}
		m.timerForm, cmd = f.Update(msg)
	case stopForm:
		if submit {
			return m.stopWith(f), nil
		}
		m.timerForm, cmd = f.Update(msg)
	}
	return m, cmd
}

// startWith starts the Timer the Start popup f describes, switching from
// any running one, and logs news of both, or shows why it can't beside
// the field it is about.
func (m Model) startWith(f startForm) (Model, tea.Cmd) {
	in, err := f.newTimer()
	var started service.Started
	var warnings []service.Warning
	if err == nil {
		started, warnings, err = m.svc.StartTimer(context.Background(), in)
	}
	if err != nil {
		var cmd tea.Cmd
		m.timerForm, cmd = f.showError(err)
		return m, cmd
	}
	m.timerForm = nil
	return m.logStarted(started, warnings), nil
}

// logStarted logs news of the Timer started and any it ended, with warnings,
// and shows it in Entries, under the cursor.
func (m Model) logStarted(started service.Started, warnings []service.Warning) Model {
	if e := started.Ended; e != nil {
		m.messages = append(m.messages, message{
			fmt.Sprintf("Stopped %s after %s.", timerLabel(*e), formatElapsed(e.Duration(*e.End))), messageInfo,
		})
	}
	m.messages = append(m.messages, message{fmt.Sprintf("Started %s.", timerLabel(started.Timer)), messageInfo})
	m.messages = append(m.messages, warningMessages(warnings, m.dateLayout, m.timeLayout)...)
	m.loadTimer()
	m.messages = noteErr(m.messages, m.track.entries.reload(started.Timer.ID))
	return m
}

// continueEntryMsg is the answer to whether to continue entry.
type continueEntryMsg struct {
	entry     service.Entry
	confirmed bool
}

// askContinue asks whether to continue e, naming it by its Description
// and Project, and the running Timer that continuing it stops, if any.
func (m Model) askContinue(e service.Entry) Model {
	question := fmt.Sprintf("Start a new Timer for %s on %s?", timerLabel(e), timerProject(e))
	if e.Description == "" {
		question = fmt.Sprintf("Start a new Timer on %s, with no Description?", timerProject(e))
	}
	m.loadTimer()
	if m.timer != nil {
		question += fmt.Sprintf(" This stops %s.", timerLabel(*m.timer))
	}
	m.dialog = &confirmDialog{
		title:    "Continue Entry",
		question: question,
		action:   "Continue",
		yes:      continueEntryMsg{entry: e, confirmed: true},
		no:       continueEntryMsg{entry: e},
	}
	return m
}

// continueEntry starts a new Timer straight away with e's Description,
// Project and Billable, and a Rate Snapshot from the Project as it is now,
// switching from any running Timer, and leaves e as it was. A running
// Timer with no Description can't end, so the Start popup opens filled in
// from e to ask for one.
func (m Model) continueEntry(e service.Entry) (Model, tea.Cmd) {
	in := service.NewTimer{Description: e.Description, Billable: &e.Billable}
	if e.Project != nil {
		in.ProjectID = e.Project.ID
	}
	started, warnings, err := m.svc.StartTimer(context.Background(), in)
	switch {
	case errors.Is(err, service.ErrNoDescription):
		return m.openContinue(e)
	case err != nil:
		m.messages = noteErr(m.messages, err)
		return m, nil
	}
	return m.logStarted(started, warnings), nil
}

// openContinue opens the Start popup filled in from e, on the field asking
// for the running Timer's missing Description.
func (m Model) openContinue(e service.Entry) (Model, tea.Cmd) {
	projects, err := m.svc.ListProjects(context.Background(), service.ProjectFilter{})
	if err != nil {
		m.messages = noteErr(m.messages, err)
		return m, nil
	}
	f, _ := m.openStartWith(projects, e.Project)
	f, cmd := f.fill(e.Description, e.Billable).focusField(startFieldEnded)
	m.timerForm = f
	return m, cmd
}

// timerSince is when t started, by now, as in "since 09:00", with its date
// in layout when it started on an earlier day, and its time in timeLayout.
func timerSince(t service.Entry, now time.Time, layout string, timeLayout config.TimeLayout) string {
	start := t.Start.Local()
	if y, m, d := now.Local().Date(); start.Year() != y || start.Month() != m || start.Day() != d {
		return "since " + start.Format(layout+" "+timeLayout.Minute)
	}
	return "since " + start.Format(timeLayout.Minute)
}
