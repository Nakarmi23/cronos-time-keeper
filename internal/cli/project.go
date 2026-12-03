package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// notBillableYet stands in for the effective Rate of a Project that has
// neither a Rate nor a Client Default Rate.
const notBillableYet = "not billable yet"

func (a *app) newProjectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Manage Projects, the bodies of work you track time against",
	}
	cmd.AddCommand(a.newProjectAddCmd(), a.newProjectListCmd(), a.newProjectShowCmd(), a.newProjectEditCmd(),
		a.newProjectArchiveCmd(), a.newProjectRestoreCmd(), a.newProjectDeleteCmd())
	return cmd
}

func (a *app) newProjectAddCmd() *cobra.Command {
	var (
		in                    service.NewProject
		client                string
		billable, notBillable bool
		asJSON                bool
	)
	cmd := &cobra.Command{
		Use:   "add <name>",
		Short: "Add a Project for a Client, or a Personal Project",
		Long: `Add a Project. With --client it belongs to that Client and uses its
Currency, and is Billable by default. Without --client it is a Personal
Project with its own Currency, and is not Billable by default.

A Project without --rate uses its Client's Default Rate.`,
		Example: `  cronos project add "Website" --client acme --rate 80
  cronos project add "Pro bono site" --client acme --no-billable
  cronos project add "Blog" --currency NPR    # a Personal Project
  cronos project add "Side gig" --billable    # Currency from default_currency in the config`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			in.Name = args[0]
			if client != "" {
				c, err := a.svc.ResolveClient(cmd.Context(), client)
				if err != nil {
					return err
				}
				in.ClientID = c.ID
			} else if in.Currency == "" {
				in.Currency = a.cfg.DefaultCurrency
			}
			in.Billable = billableFlags(cmd, billable, notBillable)

			p, err := a.svc.CreateProject(cmd.Context(), in)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toProjectJSON(p))
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Added project %q %s with slug %s (id %d).\n",
				p.Name, owner(p), p.Slug, p.ID)
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&client, "client", "", "Client it is for, by ID, Slug or name (default: a Personal Project)")
	f.StringVar(&in.Currency, "currency", "", "ISO 4217 currency code of a Personal Project (default: default_currency from the config)")
	f.StringVar(&in.Rate, "rate", "", "Rate per hour, e.g. 80 or 80.50 (default: the Client's Default Rate)")
	f.StringVar(&in.Slug, "slug", "", "short handle for commands (default: generated from the name)")
	f.BoolVar(&billable, "billable", false, "make it Billable (default for a Client's Project)")
	f.BoolVar(&notBillable, "no-billable", false, "make it not Billable (default for a Personal Project)")
	cmd.MarkFlagsMutuallyExclusive("billable", "no-billable")
	cmd.MarkFlagsMutuallyExclusive("client", "currency")
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newProjectListCmd() *cobra.Command {
	var (
		client string
		filter service.ProjectFilter
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List active Projects, or all with --archived",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if client != "" {
				c, err := a.svc.ResolveClient(cmd.Context(), client)
				if err != nil {
					return err
				}
				filter.ClientID = c.ID
			}
			projects, err := a.svc.ListProjects(cmd.Context(), filter)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				rows := make([]projectJSON, 0, len(projects))
				for _, p := range projects {
					rows = append(rows, toProjectJSON(p))
				}
				return writeJSON(out, rows)
			}
			if len(projects) == 0 {
				_, err := fmt.Fprintln(out, "No projects. Add one with: cronos project add <name>")
				return err
			}
			tw := newTable(out)
			fmt.Fprint(tw, "ID\tNAME\tSLUG\tCLIENT\tCURRENCY\tEFFECTIVE RATE\tBILLABLE")
			if filter.IncludeArchived {
				fmt.Fprint(tw, "\tSTATUS")
			}
			fmt.Fprintln(tw)
			for _, p := range projects {
				fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\t%s",
					p.ID, p.Name, p.Slug, clientCell(p), p.Currency, formatEffectiveRate(p), yesNo(p.Billable))
				if filter.IncludeArchived {
					fmt.Fprintf(tw, "\t%s", archiveStatus(p.Archived()))
				}
				fmt.Fprintln(tw)
			}
			return tw.Flush()
		},
	}
	cmd.Flags().StringVar(&client, "client", "", "only this Client's Projects, by ID, Slug or name")
	addArchivedFlag(cmd, &filter.IncludeArchived)
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newProjectShowCmd() *cobra.Command {
	var (
		client string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "show <project>",
		Short: "Show a Project's details",
		Long: `Show a Project's details. <project> is its ID, Slug or name. When a name is
used under several Clients, --client picks one.`,
		Example: `  cronos project show website-2
  cronos project show Website --client acme`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.resolveProject(cmd.Context(), args[0], client)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return writeJSON(out, toProjectJSON(p))
			}
			status := archiveStatus(p.Archived())
			if p.ArchivedWithClient {
				status += " with its client"
			}
			tw := newTable(out)
			fmt.Fprintf(tw, "ID:\t%d\n", p.ID)
			fmt.Fprintf(tw, "Name:\t%s\n", p.Name)
			fmt.Fprintf(tw, "Slug:\t%s\n", p.Slug)
			fmt.Fprintf(tw, "Client:\t%s\n", clientCell(p))
			fmt.Fprintf(tw, "Currency:\t%s\n", p.Currency)
			fmt.Fprintf(tw, "Rate:\t%s\n", formatRate(p.Rate))
			fmt.Fprintf(tw, "Effective rate:\t%s\n", formatEffectiveRate(p))
			fmt.Fprintf(tw, "Billable:\t%s\n", yesNo(p.Billable))
			fmt.Fprintf(tw, "Status:\t%s\n", status)
			return tw.Flush()
		},
	}
	cmd.Flags().StringVar(&client, "client", "", "the Client whose Project a name refers to, by ID, Slug or name")
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newProjectEditCmd() *cobra.Command {
	var (
		client, name, slug, currency, rate, toClient string
		clearRate, toPersonal                        bool
		billable, notBillable                        bool
		asJSON                                       bool
	)
	cmd := &cobra.Command{
		Use:   "edit <project>",
		Short: "Change a Project's details or move it to another Client",
		Long: `Change a Project's details. <project> is its ID, Slug or name. When a name is
used under several Clients, --client picks one.

Only the given flags change. Renaming keeps the Slug, and a changed Slug
replaces the old one.

--to-client moves the Project to another Client, and --to-personal makes it a
Personal Project, which keeps its old Client's Currency unless --currency is
given. If a move changes the Project's Currency, its own Rate is cleared and
a warning is printed on stderr, unless --rate sets a new one.`,
		Example: `  cronos project edit website --name "Web shop" --slug shop
  cronos project edit Website --client acme --rate 95 --no-billable
  cronos project edit website --to-client globex      # clears the Rate if Globex's Currency differs
  cronos project edit website --to-personal --currency NPR --rate 1500
  cronos project edit blog --clear-rate`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ch := service.ProjectChanges{
				Name:     changedFlag(cmd, "name", name),
				Slug:     changedFlag(cmd, "slug", slug),
				Currency: changedFlag(cmd, "currency", currency),
				Rate:     changedFlag(cmd, "rate", rate),
				Billable: billableFlags(cmd, billable, notBillable),
			}
			if clearRate {
				ch.Rate = new(string)
			}
			if toPersonal {
				ch.ClientID = new(int64(0))
			}
			if toClient != "" {
				c, err := a.svc.ResolveClient(cmd.Context(), toClient)
				if err != nil {
					return err
				}
				ch.ClientID = &c.ID
			}
			if ch == (service.ProjectChanges{}) {
				return fmt.Errorf("nothing to change; give at least one of --name, --slug, --rate, --clear-rate, --billable, --no-billable, --to-client, --to-personal or --currency")
			}

			p, err := a.resolveProject(cmd.Context(), args[0], client)
			if err != nil {
				return err
			}
			p, warnings, err := a.svc.UpdateProject(cmd.Context(), p.ID, ch)
			if err != nil {
				return err
			}
			a.warnAll(cmd.ErrOrStderr(), warnings)
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toProjectJSON(p))
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Updated project %q %s with slug %s (id %d).\n",
				p.Name, owner(p), p.Slug, p.ID)
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&client, "client", "", "the Client whose Project a name refers to, by ID, Slug or name")
	f.StringVar(&name, "name", "", "new name")
	f.StringVar(&slug, "slug", "", "new Slug; the old one stops working")
	f.StringVar(&rate, "rate", "", "new Rate per hour, e.g. 80 or 80.50")
	f.BoolVar(&clearRate, "clear-rate", false, "remove the Rate, so the Client's Default Rate applies")
	f.BoolVar(&billable, "billable", false, "make it Billable")
	f.BoolVar(&notBillable, "no-billable", false, "make it not Billable")
	f.StringVar(&toClient, "to-client", "", "move it to this Client, by ID, Slug or name")
	f.BoolVar(&toPersonal, "to-personal", false, "make it a Personal Project")
	f.StringVar(&currency, "currency", "", "new ISO 4217 currency code of a Personal Project; a change clears its Rate unless --rate is given")
	cmd.MarkFlagsMutuallyExclusive("rate", "clear-rate")
	cmd.MarkFlagsMutuallyExclusive("billable", "no-billable")
	cmd.MarkFlagsMutuallyExclusive("to-client", "to-personal")
	cmd.MarkFlagsMutuallyExclusive("to-client", "currency")
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newProjectArchiveCmd() *cobra.Command {
	var (
		client string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "archive <project>",
		Short: "Archive a Project",
		Long: `Archive a Project, hiding it from lists while keeping its history. <project>
is its ID, Slug or name. When a name is used under several Clients, --client
picks one.

A Project archived on its own stays archived when its Client is archived and
restored later. It keeps its name and Slug.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.resolveProject(cmd.Context(), args[0], client)
			if err != nil {
				return err
			}
			wasArchived := p.Archived()
			p, warnings, err := a.svc.ArchiveProject(cmd.Context(), p.ID)
			if err != nil {
				return err
			}
			a.warnAll(cmd.ErrOrStderr(), warnings)
			out := cmd.OutOrStdout()
			switch {
			case asJSON:
				return writeJSON(out, toProjectJSON(p))
			case wasArchived:
				_, err = fmt.Fprintf(out, "Project %q is already archived.\n", p.Name)
			default:
				_, err = fmt.Fprintf(out, "Archived project %q %s.\n", p.Name, owner(p))
			}
			return err
		},
	}
	cmd.Flags().StringVar(&client, "client", "", "the Client whose Project a name refers to, by ID, Slug or name")
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newProjectRestoreCmd() *cobra.Command {
	var (
		client string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "restore <project>",
		Short: "Restore an archived Project",
		Long: `Restore an archived Project. <project> is its ID, Slug or name. When a name is
used under several Clients, --client picks one.

A Project whose Client is archived can't be restored; restore the Client
first, which also brings back the Projects archived with it.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.resolveProject(cmd.Context(), args[0], client)
			if err != nil {
				return err
			}
			wasArchived := p.Archived()
			p, err = a.svc.RestoreProject(cmd.Context(), p.ID)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			switch {
			case asJSON:
				return writeJSON(out, toProjectJSON(p))
			case !wasArchived:
				_, err = fmt.Fprintf(out, "Project %q is not archived.\n", p.Name)
			default:
				_, err = fmt.Fprintf(out, "Restored project %q %s.\n", p.Name, owner(p))
			}
			return err
		},
	}
	cmd.Flags().StringVar(&client, "client", "", "the Client whose Project a name refers to, by ID, Slug or name")
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newProjectDeleteCmd() *cobra.Command {
	var (
		client      string
		yes, asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "delete <project>",
		Short: "Permanently delete a Project",
		Long: `Permanently delete a Project, active or archived, freeing its name and Slug.
<project> is its ID, Slug or name. When a name is used under several Clients,
--client picks one.

A Project with tracked time can't be deleted; archive it to keep its history.
Asks for confirmation unless --yes is given, which is required when stdin is
not a terminal.`,
		Example: `  cronos project delete website
  cronos project delete website --client acme --yes    # in scripts`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.resolveProject(cmd.Context(), args[0], client)
			if err != nil {
				return err
			}
			if !yes {
				if err := a.confirmDelete(cmd, fmt.Sprintf("project %q %s", p.Name, owner(p))); err != nil {
					return err
				}
			}
			p, err = a.svc.DeleteProject(cmd.Context(), p.ID)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toProjectJSON(p))
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Deleted project %q %s.\n", p.Name, owner(p))
			return err
		},
	}
	cmd.Flags().StringVar(&client, "client", "", "the Client whose Project a name refers to, by ID, Slug or name")
	addYesFlag(cmd, &yes)
	addJSONFlag(cmd, &asJSON)
	return cmd
}

// billableFlags turns --billable and --no-billable into a Billable choice:
// nil when neither was given. Explicit values such as --billable=false
// count too.
func billableFlags(cmd *cobra.Command, billable, notBillable bool) *bool {
	switch {
	case cmd.Flags().Changed("billable"):
		return &billable
	case cmd.Flags().Changed("no-billable"):
		return new(!notBillable)
	}
	return nil
}

// resolveProject finds the Project ref names, qualified by the Client the
// client reference names unless it is empty.
func (a *app) resolveProject(ctx context.Context, ref, client string) (service.Project, error) {
	var clientID int64
	if client != "" {
		c, err := a.svc.ResolveClient(ctx, client)
		if err != nil {
			return service.Project{}, err
		}
		clientID = c.ID
	}
	return a.svc.ResolveProject(ctx, ref, clientID)
}

// owner describes whose a Project is, for messages.
func owner(p service.Project) string {
	if p.Personal() {
		return "as a Personal Project"
	}
	return fmt.Sprintf("for client %q", p.Client.Name)
}

func clientCell(p service.Project) string {
	if p.Personal() {
		return emptyCell
	}
	return p.Client.Name
}

func formatEffectiveRate(p service.Project) string {
	rate := p.EffectiveRate()
	if rate == nil {
		return notBillableYet
	}
	return rate.String()
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// projectJSON is the stable JSON shape of a Project. Amounts are decimal
// strings, never floats. client is null for a Personal Project, rate is null
// when the Project has no Rate of its own, and effective_rate is null when it
// is not billable yet.
type projectJSON struct {
	ID            int64              `json:"id"`
	Name          string             `json:"name"`
	Slug          string             `json:"slug"`
	Client        *projectClientJSON `json:"client"`
	Currency      string             `json:"currency"`
	Rate          *string            `json:"rate"`
	EffectiveRate *string            `json:"effective_rate"`
	Billable      bool               `json:"billable"`
	Archived      bool               `json:"archived"`
}

// projectClientJSON identifies a Project's Client.
type projectClientJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

func toProjectJSON(p service.Project) projectJSON {
	j := projectJSON{
		ID: p.ID, Name: p.Name, Slug: p.Slug, Currency: p.Currency,
		Rate: moneyJSON(p.Rate), EffectiveRate: moneyJSON(p.EffectiveRate()),
		Billable: p.Billable, Archived: p.Archived(),
	}
	if c := p.Client; c != nil {
		j.Client = &projectClientJSON{ID: c.ID, Name: c.Name, Slug: c.Slug}
	}
	return j
}

// moneyJSON is how an optional amount appears in JSON: a decimal string, or
// null when there is none.
func moneyJSON(m *service.Money) *string {
	if m == nil {
		return nil
	}
	s := m.String()
	return &s
}
