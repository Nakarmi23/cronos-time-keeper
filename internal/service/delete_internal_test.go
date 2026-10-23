package service

import (
	"context"
	"path/filepath"
	"testing"
)

// The tracked-time guard always passes until time entries exist. This test
// pins it as part of DeleteProject's contract; time tracking adds the case
// where it rejects a Project with tracked time.
func TestCheckNoTrackedTimePassesForAProjectWithoutTime(t *testing.T) {
	svc, err := Open(filepath.Join(t.TempDir(), "cronos.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer svc.Close()
	ctx := context.Background()
	p, err := svc.CreateProject(ctx, NewProject{Name: "Blog", Currency: "USD"})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	if err := checkNoTrackedTime(ctx, svc.db, p); err != nil {
		t.Errorf("checkNoTrackedTime = %v, want nil for a project without tracked time", err)
	}
}
