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

// resultV022SchemaPath is result/v0.22 of Costroid/costroid-schemas, copied.
var resultV022SchemaPath = filepath.Join("testdata", "result-v0.22.schema.json")

// resultV022SchemaSHA256 is the SHA-256 of result/v0.22/result.schema.json in
// Costroid/costroid-schemas:
//
//	git show main:result/v0.22/result.schema.json | sha256sum
const resultV022SchemaSHA256 = "c5d500769d2a218e39a929370832d0471f9b2fdd2b3595f677149ddde289dd45"

// addedIn022 reports whether the report writes what only a result/v0.22 object
// holds: a figure with web searches, in a copy that shows amounts.
func addedIn022(input Input) bool {
	return slices.ContainsFunc(input.Ledger.Figures, func(figure Figure) bool { return figure.Searched.ran() })
}

// TestResultV022SchemaCopyMatchesItsDigest holds the copied result/v0.22
// schema to the published file byte for byte, and the keys of the object, of a
// figure and of its web searches to the ones it states.
func TestResultV022SchemaCopyMatchesItsDigest(t *testing.T) {
	data, err := os.ReadFile(resultV022SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != resultV022SchemaSHA256 {
		t.Errorf("the copy's SHA-256 is %s, and result/v0.22 is %s", got, resultV022SchemaSHA256)
	}
	var document struct {
		ID         string                     `json:"$id"`
		Properties map[string]json.RawMessage `json:"properties"`
		Defs       struct {
			Figure struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"figure"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(document.ID, "/result/v0.22/result.schema.json") || !strings.Contains(string(document.Properties["schema"]), `"`+schemaV022+`"`) {
		t.Errorf("the copied schema is %s, naming %s; Block emits %q", document.ID, document.Properties["schema"], schemaV022)
	}
	if fromSchema, fromBlock := slices.Sorted(maps.Keys(document.Properties)), blockKeysBefore023(); !slices.Equal(fromSchema, fromBlock) {
		t.Errorf("Block's keys %v, the schema's %v", fromBlock, fromSchema)
	}
	if fromCode, fromSchema := keysWithoutLeftOut(reflect.TypeFor[BlockFigure]()), slices.Sorted(maps.Keys(document.Defs.Figure.Properties)); !slices.Equal(fromCode, fromSchema) {
		t.Errorf("a figure: the code writes %v, result/v0.22 states %v", fromCode, fromSchema)
	}
	var searches struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(document.Defs.Figure.Properties["web_searches"], &searches); err != nil {
		t.Fatal(err)
	}
	if fromCode, fromSchema := jsonKeys(reflect.TypeFor[BlockSearches]()), slices.Sorted(maps.Keys(searches.Properties)); !slices.Equal(fromCode, fromSchema) {
		t.Errorf("web searches: the code writes %v, result/v0.22 states %v", fromCode, fromSchema)
	}
}

// TestAFigureWithWebSearchesIsWrittenAsV022 writes every copy of a report on a
// run that searched: a copy that shows amounts is result/v0.22, holds to its
// copied schema and states the searches as a part of the figure's cost, and a
// withheld copy is of an earlier version and names none. The check run's object
// is read and written again byte for byte, and refused under an earlier name.
func TestAFigureWithWebSearchesIsWrittenAsV022(t *testing.T) {
	schema := compileSchemaFile(t, resultV022SchemaPath)
	input := searchedInput(t)
	for copied, object := range copies(t, input) {
		var block Block
		if err := json.Unmarshal([]byte(object), &block); err != nil {
			t.Fatal(err)
		}
		if block.Amounts != amountsShown {
			if block.Schema == schemaV022 || strings.Contains(object, "web_searches") {
				t.Errorf("%s: withheld, and written as %s:\n%s", copied, block.Schema, object)
			}
			continue
		}
		if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV022 {
			t.Errorf("%s: written as %s, which breaks result/v0.22: %v\n%s", copied, block.Schema, err, object)
		}
		if figure := block.Figures[0]; figure.ListCost != "0.0817" || *figure.WebSearches != (BlockSearches{Count: "3", ListCost: "0.03"}) || figure.Tokens["web_search"] != "" {
			t.Errorf("%s: the figure reads %+v", copied, figure)
		}
	}
	object, err := Result(input)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ParseResult(fenced(object))
	if err != nil {
		t.Fatal(err)
	}
	if block.withoutAmounts().Figures[0].WebSearches != nil {
		t.Error("a copy without amounts names the searches")
	}
	older := strings.Replace(object, `"`+schemaV022+`"`, `"`+schemaV021+`"`, 1)
	if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "which only costroid.result/0.22 defines") {
		t.Errorf("read under result/0.21's name: %v", err)
	}
	plain, err := Result(whole(earlierSearchedInput(t)))
	if err != nil {
		t.Fatal(err)
	}
	var head Block
	if err := json.Unmarshal([]byte(plain), &head); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(plain, `"`+head.Schema+`"`, `"`+schemaV022+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.22 defines") {
		t.Errorf("an object of nothing new read as result/0.22: %v", err)
	}
}
