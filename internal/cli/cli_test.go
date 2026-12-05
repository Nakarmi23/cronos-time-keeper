package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/cli"
	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/testdb"
)

// result is what one in-process run of the cronos command produced.
type result struct {
	stdout, stderr string
	code           int
	tuiRuns        int
	dbPath         string
	configPath     string
}

// runCLI runs the cronos root command with args against a fresh, migrated
// database in a temp dir, capturing its output and exit code. The TUI is
// replaced by a stub that only counts how often it was launched.
func runCLI(t *testing.T, args ...string) result {
	t.Helper()
	return runCLIAt(t, testdb.Path(t), args...)
}

// runCLIOnNoDatabase is runCLI where no database exists yet, for tests of
// creating one.
func runCLIOnNoDatabase(t *testing.T, args ...string) result {
	t.Helper()
	return runCLIAt(t, filepath.Join(t.TempDir(), "data", "cronos.db"), args...)
}

// runCLIAt is runCLI against the database at dbPath. The config file sits
// beside it, so runs that share a database also share a config.
func runCLIAt(t *testing.T, dbPath string, args ...string) result {
	t.Helper()
	return runCLIWithStdin(t, dbPath, "", false, args...)
}

// runCLIAtTerminal is runCLIAt with stdin a terminal into which the user
// types input, so commands may ask questions.
func runCLIAtTerminal(t *testing.T, dbPath, input string, args ...string) result {
	t.Helper()
	return runCLIWithStdin(t, dbPath, input, true, args...)
}

func runCLIWithStdin(t *testing.T, dbPath, input string, terminal bool, args ...string) result {
	t.Helper()
	return runCLIWith(t, dbPath, input, terminal, nil, args...)
}

// runCLIAtTime is runCLIAt with the clock fixed at now.
func runCLIAtTime(t *testing.T, dbPath string, now time.Time, args ...string) result {
	t.Helper()
	return runCLIWith(t, dbPath, "", false, func() time.Time { return now }, args...)
}

func runCLIWith(t *testing.T, dbPath, input string, terminal bool, now func() time.Time, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	r := result{dbPath: dbPath, configPath: filepath.Join(filepath.Dir(dbPath), "config", "config.toml")}

	r.code = cli.Run(args, cli.Env{
		Stdin:           strings.NewReader(input),
		StdinIsTerminal: terminal,
		Stdout:          &stdout,
		Stderr:          &stderr,
		DBPath:          r.dbPath,
		ConfigPath:      r.configPath,
		Now:             now,
		RunTUI: func(*service.Service, config.Config, string) error {
			r.tuiRuns++
			return nil
		},
	})

	r.stdout, r.stderr = stdout.String(), stderr.String()
	return r
}

func TestHelpPrintsUsageAndExitsZero(t *testing.T) {
	r := runCLI(t, "--help")

	if r.code != 0 {
		t.Errorf("exit code = %d, want 0; stderr: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "Usage:") || !strings.Contains(r.stdout, "cronos") {
		t.Errorf("stdout does not show cronos usage:\n%s", r.stdout)
	}
	if !strings.Contains(r.stdout, "client") {
		t.Errorf("help does not list the client command:\n%s", r.stdout)
	}
	if r.stderr != "" {
		t.Errorf("stderr = %q, want empty", r.stderr)
	}
	if r.tuiRuns != 0 {
		t.Errorf("--help launched the TUI %d times, want 0", r.tuiRuns)
	}
}

func TestNoArgsOpensDatabaseAndLaunchesTUI(t *testing.T) {
	r := runCLIOnNoDatabase(t)

	if r.code != 0 {
		t.Errorf("exit code = %d, want 0; stderr: %s", r.code, r.stderr)
	}
	if r.tuiRuns != 1 {
		t.Errorf("TUI launched %d times, want 1", r.tuiRuns)
	}
	if _, err := os.Stat(r.dbPath); err != nil {
		t.Errorf("database not created: %v", err)
	}
}

func TestUnknownArgumentFailsWithoutLaunchingTUI(t *testing.T) {
	r := runCLI(t, "bogus")

	if r.code == 0 {
		t.Error("exit code = 0, want non-zero")
	}
	if !strings.Contains(r.stderr, "bogus") {
		t.Errorf("stderr does not name the bad argument:\n%s", r.stderr)
	}
	if r.stdout != "" {
		t.Errorf("stdout = %q, want empty", r.stdout)
	}
	if r.tuiRuns != 0 {
		t.Errorf("TUI launched %d times, want 0", r.tuiRuns)
	}
}

func TestUnopenableDatabaseFailsWithoutLaunchingTUI(t *testing.T) {
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	r := runCLIAt(t, filepath.Join(notADir, "cronos.db"))

	if r.code == 0 {
		t.Error("exit code = 0, want non-zero")
	}
	if !strings.HasPrefix(r.stderr, "cronos: ") {
		t.Errorf("stderr = %q, want a cronos: error message", r.stderr)
	}
	if r.tuiRuns != 0 {
		t.Errorf("TUI launched %d times despite database failure, want 0", r.tuiRuns)
	}
}

func TestVersionPrintsVersionWithoutOpeningDatabase(t *testing.T) {
	r := runCLIOnNoDatabase(t, "--version")

	if r.code != 0 {
		t.Errorf("exit code = %d, want 0; stderr: %s", r.code, r.stderr)
	}
	if r.stdout != "cronos version dev\n" {
		t.Errorf("stdout = %q, want %q", r.stdout, "cronos version dev\n")
	}
	if r.tuiRuns != 0 {
		t.Errorf("--version launched the TUI %d times, want 0", r.tuiRuns)
	}
	if _, err := os.Stat(r.dbPath); !os.IsNotExist(err) {
		t.Errorf("--version created the database (stat err: %v)", err)
	}
}

// filesCreated reports, for the database and the config file, whether the
// run left one behind.
func filesCreated(r result) map[string]bool {
	created := map[string]bool{}
	for what, path := range map[string]string{"database": r.dbPath, "config file": r.configPath} {
		_, err := os.Stat(path)
		created[what] = !os.IsNotExist(err)
	}
	return created
}

// assertNoFiles fails t if the run created the database or the config file.
func assertNoFiles(t *testing.T, r result) {
	t.Helper()
	for what, created := range filesCreated(r) {
		if created {
			t.Errorf("created the %s", what)
		}
	}
}

func TestCompletionScriptsCreateNoFiles(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		t.Run(shell, func(t *testing.T) {
			r := runCLIOnNoDatabase(t, "completion", shell)

			if r.code != 0 {
				t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
			}
			if !strings.Contains(r.stdout, "cronos") {
				t.Errorf("stdout is not a completion script for cronos:\n%.200s", r.stdout)
			}
			assertNoFiles(t, r)
		})
	}
}

func TestHelpAndVersionCreateNoFiles(t *testing.T) {
	for _, args := range [][]string{
		{"--version"},
		{"--help"},
		{"help"},
		{"client", "--help"},
		{"entry", "list", "--help"},
		{"help", "client"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			r := runCLIOnNoDatabase(t, args...)

			if r.code != 0 {
				t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
			}
			if r.stdout == "" {
				t.Error("printed nothing")
			}
			assertNoFiles(t, r)
		})
	}
}

func TestTabCompletionWorksAndCreatesNoFiles(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"__complete", "cl"}, "client"},
		{[]string{"__completeNoDesc", "cl"}, "client"},
		{[]string{"__complete", "client", "add", "--"}, "--currency"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			r := runCLIOnNoDatabase(t, tc.args...)

			if r.code != 0 {
				t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
			}
			if !strings.Contains(r.stdout, tc.want) {
				t.Errorf("completions lack %q:\n%s", tc.want, r.stdout)
			}
			assertNoFiles(t, r)
		})
	}
}

func TestDataCommandsStillCreateBothFiles(t *testing.T) {
	r := runCLIOnNoDatabase(t, "client", "list")

	if r.code != 0 {
		t.Fatalf("exit %d, stderr: %s", r.code, r.stderr)
	}
	for what, created := range filesCreated(r) {
		if !created {
			t.Errorf("did not create the %s", what)
		}
	}
}
