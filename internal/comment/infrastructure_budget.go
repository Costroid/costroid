package comment

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/hcpterraform"
	"github.com/Costroid/costroid/internal/policy"
)

// heldEstimate is the estimate the infrastructure budget's sentence names:
// of the estimates for a whole calendar month in the budget's currency, the
// largest. Over the budget, that is an estimate the pack found over it. The
// object states each estimate's amount only when amounts are shown, and
// none past the ten it lists, so there may be none to name.
func (b Block) heldEstimate(result policy.Result) (estimate BlockEstimate, period Period, found bool) {
	var largest decimal.Decimal
	for _, candidate := range b.Estimates {
		if candidate.Currency != result.LimitCurrency || candidate.ListCost == "" {
			continue
		}
		cost, err := decimal.Parse(candidate.ListCost)
		if err != nil {
			continue
		}
		start, startErr := time.Parse(focus.InstantLayout, candidate.ChargePeriodStart)
		end, endErr := time.Parse(focus.InstantLayout, candidate.ChargePeriodEnd)
		monthly := policy.EstimateFigure{Start: start, End: end}.Monthly()
		if startErr != nil || endErr != nil || !monthly || (found && cost.Cmp(largest) <= 0) {
			continue
		}
		estimate, period, largest, found = candidate, Period{Start: start, End: end}, cost, true
	}
	return estimate, period, found
}

// infrastructureLimit is the infrastructure budget as a sentence names it:
// its amount in its currency, or the rule's name alone when amounts are
// withheld.
func infrastructureLimit(result policy.Result, shown bool) string {
	if !shown || result.LimitAmount == "" {
		return "infrastructure budget"
	}
	return Money(result.LimitCurrency, result.LimitAmount) + " infrastructure budget"
}

// infrastructureAgainst is the verdict sentence's figure for the
// infrastructure budget: what the change moves, and the estimate it names
// against the budget. The
// estimate's source came from the workflow, and the sentence is plain text
// on every surface, so it names no source: the infrastructure section does.
func (b telling) infrastructureAgainst(result policy.Result, said cut, over bool) (figure, limit string) {
	shown := b.Amounts == amountsShown
	estimate, period, found := b.heldEstimate(result)
	if !shown || !found {
		return "an infrastructure estimate is " + standingWord(over) + " the " + infrastructureLimit(result, shown), ""
	}
	stated := "an infrastructure estimate is "
	if said.lead && b.lead != "" {
		stated = b.lead + "an estimate of "
	}
	return stated + Money(estimate.Currency, estimate.ListCost) + " for " + period.String() + aside(estimate.Covers), ", " + standingWord(over) + " the " + infrastructureLimit(result, true)
}

// increaseAgainst is the verdict sentence's figure for the infrastructure
// increase: what the change adds to a month's estimate, or takes off it,
// against the limit.
func (b telling) increaseAgainst(result policy.Result, over bool) (figure, limit string) {
	increase, err := decimal.ParseNumber(result.IncreaseAmount)
	if b.Amounts != amountsShown || result.LimitAmount == "" || result.IncreaseAmount == "" || err != nil {
		return "an infrastructure estimate adds " + moreWord(over) + " than the infrastructure increase limit allows", ""
	}
	figure = "an infrastructure estimate adds nothing"
	switch increase.Sign() {
	case 1:
		figure = "an infrastructure estimate adds " + Money(result.LimitCurrency, increase.String()) + " a month"
	case -1:
		figure = "an infrastructure estimate takes " + Money(result.LimitCurrency, decimal.Decimal{}.Sub(increase).String()) + " a month off"
	}
	if period, one := b.estimatedMonth(result.LimitCurrency); one {
		figure += " for " + period.String()
	}
	if slices.ContainsFunc(b.Estimates, func(e BlockEstimate) bool {
		return e.Currency == result.LimitCurrency && e.Covers == focusfile.CoversPart
	}) {
		// What the resources left out add is not in the increase. Those that a
		// change set leaves out add nothing.
		figure += aside(focusfile.CoversPart)
	}
	return figure, ", " + standingWord(over) + " the " + Money(result.LimitCurrency, result.LimitAmount) + " infrastructure increase limit"
}

// moreWord says on which side of a limit an increase stands.
func moreWord(over bool) string {
	if over {
		return "more"
	}
	return "no more"
}

// estimatedMonth is the one calendar month the estimates in a currency are
// for. The object does not say which estimate the change adds most to, so
// estimates for several months name none.
func (b Block) estimatedMonth(currency string) (month Period, one bool) {
	for _, estimate := range b.Estimates {
		period, monthly := estimate.month()
		if estimate.Currency != currency || !monthly {
			continue
		}
		if one && !period.Start.Equal(month.Start) {
			return Period{}, false
		}
		month, one = period, true
	}
	return month, one && b.EstimatesOmitted == 0
}

// month is the one calendar month an estimate is for.
func (e BlockEstimate) month() (month Period, monthly bool) {
	period, timed := e.period()
	if !timed || !(policy.EstimateFigure{Start: period.Start, End: period.End}).Monthly() {
		return Period{}, false
	}
	return period, true
}

// period is the charge period an estimate is for, false when it states none.
func (e BlockEstimate) period() (period Period, timed bool) {
	start, startErr := time.Parse(focus.InstantLayout, e.ChargePeriodStart)
	end, endErr := time.Parse(focus.InstantLayout, e.ChargePeriodEnd)
	return Period{Start: start, End: end}, startErr == nil && endErr == nil
}

// unpricedChanges names the parts of the change that the infrastructure
// increase leaves out because they have no price, or a price on one side of
// the change only, so that no verdict of the rule hides them. Where no rule is
// on the increase it names those that the estimate leaves out, unless
// budgetWithout names what has no price. The rows count them, and the note
// beside the rows names the first of them. The parts with no price that the
// change does not touch are counted after them, as the month leaves those out
// too. It is empty when nothing is left out.
func (i Input) unpricedChanges() string {
	count, from := 0, "estimate"
	for _, figure := range i.Ledger.Infrastructure.Figures {
		count += figure.Stated.Unpriced
	}
	if i.budgetNoPrice().parts > 0 {
		count = 0
	}
	if i.Verdict != nil {
		for _, result := range i.Verdict.Results {
			if result.Rule == policy.RuleInfrastructureIncrease {
				count, from = result.UnpricedChanges, "increase"
			}
		}
	}
	still := i.unpricedStill(count)
	if count == 0 && still == 0 {
		return ""
	}
	if count == 0 {
		return fmt.Sprintf("%d %s, so the estimate leaves %s out.", still, plural(still, "part that the change does not touch has no price", "parts that the change does not touch have no price"), plural(still, "it", "them"))
	}
	var names []string
	if i.EstimateNote != nil {
		several := i.severalProjects()
		for _, part := range i.EstimateNote.UnpricedChanges[:min(len(i.EstimateNote.UnpricedChanges), count)] {
			names = append(names, partName(part, several))
		}
	}
	said := fmt.Sprintf("The change adds or changes %d %s no price, so the %s leaves %s out", count, plural(count, "part that has", "parts that have"), from, plural(count, "it", "them")) + listedParts(names, count)
	if still > 0 {
		said += fmt.Sprintf(" %d more %s.", still, plural(still, "that does not change has no price either", "that do not change have no price either"))
	}
	return said
}

// unpricedStill counts the parts with no price that the change does not touch,
// beside the changed ones counted. The note counts all that have none after the
// change and names some, so it is zero where the note does not name every
// changed part among them, and where budgetWithout names them all.
func (i Input) unpricedStill(changed int) int {
	note := i.EstimateNote
	if note == nil || len(i.Ledger.Infrastructure.Figures) == 0 || i.budgetNoPrice().parts > 0 || len(note.UnpricedChanges)+note.UnpricedChangesMore != changed || note.UnpricedChangesMore > 0 {
		return 0
	}
	for _, part := range note.UnpricedChanges {
		if !slices.ContainsFunc(note.NoPrice, func(of focusfile.NoPricePart) bool { return of.UnpricedPart == part }) {
			return 0
		}
	}
	return len(note.NoPrice) + note.NoPriceMore - changed
}

// partName names a part with no price, or the whole resource. The note's
// reader holds a part's name to lower-case words.
func partName(part focusfile.UnpricedPart, several bool) string {
	name := inProject(part.Project, several) + cleanAddress(part.Resource).Code()
	if part.Part != "" {
		name += ", " + part.Part
	}
	return name
}

// listedParts ends a sentence that counts parts with their names, and counts
// those that names leaves out.
func listedParts(names []string, count int) string {
	if len(names) == 0 {
		return ". The estimate's log names " + plural(count, "it", "each") + "."
	}
	if more := count - len(names); more > 0 {
		names = append(names, fmt.Sprintf("%d more", more))
	}
	if last := len(names) - 1; last > 0 {
		names[last] = "and " + names[last]
	}
	return ": " + strings.Join(names, "; ") + "."
}

// noPrice counts the parts of a plan that a budget is judged without, because
// no price answers them, those of them that had a price before the change, and
// those that are a whole resource of an estimate Costroid made.
type noPrice struct {
	parts, had, whole int
	// resources says that the count is of resources, which the estimate does
	// not name.
	resources bool
}

// titled says that the check's title speaks of the parts, and that a plan
// within its budget is not said to be whole: a resource has no price at all, or
// the change took one away. The line under the title counts the smaller parts,
// and the resources another estimator found no price for.
func (n noPrice) titled() bool { return n.whole > 0 || n.had > 0 }

// noun is the word for what is counted.
func (n noPrice) noun() string {
	if n.resources {
		return plural(n.parts, "resource", "resources")
	}
	return plural(n.parts, "part", "parts")
}

// sentence is what the check's title says of the parts.
func (n noPrice) sentence() string {
	switch {
	case n.had == 0:
		return fmt.Sprintf("%d %s of the plan %s no price.", n.parts, n.noun(), plural(n.parts, "has", "have"))
	case n.had == n.parts:
		return fmt.Sprintf("%d %s of the plan had a price before the change and %s none after it.", n.parts, n.noun(), plural(n.parts, "has", "have"))
	}
	return fmt.Sprintf("%d parts of the plan have no price, and %d of them had one before the change.", n.parts, n.had)
}

// lacking is what one estimate in a currency lacks a price for.
type lacking struct {
	currency string
	noPrice
}

// lackingOf reads what the estimates of an object lack. What no price matched is
// of the plans Costroid priced, and an estimate of HCP Terraform is told by the
// name of its source. An object older than result/v0.32 counts the resources and
// not the parts, and does not say which had a price before.
func lackingOf(estimates []BlockEstimate, left *BlockLeftOut) []lacking {
	var all []lacking
	for _, estimate := range estimates {
		if estimate.LeftOut != nil {
			of := lacking{estimate.Currency, noPrice{parts: estimate.LeftOut.Resources, resources: true}}
			switch {
			case estimate.Source == hcpterraform.DefaultSource:
			case left != nil && left.NoPrice != nil:
				of.noPrice = noPrice{parts: left.NoPrice.Parts, had: left.NoPrice.HadPrice, whole: left.NoPrice.Resources}
			default:
				of.whole = of.parts
			}
			all = append(all, of)
		}
	}
	return all
}

// budgetLacks is what the infrastructure budget of a verdict is judged without:
// nothing where the rule held no estimate to its amount. Two estimates can be of
// the same plan, so the parts of one are counted, and never those of both: of one
// the title speaks of before another, and then of the one that lacks most.
func budgetLacks(verdict *policy.Verdict, estimates []lacking) noPrice {
	var most noPrice
	if verdict == nil {
		return most
	}
	index := slices.IndexFunc(verdict.Results, func(result policy.Result) bool { return result.Rule == policy.RuleInfrastructureBudget })
	if index < 0 || !standsWithin(verdict.Results[index]) && verdict.Results[index].Reason != policy.ReasonOverLimit {
		return most
	}
	for _, of := range estimates {
		if of.currency != verdict.Results[index].LimitCurrency || most.titled() && !of.titled() {
			continue
		}
		if of.titled() && !most.titled() || of.parts > most.parts || of.parts == most.parts && of.had > most.had {
			most = of.noPrice
		}
	}
	return most
}

// budgetNoPrice is budgetLacks of the report's own estimates, or of those of the
// earlier report it repeats. The note beside the rows counts the parts of the
// plans Costroid priced. An estimator that is not Costroid leaves none, and its
// rows count the resources that no price matched.
func (i Input) budgetNoPrice() noPrice {
	estimates := lackingOf(i.earlier.Estimates, i.earlier.LeftOut)
	for _, figure := range i.Ledger.Infrastructure.Figures {
		of := lacking{figure.Currency, noPrice{parts: figure.Stated.Unmatched, resources: true}}
		switch {
		case figure.Stated.Qualities == nil:
		case i.EstimateNote == nil:
			of.whole = of.parts
		default:
			note := i.EstimateNote.NoteParts
			of.noPrice = noPrice{parts: len(note.NoPrice) + note.NoPriceMore, had: note.HadPrice, whole: note.NoPriceWhole}
		}
		estimates = append(estimates, of)
	}
	return budgetLacks(i.Verdict, estimates)
}

// noPriceNamed are the parts with no price that this run's note names, or the
// earlier report whose estimates it repeats.
func (i Input) noPriceNamed() []focusfile.NoPricePart {
	switch {
	case i.EstimateNote != nil && len(i.EstimateNote.NoPrice) > 0:
		return i.EstimateNote.NoPrice
	case i.earlier.LeftOut != nil && i.earlier.LeftOut.NoPrice != nil:
		return i.earlier.LeftOut.NoPrice.Named
	}
	return nil
}

// budgetWithout names the parts of the plan the infrastructure budget is judged
// without, so that no verdict of the rule hides them, those that had a price
// before the change first. It is empty when the budget was held to every part.
func (i Input) budgetWithout() string {
	lacks := i.budgetNoPrice()
	if lacks.parts == 0 {
		return ""
	}
	var had, never []string
	several := i.severalProjects()
	for _, part := range i.noPriceNamed() {
		if part.HadPrice {
			had = append(had, partName(part.UnpricedPart, several))
		} else {
			never = append(never, partName(part.UnpricedPart, several))
		}
	}
	budget := fmt.Sprintf("The infrastructure budget is judged without %d %s of the plan that ", lacks.parts, lacks.noun())
	switch {
	case lacks.resources:
		return budget + plural(lacks.parts, "has", "have") + " no price."
	case lacks.had == 0:
		return budget + plural(lacks.parts, "has", "have") + " no price" + listedParts(never, lacks.parts)
	case lacks.had == lacks.parts:
		return budget + "had a price before the change and " + plural(lacks.parts, "has", "have") + " none after it" + listedParts(had, lacks.parts)
	case len(had) == 0:
		return budget + fmt.Sprintf("have no price, and %d of them had one before the change", lacks.had) + listedParts(nil, lacks.parts)
	}
	text := budget + fmt.Sprintf("have no price. %d of them had one before the change", lacks.had) + listedParts(had, lacks.had)
	if len(never) == 0 {
		return text
	}
	return text + " The rest had none" + listedParts(never, lacks.parts-lacks.had)
}

// infrastructureSentence is the own line of the infrastructure budget and of
// the infrastructure increase, after its label. It names the amount the
// setting states and never an estimate's: the comment states each one. lacks
// says that the title speaks of what has no price, which budgetWithout names.
func infrastructureSentence(result policy.Result, shown, lacks bool) string {
	held, over, within := "budget", "an estimate for a month is over", "every estimate is within"
	if result.Rule == policy.RuleInfrastructureIncrease {
		held, over, within = "limit", "the change adds more than", "the change adds no more than"
	} else if lacks {
		within = "what has a price is within"
	}
	limit := "the " + held
	if shown && result.LimitAmount != "" {
		limit = "the " + Money(result.LimitCurrency, result.LimitAmount) + " " + held
	}
	switch result.Reason {
	case policy.ReasonOverLimit:
		return over + " " + limit + "."
	case policy.ReasonWithinLimit:
		return within + " " + limit + "."
	case policy.ReasonUnverifiedRows:
		return within + " " + limit + ", by the job's own figures, so this rule stays neutral."
	case policy.ReasonNoEstimate:
		return "the rows hold no infrastructure estimate, so the rule did not run."
	case policy.ReasonOtherCurrency:
		return "an estimate is not in " + result.LimitCurrency + ", and Costroid converts none, so the rule cannot pass."
	case policy.ReasonOtherPeriod:
		return "an estimate is not for one calendar month, so the rule cannot pass."
	case policy.ReasonChangesOnly:
		return "an estimate holds only the resources that change, so whether the whole month is within " + limit + " could not be judged."
	case policy.ReasonPartOnly:
		judged := "the whole month is within"
		if result.Rule == policy.RuleInfrastructureIncrease {
			judged = within
		}
		return "an estimate holds only part of the resources, so whether " + judged + " " + limit + " could not be judged."
	case policy.ReasonNoPriorCost:
		return "an estimate does not state the cost before the change, so the rule cannot pass."
	}
	return "the rule did not run."
}
