package comment

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
)

// resultV018SchemaPath is result/v0.18 of Costroid/costroid-schemas, copied.
var resultV018SchemaPath = filepath.Join("testdata", "result-v0.18.schema.json")

// resultV018SchemaSHA256 is the SHA-256 of result/v0.18/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.18/result.schema.json | sha256sum
const resultV018SchemaSHA256 = "3080aa3b8a4882fbf55aecba709d7209824010000dacdaaf70a311553ecf786a"

// TestResultV018SchemaCopyMatchesItsDigest holds the copied result/v0.18
// schema to the file that adds it byte for byte, and to the version Block
// emits.
func TestResultV018SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV018SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV018SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.18 is %s", got, resultV018SchemaSHA256)
	}
	var document struct {
		ID         string                     `json:"$id"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.18/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV018+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV018)
	}
}

// TestAnEstimateWithoutAKeyOrBuiltPricesIsWrittenAsV018 writes the objects
// of a report whose estimate was not available, beside the agent's figures
// and beside a prompt-cache figure, for each reason. Every copy is
// result/v0.18 exactly when the reason is price_key_not_set or
// prices_not_built, and then holds to that version's copied schema;
// another reason writes the version it wrote before.
func TestAnEstimateWithoutAKeyOrBuiltPricesIsWrittenAsV018(t *testing.T) {
	schema := compileSchemaFile(t, resultV018SchemaPath)
	states := goldenStates(t)
	held := 0
	for _, base := range []string{"neutral-shown", "prompt-cache-cost-more"} {
		for _, reason := range []string{focusfile.ReasonPriceKeyNotSet, focusfile.ReasonPricesNotBuilt, focusfile.ReasonNoFile, focusfile.ReasonNothingPriced} {
			input := states[base]
			note := focusfile.NotAvailableFor(focusfile.DefaultSource, reason)
			input.EstimateNote = &note
			want := reason == focusfile.ReasonPriceKeyNotSet || reason == focusfile.ReasonPricesNotBuilt
			for copied, object := range copies(t, input) {
				var block Block
				if err := json.Unmarshal([]byte(object), &block); err != nil {
					t.Fatal(err)
				}
				if (block.Schema == schemaV018) != want {
					t.Errorf("%s, %s, %s: written as %s", base, reason, copied, block.Schema)
				}
				if !want {
					continue
				}
				held++
				if err := resultSchemaErrors(schema, object); err != nil {
					t.Errorf("%s, %s, %s breaks result/v0.18: %v\n%s", base, reason, copied, err, object)
				}
			}
		}
	}
	if held < 8 {
		t.Fatalf("%d objects written as result/v0.18", held)
	}
}

// TestAV018ObjectIsReadAsItsReleaseWroteIt gives comment.ParseResult an
// object of result/v0.18 for each of its two reasons: it reads each and
// writes it again byte for byte. It refuses price_key_not_set in an object
// that states 0.17, reads a 0.17 object an earlier release wrote with
// prices_not_built, and refuses a 0.18 object that states neither reason.
func TestAV018ObjectIsReadAsItsReleaseWroteIt(t *testing.T) {
	states := goldenStates(t)
	for _, reason := range []string{focusfile.ReasonPriceKeyNotSet, focusfile.ReasonPricesNotBuilt} {
		input := states["prompt-cache-cost-more"]
		note := focusfile.NotAvailableFor(focusfile.DefaultSource, reason)
		input.EstimateNote = &note
		object, err := Result(input)
		if err != nil {
			t.Fatal(err)
		}
		block, err := ParseResult(fenced(object))
		if err != nil || block.Schema != schemaV018 {
			t.Fatalf("%s: read as %s: %v", reason, block.Schema, err)
		}
		if again, err := block.encode(); err != nil || again != object {
			t.Errorf("%s: written again as\n%s\nwant\n%s (%v)", reason, again, object, err)
		}
		older := strings.Replace(object, `"`+schemaV018+`"`, `"`+schemaV017+`"`, 1)
		_, err = ParseResult(fenced(older))
		switch reason {
		case focusfile.ReasonPriceKeyNotSet:
			if err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.18 defines") {
				t.Errorf("price_key_not_set stated as 0.17: %v", err)
			}
		default:
			if err != nil {
				t.Errorf("an earlier release's 0.17 object with prices_not_built: %v", err)
			}
		}
	}
	plain, err := Result(states["prompt-cache-cost-more"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(plain, `"`+schemaV017+`"`, `"`+schemaV018+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.18 defines") {
		t.Errorf("a 0.18 object that states neither reason: %v", err)
	}
}
