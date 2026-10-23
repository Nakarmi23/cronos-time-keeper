package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/spf13/cobra"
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
