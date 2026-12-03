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
// cut off at the bottom.
func renderPane(title, footer, content string, width, height int, focused bool) string {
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

	lines := strings.Split(content, "\n")
	rows := []string{top}
	for i := range height - 2 {
		line := ""
		if i -= paneTopPadding; i >= 0 && i < len(lines) {
			line = ansi.Truncate(lines[i], textWidth, "…")
		}
		rows = append(rows, left+" "+line+strings.Repeat(" ", max(textWidth-lipgloss.Width(line), 0))+" "+right)
	}
	return strings.Join(append(rows, bottom), "\n")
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
