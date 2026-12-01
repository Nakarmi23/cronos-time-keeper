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
	// ArchivedWithClient is set on a Project archived because its Client
	// was, so restoring the Client brings it back.
	ArchivedWithClient bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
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
// An archived Client takes no new Projects.
func (s *Service) CreateProject(ctx context.Context, in NewProject) (Project, error) {
	p := Project{Name: strings.TrimSpace(in.Name)}
	if p.Name == "" {
		return Project{}, fmt.Errorf("%w: a project needs a name", ErrInvalidName)
	}

	if in.ClientID != 0 {
		if strings.TrimSpace(in.Currency) != "" {
			return Project{}, fmt.Errorf("%w: a client's project uses the client's currency", ErrInvalidCurrency)
		}
		client, err := activeClientByID(ctx, s.db, in.ClientID)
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

	p.CreatedAt = s.timestamp()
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

// SuggestProjectSlug is the Slug CreateProject would generate for a Project
// named name, or "" for a blank name, so a form can pre-fill it. Another
// Project may already hold it, in which case CreateProject adds a suffix.
func SuggestProjectSlug(name string) string {
	if strings.TrimSpace(name) == "" {
		return ""
	}
	return generatedSlugBase(name, "project")
}

func (s *Service) insertProject(ctx context.Context, p Project) (int64, error) {
	clientID, currency := p.ownerColumns()
	res, err := s.exec(ctx, `
		INSERT INTO projects (name, name_key, slug, client_id, currency, rate, billable, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Name, nameKey(p.Name), p.Slug, clientID, currency, nullableRate(p.Rate), p.Billable,
		formatTime(p.CreatedAt), formatTime(p.UpdatedAt))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ownerColumns is how a Project's owner is stored: a client_id for a Client
// Project, or a currency of its own for a Personal one.
func (p Project) ownerColumns() (clientID sql.NullInt64, currency sql.NullString) {
	if p.Personal() {
		return sql.NullInt64{}, sql.NullString{String: p.Currency, Valid: true}
	}
	return sql.NullInt64{Int64: p.Client.ID, Valid: true}, sql.NullString{}
}

// clientID is the ID of the Project's Client, or 0 for a Personal Project.
func (p Project) clientID() int64 {
	if p.Personal() {
		return 0
	}
	return p.Client.ID
}

// group names the set of Projects whose names must differ from this one's.
func (p Project) group() string {
	if p.Personal() {
		return "among Personal Projects"
	}
	return fmt.Sprintf("of client %q", p.Client.Name)
}

// ProjectChanges is the input for UpdateProject. A nil field is left as it
// is; the others are taken as typed by the user, as in NewProject, except
// that an empty Slug is rejected rather than generated and an empty Rate
// clears it.
type ProjectChanges struct {
	Name     *string
	Slug     *string
	ClientID *int64  // the Client to move the Project to; 0 makes it Personal
	Currency *string // only for a Project that is Personal after the change
	Rate     *string
	Billable *bool
}

// UpdateProject changes the Project with the given ID, under the same name
// and Slug rules as CreateProject, applied in the group it ends up in.
// Renaming keeps the Slug, and a changed Slug replaces the old one, which
// stops resolving.
//
// Moving the Project to another Client, or to or from Personal, may change
// its Currency: it takes the new Client's, and a Project made Personal keeps
// its old Client's unless a Currency is given. Whenever the Currency
// changes, the Project's own Rate is cleared with a warning, so 80 USD never
// silently becomes 80 EUR, unless the same change sets a new Rate.
//
// A Project cannot move onto an archived Client. An archived Project that
// moves counts as archived on its own from then on, so restoring its old
// Client leaves it archived.
func (s *Service) UpdateProject(ctx context.Context, id int64, ch ProjectChanges) (Project, []Warning, error) {
	return s.updateProject(ctx, id, ch, true)
}

// CheckUpdateProject is what UpdateProject would warn about, or the error
// it would fail with, without changing anything, as CheckUpdateClient is
// for Clients.
func (s *Service) CheckUpdateProject(ctx context.Context, id int64, ch ProjectChanges) ([]Warning, error) {
	_, warnings, err := s.updateProject(ctx, id, ch, false)
	return warnings, err
}

// updateProject is UpdateProject, which only keeps the change if commit is
// set; otherwise it is rolled back.
func (s *Service) updateProject(ctx context.Context, id int64, ch ProjectChanges, commit bool) (Project, []Warning, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, nil, fmt.Errorf("update project: %w", err)
	}
	defer tx.Rollback()

	p, err := projectByID(ctx, tx, id)
	if err != nil {
		return Project{}, nil, err
	}

	if ch.Name != nil {
		if p.Name = strings.TrimSpace(*ch.Name); p.Name == "" {
			return Project{}, nil, fmt.Errorf("%w: a project needs a name", ErrInvalidName)
		}
	}
	if ch.Slug != nil {
		p.Slug = strings.ToLower(strings.TrimSpace(*ch.Slug))
		if err := validateSlug(p.Slug); err != nil {
			return Project{}, nil, err
		}
	}
	oldCurrency, oldClientID := p.Currency, p.clientID()
	if ch.ClientID != nil && *ch.ClientID != oldClientID {
		p.Client, p.ArchivedWithClient = nil, false
		if *ch.ClientID != 0 {
			client, err := activeClientByID(ctx, tx, *ch.ClientID)
			if err != nil {
				return Project{}, nil, err
			}
			p.Client, p.Currency = &client, client.Currency
		}
	}
	if ch.Currency != nil {
		if !p.Personal() {
			return Project{}, nil, fmt.Errorf("%w: a client's project uses the client's currency", ErrInvalidCurrency)
		}
		if p.Currency, err = ParseCurrency(*ch.Currency); err != nil {
			return Project{}, nil, err
		}
	}

	var warnings []Warning
	if p.Currency != oldCurrency && p.Rate != nil && ch.Rate == nil {
		warnings = append(warnings, Warning{Message: fmt.Sprintf(
			"Currency changed from %s to %s: Rate %s %s was cleared, as its number would now mean %s; set a new Rate",
			oldCurrency, p.Currency, p.Rate, oldCurrency, p.Currency)})
		p.Rate = nil
	}
	if ch.Rate != nil {
		p.Rate = nil
		if strings.TrimSpace(*ch.Rate) != "" {
			rate, err := parseRate(*ch.Rate, p.Currency)
			if err != nil {
				return Project{}, nil, err
			}
			p.Rate = &rate
		}
	}
	if ch.Billable != nil {
		p.Billable = *ch.Billable
	}
	p.UpdatedAt = s.timestamp()

	clientID, currency := p.ownerColumns()
	_, err = tx.ExecContext(ctx, `
		UPDATE projects SET name = ?, name_key = ?, slug = ?, client_id = ?, currency = ?, rate = ?, billable = ?,
			archived_with_client = ?, updated_at = ?
		WHERE id = ?`,
		p.Name, nameKey(p.Name), p.Slug, clientID, currency, nullableRate(p.Rate), p.Billable,
		p.ArchivedWithClient, formatTime(p.UpdatedAt), p.ID)
	switch {
	case isUniqueViolation(err, "projects_name_key"):
		return Project{}, nil, fmt.Errorf("%w by another project %s: %q", ErrDuplicateName, p.group(), p.Name)
	case isUniqueViolation(err, "projects.slug"):
		return Project{}, nil, fmt.Errorf("%w by another project: %q", ErrDuplicateSlug, p.Slug)
	case err != nil:
		return Project{}, nil, fmt.Errorf("update project: %w", err)
	}
	if !commit {
		return p, warnings, nil
	}
	if err := s.commit(ctx, tx); err != nil {
		return Project{}, nil, fmt.Errorf("update project: %w", err)
	}
	return p, warnings, nil
}

func projectByID(ctx context.Context, q queryer, id int64) (Project, error) {
	rows, err := q.QueryContext(ctx, projectSelect+` WHERE p.id = ?`, id)
	if err != nil {
		return Project{}, fmt.Errorf("find project: %w", err)
	}
	matches, err := scanProjects(rows)
	if err != nil {
		return Project{}, fmt.Errorf("find project: %w", err)
	}
	if len(matches) == 0 {
		return Project{}, fmt.Errorf("%w: no project has id %d", ErrNotFound, id)
	}
	return matches[0], nil
}

// ResolveProject finds the one Project a reference names, as ResolveClient
// does for Clients: an ID if the reference is all digits, otherwise a Slug or
// a name, ignoring case. A non-zero clientID qualifies the reference, so only
// that Client's Projects match. A reference that matches several Projects,
// such as a name used under two Clients, fails with an
// *AmbiguousProjectError.
func (s *Service) ResolveProject(ctx context.Context, ref string, clientID int64) (Project, error) {
	ref = strings.TrimSpace(ref)

	query, args := projectSelect+` WHERE `, []any{}
	if allDigits(ref) {
		query, args = query+`p.id = ?`, append(args, ref)
	} else {
		query, args = query+`(p.slug = ? OR p.name_key = ?)`, append(args, strings.ToLower(ref), nameKey(ref))
	}
	if clientID != 0 {
		query, args = query+` AND ifnull(p.client_id, 0) = ?`, append(args, clientID)
	}
	rows, err := s.db.QueryContext(ctx, query+` ORDER BY p.id`, args...)
	if err != nil {
		return Project{}, fmt.Errorf("resolve project: %w", err)
	}
	matches, err := scanProjects(rows)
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
	ClientID        int64 // only this Client's Projects; 0 for all, Personal included
	IncludeArchived bool  // archived Projects too, not only active ones
}

// ListProjects returns the Projects that pass the filter, active ones only
// unless it includes archived ones, grouped by Client name with Personal
// Projects last, each group sorted by name, ignoring case.
func (s *Service) ListProjects(ctx context.Context, f ProjectFilter) ([]Project, error) {
	var where []string
	var args []any
	if !f.IncludeArchived {
		where = append(where, `p.archived_at IS NULL`)
	}
	if f.ClientID != 0 {
		where, args = append(where, `ifnull(p.client_id, 0) = ?`), append(args, f.ClientID)
	}
	query := projectSelect
	if len(where) > 0 {
		query += ` WHERE ` + strings.Join(where, ` AND `)
	}
	rows, err := s.db.QueryContext(ctx, query+` ORDER BY c.name_key IS NULL, c.name_key, p.name_key, p.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	projects, err := scanProjects(rows)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return projects, nil
}

// HasArchivedProjects reports whether any Project is archived, Personal
// ones and ones archived with their Client included, reading at most one
// row.
func (s *Service) HasArchivedProjects(ctx context.Context) (bool, error) {
	var has bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM projects WHERE archived_at IS NOT NULL)`).Scan(&has); err != nil {
		return false, fmt.Errorf("check archived projects: %w", err)
	}
	return has, nil
}

// ClientProjectsPreview is a few of a Client's Projects, as a glimpse of
// them, and how many it has.
type ClientProjectsPreview struct {
	Projects []ProjectPreview // active ones first, each group by name
	Total    int              // archived ones included
	Archived int
}

// ProjectPreview is a Project as a preview shows it.
type ProjectPreview struct {
	Name     string
	Archived bool
}

// PreviewClientProjects returns up to limit of the Client's Projects, and
// how many it has, if limit is at least 1, in one query that reads only the columns it shows and
// finds the Client's Projects through the projects_name_key index.
func (s *Service) PreviewClientProjects(ctx context.Context, clientID int64, limit int) (ClientProjectsPreview, error) {
	// The counts are taken over every row the WHERE keeps, before LIMIT.
	rows, err := s.db.QueryContext(ctx, `SELECT name, archived_at IS NOT NULL,
			count(*) OVER (), count(archived_at) OVER ()
		FROM projects WHERE ifnull(client_id, 0) = ?
		ORDER BY archived_at IS NOT NULL, name_key, id LIMIT ?`, clientID, limit)
	if err != nil {
		return ClientProjectsPreview{}, fmt.Errorf("preview client projects: %w", err)
	}
	defer rows.Close()
	var preview ClientProjectsPreview
	for rows.Next() {
		var p ProjectPreview
		if err := rows.Scan(&p.Name, &p.Archived, &preview.Total, &preview.Archived); err != nil {
			return ClientProjectsPreview{}, fmt.Errorf("preview client projects: %w", err)
		}
		preview.Projects = append(preview.Projects, p)
	}
	if err := rows.Err(); err != nil {
		return ClientProjectsPreview{}, fmt.Errorf("preview client projects: %w", err)
	}
	return preview, nil
}

const projectColumns = `id, name, slug, client_id, currency, rate, billable, archived_at, archived_with_client, created_at, updated_at`

// prefixed qualifies each of a comma-separated list of columns with prefix,
// e.g. "p.".
func prefixed(prefix, columns string) string {
	return prefix + strings.ReplaceAll(columns, ", ", ", "+prefix)
}

// projectSelect reads Projects as p, each with its Client as c alongside,
// whose columns are all NULL for a Personal Project. Read through it, a
// Project and its Client take one query.
var projectSelect = `SELECT ` + prefixed("p.", projectColumns) + `, ` + prefixed("c.", clientColumns) + `
	FROM projects p LEFT JOIN clients c ON c.id = p.client_id`

// scanProjects reads the rows of projectSelect.
func scanProjects(rows *sql.Rows) ([]Project, error) {
	defer rows.Close()
	var projects []Project
	for rows.Next() {
		var (
			p      projectFields
			joined clientFields
		)
		if err := rows.Scan(append(p.dest(), joined.dest()...)...); err != nil {
			return nil, err
		}
		project, err := p.project(joined)
		if err != nil {
			return nil, err
		}
		projects = append(projects, *project)
	}
	return projects, rows.Err()
}

// projectFields are what projectColumns scan into. Each may be NULL, as
// they all are for an Entry with no Project read with its Project.
type projectFields struct {
	id                 sql.NullInt64
	name, slug         sql.NullString
	clientID           sql.NullInt64
	currency           sql.NullString
	rate               sql.NullInt64
	billable           sql.NullBool
	archived           sql.NullString
	archivedWithClient sql.NullBool
	created, updated   sql.NullString
}

func (f *projectFields) dest() []any {
	return []any{&f.id, &f.name, &f.slug, &f.clientID, &f.currency, &f.rate,
		&f.billable, &f.archived, &f.archivedWithClient, &f.created, &f.updated}
}

// project is the Project the fields hold, with the Client joined holds, or
// nil when they are NULL. A Client Project takes its Client's Currency.
func (f projectFields) project(joined clientFields) (*Project, error) {
	if !f.id.Valid {
		return nil, nil
	}
	p := Project{ID: f.id.Int64, Name: f.name.String, Slug: f.slug.String,
		Billable: f.billable.Bool, ArchivedWithClient: f.archivedWithClient.Bool}
	if f.archived.Valid {
		t, err := parseTime(f.archived.String)
		if err != nil {
			return nil, err
		}
		p.ArchivedAt = &t
	}
	var err error
	if p.CreatedAt, err = parseTime(f.created.String); err != nil {
		return nil, err
	}
	if p.UpdatedAt, err = parseTime(f.updated.String); err != nil {
		return nil, err
	}
	if p.Client, err = joined.client(); err != nil {
		return nil, err
	}
	if p.Client != nil {
		p.Currency = p.Client.Currency
	} else {
		p.Currency = f.currency.String
	}
	if f.rate.Valid {
		p.Rate = &Money{Minor: f.rate.Int64, Currency: p.Currency}
	}
	return &p, nil
}

// ArchiveProject archives the Project with the given ID on its own, so
// restoring its Client later leaves it archived. Archiving an archived
// Project changes nothing. A Timer running on the Project keeps running,
// with a warning.
func (s *Service) ArchiveProject(ctx context.Context, id int64) (Project, []Warning, error) {
	p, err := projectByID(ctx, s.db, id)
	if err != nil || p.Archived() {
		return p, nil, err
	}
	now := s.timestamp()
	p.ArchivedAt, p.UpdatedAt = &now, now

	if _, err := s.exec(ctx, `UPDATE projects SET archived_at = ?, updated_at = ? WHERE id = ?`,
		formatTime(now), formatTime(now), p.ID); err != nil {
		return Project{}, nil, fmt.Errorf("archive project: %w", err)
	}
	warnings, err := s.timerKeepsRunning(ctx, `p.id = ?`, p.ID)
	if err != nil {
		return Project{}, nil, fmt.Errorf("archive project: %w", err)
	}
	return p, warnings, nil
}

// RestoreProject restores the archived Project with the given ID. A Project
// whose Client is archived cannot be restored until the Client is. Restoring
// an active Project changes nothing.
func (s *Service) RestoreProject(ctx context.Context, id int64) (Project, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, fmt.Errorf("restore project: %w", err)
	}
	defer tx.Rollback()

	p, err := projectByID(ctx, tx, id)
	if err != nil || !p.Archived() {
		return p, err
	}
	if p.Client != nil && p.Client.Archived() {
		return Project{}, fmt.Errorf("%w: project %q belongs to archived client %q; restore the client first",
			ErrArchived, p.Name, p.Client.Name)
	}
	now := s.timestamp()
	p.ArchivedAt, p.ArchivedWithClient, p.UpdatedAt = nil, false, now

	if _, err := tx.ExecContext(ctx, `UPDATE projects SET archived_at = NULL, archived_with_client = 0, updated_at = ? WHERE id = ?`,
		formatTime(now), p.ID); err != nil {
		return Project{}, fmt.Errorf("restore project: %w", err)
	}
	if err := s.commit(ctx, tx); err != nil {
		return Project{}, fmt.Errorf("restore project: %w", err)
	}
	return p, nil
}

// execCount runs a statement and returns how many rows it changed.
func execCount(ctx context.Context, tx *sql.Tx, query string, args ...any) (int, error) {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// DeleteProject permanently removes the Project with the given ID, active or
// archived, freeing its name and Slug. A Project that any tracked time
// refers to cannot be deleted; archive it instead.
func (s *Service) DeleteProject(ctx context.Context, id int64) (Project, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Project{}, fmt.Errorf("delete project: %w", err)
	}
	defer tx.Rollback()

	p, err := projectByID(ctx, tx, id)
	if err != nil {
		return Project{}, err
	}
	if err := checkNoTrackedTime(ctx, tx, p); err != nil {
		return Project{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, p.ID); err != nil {
		return Project{}, fmt.Errorf("delete project: %w", err)
	}
	if err := s.commit(ctx, tx); err != nil {
		return Project{}, fmt.Errorf("delete project: %w", err)
	}
	return p, nil
}

// checkNoTrackedTime rejects deleting a Project that tracked time refers to,
// as that time would lose its Project. DeleteClient needs no check of its
// own, as time is only ever tracked against Projects.
func checkNoTrackedTime(ctx context.Context, q queryer, p Project) error {
	rows, err := q.QueryContext(ctx, `SELECT count(*) FROM entries WHERE project_id = ?`, p.ID)
	if err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	defer rows.Close()
	var n int
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return fmt.Errorf("delete project: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	if n > 0 {
		entries := fmt.Sprintf("%d entries", n)
		if n == 1 {
			entries = "1 entry"
		}
		return fmt.Errorf("%w: project %q has %s of tracked time; archive it instead",
			ErrInUse, p.Name, entries)
	}
	return nil
}
