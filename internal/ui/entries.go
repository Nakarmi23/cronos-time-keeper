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

	"github.com/Nakarmi23/cronos-time-keeper/internal/config"
	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
	"github.com/Nakarmi23/cronos-time-keeper/internal/timeinput"
)

// entriesPane lists every Entry inside its narrowing, newest first, under
// a header for each day with the day's total, and the running Timer
// pinned above them. Its cursor is only ever on an Entry, never a header.
type entriesPane struct {
	svc        *service.Service
	dateLayout string            // how a day's header shows its date, from date_format
	timeLayout config.TimeLayout // how an Entry's times are shown
	weekStart  time.Weekday      // the first day of the week, for the week's total
	// loads counts the times the Entries were fetched, so what is worked
	// out from Entries elsewhere knows when to be worked out again.
	loads int
	// now is the time, which the root model sets, for reading the dates
	// and times typed into the form.
	now func() time.Time

	mode      listMode
	narrowing narrowing
	entries   []service.Entry // as loaded for the narrowing, newest first, before the search
	search    textinput.Model
	scroll    scroller // the cursor, an index into items(), and the items in view
	// room is how many lines the list has, as of the last fit.
	room      int
	selection selection  // the Entries picked while selecting
	form      *entryForm // the add or edit form, set when it opens: held by pointer, as Bubble Tea copies the model on every update
	// move is the popup picking where to move the Entries selected, while
	// it is open; the add and edit form is open otherwise while editing.
	move *moveForm
}

// deleteEntriesMsg answers the question whether to delete the Entries
// selected in visual mode.
type deleteEntriesMsg struct {
	entries   []service.Entry
	confirmed bool
}

// deleteEntryMsg answers the question whether to delete entry.
type deleteEntryMsg struct {
	entry     service.Entry
	confirmed bool
}

// saveEntryMsg answers the question whether to save the form despite the
// warnings saving it brings. Either way, the form stays open until it is
// saved.
type saveEntryMsg struct {
	confirmed bool
}

// entryItemHeight is how many lines the tallest item of the Entries list
// takes: an Entry's two lines and a blank line after. A day's header is a
// line shorter, its rule straight above its first Entry.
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

// height is how many lines the item takes, with the blank line after an
// Entry.
func (item entryItem) height() int {
	if item.entry == nil {
		return entryItemHeight - 1
	}
	return entryItemHeight
}

// newEntriesPane is the pane over svc, with every Entry loaded.
func newEntriesPane(svc *service.Service) (entriesPane, error) {
	search := textinput.New()
	search.Prompt = "/"
	search.Placeholder = "description, project or client"
	t := entriesPane{svc: svc, search: search, weekStart: time.Monday, now: time.Now}
	return t, t.reload(0)
}

// editing is whether the add or edit form is open.
func (t entriesPane) editing() bool {
	return t.mode == editing
}

func (t entriesPane) formView() string {
	if t.move != nil {
		return t.move.View()
	}
	return t.form.View()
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
	case n.to == narrowNoProject:
		return service.EntryFilter{NoProject: true}
	}
	return service.EntryFilter{}
}

// reload fetches the Entries again and puts the cursor on the Entry with
// id, if it is still listed.
func (t *entriesPane) reload(id int64) error {
	anchor := t.selection.anchorID(t.rowIDs())
	entries, err := t.svc.ListEntries(context.Background(), t.filter())
	if err != nil {
		return err
	}
	t.entries = entries
	t.loads++
	t.cursorTo(id)
	t.selection.reanchor(t.rowIDs(), anchor)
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
	t.fitTo(items, false)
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
	switch msg := msg.(type) {
	case deleteEntryMsg:
		return t, nil, t.delete(msg)
	case deleteEntriesMsg:
		return t, nil, t.deleteAll(msg)
	case saveEntryMsg:
		if msg.confirmed {
			return t.commit()
		}
		return t, nil, effects{}
	}
	switch t.mode {
	case searching:
		return t.updateSearch(msg)
	case editing:
		if t.move != nil {
			return t.updateMove(msg)
		}
		return t.updateForm(msg)
	case selecting:
		return t.updateSelect(msg)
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
	selected, hasSelection := t.selected()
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
	case key.Matches(press, keys.selectRange) && hasSelection, key.Matches(press, keys.toggleSelected) && hasSelection:
		t.mode, t.selection = selecting, newSelection()
		return t.updateSelect(msg)
	case key.Matches(press, keys.add):
		return t.openForm(nil)
	case key.Matches(press, keys.edit) && hasSelection:
		return t.openForm(&selected)
	case key.Matches(press, keys.del) && hasSelection:
		e.ask = &confirmDialog{
			question: fmt.Sprintf("Delete %s permanently?", entrySummary(selected, t.dateLayout, t.timeLayout)),
			action:   "Delete",
			yes:      deleteEntryMsg{entry: selected, confirmed: true},
			no:       deleteEntryMsg{entry: selected},
		}
	}
	return t, nil, e
}

// updateSelect handles a key in visual mode: the moves, as in browsing,
// and the keys acting on the Entries selected.
func (t entriesPane) updateSelect(msg tea.Msg) (entriesPane, tea.Cmd, effects) {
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
	ids, cursor := t.rowIDs(), t.scroll.cursor
	picked := t.picked()
	var e effects
	switch {
	case key.Matches(press, keys.clearSelection):
		t.mode = browsing
	case key.Matches(press, keys.selectRange):
		t.selection.startRange(ids, cursor)
	case key.Matches(press, keys.toggleSelected):
		t.selection.toggle(ids, cursor)
	case key.Matches(press, keys.del) && len(picked) > 0:
		e.ask = &confirmDialog{
			question: fmt.Sprintf("Delete %s permanently?", countEntries(len(picked))),
			action:   "Delete",
			yes:      deleteEntriesMsg{entries: picked, confirmed: true},
			no:       deleteEntriesMsg{entries: picked},
		}
	case key.Matches(press, keys.flipBillable) && len(picked) > 0:
		t.mode = browsing
		e = t.flipBillableAll(picked)
	case key.Matches(press, keys.move) && len(picked) > 0:
		projects, err := t.svc.ListProjects(context.Background(), service.ProjectFilter{})
		if err != nil {
			return t, nil, messageEffects(err.Error(), messageError)
		}
		f, cmd := newMoveForm(picked, projects)
		t.mode, t.move = editing, &f
		return t, cmd, effects{}
	}
	return t, nil, e
}

// updateMove handles a key in the move popup: esc goes back to the
// selection, and enter moves the Entries to the Project picked.
func (t entriesPane) updateMove(msg tea.Msg) (entriesPane, tea.Cmd, effects) {
	if press, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(press, keys.cancel):
			t.mode, t.move = selecting, nil
			return t, nil, effects{}
		case key.Matches(press, keys.save):
			p, ok := t.move.picker.chosen()
			if !ok {
				f := *t.move
				f.err = errNothingPicked.Error()
				t.move = &f
				return t, nil, effects{}
			}
			entries := t.move.entries
			t.mode, t.move = browsing, nil
			return t, nil, t.moveAll(entries, p)
		}
	}
	f, cmd := t.move.Update(msg)
	t.move = &f
	return t, cmd, effects{}
}

// flipBillableAll makes each of es Billable if it isn't, and not if it
// is, skipping those with no Project, which are never Billable.
func (t *entriesPane) flipBillableAll(es []service.Entry) effects {
	var outcome bulkOutcome
	for _, e := range es {
		if e.Project == nil {
			outcome.fail("Skipped %s: an Entry with no Project is never Billable.", t.entryLabel(e))
			continue
		}
		billable := !e.Billable
		if _, _, err := t.svc.UpdateEntry(context.Background(), e.ID, service.EntryChanges{Billable: &billable}); err != nil {
			outcome.fail("Can't flip Billable on %s: %v", t.entryLabel(e), err)
			continue
		}
		outcome.done++
	}
	return t.finishAll(outcome, fmt.Sprintf("Flipped Billable on %s.", countEntries(outcome.done)))
}

// moveAll moves each of es to p, or to No Project when p is nil, each
// taking p's Rate Snapshot.
func (t *entriesPane) moveAll(es []service.Entry, p *service.Project) effects {
	id, to := int64(0), noProjectChoice
	if p != nil {
		id, to = p.ID, fmt.Sprintf("%q", p.Name)
	}
	var outcome bulkOutcome
	for _, e := range es {
		if _, _, err := t.svc.UpdateEntry(context.Background(), e.ID, service.EntryChanges{ProjectID: &id}); err != nil {
			outcome.fail("Can't move %s: %v", t.entryLabel(e), err)
			continue
		}
		outcome.done++
	}
	return t.finishAll(outcome, fmt.Sprintf("Moved %s to %s.", countEntries(outcome.done), to))
}

// deleteAll deletes each of the Entries msg asked about, if the answer was
// yes; if not, they stay selected.
func (t *entriesPane) deleteAll(msg deleteEntriesMsg) effects {
	if !msg.confirmed {
		return messageEffects("Nothing was deleted.", messageInfo)
	}
	t.mode = browsing
	var outcome bulkOutcome
	for _, e := range msg.entries {
		if _, err := t.svc.DeleteEntry(context.Background(), e.ID); err != nil {
			outcome.fail("Can't delete %s: %v", t.entryLabel(e), err)
			continue
		}
		outcome.done++
	}
	return t.finishAll(outcome, fmt.Sprintf("Deleted %s.", countEntries(outcome.done)))
}

// countEntries is n Entries, as in "1 entry" or "3 entries".
func countEntries(n int) string {
	if n == 1 {
		return "1 entry"
	}
	return fmt.Sprintf("%d entries", n)
}

// finishAll reports what a bulk action came to, and reloads the Entries
// if it changed any, keeping the cursor where it was.
func (t *entriesPane) finishAll(outcome bulkOutcome, news string) effects {
	e := effects{messages: outcome.messages(news)}
	if outcome.done > 0 {
		e.wrote = wroteEntries
		at := t.scroll.cursor
		e.noteErr(t.reload(0))
		t.scroll.moveTo(at)
		t.fitTo(t.items(), false)
	}
	return e
}

// openForm opens the form to edit e, or to add an Entry when e is nil,
// on the Project the narrowing is on, if any.
func (t entriesPane) openForm(e *service.Entry) (entriesPane, tea.Cmd, effects) {
	projects, err := t.svc.ListProjects(context.Background(), service.ProjectFilter{})
	if err != nil {
		return t, nil, messageEffects(err.Error(), messageError)
	}
	chosen := narrowedProject(t.narrowing, projects)
	if e != nil {
		chosen = e.Project
	}
	var cmd tea.Cmd
	var updated entryForm
	updated, cmd = newEntryForm(e, newProjectPicker(projects, chosen), t.dateLayout, t.timeLayout, t.now())
	t.form = &updated
	t.mode = editing
	return t, cmd, effects{}
}

func (t entriesPane) updateForm(msg tea.Msg) (entriesPane, tea.Cmd, effects) {
	if press, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(press, keys.cancel):
			t.mode = browsing
			return t, nil, effects{}
		case key.Matches(press, keys.save):
			return t.save()
		}
	}
	var cmd tea.Cmd
	var updated entryForm
	updated, cmd = t.form.Update(msg)
	t.form = &updated
	return t, cmd, effects{}
}

// save saves the form, after asking whether to when saving brings
// warnings, such as an overlap, or shows why it can't beside the field it
// is about.
func (t entriesPane) save() (entriesPane, tea.Cmd, effects) {
	ctx, now := context.Background(), t.now()
	var warnings []service.Warning
	var err error
	if t.form.editing == nil {
		var in service.NewEntry
		if in, err = t.form.newEntry(now); err == nil {
			warnings, err = t.svc.CheckCreateEntry(ctx, in)
		}
	} else {
		var ch service.EntryChanges
		ch, err = t.form.changes(now)
		if err == nil && ch == (service.EntryChanges{}) {
			t.mode = browsing
			return t, nil, messageEffects("No changes.", messageInfo)
		}
		if err == nil {
			warnings, err = t.svc.CheckUpdateEntry(ctx, t.form.editing.ID, ch)
		}
	}
	if err != nil {
		var cmd tea.Cmd
		var updated entryForm
		updated, cmd = t.form.showError(err)
		t.form = &updated
		return t, cmd, effects{}
	}
	if len(warnings) > 0 {
		return t, nil, effects{ask: warningsDialog(warnings, t.dateLayout, t.timeLayout, saveEntryMsg{confirmed: true}, saveEntryMsg{})}
	}
	return t.commit()
}

// commit sends the form to the service, closing it, or shows why it
// can't be saved beside the field it is about.
func (t entriesPane) commit() (entriesPane, tea.Cmd, effects) {
	ctx, now := context.Background(), t.now()
	var (
		saved service.Entry
		err   error
		done  string
	)
	// Any warnings were confirmed before saving.
	if t.form.editing == nil {
		var in service.NewEntry
		if in, err = t.form.newEntry(now); err == nil {
			saved, _, err = t.svc.CreateEntry(ctx, in)
		}
		done = "Added"
	} else {
		var ch service.EntryChanges
		if ch, err = t.form.changes(now); err == nil {
			saved, _, err = t.svc.UpdateEntry(ctx, t.form.editing.ID, ch)
		}
		done = "Updated"
	}
	if err != nil {
		var cmd tea.Cmd
		var updated entryForm
		updated, cmd = t.form.showError(err)
		t.form = &updated
		return t, cmd, effects{}
	}
	t.mode = browsing
	e := messageEffects(fmt.Sprintf("%s %s.", done, t.entryLabel(saved)), messageInfo)
	e.wrote = wroteEntries
	e.noteErr(t.reload(saved.ID))
	return t, nil, e
}

// delete deletes the Entry msg asked about, if the answer was yes.
func (t *entriesPane) delete(msg deleteEntryMsg) effects {
	if !msg.confirmed {
		return messageEffects("Nothing was deleted.", messageInfo)
	}
	// The cursor stays where it was, on the Entry after the one deleted.
	at := t.scroll.cursor
	deleted, err := t.svc.DeleteEntry(context.Background(), msg.entry.ID)
	if err != nil {
		return messageEffects("Can't delete: "+err.Error(), messageError)
	}
	e := messageEffects(fmt.Sprintf("Deleted %s.", t.entryLabel(deleted)), messageInfo)
	e.wrote = wroteEntries
	e.noteErr(t.reload(0))
	t.scroll.moveTo(at)
	t.fitTo(t.items(), false)
	return e
}

// entryLabel names an Entry in Messages: by its Description, as in
// `"Fix login bug"`, or else by its Project and start, as in
// `the Entry on Acme › Site at 14:00`.
func (t entriesPane) entryLabel(e service.Entry) string {
	if e.Description != "" {
		return fmt.Sprintf("%q", e.Description)
	}
	return fmt.Sprintf("the Entry on %s at %s", timerProject(e), e.Start.Local().Format(t.timeLayout.Minute))
}

// entrySummary describes an Entry fully enough to be sure which it is, as
// in `"Review PR" on Acme › Site, Tue 2026-10-27 14:00 – 15:30`, with its
// date in layout and its times in timeLayout, or for the Timer, as in
// `the running Timer "Fix login bug" on No Project, since 08:45`.
func entrySummary(e service.Entry, layout string, timeLayout config.TimeLayout) string {
	name := "the Entry"
	if e.Description != "" {
		name = fmt.Sprintf("%q", e.Description)
	}
	start := e.Start.Local()
	if e.End == nil {
		if e.Description != "" {
			name = "the running Timer " + name
		} else {
			name = "the running Timer"
		}
		return fmt.Sprintf("%s on %s, since %s", name, timerProject(e), start.Format(timeLayout.Minute))
	}
	end := e.End.Local()
	ends := end.Format(timeLayout.Minute)
	if y, m, d := end.Date(); y != start.Year() || m != start.Month() || d != start.Day() {
		ends = end.Format("Mon " + layout + " " + timeLayout.Minute)
	}
	return fmt.Sprintf("%s on %s, %s – %s", name, timerProject(e), start.Format("Mon "+layout+" "+timeLayout.Minute), ends)
}

// rowIDs is the ID of each item's Entry, or 0 for a day's header, which
// is never selected, for the selection.
func (t entriesPane) rowIDs() []int64 {
	items := t.items()
	ids := make([]int64, len(items))
	for i, l := range items {
		if l.entry != nil {
			ids[i] = l.entry.ID
		}
	}
	return ids
}

// picked is the Entries selected in visual mode, in list order.
func (t entriesPane) picked() []service.Entry {
	if t.mode != selecting {
		return nil
	}
	items := t.items()
	var picked []service.Entry
	for _, r := range t.selection.rows(t.rowIDs(), t.scroll.cursor) {
		picked = append(picked, *items[r].entry)
	}
	return picked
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
				t.fitWindow(items)
				t.showHeader(items)
				return
			}
		}
	}
}

// showHeader scrolls the header of the cursor's day into view when it is
// just above the window and the window has room for it too.
func (t *entriesPane) showHeader(items []entryItem) {
	if above := t.scroll.cursor - 1; above >= 0 && above < len(items) && items[above].entry == nil &&
		t.scroll.offset > above && t.fitting(items, above) > t.scroll.cursor-above {
		t.scroll.offset = above
		t.fitWindow(items)
	}
}

// fit scrolls the list to fit a pane with room for content height lines
// tall.
func (t *entriesPane) fit(height int) {
	room := listLines(height, t.above(), nil)
	grew := room > t.room
	t.room = room
	t.fitTo(t.items(), grew)
}

// fitting is how many of items, from the one at first, fit whole in the
// pane's room, at least one. The last needs no blank line after it.
func (t entriesPane) fitting(items []entryItem, first int) int {
	n, used := 0, 0
	for i := first; i < len(items); i++ {
		if used+items[i].height()-1 > t.room {
			break
		}
		used += items[i].height()
		n++
	}
	return max(n, 1)
}

// fitWindow makes the window as many items tall as fit from its first,
// moving it so the cursor is in it.
func (t *entriesPane) fitWindow(items []entryItem) {
	// Moving the window down to the cursor changes which items it starts
	// with, and so how many fit; it only ever moves further down, so it
	// settles.
	for range len(items) + 1 {
		t.scroll.fit(len(items), t.fitting(items, t.scroll.offset))
		if t.fitting(items, t.scroll.offset) == t.scroll.height {
			return
		}
	}
}

// fitTo scrolls items into the window, keeping the cursor on an Entry. A
// window that grew shows the header of the cursor's day, which one too
// short for it left out: as the pane opens before the terminal's size is
// known, the first day's header.
func (t *entriesPane) fitTo(items []entryItem, grew bool) {
	t.fitWindow(items)
	if c := t.scroll.cursor; c < len(items) && items[c].entry == nil {
		t.snap(items, 1)
	} else if grew {
		t.showHeader(items)
	}
}

// click moves the cursor to the Entry on line of the pane's content, if
// one is on that line, scrolling the one cut off at the bottom into view.
func (t *entriesPane) click(_, line int) {
	for _, section := range t.above() {
		line -= lipgloss.Height(section) + 1
	}
	if line < 0 {
		return
	}
	items := t.items()
	from, _ := t.scroll.window(len(items))
	for r := from; r < len(items); r++ {
		if line < items[r].height() {
			if items[r].entry != nil {
				t.scroll.moveTo(r)
			}
			return
		}
		line -= items[r].height()
	}
}

// wheel scrolls the list by about n lines down, or up when n is negative:
// by whole items, at least one.
func (t *entriesPane) wheel(n int) {
	step := wheelItems(n, entryItemHeight)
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

// bar is the pane's scrollbar over its items.
func (t entriesPane) bar() scrollbar {
	return t.scroll.bar(len(t.items()))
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
	switch {
	case t.mode == searching:
		return []key.Binding{keys.acceptSearch, keys.clearSearch}
	case t.mode == editing && t.move != nil:
		return t.move.help()
	case t.mode == editing:
		return t.form.help()
	case t.mode == selecting:
		return entriesSelectingHelp()
	}
	// Starting a Timer is what the pane is for, so it comes first.
	bindings := append([]key.Binding{keys.startTimer}, t.continueHelp()...)
	bindings = append(bindings, keys.add)
	if _, ok := t.selected(); ok {
		bindings = append(bindings, keys.edit)
	}
	bindings = append(bindings, keys.search)
	if n, ok := t.narrowingHelp(); ok {
		bindings = append(bindings, n)
	}
	return bindings
}

// fullHelp is every key that applies to what is on screen, for the help
// popup.
func (t entriesPane) fullHelp() []key.Binding {
	switch t.mode {
	case searching, editing:
		return t.shortHelp()
	case selecting:
		return append(motionHelp(), entriesSelectingHelp()...)
	}
	bindings := append(motionHelp(), keys.startTimer)
	bindings = append(bindings, t.continueHelp()...)
	bindings = append(bindings, keys.add)
	if _, ok := t.selected(); ok {
		bindings = append(bindings, keys.edit, keys.del, keys.selectRange, keys.toggleSelected)
	}
	bindings = append(bindings, keys.search)
	if n, ok := t.narrowingHelp(); ok {
		bindings = append(bindings, n)
	}
	if t.search.Value() != "" {
		bindings = append(bindings, keys.clearSearch)
	}
	return bindings
}

// entriesSelectingHelp is the keys for the Entries picked in visual mode.
func entriesSelectingHelp() []key.Binding {
	return []key.Binding{keys.del, keys.flipBillable, keys.move, keys.selectRange, keys.toggleSelected, keys.clearSelection}
}

// continuable is the Entry under the cursor, if it has ended, so c
// continues it.
func (t entriesPane) continuable() (service.Entry, bool) {
	e, ok := t.selected()
	return e, ok && !e.Running()
}

// continueHelp is c, continue, while the cursor is on an Entry that has
// ended, and nothing otherwise.
func (t entriesPane) continueHelp() []key.Binding {
	if _, ok := t.continuable(); ok {
		return []key.Binding{keys.continueEntry}
	}
	return nil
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
// out by now and the cursor's item, while the pane is focused, filled
// with fill, if the terminal said what that is.
func (t entriesPane) View(width int, now time.Time, focused bool, fill color.Color) string {
	items := t.items()
	if len(items) == 0 {
		return stackList(t.above(), dimStyle.Render(wrap(t.empty(), width)), nil)
	}
	cursor := t.scroll.cursor
	if t.mode == searching {
		cursor = -1
	}
	from, to := t.scroll.window(len(items))
	ids := t.rowIDs()
	var lines []string
	// The item after the window too, if there is one, for the pane to cut
	// off at its bottom, so the list runs on to the edge rather than
	// ending in blank lines that look like its end.
	to = min(to+1, len(items))
	for i := from; i < to; i++ {
		switch {
		case items[i].entry == nil:
			lines = append(lines, t.headerItem(items[i], width, now)...)
		// They stay marked while the move popup picks where they go.
		case (t.mode == selecting || t.move != nil) && t.selection.has(ids, i, t.scroll.cursor):
			lines = append(lines, markedCard(items[i], width, now, t.timeLayout, i == cursor, focused)...)
		default:
			lines = append(lines, entryCard(items[i], width, now, t.timeLayout, i == cursor, focused, fill)...)
		}
		// A blank line after each Entry, but none under a header's rule.
		if items[i].entry != nil {
			lines = append(lines, "")
		}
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
// bar and, while the pane is focused, is filled with fill; without focus
// its bar is dim and the card drawn as any other.
func entryCard(l entryItem, width int, now time.Time, timeLayout config.TimeLayout, cursor, focused bool, fill color.Color) []string {
	e := *l.entry
	base, nameStyle, metaStyle, bar := lipgloss.NewStyle(), lipgloss.NewStyle(), dimStyle, dimStyle.Render("┃")
	switch {
	case cursor && !focused:
		bar = cursorBar(false)
	case cursor:
		nameStyle, bar = selectedStyle, cursorBar(true)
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
		end = rowTime(e.End.Local(), timeLayout.Minute)
	}
	details := metaStyle.Render(timerProject(e) + " · " + rowTime(e.Start.Local(), timeLayout.Minute) + " – " + end)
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

// rowTime is t in layout, padded on the left to the width of the widest
// time layout gives, so times of different widths, as 9:00 AM and
// 10:30 AM, line up from row to row.
func rowTime(t time.Time, layout string) string {
	widest := len(time.Date(2000, 1, 1, 10, 10, 10, 0, time.UTC).Format(layout))
	return fmt.Sprintf("%*s", widest, t.Format(layout))
}

// markedCard is an Entry's card, as entryCard has it, for an Entry
// selected in visual mode: filled in, with a + before it, as the other
// lists mark a row, keeping the cursor's bar, dim without focus, when it
// is on it.
func markedCard(l entryItem, width int, now time.Time, timeLayout config.TimeLayout, cursor, focused bool) []string {
	plain := entryCard(l, width, now, timeLayout, false, focused, nil)
	bar := dimStyle.Render("┃")
	if cursor {
		bar = cursorBar(focused)
	}
	lines := make([]string, len(plain))
	for i, line := range plain {
		// Past the card's bar and the space after it.
		body := ansi.Cut(ansi.Strip(line), 2, width)
		mark := " "
		if i == 0 {
			mark = "+"
		}
		lines[i] = bar + markedStyle.Render(mark+body)
	}
	return lines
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
