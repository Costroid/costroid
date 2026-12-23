package focus

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The two examples are focus-row/v0.14/examples/request-rows.jsonl and
// request-rows.csv of Costroid/costroid-schemas, copied. The digest is the
// CSV's there, so a copy that drifts fails before it is compared.
const schemasCSVDigest = "6a8e580b8d4e178dee34dc4f1acc0e1d2d682c42d8b6a0099688dc8603fdded1"

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCSVMatchesTheSchemasExample(t *testing.T) {
	want := readTestdata(t, "request-rows.csv")
	if sum := sha256.Sum256(want); hex.EncodeToString(sum[:]) != schemasCSVDigest {
		t.Fatalf("testdata/request-rows.csv is not the schemas' example: sha256 %x", sum)
	}
	var got bytes.Buffer
	rows, err := WriteCSV(&got, bytes.NewReader(readTestdata(t, "request-rows.jsonl")))
	if err != nil {
		t.Fatal(err)
	}
	if rows != 11 {
		t.Errorf("%d rows, want 11", rows)
	}
	if !bytes.Equal(got.Bytes(), want) {
		gotLines, wantLines := strings.Split(got.String(), "\n"), strings.Split(string(want), "\n")
		for i := range min(len(gotLines), len(wantLines)) {
			if gotLines[i] != wantLines[i] {
				t.Fatalf("line %d differs:\ngot  %s\nwant %s", i+1, gotLines[i], wantLines[i])
			}
		}
		t.Fatalf("%d lines, want %d", len(gotLines), len(wantLines))
	}
}

// The same rows as an earlier release wrote them, focus-row/v0.3's examples of
// Costroid/costroid-schemas, copied. The digest is the CSV's there.
const schemasV03CSVDigest = "149b1b031f21348cdd5b48d7377945ab5d1b90493c91cd02ffe518547ce93b27"

// TestFocus14CSVMatchesTheEarlierExample writes the rows of version 0.11 and
// the same rows of version 0.3 in the columns of FOCUS 1.4. Each is version
// 0.3's CSV, byte for byte, so a platform that reads an earlier version reads
// the rows it always did.
func TestFocus14CSVMatchesTheEarlierExample(t *testing.T) {
	want := readTestdata(t, "request-rows-v0.3.csv")
	if sum := sha256.Sum256(want); hex.EncodeToString(sum[:]) != schemasV03CSVDigest {
		t.Fatalf("testdata/request-rows-v0.3.csv is not the schemas' example: sha256 %x", sum)
	}
	for _, name := range []string{"request-rows.jsonl", "request-rows-v0.3.jsonl"} {
		var got bytes.Buffer
		if rows, err := WriteFocus14CSV(&got, bytes.NewReader(readTestdata(t, name))); err != nil || rows != 11 {
			t.Fatalf("%s: %d rows: %v", name, rows, err)
		}
		if !bytes.Equal(got.Bytes(), want) {
			t.Errorf("%s: the CSV is not version 0.3's:\n%s", name, got.Bytes())
		}
	}
}

// TestCSVFillsAnEarlierRow writes the rows an earlier release wrote in version
// 0.11's columns. Every cell is the one version 0.11's own rows hold, but for
// the request key: an earlier row names no request, so its cell is blank.
func TestCSVFillsAnEarlierRow(t *testing.T) {
	var got bytes.Buffer
	if _, err := WriteCSV(&got, bytes.NewReader(readTestdata(t, "request-rows-v0.3.jsonl"))); err != nil {
		t.Fatal(err)
	}
	read := func(data []byte) [][]string {
		records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return records
	}
	filled, want := read(got.Bytes()), read(readTestdata(t, "request-rows.csv"))
	key := slices.Index(csvColumns, ColumnRequestKey)
	for i, record := range want[1:] {
		if record[key] == "" {
			t.Fatalf("row %d of the example names no request", i+1)
		}
		record[key] = ""
	}
	if !slices.EqualFunc(filled, want, slices.Equal) {
		t.Errorf("the filled rows:\n%v\nwant:\n%v", filled, want)
	}
}

// TestCSVFillsNoEstimate writes an estimate row an earlier release wrote. Its
// sub-account is an account and no credential, and it names no model, so
// every column version 0.11 adds is blank.
func TestCSVFillsNoEstimate(t *testing.T) {
	var fields map[string]any
	if err := json.Unmarshal(bytes.SplitN(readTestdata(t, "request-rows-v0.3.jsonl"), []byte("\n"), 2)[0], &fields); err != nil {
		t.Fatal(err)
	}
	fields["Tags"] = map[string]string{TagCostBasis: "estimate", TagCostSource: "infrastructure"}
	line, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if _, err := WriteCSV(&got, bytes.NewReader(line)); err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(&got).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if records[1][slices.Index(csvColumns, "SubAccountId")] == "" {
		t.Fatal("the row names no sub-account")
	}
	for _, column := range focus15Columns {
		if cell := records[1][slices.Index(csvColumns, column)]; cell != "" {
			t.Errorf("%s is %s", column, cell)
		}
	}
}

func TestCSVTakesTheRowsTheWriterWrites(t *testing.T) {
	var lines bytes.Buffer
	if err := NewWriter(&lines).Write(NewRow(sampleCharge())); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	rows, err := WriteCSV(&out, &lines)
	if err != nil || rows != 1 {
		t.Fatalf("%d rows: %v", rows, err)
	}
	header, record, _ := strings.Cut(out.String(), "\n")
	if header != strings.Join(csvColumns, ",") || len(csvColumns) != 46 {
		t.Fatalf("header %s", header)
	}
	if !strings.Contains(record, `,"{""costroid/agent"":""claude-code""}",0.1.0,,`) {
		t.Errorf("record %s", record)
	}
}

// TestCSVInTheColumnsOfVersion12 writes a row that names a resource by the id
// on its bill, for a reader of version 0.12: the row's other cells are as
// WriteCSV writes them. A line of version 0.12, which has no such column, gets
// a blank cell.
func TestCSVInTheColumnsOfVersion12(t *testing.T) {
	row := NewRow(sampleCharge())
	id := "vol-0abc12345def67890"
	row.ResourceID = &id
	var written, whole, earlier, blank bytes.Buffer
	if err := NewWriter(&written).Write(row); err != nil {
		t.Fatal(err)
	}
	line := written.String()
	older := strings.Replace(line, `"ResourceId":"`+id+`",`, "", 1)
	for _, out := range []struct {
		write func(io.Writer, io.Reader) (int, error)
		into  *bytes.Buffer
		line  string
	}{{WriteCSV, &whole, line}, {WriteV12CSV, &earlier, line}, {WriteCSV, &blank, older}} {
		if _, err := out.write(out.into, strings.NewReader(out.line)); err != nil {
			t.Fatal(err)
		}
	}
	if older == line || strings.Count(whole.String(), ","+id+",") != 1 {
		t.Fatalf("the row names no resource:\n%s", whole.String())
	}
	if want := strings.NewReplacer("ResourceId,", "", ","+id+",", ",").Replace(whole.String()); earlier.String() != want {
		t.Errorf("version 0.12 reads\n%s\nwant\n%s", earlier.String(), want)
	}
	if want := strings.Replace(whole.String(), ","+id+",", ",,", 1); blank.String() != want {
		t.Errorf("a row of version 0.12 goes as\n%s\nwant\n%s", blank.String(), want)
	}
}

func TestCSVRefusesALineThatIsNotARow(t *testing.T) {
	example := strings.SplitN(string(readTestdata(t, "request-rows.jsonl")), "\n", 2)[0]
	for name, line := range map[string]string{
		"an extra column":                strings.Replace(example, `{"BilledCost"`, `{"Provider":"x","BilledCost"`, 1),
		"a missing column":               strings.Replace(example, `"BilledCost":"0",`, "", 1),
		"a JSON number":                  strings.Replace(example, `"ListUnitPrice":"3"`, `"ListUnitPrice":3`, 1),
		"an empty string":                strings.Replace(example, `"SubAccountName":"CI"`, `"SubAccountName":""`, 1),
		"tags not strings":               strings.Replace(example, `"costroid/pr":"1423"`, `"costroid/pr":1423`, 1),
		"not a JSON object":              "[]",
		"some of version 0.11's columns": strings.Replace(example, `"PrincipalId":null,`, "", 1),
		"a property no version names":    strings.Replace(example, `"SkuPriceDetails":{`, `"SkuPriceDetails":{"ModelFamily":"x",`, 1),
		"details that are a string":      strings.Replace(example, `"SkuPriceDetails":{`, `"SkuPriceDetails":"x","y":{`, 1),
		"requester details as an object": strings.Replace(example, `"RequesterDetails":[`, `"RequesterDetails":{},"y":[`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if line == example {
				t.Fatal("the change did not apply")
			}
			rows, err := WriteCSV(&bytes.Buffer{}, strings.NewReader(example+"\n"+line+"\n"))
			if err == nil || !strings.Contains(err.Error(), "line 2") {
				t.Fatalf("%d rows: %v", rows, err)
			}
		})
	}
}

// TestCSVRefusesAnAmountPolicyRefuses holds each amount column to the reading
// costroid policy gives an amount: a plain non-negative decimal of at most 64
// characters and 12 fractional digits. A negative figure, an exponent, NaN and
// a number too long to be money each refuse the file at its line.
func TestCSVRefusesAnAmountPolicyRefuses(t *testing.T) {
	want := []string{
		"BilledCost", "ConsumedQuantity", "ContractedCost", "ContractedUnitPrice", "EffectiveCost",
		"ListCost", "ListUnitPrice", "PricingQuantity", "x_CostroidOvershootBound",
	}
	if !slices.Equal(amountColumns, want) {
		t.Fatalf("the amount columns are %v, want %v", amountColumns, want)
	}
	example := strings.SplitN(string(readTestdata(t, "request-rows.jsonl")), "\n", 2)[0]
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(example), &fields); err != nil {
		t.Fatal(err)
	}
	for _, column := range amountColumns {
		for name, amount := range map[string]string{
			"negative":             "-5",
			"an exponent":          "1e3",
			"NaN":                  "NaN",
			"a plus sign":          "+5",
			"a formula":            "=1+1",
			"75 digits":            strings.Repeat("9", 75),
			"13 fractional digits": "0." + strings.Repeat("1", 13),
		} {
			t.Run(column+"/"+name, func(t *testing.T) {
				changed := maps.Clone(fields)
				changed[column] = json.RawMessage(strconv.Quote(amount))
				line, err := json.Marshal(changed)
				if err != nil {
					t.Fatal(err)
				}
				rows, err := WriteCSV(&bytes.Buffer{}, strings.NewReader(example+"\n"+string(line)+"\n"))
				if err == nil || !strings.Contains(err.Error(), "line 2") || !strings.Contains(err.Error(), column) {
					t.Fatalf("%d rows: %v", rows, err)
				}
			})
		}
	}
}
