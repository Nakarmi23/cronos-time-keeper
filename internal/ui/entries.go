package ui

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

const entriesPlaceholder = "Time tracking is coming. For now, set up Clients in [1] and Projects in [2]."

// entriesPane is a placeholder for the Entries list until time tracking
// lands. It already answers to narrowing, so time tracking only has to
// supply its rows.
type entriesPane struct {
	narrowing narrowing
}

// inputMode is what keys mean in the pane: always commands, as it takes no
// text.
func (t entriesPane) inputMode() inputMode {
	return normalMode
}

func (t entriesPane) Update(msg tea.Msg) (entriesPane, tea.Cmd, effects) {
	var e effects
	if press, ok := msg.(tea.KeyPressMsg); ok && key.Matches(press, keys.clearNarrowing) {
		e.narrow = narrowIntent{act: widenNarrowing}
	}
	return t, nil, e
}

// shortHelp is the few keys most worth showing in the hint bar.
func (t entriesPane) shortHelp() []key.Binding {
	return t.fullHelp()
}

// fullHelp is every key that applies to what is on screen, for the help
// popup.
func (t entriesPane) fullHelp() []key.Binding {
	switch {
	case t.narrowing.project != nil:
		widen := keys.clearNarrowing
		widen.SetHelp("x", "widen to "+t.narrowing.widen().label())
		return []key.Binding{widen}
	case t.narrowing.on():
		return []key.Binding{keys.clearNarrowing}
	}
	return nil
}

// View is the pane's content, width columns wide.
func (t entriesPane) View(width int) string {
	text := entriesPlaceholder
	switch {
	case t.narrowing.project != nil:
		text = fmt.Sprintf("No Entries for %q yet. Press x to widen to %s.\n\n%s",
			t.narrowing.label(), t.narrowing.widen().label(), text)
	case t.narrowing.on():
		text = fmt.Sprintf("No Entries for %q yet. Press x to show every Entry.\n\n%s", t.narrowing.label(), text)
	}
	return dimStyle.Render(wrap(text, width))
}
