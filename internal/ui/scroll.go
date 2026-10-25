package ui

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// scroller is a cursor over a list pane's rows and the window of rows the
// pane has room to show. Every list pane scrolls with one, so they all
// answer to the same motions.
//
// The window only moves when the cursor would leave it, so moving back
// after scrolling doesn't jump the list around.
type scroller struct {
	cursor   int
	offset   int  // the first row in the window
	height   int  // how many rows the window shows, as of the last fit
	pendingG bool // whether g was pressed, waiting for a second g
}

// fit clamps the cursor to count rows and moves the window, height rows
// tall, so the cursor is in it.
func (s *scroller) fit(count, height int) {
	s.height = max(height, 1)
	s.cursor = min(max(s.cursor, 0), max(count-1, 0))
	if s.cursor < s.offset {
		s.offset = s.cursor
	}
	if s.cursor >= s.offset+s.height {
		s.offset = s.cursor - s.height + 1
	}
	s.offset = min(max(s.offset, 0), max(count-s.height, 0))
}

// update moves the cursor through count rows for a motion key, reporting
// whether press was one. g waits for a second g; any other key after it
// is just that key.
func (s *scroller) update(press tea.KeyPressMsg, count int) bool {
	if s.pendingG {
		s.pendingG = false
		if key.Matches(press, keys.top) {
			s.cursor = 0
			return true
		}
	}
	half := max(s.height/2, 1)
	switch {
	case key.Matches(press, keys.up):
		s.cursor--
	case key.Matches(press, keys.down):
		s.cursor++
	case key.Matches(press, keys.top):
		s.pendingG = true
	case key.Matches(press, keys.bottom):
		s.cursor = count - 1
	case key.Matches(press, keys.halfPageDown):
		s.cursor += half
	case key.Matches(press, keys.halfPageUp):
		s.cursor -= half
	case key.Matches(press, keys.pageDown):
		s.cursor += s.height
	case key.Matches(press, keys.pageUp):
		s.cursor -= s.height
	default:
		return false
	}
	s.fit(count, s.height)
	return true
}

// scrollBy moves the window n rows down through count rows, or up when n
// is negative, as far as the ends of the list, taking the cursor along
// only when it would leave the window.
func (s *scroller) scrollBy(n, count int) {
	s.offset = min(max(s.offset+n, 0), max(count-s.height, 0))
	s.cursor = min(max(s.cursor, s.offset), s.offset+s.height-1)
	s.fit(count, s.height)
}

// moveTo puts the cursor on row i. The next fit brings it into view.
func (s *scroller) moveTo(i int) {
	s.cursor = i
}

// cancelPending forgets a g waiting for its second g, for when keys go
// elsewhere in between.
func (s *scroller) cancelPending() {
	s.pendingG = false
}

// window is the range of rows, from and to, that are in view.
func (s scroller) window(count int) (from, to int) {
	return min(s.offset, count), min(s.offset+s.height, count)
}

// position is the footer for a list of count rows, such as "12 of 240",
// or nothing when the list is empty.
func (s scroller) position(count int) string {
	if count == 0 {
		return ""
	}
	return fmt.Sprintf("%d of %d", s.cursor+1, count)
}
