package service_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// queries counts the queries run through the "sqlite-counting" driver,
// which is SQLite's own driver with each connection's queries counted.
var queries atomic.Int64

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

// countingConn counts its queries. Statements that are not queries go
// through Prepare, which it leaves uncounted.
type countingConn struct{ driver.Conn }

func (c countingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	queries.Add(1)
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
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
