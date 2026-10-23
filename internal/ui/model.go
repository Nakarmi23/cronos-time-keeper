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
	dialog  *confirmDialog // open over the screen, taking every key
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
		if key.Matches(msg, keys.forceQuit) {
			return m, tea.Quit
		}
		if m.dialog != nil {
			dialog, answer, done := m.dialog.Update(msg)
			if !done {
				m.dialog = &dialog
				return m, nil
			}
			m.dialog = nil
			return m.updateClients(answer)
		}
		if !m.clients.capturesKeys() && key.Matches(msg, keys.quit) {
			return m, tea.Quit
		}
	}
	return m.updateClients(msg)
}

// updateClients passes msg to the Clients tab and opens any dialog it asks
// for.
func (m Model) updateClients(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.clients, cmd = m.clients.Update(msg)
	if m.clients.asking != nil {
		m.dialog, m.clients.asking = m.clients.asking, nil
	}
	return m, cmd
}

func (m Model) View() tea.View {
	var bindings []key.Binding
	switch {
	case m.dialog != nil:
		bindings = m.dialog.help()
	case m.clients.capturesKeys():
		bindings = m.clients.help()
	default:
		bindings = append(m.clients.help(), keys.quit)
	}
	tabBar := m.tabBar()
	helpLine := helpStyle.Render(m.help.ShortHelpView(bindings))
	// The body fills the screen between them, keeping the help line at the
	// bottom.
	body := bodyStyle.
		Height(max(m.height-lipgloss.Height(tabBar)-lipgloss.Height(helpLine), 0)).
		Render(m.clients.View())
	content := lipgloss.JoinVertical(lipgloss.Left, tabBar, body, helpLine)
	if m.dialog != nil {
		content = overlay(content, m.dialog.View(), m.width, m.height)
	}

	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

// tabBar names the app and its tabs, with the active one highlighted.
func (m Model) tabBar() string {
	tabs := []string{titleStyle.Render("Cronos"), activeTabStyle.Render("Clients")}
	return strings.Join(tabs, " ")
}
