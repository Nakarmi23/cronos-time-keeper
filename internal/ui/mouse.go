package ui

import (
	tea "charm.land/bubbletea/v2"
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
		return &m.track.clients, true
	case projectsPaneID:
		return &m.track.projects, true
	case entriesPaneID:
		return &m.track.entries, true
	case messagesPaneID:
		return &m.messagesPane, true
	}
	return nil, false
}

// placedPane is a pane that can take focus, and where it is on screen.
type placedPane struct {
	id  pane
	box box
}

// paneAt is the pane that can take focus at the cell x, y, if any: not
// Detail, the bars or a popup's place.
func (m Model) paneAt(x, y int) (placedPane, bool) {
	l := m.layout()
	for _, id := range []pane{clientsPaneID, projectsPaneID, entriesPaneID, messagesPaneID} {
		if b := l.box(id); b.contains(x, y) {
			return placedPane{id, b}, true
		}
	}
	return placedPane{}, false
}

// takesMouse reports whether the mouse does anything now: only where keys
// are commands, with no popup or command line open.
func (m Model) takesMouse() bool {
	if m.tier() == tooSmall || m.alert != nil || (m.offer != nil && m.offer.open) || (m.notes != nil && m.notes.open) || m.helpOpen || m.dialog != nil || m.command != nil || m.timerForm != nil {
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
	line, onContent := p.box.contentLine(mouse.Y)
	if list, ok := m.mousePane(p.id); ok && onContent {
		list.click(paneTextWidth(p.box.width), line)
	}
	return m
}

// wheel scrolls the list under the pointer, focused or not, as far as
// wheelRows rows a notch. While the Release Notes are open, it scrolls
// them instead, wherever the pointer is, as they take every key.
func (m Model) wheel(mouse tea.Mouse) Model {
	rows := 0
	switch mouse.Button {
	case tea.MouseWheelDown:
		rows = wheelRows
	case tea.MouseWheelUp:
		rows = -wheelRows
	}
	if rows != 0 && m.tier() != tooSmall && m.alert == nil && m.notes != nil && m.notes.open {
		return m.scrollNotesTo(m.notes.offset + rows)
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
