package ui

import (
	"errors"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// stopForm is the Stop popup, opened by S on a Timer with no Description,
// as one is needed to stop it. The Timer stops where S was pressed, so
// the time spent typing is not tracked. Like the other forms, it leaves
// checking the Description to the service.
type stopForm struct {
	timer       service.Entry
	end         time.Time         // when S was pressed, where the Timer stops
	timeLayout  config.TimeLayout // how the Timer's times are shown
	description textinput.Model
	err         string // why the last try to stop failed
}

// newStopForm opens the popup to stop timer at end, showing its times in
// timeLayout.
func newStopForm(timer service.Entry, end time.Time, timeLayout config.TimeLayout) (stopForm, tea.Cmd) {
	in := textinput.New()
	in.Prompt = ""
	in.Placeholder = "what you did, e.g. Fix login bug"
	in.SetWidth(40)
	f := stopForm{timer: timer, end: end, timeLayout: timeLayout, description: in}
	return f, f.description.Focus()
}

// stop is the form's input for StopTimer.
func (f stopForm) stop() service.Stop {
	description := f.description.Value()
	return service.Stop{End: &f.end, Description: &description}
}

func (f stopForm) Update(msg tea.Msg) (stopForm, tea.Cmd) {
	var cmd tea.Cmd
	f.description, cmd = f.description.Update(msg)
	return f, cmd
}

// showError puts why the Timer couldn't stop beside the Description.
func (f stopForm) showError(err error) stopForm {
	f.err = err.Error()
	if errors.Is(err, service.ErrNoDescription) {
		f.err = "Type a Description to stop the Timer."
	}
	return f
}

// help is the form's keys.
func (f stopForm) help() []key.Binding {
	stop := keys.save
	stop.SetHelp("enter", "stop")
	return []key.Binding{stop, keys.cancel}
}

func (f stopForm) View() string {
	t := f.timer
	summary := successStyle.Render("●") + " " + headerStyle.Render(formatElapsed(t.Duration(f.end))) +
		dimStyle.Render(" · "+timerProject(t)+" · "+t.Start.Local().Format(f.timeLayout.Minute)+" – "+f.end.Local().Format(f.timeLayout.Minute))
	lines := []string{
		headerStyle.Render("Stop Timer"), "",
		summary,
		dimStyle.Render("The Timer has no Description. Say what you did to stop it."), "",
		lipgloss.JoinHorizontal(lipgloss.Top, selectedStyle.Inherit(labelStyle).Render("Description"), f.description.View()),
	}
	if f.err != "" {
		lines = append(lines, labelStyle.Render("")+errorStyle.Render(f.err))
	}
	return strings.Join(lines, "\n")
}
