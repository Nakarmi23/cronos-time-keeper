package service_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

func newService(t *testing.T) *service.Service {
	t.Helper()
	svc, err := service.Open(filepath.Join(t.TempDir(), "cronos.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { svc.Close() })
	return svc
}

func mustCreateClient(t *testing.T, svc *service.Service, in service.NewClient) service.Client {
	t.Helper()
	c, err := svc.CreateClient(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateClient(%+v): %v", in, err)
	}
	return c
}

func TestCreateClientStoresDetailsWithGeneratedSlug(t *testing.T) {
	svc := newService(t)

	created := mustCreateClient(t, svc, service.NewClient{
		Name:        "Acme Corp",
		Currency:    "USD",
		DefaultRate: "60",
		Notes:       "Net 30",
	})

	got, err := svc.ResolveClient(context.Background(), "acme-corp")
	if err != nil {
		t.Fatalf("ResolveClient: %v", err)
	}
	if got.ID != created.ID {
		t.Errorf("resolved ID = %d, want %d", got.ID, created.ID)
	}
	if got.Name != "Acme Corp" || got.Slug != "acme-corp" || got.Currency != "USD" || got.Notes != "Net 30" {
		t.Errorf("client = %+v, want Acme Corp / acme-corp / USD / Net 30", got)
	}
	if got.DefaultRate == nil || got.DefaultRate.Minor != 6000 || got.DefaultRate.String() != "60.00" {
		t.Errorf("default rate = %v, want 6000 minor units shown as 60.00", got.DefaultRate)
	}
	if got.Archived() {
		t.Error("new client is archived")
	}
}

func TestCreateClientRejectsNameTakenIgnoringCase(t *testing.T) {
	tests := []struct{ existing, name string }{
		{"Acme Corp", "acme corp"},
		{"Acme Corp", "ACME CORP"},
		{"Acme Corp", "  Acme Corp  "},
		{"Ölwerk", "ölwerk"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(t)
			mustCreateClient(t, svc, service.NewClient{Name: tt.existing, Currency: "USD"})

			_, err := svc.CreateClient(context.Background(), service.NewClient{Name: tt.name, Currency: "USD", Slug: "other"})
			if !errors.Is(err, service.ErrDuplicateName) {
				t.Errorf("err = %v, want ErrDuplicateName", err)
			}
		})
	}
}

func TestCreateClientRequiresName(t *testing.T) {
	svc := newService(t)

	_, err := svc.CreateClient(context.Background(), service.NewClient{Name: "   ", Currency: "USD"})
	if !errors.Is(err, service.ErrInvalidName) {
		t.Errorf("err = %v, want ErrInvalidName", err)
	}
}

func TestCreateClientGeneratesSlugFromName(t *testing.T) {
	tests := []struct{ name, want string }{
		{"Acme Corp", "acme-corp"},
		{"  Big   & Small, Ltd. ", "big-small-ltd"},
		{"Café Ölwerk", "cafe-olwerk"},
		{"2024", "client-2024"},
		{"日本", "client"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(t)

			c := mustCreateClient(t, svc, service.NewClient{Name: tt.name, Currency: "USD"})
			if c.Slug != tt.want {
				t.Errorf("slug = %q, want %q", c.Slug, tt.want)
			}
		})
	}
}

func TestCreateClientSuffixesCollidingGeneratedSlug(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Acme Corp", Currency: "USD"})
	mustCreateClient(t, svc, service.NewClient{Name: "Acme, Corp.", Currency: "USD"})

	third := mustCreateClient(t, svc, service.NewClient{Name: "Acme-Corp", Currency: "USD"})
	if third.Slug != "acme-corp-3" {
		t.Errorf("slug = %q, want acme-corp-3", third.Slug)
	}
}

func TestCreateClientUsesChosenSlug(t *testing.T) {
	svc := newService(t)

	c := mustCreateClient(t, svc, service.NewClient{Name: "Acme Corp", Slug: "ACME", Currency: "USD"})
	if c.Slug != "acme" {
		t.Errorf("slug = %q, want acme", c.Slug)
	}
}

func TestCreateClientRejectsBadChosenSlug(t *testing.T) {
	tests := []struct {
		slug string
		want error
	}{
		{"123", service.ErrInvalidSlug},
		{"acme corp", service.ErrInvalidSlug},
		{"acme--corp", service.ErrInvalidSlug},
		{"-acme", service.ErrInvalidSlug},
		{"café", service.ErrInvalidSlug},
		{"taken", service.ErrDuplicateSlug},
	}
	for _, tt := range tests {
		t.Run(tt.slug, func(t *testing.T) {
			svc := newService(t)
			mustCreateClient(t, svc, service.NewClient{Name: "Existing", Slug: "taken", Currency: "USD"})

			_, err := svc.CreateClient(context.Background(), service.NewClient{Name: "Acme", Slug: tt.slug, Currency: "USD"})
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCreateClientStoresRateInMinorUnits(t *testing.T) {
	tests := []struct {
		currency, rate string
		wantMinor      int64
		wantText       string
	}{
		{"USD", "60", 6000, "60.00"},
		{"USD", "60.5", 6050, "60.50"},
		{"USD", "0.07", 7, "0.07"},
		{"usd", "1234.56", 123456, "1234.56"},
		{"JPY", "6000", 6000, "6000"},
		{"KWD", "12.345", 12345, "12.345"},
	}
	for _, tt := range tests {
		t.Run(tt.currency+" "+tt.rate, func(t *testing.T) {
			svc := newService(t)

			c := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: tt.currency, DefaultRate: tt.rate})
			if c.DefaultRate == nil || c.DefaultRate.Minor != tt.wantMinor || c.DefaultRate.String() != tt.wantText {
				t.Errorf("rate = %v, want %d minor units shown as %s", c.DefaultRate, tt.wantMinor, tt.wantText)
			}
		})
	}
}

func TestCreateClientWithoutRateHasNoDefaultRate(t *testing.T) {
	svc := newService(t)

	c := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "EUR"})
	if c.DefaultRate != nil {
		t.Errorf("default rate = %v, want none", c.DefaultRate)
	}
	if c.Currency != "EUR" {
		t.Errorf("currency = %q, want EUR", c.Currency)
	}
}

func TestCreateClientRejectsBadRate(t *testing.T) {
	tests := []struct{ currency, rate string }{
		{"USD", "-5"},
		{"USD", "0"},
		{"USD", "abc"},
		{"USD", "1,000"},
		{"USD", "60."},
		{"USD", ".5"},
		{"USD", "60.123"},
		{"JPY", "60.5"},
		{"USD", "99999999999999999999"},
	}
	for _, tt := range tests {
		t.Run(tt.currency+" "+tt.rate, func(t *testing.T) {
			svc := newService(t)

			_, err := svc.CreateClient(context.Background(), service.NewClient{Name: "Acme", Currency: tt.currency, DefaultRate: tt.rate})
			if !errors.Is(err, service.ErrInvalidRate) {
				t.Errorf("err = %v, want ErrInvalidRate", err)
			}
		})
	}
}

func TestCreateClientRejectsBadCurrency(t *testing.T) {
	for _, cur := range []string{"", "US", "DOLLARS", "ZZZ"} {
		t.Run(cur, func(t *testing.T) {
			svc := newService(t)

			_, err := svc.CreateClient(context.Background(), service.NewClient{Name: "Acme", Currency: cur})
			if !errors.Is(err, service.ErrInvalidCurrency) {
				t.Errorf("err = %v, want ErrInvalidCurrency", err)
			}
		})
	}
}

func TestResolveClientByIDSlugOrName(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme Corp", Slug: "ac", Currency: "USD"})
	mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})

	for _, ref := range []string{strconv.FormatInt(acme.ID, 10), "ac", "AC", "Acme Corp", "acme corp", " Acme Corp "} {
		t.Run(ref, func(t *testing.T) {
			got, err := svc.ResolveClient(context.Background(), ref)
			if err != nil {
				t.Fatalf("ResolveClient: %v", err)
			}
			if got.ID != acme.ID {
				t.Errorf("resolved %q (id %d), want Acme Corp (id %d)", got.Name, got.ID, acme.ID)
			}
		})
	}
}

func TestResolveClientUnknownReference(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme Corp", Currency: "USD"})

	for _, ref := range []string{"nope", "999", "", strconv.FormatInt(acme.ID+1, 10)} {
		t.Run(ref, func(t *testing.T) {
			_, err := svc.ResolveClient(context.Background(), ref)
			if !errors.Is(err, service.ErrNotFound) {
				t.Errorf("err = %v, want ErrNotFound", err)
			}
		})
	}
}

func TestResolveClientTreatsDigitsAsIDOnly(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "2024", Currency: "USD"})

	_, err := svc.ResolveClient(context.Background(), "2024")
	if !errors.Is(err, service.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound (digits mean an ID, not a name)", err)
	}
}

func TestResolveClientSlugMatchingAnotherNameIsAmbiguous(t *testing.T) {
	svc := newService(t)
	bySlug := mustCreateClient(t, svc, service.NewClient{Name: "Acme Corporation", Slug: "acme", Currency: "USD"})
	byName := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Slug: "acme-ltd", Currency: "USD"})

	_, err := svc.ResolveClient(context.Background(), "acme")

	var ambiguous *service.AmbiguousError
	if !errors.As(err, &ambiguous) {
		t.Fatalf("err = %v, want *AmbiguousError", err)
	}
	if !errors.Is(err, service.ErrAmbiguous) {
		t.Errorf("err does not match ErrAmbiguous")
	}
	var ids []int64
	for _, c := range ambiguous.Candidates {
		ids = append(ids, c.ID)
	}
	if len(ids) != 2 || !slices.Contains(ids, bySlug.ID) || !slices.Contains(ids, byName.ID) {
		t.Errorf("candidates = %v, want ids %d and %d", ids, bySlug.ID, byName.ID)
	}
}

func TestListClientsSortsByNameIgnoringCase(t *testing.T) {
	svc := newService(t)
	for _, name := range []string{"globex", "Acme", "Initech"} {
		mustCreateClient(t, svc, service.NewClient{Name: name, Currency: "USD"})
	}

	clients, err := svc.ListClients(context.Background())
	if err != nil {
		t.Fatalf("ListClients: %v", err)
	}
	var names []string
	for _, c := range clients {
		names = append(names, c.Name)
	}
	if want := []string{"Acme", "globex", "Initech"}; !slices.Equal(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
}

func TestListClientsEmpty(t *testing.T) {
	svc := newService(t)

	clients, err := svc.ListClients(context.Background())
	if err != nil {
		t.Fatalf("ListClients: %v", err)
	}
	if len(clients) != 0 {
		t.Errorf("clients = %v, want none", clients)
	}
}
