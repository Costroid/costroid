package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// The two contracts a recorded run is written under, as Costroid/costroid-schemas
// publishes them at 6be8e4e, each copied and held to its SHA-256:
//
//	git show 6be8e4e:focus-row/v0.7/row.schema.json | sha256sum
//	git show 6be8e4e:result/v0.15/result.schema.json | sha256sum
//
// The row contract names the tag set by its address, so the tag set's copy
// stands at that address when the row contract is compiled.
const (
	recordedRowContract       = "testdata/focus-row-v0.7.schema.json"
	recordedRowContractSHA256 = "1f91280ba68881118d97fb1b5a63c75f652cd36573964ba7ba711905cb7d7a62"
	recordingTagSetAddress    = "https://raw.githubusercontent.com/Costroid/costroid-schemas/main/tags/v0.6/tags.schema.json"
	recordingResultSHA256     = "e54b5aa5eabf118ef48e9e2401dda088f7e6f01cfa8b2253116fd22468823abc"
)

// recordingResultContract is the copy of result/v0.15 the comment package
// holds its own objects to.
var recordingResultContract = filepath.Join(repositoryRoot, "internal", "comment", "testdata", "result-v0.15.schema.json")

// publishedContract is one contract's copy and the SHA-256 of the published
// file. beside are the copies of the contracts it names, each at the address
// it names it by.
type publishedContract struct {
	path, sha256 string
	beside       map[string]publishedContract
}

// compile compiles the copy, once its bytes and those of every copy beside it
// are the ones the digests name.
func (c publishedContract) compile(t *testing.T) *jsonschema.Schema {
	t.Helper()
	compiler := jsonschema.NewCompiler()
	c.add(t, compiler, filepath.Base(c.path))
	for address, named := range c.beside {
		named.add(t, compiler, address)
	}
	schema, err := compiler.Compile(filepath.Base(c.path))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func (c publishedContract) add(t *testing.T, compiler *jsonschema.Compiler, address string) {
	t.Helper()
	data := readFile(t, c.path)
	if sum := sha256.Sum256([]byte(data)); hex.EncodeToString(sum[:]) != c.sha256 {
		t.Fatalf("%s is not the published contract: its SHA-256 is %x, and the published file's is %s", c.path, sum, c.sha256)
	}
	document, err := jsonschema.UnmarshalJSON(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := compiler.AddResource(address, document); err != nil {
		t.Fatal(err)
	}
}

// breaks says how a JSON value breaks a contract, nil when it holds to it.
func breaks(t *testing.T, schema *jsonschema.Schema, value string) error {
	t.Helper()
	instance, err := jsonschema.UnmarshalJSON(strings.NewReader(value))
	if err != nil {
		t.Fatal(err)
	}
	return schema.Validate(instance)
}

// TestEachRowDemoWritesHoldsToTheRowContract writes each recorded run with
// demo --out and holds every row of the file to focus-row/v0.7, the row
// version whose tag set defines costroid/origin recording. The same row with
// its catalog version taken out breaks the contract, which requires one of
// every recorded row, and so does the row under a value of costroid/origin
// the tag set does not list.
func TestEachRowDemoWritesHoldsToTheRowContract(t *testing.T) {
	contract := publishedContract{
		path: recordedRowContract, sha256: recordedRowContractSHA256,
		beside: map[string]publishedContract{recordingTagSetAddress: {path: recordingTagSet, sha256: recordingTagSetSHA256}},
	}.compile(t)
	for _, state := range []string{demoNeutral, demoCapped} {
		path := filepath.Join(t.TempDir(), "rows.jsonl")
		if code, _, stderr := execute(t, "demo", "--state", state, "--out", path); code != 0 {
			t.Fatalf("%s: exit %d: %s", state, code, stderr)
		}
		rows := strings.Split(strings.TrimSuffix(readFile(t, path), "\n"), "\n")
		if len(rows) != strings.Count(demoRowsOf(state), "\n") {
			t.Fatalf("%s: %d rows written, and the recording holds %d", state, len(rows), strings.Count(demoRowsOf(state), "\n"))
		}
		for index, row := range rows {
			if err := breaks(t, contract, row); err != nil {
				t.Errorf("%s: line %d breaks focus-row/v0.7: %v", state, index+1, err)
			}
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(rows[0]), &fields); err != nil {
			t.Fatal(err)
		}
		fields["x_CostroidCatalogVersion"] = json.RawMessage("null")
		unpriced, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		if breaks(t, contract, string(unpriced)) == nil {
			t.Errorf("%s: the contract takes a recorded row that names no catalog version", state)
		}
		if other := strings.Replace(rows[0], recordingMark, `"costroid/origin":"recorded",`, 1); other == rows[0] || breaks(t, contract, other) == nil {
			t.Errorf("%s: the contract takes a row whose costroid/origin is off the tag set's list", state)
		}
	}
}
