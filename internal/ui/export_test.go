package ui

import tea "charm.land/bubbletea/v2"

// StatusExpiry is the message that clears the status bar's message, as
// its timer sends after a few seconds.
func StatusExpiry(m tea.Model) tea.Msg {
	return statusExpiredMsg{id: m.(Model).message.id}
}
