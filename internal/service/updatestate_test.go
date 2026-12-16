package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/testdb"
)

func openUpdateStateDB(t *testing.T) (*service.Service, string) {
	t.Helper()
	path := testdb.Path(t)
	svc, err := service.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { svc.Close() })
	return svc, path
}

func mustUpdateState(t *testing.T, svc *service.Service) service.UpdateState {
	t.Helper()
	st, err := svc.UpdateState(context.Background())
	if err != nil {
		t.Fatalf("UpdateState: %v", err)
	}
	return st
}

func TestANewDatabaseHasNoUpdateState(t *testing.T) {
	svc, _ := openUpdateStateDB(t)

	if st := mustUpdateState(t, svc); st != (service.UpdateState{}) {
		t.Errorf("UpdateState on a new database = %+v, want none", st)
	}
}

func TestUpdateStateIsKeptAcrossReopening(t *testing.T) {
	ctx := context.Background()
	svc, path := openUpdateStateDB(t)
	checked := time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

	if err := svc.RecordUpdateCheck(ctx, checked); err != nil {
		t.Fatalf("RecordUpdateCheck: %v", err)
	}
	if err := svc.SkipUpdate(ctx, "v0.4.0"); err != nil {
		t.Fatalf("SkipUpdate: %v", err)
	}
	svc.Close()

	reopened, err := service.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { reopened.Close() })
	st := mustUpdateState(t, reopened)
	if !st.LastChecked.Equal(checked) || st.SkippedVersion != "v0.4.0" {
		t.Errorf("UpdateState after reopening = %+v, want checked at %v with v0.4.0 skipped", st, checked)
	}
}

func TestRecordingACheckKeepsTheSkippedVersion(t *testing.T) {
	ctx := context.Background()
	svc, _ := openUpdateStateDB(t)
	if err := svc.SkipUpdate(ctx, "v0.4.0"); err != nil {
		t.Fatalf("SkipUpdate: %v", err)
	}
	later := time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC)

	if err := svc.RecordUpdateCheck(ctx, later); err != nil {
		t.Fatalf("RecordUpdateCheck: %v", err)
	}
	if err := svc.SkipUpdate(ctx, "v0.5.0"); err != nil {
		t.Fatalf("SkipUpdate: %v", err)
	}

	st := mustUpdateState(t, svc)
	if !st.LastChecked.Equal(later) || st.SkippedVersion != "v0.5.0" {
		t.Errorf("UpdateState = %+v, want checked at %v with v0.5.0 skipped", st, later)
	}
}

func TestWritingUpdateStateIsNotADataChange(t *testing.T) {
	ctx := context.Background()
	svc, _ := openUpdateStateDB(t)

	if err := svc.RecordUpdateCheck(ctx, time.Now()); err != nil {
		t.Fatalf("RecordUpdateCheck: %v", err)
	}
	if err := svc.SkipUpdate(ctx, "v0.4.0"); err != nil {
		t.Fatalf("SkipUpdate: %v", err)
	}

	if changed, err := svc.DataChanged(ctx); err != nil || changed {
		t.Errorf("DataChanged() = %v, %v after writing Update state, want false", changed, err)
	}
}

func TestTheLastVersionOpenedIsKeptAndClearsSavedReleaseNotes(t *testing.T) {
	ctx := context.Background()
	svc, path := openUpdateStateDB(t)

	if err := svc.SaveReleaseNotes(ctx, "v0.5.0", "## v0.5.0\n\n* faster"); err != nil {
		t.Fatalf("SaveReleaseNotes: %v", err)
	}
	st := mustUpdateState(t, svc)
	if st.ReleaseNotesVersion != "v0.5.0" || st.ReleaseNotes != "## v0.5.0\n\n* faster" {
		t.Errorf("UpdateState = %+v, want the Release Notes for v0.5.0 saved", st)
	}

	if err := svc.RecordVersionOpened(ctx, "v0.5.0"); err != nil {
		t.Fatalf("RecordVersionOpened: %v", err)
	}
	svc.Close()

	reopened, err := service.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { reopened.Close() })
	st = mustUpdateState(t, reopened)
	want := service.UpdateState{LastOpenedVersion: "v0.5.0"}
	if st != want {
		t.Errorf("UpdateState after opening v0.5.0 = %+v, want %+v", st, want)
	}
}

func TestHasDataTellsAFreshDatabaseFromOneInUse(t *testing.T) {
	ctx := context.Background()
	svc, _ := openUpdateStateDB(t)

	if has, err := svc.HasData(ctx); err != nil || has {
		t.Errorf("HasData() on a new database = %v, %v, want false", has, err)
	}
	if _, err := svc.CreateClient(ctx, service.NewClient{Name: "Acme", Currency: "EUR"}); err != nil {
		t.Fatalf("CreateClient: %v", err)
	}
	if has, err := svc.HasData(ctx); err != nil || !has {
		t.Errorf("HasData() with a Client = %v, %v, want true", has, err)
	}
}
