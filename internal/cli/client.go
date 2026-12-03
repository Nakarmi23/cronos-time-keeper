package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

func (a *app) newClientCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "client",
		Short: "Manage Clients, the people and organisations you work for",
	}
	cmd.AddCommand(a.newClientAddCmd(), a.newClientListCmd(), a.newClientShowCmd(), a.newClientEditCmd(),
		a.newClientArchiveCmd(), a.newClientRestoreCmd(), a.newClientDeleteCmd())
	return cmd
}

func (a *app) newClientAddCmd() *cobra.Command {
	var (
		in     service.NewClient
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "add <name>",
		Short: "Add a Client",
		Example: `  cronos client add "Acme Corp" --currency USD --rate 60
  cronos client add "Globex" --currency EUR --slug gx --notes "Net 30"
  cronos client add "Initech"    # Currency from default_currency in the config`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.Name = args[0]
			if in.Currency == "" {
				in.Currency = a.cfg.DefaultCurrency
			}
			c, err := a.svc.CreateClient(cmd.Context(), in)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toClientJSON(c))
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Added client %q with slug %s (id %d).\n", c.Name, c.Slug, c.ID)
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&in.Currency, "currency", "", "ISO 4217 currency code its rates are in, e.g. USD (default: default_currency from the config)")
	f.StringVar(&in.DefaultRate, "rate", "", "Default Rate per hour, e.g. 60 or 60.50")
	f.StringVar(&in.Slug, "slug", "", "short handle for commands (default: generated from the name)")
	f.StringVar(&in.Notes, "notes", "", "free-text notes")
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newClientListCmd() *cobra.Command {
	var (
		filter service.ClientFilter
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List active Clients, or all with --archived",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			clients, err := a.svc.ListClients(cmd.Context(), filter)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				rows := make([]clientJSON, 0, len(clients))
				for _, c := range clients {
					rows = append(rows, toClientJSON(c))
				}
				return writeJSON(out, rows)
			}
			if len(clients) == 0 {
				_, err := fmt.Fprintln(out, "No clients. Add one with: cronos client add <name>")
				return err
			}
			tw := newTable(out)
			fmt.Fprint(tw, "ID\tNAME\tSLUG\tCURRENCY\tDEFAULT RATE")
			if filter.IncludeArchived {
				fmt.Fprint(tw, "\tSTATUS")
			}
			fmt.Fprintln(tw)
			for _, c := range clients {
				fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s", c.ID, c.Name, c.Slug, c.Currency, formatRate(c.DefaultRate))
				if filter.IncludeArchived {
					fmt.Fprintf(tw, "\t%s", archiveStatus(c.Archived()))
				}
				fmt.Fprintln(tw)
			}
			return tw.Flush()
		},
	}
	addArchivedFlag(cmd, &filter.IncludeArchived)
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newClientShowCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show <client>",
		Short: "Show a Client's details",
		Long:  "Show a Client's details. <client> is its ID, Slug or name.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.svc.ResolveClient(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return writeJSON(out, toClientJSON(c))
			}
			notes := c.Notes
			if notes == "" {
				notes = emptyCell
			}
			tw := newTable(out)
			fmt.Fprintf(tw, "ID:\t%d\n", c.ID)
			fmt.Fprintf(tw, "Name:\t%s\n", c.Name)
			fmt.Fprintf(tw, "Slug:\t%s\n", c.Slug)
			fmt.Fprintf(tw, "Currency:\t%s\n", c.Currency)
			fmt.Fprintf(tw, "Default rate:\t%s\n", formatRate(c.DefaultRate))
			fmt.Fprintf(tw, "Notes:\t%s\n", notes)
			fmt.Fprintf(tw, "Status:\t%s\n", archiveStatus(c.Archived()))
			return tw.Flush()
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newClientEditCmd() *cobra.Command {
	var (
		name, slug, currency, rate, notes string
		clearRate, asJSON                 bool
	)
	cmd := &cobra.Command{
		Use:   "edit <client>",
		Short: "Change a Client's details",
		Long: `Change a Client's details. <client> is its ID, Slug or name.

Only the given flags change. Renaming keeps the Slug, and a changed Slug
replaces the old one. Changing the Currency keeps the Default Rate's number,
rounded if the new Currency has fewer decimal places, and prints a warning on
stderr.`,
		Example: `  cronos client edit acme --name "Acme Inc" --slug acme-inc
  cronos client edit acme --rate 75.50 --notes "Net 15"
  cronos client edit acme --currency EUR    # warns that the Default Rate is now in EUR
  cronos client edit acme --clear-rate`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ch := service.ClientChanges{
				Name:        changedFlag(cmd, "name", name),
				Slug:        changedFlag(cmd, "slug", slug),
				Currency:    changedFlag(cmd, "currency", currency),
				DefaultRate: changedFlag(cmd, "rate", rate),
				Notes:       changedFlag(cmd, "notes", notes),
			}
			if clearRate {
				ch.DefaultRate = new(string)
			}
			if ch == (service.ClientChanges{}) {
				return fmt.Errorf("nothing to change; give at least one of --name, --slug, --currency, --rate, --clear-rate or --notes")
			}

			c, err := a.svc.ResolveClient(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			c, warnings, err := a.svc.UpdateClient(cmd.Context(), c.ID, ch)
			if err != nil {
				return err
			}
			a.warnAll(cmd.ErrOrStderr(), warnings)
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toClientJSON(c))
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Updated client %q with slug %s (id %d).\n", c.Name, c.Slug, c.ID)
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "new name")
	f.StringVar(&slug, "slug", "", "new Slug; the old one stops working")
	f.StringVar(&currency, "currency", "", "new ISO 4217 currency code; the Default Rate keeps its number")
	f.StringVar(&rate, "rate", "", "new Default Rate per hour, e.g. 60 or 60.50")
	f.BoolVar(&clearRate, "clear-rate", false, "remove the Default Rate")
	f.StringVar(&notes, "notes", "", "new free-text notes (\"\" to clear)")
	cmd.MarkFlagsMutuallyExclusive("rate", "clear-rate")
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newClientArchiveCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "archive <client>",
		Short: "Archive a Client and its active Projects",
		Long: `Archive a Client, hiding it from lists while keeping its history. <client>
is its ID, Slug or name.

Its active Projects are archived with it, and restoring the Client brings
back only those. An archived Client keeps its name and Slug, and takes no
new Projects until it is restored.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.svc.ResolveClient(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			wasArchived := c.Archived()
			c, n, warnings, err := a.svc.ArchiveClient(cmd.Context(), c.ID)
			if err != nil {
				return err
			}
			a.warnAll(cmd.ErrOrStderr(), warnings)
			out := cmd.OutOrStdout()
			switch {
			case asJSON:
				return writeJSON(out, toClientJSON(c))
			case wasArchived:
				_, err = fmt.Fprintf(out, "Client %q is already archived.\n", c.Name)
			default:
				_, err = fmt.Fprintf(out, "Archived client %q%s.\n", c.Name, withProjects(n))
			}
			return err
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newClientRestoreCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "restore <client>",
		Short: "Restore an archived Client and the Projects archived with it",
		Long: `Restore an archived Client. <client> is its ID, Slug or name.

The Projects archived along with it are restored too. Projects archived on
their own before the Client stay archived; restore them with
cronos project restore.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.svc.ResolveClient(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			wasArchived := c.Archived()
			c, n, err := a.svc.RestoreClient(cmd.Context(), c.ID)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			switch {
			case asJSON:
				return writeJSON(out, toClientJSON(c))
			case !wasArchived:
				_, err = fmt.Fprintf(out, "Client %q is not archived.\n", c.Name)
			default:
				_, err = fmt.Fprintf(out, "Restored client %q%s.\n", c.Name, withProjects(n))
			}
			return err
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newClientDeleteCmd() *cobra.Command {
	var yes, asJSON bool
	cmd := &cobra.Command{
		Use:   "delete <client>",
		Short: "Permanently delete a Client that has no Projects",
		Long: `Permanently delete a Client, freeing its name and Slug. <client> is its ID,
Slug or name.

A Client with any Projects, active or archived, can't be deleted; delete or
move them first, or archive the Client to keep its history. Asks for
confirmation unless --yes is given, which is required when stdin is not a
terminal.`,
		Example: `  cronos client delete acme
  cronos client delete acme --yes    # in scripts`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.svc.ResolveClient(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if !yes {
				if err := a.confirmDelete(cmd, fmt.Sprintf("client %q", c.Name)); err != nil {
					return err
				}
			}
			c, err = a.svc.DeleteClient(cmd.Context(), c.ID)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toClientJSON(c))
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Deleted client %q.\n", c.Name)
			return err
		},
	}
	addYesFlag(cmd, &yes)
	addJSONFlag(cmd, &asJSON)
	return cmd
}

// withProjects describes the n Projects archived or restored along with a
// Client, for messages.
func withProjects(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(" and %d of its projects", n)
}

// changedFlag returns the flag's value if it was given on the command line,
// or nil if it was left out.
func changedFlag(cmd *cobra.Command, flag, value string) *string {
	if !cmd.Flags().Changed(flag) {
		return nil
	}
	return &value
}

func formatRate(rate *service.Money) string {
	if rate == nil {
		return emptyCell
	}
	return rate.String()
}

// clientJSON is the stable JSON shape of a Client. Amounts are decimal
// strings, never floats; default_rate is null when the Client has none.
type clientJSON struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Currency    string  `json:"currency"`
	DefaultRate *string `json:"default_rate"`
	Notes       string  `json:"notes"`
	Archived    bool    `json:"archived"`
	CreatedAt   string  `json:"created_at"`
}

func toClientJSON(c service.Client) clientJSON {
	return clientJSON{
		ID: c.ID, Name: c.Name, Slug: c.Slug, Currency: c.Currency,
		DefaultRate: moneyJSON(c.DefaultRate), Notes: c.Notes, Archived: c.Archived(),
		CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339),
	}
}
