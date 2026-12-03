package ui_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
)

// at is the time on 2026-10-day at clock, as HH:MM, in the local zone.
func at(t *testing.T, day int, clock string) time.Time {
	t.Helper()
	hm, err := time.Parse("15:04", clock)
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(2026, 10, day, hm.Hour(), hm.Minute(), 0, 0, time.Local)
}

func mustCreateEntry(t *testing.T, svc *service.Service, in service.NewEntry) service.Entry {
	t.Helper()
	e, _, err := svc.CreateEntry(t.Context(), in)
	if err != nil {
		t.Fatalf("CreateEntry(%+v): %v", in, err)
	}
	return e
}

// entriesFixture is timerFixture, at 09:00 on Wednesday 2026-10-28, with
// Entries on Today, Yesterday and the Saturday before, one past midnight.
func entriesFixture(t *testing.T) (*service.Service, *clock) {
	t.Helper()
	svc, c := timerFixture(t)
	site := mustProject(t, svc, "site")
	blog := mustProject(t, svc, "blog")
	portal := mustProject(t, svc, "portal")
	mustCreateEntry(t, svc, service.NewEntry{Start: at(t, 24, "23:00"), End: at(t, 25, "01:00"),
		ProjectID: portal.ID, Description: "Deploy"})
	mustCreateEntry(t, svc, service.NewEntry{Start: at(t, 27, "10:00"), End: at(t, 27, "11:00"),
		ProjectID: blog.ID, Description: "Write post"})
	mustCreateEntry(t, svc, service.NewEntry{Start: at(t, 27, "14:00"), End: at(t, 27, "15:30"),
		ProjectID: site.ID, Description: "Review PR", Billable: ptr(true)})
	mustCreateEntry(t, svc, service.NewEntry{Start: at(t, 28, "08:00"), End: at(t, 28, "08:30")})
	return svc, c
}

func mustProject(t *testing.T, svc *service.Service, ref string) service.Project {
	t.Helper()
	p, err := svc.ResolveProject(t.Context(), ref, 0)
	if err != nil {
		t.Fatalf("ResolveProject(%q): %v", ref, err)
	}
	return p
}

// entryLines is the text of each line in the Entries pane with text on it,
// with its bar, blank lines and the rules under day headers left out, and
// runs of spaces squeezed to one, so a test can match an item's cells in
// order: a day's header, or one of an Entry's two lines.
func (u *tui) entryLines() []string {
	u.t.Helper()
	var lines []string
	for _, l := range u.paneLines("[3] Entries") {
		l = strings.TrimLeft(l, "▌┃ ")
		if l == "" || strings.Trim(l, "─") == "" {
			continue
		}
		lines = append(lines, strings.Join(strings.Fields(l), " "))
	}
	return lines
}

// assertEntries checks that the Entries list starts with want, line by
// line, each line starting with its want, below any search.
func (u *tui) assertEntries(want ...string) {
	u.t.Helper()
	got := u.entryLines()
	if len(got) > 0 && strings.HasPrefix(got[0], "/") {
		got = got[1:]
	}
	for i, w := range want {
		if i >= len(got) || !strings.HasPrefix(got[i], w) {
			u.t.Fatalf("Entries line %d: want %q, got lines\n%s", i, w, strings.Join(got, "\n"))
		}
	}
}

func TestEntriesAreGroupedByDayNewestFirst(t *testing.T) {
	svc, c := entriesFixture(t)

	u := startTUI(t, svc, c)

	u.assertEntries(
		"Today · Wed 2026-10-28 0:30:00",
		"(no description) 0:30:00",
		"No Project · 08:00 – 08:30",
		"Yesterday · Tue 2026-10-27 2:30:00",
		"Review PR 1:30:00",
		"Acme › Site · 14:00 – 15:30 · $ billable",
		"Write post 1:00:00",
		"Personal › Blog · 10:00 – 11:00",
		"Sat 2026-10-24 2:00:00",
		"Deploy 2:00:00",
		"Globex › Portal · 23:00 – 01:00 · $ billable",
	)
}

func TestTheRunningTimerIsPinnedAtTheTopAndTicks(t *testing.T) {
	svc, c := entriesFixture(t)
	site := mustProject(t, svc, "site")
	// Started before the Entry at 08:00, but pinned above it all the same.
	mustStartTimer(t, svc, service.NewTimer{ProjectID: site.ID, Description: "Fix login bug", Start: ptr(at(t, 28, "07:30"))})
	c.now = at(t, 28, "09:00")

	u := startTUI(t, svc, c)
	u.assertEntries(
		"● Fix login bug 1:30:00",
		"Acme › Site · 07:30 – now",
		"Today · Wed 2026-10-28 2:00:00",
		"(no description) 0:30:00",
	)

	c.now = c.now.Add(time.Second)
	u.timerTick()
	u.assertEntries("● Fix login bug 1:30:01", "Acme › Site · 07:30 – now", "Today · Wed 2026-10-28 2:00:01")
	u.assertShows("[3] Entries · week 4:30:01")
}

func TestTheTitleShowsTheWeeksTotalFromWeekStart(t *testing.T) {
	for _, tc := range []struct{ weekStart, want string }{
		{"", "[3] Entries · week 3:00:00"},          // Monday, as unset
		{"monday", "[3] Entries · week 3:00:00"},    // from the 26th
		{"saturday", "[3] Entries · week 5:00:00"},  // from the 24th, Deploy included
		{"wednesday", "[3] Entries · week 0:30:00"}, // from the 28th, today
	} {
		svc, c := entriesFixture(t)
		u := startWith(t, svc, config.Config{WeekStart: tc.weekStart})
		u.m = ui.SetClock(u.m, c.read)
		u.press("3")

		u.assertShows(tc.want)
	}
}

func TestNarrowingFiltersEntriesAndTheirTotals(t *testing.T) {
	svc, c := entriesFixture(t)
	mustCreateEntry(t, svc, service.NewEntry{Start: at(t, 27, "16:00"), End: at(t, 27, "16:15"),
		ProjectID: mustProject(t, svc, "site").ID, Description: "Hotfix"})
	// Another of Acme's Projects, which narrowing to Acme includes.
	shop := mustCreateProject(t, svc, service.NewProject{Name: "Shop", ClientID: mustClient(t, svc, "acme").ID})
	mustCreateEntry(t, svc, service.NewEntry{Start: at(t, 26, "09:00"), End: at(t, 26, "10:00"), ProjectID: shop.ID, Description: "Cart"})
	u := startTUI(t, svc, c)

	// Acme, from Clients.
	u.press("j", "j", "enter")
	u.assertShows("[3] Entries · Acme · week 2:45:00")
	u.assertEntries(
		"Yesterday · Tue 2026-10-27 1:45:00",
		"Hotfix", "Acme › Site",
		"Review PR", "Acme › Site",
		"Mon 2026-10-26 1:00:00",
		"Cart", "Acme › Shop",
	)
	u.assertHides("Write post", "Deploy", "(no description)")

	// Site, from Projects.
	u.press("2", "G", "enter")
	u.assertShows("[3] Entries · Acme › Site · week 1:45:00")
	u.assertHides("Cart")

	// Personal, which leaves out Entries with no Project.
	u.press("1", "g", "g", "j", "enter")
	u.assertShows("[3] Entries · Personal · week 1:00:00")
	u.assertEntries("Yesterday · Tue 2026-10-27 1:00:00", "Write post", "Personal › Blog")
	u.assertHides("(no description)", "Review PR")
}

// assertCursorOn checks that the cursor's bar is beside the Entries row
// starting with row, and the footer shows position.
func (u *tui) assertCursorOn(row, position string) {
	u.t.Helper()
	for _, l := range u.paneLines("[3] Entries") {
		if strings.HasPrefix(l, "▌") {
			if got := strings.Join(strings.Fields(strings.TrimPrefix(l, "▌")), " "); !strings.HasPrefix(got, row) {
				u.t.Errorf("cursor on %q, want %q", got, row)
			}
			u.assertShows(position + " ─")
			return
		}
	}
	u.t.Errorf("no cursor in Entries, want it on %q:\n%s", row, u.screen())
}

func TestTheCursorMovesWithVimMotionsAndSkipsHeaders(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3")

	u.assertCursorOn("(no description)", "1 of 4")
	u.press("j")
	u.assertCursorOn("Review PR", "2 of 4")
	u.press("j", "j")
	u.assertCursorOn("Deploy", "4 of 4")
	u.press("k")
	u.assertCursorOn("Write post", "3 of 4")
	u.press("g", "g")
	u.assertCursorOn("(no description)", "1 of 4")
	u.press("k")
	u.assertCursorOn("(no description)", "1 of 4")
	u.assertEntries("Today · Wed 2026-10-28")
	u.press("G")
	u.assertCursorOn("Deploy", "4 of 4")
	// The pane has room for seven items, so half a page is three.
	u.press("ctrl+u")
	u.assertCursorOn("Review PR", "2 of 4")
	// Three more is past the top, onto a header, so down to the first
	// Entry.
	u.press("ctrl+u")
	u.assertCursorOn("(no description)", "1 of 4")
}

func TestClickingAnEntryMovesTheCursorButAHeaderDoesNot(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c)

	u.click("Write post")
	u.assertFocus("Entries")
	u.assertCursorOn("Write post", "3 of 4")

	u.click("Yesterday")
	u.assertCursorOn("Write post", "3 of 4")
}

func TestTheWheelScrollsEntriesWithoutLandingOnAHeader(t *testing.T) {
	svc, c := entriesFixture(t)
	// Entries has room for three items: a header and two Entries.
	u := startTUI(t, svc, c).resize(120, 20).press("3")

	// Two notches scroll two items, past the first Entry to a header,
	// so the cursor moves on to the Entry below it.
	u.wheel("(no description)", 2)

	u.assertCursorOn("Review PR", "2 of 4")
}

func TestSearchFiltersEntriesByDescriptionProjectOrClient(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3")

	u.press("/").typeText("post")
	u.assertHintBar("FILTER")
	u.assertShows("Write post")
	u.assertHides("Review PR", "Deploy")

	u.press("esc", "/").typeText("blog").press("enter")
	u.assertShows("Write post")
	u.assertHides("Review PR")

	u.press("esc", "/").typeText("globex").press("enter")
	u.assertEntries("Sat 2026-10-24 2:00:00", "Deploy")
	// The week's total is the narrowing's, whatever the search.
	u.assertShows("[3] Entries · week 3:00:00")
	u.assertHides("Write post", "Today")

	u.press("esc", "/").typeText("nothing")
	u.assertShows(`No Entries match "nothing".`)
}

func TestEntriesAddedElsewhereShowOnTheNextTickKeepingTheCursor(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "j", "j")
	u.assertCursorOn("Write post", "3 of 4")

	mustCreateEntry(t, u.elsewhere(), service.NewEntry{Start: at(t, 27, "12:00"), End: at(t, 27, "12:30"), Description: "Lunch call"})
	u.tick()

	u.assertShows("Lunch call")
	u.assertCursorOn("Write post", "4 of 5")
}

func TestEntriesFitEveryTier(t *testing.T) {
	for _, width := range []int{120, 80, 50} {
		svc, c := entriesFixture(t)
		u := startTUI(t, svc, c).resize(width, 30).press("3")

		u.assertShows("Review PR", "1:30:00", "$ billable", "Yesterday · Tue 2026-10-27")
		for _, line := range strings.Split(u.screen(), "\n") {
			if w := ansi.StringWidth(line); w > width {
				t.Errorf("width %d: a line is %d columns wide: %q", width, w, line)
			}
		}
	}
}

func TestStoppingTheTimerUnpinsIt(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "Fix login bug", Start: ptr(at(t, 28, "08:45"))})
	c.now = at(t, 28, "09:00")
	u := startTUI(t, svc, c)
	u.assertEntries("● Fix login bug")

	u.press("S")

	u.assertEntries("Today · Wed 2026-10-28 0:45:00", "Fix login bug 0:15:00", "No Project · 08:45 – 09:00")
}

func TestTheFirstDaysHeaderShowsOnOpenWithMoreEntriesThanFit(t *testing.T) {
	svc, c := entriesFixture(t)
	for i := range 20 {
		start := at(t, 26, "08:00").Add(time.Duration(i) * 10 * time.Minute)
		mustCreateEntry(t, svc, service.NewEntry{Start: start, End: start.Add(5 * time.Minute)})
	}

	u := startTUI(t, svc, c)

	u.assertEntries("Today · Wed 2026-10-28 0:30:00", "(no description) 0:30:00")
	u.assertCursorOn("(no description)", "1 of 24")
}

func TestADaysFirstCardComesStraightUnderItsRule(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c)

	lines := u.paneLines("[3] Entries")
	rules := 0
	for i, l := range lines {
		if strings.Trim(l, "─") != "" || l == "" {
			continue
		}
		rules++
		if i+1 >= len(lines) || strings.TrimLeft(lines[i+1], "▌┃ ") == "" {
			t.Errorf("the line under a day's rule is blank, want its first card:\n%s", strings.Join(lines, "\n"))
		}
		// One blank line before every header but the first.
		if i >= 3 && (lines[i-2] != "" || lines[i-3] == "") {
			t.Errorf("want exactly one blank line before the header over rule %d:\n%s", rules, strings.Join(lines, "\n"))
		}
	}
	if rules != 3 {
		t.Errorf("want 3 days' rules, got %d:\n%s", rules, strings.Join(lines, "\n"))
	}
}

func TestClickingEitherLineOfACardMovesTheCursorToIt(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).resize(160, 50)

	for i, card := range []string{"(no description)", "Review PR", "Write post", "Deploy"} {
		u.click(card)
		u.assertCursorOn(card, fmt.Sprintf("%d of 4", i+1))
		u.press("g", "g")
	}
	// The detail line too.
	u.click("Acme › Site · 14:00")
	u.assertCursorOn("Review PR", "2 of 4")
	u.click("Globex › Portal")
	u.assertCursorOn("Deploy", "4 of 4")
}

func TestAWholeCardOnScreenIsReachedWithoutScrolling(t *testing.T) {
	svc, c := entriesFixture(t)
	// Room for Today's header and Entry, then Yesterday's header and
	// both its Entries: the headers' shorter lines make room for one more.
	u := startTUI(t, svc, c).resize(120, 25).press("3")
	u.assertShows("Today · Wed", "Personal › Blog · 10:00 – 11:00")

	u.click("Write post")
	u.assertCursorOn("Write post", "3 of 4")
	u.assertShows("Today · Wed")

	u.press("k", "k", "j", "j")
	u.assertCursorOn("Write post", "3 of 4")
	u.assertShows("Today · Wed")
}

func TestClickingACardOfAScrolledListLandsOnIt(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).resize(120, 21).press("3", "G")
	u.assertHides("Today · Wed")

	u.click("Write post")
	u.assertCursorOn("Write post", "3 of 4")
	u.click("Globex › Portal")
	u.assertCursorOn("Deploy", "4 of 4")
}

func TestThePinnedTimerKeepsItsGap(t *testing.T) {
	svc, c := entriesFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "Plan"})
	u := startTUI(t, svc, c)

	lines := u.paneLines("[3] Entries")
	for i, l := range lines {
		if strings.Contains(l, "Today · Wed") {
			if i < 1 || lines[i-1] != "" || !strings.Contains(lines[i-2], "No Project · 09:00") {
				t.Errorf("want a blank line between the pinned Timer and Today's header:\n%s", strings.Join(lines, "\n"))
			}
			return
		}
	}
	t.Fatalf("no Today header:\n%s", strings.Join(lines, "\n"))
}
