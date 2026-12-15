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
)

// resultV017SchemaPath is result/v0.17 of Costroid/costroid-schemas, copied.
var resultV017SchemaPath = filepath.Join("testdata", "result-v0.17.schema.json")

// resultV017SchemaSHA256 is the SHA-256 of result/v0.17/result.schema.json as
// the schemas' branch that adds it holds it, before it is published:
//
//	git show claude/project-thread-qsmbey:result/v0.17/result.schema.json | sha256sum
const resultV017SchemaSHA256 = "9dce4e51522fd4cde9964ca1e11704cbbf37bd41ebb42ba0313e77c2c100ea1e"

// TestResultV017SchemaCopyMatchesItsDigest holds the copied result/v0.17
// schema to the file that adds it byte for byte, Block's keys to its
// properties, and a cache entry's keys to the properties it states.
func TestResultV017SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV017SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV017SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.17 is %s", got, resultV017SchemaSHA256)
	}
	var document struct {
		ID         string                     `json:"$id"`
		Properties map[string]json.RawMessage `json:"properties"`
		Defs       struct {
			CacheFigure struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"cacheFigure"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.17/result.schema.json") {
		t.Errorf("the copied schema is %s, want result/v0.17", document.ID)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), everyBlockKey(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
	if !strings.Contains(string(document.Properties["schema"]), `"`+schemaV017+`"`) {
		t.Errorf("the schema names %s, Block emits %q", document.Properties["schema"], schemaV017)
	}
	if fromCode, fromSchema := slices.Sorted(slices.Values(jsonKeys(reflect.TypeFor[BlockCache]()))), slices.Sorted(maps.Keys(document.Defs.CacheFigure.Properties)); !slices.Equal(fromCode, fromSchema) {
		t.Errorf("a cache entry: the code writes %v, result/v0.17 states %v", fromCode, fromSchema)
	}
}

// holdsCache reports an input whose object states prompt-cache figures, the
// one value of result/v0.17 this release writes.
func holdsCache(input Input) bool {
	return input.State == Reported && len(input.Ledger.Cache) > 0
}

// TestAnObjectWithACacheFigureIsWrittenAsV017 holds every golden state's
// objects, as the comment, the check run and the result output carry them and
// as a withheld copy and a run before its check write them, to one rule: an
// object is result/v0.17 exactly when its ledger holds a prompt-cache figure,
// and then it holds to that version's copied schema, and states token counts,
// amounts and the cost efficiency only where amounts are shown. With cache
// and cache_omitted taken out and its version set back it is, byte for byte,
// the object the same report writes without the figures. Every other object
// holds no key only result/v0.17 defines.
func TestAnObjectWithACacheFigureIsWrittenAsV017(t *testing.T) {
	schema := compileSchemaFile(t, resultV017SchemaPath)
	held := 0
	for name, input := range goldenStates(t) {
		cached := holdsCache(input)
		objects := copies(t, input)
		for file, object := range machineBlocks(t, input) {
			objects[file] = strings.TrimSuffix(strings.TrimPrefix(object, "```json\n"), "\n```")
		}
		for copied, object := range objects {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatalf("%s, %s: %v", name, copied, err)
			}
			if (block.Schema == schemaV017) != cached || strings.Contains(object, `"cache_omitted"`) != cached {
				t.Errorf("%s, %s: written as %s, holding a cache figure %t", name, copied, block.Schema, cached)
			}
			if !cached {
				continue
			}
			held++
			if err := resultSchemaErrors(schema, object); err != nil {
				t.Errorf("%s, %s breaks result/v0.17: %v\n%s", name, copied, err, object)
			}
			shown := block.Amounts == amountsShown
			for _, key := range []string{`"prompt_cost"`, `"cost_efficiency"`, `"tokens"`} {
				if strings.Contains(object, key) != shown {
					t.Errorf("%s, %s: amounts %s, stating %s %t", name, copied, block.Amounts, key, !shown)
				}
			}
			without := input
			without.Ledger = withoutCache(input.Ledger)
			plain := copies(t, without)
			own, known := plain[copied]
			if !known {
				continue
			}
			var was Block
			if err := json.Unmarshal([]byte(own), &was); err != nil {
				t.Fatal(err)
			}
			block.Schema, block.Cache, block.CacheOmitted = was.Schema, nil, nil
			if again, err := block.encode(); err != nil || again != own {
				t.Errorf("%s, %s: without the figures the object is\n%s\nand the report without them writes\n%s (%v)", name, copied, again, own, err)
			}
		}
	}
	if held < 24 {
		t.Fatalf("%d objects written as result/v0.17", held)
	}
}

// TestAV017ObjectIsReadAsItsReleaseWroteIt gives comment.ParseResult, which
// costroid approve, costroid result, the MCP server and serve's webhook read
// a check run through, each object of result/v0.17 a check run carries. It
// reads each and writes it again byte for byte, and repeats its verdict
// sentence from the object alone. It refuses an object of an earlier version
// that holds the figures, and a result/v0.17 object that holds none.
func TestAV017ObjectIsReadAsItsReleaseWroteIt(t *testing.T) {
	states := goldenStates(t)
	for _, name := range []string{"prompt-cache-measured", "prompt-cache-subscription", "prompt-cache-cost-more", "prompt-cache-unpriced"} {
		object, err := Result(states[name])
		if err != nil {
			t.Fatal(err)
		}
		block, err := ParseResult(fenced(object))
		if err != nil || block.Schema != schemaV017 {
			t.Fatalf("%s: read as %s: %v", name, block.Schema, err)
		}
		if again, err := block.encode(); err != nil || again != object {
			t.Errorf("%s: written again as\n%s\nwant\n%s (%v)", name, again, object, err)
		}
		repeated, err := Reconclude(block, nil, AmountsShown, exampleCheckRun)
		if err != nil {
			t.Fatal(err)
		}
		if repeated.Title != VerdictSentence(states[name]) {
			t.Errorf("%s: the object alone words %q, the report %q", name, repeated.Title, VerdictSentence(states[name]))
		}
		older := strings.Replace(object, `"`+schemaV017+`"`, `"`+schemaV016+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.17 defines") {
			t.Errorf("%s, stated as 0.16: %v", name, err)
		}
	}
	plain, err := Result(states["neutral-shown"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(plain, `"`+schemaV09+`"`, `"`+schemaV017+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.17 defines") {
		t.Errorf("a 0.17 object that holds no cache figure: %v", err)
	}
}
