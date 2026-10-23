// Package ui is the interactive terminal UI. Like the CLI, it is a thin
// adapter over the domain service and has no business rules of its own.
package ui

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// Model is the root Bubble Tea model: a tab bar over the active tab, with a
// help line for its keys.
type Model struct {
	width   int
	height  int
	help    help.Model
	clients clientsTab
}

// New returns the root model over svc. cfg fills in defaults for new items.
func New(svc *service.Service, cfg config.Config) Model {
	return Model{
		help:    help.New(),
		clients: newClientsTab(svc, cfg.DefaultCurrency),
	}
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.help.SetWidth(msg.Width)
	case tea.KeyPressMsg:
		if key.Matches(msg, keys.forceQuit) || (!m.clients.capturesKeys() && key.Matches(msg, keys.quit)) {
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.clients, cmd = m.clients.Update(msg)
	return m, cmd
}

func (m Model) View() tea.View {
	bindings := m.clients.help()
	if !m.clients.capturesKeys() {
		bindings = append(bindings, keys.quit)
	}
	content := lipgloss.JoinVertical(lipgloss.Left,
		m.tabBar(),
		bodyStyle.Render(m.clients.View()),
		helpStyle.Render(m.help.ShortHelpView(bindings)),
	)

	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

// tabBar names the app and its tabs, with the active one highlighted.
func (m Model) tabBar() string {
	tabs := []string{titleStyle.Render("Cronos"), activeTabStyle.Render("Clients")}
	return strings.Join(tabs, " ")
}
