package cli_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/build"
	"github.com/Nakarmi23/cronos-time-keeper/internal/cli"
	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// release is one release as GitHub's REST API lists it.
type release struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	// Body is the release's Release Notes, in Markdown.
	Body string `json:"body,omitempty"`
}

// stableRelease is a published, non-pre-release release tagged tag.
func stableRelease(tag string) release {
	return release{TagName: tag, HTMLURL: releaseURL(tag)}
}

// releaseURL is the GitHub page of the release tagged tag.
func releaseURL(tag string) string {
	return "https://github.com/Nakarmi23/cronos-time-keeper/releases/tag/" + tag
}

// fakeGitHub is an httptest server standing in for GitHub's API, counting
// the requests it gets.
type fakeGitHub struct {
	*httptest.Server
	hits atomic.Int32
	// handler answers each request. Tests may swap it before the run.
	handler http.HandlerFunc
}

// serveGitHub starts a fakeGitHub that answers every request with handler.
func serveGitHub(t *testing.T, handler http.HandlerFunc) *fakeGitHub {
	t.Helper()
	gh := &fakeGitHub{handler: handler}
	gh.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gh.hits.Add(1)
		gh.handler(w, r)
	}))
	t.Cleanup(gh.Close)
	return gh
}

// newFakeGitHub serves releases as the repository's release list.
func newFakeGitHub(t *testing.T, releases ...release) *fakeGitHub {
	t.Helper()
	return serveGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/Nakarmi23/cronos-time-keeper/releases" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(releases)
	})
}

// newFailingGitHub answers every request with status.
func newFailingGitHub(t *testing.T, status int) *fakeGitHub {
	t.Helper()
	return serveGitHub(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	})
}

// updateRun is what one run of runAsVersion produced, along with the
// executable an Update would replace.
type updateRun struct {
	result
	executable string
}

// runAsVersion runs cronos with args as a build of version, talking to the
// GitHub API at api, with its own executable in a temp dir and no database
// yet.
func runAsVersion(t *testing.T, version, api string, args ...string) updateRun {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "cronos")
	if err := os.WriteFile(exe, []byte("current binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	return runAsVersionAt(t, version, api, exe, args...)
}

// tempExe writes a current binary in a temp dir and returns its path.
func tempExe(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "cronos")
	if err := os.WriteFile(exe, []byte("current binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

// runAsVersionAt is runAsVersion with its executable at exe.
func runAsVersionAt(t *testing.T, version, api, exe string, args ...string) updateRun {
	return runAsBuild(t, build.Release, version, api, exe, args...)
}

// runAsBuild is runAsVersionAt for a build of typ.
func runAsBuild(t *testing.T, typ build.Type, version, api, exe string, args ...string) updateRun {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "data", "cronos.db")
	var stdout, stderr bytes.Buffer
	r := updateRun{executable: exe}
	r.dbPath = dbPath
	r.configPath = filepath.Join(filepath.Dir(dbPath), "config", "config.toml")
	r.code = cli.Run(args, cli.Env{
		Stdin:      strings.NewReader(""),
		Stdout:     &stdout,
		Stderr:     &stderr,
		DBPath:     r.dbPath,
		ConfigPath: r.configPath,
		RunTUI: func(*service.Service, config.Config, string) error {
			r.tuiRuns++
			return nil
		},
		Version:    version,
		GitHubAPI:  api,
		Executable: exe,
		Build:      typ,
	})
	r.stdout, r.stderr = stdout.String(), stderr.String()
	return r
}

// assertBinaryUnchanged fails t if the run replaced its executable.
func assertBinaryUnchanged(t *testing.T, r updateRun) {
	t.Helper()
	got, err := os.ReadFile(r.executable)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "current binary" {
		t.Errorf("executable was replaced: %q", got)
	}
}

func TestUpdateCheckReportsNewerVersion(t *testing.T) {
	gh := newFakeGitHub(t, stableRelease("v0.4.0"), stableRelease("v0.3.0"))

	r := runAsVersion(t, "v0.3.0", gh.URL, "update", "--check")

	if r.code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "v0.4.0") || !strings.Contains(r.stdout, releaseURL("v0.4.0")) {
		t.Errorf("stdout does not show v0.4.0 and its release URL:\n%s", r.stdout)
	}
	assertBinaryUnchanged(t, r)
}

func TestUpdateCheckWhenUpToDate(t *testing.T) {
	gh := newFakeGitHub(t, stableRelease("v0.3.0"), stableRelease("v0.2.0"))

	r := runAsVersion(t, "v0.3.0", gh.URL, "update", "--check")

	if r.code != 0 {
		t.Errorf("exit code = %d, want 0; stderr: %s", r.code, r.stderr)
	}
	if r.stdout != "Already up to date (v0.3.0)\n" {
		t.Errorf("stdout = %q, want %q", r.stdout, "Already up to date (v0.3.0)\n")
	}
}

func TestUpdateCheckIgnoresDraftsAndPreReleases(t *testing.T) {
	gh := newFakeGitHub(t,
		release{TagName: "v0.6.0", HTMLURL: releaseURL("v0.6.0"), Draft: true},
		release{TagName: "v0.5.0", HTMLURL: releaseURL("v0.5.0"), Prerelease: true},
		release{TagName: "v0.5.0-rc.1", HTMLURL: releaseURL("v0.5.0-rc.1")},
		stableRelease("v0.4.0"),
		stableRelease("v0.3.0"),
	)

	r := runAsVersion(t, "v0.3.0", gh.URL, "update", "--check")

	if r.code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, releaseURL("v0.4.0")) {
		t.Errorf("stdout does not offer v0.4.0:\n%s", r.stdout)
	}
	for _, skipped := range []string{"v0.6.0", "v0.5.0"} {
		if strings.Contains(r.stdout, skipped) {
			t.Errorf("stdout offers %s, which is not a stable release:\n%s", skipped, r.stdout)
		}
	}
}

func TestUpdateCheckComparesVersionsAsSemver(t *testing.T) {
	gh := newFakeGitHub(t, stableRelease("v0.9.0"), stableRelease("v0.10.0"), stableRelease("v0.8.0"))

	r := runAsVersion(t, "v0.9.0", gh.URL, "update", "--check")

	if !strings.Contains(r.stdout, releaseURL("v0.10.0")) {
		t.Errorf("stdout does not offer v0.10.0 to v0.9.0:\n%s", r.stdout)
	}
}

// Release builds carry their version without the tag's "v", as GoReleaser
// sets it.
func TestUpdateCheckAcceptsVersionWithoutV(t *testing.T) {
	gh := newFakeGitHub(t, stableRelease("v0.3.0"))

	r := runAsVersion(t, "0.3.0", gh.URL, "update", "--check")

	if r.code != 0 || r.stdout != "Already up to date (v0.3.0)\n" {
		t.Errorf("exit %d, stdout %q; want 0 and %q", r.code, r.stdout, "Already up to date (v0.3.0)\n")
	}
}

func TestUpdateCheckRefusesDevBuild(t *testing.T) {
	gh := newFakeGitHub(t, stableRelease("v0.4.0"))

	r := runAsBuild(t, build.Development, "", gh.URL, tempExe(t), "update", "--check")

	if r.code != 1 {
		t.Errorf("exit code = %d, want 1", r.code)
	}
	if !strings.Contains(r.stderr, "Development builds don't Update") {
		t.Errorf("stderr does not explain that Development builds don't Update:\n%s", r.stderr)
	}
	if n := gh.hits.Load(); n != 0 {
		t.Errorf("contacted GitHub %d times, want 0", n)
	}
	assertBinaryUnchanged(t, r)
}

// TestADevelopmentBuildRefusesUpdate checks `cronos update` and
// `cronos update --check` refuse in any Development build, whether it has
// a release-looking version or none: exit 1, the refusal message, no
// contact to GitHub, and a binary left unchanged.
func TestADevelopmentBuildRefusesUpdate(t *testing.T) {
	tests := map[string]struct {
		version string
	}{
		"release-looking":    {version: "v0.3.0"},
		"a git describe one": {version: "v0.3.0-27-g3c4ec8e"},
		"no version":         {version: ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			for _, args := range [][]string{
				{"update"},
				{"update", "--check"},
			} {
				gh := newFakeGitHub(t, stableRelease("v0.4.0"))
				r := runAsBuild(t, build.Development, tc.version, gh.URL, tempExe(t), args...)

				if r.code != 1 {
					t.Errorf("%s: exit code = %d, want 1", args, r.code)
				}
				if !strings.Contains(r.stderr, "Development builds don't Update") {
					t.Errorf("%s: stderr does not explain that Development builds don't Update:\n%s", args, r.stderr)
				}
				if n := gh.hits.Load(); n != 0 {
					t.Errorf("%s: contacted GitHub %d times, want 0", args, n)
				}
				assertBinaryUnchanged(t, r)
			}
		})
	}
}

func TestUpdateCheckFailsOnServerError(t *testing.T) {
	gh := newFailingGitHub(t, http.StatusInternalServerError)

	r := runAsVersion(t, "v0.3.0", gh.URL, "update", "--check")

	if r.code != 1 {
		t.Errorf("exit code = %d, want 1", r.code)
	}
	if !strings.Contains(r.stderr, "checking for Updates") || !strings.Contains(r.stderr, "500") {
		t.Errorf("stderr does not explain the failed check with its status:\n%s", r.stderr)
	}
	assertBinaryUnchanged(t, r)
}

func TestUpdateCheckFailsWhenOffline(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.Close()

	r := runAsVersion(t, "v0.3.0", gh.URL, "update", "--check")

	if r.code != 1 {
		t.Errorf("exit code = %d, want 1", r.code)
	}
	if !strings.Contains(r.stderr, "can't reach GitHub") {
		t.Errorf("stderr does not say GitHub can't be reached:\n%s", r.stderr)
	}
}

func TestUpdateCheckCreatesNoFiles(t *testing.T) {
	gh := newFakeGitHub(t, stableRelease("v0.4.0"))

	r := runAsVersion(t, "v0.3.0", gh.URL, "update", "--check")

	if r.code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", r.code, r.stderr)
	}
	assertNoFiles(t, r.result)
}

func TestOtherCommandsNeverContactGitHub(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"status"},
		{"entry", "list"},
		{"client", "list"},
		{"config", "get", "default_currency"},
		{"--version"},
	} {
		t.Run(strings.Join(append([]string{"cronos"}, args...), " "), func(t *testing.T) {
			gh := newFakeGitHub(t, stableRelease("v0.4.0"))

			r := runAsVersion(t, "v0.3.0", gh.URL, args...)

			if r.code != 0 {
				t.Fatalf("exit code = %d, want 0; stderr: %s", r.code, r.stderr)
			}
			if n := gh.hits.Load(); n != 0 {
				t.Errorf("contacted GitHub %d times, want 0", n)
			}
		})
	}
}

func TestUpdateCheckExplainsRateLimit(t *testing.T) {
	gh := serveGitHub(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(http.StatusForbidden)
	})

	r := runAsVersion(t, "v0.3.0", gh.URL, "update", "--check")

	if r.code != 1 || !strings.Contains(r.stderr, "rate limit") {
		t.Errorf("exit %d, stderr %q; want 1 and an error naming GitHub's rate limit", r.code, r.stderr)
	}
}
