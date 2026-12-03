package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// renderPane draws content in a rounded box of the given size, with title
// set into the top border and footer, if any, into the bottom one, and a
// blank line of padding between the title and the content, or, one line
// tall, collapses it to a rule with the title set into it. The
// focused pane's border is in the accent colour and the others are dim.
// Lines too wide for the box are cut off with an ellipsis, so prose should
// be wrapped to paneTextWidth first, and content too tall for the box is
// cut off at the bottom. When bar shows the content overflowing, its thumb
// is drawn over the right border, so a pane with more below shows it.
func renderPane(title, footer, content string, width, height int, focused bool, bar scrollbar) string {
	if width < 4 || height < 1 {
		return ""
	}
	border, borderStyle, titleStyle := lipgloss.RoundedBorder(), paneBorderStyle, paneTitleStyle
	if focused {
		borderStyle, titleStyle = focusedPaneBorderStyle, focusedPaneTitleStyle
	}

	inner, textWidth := width-2, paneTextWidth(width)
	// edge draws a top or bottom border with label set into it, one fill
	// character in from the left corner or, with alignRight, the right one.
	edge := func(leftCorner, fill, rightCorner, label string, alignRight bool) string {
		if label != "" {
			label = ansi.Truncate(" "+label+" ", max(inner-1, 0), "")
		}
		rest := strings.Repeat(fill, max(inner-1-lipgloss.Width(label), 0))
		if alignRight {
			return borderStyle.Render(leftCorner+rest) + titleStyle.Render(label) + borderStyle.Render(fill+rightCorner)
		}
		return borderStyle.Render(leftCorner+fill) + titleStyle.Render(label) + borderStyle.Render(rest+rightCorner)
	}
	if height == 1 {
		return edge(border.Top, border.Top, border.Top, title, false)
	}
	top := edge(border.TopLeft, border.Top, border.TopRight, title, false)
	bottom := edge(border.BottomLeft, border.Bottom, border.BottomRight, footer, true)
	left, right := borderStyle.Render(border.Left), borderStyle.Render(border.Right)
	thumb := borderStyle.Render(scrollThumb)
	thumbFrom, thumbTo := bar.thumb(height - 2)

	lines := strings.Split(content, "\n")
	rows := []string{top}
	for row := range height - 2 {
		line := ""
		if i := row - paneTopPadding; i >= 0 && i < len(lines) {
			line = ansi.Truncate(lines[i], textWidth, "…")
		}
		edge := right
		if row >= thumbFrom && row < thumbTo {
			edge = thumb
		}
		rows = append(rows, left+" "+line+strings.Repeat(" ", max(textWidth-lipgloss.Width(line), 0))+" "+edge)
	}
	return strings.Join(append(rows, bottom), "\n")
}

// scrollThumb is the scrollbar's thumb, drawn over a pane's right border.
const scrollThumb = "┃"

// scrollbar is where a pane's window is in what it scrolls through: from
// offset, shown of total, in rows, items or lines, whichever it scrolls by.
// The zero scrollbar is for a pane that doesn't scroll.
type scrollbar struct {
	offset, shown, total int
}

// thumb is the range of rows, from and to, that the thumb covers on a
// track rows tall, or an empty one when everything is in view.
func (s scrollbar) thumb(rows int) (from, to int) {
	if s.total <= s.shown || s.shown < 1 || rows < 1 {
		return 0, 0
	}
	size := min(max(rows*s.shown/s.total, 1), rows-1)
	if size < 1 {
		return 0, 0
	}
	// Rounded to the nearest row, but off the top as soon as the window
	// leaves it and off the bottom until it gets there, so the ends of
	// the track only ever mean the ends of the list.
	free, over := rows-size, s.total-s.shown
	from = (2*free*s.offset + over) / (2 * over)
	if s.offset > 0 {
		from = max(from, min(1, free))
	}
	if s.offset < over {
		from = min(from, max(free-1, 0))
	}
	return from, from + size
}

// paneTextWidth is how wide content can be in a pane width columns wide:
// inside its borders, with a space of padding on each side.
func paneTextWidth(width int) int {
	return max(width-4, 1)
}

// wrap word-wraps text to width, for prose in a pane.
func wrap(text string, width int) string {
	return ansi.Wrap(text, width, "")
}

// paneTopPadding is how many blank lines a pane keeps between its title
// and its content, so the first row doesn't crowd the title.
const paneTopPadding = 1

// paneTextHeight is how many lines of content fit in a pane height lines
// tall: inside its top and bottom borders, below its padding.
func paneTextHeight(height int) int {
	return max(height-2-paneTopPadding, 0)
}
