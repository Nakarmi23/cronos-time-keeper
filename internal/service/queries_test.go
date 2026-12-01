package service_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// queries counts the queries run through the "sqlite-counting" driver,
// which is SQLite's own driver with each connection's queries counted.
var queries atomic.Int64

// rowsRead counts the rows read from queries run through the
// "sqlite-counting" driver.
var rowsRead atomic.Int64

// statements records the SQL of every statement run through the
// "sqlite-counting" driver, queries or not.
var statements struct {
	sync.Mutex
	sql []string
}

func recordStatement(query string) {
	statements.Lock()
	defer statements.Unlock()
	statements.sql = append(statements.sql, query)
}

func init() {
	db, err := sql.Open("sqlite", "")
	if err != nil {
		panic(err)
	}
	sql.Register("sqlite-counting", countingDriver{db.Driver()})
	db.Close()
}

type countingDriver struct{ driver.Driver }

func (d countingDriver) Open(name string) (driver.Conn, error) {
	conn, err := d.Driver.Open(name)
	if err != nil {
		return nil, err
	}
	return countingConn{conn}, nil
}

// countingConn counts its queries and the rows read from them, and records
// every statement. Statements that are not queries go through Prepare,
// which it leaves uncounted.
type countingConn struct{ driver.Conn }

func (c countingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	queries.Add(1)
	recordStatement(query)
	rows, err := c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
	if err != nil {
		return nil, err
	}
	return countingRows{rows}, nil
}

// countingRows counts each row read from it.
type countingRows struct{ driver.Rows }

func (r countingRows) Next(dest []driver.Value) error {
	if err := r.Rows.Next(dest); err != nil {
		return err
	}
	rowsRead.Add(1)
	return nil
}

func (c countingConn) Prepare(query string) (driver.Stmt, error) {
	recordStatement(query)
	return c.Conn.Prepare(query)
}

// countQueries is how many queries read runs.
func countQueries(t *testing.T, read func() error) int64 {
	t.Helper()
	before := queries.Load()
	if err := read(); err != nil {
		t.Fatal(err)
	}
	return queries.Load() - before
}

func TestProjectReadsRunOneQueryWhateverTheClients(t *testing.T) {
	ctx := context.Background()
	svc, err := service.OpenWithDriver("sqlite-counting", filepath.Join(t.TempDir(), "cronos.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { svc.Close() })

	var shared service.Project
	for _, c := range []service.NewClient{
		{Name: "Acme", Currency: "EUR", DefaultRate: "60"},
		{Name: "Globex", Currency: "USD"},
		{Name: "Initech", Currency: "GBP"},
	} {
		client := mustCreateClient(t, svc, c)
		shared = mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: client.ID, Rate: "80"})
		mustCreateProject(t, svc, service.NewProject{Name: "Support", ClientID: client.ID})
	}
	mustCreateProject(t, svc, service.NewProject{Name: "Reading", Currency: "NPR", Rate: "5"})

	var listed []service.Project
	if n := countQueries(t, func() (err error) {
		listed, err = svc.ListProjects(ctx, service.ProjectFilter{})
		return err
	}); n != 1 {
		t.Errorf("ListProjects ran %d queries, want 1", n)
	}
	for _, p := range listed {
		if p.Personal() {
			if p.Currency != "NPR" || p.Rate.String() != "5.00" || p.Rate.Currency != "NPR" {
				t.Errorf("Personal Project %q has currency %s and rate %v, want NPR and 5.00 NPR", p.Name, p.Currency, p.Rate)
			}
			continue
		}
		want, err := svc.ResolveClient(ctx, p.Client.Slug)
		if err != nil {
			t.Fatalf("ResolveClient(%q): %v", p.Client.Slug, err)
		}
		if !reflect.DeepEqual(*p.Client, want) {
			t.Errorf("Project %q has client %+v, want %+v", p.Name, *p.Client, want)
		}
		if p.Currency != want.Currency || (p.Rate != nil && p.Rate.Currency != want.Currency) {
			t.Errorf("Project %q has currency %s and rate %v, want its client's %s", p.Name, p.Currency, p.Rate, want.Currency)
		}
	}

	// "website" names a Project of each Client, so resolving it reads all
	// three before failing as ambiguous.
	if n := countQueries(t, func() error {
		_, err := svc.ResolveProject(ctx, "website", 0)
		var ambiguous *service.AmbiguousProjectError
		if errors.As(err, &ambiguous) {
			return nil
		}
		return err
	}); n != 1 {
		t.Errorf("ResolveProject ran %d queries, want 1", n)
	}

	if n := countQueries(t, func() error {
		_, err := svc.ProjectByID(ctx, shared.ID)
		return err
	}); n != 1 {
		t.Errorf("reading a Project by ID ran %d queries, want 1", n)
	}
}

// countRows is how many rows read reads from its queries.
func countRows(t *testing.T, read func() error) int64 {
	t.Helper()
	before := rowsRead.Load()
	if err := read(); err != nil {
		t.Fatal(err)
	}
	return rowsRead.Load() - before
}

func TestArchivedChecksReadOneRowWhateverIsArchived(t *testing.T) {
	ctx := context.Background()
	svc, err := service.OpenWithDriver("sqlite-counting", filepath.Join(t.TempDir(), "cronos.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { svc.Close() })

	var clients []service.Client
	for _, name := range []string{"Acme", "Globex", "Initech"} {
		c := mustCreateClient(t, svc, service.NewClient{Name: name, Currency: "USD"})
		mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: c.ID})
		mustCreateProject(t, svc, service.NewProject{Name: "Support", ClientID: c.ID})
		clients = append(clients, c)
	}

	checks := []struct {
		name string
		has  func(context.Context) (bool, error)
	}{
		{"HasArchivedClients", svc.HasArchivedClients},
		{"HasArchivedProjects", svc.HasArchivedProjects},
	}
	assertChecks := func(when string, want bool) {
		t.Helper()
		for _, tc := range checks {
			var has bool
			if n := countRows(t, func() (err error) {
				has, err = tc.has(ctx)
				return err
			}); n > 1 {
				t.Errorf("%s %s read %d rows, want at most 1", tc.name, when, n)
			}
			if has != want {
				t.Errorf("%s %s = %v, want %v", tc.name, when, has, want)
			}
		}
	}

	assertChecks("with nothing archived", false)
	for _, c := range clients {
		mustArchiveClient(t, svc, c.ID)
	}
	assertChecks("with everything archived", true)
}

// statementsRun is the SQL of every statement run returns.
func statementsRun(t *testing.T, run func() error) []string {
	t.Helper()
	statements.Lock()
	before := len(statements.sql)
	statements.Unlock()
	if err := run(); err != nil {
		t.Fatal(err)
	}
	statements.Lock()
	defer statements.Unlock()
	return append([]string(nil), statements.sql[before:]...)
}

// projectsScan matches a query plan step that reads the whole projects
// table, or the whole of one of its indexes, rather than searching it.
var projectsScan = regexp.MustCompile(`^SCAN (p|projects)\b`)

// assertProjectsSearched fails if the plan of any statement in stmts that
// reads projects scans it instead of searching it through an index.
func assertProjectsSearched(t *testing.T, db *sql.DB, name string, stmts []string) {
	t.Helper()
	found := false
	for _, stmt := range stmts {
		if !strings.Contains(stmt, "projects") {
			continue
		}
		found = true
		args := make([]any, strings.Count(stmt, "?"))
		rows, err := db.Query("EXPLAIN QUERY PLAN "+stmt, args...)
		if err != nil {
			t.Fatalf("%s: explain %q: %v", name, stmt, err)
		}
		var plan []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatalf("%s: explain %q: %v", name, stmt, err)
			}
			plan = append(plan, detail)
		}
		rows.Close()
		for _, step := range plan {
			if projectsScan.MatchString(step) {
				t.Errorf("%s scans projects:\n%s\nplan:\n  %s", name, stmt, strings.Join(plan, "\n  "))
				break
			}
		}
	}
	if !found {
		t.Errorf("%s ran no statement reading projects", name)
	}
}

func TestClientAndNameProjectLookupsUseAnIndex(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cronos.db")
	svc, err := service.OpenWithDriver("sqlite-counting", path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { svc.Close() })
	plans, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { plans.Close() })

	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "EUR"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	for _, c := range []service.Client{acme, globex} {
		mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: c.ID, Rate: "80"})
		mustCreateProject(t, svc, service.NewProject{Name: "Support", ClientID: c.ID})
	}
	mustCreateProject(t, svc, service.NewProject{Name: "Reading", Currency: "NPR"})
	empty := mustCreateClient(t, svc, service.NewClient{Name: "Initech", Currency: "GBP"})
	usd := "USD"

	for _, tc := range []struct {
		name string
		run  func() error
	}{
		{"listing a Client's Projects", func() error {
			_, err := svc.ListProjects(ctx, service.ProjectFilter{ClientID: acme.ID, IncludeArchived: true})
			return err
		}},
		{"listing a Client's active Projects", func() error {
			_, err := svc.ListProjects(ctx, service.ProjectFilter{ClientID: acme.ID})
			return err
		}},
		{"resolving a Project within a Client", func() error {
			_, err := svc.ResolveProject(ctx, "website", acme.ID)
			return err
		}},
		{"resolving a Project by name across Clients", func() error {
			_, err := svc.ResolveProject(ctx, "reading", 0)
			return err
		}},
		{"previewing a Client's Projects", func() error {
			_, err := svc.PreviewClientProjects(ctx, acme.ID, 3)
			return err
		}},
		{"changing a Client's Currency", func() error {
			_, _, err := svc.UpdateClient(ctx, acme.ID, service.ClientChanges{Currency: &usd})
			return err
		}},
		{"archiving a Client", func() error {
			_, _, _, err := svc.ArchiveClient(ctx, globex.ID)
			return err
		}},
		{"restoring a Client", func() error {
			_, _, err := svc.RestoreClient(ctx, globex.ID)
			return err
		}},
		{"deleting a Client", func() error {
			_, err := svc.DeleteClient(ctx, empty.ID)
			return err
		}},
	} {
		assertProjectsSearched(t, plans, tc.name, statementsRun(t, tc.run))
	}
}
