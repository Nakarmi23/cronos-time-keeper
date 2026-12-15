package ui

import (
	"context"
	"net/http"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/update"
)

// Updates is what the TUI needs to offer an Update.
type Updates struct {
	// Version is this build's version. A build with none never checks.
	Version string
	// GitHubAPI is the base URL of GitHub's REST API, where releases are
	// looked up.
	GitHubAPI string
	// Executable is the path of the running cronos binary, the one an
	// Update replaces.
	Executable string
}

// WithUpdates makes m check for an Update when it opens, as described by
// u. Without it, m never checks.
func (m Model) WithUpdates(u Updates) Model {
	m.updates = u
	return m
}

// Farewell is what to tell the user once the TUI m has quit, such as that
// an Update was installed, or "" for nothing.
func Farewell(m tea.Model) string {
	if model, ok := m.(Model); ok {
		return model.farewell
	}
	return ""
}

// updateCheckInterval is how often the TUI checks for an Update at most.
const updateCheckInterval = 24 * time.Hour

// updateCheckTimeout is how long a check for an Update waits for GitHub.
const updateCheckTimeout = 3 * time.Second

// updateFoundMsg says a check found release, newer than current and not
// skipped. canReplace is whether the running binary can be replaced.
type updateFoundMsg struct {
	current    string
	release    update.Release
	canReplace bool
}

// updateAppliedMsg says the download and install of the release tagged
// tag ended, with err if it failed.
type updateAppliedMsg struct {
	tag string
	err error
}

// checkForUpdate is the command that checks for an Update in the
// background, or nil when this launch doesn't check: the build has no
// version, check_for_updates is off, or the last check was less than a
// day ago. A failed check posts nothing.
func (m Model) checkForUpdate() tea.Cmd {
	current, ok := update.ReleaseVersion(m.updates.Version)
	if !ok || !m.cfg.UpdateChecks() {
		return nil
	}
	svc, now, u := m.svc, m.now, m.updates
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
		defer cancel()
		state, err := svc.UpdateState(ctx)
		if err != nil || now().Sub(state.LastChecked) < updateCheckInterval {
			return nil
		}
		checker := update.Checker{API: u.GitHubAPI, Client: &http.Client{Timeout: updateCheckTimeout}}
		rel, err := checker.Check(ctx, current)
		if err != nil {
			return nil
		}
		// Only a check that worked counts, so a failed one is tried again
		// next launch.
		_ = svc.RecordUpdateCheck(ctx, now())
		if rel == nil || rel.Tag == state.SkippedVersion {
			return nil
		}
		return updateFoundMsg{current: current, release: *rel, canReplace: update.CanReplace(u.Executable) == nil}
	}
}

// updateFound offers the Update found, once nothing else is open, or
// tells how to install it when the binary can't be replaced.
func (m Model) updateFound(msg updateFoundMsg) Model {
	if !msg.canReplace {
		m.messages = append(m.messages, message{
			msg.release.Tag + " is available. Run `sudo cronos update` to install it.", messageInfo})
		return m
	}
	m.offer = &updateOffer{current: msg.current, release: msg.release}
	return m
}

// showOffer opens the Update offered once nothing else is open, so it
// never interrupts typing or another question.
func (m Model) showOffer() Model {
	if m.offer != nil && !m.offer.open && !m.busy() {
		m.offer.open = true
	}
	return m
}

// busy reports whether a popup, form, dialog or the command line is open,
// or keys are text.
func (m Model) busy() bool {
	if m.alert != nil || m.dialog != nil || m.helpOpen || m.command != nil || m.timerForm != nil || m.form() != "" {
		return true
	}
	mode := m.mode()
	return mode != normalMode && mode != visualMode
}

// updateOffer is an Update found, offered in a dialog over the screen
// once open, which takes every key, then downloaded.
type updateOffer struct {
	current string
	release update.Release
	open    bool
	// focus is the button with focus, from offerNotNow on the left.
	focus offerButton
	// downloading is whether the Update was accepted and is downloading.
	downloading bool
}

// offerButton is one of the Update dialog's buttons, left to right.
type offerButton int

const (
	offerNotNow offerButton = iota
	offerSkip
	offerUpdate
	offerButtons
)

// updateOffered handles a key while the Update dialog is open: y or the
// Update button starts the Update, n, esc or Not now dismisses it, and Skip
// this version never offers that version again. Other keys do nothing.
func (m Model) updateOffered(press tea.KeyPressMsg) (Model, tea.Cmd) {
	o := *m.offer
	if o.downloading {
		return m, nil
	}
	pressed := offerButton(-1)
	switch {
	case key.Matches(press, keys.confirm):
		pressed = offerUpdate
	case key.Matches(press, keys.cancelConfirm):
		pressed = offerNotNow
	case key.Matches(press, keys.leftButton):
		o.focus = max(o.focus-1, 0)
	case key.Matches(press, keys.rightButton):
		o.focus = min(o.focus+1, offerButtons-1)
	case key.Matches(press, keys.switchButton):
		if press.Mod.Contains(tea.ModShift) {
			o.focus = (o.focus + offerButtons - 1) % offerButtons
		} else {
			o.focus = (o.focus + 1) % offerButtons
		}
	case key.Matches(press, keys.pressButton):
		pressed = o.focus
	}
	switch pressed {
	case offerNotNow:
		m.offer = nil
		return m, nil
	case offerSkip:
		m.offer = nil
		if err := m.svc.SkipUpdate(context.Background(), o.release.Tag); err != nil {
			m.messages = append(m.messages, message{err.Error(), messageError})
		}
		return m, nil
	case offerUpdate:
		o.downloading = true
		m.offer = &o
		return m, m.downloadUpdate()
	}
	m.offer = &o
	return m, nil
}

// downloadUpdate is the command that downloads and installs the Update
// offered.
func (m Model) downloadUpdate() tea.Cmd {
	rel, exe := m.offer.release, m.updates.Executable
	return func() tea.Msg {
		installer := update.Installer{Client: update.DownloadClient(), Executable: exe}
		return updateAppliedMsg{tag: rel.Tag, err: installer.Apply(context.Background(), rel, nil)}
	}
}

// updateApplied quits once the Update is installed, telling the user to
// reopen Cronos, or posts why it failed and keeps running, with the
// version still on offer at the next check.
func (m Model) updateApplied(msg updateAppliedMsg) (Model, tea.Cmd) {
	m.offer = nil
	if msg.err != nil {
		m.messages = append(m.messages, message{"Couldn't Update to " + msg.tag + ": " + msg.err.Error(), messageError})
		return m, nil
	}
	m.farewell = "Updated to " + msg.tag + ", reopen Cronos"
	return m, tea.Quit
}

// help is the keys that work in the Update dialog.
func (o updateOffer) help() []key.Binding {
	if o.downloading {
		return []key.Binding{keys.forceQuit}
	}
	yes := keys.confirm
	yes.SetHelp("y", "update")
	no := keys.cancelConfirm
	no.SetHelp("n/esc", "not now")
	return []key.Binding{keys.leftButton, keys.rightButton, keys.pressButton, yes, no}
}

// View is the Update dialog's box, with buttons without focus drawn in
// button. The release's link is never wrapped, so it stays a link.
func (o updateOffer) View(button lipgloss.Style) string {
	if o.downloading {
		return dialogStyle.Render("Downloading " + o.release.Tag + "…")
	}
	labels := [offerButtons]string{
		buttonLabel("Not now", keys.cancelConfirm),
		"Skip this version",
		buttonLabel("Update", keys.confirm),
	}
	var buttons []string
	for b, label := range labels {
		style := button
		if offerButton(b) == o.focus {
			style = focusedButtonStyle
		}
		if b > 0 {
			buttons = append(buttons, "  ")
		}
		buttons = append(buttons, style.Render(label))
	}
	row := lipgloss.JoinHorizontal(lipgloss.Top, buttons...)
	body := headerStyle.Render("Update available") + "\n\n" +
		o.current + " → " + o.release.Tag + "\n" +
		dimStyle.Render(o.release.URL)
	width := max(lipgloss.Width(body), lipgloss.Width(row))
	return dialogStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		body,
		"",
		lipgloss.PlaceHorizontal(width, lipgloss.Right, row),
	))
}
