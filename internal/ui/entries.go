package ui

import (
	"context"
	"fmt"
	"image/color"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/timeinput"
)

// entriesPane lists every Entry inside its narrowing, newest first, under
// a header for each day with the day's total, and the running Timer
// pinned above them. Its cursor is only ever on an Entry, never a header.
type entriesPane struct {
	svc        *service.Service
	dateLayout string       // how a day's header shows its date, from date_format
	weekStart  time.Weekday // the first day of the week, for the week's total

	mode      listMode
	narrowing narrowing
	entries   []service.Entry // as loaded for the narrowing, newest first, before the search
	search    textinput.Model
	scroll    scroller // the cursor, an index into items(), and the items in view
}

// entryItemHeight is how many lines each item of the Entries list takes:
// an Entry's two lines, or a day's header over a rule, and a blank line
// after either. Every item is as tall, so the list scrolls by items.
const entryItemHeight = 3

// entryItem is an item of the Entries list: an Entry, or the header of
// the day that the Entries below it started on.
type entryItem struct {
	entry *service.Entry // nil for a day's header
	day   time.Time      // the local midnight starting the day
	// pinned is whether entry is the running Timer, pinned above the days.
	pinned bool
	// dayEntries is a header's day's Entries, for its total, the Timer
	// included.
	dayEntries []service.Entry
}

// newEntriesPane is the pane over svc, with every Entry loaded.
func newEntriesPane(svc *service.Service) (entriesPane, error) {
	search := textinput.New()
	search.Prompt = "/"
	search.Placeholder = "description, project or client"
	t := entriesPane{svc: svc, search: search, weekStart: time.Monday}
	return t, t.reload(0)
}

// inputMode is what keys mean in the pane.
func (t entriesPane) inputMode() inputMode {
	return t.mode.inputMode()
}

// filter is what ListEntries is asked for under the narrowing.
func (t entriesPane) filter() service.EntryFilter {
	n := t.narrowing
	switch {
	case n.project != nil:
		return service.EntryFilter{ProjectID: n.project.ID}
	case n.to == narrowPersonal:
		return service.EntryFilter{Personal: true}
	case n.to == narrowClient:
		return service.EntryFilter{ClientID: n.client.ID}
	}
	return service.EntryFilter{}
}

// reload fetches the Entries again and puts the cursor on the Entry with
// id, if it is still listed.
func (t *entriesPane) reload(id int64) error {
	entries, err := t.svc.ListEntries(context.Background(), t.filter())
	if err != nil {
		return err
	}
	t.entries = entries
	t.cursorTo(id)
	return nil
}

// reloadKeeping is reload keeping the cursor on the Entry it is on.
func (t *entriesPane) reloadKeeping() error {
	e, _ := t.selected()
	return t.reload(e.ID)
}

// narrowTo narrows the pane to n, keeping the cursor on its Entry if it
// is still listed.
func (t *entriesPane) narrowTo(n narrowing) error {
	t.narrowing = n
	return t.reloadKeeping()
}

// cursorTo puts the cursor on the Entry with id, if it is listed, then
// on an Entry near where it was.
func (t *entriesPane) cursorTo(id int64) {
	items := t.items()
	for i, l := range items {
		if l.entry != nil && l.entry.ID == id {
			t.scroll.moveTo(i)
			break
		}
	}
	t.fitTo(items, t.scroll.height)
}

// visible is the loaded Entries whose Description, Project or Client
// name matches the search, ignoring case.
func (t entriesPane) visible() []service.Entry {
	query := strings.ToLower(strings.TrimSpace(t.search.Value()))
	if query == "" {
		return t.entries
	}
	var matches []service.Entry
	for _, e := range t.entries {
		names := []string{e.Description}
		if p := e.Project; p != nil {
			names = append(names, p.Name)
			if p.Client != nil {
				names = append(names, p.Client.Name)
			}
		}
		for _, name := range names {
			if strings.Contains(strings.ToLower(name), query) {
				matches = append(matches, e)
				break
			}
		}
	}
	return matches
}

// items lays out the visible Entries: the running Timer pinned first,
// then each day's header followed by its Entries, newest first.
func (t entriesPane) items() []entryItem {
	visible := t.visible()
	var items []entryItem
	for i := range visible {
		if visible[i].Running() {
			items = append(items, entryItem{entry: &visible[i], day: startDay(visible[i]), pinned: true})
		}
	}
	header := -1
	for i := range visible {
		e := &visible[i]
		day := startDay(*e)
		if header < 0 || !items[header].day.Equal(day) {
			header = len(items)
			items = append(items, entryItem{day: day})
		}
		items[header].dayEntries = append(items[header].dayEntries, *e)
		if !e.Running() {
			items = append(items, entryItem{entry: e, day: day})
		}
	}
	// A day with only the Timer has no Entries under its header.
	shown := items[:0]
	for i, l := range items {
		if l.entry == nil && (i+1 == len(items) || items[i+1].entry == nil) {
			continue
		}
		shown = append(shown, l)
	}
	return shown
}

// startDay is the local midnight starting the day e started on, which it
// belongs to even when it runs past midnight.
func startDay(e service.Entry) time.Time {
	y, m, d := e.Start.Local().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// selected is the Entry under the cursor.
func (t entriesPane) selected() (service.Entry, bool) {
	items := t.items()
	if c := t.scroll.cursor; c < len(items) && items[c].entry != nil {
		return *items[c].entry, true
	}
	return service.Entry{}, false
}

func (t entriesPane) Update(msg tea.Msg) (entriesPane, tea.Cmd, effects) {
	if t.mode == searching {
		return t.updateSearch(msg)
	}
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return t, nil, effects{}
	}
	items := t.items()
	before := t.scroll.cursor
	if t.scroll.update(press, len(items)) {
		t.snap(items, t.scroll.cursor-before)
		return t, nil, effects{}
	}
	var e effects
	switch {
	case key.Matches(press, keys.search):
		t.mode = searching
		return t, t.search.Focus(), effects{}
	case key.Matches(press, keys.clearSearch):
		t.search.SetValue("")
		t.cursorTo(t.selectedID(items))
	case key.Matches(press, keys.clearNarrowing):
		e.narrow = narrowIntent{act: widenNarrowing}
	}
	return t, nil, e
}

// selectedID is the ID of the Entry under the cursor in items, or 0.
func (t entriesPane) selectedID(items []entryItem) int64 {
	if c := t.scroll.cursor; c < len(items) && items[c].entry != nil {
		return items[c].entry.ID
	}
	return 0
}

func (t entriesPane) updateSearch(msg tea.Msg) (entriesPane, tea.Cmd, effects) {
	if press, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(press, keys.acceptSearch):
			t.mode = browsing
			t.search.Blur()
			return t, nil, effects{}
		case key.Matches(press, keys.clearSearch):
			t.mode = browsing
			t.search.Blur()
			t.search.SetValue("")
			t.scroll.moveTo(0)
			return t, nil, effects{}
		}
	}
	before := t.search.Value()
	var cmd tea.Cmd
	t.search, cmd = t.search.Update(msg)
	if t.search.Value() != before {
		t.scroll.moveTo(0)
	}
	return t, cmd, effects{}
}

// snap moves the cursor off a header onto the nearest Entry, looking dir
// first (down when it is 0), and scrolls the header of the cursor's day
// into view when it is just above the window.
func (t *entriesPane) snap(items []entryItem, dir int) {
	if len(items) == 0 {
		return
	}
	step := 1
	if dir < 0 {
		step = -1
	}
	c := t.scroll.cursor
	for _, s := range []int{step, -step} {
		for i := c; i >= 0 && i < len(items); i += s {
			if items[i].entry != nil {
				t.scroll.cursor = i
				t.scroll.fit(len(items), t.scroll.height)
				if above := t.scroll.cursor - 1; above >= 0 && items[above].entry == nil &&
					t.scroll.offset > above && t.scroll.height > 1 {
					t.scroll.offset = above
				}
				return
			}
		}
	}
}

// fit scrolls the list to fit a pane with room for content height lines
// tall, as many items as fit whole.
func (t *entriesPane) fit(height int) {
	t.fitTo(t.items(), max(listRows(height, t.above(), nil, false)/entryItemHeight, 1))
}

// fitTo scrolls items into a window height items tall, keeping the
// cursor on an Entry.
func (t *entriesPane) fitTo(items []entryItem, height int) {
	t.scroll.fit(len(items), height)
	if c := t.scroll.cursor; c < len(items) && items[c].entry == nil {
		t.snap(items, 1)
	}
}

// click moves the cursor to the Entry on line of the pane's content, if
// one is on that line.
func (t *entriesPane) click(_, line int) {
	for _, section := range t.above() {
		line -= lipgloss.Height(section) + 1
	}
	items := t.items()
	from, to := t.scroll.window(len(items))
	if r := from + line/entryItemHeight; line >= 0 && r < to && items[r].entry != nil {
		t.scroll.moveTo(r)
	}
}

// wheel scrolls the list by about n lines down, or up when n is negative:
// by whole items, at least one.
func (t *entriesPane) wheel(n int) {
	step := max(abs(n)/entryItemHeight, 1)
	if n < 0 {
		step = -step
	}
	items := t.items()
	t.scroll.scrollBy(step, len(items))
	if c := t.scroll.cursor; c < len(items) && items[c].entry == nil {
		// The cursor was pushed to the window's edge the wheel turned
		// towards, so further that way stays in the window.
		t.snap(items, step)
	}
}

// abs is n without its sign.
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// position is the footer for the pane, such as "3 of 12", counting
// Entries only.
func (t entriesPane) position() string {
	items := t.items()
	n, at := 0, 0
	for i, l := range items {
		if l.entry == nil {
			continue
		}
		n++
		if i <= t.scroll.cursor {
			at = n
		}
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%d of %d", at, n)
}

// title is the pane's title: its narrowing's breadcrumb, then how long
// its Entries this week, from weekStart, come to by now, whatever the
// search.
func (t entriesPane) title(now time.Time) string {
	from := timeinput.WeekStart(now, t.weekStart)
	to := from.AddDate(0, 0, 7)
	var total time.Duration
	for _, e := range t.entries {
		if !e.Start.Before(from) && e.Start.Before(to) {
			total += e.Duration(now)
		}
	}
	return t.narrowing.breadcrumb("[3] Entries") + " · week " + formatElapsed(total)
}

// shortHelp is the few keys most worth showing in the hint bar.
func (t entriesPane) shortHelp() []key.Binding {
	if t.mode == searching {
		return []key.Binding{keys.acceptSearch, keys.clearSearch}
	}
	// Starting a Timer is what the pane is for, so it comes first.
	bindings := []key.Binding{t.startHelp(), keys.search}
	if n, ok := t.narrowingHelp(); ok {
		bindings = append(bindings, n)
	}
	return bindings
}

// fullHelp is every key that applies to what is on screen, for the help
// popup.
func (t entriesPane) fullHelp() []key.Binding {
	if t.mode == searching {
		return t.shortHelp()
	}
	bindings := append(motionHelp(), t.startHelp(), keys.search)
	if n, ok := t.narrowingHelp(); ok {
		bindings = append(bindings, n)
	}
	if t.search.Value() != "" {
		bindings = append(bindings, keys.clearSearch)
	}
	return bindings
}

// continuable is the Entry under the cursor, if it has ended, so s
// continues it.
func (t entriesPane) continuable() (service.Entry, bool) {
	e, ok := t.selected()
	return e, ok && !e.Running()
}

// startHelp is what s does: continue the Entry under the cursor, or start
// a Timer from the Start popup.
func (t entriesPane) startHelp() key.Binding {
	if _, ok := t.continuable(); ok {
		return keys.continueEntry
	}
	return keys.startTimer
}

// narrowingHelp is what x does, if anything: widen a Project's narrowing
// to its Client or Personal, or clear any other.
func (t entriesPane) narrowingHelp() (key.Binding, bool) {
	switch {
	case t.narrowing.project != nil:
		widen := keys.clearNarrowing
		widen.SetHelp("x", "widen to "+t.narrowing.widen().label())
		return widen, true
	case t.narrowing.on():
		return keys.clearNarrowing, true
	}
	return key.Binding{}, false
}

// above is what the pane shows above its list.
func (t entriesPane) above() []string {
	if t.mode == searching || t.search.Value() != "" {
		return []string{t.search.View()}
	}
	return nil
}

// View is the pane's content, width columns wide, with the times worked
// out by now and the cursor's item filled with fill, if the terminal said
// what that is.
func (t entriesPane) View(width int, now time.Time, fill color.Color) string {
	items := t.items()
	if len(items) == 0 {
		return stackList(t.above(), dimStyle.Render(wrap(t.empty(), width)), nil)
	}
	cursor := t.scroll.cursor
	if t.mode == searching {
		cursor = -1
	}
	from, to := t.scroll.window(len(items))
	var lines []string
	for i := from; i < to; i++ {
		if items[i].entry == nil {
			lines = append(lines, t.headerItem(items[i], width, now)...)
		} else {
			lines = append(lines, entryCard(items[i], width, now, i == cursor, fill)...)
		}
		lines = append(lines, "")
	}
	return stackList(t.above(), strings.Join(lines, "\n"), nil)
}

// empty is what the pane says when it lists nothing.
func (t entriesPane) empty() string {
	query := strings.TrimSpace(t.search.Value())
	switch {
	case len(t.entries) > 0:
		return fmt.Sprintf("No Entries match %q. Press esc to clear the search.", query)
	case t.narrowing.project != nil:
		return fmt.Sprintf("No Entries for %q yet. Press s to start a Timer, or x to widen to %s.",
			t.narrowing.label(), t.narrowing.widen().label())
	case t.narrowing.on():
		return fmt.Sprintf("No Entries for %q yet. Press s to start a Timer, or x to show every Entry.", t.narrowing.label())
	}
	return "No Entries yet. Press s to start a Timer, or n to add an Entry."
}

// headerItem is a day's header: its weekday and date, after "Today" or
// "Yesterday" where they apply, and on the right the day's total by now,
// over a dim rule.
func (t entriesPane) headerItem(l entryItem, width int, now time.Time) []string {
	label := l.day.Format("Mon ") + l.day.Format(t.dateLayout)
	switch y, m, d := now.Local().Date(); {
	case l.day.Equal(time.Date(y, m, d, 0, 0, 0, 0, time.Local)):
		label = "Today · " + label
	case l.day.Equal(time.Date(y, m, d-1, 0, 0, 0, 0, time.Local)):
		label = "Yesterday · " + label
	}
	var total time.Duration
	for _, e := range l.dayEntries {
		total += e.Duration(now)
	}
	return []string{
		spread(headerStyle.Render(label), headerStyle.Render(formatElapsed(total)), width, lipgloss.NewStyle()),
		dimStyle.Render(strings.Repeat("─", width)),
	}
}

// entryCard is an Entry's two lines, beside a bar: its Description and,
// on the right, its duration by now; then, dim, its Client and Project,
// its times, and "$ billable" when it is Billable. The running Timer is
// marked with ● and runs until now. The cursor's card has the cursor's
// bar and is filled with fill.
func entryCard(l entryItem, width int, now time.Time, cursor bool, fill color.Color) []string {
	e := *l.entry
	base, nameStyle, metaStyle, bar := lipgloss.NewStyle(), lipgloss.NewStyle(), dimStyle, dimStyle.Render("┃")
	switch {
	case cursor:
		nameStyle, bar = selectedStyle, selectedStyle.Render("▌")
		if fill != nil {
			base, nameStyle, metaStyle = base.Background(fill), nameStyle.Background(fill), metaStyle.Background(fill)
		}
	case l.pinned:
		bar = successStyle.Render("┃")
	}
	name := nameStyle.Render(e.Description)
	if e.Description == "" {
		name = metaStyle.Render("(no description)")
	}
	if l.pinned {
		name = successStyle.Inherit(base).Render("● ") + name
	}
	duration := headerStyle.Inherit(base).Render(formatElapsed(e.Duration(now)))

	end := "now"
	if e.End != nil {
		end = e.End.Local().Format("15:04")
	}
	details := metaStyle.Render(timerProject(e) + " · " + e.Start.Local().Format("15:04") + " – " + end)
	if e.Billable {
		details += metaStyle.Render(" · ") + successStyle.Inherit(base).Render("$ billable")
	}

	// After the bar and a space, so durations line up with day totals.
	body := width - 2
	return []string{
		bar + base.Render(" ") + spread(name, duration, body, base),
		bar + base.Render(" ") + spread(details, "", body, base),
	}
}

// spread is left and right on a line width columns wide, with left cut
// off with an ellipsis when they don't both fit, and the gap between them
// in style.
func spread(left, right string, width int, style lipgloss.Style) string {
	room := max(width-lipgloss.Width(right)-1, 1)
	if right == "" {
		room = max(width, 1)
	}
	left = ansi.Truncate(left, room, "…")
	gap := max(width-lipgloss.Width(left)-lipgloss.Width(right), 0)
	if right != "" {
		gap = max(gap, 1)
	}
	return left + style.Render(strings.Repeat(" ", gap)) + right
}
