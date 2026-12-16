package ui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
)

// SetClock makes m read the time from now, so the times it shows are
// known.
func SetClock(m tea.Model, now func() time.Time) tea.Model {
	model := m.(Model)
	model.now = now
	model.track.entries.now = now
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

// TimerTicking reports whether m has a tick due to move the Timer on.
func TimerTicking(m tea.Model) bool {
	return m.(Model).timerTicking
}

// TimerTick is the message that moves the Timer on, as its tick sends
// every second while it runs.
func TimerTick() tea.Msg {
	return timerTickMsg{}
}

// PreviewedClient is the ID of the Client whose Projects Detail's preview
// was last loaded for, or 0 when none was.
func PreviewedClient(m tea.Model) int64 {
	return m.(Model).track.previewOf
}

// UpdateCheck runs the check for an Update m starts when it opens, and
// returns its result, or nil when m doesn't check or finds nothing.
func UpdateCheck(m tea.Model) tea.Msg {
	cmd := m.(Model).checkForUpdate()
	if cmd == nil {
		return nil
	}
	return cmd()
}

// UpdateDownloadEvent waits for the Update m is downloading to move on,
// and returns what it reports, or nil once it has nothing more to report
// or none is downloading.
func UpdateDownloadEvent(m tea.Model) tea.Msg {
	model := m.(Model)
	if model.offer == nil || model.offer.download == nil {
		return nil
	}
	return model.offer.download.next()()
}

// ReleaseNotesCheck runs the look for Release Notes m starts when it
// opens, and returns its result, or nil when m doesn't look or has none
// to show.
func ReleaseNotesCheck(m tea.Model) tea.Msg {
	cmd := m.(Model).checkReleaseNotes()
	if cmd == nil {
		return nil
	}
	return cmd()
}
