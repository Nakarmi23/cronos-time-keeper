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

func TestDataChangedIgnoresTheServicesOwnWrites(t *testing.T) {
	ctx := context.Background()
	// Each write runs on a Client, Acme, with a Project, Site, prepared
	// by prepare where it needs more.
	writes := []struct {
		name    string
		prepare func(svc *service.Service, c service.Client, p service.Project) error
		write   func(svc *service.Service, c service.Client, p service.Project) error
	}{
		{name: "CreateClient", write: func(svc *service.Service, _ service.Client, _ service.Project) error {
			_, err := svc.CreateClient(ctx, service.NewClient{Name: "Initech", Currency: "USD"})
			return err
		}},
		{name: "UpdateClient", write: func(svc *service.Service, c service.Client, _ service.Project) error {
			name := "Acme Inc"
			_, _, err := svc.UpdateClient(ctx, c.ID, service.ClientChanges{Name: &name})
			return err
		}},
		{name: "ArchiveClient", write: func(svc *service.Service, c service.Client, _ service.Project) error {
			_, _, _, err := svc.ArchiveClient(ctx, c.ID)
			return err
		}},
		{
			name: "RestoreClient",
			prepare: func(svc *service.Service, c service.Client, _ service.Project) error {
				_, _, _, err := svc.ArchiveClient(ctx, c.ID)
				return err
			},
			write: func(svc *service.Service, c service.Client, _ service.Project) error {
				_, _, err := svc.RestoreClient(ctx, c.ID)
				return err
			},
		},
		{
			name: "DeleteClient",
			prepare: func(svc *service.Service, _ service.Client, p service.Project) error {
				_, err := svc.DeleteProject(ctx, p.ID)
				return err
			},
			write: func(svc *service.Service, c service.Client, _ service.Project) error {
				_, err := svc.DeleteClient(ctx, c.ID)
				return err
			},
		},
		{name: "CreateProject", write: func(svc *service.Service, c service.Client, _ service.Project) error {
			_, err := svc.CreateProject(ctx, service.NewProject{Name: "Portal", ClientID: c.ID})
			return err
		}},
		{name: "UpdateProject", write: func(svc *service.Service, _ service.Client, p service.Project) error {
			name := "Site Two"
			_, _, err := svc.UpdateProject(ctx, p.ID, service.ProjectChanges{Name: &name})
			return err
		}},
		{name: "ArchiveProject", write: func(svc *service.Service, _ service.Client, p service.Project) error {
			_, _, err := svc.ArchiveProject(ctx, p.ID)
			return err
		}},
		{
			name: "RestoreProject",
			prepare: func(svc *service.Service, _ service.Client, p service.Project) error {
				_, _, err := svc.ArchiveProject(ctx, p.ID)
				return err
			},
			write: func(svc *service.Service, _ service.Client, p service.Project) error {
				_, err := svc.RestoreProject(ctx, p.ID)
				return err
			},
		},
		{name: "DeleteProject", write: func(svc *service.Service, _ service.Client, p service.Project) error {
			_, err := svc.DeleteProject(ctx, p.ID)
			return err
		}},
	}
	for _, w := range writes {
		t.Run(w.name, func(t *testing.T) {
			svc, err := service.Open(filepath.Join(t.TempDir(), "cronos.db"))
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer svc.Close()
			c, err := svc.CreateClient(ctx, service.NewClient{Name: "Acme", Currency: "USD"})
			if err != nil {
				t.Fatalf("CreateClient: %v", err)
			}
			p, err := svc.CreateProject(ctx, service.NewProject{Name: "Site", ClientID: c.ID})
			if err != nil {
				t.Fatalf("CreateProject: %v", err)
			}
			if w.prepare != nil {
				if err := w.prepare(svc, c, p); err != nil {
					t.Fatalf("prepare: %v", err)
				}
			}

			if err := w.write(svc, c, p); err != nil {
				t.Fatalf("%s: %v", w.name, err)
			}

			if changed, err := svc.DataChanged(ctx); err != nil || changed {
				t.Errorf("DataChanged after %s through the service = %v, %v; want false, nil", w.name, changed, err)
			}
		})
	}
}

func TestDataChangedReportsWritesElsewhereBeforeTheServicesOwn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cronos.db")
	ctx := context.Background()

	svc, err := service.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer svc.Close()
	other, err := service.Open(path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer other.Close()

	if _, err := other.CreateClient(ctx, service.NewClient{Name: "Acme Corp", Currency: "USD"}); err != nil {
		t.Fatalf("CreateClient elsewhere: %v", err)
	}
	if _, err := svc.CreateClient(ctx, service.NewClient{Name: "Initech", Currency: "USD"}); err != nil {
		t.Fatalf("CreateClient: %v", err)
	}

	if changed, err := svc.DataChanged(ctx); err != nil || !changed {
		t.Fatalf("DataChanged after a write elsewhere, then one of its own = %v, %v; want true, nil", changed, err)
	}
}
