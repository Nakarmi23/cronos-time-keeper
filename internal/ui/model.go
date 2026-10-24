// Package ui is the interactive terminal UI. Like the CLI, it is a thin
// adapter over the domain service and has no business rules of its own.
package ui

import (
	"context"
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
	width      int
	height     int
	dateLayout string // how dates are shown, from date_format
	help       help.Model
	focus      pane
	lastLeft   pane // the left column's pane last focused, for h
	clients    clientsPane
	projects   projectsPane
	entries    entriesPane
	dialog     *confirmDialog // open over the screen, taking every key
	svc        *service.Service
	// clientProjects is a few of the selected Client's Projects, for
	// Detail, fetched for the Client with ID clientProjectsOf: 0 when none
	// are, or they may be out of date.
	clientProjects   service.ClientProjectsPreview
	clientProjectsOf int64
}

// New returns the root model over svc. cfg fills in defaults for new items.
func New(svc *service.Service, cfg config.Config) Model {
	layout, ok := dateLayouts[cfg.DateFormat]
	if !ok {
		layout = dateLayouts["iso"]
	}
	m := Model{
		dateLayout: layout,
		help:       help.New(),
		clients:    newClientsPane(svc, cfg.DefaultCurrency),
		projects:   newProjectsPane(svc, cfg.DefaultCurrency),
		svc:        svc,
	}
	m.previewClientProjects()
	return m
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := m.update(msg)
	// What the update changed, from the window size to the notices, can
	// change how many rows each list has room for.
	m.fitLists()
	m.previewClientProjects()
	return m, cmd
}

// previewClientProjects fetches a few of the selected Client's Projects
// for Detail, while it shows that Client, unless they are already fetched.
func (m *Model) previewClientProjects() {
	c, ok := m.clients.selected()
	if m.focus != clientsPaneID || !ok || c.ID == m.clientProjectsOf {
		return
	}
	preview, err := m.svc.PreviewClientProjects(context.Background(), c.ID, maxDetailProjects)
	if err != nil {
		m.clients.notices = append(m.clients.notices, notice{err.Error(), noticeError})
		preview = service.ClientProjectsPreview{}
	}
	m.clientProjects, m.clientProjectsOf = preview, c.ID
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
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
	m.clients.scroll.cancelPending()
	m.projects.scroll.cancelPending()
	if p != entriesPaneID {
		m.lastLeft = p
	}
	return m
}

// updateFocused passes msg to the focused pane, opens any dialog it asks
// for, and reloads the other pane when it changed what they both list.
func (m Model) updateFocused(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.focus {
	case clientsPaneID:
		m.clients, cmd = m.clients.Update(msg)
		if m.clients.asking != nil {
			m.dialog, m.clients.asking = m.clients.asking, nil
		}
		if m.clients.changed {
			m.clients.changed, m.clientProjectsOf = false, 0
			p, _ := m.projects.selected()
			m.projects.reload(p.ID)
			m.refreshEntries()
		}
		if n := m.clients.narrow; n != nil {
			m.clients.narrow = nil
			m = m.focusOn(projectsPaneID)
			m.projects.narrowTo(*n)
			m.entries.narrowing = *n
		}
	case projectsPaneID:
		m.projects, cmd = m.projects.Update(msg)
		if m.projects.asking != nil {
			m.dialog, m.projects.asking = m.projects.asking, nil
		}
		if m.projects.changed {
			m.projects.changed, m.clientProjectsOf = false, 0
			c, _ := m.clients.selected()
			m.clients.reload(c.ID)
			m.refreshEntries()
		}
		if n := m.projects.narrow; n != nil {
			m.projects.narrow = nil
			m = m.focusOn(entriesPaneID)
			m.entries.narrowing = *n
		}
		if m.projects.cleared {
			m.projects.cleared = false
			m.entries.narrowing = narrowing{}
		}
	case entriesPaneID:
		m.entries, cmd = m.entries.Update(msg)
	}
	return m, cmd
}

// refreshEntries fetches what Entries is narrowed to again, after Clients
// or Projects were written.
func (m *Model) refreshEntries() {
	n, err := m.entries.narrowing.refresh(m.svc)
	if err != nil {
		m.projects.notices = append(m.projects.notices, notice{err.Error(), noticeError})
		return
	}
	m.entries.narrowing = n
}

// fitLists scrolls each list to fit its pane.
func (m *Model) fitLists() {
	l := m.layout()
	m.clients.fit(paneTextWidth(l.leftWidth), paneTextHeight(l.clientsHeight))
	m.projects.fit(paneTextWidth(l.leftWidth), paneTextHeight(l.projectsHeight))
}

func (m Model) View() tea.View {
	content := lipgloss.JoinVertical(lipgloss.Left, m.statusBar(), m.body(), m.helpLine())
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

func (m Model) helpLine() string {
	return helpStyle.Render(m.helpView(m.bindings()))
}

// layout is the size of the body and of each pane in it.
type layout struct {
	height                        int
	leftWidth, rightWidth         int
	clientsHeight, projectsHeight int
	entriesHeight, detailHeight   int
}

// layout sizes the body to fill the screen between the status bar and the
// help line, keeping the help line at the bottom, and splits it into
// panes. Entries, where time is tracked, takes most of it.
func (m Model) layout() layout {
	height := max(m.height-lipgloss.Height(m.statusBar())-lipgloss.Height(m.helpLine()), 0)
	l := layout{height: height, leftWidth: m.width / 3}
	l.rightWidth = m.width - l.leftWidth
	l.clientsHeight = height / 2
	l.projectsHeight = height - l.clientsHeight
	l.entriesHeight = height * 2 / 3
	l.detailHeight = height - l.entriesHeight
	return l
}

// body lays out the panes in two columns, unless the focused pane's form is
// open, which takes the whole body.
func (m Model) body() string {
	l := m.layout()
	switch {
	case m.focus == clientsPaneID && m.clients.editing():
		return bodyStyle.Height(l.height).Render(m.clients.formView())
	case m.focus == projectsPaneID && m.projects.editing():
		return bodyStyle.Height(l.height).Render(m.projects.formView())
	}

	leftText, rightText := paneTextWidth(l.leftWidth), paneTextWidth(l.rightWidth)
	left := lipgloss.JoinVertical(lipgloss.Left,
		renderPane("[1] Clients", m.clients.position(), m.clients.View(leftText),
			l.leftWidth, l.clientsHeight, m.focus == clientsPaneID),
		renderPane(m.projects.narrowing.breadcrumb("[2] Projects"), m.projects.position(), m.projects.View(leftText),
			l.leftWidth, l.projectsHeight, m.focus == projectsPaneID),
	)
	right := lipgloss.JoinVertical(lipgloss.Left,
		renderPane(m.entries.narrowing.breadcrumb("[3] Entries"), "", m.entries.View(rightText),
			l.rightWidth, l.entriesHeight, m.focus == entriesPaneID),
		renderPane("Detail", "", m.detail(rightText, paneTextHeight(l.detailHeight)),
			l.rightWidth, l.detailHeight, false),
	)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

// bindings is the keys that apply to what is on screen, for the help line.
func (m Model) bindings() []key.Binding {
	var paneHelp []key.Binding
	switch m.focus {
	case clientsPaneID:
		paneHelp = m.clients.help()
	case projectsPaneID:
		paneHelp = m.projects.help()
	case entriesPaneID:
		paneHelp = m.entries.help()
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
