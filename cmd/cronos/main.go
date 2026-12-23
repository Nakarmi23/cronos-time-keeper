package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"

	tea "charm.land/bubbletea/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/build"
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

// buildMarker is set to developmentMarker at build time, with -ldflags
// "-X main.buildMarker=development", by make run and make build. Nothing at
// run time can change it.
var buildMarker string

// developmentMarker is the buildMarker of a Development build.
const developmentMarker = "development"

func main() {
	locs, err := paths.Default(buildType())
	if err != nil {
		fmt.Fprintf(os.Stderr, "cronos: %v\n", err)
		os.Exit(1)
	}

	code := cli.Run(os.Args[1:], cli.Env{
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
		Build:           buildType(),
	})
	// Only now that the TUI has restored the terminal and the database is
	// closed does an Update's new version take this one's place.
	if relaunchAs != "" && code == 0 {
		if err := relaunch(executable(), relaunchAs); err != nil {
			fmt.Fprintf(os.Stderr, "cronos: updated to %s, but couldn't start it: %v; reopen Cronos\n", relaunchAs, err)
			code = 1
		}
	}
	os.Exit(code)
}

// updatedToEnv tells a relaunched Cronos the release it was updated to.
const updatedToEnv = "CRONOS_UPDATED_TO"

// relaunchAs is the tag of the release an Update in the TUI installed,
// which starts in this one's place once it quits, or "" for none.
var relaunchAs string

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

// buildType is which kind of build this binary is: a Development build when
// make marked it as one or it has no version at all, a Release build
// otherwise. See docs/adr/0004-development-builds-keep-their-own-data.md.
func buildType() build.Type {
	if buildMarker == developmentMarker || buildVersion() == "" {
		return build.Development
	}
	return build.Release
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

// runTUI runs the TUI, which checks for an Update as this build, and says
// so when this launch is the relaunch after one. An Update it installs
// is relaunched once it has quit.
func runTUI(svc *service.Service, cfg config.Config, configPath string) error {
	updatedTo := os.Getenv(updatedToEnv)
	// Whatever this process starts, such as an editor, isn't the relaunch.
	_ = os.Unsetenv(updatedToEnv)
	m := ui.New(svc, cfg, configPath).WithUpdates(ui.Updates{
		Version:    buildVersion(),
		GitHubAPI:  update.DefaultAPI,
		Executable: executable(),
		Relaunch:   func(tag string) { relaunchAs = tag },
		UpdatedTo:  updatedTo,
		Build:      buildType(),
	})
	_, err := tea.NewProgram(m).Run()
	return err
}
