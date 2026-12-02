package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// moveForm is the popup m opens in Entries' visual mode, picking the
// Project, or No Project, to move the selected Entries to.
type moveForm struct {
	entries []service.Entry
	picker  projectPicker
	err     string // why nothing could be picked
}

// newMoveForm opens the popup to move entries, picking from projects,
// starting on No Project.
func newMoveForm(entries []service.Entry, projects []service.Project) (moveForm, tea.Cmd) {
	f := moveForm{entries: entries, picker: newProjectPicker(projects, nil)}
	return f, f.picker.focus()
}

func (f moveForm) Update(msg tea.Msg) (moveForm, tea.Cmd) {
	var cmd tea.Cmd
	f.picker, cmd = f.picker.Update(msg)
	return f, cmd
}

// help is the popup's keys.
func (f moveForm) help() []key.Binding {
	move := keys.save
	move.SetHelp("enter", "move")
	return append([]key.Binding{move}, append(f.picker.help(), keys.cancel)...)
}

func (f moveForm) View() string {
	title := fmt.Sprintf("Move %d Entries", len(f.entries))
	if len(f.entries) == 1 {
		title = "Move 1 Entry"
	}
	lines := []string{
		headerStyle.Render(title), "",
		dimStyle.Render("Each takes the Project's Rate Snapshot, as it is now."), "",
		lipgloss.JoinHorizontal(lipgloss.Top, selectedStyle.Inherit(labelStyle).Render("Project"), f.picker.View(true)),
	}
	if f.err != "" {
		lines = append(lines, labelStyle.Render("")+errorStyle.Render(f.err))
	}
	return strings.Join(lines, "\n")
}
