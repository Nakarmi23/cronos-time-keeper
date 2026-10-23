package cli_test

import (
	"os"
	"strings"
	"testing"
)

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

func TestConfigGetUnsetKeyPrintsEmpty(t *testing.T) {
	r := runCLI(t, "config", "get", "default_currency")

	if r.code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
	}
	if strings.TrimSpace(r.stdout) != "" {
		t.Errorf("stdout = %q, want empty", r.stdout)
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

func TestStartupWritesDateAndWeekDefaults(t *testing.T) {
	r := runCLI(t)

	if r.code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
	}
	data, err := os.ReadFile(r.configPath)
	if err != nil {
		t.Fatalf("config file not created on startup: %v", err)
	}
	for _, want := range []string{`date_format = "iso"`, `week_start = "monday"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("config file missing %s:\n%s", want, data)
		}
	}
	if strings.Contains(string(data), "default_currency") {
		t.Errorf("config file sets default_currency, want it left unset:\n%s", data)
	}
}

func TestStartupKeepsExistingSettings(t *testing.T) {
	db := tempDB(t)
	mustRun(t, db, "config", "set", "week_start", "sunday")
	mustRun(t, db, "config", "set", "date_format", "dmy")

	mustRun(t, db, "client", "list")

	for key, want := range map[string]string{"week_start": "sunday", "date_format": "dmy"} {
		if got := strings.TrimSpace(mustRun(t, db, "config", "get", key).stdout); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}
