package ui

import (
	"slices"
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
// returns its messages to the root model, which shows news in the status
// bar, and warnings and errors in an alert. Warnings about a change not
// yet made are asked about instead, as a confirmDialog; an alert's are
// about what was already done, such as the items a bulk action couldn't
// change.
type message struct {
	text string
	kind messageKind
}

// messageDuration is how long news stays in the status bar.
const messageDuration = 4 * time.Second

// statusMessage is news shown in the status bar until the timer started
// for it, by its id, clears it.
type statusMessage struct {
	text string
	id   int
}

// statusExpiredMsg says the status bar's message numbered id has been up
// for messageDuration. A newer message has a new id, so it stays.
type statusExpiredMsg struct{ id int }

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

// alert shows errors and warnings in a box over the screen. The root
// model sends it every key until one acknowledges it, so it can't be
// missed.
type alert struct {
	messages []message
}

// help is the keys that acknowledge the alert.
func (a alert) help() []key.Binding {
	return []key.Binding{keys.acknowledge}
}

// View is the alert's box, with its messages wrapped to width. It is an
// error box if any of them is an error, and a warning box otherwise.
func (a alert) View(width int) string {
	title, titleStyle, box := "Error", errorStyle, errorBoxStyle
	if !slices.ContainsFunc(a.messages, func(n message) bool { return n.kind == messageError }) {
		title, titleStyle, box = "Warning", warningStyle, dialogStyle
	}
	if len(a.messages) > 1 {
		title += "s"
	}
	lines := []string{headerStyle.Inherit(titleStyle).Render(title), ""}
	for _, n := range a.messages {
		style := errorStyle
		if n.kind == messageWarning {
			style = warningStyle
		}
		lines = append(lines, style.Render(wrap(n.text, width)))
	}
	body := strings.Join(lines, "\n")
	button := focusedButtonStyle.Render(buttonLabel("Continue", keys.acknowledge))
	return box.Render(lipgloss.JoinVertical(lipgloss.Left,
		body,
		"",
		lipgloss.PlaceHorizontal(max(lipgloss.Width(body), lipgloss.Width(button)), lipgloss.Right, button),
	))
}

// deliverMessages takes the messages gathered since the last update,
// logs them as one batch, and shows them: news in the status bar, starting the
// timer that clears it, and warnings and errors in an alert, added to any
// already open.
func (m *Model) deliverMessages() tea.Cmd {
	messages := m.messages
	m.messages = nil
	logged := m.logMessages(messages)
	var news []string
	for _, n := range messages {
		if n.kind == messageInfo {
			news = append(news, n.text)
			continue
		}
		if m.alert == nil {
			m.alert = &alert{}
		}
		m.alert.messages = append(m.alert.messages, n)
	}
	if len(news) == 0 {
		return logged
	}
	m.message = statusMessage{text: strings.Join(news, " "), id: m.message.id + 1}
	id := m.message.id
	return tea.Batch(logged, tea.Tick(messageDuration, func(time.Time) tea.Msg { return statusExpiredMsg{id} }))
}
