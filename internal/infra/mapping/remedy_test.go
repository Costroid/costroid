package mapping

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
)

const supportTable = `tables:
  ends:
    description: The moment each version's support ends.
    values:
      ssd 9: "2026-03-01T00:00:00Z"
      ssd 10: "2027-03-01T00:00:00Z"
      ssd 11: "2028-03-01T00:00:00Z"
      hdd 4: "2026-12-20T00:00:00Z"
  words:
    description: No moments.
    values: {a: b}
`

// remedied is a mapping of example_disk with the lines given after its
// component.
func remedied(lines string) string {
	return testMapping(`where: {Kind: '"x"'}`, `quantity: "1"`) + supportTable + lines
}

func TestARemedyThatNamesNoPartSettingOrTableIsRefusedAtLoad(t *testing.T) {
	remedy := func(name, pattern, parts, setting, value string) string {
		return "remedies:\n  " + name + ": {pattern: " + pattern + ", parts: " + parts + ", setting: " + setting + ", value: '" + value + "'}\n"
	}
	good := `first_lasting("ends", attr("kind") + " ", 12)`
	for _, tc := range []struct{ lines, want string }{
		{remedy("Old Disk", "Old disk", "[disk]", "kind", good), "needs a name in lower-case words joined by _"},
		{remedy("old_disk", `"Old | disk"`, "[disk]", "kind", good), "the pattern it remedies"},
		{remedy("old_disk", "Old disk", "[]", "kind", good), "the parts that are its cost"},
		{remedy("old_disk", "Old disk", "[tape]", "kind", good), `ends the part "tape", and no component has that name`},
		{remedy("old_disk", "Old disk", "[disk]", "size", good), `changes "size", which is no top-level text attribute of example_disk`},
		{remedy("old_disk", "Old disk", "[disk]", `"block[].subnet"`, good), "no top-level text attribute"},
		{remedy("old_disk", "Old disk", "[disk]", "kind", "1"), "is a int, and it must be a string"},
		{remedy("old_disk", "Old disk", "[disk]", "kind", `first_lasting("none", "", 12)`), "the file states no table none"},
		{remedy("old_disk", "Old disk", "[disk]", "kind", `first_lasting("words", "", 12)`), "a of the table words is no moment"},
		{"bill_id: {value: 'attr(\"size\")'}\n", "bill_id: "},
	} {
		if _, err := load(t, remedied(tc.lines)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.lines, err, tc.want)
		}
	}
}

// TestFirstLastingAnswersTheFirstKeyThatLastsTheMonths: of one prefix's keys,
// in the order of their moments and not of their names, counted from the day
// and not the hour; the longest when none lasts so long; and none at the last
// moment itself.
func TestFirstLastingAnswersTheFirstKeyThatLastsTheMonths(t *testing.T) {
	set, err := load(t, remedied(`remedies:
  old_disk: {pattern: Old disk, parts: [disk], setting: kind, value: 'first_lasting("ends", attr("kind") + " ", 12)'}
`))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	for _, tc := range []struct{ kind, at, want, until, why string }{
		{"ssd", "2025-03-01T23:59:59Z", "9", "2026-03-01", ""},
		{"ssd", "2025-03-02T00:00:00Z", "10", "2027-03-01", ""},
		{"ssd", "2027-03-01T23:59:59Z", "11", "2028-03-01", ""},
		{"ssd", "2027-03-02T00:00:00Z", "11", "2028-03-01", ""},
		{"ssd", "2028-02-29T23:59:59Z", "11", "2028-03-01", ""},
		{"ssd", "2028-03-01T00:00:00Z", "", "0001-01-01", "no value of kind ends the cost"},
		{"tape", "2026-02-28T23:59:59Z", "", "0001-01-01", "no value of kind ends the cost"},
	} {
		at, err := time.Parse(time.RFC3339, tc.at)
		if err != nil {
			t.Fatal(err)
		}
		answer, why, err := m.RemedyValue("old_disk", Input{After: object(t, `{"kind": "`+tc.kind+`"}`, `{}`), At: at})
		if err != nil || answer.Value != tc.want || answer.Until.Format("2006-01-02") != tc.until || why != tc.why {
			t.Errorf("%s at %s: %+v, %q, %v", tc.kind, tc.at, answer, why, err)
		}
	}
	if _, why, err := m.RemedyValue("old_disk", Input{After: object(t, `{}`, `{"kind": true}`)}); err != nil || why != "kind is not known until apply, and the mapping gives no default" {
		t.Errorf("%q, %v", why, err)
	}
	if _, _, err := m.RemedyValue("none", Input{}); err == nil {
		t.Error("a remedy the mapping does not name was evaluated")
	}
}

// databaseBefore is the before side of an aws_db_instance with the ARN given.
func databaseBefore(t *testing.T, before, sensitive string) plan.Object {
	t.Helper()
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "resource_changes": [{"address": "aws_db_instance.a", "mode": "managed", "type": "aws_db_instance",
"provider_name": "registry.terraform.io/hashicorp/aws", "change": {"actions": ["update"], "before": ` + before + `, "before_sensitive": ` + sensitive + `, "after": {}, "after_unknown": {}}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	return p.Resources[0].Before
}

// TestTheBillIDOfAnRDSInstanceIsOffUntilARealExportConfirmsIt: AWS documents
// that a bill names a resource, and not in which form an RDS instance's
// FOCUS row does. The rule stays off, and says so, until a row of a real
// export is a golden here. With the reason taken out, it answers the ARN the
// plan states before the change, and nothing for one it does not state.
func TestTheBillIDOfAnRDSInstanceIsOffUntilARealExportConfirmsIt(t *testing.T) {
	const arn = "arn:aws:rds:eu-central-1:111122223333:db:orders"
	stated := databaseBefore(t, `{"arn": "`+arn+`"}`, `{}`)
	set, err := Load(mappings.Files, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("hashicorp/aws", "aws_db_instance")
	id, why, err := m.BillIDOf(Input{After: stated})
	if err != nil || id != "" || why != "No row of a real AWS FOCUS export with an RDS instance has been read, so the ARN as its ResourceId is not confirmed." {
		t.Fatalf("%q, %q, %v", id, why, err)
	}
	other, _ := set.Lookup("hashicorp/aws", "aws_instance")
	if id, why, err := other.BillIDOf(Input{After: stated}); err != nil || id != "" || why != "no rule gives the id the bill writes for aws_instance" {
		t.Errorf("aws_instance: %q, %q, %v", id, why, err)
	}

	files := fstest.MapFS{}
	for _, name := range []string{"schema.json", "aws_db_instance.yaml"} {
		text, err := fs.ReadFile(mappings.Files, "aws/"+name)
		if err != nil {
			t.Fatal(err)
		}
		var kept []string
		for _, line := range strings.Split(string(text), "\n") {
			if !strings.HasPrefix(line, "  off: ") {
				kept = append(kept, line)
			}
		}
		files["aws/"+name] = &fstest.MapFile{Data: []byte(strings.Join(kept, "\n"))}
	}
	on, err := Load(files, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, _ = on.Lookup("hashicorp/aws", "aws_db_instance")
	for _, tc := range []struct {
		before  plan.Object
		id, why string
	}{
		{stated, arn, ""},
		{databaseBefore(t, `{"arn": null}`, `{}`), "", "arn is not set in the plan, and the mapping gives no default"},
		{databaseBefore(t, `{"arn": "`+arn+`"}`, `{"arn": true}`), "", "the plan marks a value it depends on sensitive"},
	} {
		if id, why, err := m.BillIDOf(Input{After: tc.before}); err != nil || id != tc.id || why != tc.why {
			t.Errorf("%q, %q, %v: want %q, %q", id, why, err, tc.id, tc.why)
		}
	}
}
