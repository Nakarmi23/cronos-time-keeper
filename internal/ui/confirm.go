package ui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// confirmDialog asks a yes-or-no question in a box over the screen. A tab
// opens one by setting its asking field; the root model then shows it and
// sends it every key until it is answered. y answers yes and any other key
// no, and the answer goes back to the tab as its yes or no message.
type confirmDialog struct {
	question string
	action   string // what y does, e.g. "delete", for the help line
	yes, no  tea.Msg
}

// answer is the message a key press answers the dialog with.
func (d confirmDialog) answer(press tea.KeyPressMsg) tea.Msg {
	if key.Matches(press, keys.confirm) {
		return d.yes
	}
	return d.no
}

// help is the keys that answer the dialog.
func (d confirmDialog) help() []key.Binding {
	yes := keys.confirm
	yes.SetHelp("y", d.action)
	return []key.Binding{yes, keys.cancelConfirm}
}

func (d confirmDialog) View() string {
	return dialogStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		warningStyle.Render(d.question),
		"",
		dimStyle.Render("y "+d.action+" • any other key cancel"),
	))
}

// overlay draws box centred over base, which fills a screen of the given
// size (or, before the size is known, its own).
func overlay(base, box string, width, height int) string {
	if width == 0 || height == 0 {
		width, height = lipgloss.Width(base), lipgloss.Height(base)
	}
	x := max((width-lipgloss.Width(box))/2, 0)
	y := max((height-lipgloss.Height(box))/2, 0)
	return lipgloss.NewCompositor(
		lipgloss.NewLayer(base),
		lipgloss.NewLayer(box).X(x).Y(y).Z(1),
	).Render()
}
