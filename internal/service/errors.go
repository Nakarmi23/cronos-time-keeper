package service

import (
	"errors"
	"fmt"
)

// Domain errors. Operations wrap these with detail, so adapters match them
// with errors.Is and map them to exit codes or form messages.
var (
	ErrNotFound        = errors.New("not found")
	ErrDuplicateName   = errors.New("name already in use")
	ErrDuplicateSlug   = errors.New("slug already in use")
	ErrInvalidSlug     = errors.New("invalid slug")
	ErrInvalidName     = errors.New("invalid name")
	ErrInvalidCurrency = errors.New("invalid currency")
	ErrInvalidRate     = errors.New("invalid rate")
	ErrAmbiguous       = errors.New("ambiguous reference")
	ErrArchived        = errors.New("archived")
	ErrInUse           = errors.New("in use")
	ErrInvalidTime     = errors.New("invalid time")
	ErrNoTimer         = errors.New("no Timer is running")
	ErrNotBillable     = errors.New("not billable")
	ErrNoDescription   = errors.New("no description")
)

// AmbiguousError is returned when a reference matches more than one Client.
// It matches ErrAmbiguous and carries the candidates, so adapters can list
// them and the user can retry with a Slug or ID.
type AmbiguousError struct {
	Ref        string
	Candidates []Client
}

func (e *AmbiguousError) Error() string {
	return fmt.Sprintf("%v: %q matches %d clients", ErrAmbiguous, e.Ref, len(e.Candidates))
}

func (e *AmbiguousError) Is(target error) bool { return target == ErrAmbiguous }

// AmbiguousProjectError is AmbiguousError for a reference that matches more
// than one Project, such as a name used under two Clients.
type AmbiguousProjectError struct {
	Ref        string
	Candidates []Project
}

func (e *AmbiguousProjectError) Error() string {
	return fmt.Sprintf("%v: %q matches %d projects", ErrAmbiguous, e.Ref, len(e.Candidates))
}

func (e *AmbiguousProjectError) Is(target error) bool { return target == ErrAmbiguous }
