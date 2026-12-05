// Package testdb gives tests a database that is already migrated. Each
// test gets a copy of one template, written as a single file, instead of
// running every migration: each migration's transaction creates, syncs and
// deletes a journal file, which is slow on Windows. It is for tests only.
package testdb

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

var (
	once     sync.Once
	template []byte
	buildErr error
)

// Path is a new database file in a temp dir of t's, migrated as
// service.Open would leave it, for t to open.
func Path(t testing.TB) string {
	t.Helper()
	once.Do(func() { template, buildErr = build() })
	if buildErr != nil {
		t.Fatalf("build template database: %v", buildErr)
	}
	path := filepath.Join(t.TempDir(), "cronos.db")
	if err := os.WriteFile(path, template, 0o644); err != nil {
		t.Fatalf("copy template database: %v", err)
	}
	return path
}

// build migrates a new database and returns its file's contents.
func build() ([]byte, error) {
	dir, err := os.MkdirTemp("", "cronos-testdb-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	path := filepath.Join(dir, "cronos.db")
	svc, err := service.Open(path)
	if err != nil {
		return nil, err
	}
	if err := svc.Close(); err != nil {
		return nil, fmt.Errorf("close: %w", err)
	}
	return os.ReadFile(path)
}
