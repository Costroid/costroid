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
)

// resultV025SchemaPath is result/v0.25 of Costroid/costroid-schemas, copied.
var resultV025SchemaPath = filepath.Join("testdata", "result-v0.25.schema.json")

// resultV025SchemaSHA256 is the SHA-256 of result/v0.25/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.25/result.schema.json | sha256sum
const resultV025SchemaSHA256 = "7051b16eb48a8287b3e0f7a7f701525f0dc3776fa51f822a3194a09c797ee303"

// TestResultV025SchemaCopyMatchesItsDigest holds the copied result/v0.25
// schema to the published file byte for byte, and the keys of the object to the
// ones it states.
func TestResultV025SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV025SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV025SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.25 is %s", got, resultV025SchemaSHA256)
	}
	var document struct {
		ID         string                     `json:"$id"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.25/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV025+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV025)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), everyBlockKey(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
}

// addedIn025 reports whether the report holds what only a result/v0.25 object
// does: a failure or the estimates of an earlier report on the same commit.
func addedIn025(input Input) bool {
	return input.earlier.block() != nil
}

// TestWhatAReportTakesIsWrittenAsV025 holds each object to the copied schema,
// reads it and writes it again byte for byte. An object that says it is older is
// refused, and so is a 0.25 object that takes nothing.
func TestWhatAReportTakesIsWrittenAsV025(t *testing.T) {
	schema := compileSchemaFile(t, resultV025SchemaPath)
	for name, input := range earlierStates(t) {
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV025 {
				t.Errorf("%s, %s: written as %s, which breaks result/v0.25: %v\n%s", name, copied, block.Schema, err, object)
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
		older := strings.Replace(object, `"`+schemaV025+`"`, `"`+schemaV024+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "the field earlier, which only costroid.result/0.25 defines") {
			t.Errorf("%s, stated as 0.24: %v", name, err)
		}
	}
	object, err := Result(goldenStates(t)["neutral-shown"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(object, `"`+schemaV09+`"`, `"`+schemaV025+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.25 defines") {
		t.Errorf("an object that takes nothing, stated as 0.25: %v", err)
	}
}
