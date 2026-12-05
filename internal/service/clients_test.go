package service_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/testdb"
)

func newService(t *testing.T, opts ...service.Option) *service.Service {
	t.Helper()
	svc, err := service.Open(testdb.Path(t), opts...)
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

func TestSuggestClientSlugIsTheSlugCreateClientGenerates(t *testing.T) {
	for _, name := range []string{"Acme Corp", "  Big   & Small, Ltd. ", "Café Ölwerk", "2024", "日本"} {
		t.Run(name, func(t *testing.T) {
			svc := newService(t)

			c := mustCreateClient(t, svc, service.NewClient{Name: name, Currency: "USD"})
			if got := service.SuggestClientSlug(name); got != c.Slug {
				t.Errorf("SuggestClientSlug(%q) = %q, want %q", name, got, c.Slug)
			}
		})
	}
}

func TestSuggestClientSlugOfBlankNameIsEmpty(t *testing.T) {
	if got := service.SuggestClientSlug("  "); got != "" {
		t.Errorf("SuggestClientSlug(blank) = %q, want empty", got)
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

	clients, err := svc.ListClients(context.Background(), service.ClientFilter{})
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

	clients, err := svc.ListClients(context.Background(), service.ClientFilter{})
	if err != nil {
		t.Fatalf("ListClients: %v", err)
	}
	if len(clients) != 0 {
		t.Errorf("clients = %v, want none", clients)
	}
}

func ptr(s string) *string { return &s }

func mustUpdateClient(t *testing.T, svc *service.Service, id int64, ch service.ClientChanges) (service.Client, []service.Warning) {
	t.Helper()
	c, warnings, err := svc.UpdateClient(context.Background(), id, ch)
	if err != nil {
		t.Fatalf("UpdateClient(%d): %v", id, err)
	}
	return c, warnings
}

func mustResolveClient(t *testing.T, svc *service.Service, ref string) service.Client {
	t.Helper()
	c, err := svc.ResolveClient(context.Background(), ref)
	if err != nil {
		t.Fatalf("ResolveClient(%q): %v", ref, err)
	}
	return c
}

func TestUpdateClientPersistsChanges(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme Corp", Currency: "USD", DefaultRate: "60", Notes: "Net 30"})

	updated, warnings := mustUpdateClient(t, svc, acme.ID, service.ClientChanges{
		Name:        ptr("Acme Inc"),
		Slug:        ptr("acme"),
		DefaultRate: ptr("75.50"),
		Notes:       ptr("Net 15"),
	})

	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
	got := mustResolveClient(t, svc, "acme")
	for _, c := range []service.Client{updated, got} {
		if c.Name != "Acme Inc" || c.Slug != "acme" || c.Notes != "Net 15" || c.Currency != "USD" {
			t.Errorf("client = %+v, want Acme Inc / acme / Net 15 / USD", c)
		}
		if c.DefaultRate == nil || c.DefaultRate.String() != "75.50" {
			t.Errorf("default rate = %v, want 75.50", c.DefaultRate)
		}
	}
}

func TestUpdateClientLeavesUnsetFieldsAlone(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme Corp", Slug: "ac", Currency: "EUR", DefaultRate: "60", Notes: "Net 30"})

	mustUpdateClient(t, svc, acme.ID, service.ClientChanges{Notes: ptr("Net 15")})

	got := mustResolveClient(t, svc, "ac")
	if got.Name != "Acme Corp" || got.Currency != "EUR" || got.DefaultRate == nil || got.DefaultRate.String() != "60.00" {
		t.Errorf("client = %+v, want name, currency and rate unchanged", got)
	}
}

func TestUpdateClientRenameKeepsSlug(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme Corp", Currency: "USD"})

	updated, _ := mustUpdateClient(t, svc, acme.ID, service.ClientChanges{Name: ptr("Globex")})

	if updated.Slug != "acme-corp" {
		t.Errorf("slug = %q, want acme-corp unchanged", updated.Slug)
	}
}

func TestUpdateClientCanChangeCaseOfOwnName(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme Corp", Currency: "USD"})

	updated, _ := mustUpdateClient(t, svc, acme.ID, service.ClientChanges{Name: ptr("ACME Corp")})

	if updated.Name != "ACME Corp" {
		t.Errorf("name = %q, want ACME Corp", updated.Name)
	}
}

func TestUpdateClientOldSlugStopsResolving(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme Corp", Currency: "USD"})

	mustUpdateClient(t, svc, acme.ID, service.ClientChanges{Slug: ptr("acme")})

	if _, err := svc.ResolveClient(context.Background(), "acme-corp"); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("old slug: err = %v, want ErrNotFound", err)
	}
}

func TestUpdateClientClearsDefaultRate(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})

	mustUpdateClient(t, svc, acme.ID, service.ClientChanges{DefaultRate: ptr("")})

	if got := mustResolveClient(t, svc, "acme"); got.DefaultRate != nil {
		t.Errorf("default rate = %v, want none", got.DefaultRate)
	}
}

func TestUpdateClientRejectsTakenName(t *testing.T) {
	for _, name := range []string{"Globex", "globex", " GLOBEX "} {
		t.Run(name, func(t *testing.T) {
			svc := newService(t)
			acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
			mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})

			_, _, err := svc.UpdateClient(context.Background(), acme.ID, service.ClientChanges{Name: ptr(name)})
			if !errors.Is(err, service.ErrDuplicateName) {
				t.Errorf("err = %v, want ErrDuplicateName", err)
			}
		})
	}
}

func TestUpdateClientRejectsBadName(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})

	_, _, err := svc.UpdateClient(context.Background(), acme.ID, service.ClientChanges{Name: ptr("  ")})
	if !errors.Is(err, service.ErrInvalidName) {
		t.Errorf("err = %v, want ErrInvalidName", err)
	}
}

func TestUpdateClientRejectsBadOrTakenSlug(t *testing.T) {
	tests := []struct {
		slug string
		want error
	}{
		{"globex", service.ErrDuplicateSlug},
		{"2024", service.ErrInvalidSlug},
		{"Not A Slug", service.ErrInvalidSlug},
		{"", service.ErrInvalidSlug},
	}
	for _, tt := range tests {
		t.Run(tt.slug, func(t *testing.T) {
			svc := newService(t)
			acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
			mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})

			_, _, err := svc.UpdateClient(context.Background(), acme.ID, service.ClientChanges{Slug: ptr(tt.slug)})
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			if got := mustResolveClient(t, svc, "acme"); got.Slug != "acme" {
				t.Errorf("slug = %q after a rejected change, want acme", got.Slug)
			}
		})
	}
}

func TestUpdateClientRejectsBadRateAndCurrency(t *testing.T) {
	tests := []struct {
		name string
		ch   service.ClientChanges
		want error
	}{
		{"bad rate", service.ClientChanges{DefaultRate: ptr("-5")}, service.ErrInvalidRate},
		{"too many decimals", service.ClientChanges{DefaultRate: ptr("60.555")}, service.ErrInvalidRate},
		{"bad currency", service.ClientChanges{Currency: ptr("XXXX")}, service.ErrInvalidCurrency},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(t)
			acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})

			_, _, err := svc.UpdateClient(context.Background(), acme.ID, tt.ch)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestUpdateClientUnknownID(t *testing.T) {
	svc := newService(t)

	_, _, err := svc.UpdateClient(context.Background(), 42, service.ClientChanges{Notes: ptr("x")})
	if !errors.Is(err, service.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestUpdateClientCurrencyChangeKeepsRateAndWarns(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})

	updated, warnings := mustUpdateClient(t, svc, acme.ID, service.ClientChanges{Currency: ptr("eur")})

	if updated.Currency != "EUR" || updated.DefaultRate == nil || updated.DefaultRate.String() != "60.00" || updated.DefaultRate.Currency != "EUR" {
		t.Errorf("client = %+v rate %v, want EUR with Default Rate 60.00 EUR", updated, updated.DefaultRate)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings = %v, want one", warnings)
	}
	for _, want := range []string{"Default Rate", "60.00", "USD", "EUR"} {
		if !strings.Contains(warnings[0].Message, want) {
			t.Errorf("warning %q does not mention %q", warnings[0].Message, want)
		}
	}
}

func TestUpdateClientCurrencyChangeKeepsAmountAcrossDecimalPlaces(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})

	mustUpdateClient(t, svc, acme.ID, service.ClientChanges{Currency: ptr("JPY")})

	got := mustResolveClient(t, svc, "acme")
	if got.DefaultRate == nil || got.DefaultRate.String() != "60" {
		t.Errorf("default rate = %v, want 60 JPY", got.DefaultRate)
	}
}

func TestUpdateClientCurrencyChangeRoundsRateTheNewCurrencyCannotHold(t *testing.T) {
	tests := []struct{ rate, want string }{
		{"60.50", "61"},
		{"60.49", "60"},
		{"0.40", "1"}, // never rounds down to no rate at all
	}
	for _, tt := range tests {
		t.Run(tt.rate, func(t *testing.T) {
			svc := newService(t)
			acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: tt.rate})

			_, warnings := mustUpdateClient(t, svc, acme.ID, service.ClientChanges{Currency: ptr("JPY")})

			if got := mustResolveClient(t, svc, "acme"); got.DefaultRate == nil || got.DefaultRate.String() != tt.want {
				t.Errorf("default rate = %v, want %s JPY", got.DefaultRate, tt.want)
			}
			if len(warnings) != 1 || !strings.Contains(warnings[0].Message, "rounded") {
				t.Errorf("warnings = %v, want one that says the rate was rounded", warnings)
			}
		})
	}
}

func TestUpdateClientCurrencyChangeWithNewRateDoesNotWarn(t *testing.T) {
	for _, rate := range []string{"9000", ""} {
		t.Run(rate, func(t *testing.T) {
			svc := newService(t)
			acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60.50"})

			updated, warnings := mustUpdateClient(t, svc, acme.ID, service.ClientChanges{Currency: ptr("JPY"), DefaultRate: ptr(rate)})

			if len(warnings) != 0 {
				t.Errorf("warnings = %v, want none", warnings)
			}
			if rate != "" && (updated.DefaultRate == nil || updated.DefaultRate.String() != "9000") {
				t.Errorf("default rate = %v, want 9000 JPY", updated.DefaultRate)
			}
		})
	}
}

func TestUpdateClientCurrencyChangeWithoutRateDoesNotWarn(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})

	for _, cur := range []string{"EUR", "eur"} {
		_, warnings := mustUpdateClient(t, svc, acme.ID, service.ClientChanges{Currency: ptr(cur)})
		if len(warnings) != 0 {
			t.Errorf("currency %s: warnings = %v, want none", cur, warnings)
		}
	}
}

func TestUpdateClientSameCurrencyDoesNotWarn(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60"})

	_, warnings := mustUpdateClient(t, svc, acme.ID, service.ClientChanges{Currency: ptr("usd")})
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
}

func mustArchiveClient(t *testing.T, svc *service.Service, id int64) (service.Client, int) {
	t.Helper()
	c, n, _, err := svc.ArchiveClient(context.Background(), id)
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

func TestDeleteClientWithoutProjects(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})

	deleted, err := svc.DeleteClient(context.Background(), acme.ID)
	if err != nil {
		t.Fatalf("DeleteClient: %v", err)
	}

	if deleted.ID != acme.ID || deleted.Name != "Acme" {
		t.Errorf("deleted = %+v, want Acme", deleted)
	}
	if _, err := svc.ResolveClient(context.Background(), "acme"); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("resolving the deleted client: err = %v, want ErrNotFound", err)
	}
	mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", Slug: "acme"})
}

func TestDeleteClientWithProjectsIsRejected(t *testing.T) {
	tests := []struct {
		name    string
		archive func(t *testing.T, svc *service.Service, client, project int64)
	}{
		{"active project", func(*testing.T, *service.Service, int64, int64) {}},
		{"archived project", func(t *testing.T, svc *service.Service, _, project int64) {
			mustArchiveProject(t, svc, project)
		}},
		{"archived client", func(t *testing.T, svc *service.Service, client, _ int64) {
			mustArchiveClient(t, svc, client)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newService(t)
			acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
			website := mustCreateProject(t, svc, service.NewProject{Name: "Website", ClientID: acme.ID})
			tt.archive(t, svc, acme.ID, website.ID)

			_, err := svc.DeleteClient(context.Background(), acme.ID)

			if !errors.Is(err, service.ErrInUse) {
				t.Fatalf("err = %v, want ErrInUse", err)
			}
			if !strings.Contains(err.Error(), "Acme") || !strings.Contains(err.Error(), "1 project") {
				t.Errorf("err = %q, want it to name Acme and its 1 project", err)
			}
			mustResolveClient(t, svc, "acme")
			mustResolveProject(t, svc, website.Slug, 0)
		})
	}
}

func TestDeleteClientUnknownID(t *testing.T) {
	svc := newService(t)

	if _, err := svc.DeleteClient(context.Background(), 42); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestCheckUpdateClientWarnsWithoutChangingAnything(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD", DefaultRate: "60.50"})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID, Rate: "80.25"})

	warnings, err := svc.CheckUpdateClient(context.Background(), acme.ID, service.ClientChanges{Currency: ptr("JPY")})
	if err != nil {
		t.Fatalf("CheckUpdateClient: %v", err)
	}

	if len(warnings) != 2 || !strings.Contains(warnings[0].Message, "Default Rate") || !strings.Contains(warnings[1].Message, `Project "Site" Rate`) {
		t.Errorf("warnings = %v, want the Default Rate's and Site's", warnings)
	}
	if got := mustResolveClient(t, svc, "acme"); got.Currency != "USD" || got.DefaultRate.String() != "60.50" {
		t.Errorf("client = %+v, want it unchanged in USD at 60.50", got)
	}
	if got := mustResolveProject(t, svc, "site", 0); got.Rate.String() != "80.25" {
		t.Errorf("project rate = %s, want it unchanged at 80.25", got.Rate)
	}
}

func TestCheckUpdateClientFailsAsUpdateClientWould(t *testing.T) {
	svc := newService(t)
	mustCreateClient(t, svc, service.NewClient{Name: "Globex", Currency: "USD"})
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})

	_, err := svc.CheckUpdateClient(context.Background(), acme.ID, service.ClientChanges{Name: ptr("globex")})

	if !errors.Is(err, service.ErrDuplicateName) {
		t.Errorf("err = %v, want ErrDuplicateName", err)
	}
	if got := mustResolveClient(t, svc, "acme"); got.Name != "Acme" {
		t.Errorf("name = %q, want it unchanged", got.Name)
	}
}

func TestHasArchivedClientsOnlyOnceOneIsArchived(t *testing.T) {
	ctx := context.Background()
	svc := newService(t)

	assertHasArchived := func(when string, want bool) {
		t.Helper()
		got, err := svc.HasArchivedClients(ctx)
		if err != nil {
			t.Fatalf("HasArchivedClients: %v", err)
		}
		if got != want {
			t.Errorf("HasArchivedClients %s = %v, want %v", when, got, want)
		}
	}

	assertHasArchived("with no Clients", false)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	assertHasArchived("with only an active Client", false)
	mustArchiveClient(t, svc, acme.ID)
	assertHasArchived("with an archived Client", true)
	mustRestoreClient(t, svc, acme.ID)
	assertHasArchived("once it is restored", false)
}

func TestCreateClientTakesCreationTimeFromTheClock(t *testing.T) {
	fixed := time.Date(2026, 3, 14, 9, 26, 53, 0, time.UTC)
	svc := newService(t, service.WithClock(func() time.Time { return fixed }))

	created := mustCreateClient(t, svc, service.NewClient{Name: "Acme Corp", Currency: "USD"})

	if !created.CreatedAt.Equal(fixed) {
		t.Errorf("CreatedAt = %v, want %v", created.CreatedAt, fixed)
	}
	got, err := svc.ResolveClient(context.Background(), "acme-corp")
	if err != nil {
		t.Fatalf("ResolveClient: %v", err)
	}
	if !got.CreatedAt.Equal(fixed) {
		t.Errorf("stored CreatedAt = %v, want %v", got.CreatedAt, fixed)
	}
}
