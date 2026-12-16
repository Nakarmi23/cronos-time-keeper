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
	// LastOpenedVersion is the version the TUI was last opened as, whose
	// Release Notes and earlier ones have been seen, or "" if none is
	// recorded yet.
	LastOpenedVersion string
	// ReleaseNotesVersion is the version an Update installed and saved
	// ReleaseNotes for, as Markdown, or "" for none saved.
	ReleaseNotesVersion, ReleaseNotes string
}

// UpdateState reads the Update state, empty until something is recorded.
func (s *Service) UpdateState(ctx context.Context) (UpdateState, error) {
	var checked, skipped, opened, notesVersion, notes sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT last_checked_at, skipped_version, last_opened_version, release_notes_version, release_notes
		FROM update_state WHERE id = 1`).Scan(&checked, &skipped, &opened, &notesVersion, &notes)
	if errors.Is(err, sql.ErrNoRows) {
		return UpdateState{}, nil
	}
	if err != nil {
		return UpdateState{}, fmt.Errorf("read Update state: %w", err)
	}
	st := UpdateState{
		SkippedVersion:      skipped.String,
		LastOpenedVersion:   opened.String,
		ReleaseNotesVersion: notesVersion.String,
		ReleaseNotes:        notes.String,
	}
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

// RecordVersionOpened records version as the one the TUI was last opened
// as, its Release Notes seen, and clears any Release Notes saved.
func (s *Service) RecordVersionOpened(ctx context.Context, version string) error {
	_, err := s.exec(ctx, `INSERT INTO update_state (id, last_opened_version) VALUES (1, ?)
		ON CONFLICT (id) DO UPDATE SET last_opened_version = excluded.last_opened_version,
			release_notes_version = NULL, release_notes = NULL`, version)
	if err != nil {
		return fmt.Errorf("record Update state: %w", err)
	}
	return nil
}

// SaveReleaseNotes saves notes, in Markdown, as the Release Notes to show
// when version is first opened, in place of any saved before.
func (s *Service) SaveReleaseNotes(ctx context.Context, version, notes string) error {
	_, err := s.exec(ctx, `INSERT INTO update_state (id, release_notes_version, release_notes) VALUES (1, ?, ?)
		ON CONFLICT (id) DO UPDATE SET release_notes_version = excluded.release_notes_version,
			release_notes = excluded.release_notes`, version, notes)
	if err != nil {
		return fmt.Errorf("record Update state: %w", err)
	}
	return nil
}

// HasData reports whether the database holds any Clients, Projects or
// Entries, as one in use does, rather than being freshly made.
func (s *Service) HasData(ctx context.Context) (bool, error) {
	var has bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM clients)
		OR EXISTS (SELECT 1 FROM projects) OR EXISTS (SELECT 1 FROM entries)`).Scan(&has)
	if err != nil {
		return false, fmt.Errorf("check for data: %w", err)
	}
	return has, nil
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
