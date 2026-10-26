package ui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
)

// tickInterval is how often the TUI ticks.
const tickInterval = time.Second

// TickMsg is the TUI's tick, sent every tickInterval. On each, the panes
// are reloaded if the data changed elsewhere, by the CLI or another TUI.
// It is exported so tests can send one without waiting.
type TickMsg struct{}

// tick waits tickInterval and sends the next TickMsg.
func tick() tea.Cmd {
	return tea.Tick(tickInterval, func(time.Time) tea.Msg { return TickMsg{} })
}

// reloadIfChanged reloads the panes if the data changed elsewhere since the
// last tick, keeping each on the item it had selected, where that is still
// listed. An error is shown once, not on every tick until it clears.
func (m *Model) reloadIfChanged() {
	changed, err := m.svc.DataChanged(context.Background())
	if err != nil {
		if err.Error() != m.tickErr {
			m.tickErr = err.Error()
			m.notices = append(m.notices, notice{err.Error(), noticeError})
		}
		return
	}
	m.tickErr = ""
	if !changed {
		return
	}
	c, _ := m.clients.selected()
	m.clients.reload(c.ID)
	p, _ := m.projects.selected()
	m.projects.reload(p.ID)
	m.refreshEntries()
	m.clientProjectsOf = 0
}
