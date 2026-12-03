package ui

import (
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// listRow is one card of a list pane: a name, with its time this Week on
// the right edge, over a dim detail line.
type listRow struct {
	name string
	// details is what to say about the row, dim, under its name: parts
	// joined with " · ", the last dropped first when they don't all fit.
	details []string
	// week is the row's time this Week, shown when it is not 0, and
	// ticking with a ● while the running Timer counts in it.
	week     service.WeekTotal
	archived bool
	// narrowedTo is whether the row is the one another pane is narrowed
	// to, marked in the gutter.
	narrowedTo bool
}

// listGutter is how many columns a list keeps left of its names: one for
// the cursor's bar and one for the narrowMark, or the + of a row selected
// in visual mode.
const listGutter = 2

// cardHeight is how many lines each card of a list takes: its two lines
// and a blank line after. Every card is as tall, so the list scrolls by
// cards.
const cardHeight = 3

// cursorBar is the bar beside the cursor's row or card: in the accent
// colour in the focused pane, and dim in the others.
func cursorBar(focused bool) string {
	if focused {
		return selectedStyle.Render("▌")
	}
	return dimStyle.Render("▌")
}

// narrowMark is set in the gutter beside the row narrowed to.
const narrowMark = "▸"

// archivedMark is set before an archived row's name, which is dimmed.
const archivedMark = "◌ "

// renderList lays out the cards of the rows from up to to, width columns
// wide, a blank line apart, with the times worked out by now. Each card
// has its name on the left and its time this Week on the right edge, the
// name cut off with an ellipsis when they don't both fit, over its
// details. It puts the cursorBar beside both lines of the card at cursor
// (or none, when it is negative) and, in a focused pane, draws that card
// in the accent colour, filled with fill, if the terminal said what that
// is; without focus the card is drawn as any other. It fills the cards
// selected in visual mode, for which marked is true, with a + before
// them, sets the narrowMark beside the card narrowed to, and dims archived
// cards. A rule is drawn above the card at ruleAt, when it is in view and
// not the first card shown, to set the cards above it apart.
func renderList(rows []listRow, from, to, width int, now time.Time, cursor, ruleAt int, marked func(row int) bool, focused bool, fill color.Color) string {
	var lines []string
	for r := from; r < to; r++ {
		if r > from {
			if r == ruleAt {
				lines = append(lines, dimStyle.Render(strings.Repeat("─", width)))
			} else {
				lines = append(lines, "")
			}
		}
		lines = append(lines, listCard(rows[r], width, now, r == cursor, focused, marked(r), fill)...)
	}
	return strings.Join(lines, "\n")
}

// listCard is row's two lines, as renderList draws them.
func listCard(row listRow, width int, now time.Time, cursor, focused, marked bool, fill color.Color) []string {
	body := max(width-listGutter, 1)
	name := row.name
	if row.archived {
		name = archivedMark + name
	}
	details := fitDetails(row.details, body)

	bar := " "
	if cursor {
		bar = cursorBar(focused)
	}
	if marked {
		line1 := spread(name, weekTime(row.week, now, lipgloss.NewStyle()), body, lipgloss.NewStyle())
		return []string{
			bar + markedStyle.Render("+"+ansi.Strip(line1)),
			bar + markedStyle.Render(" "+spread(details, "", body, lipgloss.NewStyle())),
		}
	}

	base, nameStyle, detailStyle := lipgloss.NewStyle(), lipgloss.NewStyle(), dimStyle
	switch {
	case cursor && focused:
		nameStyle = selectedStyle
		if fill != nil {
			base, nameStyle, detailStyle = base.Background(fill), nameStyle.Background(fill), detailStyle.Background(fill)
		}
	case row.archived:
		nameStyle = dimStyle
	}
	mark := base.Render(" ")
	if row.narrowedTo {
		markStyle := narrowMarkStyle
		if cursor && focused {
			markStyle = nameStyle
		}
		mark = markStyle.Render(narrowMark)
	}
	return []string{
		bar + mark + spread(nameStyle.Render(name), weekTime(row.week, now, base), body, base),
		bar + base.Render(" ") + spread(detailStyle.Render(details), "", body, base),
	}
}

// weekTime is a row's time this Week by now, dim, with a ● before it
// while the running Timer counts in it, or nothing when it is 0.
func weekTime(w service.WeekTotal, now time.Time, base lipgloss.Style) string {
	d := w.Duration(now)
	if d <= 0 && !w.Running() {
		return ""
	}
	text := dimStyle.Inherit(base).Render(formatElapsed(d))
	if w.Running() {
		return successStyle.Inherit(base).Render("● ") + text
	}
	return text
}

// fitDetails is parts joined with " · ", dropping whole parts from the
// end until they fit in width columns, so none is cut off mid-word.
func fitDetails(parts []string, width int) string {
	for n := len(parts); n > 0; n-- {
		if s := strings.Join(parts[:n], " · "); lipgloss.Width(s) <= width {
			return s
		}
	}
	return ""
}

// stackList stacks a list pane's sections, a blank line apart: those above
// its list, the list, and those below it.
func stackList(above []string, list string, below []string) string {
	return strings.Join(append(append(above, list), below...), "\n\n")
}

// listRowAt is the card on line of a list pane's content, stacked as
// stackList does with the sections above its list, while s shows the
// cards in view out of count with a rule above the card at ruleAt, as
// renderList draws them, if either line of a card is on that line.
func listRowAt(line int, above []string, s scroller, count, ruleAt int) (int, bool) {
	for _, section := range above {
		line -= lipgloss.Height(section) + 1
	}
	from, to := s.window(count)
	// Each card after the first starts a line after the one before ends,
	// blank or the rule, so every card starts cardHeight lines after the
	// one before.
	r := from + line/cardHeight
	return r, line >= 0 && line%cardHeight < cardHeight-1 && r < to
}

// listLines is how many lines of a list fit in height lines, beside the
// sections stacked above and below it.
func listLines(height int, above, below []string) int {
	used := 0
	for _, s := range append(above, below...) {
		used += lipgloss.Height(s) + 1
	}
	return max(height-used, 1)
}

// wheelItems is how many items, each height lines tall, to scroll a list
// for about n lines, down, or up when n is negative: whole items, at
// least one.
func wheelItems(n, height int) int {
	items := max(abs(n)/height, 1)
	if n < 0 {
		return -items
	}
	return items
}

// listCards is how many cards of a list fit in height lines, beside the
// sections stacked above and below it, at least one.
func listCards(height int, above, below []string) int {
	// The last card needs no line after it.
	return max((listLines(height, above, below)+1)/cardHeight, 1)
}
