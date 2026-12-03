package ui

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/timeinput"
)

// trackData is the Track view's data: the Clients, Projects and Entries
// panes, the two narrowings and Detail's preview of the selected Client's
// Projects. It alone knows what a write invalidates and how a narrowing
// picked in one pane reaches the others. The panes hold read-only copies
// of their narrowing, and Clients of whether anything is narrowed, which
// only trackData writes.
type trackData struct {
	svc *service.Service
	// lookups resolves the Clients and Projects narrowed to, through svc
	// but for tests.
	lookups lookups

	clients  clientsPane
	projects projectsPane
	entries  entriesPane

	// projectsNarrowing is what Projects is narrowed to: a Client or
	// Personal.
	projectsNarrowing narrowing
	// entriesNarrowing is what Entries is narrowed to: a Client or
	// Personal, maybe narrowed further to one of its Projects. It differs
	// from projectsNarrowing once a Project is picked or Entries widens.
	entriesNarrowing narrowing

	// preview is a few of the selected Client's Projects, for Detail,
	// fetched for the Client with ID previewOf: 0 when none are, or they
	// may be out of date.
	preview   service.ClientProjectsPreview
	previewOf int64

	// weekFrom and weekLoads are when the panes' times this Week were
	// counted: for the Week starting weekFrom, after the Entries'
	// weekLoads-th fetch. Any change to the Entries comes with a fetch.
	weekFrom  time.Time
	weekLoads int
}

// lookups is how trackData resolves the Clients and Projects narrowed to.
type lookups interface {
	ResolveClient(ctx context.Context, ref string) (service.Client, error)
	ResolveProject(ctx context.Context, ref string, clientID int64) (service.Project, error)
}

// newTrackData is the Track view's data over svc, with the panes loaded,
// and the errors loading them as messages.
func newTrackData(svc *service.Service) (trackData, []message) {
	d := trackData{svc: svc, lookups: svc}
	var messages []message
	var err error
	d.clients, err = newClientsPane(svc)
	messages = noteErr(messages, err)
	d.projects, err = newProjectsPane(svc)
	messages = noteErr(messages, err)
	d.entries, err = newEntriesPane(svc)
	messages = noteErr(messages, err)
	return d, messages
}

// apply carries out what the effects of an update of the pane from mean
// for the Track view's data: it fetches again what the write, if any, may
// have changed, then narrows the panes the narrowing reaches. Its own
// errors come back as messages; the effects' messages and question are left
// to the caller.
func (d *trackData) apply(from pane, e effects) []message {
	var messages []message
	switch e.wrote {
	case wroteClients:
		// The Clients pane reloaded itself; its Projects show the Client.
		messages = d.refresh(projectsPaneID)
	case wroteProjects:
		// Clients count their Projects, and the Projects pane reloaded
		// itself.
		messages = d.refresh(clientsPaneID)
	}
	return append(messages, d.narrow(from, e.narrow)...)
}

// narrow changes the narrowings as the pane from asks: a Client or
// Personal narrows Projects and Entries, a Project narrows Entries only,
// clearing in Projects, or clearing all from anywhere, clears both, and
// widening affects only Entries.
func (d *trackData) narrow(from pane, intent narrowIntent) []message {
	var messages []message
	switch {
	case intent.act == clearAllNarrowing:
		d.projectsNarrowing, d.entriesNarrowing = narrowing{}, narrowing{}
		messages = noteErr(messages, d.projects.clearNarrowing())
		d.clients.toAll()
	case from == clientsPaneID && (intent.act == narrowIn || intent.act == clearNarrowing):
		// The zero narrowing, on clearing, lets everything through.
		d.projectsNarrowing, d.entriesNarrowing = intent.to, intent.to
		messages = noteErr(messages, d.projects.narrowTo(intent.to))
	case from == projectsPaneID && intent.act == narrowIn:
		d.entriesNarrowing = intent.to
	case from == projectsPaneID && intent.act == clearNarrowing:
		d.projectsNarrowing, d.entriesNarrowing = narrowing{}, narrowing{}
		messages = noteErr(messages, d.projects.clearNarrowing())
	case from == entriesPaneID && intent.act == widenNarrowing:
		d.entriesNarrowing = d.entriesNarrowing.widen()
	default:
		return messages
	}
	d.shareNarrowings()
	return noteErr(messages, d.entries.narrowTo(d.entriesNarrowing))
}

// shareNarrowings gives the panes their read-only copies of what is narrowed.
func (d *trackData) shareNarrowings() {
	d.clients.narrowed = d.narrowed()
	d.clients.projectsNarrowing = d.projectsNarrowing
	d.projects.entriesNarrowing = d.entriesNarrowing
}

// narrowed is whether Projects or Entries is narrowed.
func (d trackData) narrowed() bool {
	return d.projectsNarrowing.on() || d.entriesNarrowing.on()
}

// refresh fetches the narrowings again, then reloads the panes in reload,
// each keeping the item it had selected, where that is still listed.
// Entries, and its narrowing, are always fetched again, and Projects'
// narrowing when its pane reloads. Detail's preview is fetched again
// when next shown. It serves local writes and the tick alike.
func (d *trackData) refresh(reload ...pane) []message {
	var messages []message
	r := resolver{lookups: d.lookups}
	n, err := r.refresh(d.entriesNarrowing)
	if messages = noteErr(messages, err); err == nil {
		d.entriesNarrowing = n
		d.entries.narrowing = n
	}
	messages = noteErr(messages, d.entries.reloadKeeping())
	for _, p := range reload {
		switch p {
		case clientsPaneID:
			c, _ := d.clients.selected()
			messages = noteErr(messages, d.clients.reload(c.ID))
		case projectsPaneID:
			// Selected under the narrowing it was picked in.
			p, _ := d.projects.selected()
			n, err := r.refresh(d.projectsNarrowing)
			if err != nil {
				messages = noteErr(messages, err)
				continue
			}
			d.projectsNarrowing = n
			d.projects.renarrow(n)
			messages = noteErr(messages, d.projects.reload(p.ID))
		}
	}
	d.shareNarrowings()
	d.previewOf = 0
	return messages
}

// previewSelectedClient fetches a few of the selected Client's Projects
// for Detail, while it shows that Client because focus is on Clients,
// unless they are already fetched.
func (d *trackData) previewSelectedClient(focus pane) []message {
	c, ok := d.clients.selected()
	if focus != clientsPaneID || !ok || c.ID == d.previewOf {
		return nil
	}
	preview, err := d.svc.PreviewClientProjects(context.Background(), c.ID, maxDetailProjects)
	if err != nil {
		preview = service.ClientProjectsPreview{}
	}
	d.preview, d.previewOf = preview, c.ID
	return noteErr(nil, err)
}

// resolver fetches the Clients and Projects narrowed to for one refresh,
// each once, however many narrowings name it.
type resolver struct {
	lookups  lookups
	clients  map[int64]*service.Client // nil for one that is gone
	projects map[int64]*service.Project
}

// refresh fetches n's Client and Project again, so a breadcrumb follows a
// rename, and drops what is gone: the Project, or the whole narrowing when
// its Client is.
func (r *resolver) refresh(n narrowing) (narrowing, error) {
	if n.project != nil {
		p, err := r.project(n.project.ID)
		switch {
		case err != nil:
			return n, err
		case p != nil:
			return narrowToProject(*p), nil
		}
		n.project = nil
	}
	if n.to != narrowClient {
		return n, nil
	}
	c, err := r.client(n.client.ID)
	switch {
	case err != nil:
		return n, err
	case c == nil:
		return narrowing{}, nil
	}
	n.client = *c
	return n, nil
}

// project is the Project with id, or nil when it is gone. Its Client is
// kept too, so it is not fetched again.
func (r *resolver) project(id int64) (*service.Project, error) {
	if p, ok := r.projects[id]; ok {
		return p, nil
	}
	p, err := r.lookups.ResolveProject(context.Background(), strconv.FormatInt(id, 10), 0)
	switch {
	case errors.Is(err, service.ErrNotFound):
		r.keepProject(id, nil)
		return nil, nil
	case err != nil:
		return nil, err
	}
	r.keepProject(id, &p)
	if p.Client != nil {
		r.keepClient(p.Client.ID, p.Client)
	}
	return &p, nil
}

// client is the Client with id, or nil when it is gone.
func (r *resolver) client(id int64) (*service.Client, error) {
	if c, ok := r.clients[id]; ok {
		return c, nil
	}
	c, err := r.lookups.ResolveClient(context.Background(), strconv.FormatInt(id, 10))
	switch {
	case errors.Is(err, service.ErrNotFound):
		r.keepClient(id, nil)
		return nil, nil
	case err != nil:
		return nil, err
	}
	r.keepClient(id, &c)
	return &c, nil
}

// keepProject keeps p as the Project with id, nil for one that is gone.
func (r *resolver) keepProject(id int64, p *service.Project) {
	if r.projects == nil {
		r.projects = map[int64]*service.Project{}
	}
	r.projects[id] = p
}

// keepClient keeps c as the Client with id, nil for one that is gone.
func (r *resolver) keepClient(id int64, c *service.Client) {
	if r.clients == nil {
		r.clients = map[int64]*service.Client{}
	}
	r.clients[id] = c
}

// countWeek counts each Client's and Project's time this Week again, the
// Week by now that starts on weekStart, unless it was already counted, or
// tried, since the Entries were last fetched.
func (d *trackData) countWeek(now time.Time, weekStart time.Weekday) []message {
	from := timeinput.WeekStart(now, weekStart)
	if d.weekLoads == d.entries.loads && d.weekFrom.Equal(from) {
		return nil
	}
	// A failure is told once, not tried again until the next fetch.
	d.weekFrom, d.weekLoads = from, d.entries.loads
	week, err := d.svc.WeekTotals(context.Background(), weekStart)
	if err != nil {
		return noteErr(nil, err)
	}
	d.clients.week, d.projects.week = week, week
	return nil
}

// noteErr is messages with err, if any, added.
func noteErr(messages []message, err error) []message {
	if err != nil {
		return append(messages, message{err.Error(), messageError})
	}
	return messages
}
