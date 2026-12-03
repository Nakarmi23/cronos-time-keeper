package ui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// listRow is one row of a list pane: a name, and what to say about it,
// dim, at the pane's right edge.
type listRow struct {
	name, meta string
	archived   bool
	// narrowedTo is whether the row is the one another pane is narrowed
	// to, marked in the gutter.
	narrowedTo bool
}

// listGutter is how many columns a list keeps left of its names: one for
// the cursor's bar and one for the narrowMark, or the + of a row selected
// in visual mode.
const listGutter = 2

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

// renderList lays out the rows from up to to, width columns wide, each
// with its name on the left and its meta on the right edge, cut off with
// an ellipsis when they don't both fit. It puts the cursorBar beside the
// row at cursor (or none, when it is negative) and, in a focused pane,
// draws that row in the accent colour, filled with fill, if the terminal
// said what that is; without focus the row is drawn as any other. It
// fills the rows selected in visual mode, for which marked is true, with
// a + before them, sets the narrowMark beside the row narrowed to, and
// dims archived rows. A rule is drawn above the row at ruleAt, when it is
// in view and not the first row shown, to set the rows above it apart.
func renderList(rows []listRow, from, to, width, cursor, ruleAt int, marked func(row int) bool, focused bool, fill color.Color) string {
	cursorStyle, cursorMetaStyle := selectedStyle, dimStyle
	if fill != nil {
		cursorStyle, cursorMetaStyle = cursorStyle.Background(fill), cursorMetaStyle.Background(fill)
	}
	body := max(width-listGutter, 1)

	var lines []string
	for r := from; r < to; r++ {
		if r == ruleAt && r > from {
			lines = append(lines, dimStyle.Render(strings.Repeat("─", width)))
		}
		row := rows[r]
		name := row.name
		if row.archived {
			name = archivedMark + name
		}
		// The meta gets up to two fifths of the row, and the name the rest.
		meta := ansi.Truncate(row.meta, body*2/5, "…")
		room := body
		if meta != "" {
			room -= lipgloss.Width(meta) + 1
		}
		name = ansi.Truncate(name, max(room, 1), "…")
		gap := strings.Repeat(" ", max(body-lipgloss.Width(name)-lipgloss.Width(meta), 1))

		bar := " "
		if r == cursor {
			bar = cursorBar(focused)
		}
		mark := " "
		if row.narrowedTo {
			mark = narrowMarkStyle.Render(narrowMark)
		}
		switch {
		case marked(r):
			lines = append(lines, bar+markedStyle.Render("+"+name+gap+meta))
		case r == cursor && focused:
			if row.narrowedTo {
				mark = cursorStyle.Render(narrowMark)
			} else {
				mark = cursorStyle.Render(" ")
			}
			lines = append(lines, bar+mark+cursorStyle.Render(name+gap)+cursorMetaStyle.Render(meta))
		case row.archived:
			lines = append(lines, bar+mark+dimStyle.Render(name+gap+meta))
		default:
			lines = append(lines, bar+mark+name+gap+dimStyle.Render(meta))
		}
	}
	return strings.Join(lines, "\n")
}

// stackList stacks a list pane's sections, a blank line apart: those above
// its list, the list, and those below it.
func stackList(above []string, list string, below []string) string {
	return strings.Join(append(append(above, list), below...), "\n\n")
}

// listRowAt is the row on line of a list pane's content, stacked as
// stackList does with the sections above its list, while s shows the rows
// in view out of count with a rule above the row at ruleAt, as
// renderList draws them, if a row is on that line.
func listRowAt(line int, above []string, s scroller, count, ruleAt int) (int, bool) {
	first := 0
	for _, section := range above {
		first += lipgloss.Height(section) + 1
	}
	from, to := s.window(count)
	l := line - first
	if rule := ruleAt - from; ruleAt > from && ruleAt < to && l >= rule {
		if l == rule {
			return 0, false
		}
		l--
	}
	r := from + l
	return r, l >= 0 && r < to
}

// listRows is how many rows of a list fit in height lines, beside the
// sections stacked above and below it, keeping a line for its rule if it
// has one.
func listRows(height int, above, below []string, rule bool) int {
	used := 0
	if rule {
		used++
	}
	for _, s := range append(above, below...) {
		used += lipgloss.Height(s) + 1
	}
	return max(height-used, 1)
}
