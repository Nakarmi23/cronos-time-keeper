package ui

import (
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
// bar and warnings and errors in an alert.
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

// alert shows warnings and errors in a box over the screen. The root model
// sends it every key until one dismisses it, so it can't be missed.
type alert struct {
	notices []notice
}

// hasErrors is whether any of the alert's notices is an error, not just a
// warning.
func (a alert) hasErrors() bool {
	for _, n := range a.notices {
		if n.kind == noticeError {
			return true
		}
	}
	return false
}

// help is the keys that dismiss the alert.
func (a alert) help() []key.Binding {
	return []key.Binding{keys.dismiss}
}

// View is the alert's box, with its notices wrapped to width.
func (a alert) View(width int) string {
	title, style, box := "Warning", warningStyle, warningBoxStyle
	if a.hasErrors() {
		title, style, box = "Error", errorStyle, errorBoxStyle
	}
	if len(a.notices) > 1 {
		title += "s"
	}
	lines := []string{headerStyle.Inherit(style).Render(title), ""}
	for _, n := range a.notices {
		s := warningStyle
		if n.kind == noticeError {
			s = errorStyle
		}
		lines = append(lines, s.Render(wrap(n.text, width)))
	}
	body := strings.Join(lines, "\n")
	button := focusedButtonStyle.Render(buttonLabel("OK", keys.dismiss))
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
	notices := append(m.clients.notices, m.projects.notices...)
	m.clients.notices, m.projects.notices = nil, nil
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
