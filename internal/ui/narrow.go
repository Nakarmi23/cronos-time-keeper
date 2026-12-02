package ui

import "github.com/Nakarmi23/cronos-time-keeper/internal/service"

// narrowTo is what part of the work a list is narrowed to.
type narrowTo int

const (
	notNarrowed narrowTo = iota
	narrowPersonal
	narrowClient
	// narrowNoProject is to the Entries with no Project yet, for Entries
	// only. They aren't Personal work.
	narrowNoProject
)

// narrowing is a filter on the Projects and Entries lists, picked with
// enter in the pane to their left: a Client or Personal and, for Entries,
// maybe one of its Projects, or No Project. The zero value, picked with All, lets
// everything through and shows no breadcrumb.
type narrowing struct {
	to      narrowTo
	client  service.Client   // when to is narrowClient
	project *service.Project // Entries only, nil for none
}

// narrowToClient is the narrowing to c, or to Personal work when c is nil.
func narrowToClient(c *service.Client) narrowing {
	if c == nil {
		return narrowing{to: narrowPersonal}
	}
	return narrowing{to: narrowClient, client: *c}
}

// narrowToNoProject is the narrowing of Entries to those with no Project.
func narrowToNoProject() narrowing {
	return narrowing{to: narrowNoProject}
}

// narrowToProject is the narrowing to p, under its Client or Personal.
func narrowToProject(p service.Project) narrowing {
	n := narrowToClient(p.Client)
	n.project = &p
	return n
}

// on is whether n narrows the list at all.
func (n narrowing) on() bool {
	return n.to != notNarrowed
}

// widen is n one level up: its Client or Personal without its Project,
// or nothing narrowed, as from No Project.
func (n narrowing) widen() narrowing {
	if n.project != nil {
		n.project = nil
		return n
	}
	return narrowing{}
}

// archived is whether n is to an archived Client, whose Projects are all
// archived too.
func (n narrowing) archived() bool {
	return n.to == narrowClient && n.client.Archived()
}

// matches is whether p passes n. No Project lets no Project through.
func (n narrowing) matches(p service.Project) bool {
	switch {
	case n.project != nil:
		return p.ID == n.project.ID
	case n.to == narrowPersonal:
		return p.Personal()
	case n.to == narrowClient:
		return !p.Personal() && p.Client.ID == n.client.ID
	case n.to == narrowNoProject:
		return false
	}
	return true
}

// label names what n is narrowed to, such as "Acme › Website", or nothing
// when it is off.
func (n narrowing) label() string {
	var label string
	switch n.to {
	case narrowPersonal:
		label = "Personal"
	case narrowClient:
		label = n.client.Name
	case narrowNoProject:
		label = noProjectChoice
	}
	if n.project != nil {
		label += " › " + n.project.Name
	}
	return label
}

// breadcrumb is a pane's title with n after it, as in
// "[2] Projects · Acme".
func (n narrowing) breadcrumb(title string) string {
	if !n.on() {
		return title
	}
	return title + " · " + n.label()
}
