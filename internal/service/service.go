// Package service is the domain service shared by the CLI and the TUI. It
// owns every business rule and the SQLite database that backs them.
package service

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	_ "modernc.org/sqlite"
)

// Service is the domain service. Create one with Open and release it with
// Close.
type Service struct {
	db *sql.DB

	// watch is a connection of its own for DataChanged, as SQLite's
	// data_version counts only the commits of other connections.
	watch *sql.Conn
	// mu guards version, the data_version DataChanged last saw.
	mu      sync.Mutex
	version int64
}

// DefaultPath returns the fixed location of the database,
// ~/.local/share/cronos/cronos.db, on every platform. It is deliberately not
// configurable; tests pass their own path to Open instead.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(home, ".local", "share", "cronos", "cronos.db"), nil
}

// Open opens the database at path, creating its directory and the database
// itself on first use.
func Open(path string) (*Service, error) { return open("sqlite", path) }

// open is Open through the named database/sql driver, so tests can wrap
// SQLite's.
func open(driver, path string) (*Service, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}

	db, err := sql.Open(driver, path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := migrate(db, schemaMigrations); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}

	s := &Service{db: db}
	if s.watch, err = db.Conn(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database: %w", err)
	}
	if s.version, err = s.dataVersion(context.Background()); err != nil {
		s.Close()
		return nil, fmt.Errorf("open database: %w", err)
	}
	return s, nil
}

// Close releases the database.
func (s *Service) Close() error {
	s.watch.Close()
	return s.db.Close()
}

// DataChanged reports whether the data has changed since it was last
// asked, or since Open, by this or any other process.
func (s *Service) DataChanged(ctx context.Context) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := s.dataVersion(ctx)
	if err != nil {
		return false, fmt.Errorf("check for changes: %w", err)
	}
	changed := v != s.version
	s.version = v
	return changed, nil
}

func (s *Service) dataVersion(ctx context.Context) (int64, error) {
	var v int64
	err := s.watch.QueryRowContext(ctx, `PRAGMA data_version`).Scan(&v)
	return v, err
}
