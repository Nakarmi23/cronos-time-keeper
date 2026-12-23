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

It is a local application: all data stays on the user's machine and it works
offline. There is no account, server, subscription or sync, so no one else
holds the user's data.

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

Clients, Projects and time tracking are complete, in both the TUI and
the CLI. The CLI runs the **Timer** and manages Entries by hand. In the
TUI, `s` starts a Timer from any pane and `c` continues the Entry under
the cursor in Entries; the status bar shows the Timer, and `S` stops it. The Entries pane
lists tracked time by day with day and week totals. It adds, edits and
deletes Entries by hand, one at a time or several at once in visual
mode, and can narrow to the Entries with no Project yet. Detail shows
the Entry under the cursor with what it is worth.

Cronos is released as v0.x: each release has a changelog and prebuilt
binaries for macOS, Linux and Windows, and installing no longer needs Go:
a one-line install script fetches and verifies the right binary.
`cronos update` installs the newest release in place, verified against
its checksums, and is the main way to Update; `cronos update --check` only
says whether one is out. Copies at v0.3.0 or earlier, which lack the
command, update with a one-line update script (`update.sh` on macOS and
Linux, `update.ps1` on Windows).
When the terminal UI opens, it checks for a newer release at most once a
day and offers the Update in a dialog (Update, Not now, or Skip this
version); on Update it shows the download's progress, can be cancelled
with `esc`, installs the release and starts Cronos again by itself in the
same terminal, which says "Updated to vX.Y.Z". The first time a newer
version is opened, however it was installed, the terminal UI shows the
Release Notes of every release since the version last opened there.

- **Clients** have a Currency (starting as `default_currency`), an optional
  Default Rate and notes. Changing a Client's Currency keeps the numbers of
  its rates, rounded if the new Currency has fewer decimal places, and warns
  about each one.
- **Projects** belong to a Client, using its Currency and Billable by
  default, or are Personal Projects with their own Currency and not Billable
  by default. A Project without its own Rate uses its Client's Default Rate,
  and is shown as "not billable yet" when neither is set. Different Clients
  can each have a Project with the same name.
- **Moving** a Project to another Client, or to or from Personal, clears its
  own Rate with a warning when the Currency changes, so 80 USD never
  silently becomes 80 EUR.
- **Archiving** hides an item but keeps it, along with its name and Slug.
  Archiving a Client also archives its active Projects, and restoring it
  brings back only those. An archived Client takes no new or moved-in
  Projects.
- **The Timer** is the Entry still running. `cronos start` starts it on a
  Project, or with no Project yet so time can be sorted later, with an
  optional Description, and `cronos stop` ends it; `--at` on either gives
  an earlier time today instead of now. A Timer needs a Description to
  stop, so one started without one is stopped with
  `cronos stop -d "Fix login bug"`, and `-d` also replaces one it has.
  `cronos start` asks for the running Timer's Description before
  switching from one that has none, naming it by when it ran rather than
  its ID, as in `The Timer on Website from 09:00 to now (1:23:45) has no
  Description. What did you do?`, and an empty answer starts nothing;
  in scripts, where it can't ask, it needs `--stop-description` instead.
  The service refuses to end a Timer with no Description however it
  ends. Only one Timer runs at a time:
  starting another ends the running one where the new one starts (a
  switch) and says which it ended. It lives in the database, so it keeps
  running whether or not Cronos is open, and `cronos status` shows it.
  Times in the future, and ends before starts, are refused.
- **Rate Snapshots:** each Entry takes its Project's Rate, Currency and
  Billable when it is created, so later Rate changes never touch it, not
  even a running Timer. A Project that is "not billable yet" gives no
  Rate. An Entry with no Project is never Billable and has no Rate.
  `--billable` and `--no-billable` (or `--not-billable`) override the
  Project's Billable.
- **Entries by hand:** `cronos entry add` logs time already spent, from a
  start to an end or for a duration, on a Project or with no Project, on
  today or another day. `cronos entry list` lists this week's Entries,
  counting from `week_start`, or those between `--from` and `--to`, for a
  Client, a Project, Personal Projects or no Project. An Entry belongs to
  the day it started, even if it runs past midnight. `entry show`, `edit`
  and `delete` take an Entry's ID. Editing can move an Entry to another
  day, change its times, Description and Billable, or move it to another
  Project, which takes that Project's Rate Snapshot, with a warning when
  that changes its Rate or Currency; the running Timer's
  start can be changed, but it can only be ended with `cronos stop`.
  Entries may overlap: one that overlaps another is saved, with a warning
  naming the other by its date, in `date_format`, and its times, in
  `time_format`.
- **Dates and times** are typed as in `date_format`, as ISO, or as `today`
  or `yesterday`; times in 24h, as `HH:MM` or `HH:MM:SS`, or in 12h, as
  `9pm` or `9:15 PM`; and durations as `1h30m`, `90m` or `1:30`. An end
  can also be `+1h30m` after the start.
- **Tracked time stays safe:** starting a Timer on an archived Project,
  or one whose Client is archived, is refused. Archiving a Project or
  Client while its Timer runs works, with a warning that the Timer keeps
  running. A Project with Entries can't be deleted.
- **Deleting** removes an item for good and frees its name and Slug. A Client
  can only be deleted once it has no Projects, and deleting always asks for
  confirmation (or `--yes` in scripts).
- **The TUI** opens on the **Track** view: a status bar at the top
  (`Cronos · Track · No Timer`), two columns of boxed panes, and a one-line
  hint bar at the bottom. It always opens with focus on **Entries**, where
  most of the work happens, its cursor on the pinned running Timer or else
  the newest Entry; `h` or `1` goes to Clients. While a Timer runs, the status bar shows it in
  place of `No Timer`, as `● 1:23:45 Fix login bug · Acme › Site $`: its
  elapsed time, ticking every second, its Description (or
  `(no description)`), its Client and Project (`Personal › Blog`, or
  `No Project`), and `$` when it is Billable. In a narrow terminal it is
  cut short with `…`, so the unread badge still shows. `S` stops it from
  any pane, logging news such as `Stopped "Fix login bug" after 1:23:45.`,
  or a warning when no Timer runs. A Timer with no Description opens the
  **Stop** popup instead, which asks for one: `enter` stops the Timer
  where `S` was pressed, so the time spent typing isn't tracked, and
  refuses an empty Description; `esc` cancels and the Timer keeps
  running. `s` opens the **Start** popup from
  any pane, with a Description, a Project and Billable. The Project is
  picked from a list of the active Projects, each with its Client dim,
  and **No Project**, searched as you type by Project name, Client name
  (or Personal) or Slug. It starts on the Project under the cursor in
  Projects, or else on the Project Entries is narrowed to, or the first
  Project of the Client (or of Personal) it is narrowed to, or on No
  Project with nothing narrowed. Billable starts as the picked Project's and can be
  flipped, but is off, and fixed, for No Project. `enter` starts the
  Timer, switching from any running one, and logs news such as
  `Started "Fix login bug".`, after `Stopped "Old" after 0:10:00.` on a
  switch; `esc` cancels. When the running Timer it would switch from has no
  Description, the popup adds an **Ended Timer** field below the others
  that must be filled, as a Timer can't end without one, with a note
  naming that Timer by its Project and when it started, as in
  `on Acme › Site, running since 09:00`, or `with no Project yet` when it
  has none. A Timer that
  can't start, such as on an archived Project, says why beside the
  field and the popup stays. A Timer started or stopped from the CLI
  shows within a second. The left column, a quarter of the width (at
  least 24 columns and at most 40, so a wide terminal gives the rest to
  Entries), has `[1] Clients` above `[2] Projects`, laid out as sidebar
  lists with no header row. Each row is a two-line card, a blank line
  apart, as in Entries: its name, with its time this Week (counting from
  `week_start`) dim on the right edge as `h:mm:ss` unless it is 0, over a
  dim detail line. A Client's says its Default Rate, which names its
  Currency, and how many active Projects it has, as
  `80.00 USD · 3 projects` or `USD · no default rate · 1 project`; a
  Project's says its Client (or Personal), the Rate new time is charged
  at (or `not billable yet`) and `$` when it is Billable, as
  `Acme · 80.00 USD · $`. All says `2 clients · 3 projects`, Personal
  `1 project` and No Project `Entries to sort later`. A Client's time
  counts its archived Projects too, and the times never follow a
  narrowing, search or `.`: All's always matches the week's total in
  Entries with nothing narrowed. While the Timer runs, its Project's,
  Client's (or Personal's or No Project's) and All's times tick with a
  `●` before them. A detail line too long for the pane drops whole parts
  from its end, never cutting one off, while a name too long is cut off
  with `…`. The cursor's bar and fill cover both lines of its card.
  Clients sets its All and Personal cards apart from the Clients with a
  rule, and an archived card is dimmed, both lines, with a `◌` before
  its name. The right column gives most of its height to `[3] Entries`
  (see below), above **Detail** and, beside it, `[4] Messages` (see
  below).
  **Entries** lists every Entry inside the narrowing, newest first, all
  of them with no paging, under a header for each day: its weekday and
  date in `date_format`, as `Today · Wed 2026-10-28` or
  `Yesterday · Tue 2026-10-27` where they apply, with the day's total on
  the right, over a rule with the day's first Entry straight under it;
  Entries, and days, are a blank line apart. An Entry past midnight sits
  under the day it started. Each Entry is a two-line card beside a bar: its Description
  (or a dim `(no description)`) with its duration as `h:mm:ss` on the
  right, then, dimmed, its Client and Project (or `No Project`) and its
  times in `time_format`, as `Acme › Site · 09:00 – 10:30` or
  `Acme › Site ·  9:00 AM – 10:30 AM`, padded so they line up from row to
  row, with `$ billable` when it is Billable. The cursor's card has the
  cursor's bar and is filled in. The
  running Timer is pinned above the days, marked `●` with a green bar and
  ticking, and counts towards its
  day's total. The pane's title shows the week's total, counting from
  `week_start`, after the breadcrumb, as in
  `[3] Entries · Acme · week 12:30:00`. Totals follow the narrowing; a
  day's total counts what the search lists, while the week's counts the
  whole narrowing. The cursor moves over Entries
  only, skipping headers, and `/` searches by Description, Project or
  Client name. `c` on an Entry that has ended **continues** it, after
  asking first in a dialog naming the Entry and any running Timer it stops: a new Timer
  starts with that Entry's Description, Project and Billable and a Rate
  Snapshot from the Project as it is now,
  switching from any running Timer and logging news of both, as the
  Start popup does. The Entry itself is left as it was. An Entry
  on an archived Project can't be continued, which an error popup says.
  When the running Timer it would switch from has no Description, the
  Start popup opens filled in from the Entry, on its Ended Timer field.
  `c` does nothing on the pinned Timer or in visual mode. `s` opens the
  Start popup here as in every pane, whatever the cursor is on, starting
  from the narrowing rather than the Entry under the cursor.
  `n` adds an Entry in a form with a Description, a Project (the Start
  popup's picker, starting on the Project, Client or Personal Entries is
  narrowed to), a Date (today to start with), a Start, an End (which also
  takes `+1h30m`) and Billable (following the Project, as on the Start
  popup). Dates and times are read as the CLI reads them. `e` opens the
  same form on the Entry under the cursor; an End on a later day than its
  Start shows as `+duration`. On the running Timer the form has no End,
  so its start can be moved back without ending it. A save that fails,
  such as on a time that isn't one, an end before the start, a time in
  the future or an archived Project, keeps the form open with the error
  beside its field. A save that brings warnings, such as an overlap with
  another Entry, or a move to a Project that changes the Entry's Rate or
  Currency, asks first: Cancel goes back to the form with the edits kept,
  and Continue saves. `d` deletes the Entry under the cursor after a
  dialog naming it, its Project and its times. News such as
  `Added "Standup".` goes to Messages.
  With nothing tracked it suggests `s` to start a Timer and `n` to add
  an Entry. Detail follows
  the cursor in the focused pane. It heads with the name, whether it is a
  Client, Project or Entry, its Slug (an Entry has none) and ID, then lists its fields in two columns
  (one in a narrow terminal) with any notes below. Both show whether they
  are active or archived (and when, and for a Project archived along with
  its Client, that it was) and when they were created. A Client also shows
  its Currency and Default Rate, then lists up to five of its Projects in
  columns, archived ones dimmed and last, and counts the rest, as in
  `and 18 more Projects`. A Project also shows its Client (or Personal), Billable, Currency and Rate
  with where it comes from (its own, its Client's Default Rate, or "not
  billable yet").
  An Entry heads with its Description (or `(no description)`), then shows
  its Project and Client (Personal, or just `No Project`), its date, start,
  end (or `running`, and the end's date when it is on a later day),
  duration, **amount**, Billable, and its Rate Snapshot's Rate and Currency
  (or `none`). The amount is the Rate times the duration to the second,
  in the snapshotted Currency, shown to that Currency's decimal places,
  as in `83.75 USD`, or `no rate` when the Entry has no Rate, never zero.
  For the running Timer the duration and amount grow as it ticks.
  With no row selected it sums up what is listed (for Entries, how many
  and their total time), and with Messages focused it gives a hint, so it
  is never blank.
  Each pane keeps a blank line between its title and its content.
  Lists scroll inside their pane with vim motions and show the cursor's
  position, and a scrollbar on the pane's right border whenever they run
  past it. Entries runs on to the pane's bottom edge, cutting off the next
  Entry there rather than ending in blank lines. The cursor's row has a
  bar beside it and is faintly filled. In a pane without focus the
  cursor stays where it was, so coming back resumes there, but its bar is
  dim and its row unfilled. The focused pane has a bright border and the
  others are dim, in the terminal's own colours. The hint bar is laid
  out like vim's lualine. It starts with the mode in a block coloured by it: `NORMAL`,
  `VISUAL (3)` while three rows are selected, `FILTER` while typing a
  search, `INSERT` while a form is open, or `COMMAND` on the command line. A
  strip, the terminal's background slightly faded, then shows a few of the
  focused pane's keys, and a block at
  the right end shows `? help`, which opens a popup listing all of them.
  **The command line**, opened with `:` as in vim, takes the hint bar's
  place. A command is a verb and then its arguments, like a CLI command:
  `:q` or `:quit` quits, and `:set <key> <value>` changes a setting in the
  config file, checked as `cronos config set` checks it, and uses it for
  the rest of the session, so `:set default_currency NPR` makes new
  Clients start in NPR, and `:set time_format 12h` redraws every time of
  day in 12h straight away. A command that fails, such as an unknown one or an
  invalid value, shows why beside it and stays to be fixed. Each pane keeps its search, archived
  toggle and add and edit forms, which open as a popup over the layout.
  **Visual mode** selects several Clients or Projects at once, a range
  with `V` or row by row with `space`, filled in so they stand apart from
  the cursor row, and archives, restores or deletes them all with one key.
  Delete asks once, naming how many. Each item is changed on its own, so
  one that can't be, such as a Client that still has Projects, is logged
  with why as a warning in Messages and the rest are still changed.
  **Messages:** news of what an action did, such as `Archived client
  "Acme".`, goes to the `[4] Messages` pane. Warnings, such as a rate rounded or cleared by a Currency
  change, are shown before anything is saved, in a popup that asks whether
  to go ahead: Cancel goes back to the form with the edits kept, and
  Continue saves. Archiving something already archived, or restoring
  something that isn't, changes nothing and logs a warning saying so,
  without interrupting. Errors, such as a Client that can't be deleted,
  open a popup that stays until continued past, every time, so a failed
  action can't go unnoticed. The `[4] Messages` pane keeps
  the session's Messages, news, warnings and errors alike, from
  actions in the panes, loading and reloading data, and the command line,
  so you can read back what happened after it has gone from the screen.
  The Messages of one action are grouped under the time it happened, as
  `14:05:09`, one line each, marked `✓` for news, `!` for a warning and
  `✗` for an error in their colours, and wrapped to the pane. A batch on a
  different day from the one before it shows its date too, in
  `date_format`, as `29/10/2026 00:00:01`. An action that repeats the
  batch just before it exactly merges into it, shown as `×3` after the
  latest time, while a different batch in between starts a new run. At
  most 500 Messages are kept, dropping the oldest. The newest batch's
  time is highlighted for a few seconds as it arrives, so it catches the
  eye. The newest are at the
  bottom, and the pane follows them while you are at the
  bottom; scrolled up, it stays where you are and its footer shows
  `↓ 2 new` when more arrive below, and your position otherwise. While
  any Messages are unseen, the status bar shows an unread badge at its
  right end, as `● 3`, coloured by the most serious of them: red for an
  error, yellow for a warning, and the accent colour for news. A Message
  counts as seen once the pane shows it, focused or not, or once the
  popup it was shown in is continued past, so a wide terminal following
  the newest has no badge, and a smaller one clears it when Messages is
  expanded. It
  scrolls like a pager, with no cursor row, with the same motions as the
  lists. Messages last for the session and are gone when Cronos quits.
  **Narrowing** is explicit: Clients has **All** and **Personal** rows
  pinned above the Clients, and starts on All, with nothing narrowed.
  `enter` on Personal or a Client narrows Projects and Entries to it, and
  `enter` on All clears the narrowing in both; `enter` on a Project
  narrows Entries to it. While Projects isn't narrowed, a **No Project**
  row is pinned above the Projects, set apart by a rule and counted in
  the position footer, though the cursor starts on the first Project;
  `enter` on it narrows Entries to the Entries with no Project yet, as
  `[3] Entries · No Project`, with the totals following. It can't be
  edited, archived, deleted or selected in visual mode. Personal is
  Personal Projects only, so narrowing to it never shows Entries with no
  Project. Focus stays where it is, and moving the cursor
  never changes another pane. The narrowing shows as a breadcrumb in the
  pane's title, as in `[2] Projects · Acme` or `[3] Entries · Acme › Site`,
  and as a `▸` mark, in the accent colour, beside the row narrowed to:
  Clients marks All, Personal or the Client Projects is narrowed to, and
  Projects marks the Project, or No Project, Entries is narrowed to, and
  nothing when Entries is narrowed only to a Client or Personal, or not at
  all. The mark shows whether or not the pane has focus, goes before an
  archived row's `◌`, gives way to `+` on a row selected in visual mode,
  and is not shown while its row is scrolled away or hidden by a search or
  the archived toggle. `x` clears the narrowing: in Clients and Projects, it clears Entries too, and
  in Entries it widens one level at a time, from `Acme › Site` to `Acme` to
  everything, and from `No Project` straight to everything. `X`, from any
  pane, clears every narrowing at once and puts the Clients cursor back on
  All, leaving searches alone. Narrowing to an archived Client shows its archived
  Projects, and ending that narrowing hides them again unless they were
  already shown. A narrowed pane with nothing in it
  says what it is narrowed to and that `x` clears it.
  **Small terminals** get a smaller layout, which follows every resize
  and keeps focus and each list's cursor. Below 100 columns the left
  column is an accordion: the pane focused there last is expanded and the
  other collapsed to its title, and so is the right column: it shows
  Detail between the titles of Entries and Messages while the left column
  has focus, Entries above Messages' title while Entries has focus, or
  Messages below Entries' title while Messages has focus. A collapsed
  Messages keeps its place in the list, and keeps following the newest
  while it was at the bottom. Below 60
  columns only the focused pane is shown, Messages included, between the
  status and hint bars. Below 40×10 Cronos only says the terminal is too
  small, and what size it needs, and ignores every key but `ctrl+c`.
  **The mouse** works too, though the keyboard stays primary and every
  mouse action has a key: clicking a pane focuses it, clicking a row moves
  the cursor to it, and the wheel scrolls the list or Messages under the
  pointer, even when it isn't focused, or the Release Notes while they
  are open.
  **Changes made elsewhere**, with the CLI or in another TUI, show up
  within a second, without restarting: each pane reloads, keeping its
  cursor on the same item where it is still listed, and the narrowing
  follows a renamed Client or Project. If checking for changes fails, the
  error is told once, not every second while it lasts, and
  `Reloading works again.` is logged once it clears.
- **The database** is created automatically on first run, and a config file
  holds preferences. Commands that only print (`--help`, `--version`,
  `completion` and Tab completion) create neither.

## Features

| Feature                                        | Status  |
| ---------------------------------------------- | ------- |
| CLI alongside the TUI (`cronos --help`)        | Done    |
| `--version` flag                               | Done    |
| Fully local and offline, no account or setup   | Done    |
| Config file for defaults (e.g. currency)       | Done    |
| Platform file locations (XDG, AppData)         | Done    |
| Development builds keep their own data         | Done    |
| Development builds never Update                | Done    |
| Development builds say so (dev tag, --version) | Done    |
| Add, list, show and edit Clients               | Done    |
| Archive, restore and delete Clients            | Done    |
| Add, list, show and edit Projects              | Done    |
| Move Projects between Clients and Personal     | Done    |
| Archive, restore and delete Projects           | Done    |
| Rates, Default Rates and Currencies            | Done    |
| TUI Track view with Clients and Projects panes | Done    |
| TUI lists that scroll, with vim motions        | Done    |
| TUI Detail pane for Clients and Projects       | Done    |
| TUI Detail for an Entry, with its amount       | Done    |
| TUI narrowing from the Clients pane            | Done    |
| TUI No Project narrowing for Entries           | Done    |
| TUI hint bar, mode tag and help popup          | Done    |
| TUI popups for forms, confirmations and errors | Done    |
| TUI unread Messages badge in the status bar    | Done    |
| TUI visual mode for bulk actions               | Done    |
| TUI command line (`:q`, `:set`)                | Done    |
| TUI layout for narrow and small terminals      | Done    |
| TUI mouse support (click to focus, wheel)      | Done    |
| TUI picks up changes made elsewhere            | Done    |
| TUI Messages pane with the session's Messages  | Done    |
| Table or JSON output from every command        | Done    |
| Timer from the CLI (start, stop, status)       | Done    |
| Rate Snapshots on tracked time                 | Done    |
| Manage Entries by hand from the CLI            | Done    |
| TUI Timer in the status bar, `S` to stop       | Done    |
| TUI Entries list by day, with totals           | Done    |
| TUI Clients and Projects cards, Week times     | Done    |
| TUI Start popup on `s`, with a Project picker  | Done    |
| TUI Continue an Entry with `c`                 | Done    |
| TUI add, edit and delete Entries               | Done    |
| TUI visual mode on Entries                     | Done    |
| TUI opens on the Entries pane                  | Done    |
| Versioned releases with prebuilt binaries      | Done    |
| Install script for macOS, Linux and Windows    | Done    |
| Check for a newer release (`update --check`)   | Done    |
| Install the newest release (`cronos update`)   | Done    |
| Update script for macOS and Linux              | Done    |
| Update script for Windows                      | Done    |
| TUI offers an Update when it opens             | Done    |
| TUI Update progress, cancel and relaunch       | Done    |
| TUI Release Notes after a version change       | Done    |
| Package managers (Homebrew, Scoop, Winget, …)  | Later   |
| Time tracking in the TUI                       | Later   |
| Reports and totals                             | Later   |
| Invoicing                                      | Later   |
| Backup and restore                             | Later   |
| Export (CSV / JSON)                            | Later   |

**Not planned:** multiple users, sync, or remote storage.

## Commands

| Command                       | What it does                                   |
| ----------------------------- | ---------------------------------------------- |
| `cronos`                      | Open the TUI                                   |
| `cronos --version`            | Print the version of Cronos, with `(development build)` on a Development build (or `dev` when it has none) |
| `cronos start [project]`      | Start the Timer, on a Project or with no Project (`-d` Description, `--at` an earlier time today, `--billable`/`--no-billable`); switches if one is running, asking for its Description first when it has none (`--stop-description` in scripts) |
| `cronos stop`                 | Stop the Timer (`--at` an earlier time today, `-d` a Description, needed when it has none) |
| `cronos status`               | Show the running Timer and how long it has run |
| `cronos entry add`            | Log time by hand: `--start` with `--end` or `--duration`, on `--date` (today by default), with `--project`, `-d` and `--billable`/`--no-billable` |
| `cronos entry list`           | List this week's Entries, newest first; `--from`/`--to` pick other days, and `--client`, `--project`, `--personal` or `--no-project` narrow them |
| `cronos entry show <id>`      | Show one Entry, by its ID                      |
| `cronos entry edit <id>`      | Change an Entry's Description, Project (`--project`, `--no-project`), date, start, end or Billable |
| `cronos entry delete <id>`    | Permanently delete an Entry                    |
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
| `cronos project edit <project>` | Change a Project's name, Slug, Rate or Billable, a Personal Project's Currency, or move it (`--to-client`, `--to-personal`) |
| `cronos project archive <project>` | Archive a Project                          |
| `cronos project restore <project>` | Restore a Project (its Client must not be archived) |
| `cronos project delete <project>` | Permanently delete a Project with no tracked time |
| `cronos config get <key>`     | Print a setting from the config file           |
| `cronos config set <key> <v>` | Change a setting, creating the file if needed  |
| `cronos update`               | Install the newest stable release in place of this binary |
| `cronos update --check`       | Show whether a newer stable release exists, with its link |

Commands print a table by default; add `--json` for JSON. A Client's JSON
includes when it was created (`created_at`). An Entry's JSON gives its
start and end in UTC and its `duration` in seconds; `status --json` prints
`null` when no Timer runs. Warnings, such as after a Currency change or an
overlap with another Entry, go to stderr so they never mix into JSON
output, and so does the Entry a `start --json` switched away from.

A name used by several Projects (or a Client name that is also another
Client's Slug) is ambiguous: the command fails and lists the matches with
their Client, Slug and ID, so you can retry with a Slug, an ID or `--client`
(which every Project command that takes `<project>` accepts).

Entries have no names, so they are named by the ID that `entry list`
shows.

`delete` asks for confirmation first. When stdin is not a terminal, as in
scripts, it asks nothing and needs `--yes` instead.

Renaming a Client or Project keeps its Slug. A new Slug replaces the old
one, which stops working.

## Configuration

Preferences live in a config file, edited by hand, with
`cronos config set`, or with `:set` in the TUI. Values written by hand are checked the same way, and
`cronos` stops with an error naming the bad setting until it is fixed. Settings
only fill in defaults for new items, choose how things look, and turn the
TUI's check for an Update on or off; changing a setting never changes
existing data.

The config file and database sit where each platform expects them, and their
location is not a setting:

| What     | Linux and macOS                                                  | Windows                           |
| -------- | ---------------------------------------------------------------- | --------------------------------- |
| Config   | `$XDG_CONFIG_HOME/cronos/config.toml`, else `~/.config/cronos/`  | `%AppData%\cronos\config.toml`    |
| Database | `$XDG_DATA_HOME/cronos/cronos.db`, else `~/.local/share/cronos/` | `%LocalAppData%\cronos\cronos.db` |

XDG variables count only when they're absolute paths. On Windows, files from
an earlier version in `.config\cronos\` and `.local\share\cronos\` under
the profile keep being used until one exists at the new location.

A **Development build**, made by `make run` or `make build` or with no
version at all, keeps its own `config-dev.toml` and `cronos-dev.db` in the
same folders, starting empty or from defaults, and never opens a Release
build's files. Which kind a build is gets fixed when it is built.
A Development build never Updates: no check or offer in the TUI, no Release
Notes, and `cronos update` (with or without `--check`) refuses and points to
the GitHub releases page. It also says it is a Development build, with a dim
`dev` tag in the TUI's status bar and `(development build)` after the version
in `cronos --version` (or just `dev` when it has no version), so you're always
clear which data is on screen.

`make dev-reset` throws away the Development build's files in one step —
`config-dev.toml`, `cronos-dev.db` (with any SQLite sidecar files) and the
gitignored `.sandbox/` folder — without touching the Release build's data,
making it a safe way to start over after a messy debugging session or when
another branch's migrations left the development database wrong.

On every start, `cronos` creates the file if it is missing and writes the
default for any unset setting that has one; settings you have chosen are kept.
Commands that only print (`--help`, `--version`, `completion` and Tab
completion) skip this and touch no files.
If the file can't be written, `cronos` warns and uses the defaults for that
run only.

| Key                | What it does                                  | Values                      | Default  |
| ------------------ | --------------------------------------------- | --------------------------- | -------- |
| `default_currency` | Currency for new Clients and Personal Projects without `--currency` | Any ISO 4217 code, e.g. NPR | `USD`    |
| `date_format`      | How dates are shown: `2026-10-24`, `24/10/2026` or `10/24/2026`, followed by the time in `time_format` | `iso`, `dmy`, `mdy`         | `iso`    |
| `week_start`       | First day of the week, for the week `cronos entry list` shows by default | `monday` … `sunday`         | `monday` |
| `time_format`      | How times of day are shown, in the TUI and the CLI's output: `14:05` or `2:05 PM` (`2:05:30 PM` where seconds are shown), and how the Entry form fills them in; durations and `--json` output are the same either way | `24h`, `12h`                | `24h`    |
| `check_for_updates` | Whether the TUI checks for a newer release when it opens, at most once a day; `cronos update` works either way | `true`, `false`             | `true`   |

## Keybindings

The hint bar at the bottom of the TUI is one line: the mode, a few of the
focused pane's keys, and `? help`. The mode is `NORMAL` when keys are
commands, `VISUAL (n)` while `n` rows are selected, when they act on those
rows, `FILTER` while typing a search, `INSERT` while a form is open and
`COMMAND` on the command line; in the last three, keys are text. A confirmation dialog (including a
warning before saving), an error popup, or the help popup shows its own keys instead.

| Key            | Action |
| -------------- | ------ |
| `?`            | Show every key for the focused pane in a popup (`?` or `esc` closes it) |
| `:`            | Open the command line, in `NORMAL` mode only (see below) |
| `s`            | Start a Timer in the Start popup, from any pane in `NORMAL` mode, Entries included, whatever the cursor is on |
| `S`            | Stop the running Timer, from any pane in `NORMAL` mode, asking for a Description when it has none |
| `X`            | Clear every narrowing, in Projects and Entries, from any pane in `NORMAL` mode, keeping each pane's search (listed in the help popup while anything is narrowed) |
| `esc`          | Close the innermost layer: the popup, form or dialog, then the selection, then the search. It never quits |
| `q`            | Quit, in `NORMAL` mode only (it types a letter in a form or search, and does nothing in a popup or dialog) |
| `ctrl+c`       | Quit, always |
| `1` / `2` / `3` / `4` | Focus Clients, Projects, Entries or Messages |
| `tab` / `shift+tab` | Focus the next or previous pane (in a form, `tab` moves between fields instead) |
| `h` / `l`      | Focus the left or right column, landing on the pane last used there |

### Mouse

The mouse works where keys are commands, in `NORMAL` and `VISUAL` mode,
and does nothing while a popup, form, search or the command line is open,
except that the wheel scrolls the Release Notes. Each action has a key
that does the same.

| Mouse                  | Action | Key |
| ---------------------- | ------ | --- |
| Click a pane           | Focus it, in `NORMAL` mode only | `1` / `2` / `3` / `4` |
| Click a row            | Move the cursor to it, focusing its pane in `NORMAL` mode | `↑`/`k`, `↓`/`j` |
| Wheel over a list      | Scroll it three rows a notch, focused or not; its cursor moves only to stay in view | `↑`/`k`, `↓`/`j` |
| Wheel over Messages    | Scroll it three lines a notch, focused or not | `↑`/`k`, `↓`/`j` |
| Wheel, Release Notes open | Scroll them three lines a notch, wherever the pointer is | `↑`/`k`, `↓`/`j` |

While Cronos has the mouse, most terminals still select text with `shift`
(or `option` in some macOS terminals) held.

### Command line

`:` opens the command line in the hint bar. `enter` runs the command and
`esc` cancels it; `enter` on an empty line just closes it. A command that
fails shows why beside it and stays open, with what was typed, to fix.

| Command               | What it does                                  |
| --------------------- | --------------------------------------------- |
| `:q`, `:quit`         | Quit                                          |
| `:set <key> <value>`  | Change a setting (see Configuration), saving it to the config file and using it for new items from now on |

### Lists

Clients, Projects and Entries scroll inside their pane, keeping the
cursor in view, and show its position in the bottom border, such as
`12 of 240`. Clients counts its All and Personal rows too, and starts on
All. Entries counts Entries only, not day headers, which the cursor
skips.

| Key                   | Action                                  |
| --------------------- | --------------------------------------- |
| `↑`/`k`, `↓`/`j`      | Move up or down a row                   |
| `gg` / `G`            | Jump to the top or bottom of the list   |
| `ctrl+d` / `ctrl+u`   | Move down or up half a page             |
| `ctrl+f` / `ctrl+b`   | Move down or up a full page             |

### Visual mode

In Clients, Projects and Entries, `V` or `space` starts selecting rows.
Selected rows, archived or not, are filled in, with a `+` before them, and
the cursor keeps its bar. In Entries, the rows are Entries, the running
Timer included, and never day headers.
Only the moves above, `?` and these keys work until the selection is
acted on or cleared.

| Key             | Action                                        |
| --------------- | --------------------------------------------- |
| `V`             | Select from this row to wherever the cursor moves (in `VISUAL`, start a new range here, keeping what is selected) |
| `space`         | Select or unselect this row, ending any range and keeping its rows |
| `a`             | Archive every selected item (Clients and Projects) |
| `r`             | Restore every selected item (Clients and Projects) |
| `d`             | Delete every selected item, after confirming once with how many |
| `b`             | Flip Billable on every selected Entry; those with no Project are skipped, as they are never Billable |
| `m`             | Move every selected Entry to a Project, or No Project, picked in a popup; each takes that Project's Rate Snapshot (`esc` goes back to the selection) |
| `esc`           | Clear the selection and go back to `NORMAL`   |

Each item is changed on its own. Those that can't be, such as a Client that
still has Projects, one already archived, or an Entry moved to a Project
archived meanwhile, are logged with why as warnings in Messages, and the
rest are changed. A cancelled delete keeps the selection.

### Clients pane

| Key             | Action                                        |
| --------------- | --------------------------------------------- |
| `n`             | Add a Client                                  |
| `e`             | Edit the selected Client                      |
| `enter`         | Narrow Projects and Entries to the selected Client or Personal, or on All clear their narrowing (an archived Client's archived Projects are shown until the narrowing ends) |
| `a`             | Archive the selected Client and its active Projects |
| `r`             | Restore the selected Client                   |
| `d`             | Delete the selected Client, after confirming in a dialog |
| `V` / `space`   | Select rows, in visual mode, to archive, restore or delete together |
| `/`             | Search by name or Slug (`enter` keeps the search, `esc` clears it) |
| `.`             | Show or hide archived Clients                 |
| `x`             | Clear every narrowing, in Projects and Entries, while anything is narrowed |

### Projects pane

| Key             | Action                                        |
| --------------- | --------------------------------------------- |
| `n`             | Add a Project                                 |
| `e`             | Edit or move the selected Project             |
| `enter`         | Narrow Entries to the selected Project, or on No Project to the Entries with no Project |
| `a`             | Archive the selected Project                  |
| `r`             | Restore the selected Project (its Client must not be archived) |
| `d`             | Delete the selected Project, after confirming in a dialog |
| `V` / `space`   | Select rows, in visual mode, to archive, restore or delete together |
| `/`             | Search by name or Slug (`enter` keeps the search, `esc` clears it) |
| `.`             | Show or hide archived Projects                |
| `x`             | Clear the narrowing, in Entries too (No Project included) |

### Entries pane

| Key             | Action                                        |
| --------------- | --------------------------------------------- |
| `c`             | Continue the Entry under the cursor, after asking: start a new Timer with its Description, Project and Billable (only on an Entry that has ended, not on the running Timer) |
| `n`             | Add an Entry                                  |
| `e`             | Edit the Entry under the cursor, or move it to another Project or No Project (on the running Timer, with no End) |
| `d`             | Delete the Entry under the cursor, after confirming in a dialog |
| `V` / `space`   | Select Entries, in visual mode, to delete, flip Billable on or move together |
| `/`             | Search by Description, Project or Client name (`enter` keeps the search, `esc` clears it) |
| `x`             | Widen the narrowing one level: from a Project to its Client (or Personal), then to everything; from No Project straight to everything |

The add and edit forms open as a popup over the layout and take typing
straight away. `tab`/`↓` and `shift+tab`/`↑` move between fields,
`enter` saves and `esc` cancels. A save that fails keeps the form open with
the error beside the field it is about. On a choice, such as a Project's Client or
Billable, `←`/`h` and `→`/`l` change it, and space flips Billable. On a
Project picker, such as the Start popup's, typing searches, and `↑`/`↓`
(or `ctrl+p`/`ctrl+n`) move between the matches.

A confirmation dialog, such as for a delete or for the warnings a save
brings, has a Cancel button, focused when it opens, and a button for the
action, such as Delete or Continue. Each button shows its shortcut. `←`/`h` and `→`/`l` move
between them, `tab` toggles, and `enter` or space presses the focused one. `y` presses the
action button and `n` or `esc` cancels.

The Update dialog shows `vCurrent → vNew` and a link to the release, with
Not now (focused when it opens), Skip this version and Update buttons. `y`
updates, `n` or `esc` is Not now, and the button keys work as in a
confirmation dialog; every other key is ignored. It waits until no form,
dialog or popup is open. Skip this version never offers that version
again, but a newer one is. While the Update downloads, a Downloading
dialog shows its progress ("Downloading v0.4.0… 45%") and takes every key
but `ctrl+c`. `esc` asks "Cancel the Update? (y/n)": `y` cancels it,
keeping the version you have, and `n` or `esc` goes back to the progress,
the download carrying on meanwhile. Once installed, the dialog says it is
getting the Release Notes, too late to cancel. Then Cronos starts again by
itself in the same terminal with the same arguments, on Entries as usual,
and says "Updated to v0.4.0" in Messages. A running Timer keeps running
throughout.

The Release Notes dialog opens the first time a newer version is opened on
a machine, after any "Updated to …" Message, showing the Release Notes of
every release since the version last opened there, newest first, rendered
from Markdown. A fresh install shows none. It waits until no form, dialog
or popup is open, and comes before an Update dialog. The list keys scroll
it (`j`/`k`, `ctrl+d`/`ctrl+u`, `ctrl+f`/`ctrl+b`, `gg`/`G`), as does
the mouse wheel wherever the pointer is, `esc` or
`enter` closes it, and every other key is ignored. Release Notes are shown
once per version; if they can't be fetched, they're tried again next
launch.

An error popup has a Continue button. `y` or `enter` continues
(`esc` does too), and every other key is ignored until then.
