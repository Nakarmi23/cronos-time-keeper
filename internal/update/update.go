// Package update finds newer releases of Cronos on GitHub.
// It knows nothing of the terminal UI or the command line: both call it.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/mod/semver"
)

// Repo is the GitHub repository Cronos is released from.
const Repo = "Nakarmi23/cronos-time-keeper"

// DefaultAPI is GitHub's REST API, where releases are looked up.
const DefaultAPI = "https://api.github.com"

// Release is one stable release of Cronos.
type Release struct {
	// Tag is the release's version, such as "v0.4.0".
	Tag string
	// URL is the release's page on GitHub.
	URL string
	// Assets are the files attached to the release.
	Assets []Asset
}

// ReleaseVersion is version, as a build reports it, in the form release
// tags take ("0.3.0" becomes "v0.3.0"). It reports false for a build whose
// version isn't a release version, such as a dev build with none: those
// never Update.
func ReleaseVersion(version string) (string, bool) {
	if version == "" {
		return "", false
	}
	if !strings.HasPrefix(version, "v") {
		version = "v" + version
	}
	return version, semver.IsValid(version)
}

// Checker looks up releases on the GitHub API at API.
type Checker struct {
	API    string
	Client *http.Client
}

// Check returns the newest stable release newer than current, or nil when
// current is the newest. current is a version from ReleaseVersion.
func (c Checker) Check(ctx context.Context, current string) (*Release, error) {
	releases, err := c.releases(ctx)
	if err != nil {
		return nil, fmt.Errorf("checking for Updates: %w", err)
	}
	var newest *Release
	for _, r := range releases {
		if !r.stable() || semver.Compare(r.TagName, current) <= 0 {
			continue
		}
		if newest == nil || semver.Compare(r.TagName, newest.Tag) > 0 {
			newest = r.release()
		}
	}
	return newest, nil
}

// apiRelease is the part of a release in GitHub's API that Cronos reads.
type apiRelease struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func (r apiRelease) release() *Release {
	rel := &Release{Tag: r.TagName, URL: r.HTMLURL}
	for _, a := range r.Assets {
		rel.Assets = append(rel.Assets, Asset{Name: a.Name, URL: a.BrowserDownloadURL})
	}
	return rel
}

// stable reports whether r is published, not marked a pre-release, and
// tagged with a release version: a tag such as v0.5.0-rc.1 is a
// pre-release even when GitHub isn't told so.
func (r apiRelease) stable() bool {
	return !r.Draft && !r.Prerelease && semver.IsValid(r.TagName) && semver.Prerelease(r.TagName) == ""
}

func (c Checker) releases(ctx context.Context) ([]apiRelease, error) {
	url := c.API + "/repos/" + Repo + "/releases?per_page=100"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("can't reach GitHub: %w", err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("X-RateLimit-Remaining") == "0" &&
		(resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests) {
		return nil, errors.New("GitHub's rate limit for this network is used up; try again later")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var releases []apiRelease
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, fmt.Errorf("reading GitHub's list of releases: %w", err)
	}
	return releases, nil
}
