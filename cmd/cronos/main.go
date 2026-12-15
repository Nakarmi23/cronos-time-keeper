package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"

	tea "charm.land/bubbletea/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/cli"
	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/paths"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
	"github.com/Nakarmi23/cronos-time-keeper/internal/update"
)

// version is set at build time with -ldflags "-X main.version=...". When it
// is not, buildVersion falls back to the module version that go install
// records.
var version string

func main() {
	locs, err := paths.Default()
	if err != nil {
		fmt.Fprintf(os.Stderr, "cronos: %v\n", err)
		os.Exit(1)
	}

	os.Exit(cli.Run(os.Args[1:], cli.Env{
		Stdin:           os.Stdin,
		StdinIsTerminal: isTerminal(os.Stdin),
		Stdout:          os.Stdout,
		Stderr:          os.Stderr,
		DBPath:          locs.Database,
		ConfigPath:      locs.Config,
		RunTUI:          runTUI,
		Version:         buildVersion(),
		GitHubAPI:       update.DefaultAPI,
		Executable:      executable(),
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

// executable is the path of this binary with symlinks resolved, or "" if
// it can't be found.
func executable() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}

// isTerminal reports whether f is a terminal rather than a pipe or file.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// runTUI runs the TUI, which checks for an Update as this build, then
// prints what it has to say once it has quit, such as that an Update was
// installed.
func runTUI(svc *service.Service, cfg config.Config, configPath string) error {
	m := ui.New(svc, cfg, configPath).WithUpdates(ui.Updates{
		Version:    buildVersion(),
		GitHubAPI:  update.DefaultAPI,
		Executable: executable(),
	})
	final, err := tea.NewProgram(m).Run()
	if err != nil {
		return err
	}
	if farewell := ui.Farewell(final); farewell != "" {
		fmt.Println(farewell)
	}
	return nil
}
