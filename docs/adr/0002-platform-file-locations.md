# Put the config file and database where each platform expects them

Cronos used to keep its config file at `~/.config/cronos/config.toml` and its
database at `~/.local/share/cronos/cronos.db` on every platform. That ignored
the XDG base directory variables Linux and macOS users set to organise their
home directory, and it put Unix-style dot-folders in Windows profiles.

Cronos now locates both files per platform:

- **Linux and macOS:** `$XDG_CONFIG_HOME/cronos/` and `$XDG_DATA_HOME/cronos/`
  when those are absolute paths (the XDG spec says relative values are
  ignored), otherwise `~/.config/cronos/` and `~/.local/share/cronos/` as
  before, so no existing data moves.
- **Windows:** `%AppData%\cronos\` for the config file, which is a roaming
  preference, and `%LocalAppData%\cronos\` for the database, which is
  machine-local data. If either variable is unset, its usual place under
  the profile, `AppData\Roaming` or `AppData\Local`, is used.
- **Earlier Windows installs:** a config file or database found at the old
  `.config` / `.local\share` location under the profile, with none at the
  new one, keeps being used, so nobody loses data.

The locations are still not a Cronos setting: there is no flag or config key
for them, only the platform's own conventions.

A Development build keeps its own `config-dev.toml` and `cronos-dev.db` in
these same directories, without the earlier-Windows-install fallback; see
ADR 0004.

## Considered Options

- **Keep one fixed path everywhere**: simplest to document, but wrong for
  users who set XDG variables and foreign on Windows.
- **`os.UserConfigDir`**: on macOS it is `~/Library/Application Support`,
  which would move existing data and ignore XDG, which terminal users on
  macOS commonly set.
- **Move old Windows files to the new location**: tidier, but moving a
  database the user may be backing up by path is riskier than reading it
  where it is.

## Consequences

- The rules live in `internal/paths`, as a pure function of the platform, so
  every platform's rules are tested on any machine.
- On Windows, a file from an earlier install stays at the old location until
  the user moves it; Cronos picks up the new location once a file is there.
