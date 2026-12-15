package service

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestMigrateAppliesMigrationsInOrderOnce(t *testing.T) {
	db := openTestDB(t)
	migrations := []string{
		`CREATE TABLE things (id INTEGER PRIMARY KEY)`,
		`INSERT INTO things (id) VALUES (1)`,
	}

	for range 2 {
		if err := migrate(db, migrations); err != nil {
			t.Fatalf("migrate: %v", err)
		}
	}

	var count int
	if err := db.QueryRow(`SELECT count(*) FROM things`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Errorf("rows = %d, want 1 (second migration must run only once)", count)
	}
}

func TestMigrateAppliesOnlyNewMigrations(t *testing.T) {
	db := openTestDB(t)
	migrations := []string{`CREATE TABLE things (id INTEGER PRIMARY KEY)`}
	if err := migrate(db, migrations); err != nil {
		t.Fatalf("first migrate: %v", err)
	}

	migrations = append(migrations, `ALTER TABLE things ADD COLUMN name TEXT`)
	if err := migrate(db, migrations); err != nil {
		t.Fatalf("second migrate: %v", err)
	}

	if _, err := db.Exec(`INSERT INTO things (id, name) VALUES (1, 'a')`); err != nil {
		t.Errorf("new column missing after migrate: %v", err)
	}
}

func TestMigrateRollsBackAFailingMigration(t *testing.T) {
	db := openTestDB(t)
	migrations := []string{
		`CREATE TABLE things (id INTEGER PRIMARY KEY)`,
		`CREATE TABLE other (id INTEGER PRIMARY KEY); SELECT * FROM missing`,
	}

	if err := migrate(db, migrations); err == nil {
		t.Fatal("migrate succeeded, want error from broken migration")
	}

	if _, err := db.Exec(`SELECT * FROM other`); err == nil {
		t.Error("table from failed migration exists; want it rolled back")
	}

	migrations[1] = `CREATE TABLE other (id INTEGER PRIMARY KEY)`
	if err := migrate(db, migrations); err != nil {
		t.Fatalf("migrate after fix: %v", err)
	}
	if _, err := db.Exec(`SELECT * FROM other`); err != nil {
		t.Errorf("fixed migration not applied: %v", err)
	}
}

func TestMigrateRejectsNewerSchema(t *testing.T) {
	db := openTestDB(t)
	if err := migrate(db, []string{`SELECT 1`, `SELECT 1`}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	err := migrate(db, []string{`SELECT 1`})
	if err == nil {
		t.Fatal("migrate succeeded against a newer schema, want error")
	}
	if !strings.Contains(err.Error(), "Update") || !strings.Contains(err.Error(), "cronos update") {
		t.Errorf("error %q does not suggest an Update with `cronos update`", err)
	}
}

func TestMigrateUpgradesAVersion3DatabaseWithProjects(t *testing.T) {
	db := openTestDB(t)
	if err := migrate(db, schemaMigrations[:3]); err != nil {
		t.Fatalf("migrate to version 3: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO clients (id, name, name_key, slug, currency, created_at, updated_at)
			VALUES (1, 'Acme', 'acme', 'acme', 'EUR', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');
		INSERT INTO projects (name, name_key, slug, client_id, currency, billable, created_at, updated_at) VALUES
			('Website', 'website', 'website', 1, NULL, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
			('Website', 'website', 'website-2', NULL, 'NPR', 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	if err := migrate(db, schemaMigrations); err != nil {
		t.Fatalf("migrate to latest: %v", err)
	}

	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatalf("read version: %v", err)
	}
	if version != len(schemaMigrations) {
		t.Errorf("version = %d, want %d", version, len(schemaMigrations))
	}
	var detail string
	if err := db.QueryRow(`EXPLAIN QUERY PLAN SELECT id FROM projects WHERE name_key = 'website'`).
		Scan(new(int), new(int), new(int), &detail); err != nil {
		t.Fatalf("explain: %v", err)
	}
	if !strings.HasPrefix(detail, "SEARCH projects") || !strings.Contains(detail, "INDEX projects_name ") {
		t.Errorf("finding a Project by name: plan %q, want a search of projects_name", detail)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM projects WHERE name_key = 'website'`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 2 {
		t.Errorf("projects named website = %d, want 2", n)
	}
}

func TestMigrateAddsUpdateStateToAVersion5DatabaseKeepingItsEntries(t *testing.T) {
	db := openTestDB(t)
	if err := migrate(db, schemaMigrations[:5]); err != nil {
		t.Fatalf("migrate to version 5: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO entries (description, started_at, ended_at, billable, created_at, updated_at)
		VALUES ('Old', '2026-01-01T09:00:00Z', '2026-01-01T10:00:00Z', 0, '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z')`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	if err := migrate(db, schemaMigrations); err != nil {
		t.Fatalf("migrate to latest: %v", err)
	}

	var n int
	if err := db.QueryRow(`SELECT count(*) FROM entries`).Scan(&n); err != nil || n != 1 {
		t.Errorf("entries after migrating = %d, %v; want 1", n, err)
	}
	if _, err := db.Exec(`INSERT INTO update_state (id, skipped_version) VALUES (1, 'v0.4.0')`); err != nil {
		t.Errorf("update_state missing after migrate: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO update_state (id) VALUES (2)`); err == nil {
		t.Error("update_state took a second row, want only one")
	}
}
