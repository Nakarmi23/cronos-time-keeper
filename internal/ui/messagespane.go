package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
)

// messagesPane shows the session's messageHistory, newest at the bottom. It
// scrolls like a pager, by rendered line, with no cursor row, and follows
// the newest Messages unless scrolled up from the bottom.
type messagesPane struct {
	offset     int       // the first line in view
	top        lineKey   // the first line in view, kept while scrolled up as lines come and go
	height     int       // how many lines the pane shows, as of the last fit
	lines      []lineKey // the lines the history renders to, as of the last fit
	scrolledUp bool      // whether the bottom line is out of view, so new lines don't move it
	pendingG   bool      // whether g was pressed, waiting for a second g
}

// messageLine is a rendered line of the history, which line it is, and
// how many Messages have been seen in full once it has: a Message counts
// once its last line has.
type messageLine struct {
	text        string
	key         lineKey
	seenThrough int
}

// lineKey is which line of the history a line is, for as long as it is
// kept and whatever the width: the row of a Message in its batch, both
// counted from 0, or the batch's header, as Message -1. Keys order lines
// as they are shown.
type lineKey struct{ batch, message, row int }

// before is whether k is shown above l.
func (k lineKey) before(l lineKey) bool {
	if k.batch != l.batch {
		return k.batch < l.batch
	}
	if k.message != l.message {
		return k.message < l.message
	}
	return k.row < l.row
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
// header, dim, or highlighted for the batch whose id is highlighted, then
// one line for each Message, marked and coloured by its kind and
// word-wrapped under its first line.
func renderHistory(h messageHistory, width int, dateLayout string, timeLayout config.TimeLayout, highlighted int) []messageLine {
	var lines []messageLine
	var before time.Time
	for _, b := range h.batches {
		header := lineKey{b.id, -1, 0}
		style := dimStyle
		if b.id == highlighted {
			style = highlightStyle
		}
		lines = append(lines, messageLine{style.Render(batchHeader(b, before, dateLayout, timeLayout)), header, b.first})
		before = b.at
		for i, msg := range b.messages {
			mark := messageMarks[msg.kind]
			wrapped := strings.Split(wrap(msg.text, max(width-2, 1)), "\n")
			for j, text := range wrapped {
				seen := b.first + i
				if j == len(wrapped)-1 {
					seen++
				}
				key := lineKey{b.id, b.dropped + i, j}
				lines = append(lines, messageLine{mark.style.Render(mark.mark + " " + text), key, seen})
				mark.mark = " "
			}
		}
	}
	return lines
}

// batchHeader is the line above b's Messages, after a batch delivered at
// before, or the zero time for the first: b's time, its date too, laid
// out as dateLayout, when the day has changed since before, its time to
// the second in timeLayout, and ×N when it was delivered N times in a
// row.
func batchHeader(b messageBatch, before time.Time, dateLayout string, timeLayout config.TimeLayout) string {
	header := b.at.Format(timeLayout.Second)
	if !before.IsZero() && !sameDay(before, b.at) {
		header = b.at.Format(dateLayout) + " " + header
	}
	if b.repeats > 1 {
		header += fmt.Sprintf(" ×%d", b.repeats)
	}
	return header
}

// sameDay is whether a and b fall on the same calendar day.
func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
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

// fit moves the window, height lines tall, over lines: to the bottom
// unless scrolled up, and otherwise to the line it starts at, or the first
// after it once that line has been dropped, within them.
func (p *messagesPane) fit(lines []lineKey, height int) {
	p.height, p.lines = max(height, 1), lines
	bottom := max(len(lines)-p.height, 0)
	if p.scrolledUp {
		p.offset, _ = slices.BinarySearchFunc(lines, p.top, func(l, top lineKey) int {
			if l.before(top) {
				return -1
			}
			return 1
		})
	} else {
		p.offset = bottom
	}
	p.offset = min(max(p.offset, 0), bottom)
	p.scrolledUp = p.offset < bottom
	if len(lines) > 0 {
		p.top = lines[p.offset]
	}
}

// scrollBy moves the window n lines down, or up when n is negative.
func (p *messagesPane) scrollBy(n int) {
	if len(p.lines) == 0 {
		return
	}
	p.top = p.lines[min(max(p.offset+n, 0), len(p.lines)-1)]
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
		p.scrollBy(-len(p.lines))
	case mv.bottom:
		p.scrollBy(len(p.lines))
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

// bar is the pane's scrollbar over the lines it last fit.
func (p messagesPane) bar() scrollbar {
	return scrollbar{p.offset, p.lastInView(len(p.lines)) - p.offset, len(p.lines)}
}

// footer is "↓ N new" while unseen Messages are below the window, and the
// window's last line out of all of them otherwise, as in "40 of 52".
func (p messagesPane) footer(unseen int) string {
	switch {
	case p.scrolledUp && unseen > 0:
		return fmt.Sprintf("↓ %d new", unseen)
	case len(p.lines) == 0:
		return ""
	}
	return fmt.Sprintf("%d of %d", p.lastInView(len(p.lines)), len(p.lines))
}
