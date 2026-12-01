package service_test

import (
	"context"
	"errors"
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

	stopped, err := svc.StopTimer(context.Background(), nil)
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
	mustStartTimer(t, svc, service.NewTimer{Start: &start})
	end := clk.at(12, 30)

	stopped, err := svc.StopTimer(context.Background(), &end)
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
		if _, err := svc.StopTimer(context.Background(), &end); !errors.Is(err, service.ErrInvalidTime) {
			t.Errorf("%s: err = %v, want ErrInvalidTime", name, err)
		}
	}
	if timer := mustTimer(t, svc); timer == nil {
		t.Error("Timer stopped, want it still running")
	}
}

func TestStopTimerWithNoneRunningFails(t *testing.T) {
	svc, _ := newClockedService(t)

	if _, err := svc.StopTimer(context.Background(), nil); !errors.Is(err, service.ErrNoTimer) {
		t.Errorf("err = %v, want ErrNoTimer", err)
	}
}

func TestDeleteProjectWithEntriesIsRefused(t *testing.T) {
	svc, _ := newClockedService(t)
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	mustStartTimer(t, svc, service.NewTimer{ProjectID: blog.ID})
	if _, err := svc.StopTimer(context.Background(), nil); err != nil {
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
	if _, err := svc.StopTimer(context.Background(), &end); err != nil {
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
