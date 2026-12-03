package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

func mustWeekTotals(t *testing.T, svc *service.Service, weekStart time.Weekday) service.WeekTotals {
	t.Helper()
	totals, err := svc.WeekTotals(context.Background(), weekStart)
	if err != nil {
		t.Fatalf("WeekTotals(%v): %v", weekStart, err)
	}
	return totals
}

// october is a time on a day of October 2026, local time. The clock starts on
// Saturday 24 October.
func october(d, hour, minute int) time.Time {
	return time.Date(2026, 10, d, hour, minute, 0, 0, time.Local)
}

func checkTotal(t *testing.T, name string, got service.WeekTotal, now time.Time, want time.Duration, running bool) {
	t.Helper()
	if d := got.Duration(now); d != want {
		t.Errorf("%s = %v, want %v", name, d, want)
	}
	if got.Running() != running {
		t.Errorf("%s running = %v, want %v", name, got.Running(), running)
	}
}

func TestWeekTotalsCountArchivedProjectsInTheirClient(t *testing.T) {
	svc, clk := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	app := mustCreateProject(t, svc, service.NewProject{Name: "App", ClientID: acme.ID})
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: october(20, 9, 0), End: october(20, 10, 0)})
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: october(21, 9, 0), End: october(21, 9, 30)})
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: app.ID, Start: october(22, 9, 0), End: october(22, 11, 0)})
	mustArchiveProject(t, svc, app.ID)

	totals := mustWeekTotals(t, svc, time.Monday)

	checkTotal(t, "Site", totals.Projects[site.ID], clk.now, 90*time.Minute, false)
	checkTotal(t, "archived App", totals.Projects[app.ID], clk.now, 2*time.Hour, false)
	checkTotal(t, "Acme", totals.Clients[acme.ID], clk.now, 3*time.Hour+30*time.Minute, false)
	checkTotal(t, "All", totals.All, clk.now, 3*time.Hour+30*time.Minute, false)
}

func TestWeekTotalsCountEntriesByTheDayTheyStarted(t *testing.T) {
	svc, clk := newClockedService(t)
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", Currency: "USD"})
	// Last Week's Sunday into this Week's Monday: left out in full.
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: october(18, 23, 0), End: october(19, 1, 0)})
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: october(19, 9, 0), End: october(19, 10, 0)})
	// This Week's Sunday into next Week's Monday: counted in full. Next
	// Week's Monday: left out. They are created from Monday, then the
	// clock goes back to Saturday.
	saturday := clk.now
	clk.now = october(26, 3, 0)
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: october(25, 23, 0), End: october(26, 1, 0)})
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: october(26, 1, 30), End: october(26, 2, 0)})
	clk.now = saturday

	totals := mustWeekTotals(t, svc, time.Monday)

	checkTotal(t, "Site", totals.Projects[site.ID], clk.now, 3*time.Hour, false)
	checkTotal(t, "All", totals.All, clk.now, 3*time.Hour, false)
}

func TestWeekTotalsStartTheWeekOnWeekStart(t *testing.T) {
	svc, clk := newClockedService(t)
	mustCreateEntry(t, svc, service.NewEntry{Start: october(17, 9, 0), End: october(17, 10, 0)}) // Saturday last Week
	mustCreateEntry(t, svc, service.NewEntry{Start: october(18, 9, 0), End: october(18, 11, 0)}) // Sunday
	mustCreateEntry(t, svc, service.NewEntry{Start: october(24, 9, 0), End: october(24, 13, 0)}) // Saturday, today

	checkTotal(t, "All from Monday", mustWeekTotals(t, svc, time.Monday).All, clk.now, 4*time.Hour, false)
	checkTotal(t, "All from Sunday", mustWeekTotals(t, svc, time.Sunday).All, clk.now, 6*time.Hour, false)
	checkTotal(t, "All from Saturday", mustWeekTotals(t, svc, time.Saturday).All, clk.now, 4*time.Hour, false)
}

func TestWeekTotalsKeepPersonalApartFromNoProject(t *testing.T) {
	svc, clk := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "EUR"})
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: october(20, 9, 0), End: october(20, 10, 0)})
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: blog.ID, Start: october(21, 9, 0), End: october(21, 11, 0)})
	mustCreateEntry(t, svc, service.NewEntry{Start: october(22, 9, 0), End: october(22, 13, 0)})

	totals := mustWeekTotals(t, svc, time.Monday)

	checkTotal(t, "Personal", totals.Personal, clk.now, 2*time.Hour, false)
	checkTotal(t, "Blog", totals.Projects[blog.ID], clk.now, 2*time.Hour, false)
	checkTotal(t, "No Project", totals.NoProject, clk.now, 4*time.Hour, false)
	checkTotal(t, "Acme", totals.Clients[acme.ID], clk.now, time.Hour, false)
	checkTotal(t, "All", totals.All, clk.now, 7*time.Hour, false)
}

func TestWeekTotalsCountTheRunningTimerUpToNow(t *testing.T) {
	svc, clk := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	app := mustCreateProject(t, svc, service.NewProject{Name: "App", ClientID: acme.ID})
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: october(20, 9, 0), End: october(20, 10, 0)})
	mustCreateEntry(t, svc, service.NewEntry{Start: october(20, 11, 0), End: october(20, 12, 0)})
	mustStartTimer(t, svc, service.NewTimer{ProjectID: site.ID})
	clk.advance(25 * time.Minute)

	totals := mustWeekTotals(t, svc, time.Monday)
	later := clk.now.Add(10 * time.Second)

	checkTotal(t, "Site", totals.Projects[site.ID], later, time.Hour+25*time.Minute+10*time.Second, true)
	checkTotal(t, "Acme", totals.Clients[acme.ID], later, time.Hour+25*time.Minute+10*time.Second, true)
	checkTotal(t, "All", totals.All, later, 2*time.Hour+25*time.Minute+10*time.Second, true)
	checkTotal(t, "App", totals.Projects[app.ID], later, 0, false)
	checkTotal(t, "Personal", totals.Personal, later, 0, false)
	checkTotal(t, "No Project", totals.NoProject, later, time.Hour, false)
}

func TestWeekTotalsFlagTheTimerOnPersonalAndNoProject(t *testing.T) {
	svc, clk := newClockedService(t)
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "EUR"})

	mustStartTimer(t, svc, service.NewTimer{ProjectID: blog.ID})
	clk.advance(time.Minute)
	totals := mustWeekTotals(t, svc, time.Monday)
	checkTotal(t, "Personal", totals.Personal, clk.now, time.Minute, true)
	checkTotal(t, "No Project", totals.NoProject, clk.now, 0, false)

	mustStartTimer(t, svc, service.NewTimer{EndedDescription: new("Draft")})
	clk.advance(time.Minute)
	totals = mustWeekTotals(t, svc, time.Monday)
	checkTotal(t, "Personal after switch", totals.Personal, clk.now, time.Minute, false)
	checkTotal(t, "No Project after switch", totals.NoProject, clk.now, time.Minute, true)
}

func TestWeekTotalsAllMatchesUnnarrowedEntries(t *testing.T) {
	svc, clk := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "EUR"})
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: october(17, 9, 0), End: october(17, 10, 0)})
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: october(20, 9, 0), End: october(20, 10, 7)})
	mustCreateEntry(t, svc, service.NewEntry{ProjectID: blog.ID, Start: october(21, 9, 0), End: october(21, 9, 13)})
	mustCreateEntry(t, svc, service.NewEntry{Start: october(23, 22, 0), End: october(24, 1, 0)})
	mustArchiveClient(t, svc, acme.ID)

	entries, err := svc.ListEntries(context.Background(), service.EntryFilter{From: october(19, 0, 0), To: october(26, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	var want time.Duration
	for _, e := range entries {
		want += e.Duration(clk.now)
	}
	if want != 4*time.Hour+20*time.Minute {
		t.Fatalf("Entries' Week total = %v, want 4h20m", want)
	}

	checkTotal(t, "All", mustWeekTotals(t, svc, time.Monday).All, clk.now, want, false)
}
