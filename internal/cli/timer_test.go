package cli_test

import (
	"strings"
	"testing"
	"time"
)

// at is 14:00 on Saturday 24 October 2026 plus d, local time: the fixed
// "now" of the Timer and Entry tests.
func at(d time.Duration) time.Time {
	return time.Date(2026, 10, 24, 14, 0, 0, 0, time.Local).Add(d)
}

// mustRunAt is mustRun with the clock fixed at now.
func mustRunAt(t *testing.T, db string, now time.Time, args ...string) result {
	t.Helper()
	r := runCLIAtTime(t, db, now, args...)
	if r.code != 0 {
		t.Fatalf("cronos %s: exit %d, stderr: %s", strings.Join(args, " "), r.code, r.stderr)
	}
	return r
}

// timerFixture is a database with Client Acme (EUR, Default Rate 60) and
// its Project Website.
func timerFixture(t *testing.T) string {
	t.Helper()
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme", "--currency", "EUR", "--rate", "60")
	mustRun(t, db, "project", "add", "Website", "--client", "acme")
	return db
}

func TestStartJSON(t *testing.T) {
	db := timerFixture(t)

	r := mustRunAt(t, db, at(0), "start", "website", "-d", "Fix login bug", "--json")

	got := decodeJSON[map[string]any](t, r.stdout)
	want := map[string]any{
		"id": 1.0, "description": "Fix login bug",
		"project":  map[string]any{"id": 1.0, "name": "Website", "slug": "website"},
		"client":   map[string]any{"id": 1.0, "name": "Acme", "slug": "acme"},
		"start":    at(0).UTC().Format(time.RFC3339),
		"end":      nil,
		"running":  true,
		"duration": 0.0,
		"billable": true, "rate": "60.00", "currency": "EUR",
	}
	assertJSON(t, got, want)
	if r.stderr != "" {
		t.Errorf("stderr = %q, want empty", r.stderr)
	}
}

func TestStartWithoutProject(t *testing.T) {
	db := tempDB(t)

	r := mustRunAt(t, db, at(0), "start", "--json")

	got := decodeJSON[map[string]any](t, r.stdout)
	want := map[string]any{
		"id": 1.0, "description": nil, "project": nil, "client": nil,
		"start": at(0).UTC().Format(time.RFC3339), "end": nil, "running": true, "duration": 0.0,
		"billable": false, "rate": nil, "currency": nil,
	}
	assertJSON(t, got, want)
}

func TestStartWithoutProjectRefusesBillable(t *testing.T) {
	r := runCLIAtTime(t, tempDB(t), at(0), "start", "--billable")

	if r.code == 0 || !strings.Contains(r.stderr, "Billable") {
		t.Errorf("exit %d, stderr %q; want an error that an Entry with no Project is never Billable", r.code, r.stderr)
	}
}

func TestStartBillableFlags(t *testing.T) {
	db := timerFixture(t)

	for _, flag := range []string{"--not-billable", "--no-billable"} {
		r := mustRunAt(t, db, at(0), "start", "website", "-d", "work", flag, "--json")
		if got := decodeJSON[map[string]any](t, r.stdout)["billable"]; got != false {
			t.Errorf("%s: billable = %#v, want false", flag, got)
		}
	}
}

func TestStartTable(t *testing.T) {
	db := timerFixture(t)

	r := mustRunAt(t, db, at(0), "start", "website", "-d", "Fix login bug", "--at", "09:15")

	for _, want := range []string{"Fix login bug", "Website", "Acme", "2026-10-24 09:15", "4:45:00", "60.00 EUR"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
}

func TestStartUsesDateFormat(t *testing.T) {
	db := timerFixture(t)
	mustRun(t, db, "config", "set", "date_format", "dmy")

	r := mustRunAt(t, db, at(0), "start")

	if !strings.Contains(r.stdout, "24/10/2026 14:00") {
		t.Errorf("stdout lacks the start in date_format:\n%s", r.stdout)
	}
}

func TestStartWhileRunningSwitchesAndReportsIt(t *testing.T) {
	db := timerFixture(t)
	mustRunAt(t, db, at(0), "start", "-d", "first")

	table := mustRunAt(t, db, at(90*time.Minute), "start", "website", "-d", "second")
	if !strings.Contains(table.stdout, `Stopped entry 1 "first" after 1:30:00`) {
		t.Errorf("stdout does not report the switch:\n%s", table.stdout)
	}

	asJSON := mustRunAt(t, db, at(2*time.Hour), "start", "-d", "third", "--json")
	if got := decodeJSON[map[string]any](t, asJSON.stdout)["description"]; got != "third" {
		t.Errorf("JSON description = %#v, want third", got)
	}
	if !strings.Contains(asJSON.stderr, `Stopped entry 2 "second" on Website after 0:30:00`) {
		t.Errorf("stderr does not report the switch in --json mode:\n%s", asJSON.stderr)
	}
}

func TestStartRefusals(t *testing.T) {
	db := timerFixture(t)
	mustRun(t, db, "project", "add", "Old", "--client", "acme")
	mustRun(t, db, "project", "archive", "old")

	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"start", "old"}, "archived"},
		{[]string{"start", "nope"}, "no project matches"},
		{[]string{"start", "--at", "14:01"}, "future"},
		{[]string{"start", "--at", "9xm"}, "9:15 PM"},
		{[]string{"start", "--at", "25:00"}, "HH:MM"},
	} {
		r := runCLIAtTime(t, db, at(0), tt.args...)
		if r.code == 0 || r.stdout != "" || !strings.Contains(r.stderr, tt.want) {
			t.Errorf("cronos %s: exit %d, stdout %q, stderr %q; want an error mentioning %q",
				strings.Join(tt.args, " "), r.code, r.stdout, r.stderr, tt.want)
		}
	}
}

func TestStartResolvesProjectWithClient(t *testing.T) {
	db := timerFixture(t)
	mustRun(t, db, "client", "add", "Globex")
	mustRun(t, db, "project", "add", "Website", "--client", "globex")

	if r := runCLIAtTime(t, db, at(0), "start", "Website"); r.code == 0 || !strings.Contains(r.stderr, "--client") {
		t.Errorf("ambiguous name: exit %d, stderr %q; want candidates and a hint at --client", r.code, r.stderr)
	}
	r := mustRunAt(t, db, at(0), "start", "Website", "--client", "globex", "--json")
	if got := decodeJSON[map[string]any](t, r.stdout)["client"].(map[string]any)["slug"]; got != "globex" {
		t.Errorf("client = %#v, want globex", got)
	}
}

func TestStopJSON(t *testing.T) {
	db := timerFixture(t)
	mustRunAt(t, db, at(0), "start", "website")

	r := mustRunAt(t, db, at(45*time.Minute), "stop", "-d", "Fix login bug", "--json")

	got := decodeJSON[map[string]any](t, r.stdout)
	if got["end"] != at(45*time.Minute).UTC().Format(time.RFC3339) || got["running"] != false || got["duration"] != 2700.0 {
		t.Errorf("stopped = %v, want ended 45 minutes in", got)
	}
}

func TestStopAtEarlierTimeTable(t *testing.T) {
	db := timerFixture(t)
	mustRunAt(t, db, at(-5*time.Hour), "start", "-d", "morning")

	r := mustRunAt(t, db, at(0), "stop", "--at", "12:30")

	for _, want := range []string{"morning", "2026-10-24 12:30", "3:30:00"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
}

func TestStartAndStopAtTakeTheTwelveHourClock(t *testing.T) {
	db := timerFixture(t)
	evening := at(4 * time.Hour)

	start := mustRunAt(t, db, evening, "start", "website", "--at", "9:15am", "--json")
	stop := mustRunAt(t, db, evening, "stop", "-d", "Fix login bug", "--at", "5 PM", "--json")

	if got, want := decodeJSON[map[string]any](t, start.stdout)["start"], time.Date(2026, 10, 24, 9, 15, 0, 0, time.Local).UTC().Format(time.RFC3339); got != want {
		t.Errorf("start --at 9:15am stored %v, want %v", got, want)
	}
	if got, want := decodeJSON[map[string]any](t, stop.stdout)["end"], time.Date(2026, 10, 24, 17, 0, 0, 0, time.Local).UTC().Format(time.RFC3339); got != want {
		t.Errorf("stop --at \"5 PM\" stored %v, want %v", got, want)
	}
}

func TestStopRefusals(t *testing.T) {
	db := tempDB(t)
	if r := runCLIAtTime(t, db, at(0), "stop"); r.code == 0 || !strings.Contains(r.stderr, "no Timer is running") {
		t.Errorf("no Timer: exit %d, stderr %q; want a clear error", r.code, r.stderr)
	}

	mustRunAt(t, db, at(0), "start", "--at", "10:00")
	for _, atFlag := range []string{"09:59", "14:00:01"} {
		if r := runCLIAtTime(t, db, at(0), "stop", "--at", atFlag); r.code == 0 {
			t.Errorf("stop --at %s: exit 0, want refused", atFlag)
		}
	}
}

func TestStatus(t *testing.T) {
	db := timerFixture(t)

	none := mustRunAt(t, db, at(0), "status")
	if !strings.Contains(none.stdout, "No Timer") {
		t.Errorf("stdout = %q, want it to say no Timer runs", none.stdout)
	}
	if got := strings.TrimSpace(mustRunAt(t, db, at(0), "status", "--json").stdout); got != "null" {
		t.Errorf("JSON with no Timer = %s, want null", got)
	}

	mustRunAt(t, db, at(0), "start", "website", "-d", "Fix login bug")
	r := mustRunAt(t, db, at(83*time.Minute+45*time.Second), "status")
	for _, want := range []string{"Fix login bug", "Website", "Acme", "2026-10-24 14:00", "1:23:45"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	asJSON := mustRunAt(t, db, at(time.Minute), "status", "--json")
	if got := decodeJSON[map[string]any](t, asJSON.stdout)["duration"]; got != 60.0 {
		t.Errorf("JSON duration = %#v, want 60", got)
	}
}

func TestArchivingWithRunningTimerWarns(t *testing.T) {
	db := timerFixture(t)
	mustRunAt(t, db, at(0), "start", "website")

	r := mustRunAt(t, db, at(time.Minute), "project", "archive", "website", "--json")

	if !strings.Contains(r.stderr, "warning") || !strings.Contains(r.stderr, "keeps running") {
		t.Errorf("stderr = %q, want a warning that the Timer keeps running", r.stderr)
	}
	if status := mustRunAt(t, db, at(time.Minute), "status"); !strings.Contains(status.stdout, "Website") {
		t.Errorf("Timer stopped after archiving:\n%s", status.stdout)
	}
}

func TestDeleteProjectWithEntriesIsRefused(t *testing.T) {
	db := timerFixture(t)
	mustRunAt(t, db, at(0), "start", "website")

	r := runCLIAtTime(t, db, at(0), "project", "delete", "website", "--yes")

	if r.code == 0 || !strings.Contains(r.stderr, "tracked time") {
		t.Errorf("exit %d, stderr %q; want refused for its tracked time", r.code, r.stderr)
	}
}

func TestStopNeedsADescription(t *testing.T) {
	db := timerFixture(t)
	mustRunAt(t, db, at(0), "start", "website")

	r := runCLIAtTime(t, db, at(time.Hour), "stop")
	if r.code == 0 || !strings.Contains(r.stderr, "-d") {
		t.Errorf("stop with no Description: exit %d, stderr %q; want refused with a hint at -d", r.code, r.stderr)
	}
	if status := mustRunAt(t, db, at(time.Hour), "status"); strings.Contains(status.stdout, "No Timer") {
		t.Fatalf("Timer stopped, want it still running:\n%s", status.stdout)
	}

	stopped := mustRunAt(t, db, at(time.Hour), "stop", "-d", "Fix login bug")
	for _, want := range []string{"Fix login bug", "1:00:00"} {
		if !strings.Contains(stopped.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stopped.stdout)
		}
	}
}

// runCLIAtTimeOnTerminal is runCLIAtTime with stdin a terminal into which
// the user types input.
func runCLIAtTimeOnTerminal(t *testing.T, db string, now time.Time, input string, args ...string) result {
	t.Helper()
	return runCLIWith(t, db, input, true, func() time.Time { return now }, args...)
}

func TestStartAsksForTheRunningTimersMissingDescription(t *testing.T) {
	db := timerFixture(t)
	mustRunAt(t, db, at(0), "start", "website")

	r := runCLIAtTimeOnTerminal(t, db, at(time.Hour), "Fix login bug\n", "start", "-d", "Write docs")

	if r.code != 0 {
		t.Fatalf("exit %d, stderr %s", r.code, r.stderr)
	}
	// Named by when it ran, which is easier to recall than its ID.
	if want := "The Timer on Website from 14:00 to now (1:00:00) has no Description. What did you do?"; !strings.Contains(r.stderr, want) {
		t.Errorf("stderr = %q, want it to ask %q", r.stderr, want)
	}
	if !strings.Contains(r.stdout, `Stopped entry 1 "Fix login bug"`) {
		t.Errorf("stdout = %q, want the ended Timer named by its new Description", r.stdout)
	}
	if status := mustRunAt(t, db, at(time.Hour), "status"); !strings.Contains(status.stdout, "Write docs") {
		t.Errorf("status = %q, want the new Timer running", status.stdout)
	}
}

func TestStartWithNoAnswerChangesNothing(t *testing.T) {
	db := timerFixture(t)
	mustRunAt(t, db, at(0), "start", "website")

	r := runCLIAtTimeOnTerminal(t, db, at(time.Hour), "  \n", "start", "-d", "Write docs")

	if r.code == 0 {
		t.Fatalf("exit 0, want refused; stdout %s", r.stdout)
	}
	if status := mustRunAt(t, db, at(time.Hour), "status"); strings.Contains(status.stdout, "Write docs") {
		t.Errorf("status = %q, want the first Timer still running", status.stdout)
	}
}

func TestStartInAScriptNeedsStopDescription(t *testing.T) {
	db := timerFixture(t)
	mustRunAt(t, db, at(0), "start", "website")

	r := runCLIAtTime(t, db, at(time.Hour), "start", "-d", "Write docs", "--at", "14:30")
	if r.code == 0 || !strings.Contains(r.stderr, "--stop-description") ||
		!strings.Contains(r.stderr, "the Timer on Website from 14:00 to 14:30 (0:30:00)") {
		t.Fatalf("exit %d, stderr %q; want refused, naming the Timer by its span, with a hint at --stop-description", r.code, r.stderr)
	}

	r = mustRunAt(t, db, at(time.Hour), "start", "-d", "Write docs", "--stop-description", "Fix login bug")
	if !strings.Contains(r.stdout, `Stopped entry 1 "Fix login bug"`) {
		t.Errorf("stdout = %q, want the ended Timer described", r.stdout)
	}
}

func TestStartAsksAboutATimerWithNoProjectFromAnotherDay(t *testing.T) {
	db := timerFixture(t)
	mustRunAt(t, db, at(-24*time.Hour), "start")

	r := runCLIAtTimeOnTerminal(t, db, at(0), "Sorting\n", "start")

	if want := "The Timer from 2026-10-23 14:00 to now (24:00:00) has no Description."; r.code != 0 || !strings.Contains(r.stderr, want) {
		t.Errorf("exit %d, stderr %q; want it to ask %q", r.code, r.stderr, want)
	}
}

func TestStartDoesNotAskWhenTheRunningTimerHasADescription(t *testing.T) {
	db := timerFixture(t)
	mustRunAt(t, db, at(0), "start", "website", "-d", "Fix login bug")

	r := mustRunAt(t, db, at(time.Hour), "start", "-d", "Write docs")

	if !strings.Contains(r.stdout, `Stopped entry 1 "Fix login bug"`) {
		t.Errorf("stdout = %q, want a plain switch", r.stdout)
	}
}

func TestTwelveHourTimeFormat(t *testing.T) {
	db := timerFixture(t)
	mustRun(t, db, "config", "set", "time_format", "12h")

	start := mustRunAt(t, db, at(0), "start", "website", "--at", "09:15")
	status := mustRunAt(t, db, at(time.Minute), "status")
	stop := mustRunAt(t, db, at(time.Hour), "stop", "-d", "Fix login bug", "--at", "14:04:05")
	list := mustRunAt(t, db, at(time.Hour), "entry", "list")

	for _, tc := range []struct {
		name, out string
		want      []string
	}{
		{"start", start.stdout, []string{"2026-10-24 9:15:00 AM", "4:45:00"}},
		{"status", status.stdout, []string{"2026-10-24 9:15:00 AM", "4:46:00"}},
		{"stop", stop.stdout, []string{"2026-10-24 9:15:00 AM", "2026-10-24 2:04:05 PM", "4:49:05"}},
		{"entry list", list.stdout, []string{"9:15 AM", "2:04 PM", "4:49:05"}},
	} {
		for _, want := range tc.want {
			if !strings.Contains(tc.out, want) {
				t.Errorf("%s: stdout lacks %q:\n%s", tc.name, want, tc.out)
			}
		}
	}

	asJSON := mustRunAt(t, db, at(time.Hour), "entry", "list", "--json")
	if got := decodeJSON[[]map[string]any](t, asJSON.stdout)[0]["start"]; got != time.Date(2026, 10, 24, 9, 15, 0, 0, time.Local).UTC().Format(time.RFC3339) {
		t.Errorf("JSON start = %#v, want RFC 3339 whatever time_format says", got)
	}
}

func TestTwelveHourSwitchPrompt(t *testing.T) {
	db := timerFixture(t)
	mustRun(t, db, "config", "set", "time_format", "12h")
	mustRunAt(t, db, at(0), "start", "website", "--at", "09:00")

	r := runCLIAtTimeOnTerminal(t, db, at(0), "Fix login bug\n", "start", "-d", "Write docs")

	if r.code != 0 {
		t.Fatalf("exit %d, stderr %s", r.code, r.stderr)
	}
	if want := "The Timer on Website from 9:00 AM to now (5:00:00) has no Description."; !strings.Contains(r.stderr, want) {
		t.Errorf("stderr = %q, want it to ask %q", r.stderr, want)
	}
}
