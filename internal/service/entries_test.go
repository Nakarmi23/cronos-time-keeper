package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// clock is a settable time for the service to read, starting at 14:00 on
// Saturday 24 October 2026, local time.
type clock struct{ now time.Time }

func newClock() *clock {
	return &clock{now: time.Date(2026, 10, 24, 14, 0, 0, 0, time.Local)}
}

func (c *clock) read() time.Time         { return c.now }
func (c *clock) advance(d time.Duration) { c.now = c.now.Add(d) }
func (c *clock) at(hour, minute int) time.Time {
	y, m, d := c.now.Date()
	return time.Date(y, m, d, hour, minute, 0, 0, time.Local)
}

// newClockedService is a fresh Service reading the time from a clock the
// test controls.
func newClockedService(t *testing.T) (*service.Service, *clock) {
	t.Helper()
	c := newClock()
	return newService(t, service.WithClock(c.read)), c
}

func mustStartTimer(t *testing.T, svc *service.Service, in service.NewTimer) service.Started {
	t.Helper()
	started, _, err := svc.StartTimer(context.Background(), in)
	if err != nil {
		t.Fatalf("StartTimer(%+v): %v", in, err)
	}
	return started
}

func mustTimer(t *testing.T, svc *service.Service) *service.Entry {
	t.Helper()
	timer, err := svc.Timer(context.Background())
	if err != nil {
		t.Fatalf("Timer: %v", err)
	}
	return timer
}

func TestStartTimerOnProjectSnapshotsItsRate(t *testing.T) {
	svc, clk := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "EUR", DefaultRate: "60"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})

	started := mustStartTimer(t, svc, service.NewTimer{ProjectID: site.ID, Description: " Fix login bug "})

	if started.Ended != nil {
		t.Errorf("Ended = %+v, want nil with no Timer running before", started.Ended)
	}
	timer := mustTimer(t, svc)
	if timer == nil {
		t.Fatal("Timer = nil, want the started Entry")
	}
	if timer.ID != started.Timer.ID || !timer.Running() {
		t.Errorf("Timer = %+v, want running Entry %d", timer, started.Timer.ID)
	}
	if timer.Description != "Fix login bug" {
		t.Errorf("Description = %q, want trimmed %q", timer.Description, "Fix login bug")
	}
	if timer.Project == nil || timer.Project.ID != site.ID || timer.Project.Client == nil || timer.Project.Client.ID != acme.ID {
		t.Errorf("Project = %+v, want Site of Acme", timer.Project)
	}
	if !timer.Start.Equal(clk.now) {
		t.Errorf("Start = %v, want now %v", timer.Start, clk.now)
	}
	if !timer.Billable || timer.Currency != "EUR" || timer.Rate == nil || timer.Rate.String() != "60.00" {
		t.Errorf("Snapshot = billable %v, %v %q; want billable 60.00 EUR", timer.Billable, timer.Rate, timer.Currency)
	}
}

func TestStartTimerWithoutProjectIsNeverBillable(t *testing.T) {
	svc, _ := newClockedService(t)

	if _, _, err := svc.StartTimer(context.Background(), service.NewTimer{Billable: new(true)}); !errors.Is(err, service.ErrNotBillable) {
		t.Errorf("Billable with no Project: err = %v, want ErrNotBillable", err)
	}
	mustStartTimer(t, svc, service.NewTimer{Billable: new(false)})

	timer := mustTimer(t, svc)
	if timer.Project != nil || timer.Billable || timer.Rate != nil || timer.Currency != "" {
		t.Errorf("Timer = %+v, want no Project, not Billable, no Rate or Currency", timer)
	}
}

func TestNoTimerRunsAtFirst(t *testing.T) {
	svc, _ := newClockedService(t)

	if timer := mustTimer(t, svc); timer != nil {
		t.Errorf("Timer = %+v, want nil", timer)
	}
}

func TestStartTimerWhileOneRunsSwitches(t *testing.T) {
	svc, clk := newClockedService(t)
	first := mustStartTimer(t, svc, service.NewTimer{Description: "first"})
	clk.advance(90 * time.Minute)

	second := mustStartTimer(t, svc, service.NewTimer{Description: "second"})

	if second.Ended == nil || second.Ended.ID != first.Timer.ID {
		t.Fatalf("Ended = %+v, want the first Timer", second.Ended)
	}
	if second.Ended.End == nil || !second.Ended.End.Equal(clk.now) {
		t.Errorf("Ended.End = %v, want the new start %v", second.Ended.End, clk.now)
	}
	if got := second.Ended.Duration(clk.now); got != 90*time.Minute {
		t.Errorf("Ended duration = %v, want 1h30m", got)
	}
	if timer := mustTimer(t, svc); timer == nil || timer.ID != second.Timer.ID {
		t.Errorf("Timer = %+v, want the second", timer)
	}
}

func TestTimerSurvivesReopeningTheService(t *testing.T) {
	path := t.TempDir() + "/cronos.db"
	clk := newClock()
	svc, err := service.Open(path, service.WithClock(clk.read))
	if err != nil {
		t.Fatal(err)
	}
	started := mustStartTimer(t, svc, service.NewTimer{Description: "kept"})
	svc.Close()

	svc = newServiceAt(t, path, clk)
	if timer := mustTimer(t, svc); timer == nil || timer.ID != started.Timer.ID {
		t.Errorf("Timer after reopening = %+v, want Entry %d", timer, started.Timer.ID)
	}
}

func newServiceAt(t *testing.T, path string, clk *clock) *service.Service {
	t.Helper()
	svc, err := service.Open(path, service.WithClock(clk.read))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Close() })
	return svc
}

func TestOnlyOneTimerRunsAcrossServices(t *testing.T) {
	path := t.TempDir() + "/cronos.db"
	clk := newClock()
	a, b := newServiceAt(t, path, clk), newServiceAt(t, path, clk)

	first := mustStartTimer(t, a, service.NewTimer{Description: "a"})
	clk.advance(time.Minute)
	second := mustStartTimer(t, b, service.NewTimer{Description: "b"})

	if second.Ended == nil || second.Ended.ID != first.Timer.ID {
		t.Errorf("starting in another service ended %+v, want the first Timer", second.Ended)
	}
	if timer := mustTimer(t, a); timer == nil || timer.ID != second.Timer.ID {
		t.Errorf("Timer = %+v, want the second", timer)
	}
}

func TestStartTimerAtEarlierTime(t *testing.T) {
	svc, clk := newClockedService(t)
	at := clk.at(9, 15)

	started := mustStartTimer(t, svc, service.NewTimer{Start: &at})

	if !started.Timer.Start.Equal(at) {
		t.Errorf("Start = %v, want %v", started.Timer.Start, at)
	}
}

func TestStartTimerRefusesFutureStart(t *testing.T) {
	svc, clk := newClockedService(t)
	at := clk.now.Add(time.Second)

	_, _, err := svc.StartTimer(context.Background(), service.NewTimer{Start: &at})

	if !errors.Is(err, service.ErrInvalidTime) {
		t.Errorf("err = %v, want ErrInvalidTime", err)
	}
	if timer := mustTimer(t, svc); timer != nil {
		t.Errorf("Timer = %+v, want none", timer)
	}
}

func TestStartTimerSwitchingBeforeRunningStartIsRefused(t *testing.T) {
	svc, clk := newClockedService(t)
	first := mustStartTimer(t, svc, service.NewTimer{Description: "first"})
	clk.advance(time.Hour)
	before := first.Timer.Start.Add(-time.Minute)

	_, _, err := svc.StartTimer(context.Background(), service.NewTimer{Start: &before})

	if !errors.Is(err, service.ErrInvalidTime) {
		t.Errorf("err = %v, want ErrInvalidTime", err)
	}
	if timer := mustTimer(t, svc); timer == nil || timer.ID != first.Timer.ID {
		t.Errorf("Timer = %+v, want the first still running", timer)
	}
}

func TestStartTimerOverridesProjectBillable(t *testing.T) {
	svc, _ := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})

	started := mustStartTimer(t, svc, service.NewTimer{ProjectID: site.ID, Billable: new(false)})

	if started.Timer.Billable {
		t.Error("Billable = true, want the override false")
	}
}

func TestStartTimerOnProjectNotBillableYetSnapshotsNoRate(t *testing.T) {
	svc, _ := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})

	started := mustStartTimer(t, svc, service.NewTimer{ProjectID: site.ID})

	if started.Timer.Rate != nil || started.Timer.Currency != "USD" || !started.Timer.Billable {
		t.Errorf("Snapshot = %v %q billable %v; want no Rate, USD, billable", started.Timer.Rate, started.Timer.Currency, started.Timer.Billable)
	}
}

func TestStartTimerSnapshotsProjectsOwnRate(t *testing.T) {
	svc, _ := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID, Rate: "95"})

	started := mustStartTimer(t, svc, service.NewTimer{ProjectID: site.ID})

	if started.Timer.Rate == nil || started.Timer.Rate.String() != "95.00" {
		t.Errorf("Rate = %v, want the Project's 95.00", started.Timer.Rate)
	}
}

func TestLaterRateChangesLeaveRunningTimerAlone(t *testing.T) {
	svc, _ := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	mustStartTimer(t, svc, service.NewTimer{ProjectID: site.ID})

	mustUpdateClient(t, svc, acme.ID, service.ClientChanges{DefaultRate: ptr("75"), Currency: ptr("EUR")})
	if _, _, err := svc.UpdateProject(context.Background(), site.ID, service.ProjectChanges{Rate: ptr("99"), Billable: new(false)}); err != nil {
		t.Fatal(err)
	}

	timer := mustTimer(t, svc)
	if timer.Rate == nil || timer.Rate.String() != "60.00" || timer.Currency != "USD" || !timer.Billable {
		t.Errorf("Snapshot = %v %q billable %v; want 60.00 USD billable as started", timer.Rate, timer.Currency, timer.Billable)
	}
}

func TestStartTimerRefusesAnArchivedProjectBeforeAskingForADescription(t *testing.T) {
	svc, _ := newClockedService(t)
	ctx := context.Background()
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	if _, _, err := svc.ArchiveProject(ctx, blog.ID); err != nil {
		t.Fatal(err)
	}
	running := mustStartTimer(t, svc, service.NewTimer{})

	// Giving the running Timer a Description wouldn't help, so the
	// archived Project is what is refused.
	_, _, err := svc.StartTimer(ctx, service.NewTimer{ProjectID: blog.ID})
	if !errors.Is(err, service.ErrArchived) {
		t.Errorf("err = %v, want ErrArchived", err)
	}
	if timer := mustTimer(t, svc); timer == nil || timer.ID != running.Timer.ID {
		t.Errorf("Timer = %+v, want %+v still running", timer, running)
	}
}

func TestStartTimerRefusesArchivedProjectOrClient(t *testing.T) {
	svc, _ := newClockedService(t)
	ctx := context.Background()
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	if _, _, err := svc.ArchiveProject(ctx, blog.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := svc.ArchiveClient(ctx, acme.ID); err != nil {
		t.Fatal(err)
	}

	for _, p := range []service.Project{site, blog} {
		if _, _, err := svc.StartTimer(ctx, service.NewTimer{ProjectID: p.ID}); !errors.Is(err, service.ErrArchived) {
			t.Errorf("start on %s: err = %v, want ErrArchived", p.Name, err)
		}
	}
	if timer := mustTimer(t, svc); timer != nil {
		t.Errorf("Timer = %+v, want none", timer)
	}
}

func TestStartTimerOnUnknownProjectFails(t *testing.T) {
	svc, _ := newClockedService(t)

	if _, _, err := svc.StartTimer(context.Background(), service.NewTimer{ProjectID: 42}); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestArchivingWithRunningTimerWarnsAndKeepsItRunning(t *testing.T) {
	ctx := context.Background()
	t.Run("project", func(t *testing.T) {
		svc, _ := newClockedService(t)
		blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
		mustStartTimer(t, svc, service.NewTimer{ProjectID: blog.ID})

		_, warnings, err := svc.ArchiveProject(ctx, blog.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(warnings) != 1 {
			t.Errorf("warnings = %v, want one about the Timer", warnings)
		}
		if timer := mustTimer(t, svc); timer == nil {
			t.Error("Timer stopped, want it still running")
		}
	})
	t.Run("client", func(t *testing.T) {
		svc, _ := newClockedService(t)
		acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
		site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
		mustStartTimer(t, svc, service.NewTimer{ProjectID: site.ID})

		_, _, warnings, err := svc.ArchiveClient(ctx, acme.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(warnings) != 1 {
			t.Errorf("warnings = %v, want one about the Timer", warnings)
		}
		if timer := mustTimer(t, svc); timer == nil {
			t.Error("Timer stopped, want it still running")
		}
	})
	t.Run("other project", func(t *testing.T) {
		svc, _ := newClockedService(t)
		blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
		mustStartTimer(t, svc, service.NewTimer{})

		if _, warnings, err := svc.ArchiveProject(ctx, blog.ID); err != nil || len(warnings) != 0 {
			t.Errorf("ArchiveProject = %v, %v; want no warnings", warnings, err)
		}
	})
}

func TestStopTimerEndsItNow(t *testing.T) {
	svc, clk := newClockedService(t)
	started := mustStartTimer(t, svc, service.NewTimer{Description: "work"})
	clk.advance(45 * time.Minute)

	stopped, err := svc.StopTimer(context.Background(), service.Stop{})
	if err != nil {
		t.Fatal(err)
	}

	if stopped.ID != started.Timer.ID || stopped.Running() || !stopped.End.Equal(clk.now) {
		t.Errorf("stopped = %+v, want Entry %d ended at %v", stopped, started.Timer.ID, clk.now)
	}
	if timer := mustTimer(t, svc); timer != nil {
		t.Errorf("Timer = %+v, want none after stopping", timer)
	}
}

func TestStopTimerAtEarlierTime(t *testing.T) {
	svc, clk := newClockedService(t)
	start := clk.at(9, 0)
	mustStartTimer(t, svc, service.NewTimer{Description: "work", Start: &start})
	end := clk.at(12, 30)

	stopped, err := svc.StopTimer(context.Background(), service.Stop{End: &end})
	if err != nil {
		t.Fatal(err)
	}
	if got := stopped.Duration(clk.now); got != 3*time.Hour+30*time.Minute {
		t.Errorf("duration = %v, want 3h30m", got)
	}
}

func TestStopTimerRefusesBadEnds(t *testing.T) {
	svc, clk := newClockedService(t)
	start := clk.at(9, 0)
	mustStartTimer(t, svc, service.NewTimer{Start: &start})

	for name, end := range map[string]time.Time{"future": clk.now.Add(time.Minute), "before start": clk.at(8, 59)} {
		if _, err := svc.StopTimer(context.Background(), service.Stop{End: &end}); !errors.Is(err, service.ErrInvalidTime) {
			t.Errorf("%s: err = %v, want ErrInvalidTime", name, err)
		}
	}
	if timer := mustTimer(t, svc); timer == nil {
		t.Error("Timer stopped, want it still running")
	}
}

func TestStopTimerWithNoneRunningFails(t *testing.T) {
	svc, _ := newClockedService(t)

	if _, err := svc.StopTimer(context.Background(), service.Stop{}); !errors.Is(err, service.ErrNoTimer) {
		t.Errorf("err = %v, want ErrNoTimer", err)
	}
}

func TestDeleteProjectWithEntriesIsRefused(t *testing.T) {
	svc, _ := newClockedService(t)
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	mustStartTimer(t, svc, service.NewTimer{ProjectID: blog.ID, Description: "work"})
	if _, err := svc.StopTimer(context.Background(), service.Stop{}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.DeleteProject(context.Background(), blog.ID); !errors.Is(err, service.ErrInUse) {
		t.Errorf("err = %v, want ErrInUse", err)
	}
}

func TestStartTimerWarnsAboutOverlap(t *testing.T) {
	svc, clk := newClockedService(t)
	start, end := clk.at(9, 0), clk.at(11, 0)
	mustStartTimer(t, svc, service.NewTimer{Description: "morning", Start: &start})
	if _, err := svc.StopTimer(context.Background(), service.Stop{End: &end}); err != nil {
		t.Fatal(err)
	}
	at := clk.at(10, 0)

	_, warnings, err := svc.StartTimer(context.Background(), service.NewTimer{Start: &at})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 {
		t.Errorf("warnings = %v, want one naming the overlapped Entry", warnings)
	}
}

func mustCreateEntry(t *testing.T, svc *service.Service, in service.NewEntry) service.Entry {
	t.Helper()
	e, _, err := svc.CreateEntry(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateEntry(%+v): %v", in, err)
	}
	return e
}

func mustUpdateEntry(t *testing.T, svc *service.Service, id int64, ch service.EntryChanges) (service.Entry, []service.Warning) {
	t.Helper()
	e, warnings, err := svc.UpdateEntry(context.Background(), id, ch)
	if err != nil {
		t.Fatalf("UpdateEntry(%d, %+v): %v", id, ch, err)
	}
	return e, warnings
}

func mustEntry(t *testing.T, svc *service.Service, id int64) service.Entry {
	t.Helper()
	e, err := svc.Entry(context.Background(), id)
	if err != nil {
		t.Fatalf("Entry(%d): %v", id, err)
	}
	return e
}

func TestCreateEntryOnProjectTakesSnapshot(t *testing.T) {
	svc, clk := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "EUR", DefaultRate: "60"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})

	created := mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Description: "Design", Start: clk.at(9, 0), End: clk.at(10, 30)})

	got := mustEntry(t, svc, created.ID)
	if got.Description != "Design" || got.Project == nil || got.Project.ID != site.ID {
		t.Errorf("Entry = %+v, want Design on Site", got)
	}
	if !got.Start.Equal(clk.at(9, 0)) || got.End == nil || !got.End.Equal(clk.at(10, 30)) {
		t.Errorf("times = %v–%v, want 09:00–10:30", got.Start, got.End)
	}
	if !got.Billable || got.Rate == nil || got.Rate.String() != "60.00" || got.Currency != "EUR" {
		t.Errorf("Snapshot = %v %q billable %v; want 60.00 EUR billable", got.Rate, got.Currency, got.Billable)
	}
}

func TestCreateEntryWithoutProject(t *testing.T) {
	svc, clk := newClockedService(t)

	e := mustCreateEntry(t, svc, service.NewEntry{Start: clk.at(9, 0), End: clk.at(10, 0)})
	if e.Project != nil || e.Billable || e.Rate != nil || e.Currency != "" {
		t.Errorf("Entry = %+v, want no Project, not Billable, no Rate", e)
	}
	if _, _, err := svc.CreateEntry(context.Background(), service.NewEntry{Start: clk.at(9, 0), End: clk.at(10, 0), Billable: new(true)}); !errors.Is(err, service.ErrNotBillable) {
		t.Errorf("Billable with no Project: err = %v, want ErrNotBillable", err)
	}
}

func TestCreateEntryRefusals(t *testing.T) {
	svc, clk := newClockedService(t)
	ctx := context.Background()
	old := mustCreateProject(t, svc, service.NewProject{Name: "Old", Currency: "USD"})
	if _, _, err := svc.ArchiveProject(ctx, old.ID); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name string
		in   service.NewEntry
		want error
	}{
		{"end before start", service.NewEntry{Start: clk.at(10, 0), End: clk.at(9, 0)}, service.ErrInvalidTime},
		{"future end", service.NewEntry{Start: clk.at(13, 0), End: clk.at(15, 0)}, service.ErrInvalidTime},
		{"archived project", service.NewEntry{ProjectID: old.ID, Start: clk.at(9, 0), End: clk.at(10, 0)}, service.ErrArchived},
	} {
		if _, _, err := svc.CreateEntry(ctx, tt.in); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestCreateEntryWarnsAboutEachOverlap(t *testing.T) {
	svc, clk := newClockedService(t)
	morning := mustCreateEntry(t, svc, service.NewEntry{Description: "morning", Start: clk.at(9, 0), End: clk.at(11, 0)})
	mustCreateEntry(t, svc, service.NewEntry{Description: "after", Start: clk.at(12, 0), End: clk.at(13, 0)})

	_, warnings, err := svc.CreateEntry(context.Background(), service.NewEntry{Start: clk.at(10, 0), End: clk.at(12, 0)})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0].Message, "morning") {
		t.Errorf("warnings = %v, want one naming %q (touching ends don't overlap)", warnings, morning.Description)
	}
}

func TestUpdateEntryKeepsSnapshotUnlessProjectChanges(t *testing.T) {
	svc, clk := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "NPR", Rate: "1500"})
	e := mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: clk.at(9, 0), End: clk.at(10, 0)})
	mustUpdateClient(t, svc, acme.ID, service.ClientChanges{DefaultRate: ptr("75")})

	kept, _ := mustUpdateEntry(t, svc, e.ID, service.EntryChanges{Description: ptr("Design"), End: new(clk.at(10, 30))})
	if kept.Rate == nil || kept.Rate.String() != "60.00" || kept.Description != "Design" || !kept.End.Equal(clk.at(10, 30)) {
		t.Errorf("after other edits = %+v, want the 60.00 Snapshot kept and the edits made", kept)
	}

	moved, _ := mustUpdateEntry(t, svc, e.ID, service.EntryChanges{ProjectID: new(blog.ID)})
	if moved.Project.ID != blog.ID || moved.Rate == nil || moved.Rate.String() != "1500.00" || moved.Currency != "NPR" || moved.Billable {
		t.Errorf("moved = %v %q billable %v, want Blog's 1500.00 NPR, not billable", moved.Rate, moved.Currency, moved.Billable)
	}

	none, _ := mustUpdateEntry(t, svc, e.ID, service.EntryChanges{ProjectID: new(int64(0))})
	if none.Project != nil || none.Rate != nil || none.Currency != "" || none.Billable {
		t.Errorf("moved to no Project = %+v, want no Snapshot", none)
	}
}

func TestUpdateEntryRefusesArchivedProject(t *testing.T) {
	svc, clk := newClockedService(t)
	old := mustCreateProject(t, svc, service.NewProject{Name: "Old", Currency: "USD"})
	if _, _, err := svc.ArchiveProject(context.Background(), old.ID); err != nil {
		t.Fatal(err)
	}
	e := mustCreateEntry(t, svc, service.NewEntry{Start: clk.at(9, 0), End: clk.at(10, 0)})

	if _, _, err := svc.UpdateEntry(context.Background(), e.ID, service.EntryChanges{ProjectID: new(old.ID)}); !errors.Is(err, service.ErrArchived) {
		t.Errorf("err = %v, want ErrArchived", err)
	}
}

func TestUpdateEntryRefusesBadTimes(t *testing.T) {
	svc, clk := newClockedService(t)
	e := mustCreateEntry(t, svc, service.NewEntry{Start: clk.at(9, 0), End: clk.at(10, 0)})

	for name, ch := range map[string]service.EntryChanges{
		"start after end": {Start: new(clk.at(10, 1))},
		"future end":      {End: new(clk.now.Add(time.Second))},
	} {
		if _, _, err := svc.UpdateEntry(context.Background(), e.ID, ch); !errors.Is(err, service.ErrInvalidTime) {
			t.Errorf("%s: err = %v, want ErrInvalidTime", name, err)
		}
	}
}

func TestUpdateRunningTimerCanMoveStartButNotEnd(t *testing.T) {
	svc, clk := newClockedService(t)
	started := mustStartTimer(t, svc, service.NewTimer{})

	moved, _ := mustUpdateEntry(t, svc, started.Timer.ID, service.EntryChanges{Start: new(clk.at(9, 0))})
	if !moved.Start.Equal(clk.at(9, 0)) || !moved.Running() {
		t.Errorf("Timer = %+v, want running from 09:00", moved)
	}
	if _, _, err := svc.UpdateEntry(context.Background(), started.Timer.ID, service.EntryChanges{End: new(clk.at(10, 0))}); !errors.Is(err, service.ErrInvalidTime) {
		t.Errorf("giving the Timer an end: err = %v, want ErrInvalidTime", err)
	}
	if _, _, err := svc.UpdateEntry(context.Background(), started.Timer.ID, service.EntryChanges{Start: new(clk.now.Add(time.Minute))}); !errors.Is(err, service.ErrInvalidTime) {
		t.Errorf("moving the Timer's start to the future: err = %v, want ErrInvalidTime", err)
	}
}

func TestUpdateEntryWarnsAboutOverlap(t *testing.T) {
	svc, clk := newClockedService(t)
	mustCreateEntry(t, svc, service.NewEntry{Description: "morning", Start: clk.at(9, 0), End: clk.at(11, 0)})
	e := mustCreateEntry(t, svc, service.NewEntry{Start: clk.at(11, 0), End: clk.at(12, 0)})

	_, warnings := mustUpdateEntry(t, svc, e.ID, service.EntryChanges{Start: new(clk.at(10, 0))})
	if len(warnings) != 1 || !strings.Contains(warnings[0].Message, "morning") {
		t.Errorf("warnings = %v, want one naming morning", warnings)
	}
}

func TestMovingProjectToClientWithOtherCurrencyKeepsEntrySnapshot(t *testing.T) {
	svc, clk := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "80"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "EUR"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	e := mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: clk.at(9, 0), End: clk.at(10, 0)})

	if _, _, err := svc.UpdateProject(context.Background(), site.ID, service.ProjectChanges{ClientID: new(globex.ID)}); err != nil {
		t.Fatal(err)
	}

	got := mustEntry(t, svc, e.ID)
	if got.Currency != "USD" || got.Rate == nil || got.Rate.String() != "80.00" || got.Rate.Currency != "USD" {
		t.Errorf("Snapshot = %v %q, want 80.00 USD as taken", got.Rate, got.Currency)
	}
}

func TestDeleteEntry(t *testing.T) {
	svc, clk := newClockedService(t)
	e := mustCreateEntry(t, svc, service.NewEntry{Start: clk.at(9, 0), End: clk.at(10, 0)})

	if _, err := svc.DeleteEntry(context.Background(), e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Entry(context.Background(), e.ID); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("Entry after delete: err = %v, want ErrNotFound", err)
	}
	if _, err := svc.DeleteEntry(context.Background(), e.ID); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("deleting again: err = %v, want ErrNotFound", err)
	}
}

func TestListEntriesFilters(t *testing.T) {
	svc, clk := newClockedService(t)
	ctx := context.Background()
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	shop := mustCreateProject(t, svc, service.NewProject{Name: "Shop", ClientID: acme.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	add := func(desc string, projectID int64, hour int) {
		mustCreateEntry(t, svc, service.NewEntry{Description: desc, ProjectID: projectID, Start: clk.at(hour, 0), End: clk.at(hour, 30)})
	}
	add("site", site.ID, 8)
	add("shop", shop.ID, 9)
	add("blog", blog.ID, 10)
	add("loose", 0, 11)

	for _, tt := range []struct {
		name   string
		filter service.EntryFilter
		want   []string
	}{
		{"all, newest first", service.EntryFilter{}, []string{"loose", "blog", "shop", "site"}},
		{"client", service.EntryFilter{ClientID: acme.ID}, []string{"shop", "site"}},
		{"project", service.EntryFilter{ProjectID: shop.ID}, []string{"shop"}},
		{"personal", service.EntryFilter{Personal: true}, []string{"blog"}},
		{"no project", service.EntryFilter{NoProject: true}, []string{"loose"}},
		{"from", service.EntryFilter{From: clk.at(9, 0)}, []string{"loose", "blog", "shop"}},
		{"to", service.EntryFilter{To: clk.at(9, 0)}, []string{"site"}},
	} {
		entries, err := svc.ListEntries(ctx, tt.filter)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		var got []string
		for _, e := range entries {
			got = append(got, e.Description)
		}
		if strings.Join(got, ",") != strings.Join(tt.want, ",") {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestListEntriesByStartDayIncludesPastMidnight(t *testing.T) {
	svc, clk := newClockedService(t)
	friday := clk.now.AddDate(0, 0, -1)
	lateStart := time.Date(friday.Year(), friday.Month(), friday.Day(), 23, 0, 0, 0, time.Local)
	mustCreateEntry(t, svc, service.NewEntry{Description: "late", Start: lateStart, End: lateStart.Add(2 * time.Hour)})

	saturday, err := svc.ListEntries(context.Background(), service.EntryFilter{From: clk.at(0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	fridayEntries, err := svc.ListEntries(context.Background(), service.EntryFilter{From: lateStart.Add(-23 * time.Hour), To: clk.at(0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	if len(saturday) != 0 || len(fridayEntries) != 1 {
		t.Errorf("Saturday has %d, Friday %d; want the late Entry under Friday only", len(saturday), len(fridayEntries))
	}
}

func TestStopTimerNeedsADescription(t *testing.T) {
	svc, clk := newClockedService(t)
	mustStartTimer(t, svc, service.NewTimer{})
	clk.advance(time.Hour)

	for _, d := range []*string{nil, ptr(""), ptr("   ")} {
		if _, err := svc.StopTimer(context.Background(), service.Stop{Description: d}); !errors.Is(err, service.ErrNoDescription) {
			t.Errorf("Description %v: err = %v, want ErrNoDescription", d, err)
		}
	}
	if timer := mustTimer(t, svc); timer == nil {
		t.Fatal("Timer stopped without a Description, want it still running")
	}

	stopped, err := svc.StopTimer(context.Background(), service.Stop{Description: ptr("  Fix login bug ")})
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Description != "Fix login bug" || stopped.Running() {
		t.Errorf("stopped = %+v, want it ended with Description %q", stopped, "Fix login bug")
	}
	if got, err := svc.Entry(context.Background(), stopped.ID); err != nil || got.Description != "Fix login bug" {
		t.Errorf("Entry = %+v, %v; want its Description saved", got, err)
	}
}

func TestStopTimerCanReplaceADescription(t *testing.T) {
	svc, _ := newClockedService(t)
	mustStartTimer(t, svc, service.NewTimer{Description: "work"})

	stopped, err := svc.StopTimer(context.Background(), service.Stop{Description: ptr("Fix login bug")})
	if err != nil || stopped.Description != "Fix login bug" {
		t.Errorf("stopped = %+v, %v; want Description replaced", stopped, err)
	}
}

func TestStartTimerCanDescribeTheTimerItEnds(t *testing.T) {
	svc, clk := newClockedService(t)
	first := mustStartTimer(t, svc, service.NewTimer{})
	clk.advance(time.Hour)

	started, _, err := svc.StartTimer(context.Background(), service.NewTimer{Description: "next", EndedDescription: ptr("  Fix login bug ")})
	if err != nil {
		t.Fatal(err)
	}
	if started.Ended == nil || started.Ended.ID != first.Timer.ID || started.Ended.Description != "Fix login bug" {
		t.Errorf("Ended = %+v, want the first Timer described as Fix login bug", started.Ended)
	}
	if got, err := svc.Entry(context.Background(), first.Timer.ID); err != nil || got.Description != "Fix login bug" {
		t.Errorf("Entry = %+v, %v; want its Description saved", got, err)
	}
	if started.Timer.Description != "next" {
		t.Errorf("Timer = %+v, want the new one described as next", started.Timer)
	}
}

func TestStartTimerWontEndATimerWithNoDescription(t *testing.T) {
	svc, clk := newClockedService(t)
	first := mustStartTimer(t, svc, service.NewTimer{})
	clk.advance(time.Hour)

	for _, d := range []*string{nil, ptr(" ")} {
		if _, _, err := svc.StartTimer(context.Background(), service.NewTimer{EndedDescription: d}); !errors.Is(err, service.ErrNoDescription) {
			t.Errorf("EndedDescription %v: err = %v, want ErrNoDescription", d, err)
		}
	}
	if timer := mustTimer(t, svc); timer == nil || timer.ID != first.Timer.ID {
		t.Errorf("Timer = %+v, want the first still running", timer)
	}
}

func TestCheckCreateEntryWarnsWithoutAddingIt(t *testing.T) {
	svc, clk := newClockedService(t)
	mustCreateEntry(t, svc, service.NewEntry{Description: "morning", Start: clk.at(9, 0), End: clk.at(11, 0)})

	warnings, err := svc.CheckCreateEntry(context.Background(), service.NewEntry{Start: clk.at(10, 0), End: clk.at(12, 0)})
	if err != nil {
		t.Fatalf("CheckCreateEntry: %v", err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0].Message, "morning") {
		t.Errorf("warnings = %v, want one naming morning", warnings)
	}
	if entries, err := svc.ListEntries(context.Background(), service.EntryFilter{}); err != nil || len(entries) != 1 {
		t.Errorf("ListEntries = %d entries, %v; want only morning's", len(entries), err)
	}
}

func TestCheckCreateEntryFailsAsCreateEntryWould(t *testing.T) {
	svc, clk := newClockedService(t)

	_, err := svc.CheckCreateEntry(context.Background(), service.NewEntry{Start: clk.at(10, 0), End: clk.at(9, 0)})
	if !errors.Is(err, service.ErrInvalidTime) {
		t.Errorf("err = %v, want ErrInvalidTime", err)
	}
}

func TestCheckUpdateEntryWarnsWithoutChangingIt(t *testing.T) {
	svc, clk := newClockedService(t)
	mustCreateEntry(t, svc, service.NewEntry{Description: "morning", Start: clk.at(9, 0), End: clk.at(11, 0)})
	e := mustCreateEntry(t, svc, service.NewEntry{Start: clk.at(11, 0), End: clk.at(12, 0)})

	warnings, err := svc.CheckUpdateEntry(context.Background(), e.ID, service.EntryChanges{Start: new(clk.at(10, 0))})
	if err != nil {
		t.Fatalf("CheckUpdateEntry: %v", err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0].Message, "morning") {
		t.Errorf("warnings = %v, want one naming morning", warnings)
	}
	if got := mustEntry(t, svc, e.ID); !got.Start.Equal(clk.at(11, 0)) {
		t.Errorf("start = %v, want 11:00 still", got.Start)
	}
}

func TestEntryTimeErrorsSayWhetherTheyAreAboutTheEnd(t *testing.T) {
	svc, clk := newClockedService(t)
	ctx := context.Background()
	e := mustCreateEntry(t, svc, service.NewEntry{Start: clk.at(9, 0), End: clk.at(10, 0)})
	timer := mustStartTimer(t, svc, service.NewTimer{}).Timer

	for _, tt := range []struct {
		name string
		err  func() error
		end  bool
	}{
		{"a start in the future", func() error {
			_, _, err := svc.CreateEntry(ctx, service.NewEntry{Start: clk.now.Add(time.Minute), End: clk.now.Add(time.Hour)})
			return err
		}, false},
		{"an end in the future", func() error {
			_, _, err := svc.CreateEntry(ctx, service.NewEntry{Start: clk.at(9, 0), End: clk.now.Add(time.Minute)})
			return err
		}, true},
		{"an end before the start", func() error {
			_, _, err := svc.UpdateEntry(ctx, e.ID, service.EntryChanges{End: new(clk.at(8, 0))})
			return err
		}, true},
		{"an end for the Timer", func() error {
			_, _, err := svc.UpdateEntry(ctx, timer.ID, service.EntryChanges{End: new(clk.at(13, 0))})
			return err
		}, true},
	} {
		err := tt.err()
		var te *service.TimeError
		if !errors.As(err, &te) || !errors.Is(err, service.ErrInvalidTime) {
			t.Errorf("%s: err = %v, want a TimeError matching ErrInvalidTime", tt.name, err)
			continue
		}
		if te.End != tt.end {
			t.Errorf("%s: End = %v, want %v", tt.name, te.End, tt.end)
		}
	}
}

func TestMovingAnEntryWarnsWhenItsRateOrCurrencyChanges(t *testing.T) {
	svc, clk := newClockedService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	shop := mustCreateProject(t, svc, service.NewProject{Name: "Shop", ClientID: acme.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "NPR", Rate: "1500"})
	notes := mustCreateProject(t, svc, service.NewProject{Name: "Notes", Currency: "NPR"})
	e := mustCreateEntry(t, svc, service.NewEntry{ProjectID: site.ID, Start: clk.at(9, 0), End: clk.at(10, 0)})
	ctx := context.Background()

	for _, tt := range []struct {
		to   int64
		want string // "" for no warning
	}{
		{shop.ID, ""},
		{blog.ID, `Moving it to "Blog" changes its Rate from 60.00 USD to 1500.00 NPR`},
		{notes.ID, `Moving it to "Notes" changes its Rate from 60.00 USD to no Rate in NPR`},
		{0, `Moving it to No Project changes its Rate from 60.00 USD to no Rate`},
	} {
		warnings, err := svc.CheckUpdateEntry(ctx, e.ID, service.EntryChanges{ProjectID: new(tt.to)})
		if err != nil {
			t.Fatalf("CheckUpdateEntry: %v", err)
		}
		switch {
		case tt.want == "" && len(warnings) > 0:
			t.Errorf("to %d: warnings = %v, want none", tt.to, warnings)
		case tt.want != "" && (len(warnings) != 1 || !strings.Contains(warnings[0].Message, tt.want)):
			t.Errorf("to %d: warnings = %v, want one saying %q", tt.to, warnings, tt.want)
		}
	}
}

func TestOverlapsAreCheckedAndNamedToTheSecond(t *testing.T) {
	svc, clk := newClockedService(t)
	mustCreateEntry(t, svc, service.NewEntry{Description: "a", Start: clk.at(9, 0), End: clk.at(10, 0).Add(30 * time.Second)})
	ctx := context.Background()

	touching, err := svc.CheckCreateEntry(ctx, service.NewEntry{Start: clk.at(10, 0).Add(30 * time.Second), End: clk.at(11, 0)})
	if err != nil || len(touching) != 0 {
		t.Errorf("starting as it ends: warnings = %v, %v; want none", touching, err)
	}
	overlapping, err := svc.CheckCreateEntry(ctx, service.NewEntry{Start: clk.at(10, 0).Add(15 * time.Second), End: clk.at(11, 0)})
	if err != nil || len(overlapping) != 1 || !strings.Contains(overlapping[0].Message, "2026-10-24 09:00:00–10:00:30") {
		t.Errorf("starting 15s before it ends: warnings = %v, %v; want one naming 09:00:00–10:00:30", overlapping, err)
	}
}
