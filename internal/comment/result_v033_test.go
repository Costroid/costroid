package comment

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/policy"
)

// resultV033SchemaPath is result/v0.33 of Costroid/costroid-schemas, copied.
var resultV033SchemaPath = filepath.Join("testdata", "result-v0.33.schema.json")

// resultV033SchemaSHA256 is the SHA-256 of result/v0.33/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.33/result.schema.json | sha256sum
const resultV033SchemaSHA256 = "f920d9a2f70d630cd09408e68385f2baaaf2726a3c8414a3aee7abd5a695b753"

// resultKeysAddedIn033 are the keys of a policy result that result/v0.33
// added.
var resultKeysAddedIn033 = []string{"in_part"}

// TestResultV033SchemaCopyMatchesItsDigest holds the copied result/v0.33 schema
// to the published file byte for byte, and the keys of the object, of the
// month's total and of a rule's result to the ones it states.
func TestResultV033SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV033SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV033SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.33 is %s", got, resultV033SchemaSHA256)
	}
	var document struct {
		ID string `json:"$id"`
		schemaKeys
		Defs map[string]schemaKeys `json:"$defs"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.33/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV033+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV033)
	}
	for name, c := range map[string]struct {
		code   []string
		schema schemaKeys
	}{
		"the object":        {jsonKeys(reflect.TypeFor[Block]()), document.schemaKeys},
		"the month's total": {jsonKeys(reflect.TypeFor[BlockMonth]()), document.Defs["month"]},
	} {
		if fromSchema := c.schema.keys(); !slices.Equal(c.code, fromSchema) {
			t.Errorf("%s: the code writes %v, result/v0.33 states %v", name, c.code, fromSchema)
		}
	}
}

// addedIn033 reports whether the report holds what only a result/v0.33 object
// does: the month's total, or what the rule that reads it concludes.
func addedIn033(input Input) bool {
	return input.Month != nil || input.Verdict != nil && slices.ContainsFunc(input.Verdict.Results, func(result policy.Result) bool {
		return result.InPart || result.Reason == policy.ReasonNoMonth || result.Reason == policy.ReasonMonthInPart
	})
}

// TestTheMonthIsWrittenAsV033 holds each copy of the object to the copied
// schema, reads it and writes it again byte for byte. A copy that withholds
// amounts holds none of the month's. An object that says it is older is
// refused, and so is a 0.33 object that holds nothing 0.33 adds.
func TestTheMonthIsWrittenAsV033(t *testing.T) {
	states := goldenStates(t)
	const kept = `"month":{"period":"2026-11","list_cost_usd":"6","reports":3,"through_check_run_id":1000,"through":"2026-11-12T08:00:00Z"}`
	for name, want := range map[string]string{
		"monthly-budget-over":         kept,
		"monthly-budget-within":       kept,
		"monthly-budget-read-in-part": `"reason":"month_in_part","limit_usd":"7","cost_usd":"6.5","in_part":true`,
		"monthly-budget-not-decided":  `"reason":"no_month","limit_usd":"100"}`,
	} {
		for copied, object := range copies(t, states[name]) {
			// Without its amounts such an object states no month, so it is an
			// older one.
			if want == kept && strings.HasPrefix(copied, "withheld") {
				if !strings.Contains(object, `"schema": "`+schemaV09+`"`) {
					t.Errorf("%s, %s is not an object of %s:\n%s", name, copied, schemaV09, object)
				}
				continue
			}
			if err := resultSchemaErrors(compileSchemaFile(t, resultV033SchemaPath), object); err != nil {
				t.Errorf("%s, %s breaks %s: %v\n%s", name, copied, schemaV033, err, object)
			}
		}
		object, err := Result(states[name])
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(compact(t, object), want) {
			t.Errorf("%s does not say %s:\n%s", name, want, object)
		}
		block, err := ParseResult(fenced(object))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if again, err := block.encode(); err != nil || again != object {
			t.Errorf("%s: written again as\n%s\nwant\n%s (%v)", name, again, object, err)
		}
		older := strings.Replace(object, `"`+schemaV033+`"`, `"`+schemaV032+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.33 defines") {
			t.Errorf("%s, stated as 0.32: %v", name, err)
		}
	}
	hidden, err := withheld(states["monthly-budget-over"]).block()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(hidden, `"month"`) || strings.Contains(hidden, "7.5") {
		t.Errorf("a copy that withholds amounts states the month:\n%s", hidden)
	}
	object, err := Result(states["neutral-shown"])
	if err != nil {
		t.Fatal(err)
	}
	newer := strings.Replace(object, `"`+schemaV09+`"`, `"`+schemaV033+`"`, 1)
	if _, err := ParseResult(fenced(newer)); newer == object || err == nil {
		t.Errorf("an object with nothing new, stated as 0.33: %v", err)
	}
}

// TestTheTitleStatesTheMonthOnPullRequests reads the verdict sentence of a
// monthly budget, on GitHub and on GitLab.
func TestTheTitleStatesTheMonthOnPullRequests(t *testing.T) {
	states := goldenStates(t)
	for name, want := range map[string]string{
		"monthly-budget-over":          "Over budget: this month's runs on pull requests (UTC) cost USD 7.50 at list (every basis together), over the USD 7.00 monthly budget.",
		"monthly-budget-within":        "Within budget, by the job's own figures: this month's runs on pull requests (UTC) cost USD 6.50 at list (every basis together) of the USD 7.00 monthly budget.",
		"monthly-budget-read-in-part":  "Not decided: part of the month could not be read, so the monthly budget could not be checked.",
		"monthly-budget-over-withheld": "Over budget: this month's runs on pull requests (UTC) are over the monthly budget, priced at list. Amounts are withheld here.",
	} {
		if title := VerdictSentence(states[name]); !strings.HasPrefix(title, want) {
			t.Errorf("%s: the title is\n%s\nwant\n%s", name, title, want)
		}
	}
	onGitLab := states["monthly-budget-over"]
	onGitLab.AccountHost, onGitLab.Installation, onGitLab.CheckRunID = AccountGitLab, gitlabNamespace, nil
	if title := VerdictSentence(onGitLab); !strings.HasPrefix(title, "Over budget: this month's runs on merge requests (UTC) cost ") {
		t.Errorf("on GitLab the title is %s", title)
	}
}

// TestAMonthReadInPartBlamesNoWebSearch leaves the web searches out of a month
// that was over its budget and read in part: without them it may still be over.
func TestAMonthReadInPartBlamesNoWebSearch(t *testing.T) {
	result := policy.Result{Rule: policy.RuleMonthlyBudget, Outcome: policy.Fail, Reason: policy.ReasonOverLimit, LimitUSD: "7", CostUSD: "7.5"}
	searched := goldenStates(t)["web-searches"].Ledger.budgetSearches()
	searched.Cost = decimal.MustParse("1")
	if !searched.broke(result) {
		t.Fatal("the web searches took the month over its budget")
	}
	if result.InPart = true; searched.broke(result) {
		t.Error("the web searches are named for a month that was read in part")
	}
}
