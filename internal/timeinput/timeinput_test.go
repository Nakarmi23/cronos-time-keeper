package timeinput_test

import (
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/timeinput"
)

var now = time.Date(2026, 10, 24, 14, 0, 0, 0, time.Local)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.Local) }

func TestTimeOfDay(t *testing.T) {
	for in, want := range map[string]time.Time{
		"09:15":    time.Date(2026, 10, 24, 9, 15, 0, 0, time.Local),
		"9:05:30":  time.Date(2026, 10, 24, 9, 5, 30, 0, time.Local),
		" 23:59 ":  time.Date(2026, 10, 24, 23, 59, 0, 0, time.Local),
		"00:00:00": day(2026, 10, 24),
	} {
		if got, err := timeinput.TimeOfDay(in, now); err != nil || !got.Equal(want) {
			t.Errorf("TimeOfDay(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "9", "9am", "24:00", "12:60", "12:00:60", "1:2:3:4", "-1:00", "+1:00", "123:00"} {
		if _, err := timeinput.TimeOfDay(in, now); err == nil {
			t.Errorf("TimeOfDay(%q) accepted, want an error", in)
		}
	}
}

func TestDate(t *testing.T) {
	for _, tt := range []struct {
		in, layout string
		want       time.Time
	}{
		{"today", "02/01/2006", day(2026, 10, 24)},
		{"Yesterday", "02/01/2006", day(2026, 10, 23)},
		{"2026-10-01", "02/01/2006", day(2026, 10, 1)},
		{"01/10/2026", "02/01/2006", day(2026, 10, 1)},
		{"10/01/2026", "01/02/2006", day(2026, 10, 1)},
	} {
		if got, err := timeinput.Date(tt.in, tt.layout, now); err != nil || !got.Equal(tt.want) {
			t.Errorf("Date(%q, %q) = %v, %v; want %v", tt.in, tt.layout, got, err, tt.want)
		}
	}
	for _, in := range []string{"", "tomorrow", "2026-13-01", "24/10/2026x", "10/24/2026", "Oct 24"} {
		if _, err := timeinput.Date(in, "02/01/2006", now); err == nil {
			t.Errorf("Date(%q) accepted, want an error", in)
		}
	}
}

func TestDuration(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"1h30m":   90 * time.Minute,
		"90m":     90 * time.Minute,
		"2h":      2 * time.Hour,
		"45s":     45 * time.Second,
		"1h0m30s": time.Hour + 30*time.Second,
		"1:30":    90 * time.Minute,
		"0:45:10": 45*time.Minute + 10*time.Second,
		" 10:00 ": 10 * time.Hour,
	} {
		if got, err := timeinput.Duration(in); err != nil || got != want {
			t.Errorf("Duration(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "1.5h", "90", "-1h", "1h-30m", "1:60", "h", "1m1h", "1:30:60", "1d"} {
		if _, err := timeinput.Duration(in); err == nil {
			t.Errorf("Duration(%q) accepted, want an error", in)
		}
	}
}

func TestEnd(t *testing.T) {
	start := time.Date(2026, 10, 23, 23, 0, 0, 0, time.Local)
	for in, want := range map[string]time.Time{
		"23:30":  time.Date(2026, 10, 23, 23, 30, 0, 0, time.Local),
		"+1h30m": time.Date(2026, 10, 24, 0, 30, 0, 0, time.Local),
		"+0:15":  time.Date(2026, 10, 23, 23, 15, 0, 0, time.Local),
	} {
		if got, err := timeinput.End(in, start); err != nil || !got.Equal(want) {
			t.Errorf("End(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"+", "+soon", "1h"} {
		if _, err := timeinput.End(in, start); err == nil {
			t.Errorf("End(%q) accepted, want an error", in)
		}
	}
}

func TestWeekStart(t *testing.T) {
	for wd, want := range map[time.Weekday]time.Time{
		time.Monday:   day(2026, 10, 19),
		time.Saturday: day(2026, 10, 24),
		time.Sunday:   day(2026, 10, 18),
	} {
		if got := timeinput.WeekStart(now, wd); !got.Equal(want) {
			t.Errorf("WeekStart(%v) = %v, want %v", wd, got, want)
		}
	}
}
