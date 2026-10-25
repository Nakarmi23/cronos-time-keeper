package ui_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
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

// expire sends the message that says the status bar's message has been up
// long enough, as its timer would.
func (u *tui) expire() *tui {
	u.m, u.cmd = u.m.Update(ui.StatusExpiry(u.m))
	return u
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

func TestSuccessMessagesShowInTheStatusBarAndClearThemselves(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	u := startOnFirstClient(t, svc)

	u.press("a")
	u.assertStatusBar(`Archived client "Acme"`)
	u.assertStatusBar("No Timer")
	if u.cmd == nil {
		t.Error("a success message started no timer to clear it")
	}
	archived := ui.StatusExpiry(u.m)

	// The timer of an older message doesn't clear a newer one.
	u.press(".", "G", "r")
	u.m, u.cmd = u.m.Update(archived)
	u.assertStatusBar(`Restored client "Acme"`)

	u.expire()
	u.assertStatusBarHides("Restored")
	u.assertStatusBar("No Timer")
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
	u.press("q", "e", "j").expire()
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
	u.assertStatusBar(`Updated client "Acme"`)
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

		u.press("q", "n", "j").expire()
		if u.quit() {
			t.Error("q in the error popup quit the TUI")
		}
		u.assertShows("has 1 project")

		u.press(done)
		u.assertHides("has 1 project")
		u.assertHintBar("NORMAL")
	}
}

func TestArchivingOrRestoringOneRowThatNeedsNoChangeWarns(t *testing.T) {
	svc := newService(t)
	c := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	if _, _, err := svc.ArchiveClient(context.Background(), c.ID); err != nil {
		t.Fatal(err)
	}
	mustCreateProject(t, svc, service.NewProject{Name: "Site", Currency: "USD"})
	u := start(t, svc).press(".", "j", "j")

	u.press("a")
	u.assertShows("Warning", `Client "Acme" is already archived.`, "Continue (y)")
	u.assertStatusBarHides("already archived")
	u.press("enter")
	u.assertHides("Warning")

	u.press("2", "r")
	u.assertShows("Warning", `Project "Site" is not archived.`)
	u.assertStatusBarHides("not archived")
}
