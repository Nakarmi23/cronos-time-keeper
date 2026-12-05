package ui

import (
	"context"
	"slices"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/testdb"
)

// countingLookups counts the Clients and Projects resolved through it.
type countingLookups struct {
	lookups
	n int
}

// ResolveClient counts the lookup and resolves ref.
func (c *countingLookups) ResolveClient(ctx context.Context, ref string) (service.Client, error) {
	c.n++
	return c.lookups.ResolveClient(ctx, ref)
}

// ResolveProject counts the lookup and resolves ref.
func (c *countingLookups) ResolveProject(ctx context.Context, ref string, clientID int64) (service.Project, error) {
	c.n++
	return c.lookups.ResolveProject(ctx, ref, clientID)
}

// trackFixture is the Track view's data over a temp database holding Acme
// with Site, Globex with Portal, and Personal Blog.
type trackFixture struct {
	t      *testing.T
	svc    *service.Service
	data   trackData
	counts *countingLookups
	acme   service.Client
	globex service.Client
	site   service.Project
	blog   service.Project
}

// newTrackFixture is the fixture, counting its lookups from the start.
func newTrackFixture(t *testing.T) *trackFixture {
	t.Helper()
	svc, err := service.Open(testdb.Path(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { svc.Close() })
	f := &trackFixture{t: t, svc: svc}
	f.acme = f.client(service.NewClient{Name: "Acme", Currency: "EUR"})
	f.globex = f.client(service.NewClient{Name: "Globex", Currency: "USD"})
	f.site = f.project(service.NewProject{Name: "Site", ClientID: f.acme.ID})
	f.project(service.NewProject{Name: "Portal", ClientID: f.globex.ID})
	f.blog = f.project(service.NewProject{Name: "Blog", Currency: "EUR"})

	var messages []message
	f.data, messages = newTrackData(svc)
	f.noErrors(messages)
	f.counts = &countingLookups{lookups: svc}
	f.data.lookups = f.counts
	return f
}

// client adds a Client.
func (f *trackFixture) client(in service.NewClient) service.Client {
	f.t.Helper()
	c, err := f.svc.CreateClient(context.Background(), in)
	if err != nil {
		f.t.Fatalf("CreateClient: %v", err)
	}
	return c
}

// project adds a Project.
func (f *trackFixture) project(in service.NewProject) service.Project {
	f.t.Helper()
	p, err := f.svc.CreateProject(context.Background(), in)
	if err != nil {
		f.t.Fatalf("CreateProject: %v", err)
	}
	return p
}

// noErrors fails the test on any error among messages.
func (f *trackFixture) noErrors(messages []message) {
	f.t.Helper()
	for _, n := range messages {
		if n.kind == messageError {
			f.t.Fatalf("message: %s", n.text)
		}
	}
}

// apply applies e as the effects of an update of the pane from.
func (f *trackFixture) apply(from pane, e effects) {
	f.t.Helper()
	f.noErrors(f.data.apply(from, e))
}

// narrow applies a pane's wish to change the narrowing by act, to to.
func (f *trackFixture) narrow(from pane, act narrowAct, to narrowing) {
	f.t.Helper()
	f.apply(from, effects{narrow: narrowIntent{act: act, to: to}})
}

// assertNarrowed checks the labels of Projects' and Entries' narrowings,
// both the module's and the panes' copies.
func (f *trackFixture) assertNarrowed(projects, entries string) {
	f.t.Helper()
	if got := f.data.projectsNarrowing.label(); got != projects {
		f.t.Errorf("Projects narrowed to %q, want %q", got, projects)
	}
	if got := f.data.entriesNarrowing.label(); got != entries {
		f.t.Errorf("Entries narrowed to %q, want %q", got, entries)
	}
	if f.data.projects.narrowing != f.data.projectsNarrowing {
		f.t.Errorf("Projects pane's copy %+v, want %+v", f.data.projects.narrowing, f.data.projectsNarrowing)
	}
	if f.data.entries.narrowing != f.data.entriesNarrowing {
		f.t.Errorf("Entries pane's copy %+v, want %+v", f.data.entries.narrowing, f.data.entriesNarrowing)
	}
}

// clientNames is the name of each of cs.
func clientNames(cs []service.Client) []string {
	var names []string
	for _, c := range cs {
		names = append(names, c.Name)
	}
	return names
}

// projectNames is the name of each of ps.
func projectNames(ps []service.Project) []string {
	var names []string
	for _, p := range ps {
		names = append(names, p.Name)
	}
	return names
}

func TestAClientNarrowsProjectsAndEntries(t *testing.T) {
	f := newTrackFixture(t)

	f.narrow(clientsPaneID, narrowIn, narrowToClient(&f.acme))
	f.assertNarrowed("Acme", "Acme")
	if got := projectNames(f.data.projects.visible()); !slices.Equal(got, []string{"Site"}) {
		t.Errorf("Projects lists %v, want [Site]", got)
	}

	f.narrow(clientsPaneID, narrowIn, narrowToClient(nil))
	f.assertNarrowed("Personal", "Personal")

	f.narrow(clientsPaneID, clearNarrowing, narrowing{})
	f.assertNarrowed("", "")
}

func TestAProjectNarrowsEntriesOnly(t *testing.T) {
	f := newTrackFixture(t)
	f.narrow(clientsPaneID, narrowIn, narrowToClient(&f.acme))

	f.narrow(projectsPaneID, narrowIn, narrowToProject(f.site))

	f.assertNarrowed("Acme", "Acme › Site")
}

func TestClearingInProjectsClearsBoth(t *testing.T) {
	f := newTrackFixture(t)
	f.narrow(clientsPaneID, narrowIn, narrowToClient(&f.acme))
	f.narrow(projectsPaneID, narrowIn, narrowToProject(f.site))

	f.narrow(projectsPaneID, clearNarrowing, narrowing{})

	f.assertNarrowed("", "")
}

func TestWideningInEntriesAffectsOnlyEntries(t *testing.T) {
	f := newTrackFixture(t)
	f.narrow(clientsPaneID, narrowIn, narrowToClient(&f.acme))
	f.narrow(projectsPaneID, narrowIn, narrowToProject(f.site))

	f.narrow(entriesPaneID, widenNarrowing, narrowing{})
	f.assertNarrowed("Acme", "Acme")

	f.narrow(entriesPaneID, widenNarrowing, narrowing{})
	f.assertNarrowed("Acme", "")
}

func TestARefreshFollowsRenames(t *testing.T) {
	f := newTrackFixture(t)
	f.narrow(clientsPaneID, narrowIn, narrowToClient(&f.acme))
	f.narrow(projectsPaneID, narrowIn, narrowToProject(f.site))

	ctx := context.Background()
	client, project := "Acme Inc", "Website"
	if _, _, err := f.svc.UpdateClient(ctx, f.acme.ID, service.ClientChanges{Name: &client}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.UpdateProject(ctx, f.site.ID, service.ProjectChanges{Name: &project}); err != nil {
		t.Fatal(err)
	}
	f.apply(clientsPaneID, effects{wrote: wroteClients})

	f.assertNarrowed("Acme Inc", "Acme Inc › Website")
}

func TestARefreshDropsADeletedProject(t *testing.T) {
	f := newTrackFixture(t)
	f.narrow(clientsPaneID, narrowIn, narrowToClient(&f.acme))
	f.narrow(projectsPaneID, narrowIn, narrowToProject(f.site))

	if _, err := f.svc.DeleteProject(context.Background(), f.site.ID); err != nil {
		t.Fatal(err)
	}
	f.apply(projectsPaneID, effects{wrote: wroteProjects})

	f.assertNarrowed("Acme", "Acme")
}

func TestARefreshEndsTheNarrowingToADeletedClient(t *testing.T) {
	f := newTrackFixture(t)
	initech := f.client(service.NewClient{Name: "Initech", Currency: "USD"})
	f.narrow(clientsPaneID, narrowIn, narrowToClient(&initech))

	if _, err := f.svc.DeleteClient(context.Background(), initech.ID); err != nil {
		t.Fatal(err)
	}
	f.apply(clientsPaneID, effects{wrote: wroteClients})

	f.assertNarrowed("", "")
	if got := projectNames(f.data.projects.visible()); len(got) != 3 {
		t.Errorf("Projects lists %v, want every Project", got)
	}
}

func TestAProjectWriteReloadsClients(t *testing.T) {
	f := newTrackFixture(t)
	f.client(service.NewClient{Name: "Initech", Currency: "USD"})

	// Clients count their active Projects.
	f.apply(projectsPaneID, effects{wrote: wroteProjects})

	if got := clientNames(f.data.clients.visible()); !slices.Contains(got, "Initech") {
		t.Errorf("Clients lists %v after a Project write, want it reloaded", got)
	}
}

func TestAClientWriteReloadsProjects(t *testing.T) {
	f := newTrackFixture(t)
	f.project(service.NewProject{Name: "Wiki", ClientID: f.acme.ID})

	f.apply(clientsPaneID, effects{wrote: wroteClients})

	if got := projectNames(f.data.projects.visible()); !slices.Contains(got, "Wiki") {
		t.Errorf("Projects lists %v after a Client write, want Wiki", got)
	}
}

func TestARefreshReloadsEveryPane(t *testing.T) {
	f := newTrackFixture(t)
	f.client(service.NewClient{Name: "Initech", Currency: "USD"})
	f.project(service.NewProject{Name: "Wiki", ClientID: f.acme.ID})

	f.noErrors(f.data.refresh(clientsPaneID, projectsPaneID))

	if got := clientNames(f.data.clients.visible()); !slices.Contains(got, "Initech") {
		t.Errorf("Clients lists %v, want Initech", got)
	}
	if got := projectNames(f.data.projects.visible()); !slices.Contains(got, "Wiki") {
		t.Errorf("Projects lists %v, want Wiki", got)
	}
}

func TestAClientWriteResolvesEachNarrowedItemOnce(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entries func(f *trackFixture)
	}{
		{"both to the Client", func(*trackFixture) {}},
		{"Entries to one of its Projects", func(f *trackFixture) {
			f.narrow(projectsPaneID, narrowIn, narrowToProject(f.site))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTrackFixture(t)
			f.narrow(clientsPaneID, narrowIn, narrowToClient(&f.acme))
			tc.entries(f)

			f.counts.n = 0
			f.apply(clientsPaneID, effects{wrote: wroteClients})

			if f.counts.n != 1 {
				t.Errorf("resolved %d Clients and Projects, want 1", f.counts.n)
			}
		})
	}
}

func TestThePreviewIsFetchedOnlyWhileClientsHasFocus(t *testing.T) {
	f := newTrackFixture(t)
	f.data.clients.toFirstClient()

	f.noErrors(f.data.previewSelectedClient(projectsPaneID))
	if f.data.preview.Total != 0 {
		t.Errorf("preview %+v without Clients focused, want none", f.data.preview)
	}

	f.noErrors(f.data.previewSelectedClient(clientsPaneID))
	if got := f.data.preview.Total; got != 1 {
		t.Errorf("preview of Acme has %d Projects, want 1", got)
	}
}

func TestAWriteFetchesThePreviewAgain(t *testing.T) {
	for _, w := range []written{wroteClients, wroteProjects} {
		f := newTrackFixture(t)
		f.data.clients.toFirstClient()
		f.noErrors(f.data.previewSelectedClient(clientsPaneID))

		f.project(service.NewProject{Name: "Wiki", ClientID: f.acme.ID})
		f.apply(projectsPaneID, effects{wrote: w})
		f.noErrors(f.data.previewSelectedClient(clientsPaneID))

		if got := f.data.preview.Total; got != 2 {
			t.Errorf("after write %d, preview of Acme has %d Projects, want 2", w, got)
		}
	}
}
