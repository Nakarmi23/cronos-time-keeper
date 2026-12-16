package ui

import "charm.land/bubbles/v2/key"

// keyMap is every key the TUI answers to. Which ones apply, and appear in
// the hint bar and the help popup, depends on what is on screen.
type keyMap struct {
	quit, forceQuit key.Binding
	help, closeHelp key.Binding
	stopTimer       key.Binding
	startTimer      key.Binding
	continueEntry   key.Binding // c on a finished Entry in Entries

	openCommand, runCommand, cancelCommand key.Binding

	nextPane, prevPane                                       key.Binding
	focusClients, focusProjects, focusEntries, focusMessages key.Binding
	focusPane                                                key.Binding // help for the four above
	leftColumn, rightColumn                                  key.Binding
	column                                                   key.Binding // help for the two above

	up, down          key.Binding
	top, bottom       key.Binding // top waits for a second g, as gg
	halfPageDown      key.Binding
	halfPageUp        key.Binding
	pageDown          key.Binding
	pageUp            key.Binding
	add               key.Binding
	edit              key.Binding
	narrowProjects    key.Binding
	narrowEntries     key.Binding
	clearNarrowing    key.Binding
	clearAllNarrowing key.Binding // from any pane
	archive           key.Binding
	restore           key.Binding
	del               key.Binding
	showArchived      key.Binding
	search            key.Binding
	clearSearch       key.Binding

	selectRange, toggleSelected, clearSelection key.Binding
	flipBillable, move                          key.Binding // on Entries selected in visual mode

	acceptSearch key.Binding

	nextField, prevField key.Binding
	save, cancel         key.Binding

	prevChoice, nextChoice, toggleChoice key.Binding

	pickPrev, pickNext key.Binding

	leftButton, rightButton   key.Binding
	switchButton, pressButton key.Binding
	confirm, cancelConfirm    key.Binding
	cancelDownload            key.Binding
	closeNotes                key.Binding

	acknowledge key.Binding
}

var keys = keyMap{
	quit:       key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit")),
	forceQuit:  key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit, even while typing")),
	help:       key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
	closeHelp:  key.NewBinding(key.WithKeys("esc", "?"), key.WithHelp("esc", "close")),
	stopTimer:  key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "stop the Timer")),
	startTimer: key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "start a Timer")),
	// continueEntry starts a new Timer like the finished Entry under the
	// cursor, in Entries.
	continueEntry: key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "continue")),

	openCommand:   key.NewBinding(key.WithKeys(":"), key.WithHelp(":", "command line (:q, :set <key> <value>)")),
	runCommand:    key.NewBinding(key.WithKeys("enter")),
	cancelCommand: key.NewBinding(key.WithKeys("esc")),

	nextPane:      key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next pane")),
	prevPane:      key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "previous pane")),
	focusClients:  key.NewBinding(key.WithKeys("1")),
	focusProjects: key.NewBinding(key.WithKeys("2")),
	focusEntries:  key.NewBinding(key.WithKeys("3")),
	focusMessages: key.NewBinding(key.WithKeys("4")),
	focusPane:     key.NewBinding(key.WithKeys("1", "2", "3", "4"), key.WithHelp("1-4", "focus pane")),
	leftColumn:    key.NewBinding(key.WithKeys("h")),
	rightColumn:   key.NewBinding(key.WithKeys("l")),
	column:        key.NewBinding(key.WithKeys("h", "l"), key.WithHelp("h/l", "column")),

	up:           key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
	down:         key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
	top:          key.NewBinding(key.WithKeys("g"), key.WithHelp("gg/G", "top/bottom")),
	bottom:       key.NewBinding(key.WithKeys("G")),
	halfPageDown: key.NewBinding(key.WithKeys("ctrl+d"), key.WithHelp("ctrl+d/u", "half page")),
	halfPageUp:   key.NewBinding(key.WithKeys("ctrl+u")),
	pageDown:     key.NewBinding(key.WithKeys("ctrl+f"), key.WithHelp("ctrl+f/b", "page")),
	pageUp:       key.NewBinding(key.WithKeys("ctrl+b")),
	add:          key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "add")),
	edit:         key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit")),
	// narrowProjects and narrowEntries narrow the next pane to the row the
	// cursor is on, leaving focus where it is.
	narrowProjects:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "narrow projects")),
	narrowEntries:     key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "narrow entries")),
	clearNarrowing:    key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "clear narrowing")),
	clearAllNarrowing: key.NewBinding(key.WithKeys("X"), key.WithHelp("X", "clear all narrowing")),
	archive:           key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "archive")),
	restore:           key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "restore")),
	del:               key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete")),
	showArchived:      key.NewBinding(key.WithKeys("."), key.WithHelp(".", "show archived")),
	search:            key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
	clearSearch:       key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear search")),

	acceptSearch: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "done")),

	selectRange:    key.NewBinding(key.WithKeys("V"), key.WithHelp("V", "select range")),
	toggleSelected: key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "select")),
	clearSelection: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear selection")),
	flipBillable:   key.NewBinding(key.WithKeys("b"), key.WithHelp("b", "flip Billable")),
	move:           key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "move")),

	nextField: key.NewBinding(key.WithKeys("tab", "down"), key.WithHelp("tab", "next field")),
	prevField: key.NewBinding(key.WithKeys("shift+tab", "up"), key.WithHelp("shift+tab", "previous")),
	save:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "save")),
	cancel:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),

	prevChoice:   key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←/h", "previous option")),
	nextChoice:   key.NewBinding(key.WithKeys("right", "l"), key.WithHelp("→/l", "next option")),
	toggleChoice: key.NewBinding(key.WithKeys("space")),

	pickPrev: key.NewBinding(key.WithKeys("up", "ctrl+p")),
	pickNext: key.NewBinding(key.WithKeys("down", "ctrl+n"), key.WithHelp("↑/↓", "pick")),

	leftButton:    key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←/h", "left")),
	rightButton:   key.NewBinding(key.WithKeys("right", "l"), key.WithHelp("→/l", "right")),
	switchButton:  key.NewBinding(key.WithKeys("tab", "shift+tab")),
	pressButton:   key.NewBinding(key.WithKeys("enter", "space"), key.WithHelp("enter", "press")),
	confirm:       key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "yes")),
	cancelConfirm: key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n/esc", "cancel")),
	// cancelDownload asks whether to cancel an Update's download.
	cancelDownload: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel the Update")),
	// closeNotes closes the Release Notes.
	closeNotes: key.NewBinding(key.WithKeys("esc", "enter"), key.WithHelp("esc/enter", "close")),

	acknowledge: key.NewBinding(key.WithKeys("y", "enter", "esc"), key.WithHelp("y/enter", "continue")),
}
