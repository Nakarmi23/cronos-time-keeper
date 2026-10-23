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
quit, and the command line exists alongside it: `cronos --help` shows the
available commands, which Client and Project commands will join. The local
database is created automatically on first run. No time-keeping features
exist yet. Managing Clients and Projects is next.

## Features

| Feature                                        | Status  |
| ---------------------------------------------- | ------- |
| Welcome screen                                 | Done    |
| CLI alongside the TUI (`cronos --help`)        | Done    |
| Local SQLite storage, no setup needed          | Done    |
| Manage Clients (add, edit, archive, delete)    | Planned |
| Manage Projects, including Personal Projects   | Planned |
| Rates, Default Rates and Currencies            | Planned |
| TUI with Clients and Projects tabs             | Planned |
| CLI for Clients and Projects (table or JSON)   | Planned |
| Config file for defaults (e.g. currency)       | Planned |
| Time tracking (timers and time entries)        | Later   |
| Reports and totals                             | Later   |
| Invoicing                                      | Later   |
| Backup and restore                             | Later   |
| Export (CSV / JSON)                            | Later   |

**Not planned:** multiple users, sync, or remote storage.

## Keybindings

| Key            | Action |
| -------------- | ------ |
| `q` / `ctrl+c` | Quit   |
