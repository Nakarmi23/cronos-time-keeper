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

// pane is one of the Track view's panes that can take focus. Detail has no
// number and never takes focus.
type pane int

const (
	clientsPaneID pane = iota
	projectsPaneID
	entriesPaneID
	paneCount
)

var paneNames = [paneCount]string{"Clients", "Projects", "Entries"}

// Model is the root Bubble Tea model: the Track view, with a status bar
// above two columns of panes and a help line below them. The left column
// holds Clients above Projects, the right one Entries above Detail.
type Model struct {
	width    int
	height   int
	help     help.Model
	focus    pane
	lastLeft pane // the left column's pane last focused, for h
	clients  clientsPane
	projects projectsPane
	dialog   *confirmDialog // open over the screen, taking every key
}

// New returns the root model over svc. cfg fills in defaults for new items.
func New(svc *service.Service, cfg config.Config) Model {
	return Model{
		help:     help.New(),
		clients:  newClientsPane(svc, cfg.DefaultCurrency),
		projects: newProjectsPane(svc, cfg.DefaultCurrency),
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
			return m.updateFocused(answer)
		}
		if !m.capturesKeys() {
			switch {
			case key.Matches(msg, keys.quit):
				return m, tea.Quit
			case key.Matches(msg, keys.focusClients):
				return m.focusOn(clientsPaneID), nil
			case key.Matches(msg, keys.focusProjects):
				return m.focusOn(projectsPaneID), nil
			case key.Matches(msg, keys.focusEntries):
				return m.focusOn(entriesPaneID), nil
			case key.Matches(msg, keys.nextPane):
				return m.focusOn((m.focus + 1) % paneCount), nil
			case key.Matches(msg, keys.prevPane):
				return m.focusOn((m.focus + paneCount - 1) % paneCount), nil
			case key.Matches(msg, keys.leftColumn):
				return m.focusOn(m.lastLeft), nil
			case key.Matches(msg, keys.rightColumn):
				return m.focusOn(entriesPaneID), nil
			}
		}
	}
	return m.updateFocused(msg)
}

// capturesKeys is whether the focused pane takes keys as text.
func (m Model) capturesKeys() bool {
	switch m.focus {
	case clientsPaneID:
		return m.clients.capturesKeys()
	case projectsPaneID:
		return m.projects.capturesKeys()
	}
	return false
}

// focusOn moves focus to p, remembering it if it is in the left column.
func (m Model) focusOn(p pane) Model {
	m.focus = p
	if p != entriesPaneID {
		m.lastLeft = p
	}
	return m
}

// updateFocused passes msg to the focused pane, opens any dialog it asks
// for, and reloads the other pane when it changed what they both list.
func (m Model) updateFocused(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.focus {
	case clientsPaneID:
		m.clients, cmd = m.clients.Update(msg)
		if m.clients.asking != nil {
			m.dialog, m.clients.asking = m.clients.asking, nil
		}
		if m.clients.changed {
			m.clients.changed = false
			p, _ := m.projects.selected()
			m.projects.reload(p.ID)
		}
		if c := m.clients.openProjects; c != nil {
			m.clients.openProjects = nil
			m = m.focusOn(projectsPaneID)
			m.projects.showClient(*c)
		}
	case projectsPaneID:
		m.projects, cmd = m.projects.Update(msg)
		if m.projects.asking != nil {
			m.dialog, m.projects.asking = m.projects.asking, nil
		}
		if m.projects.changed {
			m.projects.changed = false
			c, _ := m.clients.selected()
			m.clients.reload(c.ID)
		}
	}
	return m, cmd
}

func (m Model) View() tea.View {
	statusBar := m.statusBar()
	helpLine := helpStyle.Render(m.helpView(m.bindings()))
	// The body fills the screen between them, keeping the help line at the
	// bottom.
	height := max(m.height-lipgloss.Height(statusBar)-lipgloss.Height(helpLine), 0)
	content := lipgloss.JoinVertical(lipgloss.Left, statusBar, m.body(height), helpLine)
	if m.dialog != nil {
		content = overlay(content, m.dialog.View(), m.width, m.height)
	}

	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

// statusBar names the app and the view, with a slot for the running Timer.
func (m Model) statusBar() string {
	sep := dimStyle.Render(" · ")
	return statusStyle.Render(appNameStyle.Render("Cronos") + sep + "Track" + sep + dimStyle.Render("No Timer"))
}

// body lays out the panes in two columns, unless the focused pane's form is
// open, which takes the whole body.
func (m Model) body(height int) string {
	switch {
	case m.focus == clientsPaneID && m.clients.editing():
		return bodyStyle.Height(height).Render(m.clients.formView())
	case m.focus == projectsPaneID && m.projects.editing():
		return bodyStyle.Height(height).Render(m.projects.formView())
	}

	// Entries, where time is tracked, takes most of the screen.
	leftWidth := m.width * 5 / 12
	rightWidth := m.width - leftWidth
	clientsHeight := height / 2
	projectsHeight := height - clientsHeight
	entriesHeight := height * 2 / 3
	detailHeight := height - entriesHeight
	leftText, rightText := paneTextWidth(leftWidth), paneTextWidth(rightWidth)
	left := lipgloss.JoinVertical(lipgloss.Left,
		renderPane("[1] Clients", m.clients.View(leftText), leftWidth, clientsHeight, m.focus == clientsPaneID),
		renderPane("[2] Projects", m.projects.View(leftText), leftWidth, projectsHeight, m.focus == projectsPaneID),
	)
	right := lipgloss.JoinVertical(lipgloss.Left,
		renderPane("[3] Entries", dimStyle.Render(wrap(entriesPlaceholder, rightText)), rightWidth, entriesHeight,
			m.focus == entriesPaneID),
		renderPane("Detail", dimStyle.Render(wrap(detailPlaceholder, rightText)), rightWidth, detailHeight, false),
	)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

const (
	entriesPlaceholder = "Time tracking is coming. For now, set up Clients in [1] and Projects in [2]."
	detailPlaceholder  = "Details of the selected row will show here."
)

// bindings is the keys that apply to what is on screen, for the help line.
func (m Model) bindings() []key.Binding {
	var paneHelp []key.Binding
	switch m.focus {
	case clientsPaneID:
		paneHelp = m.clients.help()
	case projectsPaneID:
		paneHelp = m.projects.help()
	}
	switch {
	case m.dialog != nil:
		return m.dialog.help()
	case m.capturesKeys():
		return paneHelp
	}
	next := keys.nextPane
	next.SetHelp("tab", strings.ToLower(paneNames[(m.focus+1)%paneCount]))
	return append(paneHelp, keys.focusPane, next, keys.column, keys.quit)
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
