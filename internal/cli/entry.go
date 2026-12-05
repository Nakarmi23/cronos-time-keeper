package cli

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/timeinput"
)

func (a *app) newEntryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "entry",
		Short: "Manage Entries, the stretches of time you have tracked",
	}
	cmd.AddCommand(a.newEntryAddCmd(), a.newEntryListCmd(), a.newEntryShowCmd(), a.newEntryEditCmd(),
		a.newEntryDeleteCmd())
	return cmd
}

func (a *app) newEntryAddCmd() *cobra.Command {
	var (
		in                            service.NewEntry
		project, client               string
		date, start, end, duration    string
		billable, notBillable, asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Log time by hand",
		Long: `Log an Entry that has already ended, from --start to --end, or for
--duration. Times are on --date, as HH:MM or HH:MM:SS on the 24-hour clock
or as 9am or 9:15 PM on the 12-hour clock. --date is today unless given in
date_format, as ISO, or as today or yesterday. --end also takes +duration,
as in +1h30m, which can run past midnight. Durations are written like
1h30m, 90m or 1:30.

The Entry takes its Rate, Currency and Billable from --project, or has no
Project and is never Billable. An Entry that overlaps another is saved,
with a warning on stderr naming the other.`,
		Example: `  cronos entry add --project website -d "Design" --start 09:00 --end 10:30
  cronos entry add --date yesterday --start 2pm --duration 1h30m
  cronos entry add --project website --start 23:00 --end +2h --not-billable`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if end == "" && duration == "" {
				return errors.New("give --end or --duration")
			}
			now := a.now()
			day, err := a.dateFlag("date", date, now)
			if err != nil {
				return err
			}
			if in.Start, err = startFlag(start, day); err != nil {
				return err
			}
			if in.End, err = endFlags(cmd, end, duration, in.Start); err != nil {
				return err
			}
			if project != "" {
				p, err := a.resolveProject(cmd.Context(), project, client)
				if err != nil {
					return err
				}
				in.ProjectID = p.ID
			} else if client != "" {
				return errClientWithoutProject
			}
			in.Billable = billableFlags(cmd, billable, notBillable)

			e, warnings, err := a.svc.CreateEntry(cmd.Context(), in)
			if err != nil {
				return err
			}
			a.warnAll(cmd.ErrOrStderr(), warnings)
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toEntryJSON(e, now))
			}
			return a.printEntry(cmd.OutOrStdout(), e, now)
		},
	}
	f := cmd.Flags()
	f.StringVar(&project, "project", "", "Project it was for, by ID, Slug or name (default: no Project)")
	f.StringVar(&client, "client", "", "the Client whose Project a name refers to, by ID, Slug or name")
	f.StringVarP(&in.Description, "description", "d", "", "what was done, e.g. \"Fix login bug\"")
	f.StringVar(&date, "date", "today", "the day it started: in date_format, ISO, today or yesterday")
	f.StringVar(&start, "start", "", "when it started, as HH:MM[:SS] or 9:15 PM")
	f.StringVar(&end, "end", "", "when it ended, as HH:MM[:SS], 9:15 PM or +duration")
	f.StringVar(&duration, "duration", "", "how long it lasted instead of --end, e.g. 1h30m, 90m or 1:30")
	if err := cmd.MarkFlagRequired("start"); err != nil {
		panic(err) // only if the flag is missing, a bug
	}
	cmd.MarkFlagsMutuallyExclusive("end", "duration")
	addBillableFlags(cmd, &billable, &notBillable)
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newEntryListCmd() *cobra.Command {
	var (
		client, project, from, to string
		filter                    service.EntryFilter
		asJSON                    bool
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List Entries, this week's unless --from or --to is given",
		Long: `List Entries, newest first. Without --from or --to, it lists this week's,
counting from week_start. --from and --to are days, both included, in
date_format, ISO, today or yesterday; give one alone to leave the other
side open. An Entry belongs to the day it started, even if it ran past
midnight.

--client lists its Projects' Entries, --project one Project's, --personal
those on Personal Projects, and --no-project those with no Project, which
--personal leaves out.`,
		Example: `  cronos entry list
  cronos entry list --client acme --from 2026-10-01 --to 2026-10-31
  cronos entry list --no-project --from yesterday`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			now := a.now()
			if project != "" {
				p, err := a.resolveProject(cmd.Context(), project, client)
				if err != nil {
					return err
				}
				filter.ProjectID = p.ID
			} else if client != "" {
				c, err := a.svc.ResolveClient(cmd.Context(), client)
				if err != nil {
					return err
				}
				filter.ClientID = c.ID
			}
			if from == "" && to == "" {
				weekStart, err := a.weekStart()
				if err != nil {
					return err
				}
				filter.From = timeinput.WeekStart(now, weekStart)
				filter.To = filter.From.AddDate(0, 0, 7)
			}
			var err error
			if from != "" {
				if filter.From, err = a.dateFlag("from", from, now); err != nil {
					return err
				}
			}
			if to != "" {
				if filter.To, err = a.dateFlag("to", to, now); err != nil {
					return err
				}
				filter.To = filter.To.AddDate(0, 0, 1)
			}
			if from != "" && to != "" && !filter.To.After(filter.From) {
				return fmt.Errorf("--to %s is before --from %s", to, from)
			}

			entries, err := a.svc.ListEntries(cmd.Context(), filter)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				rows := make([]entryJSON, 0, len(entries))
				for _, e := range entries {
					rows = append(rows, toEntryJSON(e, now))
				}
				return writeJSON(out, rows)
			}
			if len(entries) == 0 {
				_, err := fmt.Fprintln(out, "No entries. Start the Timer with: cronos start, or log time with: cronos entry add")
				return err
			}
			layout, timeLayout := a.cfg.DateLayout(), a.cfg.TimeLayout().Minute
			tw := newTable(out)
			fmt.Fprintln(tw, "ID\tDATE\tSTART\tEND\tDURATION\tDESCRIPTION\tPROJECT\tCLIENT\tBILLABLE")
			for _, e := range entries {
				start, end := e.Start.Local(), "running"
				if e.End != nil {
					end = e.End.Local().Format(timeLayout)
				}
				fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
					e.ID, start.Format(layout), start.Format(timeLayout), end, formatDuration(e.Duration(now)),
					orEmpty(e.Description), entryProjectCell(e), entryClientCell(e), yesNo(e.Billable))
			}
			return tw.Flush()
		},
	}
	f := cmd.Flags()
	f.StringVar(&client, "client", "", "only this Client's Entries, by ID, Slug or name; with --project, the Client whose Project a name refers to")
	f.StringVar(&project, "project", "", "only this Project's Entries, by ID, Slug or name")
	f.BoolVar(&filter.Personal, "personal", false, "only Entries on Personal Projects")
	f.BoolVar(&filter.NoProject, "no-project", false, "only Entries with no Project")
	f.StringVar(&from, "from", "", "only Entries from this day on")
	f.StringVar(&to, "to", "", "only Entries up to and including this day")
	cmd.MarkFlagsMutuallyExclusive("client", "personal", "no-project")
	cmd.MarkFlagsMutuallyExclusive("project", "personal", "no-project")
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newEntryShowCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show <id>",
		Short: "Show an Entry's details",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := a.now()
			e, err := a.entryArg(cmd, args[0])
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toEntryJSON(e, now))
			}
			return a.printEntry(cmd.OutOrStdout(), e, now)
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newEntryEditCmd() *cobra.Command {
	var (
		description, project, client, date, start, end, duration string
		noProject, billable, notBillable, asJSON                 bool
	)
	cmd := &cobra.Command{
		Use:   "edit <id>",
		Short: "Change an Entry's Description, Project, times or Billable",
		Long: `Change an Entry. <id> is its ID. Only the given flags change.

--date moves the Entry to another day, keeping its times. --start and --end
are times on its day, as HH:MM or HH:MM:SS on the 24-hour clock or as 9am or
9:15 PM on the 12-hour clock, and --end also takes +duration after the
start. The running Timer can have its start changed but not be given an
end; stop it with cronos stop.

Moving the Entry with --project or --no-project takes the new Project's
Rate, Currency and Billable; other changes keep the ones it has. An Entry
that comes to overlap another is saved, with a warning on stderr.`,
		Example: `  cronos entry edit 12 -d "Fix login bug" --end 11:15
  cronos entry edit 12 --project website --not-billable
  cronos entry edit 12 --date yesterday`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := a.now()
			e, err := a.entryArg(cmd, args[0])
			if err != nil {
				return err
			}
			ch := service.EntryChanges{
				Description: changedFlag(cmd, "description", description),
				Billable:    billableFlags(cmd, billable, notBillable),
			}
			if noProject {
				ch.ProjectID = new(int64(0))
			}
			if project != "" {
				p, err := a.resolveProject(cmd.Context(), project, client)
				if err != nil {
					return err
				}
				ch.ProjectID = &p.ID
			} else if client != "" {
				return errClientWithoutProject
			}
			if err := a.timeChanges(cmd, e, &ch, date, start, end, duration, now); err != nil {
				return err
			}
			if ch == (service.EntryChanges{}) {
				return errors.New("nothing to change; give at least one of --description, --project, --no-project, --date, --start, --end, --duration, --billable or --not-billable")
			}

			e, warnings, err := a.svc.UpdateEntry(cmd.Context(), e.ID, ch)
			if err != nil {
				return err
			}
			a.warnAll(cmd.ErrOrStderr(), warnings)
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toEntryJSON(e, now))
			}
			return a.printEntry(cmd.OutOrStdout(), e, now)
		},
	}
	f := cmd.Flags()
	f.StringVarP(&description, "description", "d", "", "new Description; empty removes it")
	f.StringVar(&project, "project", "", "move it to this Project, by ID, Slug or name")
	f.StringVar(&client, "client", "", "the Client whose Project a name refers to, by ID, Slug or name")
	f.BoolVar(&noProject, "no-project", false, "take it off its Project")
	f.StringVar(&date, "date", "", "move it to this day: in date_format, ISO, today or yesterday")
	f.StringVar(&start, "start", "", "new start, as HH:MM[:SS] or 9:15 PM")
	f.StringVar(&end, "end", "", "new end, as HH:MM[:SS], 9:15 PM or +duration")
	f.StringVar(&duration, "duration", "", "new length instead of --end, e.g. 1h30m, 90m or 1:30")
	cmd.MarkFlagsMutuallyExclusive("project", "no-project")
	cmd.MarkFlagsMutuallyExclusive("end", "duration")
	addBillableFlags(cmd, &billable, &notBillable)
	addJSONFlag(cmd, &asJSON)
	return cmd
}

// timeChanges sets the Start and End of ch from edit's --date, --start,
// --end and --duration, as they apply to e. A new date keeps the Entry's
// times, moving its end by as many days as its start.
func (a *app) timeChanges(cmd *cobra.Command, e service.Entry, ch *service.EntryChanges, date, start, end, duration string, now time.Time) error {
	changed := cmd.Flags().Changed
	var err error
	oldStart := e.Start.Local()
	newStart := oldStart
	if changed("date") {
		day, err := a.dateFlag("date", date, now)
		if err != nil {
			return err
		}
		newStart = time.Date(day.Year(), day.Month(), day.Day(),
			oldStart.Hour(), oldStart.Minute(), oldStart.Second(), 0, time.Local)
	}
	if changed("start") {
		if newStart, err = startFlag(start, newStart); err != nil {
			return err
		}
	}
	if !newStart.Equal(oldStart) {
		ch.Start = &newStart
	}
	switch {
	case changed("end") || changed("duration"):
		newEnd, err := endFlags(cmd, end, duration, newStart)
		if err != nil {
			return err
		}
		ch.End = &newEnd
	case changed("date") && e.End != nil:
		days := int(math.Round(dayOf(newStart).Sub(dayOf(oldStart)).Hours() / 24))
		newEnd := e.End.Local().AddDate(0, 0, days)
		ch.End = &newEnd
	}
	return nil
}

// dayOf is the start of t's day, in local time.
func dayOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

func (a *app) newEntryDeleteCmd() *cobra.Command {
	var yes, asJSON bool
	cmd := &cobra.Command{
		Use:   "delete <id>",
		Short: "Permanently delete an Entry",
		Long: `Permanently delete an Entry, the running Timer included. <id> is its ID.

Asks for confirmation unless --yes is given, which is required when stdin is
not a terminal.`,
		Example: `  cronos entry delete 12
  cronos entry delete 12 --yes    # in scripts`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := a.now()
			e, err := a.entryArg(cmd, args[0])
			if err != nil {
				return err
			}
			if !yes {
				if err := a.confirmDelete(cmd, entryLabel(e)); err != nil {
					return err
				}
			}
			if e, err = a.svc.DeleteEntry(cmd.Context(), e.ID); err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toEntryJSON(e, now))
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Deleted %s.\n", entryLabel(e))
			return err
		},
	}
	addYesFlag(cmd, &yes)
	addJSONFlag(cmd, &asJSON)
	return cmd
}

// errClientWithoutProject is the error for --client with no Project name
// for it to qualify.
var errClientWithoutProject = errors.New("--client picks between same-named Projects; give --project too")

// entryArg reads the Entry whose ID is ref.
func (a *app) entryArg(cmd *cobra.Command, ref string) (service.Entry, error) {
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil || id <= 0 {
		return service.Entry{}, fmt.Errorf("%q is not an Entry ID; Entries are named by their number, as cronos entry list shows", ref)
	}
	return a.svc.Entry(cmd.Context(), id)
}

// dateFlag is the day the date flag names, at its start in local time.
func (a *app) dateFlag(flag, value string, now time.Time) (time.Time, error) {
	d, err := timeinput.Date(value, a.cfg.DateLayout(), now)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid --%s: %w", flag, err)
	}
	return d, nil
}

// startFlag is the time --start names on day.
func startFlag(start string, day time.Time) (time.Time, error) {
	t, err := timeinput.TimeOfDay(start, day)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid --start: %w", err)
	}
	return t, nil
}

// endFlags is the end that --end, or else --duration, names for an Entry
// that starts at start.
func endFlags(cmd *cobra.Command, end, duration string, start time.Time) (time.Time, error) {
	if cmd.Flags().Changed("duration") {
		d, err := timeinput.Duration(duration)
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid --duration: %w", err)
		}
		return start.Add(d), nil
	}
	t, err := timeinput.End(end, start)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid --end: %w", err)
	}
	return t, nil
}

// weekStart is the first day of the week, from week_start, or Monday when
// it is unset.
func (a *app) weekStart() (time.Weekday, error) {
	if a.cfg.WeekStart == "" {
		return time.Monday, nil
	}
	for d := time.Sunday; d <= time.Saturday; d++ {
		if strings.EqualFold(d.String(), a.cfg.WeekStart) {
			return d, nil
		}
	}
	return 0, fmt.Errorf("invalid week_start %q", a.cfg.WeekStart)
}
