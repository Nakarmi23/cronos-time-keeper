package ui

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"golang.org/x/mod/semver"

	"github.com/Nakarmi23/cronos-time-keeper/internal/update"
)

// releaseNotesTimeout is how long fetching Release Notes waits for
// GitHub.
const releaseNotesTimeout = 10 * time.Second

// notesChecker looks up Release Notes on the GitHub API at api.
func notesChecker(api string) update.Checker {
	return update.Checker{API: api, Client: &http.Client{Timeout: releaseNotesTimeout}}
}

// releaseNotesMsg carries the Release Notes to show for version, in
// Markdown.
type releaseNotesMsg struct {
	version, notes string
}

// checkReleaseNotes is the command that finds the Release Notes this
// launch shows, in the background, or nil when the build has no version.
// They are shown when this version is newer than the one the TUI was last
// opened as: those an Update saved, or else fetched from GitHub. A
// database in use with no version recorded comes from before Release
// Notes, and is shown this version's. A fresh install records this version
// and shows none. A failed fetch records nothing, so it is tried again next
// launch.
func (m Model) checkReleaseNotes() tea.Cmd {
	current, ok := update.ReleaseVersion(m.updates.Version)
	if !ok {
		return nil
	}
	svc, api := m.svc, m.updates.GitHubAPI
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), releaseNotesTimeout)
		defer cancel()
		state, err := svc.UpdateState(ctx)
		if err != nil {
			return nil
		}
		after := state.LastOpenedVersion
		if after == "" {
			inUse, err := svc.HasData(ctx)
			if err != nil {
				return nil
			}
			if !inUse {
				_ = svc.RecordVersionOpened(ctx, current)
				return nil
			}
		} else if semver.Compare(current, after) <= 0 {
			return nil
		}
		if state.ReleaseNotesVersion == current && state.ReleaseNotes != "" {
			return releaseNotesMsg{current, state.ReleaseNotes}
		}
		notes, err := notesChecker(api).ReleaseNotes(ctx, after, current)
		if err != nil {
			return nil
		}
		if notes == "" {
			// No release has notes to show, such as a build not published.
			_ = svc.RecordVersionOpened(ctx, current)
			return nil
		}
		return releaseNotesMsg{current, notes}
	}
}

// releaseNotes is the Release Notes waiting to be shown, or shown in a
// dialog over the screen once open, which takes every key.
type releaseNotes struct {
	version string
	// markdown is the Release Notes in Markdown.
	markdown string
	open     bool
	// lines is markdown rendered for width, as of the last fit: rendering
	// takes too long to do for every message.
	lines []string
	width int
	// offset is the first line in view, and height how many fit, as of
	// the last fit.
	offset, height int
	pendingG       bool
}

// showPopup opens the Release Notes, or else the Update offered, once
// nothing else is open, so neither interrupts typing or another question.
// The Release Notes count as seen once shown.
func (m Model) showPopup() Model {
	if m.busy() || (m.offer != nil && m.offer.open) || (m.notes != nil && m.notes.open) {
		return m
	}
	switch {
	case m.notes != nil:
		n := *m.notes
		n.open = true
		m.notes = &n
		if err := m.svc.RecordVersionOpened(context.Background(), n.version); err != nil {
			m.messages = append(m.messages, message{err.Error(), messageError})
		}
	case m.offer != nil:
		o := *m.offer
		o.open = true
		m.offer = &o
	}
	return m
}

// releaseNotesShown handles a key while the Release Notes are open: esc
// or enter closes them, and the motion keys scroll. Other keys do nothing.
func (m Model) releaseNotesShown(press tea.KeyPressMsg) Model {
	if key.Matches(press, keys.closeNotes) {
		m.notes = nil
		return m
	}
	n := *m.notes
	mv, ok := readMotion(press, &n.pendingG, n.height)
	m.notes = &n
	switch {
	case !ok:
		return m
	case mv.top:
		return m.scrollNotesTo(0)
	case mv.bottom:
		return m.scrollNotesTo(len(n.lines))
	}
	return m.scrollNotesTo(n.offset + mv.rows)
}

// scrollNotesTo scrolls the open Release Notes to show line offset
// first, kept inside them.
func (m Model) scrollNotesTo(offset int) Model {
	n := *m.notes
	n.offset = min(max(offset, 0), max(len(n.lines)-n.height, 0))
	m.notes = &n
	return m
}

// notesWidth is how wide the lines of the Release Notes are: a
// comfortable line, or less in a narrow terminal.
func (m Model) notesWidth() int {
	const maxWidth = 76
	if m.width == 0 {
		return maxWidth
	}
	// The dialog's border and padding take 8 columns, and a margin is
	// left for the screen behind.
	return min(maxWidth, m.width-12)
}

// notesHeight is how many lines of the Release Notes fit on screen.
func (m Model) notesHeight() int {
	// The dialog's border and padding take 4 lines, its title and footer 4
	// more, and a margin is left for the screen behind.
	if m.height == 0 {
		return 20
	}
	return max(m.height-12, 3)
}

// fitNotes renders the Release Notes for the screen's width, when it
// changed, and keeps their window inside them, at
// the height the screen has room for.
func (m Model) fitNotes() Model {
	if m.notes == nil {
		return m
	}
	n := *m.notes
	if n.lines == nil || n.width != m.notesWidth() {
		n.width = m.notesWidth()
		n.lines = markdownLines(n.markdown, n.width)
	}
	n.height = m.notesHeight()
	n.offset = min(max(n.offset, 0), max(len(n.lines)-n.height, 0))
	m.notes = &n
	return m
}

// releaseNotesView is the Release Notes' dialog box.
func (m Model) releaseNotesView() string {
	n := m.notes
	lines := n.lines
	from, to := min(n.offset, len(lines)), min(n.offset+n.height, len(lines))
	body := headerStyle.Render("Release Notes") + dimStyle.Render(" · new in "+n.version) + "\n\n" +
		strings.Join(lines[from:to], "\n")
	if len(lines) > n.height {
		body += "\n\n" + dimStyle.Render(fmt.Sprintf("lines %d–%d of %d", from+1, to, len(lines)))
	}
	return dialogStyle.Render(body)
}

// help is the keys that work while the Release Notes are open.
func (n releaseNotes) help() []key.Binding {
	return []key.Binding{keys.up, keys.down, keys.halfPageDown, keys.top, keys.closeNotes}
}
