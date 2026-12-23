// Package ui is the interactive terminal UI. Like the CLI, it is a thin
// adapter over the domain service and has no business rules of its own.
package ui

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Nakarmi23/cronos-time-keeper/internal/build"
	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/update"
)

// pane is one of the Track view's panes that can take focus. Detail has no
// number and never takes focus. Messages shows the whole app's Messages,
// not the Track view's data.
type pane int

const (
	clientsPaneID pane = iota
	projectsPaneID
	entriesPaneID
	messagesPaneID
	paneCount
)

var paneNames = [paneCount]string{"Clients", "Projects", "Entries", "Messages"}

// inputMode is what a key press means: a command in normalMode and
// visualMode, where commands act on the rows selected, or text typed into
// the filter, a form or the command line in filterMode, insertMode and
// commandMode. The hint bar starts with it.
type inputMode int

const (
	normalMode inputMode = iota
	visualMode
	filterMode
	insertMode
	commandMode
)

var modeNames = [...]string{"NORMAL", "VISUAL", "FILTER", "INSERT", "COMMAND"}

// Model is the root Bubble Tea model: the Track view, with a status bar
// above two columns of panes and a hint bar below them. The left column
// holds Clients above Projects, the right one Entries above Detail and
// Messages, and a smaller terminal shows fewer of them (see tier). Forms,
// dialogs and alerts open as popups over it.
type Model struct {
	width        int
	height       int
	cfg          config.Config     // the settings in use, which :set changes
	configPath   string            // the config file :set saves to
	dateLayout   string            // how dates are shown, from date_format
	timeLayout   config.TimeLayout // how times of day are shown
	focus        pane
	lastLeft     pane             // the left column's pane last focused, for h
	lastRight    pane             // the right column's pane last focused, for l
	track        trackData        // the panes and what they are narrowed to
	dialog       *confirmDialog   // open over the screen, taking every key
	helpOpen     bool             // whether the help popup is open, taking every key
	alert        *alert           // open over everything, taking every key
	command      *commandLine     // open in the hint bar, taking every key
	timerForm    timerForm        // the Start or Stop popup, open over the panes, taking every key
	messages     []message        // gathered from the panes and the root model, until delivered
	history      messageHistory   // every Message delivered this session
	messagesPane messagesPane     // the Messages pane, showing history
	historyCache *historyCache    // history as last rendered, shared by copies of the model
	now          func() time.Time // the time, which tests set
	highlighted  int              // the batch drawn highlighted, by its id, or 0 for none
	highlight    int              // how many highlights have started, numbering their timers
	// stripColor is the hint bar's strip, the terminal's background a
	// little faded towards its text, once the terminal says what that
	// background is.
	stripColor color.Color
	svc        *service.Service
	// dataChanged checks whether the data changed elsewhere since it last
	// did, which tests replace.
	dataChanged func(context.Context) (bool, error)
	// tickErr is the error the last tick met checking for changes, so it
	// is shown once.
	tickErr string
	// timer is the running Timer, or nil when none runs.
	timer *service.Entry
	// timerTicking is whether a timerTickMsg is on its way, so only one
	// is at a time.
	timerTicking bool
	// updates is what checking for an Update needs; see WithUpdates.
	updates Updates
	// updater decides on Updates and Release Notes, or is nil when this
	// launch never checks.
	updater *update.Updater
	// offer is an Update found, waiting to be offered, offered, or
	// downloading, or nil for none.
	offer *updateOffer
	// notes is the Release Notes waiting to be shown, or shown, or nil
	// for none.
	notes *releaseNotes
}

// New returns the root model over svc. cfg, loaded from the config file
// at configPath, fills in defaults for new items. It opens on Entries,
// where most of the work happens, with the left column remembering
// Clients, for h.
func New(svc *service.Service, cfg config.Config, configPath string) Model {
	m := Model{
		cfg:          cfg,
		configPath:   configPath,
		svc:          svc,
		now:          time.Now,
		dataChanged:  svc.DataChanged,
		focus:        entriesPaneID,
		lastLeft:     clientsPaneID,
		lastRight:    entriesPaneID,
		historyCache: &historyCache{},
	}
	m.track, m.messages = newTrackData(svc)
	m.track.entries.now = m.now
	m.applyConfig()
	m.loadTimer()
	m.messages = append(m.messages, m.track.previewSelectedClient(m.focus)...)
	m.messages = append(m.messages, m.track.countWeek(m.now(), m.cfg.FirstWeekday())...)
	return m
}

// applyConfig puts the settings in cfg to use, for the items added and
// the dates and times shown from now on.
func (m *Model) applyConfig() {
	m.dateLayout = m.cfg.DateLayout()
	m.timeLayout = m.cfg.TimeLayout()
	m.track.clients.defaultCurrency = m.cfg.DefaultCurrency
	m.track.projects.defaultCurrency = m.cfg.DefaultCurrency
	m.track.entries.dateLayout = m.dateLayout
	m.track.entries.timeLayout = m.timeLayout
	m.track.clients.dateLayout, m.track.clients.timeLayout = m.dateLayout, m.timeLayout
	m.track.projects.dateLayout, m.track.projects.timeLayout = m.dateLayout, m.timeLayout
	m.track.entries.weekStart = m.cfg.FirstWeekday()
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, tick(), m.checkForUpdate(), m.checkReleaseNotes())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := m.update(msg)
	m = m.showPopup()
	// What the update changed, from the window size to a search, can
	// change how many rows each list has room for.
	m.fitLists()
	m = m.fitNotes()
	m.messages = append(m.messages, m.track.previewSelectedClient(m.focus)...)
	m.messages = append(m.messages, m.track.countWeek(m.now(), m.cfg.FirstWeekday())...)
	deliver := m.deliverMessages()
	// After delivering, so the pane follows what was just delivered, and
	// what it shows counts as seen.
	m.fitMessages()
	// Before returning m, so the returned model records the tick as due:
	// Go leaves unspecified whether m is read before or after a method
	// call in the same return statement.
	timerTick := m.scheduleTimerTick()
	return m, tea.Batch(cmd, deliver, timerTick)
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.stripColor = lipgloss.Darken(msg.Color, 0.08)
		if msg.IsDark() {
			m.stripColor = lipgloss.Lighten(msg.Color, 0.12)
		}
	case highlightExpiredMsg:
		if msg.id == m.highlight {
			m.highlighted = 0
		}
		return m, nil
	case TickMsg:
		m.reloadIfChanged()
		return m, tick()
	case timerTickMsg:
		m.timerTicking = false
		return m, nil
	case updateFoundMsg:
		return m.updateFound(msg), nil
	case releaseNotesMsg:
		m.notes = &releaseNotes{version: msg.version, markdown: msg.notes}
		return m, nil
	case updateProgressMsg:
		return m.downloadMoved(msg)
	case updateSavingMsg:
		return m.notesSaving(msg)
	case updateAppliedMsg:
		return m.updateApplied(msg)
	case tea.MouseClickMsg:
		return m.click(msg.Mouse()), nil
	case tea.MouseWheelMsg:
		return m.wheel(msg.Mouse()), nil
	case tea.KeyPressMsg:
		if key.Matches(msg, keys.forceQuit) {
			m.stopDownload()
			return m, tea.Quit
		}
		if m.tier() == tooSmall {
			// Nothing a key does could be seen.
			return m, nil
		}
		if m.alert != nil {
			if key.Matches(msg, keys.acknowledge) {
				for _, n := range m.alert.numbers {
					m.history.acknowledge(n)
				}
				m.alert = nil
			}
			return m, nil
		}
		if m.notes != nil && m.notes.open {
			return m.releaseNotesShown(msg), nil
		}
		if m.offer != nil && m.offer.open {
			return m.updateOffered(msg)
		}
		if m.helpOpen {
			m.helpOpen = !key.Matches(msg, keys.closeHelp)
			return m, nil
		}
		if m.dialog != nil {
			dialog, answer, done := m.dialog.Update(msg)
			if !done {
				m.dialog = &dialog
				return m, nil
			}
			m.dialog = nil
			if c, ok := answer.(continueEntryMsg); ok {
				if !c.confirmed {
					return m, nil
				}
				return m.continueEntry(c.entry)
			}
			return m.updateFocused(answer)
		}
		if m.command != nil {
			return m.updateCommand(msg)
		}
		if m.timerForm != nil {
			return m.updateTimerForm(msg)
		}
		if m.mode() == visualMode && key.Matches(msg, keys.help) {
			m.helpOpen = true
			return m, nil
		}
		if m.mode() == normalMode {
			switch {
			case key.Matches(msg, keys.quit):
				return m, tea.Quit
			case key.Matches(msg, keys.help):
				m.helpOpen = true
				return m, nil
			case key.Matches(msg, keys.stopTimer):
				return m.stopTimer()
			case key.Matches(msg, keys.clearAllNarrowing):
				if m.track.narrowed() {
					m.messages = append(m.messages, m.track.narrow(m.focus, narrowIntent{act: clearAllNarrowing})...)
				}
				return m, nil
			case key.Matches(msg, keys.startTimer):
				return m.openStart()
			case key.Matches(msg, keys.continueEntry) && m.focus == entriesPaneID:
				if e, ok := m.track.entries.continuable(); ok {
					return m.askContinue(e), nil
				}
				return m, nil
			case key.Matches(msg, keys.openCommand):
				c, cmd := newCommandLine()
				m.command = &c
				return m, cmd
			case key.Matches(msg, keys.focusClients):
				return m.focusOn(clientsPaneID), nil
			case key.Matches(msg, keys.focusProjects):
				return m.focusOn(projectsPaneID), nil
			case key.Matches(msg, keys.focusEntries):
				return m.focusOn(entriesPaneID), nil
			case key.Matches(msg, keys.focusMessages):
				return m.focusOn(messagesPaneID), nil
			case key.Matches(msg, keys.nextPane):
				return m.focusOn((m.focus + 1) % paneCount), nil
			case key.Matches(msg, keys.prevPane):
				return m.focusOn((m.focus + paneCount - 1) % paneCount), nil
			case key.Matches(msg, keys.leftColumn):
				return m.focusOn(m.lastLeft), nil
			case key.Matches(msg, keys.rightColumn):
				return m.focusOn(m.lastRight), nil
			}
		}
	}
	if m.command != nil {
		// Such as the cursor blinking.
		c := *m.command
		var inputCmd, cmd tea.Cmd
		c.input, inputCmd = c.input.Update(msg)
		m.command = &c
		m, cmd = m.updateFocused(msg)
		return m, tea.Batch(inputCmd, cmd)
	}
	if m.timerForm != nil {
		// Such as the cursor blinking.
		return m.updateTimerForm(msg)
	}
	return m.updateFocused(msg)
}

// keyedPane is what every pane declares about its keys: what they mean
// now, and its short and full lists of them.
type keyedPane interface {
	inputMode() inputMode
	shortHelp() []key.Binding
	fullHelp() []key.Binding
}

// focused is the focused pane, for what it declares about its keys.
func (m Model) focused() keyedPane {
	switch m.focus {
	case clientsPaneID:
		return m.track.clients
	case projectsPaneID:
		return m.track.projects
	case messagesPaneID:
		return m.messagesPane
	}
	return m.track.entries
}

// mode is what keys mean: on the command line or in the Start or Stop
// popup while one is open, and in the focused pane otherwise.
func (m Model) mode() inputMode {
	switch {
	case m.command != nil:
		return commandMode
	case m.timerForm != nil:
		return insertMode
	}
	return m.focused().inputMode()
}

// modeTag is the mode's name for the hint bar, with how many rows are
// selected in visualMode, as in "VISUAL (3)".
func (m Model) modeTag() string {
	mode := m.mode()
	if mode != visualMode {
		return modeNames[mode]
	}
	n := 0
	switch m.focus {
	case clientsPaneID:
		n = len(m.track.clients.picked())
	case projectsPaneID:
		n = len(m.track.projects.picked())
	case entriesPaneID:
		n = len(m.track.entries.picked())
	}
	return fmt.Sprintf("%s (%d)", modeNames[mode], n)
}

// focusOn moves focus to p, remembering it as its column's last.
func (m Model) focusOn(p pane) Model {
	m.focus = p
	m.track.clients.scroll.cancelPending()
	m.track.projects.scroll.cancelPending()
	m.track.entries.scroll.cancelPending()
	m.messagesPane.cancelPending()
	if m.inRightColumn() {
		m.lastRight = p
	} else {
		m.lastLeft = p
	}
	return m
}

// inRightColumn reports whether the focused pane is in the right column:
// Entries or Messages.
func (m Model) inRightColumn() bool {
	return m.focus == entriesPaneID || m.focus == messagesPaneID
}

// updateFocused passes msg to the focused pane and carries out the
// effects its update returns: it gathers the messages, opens the dialog
// asked for, and leaves the rest to the Track view's data.
func (m Model) updateFocused(msg tea.Msg) (Model, tea.Cmd) {
	var (
		cmd tea.Cmd
		e   effects
	)
	switch m.focus {
	case clientsPaneID:
		m.track.clients, cmd, e = m.track.clients.Update(msg)
	case projectsPaneID:
		m.track.projects, cmd, e = m.track.projects.Update(msg)
	case entriesPaneID:
		m.track.entries, cmd, e = m.track.entries.Update(msg)
	case messagesPaneID:
		m.messagesPane, cmd = m.messagesPane.Update(msg)
	}
	m.messages = append(m.messages, e.messages...)
	if e.ask != nil {
		m.dialog = e.ask
	}
	m.messages = append(m.messages, m.track.apply(m.focus, e)...)
	if e.wrote != wroteNothing {
		// The write may have renamed the Timer's Project or Client.
		m.loadTimer()
	}
	return m, cmd
}

func (m Model) View() tea.View {
	content := m.screen()
	if form := m.form(); form != "" {
		content = overlay(content, form, m.width, m.height)
	}
	switch {
	case m.tier() == tooSmall:
		content = m.tooSmallView()
	case m.alert != nil:
		content = overlay(content, m.alert.View(m.popupTextWidth()), m.width, m.height)
	case m.notes != nil && m.notes.open:
		content = overlay(content, m.releaseNotesView(), m.width, m.height)
	case m.offer != nil && m.offer.open:
		content = overlay(content, m.offer.View(m.buttonStyle()), m.width, m.height)
	case m.dialog != nil:
		content = overlay(content, m.dialog.View(m.popupTextWidth(), m.buttonStyle()), m.width, m.height)
	case m.helpOpen:
		content = overlay(content, m.helpPopup(), m.width, m.height)
	}

	v := tea.NewView(content)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

// maxPopupTextWidth is the widest the text of a dialog or alert gets, a
// comfortable line.
const maxPopupTextWidth = 60

// popupTextWidth is how wide the text of a dialog or alert can be:
// maxPopupTextWidth, or less in a narrow terminal.
func (m Model) popupTextWidth() int {
	if m.width == 0 {
		return maxPopupTextWidth
	}
	return max(min(maxPopupTextWidth, m.width-12), 10)
}

// form is the focused pane's add or edit form in a popup, or "" when none
// is open.
func (m Model) form() string {
	switch {
	case m.timerForm != nil:
		return popupStyle.Render(m.timerForm.View())
	case m.focus == clientsPaneID && m.track.clients.editing():
		return popupStyle.Render(m.track.clients.formView())
	case m.focus == projectsPaneID && m.track.projects.editing():
		return popupStyle.Render(m.track.projects.formView())
	case m.focus == entriesPaneID && m.track.entries.editing():
		return popupStyle.Render(m.track.entries.formView())
	}
	return ""
}

// statusBar names the app and the view, then the running Timer or
// "No Timer", and, while any Messages are unseen, an unread badge at the
// right end counting them, as in "● 3", coloured by the most serious of
// them. The Timer is cut short with "…" so the bar never wraps and the
// badge always shows.
func (m Model) statusBar() string {
	sep := dimStyle.Render(" · ")
	bar := appNameStyle.Render("Cronos") + sep + "Track" + sep
	if m.updates.Build == build.Development {
		bar = appNameStyle.Render("Cronos") + " " + dimStyle.Render("dev") + sep + "Track" + sep
	}
	timer := m.timerStatus()
	badge := ""
	if kind, ok := m.history.worstUnseen(); ok {
		badge = badgeStyles[kind].Render(fmt.Sprintf("● %d", m.history.unseen()))
	}
	if m.width == 0 {
		bar += timer
		if badge != "" {
			bar += " " + badge
		}
		return statusStyle.Render(bar)
	}
	// The room left of the badge, with a space before it.
	room := m.width - statusStyle.GetHorizontalPadding() - lipgloss.Width(bar)
	if badge != "" {
		room -= lipgloss.Width(badge) + 1
	}
	timer = ansi.Truncate(timer, max(room, 0), "…")
	bar += timer
	if badge != "" {
		bar += strings.Repeat(" ", max(room-lipgloss.Width(timer), 0)+1) + badge
	}
	return statusStyle.Render(bar)
}

// hintBar is one line laid out like vim's lualine: a block naming the
// mode, coloured by it, the few keys most worth knowing in the focused
// pane on a strip filling the width, and, where ? isn't text, a block for
// ? help. Keys that don't fit are cut off, but never ? help. An open popup
// has no mode and shows only its own keys. The command line, like vim's,
// is on the terminal's own background, after its mode block.
func (m Model) hintBar() string {
	var left, right string
	var bindings []key.Binding
	switch {
	case m.command != nil:
		bar := modeStyles[commandMode].Render(modeNames[commandMode]) + " " + m.command.View()
		if m.width > 0 {
			bar = ansi.Truncate(bar, m.width, "…")
		}
		return bar
	case m.alert != nil:
		bindings = m.alert.help()
	case m.notes != nil && m.notes.open:
		bindings = m.notes.help()
	case m.offer != nil && m.offer.open:
		bindings = m.offer.help()
	case m.helpOpen:
		bindings = []key.Binding{keys.closeHelp}
	case m.dialog != nil:
		bindings = m.dialog.help()
	default:
		mode := m.mode()
		left = modeStyles[mode].Render(m.modeTag())
		bindings = m.focused().shortHelp()
		switch {
		case m.timerForm != nil:
			bindings = m.timerForm.help()
		case mode == normalMode && !slices.ContainsFunc(bindings, isStartTimer):
			// After the pane's own keys, so a narrow bar keeps those.
			bindings = append(bindings, keys.startTimer)
		}
		if mode == normalMode || mode == visualMode {
			right = modeStyles[mode].Render(keys.help.Help().Key + " " + keys.help.Help().Desc)
		}
	}

	// The strip has a space of padding at each end, and is filled out to
	// the width, or just padded before the width is known.
	width := max(m.width-lipgloss.Width(left)-lipgloss.Width(right)-2, 0)
	if m.width == 0 {
		width = -1
	}
	strip, keyStyle := m.stripStyles()
	middle := fitHints(bindings, width, strip, keyStyle)
	fill := 1 + max(width-lipgloss.Width(middle), 0)
	return left + strip.Render(" ") + middle + strip.Render(strings.Repeat(" ", fill)) + right
}

// stripStyles is how the hint bar's strip is drawn, and the keys on it:
// in stripColor, with the keys in the accent colour, or in reverse video,
// with the keys in bold, until the terminal says what its background is,
// as that reads in any theme.
func (m Model) stripStyles() (strip, keys lipgloss.Style) {
	if m.stripColor == nil {
		strip = lipgloss.NewStyle().Reverse(true)
		return strip, strip.Bold(true)
	}
	strip = lipgloss.NewStyle().Background(m.stripColor)
	return strip, strip.Bold(true).Foreground(accentColor)
}

// buttonStyle is how a button without focus is drawn: filled with
// stripColor, which is faint but reads in any theme, once the terminal
// says what its background is, and as plain text until then.
func (m Model) buttonStyle() lipgloss.Style {
	if m.stripColor == nil {
		return buttonStyle
	}
	return buttonStyle.Background(m.stripColor)
}

// isStartTimer is whether b is s, keys.startTimer, which the hint bar and
// help popup show in every pane that doesn't show it already.
func isStartTimer(b key.Binding) bool {
	return b.Help().Key == keys.startTimer.Help().Key
}

// fitHints lists bindings as "key action" pairs in width columns, in
// style with the keys in keyStyle: from the first that doesn't fit, they
// are left out for an ellipsis, if that fits. With a negative width, all
// fit.
func fitHints(bindings []key.Binding, width int, style, keyStyle lipgloss.Style) string {
	sep := style.Render(" • ")
	line := ""
	for _, b := range bindings {
		item := keyStyle.Render(b.Help().Key) + style.Render(" "+b.Help().Desc)
		if line != "" {
			item = sep + item
		}
		if width >= 0 && lipgloss.Width(line+item) > width {
			tail := style.Render("…")
			if line != "" {
				tail = style.Render(" …")
			}
			if lipgloss.Width(line+tail) <= width {
				line += tail
			}
			break
		}
		line += item
	}
	return line
}

// helpPopup is the help popup: every key for the focused pane, then the
// keys that work in every pane, one per line.
func (m Model) helpPopup() string {
	next := keys.nextPane
	next.SetHelp("tab", strings.ToLower(paneNames[(m.focus+1)%paneCount]))
	bindings := append(m.focused().fullHelp(), keys.focusPane, next, keys.prevPane, keys.column)
	if !slices.ContainsFunc(bindings, isStartTimer) {
		bindings = append(bindings, keys.startTimer)
	}
	bindings = append(bindings, keys.stopTimer)
	if m.mode() == normalMode && m.track.narrowed() {
		bindings = append(bindings, keys.clearAllNarrowing)
	}
	bindings = append(bindings, keys.openCommand, keys.quit, keys.forceQuit)

	keyWidth := 0
	for _, b := range bindings {
		keyWidth = max(keyWidth, lipgloss.Width(b.Help().Key))
	}
	lines := []string{headerStyle.Render(paneNames[m.focus] + " keys"), ""}
	for _, b := range bindings {
		k := b.Help().Key
		lines = append(lines, helpKeyStyle.Render(k)+strings.Repeat(" ", keyWidth-lipgloss.Width(k)+2)+b.Help().Desc)
	}
	return popupStyle.Render(strings.Join(lines, "\n"))
}
