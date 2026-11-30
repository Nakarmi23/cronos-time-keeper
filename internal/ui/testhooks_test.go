package ui

import (
	"context"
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

// SetChangeCheck makes m check for changes made elsewhere with check, so
// the check can fail and work again.
func SetChangeCheck(m tea.Model, check func() (bool, error)) tea.Model {
	model := m.(Model)
	model.dataChanged = func(context.Context) (bool, error) { return check() }
	return model
}

// HighlightExpiry is the message that ends the newest Message batch's
// highlight, as its timer sends after a few seconds.
func HighlightExpiry(m tea.Model) tea.Msg {
	return highlightExpiredMsg{id: m.(Model).highlight}
}
