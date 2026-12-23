package mapping

import (
	"strings"
	"testing"
	"time"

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
		{remedy("old_disk", "Old disk", "[disk]", `""`, good), "names a setting and its value together, or neither"},
		{remedy("old_disk", "Old disk", "[disk]", "kind", ""), "names a setting and its value together, or neither"},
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

func TestABillIDRuleThatIsOffSaysWhyAndAnswersNothing(t *testing.T) {
	set, err := load(t, remedied("bill_id: {value: 'attr(\"kind\")', off: No bill with a disk has been read.}\n"))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	if id, why, err := m.BillIDOf(Input{After: object(t, `{"kind": "ssd"}`, `{}`)}); err != nil || id != "" || why != "No bill with a disk has been read." {
		t.Errorf("%q, %q, %v", id, why, err)
	}
}

// TestARemedyOfAnotherResourcesSettingHasNoValue: the version of a cluster's
// instance is the cluster's, so the mapping names the waste alone.
func TestARemedyOfAnotherResourcesSettingHasNoValue(t *testing.T) {
	set, err := load(t, remedied("remedies:\n  old_disk: {pattern: Old disk, parts: [disk]}\n"))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	answer, why, err := m.RemedyValue("old_disk", Input{})
	if err != nil || answer.Value != "" || why != "no setting of the resource itself ends the cost" {
		t.Errorf("%+v, %q, %v", answer, why, err)
	}
}
