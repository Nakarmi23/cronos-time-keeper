package ui

// effects is what a pane's update asks of the rest of the Track view,
// returned next to the pane and its command. A pane says only what it did
// and what it wants for itself; the root model decides what that means for
// the other panes.
type effects struct {
	// notices is what the update did, for the root model to show.
	notices []notice
	// ask is a question to put to the user. It is answered with a message
	// to the pane's Update.
	ask *confirmDialog
	// wrote is what the update wrote, if anything.
	wrote written
	// narrow is how the pane wants its narrowing changed.
	narrow narrowIntent
}

// noticed is effects with only the notice text, of kind.
func noticed(text string, kind noticeKind) effects {
	return effects{notices: []notice{{text, kind}}}
}

// noteErr adds err, if any, to e's notices.
func (e *effects) noteErr(err error) {
	if err != nil {
		e.notices = append(e.notices, notice{err.Error(), noticeError})
	}
}

// written is what kind of item an update wrote.
type written int

const (
	wroteNothing written = iota
	wroteClients
	wroteProjects
)

// narrowAct is how a pane wants its narrowing changed.
type narrowAct int

const (
	// keepNarrowing leaves the narrowing as it is.
	keepNarrowing narrowAct = iota
	// narrowIn narrows to narrowIntent.to: from Clients, a Client or
	// Personal, and from Projects, a Project.
	narrowIn
	// clearNarrowing ends the narrowing: All in Clients, or x in Projects.
	clearNarrowing
	// widenNarrowing widens the narrowing one level, from Entries.
	widenNarrowing
)

// narrowIntent is how a pane wants the narrowing it picks changed: Clients
// picks one for Projects and Entries, Projects one for Entries, and Entries
// widens its own. The root model decides which panes it reaches.
type narrowIntent struct {
	act narrowAct
	to  narrowing // for narrowIn
}
