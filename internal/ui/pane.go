package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// renderPane draws content in a rounded box of the given size, with title
// set into the top border. The focused pane's border is in the accent
// colour and the others are dim. Lines too wide for the box are cut off
// with an ellipsis, so prose should be wrapped to paneTextWidth first, and
// content too tall for the box is cut off at the bottom.
func renderPane(title, content string, width, height int, focused bool) string {
	if width < 4 || height < 2 {
		return ""
	}
	border, borderStyle, titleStyle := lipgloss.RoundedBorder(), paneBorderStyle, paneTitleStyle
	if focused {
		borderStyle, titleStyle = focusedPaneBorderStyle, focusedPaneTitleStyle
	}

	inner, textWidth := width-2, paneTextWidth(width)
	label := ansi.Truncate(" "+title+" ", max(inner-1, 0), "")
	top := borderStyle.Render(border.TopLeft+border.Top) +
		titleStyle.Render(label) +
		borderStyle.Render(strings.Repeat(border.Top, max(inner-1-lipgloss.Width(label), 0))+border.TopRight)
	bottom := borderStyle.Render(border.BottomLeft + strings.Repeat(border.Bottom, inner) + border.BottomRight)
	left, right := borderStyle.Render(border.Left), borderStyle.Render(border.Right)

	lines := strings.Split(content, "\n")
	rows := []string{top}
	for i := range height - 2 {
		line := ""
		if i < len(lines) {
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
