package ui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// wheelRows is how many rows a notch of the mouse wheel scrolls a list.
const wheelRows = 3

// mouseList is a list pane that handles the mouse itself: a click on a
// line of its content, width columns wide, and the wheel scrolling it by
// n rows.
type mouseList interface {
	click(width, line int)
	wheel(n int)
}

// mousePane is the list pane p, if it handles the mouse itself.
func (m *Model) mousePane(p pane) (mouseList, bool) {
	switch p {
	case clientsPaneID:
		return &m.clients, true
	case projectsPaneID:
		return &m.projects, true
	}
	return nil, false
}

// placedPane is a pane that can take focus, where it is on screen.
type placedPane struct {
	id   pane
	x, y int
	box  box
}

// contains reports whether the cell at x, y is in the pane.
func (p placedPane) contains(x, y int) bool {
	return x >= p.x && x < p.x+p.box.width && y >= p.y && y < p.y+p.box.height
}

// contentLine is the line of the pane's content at screen line y, if it
// is inside the pane's borders: never in a collapsed pane.
func (p placedPane) contentLine(y int) (int, bool) {
	line := y - p.y - 1
	return line, line >= 0 && line < paneTextHeight(p.box.height)
}

// paneAt is the pane that can take focus at the cell x, y, if any: not
// Detail, the bars or a popup's place.
func (m Model) paneAt(x, y int) (placedPane, bool) {
	l := m.layout()
	top := lipgloss.Height(m.statusBar())
	// The right column starts where the left one ends, or at the left
	// edge when the left one is empty.
	right := max(l.clients.width, l.projects.width)
	if l.clients.height < 1 && l.projects.height < 1 {
		right = 0
	}
	placed := []placedPane{
		{clientsPaneID, 0, top, l.clients},
		{projectsPaneID, 0, top + max(l.clients.height, 0), l.projects},
		{entriesPaneID, right, top, l.entries},
	}
	for _, p := range placed {
		if p.box.height >= 1 && p.contains(x, y) {
			return p, true
		}
	}
	return placedPane{}, false
}

// takesMouse reports whether the mouse does anything now: only where keys
// are commands, with no popup or command line open.
func (m Model) takesMouse() bool {
	if m.tier() == tooSmall || m.alert != nil || m.helpOpen || m.dialog != nil || m.command != nil {
		return false
	}
	mode := m.mode()
	return mode == normalMode || mode == visualMode
}

// click focuses the pane clicked, as its number key does, and moves its
// cursor to the row clicked, if any, as the motion keys do. In visual
// mode, where focus stays put, only the focused pane takes clicks.
func (m Model) click(mouse tea.Mouse) Model {
	if mouse.Button != tea.MouseLeft || !m.takesMouse() {
		return m
	}
	p, ok := m.paneAt(mouse.X, mouse.Y)
	if !ok || (p.id != m.focus && m.mode() != normalMode) {
		return m
	}
	m = m.focusOn(p.id)
	line, onContent := p.contentLine(mouse.Y)
	if list, ok := m.mousePane(p.id); ok && onContent {
		list.click(paneTextWidth(p.box.width), line)
	}
	return m
}

// wheel scrolls the list under the pointer, focused or not, as far as
// wheelRows rows a notch.
func (m Model) wheel(mouse tea.Mouse) Model {
	rows := 0
	switch mouse.Button {
	case tea.MouseWheelDown:
		rows = wheelRows
	case tea.MouseWheelUp:
		rows = -wheelRows
	}
	if rows == 0 || !m.takesMouse() {
		return m
	}
	p, ok := m.paneAt(mouse.X, mouse.Y)
	if !ok || p.box.height <= 1 { // collapsed
		return m
	}
	if list, ok := m.mousePane(p.id); ok {
		list.wheel(rows)
	}
	return m
}
