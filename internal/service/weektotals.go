package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/timeinput"
)

// WeekTotal is the time tracked this Week by some group of Entries.
type WeekTotal struct {
	// Ended is the time of the group's Entries that have ended.
	Ended time.Duration
	// TimerStart is the start of the running Timer when it is one of the
	// group's Entries, or nil.
	TimerStart *time.Time
}

// Running reports whether the running Timer counts in the total, so it
// grows by the second.
func (w WeekTotal) Running() bool { return w.TimerStart != nil }

// Duration is the total by now, with the running Timer counted up to now,
// as Entry.Duration counts it.
func (w WeekTotal) Duration(now time.Time) time.Duration {
	if w.TimerStart == nil {
		return w.Ended
	}
	return w.Ended + now.Sub(*w.TimerStart)
}

func (w *WeekTotal) add(start time.Time, end *time.Time) {
	if end == nil {
		w.TimerStart = &start
		return
	}
	w.Ended += end.Sub(start)
}

// WeekTotals is the time tracked this Week, for each Client and Project
// and for the rows pinned above them. A missing Client or Project has
// tracked none.
type WeekTotals struct {
	// Clients is each Client's time, on any of its Projects, archived ones
	// included.
	Clients map[int64]WeekTotal
	// Projects is each Project's time, archived or not.
	Projects map[int64]WeekTotal
	// Personal is the time on Personal Projects.
	Personal WeekTotal
	// NoProject is the time on Entries with no Project.
	NoProject WeekTotal
	// All is the time on every Entry.
	All WeekTotal
}

// WeekTotals counts the time tracked this Week, the seven days from the
// weekStart day that contain today. An Entry counts, in full, in the Week
// it started. The totals stay those of that Week: once it ends, call again
// for the next.
func (s *Service) WeekTotals(ctx context.Context, weekStart time.Weekday) (WeekTotals, error) {
	totals, err := s.weekTotals(ctx, weekStart)
	if err != nil {
		return WeekTotals{}, fmt.Errorf("count week totals: %w", err)
	}
	return totals, nil
}

func (s *Service) weekTotals(ctx context.Context, weekStart time.Weekday) (WeekTotals, error) {
	from := timeinput.WeekStart(s.now(), weekStart)
	to := from.AddDate(0, 0, 7)
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.project_id, p.client_id, e.started_at, e.ended_at
		FROM entries e LEFT JOIN projects p ON p.id = e.project_id
		WHERE e.started_at >= ? AND e.started_at < ?`,
		formatTime(from), formatTime(to))
	if err != nil {
		return WeekTotals{}, err
	}
	defer rows.Close()

	totals := WeekTotals{Clients: map[int64]WeekTotal{}, Projects: map[int64]WeekTotal{}}
	addTo := func(m map[int64]WeekTotal, id int64, start time.Time, end *time.Time) {
		w := m[id]
		w.add(start, end)
		m[id] = w
	}
	for rows.Next() {
		var (
			projectID, clientID sql.NullInt64
			startText           string
			endText             sql.NullString
		)
		if err := rows.Scan(&projectID, &clientID, &startText, &endText); err != nil {
			return WeekTotals{}, err
		}
		start, err := parseTime(startText)
		if err != nil {
			return WeekTotals{}, err
		}
		var end *time.Time
		if endText.Valid {
			t, err := parseTime(endText.String)
			if err != nil {
				return WeekTotals{}, err
			}
			end = &t
		}

		totals.All.add(start, end)
		switch {
		case !projectID.Valid:
			totals.NoProject.add(start, end)
		case !clientID.Valid:
			totals.Personal.add(start, end)
			addTo(totals.Projects, projectID.Int64, start, end)
		default:
			addTo(totals.Clients, clientID.Int64, start, end)
			addTo(totals.Projects, projectID.Int64, start, end)
		}
	}
	return totals, rows.Err()
}
