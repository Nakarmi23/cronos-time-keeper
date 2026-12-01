package ui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
)

// tickInterval is how often the TUI ticks.
const tickInterval = time.Second

// TickMsg is the TUI's tick, sent every tickInterval. On each, the panes
// and the running Timer are reloaded if the data changed elsewhere, by the
// CLI or another TUI.
// It is exported so tests can send one without waiting.
type TickMsg struct{}

// tick waits tickInterval and sends the next TickMsg.
func tick() tea.Cmd {
	return tea.Tick(tickInterval, func(time.Time) tea.Msg { return TickMsg{} })
}

// reloadIfChanged reloads the panes if the data changed elsewhere since the
// last tick, keeping each on the item it had selected, where that is still
// listed. An error lasts, so it is told once, as it starts, not on every
// tick until it clears, and its clearing is told as news.
func (m *Model) reloadIfChanged() {
	changed, err := m.dataChanged(context.Background())
	if err != nil {
		if err.Error() != m.tickErr {
			m.tickErr = err.Error()
			m.messages = noteErr(m.messages, err)
		}
		return
	}
	if m.tickErr != "" {
		m.tickErr = ""
		m.messages = append(m.messages, message{"Reloading works again.", messageInfo})
	}
	if !changed {
		return
	}
	m.messages = append(m.messages, m.track.refresh(clientsPaneID, projectsPaneID)...)
	m.loadTimer()
}
