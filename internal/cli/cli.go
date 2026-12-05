// Package cli is the cobra command tree for cronos. A bare `cronos` launches
// the TUI; subcommands expose the same capabilities non-interactively. Both
// are thin adapters over the domain service.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// Env is everything a run of the command tree talks to, so tests can run it
// in-process against a temp database with captured output.
type Env struct {
	Stdin io.Reader
	// StdinIsTerminal is whether a person can answer questions on Stdin.
	// Without one, commands that would ask for confirmation need --yes.
	StdinIsTerminal bool
	Stdout, Stderr  io.Writer
	// DBPath is the database to open. main passes the one paths.Default locates.
	DBPath string
	// ConfigPath is the config file. main passes the one paths.Default locates.
	ConfigPath string
	// Now reads the current time for the service. Nil, as main leaves it,
	// means the real clock.
	Now func() time.Time
	// RunTUI launches the interactive UI over the opened service, with the
	// config loaded from the file at the path it is given.
	RunTUI func(svc *service.Service, cfg config.Config, configPath string) error
	// Version is what --version prints. Empty means "dev", an untagged
	// build.
	Version string
}

// Run executes the command tree with args (without the program name) and
// returns the process exit code.
func Run(args []string, env Env) int {
	cfg, err := loadConfig(env)
	if err != nil {
		printError(env.Stderr, err)
		return 1
	}
	a := &app{env: env, cfg: cfg}
	defer a.close()

	root := a.newRootCmd()
	root.SetArgs(args)
	root.SetIn(env.Stdin)
	root.SetOut(env.Stdout)
	root.SetErr(env.Stderr)

	if err := root.ExecuteContext(context.Background()); err != nil {
		printError(env.Stderr, err)
		return 1
	}
	return 0
}

// loadConfig reads the config file and writes the defaults of any unset
// settings into it. Failing to save them is only a warning: the defaults
// still apply to this run.
func loadConfig(env Env) (config.Config, error) {
	cfg, err := config.Load(env.ConfigPath)
	if err != nil {
		return config.Config{}, err
	}
	if cfg.FillDefaults() {
		if err := config.Save(env.ConfigPath, cfg); err != nil {
			warn(env.Stderr, "could not save config defaults, using them for this run only: %v", err)
		}
	}
	return cfg, nil
}

// app is the state shared by the commands of one run. The config is loaded
// before anything else. The service is opened
// before any command runs (help and other built-ins skip it) and closed when
// the run ends.
type app struct {
	env Env
	cfg config.Config
	svc *service.Service
}

func (a *app) open(*cobra.Command, []string) error {
	var opts []service.Option
	if a.env.Now != nil {
		opts = append(opts, service.WithClock(a.env.Now))
	}
	svc, err := service.Open(a.env.DBPath, opts...)
	if err != nil {
		return err
	}
	a.svc = svc
	return nil
}

func (a *app) close() {
	if a.svc != nil {
		a.svc.Close()
	}
}

func (a *app) newRootCmd() *cobra.Command {
	version := a.env.Version
	if version == "" {
		version = "dev"
	}
	root := &cobra.Command{
		Use:               "cronos",
		Short:             "Track the time you spend on work and turn it into billable records",
		Long:              "Track the time you spend on work and turn it into billable records.\n\nRun cronos with no arguments to open the interactive terminal UI.",
		Args:              cobra.NoArgs,
		Version:           version,
		SilenceErrors:     true,
		SilenceUsage:      true,
		PersistentPreRunE: a.open,
		RunE: func(*cobra.Command, []string) error {
			return a.env.RunTUI(a.svc, a.cfg, a.env.ConfigPath)
		},
	}
	root.AddCommand(a.newStartCmd(), a.newStopCmd(), a.newStatusCmd(), a.newEntryCmd(),
		a.newClientCmd(), a.newProjectCmd(), a.newConfigCmd())
	return root
}

// printError reports a failed run on stderr. An ambiguous reference also
// lists its candidates so the user can retry with a Slug or ID.
func printError(w io.Writer, err error) {
	fmt.Fprintf(w, "cronos: %v\n", err)

	var ambiguousClient *service.AmbiguousError
	var ambiguousProject *service.AmbiguousProjectError
	switch {
	case errors.As(err, &ambiguousClient):
		fmt.Fprintln(w, "Did you mean one of these? Use the slug or ID:")
		tw := newTable(w)
		for _, c := range ambiguousClient.Candidates {
			fmt.Fprintf(tw, "  %s\t%s\t(id %d)\n", c.Slug, c.Name, c.ID)
		}
		tw.Flush()
	case errors.As(err, &ambiguousProject):
		fmt.Fprintln(w, "Did you mean one of these? Use the slug or ID, or --client:")
		tw := newTable(w)
		for _, p := range ambiguousProject.Candidates {
			fmt.Fprintf(tw, "  %s\t%s\t%s\t(id %d)\n", p.Slug, p.Name, clientCell(p), p.ID)
		}
		tw.Flush()
	}
}
