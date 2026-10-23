package service

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/cases"
)

// Client is a person or organisation that work is done for.
type Client struct {
	ID          int64
	Name        string
	Slug        string
	Currency    string
	DefaultRate *Money // nil when the Client has no Default Rate
	Notes       string
	ArchivedAt  *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Archived reports whether the Client is archived.
func (c Client) Archived() bool { return c.ArchivedAt != nil }

// NewClient is the input for CreateClient. Text fields are taken as typed by
// the user: an empty Slug is generated from Name, and an empty DefaultRate
// means none. DefaultRate is a decimal amount in Currency, e.g. "60.50".
type NewClient struct {
	Name        string
	Slug        string
	Currency    string
	DefaultRate string
	Notes       string
}

// CreateClient adds a Client. Names are unique ignoring case and Slugs are
// unique; a generated Slug that collides gets a numeric suffix, while a
// chosen one is rejected.
func (s *Service) CreateClient(ctx context.Context, in NewClient) (Client, error) {
	c := Client{Name: strings.TrimSpace(in.Name), Notes: strings.TrimSpace(in.Notes)}
	if c.Name == "" {
		return Client{}, fmt.Errorf("%w: a client needs a name", ErrInvalidName)
	}

	var err error
	if c.Currency, err = ParseCurrency(in.Currency); err != nil {
		return Client{}, err
	}
	if strings.TrimSpace(in.DefaultRate) != "" {
		rate, err := parseRate(in.DefaultRate, c.Currency)
		if err != nil {
			return Client{}, err
		}
		c.DefaultRate = &rate
	}

	chosenSlug := strings.ToLower(strings.TrimSpace(in.Slug))
	if chosenSlug != "" {
		if err := validateSlug(chosenSlug); err != nil {
			return Client{}, err
		}
	}

	c.CreatedAt = time.Now().UTC().Truncate(time.Second)
	c.UpdatedAt = c.CreatedAt

	base := chosenSlug
	if base == "" {
		base = generatedSlugBase(c.Name, "client")
	}
	for n := 1; ; n++ {
		c.Slug = base
		if n > 1 {
			c.Slug = base + "-" + strconv.Itoa(n)
		}
		c.ID, err = s.insertClient(ctx, c)
		switch {
		case err == nil:
			return c, nil
		case isUniqueViolation(err, "clients.name_key"):
			return Client{}, fmt.Errorf("%w by another client: %q", ErrDuplicateName, c.Name)
		case isUniqueViolation(err, "clients.slug") && chosenSlug == "":
			continue
		case isUniqueViolation(err, "clients.slug"):
			return Client{}, fmt.Errorf("%w by another client: %q", ErrDuplicateSlug, c.Slug)
		default:
			return Client{}, fmt.Errorf("create client: %w", err)
		}
	}
}

func (s *Service) insertClient(ctx context.Context, c Client) (int64, error) {
	var rate sql.NullInt64
	if c.DefaultRate != nil {
		rate = sql.NullInt64{Int64: c.DefaultRate.Minor, Valid: true}
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO clients (name, name_key, slug, currency, default_rate, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Name, nameKey(c.Name), c.Slug, c.Currency, rate, c.Notes,
		formatTime(c.CreatedAt), formatTime(c.UpdatedAt))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ResolveClient finds the one Client a reference names: an ID if the
// reference is all digits (Slugs never are), otherwise a Slug or a name,
// ignoring case. A reference that is one Client's Slug and another's name
// fails with an *AmbiguousError.
func (s *Service) ResolveClient(ctx context.Context, ref string) (Client, error) {
	ref = strings.TrimSpace(ref)

	var rows *sql.Rows
	var err error
	if allDigits(ref) {
		rows, err = s.db.QueryContext(ctx, `SELECT `+clientColumns+` FROM clients WHERE id = ?`, ref)
	} else {
		rows, err = s.db.QueryContext(ctx, `SELECT `+clientColumns+` FROM clients
			WHERE slug = ? OR name_key = ? ORDER BY id`, strings.ToLower(ref), nameKey(ref))
	}
	if err != nil {
		return Client{}, fmt.Errorf("resolve client: %w", err)
	}
	matches, err := scanClients(rows)
	if err != nil {
		return Client{}, fmt.Errorf("resolve client: %w", err)
	}

	switch len(matches) {
	case 0:
		return Client{}, fmt.Errorf("%w: no client matches %q", ErrNotFound, ref)
	case 1:
		return matches[0], nil
	default:
		return Client{}, &AmbiguousError{Ref: ref, Candidates: matches}
	}
}

// ListClients returns the active (not archived) Clients sorted by name,
// ignoring case.
func (s *Service) ListClients(ctx context.Context) ([]Client, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+clientColumns+` FROM clients
		WHERE archived_at IS NULL ORDER BY name_key, id`)
	if err != nil {
		return nil, fmt.Errorf("list clients: %w", err)
	}
	clients, err := scanClients(rows)
	if err != nil {
		return nil, fmt.Errorf("list clients: %w", err)
	}
	return clients, nil
}

const clientColumns = `id, name, slug, currency, default_rate, notes, archived_at, created_at, updated_at`

func scanClients(rows *sql.Rows) ([]Client, error) {
	defer rows.Close()
	var clients []Client
	for rows.Next() {
		var (
			c                Client
			rate             sql.NullInt64
			archived         sql.NullString
			created, updated string
		)
		if err := rows.Scan(&c.ID, &c.Name, &c.Slug, &c.Currency, &rate, &c.Notes, &archived, &created, &updated); err != nil {
			return nil, err
		}
		if rate.Valid {
			c.DefaultRate = &Money{Minor: rate.Int64, Currency: c.Currency}
		}
		if archived.Valid {
			t, err := parseTime(archived.String)
			if err != nil {
				return nil, err
			}
			c.ArchivedAt = &t
		}
		var err error
		if c.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		if c.UpdatedAt, err = parseTime(updated); err != nil {
			return nil, err
		}
		clients = append(clients, c)
	}
	return clients, rows.Err()
}

// nameKey is the form names are compared in for uniqueness: case-folded, so
// "Acme" and "ACME" (and "Ölwerk" and "ölwerk") collide.
func nameKey(name string) string {
	return cases.Fold().String(name)
}

// generatedSlugBase is the slug generated from name, or fallback when the
// name yields no usable slug (no ASCII letters or digits, or only digits).
func generatedSlugBase(name, fallback string) string {
	slug := slugify(name)
	switch {
	case slug == "":
		return fallback
	case allDigits(slug):
		return fallback + "-" + slug
	}
	return slug
}
