package ui_test

import (
	"strings"
	"testing"
)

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
