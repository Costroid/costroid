package comment

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"github.com/Costroid/costroid/internal/decimal"
)

// Reverted is a merged pull request that the report's own says it reverts,
// with what the check runs on its last commit recorded. Any job of the
// repository can write a check run, so the costs are claims. The line says
// recorded, and no total, rule, output or result object reads one.
type Reverted struct {
	PullRequest int
	// Costs are its runs at list, one amount per currency over every basis,
	// in the currencies' order.
	Costs []RevertedCost
	// AtLeast says that some of its runs can be missing from Costs.
	AtLeast bool
}

// RevertedCost is what the recorded runs of a reverted pull request cost in
// one currency.
type RevertedCost struct {
	Currency string
	Cost     decimal.Decimal
}

const (
	// maxRevertedNamed is the most pull requests the line names, each with its
	// own cost, and maxRevertedLine the most bytes of a line that names more
	// than one: two lines of 72. A longer one counts them and adds them up.
	maxRevertedNamed = 3
	maxRevertedLine  = 144
)

// cost states the costs, such as "at least USD 3.10".
func (r Reverted) cost() string {
	amounts := make([]string, len(r.Costs))
	for index, cost := range r.Costs {
		amounts[index] = Money(cost.Currency, cost.Cost.String())
	}
	if r.AtLeast {
		return "at least " + listed(amounts, 0)
	}
	return listed(amounts, 0)
}

// revertedLine says what the recorded runs of the pull requests this one
// reverts cost. One that no check run gives a cost is not named. Withheld, the
// line is left out, because its amount is all it says.
func (i Input) revertedLine(shown bool) string {
	pulls := slices.DeleteFunc(slices.Clone(i.Reverted), func(pull Reverted) bool { return len(pull.Costs) == 0 })
	switch {
	case !shown || len(pulls) == 0:
		return ""
	case len(pulls) == 1:
		return fmt.Sprintf("Reverts #%d, whose recorded agent runs cost %s at list prices.", pulls[0].PullRequest, pulls[0].cost())
	case len(pulls) <= maxRevertedNamed:
		named := make([]string, len(pulls))
		for index, pull := range pulls {
			named[index] = "#" + strconv.Itoa(pull.PullRequest) + " (" + pull.cost() + ")"
		}
		line := "Reverts " + listed(named, 0) + ", the cost of their recorded agent runs at list prices."
		if len(line) <= maxRevertedLine {
			return line
		}
	}
	return fmt.Sprintf("Reverts %d %ss whose recorded agent runs cost %s together at list prices.", len(pulls), i.request(), together(pulls).cost())
}

// together adds the pull requests' costs up, each currency on its own.
func together(pulls []Reverted) Reverted {
	var sum Reverted
	for _, pull := range pulls {
		sum.AtLeast = sum.AtLeast || pull.AtLeast
		for _, cost := range pull.Costs {
			at, found := slices.BinarySearchFunc(sum.Costs, cost, func(a, b RevertedCost) int { return cmp.Compare(a.Currency, b.Currency) })
			if !found {
				sum.Costs = slices.Insert(sum.Costs, at, RevertedCost{Currency: cost.Currency})
			}
			sum.Costs[at].Cost = sum.Costs[at].Cost.Add(cost.Cost)
		}
	}
	return sum
}
