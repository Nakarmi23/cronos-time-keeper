package ui_test

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/build"
	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/ui"
)

// launchAsDevelopment opens the TUI over svc as a Development build, with no
// release version to check for. It is launch, but showing the dev tag in the
// status bar.
func launchAsDevelopment(t *testing.T, svc *service.Service) *tui {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	m, _ := ui.New(svc, config.Config{DefaultCurrency: "EUR"}, path).WithUpdates(ui.Updates{
		Build: build.Development,
	}).Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return &tui{t: t, svc: svc, m: m, configPath: path}
}

func TestStatusBarShowsDevTagOnDevelopmentBuild(t *testing.T) {
	svc := newService(t)

	u := launchAsDevelopment(t, svc)

	u.assertStatusBar("Cronos dev · Track")
}

func TestStatusBarShowsNoDevTagOnReleaseBuild(t *testing.T) {
	svc := newService(t)

	u := launch(t, svc)

	u.assertStatusBar("Cronos · Track")
}
