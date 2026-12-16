# Cronos Time Keeper

A single-user tool for tracking time spent on work and turning it into
billable records. Used through an interactive terminal UI and an equivalent
command-line interface.

## Language

### Work organisation

**Client**:
A person or organisation that work is done for, and who may be billed for it.
_Avoid_: Customer, account, company

**Project**:
A named body of work that time is tracked against. It belongs to at most one
Client. A Project with no Client is a **Personal Project**.
_Avoid_: Job, task, engagement

**Personal Project**:
A Project that belongs to no Client, such as internal or side work.
_Avoid_: Internal project, unassigned project

**Slug**:
A short, human-chosen handle that identifies a Client or Project in commands,
alongside its name and ID.
_Avoid_: Code, key, alias

### Billing

**Rate**:
The hourly amount charged for new time on a Project. It comes from the
Project's own rate, or else from its Client's **Default Rate**. A Project with
no rate is not billable yet.
_Avoid_: Price, fee, charge

**Default Rate**:
A Client's rate, used by its Projects that don't set their own.
_Avoid_: Base rate, client rate

**Currency**:
The currency that rates are expressed in. Every Client has one, which its
Projects share, and every Personal Project has its own. Amounts in different
currencies are never added together.

**Billable**:
Whether time can be charged to a Client. A Project carries a billable default
that individual time can override.
_Avoid_: Chargeable, invoiceable

**Rate Snapshot**:
The Rate, Currency and Billable an Entry takes from its Project when the Entry is
created, and again only when the Entry is moved to another Project. Later
rate changes never alter an Entry that already exists, even a running Timer.

### Time tracking

**Entry**:
One stretch of time spent on work, from a start to an end, kept to the
second. It is the unit of tracked time. It usually belongs to a Project, but
may have none yet, so time can be tracked first and sorted later; an Entry
with no Project is never Billable. An Entry that runs past midnight belongs to
the day it started. Entries may overlap.
_Avoid_: Time entry, log, record, session

**Description**:
Free text on an Entry saying what was done, such as "Fix login bug". A Timer
may start without one, but needs one to end, whether it is stopped or
switched from.
_Avoid_: Note, title, task, comment

**Continue**:
Starting a new Timer with a past Entry's Description, Project and Billable.
The past Entry itself is never reopened.
_Avoid_: Resume, restart, reopen

**Timer**:
The Entry that is still running: it has started but has no end yet. Its
duration counts up from its start, so it keeps running whether or not Cronos
is open. At most one Timer runs at a time; starting one for another Project
ends the current one (a switch).
_Avoid_: Stopwatch, active entry, clock

**Week**:
The seven days starting on the `week_start` day that contain today. Time
in a Week is counted by the day each Entry started, so an Entry running
past midnight on the Week's last day counts in full.
_Avoid_: last 7 days

### Track view

**Narrowing**:
What the Projects or Entries pane is filtered to: a Client, or Personal
work, and for Entries maybe one of its Projects. Projects and Entries each
have their own, which can differ, such as Entries narrowed to one Project
while Projects lists all of its Client's. Entries can also be narrowed to
**No Project**, the Entries that have no Project yet; they are not Personal
work, so narrowing to Personal leaves them out. A Narrowing is picked by
pressing enter on a row; that row is the row **narrowed to**.
_Avoid_: Filter, scope, drill-down, selected (that is visual mode's)

### Terminal UI

**Message**:
A line telling the user what an action did or what went wrong: news, a
warning or an error. The Messages pane keeps the session's newest 500
Messages, until Cronos quits.
_Avoid_: Notice, notification, toast, log

### Lifecycle

**Archive**:
Hiding a Client or Project from day-to-day use while keeping its history.
An archived item stays in reports and can be restored. Archiving a Client also
archives its active Projects, and restoring the Client brings back only those.
_Avoid_: Delete, deactivate, close

**Delete**:
Permanently removing a Client or Project. Only allowed when no tracked time
refers to it.
_Avoid_: Remove, purge

### Updates

**Update**:
Replacing the running copy of Cronos with the newest stable release, then
starting it again. Offered when the terminal UI opens, or done on demand.
Tracked time is never touched by an Update.
_Avoid_: Upgrade, self-update, patch

**Release build**:
A copy of Cronos meant for use: one published as a GitHub release, or
installed with `go install`. Every Release build on a machine shares the
same data and settings.
_Avoid_: Production build, stable build

**Development build**:
A copy of Cronos built while working on Cronos itself. It keeps its own
data and settings, apart from any Release build's, never opens a Release
build's data, and never offers an Update or Release Notes. It says it is
one wherever it shows its version.
_Avoid_: Debug build, local build, dev mode

**Release Notes**:
What changed in one release of Cronos. Shown once, the first time a newer
version is opened on a machine, covering every release since the version
last opened there.
_Avoid_: Changelog, what's new, patch notes
