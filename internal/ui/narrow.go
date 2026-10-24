package ui

import (
	"context"
	"errors"
	"strconv"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// narrowTo is what part of the work a list is narrowed to.
type narrowTo int

const (
	notNarrowed narrowTo = iota
	narrowPersonal
	narrowClient
)

// narrowing is a filter on the Projects and Entries lists, picked with
// enter in the pane to their left: a Client or Personal and, for Entries,
// maybe one of its Projects. The zero value, picked with All, lets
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
// or nothing narrowed.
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

// matches is whether p passes n.
func (n narrowing) matches(p service.Project) bool {
	switch {
	case n.project != nil:
		return p.ID == n.project.ID
	case n.to == narrowPersonal:
		return p.Personal()
	case n.to == narrowClient:
		return !p.Personal() && p.Client.ID == n.client.ID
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

// refresh fetches n's Client and Project again, so the breadcrumb follows
// a rename, and drops what is gone: the Project, or the whole narrowing
// when its Client is.
func (n narrowing) refresh(svc *service.Service) (narrowing, error) {
	ctx := context.Background()
	if n.project != nil {
		p, err := svc.ResolveProject(ctx, strconv.FormatInt(n.project.ID, 10), 0)
		switch {
		case errors.Is(err, service.ErrNotFound):
			n.project = nil
		case err != nil:
			return n, err
		default:
			return narrowToProject(p), nil
		}
	}
	if n.to != narrowClient {
		return n, nil
	}
	c, err := svc.ResolveClient(ctx, strconv.FormatInt(n.client.ID, 10))
	switch {
	case errors.Is(err, service.ErrNotFound):
		return narrowing{}, nil
	case err != nil:
		return n, err
	}
	n.client = c
	return n, nil
}
