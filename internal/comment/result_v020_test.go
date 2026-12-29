package comment

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// resultV020SchemaPath is result/v0.20 of Costroid/costroid-schemas, copied.
var resultV020SchemaPath = filepath.Join("testdata", "result-v0.20.schema.json")

// resultV020SchemaSHA256 is the SHA-256 of result/v0.20/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.20/result.schema.json | sha256sum
const resultV020SchemaSHA256 = "7d42bbd183310f8b9920a942e9ca68129102c294314eb1ae873ca60fcccb8a6c"

// resultKeysAddedIn020 are the keys of a policy result that result/v0.20
// added, both infrastructure_increase's.
var resultKeysAddedIn020 = []string{"increase_amount", "unpriced_changes"}

// increaseInput is the report on the golden rows and an estimate's rows,
// under a costroid.yml that lets a change add amount in USD, with the verdict
// the default pack gives over both at the time given.
func increaseInput(t *testing.T, lines, amount string, at time.Time) Input {
	t.Helper()
	input := withHCPEstimate(t, realInput(t), lines)
	agent, err := os.ReadFile(goldenRowsFile)
	if err != nil {
		t.Fatal(err)
	}
	usage, err := policy.ReadUsage(strings.NewReader(string(agent) + lines))
	if err != nil {
		t.Fatal(err)
	}
	input.Verdict = verdictOver(t, usage, "policy:\n  infrastructure_increase:\n    amount: \""+amount+"\"\n    currency: USD\n", policy.Unverified, at)
	return input
}

// unpricedNote is the note beside the rows of a change with three parts that
// have no price, two of them named.
func unpricedNote() *focusfile.EstimateNote {
	note := focusfile.LeftOut(focusfile.DefaultSource, nil, 0).WithUnpriced([]focusfile.UnpricedPart{{Resource: "azurerm_frontdoor.edge"}, {Resource: "aws_lb.api", Part: "capacity units"}})
	return &note
}

// increaseStates are reports under policy.infrastructure_increase, with three
// parts that have no price: the change adds more than the limit, after the
// warn-only period, and in it with a part of the difference priced on one side
// alone; it adds less. Two states have none: the change takes cost off, and an
// estimate does not state the cost before it.
func increaseStates(t *testing.T) map[string]Input {
	t.Helper()
	const adds = "monthly change 45.85"
	unpriced := strings.Replace(hcpEstimateLines(t, "USD"), adds, adds+"; changed parts with no price 3", 1)
	oneSided := strings.Replace(unpriced, adds, adds+"; change priced on one side 5.85", 1)
	lower := hcpEstimateLines(t, "USD", `"prior-monthly-cost": "118.42"`, `"prior-monthly-cost": "190.12"`, `"delta-monthly-cost": "45.85"`, `"delta-monthly-cost": "-25.85"`)
	states := map[string]Input{
		"infrastructure-increase-over":           increaseInput(t, unpriced, "40", afterPeriod),
		"infrastructure-increase-over-warn-only": increaseInput(t, oneSided, "39.99", insidePeriod),
		"infrastructure-increase-within":         increaseInput(t, unpriced, "200", insidePeriod),
		"infrastructure-increase-lower":          increaseInput(t, lower, "0", insidePeriod),
		"infrastructure-increase-no-prior-cost":  increaseInput(t, estimateLines(t, strings.ReplaceAll(twoSubAccounts, "EUR", "USD")), "200", insidePeriod),
	}
	for name, input := range maps.Clone(states) {
		if strings.Contains(input.Ledger.Infrastructure.Rows[0].Resource.Code(), "ce-") && !strings.HasSuffix(name, "lower") {
			input.EstimateNote = unpricedNote()
			states[name] = input
		}
	}
	states["infrastructure-increase-over-withheld"] = withheld(states["infrastructure-increase-over"])
	states["infrastructure-increase-within-withheld"] = withheld(states["infrastructure-increase-within"])
	return states
}

// holdsInfrastructureIncrease reports an input whose verdict holds an
// infrastructure_increase result, which only result/v0.20 holds.
func holdsInfrastructureIncrease(input Input) bool {
	return input.Verdict != nil && slices.ContainsFunc(input.Verdict.Results, func(result policy.Result) bool {
		return result.Rule == policy.RuleInfrastructureIncrease
	})
}

// TestResultV020SchemaCopyMatchesItsDigest holds the copied result/v0.20
// schema to the published file byte for byte, Block's keys to its properties,
// and a policy result's keys and the rules and reasons a verdict gives to the
// ones it states.
func TestResultV020SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV020SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV020SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.20 is %s", got, resultV020SchemaSHA256)
	}
	var document struct {
		ID         string                     `json:"$id"`
		Properties map[string]json.RawMessage `json:"properties"`
		Defs       struct {
			Policy struct {
				Properties struct {
					Results struct {
						Items struct {
							Properties map[string]json.RawMessage `json:"properties"`
						} `json:"items"`
					} `json:"results"`
				} `json:"properties"`
			} `json:"policy"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.20/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV020+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV020)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), blockKeysBefore021(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
	if fromCode, fromSchema := slices.DeleteFunc(jsonKeys(reflect.TypeFor[policy.Result]()), func(key string) bool { return slices.Contains(resultKeysAddedIn033, key) }), slices.Sorted(maps.Keys(document.Defs.Policy.Properties.Results.Items.Properties)); !slices.Equal(fromCode, fromSchema) {
		t.Errorf("a policy result: the code writes %v, result/v0.20 states %v", fromCode, fromSchema)
	}
}

// TestAnObjectWithAnInfrastructureIncreaseIsWrittenAsV020 writes the objects
// of each state, alone and beside opportunities: each is result/v0.20, holds
// to its copied schema, counts the parts with no price in every copy, and
// states its two amounts only where amounts are shown. A check run's object
// is read and written again byte for byte, and words the same sentence. It is
// refused as an earlier version's.
func TestAnObjectWithAnInfrastructureIncreaseIsWrittenAsV020(t *testing.T) {
	schema := compileSchemaFile(t, resultV020SchemaPath)
	states := increaseStates(t)
	beside := states["infrastructure-increase-over"]
	beside.Opportunities = opportunityStates(t, beside)["opportunity-offer"].Opportunities
	states["beside an opportunity"] = beside
	for name, input := range states {
		input = whole(input)
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV020 {
				t.Errorf("%s, %s: written as %s, which breaks result/v0.20: %v\n%s", name, copied, block.Schema, err, object)
			}
			result := block.Policy.Results[slices.IndexFunc(block.Policy.Results, func(result policy.Result) bool { return result.Rule == policy.RuleInfrastructureIncrease })]
			shown := block.Amounts == amountsShown
			if (result.LimitAmount != "") != shown || (result.IncreaseAmount != "") != (shown && result.Reason != policy.ReasonNoPriorCost) {
				t.Errorf("%s, %s: amounts %s beside %+v", name, copied, block.Amounts, result)
			}
			if (result.UnpricedChanges == 3) != (input.EstimateNote != nil) {
				t.Errorf("%s, %s: %d parts with no price", name, copied, result.UnpricedChanges)
			}
		}
		object, err := Result(input)
		if err != nil {
			t.Fatal(err)
		}
		block, err := ParseResult(fenced(object))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if again, err := block.encode(); err != nil || again != object {
			t.Errorf("%s: written again as\n%s\nwant\n%s (%v)", name, again, object, err)
		}
		shown := input
		shown.Amounts = AmountsShown
		if repeated, err := Reconclude(block, nil, AmountsShown, exampleCheckRun); err != nil || repeated.Title != VerdictSentence(shown) {
			t.Errorf("%s: the object alone words %q, the report %q (%v)", name, repeated.Title, VerdictSentence(shown), err)
		}
		older := strings.Replace(object, `"`+schemaV020+`"`, `"`+schemaV019+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.20 defines") {
			t.Errorf("%s, stated as 0.19: %v", name, err)
		}
	}
	plain, err := Result(goldenStates(t)["neutral-shown"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(plain, `"`+schemaV09+`"`, `"`+schemaV020+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.20 defines") {
		t.Errorf("a 0.20 object that holds no infrastructure increase: %v", err)
	}
}

// TestTheIncreaseIsSaidWithTheLimitAndThePartsItLeavesOut reads the title and
// the line under it of each state, shown and withheld.
func TestTheIncreaseIsSaidWithTheLimitAndThePartsItLeavesOut(t *testing.T) {
	const left = "The change adds or changes 3 parts that have no price, so the increase leaves them out: `azurerm_frontdoor.edge`; `aws_lb.api`, capacity units; and 1 more."
	states := increaseStates(t)
	unnamed := states["infrastructure-increase-over"]
	unnamed.EstimateNote = nil
	states["without the note"] = unnamed
	one := states["infrastructure-increase-within"]
	verdict := *one.Verdict
	verdict.Results = slices.Clone(verdict.Results)
	verdict.Results[0].UnpricedChanges = 1
	one.Verdict = &verdict
	states["one part"] = one
	for name, want := range map[string]struct{ title, under string }{
		"infrastructure-increase-over":            {"Over limit: an infrastructure estimate adds USD 45.85 a month for 2026-12, over the USD 40.00 infrastructure increase limit.", left},
		"infrastructure-increase-over-warn-only":  {"Over limit, warn-only: an infrastructure estimate adds USD 40.00 a month for 2026-12, over the USD 39.99 infrastructure increase limit. After ", left},
		"infrastructure-increase-within":          {"Within limit, by the job's own figures: an infrastructure estimate adds USD 45.85 a month for 2026-12, within the USD 200.00 infrastructure increase limit. Nothing outside the job checked the figures, so the check is neutral.", left},
		"infrastructure-increase-lower":           {"Within limit, by the job's own figures: an infrastructure estimate takes USD 25.85 a month off for 2026-12, within the USD 0.00 infrastructure increase limit. ", ""},
		"infrastructure-increase-over-withheld":   {"Over limit: an infrastructure estimate adds more than the infrastructure increase limit allows.", left},
		"infrastructure-increase-within-withheld": {"Within limit, by the job's own figures: an infrastructure estimate adds no more than the infrastructure increase limit allows.", left},
		"infrastructure-increase-no-prior-cost":   {"Not decided: the infrastructure increase limit could not be checked.", ""},
		"without the note":                        {"Over limit: ", "The change adds or changes 3 parts that have no price, so the increase leaves them out. The estimate's log names each."},
		"one part":                                {"Within limit", "The change adds or changes 1 part that has no price, so the increase leaves it out: `azurerm_frontdoor.edge`."},
	} {
		body, err := Comment(states[name])
		if err != nil {
			t.Fatal(err)
		}
		body = visiblePart(body)
		title := VerdictSentence(states[name])
		if !strings.HasPrefix(title, want.title) {
			t.Errorf("%s: the title is %q, want %q", name, title, want.title)
		}
		if under := "**" + title + "**\n\n" + want.under; !strings.Contains(body, under) || want.under == "" && strings.Contains(body, "no price, so the increase") {
			t.Errorf("%s: %q does not stand straight under the title:\n%s", name, want.under, body)
		}
	}
	body, err := Comment(states["infrastructure-increase-over-warn-only"])
	for _, want := range []string{
		"infrastructure estimate adds USD 40.00 a month for 2026-12",
		"The rest of the difference, USD 5.85 a month, is of parts with a price on one side of the change only, so what the change does to their cost is not known.",
		"| +USD 40.00 |",
	} {
		if err != nil || !strings.Contains(body, want) {
			t.Errorf("a part priced on one side: %v, no %q in\n%s", err, want, visiblePart(body))
		}
	}
	if body, err := Comment(states["infrastructure-increase-no-prior-cost"]); err != nil || !strings.Contains(body, "Infrastructure increase: an estimate does not state the cost before the change, so the rule cannot pass.") {
		t.Errorf("an estimate with no cost before the change: %v\n%s", err, visiblePart(body))
	}
}

// TestAFigureOverByLessThanACentShowsTheDigitsThatTellItApart holds an
// estimate and an increase that are over their limit by a fraction of a cent:
// neither title gives the figure and the limit as the same amount.
func TestAFigureOverByLessThanACentShowsTheDigitsThatTellItApart(t *testing.T) {
	increase := increaseInput(t, hcpEstimateLines(t, "USD", `"delta-monthly-cost": "45.85"`, `"delta-monthly-cost": "200.0004"`, `"proposed-monthly-cost": "164.27"`, `"proposed-monthly-cost": "318.4204"`), "200", afterPeriod)
	if title := VerdictSentence(increase); !strings.Contains(title, "adds USD 200.0004 a month for 2026-12, over the USD 200.00 infrastructure increase limit") {
		t.Errorf("an increase over by a fraction of a cent: %s", title)
	}
	budget := hcpBudgetInput(t, "USD", "164.2699996", afterPeriod)
	if title := VerdictSentence(budget); !strings.Contains(title, "to an estimate of USD 164.27 for 2026-12, over the USD 164.2699996 infrastructure budget") {
		t.Errorf("an estimate over by a fraction of a cent: %s", title)
	}
}

// TestTheInfrastructureIncreasesLines reads the rule's own line for each
// reason the pack gives it, shown and withheld, beside another rule that
// decides the sentence.
func TestTheInfrastructureIncreasesLines(t *testing.T) {
	for reason, want := range map[string]struct{ shown, withheld string }{
		policy.ReasonOverLimit:      {"the change adds more than the USD 200.00 limit.", "the change adds more than the limit."},
		policy.ReasonWithinLimit:    {"the change adds no more than the USD 200.00 limit.", "the change adds no more than the limit."},
		policy.ReasonUnverifiedRows: {"the change adds no more than the USD 200.00 limit, by the job's own figures, so this rule stays neutral.", "the change adds no more than the limit, by the job's own figures, so this rule stays neutral."},
		policy.ReasonNoEstimate:     {"the rows hold no infrastructure estimate, so the rule did not run.", "the rows hold no infrastructure estimate, so the rule did not run."},
		policy.ReasonOtherCurrency:  {"an estimate is not in USD, and Costroid converts none, so the rule cannot pass.", "an estimate is not in USD, and Costroid converts none, so the rule cannot pass."},
		policy.ReasonOtherPeriod:    {"an estimate is not for one calendar month, so the rule cannot pass.", "an estimate is not for one calendar month, so the rule cannot pass."},
		policy.ReasonNoPriorCost:    {"an estimate does not state the cost before the change, so the rule cannot pass.", "an estimate does not state the cost before the change, so the rule cannot pass."},
		policy.ReasonPartOnly:       {"an estimate holds only part of the resources, so whether the change adds no more than the USD 200.00 limit could not be judged.", "an estimate holds only part of the resources, so whether the change adds no more than the limit could not be judged."},
	} {
		result := policy.Result{Rule: policy.RuleInfrastructureIncrease, Reason: reason, LimitAmount: "200", LimitCurrency: "USD"}
		if got := resultSentence(result, 0, true, addedBases{}, RequestNoun(AccountGitHub), false); got != "Infrastructure increase: "+want.shown {
			t.Errorf("%s, shown: %q, want %q", reason, got, want.shown)
		}
		result.LimitAmount = ""
		if got := resultSentence(result, 0, false, addedBases{}, RequestNoun(AccountGitHub), false); got != "Infrastructure increase: "+want.withheld {
			t.Errorf("%s, withheld: %q, want %q", reason, got, want.withheld)
		}
	}
}

// TestTheCommentNamesWhatHasNoPriceWithNoLimitSet reads the line under the
// title of an estimate that no rule holds: the parts the change adds or changes
// that have no price, and the count of those it does not touch, which the month
// leaves out too. The count is said only where the note tells the two apart, and
// a budget names every part in a line of its own.
func TestTheCommentNamesWhatHasNoPriceWithNoLimitSet(t *testing.T) {
	const config = "policy:\n  infrastructure_%s:\n    amount: \"200\"\n    currency: USD\n"
	named := func(resource, part string) focusfile.UnpricedPart {
		return focusfile.UnpricedPart{Resource: resource, Part: part}
	}
	edge, units, desk := named("azurerm_frontdoor.edge", ""), named("aws_lb.api", "capacity units"), named("aws_workspaces_workspace.desk", "")
	plan := func(parts ...focusfile.UnpricedPart) []focusfile.NoPricePart {
		var all []focusfile.NoPricePart
		for _, part := range parts {
			all = append(all, focusfile.NoPricePart{UnpricedPart: part})
		}
		return all
	}
	type parts []focusfile.UnpricedPart
	for name, c := range map[string]struct {
		rule    string
		changed parts
		plan    []focusfile.NoPricePart
		want    string
	}{
		"one that changes":              {"", parts{units}, plan(units), "The change adds or changes 1 part that has no price, so the estimate leaves it out: `aws_lb.api`, capacity units."},
		"one beside one that does not":  {"", parts{units}, plan(edge, units), "The change adds or changes 1 part that has no price, so the estimate leaves it out: `aws_lb.api`, capacity units. 1 more that does not change has no price either."},
		"one beside two that do not":    {"", parts{units}, plan(edge, desk, units), "The change adds or changes 1 part that has no price, so the estimate leaves it out: `aws_lb.api`, capacity units. 2 more that do not change have no price either."},
		"none that changes":             {"", nil, plan(edge), "1 part that the change does not touch has no price, so the estimate leaves it out."},
		"two, and none that changes":    {"", nil, plan(edge, desk), "2 parts that the change does not touch have no price, so the estimate leaves them out."},
		"one with a price after it":     {"", parts{units}, plan(edge), "The change adds or changes 1 part that has no price, so the estimate leaves it out: `aws_lb.api`, capacity units."},
		"every part has a price":        {"", nil, nil, ""},
		"under a limit on the increase": {"increase", parts{units}, plan(edge, units), "The change adds or changes 1 part that has no price, so the increase leaves it out: `aws_lb.api`, capacity units. 1 more that does not change has no price either."},
		"under a budget":                {"budget", parts{units}, plan(edge, units), "The infrastructure budget is judged without 2 parts of the plan that have no price: `azurerm_frontdoor.edge`; and `aws_lb.api`, capacity units."},
	} {
		settings := ""
		if c.rule != "" {
			settings = fmt.Sprintf(config, c.rule)
		}
		lines := costroidEstimateLines(t)
		if len(c.changed) > 0 {
			lines = strings.Replace(lines, "; monthly change ", fmt.Sprintf("; changed parts with no price %d; monthly change ", len(c.changed)), 1)
		}
		input := noAgentInput(t, lines, settings, afterPeriod)
		note := focusfile.LeftOut(focusfile.DefaultSource, nil, 0).WithUnpriced(c.changed).WithNoPrice(c.plan)
		input.EstimateNote = &note
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		_, under, _ := strings.Cut(visiblePart(body), "**\n\n")
		if line, _, _ := strings.Cut(under, "\n\n"); line != c.want && (c.want != "" || !strings.HasPrefix(line, "### Costroid")) {
			t.Errorf("%s: under the title stands\n%q, want\n%q", name, line, c.want)
		}
	}
}
