package cli_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/build"
	"github.com/Nakarmi23/cronos-time-keeper/internal/cli"
)

// versionOutput runs the cronos root command with args against a fresh,
// migrated database in a temp dir, capturing its output and exit code
// exactly as it would be for this build's Version and Build. A run with no
// database is left behind, since --version opens none.
func versionOutput(t *testing.T, dbPath, configPath string, vstring string, buildType build.Type, args ...string) (string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.Run(args, cli.Env{
		Stdin:      strings.NewReader(""),
		Stdout:     &stdout,
		Stderr:     &stderr,
		DBPath:     dbPath,
		ConfigPath: configPath,
		Version:    vstring,
		Build:      buildType,
		GitHubAPI:  "",
		Executable: "",
	})
	return stdout.String(), code
}

func TestVersionPrintsBuildDesignation(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "data", "cronos.db")
	configPath := filepath.Join(filepath.Dir(dbPath), "config", "config.toml")

	tests := []struct {
		name      string
		version   string
		buildType build.Type
		want      string
	}{
		{
			name:      "development with a version",
			version:   "v0.3.0-27-g3c4ec8e",
			buildType: build.Development,
			want:      "cronos version v0.3.0-27-g3c4ec8e (development build)\n",
		},
		{
			name:      "development without a version",
			version:   "",
			buildType: build.Development,
			want:      "cronos version dev\n",
		},
		{
			name:      "release with a version",
			version:   "v0.3.0",
			buildType: build.Release,
			want:      "cronos version v0.3.0\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stdout, code := versionOutput(t, dbPath, configPath, tc.version, tc.buildType, "--version")

			if code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if stdout != tc.want {
				t.Errorf("stdout = %q, want %q", stdout, tc.want)
			}
		})
	}
}
