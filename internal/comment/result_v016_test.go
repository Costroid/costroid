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

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/hcpterraform"
	"github.com/Costroid/costroid/internal/policy"
)

// resultV016SchemaPath is result/v0.16 of Costroid/costroid-schemas, copied.
var resultV016SchemaPath = filepath.Join("testdata", "result-v0.16.schema.json")

// resultV016SchemaSHA256 is the SHA-256 of result/v0.16/result.schema.json as
// the schemas' branch that adds it holds it, before it is published:
//
//	git show claude/project-thread-dl7tb2:result/v0.16/result.schema.json | sha256sum
const resultV016SchemaSHA256 = "97d37321d049c8dd18e95e37944b08f9db8837326d8b52b1cf1033ecae46350b"

// resultKeysAddedIn016 are the keys of a policy result that result/v0.16
// added, both infrastructure_budget's.
var resultKeysAddedIn016 = []string{"limit_amount", "limit_currency"}

// TestResultV016SchemaCopyMatchesItsDigest holds the copied result/v0.16
// schema to the file that adds it byte for byte, Block's keys to its
// properties, and a policy result's keys to the properties it states.
func TestResultV016SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV016SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV016SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.16 is %s", got, resultV016SchemaSHA256)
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
	if !strings.HasSuffix(document.ID, "/result/v0.16/result.schema.json") {
		t.Errorf("the copied schema is %s, want result/v0.16", document.ID)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), allBlockKeys(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
	if !strings.Contains(string(document.Properties["schema"]), `"`+schemaV016+`"`) {
		t.Errorf("the schema names %s, Block emits %q", document.Properties["schema"], schemaV016)
	}
	if fromCode, fromSchema := slices.DeleteFunc(jsonKeys(reflect.TypeFor[policy.Result]()), func(key string) bool {
		return slices.Contains(resultKeysAddedIn020, key) || slices.Contains(resultKeysAddedIn033, key)
	}), slices.Sorted(maps.Keys(document.Defs.Policy.Properties.Results.Items.Properties)); !slices.Equal(fromCode, fromSchema) {
		t.Errorf("a policy result: the code writes %v, result/v0.16 states %v", fromCode, fromSchema)
	}
}

// holdsInfrastructureBudget reports an input whose verdict holds an
// infrastructure_budget result, the one value of result/v0.16 this release
// writes.
func holdsInfrastructureBudget(input Input) bool {
	return input.Verdict != nil && slices.ContainsFunc(input.Verdict.Results, func(result policy.Result) bool {
		return result.Rule == policy.RuleInfrastructureBudget
	})
}

// infrastructureBudgetStates are the golden states, and a preview of the
// demo's recorded run under an infrastructure budget, whose rows hold no
// estimate: the one object of result/v0.16 that states rows_origin.
func infrastructureBudgetStates(t *testing.T) map[string]Input {
	t.Helper()
	states := goldenStates(t)
	preview := unheldInput(t, settings("policy:\n  infrastructure_budget:\n    amount: \"500\"\n    currency: USD\n"))
	preview.Preview, preview.Ledger.Recording = true, true
	states["a recording under an infrastructure budget"] = preview
	return states
}

// TestAnObjectWithAnInfrastructureBudgetIsWrittenAsV016 holds every golden
// state's objects, as the comment, the check run and the result output carry
// them and as a withheld copy and a run before its check write them, to one
// rule: an object is result/v0.16 exactly when its verdict holds an
// infrastructure_budget result, and then it holds to that version's copied
// schema, states the budget's currency in every copy and its amount only
// where amounts are shown. With the result taken out and its version set
// back it is, byte for byte, the object the same report writes without the
// rule. Every other object holds no key only result/v0.16 defines.
func TestAnObjectWithAnInfrastructureBudgetIsWrittenAsV016(t *testing.T) {
	schema := compileSchemaFile(t, resultV016SchemaPath)
	held := 0
	for name, input := range infrastructureBudgetStates(t) {
		input = whole(input)
		if holdsInfrastructureIncrease(input) || addedIn021(input) || input.Reason == NoAgent {
			// It is result/v0.20 or result/v0.21, which its own test holds.
			continue
		}
		budget := holdsInfrastructureBudget(input)
		objects := copies(t, input)
		for file, object := range machineBlocks(t, input) {
			objects[file] = strings.TrimSuffix(strings.TrimPrefix(object, "```json\n"), "\n```")
		}
		for copied, object := range objects {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatalf("%s, %s: %v", name, copied, err)
			}
			if (block.Schema == schemaV016) != budget || strings.Contains(object, `"limit_currency"`) != budget {
				t.Errorf("%s, %s: written as %s, holding an infrastructure budget %t", name, copied, block.Schema, budget)
			}
			if !budget {
				continue
			}
			held++
			if err := resultSchemaErrors(schema, object); err != nil {
				t.Errorf("%s, %s breaks result/v0.16: %v\n%s", name, copied, err, object)
			}
			if shown := block.Amounts == amountsShown; strings.Contains(object, `"limit_amount"`) != shown {
				t.Errorf("%s, %s: amounts %s, stating limit_amount %t", name, copied, block.Amounts, !shown)
			}
			without := input
			without.Verdict = withoutInfrastructureBudget(input.Verdict)
			plain := copies(t, without)
			own, known := plain[copied]
			if !known {
				continue
			}
			var was Block
			if err := json.Unmarshal([]byte(own), &was); err != nil {
				t.Fatal(err)
			}
			block.Schema = was.Schema
			block.Policy = withoutInfrastructureBudget(block.Policy)
			block.Policy.Conclusion = was.Policy.Conclusion
			block.Conclusion = was.Conclusion
			if again, err := block.encode(); err != nil || again != own {
				t.Errorf("%s, %s: without the rule the object is\n%s\nand the report without it writes\n%s (%v)", name, copied, again, own, err)
			}
		}
	}
	if held < 24 {
		t.Fatalf("%d objects written as result/v0.16", held)
	}
}

// withoutInfrastructureBudget is a verdict with its infrastructure_budget
// result taken out.
func withoutInfrastructureBudget(verdict *policy.Verdict) *policy.Verdict {
	if verdict == nil {
		return nil
	}
	without := *verdict
	without.Results = slices.DeleteFunc(slices.Clone(verdict.Results), func(result policy.Result) bool {
		return result.Rule == policy.RuleInfrastructureBudget
	})
	return &without
}

// TestAV016ObjectIsReadAsItsReleaseWroteIt gives comment.ParseResult, which
// costroid approve, costroid result, the MCP server and serve's webhook read
// a check run through, each object of result/v0.16 a check run carries. It
// reads each and writes it again byte for byte, and repeats its verdict
// sentence from the object alone. It refuses an object of an earlier version
// that holds the rule, a result/v0.16 object that holds none, and the object
// of a recording, which no job posts.
func TestAV016ObjectIsReadAsItsReleaseWroteIt(t *testing.T) {
	states := infrastructureBudgetStates(t)
	for _, name := range []string{"infrastructure-budget-over", "infrastructure-budget-within", "infrastructure-budget-other-currency"} {
		object, err := Result(whole(states[name]))
		if err != nil {
			t.Fatal(err)
		}
		block, err := ParseResult(fenced(object))
		if err != nil || block.Schema != schemaV016 {
			t.Fatalf("%s: read as %s: %v", name, block.Schema, err)
		}
		if again, err := block.encode(); err != nil || again != object {
			t.Errorf("%s: written again as\n%s\nwant\n%s (%v)", name, again, object, err)
		}
		repeated, err := Reconclude(block, nil, AmountsShown, exampleCheckRun)
		if err != nil {
			t.Fatal(err)
		}
		// An object of that release does not count what the estimate leaves out,
		// and none says what the change moves in it.
		shown := whole(states[name])
		shown.Amounts = AmountsShown
		told := shown.telling()
		told.lead = ""
		if want := told.sentence(); repeated.Title != want {
			t.Errorf("%s: the object alone words %q, the report %q", name, repeated.Title, want)
		}
		older := strings.Replace(object, `"`+schemaV016+`"`, `"`+schemaV014+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.16 defines") {
			t.Errorf("%s, stated as 0.14: %v", name, err)
		}
	}
	plain, err := Result(states["neutral-shown"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(plain, `"`+schemaV09+`"`, `"`+schemaV016+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.16 defines") {
		t.Errorf("a 0.16 object that holds no infrastructure budget: %v", err)
	}
	recording, err := Result(states["a recording under an infrastructure budget"])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(recording, `"schema": "`+schemaV016+`"`) || !strings.Contains(recording, `"rows_origin": "recording"`) {
		t.Fatalf("the recording's object is not a 0.16 one that states its origin:\n%s", recording)
	}
	if _, err := ParseResult(fenced(recording)); err == nil || !strings.Contains(err.Error(), "no job posts the object of a recording") {
		t.Errorf("a 0.16 recording: %v", err)
	}
}

// TestTheInfrastructureBudgetsLinesNameItsBudgetAndNoEstimatesAmount reads
// the rule's own line for each reason the pack gives it, shown and withheld,
// beside another rule that decides the sentence: each names the budget in
// its own currency where amounts are shown, and never an estimate's amount,
// which the infrastructure section states with its basis.
func TestTheInfrastructureBudgetsLinesNameItsBudgetAndNoEstimatesAmount(t *testing.T) {
	cases := map[string]struct{ outcome, shown, withheld string }{
		policy.ReasonOverLimit:      {policy.Fail, "Infrastructure budget: an estimate for a month is over the USD 500.00 budget.", "Infrastructure budget: an estimate for a month is over the budget."},
		policy.ReasonWithinLimit:    {policy.Pass, "Infrastructure budget: every estimate is within the USD 500.00 budget.", "Infrastructure budget: every estimate is within the budget."},
		policy.ReasonUnverifiedRows: {policy.Unproven, "Infrastructure budget: every estimate is within the USD 500.00 budget, by the job's own figures, so this rule stays neutral.", "Infrastructure budget: every estimate is within the budget, by the job's own figures, so this rule stays neutral."},
		policy.ReasonNoEstimate:     {policy.Unproven, "Infrastructure budget: the rows hold no infrastructure estimate, so the rule did not run.", ""},
		policy.ReasonOtherCurrency:  {policy.Unproven, "Infrastructure budget: an estimate is not in USD, and Costroid converts none, so the rule cannot pass.", ""},
		policy.ReasonOtherPeriod:    {policy.Unproven, "Infrastructure budget: an estimate is not for one calendar month, so the rule cannot pass.", ""},
	}
	for reason, want := range cases {
		result := policy.Result{Rule: policy.RuleInfrastructureBudget, Outcome: want.outcome, Reason: reason, LimitAmount: "500", LimitCurrency: "USD"}
		if got := resultSentence(result, 0, true, addedBases{}, RequestNoun(AccountGitHub), false); got != want.shown {
			t.Errorf("%s, shown: %q, want %q", reason, got, want.shown)
		}
		withheldWant := want.withheld
		if withheldWant == "" {
			withheldWant = want.shown
		}
		result.LimitAmount = ""
		if got := resultSentence(result, 0, false, addedBases{}, RequestNoun(AccountGitHub), false); got != withheldWant || amountInWords.MatchString(got) {
			t.Errorf("%s, withheld: %q, want %q", reason, got, withheldWant)
		}
	}
}

// TestAnObjectSaysWhoseResourcesHaveNoPrice reads what an infrastructure budget
// is judged without from the estimates of a result object. Resources Costroid
// found no price for are for the title, and those HCP Terraform counts are not,
// so the title of a report read again is the one it had. An object that says what
// no price matched counts the parts, and those that had a price before.
func TestAnObjectSaysWhoseResourcesHaveNoPrice(t *testing.T) {
	estimate := func(source Data, resources int) BlockEstimate {
		return BlockEstimate{Source: source, Currency: "USD", LeftOut: &BlockEstimateLeftOut{Resources: resources, ResourcesRead: 9}}
	}
	verdict := &policy.Verdict{Results: []policy.Result{{Rule: policy.RuleInfrastructureBudget, Outcome: policy.Unproven, Reason: policy.ReasonUnverifiedRows, LimitCurrency: "USD"}}}
	own, other := estimate(focusfile.DefaultSource, 1), estimate(hcpterraform.DefaultSource, 3)
	for name, c := range map[string]struct {
		estimates []BlockEstimate
		left      *BlockLeftOut
		want      noPrice
	}{
		"Costroid's":      {[]BlockEstimate{own}, nil, noPrice{parts: 1, whole: 1, resources: true}},
		"HCP Terraform's": {[]BlockEstimate{other}, nil, noPrice{parts: 3, resources: true}},
		"both":            {[]BlockEstimate{other, own, other}, nil, noPrice{parts: 1, whole: 1, resources: true}},
		"no count":        {[]BlockEstimate{{Source: focusfile.DefaultSource, Currency: "USD"}}, nil, noPrice{}},
		"told apart":      {[]BlockEstimate{other, own}, &BlockLeftOut{NoPrice: &BlockNoPrice{Parts: 5, Resources: 1, HadPrice: 2}}, noPrice{parts: 5, had: 2, whole: 1}},
		"all wait":        {[]BlockEstimate{own}, &BlockLeftOut{NoPrice: &BlockNoPrice{}}, noPrice{}},
	} {
		if got := budgetLacks(verdict, lackingOf(c.estimates, c.left)); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}
