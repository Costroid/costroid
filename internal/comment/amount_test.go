package comment

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/policy"
)

// TestASentenceStatesAnAmountToTheCent holds how a sentence writes an amount:
// to the smallest unit of its currency, half away from zero, two digits at
// least of a small one, and further only where a limit is near.
func TestASentenceStatesAnAmountToTheCent(t *testing.T) {
	for _, tc := range []struct {
		currency, exact string
		limits          []string
		want            string
	}{
		{"USD", "16.1171875", nil, "USD 16.12"},
		{"USD", "5", nil, "USD 5.00"},
		{"USD", "0", nil, "USD 0.00"},
		{"USD", "1.005", nil, "USD 1.01"},
		{"USD", "-1.005", nil, "USD -1.01"},
		{"USD", "-0.0004321", nil, "USD -0.00043"},
		{"USD", "0.125", nil, "USD 0.13"},
		{"USD", "0.0517", nil, "USD 0.052"},
		{"USD", "0.0996", nil, "USD 0.10"},
		{"USD", "0.001619725", nil, "USD 0.0016"},
		{"USD", "0.0000088", nil, "USD 0.0000088"},
		{"USD", "123456789012345678901234567.895", nil, "USD 123456789012345678901234567.90"},
		{"JPY", "1234.5", nil, "JPY 1235"},
		{"JPY", "0.43", nil, "JPY 0.43"},
		{"KWD", "3.1235", nil, "KWD 3.124"},
		{"KWD", "3", nil, "KWD 3.000"},
		{"XYZ", "3.125", nil, "XYZ 3.13"},
		{"USD", "5.004", []string{"5"}, "USD 5.004"},
		{"USD", "4.996", []string{"5"}, "USD 4.996"},
		{"USD", "4.99999", []string{"5"}, "USD 4.99999"},
		{"USD", "5", []string{"5"}, "USD 5.00"},
		{"USD", "5.0049", []string{"5"}, "USD 5.005"},
		{"USD", "5.004", []string{"7", "5.01"}, "USD 5.00"},
		{"USD", "5.004", []string{"5.0035"}, "USD 5.004"},
		{"USD", "0.001619725", []string{"0.0016"}, "USD 0.00162"},
		{"JPY", "500.3", []string{"500"}, "JPY 500.3"},
	} {
		var limits []decimal.Decimal
		for _, limit := range tc.limits {
			limits = append(limits, decimal.MustParse(limit))
		}
		if got := Cents(tc.currency, tc.exact, limits...); got != tc.want {
			t.Errorf("%s %s beside %v reads %q, want %q", tc.currency, tc.exact, tc.limits, got, tc.want)
		}
	}
}

// drawnAmounts finds each amount of a sentence, with its sign.
var drawnAmounts = regexp.MustCompile(`USD (-?[0-9]+(?:\.[0-9]+)?)`)

func drawnIn(t *testing.T, text string) []decimal.Decimal {
	t.Helper()
	var amounts []decimal.Decimal
	for _, found := range drawnAmounts.FindAllStringSubmatch(text, -1) {
		amounts = append(amounts, decimal.MustParse(found[1]))
	}
	return amounts
}

// near makes an amount of up to eight places close to another, on it or on
// either side.
func near(random *rand.Rand, amount decimal.Decimal) decimal.Decimal {
	return amount.Add(decimal.FromInt(random.Int64N(2001) - 1000).DivPow10(random.IntN(7) + 2))
}

// TestARoundedAmountKeepsItsSideOfEveryLimit draws amounts close to limits,
// above and below zero, and holds each to the side of each limit that the
// exact amount is on. It holds the rounding to the nearest amount of its
// places too, and a drawn amount never to a zero that the exact one is not.
func TestARoundedAmountKeepsItsSideOfEveryLimit(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	further := 0
	for range 200000 {
		limit := decimal.FromInt(random.Int64N(4001) - 2000).DivPow10(random.IntN(5))
		limits := []decimal.Decimal{limit, near(random, limit)}
		amount := near(random, limits[random.IntN(2)])
		drawn := beside("USD", amount, limits)
		for _, limit := range limits {
			if drawn.Cmp(limit) != amount.Cmp(limit) {
				t.Fatalf("%s reads %s, on another side of %s", amount, drawn, limit)
			}
		}
		if (drawn.Sign() == 0) != (amount.Sign() == 0) {
			t.Fatalf("%s reads %s", amount, drawn)
		}
		half := decimal.FromInt(5).DivPow10(max(minPlaces, drawn.Scale()) + 1)
		if unsigned(drawn.Sub(amount)).Cmp(half) > 0 {
			t.Fatalf("%s reads %s, which is not the nearest", amount, drawn)
		}
		if drawn.Scale() > max(minPlaces, smallPlaces(amount)) {
			further++
		}
	}
	if further < 1000 {
		t.Fatalf("%d of the amounts needed a further digit: the test makes too few close ones", further)
	}
}

// TestNoSentenceOfARuleReadsAgainstItsVerdict writes the title and the rule's
// own line for costs close to what each rule allows, and reads the amounts in
// them back as a person would: the cost over the limit exactly where the
// verdict says so. An increase is worked out from the median, and a P95 limit
// from the P95 and its factor.
func TestNoSentenceOfARuleReadsAgainstItsVerdict(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	runs := policy.MinP95Runs
	// reached is the limit a reader works out of the amounts after the cost.
	rules := map[string]struct {
		result  policy.Result
		reached func(read []decimal.Decimal) decimal.Decimal
	}{
		policy.RuleRunBudget:          {policy.Result{LimitUSD: "5"}, func(read []decimal.Decimal) decimal.Decimal { return read[0] }},
		policy.RuleRunCostThreshold:   {policy.Result{LimitUSD: "0.0032"}, func(read []decimal.Decimal) decimal.Decimal { return read[0] }},
		policy.RulePullRequestBudget:  {policy.Result{LimitUSD: "20.5"}, func(read []decimal.Decimal) decimal.Decimal { return read[0] }},
		policy.RuleMonthlyBudget:      {policy.Result{LimitUSD: "100"}, func(read []decimal.Decimal) decimal.Decimal { return read[0] }},
		policy.RuleRunIncrease:        {policy.Result{LimitUSD: "1.5", BaselineUSD: "2.34567891"}, func(read []decimal.Decimal) decimal.Decimal { return read[0].Add(read[1]) }},
		policy.RuleRunIncreasePercent: {policy.Result{LimitPercent: "12.5", BaselineUSD: "0.04321987"}, func(read []decimal.Decimal) decimal.Decimal { return read[0].Mul(decimal.MustParse("1.125")) }},
		policy.RuleRunP95:             {policy.Result{P95USD: "1.23456789", LimitFactor: "1.5", BaselineRuns: &runs}, func(read []decimal.Decimal) decimal.Decimal { return read[0].Mul(decimal.MustParse("1.5")) }},
	}
	for rule, tc := range rules {
		result := tc.result
		result.Rule = rule
		limit, stated := costLimit(result)
		if !stated {
			t.Fatalf("%s states no limit", rule)
		}
		for range 300 {
			cost := near(random, limit)
			if cost.Sign() <= 0 {
				continue
			}
			result.CostUSD = cost.String()
			result.Outcome, result.Reason = policy.Pass, policy.ReasonWithinLimit
			conclusion, over := policy.Success, cost.Cmp(limit) > 0
			if over {
				result.Outcome, result.Reason, conclusion = policy.Fail, policy.ReasonOverLimit, policy.Failure
				if result.BaselineUSD != "" || result.P95USD != "" {
					result.Reason = policy.ReasonOverBaseline
				}
			}
			fields := sampleFields()
			fields.cost = cost.String()
			input := withVerdict(t, &policy.Verdict{Conclusion: conclusion, Results: []policy.Result{result}})
			input.Ledger = ledgerOf(t, fields)
			line := resultSentence(result, 0, true, input.addedBases(), RequestNoun(AccountGitHub), false)
			for _, sentence := range []string{VerdictSentence(input), line} {
				read := drawnIn(t, sentence)
				if len(read) < 2 {
					t.Fatalf("%s: %q states no cost beside a limit", rule, sentence)
				}
				if reached := tc.reached(read[1:]); (read[0].Cmp(reached) > 0) != over {
					t.Fatalf("%s: a cost of %s against %s reads %q, which a person works out to %s", rule, cost, limit, sentence, reached)
				}
			}
		}
	}
}

// TestOneAmountHasOneReading reads the comment of a run a little over its
// budget: each place that states the run's cost states it alike, and none
// states it as the budget.
func TestOneAmountHasOneReading(t *testing.T) {
	body := readable(commentOf(t, goldenStates(t)["run-budget-just-over"]))
	if count := strings.Count(body, "USD 0.00162 "); count != 4 {
		t.Errorf("%d places state the run's cost as USD 0.00162, want the title, the table, the cap's line and the fold's label:\n%s", count, body)
	}
	if strings.Contains(body, "USD 0.0016 at list") {
		t.Errorf("the comment states the run's cost as its budget:\n%s", body)
	}
}

// TestAnEstimateReadsOnItsSideOfItsLimits draws estimates close to an
// infrastructure budget, whose change is close to an increase limit or as far
// below zero, and reads the amounts of the figure's own line back. A saving
// names what the change takes off, and the table of projects gives it a minus.
func TestAnEstimateReadsOnItsSideOfItsLimits(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 6))
	budget, increase := decimal.MustParse("500"), decimal.MustParse("2.5")
	verdict := &policy.Verdict{Results: []policy.Result{
		{Rule: policy.RuleInfrastructureBudget, LimitAmount: "500", LimitCurrency: "USD"},
		{Rule: policy.RuleInfrastructureIncrease, LimitAmount: "2.5", LimitCurrency: "USD"},
	}}
	limits := limitsOf(verdict, nil)
	for range 5000 {
		cost, change := near(random, budget), near(random, increase)
		if random.IntN(2) == 0 {
			change = decimal.Decimal{}.Sub(change)
		}
		prior := cost.Sub(change)
		figure := InfrastructureFigure{Currency: "USD", Basis: "estimate", Cost: cost, Stated: StatedNotes{Prior: &prior, Change: &change}}
		line := figure.line(true, limits)
		read := drawnIn(t, line)
		if change.Sign() == 0 {
			read = append([]decimal.Decimal{{}}, read...)
		}
		if len(read) != 2 {
			t.Fatalf("%q states %d amounts", line, len(read))
		}
		if strings.Contains(line, "takes ") != (change.Sign() < 0) {
			t.Fatalf("a change of %s reads %q", change, line)
		}
		if read[0].Cmp(increase) != unsigned(change).Cmp(increase) || read[1].Cmp(budget) != cost.Cmp(budget) {
			t.Fatalf("a change of %s to %s reads %q beside limits of %s and %s", change, cost, line, increase, budget)
		}
		signed := limits.signed("USD", change)
		if strings.HasPrefix(signed, "-") != (change.Sign() < 0) || strings.HasPrefix(signed, "+") != (change.Sign() > 0) {
			t.Fatalf("a change of %s reads %q", change, signed)
		}
	}
}
