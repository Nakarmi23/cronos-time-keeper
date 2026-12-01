// Package timeinput parses the dates, times and durations people type, in
// the CLI and in the TUI's forms, into times in local time. It only reads
// what was typed; whether a time is allowed, such as one in the future, is
// for the service to decide.
package timeinput

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// TimeOfDay parses a time typed as HH:MM or HH:MM:SS, on a 24-hour clock,
// as that time on day's date, in local time.
func TimeOfDay(s string, day time.Time) (time.Time, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	invalid := fmt.Errorf("%q is not a time; use HH:MM or HH:MM:SS, e.g. 09:15", s)
	if len(parts) < 2 || len(parts) > 3 {
		return time.Time{}, invalid
	}
	var hms [3]int
	limits := [3]int{23, 59, 59}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || len(p) < 1 || len(p) > 2 || n < 0 || n > limits[i] {
			return time.Time{}, invalid
		}
		hms[i] = n
	}
	day = day.Local()
	return time.Date(day.Year(), day.Month(), day.Day(), hms[0], hms[1], hms[2], 0, time.Local), nil
}
