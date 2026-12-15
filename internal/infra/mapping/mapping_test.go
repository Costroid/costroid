package mapping

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/plan"
)

const testSchema = `{"provider": "registry.terraform.io/example/cloud", "version": "1.0.0", "types": {"example_disk": {"schema_version": 0, "paths": {
"size": "number", "kind": "string", "iops": "number", "tags": "map", "block": "list", "block[].size": "number", "zone": "string"}}}}`

// testMapping is a mapping of example_disk whose one component takes the
// fields given, each a YAML line under the component.
func testMapping(fields ...string) string {
	return `schema: costroid.mapping/v1
provider: example/cloud
type: example_disk
provider_version: 1.0.0
schema_version: 0
sources:
  - url: https://example.com/disk
    retrieved: 2026-12-15
    for: the test
    quote: "a disk"
usage:
  hours:
    kind: number
    unit: hours
    description: Hours a month.
  system:
    kind: text
    values: [Linux, Windows]
    description: The operating system.
components:
  - name: disk
    service: ExampleDisk
    class: ondemand
    category: Storage
    unit: GB-Months
` + "    " + strings.Join(fields, "\n    ") + "\n"
}

func load(t *testing.T, text string) (*Set, error) {
	t.Helper()
	return Load(fstest.MapFS{
		"example/schema.json":       {Data: []byte(testSchema)},
		"example/example_disk.yaml": {Data: []byte(text)},
	})
}

func mustLoad(t *testing.T, fields ...string) *Mapping {
	t.Helper()
	set, err := load(t, testMapping(fields...))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	return m
}

// object is the after side of a plan of one example_disk, from its JSON and
// its after_unknown JSON.
func object(t *testing.T, after, unknown string) plan.Object {
	t.Helper()
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "resource_changes": [{"address": "example_disk.a", "mode": "managed", "type": "example_disk",
"provider_name": "registry.terraform.io/example/cloud", "change": {"actions": ["create"], "after": ` + after + `, "after_unknown": ` + unknown + `}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	return p.Resources[0].After
}

func evaluate(t *testing.T, m *Mapping, after, unknown string, usage map[string]Value) Part {
	t.Helper()
	parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, after, unknown), MonthHours: 744,
		Usage: func(key string) (Value, bool) { v, ok := usage[key]; return v, ok }})
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 1 {
		t.Fatalf("%d parts", len(parts))
	}
	return parts[0]
}

func TestAMappingWithATypeErrorOrAnUnknownNameIsRefusedAtLoad(t *testing.T) {
	where := `where: {Kind: '"x"'}`
	for _, tc := range []struct {
		fields []string
		want   string
	}{
		{[]string{where, `quantity: '"ten"'`}, `is a string`},
		{[]string{where, `quantity: 1 + "x"`}, `no matching overload`},
		{[]string{`where: {Kind: "1"}`, `quantity: "1"`}, `is a int`},
		{[]string{where, `when: '"yes"'`, `quantity: "1"`}, `is a string`},
		{[]string{where, `quantity: attr("nope")`}, `the provider's schema defines no attribute nope`},
		{[]string{where, `quantity: attr("tags")`}, `tags is a map: read one of its attributes`},
		{[]string{where, `quantity: attr("si" + "ze")`}, `attr takes a literal as its first argument`},
		{[]string{where, `quantity: usage("nope")`}, `the file declares no usage key nope`},
		{[]string{where, `quantity: undeclared_function(1)`}, `undeclared reference`},
		{[]string{where, `quantity: 1.5`}, `is a double`},
		{[]string{where, `quantity: "1"`, `times: "-2"`}, `is not a decimal above 0`},
	} {
		_, err := load(t, testMapping(tc.fields...))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: %v, want %q", tc.fields, err, tc.want)
		}
	}
	if _, err := load(t, testMapping(where, `quantity: attr("block[0].size") + usage("hours", 1)`)); err != nil {
		t.Errorf("a mapping that holds: %v", err)
	}
}

func TestAMappingThatOutrunsItsCostIsNotPricedAndTheRestIs(t *testing.T) {
	var list []string
	for n := range 200 {
		list = append(list, decimal.FromInt(int64(n)).String())
	}
	numbers := "[" + strings.Join(list, ", ") + "]"
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: '`+numbers+`.map(x, `+numbers+`.map(y, x * y)).size()'`)
	part := evaluate(t, m, `{"size": 1}`, `{}`, nil)
	if part.Quality != Unsupported || !strings.Contains(part.Unsupported, "could not evaluate it") || !strings.Contains(part.Unsupported, "cost") {
		t.Errorf("an expression past the cost limit gave %+v", part)
	}
	cheap := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: '`+numbers+`.size()'`)
	if part := evaluate(t, cheap, `{}`, `{}`, nil); part.Quality != Complete || part.Quantity.String() != "200" {
		t.Errorf("a cheap expression gave %+v", part)
	}
}

// TestOnlyAttrAndUsageLowerAQuality holds the quality to the two helpers: a
// literal, arithmetic, month_hours and a known attribute leave it complete;
// an unknown attribute with a default makes it defaulted_attribute, a usage
// value assumed_usage, and the worse of the two wins.
func TestOnlyAttrAndUsageLowerAQuality(t *testing.T) {
	hours := decimal.FromInt(100)
	for _, tc := range []struct {
		quantity, after, unknown string
		usage                    map[string]Value
		want                     Quality
		reasons                  []string
	}{
		{`2 * 3 + month_hours()`, `{}`, `{}`, nil, Complete, nil},
		{`attr("size") * 2`, `{"size": 10}`, `{}`, nil, Complete, nil},
		{`attr("size", 8)`, `{}`, `{"size": true}`, nil, DefaultedAttribute, []string{"size defaulted to 8"}},
		{`attr("size", 8)`, `{"size": 20}`, `{}`, nil, Complete, nil},
		{`usage("hours")`, `{}`, `{}`, map[string]Value{"hours": {Number: &hours, From: "example_disk"}}, AssumedUsage, []string{"hours is 100, from the usage file's example_disk"}},
		{`usage("hours", 744)`, `{}`, `{}`, nil, AssumedUsage, []string{"hours defaulted to 744"}},
		{`attr("size", 8) + usage("hours", 1)`, `{}`, `{"size": true}`, nil, DefaultedAttribute, []string{"size defaulted to 8", "hours defaulted to 1"}},
	} {
		m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: `+tc.quantity)
		part := evaluate(t, m, tc.after, tc.unknown, tc.usage)
		if part.Quality != tc.want || strings.Join(part.Reasons, "|") != strings.Join(tc.reasons, "|") {
			t.Errorf("%s on %s: %s %q, want %s %q", tc.quantity, tc.after, part.Quality, part.Reasons, tc.want, tc.reasons)
		}
	}
}

func TestAPartThatDoesNotApplyLeavesNoTrace(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `when: attr("kind", "gp2") == "io1"`, `quantity: attr("iops")`)
	parts, err := m.Evaluate(Input{After: object(t, `{}`, `{"kind": true}`), MonthHours: 744, Usage: func(string) (Value, bool) { return Value{}, false }})
	if err != nil || len(parts) != 0 {
		t.Errorf("a part whose when reads false gave %+v, %v", parts, err)
	}
}

func TestAValueTheMappingCannotPriceIsNamed(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'usage("system", "Linux")'}`, `quantity: attr("size")`)
	for _, tc := range []struct {
		after, unknown string
		usage          map[string]Value
		want           string
	}{
		{`{}`, `{"size": true}`, nil, "size is not known until apply, and the mapping gives no default"},
		{`{"size": 1}`, `{}`, map[string]Value{"system": {Text: "BeOS", From: "example_disk"}}, `the usage file's example_disk states system "BeOS", which is not one of Linux, Windows`},
		{`{"size": -1}`, `{}`, nil, "negative"},
	} {
		part := evaluate(t, m, tc.after, tc.unknown, tc.usage)
		if part.Quality != Unsupported || !strings.Contains(part.Unsupported, tc.want) {
			t.Errorf("%s: %+v, want %q", tc.after, part, tc.want)
		}
	}
	notSet := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: usage("hours")`)
	if part := evaluate(t, notSet, `{}`, `{}`, nil); part.NotSet != "hours" || part.Quality != Complete {
		t.Errorf("a usage key no one gave: %+v", part)
	}
}

func TestAQuantityIsExactAndCountsWholeUnits(t *testing.T) {
	half, whole := decimal.MustParse("2.5"), decimal.MustParse("3.0")
	alone := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: usage("hours")`)
	if part := evaluate(t, alone, `{}`, `{}`, map[string]Value{"hours": {Number: &half, From: "example_disk"}}); part.Quantity.String() != "2.5" {
		t.Errorf("a usage number on its own: %+v", part)
	}
	inSum := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: usage("hours") * 2`)
	if part := evaluate(t, inSum, `{}`, `{}`, map[string]Value{"hours": {Number: &whole, From: "example_disk"}}); part.Quantity.String() != "6" {
		t.Errorf("a whole usage number in a sum: %+v", part)
	}
	if part := evaluate(t, inSum, `{}`, `{}`, map[string]Value{"hours": {Number: &half, From: "example_disk"}}); !strings.Contains(part.Unsupported, "states hours as 2.5, and the mapping counts it in whole hours") {
		t.Errorf("a usage number with a fraction in a sum: %+v", part)
	}
	size := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: attr("size")`, `times: "0.0009765625"`)
	if part := evaluate(t, size, `{"size": 150}`, `{}`, nil); part.Quantity.String() != "0.146484375" {
		t.Errorf("150 times 1/1,024: %+v", part)
	}
	if part := evaluate(t, size, `{"size": 10.5}`, `{}`, nil); !strings.Contains(part.Unsupported, "the plan's number 10.5 is not a whole number") {
		t.Errorf("a plan number with a fraction: %+v", part)
	}
	if part := evaluate(t, size, `{"size": 1e3}`, `{}`, nil); part.Quantity.String() != "0.9765625" {
		t.Errorf("a whole plan number in an exponent: %+v", part)
	}
}
