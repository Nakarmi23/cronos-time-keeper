// Package ui is the interactive terminal UI. Like the CLI, it is a thin
// adapter over the domain service and has no business rules of its own.
package ui

import (
	"context"
	"fmt"
	"image/color"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// pane is one of the Track view's panes that can take focus. Detail has no
// number and never takes focus.
type pane int

const (
	clientsPaneID pane = iota
	projectsPaneID
	entriesPaneID
	paneCount
)

var paneNames = [paneCount]string{"Clients", "Projects", "Entries"}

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
// holds Clients above Projects, the right one Entries above Detail, and a
// smaller terminal shows fewer of them (see tier). Forms, dialogs and
// alerts open as popups over it.
type Model struct {
	width      int
	height     int
	cfg        config.Config // the settings in use, which :set changes
	configPath string        // the config file :set saves to
	dateLayout string        // how dates are shown, from date_format
	focus      pane
	lastLeft   pane // the left column's pane last focused, for h
	clients    clientsPane
	projects   projectsPane
	entries    entriesPane
	dialog     *confirmDialog // open over the screen, taking every key
	helpOpen   bool           // whether the help popup is open, taking every key
	alert      *alert         // open over everything, taking every key
	command    *commandLine   // open in the hint bar, taking every key
	notices    []notice       // gathered from the panes and the root model, until delivered
	message    statusMessage  // news in the status bar, until its timer clears it
	// stripColor is the hint bar's strip, the terminal's background a
	// little faded towards its text, once the terminal says what that
	// background is.
	stripColor color.Color
	svc        *service.Service
	// clientProjects is a few of the selected Client's Projects, for
	// Detail, fetched for the Client with ID clientProjectsOf: 0 when none
	// are, or they may be out of date.
	clientProjects   service.ClientProjectsPreview
	clientProjectsOf int64
	// tickErr is the error the last tick met checking for changes, so it
	// is shown once.
	tickErr string
}

// New returns the root model over svc. cfg, loaded from the config file
// at configPath, fills in defaults for new items.
func New(svc *service.Service, cfg config.Config, configPath string) Model {
	m := Model{
		cfg:        cfg,
		configPath: configPath,
		svc:        svc,
	}
	var err error
	m.clients, err = newClientsPane(svc)
	m.noteErr(err)
	m.projects, err = newProjectsPane(svc)
	m.noteErr(err)
	m.applyConfig()
	m.previewClientProjects()
	return m
}

// applyConfig puts the settings in cfg to use, for the items added and
// the dates shown from now on.
func (m *Model) applyConfig() {
	layout, ok := dateLayouts[m.cfg.DateFormat]
	if !ok {
		layout = dateLayouts["iso"]
	}
	m.dateLayout = layout
	m.clients.defaultCurrency = m.cfg.DefaultCurrency
	m.projects.defaultCurrency = m.cfg.DefaultCurrency
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, tick())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := m.update(msg)
	// What the update changed, from the window size to a search, can
	// change how many rows each list has room for.
	m.fitLists()
	m.previewClientProjects()
	return m, tea.Batch(cmd, m.deliverNotices())
}

// previewClientProjects fetches a few of the selected Client's Projects
// for Detail, while it shows that Client, unless they are already fetched.
func (m *Model) previewClientProjects() {
	c, ok := m.clients.selected()
	if m.focus != clientsPaneID || !ok || c.ID == m.clientProjectsOf {
		return
	}
	preview, err := m.svc.PreviewClientProjects(context.Background(), c.ID, maxDetailProjects)
	if err != nil {
		m.noteErr(err)
		preview = service.ClientProjectsPreview{}
	}
	m.clientProjects, m.clientProjectsOf = preview, c.ID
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
	case statusExpiredMsg:
		if msg.id == m.message.id {
			// The id stays, so the next message's is new.
			m.message.text = ""
		}
		return m, nil
	case TickMsg:
		m.reloadIfChanged()
		return m, tick()
	case tea.MouseClickMsg:
		return m.click(msg.Mouse()), nil
	case tea.MouseWheelMsg:
		return m.wheel(msg.Mouse()), nil
	case tea.KeyPressMsg:
		if key.Matches(msg, keys.forceQuit) {
			return m, tea.Quit
		}
		if m.tier() == tooSmall {
			// Nothing a key does could be seen.
			return m, nil
		}
		if m.alert != nil {
			if key.Matches(msg, keys.acknowledge) {
				m.alert = nil
			}
			return m, nil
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
			return m.updateFocused(answer)
		}
		if m.command != nil {
			return m.updateCommand(msg)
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
			case key.Matches(msg, keys.nextPane):
				return m.focusOn((m.focus + 1) % paneCount), nil
			case key.Matches(msg, keys.prevPane):
				return m.focusOn((m.focus + paneCount - 1) % paneCount), nil
			case key.Matches(msg, keys.leftColumn):
				return m.focusOn(m.lastLeft), nil
			case key.Matches(msg, keys.rightColumn):
				return m.focusOn(entriesPaneID), nil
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
		return m.clients
	case projectsPaneID:
		return m.projects
	}
	return m.entries
}

// mode is what keys mean: on the command line while it is open, and in
// the focused pane otherwise.
func (m Model) mode() inputMode {
	if m.command != nil {
		return commandMode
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
		n = len(m.clients.picked())
	case projectsPaneID:
		n = len(m.projects.picked())
	}
	return fmt.Sprintf("%s (%d)", modeNames[mode], n)
}

// focusOn moves focus to p, remembering it if it is in the left column.
func (m Model) focusOn(p pane) Model {
	m.focus = p
	m.clients.scroll.cancelPending()
	m.projects.scroll.cancelPending()
	if p != entriesPaneID {
		m.lastLeft = p
	}
	return m
}

// updateFocused passes msg to the focused pane and applies the effects
// its update returns.
func (m Model) updateFocused(msg tea.Msg) (Model, tea.Cmd) {
	var (
		cmd tea.Cmd
		e   effects
	)
	switch m.focus {
	case clientsPaneID:
		m.clients, cmd, e = m.clients.Update(msg)
	case projectsPaneID:
		m.projects, cmd, e = m.projects.Update(msg)
	case entriesPaneID:
		m.entries, cmd, e = m.entries.Update(msg)
	}
	m.apply(m.focus, e)
	return m, cmd
}

// apply carries out the effects of an update of the pane from: it gathers
// the notices, opens the dialog asked for, fetches again what a write may
// have changed, and narrows the panes the narrowing reaches.
func (m *Model) apply(from pane, e effects) {
	m.notices = append(m.notices, e.notices...)
	if e.ask != nil {
		m.dialog = e.ask
	}
	switch e.wrote {
	case wroteClients:
		m.clientProjectsOf = 0
		p, _ := m.projects.selected()
		m.noteErr(m.projects.reload(p.ID))
		m.refreshEntries()
	case wroteProjects:
		// Clients lists only Client names, which no Project write changes,
		// so only Detail's preview needs fetching again.
		m.clientProjectsOf = 0
		m.refreshEntries()
	}
	m.narrow(from, e.narrow)
}

// narrow changes the narrowing as the pane from asks: a Client narrows
// Projects and Entries, a Project narrows Entries only, clearing in
// Projects clears both, and widening affects only Entries.
func (m *Model) narrow(from pane, intent narrowIntent) {
	switch {
	case from == clientsPaneID && (intent.act == narrowIn || intent.act == clearNarrowing):
		// The zero narrowing, on clearing, lets everything through.
		m.noteErr(m.projects.narrowTo(intent.to))
		m.entries.narrowing = intent.to
	case from == projectsPaneID && intent.act == narrowIn:
		m.entries.narrowing = intent.to
	case from == projectsPaneID && intent.act == clearNarrowing:
		m.noteErr(m.projects.clearNarrowing())
		m.entries.narrowing = narrowing{}
	case from == entriesPaneID && intent.act == widenNarrowing:
		m.entries.narrowing = m.entries.narrowing.widen()
	}
}

// refreshEntries fetches what Entries is narrowed to again, after Clients
// or Projects were written.
func (m *Model) refreshEntries() {
	n, err := m.entries.narrowing.refresh(m.svc)
	if err != nil {
		m.noteErr(err)
		return
	}
	m.entries.narrowing = n
}

// noteErr adds err, if any, to the notices to deliver.
func (m *Model) noteErr(err error) {
	if err != nil {
		m.notices = append(m.notices, notice{err.Error(), noticeError})
	}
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
	case m.focus == clientsPaneID && m.clients.editing():
		return popupStyle.Render(m.clients.formView())
	case m.focus == projectsPaneID && m.projects.editing():
		return popupStyle.Render(m.projects.formView())
	}
	return ""
}

// statusBar names the app and the view, with a slot for the running Timer,
// and any news at the right end, cut off where it doesn't fit.
func (m Model) statusBar() string {
	sep := dimStyle.Render(" · ")
	bar := appNameStyle.Render("Cronos") + sep + "Track" + sep + dimStyle.Render("No Timer")
	if text := m.message.text; text != "" {
		const gap = 3
		fill := gap
		if m.width > 0 {
			room := m.width - statusStyle.GetHorizontalPadding() - lipgloss.Width(bar) - gap
			text = ansi.Truncate(text, max(room, 0), "…")
			fill += max(room-lipgloss.Width(text), 0)
		}
		if text != "" {
			bar += strings.Repeat(" ", fill) + successStyle.Render(text)
		}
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
	case m.helpOpen:
		bindings = []key.Binding{keys.closeHelp}
	case m.dialog != nil:
		bindings = m.dialog.help()
	default:
		mode := m.mode()
		left = modeStyles[mode].Render(m.modeTag())
		bindings = m.focused().shortHelp()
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
	bindings := append(m.focused().fullHelp(), keys.focusPane, next, keys.prevPane, keys.column, keys.openCommand, keys.quit, keys.forceQuit)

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
