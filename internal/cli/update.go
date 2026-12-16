package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/update"
)

// errDevBuild is why a build with no release version, such as one built
// from source, refuses to Update.
var errDevBuild = errors.New("this is a dev build with no release version, and dev builds don't Update; install a release from https://github.com/" + update.Repo + "/releases")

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
			current, ok := update.ReleaseVersion(a.env.Version)
			if !ok {
				return errDevBuild
			}
			if !check {
				// Fail before contacting GitHub if the binary can't be replaced.
				if err := update.CanReplace(a.env.Executable); err != nil {
					return err
				}
			}
			checker := update.Checker{
				API:    a.env.GitHubAPI,
				Client: &http.Client{Timeout: 30 * time.Second},
			}
			rel, err := checker.Check(cmd.Context(), current)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if rel == nil {
				fmt.Fprintf(out, "Already up to date (%s)\n", current)
				return nil
			}
			if check {
				fmt.Fprintf(out, "Update available: %s → %s\n%s\n", current, rel.Tag, rel.URL)
				return nil
			}
			installer := update.Installer{Client: update.DownloadClient(), Executable: a.env.Executable}
			progress := newProgressLine(cmd.ErrOrStderr(), rel.Tag)
			err = installer.Apply(cmd.Context(), *rel, progress.show)
			progress.end()
			if err != nil {
				return err
			}
			a.saveReleaseNotes(cmd.Context(), checker, current, rel.Tag)
			fmt.Fprintf(out, "Updated to %s\n", rel.Tag)
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "only report whether a newer release exists")
	return cmd
}

// saveReleaseNotes saves the Release Notes of the release tag just
// installed over current, for the TUI to show when it next opens, even
// offline. It only writes to a database that exists already, so it
// never makes one, such as for another user under sudo. Failing only
// warns: the Update worked, and the TUI fetches the notes itself when
// none are saved.
func (a *app) saveReleaseNotes(ctx context.Context, checker update.Checker, current, tag string) {
	if _, err := os.Stat(a.env.DBPath); err != nil {
		return
	}
	err := func() error {
		svc, err := service.Open(a.env.DBPath)
		if err != nil {
			return err
		}
		defer svc.Close()
		st, err := svc.UpdateState(ctx)
		if err != nil {
			return err
		}
		return checker.SaveReleaseNotes(ctx, svc, st.LastOpenedVersion, current, tag)
	}()
	if err != nil {
		warn(a.env.Stderr, "couldn't save the Release Notes of %s; Cronos fetches them when it next opens: %v", tag, err)
	}
}

// progressLine shows how far a download of a release has got on one line
// of w, rewriting it as the download goes.
type progressLine struct {
	w       io.Writer
	tag     string
	last    string
	written bool
}

func newProgressLine(w io.Writer, tag string) *progressLine {
	return &progressLine{w: w, tag: tag}
}

func (p *progressLine) show(done, total int64) {
	amount := fmt.Sprintf("%.1f MB", float64(done)/1e6)
	if total > 0 {
		amount = fmt.Sprintf("%d%%", done*100/total)
	}
	if amount == p.last {
		return
	}
	p.last = amount
	p.written = true
	fmt.Fprintf(p.w, "\rDownloading %s… %s", p.tag, amount)
}

// end finishes the progress line, if one was shown.
func (p *progressLine) end() {
	if p.written {
		fmt.Fprintln(p.w)
	}
}
