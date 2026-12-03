package ui_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

func TestSetTimeFormatRedrawsTimesRightAway(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).resize(detailTerminalWidth, 40)
	if err := config.Save(u.configPath, config.Config{DefaultCurrency: "EUR", DateFormat: "dmy", WeekStart: "sunday"}); err != nil {
		t.Fatal(err)
	}

	u.on("2026-10-28", "21:05:09").command("set time_format 12h").press("3", "j")

	if got := u.savedSetting("time_format"); got != "12h" {
		t.Errorf("saved time_format = %q, want 12h", got)
	}
	for name, want := range map[string]string{"default_currency": "EUR", "date_format": "dmy", "week_start": "sunday"} {
		if got := u.savedSetting(name); got != want {
			t.Errorf("saved %s = %q, want %q", name, got, want)
		}
	}
	u.assertShows("Acme › Site ·  2:00 PM –  3:30 PM · $ billable", "No Project ·  8:00 AM –  8:30 AM")
	u.assertDetail("Start", "2:00 PM")
	u.assertDetail("End", "3:30 PM")
	u.assertDetail("Duration", "1:30:00")
	u.assertMessages("9:05:09 PM", "✓ Set time_format to 12h.")
	u.press("d")
	u.assertShows(`Delete "Review PR" on Acme › Site, Tue 2026-10-27 2:00 PM –`, "3:30 PM permanently?")
	u.press("n")

	u.command("set time_format 24h")

	u.assertShows("Acme › Site · 14:00 – 15:30 · $ billable")
	u.assertDetail("Start", "14:00")
}

func TestTwelveHourTimesNameTheRunningTimer(t *testing.T) {
	svc, c := timerFixture(t)
	mustStartTimer(t, svc, service.NewTimer{ProjectID: mustProject(t, svc, "site").ID})
	c.now = c.now.Add(90 * time.Second)
	u := startTUI(t, svc, c).command("set time_format 12h")

	u.press("3")
	u.assertShows("Acme › Site ·  9:00 AM – now")

	u.press("s")
	u.assertShows("running since 9:00 AM")
	u.press("esc")

	u.press("S")
	u.assertShows("Stop Timer", "9:00 AM – 9:01 AM")
}

func TestTwelveHourTimesLineUpInEntries(t *testing.T) {
	svc, c := timerFixture(t)
	site := mustProject(t, svc, "site").ID
	mustCreateEntry(t, svc, service.NewEntry{Start: at(t, 27, "10:00"), End: at(t, 27, "11:00"), ProjectID: site, Description: "Later"})
	mustCreateEntry(t, svc, service.NewEntry{Start: at(t, 27, "08:00"), End: at(t, 27, "08:30"), ProjectID: site, Description: "Earlier"})
	u := startTUI(t, svc, c).command("set time_format 12h")

	var cols []int
	for _, l := range u.paneLines("[3] Entries") {
		if i := strings.Index(l, " – "); i >= 0 {
			cols = append(cols, len([]rune(l[:i])))
		}
	}
	if len(cols) != 2 || cols[0] != cols[1] {
		t.Errorf("the – between start and end is at columns %v, want two the same:\n%s", cols, strings.Join(u.paneLines("[3] Entries"), "\n"))
	}
	u.assertShows("10:00 AM – 11:00 AM", " 8:00 AM –  8:30 AM")
}

func TestTwelveHourEntryFormFillsAndKeepsSeconds(t *testing.T) {
	svc, c, e := ratedFixture(t)
	u := startTUI(t, svc, c).command("set time_format 12h").press("3")

	u.press("e")
	u.assertShows("Edit Entry", "Start         2:00 PM", "End           3:23:45 PM")
	u.press("enter")

	got := u.entry("Review PR")
	if !got.Start.Equal(e.Start) || !got.End.Equal(*e.End) {
		t.Errorf("Entry runs %v – %v after saving unchanged, want %v – %v", got.Start, got.End, e.Start, *e.End)
	}
}

func TestEntryFormTimeHintFollowsTimeFormat(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).press("3", "n")
	u.assertShows("HH:MM or 9:15 PM, e.g. 09:00")
	u.press("esc")

	u.command("set time_format 12h").press("3", "n")

	u.assertShows("9:15 AM or 21:15")
	u.assertHides("HH:MM")
}
