package service

import (
	"database/sql"
	"path/filepath"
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

	if err := migrate(db, []string{`SELECT 1`}); err == nil {
		t.Error("migrate succeeded against a newer schema, want error")
	}
}
