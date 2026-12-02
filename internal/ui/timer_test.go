package ui_test

import (
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
)

// clock is a time both the TUI and its service read, which a test moves.
type clock struct{ now time.Time }

func (c *clock) read() time.Time { return c.now }

// timerFixture is twoClientsAndPersonal's Clients and Projects in a service
// that reads the time from the clock returned, at 09:00 on 2026-10-28.
func timerFixture(t *testing.T) (*service.Service, *clock) {
	t.Helper()
	c := &clock{now: time.Date(2026, 10, 28, 9, 0, 0, 0, time.Local)}
	svc := newService(t, service.WithClock(c.read))
	seedTwoClientsAndPersonal(t, svc)
	return svc, c
}

// startTUI opens the TUI over svc, reading the time from c.
func startTUI(t *testing.T, svc *service.Service, c *clock) *tui {
	t.Helper()
	u := start(t, svc)
	u.m = ui.SetClock(u.m, c.read)
	return u
}

func mustStartTimer(t *testing.T, svc *service.Service, in service.NewTimer) service.Entry {
	t.Helper()
	started, _, err := svc.StartTimer(t.Context(), in)
	if err != nil {
		t.Fatalf("StartTimer(%+v): %v", in, err)
	}
	return started.Timer
}

func ptr[T any](v T) *T { return &v }

func TestTheStatusBarShowsTheRunningTimer(t *testing.T) {
	svc, c := timerFixture(t)
	site, err := svc.ResolveProject(t.Context(), "site", 0)
	if err != nil {
		t.Fatal(err)
	}
	mustStartTimer(t, svc, service.NewTimer{ProjectID: site.ID, Description: "Fix login bug", Billable: ptr(true)})
	c.now = c.now.Add(1*time.Hour + 23*time.Minute + 45*time.Second)

	u := startTUI(t, svc, c)

	u.assertStatusBar("Cronos · Track · ● 1:23:45 Fix login bug · Acme › Site $")
	u.assertStatusBarHides("No Timer")
}

func TestTheStatusBarNamesWhatTheTimerIsMissing(t *testing.T) {
	svc, c := timerFixture(t)
	mustStartTimer(t, svc, service.NewTimer{})
	c.now = c.now.Add(5 * time.Second)

	u := startTUI(t, svc, c)

	u.assertStatusBar("● 0:00:05 (no description) · No Project")
	u.assertStatusBarHides("$")
}

func TestTheStatusBarNamesAPersonalProject(t *testing.T) {
	svc, c := timerFixture(t)
	blog, err := svc.ResolveProject(t.Context(), "blog", 0)
	if err != nil {
		t.Fatal(err)
	}
	mustStartTimer(t, svc, service.NewTimer{ProjectID: blog.ID, Description: "Write post", Billable: ptr(false)})

	u := startTUI(t, svc, c)

	u.assertStatusBar("● 0:00:00 Write post · Personal › Blog")
	u.assertStatusBarHides("$")
}

// timerTick sends the tick that moves the Timer on, failing unless one is
// due.
func (u *tui) timerTick() *tui {
	u.t.Helper()
	if !ui.TimerTicking(u.m) {
		u.t.Fatal("timerTick: no Timer tick is due")
	}
	u.m, u.cmd = u.m.Update(ui.TimerTick())
	return u
}

func TestTheTimerTicksEverySecond(t *testing.T) {
	svc, c := timerFixture(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "Fix login bug"})
	u := startTUI(t, svc, c)
	u.assertStatusBar("● 0:00:00 Fix login bug")

	c.now = c.now.Add(time.Second)
	u.timerTick()
	u.assertStatusBar("● 0:00:01 Fix login bug")

	c.now = c.now.Add(time.Second)
	u.timerTick()
	u.assertStatusBar("● 0:00:02 Fix login bug")
}

func TestNoTimerTickRunsWithoutATimer(t *testing.T) {
	svc, c := timerFixture(t)
	u := startTUI(t, svc, c)

	u.assertStatusBar("No Timer")
	if ui.TimerTicking(u.m) {
		t.Error("a Timer tick is due with no Timer running")
	}
}

func TestATimerStartedAndStoppedElsewhereShowsOnTheNextTick(t *testing.T) {
	svc, c := timerFixture(t)
	u := startTUI(t, svc, c)
	other := u.elsewhere()

	mustStartTimer(t, other, service.NewTimer{Description: "Fix login bug", Start: ptr(c.now)})
	c.now = c.now.Add(3 * time.Second)
	u.tick()
	u.assertStatusBar("● 0:00:03 Fix login bug")
	if !ui.TimerTicking(u.m) {
		t.Error("no Timer tick is due with a Timer running")
	}

	if _, err := other.StopTimer(t.Context(), service.Stop{End: ptr(c.now)}); err != nil {
		t.Fatal(err)
	}
	u.tick()
	u.assertStatusBar("No Timer")
	u.timerTick()
	if ui.TimerTicking(u.m) {
		t.Error("a Timer tick is due after the Timer stopped")
	}
}

func TestTheTimerIsCutShortInANarrowTerminalAndKeepsTheBadge(t *testing.T) {
	svc, c := timerFixture(t)
	site, err := svc.ResolveProject(t.Context(), "site", 0)
	if err != nil {
		t.Fatal(err)
	}
	mustStartTimer(t, svc, service.NewTimer{ProjectID: site.ID, Description: "Fix the login bug on every page", Billable: ptr(true)})
	u := startTUI(t, svc, c).resize(50, 30).deliverNews(3)

	bar := u.statusBar()
	if w := ansi.StringWidth(bar); w > 50 {
		t.Errorf("status bar is %d columns wide, want at most 50: %q", w, bar)
	}
	u.assertStatusBar("Fix the")
	u.assertStatusBar("…")
	u.assertBadge("● 3", accentSGR)
}

func TestSStopsTheTimerFromAnyPane(t *testing.T) {
	for _, pane := range []string{"1", "2", "3", "4"} {
		svc, c := timerFixture(t)
		mustStartTimer(t, svc, service.NewTimer{Description: "Fix login bug"})
		c.now = c.now.Add(1*time.Hour + 23*time.Minute + 45*time.Second)
		u := startTUI(t, svc, c)

		u.press(pane, "S")

		u.assertStatusBar("No Timer")
		u.assertMessages(`✓ Stopped "Fix login bug" after 1:23:45.`)
		if timer, err := svc.Timer(t.Context()); err != nil || timer != nil {
			t.Errorf("pane %s: Timer() = %+v, %v; want none running", pane, timer, err)
		}
	}
}

func TestSAsksForADescriptionWhenTheTimerHasNone(t *testing.T) {
	svc, c := timerFixture(t)
	site, err := svc.ResolveProject(t.Context(), "site", 0)
	if err != nil {
		t.Fatal(err)
	}
	mustStartTimer(t, svc, service.NewTimer{ProjectID: site.ID})
	c.now = c.now.Add(90 * time.Second)
	u := startTUI(t, svc, c)

	u.press("S")
	u.assertShows("Stop Timer", "has no Description", "Description")
	u.assertHintBar("INSERT", "enter stop")
	u.assertStatusBar("● 0:01:30")

	// Time spent typing is not tracked: it stops where S was pressed.
	c.now = c.now.Add(time.Minute)
	u.typeText("Fix login bug").press("enter")

	u.assertHides("Stop Timer")
	u.assertStatusBar("No Timer")
	u.assertMessages(`✓ Stopped "Fix login bug" after 0:01:30.`)
	entries, err := svc.ListEntries(t.Context(), service.EntryFilter{})
	if err != nil || len(entries) != 1 || entries[0].Description != "Fix login bug" || entries[0].Duration(c.now) != 90*time.Second {
		t.Errorf("Entries = %+v, %v; want one of 1:30 described as Fix login bug", entries, err)
	}
}

func TestTheStopPopupRefusesAnEmptyDescription(t *testing.T) {
	svc, c := timerFixture(t)
	mustStartTimer(t, svc, service.NewTimer{})
	u := startTUI(t, svc, c)

	u.press("S", " ", "enter")

	u.assertShows("Stop Timer", "Type a Description to stop the Timer.")
	u.assertStatusBar("● 0:00:00")
	if timer, err := svc.Timer(t.Context()); err != nil || timer == nil {
		t.Errorf("Timer() = %+v, %v; want it still running", timer, err)
	}
}

func TestEscCancelsTheStopPopupAndTheTimerRuns(t *testing.T) {
	svc, c := timerFixture(t)
	mustStartTimer(t, svc, service.NewTimer{})
	u := startTUI(t, svc, c)

	u.press("S").typeText("Nope").press("esc")

	u.assertHides("Stop Timer")
	u.assertHintBar("NORMAL")
	u.assertStatusBar("● 0:00:00 (no description)")
	u.assertMessagesHide("Stopped")
}

func TestSWithoutATimerWarns(t *testing.T) {
	svc, c := timerFixture(t)
	u := startTUI(t, svc, c)

	u.press("S")

	u.assertStatusBar("No Timer")
	u.assertHides("Error")
	u.assertMessages("! No Timer is running.")
}

func TestSIsInTheHelpPopup(t *testing.T) {
	svc, c := timerFixture(t)
	u := startTUI(t, svc, c)

	u.press("?")

	u.assertHelpLists("S stop the Timer")
}

func TestRenamingTheTimersClientInTheTUIShowsAtOnce(t *testing.T) {
	svc, c := timerFixture(t)
	site, err := svc.ResolveProject(t.Context(), "site", 0)
	if err != nil {
		t.Fatal(err)
	}
	mustStartTimer(t, svc, service.NewTimer{ProjectID: site.ID, Description: "Fix login bug"})
	u := startTUI(t, svc, c).press("j", "j")

	u.press("e").clearField().typeText("Acme Inc").press("enter")

	u.assertStatusBar("Fix login bug · Acme Inc › Site")
}
