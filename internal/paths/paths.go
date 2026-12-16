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

// Build is which kind of build is locating its files. See
// docs/adr/0004-development-builds-keep-their-own-data.md.
type Build int

const (
	// Release is a build meant for use, sharing one config file and
	// database with every other Release build on the machine.
	Release Build = iota
	// Development is a build made while working on Cronos, which keeps
	// its own config file and database beside the Release build's.
	Development
)

// The directory Cronos keeps its files in.
const appDir = "cronos"

// files returns the names of b's config file and database.
func (b Build) files() (config, database string) {
	if b == Development {
		return "config-dev.toml", "cronos-dev.db"
	}
	return "config.toml", "cronos.db"
}

// Locations is where the config file and the database live.
type Locations struct {
	Config   string
	Database string
}

// Default returns where b's config file and database live on this
// machine.
func Default(b Build) (Locations, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Locations{}, fmt.Errorf("find home directory: %w", err)
	}
	locs := Locate(b, Platform{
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

// Locate returns where b's config file and database live on p.
func Locate(b Build, p Platform) Locations {
	configFile, databaseFile := b.files()
	if p.GOOS == "windows" {
		config := windowsJoin(appDataDir(p, "APPDATA", "Roaming"), appDir, configFile)
		database := windowsJoin(appDataDir(p, "LOCALAPPDATA", "Local"), appDir, databaseFile)
		if b == Development {
			// The old locations predate Development builds, so a
			// Development build never falls back to them.
			return Locations{Config: config, Database: database}
		}
		return Locations{
			Config: oldIfOnlyThere(p, config,
				windowsJoin(p.Home, ".config", appDir, configFile)),
			Database: oldIfOnlyThere(p, database,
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
