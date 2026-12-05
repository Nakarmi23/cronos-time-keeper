package ui

import (
	"fmt"

	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
)

// tier is how much of the Track view fits in the terminal, picked from its
// size again on every resize.
type tier int

const (
	// tooSmall shows a message instead of the view.
	tooSmall tier = iota
	// focusedOnly shows the focused pane alone between the bars.
	focusedOnly
	// accordion collapses the left column's pane without focus to its
	// title, and shows Detail only while the left column has focus.
	accordion
	// full shows both columns with every pane in them.
	full
)

// The smallest terminal of each tier.
const (
	minWidth, minHeight = 40, 10
	accordionWidth      = 60
	fullWidth           = 100
)

// The left column takes a quarter of the width, which is plenty for the
// names it lists, but no less than minLeftWidth and no more than
// maxLeftWidth, so a wide terminal gives the room to Entries. It never
// takes more than a third.
const (
	minLeftWidth = 24
	maxLeftWidth = 40
)

// tier is the tier for the terminal's size, or full until it is known.
func (m Model) tier() tier {
	switch {
	case m.width == 0:
		return full
	case m.width < minWidth || m.height < minHeight:
		return tooSmall
	case m.width < accordionWidth:
		return focusedOnly
	case m.width < fullWidth:
		return accordion
	}
	return full
}

// box is where a pane is on screen, from the cell at its top left, and
// how big: collapsed to its title when it is one line tall, and not shown
// when it is no lines tall.
type box struct {
	x, y, width, height int
}

// contains reports whether the cell at x, y is in b.
func (b box) contains(x, y int) bool {
	return x >= b.x && x < b.x+b.width && y >= b.y && y < b.y+b.height
}

// contentLine is the line of b's content at screen line y, if it is
// inside b's borders, below its padding: never in a collapsed pane.
func (b box) contentLine(y int) (int, bool) {
	line := y - b.y - 1 - paneTopPadding
	return line, line >= 0 && line < paneTextHeight(b.height)
}

// stack is boxes width wide stacked down from the cell at x, y, as tall
// as heights.
func stack(x, y, width int, heights ...int) []box {
	boxes := make([]box, len(heights))
	for i, h := range heights {
		boxes[i] = box{x, y, width, h}
		y += h
	}
	return boxes
}

// layout is where each pane is on the screen, and the line the hint bar
// starts on.
type layout struct {
	clients, projects, entries, detail, messages box
	hintBar                                      int
}

// layout fills the screen between the status bar and the hint bar,
// keeping the hint bar at the bottom, with panes as the tier allows: a
// left column of Clients over Projects, and a right one of Entries over
// Detail beside Messages. Entries, where time is tracked, takes most of
// it.
func (m Model) layout() layout {
	top := lipgloss.Height(m.statusBar())
	height := max(m.height-top-lipgloss.Height(m.hintBar()), 0)
	leftWidth := min(max(m.width/4, minLeftWidth), maxLeftWidth, m.width/3)
	rightWidth := m.width - leftWidth
	l := layout{hintBar: top + height}
	placeLeft := func(clients, projects int) {
		b := stack(0, top, leftWidth, clients, projects)
		l.clients, l.projects = b[0], b[1]
	}
	placeRight := func(entries, detail, messages int) {
		b := stack(leftWidth, top, rightWidth, entries, detail, messages)
		l.entries, l.detail, l.messages = b[0], b[1], b[2]
	}
	switch m.tier() {
	case focusedOnly:
		all := box{0, top, m.width, height}
		switch m.focus {
		case clientsPaneID:
			l.clients = all
		case projectsPaneID:
			l.projects = all
		case messagesPaneID:
			l.messages = all
		default:
			l.entries = all
		}
	case accordion:
		if m.lastLeft == projectsPaneID {
			placeLeft(1, height-1)
		} else {
			placeLeft(height-1, 1)
		}
		// The focused pane of the right column fills it between the
		// others' titles: Detail only while the left column has focus.
		switch m.focus {
		case entriesPaneID:
			placeRight(height-1, 0, 1)
		case messagesPaneID:
			placeRight(1, 0, height-1)
		default:
			placeRight(1, height-2, 1)
		}
	case full:
		placeLeft(height/2, height-height/2)
		placeRight(height*2/3, height-height*2/3, 0)
		// Detail and Messages share the bottom row, side by side.
		l.detail.width = rightWidth - rightWidth/2
		l.messages = l.detail
		l.messages.x, l.messages.width = l.detail.x+l.detail.width, rightWidth/2
	}
	return l
}

// box is where the pane p is on the screen.
func (l layout) box(p pane) box {
	switch p {
	case clientsPaneID:
		return l.clients
	case projectsPaneID:
		return l.projects
	case messagesPaneID:
		return l.messages
	}
	return l.entries
}

// fitLists scrolls each list to fit its pane, or the pane it would have
// with focus while it is collapsed or not shown, so its rows don't scroll
// as it comes back.
func (m *Model) fitLists() {
	clients := m.focusOn(clientsPaneID).layout().clients
	projects := m.focusOn(projectsPaneID).layout().projects
	entries := m.focusOn(entriesPaneID).layout().entries
	m.track.clients.fit(paneTextWidth(clients.width), paneTextHeight(clients.height))
	m.track.projects.fit(paneTextWidth(projects.width), paneTextHeight(projects.height))
	m.track.entries.fit(paneTextHeight(entries.height))
}

// historyLines is the history rendered width columns wide, with dates as
// date_format says.
func (m Model) historyLines(width int) []messageLine {
	if m.historyCache == nil {
		return renderHistory(m.history, width, m.dateLayout, m.timeLayout, m.highlighted)
	}
	return m.historyCache.lines(m, width)
}

// historyCache is the history as last rendered, at each width asked for,
// so it is drawn again only when it or how it is drawn changes, not on
// every update: a full history is up to a thousand styled lines. The
// lines it returns are shared, and must not be changed.
type historyCache struct {
	key     historyKey
	byWidth map[int][]messageLine
}

// historyKey is everything the history's rendering depends on but width.
type historyKey struct {
	rev         int64
	dateLayout  string
	timeLayout  config.TimeLayout
	highlighted int
}

// lines is m's history rendered width columns wide, as renderHistory
// draws it.
func (c *historyCache) lines(m Model, width int) []messageLine {
	key := historyKey{m.history.rev, m.dateLayout, m.timeLayout, m.highlighted}
	if key != c.key || c.byWidth == nil {
		c.key, c.byWidth = key, map[int][]messageLine{}
	}
	lines, ok := c.byWidth[width]
	if !ok {
		lines = renderHistory(m.history, width, m.dateLayout, m.timeLayout, m.highlighted)
		c.byWidth[width] = lines
	}
	return lines
}

// fitMessages fits the Messages pane to the history, in the pane it has, or
// the one it would have with focus while it is not shown, and counts what
// it shows as seen.
func (m *Model) fitMessages() {
	b := m.layout().messages
	if b.height <= 1 {
		b = m.focusOn(messagesPaneID).layout().messages
	}
	lines := m.historyLines(paneTextWidth(b.width))
	keys := make([]lineKey, len(lines))
	for i, l := range lines {
		keys[i] = l.key
	}
	m.messagesPane.fit(keys, paneTextHeight(b.height))
	if shown := m.layout().messages; shown.height > 1 {
		if last := m.messagesPane.lastInView(len(lines)); last > 0 {
			m.history.markSeen(lines[last-1].seenThrough)
		}
	}
}

// screen draws the status bar, the panes where the layout puts them, and
// the hint bar.
func (m Model) screen() string {
	l := m.layout()
	layers := []*lipgloss.Layer{
		lipgloss.NewLayer(m.statusBar()),
		lipgloss.NewLayer(m.hintBar()).Y(l.hintBar),
	}
	for _, p := range []struct {
		box     box
		title   string
		footer  string
		focused bool
		bar     scrollbar
		content func(width, height int) string
	}{
		{l.clients, "[1] Clients", m.track.clients.position(), m.focus == clientsPaneID, m.track.clients.bar(),
			func(width, _ int) string {
				return m.track.clients.View(width, m.now(), m.focus == clientsPaneID, m.stripColor)
			}},
		{l.projects, m.track.projects.narrowing.breadcrumb("[2] Projects"), m.track.projects.position(), m.focus == projectsPaneID, m.track.projects.bar(),
			func(width, _ int) string {
				return m.track.projects.View(width, m.now(), m.focus == projectsPaneID, m.stripColor)
			}},
		{l.entries, m.track.entries.title(m.now()), m.track.entries.position(), m.focus == entriesPaneID, m.track.entries.bar(),
			func(width, _ int) string {
				return m.track.entries.View(width, m.now(), m.focus == entriesPaneID, m.stripColor)
			}},
		{l.detail, "Detail", "", false, scrollbar{}, m.detail},
		{l.messages, "[4] Messages", m.messagesPane.footer(m.history.unseen()), m.focus == messagesPaneID, m.messagesPane.bar(),
			func(width, _ int) string { return m.messagesPane.View(m.historyLines(width), width) }},
	} {
		if pane := p.box.render(p.title, p.footer, p.focused, p.bar, p.content); pane != "" {
			layers = append(layers, lipgloss.NewLayer(pane).X(p.box.x).Y(p.box.y))
		}
	}
	return lipgloss.NewCompositor(layers...).Render()
}

// render draws a pane in b with content, which is only asked for when the
// pane is tall enough to show it, as wide and tall as its text can be, and
// bar's thumb. It is "" when b is not shown.
func (b box) render(title, footer string, focused bool, bar scrollbar, content func(width, height int) string) string {
	if b.height < 1 {
		return ""
	}
	text := ""
	if b.height > 1 { // not collapsed
		text = content(paneTextWidth(b.width), paneTextHeight(b.height))
	}
	return renderPane(title, footer, text, b.width, b.height, focused, bar)
}

// tooSmallView is the whole screen while the terminal is too small for
// the Track view: what size it needs, in the middle.
func (m Model) tooSmallView() string {
	text := wrap("Terminal too small", m.width) + "\n" +
		dimStyle.Render(wrap(fmt.Sprintf("Needs %d×%d, is %d×%d", minWidth, minHeight, m.width, m.height), m.width))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
		lipgloss.NewStyle().Align(lipgloss.Center).Render(text))
}
