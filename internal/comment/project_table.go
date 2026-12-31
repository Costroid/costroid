package comment

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
)

// The table of projects stands in a report of leastProjects of them or more. It
// has maxProjectLines lines for the priced ones, as many for those with no
// estimate, and one more for the rest of each figure and of those. A tally of
// more than maxHeldProjects holds none, so a file of any size is read in little
// memory.
const (
	leastProjects   = 3
	maxProjectLines = 10
	maxHeldProjects = 5000
)

// projectKey is a project within a figure.
type projectKey struct {
	figure  infrastructureKey
	project Data
}

// projectSum is what a project's rows add up to in one figure, and change nil
// unless every one of them states what the change moves.
type projectSum struct {
	project Data
	cost    decimal.Decimal
	change  *decimal.Decimal
}

// projectSums adds up the rows of each project, apart by figure.
type projectSums struct {
	sums map[projectKey]*projectSum
	past bool
}

func (p *projectSums) add(figure infrastructureKey, project Data, cost decimal.Decimal, change *decimal.Decimal) {
	key := projectKey{figure, project}
	sum, found := p.sums[key]
	if !found {
		if len(p.sums) == maxHeldProjects {
			p.past = true
			return
		}
		sum = &projectSum{project: project, change: &decimal.Decimal{}}
		p.sums[key] = sum
	}
	sum.join(projectSum{cost: cost, change: change})
}

// join adds another sum of the same figure.
func (s *projectSum) join(other projectSum) {
	s.cost = s.cost.Add(other.cost)
	if s.change == nil || other.change == nil {
		s.change = nil
		return
	}
	change := s.change.Add(*other.change)
	s.change = &change
}

// size is how far the change moves the project, up or down.
func (s *projectSum) size() decimal.Decimal {
	switch {
	case s.change == nil:
		return decimal.Decimal{}
	case s.change.Sign() < 0:
		return decimal.Decimal{}.Sub(*s.change)
	}
	return *s.change
}

// ofFigure are the projects of one figure, the ones the change moves most first.
func (p *projectSums) ofFigure(figure infrastructureKey) []projectSum {
	if p.past {
		return nil
	}
	var sums []projectSum
	for key, sum := range p.sums {
		if key.figure == figure {
			sums = append(sums, *sum)
		}
	}
	slices.SortFunc(sums, func(a, b projectSum) int {
		return cmp.Or(b.size().Cmp(a.size()), b.cost.Cmp(a.cost), cmp.Compare(a.project, b.project))
	})
	return sums
}

// projectTable is a line for each project of a report of several.
type projectTable struct {
	ShowChanges bool
	Rows        []projectRow
}

// projectRow is a line: what the change adds and what the month costs after it,
// or the word for why nothing is known of it, and the basis.
type projectRow struct{ Project, Amount, Basis string }

// projectTable lays the projects out, nil where there are fewer than
// leastProjects, where the report withholds amounts and where no project is
// priced. No line adds two figures, so each currency has lines of its own.
func (i Input) projectTable(shown bool) *projectTable {
	figures := i.Ledger.Infrastructure.Figures
	priced := map[Data]bool{}
	for _, figure := range figures {
		for _, sum := range figure.projects {
			priced[sum.project] = true
		}
	}
	delete(priced, "")
	missing, notNamed := i.missingFrom(priced)
	if !shown || len(priced) == 0 || len(priced)+len(missing)+notNamed < leastProjects {
		return nil
	}
	table := &projectTable{}
	var rest []projectRow
	limits := i.limits()
	for n, lines := range linesOf(figures) {
		figure := figures[n]
		of := figure.apartFrom(figures)
		line := func(project string, sum projectSum) projectRow {
			amount := limits.cents(figure.Currency, sum.cost.String()) + of
			if sum.change != nil {
				amount, table.ShowChanges = limits.signed(figure.Currency, *sum.change)+", to "+amount, true
			}
			return projectRow{Project: project, Amount: amount, Basis: capital(basisWords[figure.Basis])}
		}
		for _, sum := range figure.projects[:lines] {
			name := notStatedCell
			if sum.project != "" {
				name = sum.project.Code()
			}
			table.Rows = append(table.Rows, line(name, sum))
		}
		if left := figure.projects[lines:]; len(left) > 0 {
			total := left[0]
			for _, sum := range left[1:] {
				total.join(sum)
			}
			rest = append(rest, line(moreProjects(len(left)), total))
		}
	}
	named := min(len(missing), maxProjectLines)
	for _, project := range missing[:named] {
		table.Rows = append(table.Rows, projectRow{Project: span(project.Project), Amount: noAmount(project.Reason)})
	}
	if notNamed += len(missing) - named; notNamed > 0 {
		word := noAmount(i.EstimateNote.Reason)
		if slices.ContainsFunc(missing, func(project focusfile.MissingProject) bool { return noAmount(project.Reason) != word }) {
			// The rest are missing for any of the reasons.
			word = noAmount("")
		}
		rest = append(rest, projectRow{Project: moreProjects(notNamed), Amount: word})
	}
	table.Rows = append(table.Rows, rest...)
	return table
}

// apartFrom says what an amount of the figure is of where the figures are of
// several periods or sources. The lines above the table state both for each.
func (f InfrastructureFigure) apartFrom(figures []InfrastructureFigure) string {
	differ := func(same func(InfrastructureFigure) bool) bool {
		return slices.ContainsFunc(figures, func(other InfrastructureFigure) bool { return !same(other) })
	}
	of := ""
	if differ(func(other InfrastructureFigure) bool { return other.Period == f.Period }) {
		of += " for " + f.Period.String()
	}
	if differ(func(other InfrastructureFigure) bool { return other.Source == f.Source }) {
		of += ", from " + f.Source.Code()
	}
	return of
}

// linesOf shares maxProjectLines among the figures, a line to each in turn, so
// that no figure hides another.
func linesOf(figures []InfrastructureFigure) []int {
	lines := make([]int, len(figures))
	for left, more := maxProjectLines, true; more; {
		more = false
		for n, figure := range figures {
			if left > 0 && lines[n] < len(figure.projects) {
				lines[n]++
				left--
				more = true
			}
		}
	}
	return lines
}

// missingFrom are the projects the note says have no estimate, but for those
// that have a figure, and how many more it counts.
func (i Input) missingFrom(priced map[Data]bool) ([]focusfile.MissingProject, int) {
	if i.EstimateNote == nil || !i.EstimateNote.Failed() {
		return nil, 0
	}
	missing := slices.DeleteFunc(slices.Clone(i.EstimateNote.Projects), func(project focusfile.MissingProject) bool { return priced[Data(project.Project)] })
	return missing, i.EstimateNote.ProjectsMore
}

// noAmount is what stands in place of the amount of a project with no estimate.
func noAmount(reason string) string {
	switch reason {
	case focusfile.ReasonPlanFailed:
		return "Plan failed"
	case focusfile.ReasonPastMost, focusfile.ReasonNoTime:
		return "Not planned"
	case focusfile.ReasonNothingPriced:
		return "Nothing priced"
	}
	return "Not priced"
}

func moreProjects(count int) string {
	return fmt.Sprintf("%d more %s", count, plural(count, "project", "projects"))
}
