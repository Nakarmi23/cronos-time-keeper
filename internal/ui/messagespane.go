package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// messagesPane shows the session's messageHistory, newest at the bottom. It
// scrolls like a pager, by rendered line, with no cursor row, and follows
// the newest Messages unless scrolled up from the bottom.
type messagesPane struct {
	offset     int  // the first line in view
	height     int  // how many lines the pane shows, as of the last fit
	lines      int  // how many lines the history renders to, as of the last fit
	scrolledUp bool // whether the bottom line is out of view, so new lines don't move it
	pendingG   bool // whether g was pressed, waiting for a second g
}

// messageLine is a rendered line of the history, and how many Messages
// have been seen in full once it has: a Message counts once its last line
// has.
type messageLine struct {
	text        string
	seenThrough int
}

// messageMarks is the mark before each kind of Message, and its style.
var messageMarks = [...]struct {
	mark  string
	style lipgloss.Style
}{
	messageInfo:    {"✓", successStyle},
	messageWarning: {"!", warningStyle},
	messageError:   {"✗", errorStyle},
}

// renderHistory is the history's lines, width columns wide: each batch under its
// time, dim, then one line for each Message, marked and coloured by its
// kind and word-wrapped under its first line.
func renderHistory(h messageHistory, width int) []messageLine {
	var lines []messageLine
	for _, b := range h.batches {
		lines = append(lines, messageLine{dimStyle.Render(b.at.Format("15:04:05")), b.first})
		for i, msg := range b.messages {
			mark := messageMarks[msg.kind]
			wrapped := strings.Split(wrap(msg.text, max(width-2, 1)), "\n")
			for j, text := range wrapped {
				seen := b.first + i
				if j == len(wrapped)-1 {
					seen++
				}
				lines = append(lines, messageLine{mark.style.Render(mark.mark + " " + text), seen})
				mark.mark = " "
			}
		}
	}
	return lines
}

// inputMode is what keys mean in the pane: always commands, as it takes no
// text.
func (p messagesPane) inputMode() inputMode {
	return normalMode
}

// shortHelp is the few keys most worth showing in the hint bar: how to
// scroll, and, as there is nothing to act on, how to reach another pane.
func (p messagesPane) shortHelp() []key.Binding {
	return []key.Binding{keys.up, keys.down, keys.top, keys.halfPageDown, keys.focusPane}
}

// fullHelp is every key that applies, for the help popup.
func (p messagesPane) fullHelp() []key.Binding {
	return motionHelp()
}

// fit moves the window, height lines tall, over lines lines: to the bottom
// unless scrolled up, and within them.
func (p *messagesPane) fit(lines, height int) {
	p.height, p.lines = max(height, 1), lines
	bottom := max(lines-p.height, 0)
	if !p.scrolledUp {
		p.offset = bottom
	}
	p.offset = min(max(p.offset, 0), bottom)
	p.scrolledUp = p.offset < bottom
}

// scrollBy moves the window n lines down, or up when n is negative.
func (p *messagesPane) scrollBy(n int) {
	p.offset += n
	p.scrolledUp = true // fit works out whether it still is
	p.fit(p.lines, p.height)
}

// Update scrolls the pane for a motion key.
func (p messagesPane) Update(msg tea.Msg) (messagesPane, tea.Cmd) {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return p, nil
	}
	mv, ok := readMotion(press, &p.pendingG, p.height)
	switch {
	case !ok:
	case mv.top:
		p.scrollBy(-p.lines)
	case mv.bottom:
		p.scrollBy(p.lines)
	default:
		p.scrollBy(mv.rows)
	}
	return p, nil
}

// click does nothing, as the pane has no rows to pick.
func (p *messagesPane) click(width, line int) {}

// wheel scrolls the pane n lines down, or up when n is negative.
func (p *messagesPane) wheel(n int) {
	p.scrollBy(n)
}

// cancelPending forgets a g waiting for its second g.
func (p *messagesPane) cancelPending() {
	p.pendingG = false
}

// lastInView is how many of lines are at or above the window's bottom.
func (p messagesPane) lastInView(lines int) int {
	return min(p.offset+p.height, lines)
}

// View is the lines of the history in the window, or what to say while it is
// empty.
func (p messagesPane) View(lines []messageLine, width int) string {
	if len(lines) == 0 {
		return dimStyle.Render(wrap("No Messages yet.", width))
	}
	shown := make([]string, 0, p.height)
	for _, l := range lines[min(p.offset, len(lines)):p.lastInView(len(lines))] {
		shown = append(shown, l.text)
	}
	return strings.Join(shown, "\n")
}

// footer is "↓ N new" while unseen Messages are below the window, and the
// window's last line out of all of them otherwise, as in "40 of 52".
func (p messagesPane) footer(unseen int) string {
	switch {
	case p.scrolledUp && unseen > 0:
		return fmt.Sprintf("↓ %d new", unseen)
	case p.lines == 0:
		return ""
	}
	return fmt.Sprintf("%d of %d", p.lastInView(p.lines), p.lines)
}
