// Package paths locates the config file and the database where each
// platform expects them. See docs/adr/0002-platform-file-locations.md.
package paths

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Platform is what locating the files reads from the machine, so the rules
// can be checked for any platform on any machine.
type Platform struct {
	// GOOS is the operating system, as runtime.GOOS names it.
	GOOS string
	// Home is the user's home directory.
	Home string
	// Getenv reads an environment variable, "" when unset.
	Getenv func(key string) string
	// Exists reports whether a file is at the path.
	Exists func(path string) bool
}

// The directory Cronos keeps its files in, and the files' names.
const (
	appDir       = "cronos"
	configFile   = "config.toml"
	databaseFile = "cronos.db"
)

// Locations is where the config file and the database live.
type Locations struct {
	Config   string
	Database string
}

// Default returns where the config file and the database live on this
// machine.
func Default() (Locations, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Locations{}, fmt.Errorf("find home directory: %w", err)
	}
	locs := Locate(Platform{
		GOOS:   runtime.GOOS,
		Home:   home,
		Getenv: os.Getenv,
		Exists: func(p string) bool {
			_, err := os.Stat(p)
			return err == nil
		},
	})
	return Locations{Config: filepath.Clean(locs.Config), Database: filepath.Clean(locs.Database)}, nil
}

// Locate returns where the config file and the database live on p.
func Locate(p Platform) Locations {
	if p.GOOS == "windows" {
		return Locations{
			Config: oldIfOnlyThere(p,
				windowsJoin(appDataDir(p, "APPDATA", "Roaming"), appDir, configFile),
				windowsJoin(p.Home, ".config", appDir, configFile)),
			Database: oldIfOnlyThere(p,
				windowsJoin(appDataDir(p, "LOCALAPPDATA", "Local"), appDir, databaseFile),
				windowsJoin(p.Home, ".local", "share", appDir, databaseFile)),
		}
	}
	return Locations{
		Config:   path.Join(xdgDir(p, "XDG_CONFIG_HOME", ".config"), appDir, configFile),
		Database: path.Join(xdgDir(p, "XDG_DATA_HOME", ".local/share"), appDir, databaseFile),
	}
}

// xdgDir is the directory the XDG variable key names, or fallback under
// the home directory when it is unset. The spec says a relative value is
// ignored.
func xdgDir(p Platform, key, fallback string) string {
	if dir := p.Getenv(key); path.IsAbs(dir) {
		return dir
	}
	return path.Join(p.Home, fallback)
}

// oldIfOnlyThere returns old, the path earlier versions used on every
// platform, when a file is there and none is at current yet, so nobody
// loses data. Otherwise it returns current.
func oldIfOnlyThere(p Platform, current, old string) string {
	if !p.Exists(current) && p.Exists(old) {
		return old
	}
	return current
}

// appDataDir is the directory the Windows variable key names, or
// AppData\<fallback> under the home directory when it is unset.
func appDataDir(p Platform, key, fallback string) string {
	if dir := p.Getenv(key); dir != "" {
		return dir
	}
	return windowsJoin(p.Home, "AppData", fallback)
}

// windowsJoin joins elems with backslashes, whatever machine this runs on.
func windowsJoin(elems ...string) string {
	return strings.Join(elems, `\`)
}
