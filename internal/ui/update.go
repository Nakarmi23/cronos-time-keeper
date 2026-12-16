package ui

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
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
	// Relaunch is called with the release's tag once an Update is
	// installed, as the TUI quits. It starts the new version, with the
	// same arguments in the same terminal, once the terminal is restored.
	Relaunch func(tag string)
	// UpdatedTo is the release's tag when this launch is the relaunch
	// after an Update, which the TUI says it updated to.
	UpdatedTo string
}

// WithUpdates makes m check for an Update when it opens, as described by
// u, and say so when it was just updated. Without it, m never checks.
func (m Model) WithUpdates(u Updates) Model {
	m.updates = u
	if u.UpdatedTo != "" {
		m.messages = append(m.messages, message{"Updated to " + u.UpdatedTo, messageInfo})
	}
	return m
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

// updateAppliedMsg says the download and install d ended, with err if it
// failed.
type updateAppliedMsg struct {
	d   *download
	err error
}

// updateSavingMsg says the download d is installed, and its Release Notes
// are being saved.
type updateSavingMsg struct {
	d *download
}

// updateProgressMsg says how far the download d has got: percent of it,
// or bytes when the size isn't known (percent is -1).
type updateProgressMsg struct {
	d       *download
	percent int
	bytes   int64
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
	// download is the Update accepted and downloading, or nil while it is
	// only offered.
	download *download
	// progress is how far the download has got, or nil before it has
	// said.
	progress *updateProgressMsg
	// cancelling is whether the download asks "Cancel the Update?".
	cancelling bool
	// cancelled is whether the download was told to stop, and waits to
	// say whether it did before the binary was replaced.
	cancelled bool
	// saving is whether the release is installed, too late to cancel, and
	// its Release Notes are being saved.
	saving bool
}

// download is an Update downloading and installing in the background. Its
// progress and its end come as messages, one at a time, from next.
type download struct {
	// tag is the release's version.
	tag string
	// install downloads, verifies and installs the release, telling
	// progress how far it has got.
	install func(ctx context.Context, progress update.Progress) error
	// saveNotes saves the release's Release Notes once it is installed,
	// for the new version to show.
	saveNotes func(ctx context.Context)
	// ctx is cancelled to stop the download, with cancel.
	ctx    context.Context
	cancel context.CancelFunc
	// events carries its progress and its end to next, and is closed once
	// it has nothing more to say.
	events chan tea.Msg
	// started makes the first next start it.
	started sync.Once
}

// newDownload is the download that installs rel over current, the binary
// u describes, not yet started. Once installed, it saves rel's Release
// Notes in svc for the new version to show.
func newDownload(rel update.Release, current string, u Updates, svc *service.Service) *download {
	ctx, cancel := context.WithCancel(context.Background())
	installer := update.Installer{Client: update.DownloadClient(), Executable: u.Executable}
	return &download{
		tag:     rel.Tag,
		install: func(ctx context.Context, p update.Progress) error { return installer.Apply(ctx, rel, p) },
		// Failing is silent: the new version fetches them itself when none
		// are saved.
		saveNotes: func(ctx context.Context) {
			if state, err := svc.UpdateState(ctx); err == nil {
				_ = notesChecker(u.GitHubAPI).SaveReleaseNotes(ctx, svc, state.LastOpenedVersion, current, rel.Tag)
			}
		},
		ctx:    ctx,
		cancel: cancel,
		events: make(chan tea.Msg),
	}
}

// next is the command that starts d, the first time, and waits for it to
// move on. Its message is nil once d has nothing more to report.
func (d *download) next() tea.Cmd {
	return func() tea.Msg {
		d.started.Do(func() { go d.run() })
		return <-d.events
	}
}

// run downloads and installs, sending each change in progress, unless
// cancelled meanwhile, then saves the Release Notes, saying so first, and
// sends the end.
func (d *download) run() {
	defer close(d.events)
	send := func(msg tea.Msg) {
		select {
		case d.events <- msg:
		case <-d.ctx.Done():
		}
	}
	var last string
	err := d.install(d.ctx, func(done, total int64) {
		p := updateProgressMsg{d: d, percent: -1, bytes: done}
		if total > 0 {
			p.percent = int(done * 100 / total)
		}
		// Only a change that shows is sent.
		if p.amount() == last {
			return
		}
		last = p.amount()
		send(p)
	})
	if err == nil {
		send(updateSavingMsg{d: d})
		d.saveNotes(d.ctx)
	}
	// Sent even when cancelled, since the binary may have been replaced
	// before the cancel arrived.
	d.events <- updateAppliedMsg{d: d, err: err}
}

// amount is how far the download has got, such as "45%" or "1.2 MB".
func (p updateProgressMsg) amount() string {
	if p.percent >= 0 {
		return fmt.Sprintf("%d%%", p.percent)
	}
	return fmt.Sprintf("%.1f MB", float64(p.bytes)/1e6)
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
	if o.download != nil {
		return m.updateDownloading(press)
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
		o.download = newDownload(o.release, o.current, m.updates, m.svc)
		m.offer = &o
		return m, o.download.next()
	}
	m.offer = &o
	return m, nil
}

// updateDownloading handles a key during the download: esc asks whether to
// cancel it, where y cancels it and n or esc goes back to its progress.
// Other keys do nothing, so nothing is started that the relaunch would
// throw away.
func (m Model) updateDownloading(press tea.KeyPressMsg) (Model, tea.Cmd) {
	o := *m.offer
	switch {
	case o.cancelled || o.saving:
	case !o.cancelling:
		o.cancelling = key.Matches(press, keys.cancelDownload)
	case key.Matches(press, keys.confirm):
		o.download.cancel()
		o.cancelling, o.cancelled = false, true
	case key.Matches(press, keys.cancelConfirm):
		o.cancelling = false
	}
	m.offer = &o
	return m, nil
}

// downloadMoved shows how far the download has got, and waits for it to
// move on again. A download no longer shown, as one cancelled, is ignored.
func (m Model) downloadMoved(msg updateProgressMsg) (Model, tea.Cmd) {
	if !m.downloading(msg.d) {
		return m, nil
	}
	o := *m.offer
	o.progress = &msg
	m.offer = &o
	return m, o.download.next()
}

// notesSaving shows the release is installed and its Release Notes are
// being saved, which can't be cancelled, and waits for the end.
func (m Model) notesSaving(msg updateSavingMsg) (Model, tea.Cmd) {
	if !m.downloading(msg.d) {
		return m, nil
	}
	o := *m.offer
	o.saving, o.cancelling = true, false
	m.offer = &o
	return m, o.download.next()
}

// updateApplied quits once the Update is installed, asking for the new
// version to be started in its place, even if cancelled too late to stop
// it. Otherwise it says it was cancelled, or posts why it failed, and
// keeps running, with the version still on offer at the next check.
func (m Model) updateApplied(msg updateAppliedMsg) (Model, tea.Cmd) {
	if !m.downloading(msg.d) {
		return m, nil
	}
	cancelled := m.offer.cancelled
	m.offer = nil
	tag := msg.d.tag
	if msg.err != nil && cancelled {
		m.messages = append(m.messages, message{"Update to " + tag + " cancelled", messageInfo})
		return m, nil
	}
	if msg.err != nil {
		m.messages = append(m.messages, message{"Couldn't Update to " + tag + ": " + msg.err.Error(), messageError})
		return m, nil
	}
	relaunch := m.updates.Relaunch
	return m, func() tea.Msg {
		if relaunch != nil {
			relaunch(tag)
		}
		return tea.QuitMsg{}
	}
}

// downloading reports whether d is the download shown, rather than none
// or an older one.
func (m Model) downloading(d *download) bool {
	return m.offer != nil && m.offer.download == d
}

// stopDownload cancels the download, if one is running, as the TUI quits.
func (m Model) stopDownload() {
	if m.offer != nil && m.offer.download != nil {
		m.offer.download.cancel()
	}
}

// help is the keys that work in the Update dialog.
func (o updateOffer) help() []key.Binding {
	if o.download != nil {
		if o.cancelled || o.saving {
			return []key.Binding{keys.forceQuit}
		}
		if o.cancelling {
			yes := keys.confirm
			yes.SetHelp("y", "cancel the Update")
			no := keys.cancelConfirm
			no.SetHelp("n/esc", "keep downloading")
			return []key.Binding{yes, no, keys.forceQuit}
		}
		return []key.Binding{keys.cancelDownload, keys.forceQuit}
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
	if d := o.download; d != nil {
		progress := "Downloading " + d.tag + "…"
		if o.progress != nil {
			progress += " " + o.progress.amount()
		}
		if o.saving {
			progress = "Installed " + d.tag + ". Getting its Release Notes…"
		}
		switch {
		case o.cancelled:
			progress += "\n\nCancelling…"
		case o.cancelling:
			progress += "\n\n" + warningStyle.Render("Cancel the Update? (y/n)")
		}
		return dialogStyle.Render(progress)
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
