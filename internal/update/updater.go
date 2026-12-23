package update

import (
	"context"
	"fmt"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/build"
	"golang.org/x/mod/semver"
)

// State is what the Update flow remembers on this machine. It holds no
// domain data: an Update never touches tracked time.
type State struct {
	// LastChecked is when the TUI last checked for an Update, or the zero
	// time if it never has.
	LastChecked time.Time
	// SkippedVersion is the release the user chose never to be offered,
	// such as "v0.4.0", or "" for none.
	SkippedVersion string
	// LastOpenedVersion is the version the TUI was last opened as, whose
	// Release Notes and earlier ones have been seen, or "" if none is
	// recorded yet.
	LastOpenedVersion string
	// ReleaseNotesVersion is the version an Update installed and saved
	// ReleaseNotes for, as Markdown, or "" for none saved.
	ReleaseNotesVersion, ReleaseNotes string
}

// Store keeps the Update state, such as in the database.
type Store interface {
	// UpdateState reads the Update state, empty until something is
	// recorded.
	UpdateState(ctx context.Context) (State, error)
	// RecordUpdateCheck records a check for an Update made at at.
	RecordUpdateCheck(ctx context.Context, at time.Time) error
	// SkipUpdate records version as never to be offered.
	SkipUpdate(ctx context.Context, version string) error
	// RecordVersionOpened records version as the one last opened, whose
	// Release Notes have been seen, and drops any saved Release Notes.
	RecordVersionOpened(ctx context.Context, version string) error
	// SaveReleaseNotes saves notes, the Release Notes to show when version
	// is first opened.
	SaveReleaseNotes(ctx context.Context, version, notes string) error
	// HasData reports whether the store's database is in use, rather than
	// freshly made.
	HasData(ctx context.Context) (bool, error)
}

// Config is what an Updater is made from.
type Config struct {
	// Build is whether the build this Updater is made for is a Release or
	// a Development build. Only a Release build gets one, however its
	// version reports.
	Build build.Type
	// Version is this build's version, as it reports it.
	Version string
	// API is the base URL of GitHub's REST API, where releases are looked
	// up.
	API string
	// Executable is the path of the running cronos binary, the one an
	// Update replaces.
	Executable string
	// Store keeps the Update state. Nil keeps and saves nothing, such as
	// for `cronos update` when no database exists.
	Store Store
	// Now reads the time. Nil means the real clock.
	Now func() time.Time
}

// Updater decides when to check for an Update, which to offer, which
// Release Notes to show, and installs Updates, for the build it is made
// for. It sets no time limits: callers put deadlines on the contexts they
// pass.
type Updater struct {
	current    string
	executable string
	store      Store
	now        func() time.Time
	checker    checker
	installer  installer
}

// checkInterval is how often the TUI checks for an Update at most.
const checkInterval = 24 * time.Hour

// saveNotesTimeout is how long saving the Release Notes after an Update
// waits for GitHub. The install's own context has no deadline, since a
// download may take a while, and the Update is done by then.
const saveNotesTimeout = 10 * time.Second

// New is the Updater for the build c describes. It reports false for a
// Development build, and for any other build with no release version:
// those never Update.
func New(c Config) (Updater, bool) {
	if c.Build == build.Development {
		return Updater{}, false
	}
	current, ok := ReleaseVersion(c.Version)
	if !ok {
		return Updater{}, false
	}
	now := c.Now
	if now == nil {
		now = time.Now
	}
	client := downloadClient()
	return Updater{
		current:    current,
		executable: c.Executable,
		store:      c.Store,
		now:        now,
		checker:    checker{api: c.API, client: client},
		installer:  installer{client: client, executable: c.Executable},
	}, true
}

// Current is the running version, in the form release tags take, such as
// "v0.3.0".
func (u Updater) Current() string { return u.current }

// Offer is an Update offered when the TUI opens.
type Offer struct {
	Release
	// CanReplace is whether the running binary can be replaced. When it
	// can't, the user has to run `cronos update` with the needed rights.
	CanReplace bool
}

// OfferOnLaunch is the Update to offer as the TUI opens, or nil for none:
// the newest release, unless it is the version skipped, or unless the
// last check was less than a day ago. Only a check that works is
// recorded, so a failed one is tried again next launch.
func (u Updater) OfferOnLaunch(ctx context.Context) (*Offer, error) {
	var state State
	if u.store != nil {
		var err error
		if state, err = u.store.UpdateState(ctx); err != nil {
			return nil, err
		}
	}
	if u.now().Sub(state.LastChecked) < checkInterval {
		return nil, nil
	}
	rel, err := u.checker.Check(ctx, u.current)
	if err != nil {
		return nil, err
	}
	if u.store != nil {
		// Failing to record it only means checking again next launch.
		_ = u.store.RecordUpdateCheck(ctx, u.now())
	}
	if rel == nil || rel.Tag == state.SkippedVersion {
		return nil, nil
	}
	return &Offer{Release: *rel, CanReplace: CanReplace(u.executable) == nil}, nil
}

// Check is the newest release, or nil when this version is the newest,
// for `cronos update`, which asks whenever it is run: it ignores when the
// TUI last checked and the version skipped, and records nothing.
func (u Updater) Check(ctx context.Context) (*Release, error) {
	return u.checker.Check(ctx, u.current)
}

// NotesToShow is the Release Notes to show as the TUI opens, in Markdown,
// and the version they are new in, this one, or false for none. They are
// shown when this version is newer than the one last opened: those an
// Update saved, or else fetched from GitHub. A database in use with no
// version recorded comes from before Release Notes, and is shown this
// version's. A fresh install shows none. When there are none to show,
// this version is recorded as opened. A failed fetch records nothing, so
// it is tried again next launch.
func (u Updater) NotesToShow(ctx context.Context) (version, notes string, ok bool) {
	if u.store == nil {
		return "", "", false
	}
	state, err := u.store.UpdateState(ctx)
	if err != nil {
		return "", "", false
	}
	after := state.LastOpenedVersion
	if after == "" {
		inUse, err := u.store.HasData(ctx)
		if err != nil {
			return "", "", false
		}
		if !inUse {
			_ = u.store.RecordVersionOpened(ctx, u.current)
			return "", "", false
		}
	} else if semver.Compare(u.current, after) <= 0 {
		return "", "", false
	}
	if state.ReleaseNotesVersion == u.current && state.ReleaseNotes != "" {
		return u.current, state.ReleaseNotes, true
	}
	notes, err = u.checker.ReleaseNotes(ctx, after, u.current)
	if err != nil {
		return "", "", false
	}
	if notes == "" {
		// No release has notes to show, such as a build not published.
		_ = u.store.RecordVersionOpened(ctx, u.current)
		return "", "", false
	}
	return u.current, notes, true
}

// NotesSeen records version as opened, once its Release Notes are shown,
// so they aren't shown again.
func (u Updater) NotesSeen(ctx context.Context, version string) error {
	if u.store == nil {
		return nil
	}
	return u.store.RecordVersionOpened(ctx, version)
}

// Skip records version as never to be offered when the TUI opens.
func (u Updater) Skip(ctx context.Context, version string) error {
	if u.store == nil {
		return nil
	}
	return u.store.SkipUpdate(ctx, version)
}

// Stage is a step of an Update's install.
type Stage int

const (
	// Downloading is the release's archive downloading.
	Downloading Stage = iota
	// SavingNotes is the release installed, too late to cancel, and its
	// Release Notes being saved for the new version to show.
	SavingNotes
)

// Progress is how far an Update's install has got.
type Progress struct {
	Stage Stage
	// Percent is how much of the download has arrived, or -1 when its size
	// isn't known.
	Percent int
	// Bytes is how many bytes of the download have arrived.
	Bytes int64
}

// Amount is how far the download has got, such as "45%" or "1.2 MB".
func (p Progress) Amount() string {
	if p.Percent >= 0 {
		return fmt.Sprintf("%d%%", p.Percent)
	}
	return fmt.Sprintf("%.1f MB", float64(p.Bytes)/1e6)
}

// Installed is how an Update that installed ended.
type Installed struct {
	// NotesErr is why the release's Release Notes couldn't be saved, or
	// nil. The Update itself worked, and the new version fetches its
	// Release Notes itself when none are saved.
	NotesErr error
}

// Install downloads rel, verifies it and replaces the running binary with
// it, then saves the Release Notes of the releases since the version last
// opened, for the new version to show when it first opens, even offline.
// It tells progress, when not nil, each change in the download's amount,
// then that the Release Notes are being saved. The binary is only
// replaced once the download is verified; a failure to install is the
// error, which leaves the binary working, and saves nothing. With no
// store, it saves no Release Notes.
func (u Updater) Install(ctx context.Context, rel Release, progress func(Progress)) (Installed, error) {
	if progress == nil {
		progress = func(Progress) {}
	}
	var last string
	err := u.installer.apply(ctx, rel, func(done, total int64) {
		p := Progress{Stage: Downloading, Percent: -1, Bytes: done}
		if total > 0 {
			p.Percent = int(done * 100 / total)
		}
		// Only a change that shows is told.
		if p.Amount() == last {
			return
		}
		last = p.Amount()
		progress(p)
	})
	if err != nil || u.store == nil {
		return Installed{}, err
	}
	progress(Progress{Stage: SavingNotes})
	ctx, cancel := context.WithTimeout(ctx, saveNotesTimeout)
	defer cancel()
	return Installed{NotesErr: u.saveNotes(ctx, rel.Tag)}, nil
}

// saveNotes saves the Release Notes of the release tag, just installed:
// those since the version the TUI was last opened as, or else since this
// one. It saves nothing when no release in between has any published.
func (u Updater) saveNotes(ctx context.Context, tag string) error {
	state, err := u.store.UpdateState(ctx)
	if err != nil {
		return err
	}
	notes, err := u.checker.ReleaseNotes(ctx, notesAfter(state.LastOpenedVersion, u.current), tag)
	if err != nil || notes == "" {
		return err
	}
	return u.store.SaveReleaseNotes(ctx, tag, notes)
}
