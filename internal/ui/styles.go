package ui

import "charm.land/lipgloss/v2"

// Every colour is one of the terminal's 16 ANSI colours, so Cronos follows
// the terminal's theme.
var (
	accentColor = lipgloss.Magenta
	dimColor    = lipgloss.BrightBlack

	appNameStyle = lipgloss.NewStyle().Bold(true).Foreground(accentColor)
	statusStyle  = lipgloss.NewStyle().Padding(0, 1)

	paneBorderStyle        = lipgloss.NewStyle().Foreground(dimColor)
	focusedPaneBorderStyle = lipgloss.NewStyle().Foreground(accentColor)
	paneTitleStyle         = lipgloss.NewStyle().Foreground(dimColor)
	focusedPaneTitleStyle  = lipgloss.NewStyle().Bold(true).Foreground(accentColor)

	bodyStyle = lipgloss.NewStyle().
			Padding(1, 2)

	// The hint bar: a strip between blocks in the mode's colour, as in
	// vim's lualine. Both are in reverse video, swapping the terminal's own
	// text and background colours, so they read in any theme.
	hintStyle     = lipgloss.NewStyle().Reverse(true)
	hintKeyStyle  = hintStyle.Bold(true)
	hintDescStyle = hintStyle
	modeStyle     = lipgloss.NewStyle().Bold(true).Reverse(true).Padding(0, 1)
	modeStyles    = [...]lipgloss.Style{
		normalMode: modeStyle.Foreground(accentColor),
		filterMode: modeStyle.Foreground(lipgloss.Yellow),
		insertMode: modeStyle.Foreground(lipgloss.Green),
	}

	helpBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accentColor).
			Padding(1, 3)
	helpKeyStyle = lipgloss.NewStyle().Bold(true).Foreground(accentColor)

	headerStyle   = lipgloss.NewStyle().Bold(true)
	selectedStyle = lipgloss.NewStyle().Foreground(accentColor).Bold(true)
	dimStyle      = lipgloss.NewStyle().Foreground(dimColor)
	labelStyle    = lipgloss.NewStyle().Width(14)

	dialogStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Yellow).
			Padding(1, 3)

	buttonStyle = lipgloss.NewStyle().
			Padding(0, 2).
			Foreground(lipgloss.White).
			Background(dimColor)
	focusedButtonStyle = buttonStyle.
				Bold(true).
				Foreground(lipgloss.BrightWhite).
				Background(accentColor)
	dangerButtonStyle = focusedButtonStyle.
				Background(lipgloss.Red)

	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Green)
	warningStyle = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.BrightRed)
)
