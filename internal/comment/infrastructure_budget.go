package comment

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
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
// infrastructure budget: the estimate it names against the budget. The
// estimate's source came from the workflow, and the sentence is plain text
// on every surface, so it names no source: the infrastructure section does.
func (b telling) infrastructureAgainst(result policy.Result, over bool) (figure, limit string) {
	shown := b.Amounts == amountsShown
	estimate, period, found := b.heldEstimate(result)
	if !shown || !found {
		return "an infrastructure estimate is " + standingWord(over) + " the " + infrastructureLimit(result, shown), ""
	}
	return "an infrastructure estimate is " + Money(estimate.Currency, estimate.ListCost) + " for " + period.String() + aside(estimate.Covers), ", " + standingWord(over) + " the " + infrastructureLimit(result, true)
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
// the change only, so that no verdict of the rule hides them. The rows count
// them, and the note beside the rows names the first of them. It is empty
// when the rule did not run or left nothing out.
func (i Input) unpricedChanges() string {
	if i.Verdict == nil {
		return ""
	}
	index := slices.IndexFunc(i.Verdict.Results, func(result policy.Result) bool { return result.Rule == policy.RuleInfrastructureIncrease })
	if index < 0 || i.Verdict.Results[index].UnpricedChanges == 0 {
		return ""
	}
	count := i.Verdict.Results[index].UnpricedChanges
	var names []string
	if i.EstimateNote != nil {
		several := i.severalProjects()
		for _, part := range i.EstimateNote.UnpricedChanges[:min(len(i.EstimateNote.UnpricedChanges), count)] {
			// The note's reader holds a part's name to lower-case words.
			name := inProject(part.Project, several) + cleanAddress(part.Resource).Code()
			if part.Part != "" {
				name += ", " + part.Part
			}
			names = append(names, name)
		}
	}
	sentence := fmt.Sprintf("The change adds or changes %d %s no price, so the increase leaves %s out", count, plural(count, "part that has", "parts that have"), plural(count, "it", "them"))
	if len(names) == 0 {
		return sentence + ". The estimate's log names " + plural(count, "it", "each") + "."
	}
	if more := count - len(names); more > 0 {
		names = append(names, fmt.Sprintf("%d more", more))
	}
	if last := len(names) - 1; last > 0 {
		names[last] = "and " + names[last]
	}
	return sentence + ": " + strings.Join(names, "; ") + "."
}

// infrastructureSentence is the own line of the infrastructure budget and of
// the infrastructure increase, after its label. It names the amount the
// setting states and never an estimate's: the comment states each one.
func infrastructureSentence(result policy.Result, shown bool) string {
	held, over, within := "budget", "an estimate for a month is over", "every estimate is within"
	if result.Rule == policy.RuleInfrastructureIncrease {
		held, over, within = "limit", "the change adds more than", "the change adds no more than"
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
		return "an estimate a workflow step wrote cannot satisfy a " + held + ". " + capital(within) + " " + limit + "."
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
