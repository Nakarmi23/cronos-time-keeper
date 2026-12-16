package ui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// markdownLines renders md, Release Notes in Markdown, as styled lines at
// most width wide. It knows what Release Notes use: headings, bullet and
// numbered lists, paragraphs, code blocks, bold, inline code and links,
// which show their text without their address. Runs of blank lines show
// as one.
func markdownLines(md string, width int) []string {
	width = max(width, 10)
	var lines []string
	blank := func() {
		if len(lines) > 0 && lines[len(lines)-1] != "" {
			lines = append(lines, "")
		}
	}
	inCode := false
	for raw := range strings.SplitSeq(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inCode = !inCode
			continue
		}
		if inCode {
			lines = append(lines, dimStyle.Render(ansi.Truncate("  "+line, width, "…")))
			continue
		}
		switch {
		case trimmed == "":
			blank()
		case heading.MatchString(trimmed):
			blank()
			text := markdownInline(heading.ReplaceAllString(trimmed, ""))
			lines = append(lines, wrapLines(headerStyle.Render(text), width)...)
			lines = append(lines, "")
		case listItem.MatchString(line):
			m := listItem.FindStringSubmatch(line)
			indent := strings.Repeat(" ", len(strings.ReplaceAll(m[1], "\t", "  ")))
			marker := "• "
			if m[2] != "*" && m[2] != "-" && m[2] != "+" {
				marker = m[2] + " "
			}
			hang := indent + strings.Repeat(" ", ansi.StringWidth(marker))
			item := wrapLines(markdownInline(m[3]), width-ansi.StringWidth(hang))
			for i, l := range item {
				if i == 0 {
					lines = append(lines, indent+marker+l)
				} else {
					lines = append(lines, hang+l)
				}
			}
		default:
			lines = append(lines, wrapLines(markdownInline(trimmed), width)...)
		}
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

var (
	heading  = regexp.MustCompile(`^#{1,6}\s+`)
	listItem = regexp.MustCompile(`^(\s*)([*+-]|\d+[.)])\s+(.*)$`)
	link     = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	bold     = regexp.MustCompile(`\*\*(.+?)\*\*|__(.+?)__`)
	code     = regexp.MustCompile("`([^`]+)`")
)

// markdownInline renders the inline Markdown in text: links as their
// text, bold as bold, and inline code without its backticks.
func markdownInline(text string) string {
	text = link.ReplaceAllString(text, "$1")
	text = code.ReplaceAllString(text, "$1")
	return bold.ReplaceAllStringFunc(text, func(s string) string {
		m := bold.FindStringSubmatch(s)
		return headerStyle.Render(m[1] + m[2])
	})
}

// wrapLines wraps s, which may be styled, to width, breaking words too
// long for a line.
func wrapLines(s string, width int) []string {
	return strings.Split(ansi.Wrap(s, max(width, 1), ""), "\n")
}
