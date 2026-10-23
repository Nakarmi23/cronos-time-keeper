package service

import (
	"database/sql"
	"fmt"
)

// schemaMigrations is the ordered schema history. Migration N (1-based) brings the
// schema from version N-1 to N. Never edit or reorder an applied migration;
// append a new one instead.
var schemaMigrations = []string{}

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
		return false, fmt.Errorf("database schema version %d is newer than this build supports (%d); upgrade cronos", version, len(migrations))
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
