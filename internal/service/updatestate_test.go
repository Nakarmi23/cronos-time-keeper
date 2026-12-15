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
