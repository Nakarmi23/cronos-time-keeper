package cli_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/cli"
	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// releaseAsset is a file attached to a release in GitHub's REST API.
type releaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// releaseWithAssets is a release as GitHub's REST API lists it, with its
// files.
type releaseWithAssets struct {
	release
	Assets []releaseAsset `json:"assets"`
}

// publishedRelease is a stable release whose archive for this OS and CPU
// holds a cronos binary with the content binary.
type publishedRelease struct {
	tag    string
	binary string
	// badChecksum publishes a checksums.txt whose sum for the archive is
	// wrong, as for a corrupted or tampered download.
	badChecksum bool
	// notes is the release's Release Notes, in Markdown.
	notes string
}

// archiveName is the name GoReleaser gives the archive of tag for this OS
// and CPU.
func archiveName(tag string) string {
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("cronos_%s_%s_%s%s", strings.TrimPrefix(tag, "v"), runtime.GOOS, runtime.GOARCH, ext)
}

// binaryName is the name of the cronos binary inside a release archive.
func binaryName() string {
	if runtime.GOOS == "windows" {
		return "cronos.exe"
	}
	return "cronos"
}

// buildArchive packs a cronos binary with the content binary, next to the
// LICENSE and README GoReleaser adds, in this OS's archive format.
func buildArchive(t *testing.T, binary string) []byte {
	t.Helper()
	files := []struct{ name, body string }{
		{"LICENSE", "license"},
		{"README.md", "readme"},
		{binaryName(), binary},
	}
	var buf bytes.Buffer
	if runtime.GOOS == "windows" {
		zw := zip.NewWriter(&buf)
		for _, f := range files {
			w, err := zw.Create(f.name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte(f.body)); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		hdr := &tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.body)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// newReleasesGitHub serves releases as GitHub would: the release list,
// each release's archive for this OS and CPU, and its checksums.txt.
func newReleasesGitHub(t *testing.T, releases ...publishedRelease) *fakeGitHub {
	t.Helper()
	files := map[string][]byte{}
	var gh *fakeGitHub
	gh = serveGitHub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/Nakarmi23/cronos-time-keeper/releases" {
			var list []releaseWithAssets
			for _, rel := range releases {
				dl := gh.URL + "/download/" + rel.tag + "/"
				list = append(list, releaseWithAssets{
					release: release{TagName: rel.tag, HTMLURL: releaseURL(rel.tag), Body: rel.notes},
					Assets: []releaseAsset{
						{Name: archiveName(rel.tag), BrowserDownloadURL: dl + archiveName(rel.tag)},
						{Name: "checksums.txt", BrowserDownloadURL: dl + "checksums.txt"},
					},
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(list)
			return
		}
		body, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	})
	for _, rel := range releases {
		archive := buildArchive(t, rel.binary)
		sum := sha256.Sum256(archive)
		if rel.badChecksum {
			sum = sha256.Sum256([]byte("something else"))
		}
		dir := "/download/" + rel.tag + "/"
		files[dir+archiveName(rel.tag)] = archive
		files[dir+"checksums.txt"] = fmt.Appendf(nil,
			"%s  cronos_%s_other_os.tar.gz\n%s  %s\n",
			strings.Repeat("0", 64), strings.TrimPrefix(rel.tag, "v"), hex.EncodeToString(sum[:]), archiveName(rel.tag))
	}
	return gh
}

// assertBinaryIs fails t unless the run's executable now holds want.
func assertBinaryIs(t *testing.T, r updateRun, want string) {
	t.Helper()
	got, err := os.ReadFile(r.executable)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("executable holds %q, want %q", got, want)
	}
}

func TestUpdateInstallsNewestRelease(t *testing.T) {
	gh := newReleasesGitHub(t,
		publishedRelease{tag: "v0.5.0", binary: "cronos v0.5.0"},
		publishedRelease{tag: "v0.4.0", binary: "cronos v0.4.0"},
		publishedRelease{tag: "v0.3.0", binary: "cronos v0.3.0"},
	)

	r := runAsVersion(t, "v0.3.0", gh.URL, "update")

	if r.code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", r.code, r.stderr)
	}
	if r.stdout != "Updated to v0.5.0\n" {
		t.Errorf("stdout = %q, want %q", r.stdout, "Updated to v0.5.0\n")
	}
	if !strings.Contains(r.stderr, "100%") {
		t.Errorf("stderr shows no download progress:\n%s", r.stderr)
	}
	assertBinaryIs(t, r, "cronos v0.5.0")
	if info, err := os.Stat(r.executable); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		t.Errorf("installed binary is not executable: %v", info.Mode())
	}
	assertOnlyExecutable(t, r)
}

func TestUpdateRefusesAChecksumMismatch(t *testing.T) {
	gh := newReleasesGitHub(t, publishedRelease{tag: "v0.4.0", binary: "tampered", badChecksum: true})

	r := runAsVersion(t, "v0.3.0", gh.URL, "update")

	if r.code != 1 {
		t.Errorf("exit code = %d, want 1", r.code)
	}
	if !strings.Contains(r.stderr, "checksum") {
		t.Errorf("stderr does not explain the checksum mismatch:\n%s", r.stderr)
	}
	if strings.Contains(r.stdout, "Updated") {
		t.Errorf("stdout claims an Update:\n%s", r.stdout)
	}
	assertBinaryUnchanged(t, r)
	assertOnlyExecutable(t, r)
}

// assertOnlyExecutable fails t if anything but the executable is left in
// its folder, such as a half-written temporary file.
func assertOnlyExecutable(t *testing.T, r updateRun) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(r.executable))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != filepath.Base(r.executable) {
			t.Errorf("left %s next to the executable", e.Name())
		}
	}
}

func TestUpdateNeedsWriteAccessToTheBinaryFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows doesn't honour a read-only folder mode")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only folder")
	}
	gh := newReleasesGitHub(t, publishedRelease{tag: "v0.4.0", binary: "cronos v0.4.0"})
	exe := filepath.Join(t.TempDir(), "bin", "cronos")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("current binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(exe), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(exe), 0o755) })

	r := runAsVersionAt(t, "v0.3.0", gh.URL, exe, "update")

	if r.code != 1 {
		t.Errorf("exit code = %d, want 1", r.code)
	}
	if !strings.Contains(r.stderr, "write access") || !strings.Contains(r.stderr, filepath.Dir(exe)) || !strings.Contains(r.stderr, "sudo") {
		t.Errorf("stderr does not say write access to %s is needed (e.g. sudo):\n%s", filepath.Dir(exe), r.stderr)
	}
	if n := gh.hits.Load(); n != 0 {
		t.Errorf("contacted GitHub %d times before finding it can't install, want 0", n)
	}
	assertBinaryUnchanged(t, r)
}

func TestUpdateWhenAlreadyUpToDate(t *testing.T) {
	gh := newReleasesGitHub(t,
		publishedRelease{tag: "v0.4.0", binary: "cronos v0.4.0"},
		publishedRelease{tag: "v0.3.0", binary: "cronos v0.3.0"},
	)

	r := runAsVersion(t, "v0.4.0", gh.URL, "update")

	if r.code != 0 {
		t.Errorf("exit code = %d, want 0; stderr: %s", r.code, r.stderr)
	}
	if r.stdout != "Already up to date (v0.4.0)\n" {
		t.Errorf("stdout = %q, want %q", r.stdout, "Already up to date (v0.4.0)\n")
	}
	assertBinaryUnchanged(t, r)
	assertOnlyExecutable(t, r)
}

func TestUpdateRefusesADevBuild(t *testing.T) {
	gh := newReleasesGitHub(t, publishedRelease{tag: "v0.4.0", binary: "cronos v0.4.0"})

	r := runAsVersion(t, "", gh.URL, "update")

	if r.code != 1 || !strings.Contains(r.stderr, "Development builds don't Update") {
		t.Errorf("exit %d, stderr %q; want 1 and an error saying Development builds don't Update", r.code, r.stderr)
	}
	if n := gh.hits.Load(); n != 0 {
		t.Errorf("contacted GitHub %d times, want 0", n)
	}
	assertBinaryUnchanged(t, r)
}

func TestUpdateFailsWhenOffline(t *testing.T) {
	gh := newReleasesGitHub(t)
	gh.Close()

	r := runAsVersion(t, "v0.3.0", gh.URL, "update")

	if r.code != 1 || !strings.Contains(r.stderr, "can't reach GitHub") {
		t.Errorf("exit %d, stderr %q; want 1 and an error saying GitHub can't be reached", r.code, r.stderr)
	}
	assertBinaryUnchanged(t, r)
}

func TestUpdateFailsWhenTheDownloadFails(t *testing.T) {
	gh := newReleasesGitHub(t, publishedRelease{tag: "v0.4.0", binary: "cronos v0.4.0"})
	// The release is listed, but its files are gone.
	listReleases := gh.handler
	gh.handler = func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/download/") {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		listReleases(w, r)
	}

	r := runAsVersion(t, "v0.3.0", gh.URL, "update")

	if r.code != 1 || !strings.Contains(r.stderr, "502") {
		t.Errorf("exit %d, stderr %q; want 1 and an error with GitHub's status", r.code, r.stderr)
	}
	assertBinaryUnchanged(t, r)
	assertOnlyExecutable(t, r)
}

func TestUpdateRemovesACopyLeftAsideByAnEarlierUpdate(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only an Update on Windows moves the running copy aside")
	}
	gh := newReleasesGitHub(t)
	exe := filepath.Join(t.TempDir(), "cronos")
	if err := os.WriteFile(exe, []byte("current binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	leftover := exe + ".0123456789abcdef.old"
	if err := os.WriteFile(leftover, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	r := runAsVersionAt(t, "v0.4.0", gh.URL, exe, "--version")

	if r.code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", r.code, r.stderr)
	}
	assertOnlyExecutable(t, r)
}

func TestUpdateIgnoresTheTUIsCheckSettingWindowAndSkippedVersion(t *testing.T) {
	gh := newReleasesGitHub(t, publishedRelease{tag: "v0.4.0", binary: "cronos v0.4.0"})
	dir := t.TempDir()
	dbPath, configPath := filepath.Join(dir, "cronos.db"), filepath.Join(dir, "config.toml")
	if err := config.Save(configPath, config.Config{CheckForUpdates: "false"}); err != nil {
		t.Fatal(err)
	}
	svc, err := service.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := svc.RecordUpdateCheck(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := svc.SkipUpdate(ctx, "v0.4.0"); err != nil {
		t.Fatal(err)
	}
	svc.Close()
	exe := filepath.Join(t.TempDir(), "cronos")
	if err := os.WriteFile(exe, []byte("current binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	code := cli.Run([]string{"update"}, cli.Env{
		Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
		DBPath: dbPath, ConfigPath: configPath,
		Version: "v0.3.0", GitHubAPI: gh.URL, Executable: exe,
	})

	if code != 0 || stdout.String() != "Updated to v0.4.0\n" {
		t.Errorf("cronos update = %d, %q (stderr %q), want it to install v0.4.0", code, stdout.String(), stderr.String())
	}
	if got, _ := os.ReadFile(exe); string(got) != "cronos v0.4.0" {
		t.Errorf("executable holds %q, want the v0.4.0 binary", got)
	}
}

// openedAs makes a database at dbPath in use, with a Client, last opened
// in the TUI as version.
func openedAs(t *testing.T, dbPath, version string) {
	t.Helper()
	svc, err := service.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	ctx := context.Background()
	if _, err := svc.CreateClient(ctx, service.NewClient{Name: "Acme", Currency: "EUR"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordVersionOpened(ctx, version); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateSavesTheReleaseNotesSinceTheVersionLastOpened(t *testing.T) {
	gh := newReleasesGitHub(t,
		publishedRelease{tag: "v0.5.0", binary: "cronos v0.5.0", notes: "### Features\n\n* reports"},
		publishedRelease{tag: "v0.4.0", binary: "cronos v0.4.0", notes: "### Features\n\n* Updates"},
		publishedRelease{tag: "v0.3.0", binary: "cronos v0.3.0", notes: "### Features\n\n* old news"},
		publishedRelease{tag: "v0.2.0", binary: "cronos v0.2.0", notes: "### Features\n\n* older news"},
	)
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cronos.db")
	// The TUI was last opened as v0.2.0, and v0.3.0 installed since by
	// other means.
	openedAs(t, dbPath, "v0.2.0")
	exe := filepath.Join(t.TempDir(), "cronos")
	if err := os.WriteFile(exe, []byte("current binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	code := cli.Run([]string{"update"}, cli.Env{
		Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
		DBPath: dbPath, ConfigPath: filepath.Join(dir, "config.toml"),
		Version: "v0.3.0", GitHubAPI: gh.URL, Executable: exe,
	})

	if code != 0 {
		t.Fatalf("cronos update = %d, stderr %q", code, stderr.String())
	}
	svc, err := service.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	st, err := svc.UpdateState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.ReleaseNotesVersion != "v0.5.0" {
		t.Errorf("Release Notes saved for %q, want v0.5.0", st.ReleaseNotesVersion)
	}
	notes := st.ReleaseNotes
	for _, want := range []string{"v0.5.0", "reports", "v0.4.0", "Updates", "v0.3.0", "old news"} {
		if !strings.Contains(notes, want) {
			t.Errorf("saved Release Notes lack %q:\n%s", want, notes)
		}
	}
	if strings.Contains(notes, "older news") {
		t.Errorf("saved Release Notes include v0.2.0's, opened before:\n%s", notes)
	}
	if i, j := strings.Index(notes, "reports"), strings.Index(notes, "Updates"); i > j {
		t.Errorf("saved Release Notes aren't newest first:\n%s", notes)
	}
}

func TestUpdateMakesNoDatabaseToSaveReleaseNotesIn(t *testing.T) {
	gh := newReleasesGitHub(t, publishedRelease{tag: "v0.4.0", binary: "cronos v0.4.0", notes: "* Updates"})

	r := runAsVersion(t, "v0.3.0", gh.URL, "update")

	if r.code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", r.code, r.stderr)
	}
	if _, err := os.Stat(r.dbPath); !os.IsNotExist(err) {
		t.Errorf("cronos update made a database at %s", r.dbPath)
	}
}
