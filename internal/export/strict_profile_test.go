package export

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// exampleStrictRows are the example rows as the strict profile writes them,
// which the focus package's tests hold to its writer, byte for byte.
var exampleStrictRows = filepath.Join("..", "focus", "testdata", "request-rows-strict.jsonl")

// strictSchemaID is the SchemaId of a file of strict rows: the SHA-256 of
// "1.5", a space and the JSON of its 45 column definitions, the default file's
// 44 and x_CostroidMeasuredCost, marked as a version 8 UUID.
const strictSchemaID = "924aff14-4aab-820c-81ea-a4350a9cdd33"

// exampleStrictLines are the strict example rows, each as its fields, for a
// test to edit.
func exampleStrictLines(t *testing.T) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for line := range bytes.SplitSeq(bytes.TrimSpace(readFile(t, exampleStrictRows)), []byte("\n")) {
		var fields map[string]any
		if err := json.Unmarshal(line, &fields); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, fields)
	}
	return lines
}

// TestAStrictFocus15FileIsTheDefaultFileWithItsFigureMoved writes the example
// rows in each profile. The strict file has the default file's columns with
// x_CostroidMeasuredCost among the custom columns, in name order. Each of its
// rows is the default file's row with EffectiveCost 0 and the default row's
// EffectiveCost, byte for byte, in x_CostroidMeasuredCost; every other cell
// is the same. Its schema defines the extra column as a DECIMAL of the row
// contract's scale, under an id of its own that the data index names, in the
// same dataset instance.
func TestAStrictFocus15FileIsTheDefaultFileWithItsFigureMoved(t *testing.T) {
	plain := focus15File(t, write(t, Focus15, readFile(t, exampleRows)))
	strict := focus15File(t, write(t, Focus15, readFile(t, exampleStrictRows)))
	plainHeader, plainRows := parsedCSV(t, plain["data/cost-and-usage.csv"].Body)
	strictHeader, strictRows := parsedCSV(t, strict["data/cost-and-usage.csv"].Body)

	at := slices.Index(plainHeader, "x_CostroidOvershootBound")
	want := slices.Insert(slices.Clone(plainHeader), at, "x_CostroidMeasuredCost")
	if !slices.Equal(strictHeader, want) {
		t.Fatalf("the strict file's columns are %v, want %v", strictHeader, want)
	}
	custom := false
	for _, column := range strictHeader {
		switch {
		case customColumn.MatchString(column):
			custom = true
		case !slices.Contains(focus15Spec, column):
			t.Errorf("%s is neither a FOCUS 1.5 column nor a custom column", column)
		case custom:
			t.Errorf("%s follows a custom column", column)
		}
	}
	if len(strictRows) != len(plainRows) || len(strictRows) == 0 {
		t.Fatalf("%d strict rows, %d default", len(strictRows), len(plainRows))
	}
	moved := 0
	for i, record := range strictRows {
		figure := cellOf(t, plainHeader, plainRows[i], "EffectiveCost")
		if got := cellOf(t, strictHeader, record, "EffectiveCost"); got != "0" {
			t.Errorf("row %d: EffectiveCost %q, want 0", i+1, got)
		}
		if got := cellOf(t, strictHeader, record, "x_CostroidMeasuredCost"); got != figure {
			t.Errorf("row %d: x_CostroidMeasuredCost %q, and the default row's EffectiveCost %q", i+1, got, figure)
		}
		if figure != "0" {
			moved++
		}
		for _, column := range plainHeader {
			if column == "EffectiveCost" {
				continue
			}
			if got, stated := cellOf(t, strictHeader, record, column), cellOf(t, plainHeader, plainRows[i], column); got != stated {
				t.Errorf("row %d: %s reads %q in the strict file and %q in the default", i+1, column, got, stated)
			}
		}
	}
	if moved == 0 {
		t.Fatal("no row moves a figure other than 0, so the test proves nothing")
	}

	schema := focus15SchemaIn(t, strict)
	var defined []string
	for _, definition := range schema.ColumnDefinition {
		defined = append(defined, definition.ColumnName)
		if definition.ColumnName == "x_CostroidMeasuredCost" && (definition.DataType != "DECIMAL" || definition.NumberScale != 12) {
			t.Errorf("x_CostroidMeasuredCost is defined as %+v", definition)
		}
	}
	if !slices.Equal(defined, strictHeader) {
		t.Errorf("the schema defines %v, and the file holds %v", defined, strictHeader)
	}
	definitions, err := json.Marshal(schema.ColumnDefinition)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("1.5 " + string(definitions)))
	sum[6], sum[8] = sum[6]&0x0f|0x80, sum[8]&0x3f|0x80
	derived := fmt.Sprintf("%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
	plainSchema := focus15SchemaIn(t, plain)
	if schema.SchemaID != strictSchemaID || derived != strictSchemaID || schema.SchemaID == plainSchema.SchemaID {
		t.Errorf("the strict SchemaId is %s, derived %s, want %s; the default file's is %s", schema.SchemaID, derived, strictSchemaID, plainSchema.SchemaID)
	}
	if schema.FocusVersion != "1.5" || schema.DatasetInstanceID != plainSchema.DatasetInstanceID {
		t.Errorf("the strict schema declares FocusVersion %q in the instance %s", schema.FocusVersion, schema.DatasetInstanceID)
	}
	var index dataIndex
	if err := json.Unmarshal(strict["data/cost-and-usage-metadata.json"].Body, &index); err != nil {
		t.Fatal(err)
	}
	if index.SchemaID != strictSchemaID || index.DataLocation[0].TotalRows != len(strictRows) {
		t.Errorf("the data names %+v", index)
	}
	if _, named := strict["metadata/schemas/schema-"+strictSchemaID+".json"]; !named {
		t.Errorf("no schema file is named for %s", strictSchemaID)
	}
}

// TestAStrictRowKeepsItsZeroAsWritten writes a strict row whose EffectiveCost
// and x_CostroidMeasuredCost spell their figures with trailing zeros. The file
// keeps both as the row states them.
func TestAStrictRowKeepsItsZeroAsWritten(t *testing.T) {
	lines := exampleStrictLines(t)
	lines[0]["EffectiveCost"] = "0.000000"
	lines[0]["x_CostroidMeasuredCost"] = "0.005520"
	header, rows := parsedCSV(t, focus15File(t, write(t, Focus15, encodeLines(t, lines)))["data/cost-and-usage.csv"].Body)
	if got := cellOf(t, header, rows[0], "EffectiveCost"); got != "0.000000" {
		t.Errorf("EffectiveCost %q, want 0.000000", got)
	}
	if got := cellOf(t, header, rows[0], "x_CostroidMeasuredCost"); got != "0.005520" {
		t.Errorf("x_CostroidMeasuredCost %q, want 0.005520", got)
	}
}

// TestAFileThatMixesProfilesIsRefused refuses a file whose rows are not all
// of one profile, whichever profile comes first, and writes nothing. The
// refusal names the first row of each profile, by its place among the rows
// and its id. A blank line is no row. A file whose only default row is
// informational, which the file would leave out, is refused all the same.
func TestAFileThatMixesProfilesIsRefused(t *testing.T) {
	plain, strict := exampleLines(t), exampleStrictLines(t)
	id := func(fields map[string]any) string { return fields["x_CostroidRowId"].(string) }
	// Each case names the first default and the first strict line by their
	// index in lines, and the row the refusal names for each.
	cases := map[string]struct {
		lines                   []map[string]any
		blankAfterFirst         bool
		defaultLine, strictLine int
		defaultRow, strictRow   int
	}{
		"a default row first": {
			lines:       []map[string]any{plain[0], plain[1], strict[2], strict[3], plain[4]},
			defaultLine: 0, defaultRow: 1, strictLine: 2, strictRow: 3,
		},
		"a strict row first, past a blank line": {
			lines:           []map[string]any{strict[0], strict[1], strict[2], plain[3]},
			blankAfterFirst: true, strictLine: 0, strictRow: 1, defaultLine: 3, defaultRow: 4,
		},
		"an informational default row": {
			lines:      []map[string]any{strict[0], strict[1], plain[6]},
			strictLine: 0, strictRow: 1, defaultLine: 2, defaultRow: 3,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rows := encodeLines(t, c.lines)
			if c.blankAfterFirst {
				rows = bytes.Replace(rows, []byte("\n"), []byte("\n\n"), 1)
			}
			written, err := Write(Focus15, bytes.NewReader(rows), testOptions)
			var refused *RowsError
			if !errors.As(err, &refused) || len(written.Files) != 0 {
				t.Fatalf("Write returned %d files and %v", len(written.Files), err)
			}
			wantDefault := fmt.Sprintf("row %d (x_CostroidRowId %s), the first default row", c.defaultRow, id(c.lines[c.defaultLine]))
			wantStrict := fmt.Sprintf("row %d (x_CostroidRowId %s), the first strict row", c.strictRow, id(c.lines[c.strictLine]))
			if !slices.Equal(refused.Rows, []string{wantDefault, wantStrict}) || !strings.Contains(err.Error(), "a file holds rows of one profile") {
				t.Errorf("the refusal reads %q", err)
			}
		})
	}
}

// TestEveryOtherFormatRefusesAStrictRow holds every format but focus-1.5 to
// the row contract's CSV, which has no x_CostroidMeasuredCost: a strict row
// refuses the export at its line, as before strict rows could reach FOCUS 1.5.
func TestEveryOtherFormatRefusesAStrictRow(t *testing.T) {
	rows := readFile(t, exampleStrictRows)
	for _, format := range Formats {
		if format == Focus15 {
			continue
		}
		written, err := Write(format, bytes.NewReader(rows), testOptions)
		if err == nil || len(written.Files) != 0 || !strings.Contains(err.Error(), "rows line 1: x_CostroidMeasuredCost is not a column of the row contract") {
			t.Errorf("%s returned %d files and %v", format, len(written.Files), err)
		}
	}
}

// TestAStrictRowTheContractRulesOutIsRefused refuses, at its line, a strict
// row the row contract's schema rejects: a figure that is not a decimal
// string, an EffectiveCost other than 0 beside the figure, and a figure other
// than 0 on a list_equivalent, estimate or informational row. Nothing is
// written, so no figure is moved into a file wrongly.
func TestAStrictRowTheContractRulesOutIsRefused(t *testing.T) {
	cases := map[string]struct {
		line   int
		edit   func(fields map[string]any)
		refuse string
	}{
		"an EffectiveCost beside the figure": {2, func(f map[string]any) { f["EffectiveCost"] = "0.036" },
			"the row carries x_CostroidMeasuredCost, and its EffectiveCost is not 0"},
		"a figure in a JSON number": {1, func(f map[string]any) { f["x_CostroidMeasuredCost"] = 0.00552 },
			"x_CostroidMeasuredCost is not a decimal string of at most 12 fractional digits"},
		"a figure in scientific notation": {1, func(f map[string]any) { f["x_CostroidMeasuredCost"] = "5.52e-3" },
			"x_CostroidMeasuredCost is not a decimal string"},
		"a figure of 13 fractional digits": {1, func(f map[string]any) { f["x_CostroidMeasuredCost"] = "0.0055200000001" },
			"x_CostroidMeasuredCost is not a decimal string"},
		"a null figure": {1, func(f map[string]any) { f["x_CostroidMeasuredCost"] = nil },
			"x_CostroidMeasuredCost is not a decimal string"},
		"a figure on a list_equivalent row": {9, func(f map[string]any) { f["x_CostroidMeasuredCost"] = "0.036" },
			"x_CostroidMeasuredCost is 0.036 on a row of the basis list_equivalent"},
		"a figure on an estimate row": {1, func(f map[string]any) { f["Tags"].(map[string]any)["costroid/cost_basis"] = "estimate" },
			"x_CostroidMeasuredCost is 0.00552 on a row of the basis estimate"},
		"a figure on an informational row": {7, func(f map[string]any) { f["x_CostroidMeasuredCost"] = "0.002" },
			"x_CostroidMeasuredCost is 0.002 on an informational row"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			lines := exampleStrictLines(t)
			c.edit(lines[c.line-1])
			written, err := Write(Focus15, bytes.NewReader(encodeLines(t, lines)), testOptions)
			want := fmt.Sprintf("rows line %d: %s", c.line, c.refuse)
			if err == nil || len(written.Files) != 0 || !strings.Contains(err.Error(), want) {
				t.Fatalf("Write returned %d files and %v, want %q", len(written.Files), err, want)
			}
		})
	}
}
