package comment

import (
	"context"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/policy"
)

// searchedFields is a row of USD 0.0517 of tokens that notes the web searches
// of its request which no row prices.
func searchedFields(basis string, searches focus.WebSearches) rowFields {
	fields := sampleFields()
	fields.cost, fields.basis = "0.0517", basis
	fields.agent, fields.model = "claude-code", "claude-opus-5-5"
	fields.priceID = "anthropic:claude-opus-5-5:global:standard:all:output"
	fields.description = "claude-opus-5-5 output tokens; " + searches.Note()
	return fields
}

// searchRow is the row of a request's web searches, at the USD 10 per 1,000
// of the catalog, beside the row of its tokens.
func searchRow(count int64) rowFields {
	fields := searchedFields("measured", focus.WebSearches{Count: 1})
	fields.searches, fields.cost = count, decimal.FromInt(count).DivPow10(2).String()
	fields.description = "claude-opus-5-5 web searches"
	return fields
}

// tokenRow is the row of tokens beside searchRow.
func tokenRow() rowFields {
	fields := searchedFields("measured", focus.WebSearches{Count: 1})
	fields.description = "claude-opus-5-5 output tokens"
	return fields
}

// searchedInput is a report on a run of USD 0.0517 of tokens and three web
// searches at USD 0.01, which cost USD 0.0817. Its cap and its run budget are
// USD 0.06, which the tokens alone keep, and an earlier run cost USD 0.02, so
// the searches take the pull request past USD 0.08 too.
func searchedInput(t *testing.T) Input {
	t.Helper()
	return searchedReport(t, tokenRow(), searchRow(3))
}

// earlierSearchedInput is the report on the rows of the same run by the
// release before the class web_search: a note says what the cost leaves out.
func earlierSearchedInput(t *testing.T) Input {
	t.Helper()
	each := decimal.MustParse("0.01")
	return searchedReport(t, searchedFields("measured", focus.WebSearches{Count: 3, Each: &each}))
}

func searchedReport(t *testing.T, rows ...rowFields) Input {
	t.Helper()
	input := realInput(t)
	input.Ledger = ledgerOf(t, rows...)
	var lines []string
	for _, row := range rows {
		lines = append(lines, row.line())
	}
	budget := decimal.MustParse("0.06")
	input.Budget = &budget
	usage, err := policy.ReadUsage(strings.NewReader(strings.Join(lines, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	config := settings("policy:\n  run_budget_usd: \"0.06\"\n  pr_budget_usd: \"0.08\"\n")
	config.Ref, config.FromBase = exampleBase, true
	earlier := decimal.MustParse("0.02")
	verdict, err := policy.Evaluate(context.Background(), policy.Request{
		Usage: usage, Trust: policy.Unverified, Config: config, Start: policy.Start{At: goldenStart}, At: afterPeriod,
		Lifetime: &policy.Lifetime{USD: earlier, Trust: policy.Unverified},
	})
	if err != nil {
		t.Fatal(err)
	}
	input.Verdict = &verdict
	total := earlier
	for _, figure := range input.Ledger.Figures {
		total = total.Add(figure.Cost)
	}
	input.Lifetime = &Lifetime{Figures: []LifetimeFigure{{Currency: "USD", Basis: "measured", Cost: total, Reports: 2}}}
	return input
}

// TestNoSurfaceCallsACostWithoutItsSearchesMeasured reads every surface of a
// run whose rows leave web searches out: none names the basis Measured, each
// says what is left out, and the copy that withholds amounts names no count.
func TestNoSurfaceCallsACostWithoutItsSearchesMeasured(t *testing.T) {
	const paragraph = "3 web searches are left out of USD 0.0517: no row prices them. At list they cost USD 0.03, so the run comes to USD 0.0817 with them. The budgets of this check do not count them."
	for surface, text := range surfaceTexts(t, earlierSearchedInput(t)) {
		if strings.Contains(text, "Measured") {
			t.Errorf("%s calls the cost Measured:\n%s", surface, text)
		}
		if !strings.Contains(text, paragraph) || !strings.Contains(text, "USD 0.0517 at list (Tokens only, web searches left out)") {
			t.Errorf("%s does not say what is left out:\n%s", surface, text)
		}
	}
	for surface, text := range surfaceTexts(t, withheld(earlierSearchedInput(t))) {
		if strings.Contains(text, "Measured") || !strings.Contains(text, "The figures leave out web searches that no row prices.") || strings.Contains(text, "3 web searches") || strings.Contains(text, "0.03") {
			t.Errorf("%s, amounts withheld:\n%s", surface, text)
		}
	}
}

// TestAFigureWithoutSearchesKeepsItsBasis holds a report of two figures to the
// one whose rows note a search.
func TestAFigureWithoutSearchesKeepsItsBasis(t *testing.T) {
	each := decimal.MustParse("0.01")
	euro := sampleFields()
	euro.currency = "EUR"
	input := realInput(t)
	input.Ledger = ledgerOf(t, euro, searchedFields("measured", focus.WebSearches{Count: 3, Each: &each}))
	sentence := VerdictSentence(input)
	if !strings.Contains(sentence, "EUR 0.10 at list (Measured)") || !strings.Contains(sentence, "USD 0.0517 at list (Tokens only, web searches left out)") {
		t.Error(sentence)
	}
}

// surfaceTexts are the comment, the job summary and the check as a person
// reads them, each without the machine block.
func surfaceTexts(t *testing.T, input Input) map[string]string {
	t.Helper()
	texts := map[string]string{}
	for file, text := range renderState(t, input).files() {
		if file != goldenOutputs {
			texts[file], _, _ = strings.Cut(text, "```json")
		}
	}
	return texts
}

// TestTheVerdictNamesTheSearchesThatTookARunOver reads every surface of a run
// whose tokens keep each limit and whose web searches break it: the cost holds
// them and is measured, the verdict, the other broken rule and the cap each say
// the searches took it over, and a copy that withholds amounts names neither
// their number nor their cost.
func TestTheVerdictNamesTheSearchesThatTookARunOver(t *testing.T) {
	const (
		told    = "This run's 3 web searches, which cost USD 0.03 at list, took it over."
		briefly = "This run's web searches took it over."
	)
	input := searchedInput(t)
	sentence := VerdictSentence(input)
	if want := "Over budget: this run cost USD 0.0817 at list (Measured), over the USD 0.06 run budget. " + told; !strings.HasPrefix(sentence, want) {
		t.Errorf("the verdict reads %q", sentence)
	}
	for surface, text := range surfaceTexts(t, input) {
		if strings.Contains(text, "left out") || !strings.Contains(text, "3 web searches are USD 0.03 of USD 0.0817 at list (Measured).") ||
			!strings.Contains(text, "is over the USD 0.08 budget. "+briefly) || !strings.Contains(text, "over the cap. "+briefly) {
			t.Errorf("%s:\n%s", surface, text)
		}
	}
	for surface, text := range surfaceTexts(t, withheld(searchedInput(t))) {
		if !strings.Contains(text, briefly) || strings.Contains(text, "3 web searches") || strings.Contains(text, "0.03") {
			t.Errorf("%s, amounts withheld:\n%s", surface, text)
		}
	}
	// A run whose tokens break the limit too went over without its searches.
	dear := tokenRow()
	dear.cost = "0.09"
	if sentence := VerdictSentence(searchedReport(t, dear, searchRow(3))); !strings.HasPrefix(sentence, "Over budget") || strings.Contains(sentence, "web searches") {
		t.Errorf("a run over by its tokens reads %q", sentence)
	}
}

// TestSearchesTakeARunOverEachLimitAtItsOwnReach holds the clause to the limit
// each rule sets, at a cost of USD 0.0817 with USD 0.03 of searches in it.
func TestSearchesTakeARunOverEachLimitAtItsOwnReach(t *testing.T) {
	searched := Searches{Count: decimal.FromInt(3), Cost: decimal.MustParse("0.03")}
	for name, tc := range map[string]struct {
		result policy.Result
		took   bool
	}{
		"a limit the tokens reach":            {policy.Result{Rule: policy.RuleRunCostThreshold, LimitUSD: "0.0517"}, true},
		"a limit the tokens pass":             {policy.Result{Rule: policy.RuleRunCostThreshold, LimitUSD: "0.0516"}, false},
		"an increase the tokens reach":        {policy.Result{Rule: policy.RuleRunIncrease, BaselineUSD: "0.05", LimitUSD: "0.0017"}, true},
		"an increase the tokens pass":         {policy.Result{Rule: policy.RuleRunIncrease, BaselineUSD: "0.05", LimitUSD: "0.0016"}, false},
		"a percent the tokens reach":          {policy.Result{Rule: policy.RuleRunIncreasePercent, BaselineUSD: "0.047", LimitPercent: "10"}, true},
		"a percent the tokens pass":           {policy.Result{Rule: policy.RuleRunIncreasePercent, BaselineUSD: "0.047", LimitPercent: "9.9"}, false},
		"a P95 limit the tokens reach":        {policy.Result{Rule: policy.RuleRunP95, P95USD: "0.05", LimitFactor: "1.1"}, true},
		"a P95 limit the tokens pass":         {policy.Result{Rule: policy.RuleRunP95, P95USD: "0.05", LimitFactor: "1.03"}, false},
		"a rule that reads no cost":           {policy.Result{Rule: policy.RuleModelAllowlist}, false},
		"a limit withheld with every amount":  {policy.Result{Rule: policy.RuleRunBudget}, false},
		"a limit the run keeps with searches": {policy.Result{Rule: policy.RuleRunBudget, LimitUSD: "0.0817"}, false},
	} {
		tc.result.Outcome, tc.result.CostUSD = policy.Fail, "0.0817"
		if took := searched.broke(tc.result); took != tc.took {
			t.Errorf("%s: %t", name, took)
		}
	}
}

// TestACostWithSomeSearchesLeftOutSaysSo holds a figure that prices one
// request's searches and leaves another's out to a label of its own.
func TestACostWithSomeSearchesLeftOutSaysSo(t *testing.T) {
	input := realInput(t)
	input.Ledger = ledgerOf(t, searchedFields("measured", focus.WebSearches{Count: 2}), searchRow(3))
	if sentence := VerdictSentence(input); !strings.Contains(sentence, "USD 0.0817 at list (Some web searches left out)") {
		t.Error(sentence)
	}
}

// TestARowOfWebSearchesIsHeldToItsUnits refuses a row of searches in a unit of
// tokens, one of part of a search and a row of tokens in the unit of searches.
func TestARowOfWebSearchesIsHeldToItsUnits(t *testing.T) {
	line := searchRow(3).line()
	for name, broken := range map[string]string{
		"a unit of tokens": strings.Replace(line, "1000 Requests", "1000 Tokens", 1),
		"half a search":    strings.NewReplacer(`"ConsumedQuantity":"3"`, `"ConsumedQuantity":"0.5"`, `"PricingQuantity":"0.003"`, `"PricingQuantity":"0.0005"`, `"ListCost":"0.03"`, `"ListCost":"0.005"`).Replace(line),
		"no search":        strings.NewReplacer(`"ConsumedQuantity":"3"`, `"ConsumedQuantity":"0"`, `"PricingQuantity":"0.003"`, `"PricingQuantity":"0"`, `"ListCost":"0.03"`, `"ListCost":"0"`).Replace(line),
		"tokens by search": strings.Replace(tokenRow().line(), "1000000 Tokens", "1000 Requests", 1),
	} {
		if _, err := ReadRows(strings.NewReader(broken)); err == nil {
			t.Errorf("%s is read", name)
		}
	}
	if _, err := ReadRows(strings.NewReader(line)); err != nil {
		t.Error(err)
	}
}
