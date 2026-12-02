package ui_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// ratedFixture is timerFixture with Acme's Site billed at 60.00 USD an
// hour and an Entry on it, at 09:00 on 2026-10-28.
func ratedFixture(t *testing.T) (*service.Service, *clock, service.Entry) {
	t.Helper()
	svc, c := timerFixture(t)
	acme, err := svc.ResolveClient(t.Context(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.UpdateClient(t.Context(), acme.ID, service.ClientChanges{DefaultRate: ptr("60")}); err != nil {
		t.Fatal(err)
	}
	e := mustCreateEntry(t, svc, service.NewEntry{Start: at(t, 27, "14:00"), End: at(t, 27, "15:23").Add(45 * time.Second),
		ProjectID: mustProject(t, svc, "site").ID, Description: "Review PR"})
	return svc, c, e
}

func TestDetailDescribesTheEntryUnderTheCursor(t *testing.T) {
	svc, c, e := ratedFixture(t)
	u := startTUI(t, svc, c).resize(detailTerminalWidth, 40)

	u.press("3")

	u.assertDetail("Review PR", "Entry", fmt.Sprintf("#%d", e.ID))
	u.assertDetail("Project", "Site")
	u.assertDetail("Client", "Acme")
	u.assertDetail("Date", "Tue 2026-10-27")
	u.assertDetail("Start", "14:00")
	u.assertDetail("End", "15:23:45")
	u.assertDetail("Duration", "1:23:45")
	u.assertDetail("Billable", "yes")
	u.assertDetail("Rate", "60.00")
	u.assertDetail("Currency", "USD")
	u.assertDetail("Amount", "83.75 USD")
}

func TestDetailShowsNoAmountWithoutARate(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).resize(detailTerminalWidth, 40)

	u.press("3") // the Entry at 08:00 today, with no Project
	u.assertDetail("(no description)", "Entry")
	u.assertDetail("Project", "No Project")
	u.assertDetail("Billable", "no")
	u.assertDetail("Rate", "none")
	u.assertDetail("Currency", "none")
	u.assertDetail("Amount", "no rate")
	u.assertDetailHides("Client", "0.00")

	u.press("j", "j") // Write post, on Personal Blog, not billable yet
	u.assertDetail("Write post")
	u.assertDetail("Client", "Personal")
	u.assertDetail("Currency", "NPR")
	u.assertDetail("Amount", "no rate")
	u.assertDetailHides("0.00")
}

func TestDetailOfTheRunningTimerTicks(t *testing.T) {
	svc, c, _ := ratedFixture(t)
	mustStartTimer(t, svc, service.NewTimer{ProjectID: mustProject(t, svc, "site").ID,
		Description: "Fix login bug", Start: ptr(at(t, 28, "08:00"))})
	u := startTUI(t, svc, c).resize(detailTerminalWidth, 40)

	u.press("3")
	u.assertDetail("Fix login bug", "Entry")
	u.assertDetail("End", "running")
	u.assertDetail("Duration", "1:00:00")
	u.assertDetail("Amount", "60.00 USD")

	c.now = c.now.Add(30 * time.Second)
	u.timerTick()
	u.assertDetail("Duration", "1:00:30")
	u.assertDetail("Amount", "60.50 USD")
}

func TestDetailRoundsTheAmountToTheCurrencysSmallestUnit(t *testing.T) {
	svc, c, _ := ratedFixture(t)
	// 7 seconds at 60.00 an hour is 0.11666…, and 9 seconds is 0.15 exactly.
	mustStartTimer(t, svc, service.NewTimer{ProjectID: mustProject(t, svc, "site").ID,
		Description: "Quick fix", Start: ptr(c.now.Add(-7 * time.Second))})
	u := startTUI(t, svc, c).resize(detailTerminalWidth, 40)

	u.press("3")
	u.assertDetail("Amount", "0.12 USD")
	c.now = c.now.Add(2 * time.Second)
	u.timerTick()
	u.assertDetail("Amount", "0.15 USD")
}

func TestDetailSumsUpTheEntriesListedWhenNoneIsSelected(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).resize(detailTerminalWidth, 40)

	u.press("3", "/").typeText("nothing")

	u.assertDetail("No Entries listed")
}

func TestDetailOfAnEntryFitsANarrowPane(t *testing.T) {
	svc, c, _ := ratedFixture(t)
	u := startTUI(t, svc, c).resize(100, 40)

	u.press("3")

	u.assertDetail("Amount", "83.75 USD")
	if u.detailLine("Amount") == u.detailLine("Project") {
		t.Errorf("fields share a line in a narrow pane:\n%s", strings.Join(u.detailLines(), "\n"))
	}
}

func TestDetailShowsTheAmountInTheEntrysCurrency(t *testing.T) {
	svc, c := timerFixture(t)
	dojo := mustCreateProject(t, svc, service.NewProject{Name: "Dojo", Currency: "JPY", Rate: "1000"})
	// 1:23:45 at 1000 JPY an hour is 1395.83…, and JPY has no decimals.
	mustCreateEntry(t, svc, service.NewEntry{Start: at(t, 27, "14:00"), End: at(t, 27, "15:23").Add(45 * time.Second),
		ProjectID: dojo.ID, Description: "Lesson"})
	u := startTUI(t, svc, c).resize(detailTerminalWidth, 40)

	u.press("3")

	u.assertDetail("Amount", "1396 JPY")
}

func TestDetailDatesAnEndOnALaterDay(t *testing.T) {
	svc, c := entriesFixture(t)
	u := startTUI(t, svc, c).resize(detailTerminalWidth, 40)

	u.press("3", "G") // Deploy, 23:00 on the 24th to 01:00 on the 25th

	u.assertDetail("Date", "Sat 2026-10-24")
	u.assertDetail("End", "01:00 on Sun 2026-10-25")
	u.assertDetail("Duration", "2:00:00")
}
