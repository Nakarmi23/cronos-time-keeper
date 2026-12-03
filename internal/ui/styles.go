package ui

import "charm.land/lipgloss/v2"

// Every colour is one of the terminal's 16 ANSI colours, so Cronos follows
// the terminal's theme. The one exception, the hint bar's strip, is
// shaded from the terminal's own background (see Model.stripStyles).
var (
	accentColor = lipgloss.Magenta
	dimColor    = lipgloss.BrightBlack

	appNameStyle = lipgloss.NewStyle().Bold(true).Foreground(accentColor)
	statusStyle  = lipgloss.NewStyle().Padding(0, 1)

	paneBorderStyle        = lipgloss.NewStyle().Foreground(dimColor)
	focusedPaneBorderStyle = lipgloss.NewStyle().Foreground(accentColor)
	paneTitleStyle         = lipgloss.NewStyle().Foreground(dimColor)
	focusedPaneTitleStyle  = lipgloss.NewStyle().Bold(true).Foreground(accentColor)

	// The hint bar's mode blocks, in reverse video so the mode's colour
	// fills them and their text is the terminal's background, which reads
	// in any theme. Its strip is drawn by Model.stripStyles.
	modeStyle  = lipgloss.NewStyle().Bold(true).Reverse(true).Padding(0, 1)
	modeStyles = [...]lipgloss.Style{
		normalMode:  modeStyle.Foreground(accentColor),
		visualMode:  modeStyle.Foreground(lipgloss.Cyan),
		filterMode:  modeStyle.Foreground(lipgloss.Yellow),
		insertMode:  modeStyle.Foreground(lipgloss.Green),
		commandMode: modeStyle.Foreground(lipgloss.Blue),
	}

	// popupStyle boxes the help popup and the add and edit forms.
	popupStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(accentColor).
			Padding(1, 3)
	helpKeyStyle = lipgloss.NewStyle().Bold(true).Foreground(accentColor)

	headerStyle   = lipgloss.NewStyle().Bold(true)
	selectedStyle = lipgloss.NewStyle().Foreground(accentColor).Bold(true)
	// markedStyle fills a row picked in visual mode, in reverse video like
	// the hint bar's mode blocks, so it stands apart from the cursor row.
	markedStyle = lipgloss.NewStyle().Reverse(true).Foreground(lipgloss.Cyan)
	dimStyle    = lipgloss.NewStyle().Foreground(dimColor)
	// narrowMarkStyle draws the mark beside the row narrowed to.
	narrowMarkStyle = lipgloss.NewStyle().Foreground(accentColor)
	// highlightStyle draws the newest Message batch's time for a few
	// seconds, in reverse video so it catches the eye.
	highlightStyle = lipgloss.NewStyle().Bold(true).Reverse(true).Foreground(accentColor)
	labelStyle     = lipgloss.NewStyle().Width(14)

	dialogStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Yellow).
			Padding(1, 3)
	errorBoxStyle = dialogStyle.BorderForeground(lipgloss.Red)

	// A button is the terminal's own text, filled like the hint bar's
	// strip (see Model.buttonStyle), and the focused one is in reverse
	// video, like the hint bar's mode blocks, so its colour fills it and
	// its text is the terminal's background, which reads in any theme.
	buttonStyle        = lipgloss.NewStyle().Padding(0, 2)
	focusedButtonStyle = buttonStyle.Bold(true).Reverse(true).Foreground(accentColor)
	dangerButtonStyle  = focusedButtonStyle.Foreground(lipgloss.Red)

	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Green)
	warningStyle = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.BrightRed)

	// badgeStyles colour the status bar's unread badge by the most
	// serious kind of Message it counts.
	badgeStyles = [...]lipgloss.Style{
		messageInfo:    lipgloss.NewStyle().Bold(true).Foreground(accentColor),
		messageWarning: warningStyle.Bold(true),
		messageError:   errorStyle.Bold(true),
	}
)
