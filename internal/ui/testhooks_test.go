package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// StatusExpiry is the message that clears the status bar's message, as
// its timer sends after a few seconds.
func StatusExpiry(m tea.Model) tea.Msg {
	return statusExpiredMsg{id: m.(Model).message.id}
}

// SetClock makes m read the time from now, so the times it shows are
// known.
func SetClock(m tea.Model, now func() time.Time) tea.Model {
	model := m.(Model)
	model.now = now
	return model
}
