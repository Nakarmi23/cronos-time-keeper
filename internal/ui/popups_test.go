package ui_test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// statusBar is the top line of the screen.
func (u *tui) statusBar() string {
	return strings.Split(u.screen(), "\n")[0]
}

func (u *tui) assertStatusBar(want string) {
	u.t.Helper()
	if bar := u.statusBar(); !strings.Contains(bar, want) {
		u.t.Errorf("status bar %q does not show %q", bar, want)
	}
}

func (u *tui) assertStatusBarHides(unwanted string) {
	u.t.Helper()
	if bar := u.statusBar(); strings.Contains(bar, unwanted) {
		u.t.Errorf("status bar %q shows %q but should not", bar, unwanted)
	}
}

// badge is the unread badge at the right end of the status bar, as in
// "● 3", and the colour it is drawn in as an SGR parameter, such as "35",
// or "" for both while there is none. It is the last ●, after the
// running Timer's.
func (u *tui) badge() (text, colour string) {
	u.t.Helper()
	raw := strings.Split(u.m.View().Content, "\n")[0]
	i := strings.LastIndex(raw, "●")
	if i < 0 {
		return "", ""
	}
	text = strings.TrimSpace(ansi.Strip(raw[i:]))
	styles := sgrParams.FindAllStringSubmatch(raw[:i], -1)
	if len(styles) > 0 {
		for _, p := range strings.Split(styles[len(styles)-1][1], ";") {
			if len(p) == 2 && (p[0] == '3' || p[0] == '9') {
				colour = p
			}
		}
	}
	return text, colour
}

// sgrParams is an escape sequence setting the style of the text after
// it, and its parameters.
var sgrParams = regexp.MustCompile("\x1b\\[([0-9;]*)m")

// SGR colour parameters of the badge's colours.
const (
	accentSGR  = "35" // magenta
	errorSGR   = "91" // bright red
	warningSGR = "33" // yellow
)

// assertBadge checks the unread badge reads want, in colour, or that there
// is none when want is "".
func (u *tui) assertBadge(want, colour string) {
	u.t.Helper()
	text, got := u.badge()
	if text != want || (want != "" && got != colour) {
		u.t.Errorf("badge = %q in %q, want %q in %q:\n%s", text, got, want, colour, u.statusBar())
	}
}

func TestFormsOpenAsPopupsOverTheLayout(t *testing.T) {
	svc := newService(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Site", Currency: "USD"})
	u := start(t, svc)

	u.press("n")
	u.assertShows("Add client", "Cronos · Track", "[1] Clients", "[3] Entries", "Site")
	u.assertHintBar("INSERT", "enter save")

	u.press("esc", "2", "e")
	u.assertShows(`Edit project "Site"`, "[1] Clients", "[3] Entries")
}

func TestTheStatusBarShowsNoNews(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	u.press("a")

	u.assertStatusBarHides("Archived")
	u.assertStatusBar("No Timer")
	u.assertMessages(`✓ Archived client "Acme".`)
}

func TestNoBadgeWhileMessagesFollowsTheNewestInAWideTerminal(t *testing.T) {
	u := start(t, newService(t)).deliverNews(20)

	u.assertBadge("", "")
}

func TestTheBadgeCountsMessagesArrivingBelowAScrolledUpPane(t *testing.T) {
	u := start(t, newService(t)).deliverNews(20).press("4", "g", "g", "1")

	u.command("set default_currency EUR").command("set default_currency USD")
	u.assertBadge("● 2", accentSGR)

	u.press("4", "G")
	u.assertBadge("", "")
}

func TestTheBadgeShowsWhileMessagesIsCollapsedOrHidden(t *testing.T) {
	for _, width := range []int{80, 50} {
		u := start(t, newService(t)).resize(width, 30)

		u.deliverNews(3)
		u.assertBadge("● 3", accentSGR)

		u.press("4")
		u.assertBadge("", "")
		u.press("1").deliverNews(1)
		u.assertBadge("● 1", accentSGR)
	}
}

func TestTheBadgeTakesTheColourOfTheMostSeriousUnseenMessage(t *testing.T) {
	u := start(t, newService(t)).resize(80, 30).deliverNews(1)
	u.assertBadge("● 1", accentSGR)

	u.command("frobnicate").press("esc")
	u.assertBadge("● 2", errorSGR)
}

func TestDismissingAnErrorCountsItAsSeen(t *testing.T) {
	svc := newService(t)
	c := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: c.ID})
	u := startOnFirstClient(t, svc).resize(80, 30)

	u.press("d", "y", "enter")
	u.assertBadge("", "")

	// News not yet seen stays unseen.
	u.deliverNews(1).press("j", "j").press("d", "y", "enter")
	u.assertBadge("● 1", accentSGR)
}

func TestWarningsAskBeforeSaving(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60.50"})
	u := startOnFirstClient(t, svc)

	u.press("e", "tab", "tab").clearField().typeText("JPY").press("enter")

	u.assertShows("Warning", "Currency changed from USD to JPY", "Cancel (n)", "Continue (y)")
	u.assertHintBar("y continue")
	if c := u.client("acme"); c.Currency != "USD" || c.DefaultRate.String() != "60.50" {
		t.Errorf("client = %+v, want nothing saved before confirming", c)
	}

	// It takes every key, and doesn't fade.
	u.press("q", "e", "j")
	if u.quit() {
		t.Error("q in the warning popup quit the TUI")
	}
	u.assertShows("Currency changed from USD to JPY")

	// Cancel goes back to the form, with the edits kept.
	u.press("n")
	u.assertHides("Currency changed from USD to JPY")
	u.assertShows("Edit client", "JPY")
	u.assertHintBar("INSERT")
	if c := u.client("acme"); c.Currency != "USD" {
		t.Errorf("currency = %s, want USD after cancelling", c.Currency)
	}

	u.press("enter", "y")
	if c := u.client("acme"); c.Currency != "JPY" || c.DefaultRate.String() != "61" {
		t.Errorf("client = %+v, want JPY at 61 after continuing", c)
	}
	u.assertHides("Edit client", "Currency changed from USD to JPY")
	u.assertShows(`✓ Updated client "Acme"`)
}

func TestSavingWithoutWarningsAsksNothing(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	u.press("e", "tab", "tab").clearField().typeText("JPY").press("enter")

	if c := u.client("acme"); c.Currency != "JPY" {
		t.Errorf("currency = %s, want JPY saved straight away", c.Currency)
	}
	u.assertHides("Edit client", "Continue (y)")
}

func TestErrorsOpenAPopupThatStaysUntilContinued(t *testing.T) {
	svc := newService(t)
	c := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: c.ID})
	u := startOnFirstClient(t, svc)

	for _, done := range []string{"y", "enter", "esc"} {
		u.press("d", "y")

		u.assertShows("Error", "has 1 project", "Continue (y)")
		u.assertStatusBarHides("has 1 project")
		u.assertHintBar("y/enter continue")

		u.press("q", "n", "j")
		if u.quit() {
			t.Error("q in the error popup quit the TUI")
		}
		u.assertShows("has 1 project")

		u.press(done)
		u.assertHides("has 1 project")
		u.assertHintBar("NORMAL")
	}
}

func TestArchivingOrRestoringOneRowThatNeedsNoChangeLogsAWarning(t *testing.T) {
	svc := newService(t)
	c := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	if _, _, _, err := svc.ArchiveClient(context.Background(), c.ID); err != nil {
		t.Fatal(err)
	}
	mustCreateProject(t, svc, service.NewProject{Name: "Site", Currency: "USD"})
	u := start(t, svc).press(".", "j", "j")

	u.press("a")
	u.assertHides("Warning", "Continue (y)")
	u.assertHintBar("NORMAL")
	u.assertMessages(`! Client "Acme" is already archived.`)

	u.press("2", "r")
	u.assertHides("Warning")
	u.assertMessages(`! Project "Site" is not archived.`)
}

func TestAWarningTurnsTheBadgeYellowWhileMessagesIsCollapsed(t *testing.T) {
	svc := newService(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Site", Currency: "USD"})
	u := start(t, svc).resize(80, 30).deliverNews(1)

	u.press("2", "r")

	u.assertHides("Warning")
	u.assertBadge("● 2", warningSGR)
	u.press("4")
	u.assertMessages(`! Project "Site" is not archived.`)
	u.assertBadge("", "")
}
