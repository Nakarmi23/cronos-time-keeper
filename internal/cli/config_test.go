package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeConfig hand-writes the config file used by runs against db.
func writeConfig(t *testing.T, db, contents string) {
	t.Helper()
	path := filepath.Join(filepath.Dir(db), "config", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConfigSetCreatesFileAndGetPrintsValue(t *testing.T) {
	db := tempDB(t)

	r := mustRun(t, db, "config", "set", "default_currency", "npr")
	if _, err := os.Stat(r.configPath); err != nil {
		t.Fatalf("config file not created: %v", err)
	}

	r = mustRun(t, db, "config", "get", "default_currency")
	if got := strings.TrimSpace(r.stdout); got != "NPR" {
		t.Errorf("stdout = %q, want NPR", got)
	}
}

func TestConfigUnknownKeyExitsNonZero(t *testing.T) {
	for _, args := range [][]string{
		{"config", "get", "colour"},
		{"config", "set", "colour", "blue"},
	} {
		r := runCLI(t, args...)
		if r.code == 0 {
			t.Errorf("cronos %s: exit 0, want non-zero", strings.Join(args, " "))
		}
		if !strings.Contains(r.stderr, "colour") || !strings.Contains(r.stderr, "default_currency") {
			t.Errorf("cronos %s: stderr does not name the bad key and the known ones:\n%s", strings.Join(args, " "), r.stderr)
		}
	}
}

func TestConfigSetRejectsInvalidValueWithoutChangingIt(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "config", "set", "default_currency", "NPR")

	r := runCLIAt(t, db, "config", "set", "default_currency", "dollars")

	if r.code == 0 {
		t.Error("exit code = 0, want non-zero")
	}
	if !strings.Contains(r.stderr, "dollars") {
		t.Errorf("stderr does not name the bad value:\n%s", r.stderr)
	}
	if got := strings.TrimSpace(mustRun(t, db, "config", "get", "default_currency").stdout); got != "NPR" {
		t.Errorf("default_currency = %q after a rejected set, want NPR", got)
	}
}

func TestConfigDoesNotOpenDatabase(t *testing.T) {
	r := runCLI(t, "config", "set", "week_start", "sunday")

	if r.code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
	}
	if _, err := os.Stat(r.dbPath); !os.IsNotExist(err) {
		t.Errorf("config command created the database (stat err: %v)", err)
	}
}

func TestStartupWritesDefaults(t *testing.T) {
	r := runCLI(t)

	if r.code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
	}
	data, err := os.ReadFile(r.configPath)
	if err != nil {
		t.Fatalf("config file not created on startup: %v", err)
	}
	for _, want := range []string{`default_currency = "USD"`, `date_format = "iso"`, `week_start = "monday"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("config file missing %s:\n%s", want, data)
		}
	}
}

func TestStartupKeepsExistingSettings(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "config", "set", "week_start", "sunday")
	mustRun(t, db, "config", "set", "date_format", "dmy")
	mustRun(t, db, "config", "set", "default_currency", "NPR")

	mustRun(t, db, "client", "list")

	for key, want := range map[string]string{"week_start": "sunday", "date_format": "dmy", "default_currency": "NPR"} {
		if got := strings.TrimSpace(mustRun(t, db, "config", "get", key).stdout); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestHandWrittenInvalidValueFailsEveryCommand(t *testing.T) {
	for _, tc := range []struct{ contents, key, value string }{
		{`week_start = "funday"`, "week_start", "funday"},
		{`date_format = "yyyy"`, "date_format", "yyyy"},
		{`default_currency = "dollars"`, "default_currency", "dollars"},
	} {
		db := tempDB(t)
		writeConfig(t, db, tc.contents)

		r := runCLIAt(t, db, "client", "list")

		if r.code == 0 {
			t.Errorf("%s: exit 0, want non-zero", tc.contents)
		}
		for _, want := range []string{"config.toml", tc.key, tc.value} {
			if !strings.Contains(r.stderr, want) {
				t.Errorf("%s: stderr missing %q:\n%s", tc.contents, want, r.stderr)
			}
		}
	}
}

func TestHandWrittenValuesAreNormalised(t *testing.T) {
	db := tempDB(t)
	writeConfig(t, db, "default_currency = \"npr\"\nweek_start = \"Sunday\"\n")

	if got := strings.TrimSpace(mustRun(t, db, "config", "get", "default_currency").stdout); got != "NPR" {
		t.Errorf("default_currency = %q, want NPR", got)
	}
	if got := strings.TrimSpace(mustRun(t, db, "config", "get", "week_start").stdout); got != "sunday" {
		t.Errorf("week_start = %q, want sunday", got)
	}
}

func TestUnwritableConfigWarnsAndUsesDefaults(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	db := tempDB(t)
	dir := filepath.Join(filepath.Dir(db), "config")
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })

	r := runCLIAt(t, db, "client", "add", "Acme", "--json")

	if r.code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stderr, "warning") || !strings.Contains(r.stderr, "config") {
		t.Errorf("stderr does not warn that the config could not be saved:\n%s", r.stderr)
	}
	if got := decodeJSON[map[string]any](t, r.stdout)["currency"]; got != "USD" {
		t.Errorf("currency = %#v, want the USD default", got)
	}
}

func TestConfigSetFailsWhenConfigIsUnwritable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	db := tempDB(t)
	dir := filepath.Join(filepath.Dir(db), "config")
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })

	if r := runCLIAt(t, db, "config", "set", "week_start", "sunday"); r.code == 0 {
		t.Errorf("exit 0, want non-zero; stderr: %s", r.stderr)
	}
}
