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

// archiveFixture is Acme with two Projects, one of them already archived on
// its own, and a Personal Project.
func archiveFixture(t *testing.T) string {
	t.Helper()
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")
	mustRun(t, db, "project", "add", "Website", "--client", "acme")
	mustRun(t, db, "project", "add", "Old Site", "--client", "acme")
	mustRun(t, db, "project", "add", "Blog")
	mustRun(t, db, "project", "archive", "old-site")
	return db
}

func archived(t *testing.T, db, kind, ref string) bool {
	t.Helper()
	return decodeJSON[map[string]any](t, mustRun(t, db, kind, "show", ref, "--json").stdout)["archived"] == true
}

func TestArchiveAndRestoreJSON(t *testing.T) {
	db := archiveFixture(t)

	for _, tt := range []struct {
		args []string
		want bool
	}{
		{[]string{"client", "archive", "acme"}, true},
		{[]string{"client", "restore", "acme"}, false},
		{[]string{"project", "archive", "blog"}, true},
		{[]string{"project", "restore", "blog"}, false},
	} {
		r := mustRun(t, db, append(tt.args, "--json")...)
		if got := decodeJSON[map[string]any](t, r.stdout)["archived"]; got != tt.want {
			t.Errorf("%s: archived = %#v, want %v", strings.Join(tt.args, " "), got, tt.want)
		}
	}
}

func TestArchiveAndRestoreAreNoOpsWhenAlreadyDone(t *testing.T) {
	db := archiveFixture(t)
	mustRun(t, db, "client", "archive", "acme")

	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"client", "archive", "acme"}, `Client "Acme" is already archived.`},
		{[]string{"project", "archive", "website"}, `Project "Website" is already archived.`},
		{[]string{"project", "restore", "blog"}, `Project "Blog" is not archived.`},
	} {
		r := mustRun(t, db, tt.args...)
		if !strings.Contains(r.stdout, tt.want) {
			t.Errorf("%s: stdout = %q, want %q", strings.Join(tt.args, " "), r.stdout, tt.want)
		}
	}

	mustRun(t, db, "client", "restore", "acme")
	if r := mustRun(t, db, "client", "restore", "acme"); !strings.Contains(r.stdout, `Client "Acme" is not archived.`) {
		t.Errorf("client restore of an active client: stdout = %q", r.stdout)
	}
	// Archiving Website again while Acme was archived kept it with Acme.
	if archived(t, db, "project", "website") {
		t.Error("Website stayed archived after Acme was restored")
	}
}

func TestProjectRestoreUnderArchivedClientFails(t *testing.T) {
	db := archiveFixture(t)
	mustRun(t, db, "client", "archive", "acme")

	r := runCLIAt(t, db, "project", "restore", "website")

	if r.code == 0 {
		t.Fatal("exit 0, want non-zero")
	}
	if !strings.Contains(r.stderr, `"Acme"`) || !strings.Contains(r.stderr, "restore the client first") {
		t.Errorf("stderr = %q, want it to name Acme and say to restore the client first", r.stderr)
	}
	if !archived(t, db, "project", "website") {
		t.Error("Website was restored under an archived client")
	}
}

func TestProjectEditOntoArchivedClientFails(t *testing.T) {
	db := archiveFixture(t)
	mustRun(t, db, "client", "add", "Globex")
	mustRun(t, db, "client", "archive", "globex")

	for _, args := range [][]string{
		{"project", "edit", "blog", "--to-client", "globex"},
		{"project", "add", "API", "--client", "globex"},
	} {
		r := runCLIAt(t, db, args...)
		if r.code == 0 {
			t.Errorf("%s: exit 0, want non-zero", strings.Join(args, " "))
		}
		if !strings.Contains(r.stderr, "Globex") || !strings.Contains(r.stderr, "archived") {
			t.Errorf("%s: stderr = %q, want it to say Globex is archived", strings.Join(args, " "), r.stderr)
		}
	}
}

func TestArchivedItemsReserveNamesAndSlugs(t *testing.T) {
	db := archiveFixture(t)
	mustRun(t, db, "client", "archive", "acme")

	for _, args := range [][]string{
		{"client", "add", "Acme"},
		{"client", "add", "Other", "--slug", "acme"},
		{"project", "add", "Elsewhere", "--slug", "old-site"},
	} {
		if r := runCLIAt(t, db, args...); r.code == 0 {
			t.Errorf("%s: exit 0, want non-zero as an archived item uses it", strings.Join(args, " "))
		}
	}
}

func TestListsHideArchivedUnlessAsked(t *testing.T) {
	db := archiveFixture(t)
	mustRun(t, db, "client", "add", "Globex")
	mustRun(t, db, "client", "archive", "acme")

	clients := mustRun(t, db, "client", "list").stdout
	if strings.Contains(clients, "Acme") || !strings.Contains(clients, "Globex") {
		t.Errorf("client list shows Acme or hides Globex:\n%s", clients)
	}
	projects := mustRun(t, db, "project", "list").stdout
	if strings.Contains(projects, "Website") || !strings.Contains(projects, "Blog") {
		t.Errorf("project list shows Website or hides Blog:\n%s", projects)
	}

	clients = mustRun(t, db, "client", "list", "--archived").stdout
	for _, want := range []string{"STATUS", "Acme", "archived", "Globex", "active"} {
		if !strings.Contains(clients, want) {
			t.Errorf("client list --archived lacks %q:\n%s", want, clients)
		}
	}
	projects = mustRun(t, db, "project", "list", "--archived").stdout
	for _, want := range []string{"STATUS", "Website", "Old Site", "archived", "Blog", "active"} {
		if !strings.Contains(projects, want) {
			t.Errorf("project list --archived lacks %q:\n%s", want, projects)
		}
	}
}

func TestListArchivedJSONShowsArchivedState(t *testing.T) {
	db := archiveFixture(t)
	mustRun(t, db, "client", "archive", "acme")

	clients := decodeJSON[[]map[string]any](t, mustRun(t, db, "client", "list", "--archived", "--json").stdout)
	if len(clients) != 1 || clients[0]["name"] != "Acme" || clients[0]["archived"] != true {
		t.Errorf("clients = %v, want archived Acme", clients)
	}

	projects := decodeJSON[[]map[string]any](t, mustRun(t, db, "project", "list", "--archived", "--json").stdout)
	got := map[string]any{}
	for _, p := range projects {
		got[p["name"].(string)] = p["archived"]
	}
	want := map[string]any{"Website": true, "Old Site": true, "Blog": false}
	assertJSON(t, got, want)
}

func TestProjectShowSaysWhenArchivedWithItsClient(t *testing.T) {
	db := archiveFixture(t)
	mustRun(t, db, "client", "archive", "acme")

	if out := mustRun(t, db, "project", "show", "website").stdout; !strings.Contains(out, "archived with its client") {
		t.Errorf("show Website lacks %q:\n%s", "archived with its client", out)
	}
	out := mustRun(t, db, "project", "show", "old-site").stdout
	if !strings.Contains(out, "archived") || strings.Contains(out, "with its client") {
		t.Errorf("show Old Site should say archived, not with its client:\n%s", out)
	}
}

func TestProjectArchiveQualifiedByClient(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")
	mustRun(t, db, "client", "add", "Globex")
	mustRun(t, db, "project", "add", "Website", "--client", "acme")
	mustRun(t, db, "project", "add", "Website", "--client", "globex")

	if r := runCLIAt(t, db, "project", "archive", "Website"); r.code == 0 {
		t.Error("archiving an ambiguous name: exit 0, want non-zero")
	}
	r := mustRun(t, db, "project", "archive", "Website", "--client", "globex", "--json")

	if got := decodeJSON[map[string]any](t, r.stdout); got["archived"] != true || got["slug"] != "website-2" {
		t.Errorf("project = %v, want Globex's Website (website-2) archived", got)
	}
}

func TestProjectDeleteFreesItsNameAndSlug(t *testing.T) {
	db := archiveFixture(t)

	r := mustRun(t, db, "project", "delete", "website", "--yes")

	if !strings.Contains(r.stdout, `Deleted project "Website" for client "Acme".`) {
		t.Errorf("stdout = %q, want it to say Website was deleted", r.stdout)
	}
	if r := runCLIAt(t, db, "project", "show", "website"); r.code == 0 {
		t.Error("the deleted project can still be shown")
	}
	mustRun(t, db, "project", "add", "Website", "--client", "acme", "--slug", "website")
}

func TestProjectDeleteArchivedAndPersonalJSON(t *testing.T) {
	db := archiveFixture(t)

	for _, ref := range []string{"old-site", "blog"} {
		r := mustRun(t, db, "project", "delete", ref, "--yes", "--json")
		if got := decodeJSON[map[string]any](t, r.stdout)["slug"]; got != ref {
			t.Errorf("slug = %#v, want the deleted project %s", got, ref)
		}
	}
}

func TestDeleteWithoutYesFailsWhenStdinIsNotATerminal(t *testing.T) {
	db := archiveFixture(t)
	mustRun(t, db, "client", "add", "Globex")

	for _, args := range [][]string{
		{"client", "delete", "globex"},
		{"project", "delete", "blog"},
	} {
		r := runCLIAt(t, db, args...)
		if r.code == 0 {
			t.Errorf("%s: exit 0, want non-zero", strings.Join(args, " "))
		}
		if !strings.Contains(r.stderr, "--yes") {
			t.Errorf("%s: stderr = %q, want it to mention --yes", strings.Join(args, " "), r.stderr)
		}
	}
	mustRun(t, db, "client", "show", "globex")
	mustRun(t, db, "project", "show", "blog")
}

func TestDeleteAsksForConfirmationOnATerminal(t *testing.T) {
	for _, tt := range []struct {
		input   string
		deleted bool
	}{
		{"y\n", true},
		{"YES\n", true},
		{"n\n", false},
		{"\n", false},
		{"", false},
	} {
		t.Run(strings.TrimSpace(tt.input), func(t *testing.T) {
			db := archiveFixture(t)

			r := runCLIAtTerminal(t, db, tt.input, "project", "delete", "blog")

			if !strings.Contains(r.stderr, `Delete project "Blog"`) {
				t.Errorf("stderr = %q, want a question naming Blog", r.stderr)
			}
			if (r.code == 0) != tt.deleted {
				t.Errorf("exit %d, want success = %v; stderr: %s", r.code, tt.deleted, r.stderr)
			}
			if gone := runCLIAt(t, db, "project", "show", "blog").code != 0; gone != tt.deleted {
				t.Errorf("Blog deleted = %v, want %v", gone, tt.deleted)
			}
		})
	}
}

func TestDeleteWithYesDoesNotAskOnATerminal(t *testing.T) {
	db := archiveFixture(t)

	r := runCLIAtTerminal(t, db, "", "project", "delete", "blog", "--yes")

	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit %d, stderr = %q; want success without a question", r.code, r.stderr)
	}
}
