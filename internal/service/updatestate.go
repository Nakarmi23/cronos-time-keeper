package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// UpdateState is what the Update flow remembers on this machine. It holds
// no domain data: an Update never touches tracked time.
type UpdateState struct {
	// LastChecked is when the TUI last checked for an Update, or the zero
	// time if it never has.
	LastChecked time.Time
	// SkippedVersion is the release the user chose never to be offered,
	// such as "v0.4.0", or "" for none.
	SkippedVersion string
}

// UpdateState reads the Update state, empty until something is recorded.
func (s *Service) UpdateState(ctx context.Context) (UpdateState, error) {
	var checked, skipped sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT last_checked_at, skipped_version FROM update_state WHERE id = 1`).Scan(&checked, &skipped)
	if errors.Is(err, sql.ErrNoRows) {
		return UpdateState{}, nil
	}
	if err != nil {
		return UpdateState{}, fmt.Errorf("read Update state: %w", err)
	}
	st := UpdateState{SkippedVersion: skipped.String}
	if checked.Valid {
		if st.LastChecked, err = parseTime(checked.String); err != nil {
			return UpdateState{}, fmt.Errorf("read Update state: %w", err)
		}
	}
	return st, nil
}

// RecordUpdateCheck records that the TUI checked for an Update at at.
func (s *Service) RecordUpdateCheck(ctx context.Context, at time.Time) error {
	return s.setUpdateState(ctx, "last_checked_at", formatTime(at))
}

// SkipUpdate records version as the release the user chose to skip, in
// place of any skipped before.
func (s *Service) SkipUpdate(ctx context.Context, version string) error {
	return s.setUpdateState(ctx, "skipped_version", version)
}

// setUpdateState sets column, one of update_state's, to value. It is the
// service's own write, so DataChanged doesn't report it.
func (s *Service) setUpdateState(ctx context.Context, column, value string) error {
	_, err := s.exec(ctx, `INSERT INTO update_state (id, `+column+`) VALUES (1, ?)
		ON CONFLICT (id) DO UPDATE SET `+column+` = excluded.`+column, value)
	if err != nil {
		return fmt.Errorf("record Update state: %w", err)
	}
	return nil
}
