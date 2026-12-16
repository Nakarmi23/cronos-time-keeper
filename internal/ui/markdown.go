package ui

import (
	"strings"

	"charm.land/glamour/v2"
	gansi "charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"github.com/charmbracelet/x/ansi"
)

// markdownLines renders md, Release Notes in Markdown, with glamour as
// lines at most width wide, styled for a dark terminal background or a
// light one. Links show as their text, linked where the terminal can, so
// release-please's commit links don't crowd the lines. Markdown glamour
// can't render shows as it is.
func markdownLines(md string, width int, light bool) []string {
	style := styles.DarkStyleConfig
	if light {
		style = styles.LightStyleConfig
	}
	// The dialog has margins of its own.
	noMargin := uint(0)
	style.Document.Margin = &noMargin
	out := md
	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(style),
		glamour.WithWordWrap(max(width, 10)),
		glamour.WithHyperlinkMode(gansi.HyperlinkModeInline),
	)
	if err == nil {
		if rendered, err := r.Render(md); err == nil {
			out = rendered
		}
	}
	lines := strings.Split(out, "\n")
	for len(lines) > 0 && blankLine(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blankLine(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// blankLine reports whether line shows nothing, whatever styling it has.
func blankLine(line string) bool {
	return strings.TrimSpace(ansi.Strip(line)) == ""
}
