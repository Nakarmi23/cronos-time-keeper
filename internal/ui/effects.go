package ui

import (
	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// effects is what a pane's update asks of the rest of the Track view,
// returned next to the pane and its command. A pane says only what it did
// and what it wants for itself; trackData decides what that means for the
// other panes.
type effects struct {
	// messages is what the update did, for the root model to show.
	messages []message
	// ask is a question to put to the user. It is answered with a tea.Msg
	// to the pane's Update.
	ask *confirmDialog
	// wrote is what the update wrote, if anything.
	wrote written
	// narrow is how the pane wants its narrowing changed.
	narrow narrowIntent
}

// messageEffects is effects with only the message text, of kind.
func messageEffects(text string, kind messageKind) effects {
	return effects{messages: []message{{text, kind}}}
}

// warningMessages are the service's warnings as Messages, as warningText
// words them.
func warningMessages(warnings []service.Warning, dateLayout string, timeLayout config.TimeLayout) []message {
	messages := make([]message, len(warnings))
	for i, w := range warnings {
		messages[i] = message{warningText(w, dateLayout, timeLayout), messageWarning}
	}
	return messages
}

// warningText is w as shown, with any Entry it names dated in dateLayout
// and timed in timeLayout.
func warningText(w service.Warning, dateLayout string, timeLayout config.TimeLayout) string {
	return w.Text(dateLayout, timeLayout.Minute, timeLayout.Second)
}

// noteErr adds err, if any, to e's messages.
func (e *effects) noteErr(err error) {
	e.messages = noteErr(e.messages, err)
}

// written is what kind of item an update wrote.
type written int

const (
	wroteNothing written = iota
	wroteClients
	wroteProjects
	wroteEntries
)

// narrowAct is how a pane wants its narrowing changed.
type narrowAct int

const (
	// keepNarrowing leaves the narrowing as it is. It is the zero value,
	// so effects{} keeps the narrowing without naming it.
	keepNarrowing narrowAct = iota //nolint:unused // names the zero value
	// narrowIn narrows to narrowIntent.to: from Clients, a Client or
	// Personal, and from Projects, a Project.
	narrowIn
	// clearNarrowing ends the narrowing: All in Clients, or x in Projects.
	clearNarrowing
	// widenNarrowing widens the narrowing one level, from Entries.
	widenNarrowing
	// clearAllNarrowing ends both narrowings, from any pane, keeping the
	// searches and the Projects and Entries cursors, and puts the Clients
	// cursor on All.
	clearAllNarrowing
)

// narrowIntent is how a pane wants the narrowing it picks changed: Clients
// picks one for Projects and Entries, Projects one for Entries, and Entries
// widens its own. Any pane can clear them all. trackData decides which panes it reaches.
type narrowIntent struct {
	act narrowAct
	to  narrowing // for narrowIn
}
