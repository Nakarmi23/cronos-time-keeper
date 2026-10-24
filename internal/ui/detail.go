package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// notBillableYet stands in for the Rate of a Project with neither a Rate
// nor a Client Default Rate.
const notBillableYet = "not billable yet"

const entriesDetailHint = "Select a Client in [1] or a Project in [2] to see its details here."

// detail is the Detail pane's content, width columns wide and at most
// height lines tall: the selected row of the focused pane, or a summary
// when that pane has none, so it is never blank.
func (m Model) detail(width, height int) string {
	switch m.focus {
	case clientsPaneID:
		if c, ok := m.clients.selected(); ok {
			return detailCard{
				name: c.Name, kind: "Client", slug: c.Slug, id: c.ID,
				fields: []field{
					{label: "Currency", value: c.Currency},
					{label: "Default Rate", value: formatRate(c.DefaultRate)},
					m.status(c.ArchivedAt, ""),
					{label: "Created", value: m.formatTime(c.CreatedAt)},
				},
				notes:    c.Notes,
				projects: m.clients.projectsOf[c.ID],
				isClient: true,
			}.render(width, height)
		}
	case projectsPaneID:
		if p, ok := m.projects.selected(); ok {
			client, billable := "Personal", "no"
			if !p.Personal() {
				client = p.Client.Name
			}
			if p.Billable {
				billable = "yes"
			}
			rate := field{label: "Rate", value: notBillableYet}
			switch {
			case p.Rate != nil:
				rate = field{label: "Rate", value: p.Rate.String(), note: "own Rate"}
			case p.EffectiveRate() != nil:
				rate = field{label: "Rate", value: p.EffectiveRate().String(),
					note: fmt.Sprintf("from %s's Default Rate", p.Client.Name)}
			}
			with := ""
			if p.ArchivedWithClient {
				with = p.Client.Name
			}
			return detailCard{
				name: p.Name, kind: "Project", slug: p.Slug, id: p.ID,
				fields: []field{
					{label: "Client", value: client},
					{label: "Billable", value: billable},
					rate,
					{label: "Currency", value: p.Currency},
					m.status(p.ArchivedAt, with),
					{label: "Created", value: m.formatTime(p.CreatedAt)},
				},
			}.render(width, height)
		}
	case entriesPaneID:
		return dimStyle.Render(wrap(entriesDetailHint, width))
	}
	return dimStyle.Render(wrap(m.summary(), width))
}

// dateLayouts is the layout of each date_format.
var dateLayouts = map[string]string{"iso": "2006-01-02", "dmy": "02/01/2006", "mdy": "01/02/2006"}

// formatTime is t where the user is: its date, as date_format says, and
// its time to the minute on a 24-hour clock.
func (m Model) formatTime(t time.Time) string {
	return t.Local().Format(m.dateLayout + " 15:04")
}

// status is the Status field of an item archived at archivedAt, or not
// archived when it is nil, noting when and, on a line of its own for a
// Project archived along with its Client, that Client's name.
func (m Model) status(archivedAt *time.Time, withClient string) field {
	if archivedAt == nil {
		return field{label: "Status", value: "active"}
	}
	note := "on " + m.formatTime(*archivedAt)
	if withClient != "" {
		note += "\nwith " + withClient
	}
	return field{label: "Status", value: "archived", note: note}
}

// summary sums up what the panes list, for when no row is selected.
func (m Model) summary() string {
	clients, projects := len(m.clients.visible()), len(m.projects.visible())
	if clients == 0 && projects == 0 {
		return "Nothing listed. " + entriesDetailHint
	}
	return fmt.Sprintf("%s and %s listed. Select one to see its details here.",
		plural(clients, "Client"), plural(projects, "Project"))
}

// detailCard is what the Detail pane shows for a Client or Project: a
// header naming it, its fields and notes, and a Client's Projects.
type detailCard struct {
	name, kind, slug string
	id               int64
	fields           []field
	notes            string
	isClient         bool              // whether to list projects
	projects         []service.Project // active ones first
}

// field is a labelled value in the Detail pane, with an optional note in
// dim text under the value, such as where a Rate comes from.
type field struct {
	label, value, note string
}

const (
	detailColumnGap      = 2
	minDetailColumnWidth = 30 // narrower, and the fields stay in one column
	projectsColumnGap    = 3
	maxProjectWidth      = 18 // longer names are cut off, so one doesn't widen every column
	maxDetailProjects    = 5  // listed before the rest are counted
)

// render lays the card out width columns wide: the name with its kind,
// Slug and ID on the first line, then the fields in two columns, the first
// half on the left, each beside its pair on the right, or in one column if
// the pane is too narrow for two, then the notes, which may wrap onto
// several lines, and a few of a Client's Projects, fitting in height lines.
func (d detailCard) render(width, height int) string {
	header := headerStyle.Render(d.name) +
		dimStyle.Render(fmt.Sprintf("  · %s · %s · #%d", d.kind, d.slug, d.id))

	fields := strings.Join(renderFields(d.fields, width), "\n")
	if colWidth := (width - detailColumnGap) / 2; colWidth >= minDetailColumnWidth {
		half := (len(d.fields) + 1) / 2
		left, right := renderFields(d.fields[:half], colWidth), renderFields(d.fields[half:], colWidth)
		rows := make([]string, len(left))
		for i := range left { // side by side, so a note under one keeps its pair level
			rows[i] = lipgloss.NewStyle().Width(colWidth + detailColumnGap).Render(left[i])
			if i < len(right) {
				rows[i] = lipgloss.JoinHorizontal(lipgloss.Top, rows[i], right[i])
			}
		}
		fields = strings.Join(rows, "\n")
	}

	sections := []string{header, fields}
	if notes := strings.TrimSpace(d.notes); notes != "" {
		sections = append(sections, wrap(notes, width))
	}
	if d.isClient {
		used := lipgloss.Height(strings.Join(sections, "\n\n")) + 2 // a blank line and the heading
		sections = append(sections, renderProjects(d.projects, width, height-used))
	}
	return strings.Join(sections, "\n\n")
}

// renderProjects lists a few of a Client's projects under a heading with
// their number and how many are archived, archived ones dimmed. The names,
// cut off if long, fill columns across width, down at most room lines
// below the heading, and the rest are counted in the last place instead.
func renderProjects(projects []service.Project, width, room int) string {
	archived := 0
	for _, p := range projects {
		if p.Archived() {
			archived++
		}
	}
	count := fmt.Sprint(len(projects))
	if archived > 0 {
		count += fmt.Sprintf(", %d archived", archived)
	}
	heading := headerStyle.Render("Projects (" + count + ")")
	if len(projects) == 0 {
		return heading + "\n" + dimStyle.Render("  No Projects yet.")
	}
	items := make([]string, len(projects))
	colWidth := 0
	for i, p := range projects {
		items[i] = ansi.Truncate(p.Name, maxProjectWidth, "…")
		if p.Archived() {
			items[i] = dimStyle.Render(items[i])
		}
		colWidth = max(colWidth, lipgloss.Width(items[i])+projectsColumnGap)
	}
	const indent = "  "
	cols := max((width-len(indent)+projectsColumnGap)/colWidth, 1)
	if slots := max(room, 1) * cols; len(items) > min(slots, maxDetailProjects) {
		keep := min(slots-1, maxDetailProjects)
		more := len(items) - keep
		items = append(items[:keep], dimStyle.Render("and "+plural(more, "more Project")))
	}
	rows := (len(items) + cols - 1) / cols
	lines := make([]string, rows)
	for i, item := range items { // down each column, then across
		row := i % rows
		if lines[row] != "" {
			lines[row] += strings.Repeat(" ", colWidth-lipgloss.Width(lines[row])%colWidth)
		}
		lines[row] += item
	}
	for i := range lines {
		lines[i] = indent + lines[i]
	}
	return heading + "\n" + strings.Join(lines, "\n")
}

// renderFields renders each of fields width columns wide, with the labels
// in a column as wide as the longest. Values too long for the rest of the
// line wrap under their first line, as do notes.
func renderFields(fields []field, width int) []string {
	labelWidth := 0
	for _, f := range fields {
		labelWidth = max(labelWidth, lipgloss.Width(f.label)+2)
	}
	valueWidth := max(width-labelWidth, 1)
	indent := "\n" + strings.Repeat(" ", labelWidth)
	var lines []string
	for _, f := range fields {
		line := lipgloss.NewStyle().Width(labelWidth).Render(dimStyle.Render(f.label)) +
			strings.ReplaceAll(wrap(f.value, valueWidth), "\n", indent)
		if f.note != "" {
			line += indent + strings.ReplaceAll(dimStyle.Render(wrap(f.note, valueWidth)), "\n", indent)
		}
		lines = append(lines, line)
	}
	return lines
}

// formatRate is rate, or "none" when there is none.
func formatRate(rate *service.Money) string {
	if rate == nil {
		return "none"
	}
	return rate.String()
}

// plural is n with noun, made plural unless n is 1.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
