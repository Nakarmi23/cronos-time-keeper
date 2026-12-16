package paths_test

import (
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/build"
	"github.com/Nakarmi23/cronos-time-keeper/internal/paths"
)

// platform is a goos machine with the home directory home, the
// environment env and only the given files present.
func platform(goos, home string, env map[string]string, files ...string) paths.Platform {
	return paths.Platform{
		GOOS:   goos,
		Home:   home,
		Getenv: func(k string) string { return env[k] },
		Exists: func(p string) bool {
			for _, f := range files {
				if f == p {
					return true
				}
			}
			return false
		},
	}
}

func assertLocations(t *testing.T, got paths.Locations, config, database string) {
	t.Helper()
	if got.Config != config {
		t.Errorf("Config = %q, want %q", got.Config, config)
	}
	if got.Database != database {
		t.Errorf("Database = %q, want %q", got.Database, database)
	}
}

func TestXDGDirectoriesAreUsedWhenAbsolute(t *testing.T) {
	for _, goos := range []string{"linux", "darwin"} {
		t.Run(goos, func(t *testing.T) {
			got := paths.Locate(build.Release, platform(goos, "/home/ann", map[string]string{
				"XDG_CONFIG_HOME": "/xdg/config",
				"XDG_DATA_HOME":   "/xdg/data",
			}))
			assertLocations(t, got, "/xdg/config/cronos/config.toml", "/xdg/data/cronos/cronos.db")
		})
	}
}

func TestUnsetOrRelativeXDGKeepsTheHomeDotFolders(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"unset":    nil,
		"relative": {"XDG_CONFIG_HOME": "xdg/config", "XDG_DATA_HOME": "./xdg/data"},
	} {
		for _, goos := range []string{"linux", "darwin"} {
			t.Run(name+"/"+goos, func(t *testing.T) {
				got := paths.Locate(build.Release, platform(goos, "/home/ann", env))
				assertLocations(t, got,
					"/home/ann/.config/cronos/config.toml",
					"/home/ann/.local/share/cronos/cronos.db")
			})
		}
	}
}

// windowsEnv is a Windows user's AppData variables, with XDG set to show
// it is ignored there.
var windowsEnv = map[string]string{
	"APPDATA":         `C:\Users\ann\AppData\Roaming`,
	"LOCALAPPDATA":    `C:\Users\ann\AppData\Local`,
	"XDG_CONFIG_HOME": `C:\xdg\config`,
	"XDG_DATA_HOME":   `C:\xdg\data`,
}

func TestWindowsUsesAppData(t *testing.T) {
	got := paths.Locate(build.Release, platform("windows", `C:\Users\ann`, windowsEnv))

	assertLocations(t, got,
		`C:\Users\ann\AppData\Roaming\cronos\config.toml`,
		`C:\Users\ann\AppData\Local\cronos\cronos.db`)
}

const (
	oldWindowsConfig   = `C:\Users\ann\.config\cronos\config.toml`
	oldWindowsDatabase = `C:\Users\ann\.local\share\cronos\cronos.db`
	newWindowsConfig   = `C:\Users\ann\AppData\Roaming\cronos\config.toml`
	newWindowsDatabase = `C:\Users\ann\AppData\Local\cronos\cronos.db`
)

func TestWindowsKeepsUsingFilesFromEarlierInstalls(t *testing.T) {
	tests := []struct {
		name             string
		files            []string
		config, database string
	}{
		{"both old", []string{oldWindowsConfig, oldWindowsDatabase}, oldWindowsConfig, oldWindowsDatabase},
		{"only old database", []string{oldWindowsDatabase}, newWindowsConfig, oldWindowsDatabase},
		{"only old config", []string{oldWindowsConfig}, oldWindowsConfig, newWindowsDatabase},
		{"old and new", []string{oldWindowsConfig, oldWindowsDatabase, newWindowsConfig, newWindowsDatabase},
			newWindowsConfig, newWindowsDatabase},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := paths.Locate(build.Release, platform("windows", `C:\Users\ann`, windowsEnv, tt.files...))
			assertLocations(t, got, tt.config, tt.database)
		})
	}
}

func TestWindowsWithoutAppDataVariablesUsesTheProfileAppData(t *testing.T) {
	got := paths.Locate(build.Release, platform("windows", `C:\Users\ann`, nil))

	assertLocations(t, got, newWindowsConfig, newWindowsDatabase)
}

func TestDevelopmentBuildKeepsItsOwnFilesBesideTheReleaseBuilds(t *testing.T) {
	for name, tt := range map[string]struct {
		env              map[string]string
		config, database string
	}{
		"absolute XDG": {
			env:      map[string]string{"XDG_CONFIG_HOME": "/xdg/config", "XDG_DATA_HOME": "/xdg/data"},
			config:   "/xdg/config/cronos/config-dev.toml",
			database: "/xdg/data/cronos/cronos-dev.db",
		},
		"relative XDG": {
			env:      map[string]string{"XDG_CONFIG_HOME": "xdg/config", "XDG_DATA_HOME": "./xdg/data"},
			config:   "/home/ann/.config/cronos/config-dev.toml",
			database: "/home/ann/.local/share/cronos/cronos-dev.db",
		},
		"unset XDG": {
			config:   "/home/ann/.config/cronos/config-dev.toml",
			database: "/home/ann/.local/share/cronos/cronos-dev.db",
		},
	} {
		for _, goos := range []string{"linux", "darwin"} {
			t.Run(name+"/"+goos, func(t *testing.T) {
				got := paths.Locate(build.Development, platform(goos, "/home/ann", tt.env))
				assertLocations(t, got, tt.config, tt.database)
			})
		}
	}
}

func TestWindowsDevelopmentBuildUsesOnlyAppData(t *testing.T) {
	tests := map[string][]string{
		"no files":                   nil,
		"only old Release files":     {oldWindowsConfig, oldWindowsDatabase},
		"only old Development files": {`C:\Users\ann\.config\cronos\config-dev.toml`, `C:\Users\ann\.local\share\cronos\cronos-dev.db`},
	}
	for name, files := range tests {
		t.Run(name, func(t *testing.T) {
			got := paths.Locate(build.Development, platform("windows", `C:\Users\ann`, windowsEnv, files...))
			assertLocations(t, got,
				`C:\Users\ann\AppData\Roaming\cronos\config-dev.toml`,
				`C:\Users\ann\AppData\Local\cronos\cronos-dev.db`)
		})
	}
}
