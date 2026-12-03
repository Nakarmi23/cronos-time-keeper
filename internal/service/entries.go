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

// Amount is what the Entry is worth by now: its Rate times its Duration,
// in its Currency, or nil when it has no Rate.
func (e Entry) Amount(now time.Time) *Money {
	if e.Rate == nil {
		return nil
	}
	amount := e.Rate.over(max(e.Duration(now), 0))
	return &amount
}

// NewTimer is the input for StartTimer.
type NewTimer struct {
	ProjectID   int64 // 0 for an Entry with no Project
	Description string
	Billable    *bool      // nil for the Project's; never true with no Project
	Start       *time.Time // nil for now
	// EndedDescription, when not nil, replaces the Description of the
	// running Timer this one ends, if one runs.
	EndedDescription *string
}

// Started is what StartTimer did: the Timer it started, and the one it
// ended to do so, if one was running.
type Started struct {
	Timer Entry
	Ended *Entry
}

// StartTimer starts the Timer, taking a Rate Snapshot from its Project. If a
// Timer is already running it switches: the running one ends at the new
// start, and needs a Description, as any Timer does to end: its own, or
// in.EndedDescription, or the switch fails with ErrNoDescription, unless
// the Project is refused anyway. A start
// in the future, or one before the running Timer's start, is refused, as
// is an archived Project or one whose Client is archived, and Billable
// with no Project. Overlaps with other Entries are allowed, with a
// warning.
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
	if err == nil && in.EndedDescription != nil {
		d := strings.TrimSpace(*in.EndedDescription)
		_, err = tx.ExecContext(ctx, `UPDATE entries SET description = ? WHERE id = ?`,
			sql.NullString{String: d, Valid: d != ""}, endedID)
	}
	var ended *Entry
	if err == nil && endedID != 0 {
		var e Entry
		if e, err = entryByID(ctx, tx, endedID); err == nil && e.Description == "" {
			// An archived Project is refused first, as giving the running
			// Timer a Description wouldn't help.
			if in.ProjectID != 0 {
				if _, err := activeProjectByID(ctx, tx, in.ProjectID); err != nil {
					return Started{}, nil, err
				}
			}
			return Started{}, nil, fmt.Errorf("%w: the running Timer has none, so give it one to end it", ErrNoDescription)
		}
		ended = &e
	}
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

	started := Started{Timer: e, Ended: ended}
	if err := s.commit(ctx, tx); err != nil {
		return Started{}, nil, fmt.Errorf("start timer: %w", err)
	}
	return started, warnings, nil
}

// Stop is the input for StopTimer.
type Stop struct {
	End *time.Time // nil for now
	// Description replaces the Timer's when not nil. A Timer needs one to
	// be stopped, so it must be given when the Timer has none.
	Description *string
}

// StopTimer ends the running Timer at in.End, or now, and returns it. It
// fails with ErrNoTimer when no Timer runs, refuses an end in the future
// or before the Timer's start, and fails with ErrNoDescription when the
// Timer would end with no Description.
func (s *Service) StopTimer(ctx context.Context, in Stop) (Entry, error) {
	now := s.timestamp()
	stop := now
	if in.End != nil {
		stop = in.End.UTC().Truncate(time.Second)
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
	if in.Description != nil {
		e.Description = strings.TrimSpace(*in.Description)
	}
	if e.Description == "" {
		return Entry{}, fmt.Errorf("%w: the Timer has none, so give it one to stop it", ErrNoDescription)
	}
	e.End, e.UpdatedAt = &stop, now
	n, err := execCount(ctx, tx, `UPDATE entries SET description = ?, ended_at = ?, updated_at = ?
		WHERE id = ? AND ended_at IS NULL`,
		e.Description, formatTime(stop), formatTime(now), e.ID)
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

// NewEntry is the input for CreateEntry, an Entry logged by hand.
type NewEntry struct {
	ProjectID   int64 // 0 for an Entry with no Project
	Description string
	Billable    *bool // nil for the Project's; never true with no Project
	Start, End  time.Time
}

// CreateEntry adds an Entry that has already ended, taking a Rate Snapshot
// from its Project as StartTimer does. A time in the future, or an end
// before the start, is refused, as is an archived Project or one whose
// Client is archived, and Billable with no Project. Overlaps with other
// Entries are allowed, with a warning naming each.
func (s *Service) CreateEntry(ctx context.Context, in NewEntry) (Entry, []Warning, error) {
	return s.createEntry(ctx, in, true)
}

// CheckCreateEntry is what CreateEntry would warn about, or the error it
// would fail with, without adding anything, so the Entry can be
// confirmed before it is added.
func (s *Service) CheckCreateEntry(ctx context.Context, in NewEntry) ([]Warning, error) {
	_, warnings, err := s.createEntry(ctx, in, false)
	return warnings, err
}

// createEntry is CreateEntry, which only keeps the Entry if commit is set;
// otherwise it is rolled back.
func (s *Service) createEntry(ctx context.Context, in NewEntry, commit bool) (Entry, []Warning, error) {
	if in.ProjectID == 0 {
		if err := checkNoProjectBillable(in.Billable); err != nil {
			return Entry{}, nil, err
		}
	}
	now := s.timestamp()
	end := in.End.UTC().Truncate(time.Second)
	e := Entry{Description: strings.TrimSpace(in.Description), Start: in.Start.UTC().Truncate(time.Second), End: &end,
		CreatedAt: now, UpdatedAt: now}
	if err := e.checkTimes(now); err != nil {
		return Entry{}, nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Entry{}, nil, fmt.Errorf("add entry: %w", err)
	}
	defer tx.Rollback()
	if in.ProjectID != 0 {
		p, err := activeProjectByID(ctx, tx, in.ProjectID)
		if err != nil {
			return Entry{}, nil, err
		}
		e.takeSnapshot(p, in.Billable)
	}
	if e.ID, err = insertEntry(ctx, tx, e); err != nil {
		return Entry{}, nil, fmt.Errorf("add entry: %w", err)
	}
	warnings, err := overlaps(ctx, tx, e)
	if err != nil {
		return Entry{}, nil, fmt.Errorf("add entry: %w", err)
	}
	if !commit {
		return e, warnings, nil
	}
	if err := s.commit(ctx, tx); err != nil {
		return Entry{}, nil, fmt.Errorf("add entry: %w", err)
	}
	return e, warnings, nil
}

// TimeError is an ErrInvalidTime about an Entry's start or, when End is
// set, its end, so a form can show it beside that time.
type TimeError struct {
	End    bool
	Reason string
}

func (e *TimeError) Error() string { return fmt.Sprintf("%v: %s", ErrInvalidTime, e.Reason) }

func (e *TimeError) Is(target error) bool { return target == ErrInvalidTime }

// checkTimes refuses an Entry that starts or ends after now, or ends
// before it starts.
func (e Entry) checkTimes(now time.Time) error {
	switch {
	case e.Start.After(now):
		return &TimeError{Reason: "an Entry can't start in the future"}
	case e.End == nil:
		return nil
	case e.End.After(now):
		return &TimeError{End: true, Reason: "an Entry can't end in the future"}
	case e.End.Before(e.Start):
		return &TimeError{End: true, Reason: fmt.Sprintf("the end, %s, is before the start, %s",
			e.End.Local().Format(time.DateTime), e.Start.Local().Format(time.DateTime))}
	}
	return nil
}

// EntryChanges is the input for UpdateEntry. A nil field is left as it is.
type EntryChanges struct {
	Description *string // "" clears it
	ProjectID   *int64  // the Project to move the Entry to; 0 for none
	Billable    *bool
	Start, End  *time.Time
}

// UpdateEntry changes the Entry with the given ID, under CreateEntry's
// rules. Moving it to another Project takes a new Rate Snapshot from that
// Project, Billable included unless the same change sets it; other changes
// keep the Snapshot, and a move that changes the Rate or Currency is
// made with a warning saying so. The running Timer can't be given an end;
// stop it instead.
func (s *Service) UpdateEntry(ctx context.Context, id int64, ch EntryChanges) (Entry, []Warning, error) {
	return s.updateEntry(ctx, id, ch, true)
}

// CheckUpdateEntry is what UpdateEntry would warn about, or the error it
// would fail with, without changing anything, so the change can be
// confirmed before it is made.
func (s *Service) CheckUpdateEntry(ctx context.Context, id int64, ch EntryChanges) ([]Warning, error) {
	_, warnings, err := s.updateEntry(ctx, id, ch, false)
	return warnings, err
}

// updateEntry is UpdateEntry, which only keeps the change if commit is
// set; otherwise it is rolled back.
func (s *Service) updateEntry(ctx context.Context, id int64, ch EntryChanges, commit bool) (Entry, []Warning, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Entry{}, nil, fmt.Errorf("update entry: %w", err)
	}
	defer tx.Rollback()

	e, err := entryByID(ctx, tx, id)
	if err != nil {
		return Entry{}, nil, err
	}
	if ch.End != nil && e.Running() {
		return Entry{}, nil, &TimeError{End: true, Reason: "the running Timer can't be given an end; stop it instead"}
	}
	if ch.Description != nil {
		e.Description = strings.TrimSpace(*ch.Description)
	}
	var warnings []Warning
	if ch.ProjectID != nil && *ch.ProjectID != e.projectID() {
		before := e
		if *ch.ProjectID == 0 {
			e.Project, e.Rate, e.Currency, e.Billable = nil, nil, "", false
		} else {
			p, err := activeProjectByID(ctx, tx, *ch.ProjectID)
			if err != nil {
				return Entry{}, nil, err
			}
			e.takeSnapshot(p, nil)
		}
		if w, ok := rateChange(before, e); ok {
			warnings = append(warnings, w)
		}
	}
	if ch.Billable != nil {
		if e.Project == nil {
			if err := checkNoProjectBillable(ch.Billable); err != nil {
				return Entry{}, nil, err
			}
		}
		e.Billable = *ch.Billable
	}
	if ch.Start != nil {
		e.Start = ch.Start.UTC().Truncate(time.Second)
	}
	if ch.End != nil {
		end := ch.End.UTC().Truncate(time.Second)
		e.End = &end
	}
	now := s.timestamp()
	if err := e.checkTimes(now); err != nil {
		return Entry{}, nil, err
	}
	e.UpdatedAt = now

	if _, err := tx.ExecContext(ctx, `UPDATE entries SET project_id = ?, description = ?, started_at = ?, ended_at = ?,
			billable = ?, rate = ?, currency = ?, created_at = ?, updated_at = ?
		WHERE id = ?`, append(e.columns(), e.ID)...); err != nil {
		return Entry{}, nil, fmt.Errorf("update entry: %w", err)
	}
	overlapping, err := overlaps(ctx, tx, e)
	if err != nil {
		return Entry{}, nil, fmt.Errorf("update entry: %w", err)
	}
	warnings = append(warnings, overlapping...)
	if !commit {
		return e, warnings, nil
	}
	if err := s.commit(ctx, tx); err != nil {
		return Entry{}, nil, fmt.Errorf("update entry: %w", err)
	}
	return e, warnings, nil
}

// rateChange is the warning for moving an Entry from before's Project to
// after's when that changes its Rate or Currency.
func rateChange(before, after Entry) (Warning, bool) {
	if before.Currency == after.Currency && (before.Rate == nil) == (after.Rate == nil) &&
		(before.Rate == nil || before.Rate.Minor == after.Rate.Minor) {
		return Warning{}, false
	}
	to := "No Project"
	if after.Project != nil {
		to = fmt.Sprintf("%q", after.Project.Name)
	}
	return Warning{Message: fmt.Sprintf("Moving it to %s changes its Rate from %s to %s",
		to, before.rateLabel(), after.rateLabel())}, true
}

// rateLabel is the Entry's Rate with its Currency, as in "60.00 USD", or
// "no Rate", in its Currency if it has one.
func (e Entry) rateLabel() string {
	switch {
	case e.Rate != nil:
		return e.Rate.String() + " " + e.Currency
	case e.Currency != "":
		return "no Rate in " + e.Currency
	}
	return "no Rate"
}

// projectID is the ID of the Entry's Project, or 0 when it has none.
func (e Entry) projectID() int64 {
	if e.Project == nil {
		return 0
	}
	return e.Project.ID
}

// DeleteEntry permanently removes the Entry with the given ID, the running
// Timer included, and returns it.
func (s *Service) DeleteEntry(ctx context.Context, id int64) (Entry, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Entry{}, fmt.Errorf("delete entry: %w", err)
	}
	defer tx.Rollback()

	e, err := entryByID(ctx, tx, id)
	if err != nil {
		return Entry{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM entries WHERE id = ?`, e.ID); err != nil {
		return Entry{}, fmt.Errorf("delete entry: %w", err)
	}
	if err := s.commit(ctx, tx); err != nil {
		return Entry{}, fmt.Errorf("delete entry: %w", err)
	}
	return e, nil
}

// Entry reads the Entry with the given ID.
func (s *Service) Entry(ctx context.Context, id int64) (Entry, error) {
	return entryByID(ctx, s.db, id)
}

// EntryFilter narrows ListEntries. Its narrowings combine, and the zero
// filter keeps every Entry.
type EntryFilter struct {
	ClientID  int64 // only Entries on this Client's Projects
	ProjectID int64 // only Entries on this Project
	Personal  bool  // only Entries on Personal Projects, not those with no Project
	NoProject bool  // only Entries with no Project
	// From and To keep the Entries that start in [From, To), when not
	// zero. An Entry belongs to the time it starts, so one that runs past
	// midnight belongs to the day it started.
	From, To time.Time
}

// ListEntries returns the Entries that pass the filter, newest first.
func (s *Service) ListEntries(ctx context.Context, f EntryFilter) ([]Entry, error) {
	var where []string
	var args []any
	add := func(cond string, arg ...any) { where, args = append(where, cond), append(args, arg...) }
	if f.ClientID != 0 {
		add(`p.client_id = ?`, f.ClientID)
	}
	if f.ProjectID != 0 {
		add(`e.project_id = ?`, f.ProjectID)
	}
	if f.Personal {
		add(`e.project_id IS NOT NULL AND p.client_id IS NULL`)
	}
	if f.NoProject {
		add(`e.project_id IS NULL`)
	}
	if !f.From.IsZero() {
		add(`e.started_at >= ?`, formatTime(f.From))
	}
	if !f.To.IsZero() {
		add(`e.started_at < ?`, formatTime(f.To))
	}
	query := entrySelect
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, ` AND `)
	}
	rows, err := s.db.QueryContext(ctx, query+` ORDER BY e.started_at DESC, e.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list entries: %w", err)
	}
	entries, err := scanEntries(rows)
	if err != nil {
		return nil, fmt.Errorf("list entries: %w", err)
	}
	return entries, nil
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
		w := Warning{Overlaps: &o}
		w.Message = w.Text("2006-01-02", "15:04", "15:04:05")
		warnings = append(warnings, w)
	}
	return warnings, nil
}

// label names the Entry for messages, as in
// `entry 3 "Fix login bug" on Site, 2026-10-24 09:00–10:30`, dated in
// dateLayout and with its times in minuteLayout, or in secondLayout, as
// in 09:00:00–10:00:30, when either time has seconds, so an overlap of
// seconds shows.
func (e Entry) label(dateLayout, minuteLayout, secondLayout string) string {
	s := fmt.Sprintf("entry %d", e.ID)
	if e.Description != "" {
		s += fmt.Sprintf(" %q", e.Description)
	}
	if e.Project != nil {
		s += " on " + e.Project.Name
	}
	start := e.Start.Local()
	clock := minuteLayout
	if start.Second() != 0 || (e.End != nil && e.End.Second() != 0) {
		clock = secondLayout
	}
	s += ", " + start.Format(dateLayout+" "+clock) + "–"
	if e.End == nil {
		return s + "now (the Timer)"
	}
	end := e.End.Local()
	if y, m, d := end.Date(); y != start.Year() || m != start.Month() || d != start.Day() {
		return s + end.Format(dateLayout+" "+clock)
	}
	return s + end.Format(clock)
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
