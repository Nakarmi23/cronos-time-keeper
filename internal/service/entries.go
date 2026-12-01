package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Entry is one stretch of time spent on work. An Entry with no End is the
// Timer.
type Entry struct {
	ID          int64
	Description string   // "" when there is none
	Project     *Project // nil for an Entry with no Project
	Start       time.Time
	End         *time.Time // nil while the Entry is the running Timer
	// Billable, Rate and Currency are the Rate Snapshot, taken from the
	// Project when the Entry was created. Rate is nil when the Project was
	// not billable yet, and Currency is "" for an Entry with no Project.
	Billable  bool
	Rate      *Money
	Currency  string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Running reports whether the Entry is the Timer, still running.
func (e Entry) Running() bool { return e.End == nil }

// Duration is how long the Entry lasted, or for the Timer how long it has
// run by now.
func (e Entry) Duration(now time.Time) time.Duration {
	end := now
	if e.End != nil {
		end = *e.End
	}
	return end.Sub(e.Start)
}

// NewTimer is the input for StartTimer.
type NewTimer struct {
	ProjectID   int64 // 0 for an Entry with no Project
	Description string
	Billable    *bool      // nil for the Project's; never true with no Project
	Start       *time.Time // nil for now
}

// Started is what StartTimer did: the Timer it started, and the one it
// ended to do so, if one was running.
type Started struct {
	Timer Entry
	Ended *Entry
}

// StartTimer starts the Timer, taking a Rate Snapshot from its Project. If a
// Timer is already running it switches: the running one ends at the new
// start. A start in the future, or one before the running Timer's start,
// is refused, as is an archived Project or one whose Client is archived,
// and Billable with no Project. Overlaps with other Entries are allowed, with a warning.
func (s *Service) StartTimer(ctx context.Context, in NewTimer) (Started, []Warning, error) {
	if in.ProjectID == 0 {
		if err := checkNoProjectBillable(in.Billable); err != nil {
			return Started{}, nil, err
		}
	}
	now := s.timestamp()
	start := now
	if in.Start != nil {
		start = in.Start.UTC().Truncate(time.Second)
		if start.After(now) {
			return Started{}, nil, fmt.Errorf("%w: a Timer can't start in the future", ErrInvalidTime)
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Started{}, nil, fmt.Errorf("start timer: %w", err)
	}
	defer tx.Rollback()

	// Ending the running Timer first takes the write lock before anything
	// is read, so two processes starting at once take turns.
	var endedID int64
	err = tx.QueryRowContext(ctx, `UPDATE entries SET ended_at = ?, updated_at = ?
		WHERE ended_at IS NULL AND started_at <= ? RETURNING id`,
		formatTime(start), formatTime(now), formatTime(start)).Scan(&endedID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Started{}, nil, fmt.Errorf("start timer: %w", err)
	}
	if running, err := timer(ctx, tx); err != nil {
		return Started{}, nil, fmt.Errorf("start timer: %w", err)
	} else if running != nil {
		return Started{}, nil, fmt.Errorf("%w: the running Timer started at %s, after %s, so it can't end there",
			ErrInvalidTime, running.Start.Local().Format(time.DateTime), start.Local().Format(time.DateTime))
	}

	e := Entry{Description: strings.TrimSpace(in.Description), Start: start, CreatedAt: now, UpdatedAt: now}
	if in.ProjectID != 0 {
		p, err := activeProjectByID(ctx, tx, in.ProjectID)
		if err != nil {
			return Started{}, nil, err
		}
		e.takeSnapshot(p, in.Billable)
	}
	if e.ID, err = insertEntry(ctx, tx, e); err != nil {
		return Started{}, nil, fmt.Errorf("start timer: %w", err)
	}
	warnings, err := overlaps(ctx, tx, e)
	if err != nil {
		return Started{}, nil, fmt.Errorf("start timer: %w", err)
	}

	started := Started{Timer: e}
	if endedID != 0 {
		ended, err := entryByID(ctx, tx, endedID)
		if err != nil {
			return Started{}, nil, fmt.Errorf("start timer: %w", err)
		}
		started.Ended = &ended
	}
	if err := s.commit(ctx, tx); err != nil {
		return Started{}, nil, fmt.Errorf("start timer: %w", err)
	}
	return started, warnings, nil
}

// StopTimer ends the running Timer at end, or now when end is nil, and
// returns it. It fails with ErrNoTimer when no Timer runs, and refuses an
// end in the future or before the Timer's start.
func (s *Service) StopTimer(ctx context.Context, end *time.Time) (Entry, error) {
	now := s.timestamp()
	stop := now
	if end != nil {
		stop = end.UTC().Truncate(time.Second)
		if stop.After(now) {
			return Entry{}, fmt.Errorf("%w: a Timer can't end in the future", ErrInvalidTime)
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Entry{}, fmt.Errorf("stop timer: %w", err)
	}
	defer tx.Rollback()

	e, err := timer(ctx, tx)
	if err != nil {
		return Entry{}, fmt.Errorf("stop timer: %w", err)
	}
	if e == nil {
		return Entry{}, fmt.Errorf("%w to stop", ErrNoTimer)
	}
	if stop.Before(e.Start) {
		return Entry{}, fmt.Errorf("%w: the Timer started at %s, after %s",
			ErrInvalidTime, e.Start.Local().Format(time.DateTime), stop.Local().Format(time.DateTime))
	}
	e.End, e.UpdatedAt = &stop, now
	n, err := execCount(ctx, tx, `UPDATE entries SET ended_at = ?, updated_at = ? WHERE id = ? AND ended_at IS NULL`,
		formatTime(stop), formatTime(now), e.ID)
	if err != nil {
		return Entry{}, fmt.Errorf("stop timer: %w", err)
	}
	if n == 0 {
		return Entry{}, fmt.Errorf("%w to stop", ErrNoTimer)
	}
	if err := s.commit(ctx, tx); err != nil {
		return Entry{}, fmt.Errorf("stop timer: %w", err)
	}
	return *e, nil
}

// Timer returns the running Timer, or nil when none runs.
func (s *Service) Timer(ctx context.Context) (*Entry, error) {
	e, err := timer(ctx, s.db)
	if err != nil {
		return nil, fmt.Errorf("read timer: %w", err)
	}
	return e, nil
}

func timer(ctx context.Context, q queryer) (*Entry, error) {
	rows, err := q.QueryContext(ctx, entrySelect+` WHERE e.ended_at IS NULL`)
	if err != nil {
		return nil, err
	}
	entries, err := scanEntries(rows)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	return &entries[0], nil
}

// timerKeepsRunning is the warning for archiving Projects while the Timer
// runs on one of them, which are those of projectSelect's p that where
// matches with args.
func (s *Service) timerKeepsRunning(ctx context.Context, where string, args ...any) ([]Warning, error) {
	rows, err := s.db.QueryContext(ctx, entrySelect+` WHERE e.ended_at IS NULL AND `+where, args...)
	if err != nil {
		return nil, err
	}
	entries, err := scanEntries(rows)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	return []Warning{{Message: fmt.Sprintf("The Timer on project %q keeps running; stop it when you are done",
		entries[0].Project.Name)}}, nil
}

// takeSnapshot sets the Entry's Project and its Rate Snapshot from p, with
// billable overriding the Project's Billable unless it is nil.
func (e *Entry) takeSnapshot(p Project, billable *bool) {
	e.Project, e.Rate, e.Currency, e.Billable = &p, p.EffectiveRate(), p.Currency, p.Billable
	if billable != nil {
		e.Billable = *billable
	}
}

// checkNoProjectBillable refuses making an Entry with no Project Billable.
func checkNoProjectBillable(billable *bool) error {
	if billable != nil && *billable {
		return fmt.Errorf("%w: an Entry with no Project is never Billable; give it a Project to bill for", ErrNotBillable)
	}
	return nil
}

// activeProjectByID is projectByID for a Project that time is being
// tracked against, which must not be archived, nor its Client.
func activeProjectByID(ctx context.Context, q queryer, id int64) (Project, error) {
	p, err := projectByID(ctx, q, id)
	switch {
	case err != nil:
		return Project{}, err
	case p.Client != nil && p.Client.Archived():
		return Project{}, fmt.Errorf("%w: project %q belongs to archived client %q; restore the client first",
			ErrArchived, p.Name, p.Client.Name)
	case p.Archived():
		return Project{}, fmt.Errorf("%w: project %q is archived; restore it first", ErrArchived, p.Name)
	}
	return p, nil
}

func insertEntry(ctx context.Context, tx *sql.Tx, e Entry) (int64, error) {
	res, err := tx.ExecContext(ctx, `
		INSERT INTO entries (project_id, description, started_at, ended_at, billable, rate, currency, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, e.columns()...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// columns are the Entry's values for entries' columns from project_id to
// updated_at, in order.
func (e Entry) columns() []any {
	var projectID sql.NullInt64
	if e.Project != nil {
		projectID = sql.NullInt64{Int64: e.Project.ID, Valid: true}
	}
	var end sql.NullString
	if e.End != nil {
		end = sql.NullString{String: formatTime(*e.End), Valid: true}
	}
	return []any{projectID, sql.NullString{String: e.Description, Valid: e.Description != ""},
		formatTime(e.Start), end, e.Billable, nullableRate(e.Rate),
		sql.NullString{String: e.Currency, Valid: e.Currency != ""},
		formatTime(e.CreatedAt), formatTime(e.UpdatedAt)}
}

// overlaps warns about each other Entry that shares time with e. A running
// Entry counts as lasting forever, as nothing can start after now.
func overlaps(ctx context.Context, q queryer, e Entry) ([]Warning, error) {
	end := "9999"
	if e.End != nil {
		end = formatTime(*e.End)
	}
	rows, err := q.QueryContext(ctx, entrySelect+` WHERE e.id != ? AND e.started_at < ? AND ifnull(e.ended_at, '9999') > ?
		ORDER BY e.started_at, e.id`, e.ID, end, formatTime(e.Start))
	if err != nil {
		return nil, err
	}
	others, err := scanEntries(rows)
	if err != nil {
		return nil, err
	}
	var warnings []Warning
	for _, o := range others {
		warnings = append(warnings, Warning{Message: "Overlaps " + o.label()})
	}
	return warnings, nil
}

// label names the Entry for messages, as in
// `entry 3 "Fix login bug" on Site, 2026-10-24 09:00–10:30`.
func (e Entry) label() string {
	s := fmt.Sprintf("entry %d", e.ID)
	if e.Description != "" {
		s += fmt.Sprintf(" %q", e.Description)
	}
	if e.Project != nil {
		s += " on " + e.Project.Name
	}
	start := e.Start.Local()
	s += ", " + start.Format("2006-01-02 15:04") + "–"
	if e.End == nil {
		return s + "now (the Timer)"
	}
	end := e.End.Local()
	if y, m, d := end.Date(); y != start.Year() || m != start.Month() || d != start.Day() {
		return s + end.Format("2006-01-02 15:04")
	}
	return s + end.Format("15:04")
}

func entryByID(ctx context.Context, q queryer, id int64) (Entry, error) {
	rows, err := q.QueryContext(ctx, entrySelect+` WHERE e.id = ?`, id)
	if err != nil {
		return Entry{}, fmt.Errorf("find entry: %w", err)
	}
	entries, err := scanEntries(rows)
	if err != nil {
		return Entry{}, fmt.Errorf("find entry: %w", err)
	}
	if len(entries) == 0 {
		return Entry{}, fmt.Errorf("%w: no entry has id %d", ErrNotFound, id)
	}
	return entries[0], nil
}

const entryColumns = `id, description, started_at, ended_at, billable, rate, currency, created_at, updated_at`

// entrySelect reads Entries as e, each with its Project as p and the
// Project's Client as c alongside, whose columns are NULL when there is
// none.
var entrySelect = `SELECT ` + prefixed("e.", entryColumns) + `, ` + prefixed("p.", projectColumns) + `, ` +
	prefixed("c.", clientColumns) + `
	FROM entries e LEFT JOIN projects p ON p.id = e.project_id LEFT JOIN clients c ON c.id = p.client_id`

// scanEntries reads the rows of entrySelect.
func scanEntries(rows *sql.Rows) ([]Entry, error) {
	defer rows.Close()
	var entries []Entry
	for rows.Next() {
		var (
			e                       Entry
			description, currency   sql.NullString
			start, created, updated string
			end                     sql.NullString
			rate                    sql.NullInt64
			project                 projectFields
			client                  clientFields
		)
		dest := []any{&e.ID, &description, &start, &end, &e.Billable, &rate, &currency, &created, &updated}
		dest = append(append(dest, project.dest()...), client.dest()...)
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		e.Description, e.Currency = description.String, currency.String
		var err error
		for _, t := range []struct {
			dst *time.Time
			src string
		}{{&e.Start, start}, {&e.CreatedAt, created}, {&e.UpdatedAt, updated}} {
			if *t.dst, err = parseTime(t.src); err != nil {
				return nil, err
			}
		}
		if end.Valid {
			t, err := parseTime(end.String)
			if err != nil {
				return nil, err
			}
			e.End = &t
		}
		if rate.Valid {
			e.Rate = &Money{Minor: rate.Int64, Currency: e.Currency}
		}
		if e.Project, err = project.project(client); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}
