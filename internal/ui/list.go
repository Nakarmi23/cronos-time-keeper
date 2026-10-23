package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// noticeKind is how a notice reads: as news, a warning or an error.
type noticeKind int

const (
	noticeInfo noticeKind = iota
	noticeWarning
	noticeError
)

// notice is a line telling the user what their last action did.
type notice struct {
	text string
	kind noticeKind
}

// renderNotices styles each notice by its kind, one per line.
func renderNotices(notices []notice) string {
	lines := make([]string, len(notices))
	for i, n := range notices {
		switch n.kind {
		case noticeWarning:
			lines[i] = warningStyle.Render("Warning: " + n.text)
		case noticeError:
			lines[i] = errorStyle.Render(n.text)
		default:
			lines[i] = successStyle.Render(n.text)
		}
	}
	return strings.Join(lines, "\n")
}

// renderTable lays out a header and rows in aligned columns, marking the row
// at cursor (or none, when it is negative) and dimming the rows dim picks.
func renderTable(header []string, rows [][]string, cursor int, dim func(row int) bool) string {
	widths := make([]int, len(header))
	for _, row := range append([][]string{header}, rows...) {
		for i, cell := range row {
			widths[i] = max(widths[i], lipgloss.Width(cell))
		}
	}
	line := func(row []string) string {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = cell + strings.Repeat(" ", widths[i]-lipgloss.Width(cell))
		}
		return strings.Join(cells, "  ")
	}

	lines := []string{"  " + headerStyle.Render(line(header))}
	for r, row := range rows {
		switch {
		case r == cursor:
			lines = append(lines, selectedStyle.Render("> "+line(row)))
		case dim(r):
			lines = append(lines, "  "+dimStyle.Render(line(row)))
		default:
			lines = append(lines, "  "+line(row))
		}
	}
	return strings.Join(lines, "\n")
}
