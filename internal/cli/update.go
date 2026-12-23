package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/update"
)

// errDevBuild is why a Development build refuses to Update.
var errDevBuild = errors.New("Development builds don't Update; run make update-sandbox to try Updates, or install a release from https://github.com/" + update.Repo + "/releases") //nolint:staticcheck // "Development build" is a defined term, capitalised on purpose

// updateTimeout is how long `cronos update` waits for GitHub to list its
// releases.
const updateTimeout = 30 * time.Second

func (a *app) newUpdateCmd() *cobra.Command {
	var check bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Install the newest release of Cronos, or only check for one (--check)",
		Args:  cobra.NoArgs,
		// Updates never touch tracked time or settings, so this needs
		// neither the config nor the database.
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
		RunE: func(cmd *cobra.Command, _ []string) error {
			updater, ok := a.updater(nil)
			if !ok {
				return errDevBuild
			}
			if !check {
				// Fail before contacting GitHub if the binary can't be replaced.
				if err := update.CanReplace(a.env.Executable); err != nil {
					return err
				}
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), updateTimeout)
			rel, err := updater.Check(ctx)
			cancel()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			current := updater.Current()
			if rel == nil {
				fmt.Fprintf(out, "Already up to date (%s)\n", current)
				return nil
			}
			if check {
				fmt.Fprintf(out, "Update available: %s → %s\n%s\n", current, rel.Tag, rel.URL)
				return nil
			}
			store, closeStore, storeErr := a.notesStore()
			defer closeStore()
			updater, _ = a.updater(store)
			progress := newProgressLine(cmd.ErrOrStderr(), rel.Tag)
			installed, err := updater.Install(cmd.Context(), *rel, progress.show)
			progress.end()
			if err != nil {
				return err
			}
			if notesErr := cmp.Or(storeErr, installed.NotesErr); notesErr != nil {
				warn(a.env.Stderr, "couldn't save the Release Notes of %s; Cronos fetches them when it next opens: %v", rel.Tag, notesErr)
			}
			fmt.Fprintf(out, "Updated to %s\n", rel.Tag)
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "only report whether a newer release exists")
	return cmd
}

// updater is the Updater for this build, keeping its state in store, or
// false for a dev build.
func (a *app) updater(store update.Store) (update.Updater, bool) {
	return update.New(update.Config{
		Build:      a.env.Build,
		Version:    a.env.Version,
		API:        a.env.GitHubAPI,
		Executable: a.env.Executable,
		Store:      store,
		Now:        a.env.Now,
	})
}

// notesStore is where an Update saves the Release Notes of the release
// it installs, for the TUI to show when it next opens, even offline, and
// what closes it. It is nil when no database exists, so an Update never
// makes one, such as for another user under sudo, or when it can't be
// opened, with why.
func (a *app) notesStore() (update.Store, func(), error) {
	if _, err := os.Stat(a.env.DBPath); err != nil {
		return nil, func() {}, nil
	}
	svc, err := service.Open(a.env.DBPath)
	if err != nil {
		return nil, func() {}, err
	}
	return svc, func() { svc.Close() }, nil
}

// progressLine shows how far a download of a release has got on one line
// of w, rewriting it as the download goes.
type progressLine struct {
	w       io.Writer
	tag     string
	written bool
}

func newProgressLine(w io.Writer, tag string) *progressLine {
	return &progressLine{w: w, tag: tag}
}

// show shows progress: the download's amount, rewriting the line, until
// the release is installed, which ends it.
func (p *progressLine) show(progress update.Progress) {
	if progress.Stage != update.Downloading {
		p.end()
		return
	}
	p.written = true
	fmt.Fprintf(p.w, "\rDownloading %s… %s", p.tag, progress.Amount())
}

// end finishes the progress line, if one is shown.
func (p *progressLine) end() {
	if p.written {
		fmt.Fprintln(p.w)
		p.written = false
	}
}
