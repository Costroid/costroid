package mapping

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/plan"
)

const testSchema = `{"provider": "registry.terraform.io/example/cloud", "version": "1.0.0", "types": {"example_disk": {"schema_version": 0, "paths": {
"size": "number", "kind": "string", "iops": "number", "tags": "map", "block": "list", "block[].size": "number", "block[].subnet": "string", "block[].limits": "map", "zone": "string", "pool": "string"}},
"example_pool": {"schema_version": 0, "paths": {"tier": "string", "width": "number", "size": "number", "subnets": "list", "network": "string",
"fast": "bool", "zones": "list", "mode": "list", "mode[].kind": "string", "disks": "list"}},
"example_network": {"schema_version": 0, "paths": {"subnets": "list"}}}}`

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
	}, nil)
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
		{[]string{where, `quantity: "1"`, `per: "0"`}, `per: "0" is not a decimal above 0`},
		{[]string{where, `quantity: "1"`, `tier_minimum: "-1"`}, `is not a decimal of 0 or above`},
		{[]string{where, `quantity: "1"`, `tier_minimum: "3e3"`}, `is not a decimal of 0 or above`},
		{[]string{where, `quantity: "1"`, `tiers: [{from: "10", name: more}]`}, `tier_minimum says where the component's own tier starts`},
		{[]string{where, `quantity: "1"`, `tier_minimum: "10"`, `tiers: [{from: "10", name: more}]`}, `"10" is not a decimal above the tier before it`},
		{[]string{where, `quantity: "1"`, `tier_minimum: "0"`, `tiers_alone: true`}, `the component has no tiers`},
		{[]string{where, `quantity: "1"`, `tier_minimum: "0"`, `tiers: [{from: "0", name: more}]`}, `"0" is not a decimal above the tier before it`},
		{[]string{where, `quantity: "1"`, `tier_minimum: "0"`, `tiers: [{from: "10", name: more}, {from: "10", name: most}]`}, `"10" is not a decimal above the tier before it`},
		{[]string{where, `quantity: "1"`, `tier_minimum: "0"`, `tiers: [{from: "10", name: More}]`}, `"More" is not a name of its own`},
		{[]string{where, `quantity: "1"`, `tier_minimum: "0"`, `tiers: [{from: "10", name: more}, {from: "20", name: more}]`}, `"more" is not a name of its own`},
		{[]string{where, `quantity: attr("kind")`}, `is a string, and it must be a int`},
		{[]string{`where: {Kind: 'attr("size")'}`, `quantity: "1"`}, `is a int, and it must be a string`},
		{[]string{where, `when: attr("size")`, `quantity: "1"`}, `is a int, and it must be a bool`},
		{[]string{where, `quantity: usage("system")`}, `is a string, and it must be a int`},
		{[]string{where, `quantity: "1"`, `when: attr("kind") == 1`}, `no matching overload`},
		{[]string{`where: {Kind: 'location("size")'}`, `quantity: "1"`}, `location reads a zone, a text attribute, and the schema states size as "number"`},
	} {
		_, err := load(t, testMapping(tc.fields...))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: %v, want %q", tc.fields, err, tc.want)
		}
	}
	for _, holds := range [][]string{
		{where, `quantity: attr("block[0].size") + usage("hours", 1)`},
		{`where: {Kind: 'location("zone") + region() + usage("system", "Linux")'}`, `when: attr("block", []).size() > 0`, `quantity: attr("size")`},
	} {
		if _, err := load(t, testMapping(holds...)); err != nil {
			t.Errorf("a mapping that holds, %v: %v", holds, err)
		}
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

// TestAQuantityMultipliesByAFraction reads a usage number with a fraction
// where the quantity only multiplies by it, and refuses it wherever a whole
// number would give another answer.
func TestAQuantityMultipliesByAFraction(t *testing.T) {
	both := []string{`both: 'usage("hours") * 3'`}
	stated := map[string]Value{}
	for key, number := range map[string]string{"hours": "2.5", "gb": "0.1"} {
		value := decimal.MustParse(number)
		stated[key] = Value{Number: &value, From: "example_disk"}
	}
	for _, tc := range []struct {
		let            []string
		quantity, want string
	}{
		{nil, `usage("hours") * 2`, "5"},
		{nil, `month_hours() * (usage("hours") * 2)`, "3720"},
		{nil, `usage("hours") * usage("gb") * 7`, "1.75"},
		{nil, `usage("hours", 4) * 2`, "5"},
		{nil, `usage("hours", decimal(2, 3), "two thirds") * 2`, "5"},
		{nil, `usage_stated("hours") ? usage("hours") * 2 : 9`, "5"},
		{nil, `2 * (usage_stated("gb") ? usage("hours") : 3 * usage("hours"))`, "5"},
		{nil, `2 * (usage_stated("gb") ? 4 : usage("hours"))`, "8"},
		{both, `both * 2`, "15"},
		{nil, `usage("hours") * usage("hours")`, ""},
		{both, `both * usage("hours")`, ""},
		{nil, `usage("hours") * (usage("hours") > 2 ? 5 : 1)`, ""},
		{[]string{`many: 'usage("hours") > 2 ? 5 : 1'`}, `usage("hours") * many`, ""},
		{nil, `usage("hours") * 2 + 1`, ""},
		{nil, `usage("hours") * 2 / 4`, ""},
		{nil, `math.greatest(usage("hours"), 1) * 2`, ""},
		{nil, `cel.bind(h, usage("hours"), h * h)`, ""},
	} {
		text := testMapping(`where: {Kind: '"x"'}`, `quantity: '`+tc.quantity+`'`)
		if tc.let != nil {
			text = letMapping(tc.let, `where: {Kind: '"x"'}`, `quantity: '`+tc.quantity+`'`)
		}
		set, err := load(t, strings.Replace(text, "usage:\n", "usage:\n  gb:\n    kind: number\n    unit: GB\n    description: GB a month.\n", 1))
		if err != nil {
			t.Fatalf("%s: %v", tc.quantity, err)
		}
		m, _ := set.Lookup("example/cloud", "example_disk")
		part := evaluate(t, m, `{}`, `{}`, stated)
		if tc.want == "" {
			if !strings.Contains(part.Unsupported, "states hours as 2.5, and the mapping counts it in whole hours") {
				t.Errorf("%s: %s, %q", tc.quantity, part.Quantity, part.Unsupported)
			}
		} else if part.Unsupported != "" || part.Quantity.Cmp(decimal.MustParse(tc.want)) != 0 {
			t.Errorf("%s: %s, %q; want %s", tc.quantity, part.Quantity, part.Unsupported, tc.want)
		}
	}
}

func TestAQuantityIsExactAndCountsWholeUnits(t *testing.T) {
	half, whole := decimal.MustParse("2.5"), decimal.MustParse("3.0")
	alone := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: usage("hours")`)
	if part := evaluate(t, alone, `{}`, `{}`, map[string]Value{"hours": {Number: &half, From: "example_disk"}}); part.Quantity.String() != "2.5" {
		t.Errorf("a usage number on its own: %+v", part)
	}
	inSum := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: usage("hours") + 3`)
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

// TestPerKeepsTheFractionOfAQuotient divides a month's sum by what a price is
// stated for, and rounds the quotient to six digits and no further.
func TestPerKeepsTheFractionOfAQuotient(t *testing.T) {
	where := `where: {Kind: '"x"'}`
	minutes := mustLoad(t, where, `quantity: attr("size") * 7`, `per: "60"`)
	for size, want := range map[string]string{"103": "12.016667", "60": "7", "0": "0"} {
		part := evaluate(t, minutes, `{"size": `+size+`}`, `{}`, nil)
		if part.Quantity.String() != want || !part.Divided {
			t.Errorf("%s minutes at 7 units: %+v, want %s hours", size, part, want)
		}
	}
	both := mustLoad(t, where, `quantity: attr("size")`, `times: "0.5"`, `per: "4"`)
	if part := evaluate(t, both, `{"size": 3}`, `{}`, nil); part.Quantity.String() != "0.375" {
		t.Errorf("3 times 0.5 per 4: %+v", part)
	}
	half := decimal.MustParse("2.5")
	alone := mustLoad(t, where, `quantity: usage("hours")`, `per: "8"`)
	if part := evaluate(t, alone, `{}`, `{}`, map[string]Value{"hours": {Number: &half, From: "example_disk"}}); part.Quantity.String() != "0.3125" {
		t.Errorf("2.5 per 8: %+v", part)
	}
	plain := mustLoad(t, where, `quantity: attr("size")`)
	if part := evaluate(t, plain, `{"size": 3}`, `{}`, nil); part.Divided {
		t.Errorf("a quantity no per divides: %+v", part)
	}
}

// TestLocationReadsTheZoneThroughAttr prices a zone the plan knows where it
// is, its Local Zone or its region, and a zone the plan does not know in the
// region. The unknown zone lowers the quality, through attr, only when the
// prices hold a Local Zone of the region.
func TestLocationReadsTheZoneThroughAttr(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'location("zone")'}`, `quantity: "1"`)
	for _, tc := range []struct {
		after, unknown string
		localZones     bool
		want           string
		quality        Quality
		reasons        string
	}{
		{`{"zone": "eu-central-1-ist-1a"}`, `{}`, true, "eu-central-1-ist-1", Complete, ""},
		{`{"zone": "eu-central-1-ist-1a"}`, `{}`, false, "eu-central-1-ist-1", Complete, ""},
		{`{"zone": "eu-central-1b"}`, `{}`, true, "eu-central-1", Complete, ""},
		{`{"zone": "us-east-1-bos-1a"}`, `{}`, true, "eu-central-1", Complete, ""},
		{`{}`, `{"zone": true}`, true, "eu-central-1", DefaultedAttribute, "zone defaulted to eu-central-1"},
		{`{}`, `{"zone": true}`, false, "eu-central-1", Complete, ""},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, tc.after, tc.unknown), MonthHours: 744, Region: "eu-central-1",
			HasLocalZone: func(region string) bool { return tc.localZones && region == "eu-central-1" },
			Usage:        func(string) (Value, bool) { return Value{}, false }})
		if err != nil || len(parts) != 1 {
			t.Fatalf("%s: %v %+v", tc.after, err, parts)
		}
		part := parts[0]
		if part.Where["Kind"] != tc.want || part.Quality != tc.quality || strings.Join(part.Reasons, "|") != tc.reasons {
			t.Errorf("%s, Local Zones %v: %q %s %q, want %q %s %q", tc.after, tc.localZones, part.Where["Kind"], part.Quality, part.Reasons, tc.want, tc.quality, tc.reasons)
		}
	}
}

// TestANotPricedPartIsNamedWhenItsWhenHolds names a not_priced entry without
// a when always, and one with a when only when it holds. A when that reads a
// value the plan does not know until apply, with no default, names the entry
// as well, so nothing that may be billed goes unnamed; with a default, the
// default stands in.
func TestANotPricedPartIsNamedWhenItsWhenHolds(t *testing.T) {
	text := strings.Replace(testMapping(`where: {Kind: '"x"'}`, `quantity: "1"`), "components:\n", `not_priced:
  - name: transfer
    reason: Data transfer is not priced.
  - name: blocks
    when: attr("block").size() > 0
    reason: Blocks are not priced.
  - name: fast
    when: attr("kind", "slow") == "fast"
    reason: Fast disks carry a fee.
components:
`, 1)
	set, err := load(t, text)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	for _, tc := range []struct {
		after, unknown, want string
	}{
		{`{"block": [], "kind": "slow"}`, `{}`, "transfer"},
		{`{"block": [{"size": 1}], "kind": "fast"}`, `{}`, "transfer|blocks|fast"},
		{`{"kind": "slow"}`, `{"block": true}`, "transfer|blocks"},
		{`{"block": []}`, `{"kind": true}`, "transfer"},
	} {
		unpriced, err := m.Unpriced(Input{After: object(t, tc.after, tc.unknown), MonthHours: 744, Usage: func(string) (Value, bool) { return Value{}, false }})
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, u := range unpriced {
			names = append(names, u.Name)
		}
		if strings.Join(names, "|") != tc.want {
			t.Errorf("%s unknown %s: %v, want %s", tc.after, tc.unknown, names, tc.want)
		}
	}
	for _, refused := range []string{
		"not_priced:\n  - name: a\n    reason: A.\n  - name: a\n    reason: B.\ncomponents:\n",
		"not_priced:\n  - name: a\ncomponents:\n",
		"not_priced:\n  - name: a\n    when: attr(\"size\")\n    reason: A.\ncomponents:\n",
		"not_priced:\n  - name: a\n    reason: A.\n    instead_of: [no such component]\ncomponents:\n",
		"not_priced:\n  - name: a\n    reason: A.\n    note: true\n    instead_of: [hours]\ncomponents:\n",
	} {
		if _, err := load(t, strings.Replace(testMapping(`where: {Kind: '"x"'}`, `quantity: "1"`), "components:\n", refused, 1)); err == nil {
			t.Errorf("a mapping with\n%s\nloads", refused)
		}
	}
}

// TestLocationOfSubnetsReadsTheirZoneAsLocationDoes prices subnets in one
// Local Zone there, subnets in the region's zones in the region, and
// subnets the plan does not tell, or tells in both at once, in the region,
// at defaulted_attribute when the prices hold a Local Zone of the region.
func TestLocationOfSubnetsReadsTheirZoneAsLocationDoes(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'location_of_subnets("zone", "block[].subnet")'}`, `quantity: "1"`)
	for _, tc := range []struct {
		zones      []string
		known      bool
		localZones bool
		want       string
		quality    Quality
		reasons    string
	}{
		{[]string{"eu-central-1-ist-1a"}, true, true, "eu-central-1-ist-1", Complete, ""},
		{[]string{"eu-central-1-ist-1a", "eu-central-1-ist-1b"}, true, true, "eu-central-1-ist-1", Complete, ""},
		{[]string{"eu-central-1a", "eu-central-1b"}, true, true, "eu-central-1", Complete, ""},
		{[]string{"eu-central-1a", "eu-central-1-ist-1a"}, true, true, "eu-central-1", DefaultedAttribute, "the zone of the subnets defaulted to eu-central-1"},
		{nil, false, true, "eu-central-1", DefaultedAttribute, "the zone of the subnets defaulted to eu-central-1"},
		{nil, false, false, "eu-central-1", Complete, ""},
	} {
		var asked []string
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, Region: "eu-central-1",
			HasLocalZone: func(region string) bool { return tc.localZones && region == "eu-central-1" },
			Subnets: func(paths ...string) ([]string, bool) {
				asked = paths
				return tc.zones, tc.known
			},
			Usage: func(string) (Value, bool) { return Value{}, false }})
		if err != nil || len(parts) != 1 {
			t.Fatalf("%v: %v %+v", tc.zones, err, parts)
		}
		part := parts[0]
		if part.Where["Kind"] != tc.want || part.Quality != tc.quality || strings.Join(part.Reasons, "|") != tc.reasons {
			t.Errorf("%v: %q %s %q, want %q %s %q", tc.zones, part.Where["Kind"], part.Quality, part.Reasons, tc.want, tc.quality, tc.reasons)
		}
		if strings.Join(asked, " ") != "zone block[].subnet" {
			t.Errorf("the paths asked are %q", asked)
		}
	}
	for _, field := range []string{`location_of_subnets("nope")`, `location_of_subnets("size")`, `location_of_subnets("zo" + "ne")`} {
		if _, err := load(t, testMapping(`where: {Kind: '`+field+`'}`, `quantity: "1"`)); err == nil {
			t.Errorf("%s loads", field)
		}
	}
}

// TestATableAndAtReadAsTextsAndATimestamp holds table(name) to the map the
// file states and at() to the moment priced, and refuses a table the file
// does not state.
func TestATableAndAtReadAsTextsAndATimestamp(t *testing.T) {
	text := strings.Replace(testMapping(`where: {Kind: '"x"'}`, `when: 'attr("kind") in table("ends") && at() >= timestamp(table("ends")[attr("kind")])'`, `quantity: "1"`), "components:\n", `tables:
  ends:
    description: The day each kind ends.
    values:
      "old": "2026-12-01T00:00:00Z"
      "new": "2027-06-01T00:00:00Z"
components:
`, 1)
	set, err := load(t, text)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	at := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	for kind, want := range map[string]int{"old": 1, "new": 0, "unlisted": 0} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{"kind": "`+kind+`"}`, `{}`), MonthHours: 744, At: at,
			Usage: func(string) (Value, bool) { return Value{}, false }})
		if err != nil || len(parts) != want {
			t.Errorf("kind %s: %v, %d parts, want %d", kind, err, len(parts), want)
		}
	}
	for _, bad := range []string{
		strings.Replace(text, `table("ends")[attr`, `table("nope")[attr`, 1),
		strings.Replace(text, "description: The day each kind ends.\n", "", 1),
		strings.Replace(text, `"new": "2027-06-01T00:00:00Z"`, `"new": ""`, 1),
		strings.Replace(text, `at() >= timestamp`, `at() >= `, 1),
	} {
		if _, err := load(t, bad); err == nil {
			t.Errorf("loads:\n%s", bad)
		}
	}
}

// TestMonthHoursFromCountsTheHoursOfTheMonthFromAMoment counts the hours of
// December 2026 from moments at its edges and inside it: a moment at or
// before its start leaves all 744, one at or after its end none, and a
// partial hour counts whole.
func TestMonthHoursFromCountsTheHoursOfTheMonthFromAMoment(t *testing.T) {
	at := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	for from, want := range map[string]int{
		"2026-11-02T00:00:00Z": 744,
		"2026-12-01T00:00:00Z": 744,
		"2026-12-01T00:00:01Z": 744,
		"2026-12-01T01:00:00Z": 743,
		"2026-12-02T00:00:00Z": 720,
		"2026-12-31T23:30:00Z": 1,
		"2027-01-01T00:00:00Z": 0,
		"2027-03-27T00:00:00Z": 0,
	} {
		moment, _ := time.Parse(time.RFC3339, from)
		if got := MonthHoursFrom(at, moment); got != want {
			t.Errorf("from %s: %d, want %d", from, got, want)
		}
	}
}

// TestZonesOfSubnetsCountsTheDistinctZonesThePlanTells counts each zone of
// the subnets once, and answers 0 when the plan does not tell them, so a
// mapping falls back to its usage key.
func TestZonesOfSubnetsCountsTheDistinctZonesThePlanTells(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'zones_of_subnets("zone", "block[].subnet") > 0 ? zones_of_subnets("zone", "block[].subnet") : 7'`)
	for _, tc := range []struct {
		zones []string
		known bool
		want  string
	}{
		{[]string{"eu-central-1a"}, true, "1"},
		{[]string{"eu-central-1a", "eu-central-1b", "eu-central-1a"}, true, "2"},
		{[]string{"eu-central-1c", "eu-central-1a", "eu-central-1b"}, true, "3"},
		{nil, true, "7"},
		{[]string{"eu-central-1a"}, false, "7"},
	} {
		var asked []string
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, Region: "eu-central-1",
			Subnets: func(paths ...string) ([]string, bool) {
				asked = paths
				return tc.zones, tc.known
			},
			Usage: func(string) (Value, bool) { return Value{}, false }})
		if err != nil || len(parts) != 1 {
			t.Fatalf("%v: %v %+v", tc.zones, err, parts)
		}
		if got := parts[0].Quantity.String(); got != tc.want {
			t.Errorf("%v known %t: %s zones, want %s", tc.zones, tc.known, got, tc.want)
		}
		if strings.Join(asked, " ") != "zone block[].subnet" {
			t.Errorf("the paths asked are %q", asked)
		}
	}
	for _, field := range []string{`zones_of_subnets()`, `zones_of_subnets("size")`, `zones_of_subnets("zo" + "ne")`} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: '`+field+`'`)); err == nil {
			t.Errorf("%s loads", field)
		}
	}
}

// TestMonthDaysCountsTheDaysOfTheMonthPriced counts the days of a month of
// 28, 30 and 31 days, as a price stated a day is paid for each.
func TestMonthDaysCountsTheDaysOfTheMonthPriced(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: month_days()`)
	for hours, want := range map[int]string{672: "28", 720: "30", 744: "31"} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: hours})
		if err != nil {
			t.Fatal(err)
		}
		if got := parts[0].Quantity.String(); got != want || parts[0].Quality != Complete {
			t.Errorf("a month of %d hours: %s days at %s, want %s", hours, got, parts[0].Quality, want)
		}
	}
}

// TestAComponentsLocationTakesThePlaceOfTheMappings prices a part where its
// own location says, as Azure states a SQL database's licence under Global,
// and every other part where the mapping's location says.
func TestAComponentsLocationTakesThePlaceOfTheMappings(t *testing.T) {
	text := testMapping(`where: {Kind: '"x"'}`, `quantity: "1"`) + `  - name: licence
    service: ExampleDisk
    class: ondemand
    category: Storage
    unit: Hours
    location: '"Global"'
    where: {Kind: '"y"'}
    quantity: "1"
`
	set, err := load(t, text)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, Region: "westeurope"})
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 2 || parts[0].Location != "westeurope" || parts[1].Location != "Global" {
		t.Errorf("parts %+v", parts)
	}
	if _, err := load(t, strings.Replace(text, `location: '"Global"'`, `location: '1'`, 1)); err == nil || !strings.Contains(err.Error(), "location") {
		t.Errorf("a location that is not a text loaded: %v", err)
	}
}

// TestAUsageNumberDefaultsToADecimal takes a number that is no whole one as the
// default of a usage key, and refuses it where the quantity does more than
// multiply by it.
func TestAUsageNumberDefaultsToADecimal(t *testing.T) {
	for quantity, want := range map[string]string{
		`usage("hours", decimal(2, 3), "two thirds") * 744`:       "496.000248",
		`usage("hours", decimal(7, 2), "half of 7") * 2`:          "7",
		`usage("hours", decimal(6, 3), "a third of 6") * 3`:       "6",
		`usage("hours", decimal(7, 2), "half of 7") + 1`:          "",
		`usage("hours", decimal(attr("size", 1) - 2, 2), "less")`: "",
		`usage("hours", decimal(1, attr("size", 0)), "by none")`:  "",
	} {
		m := mustLoad(t, `where: {Kind: '"x"'}`, "quantity: '"+quantity+"'")
		part := evaluate(t, m, `{}`, `{}`, nil)
		switch {
		case want == "":
			if part.Unsupported == "" {
				t.Errorf("%s: %s", quantity, part.Quantity)
			}
		case part.Unsupported != "" || part.Quantity.String() != want || part.Quality != DefaultedAttribute:
			t.Errorf("%s: %s at %s, %q; want %s", quantity, part.Quantity, part.Quality, part.Unsupported, want)
		}
	}
}

// TestWhatOnlyAzuresOwnFormStatesIsNamedInTheFile refuses an attribute of
// in_body that the provider has too, one of no kind, and any of a provider
// other than Azure's.
func TestWhatOnlyAzuresOwnFormStatesIsNamedInTheFile(t *testing.T) {
	loaded := func(provider, inBody, quantity string) error {
		text := strings.Replace(testMapping(`where: {Kind: '"x"'}`, "quantity: '"+quantity+"'"), "components:\n", "in_body:\n  "+inBody+"\ncomponents:\n", 1)
		_, err := Load(fstest.MapFS{
			"azure/schema.json":       {Data: []byte(strings.Replace(testSchema, "example/cloud", provider, 1))},
			"azure/example_disk.yaml": {Data: []byte(strings.Replace(text, "example/cloud", provider, 1))},
		}, nil)
		return err
	}
	if err := loaded("hashicorp/azurerm", "least: number", `attr("least", 0)`); err != nil {
		t.Error(err)
	}
	for _, c := range [][3]string{
		{"hashicorp/azurerm", "size: number", `attr("size", 0)`},
		{"hashicorp/azurerm", "least: count", `1`},
		{"hashicorp/azurerm", "Least: number", `1`},
		{"example/cloud", "least: number", `attr("least", 0)`},
	} {
		if err := loaded(c[0], c[1], c[2]); err == nil || !strings.Contains(err.Error(), "in_body: ") {
			t.Errorf("%v: %v", c, err)
		}
	}
}
