package comment

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
)

// resultV024SchemaPath is result/v0.24 of Costroid/costroid-schemas, copied.
var resultV024SchemaPath = filepath.Join("testdata", "result-v0.24.schema.json")

// resultV024SchemaSHA256 is the SHA-256 of result/v0.24/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.24/result.schema.json | sha256sum
const resultV024SchemaSHA256 = "82d41969d1001e464a98bbbc5e225c2cad6ec00c0ea32a70a5a4d4064c3b16c3"

// TestResultV024SchemaCopyMatchesItsDigest holds the copied result/v0.24
// schema to the published file byte for byte, and the keys of the object to the
// ones it states.
func TestResultV024SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV024SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV024SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.24 is %s", got, resultV024SchemaSHA256)
	}
	var document struct {
		ID         string                     `json:"$id"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.24/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV024+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV024)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), keysBeforeV025(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
}

// addedIn024 reports whether the report holds what only a result/v0.24 object
// does: an estimate of plans that the run left out.
func addedIn024(input Input) bool {
	return input.EstimateNote != nil && input.EstimateNote.Reason == focusfile.ReasonPastMost
}

// pastMostStates are reports of a run that made some of the plans a change
// reaches and left seven out, with an avoidable charge and without.
func pastMostStates(t *testing.T) map[string]Input {
	t.Helper()
	const held = "policy:\n  infrastructure_increase:\n    amount: \"200\"\n    currency: USD\n"
	past := noAgentInput(t, ofProject(t, "app prod", "2")+ofProject(t, "web prod", "5"), held, insidePeriod)
	note := focusfile.PastMost(focusfile.DefaultSource, []string{"app dev", "data dev", "dns dev", "edge dev", "jobs dev", "log dev", "web dev"})
	past.EstimateNote = &note
	return map[string]Input{
		"projects-past-the-most":                            past,
		"projects-past-the-most-withheld":                   withheld(past),
		"projects-past-the-most-beside-an-avoidable-charge": withCharges(t, past, "", nil, gatewayCharge("aws_nat_gateway.main", "s3")),
	}
}

// namingNone is the report with a note that names no project, as one of two
// estimates that are missing, where only one is of a project.
func namingNone(input Input) Input {
	note := *input.EstimateNote
	note.Projects, note.ProjectsMore = nil, 0
	input.EstimateNote = &note
	return input
}

// TestPlansPastTheMostAreWrittenAsV024 holds each object to the copied schema,
// reads it and writes it again byte for byte. An object that says it is older is
// refused, and so is a 0.24 object that left no plan out. One that names the plans
// is result/v0.28.
func TestPlansPastTheMostAreWrittenAsV024(t *testing.T) {
	schema := compileSchemaFile(t, resultV024SchemaPath)
	for name, input := range pastMostStates(t) {
		input = namingNone(input)
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV024 {
				t.Errorf("%s, %s: written as %s, which breaks result/v0.24: %v\n%s", name, copied, block.Schema, err, object)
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
		older := strings.Replace(object, `"`+schemaV024+`"`, `"`+schemaV023+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "the estimate reason past_most, which only costroid.result/0.24 defines") {
			t.Errorf("%s, stated as 0.23: %v", name, err)
		}
		without := strings.Replace(object, `"past_most"`, `"plan_failed"`, 1)
		if _, err := ParseResult(fenced(without)); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.24 defines") {
			t.Errorf("%s, with no plan left out: %v", name, err)
		}
	}
}

// TestTheCommentNamesThePlansPastTheMost reads what the comment says of the
// plans left out. The ones the run made do not show that a limit is kept.
func TestTheCommentNamesThePlansPastTheMost(t *testing.T) {
	const want = "for `app dev`, `data dev`, `dns dev`, `edge dev` and `jobs dev` (the change reaches more than ten plans, and one run makes ten), nor for 2 more"
	for name, input := range pastMostStates(t) {
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		people, _, _ := strings.Cut(body, "<summary>Machine")
		if !strings.Contains(people, want) || !strings.Contains(people, "**Not decided, because another estimate is missing: ") {
			t.Errorf("%s: the comment does not say %q:\n%s", name, want, people)
		}
	}
}
