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

	hintStyle = lipgloss.NewStyle().
			Padding(0, 2).
			Foreground(dimColor)
	modeStyle = lipgloss.NewStyle().
			Bold(true).
			Padding(0, 1).
			Foreground(lipgloss.BrightWhite).
			Background(accentColor)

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
