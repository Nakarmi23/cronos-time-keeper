package cli

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"github.com/Nakarmi23/cronos-time-keeper/internal/update"
)

// errDevBuild is why a build with no release version, such as one built
// from source, refuses to Update.
var errDevBuild = errors.New("this is a dev build with no release version, and dev builds don't Update; install a release from https://github.com/" + update.Repo + "/releases")

func (a *app) newUpdateCmd() *cobra.Command {
	var check bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Check for a newer release of Cronos (--check)",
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
				return errors.New("installing an Update isn't available yet; run `cronos update --check` to see whether one exists")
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
			fmt.Fprintf(out, "Update available: %s → %s\n%s\n", current, rel.Tag, rel.URL)
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "only report whether a newer release exists")
	return cmd
}
