package ui

import (
	"fmt"
	"slices"

	"charm.land/bubbles/v2/key"
)

// selection is the rows picked in visual mode: those toggled with space,
// by ID, and the range from the row V was pressed on to the cursor. Rows
// are given as the ID of what each lists, with 0 for a row that can't be
// selected, such as Clients' pinned rows.
type selection struct {
	picked map[int64]bool
	anchor int // the row V was pressed on, or -1 for no range
}

func newSelection() selection {
	return selection{picked: map[int64]bool{}, anchor: -1}
}

// inRange is whether row is in the range, with the cursor on cursor.
func (s selection) inRange(row, cursor int) bool {
	return s.anchor >= 0 && row >= min(s.anchor, cursor) && row <= max(s.anchor, cursor)
}

// has is whether row i of ids is selected.
func (s selection) has(ids []int64, i, cursor int) bool {
	return ids[i] != 0 && (s.picked[ids[i]] || s.inRange(i, cursor))
}

// rows is the selected rows of ids, in order.
func (s selection) rows(ids []int64, cursor int) []int {
	var rows []int
	for i := range ids {
		if s.has(ids, i, cursor) {
			rows = append(rows, i)
		}
	}
	return rows
}

// freeze ends the range, keeping its rows selected.
func (s *selection) freeze(ids []int64, cursor int) {
	for _, i := range s.rows(ids, cursor) {
		s.picked[ids[i]] = true
	}
	s.anchor = -1
}

// startRange starts a range on the cursor, keeping what is selected.
func (s *selection) startRange(ids []int64, cursor int) {
	s.freeze(ids, cursor)
	s.anchor = cursor
}

// anchorID is the ID of the row the range started on, or 0 for no range
// or a pinned row, so reanchor can find it after the rows are reloaded.
func (s selection) anchorID(ids []int64) int64 {
	if s.anchor < 0 || s.anchor >= len(ids) {
		return 0
	}
	return ids[s.anchor]
}

// reanchor moves the range's start to the row of ids listing id, as
// anchorID gave it before the rows were reloaded, or ends the range when
// none does. A range started on a pinned row stays, as those never move.
func (s *selection) reanchor(ids []int64, id int64) {
	if s.anchor < 0 || id == 0 {
		return
	}
	s.anchor = slices.Index(ids, id)
}

// toggle selects the cursor's row, or unselects it if it is selected,
// ending any range.
func (s *selection) toggle(ids []int64, cursor int) {
	s.freeze(ids, cursor)
	id := ids[cursor]
	switch {
	case id == 0:
	case s.picked[id]:
		delete(s.picked, id)
	default:
		s.picked[id] = true
	}
}

// bulkOutcome is what a change made to each selected item on its own
// came to: how many were changed, and a warning for each that couldn't be.
type bulkOutcome struct {
	done     int
	warnings []message
}

// fail records that an item couldn't be changed, saying why.
func (o *bulkOutcome) fail(format string, args ...any) {
	o.warnings = append(o.warnings, message{fmt.Sprintf(format, args...), messageWarning})
}

// messages tells the user what the change came to: news of what was done,
// if anything was, followed by the warnings, which open in one popup.
func (o bulkOutcome) messages(news string) []message {
	var messages []message
	if o.done > 0 {
		messages = append(messages, message{news, messageInfo})
	}
	return append(messages, o.warnings...)
}

// count is n of a noun, as in "1 client" or "3 clients".
func count(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// selectingHelp is the keys for the rows picked in visual mode, for the
// hint bar.
func selectingHelp() []key.Binding {
	return []key.Binding{keys.archive, keys.restore, keys.del, keys.selectRange, keys.toggleSelected, keys.clearSelection}
}

// motionHelp is the keys that move a list's cursor, for the help popup.
func motionHelp() []key.Binding {
	return []key.Binding{keys.up, keys.down, keys.top, keys.halfPageDown, keys.pageDown}
}
