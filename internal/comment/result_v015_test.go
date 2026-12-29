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

	"github.com/Costroid/costroid/internal/policy"
)

// resultV015SchemaPath is result/v0.15 of Costroid/costroid-schemas, copied.
var resultV015SchemaPath = filepath.Join("testdata", "result-v0.15.schema.json")

// resultV015SchemaSHA256 is the SHA-256 of result/v0.15/result.schema.json in
// Costroid/costroid-schemas at 6be8e4e, the commit that published it:
//
//	git show 6be8e4e:result/v0.15/result.schema.json | sha256sum
const resultV015SchemaSHA256 = "e54b5aa5eabf118ef48e9e2401dda088f7e6f01cfa8b2253116fd22468823abc"

// TestResultV015SchemaCopyMatchesItsDigest holds the copied result/v0.15
// schema to the published file byte for byte, Block's keys to its
// properties, and the one word rows_origin takes to the word the row tag
// costroid/origin takes.
func TestResultV015SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV015SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV015SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.15 as published is %s", got, resultV015SchemaSHA256)
	}
	var document struct {
		ID         string `json:"$id"`
		Properties map[string]struct {
			Const string    `json:"const"`
			Enum  []*string `json:"enum"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.15/result.schema.json") {
		t.Errorf("the copied schema is %s, want result/v0.15", document.ID)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), allBlockKeys(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
	if named := document.Properties["schema"].Const; named != schemaV015 {
		t.Errorf("the schema names %q, Block emits %q", named, schemaV015)
	}
	origins := document.Properties["rows_origin"].Enum
	if len(origins) != 2 || origins[0] != nil || origins[1] == nil || *origins[1] != policy.OriginRecording {
		t.Errorf("rows_origin takes %v, want null and %q", origins, policy.OriginRecording)
	}
}

// recordingStates are previews of the demo's recorded run: the golden one,
// which sets no budget, one over its budget in the warn-only period, as a
// person who tries a costroid.yml on the run meets it, and one within it.
func recordingStates(t *testing.T) map[string]Input {
	t.Helper()
	states := map[string]Input{"preview-recording": goldenStates(t)["preview-recording"]}
	for name, config := range map[string]string{"a recording over its budget": overBudget, "a recording within its budget": underBudget} {
		preview := unheldInput(t, settings(config))
		preview.Preview, preview.Ledger.Recording = true, true
		states[name] = preview
	}
	return states
}

// readsARecording reports an input whose object is a recording's: the report
// read rows that each state costroid/origin recording, and names no run with
// --recorded.
func readsARecording(input Input) bool {
	return input.State == Reported && input.Ledger.Recording && input.Recorded == nil
}

// asARunsOwn is the same report on the same rows without their mark.
func asARunsOwn(input Input) Input {
	input.Ledger.Recording = false
	return input
}

// TestAnObjectOfARecordingIsWrittenAsV015 holds every golden state's objects,
// and those of two more previews of a recording, to one rule: an object is
// result/v0.15 and states rows_origin recording exactly when the report read
// rows that each state costroid/origin recording, and names no run with
// --recorded. Such an object holds to the published schema, as the comment,
// the check and the result output carry it, withheld and before a check. With
// its version set back and rows_origin taken out it is, byte for byte, the
// object the same report writes for a run's own rows. Every other object
// states no rows_origin: a run's own rows, a recording a job refused whole,
// and an input that names a run with --recorded beside a recording, which the
// preview refuses and whose object would name that run alone.
func TestAnObjectOfARecordingIsWrittenAsV015(t *testing.T) {
	schema := compileSchemaFile(t, resultV015SchemaPath)
	states := goldenStates(t)
	maps.Copy(states, recordingStates(t))
	named := states["preview-recording"]
	named.Recorded = &Recorded{RunID: 42368537950, Date: "2026-11-07"}
	states["a recording under --recorded"] = named
	held := 0
	for name, input := range states {
		recording := readsARecording(input)
		objects, plain := copies(t, input), copies(t, asARunsOwn(input))
		for file, object := range machineBlocks(t, input) {
			objects[file] = strings.TrimSuffix(strings.TrimPrefix(object, "```json\n"), "\n```")
		}
		for copied, object := range objects {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatalf("%s, %s: %v", name, copied, err)
			}
			if (block.Schema == schemaV015) != recording || strings.Contains(object, `"rows_origin"`) != recording {
				t.Errorf("%s, %s: written as %s, stating rows_origin %q, and its rows are a recording %t", name, copied, block.Schema, block.RowsOrigin, recording)
			}
			if !recording {
				continue
			}
			held++
			if err := resultSchemaErrors(schema, object); err != nil {
				t.Errorf("%s, %s breaks result/v0.15: %v\n%s", name, copied, err, object)
			}
			own, known := plain[copied]
			if !known {
				continue
			}
			var was Block
			if err := json.Unmarshal([]byte(own), &was); err != nil {
				t.Fatal(err)
			}
			block.Schema, block.RowsOrigin = was.Schema, ""
			if again, err := block.encode(); err != nil || again != own {
				t.Errorf("%s, %s: without its version and rows_origin the object is\n%s\nand a run's own rows give\n%s (%v)", name, copied, again, own, err)
			}
		}
	}
	if held < 12 {
		t.Fatalf("%d objects written as result/v0.15", held)
	}
	kept, err := Result(states["a recording under --recorded"])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(kept, `"run_id": 42368537950`) {
		t.Errorf("under --recorded the object names no run:\n%s", kept)
	}
}

// TestAReaderOfTheObjectAloneWordsTheRecordedRun reads each recording's
// object with nothing beside it, and words its verdict sentence as a check
// that repeats an object does. The sentence is the report's own, and names
// the recorded run. The same object without rows_origin names this run, so
// the word is read from the object and from nowhere else.
func TestAReaderOfTheObjectAloneWordsTheRecordedRun(t *testing.T) {
	for name, input := range recordingStates(t) {
		object, err := Result(input)
		if err != nil {
			t.Fatal(err)
		}
		var block Block
		if err := json.Unmarshal([]byte(object), &block); err != nil {
			t.Fatal(err)
		}
		read, err := Reconclude(block, nil, AmountsShown, exampleCheckRun)
		if err != nil {
			t.Fatal(err)
		}
		sentence := VerdictSentence(input)
		if read.Title != sentence || !strings.Contains(sentence, "the recorded run cost USD 0.10 at list (Measured)") {
			t.Errorf("%s: read from the object alone the sentence is %q, and the report says %q", name, read.Title, sentence)
		}
		block.RowsOrigin = ""
		own, err := Reconclude(block, nil, AmountsShown, exampleCheckRun)
		if err != nil {
			t.Fatal(err)
		}
		if want := strings.Replace(sentence, "the recorded run cost", "this run cost", 1); own.Title != want || own.Title != VerdictSentence(asARunsOwn(input)) {
			t.Errorf("%s: without rows_origin the sentence is %q, want %q", name, own.Title, want)
		}
	}
}

// TestNoReaderOfACheckRunTakesAV015Object gives comment.ParseResult, which
// costroid approve, costroid result, the MCP server and serve's webhook read
// a check run through, the object of each recording as a preview prints it.
// It refuses the object for its version, in the line it has for a version it
// does not read. An object of a version it reads that states rows_origin is
// refused too, for the field. No job posts a recording's object, so each
// version this release writes is one it posts, but result/0.15.
func TestNoReaderOfACheckRunTakesAV015Object(t *testing.T) {
	const refusal = `comment: the result object's schema is "costroid.result/0.15", and this release reads costroid.result/0.5, costroid.result/0.6, costroid.result/0.7, costroid.result/0.8, costroid.result/0.9, costroid.result/0.10, costroid.result/0.11, costroid.result/0.12, costroid.result/0.13, costroid.result/0.14, costroid.result/0.16, costroid.result/0.17, costroid.result/0.18, costroid.result/0.19, costroid.result/0.20, costroid.result/0.21, costroid.result/0.22, costroid.result/0.23, costroid.result/0.24, costroid.result/0.25, costroid.result/0.26, costroid.result/0.27, costroid.result/0.28, costroid.result/0.29, costroid.result/0.30, costroid.result/0.31, costroid.result/0.32 and costroid.result/0.33`
	for name, input := range recordingStates(t) {
		object, err := Result(input)
		if err != nil {
			t.Fatal(err)
		}
		if block, err := ParseResult(fenced(object)); err == nil || err.Error() != refusal || len(block.Figures) != 0 {
			t.Errorf("%s: read as %+v: %v", name, block, err)
		}
		for _, version := range []string{schemaV09, schemaV014} {
			older := strings.Replace(object, `"`+schemaV015+`"`, `"`+version+`"`, 1)
			if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "the field rows_origin, which only costroid.result/0.15 defines") {
				t.Errorf("%s, stated as %s: %v", name, version, err)
			}
		}
	}
	if written, posted := WrittenSchemas(), PostedSchemas(); !slices.Equal(written, slices.Insert(slices.Clone(posted), slices.Index(posted, schemaV016), schemaV015)) || slices.Contains(readSchemas, schemaV015) {
		t.Errorf("this release writes %v, posts %v and reads %v", written, posted, readSchemas)
	}
}

// TestARefusedObjectIsToldTheVersionsThisReleaseReads holds the two lines
// comment.ParseResult has for an object that is not one its stated version
// holds. Each ends on the versions this release reads from a check run, which
// are more than the ones it posts and do not include result/0.15: an object
// that holds a value of a later version, and an object of a version no longer
// posted that this release would not write byte for byte.
func TestARefusedObjectIsToldTheVersionsThisReleaseReads(t *testing.T) {
	const read = "and this release reads costroid.result/0.5, costroid.result/0.6, costroid.result/0.7, costroid.result/0.8, costroid.result/0.9, costroid.result/0.10, costroid.result/0.11, costroid.result/0.12, costroid.result/0.13, costroid.result/0.14, costroid.result/0.16, costroid.result/0.17, costroid.result/0.18, costroid.result/0.19, costroid.result/0.20, costroid.result/0.21, costroid.result/0.22, costroid.result/0.23, costroid.result/0.24, costroid.result/0.25, costroid.result/0.26, costroid.result/0.27, costroid.result/0.28, costroid.result/0.29, costroid.result/0.30, costroid.result/0.31, costroid.result/0.32 and costroid.result/0.33"
	recording, err := Result(goldenStates(t)["preview-recording"])
	if err != nil {
		t.Fatal(err)
	}
	plain, err := Result(goldenStates(t)["neutral-shown"])
	if err != nil {
		t.Fatal(err)
	}
	earlier := olderObject(t, plain, schemaV08)
	if _, err := ParseResult(fenced(earlier)); err != nil {
		t.Fatalf("the 0.8 object as its release wrote it: %v", err)
	}
	for name, refused := range map[string]struct{ object, says string }{
		"a 0.14 object that states rows_origin": {
			strings.Replace(recording, `"`+schemaV015+`"`, `"`+schemaV014+`"`, 1),
			"comment: the result object holds the field rows_origin, which only costroid.result/0.15 defines, so it is not one costroid.result/0.14 holds, " + read,
		},
		"a 0.8 object in another layout": {
			strings.Replace(earlier, `"figures_omitted": 0`, `"figures_omitted":0`, 1),
			"comment: the result object is not one costroid.result/0.8 holds, " + read,
		},
	} {
		if _, err := ParseResult(fenced(refused.object)); err == nil || err.Error() != refused.says {
			t.Errorf("%s: %v, want %s", name, err, refused.says)
		}
	}
}
