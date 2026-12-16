package service

import (
	"database/sql"
	"fmt"
)

// schemaMigrations is the ordered schema history. Migration N (1-based) brings the
// schema from version N-1 to N. Never edit or reorder an applied migration;
// append a new one instead.
var schemaMigrations = []string{
	// 1: clients. name_key is the case-folded name, so names are unique
	// ignoring case (SQLite's NOCASE only folds ASCII). Money columns hold
	// integer minor units of the row's currency.
	`CREATE TABLE clients (
		id           INTEGER PRIMARY KEY,
		name         TEXT    NOT NULL,
		name_key     TEXT    NOT NULL UNIQUE,
		slug         TEXT    NOT NULL UNIQUE,
		currency     TEXT    NOT NULL,
		default_rate INTEGER CHECK (default_rate > 0),
		notes        TEXT    NOT NULL DEFAULT '',
		archived_at  TEXT,
		created_at   TEXT    NOT NULL,
		updated_at   TEXT    NOT NULL
	)`,
	// 2: projects. A Project with no client_id is a Personal Project and
	// holds its own currency; a Client Project uses its Client's, so its
	// currency is NULL. Names are unique ignoring case within their Client,
	// with Personal Projects (client 0) as their own group.
	`CREATE TABLE projects (
		id          INTEGER PRIMARY KEY,
		name        TEXT    NOT NULL,
		name_key    TEXT    NOT NULL,
		slug        TEXT    NOT NULL UNIQUE,
		client_id   INTEGER REFERENCES clients (id),
		currency    TEXT    CHECK ((client_id IS NULL) = (currency IS NOT NULL)),
		rate        INTEGER CHECK (rate > 0),
		billable    INTEGER NOT NULL CHECK (billable IN (0, 1)),
		archived_at TEXT,
		created_at  TEXT    NOT NULL,
		updated_at  TEXT    NOT NULL
	);
	CREATE UNIQUE INDEX projects_name_key ON projects (ifnull(client_id, 0), name_key)`,
	// 3: archived_with_client marks a Project archived by its Client's
	// archiving, so restoring the Client brings back only those Projects.
	`ALTER TABLE projects ADD COLUMN archived_with_client INTEGER NOT NULL DEFAULT 0
		CHECK (archived_with_client = 0 OR archived_at IS NOT NULL)`,
	// 4: an index on the case-folded name alone, for finding a Project by
	// name whatever its Client. Within a Client, queries match
	// projects_name_key's ifnull(client_id, 0) instead.
	`CREATE INDEX projects_name ON projects (name_key)`,
	// 5: entries. An Entry with no ended_at is the Timer, and
	// entries_timer lets only one row have none. rate, currency and
	// billable are the Rate Snapshot: rate in minor units of currency, and
	// all empty or not billable for an Entry with no Project. Times are
	// RFC 3339 UTC to the second, so they compare as text.
	`CREATE TABLE entries (
		id          INTEGER PRIMARY KEY,
		project_id  INTEGER REFERENCES projects (id),
		description TEXT,
		started_at  TEXT    NOT NULL,
		ended_at    TEXT    CHECK (ended_at >= started_at),
		billable    INTEGER NOT NULL CHECK (billable IN (0, 1)),
		rate        INTEGER CHECK (rate > 0),
		currency    TEXT,
		created_at  TEXT    NOT NULL,
		updated_at  TEXT    NOT NULL,
		CHECK (project_id IS NOT NULL OR (billable = 0 AND rate IS NULL AND currency IS NULL)),
		CHECK (rate IS NULL OR currency IS NOT NULL)
	);
	CREATE UNIQUE INDEX entries_timer ON entries ((ended_at IS NULL)) WHERE ended_at IS NULL;
	CREATE INDEX entries_project ON entries (project_id);
	CREATE INDEX entries_started_at ON entries (started_at)`,
	// 6: update_state, the Update flow's single row: when the TUI last
	// checked for an Update (RFC 3339 UTC) and the version the user chose
	// to skip. It holds no domain data.
	`CREATE TABLE update_state (
		id              INTEGER PRIMARY KEY CHECK (id = 1),
		last_checked_at TEXT,
		skipped_version TEXT
	)`,
	// 7: what update_state needs for Release Notes: the version last
	// opened in the TUI, and the Release Notes an Update saved for the
	// version it installed, shown at its first launch even offline.
	`ALTER TABLE update_state ADD COLUMN last_opened_version TEXT;
	ALTER TABLE update_state ADD COLUMN release_notes_version TEXT;
	ALTER TABLE update_state ADD COLUMN release_notes TEXT`,
}

// migrate applies every migration newer than the database's schema version,
// recorded in SQLite's user_version. Each migration runs in its own
// transaction together with its version bump, so a failure leaves the schema
// at the last good version and running migrate again is always safe.
func migrate(db *sql.DB, migrations []string) error {
	for {
		done, err := migrateNext(db, migrations)
		if err != nil || done {
			return err
		}
	}
}

func migrateNext(db *sql.DB, migrations []string) (done bool, err error) {
	tx, err := db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var version int
	if err := tx.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return false, fmt.Errorf("read schema version: %w", err)
	}
	if version > len(migrations) {
		return false, fmt.Errorf("database schema version %d is newer than this build supports (%d); Update Cronos with `cronos update`", version, len(migrations))
	}
	if version == len(migrations) {
		return true, nil
	}

	next := version + 1
	if _, err := tx.Exec(migrations[version]); err != nil {
		return false, fmt.Errorf("migration %d: %w", next, err)
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, next)); err != nil {
		return false, fmt.Errorf("migration %d: set schema version: %w", next, err)
	}
	return false, tx.Commit()
}
