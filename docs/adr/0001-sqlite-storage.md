# Store all domain data in a single SQLite file

All Clients, Projects and tracked time live in one local SQLite database,
accessed through the pure-Go `modernc.org/sqlite` driver so the binary builds
without cgo. The domain relies on rules a relational store enforces natively
(case-insensitive unique names and slugs, "delete only when no tracked time
refers to it", cascading archives, rate snapshots), and reports need
date-range and per-Client aggregation queries.

## Considered Options

- **bbolt / other embedded key-value stores**: single file and pure Go, but no
  query language, so every report becomes a hand-written scan and all
  integrity rules move into application code.
- **JSON/TOML files**: readable and git-diffable, but integrity, indexing and
  crash-safe writes would all have to be rebuilt by hand.
- **Plain-text ledger (timewarrior / hledger style)**: portable, but Clients
  with slugs, rates, currencies and archive state don't fit a line-oriented
  format well.
- **DuckDB**: strong analytics, but needs cgo and is built for a different
  workload.

## Consequences

- Backup and restore (planned) can be a file-level copy of the database.
- Readability for humans comes from export commands, not from the storage format.
