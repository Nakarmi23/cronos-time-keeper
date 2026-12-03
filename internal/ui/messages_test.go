package ui_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
)

// paneLines is the text of each line inside the pane whose title starts
// with title, trimmed, failing the test when none is on screen.
func (u *tui) paneLines(title string) []string {
	u.t.Helper()
	lines := strings.Split(u.screen(), "\n")
	for row, line := range lines {
		col := strings.Index(line, "╭─ "+title)
		if col < 0 {
			continue
		}
		r := []rune(line)
		left := len([]rune(line[:col]))
		right := left + 1
		for right < len(r) && r[right] != '╮' {
			right++
		}
		var text []string
		// Past the title and the blank line under it.
		for _, inner := range lines[row+2:] {
			r := []rune(inner)
			if right >= len(r) || r[left] == '╰' {
				break
			}
			text = append(text, strings.TrimSpace(string(r[left+1:right])))
		}
		return text
	}
	u.t.Fatalf("no %s pane on screen:\n%s", title, u.screen())
	return nil
}

// messages is the text of each line inside the Messages pane.
func (u *tui) messages() []string {
	u.t.Helper()
	return u.paneLines("[4] Messages")
}

// assertMessages checks that the Messages pane shows want as consecutive
// lines, in order.
func (u *tui) assertMessages(want ...string) {
	u.t.Helper()
	got := u.messages()
	for i := range got {
		if i+len(want) > len(got) {
			break
		}
		match := true
		for j, w := range want {
			if got[i+j] != w {
				match = false
				break
			}
		}
		if match {
			return
		}
	}
	u.t.Errorf("Messages does not show %q as consecutive lines:\n%s", want, strings.Join(got, "\n"))
}

// assertMessagesHide checks that the Messages pane does not show any of
// unwanted.
func (u *tui) assertMessagesHide(unwanted ...string) {
	u.t.Helper()
	text := strings.Join(u.messages(), "\n")
	for _, w := range unwanted {
		if strings.Contains(text, w) {
			u.t.Errorf("Messages shows %q but should not:\n%s", w, text)
		}
	}
}

// at sets the TUI's clock to the time of day hh:mm:ss.
func (u *tui) at(clock string) *tui {
	u.t.Helper()
	return u.on("2026-10-28", clock)
}

// on sets the TUI's clock to the time of day hh:mm:ss on the date
// yyyy-mm-dd.
func (u *tui) on(date, clock string) *tui {
	u.t.Helper()
	at, err := time.ParseInLocation("2006-01-02 15:04:05", date+" "+clock, time.Local)
	if err != nil {
		u.t.Fatal(err)
	}
	u.m = ui.SetClock(u.m, func() time.Time { return at })
	return u
}

func TestMessagesSitsBesideDetailUnderEntries(t *testing.T) {
	u := start(t, newService(t))

	var entries, detail, messages int
	for y, line := range strings.Split(u.screen(), "\n") {
		switch {
		case strings.Contains(line, "╭─ [3] Entries"):
			entries = y
		case strings.Contains(line, "╭─ Detail") && strings.Contains(line, "╭─ [4] Messages"):
			detail, messages = y, y
		}
	}
	if detail == 0 || messages == 0 {
		t.Fatalf("Detail and Messages don't share a row:\n%s", u.screen())
	}
	// Entries keeps two thirds of the height between the bars.
	if want := (40 - 2) * 2 / 3; detail-entries != want {
		t.Errorf("Entries is %d lines tall, want %d:\n%s", detail-entries, want, u.screen())
	}
	detailX, _ := u.locate("Detail")
	if messagesX, _ := u.locate("[4] Messages"); detailX >= messagesX {
		t.Errorf("Messages is not right of Detail:\n%s", u.screen())
	}
}

func TestMessagesKeepsPaneNewsUnderItsTime(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	u.at("14:05:09").press("a")

	u.assertMessages("14:05:09", `✓ Archived client "Acme".`)
}

func TestMessagesKeepsWarningsAndErrorsFromPanes(t *testing.T) {
	svc := newService(t)
	c := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: c.ID})
	if _, _, err := svc.ArchiveProject(t.Context(), mustCreateProject(t, svc, service.NewProject{Name: "Old", Currency: "USD"}).ID); err != nil {
		t.Fatal(err)
	}
	u := startOnFirstClient(t, svc)

	u.at("09:00:00").press("d", "y")
	u.assertShows("Error") // the alert still opens
	u.press("enter")
	u.assertMessages("09:00:00", `✗ Can't delete: in use: client "Acme" has`)

	u.at("09:00:05").press("2", ".", "G", "a")
	u.assertHides("Warning") // warnings open no alert
	u.assertMessages("09:00:05", `! Project "Old" is already archived.`)
}

func TestMessagesWrapsLongMessagesUnderTheirMark(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "A client with a name long enough to wrap", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	u.at("10:00:00").press("a")

	u.assertMessages("10:00:00", `✓ Archived client "A client with a name`, `long enough to wrap".`)
	// The pane's border and padding, then the indent under the text.
	u.assertShows(`│   long enough to wrap".`)
}

func TestMessagesGroupsEachUpdatesMessagesUnderOneTime(t *testing.T) {
	u := startOnFirstClient(t, threeClients(t))

	u.at("10:00:00").press("V", "j", "a")
	u.at("10:00:07").press(".", "g", "g", "j", "j", "r")

	u.assertMessages("10:00:00", "✓ Archived 2 clients.", "10:00:07")
}

func TestMessagesKeepsCommandLineErrors(t *testing.T) {
	u := start(t, newService(t))

	u.at("11:30:00").command("frobnicate")

	u.assertHintBar(`unknown command "frobnicate"`) // still shown on the command line
	u.press("esc")
	u.assertHides("Error")
	u.assertMessages("11:30:00", `✗ unknown command "frobnicate" (known`, "commands: q, quit, set)")
}

func TestMessagesKeepsLoadAndReloadErrors(t *testing.T) {
	svc := newService(t)
	u := start(t, svc).at("12:00:00").press("enter")

	svc.Close()
	u.tick()
	u.press("enter")

	u.assertMessages("12:00:00", "✗ check for changes: sql: connection is", "already closed")
	if strings.Count(strings.Join(u.messages(), "\n"), "check for changes") != 1 {
		t.Errorf("reload error not kept once:\n%s", strings.Join(u.messages(), "\n"))
	}

	broken := start(t, svc).press("enter")
	if !strings.Contains(strings.Join(broken.messages(), "\n"), "✗ list clients: sql: database is closed") {
		t.Errorf("load error not kept:\n%s", strings.Join(broken.messages(), "\n"))
	}
}

// deliverNews delivers n batches of news, one a second from 10:00:00, two lines
// each in the Messages pane. They set default_currency to EUR and USD in
// turn, ending on USD, so no two in a row are alike.
func (u *tui) deliverNews(n int) *tui {
	u.t.Helper()
	for i := range n {
		currency := "EUR"
		if (n-i)%2 == 1 {
			currency = "USD"
		}
		u.at(fmt.Sprintf("10:%02d:%02d", i/60, i%60)).command("set default_currency " + currency)
	}
	return u
}

// assertMessagesFooter checks the footer of the Messages pane, the
// rightmost of its row.
func (u *tui) assertMessagesFooter(want string) {
	u.t.Helper()
	u.assertShows(" " + want + " ─╯\n")
}

func TestMessagesFollowsTheNewestAtTheBottom(t *testing.T) {
	u := start(t, newService(t)).deliverNews(20)

	u.assertMessages("10:00:19", "✓ Set default_currency to USD.")
	u.assertMessagesHide("10:00:00")
	u.assertMessagesFooter("40 of 40")
}

func TestMessagesScrollsLikeAPager(t *testing.T) {
	u := start(t, newService(t)).deliverNews(20).press("4")
	u.assertFocus("Messages")

	u.press("k")
	u.assertMessagesFooter("39 of 40")
	u.press("g", "g")
	u.assertMessages("10:00:00")
	u.assertMessagesFooter("10 of 40")
	u.press("ctrl+d")
	u.assertMessagesFooter("15 of 40")
	u.press("ctrl+f")
	u.assertMessagesFooter("25 of 40")
	u.press("ctrl+b", "ctrl+u")
	u.assertMessagesFooter("10 of 40")
	u.press("j")
	u.assertMessagesFooter("11 of 40")
	u.press("G")
	u.assertMessagesFooter("40 of 40")

	// There is no cursor row.
	for _, line := range u.messages() {
		if strings.Contains(line, "▌") {
			t.Errorf("Messages has a cursor row: %q", line)
		}
	}
}

func TestMessagesStaysPutWhenScrolledUp(t *testing.T) {
	u := start(t, newService(t)).deliverNews(20).press("4", "g", "g")

	u.at("11:00:00").command("set default_currency EUR")
	u.at("11:00:01").command("set default_currency USD")

	u.assertMessages("10:00:00")
	u.assertMessagesHide("11:00:00")
	u.assertMessagesFooter("↓ 2 new")

	u.press("G")
	u.assertMessages("11:00:01", "✓ Set default_currency to USD.")
	u.assertMessagesFooter("44 of 44")
	u.at("11:00:02").command("set default_currency EUR")
	u.assertMessages("11:00:02")
}

func TestMessagesScrollsUnderTheWheelWithoutFocus(t *testing.T) {
	u := start(t, newService(t)).deliverNews(20)

	u.wheel("[4] Messages", -1)

	u.assertMessagesFooter("37 of 40")
	u.assertFocus("Clients")
	u.wheel("[4] Messages", 5)
	u.assertMessagesFooter("40 of 40")
}

func TestFourClickTabAndColumnsFocusMessages(t *testing.T) {
	u := start(t, newService(t))

	u.click("[4] Messages")
	u.assertFocus("Messages")
	u.press("l")
	u.assertFocus("Messages")
	u.press("h")
	u.assertFocus("Clients")
	u.press("l")
	u.assertFocus("Messages")
	u.press("3", "h", "l")
	u.assertFocus("Entries")

	u.press("2", "4", "h")
	u.assertFocus("Projects")
	u.press("4")
	u.assertFocus("Messages")
	u.assertHintBar("NORMAL", "1-4 focus pane")
}

func TestMessagesSurviveFocusChangesAndResizes(t *testing.T) {
	u := start(t, newService(t)).deliverNews(2)

	u.press("2", "3", "4", "1").resize(70, 30).resize(50, 30).resize(140, 40)

	u.assertMessages("10:00:00", "✓ Set default_currency to EUR.", "10:00:01", "✓ Set default_currency to USD.")

	// Smaller terminals show it while it has focus: below Entries' title,
	// in place of Detail, or alone.
	for _, width := range []int{70, 50} {
		u.resize(width, 30).press("4")
		u.assertMessages("10:00:01", "✓ Set default_currency to USD.")
		u.assertHides("Detail")
		if width == 70 {
			u.assertShows("[3] Entries")
		}
		u.press("1")
	}
}

// rightColumn is what the right column of an accordion shows from top to
// bottom: each pane's title, ending "rule" when it is collapsed to one
// line, and "fills" when it takes the rest of the column.
func (u *tui) rightColumn() []string {
	u.t.Helper()
	var column []string
	for _, line := range strings.Split(u.screen(), "\n") {
		for _, title := range []string{"[3] Entries", "Detail", "[4] Messages"} {
			switch {
			case strings.Contains(line, "╭─ "+title):
				column = append(column, title+" fills")
			case strings.Contains(line, "── "+title):
				column = append(column, title+" rule")
			}
		}
	}
	return column
}

func TestMediumTerminalCollapsesMessagesWithoutFocus(t *testing.T) {
	for _, tc := range []struct {
		focus string
		want  []string
	}{
		{"1", []string{"[3] Entries rule", "Detail fills", "[4] Messages rule"}},
		{"2", []string{"[3] Entries rule", "Detail fills", "[4] Messages rule"}},
		{"3", []string{"[3] Entries fills", "[4] Messages rule"}},
		{"4", []string{"[3] Entries rule", "[4] Messages fills"}},
	} {
		u := start(t, newService(t)).resize(80, 30).press(tc.focus)

		if got := u.rightColumn(); strings.Join(got, ", ") != strings.Join(tc.want, ", ") {
			t.Errorf("focus %s: right column = %q, want %q:\n%s", tc.focus, got, tc.want, u.screen())
		}
		// Collapsed, Messages ends the column, on the line above the hint bar.
		_, y := u.locate("[4] Messages")
		if _, hint := u.locate("NORMAL"); tc.focus != "4" && y != hint-1 {
			t.Errorf("focus %s: Messages rule on line %d, want %d:\n%s", tc.focus, y, hint-1, u.screen())
		}
	}
}

func TestNarrowTerminalShowsMessagesAloneWithFocus(t *testing.T) {
	u := start(t, newService(t)).resize(50, 30).deliverNews(1)

	u.press("4")
	u.assertMessages("10:00:00", "✓ Set default_currency to USD.")
	u.assertHides("[1] Clients", "[2] Projects", "[3] Entries", "Detail")

	for _, focus := range []struct{ key, title string }{{"1", "[1] Clients"}, {"2", "[2] Projects"}, {"3", "[3] Entries"}} {
		u.press(focus.key)
		u.assertShows(focus.title)
		u.assertHides("[4] Messages")
	}
}

func TestTheWheelDoesNothingOverTheCollapsedMessagesRule(t *testing.T) {
	u := start(t, newService(t)).resize(80, 30).deliverNews(20)

	u.wheel("[4] Messages", -3)

	u.assertFocus("Clients")
	u.press("4")
	u.assertMessages("10:00:19", "✓ Set default_currency to USD.")
	u.assertMessagesFooter("40 of 40")
}

func TestMessagesKeepsItsPlaceAndFollowsAcrossCollapsingAndResizing(t *testing.T) {
	// Following the newest: collapsed, it still follows.
	u := start(t, newService(t)).resize(80, 30).deliverNews(20).press("4", "1")
	u.at("11:00:00").command("set default_currency EUR")
	u.press("4")
	u.assertMessages("11:00:00", "✓ Set default_currency to EUR.")
	u.assertMessagesFooter("42 of 42")
	u.resize(50, 30)
	u.assertMessages("11:00:00", "✓ Set default_currency to EUR.")
	u.press("1").at("11:00:01").command("set default_currency USD").press("4")
	u.assertMessages("11:00:01", "✓ Set default_currency to USD.")

	// Scrolled up: collapsing, expanding and resizing keep the place.
	u.press("g", "g").press("3")
	u.at("12:00:00").command("set default_currency EUR")
	u.resize(80, 30).press("4")
	u.assertMessages("10:00:00")
	u.assertMessagesHide("12:00:00")
	u.assertMessagesFooter("↓ 1 new")
	u.resize(140, 40)
	u.assertMessages("10:00:00")
	u.assertMessagesFooter("↓ 1 new")
	u.press("G")
	u.assertMessages("12:00:00")
}

func TestMessagesMergesARepeatedBatchIntoTheOneBefore(t *testing.T) {
	u := start(t, newService(t))

	u.at("10:00:00").command("set default_currency USD")
	u.at("10:00:05").command("set default_currency USD")
	u.at("10:00:09").command("set default_currency USD")

	u.assertMessages("10:00:09 ×3", "✓ Set default_currency to USD.")
	u.assertMessagesHide("10:00:00", "10:00:05")
	u.assertMessagesFooter("2 of 2")
}

func TestMessagesStartsANewRunAfterADifferentBatch(t *testing.T) {
	u := start(t, newService(t))

	u.at("10:00:00").command("set default_currency USD")
	u.at("10:00:01").command("set default_currency EUR")
	u.at("10:00:02").command("set default_currency USD")

	u.assertMessages(
		"10:00:00", "✓ Set default_currency to USD.",
		"10:00:01", "✓ Set default_currency to EUR.",
		"10:00:02", "✓ Set default_currency to USD.",
	)
	u.assertMessagesHide("×")
}

func TestMessagesAlertsEveryRepeatedError(t *testing.T) {
	svc := newService(t)
	c := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: c.ID})
	u := startOnFirstClient(t, svc)

	u.at("09:00:00").press("d", "y", "enter")
	u.at("09:00:03").press("d", "y")

	u.assertShows("Error")
	u.press("enter")
	u.assertMessages("09:00:03 ×2", `✗ Can't delete: in use: client "Acme" has`)
}

func TestMessagesKeepsOnlyTheNewest500(t *testing.T) {
	u := start(t, newService(t)).deliverNews(501).press("4", "g", "g")

	u.assertMessages("10:00:01", "✓ Set default_currency to EUR.")
	u.assertMessagesHide("10:00:00")
	u.assertMessagesFooter("10 of 1000")
	u.press("G")
	u.assertMessages("10:08:20", "✓ Set default_currency to USD.")

	// Scrolled up, the view stays on its lines as the oldest are dropped.
	u.press("g", "g", "j", "j", "j", "j")
	u.at("11:00:00").command("set default_currency EUR")
	if got := u.messages(); got[0] != "10:00:03" {
		t.Errorf("Messages moved when the oldest were dropped, starting at %q:\n%s", got[0], strings.Join(got, "\n"))
	}
	u.assertMessagesFooter("↓ 1 new")
}

func TestMessagesShowsTheDateWhenTheDayChanges(t *testing.T) {
	u := start(t, newService(t))

	u.on("2026-10-28", "23:59:58").command("set date_format dmy")
	u.on("2026-10-28", "23:59:59").command("set default_currency EUR")
	u.on("2026-10-29", "00:00:01").command("set default_currency USD")
	u.on("2026-10-29", "00:00:02").command("set default_currency EUR")

	u.assertMessages(
		"23:59:58", "✓ Set date_format to dmy.",
		"23:59:59", "✓ Set default_currency to EUR.",
		"29/10/2026 00:00:01", "✓ Set default_currency to USD.",
		"00:00:02", "✓ Set default_currency to EUR.",
	)
}

// highlighted is whether the Messages pane line reading line is drawn
// highlighted, in reverse video.
func (u *tui) highlighted(line string) bool {
	u.t.Helper()
	for _, raw := range strings.Split(u.m.View().Content, "\n") {
		plain := ansi.Strip(raw)
		if !strings.Contains(plain, "│ "+line+" ") {
			continue
		}
		// The last style set before the line's text is the one it is
		// drawn in.
		before := raw[:strings.Index(raw, line)]
		styles := sgr.FindAllStringSubmatch(before, -1)
		if len(styles) == 0 {
			return false
		}
		return slices.Contains(strings.Split(styles[len(styles)-1][1], ";"), "7")
	}
	u.t.Fatalf("no line %q on screen:\n%s", line, u.screen())
	return false
}

// sgr is an escape sequence setting the style of the text after it.
var sgr = regexp.MustCompile("\x1b\\[([0-9;]*)m")

// expireHighlight sends the message that ends the newest batch's
// highlight, as its timer would.
func (u *tui) expireHighlight() *tui {
	u.m, u.cmd = u.m.Update(ui.HighlightExpiry(u.m))
	return u
}

func TestMessagesHighlightsTheNewestBatchUntilItsTimerEnds(t *testing.T) {
	u := start(t, newService(t))

	u.at("10:00:00").command("set default_currency USD")
	if !u.highlighted("10:00:00") {
		t.Errorf("the newest batch is not highlighted:\n%s", u.m.View().Content)
	}
	if u.cmd == nil {
		t.Error("a new batch started no timer to end its highlight")
	}

	u.expireHighlight()
	if u.highlighted("10:00:00") {
		t.Error("the batch is still highlighted after its timer ended")
	}
}

func TestMessagesHighlightIsEndedOnlyByItsOwnTimer(t *testing.T) {
	u := start(t, newService(t))

	u.at("10:00:00").command("set default_currency USD")
	older := ui.HighlightExpiry(u.m)
	u.at("10:00:01").command("set default_currency EUR")
	if u.highlighted("10:00:00") {
		t.Error("an older batch is still highlighted after a newer one arrived")
	}

	u.m, u.cmd = u.m.Update(older)
	if !u.highlighted("10:00:01") {
		t.Error("an older batch's timer ended the newest batch's highlight")
	}

	// A repeat merged into the batch before is highlighted afresh, on a
	// timer of its own.
	u.expireHighlight()
	merged := ui.HighlightExpiry(u.m)
	u.at("10:00:02").command("set default_currency EUR")
	u.m, u.cmd = u.m.Update(merged)
	if !u.highlighted("10:00:02 ×2") {
		t.Error("a repeated batch is not highlighted until its own timer ends")
	}
}
