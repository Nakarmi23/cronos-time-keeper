package service

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Project is a named body of work that time is tracked against.
type Project struct {
	ID         int64
	Name       string
	Slug       string
	Client     *Client // nil for a Personal Project
	Currency   string  // the Client's for a Client Project, its own for a Personal one
	Rate       *Money  // nil when the Project has no Rate of its own
	Billable   bool
	ArchivedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Personal reports whether the Project belongs to no Client.
func (p Project) Personal() bool { return p.Client == nil }

// Archived reports whether the Project is archived.
func (p Project) Archived() bool { return p.ArchivedAt != nil }

// EffectiveRate is the Rate new time on the Project is charged at: its own
// Rate, else its Client's Default Rate. It is nil when neither is set, and
// the Project is not billable yet.
func (p Project) EffectiveRate() *Money {
	if p.Rate == nil && p.Client != nil {
		return p.Client.DefaultRate
	}
	return p.Rate
}

// NewProject is the input for CreateProject. Text fields are taken as typed
// by the user, as in NewClient. A Client Project uses its Client's Currency,
// so Currency is only given for a Personal Project.
type NewProject struct {
	Name     string
	Slug     string
	ClientID int64 // 0 for a Personal Project
	Currency string
	Rate     string
	Billable *bool // nil for the default: true with a Client, false without
}

// CreateProject adds a Project. Names are unique ignoring case within the
// Project's Client, and Personal Projects form their own group. Slugs are
// unique across all Projects and are generated and suffixed as for Clients.
func (s *Service) CreateProject(ctx context.Context, in NewProject) (Project, error) {
	p := Project{Name: strings.TrimSpace(in.Name)}
	if p.Name == "" {
		return Project{}, fmt.Errorf("%w: a project needs a name", ErrInvalidName)
	}

	if in.ClientID != 0 {
		if strings.TrimSpace(in.Currency) != "" {
			return Project{}, fmt.Errorf("%w: a client's project uses the client's currency", ErrInvalidCurrency)
		}
		client, err := clientByID(ctx, s.db, in.ClientID)
		if err != nil {
			return Project{}, err
		}
		p.Client, p.Currency = &client, client.Currency
	} else {
		var err error
		if p.Currency, err = ParseCurrency(in.Currency); err != nil {
			return Project{}, err
		}
	}
	if strings.TrimSpace(in.Rate) != "" {
		rate, err := parseRate(in.Rate, p.Currency)
		if err != nil {
			return Project{}, err
		}
		p.Rate = &rate
	}
	p.Billable = !p.Personal()
	if in.Billable != nil {
		p.Billable = *in.Billable
	}

	chosenSlug := strings.ToLower(strings.TrimSpace(in.Slug))
	if chosenSlug != "" {
		if err := validateSlug(chosenSlug); err != nil {
			return Project{}, err
		}
	}

	p.CreatedAt = time.Now().UTC().Truncate(time.Second)
	p.UpdatedAt = p.CreatedAt

	base := chosenSlug
	if base == "" {
		base = generatedSlugBase(p.Name, "project")
	}
	for n := 1; ; n++ {
		p.Slug = base
		if n > 1 {
			p.Slug = base + "-" + strconv.Itoa(n)
		}
		var err error
		p.ID, err = s.insertProject(ctx, p)
		switch {
		case err == nil:
			return p, nil
		case isUniqueViolation(err, "projects_name_key"):
			return Project{}, fmt.Errorf("%w by another project %s: %q", ErrDuplicateName, p.group(), p.Name)
		case isUniqueViolation(err, "projects.slug") && chosenSlug == "":
			continue
		case isUniqueViolation(err, "projects.slug"):
			return Project{}, fmt.Errorf("%w by another project: %q", ErrDuplicateSlug, p.Slug)
		default:
			return Project{}, fmt.Errorf("create project: %w", err)
		}
	}
}

func (s *Service) insertProject(ctx context.Context, p Project) (int64, error) {
	var clientID sql.NullInt64
	var currency sql.NullString
	if p.Personal() {
		currency = sql.NullString{String: p.Currency, Valid: true}
	} else {
		clientID = sql.NullInt64{Int64: p.Client.ID, Valid: true}
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO projects (name, name_key, slug, client_id, currency, rate, billable, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Name, nameKey(p.Name), p.Slug, clientID, currency, nullableRate(p.Rate), p.Billable,
		formatTime(p.CreatedAt), formatTime(p.UpdatedAt))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// group names the set of Projects whose names must differ from this one's.
func (p Project) group() string {
	if p.Personal() {
		return "among Personal Projects"
	}
	return fmt.Sprintf("of client %q", p.Client.Name)
}

// ResolveProject finds the one Project a reference names, as ResolveClient
// does for Clients: an ID if the reference is all digits, otherwise a Slug or
// a name, ignoring case. A non-zero clientID qualifies the reference, so only
// that Client's Projects match. A reference that matches several Projects,
// such as a name used under two Clients, fails with an
// *AmbiguousProjectError.
func (s *Service) ResolveProject(ctx context.Context, ref string, clientID int64) (Project, error) {
	ref = strings.TrimSpace(ref)

	query, args := `SELECT `+projectColumns+` FROM projects WHERE `, []any{}
	if allDigits(ref) {
		query, args = query+`id = ?`, append(args, ref)
	} else {
		query, args = query+`(slug = ? OR name_key = ?)`, append(args, strings.ToLower(ref), nameKey(ref))
	}
	if clientID != 0 {
		query, args = query+` AND client_id = ?`, append(args, clientID)
	}
	rows, err := s.db.QueryContext(ctx, query+` ORDER BY id`, args...)
	if err != nil {
		return Project{}, fmt.Errorf("resolve project: %w", err)
	}
	matches, err := s.scanProjects(ctx, rows)
	if err != nil {
		return Project{}, fmt.Errorf("resolve project: %w", err)
	}

	switch len(matches) {
	case 0:
		return Project{}, fmt.Errorf("%w: no project matches %q", ErrNotFound, ref)
	case 1:
		return matches[0], nil
	default:
		return Project{}, &AmbiguousProjectError{Ref: ref, Candidates: matches}
	}
}

// ProjectFilter narrows ListProjects.
type ProjectFilter struct {
	ClientID int64 // only this Client's Projects; 0 for all, Personal included
}

// ListProjects returns the active (not archived) Projects that pass the
// filter, grouped by Client name with Personal Projects last, each group
// sorted by name, ignoring case.
func (s *Service) ListProjects(ctx context.Context, f ProjectFilter) ([]Project, error) {
	query, args := `SELECT `+prefixed("p.", projectColumns)+` FROM projects p
		LEFT JOIN clients c ON c.id = p.client_id
		WHERE p.archived_at IS NULL`, []any{}
	if f.ClientID != 0 {
		query, args = query+` AND p.client_id = ?`, append(args, f.ClientID)
	}
	rows, err := s.db.QueryContext(ctx, query+` ORDER BY c.name_key IS NULL, c.name_key, p.name_key, p.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	projects, err := s.scanProjects(ctx, rows)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return projects, nil
}

const projectColumns = `id, name, slug, client_id, currency, rate, billable, archived_at, created_at, updated_at`

// prefixed qualifies each of a comma-separated list of columns with prefix,
// e.g. "p.".
func prefixed(prefix, columns string) string {
	return prefix + strings.ReplaceAll(columns, ", ", ", "+prefix)
}

// scanProjects reads Project rows and loads the Client of each Client
// Project, from which it takes its Currency.
func (s *Service) scanProjects(ctx context.Context, rows *sql.Rows) ([]Project, error) {
	type row struct {
		p        Project
		clientID sql.NullInt64
		currency sql.NullString
		rate     sql.NullInt64
	}
	var scanned []row
	err := func() error {
		defer rows.Close()
		for rows.Next() {
			var (
				r                row
				archived         sql.NullString
				created, updated string
			)
			if err := rows.Scan(&r.p.ID, &r.p.Name, &r.p.Slug, &r.clientID, &r.currency, &r.rate,
				&r.p.Billable, &archived, &created, &updated); err != nil {
				return err
			}
			if archived.Valid {
				t, err := parseTime(archived.String)
				if err != nil {
					return err
				}
				r.p.ArchivedAt = &t
			}
			var err error
			if r.p.CreatedAt, err = parseTime(created); err != nil {
				return err
			}
			if r.p.UpdatedAt, err = parseTime(updated); err != nil {
				return err
			}
			scanned = append(scanned, r)
		}
		return rows.Err()
	}()
	if err != nil {
		return nil, err
	}

	clients := map[int64]Client{}
	projects := make([]Project, 0, len(scanned))
	for _, r := range scanned {
		p := r.p
		if r.clientID.Valid {
			client, ok := clients[r.clientID.Int64]
			if !ok {
				var err error
				if client, err = clientByID(ctx, s.db, r.clientID.Int64); err != nil {
					return nil, err
				}
				clients[client.ID] = client
			}
			p.Client, p.Currency = &client, client.Currency
		} else {
			p.Currency = r.currency.String
		}
		if r.rate.Valid {
			p.Rate = &Money{Minor: r.rate.Int64, Currency: p.Currency}
		}
		projects = append(projects, p)
	}
	return projects, nil
}
