package comment

import (
	"fmt"

	"github.com/Costroid/costroid/internal/focusfile"
)

// A change can leave no resource of a plan with a price, as one does that moves
// the only server to a type the prices do not hold. Such a plan has no figure,
// so the report says what is known: what stood before the change.

// lostTitle is the check's title where such a plan is all the report knows of
// the infrastructure. It is empty where there is a figure, or where another
// estimate failed, which the title then says.
func (i Input) lostTitle() string {
	note := i.EstimateNote
	if note == nil || note.Reason != focusfile.ReasonNothingPriced || len(note.Lost) != 1 || len(i.Ledger.Infrastructure.Figures) > 0 {
		return ""
	}
	if i.Amounts != AmountsShown {
		return "No infrastructure estimate: nothing has a price after the change, so " + notKnown + ". Amounts are withheld here."
	}
	return "No infrastructure estimate: " + lostCost(note.Lost[0]) + " stood before the change and nothing has a price after it, so " + notKnown + "."
}

// lostCost is what stood before the change, with its month.
func lostCost(lost focusfile.Lost) string {
	return Cents(lost.Currency, lost.Prior) + " a month for " + lost.Month
}

// lostLines say the same in the open under the title, a paragraph for each month
// and currency, with the resources that had a price. Where the title says what
// stood, they name the resources alone.
func (i Input) lostLines(title string, shown bool) []string {
	if i.EstimateNote == nil {
		return nil
	}
	several := i.severalProjects()
	var lines []string
	for _, lost := range i.EstimateNote.Lost {
		var names []string
		for _, resource := range lost.Resources {
			names = append(names, partName(focusfile.UnpricedPart{Project: resource.Project, Resource: resource.Resource}, several))
		}
		count := lost.Count()
		line := fmt.Sprintf("%d %s a price before the change and %s none after it", count, plural(count, "resource had", "resources had"), plural(count, "has", "have")) + listedParts(names, count)
		if title != i.lostTitle() {
			stood := "what stood at " + lostCost(lost) + " before the change"
			if !shown {
				stood = "what stood before the change"
			}
			line = "Infrastructure: " + stood + " has no price after it, so what the change does to it is not known. " + line
		}
		lines = append(lines, line)
	}
	return lines
}
