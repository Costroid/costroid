package mapping

import (
	"testing"

	"github.com/Costroid/costroid/internal/infra/plan"
)

// laterOf evaluates a disk whose pool, tier and block sizes the plan gives as
// after and unknown say, and answers its one part, or a part with no name when
// the disk has none. The configuration gives each attribute in refers a value
// of another resource.
func laterOf(t *testing.T, m *Mapping, after, unknown string, refers map[string]bool, pooled plan.Object) Part {
	t.Helper()
	parts, err := m.Evaluate(laterInput(t, after, unknown, refers, pooled))
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) == 0 {
		return Part{}
	}
	if len(parts) > 1 {
		t.Fatalf("%d parts", len(parts))
	}
	return parts[0]
}

func laterInput(t *testing.T, after, unknown string, refers map[string]bool, pooled plan.Object) Input {
	t.Helper()
	return Input{
		Address: "example_disk.a", Type: "example_disk", After: object(t, after, unknown), MonthHours: 744,
		Usage:      func(string) (Value, bool) { return Value{}, false },
		Refers:     func(path string) bool { return refers[path] },
		RefRefers:  func(path, resourceType, attribute string) bool { return refers[path+"."+attribute] },
		Referenced: func(string, string) (plan.Object, bool) { return pooled, true },
	}
}

// TestAConditionThatWaitsForTheApplyNamesItsPart: a part whose condition fails
// only for want of a value that the apply tells has a line that names the
// value. One the condition leaves out whatever the value is has none, and
// neither has one whose value the provider fills in.
func TestAConditionThatWaitsForTheApplyNamesItsPart(t *testing.T) {
	size, pooled := map[string]bool{"size": true}, map[string]bool{"pool.tier": true}
	for _, tc := range []struct {
		when, after, unknown string
		refers               map[string]bool
		want                 string
	}{
		{`attr("size", 0) > 5`, `{}`, `{"size": true}`, size, "size decides, and is not known until apply"},
		{`attr("size", 0) > 5`, `{}`, `{"size": true}`, nil, ""},
		{`attr("size", 0) > 5`, `{"size": 3}`, `{}`, size, ""},
		{`attr("size", 0) > 5`, `{}`, `{}`, size, ""},
		{`known("size") && attr("size") > 5`, `{}`, `{"size": true}`, size, "size decides, and is not known until apply"},
		{`known("size") && attr("size") > 5`, `{}`, `{"size": true}`, nil, ""},
		{`attr("size", 0) > 5 && attr("pool", "") == "a"`, `{"pool": "b"}`, `{"size": true}`, size, ""},
		{`attr("pool", "") == "a" && attr("size", 0) > 5`, `{"pool": "b"}`, `{"size": true}`, size, ""},
		{`attr("size", 0) > 5 && attr("pool", "") == "a"`, `{"pool": "a"}`, `{"size": true}`, size, "size decides, and is not known until apply"},
		{`attr("size", 0) > 5 || attr("pool", "") == "a"`, `{}`, `{"size": true, "pool": true}`, map[string]bool{"size": true, "pool": true}, "size and pool decide, and are not known until apply"},
		{`ref_attr("pool", "example_pool", "tier", "slow") == "fast"`, `{}`, `{}`, pooled, "tier of the example_pool that pool refers to decides, and is not known until apply"},
		{`ref_attr("pool", "example_pool", "tier", "slow") == "fast"`, `{}`, `{}`, nil, ""},
		{`ref_state("pool", "example_pool", "tier") == "known"`, `{}`, `{}`, pooled, "tier of the example_pool that pool refers to decides, and is not known until apply"},
		{`ref_state("pool", "example_pool", "tier") == "known"`, `{}`, `{}`, nil, ""},
	} {
		m := mustLoad(t, `when: '`+tc.when+`'`, `where: {Kind: '"x"'}`, `quantity: "1"`)
		part := laterOf(t, m, tc.after, tc.unknown, tc.refers, pool(t, `{}`, `{"tier": true}`))
		if part.Unsupported != tc.want || part.Undecided != (tc.want != "") || (part.Component != "") != (tc.want != "") {
			t.Errorf("%s with %s and %s: %+v, want %q", tc.when, tc.after, tc.unknown, part, tc.want)
		}
	}
	m := mustLoad(t, `each: {name: disk, blocks: 'attr("block", []).size()'}`, `where: {Kind: '"x"'}`, `quantity: 'attr("block[each].size")'`)
	if part := laterOf(t, m, `{}`, `{"block": true}`, map[string]bool{"block": true}, plan.Object{}); part.Component != "disk" || part.Unsupported != "block decides, and is not known until apply" {
		t.Errorf("a count read from a default: %+v", part)
	}
	if part := laterOf(t, m, `{}`, `{"block": true}`, nil, plan.Object{}); part.Component != "" {
		t.Errorf("blocks the provider fills in: %+v", part)
	}
}

// TestAPartNotPricedThatWaitsForTheApplyIsNamed: so has a part the mapping
// names and does not price. A note and a part another resource prices cost
// this one nothing, and known() in such a condition answers for itself.
func TestAPartNotPricedThatWaitsForTheApplyIsNamed(t *testing.T) {
	text := testMapping(`where: {Kind: '"x"'}`, `quantity: "1"`) + `not_priced:
  - name: spare
    when: 'attr("size", 0) > 5'
    reason: A spare is not priced.
  - name: discount
    note: true
    when: 'attr("size", 0) > 5'
    reason: A discount.
  - name: network
    elsewhere: true
    when: 'attr("size", 0) > 5'
    reason: The network pays.
  - name: odd size
    when: 'known("size") && attr("size") > 5'
    reason: The size is odd.
`
	set, err := load(t, text)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	for unknown, want := range map[string]Unpriced{
		`{"size": true}`: {Name: "spare", Reason: "size decides, and is not known until apply", Undecided: true},
		`{}`:             {},
	} {
		unpriced, err := m.Unpriced(laterInput(t, `{}`, unknown, map[string]bool{"size": true}, plan.Object{}))
		if err != nil {
			t.Fatal(err)
		}
		if want == (Unpriced{}) && len(unpriced) != 0 || want != (Unpriced{}) && (len(unpriced) != 1 || unpriced[0] != want) {
			t.Errorf("%s: %+v, want %+v", unknown, unpriced, want)
		}
	}
}
