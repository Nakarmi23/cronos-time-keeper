package ui

import (
	"strings"

	"charm.land/glamour/v2"
	gansi "charm.land/glamour/v2/ansi"
	"github.com/charmbracelet/x/ansi"
)

// markdownLines renders md, Release Notes in Markdown, with glamour as
// lines at most width wide, in Cronos's own colours (see markdownStyle).
// Links show as their text, linked where the terminal can, so
// release-please's commit links don't crowd the lines. Markdown glamour
// can't render shows as it is.
func markdownLines(md string, width int) []string {
	out := md
	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(markdownStyle()),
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

// markdownStyle is glamour's style in Cronos's colours, the terminal's 16
// ANSI colours like the rest of styles.go, so Markdown follows the
// terminal's theme, light or dark, as the screen does. Text is the
// terminal's own, headings are bold in the accent colour, without the #s
// that mark them, and what's set apart, links, code, rules and quotes,
// takes a colour of the palette rather than a background.
func markdownStyle() gansi.StyleConfig {
	// ANSI colour numbers, as glamour takes them, matching styles.go.
	const (
		accent = "5" // lipgloss.Magenta, accentColor
		dim    = "8" // lipgloss.BrightBlack, dimColor
		cyan   = "6" // lipgloss.Cyan
		yellow = "3" // lipgloss.Yellow
	)
	str := func(s string) *string { return &s }
	yes := func() *bool { b := true; return &b }
	zero, two := uint(0), uint(2)
	return gansi.StyleConfig{
		// The dialog has margins of its own.
		Document: gansi.StyleBlock{
			StylePrimitive: gansi.StylePrimitive{BlockPrefix: "\n", BlockSuffix: "\n"},
			Margin:         &zero,
		},
		BlockQuote: gansi.StyleBlock{
			StylePrimitive: gansi.StylePrimitive{Color: str(dim)},
			Indent:         func() *uint { u := uint(1); return &u }(),
			IndentToken:    str("│ "),
		},
		List: gansi.StyleList{LevelIndent: 2},
		Heading: gansi.StyleBlock{
			StylePrimitive: gansi.StylePrimitive{BlockSuffix: "\n", Color: str(accent), Bold: yes()},
		},
		H6: gansi.StyleBlock{
			StylePrimitive: gansi.StylePrimitive{Color: str(dim)},
		},
		Strikethrough: gansi.StylePrimitive{CrossedOut: yes()},
		Emph:          gansi.StylePrimitive{Italic: yes()},
		Strong:        gansi.StylePrimitive{Bold: yes()},
		HorizontalRule: gansi.StylePrimitive{
			Color:  str(dim),
			Format: "\n────────\n",
		},
		Item:        gansi.StylePrimitive{BlockPrefix: "• "},
		Enumeration: gansi.StylePrimitive{BlockPrefix: ". "},
		Task:        gansi.StyleTask{Ticked: "[✓] ", Unticked: "[ ] "},
		Link:        gansi.StylePrimitive{Color: str(cyan), Underline: yes()},
		LinkText:    gansi.StylePrimitive{Color: str(cyan)},
		Image:       gansi.StylePrimitive{Color: str(cyan), Underline: yes()},
		ImageText: gansi.StylePrimitive{
			Color:  str(dim),
			Format: "Image: {{.text}} →",
		},
		Code: gansi.StyleBlock{
			StylePrimitive: gansi.StylePrimitive{Color: str(yellow)},
		},
		CodeBlock: gansi.StyleCodeBlock{
			StyleBlock: gansi.StyleBlock{
				StylePrimitive: gansi.StylePrimitive{Color: str(yellow)},
				Margin:         &two,
			},
		},
		DefinitionDescription: gansi.StylePrimitive{BlockPrefix: "\n→ "},
	}
}

// blankLine reports whether line shows nothing, whatever styling it has.
func blankLine(line string) bool {
	return strings.TrimSpace(ansi.Strip(line)) == ""
}
