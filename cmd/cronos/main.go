package main

import (
	"fmt"
	"os"
	"runtime/debug"

	tea "charm.land/bubbletea/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/cli"
	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
)

// version is set at build time with -ldflags "-X main.version=...". When it
// is not, buildVersion falls back to the module version that go install
// records.
var version string

func main() {
	dbPath, err := service.DefaultPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "cronos: %v\n", err)
		os.Exit(1)
	}
	configPath, err := config.DefaultPath()
	if err != nil {
		fmt.Fprintf(os.Stderr, "cronos: %v\n", err)
		os.Exit(1)
	}

	os.Exit(cli.Run(os.Args[1:], cli.Env{
		Stdin:           os.Stdin,
		StdinIsTerminal: isTerminal(os.Stdin),
		Stdout:          os.Stdout,
		Stderr:          os.Stderr,
		DBPath:          dbPath,
		ConfigPath:      configPath,
		RunTUI:          runTUI,
		Version:         buildVersion(),
	}))
}

// buildVersion is the version this binary was built as, or "" for a local
// build with no version set.
func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return ""
}

// isTerminal reports whether f is a terminal rather than a pipe or file.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func runTUI(svc *service.Service, cfg config.Config, configPath string) error {
	_, err := tea.NewProgram(ui.New(svc, cfg, configPath)).Run()
	return err
}
