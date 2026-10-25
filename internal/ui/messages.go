package ui

import (
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// noticeKind is how a notice reads: as news, a warning or an error.
type noticeKind int

const (
	noticeInfo noticeKind = iota
	noticeWarning
	noticeError
)

// notice is a line telling the user what their last action did. A pane
// leaves its notices for the root model, which shows news in the status
// bar, and warnings and errors in an alert. Warnings about a change not
// yet made are asked about instead, as a confirmDialog; an alert's are
// about what was already done, such as the items a bulk action couldn't
// change.
type notice struct {
	text string
	kind noticeKind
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

// alert shows errors and warnings in a box over the screen. The root
// model sends it every key until one acknowledges it, so it can't be
// missed.
type alert struct {
	notices []notice
}

// help is the keys that acknowledge the alert.
func (a alert) help() []key.Binding {
	return []key.Binding{keys.acknowledge}
}

// View is the alert's box, with its notices wrapped to width. It is an
// error box if any of them is an error, and a warning box otherwise.
func (a alert) View(width int) string {
	title, titleStyle, box := "Error", errorStyle, errorBoxStyle
	if !slices.ContainsFunc(a.notices, func(n notice) bool { return n.kind == noticeError }) {
		title, titleStyle, box = "Warning", warningStyle, dialogStyle
	}
	if len(a.notices) > 1 {
		title += "s"
	}
	lines := []string{headerStyle.Inherit(titleStyle).Render(title), ""}
	for _, n := range a.notices {
		style := errorStyle
		if n.kind == noticeWarning {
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

// deliverNotices takes the notices the panes left and shows them: news in
// the status bar, starting the timer that clears it, and warnings and
// errors in an alert, added to any already open.
func (m *Model) deliverNotices() tea.Cmd {
	notices := slices.Concat(m.notices, m.clients.notices, m.projects.notices)
	m.notices, m.clients.notices, m.projects.notices = nil, nil, nil
	var news []string
	for _, n := range notices {
		if n.kind == noticeInfo {
			news = append(news, n.text)
			continue
		}
		if m.alert == nil {
			m.alert = &alert{}
		}
		m.alert.notices = append(m.alert.notices, n)
	}
	if len(news) == 0 {
		return nil
	}
	m.message = statusMessage{text: strings.Join(news, " "), id: m.message.id + 1}
	id := m.message.id
	return tea.Tick(messageDuration, func(time.Time) tea.Msg { return statusExpiredMsg{id} })
}
