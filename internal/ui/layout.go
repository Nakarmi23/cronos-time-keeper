package ui

import (
	"fmt"

	"charm.land/lipgloss/v2"
)

// tier is how much of the Track view fits in the terminal, picked from its
// size again on every resize.
type tier int

const (
	// tooSmall shows a message instead of the view.
	tooSmall tier = iota
	// focusedOnly shows the focused pane alone between the bars.
	focusedOnly
	// accordion collapses the left column's pane without focus to its
	// title, and shows Detail only while the left column has focus.
	accordion
	// full shows both columns with every pane in them.
	full
)

// The smallest terminal of each tier.
const (
	minWidth, minHeight = 40, 10
	accordionWidth      = 60
	fullWidth           = 100
)

// tier is the tier for the terminal's size, or full until it is known.
func (m Model) tier() tier {
	switch {
	case m.width == 0:
		return full
	case m.width < minWidth || m.height < minHeight:
		return tooSmall
	case m.width < accordionWidth:
		return focusedOnly
	case m.width < fullWidth:
		return accordion
	}
	return full
}

// box is the size of a pane on screen: collapsed to its title when it is
// one line tall, and not shown when it is no lines tall.
type box struct {
	width, height int
}

// layout is the size of each pane in the body.
type layout struct {
	clients, projects, entries, detail box
}

// layout sizes the body to fill the screen between the status bar and the
// hint bar, keeping the hint bar at the bottom, and splits it into panes
// as the tier allows. Entries, where time is tracked, takes most of it.
func (m Model) layout() layout {
	height := max(m.height-lipgloss.Height(m.statusBar())-lipgloss.Height(m.hintBar()), 0)
	leftWidth := m.width / 3
	rightWidth := m.width - leftWidth
	var l layout
	switch m.tier() {
	case focusedOnly:
		all := box{m.width, height}
		switch m.focus {
		case clientsPaneID:
			l.clients = all
		case projectsPaneID:
			l.projects = all
		default:
			l.entries = all
		}
	case accordion:
		l.clients, l.projects = box{leftWidth, height - 1}, box{leftWidth, 1}
		if m.lastLeft == projectsPaneID {
			l.clients, l.projects = l.projects, l.clients
		}
		l.entries = box{rightWidth, height}
		if m.focus != entriesPaneID {
			l.entries, l.detail = box{rightWidth, 1}, box{rightWidth, height - 1}
		}
	case full:
		l.clients = box{leftWidth, height / 2}
		l.projects = box{leftWidth, height - l.clients.height}
		l.entries = box{rightWidth, height * 2 / 3}
		l.detail = box{rightWidth, height - l.entries.height}
	}
	return l
}

// fitLists scrolls each list to fit its pane, or the pane it would have
// with focus while it is collapsed or not shown, so its rows don't scroll
// as it comes back.
func (m *Model) fitLists() {
	clients := m.focusOn(clientsPaneID).layout().clients
	projects := m.focusOn(projectsPaneID).layout().projects
	m.clients.fit(paneTextWidth(clients.width), paneTextHeight(clients.height))
	m.projects.fit(paneTextHeight(projects.height))
}

// body lays out the panes in two columns, either of which may be empty.
func (m Model) body() string {
	l := m.layout()
	left := column(
		l.clients.render("[1] Clients", m.clients.position(), m.focus == clientsPaneID,
			func(width, _ int) string { return m.clients.View(width) }),
		l.projects.render(m.projects.narrowing.breadcrumb("[2] Projects"), m.projects.position(), m.focus == projectsPaneID,
			func(width, _ int) string { return m.projects.View(width) }),
	)
	right := column(
		l.entries.render(m.entries.narrowing.breadcrumb("[3] Entries"), "", m.focus == entriesPaneID,
			func(width, _ int) string { return m.entries.View(width) }),
		l.detail.render("Detail", "", false, m.detail),
	)
	switch {
	case left == "":
		return right
	case right == "":
		return left
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

// render draws a pane of size b with content, which is only asked for
// when the pane is tall enough to show it, as wide and tall as its text
// can be. It is "" when b is not shown.
func (b box) render(title, footer string, focused bool, content func(width, height int) string) string {
	if b.height < 1 {
		return ""
	}
	text := ""
	if b.height > 1 { // not collapsed
		text = content(paneTextWidth(b.width), paneTextHeight(b.height))
	}
	return renderPane(title, footer, text, b.width, b.height, focused)
}

// column stacks panes, leaving out those not shown.
func column(panes ...string) string {
	var shown []string
	for _, p := range panes {
		if p != "" {
			shown = append(shown, p)
		}
	}
	return lipgloss.JoinVertical(lipgloss.Left, shown...)
}

// tooSmallView is the whole screen while the terminal is too small for
// the Track view: what size it needs, in the middle.
func (m Model) tooSmallView() string {
	text := wrap("Terminal too small", m.width) + "\n" +
		dimStyle.Render(wrap(fmt.Sprintf("Needs %d×%d, is %d×%d", minWidth, minHeight, m.width, m.height), m.width))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
		lipgloss.NewStyle().Align(lipgloss.Center).Render(text))
}
