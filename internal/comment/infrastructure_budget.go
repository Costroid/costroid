package comment

import (
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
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
	return "an infrastructure estimate is " + Money(estimate.Currency, estimate.ListCost) + " for " + period.String(), ", " + standingWord(over) + " the " + infrastructureLimit(result, true)
}

// infrastructureSentence is the infrastructure budget's own line, after its
// label. It names the budget and never an estimate's amount: the
// infrastructure section states each one.
func infrastructureSentence(result policy.Result, shown bool) string {
	budget := "the budget"
	if shown && result.LimitAmount != "" {
		budget = "the " + Money(result.LimitCurrency, result.LimitAmount) + " budget"
	}
	switch result.Reason {
	case policy.ReasonOverLimit:
		return "an estimate for a month is over " + budget + "."
	case policy.ReasonWithinLimit:
		return "every estimate is within " + budget + "."
	case policy.ReasonUnverifiedRows:
		return "an estimate a workflow step wrote cannot satisfy a budget. Every estimate is within " + budget + "."
	case policy.ReasonNoEstimate:
		return "the rows hold no infrastructure estimate, so the rule did not run."
	case policy.ReasonOtherCurrency:
		return "an estimate is not in " + result.LimitCurrency + ", and Costroid converts none, so the rule cannot pass."
	case policy.ReasonOtherPeriod:
		return "an estimate is not for one calendar month, so the rule cannot pass."
	}
	return "the rule did not run."
}
