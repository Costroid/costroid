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

// The result contract a preview of a recorded run is written under: version
// 0.17, which the prompt-cache figures of the recorded run's rows call for,
// copied from Costroid/costroid-schemas and held to its SHA-256:
//
//	git show main:result/v0.17/result.schema.json | sha256sum
const (
	recordingResultVersion = "result/v0.17"
	recordingResultSHA256  = "26605f87a125e172d9b8b17bc686e9e1b92b4433f0325f5ab1f4ff530fc7f1bf"
)

// recordingResultContract is the copy of result/v0.17 the comment package
// holds its own objects to.
var recordingResultContract = filepath.Join(repositoryRoot, "internal", "comment", "testdata", "result-v0.17.schema.json")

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

// recordedRowContract is the row version the demo's recorded runs wrote. A
// recording stays as its run wrote it, so its rows keep that version when run
// and ingest-run move to a later one.
const (
	recordedRowContract       = "focus-row/v0.9"
	recordedRowContractSHA256 = "1eeca62b9282810bed1b5f8f5ff15437fefe8b7dc60205720a73e207a9bdb7a6"
	recordedTagSet            = "testdata/tags-v0.7.schema.json"
	recordedTagSetSHA256      = "50007a6c34604af75494d44f88fcdd73711208817ea5c36c174491b89a9f1d81"
	recordedTagSetAddress     = "https://raw.githubusercontent.com/Costroid/costroid-schemas/main/tags/v0.7/tags.schema.json"
)

// demoRowsSchema compiles focus-row/v0.9 with tags/v0.7 beside it, the
// contracts the demo's rows follow.
func demoRowsSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	return publishedContract{
		path: "testdata/focus-row-v0.9.schema.json", sha256: recordedRowContractSHA256,
		beside: map[string]publishedContract{recordedTagSetAddress: {path: recordedTagSet, sha256: recordedTagSetSHA256}},
	}.compile(t)
}

// writtenRows compiles focus-row/v0.14 with tags/v0.9 beside it, the
// contracts run and ingest-run write rows under.
func writtenRows(t *testing.T) *jsonschema.Schema {
	t.Helper()
	return publishedContract{
		path: workloadRowContract, sha256: workloadRowContractSHA256,
		beside: map[string]publishedContract{workloadTagSetAddress: {path: workloadTagSet, sha256: workloadTagSetSHA256}},
	}.compile(t)
}

// TestEachRowDemoWritesHoldsToTheRowContract writes each recorded run with
// demo --out and holds every row of the file to focus-row/v0.9, whose tag set
// defines costroid/origin recording and the uncached price. The same row with
// its catalog version taken out breaks the contract, which requires one of
// every recorded row, and so does the row under a value of costroid/origin
// the tag set does not list.
func TestEachRowDemoWritesHoldsToTheRowContract(t *testing.T) {
	contract := demoRowsSchema(t)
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
				t.Errorf("%s: line %d breaks %s: %v", state, index+1, recordedRowContract, err)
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
