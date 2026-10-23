package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// ArchiveClient archives the Client with the given ID together with its
// active Projects, which are marked as archived with it. It returns the
// Client and how many Projects were archived with it. Archiving an archived
// Client changes nothing.
func (s *Service) ArchiveClient(ctx context.Context, id int64) (Client, int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Client{}, 0, fmt.Errorf("archive client: %w", err)
	}
	defer tx.Rollback()

	c, err := clientByID(ctx, tx, id)
	if err != nil || c.Archived() {
		return c, 0, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	c.ArchivedAt, c.UpdatedAt = &now, now

	if _, err := tx.ExecContext(ctx, `UPDATE clients SET archived_at = ?, updated_at = ? WHERE id = ?`,
		formatTime(now), formatTime(now), c.ID); err != nil {
		return Client{}, 0, fmt.Errorf("archive client: %w", err)
	}
	n, err := execCount(ctx, tx, `UPDATE projects SET archived_at = ?, archived_with_client = 1, updated_at = ?
		WHERE client_id = ? AND archived_at IS NULL`, formatTime(now), formatTime(now), c.ID)
	if err != nil {
		return Client{}, 0, fmt.Errorf("archive client: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Client{}, 0, fmt.Errorf("archive client: %w", err)
	}
	return c, n, nil
}

// RestoreClient restores the archived Client with the given ID and the
// Projects archived with it. Projects archived on their own stay archived.
// It returns the Client and how many Projects were restored with it.
// Restoring an active Client changes nothing.
func (s *Service) RestoreClient(ctx context.Context, id int64) (Client, int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Client{}, 0, fmt.Errorf("restore client: %w", err)
	}
	defer tx.Rollback()

	c, err := clientByID(ctx, tx, id)
	if err != nil || !c.Archived() {
		return c, 0, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	c.ArchivedAt, c.UpdatedAt = nil, now

	if _, err := tx.ExecContext(ctx, `UPDATE clients SET archived_at = NULL, updated_at = ? WHERE id = ?`,
		formatTime(now), c.ID); err != nil {
		return Client{}, 0, fmt.Errorf("restore client: %w", err)
	}
	n, err := execCount(ctx, tx, `UPDATE projects SET archived_at = NULL, archived_with_client = 0, updated_at = ?
		WHERE client_id = ? AND archived_with_client = 1`, formatTime(now), c.ID)
	if err != nil {
		return Client{}, 0, fmt.Errorf("restore client: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Client{}, 0, fmt.Errorf("restore client: %w", err)
	}
	return c, n, nil
}

// ArchiveProject archives the Project with the given ID on its own, so
// restoring its Client later leaves it archived. Archiving an archived
// Project changes nothing.
func (s *Service) ArchiveProject(ctx context.Context, id int64) (Project, error) {
	p, err := projectByID(ctx, s.db, id)
	if err != nil || p.Archived() {
		return p, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	p.ArchivedAt, p.UpdatedAt = &now, now

	if _, err := s.db.ExecContext(ctx, `UPDATE projects SET archived_at = ?, updated_at = ? WHERE id = ?`,
		formatTime(now), formatTime(now), p.ID); err != nil {
		return Project{}, fmt.Errorf("archive project: %w", err)
	}
	return p, nil
}

// RestoreProject restores the archived Project with the given ID. A Project
// whose Client is archived cannot be restored until the Client is. Restoring
// an active Project changes nothing.
func (s *Service) RestoreProject(ctx context.Context, id int64) (Project, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, fmt.Errorf("restore project: %w", err)
	}
	defer tx.Rollback()

	p, err := projectByID(ctx, tx, id)
	if err != nil || !p.Archived() {
		return p, err
	}
	if p.Client != nil && p.Client.Archived() {
		return Project{}, fmt.Errorf("%w: project %q belongs to archived client %q; restore the client first",
			ErrArchived, p.Name, p.Client.Name)
	}
	now := time.Now().UTC().Truncate(time.Second)
	p.ArchivedAt, p.ArchivedWithClient, p.UpdatedAt = nil, false, now

	if _, err := tx.ExecContext(ctx, `UPDATE projects SET archived_at = NULL, archived_with_client = 0, updated_at = ? WHERE id = ?`,
		formatTime(now), p.ID); err != nil {
		return Project{}, fmt.Errorf("restore project: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Project{}, fmt.Errorf("restore project: %w", err)
	}
	return p, nil
}

// execCount runs a statement and returns how many rows it changed.
func execCount(ctx context.Context, tx *sql.Tx, query string, args ...any) (int, error) {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
