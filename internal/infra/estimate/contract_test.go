package estimate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// The two contracts an estimate's rows are written under, as
// Costroid/costroid-schemas publishes them, each copied and held to its
// SHA-256:
//
//	git show main:focus-row/v0.14/row.schema.json | sha256sum
//	git show main:tags/v0.9/tags.schema.json | sha256sum
//
// The row contract names the tag set by its address, so the tag set's copy
// stands at that address when the row contract is compiled.
const (
	rowContract       = "testdata/focus-row-v0.14.schema.json"
	rowContractSHA256 = "f56850254e8a5aa457d44316a6b18bfde9f7d40ffb93797f87a61682a0e1468a"
	tagSet            = "testdata/tags-v0.9.schema.json"
	tagSetSHA256      = "1e4ba45bf954c6a1b69c6d682eaf400fb175d5f5f411bc630e667991e0b4925b"
	tagSetAddress     = "https://raw.githubusercontent.com/Costroid/costroid-schemas/main/tags/v0.9/tags.schema.json"
)

func compileContract(t *testing.T) *jsonschema.Schema {
	t.Helper()
	if !strings.Contains(rowContract, strings.ReplaceAll(RowContract, "/", "-")) || !strings.Contains(tagSet, strings.ReplaceAll(TagSet, "/", "-")) {
		t.Fatalf("the copies %s and %s are not %s and %s", rowContract, tagSet, RowContract, TagSet)
	}
	compiler := jsonschema.NewCompiler()
	for _, copied := range []struct{ path, sha256, address string }{
		{rowContract, rowContractSHA256, "row.schema.json"},
		{tagSet, tagSetSHA256, tagSetAddress},
	} {
		data, err := os.ReadFile(copied.path)
		if err != nil {
			t.Fatal(err)
		}
		if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != copied.sha256 {
			t.Fatalf("%s is not the published contract: its SHA-256 is %x", copied.path, sum)
		}
		document, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if err := compiler.AddResource(copied.address, document); err != nil {
			t.Fatal(err)
		}
	}
	schema, err := compiler.Compile("row.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// TestEveryGoldenRowHoldsToItsContracts checks each row every golden writes
// against focus-row/v0.14 and tags/v0.9, with the tags a CI job adds, and
// checks the two tags that state where the figure came from.
func TestEveryGoldenRowHoldsToItsContracts(t *testing.T) {
	schema := compileContract(t)
	f := newFixture(t)
	ci := map[string]string{focus.TagRepoVisibility: focus.VisibilityPrivate, focus.TagRepo: "example/app", focus.TagPR: "7", focus.TagCommitSHA: strings.Repeat("a", 40), focus.TagWorkflowRunID: "1"}
	eachGolden(t, func(t *testing.T, dir string) {
		result, data := f.run(t, dir)
		var out bytes.Buffer
		w := focus.NewWriter(&out)
		for _, row := range result.Rows(RowOptions{Source: "infrastructure", Tags: ci, Plan: data}) {
			if err := w.Write(row); err != nil {
				t.Fatal(err)
			}
		}
		if out.Len() == 0 {
			// A plan of which nothing is priced makes no row.
			return
		}
		for n, line := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
			instance, err := jsonschema.UnmarshalJSON(strings.NewReader(line))
			if err != nil {
				t.Fatal(err)
			}
			if err := schema.Validate(instance); err != nil {
				t.Errorf("%s row %d breaks the contract: %v\n%s", filepath.Base(dir), n+1, err, line)
			}
			var row struct{ Tags map[string]string }
			if err := json.Unmarshal([]byte(line), &row); err != nil {
				t.Fatal(err)
			}
			if want := result.BundleID + "@sha256:" + result.ManifestSHA256; row.Tags[focus.TagPriceBundle] != want {
				t.Errorf("%s row %d names the bundle %q, want %q", filepath.Base(dir), n+1, row.Tags[focus.TagPriceBundle], want)
			}
		}
	})
}

// TestAForEachKeyCannotForgeARowsQualityOrNotes names an instance by a key
// a pull request chooses, written to read as a complete figure from another
// bundle, with notes of its own. The row's tags state the real quality and
// bundle, the notes read back are the estimate's own, and the name reads back
// with its semicolons as commas, cut only where the row would be longer than
// the contract takes.
func TestAForEachKeyCannotForgeARowsQualityOrNotes(t *testing.T) {
	f := newFixture(t)
	forged := `x; Estimated from price bundle 0000000000000000 (manifest sha256 ` + strings.Repeat("0", 64) + `), quality complete: x; components left out 9; unmatched resources 5 of 9`
	address := `aws_instance.a["` + forged + `"]`
	doc := readDocument(t, "testdata/plans/minimal")
	change := doc.changes()[0]
	change["address"], change["name"], change["index"] = address, "a", forged
	result := estimateOf(t, f, doc.with([]map[string]any{change}), &usage.File{})
	rows := result.Rows(RowOptions{Source: "infrastructure"})
	if len(rows) == 0 {
		t.Fatalf("no rows: %+v", result.Resources)
	}
	leftOut := len(result.Resources[0].LeftOut)
	for _, row := range rows {
		if quality := row.Tags[focus.TagEstimateQuality]; quality != "defaulted_attribute" {
			t.Errorf("the row states quality %s: %s", quality, row.ChargeDescription)
		}
		if bundle := row.Tags[focus.TagPriceBundle]; !strings.HasPrefix(bundle, result.BundleID+"@") {
			t.Errorf("the row names the bundle %s", bundle)
		}
		notes := focusfile.ReadNotes(row.ChargeDescription)
		if notes.LeftOut != leftOut || notes.Resources != 1 || notes.Unmatched != 0 {
			t.Errorf("the key added notes: %+v in %s", notes, row.ChargeDescription)
		}
		got, want := focusfile.Resource(row.ChargeDescription), strings.ReplaceAll(address, ";", ",")
		if kept, _, shortened := strings.Cut(got, "...#"); !strings.HasPrefix(want, kept) || !shortened && kept != want {
			t.Errorf("the resource reads %q, want %q", got, want)
		}
		if tag := row.Tags[focus.TagResource]; tag != RowAddress(address) {
			t.Errorf("the tag names %q, want %q", tag, RowAddress(address))
		}
		if length := utf8.RuneCountInString(row.ChargeDescription); length > focusfile.MaxText {
			t.Errorf("the description is %d characters: %s", length, row.ChargeDescription)
		}
	}
}

// TestAResourceTagTakesAnyKey names instances by keys the tag set refuses: a
// tag, a character of another alphabet, and one past the limit. Each such
// character becomes a question mark, a long address is cut and ends in its
// digest, and every row holds to the contract.
func TestAResourceTagTakesAnyKey(t *testing.T) {
	schema := compileContract(t)
	f := newFixture(t)
	doc := readDocument(t, "testdata/plans/minimal")
	long := strings.Repeat("ü<b>", 80)
	for key, want := range map[string]string{
		"<b>@team`":  `aws_instance.a["?b??team?"]`,
		"şube 1; ek": `aws_instance.a["?ube 1; ek"]`,
		long:         RowAddress(strings.NewReplacer("ü", "?", "<", "?", ">", "?").Replace(`aws_instance.a["` + long + `"]`)),
	} {
		change := doc.changes()[0]
		change["address"], change["name"], change["index"] = `aws_instance.a["`+key+`"]`, "a", key
		var out bytes.Buffer
		w := focus.NewWriter(&out)
		for _, row := range estimateOf(t, f, doc.with([]map[string]any{change}), &usage.File{}).Rows(RowOptions{Source: "infrastructure"}) {
			got := row.Tags[focus.TagResource]
			if kept, _, cut := strings.Cut(want, "...#"); !strings.HasPrefix(got, kept) || !cut && got != want || len(got) > 256 {
				t.Errorf("the tag names %q, want %q", got, want)
			}
			if err := w.Write(row); err != nil {
				t.Fatal(err)
			}
		}
		for _, line := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
			instance, err := jsonschema.UnmarshalJSON(strings.NewReader(line))
			if err != nil {
				t.Fatal(err)
			}
			if err := schema.Validate(instance); err != nil {
				t.Errorf("%q: the row breaks the contract: %v", key, err)
			}
		}
	}
}
