package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

func (a *app) newClientCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "client",
		Short: "Manage Clients, the people and organisations you work for",
	}
	cmd.AddCommand(a.newClientAddCmd(), a.newClientListCmd(), a.newClientShowCmd())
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
				cur, err := a.defaultCurrency()
				if err != nil {
					return err
				}
				in.Currency = cur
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

// defaultCurrency is the configured Currency for new items, used when none is
// given on the command line.
func (a *app) defaultCurrency() (string, error) {
	cfg, err := config.Load(a.env.ConfigPath)
	if err != nil {
		return "", err
	}
	if cfg.DefaultCurrency == "" {
		return "", errors.New("no currency given: pass --currency <code>, or set a default with: cronos config set default_currency <code>")
	}
	return cfg.DefaultCurrency, nil
}

func (a *app) newClientListCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List active Clients",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			clients, err := a.svc.ListClients(cmd.Context())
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
				_, err := fmt.Fprintln(out, "No clients. Add one with: cronos client add <name> --currency <code>")
				return err
			}
			tw := newTable(out)
			fmt.Fprintln(tw, "ID\tNAME\tSLUG\tCURRENCY\tDEFAULT RATE")
			for _, c := range clients {
				fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\n", c.ID, c.Name, c.Slug, c.Currency, formatRate(c.DefaultRate))
			}
			return tw.Flush()
		},
	}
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
			status, notes := "active", c.Notes
			if c.Archived() {
				status = "archived"
			}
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
			fmt.Fprintf(tw, "Status:\t%s\n", status)
			return tw.Flush()
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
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
}

func toClientJSON(c service.Client) clientJSON {
	j := clientJSON{
		ID: c.ID, Name: c.Name, Slug: c.Slug, Currency: c.Currency,
		Notes: c.Notes, Archived: c.Archived(),
	}
	if c.DefaultRate != nil {
		rate := c.DefaultRate.String()
		j.DefaultRate = &rate
	}
	return j
}
