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

// resultV028SchemaPath is result/v0.28 of Costroid/costroid-schemas, copied.
var resultV028SchemaPath = filepath.Join("testdata", "result-v0.28.schema.json")

// resultV028SchemaSHA256 is the SHA-256 of result/v0.28/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.28/result.schema.json | sha256sum
const resultV028SchemaSHA256 = "c007e0c7b9f2dede47ca0d3da9dca034b10677ff9c4ae4bd0638f55a1d88e1f6"

// TestResultV028SchemaCopyMatchesItsDigest holds the copied result/v0.28
// schema to the published file byte for byte, and the keys of the object to the
// ones it states.
func TestResultV028SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV028SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV028SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.28 is %s", got, resultV028SchemaSHA256)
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
			Project struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"missingProject"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.28/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV028+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV028)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), keysBeforeV029(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
	stated := maps.Clone(document.Defs.Figure.Properties)
	maps.Copy(stated, document.Defs.NotAvailable.Properties)
	if fromCode, fromSchema := keysWithoutLeftOut(reflect.TypeFor[BlockEstimate]()), slices.Sorted(maps.Keys(stated)); !slices.Equal(fromCode, fromSchema) {
		t.Errorf("an estimate: the code writes %v, result/v0.28 states %v", fromCode, fromSchema)
	}
	if fromCode, fromSchema := jsonKeys(reflect.TypeFor[focusfile.MissingProject]()), slices.Sorted(maps.Keys(document.Defs.Project.Properties)); !slices.Equal(fromCode, fromSchema) {
		t.Errorf("a missing project: the code writes %v, result/v0.28 states %v", fromCode, fromSchema)
	}
}

// addedIn028 reports whether the report holds what only a result/v0.28 object
// does: a project that has no estimate.
func addedIn028(input Input) bool {
	return input.EstimateNote != nil && len(input.EstimateNote.Projects) > 0 ||
		slices.ContainsFunc(input.earlier.Estimates, func(estimate BlockEstimate) bool { return len(estimate.Projects) > 0 })
}

// missingProjectStates are a report whose plans of three projects have no
// estimate beside one that has, and the report of a comment's run on the same
// commit.
func missingProjectStates(t *testing.T) map[string]Input {
	t.Helper()
	pushed := noAgentStates(t)["no-agent"]
	note := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonPricesNotBuilt)
	note.Projects = []focusfile.MissingProject{
		{Project: "network", Reason: focusfile.ReasonPlanFailed},
		{Project: "shop (eu)", Reason: focusfile.ReasonPricesNotBuilt},
		{Project: "jobs", Reason: focusfile.ReasonPricesNotBuilt},
	}
	note.ProjectsMore = 2
	pushed.EstimateNote = &note
	// The project that has one leaves parts out, and its use costs more.
	beside := pushed
	stands := focusfile.LeftOut(focusfile.DefaultSource, []focusfile.MissingPart{{Project: "edge", Resource: "aws_lb.web", Part: "capacity units", Key: "lcu_hours", Currency: "USD", UnitPrice: "0.0095", Unit: "LCU-Hrs"}}, 2).
		WithUse([]focusfile.UseMove{{Project: "edge", Resource: "aws_lambda_function.resize", Type: "aws_lambda_function", Count: 1, Key: "gb_seconds", Price: focusfile.UsePriceMoves, Percent: "100"}}, 1).
		WithoutCharge(3, 1).WithBill([]focusfile.BillQuantities{{Month: "2026-11", Own: 4}})
	stands.Plan = focusfile.PlanChangeSet
	joined := stands.With(note)
	beside.EstimateNote = &joined
	run := withVerdict(t, goldenVerdict(t, underBudget, policy.Unverified, afterPeriod)).WithEarlier(saidBefore(t, pushed))
	return map[string]Input{
		"estimate-of-some-projects":                   pushed,
		"estimate-beside-missing-projects":            beside,
		"keeps-an-estimate-of-some-projects":          run,
		"keeps-an-estimate-of-some-projects-withheld": withheld(run),
	}
}

// TestAMissingEstimateNamesItsProjects holds what each report says to the first
// one's words, and each object to the copied schema. A third run reads of the
// second what the second read of the first.
func TestAMissingEstimateNamesItsProjects(t *testing.T) {
	const missing = "for `network` (the plan ended in an error, so it holds nothing to price, as the job log says), or for `shop (eu)` and `jobs` (the prices the plan needs could not be built, as the job log says, and the cache kept none), nor for 2 more."
	schema := compileSchemaFile(t, resultV028SchemaPath)
	states := missingProjectStates(t)
	for name, input := range states {
		input = whole(input)
		lead := "Another infrastructure estimate was not available there "
		if strings.HasPrefix(name, "estimate-") {
			lead = "Another infrastructure estimate: not available "
		}
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		if people, _, _ := strings.Cut(body, "<summary>Machine"); !strings.Contains(people, lead+missing) {
			t.Errorf("%s: the comment does not say %q:\n%s", name, lead+missing, people)
		}
		for copied, object := range copies(t, input) {
			if err := resultSchemaErrors(schema, object); err != nil {
				t.Errorf("%s, %s breaks result/v0.28: %v\n%s", name, copied, err, object)
			}
		}
		object, err := Result(input)
		if err != nil {
			t.Fatal(err)
		}
		block, err := ParseResult(fenced(object))
		if err != nil || block.Schema != schemaV028 {
			t.Fatalf("%s: read as %s: %v", name, block.Schema, err)
		}
		older := strings.Replace(object, `"`+schemaV028+`"`, `"`+schemaV027+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "holds the field estimates.projects, which only costroid.result/0.28 defines") {
			t.Errorf("%s, stated as 0.27: %v", name, err)
		}
	}
	second := saidBefore(t, states["keeps-an-estimate-of-some-projects"])
	if first := saidBefore(t, states["estimate-of-some-projects"]); !reflect.DeepEqual(second.Estimates, first.Estimates) || second.Estimated != earlierCheck {
		t.Errorf("a third run reads %+v, and the second read %+v", second.Estimates, first.Estimates)
	}
}

// TestProjectsOutOfFormAreNotTaken changes one word of an earlier object, as
// TestAnEstimateOutOfFormIsNotTaken does.
func TestProjectsOutOfFormAreNotTaken(t *testing.T) {
	object, err := Result(missingProjectStates(t)["estimate-of-some-projects"])
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`"project": "network"`, `"project": "<b>"`}, {`"project": "network"`, `"project": ""`},
		{`"reason": "plan_failed"`, `"reason": "no_project"`}, {`"reason": "plan_failed"`, `"reason": "because"`},
		{`"projects_omitted": 2`, `"projects_omitted": -2`},
		{`"projects": [`, `"projects": [` + strings.Repeat(`{"project": "one", "reason": "no_file"}, `, focusfile.MaxMissing)},
	} {
		changed := strings.Replace(object, change[0], change[1], 1)
		var block Block
		if err := json.Unmarshal([]byte(changed), &block); err != nil || changed == object {
			t.Fatalf("%s is not there: %v", change[0], err)
		}
		if _, taken := block.Estimated(earlierCheck); taken {
			t.Errorf("an object that holds %s is taken", change[1])
		}
	}
}
