// Package cli is the cobra command tree for cronos. A bare `cronos` launches
// the TUI; subcommands expose the same capabilities non-interactively. Both
// are thin adapters over the domain service.
package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// Env is everything a run of the command tree talks to, so tests can run it
// in-process against a temp database with captured output.
type Env struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	// DBPath is the database to open. main passes service.DefaultPath().
	DBPath string
	// RunTUI launches the interactive UI over the opened service.
	RunTUI func(*service.Service) error
}

// Run executes the command tree with args (without the program name) and
// returns the process exit code.
func Run(args []string, env Env) int {
	a := &app{env: env}
	defer a.close()

	root := a.newRootCmd()
	root.SetArgs(args)
	root.SetIn(env.Stdin)
	root.SetOut(env.Stdout)
	root.SetErr(env.Stderr)

	if err := root.Execute(); err != nil {
		fmt.Fprintf(env.Stderr, "cronos: %v\n", err)
		return 1
	}
	return 0
}

// app is the state shared by the commands of one run. The service is opened
// before any command runs (help and other built-ins skip it) and closed when
// the run ends.
type app struct {
	env Env
	svc *service.Service
}

func (a *app) open(*cobra.Command, []string) error {
	svc, err := service.Open(a.env.DBPath)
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
	return &cobra.Command{
		Use:               "cronos",
		Short:             "Track the time you spend on work and turn it into billable records",
		Long:              "Track the time you spend on work and turn it into billable records.\n\nRun cronos with no arguments to open the interactive terminal UI.",
		Args:              cobra.NoArgs,
		SilenceErrors:     true,
		SilenceUsage:      true,
		PersistentPreRunE: a.open,
		RunE: func(*cobra.Command, []string) error {
			return a.env.RunTUI(a.svc)
		},
	}
}
