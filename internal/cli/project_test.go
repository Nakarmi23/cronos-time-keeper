package cli_test

import (
	"strings"
	"testing"
)

func TestProjectAddJSON(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme Corp", "--slug", "acme", "--currency", "EUR", "--rate", "60")

	r := mustRun(t, db, "project", "add", "Website", "--client", "acme", "--json")

	got := decodeJSON[map[string]any](t, r.stdout)
	want := map[string]any{
		"id": 1.0, "name": "Website", "slug": "website",
		"client":   map[string]any{"id": 1.0, "name": "Acme Corp", "slug": "acme"},
		"currency": "EUR", "rate": nil, "effective_rate": "60.00",
		"billable": true, "archived": false,
	}
	assertJSON(t, got, want)
}

func TestProjectAddPersonalJSON(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "config", "set", "default_currency", "NPR")

	r := mustRun(t, db, "project", "add", "Blog", "--rate", "1500", "--json")

	got := decodeJSON[map[string]any](t, r.stdout)
	want := map[string]any{
		"id": 1.0, "name": "Blog", "slug": "blog", "client": nil,
		"currency": "NPR", "rate": "1500.00", "effective_rate": "1500.00",
		"billable": false, "archived": false,
	}
	assertJSON(t, got, want)
}

func TestProjectAddPersonalCurrencyFlag(t *testing.T) {
	r := runCLI(t, "project", "add", "Blog", "--currency", "jpy", "--json")

	if r.code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
	}
	if got := decodeJSON[map[string]any](t, r.stdout)["currency"]; got != "JPY" {
		t.Errorf("currency = %#v, want JPY", got)
	}
}

func TestProjectAddBillableFlags(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")

	clientProject := mustRun(t, db, "project", "add", "Pro Bono", "--client", "acme", "--no-billable", "--json")
	personal := mustRun(t, db, "project", "add", "Side Gig", "--billable", "--json")

	if got := decodeJSON[map[string]any](t, clientProject.stdout)["billable"]; got != false {
		t.Errorf("--no-billable: billable = %#v, want false", got)
	}
	if got := decodeJSON[map[string]any](t, personal.stdout)["billable"]; got != true {
		t.Errorf("--billable: billable = %#v, want true", got)
	}
	for _, tt := range []struct {
		name, flag string
		want       bool
	}{
		{"Explicit False", "--billable=false", false},
		{"Double Negative", "--no-billable=false", true},
	} {
		r := mustRun(t, db, "project", "add", tt.name, "--client", "acme", tt.flag, "--json")
		if got := decodeJSON[map[string]any](t, r.stdout)["billable"]; got != tt.want {
			t.Errorf("%s: billable = %#v, want %v", tt.flag, got, tt.want)
		}
	}
	if r := runCLIAt(t, db, "project", "add", "Both", "--billable", "--no-billable"); r.code == 0 {
		t.Error("--billable with --no-billable: exit 0, want non-zero")
	}
}

func TestProjectAddPrintsCreatedProject(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")

	r := mustRun(t, db, "project", "add", "Website", "--client", "acme")

	if !strings.Contains(r.stdout, "Website") || !strings.Contains(r.stdout, "website") || !strings.Contains(r.stdout, "Acme") {
		t.Errorf("stdout does not name the project, its slug and client:\n%s", r.stdout)
	}
}

func TestProjectAddRejectionExitsNonZeroWithMessage(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")
	mustRun(t, db, "project", "add", "Website", "--client", "acme")

	for _, args := range [][]string{
		{"project", "add", "website", "--client", "acme"},
		{"project", "add", "Website", "--client", "nope"},
	} {
		r := runCLIAt(t, db, args...)
		if r.code == 0 {
			t.Errorf("cronos %s: exit 0, want non-zero", strings.Join(args, " "))
		}
		if r.stdout != "" || !strings.HasPrefix(r.stderr, "cronos: ") {
			t.Errorf("cronos %s: stdout %q, stderr %q; want only an error on stderr", strings.Join(args, " "), r.stdout, r.stderr)
		}
	}
}

func TestProjectListTable(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme", "--rate", "60")
	mustRun(t, db, "project", "add", "Website", "--client", "acme")
	mustRun(t, db, "project", "add", "Blog")

	r := mustRun(t, db, "project", "list")

	lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want header and 2 rows:\n%s", len(lines), r.stdout)
	}
	for _, field := range []string{"Website", "website", "Acme", "USD", "60.00", "yes"} {
		if !strings.Contains(lines[1], field) {
			t.Errorf("Website row lacks %q: %s", field, lines[1])
		}
	}
	for _, field := range []string{"Blog", "—", "not billable yet", "no"} {
		if !strings.Contains(lines[2], field) {
			t.Errorf("Blog row lacks %q: %s", field, lines[2])
		}
	}
}

func TestProjectListFilteredByClientJSON(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")
	mustRun(t, db, "client", "add", "Globex")
	mustRun(t, db, "project", "add", "Website", "--client", "acme")
	mustRun(t, db, "project", "add", "Website", "--client", "globex")
	mustRun(t, db, "project", "add", "Blog")

	r := mustRun(t, db, "project", "list", "--client", "globex", "--json")

	got := decodeJSON[[]map[string]any](t, r.stdout)
	if len(got) != 1 || got[0]["slug"] != "website-2" {
		t.Errorf("projects = %v, want only Globex's website-2", got)
	}
}

func TestProjectListEmpty(t *testing.T) {
	r := runCLI(t, "project", "list", "--json")

	if r.code != 0 || strings.TrimSpace(r.stdout) != "[]" {
		t.Errorf("exit %d, stdout %q; want 0 and []", r.code, r.stdout)
	}
	if r := runCLI(t, "project", "list"); !strings.Contains(r.stdout, "cronos project add") {
		t.Errorf("empty list does not say how to add a project:\n%s", r.stdout)
	}
}

func TestProjectShowAmbiguousNameListsCandidates(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")
	mustRun(t, db, "client", "add", "Globex")
	mustRun(t, db, "project", "add", "Website", "--client", "acme")
	mustRun(t, db, "project", "add", "Website", "--client", "globex")

	r := runCLIAt(t, db, "project", "show", "Website")

	if r.code == 0 {
		t.Error("exit 0, want non-zero")
	}
	if r.stdout != "" {
		t.Errorf("stdout = %q, want empty", r.stdout)
	}
	for _, want := range []string{"Acme", "website ", "id 1", "Globex", "website-2", "id 2"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.stderr)
		}
	}
}

func TestProjectShowQualifiedByClient(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")
	mustRun(t, db, "client", "add", "Globex")
	mustRun(t, db, "project", "add", "Website", "--client", "acme")
	mustRun(t, db, "project", "add", "Website", "--client", "globex")

	r := mustRun(t, db, "project", "show", "Website", "--client", "globex", "--json")

	if got := decodeJSON[map[string]any](t, r.stdout)["slug"]; got != "website-2" {
		t.Errorf("slug = %#v, want website-2", got)
	}
}

func TestProjectShowDetails(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme", "--currency", "EUR")
	mustRun(t, db, "project", "add", "Website", "--client", "acme")

	r := mustRun(t, db, "project", "show", "website")

	for _, want := range []string{"Website", "website", "Acme", "EUR", "not billable yet", "active"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
}

func assertJSON(t *testing.T, got, want map[string]any) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("keys = %v, want exactly %v", got, want)
	}
	for k, v := range want {
		if w, ok := v.(map[string]any); ok {
			g, _ := got[k].(map[string]any)
			assertJSON(t, g, w)
			continue
		}
		if got[k] != v {
			t.Errorf("%s = %#v, want %#v", k, got[k], v)
		}
	}
}

func TestProjectEditJSON(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")
	mustRun(t, db, "project", "add", "Website", "--client", "acme", "--rate", "80")

	r := mustRun(t, db, "project", "edit", "website", "--name", "Web Shop", "--slug", "shop", "--no-billable", "--clear-rate", "--json")

	got := decodeJSON[map[string]any](t, r.stdout)
	if got["name"] != "Web Shop" || got["slug"] != "shop" || got["billable"] != false || got["rate"] != nil {
		t.Errorf("project = %v, want Web Shop / shop / not billable / no rate", got)
	}
	if r.stderr != "" {
		t.Errorf("stderr = %q, want empty", r.stderr)
	}
}

func TestProjectEditPrintsUpdatedProject(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "project", "add", "Blog")

	r := mustRun(t, db, "project", "edit", "blog", "--rate", "25", "--billable")

	if !strings.Contains(r.stdout, "Blog") || !strings.Contains(r.stdout, "blog") {
		t.Errorf("stdout does not name the project and its slug:\n%s", r.stdout)
	}
	got := decodeJSON[map[string]any](t, mustRun(t, db, "project", "show", "blog", "--json").stdout)
	if got["rate"] != "25.00" || got["billable"] != true {
		t.Errorf("project = %v, want rate 25.00 and billable", got)
	}
}

func TestProjectEditMoveWarnsOnStderr(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme", "--currency", "USD")
	mustRun(t, db, "client", "add", "Globex", "--currency", "EUR")
	mustRun(t, db, "project", "add", "Website", "--client", "acme", "--rate", "80")

	r := mustRun(t, db, "project", "edit", "website", "--to-client", "globex", "--json")

	got := decodeJSON[map[string]any](t, r.stdout)
	if c, _ := got["client"].(map[string]any); c["slug"] != "globex" || got["currency"] != "EUR" || got["rate"] != nil {
		t.Errorf("project = %v, want Globex's in EUR with no rate", got)
	}
	if !strings.Contains(r.stderr, "warning") || !strings.Contains(r.stderr, "80.00 USD") {
		t.Errorf("stderr has no warning about the cleared Rate:\n%s", r.stderr)
	}
}

func TestProjectEditToPersonal(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme", "--currency", "USD")
	mustRun(t, db, "project", "add", "Website", "--client", "acme")
	mustRun(t, db, "project", "add", "Intranet", "--client", "acme")

	kept := mustRun(t, db, "project", "edit", "website", "--to-personal", "--json")
	given := mustRun(t, db, "project", "edit", "intranet", "--to-personal", "--currency", "npr", "--json")

	if got := decodeJSON[map[string]any](t, kept.stdout); got["client"] != nil || got["currency"] != "USD" {
		t.Errorf("project = %v, want Personal in the old Client's USD", got)
	}
	if got := decodeJSON[map[string]any](t, given.stdout); got["client"] != nil || got["currency"] != "NPR" {
		t.Errorf("project = %v, want Personal in NPR", got)
	}
}

func TestProjectEditQualifiedByClient(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")
	mustRun(t, db, "client", "add", "Globex")
	mustRun(t, db, "project", "add", "Website", "--client", "acme")
	mustRun(t, db, "project", "add", "Website", "--client", "globex")

	if r := runCLIAt(t, db, "project", "edit", "Website", "--name", "Site"); r.code == 0 {
		t.Error("ambiguous name: exit 0, want non-zero")
	}
	r := mustRun(t, db, "project", "edit", "Website", "--client", "globex", "--name", "Site", "--json")

	if got := decodeJSON[map[string]any](t, r.stdout)["slug"]; got != "website-2" {
		t.Errorf("edited %v, want Globex's website-2", got)
	}
}

func TestProjectEditRejectsBadFlags(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")
	mustRun(t, db, "project", "add", "Website", "--client", "acme")

	for _, args := range [][]string{
		{"website"},
		{"website", "--to-client", "acme", "--to-personal"},
		{"website", "--rate", "5", "--clear-rate"},
		{"website", "--billable", "--no-billable"},
		{"website", "--currency", "EUR"},
	} {
		r := runCLIAt(t, db, append([]string{"project", "edit"}, args...)...)
		if r.code == 0 || r.stdout != "" || !strings.HasPrefix(r.stderr, "cronos: ") {
			t.Errorf("cronos project edit %s: exit %d, stdout %q, stderr %q; want only an error", strings.Join(args, " "), r.code, r.stdout, r.stderr)
		}
	}
}

func TestProjectEditSameCurrencyMoveDoesNotWarn(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme", "--currency", "USD")
	mustRun(t, db, "client", "add", "Globex", "--currency", "USD")
	mustRun(t, db, "project", "add", "Website", "--client", "acme", "--rate", "80")

	r := mustRun(t, db, "project", "edit", "website", "--to-client", "globex", "--json")

	if got := decodeJSON[map[string]any](t, r.stdout)["rate"]; got != "80.00" {
		t.Errorf("rate = %#v, want 80.00 kept", got)
	}
	if r.stderr != "" {
		t.Errorf("stderr = %q, want no warning", r.stderr)
	}
}
