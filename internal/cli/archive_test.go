package cli_test

import (
	"strings"
	"testing"
)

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

func TestClientArchiveAndRestoreCascade(t *testing.T) {
	db := archiveFixture(t)

	r := mustRun(t, db, "client", "archive", "acme")

	if !strings.Contains(r.stdout, `Archived client "Acme" and 1 of its projects`) {
		t.Errorf("stdout = %q, want it to say Acme and 1 project were archived", r.stdout)
	}
	if !archived(t, db, "client", "acme") || !archived(t, db, "project", "website") {
		t.Error("Acme and Website are not both archived")
	}
	if archived(t, db, "project", "blog") {
		t.Error("the Personal Project Blog was archived with Acme")
	}

	r = mustRun(t, db, "client", "restore", "acme")

	if !strings.Contains(r.stdout, `Restored client "Acme" and 1 of its projects`) {
		t.Errorf("stdout = %q, want it to say Acme and 1 project were restored", r.stdout)
	}
	if archived(t, db, "client", "acme") || archived(t, db, "project", "website") {
		t.Error("Acme or Website is still archived")
	}
	if !archived(t, db, "project", "old-site") {
		t.Error("Old Site was restored, but it was archived before Acme")
	}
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
