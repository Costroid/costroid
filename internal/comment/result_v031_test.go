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

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// resultV031SchemaPath is result/v0.31 of Costroid/costroid-schemas, copied.
var resultV031SchemaPath = filepath.Join("testdata", "result-v0.31.schema.json")

// resultV031SchemaSHA256 is the SHA-256 of result/v0.31/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.31/result.schema.json | sha256sum
const resultV031SchemaSHA256 = "74a050dfcc2c283556d813fbda5c17239e76aa48bd880d393e08cd6f40589117"

// TestResultV031SchemaCopyMatchesItsDigest holds the copied result/v0.31 schema
// to the published file byte for byte, and the keys of what the estimates leave
// out to the ones it states.
func TestResultV031SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV031SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV031SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.31 is %s", got, resultV031SchemaSHA256)
	}
	var document struct {
		ID string `json:"$id"`
		schemaKeys
		Defs map[string]schemaKeys `json:"$defs"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.31/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV031+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV031)
	}
	for name, c := range map[string]struct {
		code   reflect.Type
		schema schemaKeys
	}{
		"the object":                      {reflect.TypeFor[Block](), document.schemaKeys},
		"what the estimates leave":        {reflect.TypeFor[BlockLeftOut](), document.Defs["leftOut"]},
		"what the change does not reach":  {reflect.TypeFor[focusfile.Unchanged](), document.Defs["leftOut"].under(t, "unchanged")},
		"a deployment, as result/v0.30's": {reflect.TypeFor[focusfile.Deployment](), document.Defs["deployment"]},
	} {
		// result/v0.32 added no_price, and 0.33 month.
		fromCode := slices.DeleteFunc(jsonKeys(c.code), func(key string) bool { return key == "no_price" || key == "month" })
		if fromSchema := c.schema.keys(); !slices.Equal(fromCode, fromSchema) {
			t.Errorf("%s: the code writes %v, result/v0.31 states %v", name, fromCode, fromSchema)
		}
	}
}

// TestWhatTheChangeDoesNotReachIsWrittenAsV031 holds each copy of the object to
// the copied schema, reads it and writes it again byte for byte. An object that
// says it is older is refused, and so is a 0.31 object that holds nothing 0.31
// adds. Beside no figure there is no month, so the object does not name it.
func TestWhatTheChangeDoesNotReachIsWrittenAsV031(t *testing.T) {
	for name, one := range map[string]struct {
		left *focusfile.Unchanged
		want string
	}{
		"both":           {&focusfile.Unchanged{Plans: 2, Kubernetes: true}, `"left_out":{"unchanged":{"plans":2,"kubernetes":true}}`},
		"plans alone":    {&focusfile.Unchanged{Plans: 1}, `"left_out":{"unchanged":{"plans":1}}`},
		"clusters alone": {&focusfile.Unchanged{Kubernetes: true}, `"left_out":{"unchanged":{"kubernetes":true}}`},
	} {
		input := noAgentStates(t)["no-agent-budget-on-part"]
		note := *input.EstimateNote
		note.Unchanged = one.left
		input.EstimateNote = &note
		for copied, object := range copies(t, input) {
			if err := resultSchemaErrors(compileSchemaFile(t, resultV031SchemaPath), object); err != nil {
				t.Errorf("%s, %s breaks %s: %v\n%s", name, copied, schemaV031, err, object)
			}
			if !strings.Contains(compact(t, object), one.want) {
				t.Errorf("%s, %s does not say %s:\n%s", name, copied, one.want, object)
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
		older := strings.Replace(object, `"`+schemaV031+`"`, `"`+schemaV030+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.31 defines") {
			t.Errorf("%s, stated as 0.30: %v", name, err)
		}
	}
	object, err := Result(waitingStates(t)["another-estimate-waits"])
	if err != nil {
		t.Fatal(err)
	}
	newer := strings.Replace(object, `"`+schemaV029+`"`, `"`+schemaV031+`"`, 1)
	if _, err := ParseResult(fenced(newer)); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.31 defines") {
		t.Errorf("an object with nothing new, stated as 0.31: %v", err)
	}
	waits := waitingStates(t)["estimate-waits"]
	note := *waits.EstimateNote
	note.Unchanged = &focusfile.Unchanged{Plans: 2}
	waits.EstimateNote = &note
	if object, err = Result(waits); err != nil || strings.Contains(object, "unchanged") || !strings.Contains(object, schemaV030) {
		t.Errorf("an object with no figure names what the change does not reach (%v):\n%s", err, object)
	}
}

// TestAnotherReportKeepsWhatTheChangeDoesNotReach has a comment's run report on
// a commit whose month left plans out. The report says so beside the month, and
// its object names them.
func TestAnotherReportKeepsWhatTheChangeDoesNotReach(t *testing.T) {
	earlier := saidBefore(t, noAgentStates(t)["no-agent-budget-on-part"])
	body, err := Comment(withVerdict(t, goldenVerdict(t, underBudget, policy.Unverified, afterPeriod)).WithEarlier(earlier))
	if err != nil {
		t.Fatal(err)
	}
	people, object, _ := strings.Cut(body, "<summary>Machine")
	if !strings.Contains(people, "This month leaves out the 2 Terraform plans and the Kubernetes deployments that the pull request does not change.") || !strings.Contains(object, `"plans": 2`) {
		t.Errorf("the comment reads\n%s", body)
	}
	for name, left := range map[string]BlockLeftOut{
		"nothing":         {},
		"no plan":         {Unchanged: &focusfile.Unchanged{}},
		"minus one plan":  {Unchanged: &focusfile.Unchanged{Plans: -1, Kubernetes: true}},
		"a count of none": {Unchanged: &focusfile.Unchanged{Plans: 1}, PartsOmitted: 1},
	} {
		if left.check() == nil {
			t.Errorf("%s: a report takes it from a check run", name)
		}
	}
}
