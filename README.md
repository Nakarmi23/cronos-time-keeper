# Cronos Time Keeper

A local-first time tracker for freelancers, built for the terminal.

Cronos keeps track of who you work for, what you work on, and what that work
is worth. Use it as an interactive full-screen terminal UI, or script
every feature from the command line. Your data lives in one SQLite file on your
machine, so there's no account, server, or sync to set up.

> **Status:** early development. Clients, Projects, rates, currencies and
> time tracking work in both the TUI and the CLI. Reports are next. See the
> [roadmap](#roadmap).

## Features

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
  time it runs. It's pure Go (no cgo), so you get a single static binary.

## Installation

You need [Go](https://go.dev/dl/) 1.26 or later.

```sh
go install github.com/Nakarmi23/cronos-time-keeper/cmd/cronos@latest
```

Or build from source:

```sh
git clone https://github.com/Nakarmi23/cronos-time-keeper.git
cd cronos-time-keeper
make build        # binary at bin/cronos
```

## Quick start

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

In the TUI, `tab` moves between the Clients, Projects and Entries panes, `n`
adds an item, `e` edits it, `/` searches, and `q` quits. `s` starts a Timer
(or continues the Entry under the cursor), and `S` stops it. `enter` on a
Client or Project narrows the panes to its work, and `enter` on **No Project**
shows the time you haven't sorted yet. The hint bar at the
bottom shows the mode and the most useful keys, and `?` lists every key for
the focused pane.

For every command, keybinding and setting, see [PRODUCT.md](PRODUCT.md).

## Configuration

| What     | Where                             |
| -------- | --------------------------------- |
| Config   | `~/.config/cronos/config.toml`    |
| Database | `~/.local/share/cronos/cronos.db` |

Edit the config by hand or with `cronos config set <key> <value>`:

```sh
cronos config set default_currency EUR
cronos config get default_currency
```

Settings only provide defaults for new items. Changing a setting never
changes data you already have. To back up your data, copy the database file.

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
```

Project layout:

```
cmd/cronos/        entrypoint
internal/cli/      Cobra commands
internal/config/   config file loading and defaults
internal/service/  domain logic and SQLite storage
internal/ui/       Bubble Tea models, views and styles
docs/adr/          architecture decision records
```

`CONTEXT.md` defines the domain terms (Client, Project, Rate and so on), and
`docs/adr/` records the main design decisions.

## Contributing

Issues and pull requests are welcome. Before you start on anything big, please
[open an issue](https://github.com/Nakarmi23/cronos-time-keeper/issues) so we
can agree on the approach.

- Write commit messages in the [Conventional Commits](https://www.conventionalcommits.org/)
  style, e.g. `feat(ui): add timer view`.
- Keep each commit to one logical change that builds and passes tests on its
  own.
- Run `make fmt`, `make vet` and `make test` before opening a PR.
- If your change adds or alters a feature, command or keybinding, update
  `PRODUCT.md` in the same PR.

## License

Cronos is released under the [MIT License](LICENSE).
