package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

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
// warning when none runs.
func (m *Model) stopTimer() {
	e, err := m.svc.StopTimer(context.Background(), nil)
	if err != nil && !errors.Is(err, service.ErrNoTimer) {
		m.messages = noteErr(m.messages, err)
		return
	}
	m.timer = nil
	m.messages = noteErr(m.messages, m.track.entries.reloadKeeping())
	if err != nil {
		m.messages = append(m.messages, message{"No Timer is running.", messageWarning})
		return
	}
	m.messages = append(m.messages, message{
		fmt.Sprintf("Stopped %s after %s.", timerLabel(e), formatElapsed(e.Duration(*e.End))), messageInfo,
	})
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
	p := t.Project
	switch {
	case p == nil:
		return "No Project"
	case p.Personal():
		return "Personal › " + p.Name
	}
	return p.Client.Name + " › " + p.Name
}

// formatElapsed is d as h:mm:ss, e.g. 1:23:45, to the second.
func formatElapsed(d time.Duration) string {
	secs := max(int64(d/time.Second), 0)
	return fmt.Sprintf("%d:%02d:%02d", secs/3600, secs/60%60, secs%60)
}
