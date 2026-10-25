package service

import "context"

// OpenWithDriver is Open through the named database/sql driver.
var OpenWithDriver = open

// ProjectByID reads the Project with the given ID.
func (s *Service) ProjectByID(ctx context.Context, id int64) (Project, error) {
	return projectByID(ctx, s.db, id)
}
