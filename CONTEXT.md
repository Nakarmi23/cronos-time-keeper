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
The rate recorded on tracked time when it is logged. Later rate changes never
alter time that is already tracked.

### Time tracking

**Entry**:
One stretch of time spent on a Project, from a start to an end. It is the
unit of tracked time.
_Avoid_: Time entry, log, record, session

**Timer**:
The Entry that is still running: it has started but has no end yet. Its
duration counts up from its start, so it keeps running whether or not Cronos
is open. At most one Timer runs at a time; starting one for another Project
ends the current one (a switch).
_Avoid_: Stopwatch, active entry, clock

### Track view

**Narrowing**:
What the Projects or Entries pane is filtered to: a Client, or Personal
work, and for Entries maybe one of its Projects. Projects and Entries each
have their own, which can differ, such as Entries narrowed to one Project
while Projects lists all of its Client's.
_Avoid_: Filter, scope, drill-down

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
