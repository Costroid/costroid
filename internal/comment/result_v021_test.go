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
	"github.com/Costroid/costroid/internal/policy"
)

// resultV021SchemaPath is result/v0.21 of Costroid/costroid-schemas, copied.
var resultV021SchemaPath = filepath.Join("testdata", "result-v0.21.schema.json")

// resultV021SchemaSHA256 is the SHA-256 of result/v0.21/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.21/result.schema.json | sha256sum
const resultV021SchemaSHA256 = "d974e49e47a67f57037bca9c17b019bfded72bb0af92be7256c760af59ab0788"

// changesAlone is the note of an estimate that holds only the resources that
// change.
const changesAlone = "; estimate of the resources that change alone"

// readsAChangeSet reports whether the report is on a stack's change set: its
// estimate holds only the resources that change, or the change set holds no
// change.
func readsAChangeSet(input Input) bool {
	if note := input.EstimateNote; note != nil && note.Reason == focusfile.ReasonUnchanged {
		return true
	}
	return slices.ContainsFunc(input.Ledger.Infrastructure.Figures, func(f InfrastructureFigure) bool { return f.Stated.ChangesOnly })
}

// changesStates are reports on the change set of a stack: its estimate holds
// only the resources that change, under no rule, over a monthly budget by
// itself, under one, and beside an agent's run, and a change set with no
// change, with an agent and without.
func changesStates(t *testing.T) map[string]Input {
	t.Helper()
	const (
		none = "version: 1\n"
		held = "policy:\n  infrastructure_budget:\n    amount: \"%s\"\n    currency: USD\n"
		adds = "monthly change 45.85"
	)
	lines := strings.Replace(hcpEstimateLines(t, "USD"), adds, adds+changesAlone, 1)
	unchanged := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonUnchanged)
	nothing, beside := noAgentInput(t, "", none, insidePeriod), realInput(t)
	nothing.EstimateNote, beside.EstimateNote = &unchanged, &unchanged
	states := map[string]Input{
		"changes-only":                  noAgentInput(t, lines, none, insidePeriod),
		"changes-only-budget-over":      noAgentInput(t, lines, fmt.Sprintf(held, "150"), afterPeriod),
		"changes-only-budget-under":     noAgentInput(t, lines, fmt.Sprintf(held, "500"), afterPeriod),
		"changes-only-beside-an-agent":  increaseInput(t, lines, "200", insidePeriod),
		"stack-unchanged":               nothing,
		"stack-unchanged-with-an-agent": beside,
	}
	states["changes-only-withheld"] = withheld(states["changes-only"])
	states["changes-only-budget-over-withheld"] = withheld(states["changes-only-budget-over"])
	return states
}

// TestResultV021SchemaCopyMatchesItsDigest holds the copied result/v0.21
// schema to the published file byte for byte, and the keys of the object, of
// an estimate and of a policy result to the ones it states.
func TestResultV021SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV021SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV021SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.21 is %s", got, resultV021SchemaSHA256)
	}
	var document struct {
		ID         string                     `json:"$id"`
		Properties map[string]json.RawMessage `json:"properties"`
		Defs       struct {
			Figure struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"estimateFigure"`
			NotAvailable struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"estimateNotAvailable"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.21/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV021+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV021)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), everyBlockKey(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
	stated := maps.Clone(document.Defs.Figure.Properties)
	maps.Copy(stated, document.Defs.NotAvailable.Properties)
	if fromCode, fromSchema := jsonKeys(reflect.TypeFor[BlockEstimate]()), slices.Sorted(maps.Keys(stated)); !slices.Equal(fromCode, fromSchema) {
		t.Errorf("an estimate: the code writes %v, result/v0.21 states %v", fromCode, fromSchema)
	}
}

// TestAnEstimateOfTheChangesAloneIsWrittenAsV021 writes the objects of each
// state: each is result/v0.21, holds to its copied schema, and says in every
// copy what the estimate covers. A check run's object is read and written
// again byte for byte, and is refused under an earlier version's name.
func TestAnEstimateOfTheChangesAloneIsWrittenAsV021(t *testing.T) {
	schema := compileSchemaFile(t, resultV021SchemaPath)
	for name, input := range changesStates(t) {
		covers := strings.HasPrefix(name, "changes-only")
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV021 {
				t.Errorf("%s, %s: written as %s, which breaks result/v0.21: %v\n%s", name, copied, block.Schema, err, object)
			}
			if len(block.Estimates) != 1 || (block.Estimates[0].Covers == coversChanges) != covers || (block.Estimates[0].Reason == focusfile.ReasonUnchanged) == covers {
				t.Errorf("%s, %s: the estimates are %+v", name, copied, block.Estimates)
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
		older := strings.Replace(object, `"`+schemaV021+`"`, `"`+schemaV020+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.21 defines") {
			t.Errorf("%s, stated as 0.20: %v", name, err)
		}
	}
	plain, err := Result(goldenStates(t)["infrastructure-increase-over"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(plain, `"`+schemaV020+`"`, `"`+schemaV021+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.21 defines") {
		t.Errorf("a 0.21 object whose estimate holds every resource: %v", err)
	}
}

// TestTheCommentSaysThatAnEstimateIsOfTheResourcesThatChange reads the title
// and the body of each state. A budget the changed resources are over by
// themselves fails the check. Under it, nothing says that it is held.
func TestTheCommentSaysThatAnEstimateIsOfTheResourcesThatChange(t *testing.T) {
	const line = "for 2026-12, for the resources that change, from `hcp-terraform`"
	states := changesStates(t)
	for name, want := range map[string]struct{ title, body, conclusion string }{
		"changes-only":                      {"Infrastructure, estimated: USD 164.27 for 2026-12, for the resources that change. The change adds USD 45.85 a month.", "", policy.Neutral},
		"changes-only-withheld":             {"Infrastructure, estimated in USD for 2026-12, for the resources that change. Amounts are withheld here.", line, policy.Neutral},
		"changes-only-budget-over":          {"Over budget: an infrastructure estimate is USD 164.27 for 2026-12, for the resources that change, over the USD 150.00 infrastructure budget.", line, policy.Failure},
		"changes-only-budget-over-withheld": {"Over budget: an infrastructure estimate is over the infrastructure budget.", line, policy.Failure},
		"changes-only-budget-under": {"Infrastructure, estimated: USD 164.27 for 2026-12, for the resources that change. The change adds USD 45.85 a month.",
			"Infrastructure budget: an estimate holds only the resources that change, so whether the whole month is within the USD 500.00 budget could not be judged.", policy.Neutral},
		"changes-only-beside-an-agent":  {"Within limit, by the job's own figures: ", line, policy.Neutral},
		"stack-unchanged":               {"No infrastructure estimate: the template changes nothing in the stack, so there is nothing to price.", "", policy.Neutral},
		"stack-unchanged-with-an-agent": {"", "Infrastructure estimate: none, because the template changes nothing in the stack, so there is nothing to price.", policy.Neutral},
	} {
		input := states[name]
		title := VerdictSentence(input)
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(title, want.title) || !strings.Contains(body, want.body) {
			t.Errorf("%s: the title is %q, want %q, and the body wants %q:\n%s", name, title, want.title, want.body, body)
		}
		if got := *input.conclusion(); got != want.conclusion {
			t.Errorf("%s concludes %s, want %s", name, got, want.conclusion)
		}
		if strings.Contains(title+body, "Within limit") && strings.Contains(name, "budget") || strings.Contains(title+body, "not available (") {
			t.Errorf("%s says that the budget holds, or that something is missing:\n%s", name, body)
		}
	}
}
