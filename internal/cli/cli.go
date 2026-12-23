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

	"github.com/Nakarmi23/cronos-time-keeper/internal/build"
	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/update"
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
	// GitHubAPI is the base URL of GitHub's REST API, where `cronos update`
	// looks for releases. main passes update.DefaultAPI.
	GitHubAPI string
	// Executable is the path of the running cronos binary, the one an
	// Update replaces. Copies of it an earlier Update left aside are
	// removed when a run starts.
	Executable string
	// Build is whether this build is a Release or a Development one. main
	// passes buildType(). Only a Release build Updates; a Development one
	// refuses, whatever its version reports, and says so in --version.
	Build build.Type
}

// Run executes the command tree with args (without the program name) and
// returns the process exit code.
func Run(args []string, env Env) int {
	// A copy an Update on Windows moved aside has stopped running by now.
	update.RemoveLeftovers(env.Executable)

	a := &app{env: env}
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

// app is the state shared by the commands of one run. Before a command
// runs, the config is loaded and the service opened; commands that only
// print skip both, and --help and --version run no command at all. The
// service is closed when the run ends.
type app struct {
	env Env
	cfg config.Config
	svc *service.Service
}

// prepare loads the config and opens the service for cmd, unless it only
// prints.
func (a *app) prepare(cmd *cobra.Command, _ []string) error {
	if printsOnly(cmd) {
		return nil
	}
	if err := a.loadConfig(); err != nil {
		return err
	}
	return a.open()
}

// printsOnly reports whether cmd only prints, touching no files: help,
// the completion scripts, and the hidden command the shell runs on every
// Tab press to complete commands and flags. Cobra adds all of these to the
// root, so only cmd's top-level command is checked.
func printsOnly(cmd *cobra.Command) bool {
	top := cmd
	for top.HasParent() && top.Parent().HasParent() {
		top = top.Parent()
	}
	switch top.Name() {
	case "help", "completion", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
		return true
	}
	return false
}

// loadConfig reads the config file and writes the defaults of any unset
// settings into it. Failing to save them is only a warning: the defaults
// still apply to this run.
func (a *app) loadConfig() error {
	cfg, err := config.Load(a.env.ConfigPath)
	if err != nil {
		return err
	}
	if cfg.FillDefaults() {
		if err := config.Save(a.env.ConfigPath, cfg); err != nil {
			warn(a.env.Stderr, "could not save config defaults, using them for this run only: %v", err)
		}
	}
	a.cfg = cfg
	return nil
}

func (a *app) open() error {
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
	} else if a.env.Build == build.Development {
		version += " (development build)"
	}
	root := &cobra.Command{
		Use:               "cronos",
		Short:             "Track the time you spend on work and turn it into billable records",
		Long:              "Track the time you spend on work and turn it into billable records.\n\nRun cronos with no arguments to open the interactive terminal UI.",
		Args:              cobra.NoArgs,
		Version:           version,
		SilenceErrors:     true,
		SilenceUsage:      true,
		PersistentPreRunE: a.prepare,
		RunE: func(*cobra.Command, []string) error {
			return a.env.RunTUI(a.svc, a.cfg, a.env.ConfigPath)
		},
	}
	root.AddCommand(a.newStartCmd(), a.newStopCmd(), a.newStatusCmd(), a.newEntryCmd(),
		a.newClientCmd(), a.newProjectCmd(), a.newConfigCmd(), a.newUpdateCmd())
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
