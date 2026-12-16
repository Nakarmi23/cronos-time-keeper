// Package updatetest fakes GitHub for tests of the Update flow: the
// repository's release list, each release's archive for this OS and CPU
// and its checksums.txt. It is for tests only.
package updatetest

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/update"
)

// Release is a release to publish.
type Release struct {
	Tag string
	// Binary is the content of the cronos binary in its archive.
	Binary string
	// Notes is the release's Release Notes, in Markdown.
	Notes string
	// Draft and Prerelease mark a release Updates must ignore.
	Draft, Prerelease bool
	// BadChecksum publishes a checksums.txt whose sum for the archive is
	// wrong, as for a corrupted or tampered download.
	BadChecksum bool
}

// ReleaseURL is the GitHub page of the release tagged tag.
func ReleaseURL(tag string) string {
	return "https://github.com/" + update.Repo + "/releases/tag/" + tag
}

// GitHub is an httptest server standing in for GitHub, counting the
// requests it gets.
type GitHub struct {
	*httptest.Server
	hits    atomic.Int32
	handler http.HandlerFunc
}

// Hits is how many requests GitHub has had.
func (gh *GitHub) Hits() int { return int(gh.hits.Load()) }

func serve(t testing.TB, handler http.HandlerFunc) *GitHub {
	t.Helper()
	gh := &GitHub{handler: handler}
	gh.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gh.hits.Add(1)
		gh.handler(w, r)
	}))
	t.Cleanup(gh.Close)
	return gh
}

// Failing answers every request with status, as GitHub does when it is
// down.
func Failing(t testing.TB, status int) *GitHub {
	t.Helper()
	return serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
}

// Offline is the address of a GitHub that can't be reached.
func Offline(t testing.TB) string {
	t.Helper()
	gh := Failing(t, http.StatusOK)
	gh.Close()
	return gh.URL
}

// Serve publishes releases as GitHub would.
func Serve(t testing.TB, releases ...Release) *GitHub {
	t.Helper()
	type asset struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	}
	type apiRelease struct {
		TagName    string  `json:"tag_name"`
		HTMLURL    string  `json:"html_url"`
		Draft      bool    `json:"draft"`
		Prerelease bool    `json:"prerelease"`
		Body       string  `json:"body"`
		Assets     []asset `json:"assets"`
	}
	files := map[string][]byte{}
	var gh *GitHub
	gh = serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/"+update.Repo+"/releases" {
			var list []apiRelease
			for _, rel := range releases {
				dl := gh.URL + "/download/" + rel.Tag + "/"
				name := update.ArchiveName(rel.Tag, runtime.GOOS, runtime.GOARCH)
				list = append(list, apiRelease{
					TagName: rel.Tag, HTMLURL: ReleaseURL(rel.Tag),
					Draft: rel.Draft, Prerelease: rel.Prerelease, Body: rel.Notes,
					Assets: []asset{
						{Name: name, BrowserDownloadURL: dl + name},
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
		name := update.ArchiveName(rel.Tag, runtime.GOOS, runtime.GOARCH)
		archive := buildArchive(t, rel.Binary)
		sum := sha256.Sum256(archive)
		if rel.BadChecksum {
			sum = sha256.Sum256([]byte("something else"))
		}
		files["/download/"+rel.Tag+"/"+name] = archive
		files["/download/"+rel.Tag+"/checksums.txt"] = fmt.Appendf(nil, "%s  %s\n", hex.EncodeToString(sum[:]), name)
	}
	return gh
}

// buildArchive packs a cronos binary with the content binary in this OS's
// archive format.
func buildArchive(t testing.TB, binary string) []byte {
	t.Helper()
	var buf bytes.Buffer
	if runtime.GOOS == "windows" {
		zw := zip.NewWriter(&buf)
		w, err := zw.Create("cronos.exe")
		if err == nil {
			_, err = w.Write([]byte(binary))
		}
		if err == nil {
			err = zw.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	err := tw.WriteHeader(&tar.Header{Name: "cronos", Mode: 0o755, Size: int64(len(binary)), Typeflag: tar.TypeReg})
	if err == nil {
		_, err = tw.Write([]byte(binary))
	}
	if err == nil {
		err = tw.Close()
	}
	if err == nil {
		err = gz.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
