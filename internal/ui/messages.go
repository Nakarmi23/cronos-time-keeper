package ui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// messageKind is how a message reads: as news, a warning or an error.
type messageKind int

const (
	messageInfo messageKind = iota
	messageWarning
	messageError
)

// message is a line telling the user what their last action did. A pane
// returns its messages to the root model, which logs them all for the
// Messages pane, and shows errors in an alert too, so a failed action
// can't go unnoticed. Warnings logged are about what was already done or
// not needed, such as the items a bulk action skipped; warnings about a
// change not yet made are asked about instead, as a confirmDialog.
type message struct {
	text string
	kind messageKind
}

// messageDuration is how long the newest Message batch is highlighted.
const messageDuration = 4 * time.Second

// highlightExpiredMsg says the highlight started numbered id has been up
// for messageDuration. A newer batch's, or a repeat's merged into the
// batch before, has a new id, so it stays.
type highlightExpiredMsg struct{ id int }

// logMessages keeps messages in the history as one batch, highlighting it
// until the timer it returns ends that highlight.
func (m *Model) logMessages(messages []message) tea.Cmd {
	if len(messages) == 0 {
		return nil
	}
	m.history.add(m.now(), messages)
	m.highlighted = m.history.newestID()
	m.highlight++
	id := m.highlight
	return tea.Tick(messageDuration, func(time.Time) tea.Msg { return highlightExpiredMsg{id} })
}

// alert shows errors in a box over the screen. The root
// model sends it every key until one acknowledges it, so it can't be
// missed.
type alert struct {
	messages []message
	numbers  []int // each Message's number in the history, from 1
}

// help is the keys that acknowledge the alert.
func (a alert) help() []key.Binding {
	return []key.Binding{keys.acknowledge}
}

// View is the alert's box, with its errors wrapped to width.
func (a alert) View(width int) string {
	title := "Error"
	if len(a.messages) > 1 {
		title += "s"
	}
	lines := []string{headerStyle.Inherit(errorStyle).Render(title), ""}
	for _, n := range a.messages {
		lines = append(lines, errorStyle.Render(wrap(n.text, width)))
	}
	body := strings.Join(lines, "\n")
	button := focusedButtonStyle.Render(buttonLabel("Continue", keys.acknowledge))
	return errorBoxStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		body,
		"",
		lipgloss.PlaceHorizontal(max(lipgloss.Width(body), lipgloss.Width(button)), lipgloss.Right, button),
	))
}

// deliverMessages takes the messages gathered since the last update,
// logs them as one batch, and shows the errors in an alert too, added to
// any already open, even when the batch repeats the one before.
func (m *Model) deliverMessages() tea.Cmd {
	messages := m.messages
	m.messages = nil
	first := m.history.count
	logged := m.logMessages(messages)
	for i, n := range messages {
		if n.kind != messageError {
			continue
		}
		if m.alert == nil {
			m.alert = &alert{}
		}
		m.alert.messages = append(m.alert.messages, n)
		m.alert.numbers = append(m.alert.numbers, first+i+1)
	}
	return logged
}
