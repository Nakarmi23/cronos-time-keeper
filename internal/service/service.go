// Package service is the domain service shared by the CLI and the TUI. It
// owns every business rule and the SQLite database that backs them.
package service

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Service is the domain service. Create one with Open and release it with
// Close.
type Service struct {
	db *sql.DB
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
func Open(path string) (*Service, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}

	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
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

	return &Service{db: db}, nil
}

// Close releases the database.
func (s *Service) Close() error {
	return s.db.Close()
}
