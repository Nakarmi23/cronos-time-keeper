package update

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Asset is a file attached to a release, such as an archive or
// checksums.txt.
type Asset struct {
	Name string
	URL  string
}

// CanReplace reports why the binary at exe can't be replaced, or nil if an
// Update can replace it: its folder must be writable.
func CanReplace(exe string) error {
	if exe == "" {
		return errors.New("can't find the running cronos binary to replace")
	}
	dir := filepath.Dir(exe)
	f, err := os.CreateTemp(dir, ".cronos-update-*")
	if err != nil {
		return fmt.Errorf("an Update needs write access to %s; run `cronos update` as a user who can write there (e.g. `sudo cronos update`): %w", dir, err)
	}
	f.Close()
	os.Remove(f.Name())
	return nil
}

// downloadClient fetches releases and their files. A download may take a
// while on a slow connection, so only GitHub's answer, not the whole
// transfer, has a time limit; callers put deadlines on contexts.
func downloadClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 30 * time.Second
	return &http.Client{Transport: t}
}

// byteProgress is told how much of a download has arrived: done bytes of
// total, where total is -1 when the server doesn't say.
type byteProgress func(done, total int64)

// installer downloads releases and puts them in place of the binary at
// executable.
type installer struct {
	client     *http.Client
	executable string
}

// apply downloads rel's archive for this OS and CPU, verifies it against
// rel's checksums.txt and replaces the binary at executable with the one
// inside. The binary is only touched once the new one is fully downloaded
// and verified, and any failure leaves the original working.
func (in installer) apply(ctx context.Context, rel Release, progress byteProgress) error {
	// Callers may have checked this already, but the folder can change
	// before the download starts.
	if err := CanReplace(in.executable); err != nil {
		return err
	}
	name := ArchiveName(rel.Tag, runtime.GOOS, runtime.GOARCH)
	archiveURL, ok := rel.asset(name)
	if !ok {
		return fmt.Errorf("release %s has no build for %s/%s (%s)", rel.Tag, runtime.GOOS, runtime.GOARCH, name)
	}
	sumsURL, ok := rel.asset("checksums.txt")
	if !ok {
		return fmt.Errorf("release %s has no checksums.txt to verify the download with", rel.Tag)
	}

	sums, err := in.download(ctx, sumsURL, nil)
	if err != nil {
		return fmt.Errorf("downloading checksums.txt: %w", err)
	}
	want, err := checksumOf(sums, name)
	if err != nil {
		return err
	}
	archive, err := in.download(ctx, archiveURL, progress)
	if err != nil {
		return fmt.Errorf("downloading %s: %w", name, err)
	}
	if got := sha256.Sum256(archive); hex.EncodeToString(got[:]) != want {
		return fmt.Errorf("%s doesn't match its checksum in checksums.txt, so it wasn't installed; the download may be corrupted, try again", name)
	}
	binary, err := extractBinary(name, archive)
	if err != nil {
		return err
	}
	// The last chance to cancel: from here the binary is replaced.
	if err := ctx.Err(); err != nil {
		return err
	}
	return replace(in.executable, binary)
}

// ArchiveName is the name GoReleaser gives the archive of the release
// tagged tag for goos and goarch. Installed copies rely on it: see
// .goreleaser.yaml.
func ArchiveName(tag, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("cronos_%s_%s_%s%s", strings.TrimPrefix(tag, "v"), goos, goarch, ext)
}

func (r Release) asset(name string) (string, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a.URL, true
		}
	}
	return "", false
}

// download fetches url whole, telling progress how much has arrived.
func (in installer) download(ctx context.Context, url string, progress byteProgress) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := in.client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("can't reach GitHub: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var body io.Reader = resp.Body
	if progress != nil {
		body = &progressReader{r: resp.Body, total: resp.ContentLength, progress: progress}
		progress(0, resp.ContentLength)
	}
	return io.ReadAll(body)
}

type progressReader struct {
	r        io.Reader
	done     int64
	total    int64
	progress byteProgress
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.done += int64(n)
		p.progress(p.done, p.total)
	}
	return n, err
}

// checksumOf finds the SHA-256 sum of the file name in sums, the contents of
// a checksums.txt ("<hex sum>  <name>" per line).
func checksumOf(sums []byte, name string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("checksums.txt has no checksum for %s, so it can't be verified", name)
}

// extractBinary returns the cronos binary inside archive, the file named
// name.
func extractBinary(name string, archive []byte) ([]byte, error) {
	binary := "cronos"
	if strings.HasSuffix(name, ".zip") {
		binary = "cronos.exe"
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, fmt.Errorf("opening %s: %w", name, err)
		}
		for _, f := range zr.File {
			if path.Base(f.Name) != binary || f.FileInfo().IsDir() {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("opening %s in %s: %w", binary, name, err)
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
		return nil, fmt.Errorf("%s holds no %s", name, binary)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", name, err)
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s holds no %s", name, binary)
		}
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", name, err)
		}
		if hdr.Typeflag == tar.TypeReg && path.Base(hdr.Name) == binary {
			return io.ReadAll(tr)
		}
	}
}

// replace puts binary in place of the file at exe. It writes binary to a
// temporary file in the same folder and renames it over exe, so exe is
// never half-written. On Windows, which can't overwrite a running program,
// exe is first renamed aside; RemoveLeftovers removes that copy on a later
// launch.
func replace(exe string, binary []byte) (err error) {
	mode := os.FileMode(0o755)
	if info, err := os.Stat(exe); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := writeTemp(filepath.Dir(exe), binary, mode)
	if err != nil {
		return fmt.Errorf("writing the new binary: %w", err)
	}
	defer func() {
		if err != nil {
			os.Remove(tmp)
		}
	}()

	if runtime.GOOS != "windows" {
		if err := os.Rename(tmp, exe); err != nil {
			return fmt.Errorf("replacing %s: %w", exe, err)
		}
		return nil
	}

	aside := exe + "." + randomHex() + ".old"
	if err := os.Rename(exe, aside); err != nil {
		return fmt.Errorf("moving %s aside: %w", exe, err)
	}
	if err := os.Rename(tmp, exe); err != nil {
		if restoreErr := os.Rename(aside, exe); restoreErr != nil {
			return fmt.Errorf("replacing %s: %w; and the original couldn't be put back from %s: %v", exe, err, aside, restoreErr)
		}
		return fmt.Errorf("replacing %s: %w", exe, err)
	}
	// The aside copy is still running on Windows, so this usually fails
	// and RemoveLeftovers removes it on a later launch.
	os.Remove(aside)
	return nil
}

// writeTemp writes binary with mode to a new temporary file in dir and
// returns its path. It leaves no file behind when it fails.
func writeTemp(dir string, binary []byte, mode os.FileMode) (string, error) {
	f, err := os.CreateTemp(dir, ".cronos-update-*")
	if err != nil {
		return "", err
	}
	_, err = f.Write(binary)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(f.Name(), mode)
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// RemoveLeftovers removes the copies of the binary at exe that an Update
// on Windows renamed aside (exe.<random>.old), now that they no longer run.
// It ignores what it can't remove. Elsewhere an Update leaves no such
// copies, so it does nothing.
func RemoveLeftovers(exe string) {
	if exe == "" || runtime.GOOS != "windows" {
		return
	}
	dir, base := filepath.Split(exe)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, base+".") && strings.HasSuffix(name, ".old") && !e.IsDir() {
			os.Remove(filepath.Join(dir, name))
		}
	}
}

func randomHex() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
