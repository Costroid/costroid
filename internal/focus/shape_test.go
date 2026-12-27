package focus

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"strings"
	"testing"
)

// profileCharges are a measured, a list-equivalent and an informational
// charge, so a strict row is read for each kind of EffectiveCost.
func profileCharges() []Charge {
	measured := sampleCharge()
	listEquivalent := sampleCharge()
	listEquivalent.Basis, listEquivalent.Class = ListEquivalent, CacheRead
	informational := sampleCharge()
	informational.Price, informational.Class = nil, ReasoningOutput
	return []Charge{measured, listEquivalent, informational}
}

func writeRows(t *testing.T, shape Shape, charges []Charge) []byte {
	t.Helper()
	var out bytes.Buffer
	writer := NewWriter(Shaped(&out, shape))
	for _, charge := range charges {
		if err := writer.Write(NewRow(charge)); err != nil {
			t.Fatal(err)
		}
	}
	return out.Bytes()
}

func columnsOf(t *testing.T, line []byte) map[string]json.RawMessage {
	t.Helper()
	var columns map[string]json.RawMessage
	if err := json.Unmarshal(line, &columns); err != nil {
		t.Fatalf("%v: %s", err, line)
	}
	return columns
}

// TestStrictProfile writes the same charges in both profiles. Every strict row
// reads "0" in BilledCost and EffectiveCost and carries the default row's
// EffectiveCost in x_CostroidMeasuredCost, byte for byte. Every other column is
// the default row's own, and a default row has no x_CostroidMeasuredCost.
func TestStrictProfile(t *testing.T) {
	charges := profileCharges()
	defaults := bytes.Split(bytes.TrimSuffix(writeRows(t, Shape{}, charges), []byte{'\n'}), []byte{'\n'})
	stricts := bytes.Split(bytes.TrimSuffix(writeRows(t, Shape{Profile: ProfileStrict}, charges), []byte{'\n'}), []byte{'\n'})
	if len(defaults) != len(charges) || len(stricts) != len(charges) {
		t.Fatalf("%d default rows and %d strict rows, want %d of each", len(defaults), len(stricts), len(charges))
	}
	measuredSeen := false
	for i := range charges {
		plain, strict := columnsOf(t, defaults[i]), columnsOf(t, stricts[i])
		if _, found := plain[ColumnMeasuredCost]; found {
			t.Errorf("row %d: the default profile writes %s", i+1, ColumnMeasuredCost)
		}
		if string(plain["EffectiveCost"]) != zeroCost {
			measuredSeen = true
		}
		for _, column := range []string{"BilledCost", "EffectiveCost"} {
			if got := string(strict[column]); got != zeroCost {
				t.Errorf("row %d: strict %s reads %s, want %s", i+1, column, got, zeroCost)
			}
		}
		if got, want := strict[ColumnMeasuredCost], plain["EffectiveCost"]; !bytes.Equal(got, want) {
			t.Errorf("row %d: %s reads %s, the default EffectiveCost %s", i+1, ColumnMeasuredCost, got, want)
		}
		for column, value := range plain {
			if column != "EffectiveCost" && !bytes.Equal(strict[column], value) {
				t.Errorf("row %d: strict %s reads %s, the default %s", i+1, column, strict[column], value)
			}
		}
		if len(strict) != len(plain)+1 {
			t.Errorf("row %d: %d strict columns, %d default", i+1, len(strict), len(plain))
		}
	}
	if !measuredSeen {
		t.Fatal("no default row has an EffectiveCost above 0, so the test proves nothing")
	}
}

// TestShapedTagsReadAsTheWriterWritesThem shapes rows with tags. Each line is
// the one Writer writes for a row that holds the tags itself, so a shaped row
// keeps the column order and form of every other row.
func TestShapedTagsReadAsTheWriterWritesThem(t *testing.T) {
	added := map[string]string{TagWorkItem: "ENG-142", TagArm: "b", TagTeam: "platform"}
	charges := profileCharges()
	shaped := writeRows(t, Shape{Tags: added}, charges)
	for i := range charges {
		tags := maps.Clone(charges[i].Tags)
		maps.Copy(tags, added)
		charges[i].Tags = tags
	}
	if want := writeRows(t, Shape{}, charges); !bytes.Equal(shaped, want) {
		t.Errorf("shaped rows:\n%s\nwant:\n%s", shaped, want)
	}
}

// TestAWorkloadThatIsTheAgentAddsNoTag shapes a row of claude-code. Its own
// name as the workload adds nothing, because the row is counted to its agent
// already. Another workload is written, and so is another tag that happens to
// hold the agent's name.
func TestAWorkloadThatIsTheAgentAddsNoTag(t *testing.T) {
	charge := sampleCharge()
	charge.Tags = map[string]string{TagAgent: "claude-code"}
	for _, check := range []struct {
		added map[string]string
		want  string
	}{
		{map[string]string{TagWorkload: "claude-code"}, `{"costroid/agent":"claude-code"}`},
		{map[string]string{TagWorkload: "nightly"}, `{"costroid/agent":"claude-code","costroid/workload":"nightly"}`},
		{map[string]string{TagTeam: "claude-code"}, `{"costroid/agent":"claude-code","costroid/team":"claude-code"}`},
	} {
		line := writeRows(t, Shape{Tags: check.added}, []Charge{charge})
		if got := string(columnsOf(t, line)["Tags"]); got != check.want {
			t.Errorf("%v: %s, want %s", check.added, got, check.want)
		}
	}
}

func TestADefaultShapeWritesToTheFileItself(t *testing.T) {
	var out bytes.Buffer
	if writer := Shaped(&out, Shape{Profile: ProfileDefault}); writer != &out {
		t.Errorf("a shape that changes nothing wraps the file in %T", writer)
	}
}

func TestShapedRowsRefuseWhatTheyCannotShape(t *testing.T) {
	var row bytes.Buffer
	if err := NewWriter(&row).Write(NewRow(sampleCharge())); err != nil {
		t.Fatal(err)
	}
	line := row.String()
	strict := Shape{Profile: ProfileStrict}
	edit := func(old, new string) string {
		edited := strings.Replace(line, old, new, 1)
		if edited == line {
			t.Fatalf("%q is not in the row", old)
		}
		return edited
	}
	for name, tc := range map[string]struct {
		shape Shape
		write string
		want  string
	}{
		"part of a row":         {strict, strings.TrimSuffix(line, "\n"), "ends inside a row"},
		"a tag the row holds":   {Shape{Tags: map[string]string{TagAgent: "codex"}}, line, "already holds the tag costroid/agent"},
		"a strict row again":    {strict, edit(`{"BilledCost"`, `{"x_CostroidMeasuredCost":"1","BilledCost"`), "already has x_CostroidMeasuredCost"},
		"no EffectiveCost":      {strict, edit(`"EffectiveCost":"5",`, ""), "no EffectiveCost"},
		"a line that is no row": {strict, "[]\n", "shape a row"},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			_, err := Shaped(&out, tc.shape).Write([]byte(tc.write))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %v, want one naming %q", err, tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("wrote %q", out.String())
			}
		})
	}
}

// The strict example is focus-row/v0.14/examples/request-rows-strict.jsonl of
// Costroid/costroid-schemas, copied. The digest is the file's there.
const schemasStrictDigest = "ea07bcf26edcea3bc6ba658f4caab163e8c071da2f7d7964f902b3ac8db1b7c1"

// TestStrictRowsMatchTheSchemasExample shapes the contract's default example
// rows in the strict profile. The result is the contract's strict example,
// byte for byte.
func TestStrictRowsMatchTheSchemasExample(t *testing.T) {
	want := readTestdata(t, "request-rows-strict.jsonl")
	if sum := sha256.Sum256(want); hex.EncodeToString(sum[:]) != schemasStrictDigest {
		t.Fatalf("testdata/request-rows-strict.jsonl is not the schemas' example: sha256 %x", sum)
	}
	var got bytes.Buffer
	if _, err := Shaped(&got, Shape{Profile: ProfileStrict}).Write(readTestdata(t, "request-rows.jsonl")); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Errorf("strict rows:\n%s\nwant:\n%s", got.Bytes(), want)
	}
}

// TestSplitStrictUndoesTheStrictProfile reads the charges in both profiles.
// Each strict row splits into the default row with EffectiveCost 0 and the
// default row's EffectiveCost as its figure, byte for byte. A default row
// comes back as it is, the same bytes, even with the strict column's name in a
// tag's value.
func TestSplitStrictUndoesTheStrictProfile(t *testing.T) {
	charges := profileCharges()
	defaults := bytes.Split(bytes.TrimSuffix(writeRows(t, Shape{}, charges), []byte{'\n'}), []byte{'\n'})
	stricts := bytes.Split(bytes.TrimSuffix(writeRows(t, Shape{Profile: ProfileStrict}, charges), []byte{'\n'}), []byte{'\n'})
	for i := range charges {
		row, measured, profile, err := SplitStrict(stricts[i])
		if err != nil || profile != ProfileStrict {
			t.Fatalf("row %d: %s, %v", i+1, profile, err)
		}
		plain, split := columnsOf(t, defaults[i]), columnsOf(t, row)
		if `"`+measured+`"` != string(plain[columnEffectiveCost]) || string(split[columnEffectiveCost]) != zeroCost {
			t.Errorf("row %d: figure %s and EffectiveCost %s, the default row's EffectiveCost %s", i+1, measured, split[columnEffectiveCost], plain[columnEffectiveCost])
		}
		split[columnEffectiveCost] = plain[columnEffectiveCost]
		if !maps.EqualFunc(plain, split, func(a, b json.RawMessage) bool { return bytes.Equal(a, b) }) {
			t.Errorf("row %d: split %s, default %s", i+1, row, defaults[i])
		}
	}
	tagged := writeRows(t, Shape{Tags: map[string]string{"costroid/team": "x_CostroidMeasuredCost"}}, charges[:1])
	row, measured, profile, err := SplitStrict(tagged)
	if err != nil || profile != ProfileDefault || measured != "" || !bytes.Equal(row, tagged) {
		t.Errorf("a default row split as %s, figure %q, %v", profile, measured, err)
	}
}
