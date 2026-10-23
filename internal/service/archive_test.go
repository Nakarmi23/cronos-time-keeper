package service_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

func mustArchiveClient(t *testing.T, svc *service.Service, id int64) (service.Client, int) {
	t.Helper()
	c, n, err := svc.ArchiveClient(context.Background(), id)
	if err != nil {
		t.Fatalf("ArchiveClient(%d): %v", id, err)
	}
	return c, n
}

func mustRestoreClient(t *testing.T, svc *service.Service, id int64) (service.Client, int) {
	t.Helper()
	c, n, err := svc.RestoreClient(context.Background(), id)
	if err != nil {
		t.Fatalf("RestoreClient(%d): %v", id, err)
	}
	return c, n
}

func mustArchiveProject(t *testing.T, svc *service.Service, id int64) service.Project {
	t.Helper()
	p, err := svc.ArchiveProject(context.Background(), id)
	if err != nil {
		t.Fatalf("ArchiveProject(%d): %v", id, err)
	}
	return p
}

func mustRestoreProject(t *testing.T, svc *service.Service, id int64) service.Project {
	t.Helper()
	p, err := svc.RestoreProject(context.Background(), id)
	if err != nil {
		t.Fatalf("RestoreProject(%d): %v", id, err)
	}
	return p
}

func TestArchiveAndRestoreClient(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})

	archived, _ := mustArchiveClient(t, svc, acme.ID)
	if !archived.Archived() || !mustResolveClient(t, svc, "acme").Archived() {
		t.Fatal("client is not archived after ArchiveClient")
	}

	restored, _ := mustRestoreClient(t, svc, acme.ID)
	if restored.Archived() || mustResolveClient(t, svc, "acme").Archived() {
		t.Error("client is still archived after RestoreClient")
	}
}

func TestArchiveClientArchivesItsActiveProjects(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	website := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	api := mustCreateProject(t, svc, service.NewProject{Name: "API", ClientID: acme.ID})
	other := mustCreateProject(t, svc, service.NewProject{Name: "Other", ClientID: globex.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})

	_, n := mustArchiveClient(t, svc, acme.ID)

	if n != 2 {
		t.Errorf("archived %d projects with the client, want 2", n)
	}
	for _, p := range []service.Project{website, api} {
		got := mustResolveProject(t, svc, p.Slug, 0)
		if !got.Archived() || !got.ArchivedWithClient {
			t.Errorf("%s: archived = %v, with client = %v; want both", p.Name, got.Archived(), got.ArchivedWithClient)
		}
	}
	for _, p := range []service.Project{other, blog} {
		if mustResolveProject(t, svc, p.Slug, 0).Archived() {
			t.Errorf("%s was archived, but it is not the archived client's", p.Name)
		}
	}
}

func TestRestoreClientRestoresOnlyProjectsArchivedWithIt(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	website := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	oldSite := mustCreateProject(t, svc, service.NewProject{Name: "Old Site", ClientID: acme.ID})
	mustArchiveProject(t, svc, oldSite.ID)

	_, archivedN := mustArchiveClient(t, svc, acme.ID)
	_, restoredN := mustRestoreClient(t, svc, acme.ID)

	if archivedN != 1 || restoredN != 1 {
		t.Errorf("archived %d and restored %d projects with the client, want 1 and 1", archivedN, restoredN)
	}
	if got := mustResolveProject(t, svc, website.Slug, 0); got.Archived() || got.ArchivedWithClient {
		t.Errorf("Website: archived = %v, with client = %v; want neither", got.Archived(), got.ArchivedWithClient)
	}
	got := mustResolveProject(t, svc, oldSite.Slug, 0)
	if !got.Archived() {
		t.Error("Old Site was restored, but it was archived on its own before its client")
	}
	if got.ArchivedWithClient {
		t.Error("Old Site is marked as archived with its client, but it was archived on its own")
	}
}

func TestArchiveClientTwiceIsANoOp(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	website := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	first, _ := mustArchiveClient(t, svc, acme.ID)

	second, n := mustArchiveClient(t, svc, acme.ID)

	if n != 0 {
		t.Errorf("second archive archived %d projects, want 0", n)
	}
	if !second.ArchivedAt.Equal(*first.ArchivedAt) {
		t.Errorf("archived at = %v, want it unchanged at %v", second.ArchivedAt, first.ArchivedAt)
	}
	// The Project archived by the cascade is still brought back.
	mustRestoreClient(t, svc, acme.ID)
	if mustResolveProject(t, svc, website.Slug, 0).Archived() {
		t.Error("Website stayed archived after its client was restored")
	}
}

func TestArchiveProjectTwiceIsANoOp(t *testing.T) {
	svc := newService(t)
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	first := mustArchiveProject(t, svc, blog.ID)

	second := mustArchiveProject(t, svc, blog.ID)

	if !second.Archived() || !second.ArchivedAt.Equal(*first.ArchivedAt) {
		t.Errorf("archived at = %v, want it unchanged at %v", second.ArchivedAt, first.ArchivedAt)
	}
}

func TestArchivingACascadeArchivedProjectKeepsItWithItsClient(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	website := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	mustArchiveClient(t, svc, acme.ID)

	if got := mustArchiveProject(t, svc, website.ID); !got.ArchivedWithClient {
		t.Error("archiving an archived project changed how it was archived")
	}
}

func TestRestoreActiveItemsIsANoOp(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	website := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})

	if c, n := mustRestoreClient(t, svc, acme.ID); c.Archived() || n != 0 {
		t.Errorf("restoring an active client: archived = %v, projects restored = %d; want false, 0", c.Archived(), n)
	}
	if p := mustRestoreProject(t, svc, website.ID); p.Archived() {
		t.Error("restoring an active project archived it")
	}
}

func TestArchiveAndRestoreProject(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	website := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})

	archived := mustArchiveProject(t, svc, website.ID)
	if !archived.Archived() || archived.ArchivedWithClient {
		t.Errorf("archived = %v, with client = %v; want archived on its own", archived.Archived(), archived.ArchivedWithClient)
	}
	if mustResolveClient(t, svc, "acme").Archived() {
		t.Error("archiving a project archived its client")
	}

	if restored := mustRestoreProject(t, svc, website.ID); restored.Archived() {
		t.Error("project is still archived after RestoreProject")
	}
}

func TestRestoreProjectOfArchivedClientIsRejected(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	website := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	mustArchiveClient(t, svc, acme.ID)

	_, err := svc.RestoreProject(context.Background(), website.ID)

	if !errors.Is(err, service.ErrArchived) {
		t.Fatalf("err = %v, want ErrArchived", err)
	}
	if !strings.Contains(err.Error(), "Acme") || !strings.Contains(err.Error(), "restore the client first") {
		t.Errorf("err = %q, want it to name Acme and say to restore the client first", err)
	}
	if !mustResolveProject(t, svc, website.Slug, 0).Archived() {
		t.Error("project was restored under an archived client")
	}
}

func TestProjectsCannotJoinAnArchivedClient(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	website := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: globex.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	mustArchiveClient(t, svc, acme.ID)

	for _, p := range []service.Project{website, blog} {
		_, _, err := svc.UpdateProject(context.Background(), p.ID, service.ProjectChanges{ClientID: new(acme.ID)})
		if !errors.Is(err, service.ErrArchived) {
			t.Errorf("moving %s onto an archived client: err = %v, want ErrArchived", p.Name, err)
		}
		if got := mustResolveProject(t, svc, p.Slug, 0); got.Client != nil && got.Client.ID == acme.ID {
			t.Errorf("%s was moved onto the archived client", p.Name)
		}
	}

	_, err := svc.CreateProject(context.Background(), service.NewProject{Name: "API", ClientID: acme.ID})
	if !errors.Is(err, service.ErrArchived) {
		t.Errorf("adding a project to an archived client: err = %v, want ErrArchived", err)
	}
}

func TestEditingAProjectUnderAnArchivedClientWithoutMovingIsAllowed(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	website := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	mustArchiveClient(t, svc, acme.ID)

	got, _ := mustUpdateProject(t, svc, website.ID, service.ProjectChanges{Name: ptr("Web Shop")})

	if got.Name != "Web Shop" || !got.Archived() || !got.ArchivedWithClient {
		t.Errorf("project = %+v, want Web Shop, still archived with its client", got)
	}
}

func TestMovingAProjectArchivedWithItsClientDetachesItFromTheCascade(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	website := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	mustArchiveClient(t, svc, acme.ID)

	moved, _ := mustUpdateProject(t, svc, website.ID, service.ProjectChanges{ClientID: new(globex.ID)})

	if !moved.Archived() || moved.ArchivedWithClient {
		t.Errorf("archived = %v, with client = %v; want archived on its own", moved.Archived(), moved.ArchivedWithClient)
	}
	if _, n := mustRestoreClient(t, svc, acme.ID); n != 0 {
		t.Errorf("restoring Acme restored %d projects, want 0: Website now belongs to Globex", n)
	}
}

func TestArchivedItemsKeepTheirNamesAndSlugs(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Slug: "ac", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", Slug: "web", ClientID: acme.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Slug: "bl", Currency: "USD"})
	mustArchiveProject(t, svc, blog.ID)
	mustArchiveClient(t, svc, acme.ID)
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})

	tests := []struct {
		name string
		err  error
		want error
	}{
		{"client name", createClientErr(svc, service.NewClient{Name: "ACME", Currency: "USD"}), service.ErrDuplicateName},
		{"client slug", createClientErr(svc, service.NewClient{Name: "Other", Slug: "ac", Currency: "USD"}), service.ErrDuplicateSlug},
		{"project name", createProjectErr(svc, service.NewProject{Name: "blog", Currency: "USD"}), service.ErrDuplicateName},
		{"project slug", createProjectErr(svc, service.NewProject{Name: "Site", Slug: "web", ClientID: globex.ID}), service.ErrDuplicateSlug},
	}
	for _, tt := range tests {
		if !errors.Is(tt.err, tt.want) {
			t.Errorf("%s of an archived item: err = %v, want %v", tt.name, tt.err, tt.want)
		}
	}
}

func createClientErr(svc *service.Service, in service.NewClient) error {
	_, err := svc.CreateClient(context.Background(), in)
	return err
}

func createProjectErr(svc *service.Service, in service.NewProject) error {
	_, err := svc.CreateProject(context.Background(), in)
	return err
}

func TestArchiveUnknownIDs(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()

	_, _, archiveClient := svc.ArchiveClient(ctx, 42)
	_, _, restoreClient := svc.RestoreClient(ctx, 42)
	_, archiveProject := svc.ArchiveProject(ctx, 42)
	_, restoreProject := svc.RestoreProject(ctx, 42)

	for name, err := range map[string]error{
		"ArchiveClient": archiveClient, "RestoreClient": restoreClient,
		"ArchiveProject": archiveProject, "RestoreProject": restoreProject,
	} {
		if !errors.Is(err, service.ErrNotFound) {
			t.Errorf("%s: err = %v, want ErrNotFound", name, err)
		}
	}
}

func TestListClientsHidesArchivedUnlessAsked(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	mustArchiveClient(t, svc, acme.ID)

	for _, tt := range []struct {
		filter service.ClientFilter
		want   []string
	}{
		{service.ClientFilter{}, []string{"Globex"}},
		{service.ClientFilter{IncludeArchived: true}, []string{"Acme", "Globex"}},
	} {
		clients, err := svc.ListClients(context.Background(), tt.filter)
		if err != nil {
			t.Fatalf("ListClients(%+v): %v", tt.filter, err)
		}
		var names []string
		for _, c := range clients {
			names = append(names, c.Name)
		}
		if !slices.Equal(names, tt.want) {
			t.Errorf("ListClients(%+v) = %v, want %v", tt.filter, names, tt.want)
		}
	}
}

func TestListProjectsHidesArchivedUnlessAsked(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: globex.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	mustArchiveClient(t, svc, acme.ID)
	mustArchiveProject(t, svc, blog.ID)

	for _, tt := range []struct {
		filter service.ProjectFilter
		want   []string
	}{
		{service.ProjectFilter{}, []string{"Globex/Website"}},
		{service.ProjectFilter{IncludeArchived: true}, []string{"Acme/Website", "Globex/Website", "personal/Blog"}},
		{service.ProjectFilter{ClientID: acme.ID}, nil},
		{service.ProjectFilter{ClientID: acme.ID, IncludeArchived: true}, []string{"Acme/Website"}},
	} {
		projects, err := svc.ListProjects(context.Background(), tt.filter)
		if err != nil {
			t.Fatalf("ListProjects(%+v): %v", tt.filter, err)
		}
		if got := projectLabels(projects); !slices.Equal(got, tt.want) {
			t.Errorf("ListProjects(%+v) = %v, want %v", tt.filter, got, tt.want)
		}
	}
}

func TestArchiveStateSurvivesReopeningTheDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cronos.db")
	svc, err := service.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	mustArchiveClient(t, svc, acme.ID)
	svc.Close()

	svc, err = service.Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer svc.Close()
	if got := mustResolveProject(t, svc, "website", 0); !got.Archived() || !got.ArchivedWithClient {
		t.Errorf("after reopening: archived = %v, with client = %v; want both", got.Archived(), got.ArchivedWithClient)
	}
}
