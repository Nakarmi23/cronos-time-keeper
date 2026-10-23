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

Early foundations. `cronos` opens a full-screen welcome view that can be
quit, and the command line exists alongside it. Clients can be added,
listed, shown and edited from the CLI, with a Currency and an optional
Default Rate. Changing a Client's Currency keeps its Default Rate's number
(rounded if the new Currency has fewer decimal places) and warns about it.
A config file holds preferences, and a new Client's Currency defaults to the
configured `default_currency` (USD unless changed).
The local database is created automatically on first run. No time-keeping
features exist yet. Archiving and deleting Clients, and Projects, are next.

## Features

| Feature                                        | Status  |
| ---------------------------------------------- | ------- |
| Welcome screen                                 | Done    |
| CLI alongside the TUI (`cronos --help`)        | Done    |
| Local SQLite storage, no setup needed          | Done    |
| Add, list, show and edit Clients (CLI)         | Done    |
| Archive and delete Clients                     | Planned |
| Manage Projects, including Personal Projects   | Planned |
| Rates, Default Rates and Currencies            | Started |
| TUI with Clients and Projects tabs             | Planned |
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
| `cronos client list`          | List active Clients                            |
| `cronos client show <client>` | Show one Client, by ID, Slug or name           |
| `cronos client edit <client>` | Change a Client's name, Slug, Currency, Default Rate or notes |
| `cronos config get <key>`     | Print a setting from the config file           |
| `cronos config set <key> <v>` | Change a setting, creating the file if needed  |

Commands print a table by default; add `--json` for JSON. Warnings, such as
after a Currency change, go to stderr so they never mix into JSON output.

Renaming a Client keeps its Slug. A new Slug replaces the old one, which stops
working.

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
| `default_currency` | Currency for new Clients without `--currency` | Any ISO 4217 code, e.g. NPR | `USD`    |
| `date_format`      | How dates are shown (not used yet)            | `iso`, `dmy`, `mdy`         | `iso`    |
| `week_start`       | First day of the week (not used yet)          | `monday` … `sunday`         | `monday` |

## Keybindings

| Key            | Action |
| -------------- | ------ |
| `q` / `ctrl+c` | Quit   |
