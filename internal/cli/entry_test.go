package cli_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// listed is the descriptions of the Entries `entry list --json` prints,
// in order.
func listed(t *testing.T, r result) []string {
	t.Helper()
	var got []string
	for _, e := range decodeJSON[[]map[string]any](t, r.stdout) {
		d, _ := e["description"].(string)
		got = append(got, d)
	}
	return got
}

func TestEntryAddJSON(t *testing.T) {
	db := timerFixture(t)

	r := mustRunAt(t, db, at(0), "entry", "add", "--project", "website", "-d", "Design",
		"--date", "2026-10-23", "--start", "09:00", "--end", "10:30", "--json")

	got := decodeJSON[map[string]any](t, r.stdout)
	want := map[string]any{
		"id": 1.0, "description": "Design",
		"project":  map[string]any{"id": 1.0, "name": "Website", "slug": "website"},
		"client":   map[string]any{"id": 1.0, "name": "Acme", "slug": "acme"},
		"start":    time.Date(2026, 10, 23, 9, 0, 0, 0, time.Local).UTC().Format(time.RFC3339),
		"end":      time.Date(2026, 10, 23, 10, 30, 0, 0, time.Local).UTC().Format(time.RFC3339),
		"running":  false,
		"duration": 5400.0,
		"billable": true, "rate": "60.00", "currency": "EUR",
	}
	assertJSON(t, got, want)
}

func TestEntryAddTakesTheTwelveHourClock(t *testing.T) {
	db := tempDB(t)

	r := mustRunAt(t, db, at(0), "entry", "add", "--date", "2026-10-23", "--start", "2pm", "--end", "3:30pm", "--json")

	got := decodeJSON[map[string]any](t, r.stdout)
	if want := time.Date(2026, 10, 23, 14, 0, 0, 0, time.Local).UTC().Format(time.RFC3339); got["start"] != want {
		t.Errorf("start = %v, want %v", got["start"], want)
	}
	if want := time.Date(2026, 10, 23, 15, 30, 0, 0, time.Local).UTC().Format(time.RFC3339); got["end"] != want {
		t.Errorf("end = %v, want %v", got["end"], want)
	}
}

func TestEntryAddWithDurationAndNoProject(t *testing.T) {
	db := tempDB(t)

	for _, tt := range []struct {
		flags []string
		want  float64
	}{
		{[]string{"--duration", "1h30m"}, 5400},
		{[]string{"--duration", "90m"}, 5400},
		{[]string{"--duration", "1:30"}, 5400},
		{[]string{"--end", "+45m"}, 2700},
		{[]string{"--end", "10:00:30"}, 3630},
	} {
		args := append([]string{"entry", "add", "--start", "09:00", "--json"}, tt.flags...)
		r := mustRunAt(t, db, at(0), args...)
		got := decodeJSON[map[string]any](t, r.stdout)
		if got["duration"] != tt.want || got["project"] != nil || got["billable"] != false {
			t.Errorf("%v: %v, want %v seconds with no Project", tt.flags, got, tt.want)
		}
	}
}

func TestEntryAddDates(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "config", "set", "date_format", "dmy")

	for date, want := range map[string]time.Time{
		"":           time.Date(2026, 10, 24, 9, 0, 0, 0, time.Local),
		"today":      time.Date(2026, 10, 24, 9, 0, 0, 0, time.Local),
		"yesterday":  time.Date(2026, 10, 23, 9, 0, 0, 0, time.Local),
		"20/10/2026": time.Date(2026, 10, 20, 9, 0, 0, 0, time.Local),
		"2026-10-19": time.Date(2026, 10, 19, 9, 0, 0, 0, time.Local),
	} {
		args := []string{"entry", "add", "--start", "09:00", "--duration", "1h", "--json"}
		if date != "" {
			args = append(args, "--date", date)
		}
		r := mustRunAt(t, db, at(0), args...)
		if got := decodeJSON[map[string]any](t, r.stdout)["start"]; got != want.UTC().Format(time.RFC3339) {
			t.Errorf("--date %q: start = %v, want %v", date, got, want)
		}
	}
}

func TestEntryAddRefusals(t *testing.T) {
	db := timerFixture(t)
	mustRun(t, db, "project", "add", "Old", "--client", "acme")
	mustRun(t, db, "project", "archive", "old")

	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"--start", "09:00"}, "--end or --duration"},
		{[]string{"--end", "10:00"}, "start"},
		{[]string{"--start", "09:00", "--end", "10:00", "--duration", "1h"}, "end duration"},
		{[]string{"--start", "10:00", "--end", "09:00"}, "before the start"},
		{[]string{"--start", "13:00", "--duration", "2h"}, "future"},
		{[]string{"--start", "9xm", "--duration", "1h"}, "9:15 PM"},
		{[]string{"--start", "09:00", "--duration", "1.5h"}, "1h30m"},
		{[]string{"--start", "09:00", "--end", "+soon"}, "duration"},
		{[]string{"--start", "09:00", "--duration", "1h", "--date", "tomorrow"}, "not a date"},
		{[]string{"--start", "09:00", "--duration", "1h", "--date", "24/10/2026"}, "not a date"},
		{[]string{"--start", "09:00", "--duration", "1h", "--project", "old"}, "archived"},
		{[]string{"--start", "09:00", "--duration", "1h", "--billable"}, "never Billable"},
	} {
		args := append([]string{"entry", "add"}, tt.args...)
		r := runCLIAtTime(t, db, at(0), args...)
		if r.code == 0 || r.stdout != "" || !strings.Contains(r.stderr, tt.want) {
			t.Errorf("cronos %s: exit %d, stdout %q, stderr %q; want an error mentioning %q",
				strings.Join(args, " "), r.code, r.stdout, r.stderr, tt.want)
		}
	}
}

func TestEntryAddBillableDefaultsToProjects(t *testing.T) {
	db := timerFixture(t)

	def := mustRunAt(t, db, at(0), "entry", "add", "--project", "website", "--start", "09:00", "--duration", "1h", "--json")
	off := mustRunAt(t, db, at(0), "entry", "add", "--project", "website", "--start", "10:00", "--duration", "1h", "--not-billable", "--json")

	if got := decodeJSON[map[string]any](t, def.stdout)["billable"]; got != true {
		t.Errorf("default billable = %#v, want the Project's true", got)
	}
	if got := decodeJSON[map[string]any](t, off.stdout)["billable"]; got != false {
		t.Errorf("--not-billable: billable = %#v, want false", got)
	}
}

func TestEntryOverlapWarnsOnAddAndEdit(t *testing.T) {
	db := tempDB(t)
	mustRunAt(t, db, at(0), "entry", "add", "-d", "morning", "--start", "09:00", "--end", "11:00")

	add := mustRunAt(t, db, at(0), "entry", "add", "--start", "10:00", "--end", "12:00", "--json")
	if !strings.Contains(add.stderr, "warning") || !strings.Contains(add.stderr, `entry 1 "morning"`) {
		t.Errorf("add stderr = %q, want a warning naming entry 1", add.stderr)
	}
	decodeJSON[map[string]any](t, add.stdout)

	clear := mustRunAt(t, db, at(0), "entry", "add", "--start", "12:00", "--end", "13:00")
	if clear.stderr != "" {
		t.Errorf("non-overlapping add stderr = %q, want empty", clear.stderr)
	}
	edit := mustRunAt(t, db, at(0), "entry", "edit", "3", "--start", "10:30")
	if !strings.Contains(edit.stderr, `entry 1 "morning"`) || !strings.Contains(edit.stderr, "entry 2") {
		t.Errorf("edit stderr = %q, want warnings naming entries 1 and 2", edit.stderr)
	}
}

func TestEntryOverlapWarningUsesDateFormat(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "config", "set", "date_format", "dmy")
	mustRunAt(t, db, at(0), "entry", "add", "-d", "morning", "--start", "09:00", "--end", "11:00")

	add := mustRunAt(t, db, at(0), "entry", "add", "--start", "10:00", "--end", "12:00")

	if !strings.Contains(add.stderr, `entry 1 "morning", 24/10/2026 09:00–11:00`) {
		t.Errorf("stderr = %q, want the overlapped Entry's date in date_format", add.stderr)
	}
}

// listFixture is a database with Entries spread over two weeks, fixed at
// at(0), Saturday 24 October 2026: "site" and "shop" on Acme's Projects,
// "blog" on a Personal Project and "loose" with no Project.
func listFixture(t *testing.T) string {
	t.Helper()
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")
	mustRun(t, db, "client", "add", "Globex")
	mustRun(t, db, "project", "add", "Site", "--client", "acme")
	mustRun(t, db, "project", "add", "Shop", "--client", "acme")
	mustRun(t, db, "project", "add", "Site", "--client", "globex")
	mustRun(t, db, "project", "add", "Blog")
	for _, e := range [][]string{
		{"site", "2026-10-24", "--project", "site", "--client", "acme"},
		{"shop", "2026-10-21", "--project", "shop"},
		{"blog", "2026-10-19", "--project", "blog"},
		{"loose", "2026-10-22"},
		{"last week", "2026-10-18", "--project", "shop"},
	} {
		args := append([]string{"entry", "add", "-d", e[0], "--date", e[1], "--start", "09:00", "--duration", "1h"}, e[2:]...)
		mustRunAt(t, db, at(0), args...)
	}
	return db
}

func TestEntryListDefaultsToThisWeek(t *testing.T) {
	db := listFixture(t)

	r := mustRunAt(t, db, at(0), "entry", "list", "--json")
	if got := strings.Join(listed(t, r), ","); got != "site,loose,shop,blog" {
		t.Errorf("this week (from Monday) = %s, want site,loose,shop,blog", got)
	}

	mustRun(t, db, "config", "set", "week_start", "sunday")
	r = mustRunAt(t, db, at(0), "entry", "list", "--json")
	if got := strings.Join(listed(t, r), ","); got != "site,loose,shop,blog,last week" {
		t.Errorf("this week (from Sunday) = %s, want it to include Sunday's", got)
	}
}

func TestEntryListFilters(t *testing.T) {
	db := listFixture(t)

	for _, tt := range []struct {
		flags []string
		want  string
	}{
		{[]string{"--client", "acme"}, "site,shop"},
		{[]string{"--project", "shop"}, "shop"},
		{[]string{"--project", "site", "--client", "acme"}, "site"},
		{[]string{"--personal"}, "blog"},
		{[]string{"--no-project"}, "loose"},
		{[]string{"--from", "2026-10-21"}, "site,loose,shop"},
		{[]string{"--to", "2026-10-21"}, "shop,blog,last week"},
		{[]string{"--from", "2026-10-18", "--to", "2026-10-19", "--project", "shop"}, "last week"},
		{[]string{"--from", "yesterday", "--to", "today"}, "site"},
	} {
		args := append([]string{"entry", "list", "--json"}, tt.flags...)
		r := mustRunAt(t, db, at(0), args...)
		if got := strings.Join(listed(t, r), ","); got != tt.want {
			t.Errorf("%v: %s, want %s", tt.flags, got, tt.want)
		}
	}

	if r := runCLIAtTime(t, db, at(0), "entry", "list", "--project", "site"); r.code == 0 || !strings.Contains(r.stderr, "--client") {
		t.Errorf("ambiguous --project: exit %d, stderr %q; want candidates", r.code, r.stderr)
	}
	if r := runCLIAtTime(t, db, at(0), "entry", "list", "--from", "2026-10-21", "--to", "2026-10-20"); r.code == 0 || !strings.Contains(r.stderr, "before --from") {
		t.Errorf("--to before --from: exit %d, stderr %q; want refused", r.code, r.stderr)
	}
	for _, both := range [][]string{{"--personal", "--no-project"}, {"--client", "acme", "--no-project"}, {"--project", "shop", "--personal"}} {
		if r := runCLIAtTime(t, db, at(0), append([]string{"entry", "list"}, both...)...); r.code == 0 {
			t.Errorf("%v: exit 0, want refused as contradictory", both)
		}
	}
}

func TestEntryListPastMidnightUnderStartDay(t *testing.T) {
	db := tempDB(t)
	mustRunAt(t, db, at(0), "entry", "add", "-d", "late", "--date", "2026-10-22", "--start", "23:00", "--end", "+2h")

	thursday := mustRunAt(t, db, at(0), "entry", "list", "--from", "2026-10-22", "--to", "2026-10-22", "--json")
	friday := mustRunAt(t, db, at(0), "entry", "list", "--from", "2026-10-23", "--to", "2026-10-23", "--json")

	if got := listed(t, thursday); len(got) != 1 {
		t.Errorf("Thursday = %v, want the late Entry", got)
	}
	if got := listed(t, friday); len(got) != 0 {
		t.Errorf("Friday = %v, want nothing", got)
	}
	table := mustRunAt(t, db, at(0), "entry", "list", "--from", "2026-10-22")
	for _, want := range []string{"2026-10-22", "23:00", "01:00", "2:00:00", "late"} {
		if !strings.Contains(table.stdout, want) {
			t.Errorf("table lacks %q:\n%s", want, table.stdout)
		}
	}
}

func TestEntryListTable(t *testing.T) {
	db := listFixture(t)
	mustRunAt(t, db, at(0), "start", "site", "--client", "acme", "-d", "now", "--at", "13:00")

	r := mustRunAt(t, db, at(0), "entry", "list")

	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if len(lines) != 6 {
		t.Fatalf("got %d lines, want header and 5 rows:\n%s", len(lines), r.stdout)
	}
	for _, want := range []string{"ID", "DATE", "START", "END", "DURATION", "DESCRIPTION", "PROJECT", "CLIENT", "BILLABLE"} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("header lacks %s: %s", want, lines[0])
		}
	}
	if !strings.Contains(lines[1], "now") || !strings.Contains(lines[1], "running") || !strings.Contains(lines[1], "1:00:00") {
		t.Errorf("first row = %q, want the running Timer, newest first", lines[1])
	}
	if !strings.Contains(r.stdout, "No Project") {
		t.Errorf("table does not mark the Entry with no Project:\n%s", r.stdout)
	}

	empty := mustRunAt(t, db, at(0), "entry", "list", "--from", "2020-01-01", "--to", "2020-01-02")
	if !strings.Contains(empty.stdout, "No entries") {
		t.Errorf("empty list = %q, want it to say there are none", empty.stdout)
	}
	if got := strings.TrimSpace(mustRunAt(t, db, at(0), "entry", "list", "--from", "2020-01-01", "--to", "2020-01-02", "--json").stdout); got != "[]" {
		t.Errorf("empty JSON = %s, want []", got)
	}
}

func TestEntryShow(t *testing.T) {
	db := timerFixture(t)
	mustRunAt(t, db, at(0), "entry", "add", "--project", "website", "-d", "Design", "--start", "09:00", "--end", "10:30")

	r := mustRunAt(t, db, at(0), "entry", "show", "1")
	for _, want := range []string{"Design", "Website", "Acme", "2026-10-24 09:00", "2026-10-24 10:30", "1:30:00", "60.00 EUR"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	asJSON := mustRunAt(t, db, at(0), "entry", "show", "1", "--json")
	if got := decodeJSON[map[string]any](t, asJSON.stdout)["id"]; got != 1.0 {
		t.Errorf("JSON id = %#v, want 1", got)
	}
	for _, bad := range []string{"2", "abc"} {
		if r := runCLIAtTime(t, db, at(0), "entry", "show", bad); r.code == 0 || r.stdout != "" {
			t.Errorf("show %s: exit %d, stdout %q; want an error", bad, r.code, r.stdout)
		}
	}
}

func TestEntryEdit(t *testing.T) {
	db := timerFixture(t)
	mustRun(t, db, "project", "add", "Blog", "--currency", "NPR", "--rate", "1500")
	mustRunAt(t, db, at(0), "entry", "add", "--project", "website", "-d", "Design", "--date", "yesterday", "--start", "09:00", "--end", "10:30")

	desc := mustRunAt(t, db, at(0), "entry", "edit", "1", "-d", "Build", "--end", "11:00", "--json")
	got := decodeJSON[map[string]any](t, desc.stdout)
	if got["description"] != "Build" || got["duration"] != 7200.0 || got["rate"] != "60.00" || got["billable"] != true {
		t.Errorf("after editing description and end = %v, want Build, 2h, Snapshot kept", got)
	}

	moved := decodeJSON[map[string]any](t, mustRunAt(t, db, at(0), "entry", "edit", "1", "--project", "blog", "--json").stdout)
	if moved["rate"] != "1500.00" || moved["currency"] != "NPR" || moved["billable"] != false {
		t.Errorf("moved = %v, want Blog's 1500.00 NPR, not billable", moved)
	}

	day := decodeJSON[map[string]any](t, mustRunAt(t, db, at(0), "entry", "edit", "1", "--date", "2026-10-20", "--json").stdout)
	wantStart := time.Date(2026, 10, 20, 9, 0, 0, 0, time.Local).UTC().Format(time.RFC3339)
	if day["start"] != wantStart || day["duration"] != 7200.0 {
		t.Errorf("after --date = %v, want the same times on 2026-10-20", day)
	}

	both := decodeJSON[map[string]any](t, mustRunAt(t, db, at(0), "entry", "edit", "1", "--start", "08:00", "--end", "+30m", "--billable", "--json").stdout)
	if both["duration"] != 1800.0 || both["billable"] != true {
		t.Errorf("after --start, --end +30m, --billable = %v", both)
	}

	none := decodeJSON[map[string]any](t, mustRunAt(t, db, at(0), "entry", "edit", "1", "--no-project", "-d", "", "--json").stdout)
	if none["project"] != nil || none["rate"] != nil || none["billable"] != false || none["description"] != nil {
		t.Errorf("after --no-project and an empty description = %v", none)
	}

	for _, bad := range [][]string{
		{"1"},
		{"1", "--end", "07:00"},
		{"1", "--project", "website", "--no-project"},
		{"1", "--billable"},
		{"9", "-d", "x"},
	} {
		if r := runCLIAtTime(t, db, at(0), append([]string{"entry", "edit"}, bad...)...); r.code == 0 {
			t.Errorf("entry edit %v: exit 0, want refused", bad)
		}
	}
}

func TestEntryEditRunningTimer(t *testing.T) {
	db := tempDB(t)
	mustRunAt(t, db, at(0), "start", "-d", "late start")

	r := mustRunAt(t, db, at(0), "entry", "edit", "1", "--start", "13:15", "--json")
	got := decodeJSON[map[string]any](t, r.stdout)
	if got["running"] != true || got["duration"] != 2700.0 {
		t.Errorf("after moving the Timer's start = %v, want running 45 minutes", got)
	}

	end := runCLIAtTime(t, db, at(0), "entry", "edit", "1", "--end", "13:45")
	if end.code == 0 || !strings.Contains(end.stderr, "stop") {
		t.Errorf("giving the Timer an end: exit %d, stderr %q; want refused, pointing at stop", end.code, end.stderr)
	}
}

func TestEntryDelete(t *testing.T) {
	db := tempDB(t)
	for i := range 3 {
		mustRunAt(t, db, at(0), "entry", "add", "-d", fmt.Sprintf("e%d", i+1), "--start", "09:00", "--duration", "1h")
	}

	if r := runCLIAtTime(t, db, at(0), "entry", "delete", "1"); r.code == 0 || !strings.Contains(r.stderr, "--yes") {
		t.Errorf("without a terminal: exit %d, stderr %q; want refused, asking for --yes", r.code, r.stderr)
	}
	if r := runCLIWith(t, db, "n\n", true, func() time.Time { return at(0) }, "entry", "delete", "1"); r.code == 0 {
		t.Error("answering no: exit 0, want non-zero")
	}
	if r := runCLIWith(t, db, "y\n", true, func() time.Time { return at(0) }, "entry", "delete", "1"); r.code != 0 || !strings.Contains(r.stdout, "Deleted entry 1") {
		t.Errorf("answering yes: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	r := mustRunAt(t, db, at(0), "entry", "delete", "2", "--yes", "--json")
	if got := decodeJSON[map[string]any](t, r.stdout)["description"]; got != "e2" {
		t.Errorf("deleted JSON description = %#v, want e2", got)
	}
	if got := listed(t, mustRunAt(t, db, at(0), "entry", "list", "--json")); strings.Join(got, ",") != "e3" {
		t.Errorf("left = %v, want e3", got)
	}
}
