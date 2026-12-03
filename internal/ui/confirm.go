package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// confirmDialog asks a yes-or-no question in a box over the screen, with a
// Cancel button and a button for the action. A pane opens one by returning
// it in its effects; the root model then shows it and sends it every key
// until it is answered. The answer goes back to the pane as a tea.Msg saying
// yes or no.
//
// Cancel has focus when the dialog opens, so pressing enter straight away
// is safe. y and n are shortcuts for the two buttons.
type confirmDialog struct {
	title       string // a heading above the question, if any
	question    string
	action      string // the action button's label, e.g. "Delete"
	yes, no     tea.Msg
	focusAction bool // whether the action button, not Cancel, has focus
}

// Update handles a key press. Once the user answers, it returns the answer
// and done.
func (d confirmDialog) Update(press tea.KeyPressMsg) (_ confirmDialog, answer tea.Msg, done bool) {
	switch {
	case key.Matches(press, keys.confirm):
		return d, d.yes, true
	case key.Matches(press, keys.cancelConfirm):
		return d, d.no, true
	case key.Matches(press, keys.leftButton):
		d.focusAction = false
	case key.Matches(press, keys.rightButton):
		d.focusAction = true
	case key.Matches(press, keys.switchButton):
		d.focusAction = !d.focusAction
	case key.Matches(press, keys.pressButton):
		if d.focusAction {
			return d, d.yes, true
		}
		return d, d.no, true
	}
	return d, nil, false
}

// help is the keys that answer the dialog.
func (d confirmDialog) help() []key.Binding {
	yes := keys.confirm
	yes.SetHelp("y", strings.ToLower(d.action))
	return []key.Binding{keys.leftButton, keys.rightButton, keys.pressButton, yes, keys.cancelConfirm}
}

// View is the dialog's box, with its question wrapped to textWidth and
// the button without focus drawn in button.
func (d confirmDialog) View(textWidth int, button lipgloss.Style) string {
	cancel, action := button, button
	if d.focusAction {
		action = dangerButtonStyle
	} else {
		cancel = focusedButtonStyle
	}
	buttons := lipgloss.JoinHorizontal(lipgloss.Top,
		cancel.Render(buttonLabel("Cancel", keys.cancelConfirm)), "  ",
		action.Render(buttonLabel(d.action, keys.confirm)))

	question := warningStyle.Render(wrap(d.question, textWidth))
	if d.title != "" {
		question = headerStyle.Inherit(warningStyle).Render(d.title) + "\n\n" + question
	}
	width := max(lipgloss.Width(question), lipgloss.Width(buttons))
	return dialogStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		question,
		"",
		lipgloss.PlaceHorizontal(width, lipgloss.Right, buttons),
	))
}

// warningsDialog asks whether to save a change despite the warnings that
// saving it brings, one per paragraph as warningText words them,
// answering with yes or no.
func warningsDialog(warnings []service.Warning, dateLayout string, timeLayout config.TimeLayout, yes, no tea.Msg) *confirmDialog {
	paragraphs := make([]string, len(warnings))
	for i, w := range warnings {
		paragraphs[i] = warningText(w, dateLayout, timeLayout)
	}
	title := "Warning"
	if len(warnings) > 1 {
		title += "s"
	}
	return &confirmDialog{
		title:    title,
		question: strings.Join(paragraphs, "\n\n") + "\n\nSave anyway?",
		action:   "Continue",
		yes:      yes,
		no:       no,
	}
}

// buttonLabel is a button's label with the shortcut that presses it, e.g.
// "Delete (y)".
func buttonLabel(label string, shortcut key.Binding) string {
	return fmt.Sprintf("%s (%s)", label, shortcut.Keys()[0])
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
