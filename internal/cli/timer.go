package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/timeinput"
)

func (a *app) newStartCmd() *cobra.Command {
	var (
		in                    service.NewTimer
		client, at            string
		billable, notBillable bool
		asJSON                bool
		stopDescription       string
	)
	cmd := &cobra.Command{
		Use:   "start [project]",
		Short: "Start the Timer, on a Project or with no Project yet",
		Long: `Start the Timer. [project] is the Project's ID, Slug or name; when a name is
used under several Clients, --client picks one. Leave it out to track time
with no Project yet, which is never Billable.

The Entry takes its Rate, Currency and Billable from the Project now, so
later changes to the Project's Rate don't change it.

If a Timer is already running, it ends where the new one starts (a switch),
and the Entry it ended is reported: on stdout, or on stderr with --json.
A running Timer with no Description needs one to end: start asks for it,
or, when stdin is not a terminal, needs --stop-description.

--at starts it earlier today, at a time on the 24-hour clock, as HH:MM or
HH:MM:SS, or on the 12-hour clock, as in 9am or 9:15 PM.`,
		Example: `  cronos start website -d "Fix login bug"
  cronos start                          # no Project yet
  cronos start Website --client acme --at 09:15
  cronos start blog --not-billable`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			now := a.now()
			if len(args) == 1 {
				p, err := a.resolveProject(cmd.Context(), args[0], client)
				if err != nil {
					return err
				}
				in.ProjectID = p.ID
			} else if client != "" {
				return errors.New("--client picks between same-named Projects; give a [project] too")
			}
			in.Billable = billableFlags(cmd, billable, notBillable)
			var err error
			if in.Start, err = atFlag(cmd, at, now); err != nil {
				return err
			}
			if cmd.Flags().Changed("stop-description") {
				in.EndedDescription = &stopDescription
			} else if in.EndedDescription, err = a.askEndedDescription(cmd, in.Start, now); err != nil {
				return err
			}

			started, warnings, err := a.svc.StartTimer(cmd.Context(), in)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if e := started.Ended; e != nil {
				report := out
				if asJSON {
					report = cmd.ErrOrStderr()
				}
				fmt.Fprintf(report, "Stopped %s after %s.\n", entryLabel(*e), formatDuration(e.Duration(now)))
			}
			a.warnAll(cmd.ErrOrStderr(), warnings)
			if asJSON {
				return writeJSON(out, toEntryJSON(started.Timer, now))
			}
			return a.printEntry(out, started.Timer, now)
		},
	}
	f := cmd.Flags()
	f.StringVarP(&in.Description, "description", "d", "", "what you are doing, e.g. \"Fix login bug\"")
	f.StringVar(&client, "client", "", "the Client whose Project a name refers to, by ID, Slug or name")
	f.StringVar(&at, "at", "", "start earlier today instead of now, as HH:MM[:SS] or 9:15 PM")
	f.StringVar(&stopDescription, "stop-description", "",
		"the Description of the running Timer this ends, needed when it has none and stdin is not a terminal")
	addBillableFlags(cmd, &billable, &notBillable)
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newStopCmd() *cobra.Command {
	var (
		at, description string
		asJSON          bool
	)
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop the Timer",
		Long: `Stop the running Timer, now or at an earlier time today with --at. Fails when
no Timer is running.

--at takes a time on the 24-hour clock, as HH:MM or HH:MM:SS, or on the
12-hour clock, as in 5pm or 5:30 PM.

A Timer needs a Description to stop. One started without one needs -d,
which also replaces a Description it has.`,
		Example: `  cronos stop
  cronos stop --at 17:30
  cronos stop --at "5:30 PM"
  cronos stop -d "Fix login bug"`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			now := a.now()
			end, err := atFlag(cmd, at, now)
			if err != nil {
				return err
			}
			stop := service.Stop{End: end}
			if cmd.Flags().Changed("description") {
				stop.Description = &description
			}
			e, err := a.svc.StopTimer(cmd.Context(), stop)
			if errors.Is(err, service.ErrNoDescription) {
				return fmt.Errorf(`%w; stop it with -d, as in: cronos stop -d "Fix login bug"`, err)
			}
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), toEntryJSON(e, now))
			}
			return a.printEntry(cmd.OutOrStdout(), e, now)
		},
	}
	cmd.Flags().StringVar(&at, "at", "", "stop at an earlier time today instead of now, as HH:MM[:SS] or 9:15 PM")
	cmd.Flags().StringVarP(&description, "description", "d", "", "what you did, needed when the Timer has no Description")
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func (a *app) newStatusCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show the running Timer",
		Long:  "Show the running Timer and how long it has run, or that none is running. With\n--json, no Timer prints null.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			now := a.now()
			e, err := a.svc.Timer(cmd.Context())
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			switch {
			case asJSON && e == nil:
				return writeJSON(out, nil)
			case asJSON:
				return writeJSON(out, toEntryJSON(*e, now))
			case e == nil:
				_, err := fmt.Fprintln(out, "No Timer is running. Start one with: cronos start [project]")
				return err
			}
			return a.printEntry(out, *e, now)
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

// addBillableFlags registers --billable and --no-billable on a command that
// takes an Entry's Billable, with --not-billable accepted for --no-billable.
func addBillableFlags(cmd *cobra.Command, billable, notBillable *bool) {
	f := cmd.Flags()
	f.BoolVar(billable, "billable", false, "make it Billable (default: the Project's)")
	f.BoolVar(notBillable, "no-billable", false, "make it not Billable (also --not-billable)")
	f.SetNormalizeFunc(func(_ *pflag.FlagSet, name string) pflag.NormalizedName {
		if name == "not-billable" {
			name = "no-billable"
		}
		return pflag.NormalizedName(name)
	})
	cmd.MarkFlagsMutuallyExclusive("billable", "no-billable")
}

// atFlag is the time --at names earlier today, or nil when it wasn't given.
func atFlag(cmd *cobra.Command, at string, now time.Time) (*time.Time, error) {
	if !cmd.Flags().Changed("at") {
		return nil, nil
	}
	t, err := timeinput.TimeOfDay(at, now)
	if err != nil {
		return nil, fmt.Errorf("invalid --at: %w", err)
	}
	return &t, nil
}

// now is the current time, from the clock the run was given.
func (a *app) now() time.Time {
	if a.env.Now != nil {
		return a.env.Now()
	}
	return time.Now()
}

// printEntry shows one Entry's details as a table, with how long it has
// run by now if it is the Timer.
func (a *app) printEntry(w io.Writer, e service.Entry, now time.Time) error {
	layout := a.cfg.DateLayout() + " " + a.cfg.TimeLayout().Second
	end, duration := emptyCell+" (running)", "Elapsed:"
	if e.End != nil {
		end, duration = e.End.Local().Format(layout), "Duration:"
	}
	tw := newTable(w)
	fmt.Fprintf(tw, "ID:\t%d\n", e.ID)
	fmt.Fprintf(tw, "Description:\t%s\n", orEmpty(e.Description))
	fmt.Fprintf(tw, "Project:\t%s\n", entryProjectCell(e))
	fmt.Fprintf(tw, "Client:\t%s\n", entryClientCell(e))
	fmt.Fprintf(tw, "Start:\t%s\n", e.Start.Local().Format(layout))
	fmt.Fprintf(tw, "End:\t%s\n", end)
	fmt.Fprintf(tw, "%s\t%s\n", duration, formatDuration(e.Duration(now)))
	fmt.Fprintf(tw, "Billable:\t%s\n", yesNo(e.Billable))
	fmt.Fprintf(tw, "Rate:\t%s\n", entryRateCell(e))
	return tw.Flush()
}

// entryLabel names an Entry in messages, as in
// `entry 3 "Fix login bug" on Website`.
func entryLabel(e service.Entry) string {
	s := fmt.Sprintf("entry %d", e.ID)
	if e.Description != "" {
		s += fmt.Sprintf(" %q", e.Description)
	}
	if e.Project != nil {
		s += " on " + e.Project.Name
	}
	return s
}

// formatDuration is d as h:mm:ss, e.g. 1:23:45, to the second.
func formatDuration(d time.Duration) string {
	sign := ""
	if d < 0 {
		sign, d = "-", -d
	}
	secs := int64(d / time.Second)
	return fmt.Sprintf("%s%d:%02d:%02d", sign, secs/3600, secs/60%60, secs%60)
}

func orEmpty(s string) string {
	if s == "" {
		return emptyCell
	}
	return s
}

func entryProjectCell(e service.Entry) string {
	if e.Project == nil {
		return "No Project"
	}
	return e.Project.Name
}

func entryClientCell(e service.Entry) string {
	if e.Project == nil {
		return emptyCell
	}
	return clientCell(*e.Project)
}

// entryRateCell is the Entry's snapshotted Rate with its Currency, or why
// it has none.
func entryRateCell(e service.Entry) string {
	switch {
	case e.Rate != nil:
		return e.Rate.String() + " " + e.Currency
	case e.Project != nil:
		return notBillableYet
	}
	return emptyCell
}

// entryJSON is the stable JSON shape of an Entry. Times are RFC 3339 in
// UTC, and duration is whole seconds, up to now for the running Timer. The
// description, project, client, end, rate and currency are null when the
// Entry has none.
type entryJSON struct {
	ID          int64              `json:"id"`
	Description *string            `json:"description"`
	Project     *entryProjectJSON  `json:"project"`
	Client      *projectClientJSON `json:"client"`
	Start       string             `json:"start"`
	End         *string            `json:"end"`
	Running     bool               `json:"running"`
	Duration    int64              `json:"duration"`
	Billable    bool               `json:"billable"`
	Rate        *string            `json:"rate"`
	Currency    *string            `json:"currency"`
}

// entryProjectJSON identifies an Entry's Project.
type entryProjectJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

func toEntryJSON(e service.Entry, now time.Time) entryJSON {
	j := entryJSON{
		ID: e.ID, Start: e.Start.UTC().Format(time.RFC3339), Running: e.Running(),
		Duration: int64(e.Duration(now) / time.Second), Billable: e.Billable, Rate: moneyJSON(e.Rate),
	}
	if e.Description != "" {
		j.Description = &e.Description
	}
	if e.Currency != "" {
		j.Currency = &e.Currency
	}
	if e.End != nil {
		end := e.End.UTC().Format(time.RFC3339)
		j.End = &end
	}
	if p := e.Project; p != nil {
		j.Project = &entryProjectJSON{ID: p.ID, Name: p.Name, Slug: p.Slug}
		if c := p.Client; c != nil {
			j.Client = &projectClientJSON{ID: c.ID, Name: c.Name, Slug: c.Slug}
		}
	}
	return j
}

// askEndedDescription asks on stderr for a Description for the running
// Timer, which ends at end, or now when end is nil, when it has none, as
// one is needed to end it. It returns the answer, or nil when no Timer
// runs or it has one. Without a terminal to ask on, or with no answer, it
// fails, so nothing is switched.
func (a *app) askEndedDescription(cmd *cobra.Command, end *time.Time, now time.Time) (*string, error) {
	t, err := a.svc.Timer(cmd.Context())
	if err != nil || t == nil || t.Description != "" {
		return nil, err
	}
	span := a.timerSpan(*t, end, now)
	if !a.env.StdinIsTerminal {
		return nil, fmt.Errorf("the %s has no Description to end with; pass --stop-description", span)
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "The %s has no Description. What did you do? ", span)
	answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return nil, errors.New("no Description given; nothing was started")
	}
	return &answer, nil
}

// timerSpan names the running Timer t, ending at end, or now when end is
// nil, by when it ran, which is easier to recall than its ID: as in
// "Timer on Website from 09:00 to now (1:23:45)", with its start's date
// when it began on another day.
func (a *app) timerSpan(t service.Entry, end *time.Time, now time.Time) string {
	s := "Timer"
	if t.Project != nil {
		s += " on " + t.Project.Name
	}
	timeLayout := a.cfg.TimeLayout().Minute
	to, until := "now", now
	if end != nil {
		to, until = end.Local().Format(timeLayout), *end
	}
	start := t.Start.Local()
	from := start.Format(timeLayout)
	if y, m, d := until.Local().Date(); start.Year() != y || start.Month() != m || start.Day() != d {
		from = start.Format(a.cfg.DateLayout() + " " + timeLayout)
	}
	return fmt.Sprintf("%s from %s to %s (%s)", s, from, to, formatDuration(until.Sub(t.Start)))
}
