package ui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

// renderTable lays out a header and the rows from up to to in aligned
// columns, as wide as every row needs so they don't shift as the window
// scrolls. It points at the row at cursor (or none, when it is negative),
// fills the rows selected in visual mode, for which marked is true, with a
// + before them, and dims the rows dim picks and the cells of dimCols.
func renderTable(header []string, rows [][]string, from, to, cursor int, marked, dim func(row int) bool, dimCols ...int) string {
	widths := make([]int, len(header))
	for _, row := range append([][]string{header}, rows...) {
		for i, cell := range row {
			widths[i] = max(widths[i], lipgloss.Width(cell))
		}
	}
	// line lays out row, padding its last cell too when padLast, so a
	// filled row is filled evenly.
	line := func(row []string, padLast bool, style func(col int) lipgloss.Style) string {
		cells := make([]string, len(row))
		for i, cell := range row {
			if i < len(row)-1 || padLast {
				cell += strings.Repeat(" ", widths[i]-lipgloss.Width(cell))
			}
			cells[i] = style(i).Render(cell)
		}
		return strings.Join(cells, "  ")
	}
	all := func(style lipgloss.Style) func(int) lipgloss.Style {
		return func(int) lipgloss.Style { return style }
	}

	lines := []string{"  " + line(header, false, all(headerStyle))}
	for r := from; r < to; r++ {
		row := rows[r]
		pointer := " "
		if r == cursor {
			pointer = selectedStyle.Render(">")
		}
		switch {
		case marked(r):
			lines = append(lines, pointer+markedStyle.Render("+"+line(row, true, all(lipgloss.NewStyle()))))
		case r == cursor:
			lines = append(lines, pointer+" "+line(row, false, all(selectedStyle)))
		case dim(r):
			lines = append(lines, "  "+line(row, false, all(dimStyle)))
		default:
			lines = append(lines, "  "+line(row, false, func(col int) lipgloss.Style {
				if slices.Contains(dimCols, col) {
					return dimStyle
				}
				return lipgloss.NewStyle()
			}))
		}
	}
	return strings.Join(lines, "\n")
}

// stackList stacks a list pane's sections, a blank line apart: those above
// its table, the table, and those below it.
func stackList(above []string, table string, below []string) string {
	return strings.Join(append(append(above, table), below...), "\n\n")
}

// tableRowAt is the row on line of a list pane's content, stacked as
// stackList does with the sections above its table, while s shows the
// rows in view out of count, if a row is on that line.
func tableRowAt(line int, above []string, s scroller, count int) (int, bool) {
	first := 1 // the header
	for _, section := range above {
		first += lipgloss.Height(section) + 1
	}
	from, to := s.window(count)
	r := from + line - first
	return r, line >= first && r < to
}

// tableRows is how many rows of a table fit in height lines, under its
// header, beside the sections stacked above and below it.
func tableRows(height int, above, below []string) int {
	used := 1 // the header
	for _, s := range append(above, below...) {
		used += lipgloss.Height(s) + 1
	}
	return max(height-used, 1)
}
