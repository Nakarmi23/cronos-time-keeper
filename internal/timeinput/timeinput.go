// Package timeinput parses the dates, times and durations people type, in
// the CLI and in the TUI's forms, into times in local time. It only reads
// what was typed; whether a time is allowed, such as one in the future, is
// for the service to decide.
package timeinput

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// meridiem is the am/pm suffix of a time on the 12-hour clock: an optional
// space, then am or pm, ignoring case and with optional dots.
var meridiem = regexp.MustCompile(`(?i) ?([ap])\.?m\.?$`)

// TimeOfDay parses a time typed on the 24-hour clock, as HH:MM or
// HH:MM:SS, or on the 12-hour clock, as H[:MM[:SS]] then am or pm, as that
// time on day's date, in local time. 12am is midnight and 12pm is noon.
func TimeOfDay(s string, day time.Time) (time.Time, error) {
	invalid := fmt.Errorf("%q is not a time; use HH:MM or 9:15 PM, e.g. 09:15 or 9:15am", s)
	clock := strings.TrimSpace(s)
	m := meridiem.FindStringSubmatchIndex(clock)
	twelveHour := m != nil
	minParts, maxHour, pm := 2, 23, false
	if twelveHour {
		pm = strings.EqualFold(clock[m[2]:m[3]], "p")
		clock = clock[:m[0]]
		minParts, maxHour = 1, 12
	}
	parts := strings.Split(clock, ":")
	if len(parts) < minParts || len(parts) > 3 {
		return time.Time{}, invalid
	}
	var hms [3]int
	limits := [3]int{maxHour, 59, 59}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || !digits(p) || len(p) > 2 || n > limits[i] {
			return time.Time{}, invalid
		}
		hms[i] = n
	}
	if twelveHour {
		if hms[0] == 0 {
			return time.Time{}, invalid
		}
		hms[0] %= 12
		if pm {
			hms[0] += 12
		}
	}
	day = day.Local()
	return time.Date(day.Year(), day.Month(), day.Day(), hms[0], hms[1], hms[2], 0, time.Local), nil
}

// isoLayout is the layout of an ISO date, which is always accepted.
const isoLayout = "2006-01-02"

// Date parses a date typed in layout (date_format's), as ISO, or as today
// or yesterday relative to now, ignoring case. It is the start of that day,
// in local time.
func Date(s, layout string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(s)
	now = now.Local()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	switch strings.ToLower(s) {
	case "today":
		return today, nil
	case "yesterday":
		return today.AddDate(0, 0, -1), nil
	}
	for _, l := range []string{layout, isoLayout} {
		if d, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return d, nil
		}
	}
	example := today.Format(layout)
	if layout != isoLayout {
		example += " or " + today.Format(isoLayout)
	}
	return time.Time{}, fmt.Errorf("%q is not a date; use today, yesterday or a date like %s", s, example)
}

var unitDuration = regexp.MustCompile(`^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s)?$`)

// Duration parses a length of time typed with units, as 1h30m, 90m or
// 45s, or on a clock, as 1:30 or 1:30:15.
func Duration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	invalid := fmt.Errorf("%q is not a duration; use e.g. 1h30m, 90m or 1:30", s)
	units := [3]time.Duration{time.Hour, time.Minute, time.Second}
	var d time.Duration
	if m := unitDuration.FindStringSubmatch(s); m != nil && s != "" {
		for i, n := range m[1:] {
			if n == "" {
				continue
			}
			v, err := strconv.Atoi(n)
			if err != nil {
				return 0, invalid
			}
			d += time.Duration(v) * units[i]
		}
		return d, nil
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, invalid
	}
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || !digits(p) || (i > 0 && (len(p) != 2 || v > 59)) {
			return 0, invalid
		}
		d += time.Duration(v) * units[i]
	}
	return d, nil
}

// End parses an end typed as a time of day, as TimeOfDay reads it, on
// start's date, or as +duration after start, such as +1h30m.
func End(s string, start time.Time) (time.Time, error) {
	if rest, ok := strings.CutPrefix(strings.TrimSpace(s), "+"); ok {
		d, err := Duration(rest)
		if err != nil {
			return time.Time{}, err
		}
		return start.Add(d), nil
	}
	end, err := TimeOfDay(s, start)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w, or +duration such as +1h30m", err)
	}
	return end, nil
}

// WeekStart is the start of the week that now falls in, in local time, for
// weeks that start on first.
func WeekStart(now time.Time, first time.Weekday) time.Time {
	now = now.Local()
	back := (int(now.Weekday()) - int(first) + 7) % 7
	return time.Date(now.Year(), now.Month(), now.Day()-back, 0, 0, 0, 0, time.Local)
}

// digits reports whether s is one or more ASCII digits, with no sign.
func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}
