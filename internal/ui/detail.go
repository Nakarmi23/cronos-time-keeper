package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/Nakarmi23/cronos-time-keeper/internal/service"
)

// notBillableYet stands in for the Rate of a Project with neither a Rate
// nor a Client Default Rate.
const notBillableYet = "not billable yet"

const entriesDetailHint = "Select a Client in [1] or a Project in [2] to see its details here."

// detail is the Detail pane's content: the selected row of the focused
// pane, or a summary when that pane has none, so it is never blank.
func (m Model) detail(width int) string {
	switch m.focus {
	case clientsPaneID:
		if c, ok := m.clients.selected(); ok {
			return detailCard{
				name: c.Name, kind: "Client", slug: c.Slug, id: c.ID,
				fields: []field{
					{label: "Currency", value: c.Currency},
					{label: "Default Rate", value: formatRate(c.DefaultRate)},
					{label: "Projects", value: m.clients.projectCounts[c.ID].String()},
				},
				notes: c.Notes,
			}.render(width)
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
			return detailCard{
				name: p.Name, kind: "Project", slug: p.Slug, id: p.ID,
				fields: []field{
					{label: "Client", value: client},
					rate,
					{label: "Billable", value: billable},
					{label: "Currency", value: p.Currency},
				},
			}.render(width)
		}
	case entriesPaneID:
		return dimStyle.Render(wrap(entriesDetailHint, width))
	}
	return dimStyle.Render(wrap(m.summary(), width))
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
// header naming it, its fields and its notes.
type detailCard struct {
	name, kind, slug string
	id               int64
	fields           []field
	notes            string
}

// field is a labelled value in the Detail pane, with an optional note in
// dim text under the value, such as where a Rate comes from.
type field struct {
	label, value, note string
}

const (
	detailColumnGap      = 2
	minDetailColumnWidth = 30 // narrower, and the fields stay in one column
)

// render lays the card out width columns wide: the name with its kind,
// Slug and ID on the first line, then the fields in two columns, filling
// the left one first, or in one column if the pane is too narrow for two,
// then the notes, which may wrap onto several lines, last.
func (d detailCard) render(width int) string {
	header := headerStyle.Render(d.name) +
		dimStyle.Render(fmt.Sprintf("  · %s · %s · #%d", d.kind, d.slug, d.id))

	fields := renderFields(d.fields, width)
	if colWidth := (width - detailColumnGap) / 2; colWidth >= minDetailColumnWidth {
		half := (len(d.fields) + 1) / 2
		left := lipgloss.NewStyle().Width(colWidth + detailColumnGap).Render(renderFields(d.fields[:half], colWidth))
		fields = lipgloss.JoinHorizontal(lipgloss.Top, left, renderFields(d.fields[half:], colWidth))
	}

	sections := []string{header, fields}
	if notes := strings.TrimSpace(d.notes); notes != "" {
		sections = append(sections, wrap(notes, width))
	}
	return strings.Join(sections, "\n\n")
}

// renderFields renders fields one per line, width columns wide, with the
// labels in a column as wide as the longest. Values too long for the rest
// of the line wrap under their first line, as do notes.
func renderFields(fields []field, width int) string {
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
	return strings.Join(lines, "\n")
}

// projectCount is how many Projects a Client has, archived ones included.
type projectCount struct {
	total, archived int
}

func (n projectCount) String() string {
	if n.archived == 0 {
		return fmt.Sprint(n.total)
	}
	return fmt.Sprintf("%d (%d archived)", n.total, n.archived)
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
