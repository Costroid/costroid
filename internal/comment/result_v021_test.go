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
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/policy"
)

// resultV021SchemaPath is result/v0.21 of Costroid/costroid-schemas, copied.
var resultV021SchemaPath = filepath.Join("testdata", "result-v0.21.schema.json")

// resultV021SchemaSHA256 is the SHA-256 of result/v0.21/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.21/result.schema.json | sha256sum
const resultV021SchemaSHA256 = "ff8be5fecdea0e364abd48c23b22f69da2f6ddc86788421e525bd4c91ac8a8f0"

// addedIn021 reports whether the report holds what only a result/v0.21 object
// does: an estimate that leaves resources out, one of a change set with no
// change, one of a commit with no project, cheaper settings, or an opportunity
// that names its project.
func addedIn021(input Input) bool {
	if note := input.EstimateNote; note != nil && (note.Reason == focusfile.ReasonUnchanged || note.Reason == focusfile.ReasonNoProject) {
		return true
	}
	if input.CheaperSettings != nil {
		return true
	}
	if input.Opportunities != nil && slices.ContainsFunc(input.Opportunities.Entries, func(entry opportunity.Entry) bool { return entry.Project != "" }) {
		return true
	}
	return slices.ContainsFunc(input.Ledger.Infrastructure.Figures, func(f InfrastructureFigure) bool { return f.Stated.Covers != "" })
}

// partialStates are reports whose estimate leaves resources out, of a change
// set, which lists only the resources that change, and of a plan made with a
// target: under no rule, over a monthly budget by itself, under one, over
// and under a limit on what the change adds, and beside an agent's run. With them are the reports on a change set with no
// change, with an agent and without.
func partialStates(t *testing.T) map[string]Input {
	t.Helper()
	const (
		none = "version: 1\n"
		held = "policy:\n  infrastructure_%s:\n    amount: \"%s\"\n    currency: USD\n"
		adds = "monthly change 45.85"
	)
	unchanged := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonUnchanged)
	nothing, beside := noAgentInput(t, "", none, insidePeriod), realInput(t)
	nothing.EstimateNote, beside.EstimateNote = &unchanged, &unchanged
	states := map[string]Input{"stack-unchanged": nothing, "stack-unchanged-with-an-agent": beside}
	for name, note := range map[string]string{"changes-only": "estimate of the resources that change alone", "part-only": "estimate of part of the resources"} {
		lines := strings.Replace(hcpEstimateLines(t, "USD"), adds, adds+"; "+note, 1)
		states[name] = noAgentInput(t, lines, none, insidePeriod)
		states[name+"-budget-over"] = noAgentInput(t, lines, fmt.Sprintf(held, "budget", "150"), afterPeriod)
		states[name+"-budget-under"] = noAgentInput(t, lines, fmt.Sprintf(held, "budget", "500"), afterPeriod)
		states[name+"-increase-over"] = noAgentInput(t, lines, fmt.Sprintf(held, "increase", "40"), afterPeriod)
		states[name+"-increase-under"] = noAgentInput(t, lines, fmt.Sprintf(held, "increase", "200"), afterPeriod)
		states[name+"-beside-an-agent"] = increaseInput(t, lines, "200", insidePeriod)
		states[name+"-withheld"] = withheld(states[name])
		states[name+"-budget-over-withheld"] = withheld(states[name+"-budget-over"])
	}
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
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), blockKeysBefore023(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
	stated := maps.Clone(document.Defs.Figure.Properties)
	maps.Copy(stated, document.Defs.NotAvailable.Properties)
	since := func(key string) bool { return key == "projects" || key == "projects_omitted" }
	if fromCode, fromSchema := slices.DeleteFunc(keysWithoutLeftOut(reflect.TypeFor[BlockEstimate]()), since), slices.Sorted(maps.Keys(stated)); !slices.Equal(fromCode, fromSchema) {
		t.Errorf("an estimate: the code writes %v, result/v0.21 states %v", fromCode, fromSchema)
	}
}

// TestAnEstimateThatLeavesResourcesOutIsWrittenAsV021 writes the objects of each
// state: each is result/v0.21, holds to its copied schema, and says in every
// copy what the estimate covers. A check run's object is read and written
// again byte for byte, and is refused under an earlier version's name.
func TestAnEstimateThatLeavesResourcesOutIsWrittenAsV021(t *testing.T) {
	schema := compileSchemaFile(t, resultV021SchemaPath)
	for name, input := range partialStates(t) {
		input = whole(input)
		want := map[string]BlockEstimate{"changes": {Covers: "changes"}, "part": {Covers: "part"}, "stack": {Reason: "infrastructure_unchanged"}}[strings.Split(name, "-")[0]]
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV021 {
				t.Errorf("%s, %s: written as %s, which breaks result/v0.21: %v\n%s", name, copied, block.Schema, err, object)
			}
			if len(block.Estimates) != 1 || block.Estimates[0].Covers != want.Covers || block.Estimates[0].Reason != want.Reason {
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
	plain, err := Result(whole(goldenStates(t)["infrastructure-increase-over"]))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(plain, `"`+schemaV020+`"`, `"`+schemaV021+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.21 defines") {
		t.Errorf("a 0.21 object whose estimate holds every resource: %v", err)
	}
}

// TestTheCommentSaysWhichResourcesAnEstimateHolds reads the title and the body
// of each state. A budget the resources are over by themselves fails the
// check. Under it, nothing says that it is held. What a change adds is whole
// without the resources that stay, so a limit on it is held. Without those a
// target leaves out it is not, so a limit fails or is not judged.
func TestTheCommentSaysWhichResourcesAnEstimateHolds(t *testing.T) {
	const line = "for 2026-12, for the resources that change, from `hcp-terraform`"
	states := partialStates(t)
	type said struct{ title, body, conclusion string }
	wants := map[string]said{
		"changes-only":                      {"Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12, for the resources that change.", "", policy.Neutral},
		"changes-only-withheld":             {"Infrastructure, estimated in USD for 2026-12, for the resources that change. " + noLimit + " Amounts are withheld here.", line, policy.Neutral},
		"changes-only-budget-over":          {"Over budget: the change adds USD 45.85 a month, to an estimate of USD 164.27 for 2026-12, for the resources that change, over the USD 150.00 infrastructure budget.", line, policy.Failure},
		"changes-only-budget-over-withheld": {"Over budget: an infrastructure estimate is over the infrastructure budget.", line, policy.Failure},
		"changes-only-budget-under": {"Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12, for the resources that change.",
			"Infrastructure budget: an estimate holds only the resources that change, so whether the whole month is within the USD 500.00 budget could not be judged.", policy.Neutral},
		"changes-only-increase-over":    {"Over limit: an infrastructure estimate adds USD 45.85 a month for 2026-12, over the USD 40.00 infrastructure increase limit.", line, policy.Failure},
		"changes-only-increase-under":   {"Within limit, by the job's own figures: an infrastructure estimate adds USD 45.85 a month for 2026-12, within the USD 200.00 infrastructure increase limit.", line, policy.Neutral},
		"changes-only-beside-an-agent":  {"Within limit, by the job's own figures: an infrastructure estimate adds USD 45.85 a month for 2026-12, within the ", line, policy.Neutral},
		"stack-unchanged":               {"No infrastructure estimate: the template changes nothing in the stack, so there is nothing to price.", "", policy.Neutral},
		"stack-unchanged-with-an-agent": {"", "Infrastructure estimate: none, because the template changes nothing in the stack, so there is nothing to price.", policy.Neutral},
	}
	for name, want := range maps.Clone(wants) {
		if rest, ok := strings.CutPrefix(name, "changes-only"); ok {
			part := func(text string) string {
				text = strings.ReplaceAll(text, "for the resources that change", "for part of the resources")
				return strings.ReplaceAll(text, "holds only the resources that change", "holds only part of the resources")
			}
			wants["part-only"+rest] = said{part(want.title), part(want.body), want.conclusion}
		}
	}
	const unjudged = "Infrastructure increase: an estimate holds only part of the resources, so whether the change adds no more than the USD 200.00 limit could not be judged."
	wants["part-only-increase-over"] = said{"Over limit: an infrastructure estimate adds USD 45.85 a month for 2026-12, for part of the resources, over the USD 40.00 infrastructure increase limit.",
		wants["part-only-increase-over"].body, policy.Failure}
	wants["part-only-increase-under"] = said{wants["part-only"].title, unjudged, policy.Neutral}
	wants["part-only-beside-an-agent"] = said{"Not decided: the infrastructure increase limit could not be checked.", unjudged, policy.Neutral}
	if len(wants) != len(states) {
		t.Errorf("%d states, %d read", len(states), len(wants))
	}
	for name, want := range wants {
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
		if strings.Contains(title+body, "Within limit") && (strings.Contains(name, "budget") || strings.HasPrefix(name, "part-only")) || strings.Contains(title+body, "not available (") {
			t.Errorf("%s says that a rule holds, or that something is missing:\n%s", name, body)
		}
	}
}
