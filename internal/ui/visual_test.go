package ui_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// threeClients is a service with the Clients Acme, Globex and Initech.
func threeClients(t *testing.T) *service.Service {
	t.Helper()
	svc := newService(t)
	for _, name := range []string{"Acme", "Globex", "Initech"} {
		mustCreateClient(t, svc, service.NewClient{Name: name, Currency: "USD"})
	}
	return svc
}

// marked is whether a row naming name is drawn as selected, with + before
// it.
func (u *tui) marked(name string) bool {
	return strings.Contains(u.screen(), "+"+name)
}

func (u *tui) assertMarked(names ...string) {
	u.t.Helper()
	for _, n := range names {
		if !u.marked(n) {
			u.t.Errorf("row %q is not selected:\n%s", n, u.screen())
		}
	}
}

func (u *tui) assertUnmarked(names ...string) {
	u.t.Helper()
	for _, n := range names {
		if u.marked(n) {
			u.t.Errorf("row %q is selected but should not be:\n%s", n, u.screen())
		}
	}
}

func TestVStartsARangeThatFollowsTheCursor(t *testing.T) {
	u := startOnFirstClient(t, threeClients(t))

	u.press("V")
	u.assertHintBar("VISUAL (1)")
	u.assertHintBarHides("NORMAL")
	u.assertMarked("Acme")
	u.assertUnmarked("Globex", "Initech")

	u.press("j", "j")
	u.assertHintBar("VISUAL (3)")
	u.assertMarked("Acme", "Globex", "Initech")

	u.press("k")
	u.assertHintBar("VISUAL (2)")
	u.assertUnmarked("Initech")

	// The pinned rows are never selected.
	u.press("k", "k", "k")
	u.assertHintBar("VISUAL (1)")
	u.assertUnmarked("All", "Personal")
}

func TestVisualModeStartsOnlyOnARowThatCanBeSelected(t *testing.T) {
	u := start(t, threeClients(t))

	u.press("V", " ")
	u.assertHintBar("NORMAL")

	u.press("2", "V")
	u.assertHintBar("NORMAL")
}

func TestSpaceTogglesTheCurrentRow(t *testing.T) {
	u := startOnFirstClient(t, threeClients(t))

	u.press(" ")
	u.assertHintBar("VISUAL (1)")
	u.press("j", "j", " ")
	u.assertHintBar("VISUAL (2)")
	u.assertMarked("Acme", "Initech")
	u.assertUnmarked("Globex")

	// Toggling a row in a range ends the range, keeping the rest of it.
	u.press("k", "V", "j", " ")
	u.assertHintBar("VISUAL (2)")
	u.assertMarked("Acme", "Globex")
	u.assertUnmarked("Initech")
	u.press("k")
	u.assertHintBar("VISUAL (2)")

	u.press(" ")
	u.assertHintBar("VISUAL (1)")
	u.assertUnmarked("Globex")
}

func TestSelectedRowsLookDifferentFromTheCursorRow(t *testing.T) {
	u := startOnFirstClient(t, threeClients(t))

	u.press("V", "j")
	u.assertShows("+Acme", "▌+Globex", "  Initech")
}

func TestEscClearsTheSelectionBeforeTheSearch(t *testing.T) {
	u := start(t, threeClients(t))

	u.press("/").typeText("c").press("enter", "V", "j")
	u.assertHintBar("VISUAL (2)")
	u.assertMarked("Acme", "Initech")

	u.press("esc")
	u.assertHintBar("NORMAL")
	u.assertUnmarked("Acme", "Initech")
	u.assertShows("/c")

	u.press("esc")
	u.assertHides("/c")
	if u.quit() {
		t.Error("esc quit the TUI")
	}
}

func TestQuestionMarkInVisualModeListsItsKeys(t *testing.T) {
	u := startOnFirstClient(t, threeClients(t))

	u.press("V")
	u.assertHintBar("a archive", "d delete", "? help")
	u.press("?")
	u.assertHelpLists("V select range", "space select", "a archive", "r restore", "d delete", "esc clear selection")
	u.press("esc")
	u.assertHintBar("VISUAL (1)")

	// q doesn't quit in visual mode.
	if u.press("q"); u.quit() {
		t.Error("q in visual mode quit the TUI")
	}
}

func TestBulkArchiveAndRestoreClients(t *testing.T) {
	svc := threeClients(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: mustClient(t, svc, "acme").ID})
	u := startOnFirstClient(t, svc)

	u.press("V", "j", "a")
	for _, ref := range []string{"acme", "globex"} {
		if !u.client(ref).Archived() {
			t.Errorf("%s was not archived", ref)
		}
	}
	if u.client("initech").Archived() {
		t.Error("initech was archived but was not selected")
	}
	u.assertShows("✓ Archived 2 clients and 1 of their projects.")
	u.assertHintBar("NORMAL")

	u.press(".", "g", "g", "j", "j", "V", "G", "r")
	for _, ref := range []string{"acme", "globex", "initech"} {
		if u.client(ref).Archived() {
			t.Errorf("%s is still archived", ref)
		}
	}
	// Initech was not archived, so is logged in a warning, with no alert.
	u.assertShows("✓ Restored 2 clients and 1 of their projects.")
	u.assertShows(`! Client "Initech" is not archived.`)
	u.assertHides("Warning")
}

func TestBulkDeleteAsksOnceAndListsWhatWasBlocked(t *testing.T) {
	svc := threeClients(t)
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: mustClient(t, svc, "globex").ID})
	u := startOnFirstClient(t, svc)

	u.press("V", "G", "d")
	u.assertShows("Delete 3 clients permanently?", "Delete (y)")

	u.press("n")
	u.assertShows("✓ Nothing was deleted.")
	u.assertHintBar("VISUAL (3)")
	mustClient(t, svc, "acme")

	u.press("d", "y")
	for _, ref := range []string{"acme", "initech"} {
		if _, err := svc.ResolveClient(context.Background(), ref); !errors.Is(err, service.ErrNotFound) {
			t.Errorf("%s still there after the bulk delete: %v", ref, err)
		}
	}
	mustClient(t, svc, "globex")
	u.assertShows("✓ Deleted 2 clients.")
	u.assertShows(`! Can't delete client "Globex"`, "has 1 project")
	u.assertHides("Warning")
	u.assertHintBar("NORMAL")
}

func TestBulkActionsOnProjects(t *testing.T) {
	svc := newService(t)
	acme := mustCreateClient(t, svc, service.NewClient{Name: "Acme", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Blog", Currency: "USD"})
	mustCreateProject(t, svc, service.NewProject{Name: "Portal", ClientID: acme.ID})
	mustCreateProject(t, svc, service.NewProject{Name: "Site", ClientID: acme.ID})
	u := start(t, svc).press("2")

	u.press("V", "G", "a")
	u.assertShows("✓ Archived 3 projects.")
	for _, ref := range []string{"blog", "portal", "site"} {
		if !u.project(ref).Archived() {
			t.Errorf("%s was not archived", ref)
		}
	}

	// A Project of an archived Client can't be restored.
	if _, _, _, err := svc.ArchiveClient(context.Background(), acme.ID); err != nil {
		t.Fatal(err)
	}
	u.press(".", "j", "V", "G", "r") // off No Project, where the cursor stayed
	u.assertShows("✓ Restored 1 project.")
	u.assertShows(`! Can't restore project "Portal"`, `! Can't restore project "Site"`)
	u.assertHides("Warnings")
	if u.project("blog").Archived() {
		t.Error("blog is still archived")
	}

	u.press("g", "g", "j", "V", "G", "d", "y")
	u.assertShows("✓ Deleted 3 projects.")
	listed := strings.Join(u.paneLines("[2] Projects"), "\n")
	for _, name := range []string{"Blog", "Portal", "Site"} {
		if strings.Contains(listed, name) {
			t.Errorf("Projects still lists %s:\n%s", name, listed)
		}
	}
}
