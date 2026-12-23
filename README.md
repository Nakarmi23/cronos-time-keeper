# Cronos Time Keeper

[![Checks](https://github.com/Nakarmi23/cronos-time-keeper/actions/workflows/checks.yml/badge.svg)](https://github.com/Nakarmi23/cronos-time-keeper/actions/workflows/checks.yml)
[![Go 1.26+](https://img.shields.io/badge/go-1.26%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

A local-first time tracker for freelancers, built for the terminal.

![The Cronos TUI: Clients, Projects and Entries panes, narrowed to one Client, with a Timer running](docs/demo/tui.gif)

Cronos keeps track of who you work for, what you work on, and what that work
is worth. Use it as an interactive full-screen terminal UI, or script
every feature from the command line. It runs entirely on your machine: your
data never leaves it, it works offline, and there's no account, server or
subscription.

> **Status:** early development. Clients, Projects, rates, currencies and
> time tracking work in both the TUI and the CLI. Reports are next. See the
> [roadmap](#roadmap).

## Features

- **Local and private.** Your Clients, rates and hours stay on your computer.
  Nothing is uploaded, nothing needs a network, and no service can shut down
  or lock you out of your own data.
- **Two ways to use it.** Run `cronos` for the TUI, or `cronos <command>` for
  the same features from scripts.
- **Clients and Projects.** Organise work by Client, or keep side work in
  Personal Projects.
- **Rates and currencies.** Each Client has a Currency and an optional Default
  Rate, and each Project can set its own Rate. Cronos warns you when a change
  would alter money values, so 80 USD never quietly turns into 80 EUR.
- **Time tracking.** Start a Timer with a few words about what you're doing,
  and sort out the Project later if you like. Continue past work with one key,
  log forgotten time by hand, and see your Entries grouped by day with day and
  week totals.
- **Rate Snapshots.** Each Entry keeps the Rate and Currency it was tracked
  at, so later rate changes never rewrite what past work was worth.
- **Your history stays safe.** Archive old Clients and Projects instead of
  losing them. Anything with tracked time can't be deleted.
- **Made for scripting.** Every command prints a table, or JSON with `--json`.
  Warnings go to stderr, and destructive commands take `--yes` instead of
  asking when they're not run in a terminal.
- **Nothing to set up.** Cronos creates its database and config file the first
  time you use it; `--help`, `--version` and shell completion create neither.
  It's pure Go (no cgo), so you get a single static binary.

## Installation

### Install script

On macOS or Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/Nakarmi23/cronos-time-keeper/main/install.sh | sh
```

On Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/Nakarmi23/cronos-time-keeper/main/install.ps1 | iex
```

The script downloads the latest release for your OS and CPU, checks it
against the release's `checksums.txt`, and installs `cronos`:

| OS           | Installs to                      | PATH                                                          |
| ------------ | -------------------------------- | ------------------------------------------------------------- |
| macOS, Linux | `~/.local/bin/cronos`            | Tells you if the folder isn't on it                           |
| Windows      | `%LOCALAPPDATA%\Programs\cronos` | Adds the folder to your user `PATH` if it isn't on `PATH` yet |

To pick a release or a folder, set `CRONOS_VERSION` (e.g. `v0.1.0`) or
`CRONOS_INSTALL_DIR`. With `install.sh` you can also pass flags:

```sh
curl -fsSL https://raw.githubusercontent.com/Nakarmi23/cronos-time-keeper/main/install.sh | sh -s -- --version v0.1.0 --dir /usr/local/bin
```

To get a newer release later, see [Updating](#updating).

### Prebuilt binary

Download the archive for your platform from the
[latest release](https://github.com/Nakarmi23/cronos-time-keeper/releases/latest).
There are builds for macOS, Linux and Windows, on amd64 and arm64. Unpack
it and put `cronos` (`cronos.exe` on Windows) somewhere on your `PATH`:

```sh
tar -xzf cronos_<version>_darwin_arm64.tar.gz
sudo mv cronos /usr/local/bin/
```

`checksums.txt` in the release lists the SHA-256 of every archive.

### With Go

You need [Go](https://go.dev/dl/) 1.26 or later.

```sh
go install github.com/Nakarmi23/cronos-time-keeper/cmd/cronos@latest
```

### From source

```sh
git clone https://github.com/Nakarmi23/cronos-time-keeper.git
cd cronos-time-keeper
make build        # binary at bin/cronos
```

A binary from `make build` is a [Development build](#development-builds),
which keeps its own config and database. To use Cronos from source with your
real data, install a release or use `go install` instead.

### Updating

```sh
cronos update
```

`cronos update` installs the newest stable release straight away. It
downloads the archive for your OS and CPU, checks it against the release's
`checksums.txt`, and only then replaces the `cronos` binary you ran, so a
failed download leaves your copy as it was. It shows the download's
progress, then prints `Updated to vX.Y.Z`. You don't need to close the
terminal UI first: on Windows the running copy is moved aside and removed
on a later run. Your tracked time, Clients and Projects are never touched.

A [Development build](#development-builds) never Updates: the terminal UI
makes no check and shows no Release Notes, and `cronos update`, with or
without `--check`, refuses and points to the GitHub releases page.

- The terminal UI checks for a newer release when it opens, at most once a
  day, and offers it in a dialog: `y` updates, showing the download's
  progress, then Cronos starts again by itself in the same terminal, with
  the same arguments, and says `Updated to vX.Y.Z` in Messages; `n` or
  `esc` is Not now, asking again at the next daily check; Skip this version
  never offers that version again. A running Timer keeps running
  throughout. Turn the check off with [`check_for_updates`](#settings).
- The first time you open a newer version, however you got it, the
  terminal UI shows the [Release Notes](#release-notes) of every release
  since the version you last opened, newest first. A fresh install shows
  none.
- `cronos update --check` only tells you whether a newer release exists.
- Cronos needs write access to the folder its binary is in. If it's in a
  folder such as `/usr/local/bin`, run `sudo cronos update`.
- It works however you installed Cronos, including `go install`: that copy
  is replaced by the release binary. A build from source has no version and
  doesn't Update.
- Cronos v0.3.0 or earlier has no `cronos update`. There, or wherever
  `cronos update` isn't available, use the [update script](#update-script).

#### Update script

This updates the Cronos you already have, whatever version it is and
however you installed it. On macOS or Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/Nakarmi23/cronos-time-keeper/main/update.sh | sh
```

On Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/Nakarmi23/cronos-time-keeper/main/update.ps1 | iex
```

It finds the `cronos` that runs (the first on your `PATH`; on Windows, the
`cronos.exe` that `Get-Command cronos` finds) and, if a newer stable
release is out, runs the [install script](#install-script) to put that
release in its place, in the same folder. A `go install` copy is replaced
in place too, and no second copy is installed elsewhere. On Windows it
works while Cronos is open in another terminal. It prints
`Updated Cronos vOLD → vNEW` and the release's link, or
`Already up to date (vX.Y.Z)` when there's nothing newer.

- It takes no options: it only ever moves to the newest stable release.
- If Cronos isn't installed, it stops and points you to the install script.
- A build from source (version `dev`) isn't updated.
- If you can't write to the folder `cronos` is in, it stops before
  downloading anything and prints the command to run instead: with `sudo`
  on macOS and Linux, or from PowerShell opened as Administrator on Windows.

## Quick start

![The Cronos CLI: adding a Client and Project, logging time, running a Timer, and listing Entries as a table and Clients as JSON](docs/demo/cli.gif)

```sh
# Open the interactive TUI
cronos

# Or work from the command line
cronos client add "Acme Corp" --currency USD --rate 80
cronos project add "Website Redesign" --client acme-corp
cronos project list --client acme-corp
cronos project list --json

# Track time
cronos start website-redesign -d "Fix login bug"
cronos status
cronos stop
cronos entry add --project website-redesign --start 09:00 --duration 1h30m -d "Standup notes"
cronos entry list

# See every command and flag
cronos --help
```

The TUI opens on the Entries pane, with the cursor on the running Timer or
your newest Entry. `tab` moves between the Clients, Projects and Entries
panes, `n` adds an item, `e` edits it, `/` searches, and `q` quits. `s` starts
a Timer, `c` in Entries continues the Entry under the cursor, and `S` stops it.
`enter` on a Client or Project narrows the panes to its work, and `enter` on **No Project**
shows the time you haven't sorted yet. The hint bar at the
bottom shows the mode and the most useful keys, and `?` lists every key for
the focused pane.

The full lists are below: [Commands](#commands),
[TUI controls](#tui-controls) and [Configuration](#configuration).

## Commands

| Command                            | What it does |
| ---------------------------------- | ------------ |
| `cronos`                           | Open the TUI |
| `cronos --version`                 | Print the version, with `(development build)` added on a Development build (or `dev` when it has none) |
| `cronos start [project]`           | Start the Timer, on a Project or with no Project. `-d` sets the Description, `--at` starts it earlier today, `--billable`/`--no-billable` override Billable. If a Timer is running, it switches, asking for the old one's Description first if it has none (`--stop-description` in scripts) |
| `cronos stop`                      | Stop the Timer. `--at` stops it earlier today, `-d` sets the Description (needed when it has none) |
| `cronos status`                    | Show the running Timer and how long it has run |
| `cronos entry add`                 | Log time by hand: `--start` with `--end` or `--duration`, on `--date` (today by default), with `--project`, `-d` and `--billable`/`--no-billable` |
| `cronos entry list`                | List this week's Entries, newest first. `--from`/`--to` pick other days; `--client`, `--project`, `--personal` or `--no-project` narrow the list |
| `cronos entry show <id>`           | Show one Entry |
| `cronos entry edit <id>`           | Change an Entry's Description, Project (`--project`, `--no-project`), date, start, end or Billable |
| `cronos entry delete <id>`         | Permanently delete an Entry |
| `cronos client add <name>`         | Add a Client with its Currency and Default Rate |
| `cronos client list`               | List active Clients (`--archived` includes archived ones) |
| `cronos client show <client>`      | Show one Client |
| `cronos client edit <client>`      | Change a Client's name, Slug, Currency, Default Rate or notes |
| `cronos client archive <client>`   | Archive a Client and its active Projects |
| `cronos client restore <client>`   | Restore a Client and the Projects archived with it |
| `cronos client delete <client>`    | Permanently delete a Client that has no Projects |
| `cronos project add <name>`        | Add a Project for a Client (`--client`), or a Personal Project |
| `cronos project list`              | List active Projects, optionally for one Client (`--client`); `--archived` includes archived ones |
| `cronos project show <project>`    | Show one Project |
| `cronos project edit <project>`    | Change a Project's name, Slug, Rate or Billable, a Personal Project's Currency, or move it (`--to-client`, `--to-personal`) |
| `cronos project archive <project>` | Archive a Project |
| `cronos project restore <project>` | Restore a Project (its Client must not be archived) |
| `cronos project delete <project>`  | Permanently delete a Project with no tracked time |
| `cronos config get <key>`          | Print a setting |
| `cronos config set <key> <value>`  | Change a setting, creating the config file if needed |
| `cronos update`                    | Install the newest stable release in place of this binary, after checking it against the release's `checksums.txt`. Needs write access to the binary's folder. Builds with no version (built from source) don't Update |
| `cronos update --check`            | Show whether a newer stable release exists, with its link, without changing anything |

Some things that apply to every command:

- **Naming things.** A Client or Project can be given by its ID, Slug or
  name. If a name matches more than one, the command fails and lists the
  matches, so you can retry with a Slug, an ID or `--client`. Entries have
  no names, so use the ID that `entry list` shows.
- **Slugs.** Renaming a Client or Project keeps its Slug. Setting a new Slug
  replaces the old one, which stops working.
- **Output.** Commands print a table, or JSON with `--json`. In JSON, an
  Entry's start and end are in UTC and its `duration` is in seconds, and
  `status --json` prints `null` when no Timer is running. Warnings go to
  stderr, so they never mix into JSON.
- **Deleting.** `delete` asks before it deletes. When it isn't run in a
  terminal, as in scripts, it asks nothing and needs `--yes` instead.

## Shell completion

Cronos can complete its commands and flags. Generate the script for your
shell and load it the usual way, for example:

```sh
cronos completion zsh > "${fpath[1]}/_cronos"     # zsh
cronos completion bash > ~/.local/share/bash-completion/completions/cronos
cronos completion fish > ~/.config/fish/completions/cronos.fish
```

`cronos completion <shell> --help` explains each shell, PowerShell
included.

## TUI controls

The TUI opens with focus on the Entries pane, its cursor on the running
Timer or else the newest Entry; `h` or `1` goes to Clients.

The hint bar at the bottom shows the current mode, a few useful keys, and
`? help`. The modes are:

| Mode         | When                                   | Keys are |
| ------------ | -------------------------------------- | -------- |
| `NORMAL`     | Usually                                | Commands |
| `VISUAL (n)` | While `n` rows are selected            | Commands on those rows |
| `FILTER`     | While typing a search                  | Text |
| `INSERT`     | While a form is open                   | Text |
| `COMMAND`    | On the command line                    | Text |

### Everywhere

| Key                   | Action |
| --------------------- | ------ |
| `?`                   | Show every key for the focused pane (`?` or `esc` closes it) |
| `1` / `2` / `3` / `4` | Focus Clients, Projects, Entries or Messages |
| `tab` / `shift+tab`   | Focus the next or previous pane |
| `h` / `l`             | Focus the left or right column |
| `s`                   | Start a Timer in the Start popup |
| `S`                   | Stop the running Timer, asking for a Description if it has none |
| `X`                   | Clear all narrowing in Projects and Entries, keeping searches |
| `:`                   | Open the [command line](#command-line) |
| `esc`                 | Close the innermost thing: a popup, form or dialog, then the selection, then the search. It never quits |
| `q`                   | Quit (in `NORMAL` mode) |
| `ctrl+c`              | Quit, always |

### Moving in lists

Clients, Projects and Entries scroll inside their pane and show where you
are in the bottom border, such as `12 of 240`.

| Key                 | Action |
| ------------------- | ------ |
| `↑`/`k`, `↓`/`j`    | Move up or down a row |
| `gg` / `G`          | Jump to the top or bottom |
| `ctrl+d` / `ctrl+u` | Move down or up half a page |
| `ctrl+f` / `ctrl+b` | Move down or up a full page |

### Clients pane

| Key           | Action |
| ------------- | ------ |
| `n`           | Add a Client |
| `e`           | Edit the selected Client |
| `enter`       | Narrow Projects and Entries to this Client or Personal (on **All**, clear the narrowing) |
| `a`           | Archive the Client and its active Projects |
| `r`           | Restore the Client |
| `d`           | Delete the Client, after confirming |
| `V` / `space` | Select rows ([visual mode](#visual-mode)) |
| `/`           | Search by name or Slug |
| `.`           | Show or hide archived Clients |
| `x`           | Clear all narrowing |

### Projects pane

| Key           | Action |
| ------------- | ------ |
| `n`           | Add a Project |
| `e`           | Edit or move the selected Project |
| `enter`       | Narrow Entries to this Project (on **No Project**, to Entries with no Project) |
| `a`           | Archive the Project |
| `r`           | Restore the Project (its Client must not be archived) |
| `d`           | Delete the Project, after confirming |
| `V` / `space` | Select rows ([visual mode](#visual-mode)) |
| `/`           | Search by name or Slug |
| `.`           | Show or hide archived Projects |
| `x`           | Clear the narrowing |

### Entries pane

| Key           | Action |
| ------------- | ------ |
| `c`           | Continue the finished Entry under the cursor, after confirming: start a new Timer with its Description, Project and Billable |
| `n`           | Add an Entry |
| `e`           | Edit the Entry, or move it to another Project |
| `d`           | Delete the Entry, after confirming |
| `V` / `space` | Select Entries ([visual mode](#visual-mode)) |
| `/`           | Search by Description, Project or Client name |
| `x`           | Widen the narrowing one step: Project → Client → everything |

In a search, `enter` keeps the search and `esc` clears it.

### Visual mode

`V` or `space` in Clients, Projects or Entries starts selecting rows, so you
can act on several at once.

| Key     | Action |
| ------- | ------ |
| `V`     | Select from here to wherever the cursor moves |
| `space` | Select or unselect this row |
| `a`     | Archive every selected Client or Project |
| `r`     | Restore every selected Client or Project |
| `d`     | Delete every selected item, after confirming once |
| `b`     | Flip Billable on every selected Entry |
| `m`     | Move every selected Entry to a Project, or No Project |
| `esc`   | Clear the selection |

Items that can't be changed, such as a Client that still has Projects, are
skipped and listed with the reason in Messages. The rest are changed.

### Forms and dialogs

Add and edit forms open as a popup and take typing straight away.

| Key                                   | Action |
| ------------------------------------- | ------ |
| `tab`/`↓`, `shift+tab`/`↑`            | Next or previous field |
| `←`/`h`, `→`/`l`                      | Change a choice, such as a Project's Client |
| `space`                               | Flip Billable |
| Typing, then `↑`/`↓` or `ctrl+p`/`ctrl+n` | Search a Project picker and move between matches |
| `enter`                               | Save |
| `esc`                                 | Cancel |

In a confirmation dialog, Cancel is focused first. `y` confirms, `n` or
`esc` cancels, and `←`/`→`, `tab`, `enter` and `space` work the buttons. An
error popup closes with `y`, `enter` or `esc`.

The Update dialog shows `vCurrent → vNew` and a link to the release. Not
now is focused first. `y` updates, `n` or `esc` is Not now, and `←`/`→`,
`tab`, `enter` and `space` work the buttons, including Skip this version.
Other keys do nothing while it's open. It waits until no form or dialog is
open. While the Update downloads, the dialog shows its progress
(`Downloading vX.Y.Z… 45%`) and other keys do nothing: `esc` asks `Cancel
the Update? (y/n)`, where `y` cancels it and keeps the version you have,
and `n` or `esc` goes back to the progress, the download carrying on
meanwhile. Once installed, the dialog says it's getting the release's
Release Notes, which can't be cancelled. `ctrl+c` still quits.

#### Release Notes

The Release Notes dialog opens the first time a newer version of Cronos
is opened on a machine, with the Release Notes of every release since the
version last opened there, newest first. It waits until no form or dialog
is open, and comes before an Update dialog. `↑`/`k` and `↓`/`j` scroll,
as do `ctrl+d`/`ctrl+u`, `ctrl+f`/`ctrl+b`, `gg`, `G` and the mouse wheel,
wherever the pointer is; `esc` or
`enter` closes it, and other keys do nothing. After an Update, in the
terminal UI or with `cronos update`, the Release Notes are saved, so they
show even offline. Otherwise they're fetched from GitHub when the terminal
UI opens; if that fails, they're shown at the next launch instead.

### Command line

`:` opens the command line in the hint bar. `enter` runs the command and
`esc` cancels.

| Command              | What it does |
| -------------------- | ------------ |
| `:q`, `:quit`        | Quit |
| `:set <key> <value>` | Change a [setting](#settings) and save it to the config file |

### Mouse

The mouse works in `NORMAL` and `VISUAL` mode. Every mouse action also has
a key.

| Mouse             | Action |
| ----------------- | ------ |
| Click a pane      | Focus it |
| Click a row       | Move the cursor to it |
| Scroll the wheel  | Scroll the list or Messages under the pointer, three rows at a time |

While the [Release Notes](#release-notes) are open, the wheel scrolls them
instead, three lines a notch wherever the pointer is, and clicks do nothing.

To select text while Cronos has the mouse, hold `shift` (or `option` in some
macOS terminals).

## Configuration

Cronos creates its config file and database the first time you use it, in
the place each platform expects. `--help`, `--version` and shell completion
create neither.

| What     | Linux and macOS                                                  | Windows                           |
| -------- | ---------------------------------------------------------------- | --------------------------------- |
| Config   | `$XDG_CONFIG_HOME/cronos/config.toml`, else `~/.config/cronos/`  | `%AppData%\cronos\config.toml`    |
| Database | `$XDG_DATA_HOME/cronos/cronos.db`, else `~/.local/share/cronos/` | `%LocalAppData%\cronos\cronos.db` |

The XDG variables count only when they're absolute paths. On Windows, a
config file or database from an earlier version, in `.config\cronos\` or
`.local\share\cronos\` under your profile, keeps being used until one
exists at the new location.

A [Development build](#development-builds) keeps its own
`config-dev.toml` and `cronos-dev.db` in the same folders, and never uses
the earlier Windows locations.

To back up your data, copy the database file.

### Settings

Change a setting by editing the config file, with `cronos config set`, or
with `:set` in the TUI:

```sh
cronos config set default_currency EUR
cronos config get default_currency
```

| Key                | What it does | Values | Default |
| ------------------ | ------------ | ------ | ------- |
| `default_currency` | Currency for new Clients and Personal Projects | Any ISO 4217 code, e.g. `EUR` | `USD` |
| `date_format`      | How dates are shown: `2026-10-24`, `24/10/2026` or `10/24/2026` | `iso`, `dmy`, `mdy` | `iso` |
| `time_format`      | How times are shown: `14:05` or `2:05 PM` | `24h`, `12h` | `24h` |
| `week_start`       | First day of the week, for the week `cronos entry list` shows | `monday` … `sunday` | `monday` |
| `check_for_updates` | Whether the TUI checks for a newer release when it opens, at most once a day. `cronos update` works either way | `true`, `false` | `true` |

Settings only fill in defaults for new items, choose how things look, and
turn the TUI's check for an Update on or off. Changing a setting never
changes data you already have. If a setting in the
file is invalid, `cronos` stops with an error naming it until you fix it.

## Roadmap

- [x] Clients and Projects, with archive, restore and delete
- [x] Rates, Default Rates and Currencies
- [x] TUI with Clients, Projects and Entries panes
- [x] Table and JSON output
- [x] Time tracking (Timer and Entries)
- [x] Rate Snapshots on tracked time
- [ ] Reports and totals
- [ ] Invoicing
- [ ] Backup, restore and export (CSV / JSON)

Not planned: multiple users, sync, or remote storage. Cronos is meant to stay a
single-user, local tool.

## Development

Cronos is written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Lip Gloss](https://github.com/charmbracelet/lipgloss) and
[Cobra](https://github.com/spf13/cobra), and stores data with
[modernc.org/sqlite](https://gitlab.com/cznic/sqlite).

```sh
make run      # run the app
make build    # build to bin/cronos
make test     # run the tests
make fmt      # gofmt
make vet      # go vet
make vulncheck  # govulncheck: known vulnerabilities in code Cronos calls
make dev-reset  # delete development config, database and .sandbox/
```

### Development builds

`make run` and `make build` make a **Development build**, and so does any
build with no version at all, such as `go run ./cmd/cronos`. Every other
build is a **Release build**: GitHub releases, `go install`, and a plain
`go build` in a git checkout, which Go stamps with a version. Which kind a binary is gets fixed when it's built; no flag,
setting or environment variable changes it.

A Development build keeps its own config file and database, so work on
Cronos never touches your real data. They sit beside the Release build's,
in the folders listed under [Configuration](#configuration), and start
empty or from defaults:

| What     | Release build | Development build |
| -------- | ------------- | ----------------- |
| Config   | `config.toml` | `config-dev.toml` |
| Database | `cronos.db`   | `cronos-dev.db`   |

A Development build says so, with a dim `dev` tag after the app name in
the TUI's status bar and `(development build)` in `cronos --version`, so
you're always clear which data is on screen.

`make dev-reset` throws away the Development build's files in one step:
`config-dev.toml`, `cronos-dev.db` (with any SQLite sidecar files) and the
gitignored `.sandbox/` folder. It succeeds whether or not those files exist
and never touches the Release build's `config.toml` or `cronos.db`, so it is
a safe way to start over after a messy debugging session or when another
branch's migrations left the development database wrong.

When working on Cronos, build with `make`, not a plain `go build` or
`go install` from the repo: those make a Release build, which uses your
real config and database. `make build VERSION=…` is still a Development
build.

A Development build never Updates, so the binary you're working on is never
replaced: no Update check or offer, no Release Notes, and `cronos update`
refuses. Install a release from the
[GitHub releases page](https://github.com/Nakarmi23/cronos-time-keeper/releases)
to Update.

Project layout:

```
cmd/cronos/        entrypoint
internal/build/    which kind of build a binary is (Release or Development)
internal/cli/      Cobra commands
internal/config/   config file loading and defaults
internal/paths/    where the config file and database live on each platform
internal/service/  domain logic and SQLite storage
internal/ui/       Bubble Tea models, views and styles
docs/adr/          architecture decision records
```

`CONTEXT.md` defines the domain terms (Client, Project, Rate and so on), and
`docs/adr/` records the main design decisions.

`CLAUDE.md` and `docs/agents/` are instructions for AI coding agents that
work on this repo. You don't need them to use or contribute to Cronos.

## Inspiration

Cronos borrows ideas from a few tools that do their jobs well:

- [Timewarrior](https://timewarrior.net/): fast time tracking from the
  command line.
- [lazygit](https://github.com/jesseduffield/lazygit): a keyboard-driven
  terminal UI built from panes.
- [Clockify](https://clockify.me/): organising time by Client and Project,
  with rates that turn hours into money.

## Contributing

Issues and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md)
for how to set up, the commit style, and what a pull request needs. Please
follow the [Code of Conduct](CODE_OF_CONDUCT.md), and report security
problems privately as described in [SECURITY.md](SECURITY.md).

## License

Cronos is released under the [MIT License](LICENSE).
