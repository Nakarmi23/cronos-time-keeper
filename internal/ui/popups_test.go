package ui_test

import (
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

func TestFormsOpenAsPopupsOverTheLayout(t *testing.T) {
	svc := newService(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Site", Currency: "USD"})
	u := start(t, svc)

	u.press("n")
	u.assertShows("Add client", "Cronos · Track", "[1] Clients", "[3] Entries", "Site")
	u.assertHintBar("INSERT", "enter save")

	u.press("esc", "2", "e")
	u.assertShows(`Edit project "Site"`, "[1] Clients", "[3] Entries")
}
