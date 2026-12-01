package service_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

func mustCreateProject(t *testing.T, svc *service.Service, in service.NewProject) service.Project {
	t.Helper()
	p, err := svc.CreateProject(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateProject(%+v): %v", in, err)
	}
	return p
}

func mustResolveProject(t *testing.T, svc *service.Service, ref string, clientID int64) service.Project {
	t.Helper()
	p, err := svc.ResolveProject(context.Background(), ref, clientID)
	if err != nil {
		t.Fatalf("ResolveProject(%q, %d): %v", ref, clientID, err)
	}
	return p
}

func TestSuggestProjectSlugIsTheSlugCreateProjectGenerates(t *testing.T) {
	for _, name := range []string{"Website Redesign", "  Big   & Small, Ltd. ", "Café Ölwerk", "2024", "日本"} {
		t.Run(name, func(t *testing.T) {
			svc := newService(t)

			p := mustCreateProject(t, svc, service.NewProject{Name: name, Currency: "USD"})
			if got := service.SuggestProjectSlug(name); got != p.Slug {
				t.Errorf("SuggestProjectSlug(%q) = %q, want %q", name, got, p.Slug)
			}
		})
	}
}

func TestSuggestProjectSlugOfBlankNameIsEmpty(t *testing.T) {
	if got := service.SuggestProjectSlug("  "); got != "" {
		t.Errorf("SuggestProjectSlug(blank) = %q, want empty", got)
	}
}

func TestCreateClientProjectUsesClientsCurrency(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "EUR"})

	created := mustCreateProject(t, svc, service.NewProject{Name: "Website Redesign", ClientID: acme.ID, Rate: "80"})

	got := mustResolveProject(t, svc, "website-redesign", 0)
	if got.ID != created.ID || got.Name != "Website Redesign" || got.Slug != "website-redesign" {
		t.Errorf("project = %+v, want Website Redesign / website-redesign (id %d)", got, created.ID)
	}
	if got.Client == nil || got.Client.ID != acme.ID {
		t.Fatalf("client = %+v, want Acme (id %d)", got.Client, acme.ID)
	}
	if got.Personal() {
		t.Error("a project with a client is Personal")
	}
	if got.Currency != "EUR" {
		t.Errorf("currency = %q, want the client's EUR", got.Currency)
	}
	if got.Rate == nil || got.Rate.String() != "80.00" || got.Rate.Currency != "EUR" {
		t.Errorf("rate = %v, want 80.00 EUR", got.Rate)
	}
}

func TestCreatePersonalProjectStoresItsOwnCurrency(t *testing.T) {
	svc := newService(t)

	created := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "npr", Rate: "1500"})

	got := mustResolveProject(t, svc, "blog", 0)
	if got.ID != created.ID {
		t.Fatalf("resolved id %d, want %d", got.ID, created.ID)
	}
	if !got.Personal() || got.Client != nil {
		t.Errorf("client = %+v, want a Personal Project", got.Client)
	}
	if got.Currency != "NPR" {
		t.Errorf("currency = %q, want NPR", got.Currency)
	}
	if got.Rate == nil || got.Rate.String() != "1500.00" || got.Rate.Currency != "NPR" {
		t.Errorf("rate = %v, want 1500.00 NPR", got.Rate)
	}
}

func TestCreateProjectBillableDefaults(t *testing.T) {
	yes, no := true, false
	tests := []struct {
		name     string
		client   bool
		billable *bool
		want     bool
	}{
		{"client project defaults to billable", true, nil, true},
		{"personal project defaults to not billable", false, nil, false},
		{"client project overridden to not billable", true, &no, false},
		{"personal project overridden to billable", false, &yes, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(t)
			in := service.NewProject{Name: "Work", Currency: "USD", Billable: tt.billable}
			if tt.client {
				in.ClientID = mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"}).ID
				in.Currency = ""
			}

			mustCreateProject(t, svc, in)

			if got := mustResolveProject(t, svc, "work", 0).Billable; got != tt.want {
				t.Errorf("billable = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCreateClientProjectRejectsCurrency(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})

	_, err := svc.CreateProject(context.Background(), service.NewProject{Name: "Website", ClientID: acme.ID, Currency: "EUR"})
	if !errors.Is(err, service.ErrInvalidCurrency) {
		t.Errorf("err = %v, want ErrInvalidCurrency (a Client Project uses its Client's Currency)", err)
	}
}

func TestCreatePersonalProjectRejectsBadCurrency(t *testing.T) {
	svc := newService(t)

	for _, cur := range []string{"", "dollars"} {
		_, err := svc.CreateProject(context.Background(), service.NewProject{Name: "Blog", Currency: cur})
		if !errors.Is(err, service.ErrInvalidCurrency) {
			t.Errorf("currency %q: err = %v, want ErrInvalidCurrency", cur, err)
		}
	}
}

func TestCreateProjectUnknownClient(t *testing.T) {
	svc := newService(t)

	_, err := svc.CreateProject(context.Background(), service.NewProject{Name: "Website", ClientID: 42})
	if !errors.Is(err, service.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestProjectNamesAreUniqueWithinTheirClient(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})

	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: globex.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", Currency: "USD"})

	_, err := svc.CreateProject(context.Background(), service.NewProject{Name: " website ", ClientID: acme.ID})
	if !errors.Is(err, service.ErrDuplicateName) {
		t.Errorf("second Acme website: err = %v, want ErrDuplicateName", err)
	}
}

func TestPersonalProjectNamesAreUnique(t *testing.T) {
	svc := newService(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})

	_, err := svc.CreateProject(context.Background(), service.NewProject{Name: "BLOG", Currency: "EUR"})
	if !errors.Is(err, service.ErrDuplicateName) {
		t.Errorf("err = %v, want ErrDuplicateName", err)
	}
}

func TestCreateProjectRequiresName(t *testing.T) {
	svc := newService(t)

	_, err := svc.CreateProject(context.Background(), service.NewProject{Name: "  ", Currency: "USD"})
	if !errors.Is(err, service.ErrInvalidName) {
		t.Errorf("err = %v, want ErrInvalidName", err)
	}
}

func TestProjectSlugsAreGloballyUnique(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})

	var slugs []string
	for _, in := range []service.NewProject{
		{Name: "Website", ClientID: acme.ID},
		{Name: "Website", ClientID: globex.ID},
		{Name: "Website", Currency: "USD"},
	} {
		slugs = append(slugs, mustCreateProject(t, svc, in).Slug)
	}
	if want := []string{"website", "website-2", "website-3"}; !slices.Equal(slugs, want) {
		t.Errorf("slugs = %v, want %v", slugs, want)
	}

	_, err := svc.CreateProject(context.Background(), service.NewProject{Name: "Other", Slug: "website-2", Currency: "USD"})
	if !errors.Is(err, service.ErrDuplicateSlug) {
		t.Errorf("chosen taken slug: err = %v, want ErrDuplicateSlug", err)
	}
}

func TestProjectSlugsMayMatchClientSlugs(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})

	p := mustCreateProject(t, svc, service.NewProject{Name: "Acme", ClientID: acme.ID})
	if p.Slug != "acme" {
		t.Errorf("slug = %q, want acme (Projects and Clients have separate Slugs)", p.Slug)
	}
}

func TestCreateProjectSlugs(t *testing.T) {
	tests := []struct{ name, slug, want string }{
		{"Website Redesign", "", "website-redesign"},
		{"2024", "", "project-2024"},
		{"日本", "", "project"},
		{"Website", " Web ", "web"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(t)

			p := mustCreateProject(t, svc, service.NewProject{Name: tt.name, Slug: tt.slug, Currency: "USD"})
			if p.Slug != tt.want {
				t.Errorf("slug = %q, want %q", p.Slug, tt.want)
			}
		})
	}
}

func TestCreateProjectRejectsBadChosenSlug(t *testing.T) {
	svc := newService(t)

	for _, slug := range []string{"2024", "web site", "-web"} {
		_, err := svc.CreateProject(context.Background(), service.NewProject{Name: "Website", Slug: slug, Currency: "USD"})
		if !errors.Is(err, service.ErrInvalidSlug) {
			t.Errorf("slug %q: err = %v, want ErrInvalidSlug", slug, err)
		}
	}
}

func TestEffectiveRate(t *testing.T) {
	tests := []struct {
		name                    string
		clientRate, projectRate string
		personal                bool
		want                    string // "" for none: not billable yet
	}{
		{"project rate overrides default rate", "60", "80", false, "80.00"},
		{"falls back to client default rate", "60", "", false, "60.00"},
		{"none when neither is set", "", "", false, ""},
		{"personal project uses its own rate", "", "25", true, "25.00"},
		{"personal project without rate has none", "", "", true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(t)
			in := service.NewProject{Name: "Work", Rate: tt.projectRate, Currency: "USD"}
			if !tt.personal {
				in.ClientID = mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: tt.clientRate}).ID
				in.Currency = ""
			}
			mustCreateProject(t, svc, in)

			rate := mustResolveProject(t, svc, "work", 0).EffectiveRate()

			switch {
			case tt.want == "" && rate != nil:
				t.Errorf("effective rate = %v, want none", rate)
			case tt.want != "" && (rate == nil || rate.String() != tt.want):
				t.Errorf("effective rate = %v, want %s", rate, tt.want)
			}
		})
	}
}

func TestResolveProjectByIDSlugOrName(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Website", Slug: "acme-web", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Mobile App", ClientID: acme.ID})

	for _, ref := range []string{strconv.FormatInt(site.ID, 10), "acme-web", "ACME-WEB", "Website", " website "} {
		t.Run(ref, func(t *testing.T) {
			if got := mustResolveProject(t, svc, ref, 0); got.ID != site.ID {
				t.Errorf("resolved %q (id %d), want Website (id %d)", got.Name, got.ID, site.ID)
			}
		})
	}
}

func TestResolveProjectUnknownReference(t *testing.T) {
	svc := newService(t)
	mustCreateProject(t, svc, service.NewProject{Name: "2024", Currency: "USD"})

	for _, ref := range []string{"nope", "", "999", "2024"} {
		_, err := svc.ResolveProject(context.Background(), ref, 0)
		if !errors.Is(err, service.ErrNotFound) {
			t.Errorf("%q: err = %v, want ErrNotFound", ref, err)
		}
	}
}

func TestResolveProjectSharedNameIsAmbiguous(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	acmeSite := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	globexSite := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: globex.ID})

	_, err := svc.ResolveProject(context.Background(), "Website", 0)

	var ambiguous *service.AmbiguousProjectError
	if !errors.As(err, &ambiguous) {
		t.Fatalf("err = %v, want *AmbiguousProjectError", err)
	}
	if !errors.Is(err, service.ErrAmbiguous) {
		t.Error("err does not match ErrAmbiguous")
	}
	var got []string
	for _, p := range ambiguous.Candidates {
		got = append(got, fmt.Sprintf("%d %s %s", p.ID, p.Slug, p.Client.Name))
	}
	want := []string{
		fmt.Sprintf("%d website Acme", acmeSite.ID),
		fmt.Sprintf("%d website-2 Globex", globexSite.ID),
	}
	if !slices.Equal(got, want) {
		t.Errorf("candidates = %v, want %v", got, want)
	}
}

func TestResolveProjectQualifiedByClient(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	globexSite := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: globex.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", Currency: "USD"})

	if got := mustResolveProject(t, svc, "website", globex.ID); got.ID != globexSite.ID {
		t.Errorf("resolved id %d, want Globex's Website (id %d)", got.ID, globexSite.ID)
	}

	// The qualifier applies to every kind of reference.
	_, err := svc.ResolveProject(context.Background(), "website", acme.ID+globex.ID+1)
	if !errors.Is(err, service.ErrNotFound) {
		t.Errorf("unknown client: err = %v, want ErrNotFound", err)
	}
	_, err = svc.ResolveProject(context.Background(), strconv.FormatInt(globexSite.ID, 10), acme.ID)
	if !errors.Is(err, service.ErrNotFound) {
		t.Errorf("other client's project id: err = %v, want ErrNotFound", err)
	}
}

func projectLabels(projects []service.Project) []string {
	var labels []string
	for _, p := range projects {
		client := "personal"
		if p.Client != nil {
			client = p.Client.Name
		}
		labels = append(labels, client+"/"+p.Name)
	}
	return labels
}

func TestListProjectsGroupsByClientWithPersonalLast(t *testing.T) {
	svc := newService(t)
	globex := mustCreateClient(t, svc, service.NewClient{Name: "globex", Currency: "USD"})
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "website", ClientID: globex.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "API", ClientID: acme.ID})

	projects, err := svc.ListProjects(context.Background(), service.ProjectFilter{})
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}

	want := []string{"Acme/API", "Acme/Website", "globex/website", "personal/Blog"}
	if got := projectLabels(projects); !slices.Equal(got, want) {
		t.Errorf("projects = %v, want %v", got, want)
	}
}

func TestListProjectsFilteredByClient(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: globex.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})

	projects, err := svc.ListProjects(context.Background(), service.ProjectFilter{ClientID: globex.ID})
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}

	if got, want := projectLabels(projects), []string{"Globex/Website"}; !slices.Equal(got, want) {
		t.Errorf("projects = %v, want %v", got, want)
	}
}

func TestListProjectsEmpty(t *testing.T) {
	svc := newService(t)

	projects, err := svc.ListProjects(context.Background(), service.ProjectFilter{})
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 0 {
		t.Errorf("projects = %v, want none", projects)
	}
}

func TestProjectsSurviveReopeningTheDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cronos.db")
	svc, err := service.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "EUR", DefaultRate: "60"})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "JPY", Rate: "3000"})
	svc.Close()

	svc, err = service.Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer svc.Close()

	site, blog := mustResolveProject(t, svc, "website", 0), mustResolveProject(t, svc, "blog", 0)
	if site.Client == nil || site.Client.Name != "Acme" || site.EffectiveRate().String() != "60.00" || !site.Billable {
		t.Errorf("website = %+v, want Acme's billable project at 60.00", site)
	}
	if blog.Currency != "JPY" || blog.Rate.String() != "3000" || blog.Billable {
		t.Errorf("blog = %+v, want a non-billable JPY project at 3000", blog)
	}
}

func TestCreateProjectParsesRateInItsCurrency(t *testing.T) {
	svc := newService(t)
	tokyo := mustCreateClient(t, svc, service.NewClient{Name: "Tokyo Co", Currency: "JPY"})

	for _, in := range []service.NewProject{
		{Name: "Site", ClientID: tokyo.ID, Rate: "80.50"},
		{Name: "Blog", Currency: "JPY", Rate: "80.50"},
		{Name: "Free", Currency: "USD", Rate: "0"},
	} {
		_, err := svc.CreateProject(context.Background(), in)
		if !errors.Is(err, service.ErrInvalidRate) {
			t.Errorf("%s: err = %v, want ErrInvalidRate", in.Name, err)
		}
	}
}

func TestClientCurrencyChangeKeepsProjectRatesAndWarns(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID, Rate: "80.50"})
	mustCreateProject(t, svc, service.NewProject{Name: "Support", ClientID: acme.ID})
	other := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Intranet", ClientID: other.ID, Rate: "90"})

	_, warnings := mustUpdateClient(t, svc, acme.ID, service.ClientChanges{Currency: ptr("JPY")})

	if site := mustResolveProject(t, svc, "website", 0); site.Rate == nil || site.Rate.String() != "81" || site.Rate.Currency != "JPY" {
		t.Errorf("website rate = %v, want 81 JPY (number kept, rounded)", site.Rate)
	}
	if intranet := mustResolveProject(t, svc, "intranet", 0); intranet.Rate.String() != "90.00" || intranet.Currency != "USD" {
		t.Errorf("another client's project changed: rate %v %s", intranet.Rate, intranet.Currency)
	}
	if len(warnings) != 2 {
		t.Fatalf("warnings = %v, want one for the Default Rate and one for Website", warnings)
	}
	for _, want := range []string{"Website", "80.50 USD", "81 JPY", "rounded"} {
		if !strings.Contains(warnings[1].Message, want) {
			t.Errorf("warning %q does not mention %q", warnings[1].Message, want)
		}
	}
}

func TestClientCurrencyChangeWarnsAboutProjectRatesEvenWithNewDefaultRate(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID, Rate: "80"})

	_, warnings := mustUpdateClient(t, svc, acme.ID, service.ClientChanges{Currency: ptr("EUR"), DefaultRate: ptr("70")})

	if len(warnings) != 1 || !strings.Contains(warnings[0].Message, "Website") {
		t.Errorf("warnings = %v, want one about Website's Rate", warnings)
	}
	if got := mustResolveProject(t, svc, "website", 0).Rate; got.String() != "80.00" || got.Currency != "EUR" {
		t.Errorf("rate = %v %s, want 80.00 EUR", got, got.Currency)
	}
}

func mustUpdateProject(t *testing.T, svc *service.Service, id int64, ch service.ProjectChanges) (service.Project, []service.Warning) {
	t.Helper()
	p, warnings, err := svc.UpdateProject(context.Background(), id, ch)
	if err != nil {
		t.Fatalf("UpdateProject(%d, %+v): %v", id, ch, err)
	}
	return p, warnings
}

func TestUpdateProjectPersistsChanges(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	p := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID, Rate: "80"})

	updated, warnings := mustUpdateProject(t, svc, p.ID, service.ProjectChanges{
		Name: ptr(" Web Shop "), Slug: ptr("Shop"), Rate: ptr("95.50"), Billable: new(false),
	})

	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
	got := mustResolveProject(t, svc, "shop", 0)
	if got.ID != p.ID || got.Name != "Web Shop" || got.Slug != "shop" || got.Rate.String() != "95.50" || got.Billable {
		t.Errorf("project = %+v rate %v, want Web Shop / shop / 95.50 / not billable", got, got.Rate)
	}
	if got.Client == nil || got.Client.ID != acme.ID {
		t.Errorf("client = %+v, want Acme kept", got.Client)
	}
	if updated.Name != got.Name || updated.Slug != got.Slug || !updated.UpdatedAt.Equal(got.UpdatedAt) {
		t.Errorf("returned %+v, stored %+v", updated, got)
	}
}

func TestUpdateProjectLeavesUnsetFieldsAlone(t *testing.T) {
	svc := newService(t)
	p := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "EUR", Rate: "20", Billable: new(true)})

	mustUpdateProject(t, svc, p.ID, service.ProjectChanges{Name: ptr("Journal")})

	got := mustResolveProject(t, svc, "blog", 0)
	if got.Name != "Journal" || got.Currency != "EUR" || got.Rate.String() != "20.00" || !got.Billable || !got.Personal() {
		t.Errorf("project = %+v rate %v, want only the name changed", got, got.Rate)
	}
}

func TestUpdateProjectClearsRate(t *testing.T) {
	svc := newService(t)
	p := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "EUR", Rate: "20"})

	mustUpdateProject(t, svc, p.ID, service.ProjectChanges{Rate: ptr("")})

	if got := mustResolveProject(t, svc, "blog", 0).Rate; got != nil {
		t.Errorf("rate = %v, want none", got)
	}
}

func TestUpdateProjectOldSlugStopsResolving(t *testing.T) {
	svc := newService(t)
	p := mustCreateProject(t, svc, service.NewProject{Name: "Blog Posts", Currency: "EUR"})

	mustUpdateProject(t, svc, p.ID, service.ProjectChanges{Slug: ptr("journal")})

	if _, err := svc.ResolveProject(context.Background(), "blog-posts", 0); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	if got := mustResolveProject(t, svc, "journal", 0); got.ID != p.ID {
		t.Errorf("resolved id %d, want %d", got.ID, p.ID)
	}
}

func TestUpdateProjectRejectsBadInput(t *testing.T) {
	tests := []struct {
		name string
		ch   service.ProjectChanges
		want error
	}{
		{"empty name", service.ProjectChanges{Name: ptr(" ")}, service.ErrInvalidName},
		{"empty slug", service.ProjectChanges{Slug: ptr("")}, service.ErrInvalidSlug},
		{"digit slug", service.ProjectChanges{Slug: ptr("42")}, service.ErrInvalidSlug},
		{"taken slug", service.ProjectChanges{Slug: ptr("intranet")}, service.ErrDuplicateSlug},
		{"taken name", service.ProjectChanges{Name: ptr("INTRANET")}, service.ErrDuplicateName},
		{"bad rate", service.ProjectChanges{Rate: ptr("80.505")}, service.ErrInvalidRate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(t)
			acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
			p := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
			mustCreateProject(t, svc, service.NewProject{Name: "Intranet", ClientID: acme.ID})

			_, _, err := svc.UpdateProject(context.Background(), p.ID, tt.ch)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			if got := mustResolveProject(t, svc, "website", 0); got.Name != "Website" {
				t.Errorf("failed update changed the project: %+v", got)
			}
		})
	}
}

func TestUpdateProjectCanChangeCaseOfOwnName(t *testing.T) {
	svc := newService(t)
	p := mustCreateProject(t, svc, service.NewProject{Name: "blog", Currency: "USD"})

	if got, _ := mustUpdateProject(t, svc, p.ID, service.ProjectChanges{Name: ptr("Blog")}); got.Name != "Blog" {
		t.Errorf("name = %q, want Blog", got.Name)
	}
}

func TestUpdateProjectUnknownID(t *testing.T) {
	svc := newService(t)

	_, _, err := svc.UpdateProject(context.Background(), 42, service.ProjectChanges{Name: ptr("x")})
	if !errors.Is(err, service.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestMoveProjectBetweenSameCurrencyClientsKeepsRate(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "usd"})
	p := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID, Rate: "80", Billable: new(false)})

	_, warnings := mustUpdateProject(t, svc, p.ID, service.ProjectChanges{ClientID: new(globex.ID)})

	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
	got := mustResolveProject(t, svc, "website", globex.ID)
	if got.Rate == nil || got.Rate.String() != "80.00" || got.Billable {
		t.Errorf("project = %+v rate %v, want Rate 80.00 and Billable unchanged", got, got.Rate)
	}
}

func TestMoveProjectBetweenDifferentCurrencyClientsClearsRateAndWarns(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "EUR", DefaultRate: "70"})
	p := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID, Rate: "80"})

	updated, warnings := mustUpdateProject(t, svc, p.ID, service.ProjectChanges{ClientID: new(globex.ID)})

	if updated.Rate != nil || updated.Currency != "EUR" || updated.EffectiveRate().String() != "70.00" {
		t.Errorf("project = %+v, want no Rate of its own, in EUR, falling back to 70.00", updated)
	}
	if got := mustResolveProject(t, svc, "website", 0); got.Rate != nil || got.Client.ID != globex.ID {
		t.Errorf("stored project = %+v rate %v, want Globex's with no Rate", got, got.Rate)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings = %v, want one", warnings)
	}
	for _, want := range []string{"80.00 USD", "EUR", "cleared"} {
		if !strings.Contains(warnings[0].Message, want) {
			t.Errorf("warning %q does not mention %q", warnings[0].Message, want)
		}
	}
}

func TestMoveProjectWithNewRateDoesNotWarn(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	tokyo := mustCreateClient(t, svc, service.NewClient{Name: "Tokyo Co", Currency: "JPY"})
	p := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID, Rate: "80"})

	updated, warnings := mustUpdateProject(t, svc, p.ID, service.ProjectChanges{ClientID: new(tokyo.ID), Rate: ptr("9000")})

	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
	if updated.Rate == nil || updated.Rate.String() != "9000" || updated.Rate.Currency != "JPY" {
		t.Errorf("rate = %v, want 9000 JPY", updated.Rate)
	}
}

func TestMoveProjectToPersonal(t *testing.T) {
	tests := []struct {
		name, currency, wantCurrency, wantRate string
		warns                                  bool
	}{
		{"takes the client's currency and keeps the rate", "", "USD", "80.00", false},
		{"same currency given keeps the rate", "usd", "USD", "80.00", false},
		{"another currency clears the rate", "EUR", "EUR", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(t)
			acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})
			p := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID, Rate: "80"})
			ch := service.ProjectChanges{ClientID: new(int64(0))}
			if tt.currency != "" {
				ch.Currency = ptr(tt.currency)
			}

			_, warnings := mustUpdateProject(t, svc, p.ID, ch)

			got := mustResolveProject(t, svc, "website", 0)
			if !got.Personal() || got.Currency != tt.wantCurrency {
				t.Errorf("project = %+v, want a Personal Project in %s", got, tt.wantCurrency)
			}
			if rate := got.EffectiveRate(); (tt.wantRate == "") != (rate == nil) || (rate != nil && rate.String() != tt.wantRate) {
				t.Errorf("effective rate = %v, want %q (no Client Default Rate to fall back on)", rate, tt.wantRate)
			}
			if got := len(warnings) == 1; got != tt.warns {
				t.Errorf("warnings = %v, want a warning: %v", warnings, tt.warns)
			}
		})
	}
}

func TestMovePersonalProjectOntoClient(t *testing.T) {
	tests := []struct {
		name, clientCurrency, wantRate string
		warns                          bool
	}{
		{"same currency keeps the rate", "NPR", "1500.00", false},
		{"other currency clears the rate", "USD", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(t)
			client := mustCreateClient(t, svc, service.NewClient{Name: "Client", Currency: tt.clientCurrency})
			p := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "NPR", Rate: "1500"})

			_, warnings := mustUpdateProject(t, svc, p.ID, service.ProjectChanges{ClientID: new(client.ID)})

			got := mustResolveProject(t, svc, "blog", 0)
			if got.Personal() || got.Currency != tt.clientCurrency {
				t.Errorf("project = %+v, want the client's in %s", got, tt.clientCurrency)
			}
			if (tt.wantRate == "") != (got.Rate == nil) || (got.Rate != nil && got.Rate.String() != tt.wantRate) {
				t.Errorf("rate = %v, want %q", got.Rate, tt.wantRate)
			}
			if got := len(warnings) == 1; got != tt.warns {
				t.Errorf("warnings = %v, want a warning: %v", warnings, tt.warns)
			}
		})
	}
}

func TestChangePersonalProjectCurrencyClearsRateAndWarns(t *testing.T) {
	svc := newService(t)
	p := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "NPR", Rate: "1500"})

	updated, warnings := mustUpdateProject(t, svc, p.ID, service.ProjectChanges{Currency: ptr("INR")})

	if updated.Currency != "INR" || updated.Rate != nil || len(warnings) != 1 {
		t.Errorf("project = %+v rate %v, warnings %v; want INR, no Rate, one warning", updated, updated.Rate, warnings)
	}
}

func TestMoveProjectEnforcesNamesInTheNewGroup(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	p := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "website", ClientID: globex.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "WEBSITE", Currency: "USD"})

	for _, to := range []int64{globex.ID, 0} {
		_, _, err := svc.UpdateProject(context.Background(), p.ID, service.ProjectChanges{ClientID: new(to)})
		if !errors.Is(err, service.ErrDuplicateName) {
			t.Errorf("move to client %d: err = %v, want ErrDuplicateName", to, err)
		}
	}
	if _, warnings := mustUpdateProject(t, svc, p.ID, service.ProjectChanges{ClientID: new(globex.ID), Name: ptr("Website v2")}); len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
}

func TestUpdateProjectRejectsBadMove(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	p := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})

	tests := []struct {
		name string
		id   int64
		ch   service.ProjectChanges
		want error
	}{
		{"unknown client", p.ID, service.ProjectChanges{ClientID: new(int64(42))}, service.ErrNotFound},
		{"currency for a client's project", p.ID, service.ProjectChanges{Currency: ptr("EUR")}, service.ErrInvalidCurrency},
		{"currency when moving onto a client", blog.ID, service.ProjectChanges{ClientID: new(acme.ID), Currency: ptr("USD")}, service.ErrInvalidCurrency},
		{"bad currency", blog.ID, service.ProjectChanges{Currency: ptr("dollars")}, service.ErrInvalidCurrency},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := svc.UpdateProject(context.Background(), tt.id, tt.ch)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func mustArchiveProject(t *testing.T, svc *service.Service, id int64) service.Project {
	t.Helper()
	p, _, err := svc.ArchiveProject(context.Background(), id)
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

	_, _, _, archiveClient := svc.ArchiveClient(ctx, 42)
	_, _, restoreClient := svc.RestoreClient(ctx, 42)
	_, _, archiveProject := svc.ArchiveProject(ctx, 42)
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

func TestDeleteProjectFreesItsNameAndSlug(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	website := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID, Slug: "site"})

	deleted, err := svc.DeleteProject(context.Background(), website.ID)
	if err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}

	if deleted.ID != website.ID || deleted.Name != "Website" {
		t.Errorf("deleted = %+v, want Website", deleted)
	}
	if _, err := svc.ResolveProject(context.Background(), "site", 0); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("resolving the deleted project: err = %v, want ErrNotFound", err)
	}
	again := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID, Slug: "site"})
	if again.Slug != "site" {
		t.Errorf("slug = %q, want the freed slug site", again.Slug)
	}
}

func TestDeleteProjectWorksForPersonalAndArchivedProjects(t *testing.T) {
	svc := newService(t)
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	notes := mustCreateProject(t, svc, service.NewProject{Name: "Notes", Currency: "USD"})
	mustArchiveProject(t, svc, notes.ID)

	for _, p := range []service.Project{blog, notes} {
		if _, err := svc.DeleteProject(context.Background(), p.ID); err != nil {
			t.Errorf("DeleteProject(%s): %v", p.Name, err)
		}
	}
	projects, err := svc.ListProjects(context.Background(), service.ProjectFilter{IncludeArchived: true})
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 0 {
		t.Errorf("%d projects left after deleting them all", len(projects))
	}
}

func TestDeleteProjectUnknownID(t *testing.T) {
	svc := newService(t)

	if _, err := svc.DeleteProject(context.Background(), 42); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestPreviewClientProjectsListsAFewActiveOnesFirst(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	for _, name := range []string{"site", "App", "Docs", "Blog"} {
		mustCreateProject(t, svc, service.NewProject{Name: name, ClientID: acme.ID})
	}
	old := mustCreateProject(t, svc, service.NewProject{Name: "Archive me", ClientID: acme.ID})
	if _, _, err := svc.ArchiveProject(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	mustCreateProject(t, svc, service.NewProject{Name: "Portal", ClientID: globex.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Personal", Currency: "USD"})

	got, err := svc.PreviewClientProjects(ctx, acme.ID, 3)
	if err != nil {
		t.Fatal(err)
	}

	want := service.ClientProjectsPreview{
		Projects: []service.ProjectPreview{{Name: "App"}, {Name: "Blog"}, {Name: "Docs"}},
		Total:    5,
		Archived: 1,
	}
	if !slices.Equal(got.Projects, want.Projects) || got.Total != want.Total || got.Archived != want.Archived {
		t.Errorf("PreviewClientProjects = %+v, want %+v", got, want)
	}

	got, err = svc.PreviewClientProjects(ctx, acme.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(got.Projects); n != 5 || got.Projects[4] != (service.ProjectPreview{Name: "Archive me", Archived: true}) {
		t.Errorf("PreviewClientProjects(limit 10) = %+v, want all 5 with the archived one last", got.Projects)
	}
}

func TestPreviewClientProjectsOfAClientWithNone(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})

	got, err := svc.PreviewClientProjects(context.Background(), acme.ID, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Projects) != 0 || got.Total != 0 || got.Archived != 0 {
		t.Errorf("PreviewClientProjects = %+v, want nothing", got)
	}
}

func TestCheckUpdateProjectWarnsWithoutChangingAnything(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	globex := mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "EUR"})
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID, Rate: "80"})

	warnings, err := svc.CheckUpdateProject(context.Background(), site.ID, service.ProjectChanges{ClientID: &globex.ID})
	if err != nil {
		t.Fatalf("CheckUpdateProject: %v", err)
	}

	if len(warnings) != 1 || !strings.Contains(warnings[0].Message, "Rate 80.00 USD was cleared") {
		t.Errorf("warnings = %v, want one about the cleared Rate", warnings)
	}
	if got := mustResolveProject(t, svc, "site", 0); got.Client.Name != "Acme" || got.Rate.String() != "80.00" {
		t.Errorf("project = %+v, want it unchanged under Acme at 80.00", got)
	}
}

func TestCheckUpdateProjectFailsAsUpdateProjectWould(t *testing.T) {
	svc := newService(t)
	site := mustCreateProject(t, svc, service.NewProject{Name: "Site", Currency: "USD"})

	_, err := svc.CheckUpdateProject(context.Background(), site.ID, service.ProjectChanges{Slug: ptr("Bad Slug")})

	if !errors.Is(err, service.ErrInvalidSlug) {
		t.Errorf("err = %v, want ErrInvalidSlug", err)
	}
}

func TestHasArchivedProjectsOnlyOnceOneIsArchived(t *testing.T) {
	ctx := context.Background()
	svc := newService(t)

	assertHasArchived := func(when string, want bool) {
		t.Helper()
		got, err := svc.HasArchivedProjects(ctx)
		if err != nil {
			t.Fatalf("HasArchivedProjects: %v", err)
		}
		if got != want {
			t.Errorf("HasArchivedProjects %s = %v, want %v", when, got, want)
		}
	}

	assertHasArchived("with no Projects", false)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
	blog := mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	assertHasArchived("with only active Projects", false)
	mustArchiveProject(t, svc, blog.ID)
	assertHasArchived("with an archived Personal Project", true)
	mustRestoreProject(t, svc, blog.ID)
	assertHasArchived("once it is restored", false)
	mustArchiveClient(t, svc, acme.ID)
	assertHasArchived("with a Project archived with its Client", true)
}
