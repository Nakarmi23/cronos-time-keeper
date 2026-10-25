package service_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

func TestOpenCreatesDataDirectoryAndDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "data", "cronos.db")

	svc, err := service.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { svc.Close() })

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database file not created: %v", err)
	}
}

func TestOpenReusesExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cronos.db")

	for i := range 2 {
		svc, err := service.Open(path)
		if err != nil {
			t.Fatalf("Open #%d: %v", i+1, err)
		}
		if err := svc.Close(); err != nil {
			t.Fatalf("Close #%d: %v", i+1, err)
		}
	}
}

func TestOpenRejectsDatabaseFromNewerBuild(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cronos.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := db.Exec(`PRAGMA user_version = 9999`); err != nil {
		t.Fatalf("stamp future version: %v", err)
	}
	db.Close()

	svc, err := service.Open(path)
	if err == nil {
		svc.Close()
		t.Fatal("Open succeeded on a database from a newer build, want error")
	}
}

func TestDefaultPathIsUnderLocalShare(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	got, err := service.DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath: %v", err)
	}
	want := filepath.Join(home, ".local", "share", "cronos", "cronos.db")
	if got != want {
		t.Errorf("DefaultPath = %q, want %q", got, want)
	}
}

func TestClientsSurviveReopeningTheDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cronos.db")
	ctx := context.Background()

	svc, err := service.Open(path)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	if _, err := svc.CreateClient(ctx, service.NewClient{Name: "Acme Corp", Currency: "USD"}); err != nil {
		t.Fatalf("CreateClient: %v", err)
	}
	svc.Close()

	svc, err = service.Open(path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer svc.Close()
	if _, err := svc.ResolveClient(ctx, "acme-corp"); err != nil {
		t.Errorf("client lost after reopening: %v", err)
	}
}

func TestDataChangedReportsWritesThroughAnotherConnection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cronos.db")
	ctx := context.Background()

	svc, err := service.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer svc.Close()

	if changed, err := svc.DataChanged(ctx); err != nil || changed {
		t.Fatalf("DataChanged while idle = %v, %v; want false, nil", changed, err)
	}

	other, err := service.Open(path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer other.Close()
	if _, err := other.CreateClient(ctx, service.NewClient{Name: "Acme Corp", Currency: "USD"}); err != nil {
		t.Fatalf("CreateClient: %v", err)
	}

	if changed, err := svc.DataChanged(ctx); err != nil || !changed {
		t.Fatalf("DataChanged after a write elsewhere = %v, %v; want true, nil", changed, err)
	}
	if changed, err := svc.DataChanged(ctx); err != nil || changed {
		t.Fatalf("DataChanged asked again = %v, %v; want false, nil", changed, err)
	}
}
