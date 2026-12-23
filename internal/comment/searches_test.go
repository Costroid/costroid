package comment

import (
	"context"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/policy"
)

// searchedFields is a row of a request that ran web searches, noted the way
// the run writes it, at USD 0.0517 of tokens.
func searchedFields(basis string, searches focus.WebSearches) rowFields {
	fields := sampleFields()
	fields.cost, fields.basis = "0.0517", basis
	fields.agent, fields.model = "claude-code", "claude-opus-5-5"
	fields.priceID = "anthropic:claude-opus-5-5:global:standard:all:output"
	fields.description = "claude-opus-5-5 output tokens; " + searches.Note()
	return fields
}

// searchedInput is a report on a run of USD 0.0517 of tokens and three web
// searches at USD 0.01, which cost USD 0.0817. Its cap and its run budget are
// USD 0.06, which the tokens alone keep, and an earlier run cost USD 0.02.
func searchedInput(t *testing.T) Input {
	t.Helper()
	each := decimal.MustParse("0.01")
	input := realInput(t)
	searched := searchedFields("measured", focus.WebSearches{Count: 3, Each: &each})
	input.Ledger = ledgerOf(t, searched)
	budget := decimal.MustParse("0.06")
	input.Budget = &budget
	usage, err := policy.ReadUsage(strings.NewReader(searched.line()))
	if err != nil {
		t.Fatal(err)
	}
	config := settings("policy:\n  run_budget_usd: \"0.06\"\n  pr_budget_usd: \"0.08\"\n")
	config.Ref, config.FromBase = exampleBase, true
	verdict, err := policy.Evaluate(context.Background(), policy.Request{
		Usage: usage, Trust: policy.Unverified, Config: config, Start: policy.Start{At: goldenStart}, At: afterPeriod,
		Lifetime: &policy.Lifetime{USD: decimal.MustParse("0.02"), Trust: policy.Unverified},
	})
	if err != nil {
		t.Fatal(err)
	}
	input.Verdict = &verdict
	input.Lifetime = &Lifetime{Figures: []LifetimeFigure{{Currency: "USD", Basis: "measured", Cost: decimal.MustParse("0.0717"), Reports: 2}}}
	return input
}

// TestNoSurfaceCallsACostWithoutItsSearchesMeasured reads every surface of a
// run whose rows leave web searches out: none names the basis Measured, each
// says what is left out, and the copy that withholds amounts names no count.
func TestNoSurfaceCallsACostWithoutItsSearchesMeasured(t *testing.T) {
	const paragraph = "3 web searches are left out of USD 0.0517: they are priced apart from the tokens. At list they cost USD 0.03, so the run comes to USD 0.0817 with them. The budgets of this check do not count web searches."
	for surface, text := range surfaceTexts(t, searchedInput(t)) {
		if strings.Contains(text, "Measured") {
			t.Errorf("%s calls the cost Measured:\n%s", surface, text)
		}
		if !strings.Contains(text, paragraph) || !strings.Contains(text, "USD 0.0517 at list (Tokens only, web searches left out)") {
			t.Errorf("%s does not say what is left out:\n%s", surface, text)
		}
	}
	for surface, text := range surfaceTexts(t, withheld(searchedInput(t))) {
		if strings.Contains(text, "Measured") || !strings.Contains(text, "Web searches are left out") || strings.Contains(text, "3 web searches") || strings.Contains(text, "0.03") {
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
