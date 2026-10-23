package ui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Model is the root Bubble Tea model for the application.
type Model struct {
	width  int
	height int
}

// New returns the initial root model.
func New() Model {
	return Model{}
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m Model) View() tea.View {
	content := lipgloss.JoinVertical(lipgloss.Left,
		titleStyle.Render("Cronos Time Keeper"),
		bodyStyle.Render("Welcome! Nothing to see here yet."),
		helpStyle.Render("q: quit"),
	)

	v := tea.NewView(content)
	v.AltScreen = true
	return v
}
