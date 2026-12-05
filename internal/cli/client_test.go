package cli_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/testdb"
)

// tempDB returns the path of a migrated database for tests that run
// several commands against the same data.
func tempDB(t *testing.T) string {
	t.Helper()
	return testdb.Path(t)
}

func mustRun(t *testing.T, db string, args ...string) result {
	t.Helper()
	r := runCLIAt(t, db, args...)
	if r.code != 0 {
		t.Fatalf("cronos %s: exit %d, stderr: %s", strings.Join(args, " "), r.code, r.stderr)
	}
	return r
}

func decodeJSON[T any](t *testing.T, s string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, s)
	}
	return v
}

func TestClientAddPrintsCreatedClient(t *testing.T) {
	r := runCLI(t, "client", "add", "Acme Corp", "--currency", "USD", "--rate", "60", "--notes", "Net 30")

	if r.code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "Acme Corp") || !strings.Contains(r.stdout, "acme-corp") {
		t.Errorf("stdout does not name the new client and its slug:\n%s", r.stdout)
	}
}

func TestClientAddJSON(t *testing.T) {
	now := time.Date(2026, 3, 14, 9, 26, 53, 0, time.UTC)
	r := runCLIAtTime(t, tempDB(t), now, "client", "add", "Acme Corp", "--currency", "USD", "--rate", "60", "--slug", "acme", "--json")

	if r.code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
	}
	got := decodeJSON[map[string]any](t, r.stdout)
	want := map[string]any{
		"id": 1.0, "name": "Acme Corp", "slug": "acme", "currency": "USD",
		"default_rate": "60.00", "notes": "", "archived": false,
		"created_at": "2026-03-14T09:26:53Z",
	}
	if len(got) != len(want) {
		t.Errorf("keys = %v, want exactly %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %#v, want %#v", k, got[k], v)
		}
	}
}

func TestClientAddUsesConfiguredDefaultCurrency(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "config", "set", "default_currency", "NPR")

	r := mustRun(t, db, "client", "add", "Acme", "--json")

	if got := decodeJSON[map[string]any](t, r.stdout)["currency"]; got != "NPR" {
		t.Errorf("currency = %#v, want NPR", got)
	}
}

func TestClientAddCurrencyFlagOverridesDefault(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "config", "set", "default_currency", "NPR")

	r := mustRun(t, db, "client", "add", "Acme", "--currency", "USD", "--json")

	if got := decodeJSON[map[string]any](t, r.stdout)["currency"]; got != "USD" {
		t.Errorf("currency = %#v, want USD", got)
	}
}

func TestClientAddDefaultsToUSD(t *testing.T) {
	r := runCLI(t, "client", "add", "Acme", "--json")

	if r.code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
	}
	if got := decodeJSON[map[string]any](t, r.stdout)["currency"]; got != "USD" {
		t.Errorf("currency = %#v, want USD", got)
	}
}

func TestChangingDefaultCurrencyKeepsExistingClients(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "config", "set", "default_currency", "NPR")
	mustRun(t, db, "client", "add", "Acme", "--rate", "5000")

	mustRun(t, db, "config", "set", "default_currency", "USD")

	got := decodeJSON[map[string]any](t, mustRun(t, db, "client", "show", "acme", "--json").stdout)
	if got["currency"] != "NPR" || got["default_rate"] != "5000.00" {
		t.Errorf("client = %v, want currency NPR and default_rate 5000.00 unchanged", got)
	}
}

func TestClientAddRequiresExactlyOneName(t *testing.T) {
	for _, args := range [][]string{
		{"client", "add", "--currency", "USD"},
		{"client", "add", "Acme", "Corp", "--currency", "USD"},
	} {
		if r := runCLI(t, args...); r.code == 0 {
			t.Errorf("cronos %s: exit 0, want non-zero", strings.Join(args, " "))
		}
	}
}

func TestClientAddRejectionExitsNonZeroWithMessage(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme Corp", "--currency", "USD")

	r := runCLIAt(t, db, "client", "add", "acme corp", "--currency", "USD")

	if r.code == 0 {
		t.Error("exit code = 0, want non-zero")
	}
	if r.stdout != "" {
		t.Errorf("stdout = %q, want empty", r.stdout)
	}
	if !strings.Contains(r.stderr, "already in use") {
		t.Errorf("stderr does not explain the rejection:\n%s", r.stderr)
	}
}

func TestClientListTable(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme Corp", "--currency", "USD", "--rate", "60")
	mustRun(t, db, "client", "add", "Globex", "--currency", "EUR")

	r := mustRun(t, db, "client", "list")

	lines := strings.Split(strings.TrimRight(r.stdout, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want header + 2 rows:\n%s", len(lines), r.stdout)
	}
	for i, want := range [][]string{
		{"ID", "NAME", "SLUG", "CURRENCY", "DEFAULT RATE"},
		{"1", "Acme Corp", "acme-corp", "USD", "60.00"},
		{"2", "Globex", "globex", "EUR", "—"},
	} {
		for _, cell := range want {
			if !strings.Contains(lines[i], cell) {
				t.Errorf("line %d = %q, missing %q", i, lines[i], cell)
			}
		}
	}
}

func TestClientListJSON(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme Corp", "--currency", "USD", "--notes", "Net 30")

	r := mustRun(t, db, "client", "list", "--json")

	got := decodeJSON[[]map[string]any](t, r.stdout)
	if len(got) != 1 {
		t.Fatalf("got %d clients, want 1", len(got))
	}
	for _, key := range []string{"id", "name", "slug", "currency", "default_rate", "notes", "archived"} {
		if _, ok := got[0][key]; !ok {
			t.Errorf("client JSON missing %q: %v", key, got[0])
		}
	}
	if got[0]["default_rate"] != nil {
		t.Errorf("default_rate = %#v, want null", got[0]["default_rate"])
	}
}

func TestClientListEmpty(t *testing.T) {
	db := tempDB(t)

	if r := mustRun(t, db, "client", "list", "--json"); strings.TrimSpace(r.stdout) != "[]" {
		t.Errorf("--json stdout = %q, want []", r.stdout)
	}
	if r := mustRun(t, db, "client", "list"); !strings.Contains(r.stdout, "No clients") {
		t.Errorf("table stdout = %q, want a no-clients message", r.stdout)
	}
}

func TestClientShowTable(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme Corp", "--currency", "USD", "--rate", "60", "--notes", "Net 30")

	r := mustRun(t, db, "client", "show", "acme-corp")

	for _, want := range []string{"Acme Corp", "acme-corp", "USD", "60.00", "Net 30", "active"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, r.stdout)
		}
	}
}

func TestClientShowJSON(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme Corp", "--currency", "USD")

	r := mustRun(t, db, "client", "show", "acme-corp", "--json")

	got := decodeJSON[map[string]any](t, r.stdout)
	if got["slug"] != "acme-corp" || got["name"] != "Acme Corp" {
		t.Errorf("JSON = %v, want Acme Corp / acme-corp", got)
	}
}

func TestClientShowJSONHasCreationTimeFromTheClock(t *testing.T) {
	db := tempDB(t)
	fixed := time.Date(2026, 3, 14, 9, 26, 53, 0, time.UTC)
	if r := runCLIAtTime(t, db, fixed, "client", "add", "Acme Corp", "--currency", "USD"); r.code != 0 {
		t.Fatalf("client add: exit %d, stderr: %s", r.code, r.stderr)
	}

	got := decodeJSON[map[string]any](t, mustRun(t, db, "client", "show", "acme-corp", "--json").stdout)

	if got["created_at"] != "2026-03-14T09:26:53Z" {
		t.Errorf("created_at = %v, want 2026-03-14T09:26:53Z", got["created_at"])
	}
}

func TestClientShowUnknownReferenceExitsNonZero(t *testing.T) {
	r := runCLI(t, "client", "show", "nope")

	if r.code == 0 {
		t.Error("exit code = 0, want non-zero")
	}
	if !strings.Contains(r.stderr, "nope") {
		t.Errorf("stderr does not name the reference:\n%s", r.stderr)
	}
}

func TestClientShowAmbiguousReferenceListsCandidates(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme Corporation", "--slug", "acme", "--currency", "USD")
	mustRun(t, db, "client", "add", "Acme", "--slug", "acme-ltd", "--currency", "USD")

	r := runCLIAt(t, db, "client", "show", "acme")

	if r.code == 0 {
		t.Error("exit code = 0, want non-zero")
	}
	for _, want := range []string{"acme", "Acme Corporation", "acme-ltd"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr missing candidate %q:\n%s", want, r.stderr)
		}
	}
}

func TestClientEditChangesFields(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme Corp", "--currency", "USD", "--rate", "60")

	r := mustRun(t, db, "client", "edit", "acme-corp", "--name", "Acme Inc", "--slug", "acme", "--rate", "75", "--notes", "Net 15")

	if !strings.Contains(r.stdout, "Acme Inc") || !strings.Contains(r.stdout, "acme") {
		t.Errorf("stdout does not name the edited client and its slug:\n%s", r.stdout)
	}
	got := decodeJSON[map[string]any](t, mustRun(t, db, "client", "show", "acme", "--json").stdout)
	if got["name"] != "Acme Inc" || got["default_rate"] != "75.00" || got["notes"] != "Net 15" {
		t.Errorf("client = %v, want Acme Inc / 75.00 / Net 15", got)
	}
	if r := runCLIAt(t, db, "client", "show", "acme-corp"); r.code == 0 {
		t.Error("old slug still resolves")
	}
}

func TestClientEditClearRate(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme", "--currency", "USD", "--rate", "60")

	r := mustRun(t, db, "client", "edit", "acme", "--clear-rate", "--json")

	if got := decodeJSON[map[string]any](t, r.stdout); got["default_rate"] != nil {
		t.Errorf("default_rate = %#v, want null", got["default_rate"])
	}
}

func TestClientEditRejectsRateWithClearRate(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme", "--currency", "USD", "--rate", "60")

	if r := runCLIAt(t, db, "client", "edit", "acme", "--rate", "70", "--clear-rate"); r.code == 0 {
		t.Error("exit code = 0, want non-zero")
	}
}

func TestClientEditWithoutChangesFails(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme", "--currency", "USD")

	r := runCLIAt(t, db, "client", "edit", "acme")

	if r.code == 0 {
		t.Error("exit code = 0, want non-zero")
	}
	if !strings.Contains(r.stderr, "--name") {
		t.Errorf("stderr does not say what can be changed:\n%s", r.stderr)
	}
}

func TestClientEditRejectionExitsNonZeroWithMessage(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme", "--currency", "USD")
	mustRun(t, db, "client", "add", "Globex", "--currency", "USD")

	r := runCLIAt(t, db, "client", "edit", "acme", "--slug", "globex", "--json")

	if r.code == 0 {
		t.Error("exit code = 0, want non-zero")
	}
	if r.stdout != "" {
		t.Errorf("stdout = %q, want empty", r.stdout)
	}
	if !strings.Contains(r.stderr, "already in use") {
		t.Errorf("stderr does not explain the rejection:\n%s", r.stderr)
	}
}

func TestClientEditCurrencyChangeWarnsOnStderr(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme", "--currency", "USD", "--rate", "60")
	mustRun(t, db, "project", "add", "Website", "--client", "acme", "--rate", "80")

	r := mustRun(t, db, "client", "edit", "acme", "--currency", "EUR", "--json")

	got := decodeJSON[map[string]any](t, r.stdout)
	if got["currency"] != "EUR" || got["default_rate"] != "60.00" {
		t.Errorf("client = %v, want EUR with default_rate 60.00", got)
	}
	if !strings.Contains(r.stderr, "warning") || !strings.Contains(r.stderr, "Default Rate") {
		t.Errorf("stderr has no Default Rate warning:\n%s", r.stderr)
	}
	if !strings.Contains(r.stderr, `Project "Website" Rate 80.00 USD is now 80.00 EUR`) {
		t.Errorf("stderr has no warning about the Project Rate:\n%s", r.stderr)
	}
	if strings.Contains(r.stdout, "warning") {
		t.Errorf("warning leaked into stdout:\n%s", r.stdout)
	}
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

func TestClientDeleteWithoutProjects(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")

	r := mustRun(t, db, "client", "delete", "acme", "--yes")

	if !strings.Contains(r.stdout, `Deleted client "Acme".`) {
		t.Errorf("stdout = %q, want it to say Acme was deleted", r.stdout)
	}
	if r := runCLIAt(t, db, "client", "show", "acme"); r.code == 0 {
		t.Error("the deleted client can still be shown")
	}
	mustRun(t, db, "client", "add", "Acme", "--slug", "acme")
}

func TestClientDeleteWithProjectsFailsAndSaysWhy(t *testing.T) {
	db := archiveFixture(t)

	r := runCLIAt(t, db, "client", "delete", "acme", "--yes")

	if r.code == 0 {
		t.Fatal("exit 0, want non-zero")
	}
	if !strings.Contains(r.stderr, `"Acme"`) || !strings.Contains(r.stderr, "2 projects") {
		t.Errorf("stderr = %q, want it to name Acme and its 2 projects", r.stderr)
	}
	if r.stdout != "" {
		t.Errorf("stdout = %q, want empty", r.stdout)
	}
	mustRun(t, db, "client", "show", "acme")
}

func TestClientDeleteJSON(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "client", "add", "Acme")

	r := mustRun(t, db, "client", "delete", "acme", "--yes", "--json")

	if got := decodeJSON[map[string]any](t, r.stdout)["name"]; got != "Acme" {
		t.Errorf("name = %#v, want the deleted client Acme", got)
	}
}
