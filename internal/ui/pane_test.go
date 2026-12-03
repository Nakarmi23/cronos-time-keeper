package ui_test

import (
	"strings"
	"testing"
)

// paneEdge is the column of cells down the right border of the pane
// titled title, between its corners.
func (u *tui) paneEdge(title string) []string {
	u.t.Helper()
	lines := strings.Split(u.screen(), "\n")
	for row, line := range lines {
		col := strings.Index(line, "╭─ "+title)
		if col < 0 {
			continue
		}
		r := []rune(line)
		right := len([]rune(line[:col])) + 1
		for right < len(r) && r[right] != '╮' {
			right++
		}
		var edge []string
		for _, inner := range lines[row+1:] {
			r := []rune(inner)
			if right >= len(r) || r[right] == '╯' {
				break
			}
			edge = append(edge, string(r[right]))
		}
		return edge
	}
	u.t.Fatalf("no %s pane on screen:\n%s", title, u.screen())
	return nil
}

// thumb is the rows of edge the scrollbar's thumb covers, from and to.
func thumb(edge []string) (from, to int) {
	from, to = -1, -1
	for i, cell := range edge {
		if cell == "┃" {
			if from < 0 {
				from = i
			}
			to = i + 1
		}
	}
	return from, to
}

func TestPanesKeepABlankLineUnderTheirTitles(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c)

	lines := strings.Split(u.screen(), "\n")
	for _, title := range []string{"[1] Clients", "[2] Projects", "[3] Entries", "Detail", "[4] Messages"} {
		found := false
		for row, line := range lines {
			col := strings.Index(line, "╭─ "+title)
			if col < 0 {
				continue
			}
			found = true
			left := len([]rune(line[:col]))
			under := []rune(lines[row+1])
			if left+3 > len(under) || strings.TrimSpace(string(under[left+1:left+3])) != "" {
				t.Errorf("%s: the line under the title is not blank: %q", title, lines[row+1])
			}
		}
		if !found {
			t.Errorf("no %s pane on screen:\n%s", title, u.screen())
		}
	}
}

func TestAScrollbarShowsWhereEntriesAreScrolledTo(t *testing.T) {
	svc, c := entriesFixture(t)
	// Entries has room for three of its seven items.
	u := startTUI(t, svc, c).resize(120, 21).press("3")

	from, to := thumb(u.paneEdge("[3] Entries"))
	if from != 0 || to < 1 {
		t.Fatalf("at the top, the thumb covers rows %d to %d, want from 0", from, to)
	}

	u.press("G")
	edge := u.paneEdge("[3] Entries")
	if from, to := thumb(edge); from <= 0 || to != len(edge) {
		t.Errorf("at the bottom, the thumb covers rows %d to %d, want to %d", from, to, len(edge))
	}
}

func TestNoScrollbarShowsWhenEverythingFits(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).resize(120, 40).press("3")

	if from, to := thumb(u.paneEdge("[3] Entries")); from >= 0 {
		t.Errorf("the thumb covers rows %d to %d with every Entry in view", from, to)
	}
}

func TestTheEntryAfterTheWindowIsCutOffAtTheBottom(t *testing.T) {
	svc, c := entriesFixture(t)
	// Entries has room for Today's header and Entry, then Yesterday's
	// header and the first line of its first Entry.
	u := startTUI(t, svc, c).resize(120, 19).press("3")

	u.assertCursorOn("(no description)", "1 of 4")
	u.assertShows("Review PR")
	u.assertHides("14:00 – 15:30")

	// Clicking it scrolls it into view.
	u.click("Review PR")
	u.assertCursorOn("Review PR", "2 of 4")
}
