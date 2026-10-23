# Cronos Time Keeper

## Overview

Cronos Time Keeper is a single-user tool for tracking the time you spend on
work and turning it into billable records. It is aimed at freelancers and
anyone who bills by the hour.

It runs entirely in the terminal, with two equivalent ways to use it:

- **TUI** — running `cronos` with no arguments opens an interactive,
  full-screen terminal UI.
- **CLI** — `cronos <command> …` does the same things non-interactively, so
  every capability can be scripted.

All data lives in one local SQLite file. No account, server, or setup is needed.

## Direction

- **Organise work.** Record who you work for (**Clients**) and what you work
  on (**Projects**). Side or internal work goes in **Personal Projects**.
- **Know what work is worth.** Each Client has a **Currency** and an optional
  **Default Rate**, and each Project can override it with its own **Rate**.
  Projects are **Billable** by default when they belong to a Client.
- **Track time** against Projects. Each piece of tracked time keeps a
  **Rate Snapshot**, so later rate changes never rewrite history.
- **Report and bill** from that tracked time.
- **Keep history safe.** Old Clients and Projects are **Archived** rather than
  lost. Anything with tracked time can never be **Deleted**.

See `CONTEXT.md` for the exact meaning of these terms.

## Status

Early foundations. `cronos` opens a full-screen TUI with a tab bar, a
Clients tab and a Projects tab, and the command line exists alongside it. The Clients tab lists
active Clients with their Currency and Default Rate, searches them, and can
show archived ones too. Clients can be added, edited, archived, restored and
deleted there under the same rules as the CLI: a new Client's Slug follows
its name until you type one, its Currency starts as `default_currency`,
problems such as a taken name appear beside the field, and warnings such as
a Currency change appear after saving. The Projects tab lists active
Projects with their Client (`—` for Personal Projects), Currency, effective
Rate and Billable, searches them, can show archived ones too, and archives,
restores and deletes them as the Clients tab does. A Client filter narrows
it to one Client's Projects or to Personal ones, and `enter` on a Client in
the Clients tab opens the Projects tab filtered to that Client. Projects can be added and
edited there, with a Client picker that offers "No client (Personal)": a
Currency field appears only for a Personal Project, starting as
`default_currency`, and Billable follows the chosen Client until you set it.
A new Project starts with the filtered Client, if any.
Choosing another Client moves the Project, and warnings such as a cleared
Rate after a Currency change appear after saving. Clients can be added,
listed, shown and edited from the CLI, with a Currency and an optional
Default Rate. Changing a Client's Currency keeps the numbers of its Default
Rate and its Projects' Rates (rounded if the new Currency has fewer decimal
places) and warns about each one.
A config file holds preferences, and a new Client's Currency defaults to the
configured `default_currency` (USD unless changed).
Projects can be added, listed and shown from the CLI, either for a Client
(using its Currency, Billable by default) or as Personal Projects with their
own Currency (not Billable by default). A Project without its own Rate uses
its Client's Default Rate, and is shown as "not billable yet" when neither
is set. The same Project name can be used under different Clients.
Projects can be edited and moved to another Client or to or from Personal.
A move that changes a Project's Currency clears its own Rate and warns, so
80 USD never silently becomes 80 EUR.
Clients and Projects can be archived and restored. Archiving a Client also
archives its active Projects, and restoring it brings back only those; a
Project archived on its own stays archived. Archived items are hidden from
lists unless asked for, keep their names and Slugs, and an archived Client
takes no new or moved-in Projects.
Clients and Projects can be deleted for good, which frees their names and
Slugs. A Client can only be deleted once it has no Projects, active or
archived. Deleting asks for confirmation, or needs `--yes` when not run
from a terminal.
The local database is created automatically on first run. No time-keeping
features exist yet.

## Features

| Feature                                        | Status  |
| ---------------------------------------------- | ------- |
| CLI alongside the TUI (`cronos --help`)        | Done    |
| Local SQLite storage, no setup needed          | Done    |
| Add, list, show and edit Clients (CLI)         | Done    |
| Archive and restore Clients                    | Done    |
| Delete Clients                                 | Done    |
| Add, list, show and edit Projects (CLI)        | Done    |
| Move Projects between Clients and Personal     | Done    |
| Archive and restore Projects                   | Done    |
| Delete Projects                                | Done    |
| Rates, Default Rates and Currencies            | Started |
| TUI with a tab bar and a Clients tab           | Done    |
| Projects tab in the TUI                        | Done    |
| CLI for Clients and Projects (table or JSON)   | Started |
| Config file for defaults (e.g. currency)       | Done    |
| Time tracking (timers and time entries)        | Later   |
| Reports and totals                             | Later   |
| Invoicing                                      | Later   |
| Backup and restore                             | Later   |
| Export (CSV / JSON)                            | Later   |

**Not planned:** multiple users, sync, or remote storage.

## Commands

| Command                       | What it does                                   |
| ----------------------------- | ---------------------------------------------- |
| `cronos`                      | Open the TUI                                   |
| `cronos client add <name>`    | Add a Client with its Currency and Default Rate |
| `cronos client list`          | List active Clients (`--archived` includes archived ones) |
| `cronos client show <client>` | Show one Client, by ID, Slug or name           |
| `cronos client edit <client>` | Change a Client's name, Slug, Currency, Default Rate or notes |
| `cronos client archive <client>` | Archive a Client and its active Projects    |
| `cronos client restore <client>` | Restore a Client and the Projects archived with it |
| `cronos client delete <client>` | Permanently delete a Client that has no Projects |
| `cronos project add <name>`   | Add a Project for a Client (`--client`) or a Personal Project |
| `cronos project list`         | List active Projects, optionally for one Client (`--client`); `--archived` includes archived ones |
| `cronos project show <project>` | Show one Project, by ID, Slug or name (`--client` picks between same-named Projects) |
| `cronos project edit <project>` | Change a Project's name, Slug, Rate or Billable, or move it (`--to-client`, `--to-personal`) |
| `cronos project archive <project>` | Archive a Project                          |
| `cronos project restore <project>` | Restore a Project (its Client must not be archived) |
| `cronos project delete <project>` | Permanently delete a Project with no tracked time |
| `cronos config get <key>`     | Print a setting from the config file           |
| `cronos config set <key> <v>` | Change a setting, creating the file if needed  |

Commands print a table by default; add `--json` for JSON. Warnings, such as
after a Currency change, go to stderr so they never mix into JSON output.

A name used by several Projects (or a Client name that is also another
Client's Slug) is ambiguous: the command fails and lists the matches with
their Client, Slug and ID, so you can retry with a Slug, an ID or `--client`.

`delete` asks for confirmation first. When stdin is not a terminal, as in
scripts, it asks nothing and needs `--yes` instead.

Renaming a Client or Project keeps its Slug. A new Slug replaces the old
one, which stops working.

## Configuration

Preferences live in `~/.config/cronos/config.toml`, edited by hand or with
`cronos config set`. Values written by hand are checked the same way, and
`cronos` stops with an error naming the bad setting until it is fixed. Settings
only fill in defaults for new items and choose how things look; changing a
setting never changes existing data. The database
location is fixed and not configurable.

On every start, `cronos` creates the file if it is missing and writes the
default for any unset setting that has one; settings you have chosen are kept.
If the file can't be written, `cronos` warns and uses the defaults for that
run only.

| Key                | What it does                                  | Values                      | Default  |
| ------------------ | --------------------------------------------- | --------------------------- | -------- |
| `default_currency` | Currency for new Clients and Personal Projects without `--currency` | Any ISO 4217 code, e.g. NPR | `USD`    |
| `date_format`      | How dates are shown (not used yet)            | `iso`, `dmy`, `mdy`         | `iso`    |
| `week_start`       | First day of the week (not used yet)          | `monday` … `sunday`         | `monday` |

## Keybindings

The help line at the bottom of the TUI shows the keys that apply on screen,
wrapping onto more lines when they don't fit.

| Key            | Action |
| -------------- | ------ |
| `q` / `ctrl+c` | Quit (`q` types a letter in a form or search, and does nothing in a confirmation dialog) |
| `tab` / `shift+tab` | Switch to the next or previous tab (in a form, `tab` moves between fields instead) |

### Clients tab

| Key             | Action                                        |
| --------------- | --------------------------------------------- |
| `↑`/`k`, `↓`/`j` | Move through the list                        |
| `n`             | Add a Client                                  |
| `e`             | Edit the selected Client                      |
| `enter`         | Show the selected Client's Projects in the Projects tab (archived ones too, for an archived Client) |
| `a`             | Archive the selected Client and its active Projects |
| `r`             | Restore the selected Client                   |
| `d`             | Delete the selected Client, after confirming in a dialog |
| `/`             | Search by name or Slug (`enter` keeps the search, `esc` clears it) |
| `v`             | Show or hide archived Clients                 |

### Projects tab

| Key             | Action                                        |
| --------------- | --------------------------------------------- |
| `↑`/`k`, `↓`/`j` | Move through the list                        |
| `n`             | Add a Project                                 |
| `e` / `enter`   | Edit or move the selected Project             |
| `a`             | Archive the selected Project                  |
| `r`             | Restore the selected Project (its Client must not be archived) |
| `d`             | Delete the selected Project, after confirming in a dialog |
| `/`             | Search by name or Slug (`enter` keeps the search, `esc` clears it) |
| `v`             | Show or hide archived Projects                |
| `c`             | Filter by Client: each Client in turn, then Personal Projects, then all (archived Clients only while archived Projects are shown) |
| `x`             | Clear the Client filter                       |

In the add and edit forms, `tab`/`↓` and `shift+tab`/`↑` move between fields,
`enter` saves and `esc` cancels. On a choice, such as a Project's Client or
Billable, `←`/`h` and `→`/`l` change it, and space flips Billable.

A confirmation dialog has a Cancel button, focused when it opens, and a
button for the action, such as Delete. Each button shows its shortcut. `←`/`h` and `→`/`l` move
between them, `tab` toggles, and `enter` or space presses the focused one. `y` presses the
action button and `n` or `esc` cancels.
