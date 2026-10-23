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

// tab is one of the screens under the tab bar.
type tab int

const (
	clientsTabID tab = iota
	projectsTabID
	tabCount
)

var tabNames = [tabCount]string{"Clients", "Projects"}

// Model is the root Bubble Tea model: a tab bar over the active tab, with a
// help line for its keys.
type Model struct {
	width    int
	height   int
	help     help.Model
	active   tab
	clients  clientsTab
	projects projectsTab
	dialog   *confirmDialog // open over the screen, taking every key
}

// New returns the root model over svc. cfg fills in defaults for new items.
func New(svc *service.Service, cfg config.Config) Model {
	return Model{
		help:     help.New(),
		clients:  newClientsTab(svc, cfg.DefaultCurrency),
		projects: newProjectsTab(svc, cfg.DefaultCurrency),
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
			return m.updateActive(answer)
		}
		if !m.capturesKeys() {
			switch {
			case key.Matches(msg, keys.quit):
				return m, tea.Quit
			case key.Matches(msg, keys.nextTab):
				return m.switchTo((m.active + 1) % tabCount), nil
			case key.Matches(msg, keys.prevTab):
				return m.switchTo((m.active + tabCount - 1) % tabCount), nil
			}
		}
	}
	return m.updateActive(msg)
}

// capturesKeys is whether the active tab takes keys as text.
func (m Model) capturesKeys() bool {
	if m.active == projectsTabID {
		return m.projects.capturesKeys()
	}
	return m.clients.capturesKeys()
}

// switchTo makes t the active tab, reloading it, as the other tab may have
// changed what it lists.
func (m Model) switchTo(t tab) Model {
	m.active = t
	if t == projectsTabID {
		p, _ := m.projects.selected()
		m.projects.reload(p.ID)
	} else {
		c, _ := m.clients.selected()
		m.clients.reload(c.ID)
	}
	return m
}

// updateActive passes msg to the active tab and opens any dialog it asks
// for.
func (m Model) updateActive(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	if m.active == projectsTabID {
		m.projects, cmd = m.projects.Update(msg)
		if m.projects.asking != nil {
			m.dialog, m.projects.asking = m.projects.asking, nil
		}
		return m, cmd
	}
	m.clients, cmd = m.clients.Update(msg)
	if m.clients.asking != nil {
		m.dialog, m.clients.asking = m.clients.asking, nil
	}
	if c := m.clients.openProjects; c != nil {
		m.clients.openProjects = nil
		m.active = projectsTabID
		m.projects.showClient(*c)
	}
	return m, cmd
}

func (m Model) View() tea.View {
	tabHelp, tabView := m.clients.help, m.clients.View
	if m.active == projectsTabID {
		tabHelp, tabView = m.projects.help, m.projects.View
	}
	var bindings []key.Binding
	switch {
	case m.dialog != nil:
		bindings = m.dialog.help()
	case m.capturesKeys():
		bindings = tabHelp()
	default:
		next := keys.nextTab
		next.SetHelp("tab", strings.ToLower(tabNames[(m.active+1)%tabCount]))
		bindings = append(tabHelp(), next, keys.quit)
	}
	tabBar := m.tabBar()
	helpLine := helpStyle.Render(m.helpView(bindings))
	// The body fills the screen between them, keeping the help line at the
	// bottom.
	body := bodyStyle.
		Height(max(m.height-lipgloss.Height(tabBar)-lipgloss.Height(helpLine), 0)).
		Render(tabView())
	content := lipgloss.JoinVertical(lipgloss.Left, tabBar, body, helpLine)
	if m.dialog != nil {
		content = overlay(content, m.dialog.View(), m.width, m.height)
	}

	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

// helpView lists bindings like the help model's short help, but wraps onto
// more lines instead of cutting off keys that don't fit the width.
func (m Model) helpView(bindings []key.Binding) string {
	width := m.width - helpStyle.GetHorizontalFrameSize()
	sep := m.help.Styles.ShortSeparator.Render(m.help.ShortSeparator)
	var lines []string
	line := ""
	for _, b := range bindings {
		item := m.help.ShortHelpView([]key.Binding{b})
		switch {
		case item == "":
		case line == "":
			line = item
		case m.width > 0 && lipgloss.Width(line+sep+item) > width:
			lines, line = append(lines, line), item
		default:
			line += sep + item
		}
	}
	return strings.Join(append(lines, line), "\n")
}

// tabBar names the app and its tabs, with the active one highlighted.
func (m Model) tabBar() string {
	tabs := []string{titleStyle.Render("Cronos")}
	for t, name := range tabNames {
		style := tabStyle
		if tab(t) == m.active {
			style = activeTabStyle
		}
		tabs = append(tabs, style.Render(name))
	}
	return strings.Join(tabs, " ")
}
