package ui

import (
	"fmt"
	"strings"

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
			return detailFields(c.Name, width,
				field{"ID", fmt.Sprint(c.ID)},
				field{"Slug", c.Slug},
				field{"Currency", c.Currency},
				field{"Default Rate", formatRate(c.DefaultRate)},
				field{"Projects", m.clients.projectCounts[c.ID].String()},
				field{"Notes", orNone(c.Notes)}, // last, as it may wrap
			)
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
			rate := notBillableYet
			switch {
			case p.Rate != nil:
				rate = p.Rate.String() + " (its own Rate)"
			case p.EffectiveRate() != nil:
				rate = fmt.Sprintf("%s (%s's Default Rate)", p.EffectiveRate(), p.Client.Name)
			}
			return detailFields(p.Name, width,
				field{"ID", fmt.Sprint(p.ID)},
				field{"Slug", p.Slug},
				field{"Client", client},
				field{"Billable", billable},
				field{"Rate", rate},
				field{"Currency", p.Currency},
			)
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

// field is a labelled value in the Detail pane.
type field struct {
	label, value string
}

// detailFields renders title above fields, one per line with the labels in
// a column. Values too long for the pane wrap under their first line.
func detailFields(title string, width int, fields ...field) string {
	lines := []string{headerStyle.Render(title)}
	labelWidth := labelStyle.GetWidth()
	indent := strings.Repeat(" ", labelWidth)
	for _, f := range fields {
		value := strings.ReplaceAll(wrap(f.value, max(width-labelWidth, 1)), "\n", "\n"+indent)
		lines = append(lines, labelStyle.Render(dimStyle.Render(f.label))+value)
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

// orNone is s, or "none" when it is blank.
func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "none"
	}
	return s
}

// plural is n with noun, made plural unless n is 1.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
