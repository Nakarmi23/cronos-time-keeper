package ui

import "charm.land/lipgloss/v2"

// Every colour is one of the terminal's 16 ANSI colours, so Cronos follows
// the terminal's theme.
var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.BrightWhite).
			Background(lipgloss.Magenta).
			Padding(0, 1)

	tabStyle = lipgloss.NewStyle().
			Padding(0, 1).
			Foreground(lipgloss.White)
	activeTabStyle = lipgloss.NewStyle().
			Bold(true).
			Underline(true).
			Padding(0, 1)

	bodyStyle = lipgloss.NewStyle().
			Padding(1, 2)

	helpStyle = lipgloss.NewStyle().
			Padding(0, 2).
			Foreground(lipgloss.BrightBlack)

	headerStyle   = lipgloss.NewStyle().Bold(true)
	selectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Magenta).Bold(true)
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
	labelStyle    = lipgloss.NewStyle().Width(14)

	dialogStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Yellow).
			Padding(1, 3)

	buttonStyle = lipgloss.NewStyle().
			Padding(0, 2).
			Foreground(lipgloss.White).
			Background(lipgloss.BrightBlack)
	focusedButtonStyle = buttonStyle.
				Bold(true).
				Foreground(lipgloss.BrightWhite).
				Background(lipgloss.Magenta)
	dangerButtonStyle = focusedButtonStyle.
				Background(lipgloss.Red)

	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Green)
	warningStyle = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.BrightRed)
)
