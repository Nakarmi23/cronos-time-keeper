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
	"time"

	_ "modernc.org/sqlite"
)

// Service is the domain service. Create one with Open and release it with
// Close.
type Service struct {
	db *sql.DB
	// now reads the current time; see WithClock.
	now func() time.Time

	// watch is a connection of its own for DataChanged, as SQLite's
	// data_version counts only the commits of other connections.
	watch *sql.Conn
	// mu guards version, the data_version DataChanged last saw, or the
	// one the service's own last write left.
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

// Option configures a Service when it is opened.
type Option func(*Service)

// WithClock makes the Service read the current time from now instead of the
// real clock, so tests can fix it.
func WithClock(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}

// Open opens the database at path, creating its directory and the database
// itself on first use. It uses the real clock unless WithClock is given.
func Open(path string, opts ...Option) (*Service, error) { return open("sqlite", path, opts...) }

// open is Open through the named database/sql driver, so tests can wrap
// SQLite's.
func open(driver, path string, opts ...Option) (*Service, error) {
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

	s := &Service{db: db, now: time.Now}
	for _, opt := range opts {
		opt(s)
	}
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

// timestamp is the current time as the service stores it: UTC, to the
// second.
func (s *Service) timestamp() time.Time {
	return s.now().UTC().Truncate(time.Second)
}

// Close releases the database.
func (s *Service) Close() error {
	s.watch.Close()
	return s.db.Close()
}

// DataChanged reports whether the data has been changed by another
// process, the CLI or another TUI, since it was last asked, or since Open.
// The service's own writes are not reported.
//
// data_version does not count commits, so a commit by another process in
// the instant of one of the service's own goes unreported until the data
// changes again.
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

// commit commits tx, a write of the service's own, so that DataChanged
// does not report it; see ownWrite.
func (s *Service) commit(ctx context.Context, tx *sql.Tx) error {
	return s.ownWrite(ctx, tx.Commit)
}

// exec runs a write of the service's own outside a transaction, so that
// DataChanged does not report it; see ownWrite.
func (s *Service) exec(ctx context.Context, query string, args ...any) (res sql.Result, err error) {
	err = s.ownWrite(ctx, func() error {
		res, err = s.db.ExecContext(ctx, query, args...)
		return err
	})
	return res, err
}

// ownWrite runs write, which commits a write of the service's own, and
// records the data_version it leaves, so DataChanged does not report it.
// It records nothing if the data changed elsewhere since DataChanged last
// looked, which is left for DataChanged to report, or if a version cannot
// be read, which costs a needless reload rather than a missed one.
func (s *Service) ownWrite(ctx context.Context, write func() error) error {
	before, beforeErr := s.dataVersion(ctx)
	if err := write(); err != nil {
		return err
	}
	after, afterErr := s.dataVersion(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if beforeErr == nil && afterErr == nil && before == s.version {
		s.version = after
	}
	return nil
}
