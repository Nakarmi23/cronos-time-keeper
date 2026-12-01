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

	c.CreatedAt = s.timestamp()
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
	res, err := s.exec(ctx, `
		INSERT INTO clients (name, name_key, slug, currency, default_rate, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Name, nameKey(c.Name), c.Slug, c.Currency, nullableRate(c.DefaultRate), c.Notes,
		formatTime(c.CreatedAt), formatTime(c.UpdatedAt))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ClientChanges is the input for UpdateClient. A nil field is left as it is;
// the others are taken as typed by the user, as in NewClient, except that an
// empty Slug is rejected rather than generated and an empty DefaultRate
// clears it.
type ClientChanges struct {
	Name        *string
	Slug        *string
	Currency    *string
	DefaultRate *string
	Notes       *string
}

// UpdateClient changes the Client with the given ID, under the same name and
// Slug rules as CreateClient. Renaming keeps the Slug, and a changed Slug
// replaces the old one, which stops resolving. A Currency change keeps the
// Default Rate's number, rounding it if the new Currency has fewer decimal
// places, and warns about it, unless the same change sets or clears the
// Default Rate. The Rates of the Client's Projects keep their numbers the
// same way, each with a warning.
func (s *Service) UpdateClient(ctx context.Context, id int64, ch ClientChanges) (Client, []Warning, error) {
	return s.updateClient(ctx, id, ch, true)
}

// CheckUpdateClient is what UpdateClient would warn about, or the error it
// would fail with, without changing anything, so a change can be confirmed
// before it is made.
func (s *Service) CheckUpdateClient(ctx context.Context, id int64, ch ClientChanges) ([]Warning, error) {
	_, warnings, err := s.updateClient(ctx, id, ch, false)
	return warnings, err
}

// updateClient is UpdateClient, which only keeps the change if commit is
// set; otherwise it is rolled back.
func (s *Service) updateClient(ctx context.Context, id int64, ch ClientChanges, commit bool) (Client, []Warning, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Client{}, nil, fmt.Errorf("update client: %w", err)
	}
	defer tx.Rollback()

	c, err := clientByID(ctx, tx, id)
	if err != nil {
		return Client{}, nil, err
	}

	if ch.Name != nil {
		if c.Name = strings.TrimSpace(*ch.Name); c.Name == "" {
			return Client{}, nil, fmt.Errorf("%w: a client needs a name", ErrInvalidName)
		}
	}
	if ch.Slug != nil {
		c.Slug = strings.ToLower(strings.TrimSpace(*ch.Slug))
		if err := validateSlug(c.Slug); err != nil {
			return Client{}, nil, err
		}
	}
	if ch.Notes != nil {
		c.Notes = strings.TrimSpace(*ch.Notes)
	}

	var warnings []Warning
	oldCurrency := c.Currency
	if ch.Currency != nil {
		cur, err := ParseCurrency(*ch.Currency)
		if err != nil {
			return Client{}, nil, err
		}
		if cur != c.Currency && c.DefaultRate != nil && ch.DefaultRate == nil {
			rate, w := keepRateNumber("Default Rate", *c.DefaultRate, cur)
			warnings = append(warnings, w)
			c.DefaultRate = &rate
		}
		c.Currency = cur
	}
	if ch.DefaultRate != nil {
		c.DefaultRate = nil
		if strings.TrimSpace(*ch.DefaultRate) != "" {
			rate, err := parseRate(*ch.DefaultRate, c.Currency)
			if err != nil {
				return Client{}, nil, err
			}
			c.DefaultRate = &rate
		}
	}
	c.UpdatedAt = s.timestamp()

	_, err = tx.ExecContext(ctx, `
		UPDATE clients SET name = ?, name_key = ?, slug = ?, currency = ?, default_rate = ?, notes = ?, updated_at = ?
		WHERE id = ?`,
		c.Name, nameKey(c.Name), c.Slug, c.Currency, nullableRate(c.DefaultRate), c.Notes, formatTime(c.UpdatedAt), c.ID)
	switch {
	case isUniqueViolation(err, "clients.name_key"):
		return Client{}, nil, fmt.Errorf("%w by another client: %q", ErrDuplicateName, c.Name)
	case isUniqueViolation(err, "clients.slug"):
		return Client{}, nil, fmt.Errorf("%w by another client: %q", ErrDuplicateSlug, c.Slug)
	case err != nil:
		return Client{}, nil, fmt.Errorf("update client: %w", err)
	}
	if c.Currency != oldCurrency {
		projectWarnings, err := keepProjectRateNumbers(ctx, tx, c.ID, oldCurrency, c.Currency)
		if err != nil {
			return Client{}, nil, fmt.Errorf("update client: %w", err)
		}
		warnings = append(warnings, projectWarnings...)
	}
	if !commit {
		return c, warnings, nil
	}
	if err := s.commit(ctx, tx); err != nil {
		return Client{}, nil, fmt.Errorf("update client: %w", err)
	}
	return c, warnings, nil
}

// keepProjectRateNumbers moves the Rates of a Client's Projects from one
// Currency to another after the Client's Currency changes, keeping each
// number as keepRateNumber does and warning about each.
func keepProjectRateNumbers(ctx context.Context, tx *sql.Tx, clientID int64, from, to string) ([]Warning, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, name, rate FROM projects
		WHERE ifnull(client_id, 0) = ? AND rate IS NOT NULL ORDER BY name_key, id`, clientID)
	if err != nil {
		return nil, err
	}
	type projectRate struct {
		id   int64
		name string
		rate Money
	}
	var rates []projectRate
	err = func() error {
		defer rows.Close()
		for rows.Next() {
			r := projectRate{rate: Money{Currency: from}}
			if err := rows.Scan(&r.id, &r.name, &r.rate.Minor); err != nil {
				return err
			}
			rates = append(rates, r)
		}
		return rows.Err()
	}()
	if err != nil {
		return nil, err
	}

	var warnings []Warning
	for _, r := range rates {
		rate, w := keepRateNumber(fmt.Sprintf("Project %q Rate", r.name), r.rate, to)
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET rate = ? WHERE id = ?`, rate.Minor, r.id); err != nil {
			return nil, err
		}
		warnings = append(warnings, w)
	}
	return warnings, nil
}

// keepRateNumber is what a Currency change does to a rate: it keeps the
// number, rounded if cur has fewer decimal places, and warns that the rate
// now means something different. what names the rate in the warning.
func keepRateNumber(what string, rate Money, cur string) (Money, Warning) {
	kept, rounded := rate.withCurrency(cur)
	msg := fmt.Sprintf("Currency changed from %s to %s: %s %s %s is now %s %s",
		rate.Currency, cur, what, rate, rate.Currency, kept, cur)
	if rounded {
		msg += fmt.Sprintf(" (rounded, as %s has fewer decimal places)", cur)
	}
	return kept, Warning{Message: msg + "; check it is still right"}
}

// nullableRate is how an optional rate is stored: NULL when there is none.
func nullableRate(rate *Money) sql.NullInt64 {
	if rate == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: rate.Minor, Valid: true}
}

// queryer is what read helpers need, so they work inside or outside a
// transaction.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func clientByID(ctx context.Context, q queryer, id int64) (Client, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+clientColumns+` FROM clients WHERE id = ?`, id)
	if err != nil {
		return Client{}, fmt.Errorf("find client: %w", err)
	}
	matches, err := scanClients(rows)
	if err != nil {
		return Client{}, fmt.Errorf("find client: %w", err)
	}
	if len(matches) == 0 {
		return Client{}, fmt.Errorf("%w: no client has id %d", ErrNotFound, id)
	}
	return matches[0], nil
}

// activeClientByID is clientByID for a Client that Projects are joining,
// which must not be archived.
func activeClientByID(ctx context.Context, q queryer, id int64) (Client, error) {
	c, err := clientByID(ctx, q, id)
	if err == nil && c.Archived() {
		return Client{}, fmt.Errorf("%w: client %q takes no projects; restore it first", ErrArchived, c.Name)
	}
	return c, err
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

// ClientFilter narrows ListClients.
type ClientFilter struct {
	IncludeArchived bool // archived Clients too, not only active ones
}

// ListClients returns the Clients that pass the filter sorted by name,
// ignoring case: active ones only, unless it includes archived ones.
func (s *Service) ListClients(ctx context.Context, f ClientFilter) ([]Client, error) {
	query := `SELECT ` + clientColumns + ` FROM clients`
	if !f.IncludeArchived {
		query += ` WHERE archived_at IS NULL`
	}
	rows, err := s.db.QueryContext(ctx, query+` ORDER BY name_key, id`)
	if err != nil {
		return nil, fmt.Errorf("list clients: %w", err)
	}
	clients, err := scanClients(rows)
	if err != nil {
		return nil, fmt.Errorf("list clients: %w", err)
	}
	return clients, nil
}

// HasArchivedClients reports whether any Client is archived, reading at
// most one row.
func (s *Service) HasArchivedClients(ctx context.Context) (bool, error) {
	var has bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM clients WHERE archived_at IS NOT NULL)`).Scan(&has); err != nil {
		return false, fmt.Errorf("check archived clients: %w", err)
	}
	return has, nil
}

const clientColumns = `id, name, slug, currency, default_rate, notes, archived_at, created_at, updated_at`

func scanClients(rows *sql.Rows) ([]Client, error) {
	defer rows.Close()
	var clients []Client
	for rows.Next() {
		var f clientFields
		if err := rows.Scan(f.dest()...); err != nil {
			return nil, err
		}
		c, err := f.client()
		if err != nil {
			return nil, err
		}
		clients = append(clients, *c)
	}
	return clients, rows.Err()
}

// clientFields are what clientColumns scan into. Each may be NULL, as they
// all are for a Personal Project read with its Client.
type clientFields struct {
	id                          sql.NullInt64
	name, slug, currency, notes sql.NullString
	rate                        sql.NullInt64
	archived, created, updated  sql.NullString
}

func (f *clientFields) dest() []any {
	return []any{&f.id, &f.name, &f.slug, &f.currency, &f.rate, &f.notes, &f.archived, &f.created, &f.updated}
}

// client is the Client the fields hold, or nil when they are NULL.
func (f clientFields) client() (*Client, error) {
	if !f.id.Valid {
		return nil, nil
	}
	c := Client{ID: f.id.Int64, Name: f.name.String, Slug: f.slug.String, Currency: f.currency.String, Notes: f.notes.String}
	if f.rate.Valid {
		c.DefaultRate = &Money{Minor: f.rate.Int64, Currency: c.Currency}
	}
	if f.archived.Valid {
		t, err := parseTime(f.archived.String)
		if err != nil {
			return nil, err
		}
		c.ArchivedAt = &t
	}
	var err error
	if c.CreatedAt, err = parseTime(f.created.String); err != nil {
		return nil, err
	}
	if c.UpdatedAt, err = parseTime(f.updated.String); err != nil {
		return nil, err
	}
	return &c, nil
}

// nameKey is the form names are compared in for uniqueness: case-folded, so
// "Acme" and "ACME" (and "Ölwerk" and "ölwerk") collide.
func nameKey(name string) string {
	return cases.Fold().String(name)
}

// SuggestClientSlug is the Slug CreateClient would generate for a Client
// named name, or "" for a blank name, so a form can pre-fill it. Another
// Client may already hold it, in which case CreateClient adds a suffix.
func SuggestClientSlug(name string) string {
	if strings.TrimSpace(name) == "" {
		return ""
	}
	return generatedSlugBase(name, "client")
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

// ArchiveClient archives the Client with the given ID together with its
// active Projects, which are marked as archived with it. It returns the
// Client and how many Projects were archived with it. Archiving an archived
// Client changes nothing. A Timer running on one of its Projects keeps
// running, with a warning.
func (s *Service) ArchiveClient(ctx context.Context, id int64) (Client, int, []Warning, error) {
	c, n, err := s.archiveClient(ctx, id)
	if err != nil || n == 0 {
		return c, n, nil, err
	}
	warnings, err := s.timerKeepsRunning(ctx, `p.client_id = ? AND p.archived_with_client = 1`, c.ID)
	if err != nil {
		return Client{}, 0, nil, fmt.Errorf("archive client: %w", err)
	}
	return c, n, warnings, nil
}

func (s *Service) archiveClient(ctx context.Context, id int64) (Client, int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Client{}, 0, fmt.Errorf("archive client: %w", err)
	}
	defer tx.Rollback()

	c, err := clientByID(ctx, tx, id)
	if err != nil || c.Archived() {
		return c, 0, err
	}
	now := s.timestamp()
	c.ArchivedAt, c.UpdatedAt = &now, now

	if _, err := tx.ExecContext(ctx, `UPDATE clients SET archived_at = ?, updated_at = ? WHERE id = ?`,
		formatTime(now), formatTime(now), c.ID); err != nil {
		return Client{}, 0, fmt.Errorf("archive client: %w", err)
	}
	n, err := execCount(ctx, tx, `UPDATE projects SET archived_at = ?, archived_with_client = 1, updated_at = ?
		WHERE ifnull(client_id, 0) = ? AND archived_at IS NULL`, formatTime(now), formatTime(now), c.ID)
	if err != nil {
		return Client{}, 0, fmt.Errorf("archive client: %w", err)
	}
	if err := s.commit(ctx, tx); err != nil {
		return Client{}, 0, fmt.Errorf("archive client: %w", err)
	}
	return c, n, nil
}

// RestoreClient restores the archived Client with the given ID and the
// Projects archived with it. Projects archived on their own stay archived.
// It returns the Client and how many Projects were restored with it.
// Restoring an active Client changes nothing.
func (s *Service) RestoreClient(ctx context.Context, id int64) (Client, int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Client{}, 0, fmt.Errorf("restore client: %w", err)
	}
	defer tx.Rollback()

	c, err := clientByID(ctx, tx, id)
	if err != nil || !c.Archived() {
		return c, 0, err
	}
	now := s.timestamp()
	c.ArchivedAt, c.UpdatedAt = nil, now

	if _, err := tx.ExecContext(ctx, `UPDATE clients SET archived_at = NULL, updated_at = ? WHERE id = ?`,
		formatTime(now), c.ID); err != nil {
		return Client{}, 0, fmt.Errorf("restore client: %w", err)
	}
	n, err := execCount(ctx, tx, `UPDATE projects SET archived_at = NULL, archived_with_client = 0, updated_at = ?
		WHERE ifnull(client_id, 0) = ? AND archived_with_client = 1`, formatTime(now), c.ID)
	if err != nil {
		return Client{}, 0, fmt.Errorf("restore client: %w", err)
	}
	if err := s.commit(ctx, tx); err != nil {
		return Client{}, 0, fmt.Errorf("restore client: %w", err)
	}
	return c, n, nil
}

// DeleteClient permanently removes the Client with the given ID, active or
// archived, freeing its name and Slug. A Client with any Projects, active
// or archived, cannot be deleted; delete or move them first, or archive the
// Client instead. Time is only tracked against Projects, so a Client
// without any has no tracked time either.
func (s *Service) DeleteClient(ctx context.Context, id int64) (Client, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Client{}, fmt.Errorf("delete client: %w", err)
	}
	defer tx.Rollback()

	c, err := clientByID(ctx, tx, id)
	if err != nil {
		return Client{}, err
	}
	var projects int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM projects WHERE ifnull(client_id, 0) = ?`, c.ID).Scan(&projects); err != nil {
		return Client{}, fmt.Errorf("delete client: %w", err)
	}
	if projects > 0 {
		return Client{}, fmt.Errorf("%w: client %q has %s, active or archived; delete or move them first, or archive the client",
			ErrInUse, c.Name, plural(projects, "project"))
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM clients WHERE id = ?`, c.ID); err != nil {
		return Client{}, fmt.Errorf("delete client: %w", err)
	}
	if err := s.commit(ctx, tx); err != nil {
		return Client{}, fmt.Errorf("delete client: %w", err)
	}
	return c, nil
}

// plural is n followed by noun, made plural unless n is 1.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
