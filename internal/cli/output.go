package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// emptyCell stands in for an empty value in human output.
const emptyCell = "—"

func newTable(w io.Writer) *tabwriter.Writer {
	return tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
}

// addJSONFlag registers --json on cmd, which switches its output from human
// text to the stable JSON shape.
func addJSONFlag(cmd *cobra.Command, asJSON *bool) {
	cmd.Flags().BoolVar(asJSON, "json", false, "print JSON instead of a table")
}

// addArchivedFlag registers --archived on a list command, which includes
// archived items alongside active ones.
func addArchivedFlag(cmd *cobra.Command, include *bool) {
	cmd.Flags().BoolVar(include, "archived", false, "include archived items, with a STATUS column")
}

// addYesFlag registers --yes on a command that asks for confirmation, which
// skips the question. Without a terminal to ask on, it is required.
func addYesFlag(cmd *cobra.Command, yes *bool) {
	cmd.Flags().BoolVarP(yes, "yes", "y", false, "don't ask for confirmation (required when stdin is not a terminal)")
}

// confirmDelete asks on stderr whether to permanently delete what, and
// fails unless the answer is yes. Without a terminal to ask on, it fails
// straight away, so a script never deletes anything without --yes.
func (a *app) confirmDelete(cmd *cobra.Command, what string) error {
	if !a.env.StdinIsTerminal {
		return fmt.Errorf("not deleting %s: stdin is not a terminal to confirm on; pass --yes", what)
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "Delete %s permanently? [y/N] ", what)
	answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	}
	return errors.New("not confirmed; nothing was deleted")
}

// archiveStatus is how an item's archived state reads in human output.
func archiveStatus(archived bool) string {
	if archived {
		return "archived"
	}
	return "active"
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// warn reports a side effect of a successful run on stderr, so it never
// mixes into --json output on stdout.
func warn(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, "cronos: warning: "+format+"\n", args...)
}

// warnAll reports each of the service's warnings, as warn does, naming
// Entries in the dates and times the config says.
func (a *app) warnAll(w io.Writer, warnings []service.Warning) {
	layout := a.cfg.TimeLayout()
	for _, warning := range warnings {
		warn(w, "%s", warning.Text(a.cfg.DateLayout(), layout.Minute, layout.Second))
	}
}
