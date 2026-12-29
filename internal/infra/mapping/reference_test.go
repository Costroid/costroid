package mapping

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// pool is an example_pool's attributes, as a plan holds them.
func pool(t *testing.T, after, unknown string) plan.Object {
	t.Helper()
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "resource_changes": [{"address": "example_pool.p", "mode": "managed", "type": "example_pool",
"provider_name": "registry.terraform.io/example/cloud", "change": {"actions": ["create"], "after": ` + after + `, "after_unknown": ` + unknown + `}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	return p.Resources[0].After
}

// TestRefAttrReadsTheReferencedResourceAndNeverGuesses reads the tier of the
// pool a disk refers to: a pool the plan resolves gives its tier, at full
// quality; one it does not resolve, or whose tier it does not know, gives the
// default at defaulted_attribute and says why; with no default the part is
// not priced.
func TestRefAttrReadsTheReferencedResourceAndNeverGuesses(t *testing.T) {
	withDefault := mustLoad(t, `where: {Kind: 'ref_attr("pool", "example_pool", "tier", "standard")'}`, `quantity: "1"`)
	without := mustLoad(t, `where: {Kind: 'ref_attr("pool", "example_pool", "tier")'}`, `quantity: "1"`)
	resolved := func(object plan.Object) func(string, string) (plan.Object, bool) {
		return func(path, resourceType string) (plan.Object, bool) {
			if path != "pool" || resourceType != "example_pool" {
				t.Errorf("Referenced(%q, %q)", path, resourceType)
			}
			return object, true
		}
	}
	unresolved := func(string, string) (plan.Object, bool) { return plan.Object{}, false }
	for _, tc := range []struct {
		name       string
		m          *Mapping
		referenced func(string, string) (plan.Object, bool)
		kind       string
		quality    Quality
		reason     string
	}{
		{"resolved", withDefault, resolved(pool(t, `{"tier": "fast"}`, `{}`)), "fast", Complete, ""},
		{"resolved with no default", without, resolved(pool(t, `{"tier": "fast"}`, `{}`)), "fast", Complete, ""},
		{"not resolved", withDefault, unresolved, "standard", DefaultedAttribute,
			"the plan does not tell the example_pool that pool refers to, so tier defaulted to standard"},
		{"no reader", withDefault, nil, "standard", DefaultedAttribute,
			"the plan does not tell the example_pool that pool refers to, so tier defaulted to standard"},
		{"not known", withDefault, resolved(pool(t, `{}`, `{"tier": true}`)), "standard", DefaultedAttribute,
			"tier of the example_pool that pool refers to is not known until apply, so tier defaulted to standard"},
		{"not set", withDefault, resolved(pool(t, `{}`, `{}`)), "standard", DefaultedAttribute,
			"tier of the example_pool that pool refers to is not set, so tier defaulted to standard"},
		{"not resolved, no default", without, unresolved, "", Unsupported,
			"the plan does not tell the example_pool that pool refers to, and the mapping gives no default"},
	} {
		parts, err := tc.m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, Referenced: tc.referenced})
		if err != nil {
			t.Fatal(err)
		}
		part := parts[0]
		reasons := strings.Join(append(part.Reasons, part.Unsupported), "; ")
		if part.Quality != tc.quality || part.Where["Kind"] != tc.kind || (tc.reason != "" && !strings.Contains(reasons, tc.reason)) {
			t.Errorf("%s: quality %s, Kind %q, reasons %q; want %s, %q, %q", tc.name, part.Quality, part.Where["Kind"], reasons, tc.quality, tc.kind, tc.reason)
		}
	}
	for fields, want := range map[string]string{
		`where: {Kind: 'ref_attr("size", "example_pool", "tier", "x")'}`:            "no text attribute size that refers to a resource",
		`where: {Kind: 'ref_attr("block[0].subnet", "example_pool", "tier", "x")'}`: "block[0].subnet names one instance of a block",
		`where: {Kind: 'ref_attr("pool", "example_nope", "tier", "x")'}`:            "schema.json holds no type example_nope: add it to scripts/infra-schema.sh",
		`where: {Kind: 'ref_attr("pool", "example_pool", "width", "x")'}`:           "no matching overload for 'ref_attr_number'",
		`where: {Kind: 'ref_attr("pool", "example_pool", "nope", "x")'}`:            "no text, number, bool or list attribute nope of example_pool",
	} {
		if _, err := load(t, testMapping(fields, `quantity: "1"`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", fields, err, want)
		}
	}
}

// TestAReferenceMayStandInOneOfSeveralAttributes reads the pool a disk names
// in its pool or in its zone: the one the plan resolves, and when it resolves
// none, the reason names the one the configuration sets.
func TestAReferenceMayStandInOneOfSeveralAttributes(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'ref_attr("pool or zone", "example_pool", "tier", "standard")', State: 'ref_state("pool or zone", "example_pool", "tier")'}`, `quantity: "1"`)
	for _, tc := range []struct {
		name, resolves, refers, set string
		kind, state, reason         string
	}{
		{"the first", "pool", "pool", "pool", "fast", "known", ""},
		{"the second", "zone", "zone", "zone", "fast", "known", ""},
		{"neither, and the second refers", "", "zone", "pool", "standard", "unresolved", "the example_pool that zone refers to"},
		{"neither, and the second is set", "", "", "zone", "standard", "unresolved", "the example_pool that zone refers to"},
		{"neither, and none is set", "", "", "", "standard", "unresolved", "the example_pool that pool refers to"},
	} {
		parts, err := m.Evaluate(Input{
			Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
			Referenced: func(path, _ string) (plan.Object, bool) {
				return pool(t, `{"tier": "fast"}`, `{}`), path == tc.resolves
			},
			Refers:     func(path string) bool { return path == tc.refers },
			Configured: func(name string) bool { return name == tc.set },
		})
		if err != nil {
			t.Fatal(err)
		}
		where, reasons := parts[0].Where, strings.Join(parts[0].Reasons, "; ")
		if where["Kind"] != tc.kind || where["State"] != tc.state || !strings.Contains(reasons, tc.reason) {
			t.Errorf("%s: Kind %q, State %q, reasons %q; want %q, %q, %q", tc.name, where["Kind"], where["State"], reasons, tc.kind, tc.state, tc.reason)
		}
	}
	const wrong = `where: {Kind: 'ref_attr("pool or size", "example_pool", "tier", "x")'}`
	if _, err := load(t, testMapping(wrong, `quantity: "1"`)); err == nil || !strings.Contains(err.Error(), "no text attribute size that refers to a resource") {
		t.Errorf("%s: %v", wrong, err)
	}
}

// skuMapping prices a disk and then its support, whose quantity reads the
// vCPU column of the disk's price.
const skuMapping = `schema: costroid.mapping/v1
provider: example/cloud
type: example_disk
provider_version: 1.0.0
schema_version: 0
sources:
  - url: https://example.com/disk
    retrieved: 2026-12-15
    for: the test
    quote: "a disk"
components:
  - name: disk
    service: ExampleDisk
    class: ondemand
    category: Storage
    unit: Hours
    where: {Kind: attr("kind")}
    quantity: month_hours()
  - name: support
    service: ExampleDisk
    class: ondemand
    category: Storage
    unit: vCPU-Hours
    where: {Kind: '"support"'}
    quantity: sku_attr("disk", "vCPU") * month_hours()
`

// TestSkuAttrReadsAColumnOfAnEarlierPartsPrice multiplies by the vCPUs the
// disk's price states; a price that states no whole number, a disk that is
// not priced, and a name no earlier component has each leave the part out
// with the reason.
func TestSkuAttrReadsAColumnOfAnEarlierPartsPrice(t *testing.T) {
	set, err := load(t, skuMapping)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	for _, tc := range []struct {
		name, after, unknown string
		column               func(Part, string) (string, error)
		quantity, reason     string
	}{
		{"four vCPUs", `{"kind": "big"}`, `{}`, func(p Part, c string) (string, error) {
			if p.Component != "disk" || p.Where["Kind"] != "big" || c != "vCPU" {
				t.Errorf("SkuAttr(%+v, %q)", p, c)
			}
			return "4", nil
		}, "2976", ""},
		{"not a whole number", `{"kind": "big"}`, `{}`, func(Part, string) (string, error) { return "NA", nil }, "",
			`the price of disk states vCPU "NA", which is not a whole number`},
		{"no such column", `{"kind": "big"}`, `{}`, func(Part, string) (string, error) { return "", errors.New("price X states no vCPU") }, "",
			"it reads the vCPU of the price of disk: price X states no vCPU"},
		{"disk not priced", `{}`, `{"kind": true}`, func(Part, string) (string, error) { return "4", nil }, "",
			"it reads the vCPU of the price of disk, which is not priced"},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, tc.after, tc.unknown), MonthHours: 744, SkuAttr: tc.column})
		if err != nil {
			t.Fatal(err)
		}
		support := parts[1]
		if tc.reason == "" && (support.Unsupported != "" || support.Quantity.String() != tc.quantity) {
			t.Errorf("%s: %+v, want quantity %s", tc.name, support, tc.quantity)
		}
		if tc.reason != "" && !strings.Contains(support.Unsupported, tc.reason) {
			t.Errorf("%s: %q, want %q", tc.name, support.Unsupported, tc.reason)
		}
	}
	later := strings.Replace(skuMapping, `sku_attr("disk", "vCPU")`, `sku_attr("support", "vCPU")`, 1)
	if _, err := load(t, later); err == nil || !strings.Contains(err.Error(), "sku_attr reads the price of support, and no component before it has that name") {
		t.Errorf("a part reading its own or a later price: %v", err)
	}
}

// TestALeftOutPartStatesItsPriceAndNoQuantity holds a component that names
// why it is left out: it is looked up, never counted; and it may not have a
// quantity as well.
func TestALeftOutPartStatesItsPriceAndNoQuantity(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `left_out: AWS does not say how the hours are counted`)
	part := evaluate(t, m, `{}`, `{}`, nil)
	if part.Withheld != "AWS does not say how the hours are counted" || part.Quantity.Sign() != 0 || part.Unsupported != "" {
		t.Errorf("a left-out part: %+v", part)
	}
	for _, fields := range [][]string{
		{`where: {Kind: '"x"'}`, `quantity: "1"`, `left_out: both`},
		{`where: {Kind: '"x"'}`},
	} {
		if _, err := load(t, testMapping(fields...)); err == nil || !strings.Contains(err.Error(), "either a quantity or the reason it is left out") {
			t.Errorf("%v: %v", fields, err)
		}
	}
}

// TestWhereStartsAndKnownReachThePart writes where_starts into the part, and
// known() tells a value from an unknown or unset one without lowering the
// quality.
func TestWhereStartsAndKnownReachThePart(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'known("zone") ? attr("zone") : "none"'}`, `where_starts: {usageType: '"InstanceUsage:"'}`, `quantity: "1"`)
	for after, want := range map[[2]string]string{
		{`{"zone": "a"}`, `{}`}:  "a",
		{`{}`, `{"zone": true}`}: "none",
		{`{"zone": null}`, `{}`}: "none",
	} {
		part := evaluate(t, m, after[0], after[1], nil)
		if part.Where["Kind"] != want || part.WhereStarts["usageType"] != "InstanceUsage:" || part.Quality != Complete {
			t.Errorf("%v: %+v, want Kind %s", after, part, want)
		}
	}
}

// TestLocationOfSubnetsViaAsksForTheOtherResourcesSubnets reads the zone
// of the subnets of the pool the disk refers to, or of the network the pool
// refers to: the reader is asked with the references first, and a pool it
// does not tell leaves the region.
func TestLocationOfSubnetsViaAsksForTheOtherResourcesSubnets(t *testing.T) {
	for location, hops := range map[string]string{
		`location_of_subnets_via("pool", "example_pool", "subnets")`:                               "pool example_pool",
		`location_of_subnets_via("pool", "example_pool", "network", "example_network", "subnets")`: "pool example_pool network example_network",
	} {
		text := strings.Replace(testMapping(`where: {Kind: '"x"'}`, `quantity: "1"`), "usage:\n", "location: '"+location+"'\nusage:\n", 1)
		set, err := load(t, text)
		if err != nil {
			t.Fatal(err)
		}
		m, _ := set.Lookup("example/cloud", "example_disk")
		for zones, want := range map[string]string{
			"eu-central-1-ist-1a": "eu-central-1-ist-1",
			"eu-central-1b":       "eu-central-1",
			"":                    "eu-central-1",
		} {
			parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, Region: "eu-central-1",
				Subnets: func(paths ...string) ([]string, bool) {
					steps, rest, ok := Via(paths)
					var got []string
					for _, hop := range steps {
						got = append(got, hop.Path, hop.Type)
					}
					if !ok || strings.Join(got, " ") != hops || strings.Join(rest, ",") != "subnets" {
						t.Errorf("Subnets(%q)", paths)
					}
					if zones == "" {
						return nil, false
					}
					return []string{zones}, true
				}})
			if err != nil {
				t.Fatal(err)
			}
			if parts[0].Location != want {
				t.Errorf("%s, subnets in %q: %s, want %s", location, zones, parts[0].Location, want)
			}
		}
	}
	for fields, want := range map[string]string{
		`location_of_subnets_via("pool", "example_pool", "width", "example_network", "subnets")`: "no text attribute width that refers to a resource",
		`location_of_subnets_via("pool", "example_pool", "width")`:                               "no text or list attribute width that names subnets",
		`location_of_subnets_via("pool", "example_pool")`:                                        "takes a path, the type it refers to, and the paths of that type that name subnets",
		`location_of_subnets_via("size", "example_pool", "subnets")`:                             "no text attribute size that refers to a resource",
	} {
		bad := strings.Replace(testMapping(`where: {Kind: '"x"'}`, `quantity: "1"`), "usage:\n", "location: '"+fields+"'\nusage:\n", 1)
		if _, err := load(t, bad); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", fields, err, want)
		}
	}
}

// TestRefStateAndConfiguredTellWhatThePlanSays: ref_state tells a reference
// the plan does not resolve, an attribute set to a value not known until
// apply, one left to the provider and one known; configured tells whether
// the resource's own configuration sets an attribute. Neither lowers the
// part's quality.
func TestRefStateAndConfiguredTellWhatThePlanSays(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'ref_state("pool", "example_pool", "tier")', Size: 'configured("pool") ? "set" : "not set"'}`, `quantity: "1"`)
	resolved := func(object plan.Object) func(string, string) (plan.Object, bool) {
		return func(string, string) (plan.Object, bool) { return object, true }
	}
	unresolved := func(string, string) (plan.Object, bool) { return plan.Object{}, false }
	configured := func(path, resourceType, name string) bool {
		if path != "pool" || resourceType != "example_pool" || name != "tier" {
			t.Errorf("RefConfigured(%q, %q, %q)", path, resourceType, name)
		}
		return true
	}
	for _, tc := range []struct {
		name          string
		referenced    func(string, string) (plan.Object, bool)
		refConfigured func(string, string, string) bool
		set           func(string) bool
		state, size   string
	}{
		{"no reader", nil, nil, nil, "unresolved", "not set"},
		{"not resolved", unresolved, configured, nil, "unresolved", "not set"},
		{"known", resolved(pool(t, `{"tier": "fast"}`, `{}`)), configured, nil, "known", "not set"},
		{"set, not known until apply", resolved(pool(t, `{}`, `{"tier": true}`)), configured, nil, "unknown", "not set"},
		{"left to the provider", resolved(pool(t, `{}`, `{"tier": true}`)), func(string, string, string) bool { return false }, nil, "unset", "not set"},
		{"not set", resolved(pool(t, `{}`, `{}`)), configured, func(name string) bool { return name == "pool" }, "unset", "set"},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
			Referenced: tc.referenced, RefConfigured: tc.refConfigured, Configured: tc.set})
		if err != nil {
			t.Fatal(err)
		}
		part := parts[0]
		if part.Quality != Complete || part.Where["Kind"] != tc.state || part.Where["Size"] != tc.size {
			t.Errorf("%s: quality %s, Kind %q, Size %q; want complete, %q, %q", tc.name, part.Quality, part.Where["Kind"], part.Where["Size"], tc.state, tc.size)
		}
	}
	for fields, want := range map[string]string{
		`where: {Kind: 'configured("nope") ? "a" : "b"'}`:                        "the provider's schema defines no top-level attribute nope",
		`where: {Kind: 'ref_state("pool", "example_pool", "nope")'}`:             "no attribute nope of example_pool",
		`where: {Kind: 'ref_moves("pool", "example_pool", "nope") ? "a" : "b"'}`: "no attribute nope of example_pool",
		`where: {Kind: 'ref_state("size", "example_pool", "tier")'}`:             "no text attribute size that refers to a resource",
	} {
		if _, err := load(t, testMapping(fields, `quantity: "1"`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", fields, err, want)
		}
	}
}

// TestAnInheritedAttributeComesFromTheResourceTheReferenceNames: a disk
// whose size the plan does not know takes the size of the pool it refers
// to, as a read replica takes its source's engine, at defaulted_attribute
// with a reason that says where the size came from; its own size wins, and
// a pool the plan does not resolve leaves the size unknown.
func TestAnInheritedAttributeComesFromTheResourceTheReferenceNames(t *testing.T) {
	text := strings.Replace(testMapping(`where: {Kind: '"ssd"'}`, `quantity: 'attr("size")'`), "components:", "inherits:\n  size: {from: pool, type: example_pool}\ncomponents:", 1)
	set, err := load(t, text)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	resolved := func(string, string) (plan.Object, bool) { return pool(t, `{"size": 50}`, `{}`), true }
	unresolved := func(string, string) (plan.Object, bool) { return plan.Object{}, false }
	for _, tc := range []struct {
		name, after, unknown string
		referenced           func(string, string) (plan.Object, bool)
		quantity, reason     string
		taken                string
	}{
		{"inherited", `{}`, `{"size": true}`, resolved, "50", "", "size taken from the resource pool refers to"},
		{"its own", `{"size": 20}`, `{}`, resolved, "20", "", ""},
		{"not resolved", `{}`, `{"size": true}`, unresolved, "", "size is not known until apply, and the mapping gives no default", ""},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, tc.after, tc.unknown), MonthHours: 744, Referenced: tc.referenced})
		if err != nil {
			t.Fatal(err)
		}
		got := parts[0].Unsupported
		if tc.reason == "" {
			got = parts[0].Quantity.String()
		}
		if want := tc.quantity + tc.reason; got != want || (parts[0].Quality == DefaultedAttribute) != (tc.taken != "") || strings.Join(parts[0].Reasons, "|") != tc.taken {
			t.Errorf("%s: %q at %s for %q, want %q for %q", tc.name, got, parts[0].Quality, parts[0].Reasons, want, tc.taken)
		}
	}
	for inherits, want := range map[string]string{
		"nope: {from: pool, type: example_pool}": "inherits nope, which is no top-level attribute of example_disk",
		"size: {from: size, type: example_pool}": "inherits size from size, which is no text attribute of example_disk that refers to a resource",
		"size: {from: pool, type: example_nope}": "schema.json holds no type example_nope",
		"kind: {from: pool, type: example_pool}": "inherits kind from example_pool, which has no attribute kind of the same kind",
	} {
		text := strings.Replace(testMapping(`where: {Kind: '"ssd"'}`, `quantity: "1"`), "components:", "inherits:\n  "+inherits+"\ncomponents:", 1)
		if _, err := load(t, text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", inherits, err, want)
		}
	}
}

// TestUsageWithADefaultAndAReasonIsADefaultedAttribute: a usage key no one
// gave takes the mapping's default at defaulted_attribute, with its reason,
// as an autoscaled pool is priced at its least count; a value the usage
// file gives wins, as assumed usage.
func TestUsageWithADefaultAndAReasonIsADefaultedAttribute(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'usage("hours", attr("size"), "priced at the size")'`)
	hours := decimal.FromInt(100)
	for _, tc := range []struct {
		usage    map[string]Value
		quantity string
		quality  Quality
		reason   string
	}{
		{nil, "3", DefaultedAttribute, "hours defaulted to 3: priced at the size"},
		{map[string]Value{"hours": {Number: &hours, From: "example_disk"}}, "100", AssumedUsage, "hours is 100, from the usage file's example_disk"},
	} {
		part := evaluate(t, m, `{"size": 3}`, `{}`, tc.usage)
		if part.Quantity.String() != tc.quantity || part.Quality != tc.quality || strings.Join(part.Reasons, "|") != tc.reason {
			t.Errorf("%v: %s at %s for %q, want %s at %s for %q", tc.usage, part.Quantity, part.Quality, part.Reasons, tc.quantity, tc.quality, tc.reason)
		}
	}
	for quantity, want := range map[string]string{
		`usage("hours", 1, 2)`:      "found no matching overload",
		`usage("hours", 1, "", "")`: "undeclared reference to 'usage'",
	} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: '`+quantity+`'`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", quantity, err, want)
		}
	}
}

// TestReferredByCountsTheResourcesThatReferToIt prices one unit for each
// pool the plan says refers to the disk, and none when the plan cannot say
// whether each one does.
func TestReferredByCountsTheResourcesThatReferToIt(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'referred_by("example_pool", "network")'`)
	for _, tc := range []struct {
		name      string
		referring func(string, string) (int, bool)
		want      string
	}{
		{"three", func(kind, path string) (int, bool) {
			return map[bool]int{true: 3}[kind == "example_pool" && path == "network"], true
		}, "3"},
		{"not told", func(string, string) (int, bool) { return 0, false }, "the plan does not tell whether each example_pool refers to it through network"},
		{"no plan", nil, "the plan does not tell which resources of example_pool refer to it through network"},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, Referring: tc.referring})
		if err != nil {
			t.Fatal(err)
		}
		got := parts[0].Unsupported
		if got == "" {
			got = parts[0].Quantity.String()
		}
		if got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	// With a default, a count the plan cannot tell is the default, and says
	// why.
	m = mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'referred_by("example_pool", "network", 2)'`)
	for _, tc := range []struct {
		name      string
		referring func(string, string) (int, bool)
		want      string
		quality   Quality
	}{
		{"three", func(string, string) (int, bool) { return 3, true }, "3", Complete},
		{"none", func(string, string) (int, bool) { return 0, true }, "0", Complete},
		{"not told", func(string, string) (int, bool) { return 0, false }, "2", DefaultedAttribute},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, Referring: tc.referring})
		if err != nil {
			t.Fatal(err)
		}
		part := parts[0]
		if part.Quantity.String() != tc.want || part.Quality != tc.quality || tc.quality == DefaultedAttribute &&
			!slices.Contains(part.Reasons, "the plan does not tell whether each example_pool refers to it through network, so the count defaulted to 2") {
			t.Errorf("%s with a default: %s at %s, %q", tc.name, part.Quantity, part.Quality, part.Reasons)
		}
	}
	for quantity, want := range map[string]string{
		`referred_by("example_pool", "width")`: "the provider's schema defines no text attribute width of example_pool that refers to a resource",
		`referred_by("example_nope", "pool")`:  "schema.json holds no type example_nope",
	} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: '`+quantity+`'`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", quantity, err, want)
		}
	}
}

// TestWhereEndingReachesThePart writes the texts a value must end with, and
// must not, into the part, and an empty text asks nothing.
func TestWhereEndingReachesThePart(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `where_ending: {productName: 'attr("kind") == "win" ? " Windows" : ""'}`, `where_not_ending: {productName: 'attr("kind") == "win" ? "" : " Windows"'}`, `quantity: "1"`)
	for tier, want := range map[string][2]string{"win": {" Windows", ""}, "linux": {"", " Windows"}} {
		part := evaluate(t, m, `{"kind": "`+tier+`"}`, `{}`, nil)
		if part.WhereEnding["productName"] != want[0] || part.WhereNotEnding["productName"] != want[1] {
			t.Errorf("%s: ending %q, not ending %q, want %q", tier, part.WhereEnding, part.WhereNotEnding, want)
		}
	}
}

// TestWhereWithoutReachesThePartAndNeedsWhereStarts writes the text a value
// must not hold into the part, and refuses it on an attribute no where_starts
// narrows, where it would be left unread.
func TestWhereWithoutReachesThePartAndNeedsWhereStarts(t *testing.T) {
	m := mustLoad(t, `where_starts: {description: '"Storage "'}`, `where_without: {description: '"(with free tier)"'}`, `quantity: "1"`)
	if part := evaluate(t, m, `{"kind": "a"}`, `{}`, nil); part.WhereWithout["description"] != "(with free tier)" {
		t.Errorf("the part's value must not hold %q", part.WhereWithout)
	}
	const want = "where_without description: where_starts does not name the attribute"
	if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `where_without: {description: '"(with free tier)"'}`, `quantity: "1"`)); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%v, want %q", err, want)
	}
}

// TestTheSystemOfAVMReachesThePart writes Linux or Windows into the part,
// leaves out a part whose system is neither, and refuses the key on a service
// that sells no VM.
func TestTheSystemOfAVMReachesThePart(t *testing.T) {
	vm := strings.Replace(testMapping(`where: {Kind: '"x"'}`, `vm_system: 'attr("kind") == "win" ? "Windows" : attr("kind") == "linux" ? "Linux" : "BSD"'`, `quantity: "1"`), "service: ExampleDisk", "service: Virtual Machines", 1)
	set, err := load(t, vm)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	for kind, want := range map[string]string{"win": "Windows", "linux": "Linux"} {
		if part := evaluate(t, m, `{"kind": "`+kind+`"}`, `{}`, nil); part.VMSystem != want || part.Unsupported != "" {
			t.Errorf("%s: %q %q, want %q", kind, part.VMSystem, part.Unsupported, want)
		}
	}
	if part := evaluate(t, m, `{"kind": "bsd"}`, `{}`, nil); !strings.Contains(part.Unsupported, `vm_system is "BSD", neither Linux nor Windows`) {
		t.Errorf("a system that is neither: %q", part.Unsupported)
	}
	if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `vm_system: '"Linux"'`, `quantity: "1"`)); err == nil || !strings.Contains(err.Error(), "sells no VM") {
		t.Errorf("a disk with a vm_system: %v", err)
	}
}

// TestAPartOnlyWhenTheUsageFileStatesIt gives a part its quantity, with a
// fraction, when the usage file states the key, and no part when it does
// not.
func TestAPartOnlyWhenTheUsageFileStatesIt(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `when: usage_stated("hours")`, `quantity: usage("hours")`)
	half := decimal.MustParse("2.5")
	for _, stated := range []bool{true, false} {
		parts, err := m.Evaluate(Input{After: object(t, `{}`, `{}`), MonthHours: 744, Usage: func(string) (Value, bool) {
			return Value{Number: &half, From: "example_disk"}, stated
		}})
		switch {
		case err != nil:
			t.Fatal(err)
		case !stated && len(parts) != 0:
			t.Errorf("a key no one stated: %+v", parts)
		case stated && (len(parts) != 1 || parts[0].Quantity.String() != "2.5" || parts[0].Quality != AssumedUsage || len(parts[0].Reasons) != 1):
			t.Errorf("a key the file states: %+v", parts)
		}
	}
	if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `when: usage_stated("nope")`, `quantity: "1"`)); err == nil || !strings.Contains(err.Error(), "the file declares no usage key nope") {
		t.Errorf("a key the file does not declare: %v", err)
	}
}

// TestTiersSplitAQuantity prices each tier's share of a quantity at that
// tier, exactly at its bounds and with a fraction. A quantity not known
// has the component's own part alone.
func TestTiersSplitAQuantity(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: usage("hours")`, `tier_minimum: "0"`, `tiers: [{from: "10", name: next}, {from: "30", name: rest}]`)
	for hours, want := range map[string]string{
		"0":    "disk from 0: 0",
		"10":   "disk from 0: 10",
		"10.5": "disk from 0: 10, next from 10: 0.5",
		"30":   "disk from 0: 10, next from 10: 20",
		"42.5": "disk from 0: 10, next from 10: 20, rest from 30: 12.5",
		"":     "disk from 0: not set",
	} {
		in := Input{After: object(t, `{}`, `{}`), MonthHours: 744, Usage: func(string) (Value, bool) {
			if hours == "" {
				return Value{}, false
			}
			n := decimal.MustParse(hours)
			return Value{Number: &n, From: "example_disk"}, true
		}}
		parts, err := m.Evaluate(in)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, part := range parts {
			quantity := part.Quantity.String()
			if part.NotSet != "" {
				quantity = "not set"
			}
			got = append(got, part.Component+" from "+part.TierMinimum+": "+quantity)
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("%q hours: %q, want %q", hours, got, want)
		}
	}
}

// TestATierMinimumGoesWithThePart carries the tier a component names to
// the part, for the estimate's query; a component that names none asks for
// no tier.
func TestATierMinimumGoesWithThePart(t *testing.T) {
	for fields, want := range map[[2]string]string{
		{`quantity: "1"`, `tier_minimum: "3000"`}: "3000",
		{`quantity: "1"`, `times: "1"`}:           "",
	} {
		m := mustLoad(t, `where: {Kind: '"x"'}`, fields[0], fields[1])
		if part := evaluate(t, m, `{"size": 1}`, `{}`, nil); part.TierMinimum != want {
			t.Errorf("%v: the part asks for tier %q, want %q", fields, part.TierMinimum, want)
		}
	}
}

// TestPlanValuesListsWhatTheResourcesOfATypeState adds up the sizes of the
// plan's pools of one tier and network, whether or not they refer to the disk.
// A pool whose tier only the apply tells is left out and lowers the quality,
// and one whose tier the provider picks is not one of them.
func TestPlanValuesListsWhatTheResourcesOfATypeState(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'sum(plan_values("example_pool", "size", {"tier": attr("kind"), "network": "n"}))'`)
	fast, upper := pool(t, `{"tier": "fast", "network": "n", "size": 3}`, `{}`), pool(t, `{"tier": "FAST", "network": "n", "size": 4}`, `{}`)
	slow, away := pool(t, `{"tier": "slow", "network": "n", "size": 5}`, `{}`), pool(t, `{"tier": "fast", "size": 6}`, `{}`)
	later, unsized := pool(t, `{"network": "n", "size": 7}`, `{"tier": true}`), pool(t, `{"tier": "fast", "network": "n"}`, `{"size": true}`)
	for _, tc := range []struct {
		name       string
		pools      []plan.Object
		configured bool
		want       string
		quality    Quality
		why        string
	}{
		{"none", nil, true, "0", Complete, ""},
		{"two of four", []plan.Object{fast, slow, away, upper}, true, "7", Complete, ""},
		{"not known", []plan.Object{fast, later}, true, "3", DefaultedAttribute, "tier of one example_pool is not known until apply, so it is not counted"},
		{"of another network", []plan.Object{fast, pool(t, `{"network": "m", "size": 7}`, `{"tier": true}`)}, true, "3", Complete, ""},
		{"no size yet", []plan.Object{unsized, upper}, true, "4", DefaultedAttribute, "size of one example_pool is not known until apply, so it is not counted"},
		{"the provider picks it", []plan.Object{fast, later}, false, "3", Complete, ""},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{"kind": "fast"}`, `{}`), MonthHours: 744,
			OfType: func(resourceType string) []Other {
				if resourceType != "example_pool" {
					t.Errorf("OfType(%q)", resourceType)
				}
				var others []Other
				for _, of := range tc.pools {
					others = append(others, Other{Object: of, Configured: func(name string) bool { return tc.configured && (name == "tier" || name == "size") }})
				}
				return others
			}})
		if err != nil {
			t.Fatal(err)
		}
		if part := parts[0]; part.Unsupported != "" || part.Quantity.String() != tc.want || part.Quality != tc.quality || !strings.Contains(strings.Join(part.Reasons, "; "), tc.why) {
			t.Errorf("%s: %q, %s, %s, %q, want %s, %q", tc.name, part.Unsupported, part.Quantity, part.Quality, part.Reasons, tc.want, tc.why)
		}
	}
	m = mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'plan_values("example_pool", "tier", {"fast": "true"}).size()'`)
	parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, OfType: func(string) []Other {
		always := func(string) bool { return true }
		return []Other{{pool(t, `{"tier": "a", "fast": true}`, `{}`), always}, {pool(t, `{"tier": "b", "fast": false}`, `{}`), always}, {pool(t, `{"tier": "c"}`, `{}`), always}}
	}})
	if err != nil || parts[0].Quantity.String() != "1" {
		t.Errorf("the pools that hold true: %v, %v, want 1", parts, err)
	}
	for quantity, want := range map[string]string{
		`sum(plan_values("example_nope", "size", {"tier": "x"}))`:  "schema.json holds no type example_nope",
		`sum(plan_values("example_pool", "fast", {"tier": "x"}))`:  "the provider's schema defines no text or number attribute fast of example_pool",
		`sum(plan_values("example_pool", "size", {"width": "x"}))`: "the provider's schema defines no text, true or false attribute width of example_pool",
		`sum(plan_values("example_pool", "size", {}))`:             "plan_values takes a map of paths and texts as its third argument",
		`sum(plan_values("example_pool", "size", "tier"))`:         "plan_values takes a map of paths and texts as its third argument",
	} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, "quantity: '"+quantity+"'")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", quantity, err, want)
		}
	}
}

// TestAnyReferrerSaysWhetherOneOfThemHoldsTrue asks whether a pool that refers
// to a disk is fast: one that is answers for them all, and a plan that does
// not tell leaves the part unpriced with the reason, never priced as if none
// were.
func TestAnyReferrerSaysWhetherOneOfThemHoldsTrue(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'any_referrer("example_pool", "network", "fast") ? "fast" : "slow"'}`, `quantity: "1"`)
	fast, slow := pool(t, `{"fast": true}`, `{}`), pool(t, `{"fast": false}`, `{}`)
	unset, later := pool(t, `{}`, `{}`), pool(t, `{}`, `{"fast": true}`)
	for _, tc := range []struct {
		name  string
		pools []plan.Object
		told  bool
		kind  string
		why   string
	}{
		{"none", nil, true, "slow", ""},
		{"one of two", []plan.Object{slow, fast}, true, "fast", ""},
		{"not set", []plan.Object{unset, slow}, true, "slow", ""},
		{"known beside one that is not", []plan.Object{later, fast}, true, "fast", ""},
		{"not known", []plan.Object{slow, later}, true, "", "fast of one example_pool that refers to it is not known until apply"},
		{"not told", []plan.Object{fast}, false, "", "the plan does not tell whether each example_pool refers to it through network"},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
			Referrers: func(resourceType, path string) ([]plan.Object, bool) {
				if resourceType != "example_pool" || path != "network" {
					t.Errorf("Referrers(%q, %q)", resourceType, path)
				}
				return tc.pools, tc.told
			}})
		if err != nil {
			t.Fatal(err)
		}
		if part := parts[0]; part.Unsupported != tc.why || part.Where["Kind"] != tc.kind || part.Quality != Complete && tc.why == "" {
			t.Errorf("%s: Kind %q, %q, %s, want %q, %q", tc.name, part.Where["Kind"], part.Unsupported, part.Quality, tc.kind, tc.why)
		}
	}
	for quantity, want := range map[string]string{
		`any_referrer("example_nope", "network", "fast") ? 1 : 0`:  "schema.json holds no type example_nope",
		`any_referrer("example_pool", "width", "fast") ? 1 : 0`:    "the provider's schema defines no text attribute width of example_pool that refers to a resource",
		`any_referrer("example_pool", "network", "width") ? 1 : 0`: "the provider's schema defines no true or false attribute width of example_pool",
	} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, "quantity: '"+quantity+"'")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", quantity, err, want)
		}
	}
}

// TestRefReferrersAnswersTheTextsOfWhatRefersToTheSameResource reads the tiers
// of the pools that refer to a disk's pool, as a proxy reads the classes of the
// instances of its cluster: each pool's, in order, empty for one that sets
// none, and a part that is not priced, with the reason, when the plan does not
// tell them all.
func TestRefReferrersAnswersTheTextsOfWhatRefersToTheSameResource(t *testing.T) {
	const call = `ref_referrers("pool", "example_pool", "example_pool", "network", "tier")`
	m := mustLoad(t, `where: {Kind: '`+call+`.exists(t, t == "slow") ? "slow" : "fast"'}`, `quantity: '`+call+`.size() + 1'`)
	fast, slow := pool(t, `{"tier": "fast"}`, `{}`), pool(t, `{"tier": "slow"}`, `{}`)
	for _, tc := range []struct {
		name     string
		pools    []plan.Object
		told     bool
		kind     string
		quantity string
		why      string
	}{
		{"none", nil, true, "fast", "1", ""},
		{"two", []plan.Object{fast, slow}, true, "slow", "3", ""},
		{"one not known", []plan.Object{fast, pool(t, `{}`, `{"tier": true}`)}, true, "", "", "tier of one example_pool that refers to the example_pool of pool is not known until apply"},
		{"one not set", []plan.Object{pool(t, `{}`, `{}`)}, true, "fast", "2", ""},
		{"not told", []plan.Object{fast}, false, "", "", "the plan does not tell each example_pool that refers through network to the example_pool of pool"},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
			RefReferrers: func(path, resourceType, other, otherPath string) ([]plan.Object, bool) {
				if path != "pool" || resourceType != "example_pool" || other != "example_pool" || otherPath != "network" {
					t.Errorf("RefReferrers(%q, %q, %q, %q)", path, resourceType, other, otherPath)
				}
				return tc.pools, tc.told
			}})
		if err != nil {
			t.Fatal(err)
		}
		if part := parts[0]; part.Unsupported != tc.why || part.Where["Kind"] != tc.kind || tc.why == "" && (part.Quantity.String() != tc.quantity || part.Quality != Complete) {
			t.Errorf("%s: %+v", tc.name, part)
		}
	}
	for call, want := range map[string]string{
		`ref_referrers("nope", "example_pool", "example_pool", "network", "tier")`:  "the provider's schema defines no text attribute nope that refers to a resource",
		`ref_referrers("pool", "example_pool", "example_nope", "network", "tier")`:  "schema.json holds no type example_nope",
		`ref_referrers("pool", "example_pool", "example_pool", "width", "tier")`:    "the provider's schema defines no text attribute width of example_pool that refers to a resource",
		`ref_referrers("pool", "example_pool", "example_pool", "network", "width")`: "the provider's schema defines no text attribute width of example_pool",
	} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, "quantity: '"+call+".size()'")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", call, err, want)
		}
	}
}

// TestWhatRefersByItsKeyLowersTheQuality reads what refers to a disk with
// each function that does, where the plan pairs a pool with a disk by their
// key: each part is priced at defaulted_attribute, and its reason names the
// pool and the disk it was read as.
func TestWhatRefersByItsKeyLowersTheQuality(t *testing.T) {
	wide := pool(t, `{"width": 5, "tier": "fast", "fast": true}`, `{}`)
	byKey := func(resourceType, path string) (string, string) {
		if resourceType != "example_pool" || path != "network" {
			t.Errorf("read by key: %q, %q", resourceType, path)
		}
		return "example_pool.p[1]", "example_disk.a[1]"
	}
	for quantity, want := range map[string]string{
		`referred_by("example_pool", "network")`:                                          "1",
		`referrer("example_pool", "network").size()`:                                      "17",
		`referrer_attr("example_pool", "network", "width", 2)`:                            "5",
		`any_referrer("example_pool", "network", "fast") ? 3 : 0`:                         "3",
		`ref_referrers("pool", "example_pool", "example_pool", "network", "tier").size()`: "1",
	} {
		m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: '`+quantity+`'`)
		parts, err := m.Evaluate(Input{Address: "example_disk.a[1]", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
			Referring:         func(string, string) (int, bool) { return 1, true },
			Referrers:         func(string, string) ([]plan.Object, bool) { return []plan.Object{wide}, true },
			ReferrerAddresses: func(string, string) ([]string, bool) { return []string{"example_pool.p[1]"}, true },
			ReferrerByKey:     byKey,
			RefReferrers:      func(string, string, string, string) ([]plan.Object, bool) { return []plan.Object{wide}, true },
			RefReferrerByKey:  func(_, _, other, otherPath string) (string, string) { return byKey(other, otherPath) },
		})
		if err != nil {
			t.Fatal(err)
		}
		const reason = "network of example_pool.p[1] is read as example_disk.a[1], which has the same key"
		if part := parts[0]; part.Unsupported != "" || part.Quantity.String() != want || part.Quality != DefaultedAttribute || !slices.Equal(part.Reasons, []string{reason}) {
			t.Errorf("%s: %+v, want %s at %s", quantity, part, want, DefaultedAttribute)
		}
	}
}

// TestReferrerAttrReadsTheOneResourceThatRefersToIt reads the width of the
// pool that refers to a disk, as a scale set reads its autoscale setting's
// minimum: one pool that states it gives its width, at full quality; no
// pool, two pools, a plan that cannot tell, or a width it does not know
// gives the default at defaulted_attribute and says why.
func TestReferrerAttrReadsTheOneResourceThatRefersToIt(t *testing.T) {
	number := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'referrer_attr("example_pool", "network", "width", 2)'`)
	text := mustLoad(t, `where: {Kind: 'referrer_attr("example_pool", "network", "tier", "standard")'}`, `quantity: "1"`)
	referrers := func(objects ...plan.Object) func(string, string) ([]plan.Object, bool) {
		return func(resourceType, path string) ([]plan.Object, bool) {
			if resourceType != "example_pool" || path != "network" {
				t.Errorf("Referrers(%q, %q)", resourceType, path)
			}
			return objects, true
		}
	}
	wide := pool(t, `{"width": 5, "tier": "fast"}`, `{}`)
	for _, tc := range []struct {
		name      string
		referrers func(string, string) ([]plan.Object, bool)
		width     string
		kind      string
		quality   Quality
		reason    string
	}{
		{"one", referrers(wide), "5", "fast", Complete, ""},
		{"none", referrers(), "2", "standard", DefaultedAttribute, "0 resources of example_pool refer to it through network, so width defaulted to 2"},
		{"two", referrers(wide, wide), "2", "standard", DefaultedAttribute, "2 resources of example_pool refer to it through network"},
		{"not told", func(string, string) ([]plan.Object, bool) { return nil, false }, "2", "standard", DefaultedAttribute,
			"the plan does not tell whether each example_pool refers to it through network"},
		{"no plan", nil, "2", "standard", DefaultedAttribute, "the plan does not tell which example_pool refers to it through network"},
		{"not known", referrers(pool(t, `{}`, `{"width": true, "tier": true}`)), "2", "standard", DefaultedAttribute,
			"width of the example_pool that refers to it is not known until apply, so width defaulted to 2"},
		{"not set", referrers(pool(t, `{}`, `{}`)), "2", "standard", DefaultedAttribute, "width of the example_pool that refers to it is not set"},
	} {
		in := Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, Referrers: tc.referrers}
		for _, m := range []*Mapping{number, text} {
			parts, err := m.Evaluate(in)
			if err != nil {
				t.Fatal(err)
			}
			part := parts[0]
			reasons := strings.Join(append(part.Reasons, part.Unsupported), "; ")
			reason := tc.reason
			if m == text {
				reason = strings.NewReplacer("width defaulted to 2", "tier defaulted to standard", "width of", "tier of").Replace(reason)
			}
			if part.Quality != tc.quality || !strings.Contains(reasons, reason) {
				t.Errorf("%s: quality %s, reasons %q, want %s, %q", tc.name, part.Quality, reasons, tc.quality, reason)
			}
			if m == number && part.Quantity.String() != tc.width || m == text && part.Where["Kind"] != tc.kind {
				t.Errorf("%s: quantity %s, Kind %q, want %s, %q", tc.name, part.Quantity, part.Where["Kind"], tc.width, tc.kind)
			}
		}
	}
	// A width stated as text where the mapping reads a number is not priced.
	parts, err := number.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
		Referrers: referrers(pool(t, `{"width": "five"}`, `{}`))})
	if err != nil {
		t.Fatal(err)
	}
	if got := parts[0].Unsupported; got != "width of the example_pool that refers to it is not a whole number" {
		t.Errorf("a width stated as text: %q", got)
	}
	for quantity, want := range map[string]string{
		`referrer_attr("example_pool", "width", "width", 1)`:   "the provider's schema defines no text attribute width of example_pool that refers to a resource",
		`referrer_attr("example_nope", "network", "width", 1)`: "schema.json holds no type example_nope",
		`referrer_attr("example_pool", "network", "nope", 1)`:  "the provider's schema defines no text or number attribute nope of example_pool",
	} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: '`+quantity+`'`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", quantity, err, want)
		}
	}
}

// TestAPartWhosePriceWaitsForAUsageKeySaysSo: a key no one gave that the
// condition, the location or the attributes read leaves the part with no price
// to look up, and one the quantity alone reads leaves it with a price.
func TestAPartWhosePriceWaitsForAUsageKeySaysSo(t *testing.T) {
	const why = "hours is not set in the usage file, and the price depends on it"
	for fields, want := range map[string]Part{
		`when: usage("hours") > 0`:                   {Unsupported: why},
		`location: 'usage("hours") > 0 ? "a" : "b"'`: {Unsupported: why},
		`where: {Kind: string(usage("hours"))}`:      {Unsupported: why},
		`where_ends: {Kind: string(usage("hours"))}`: {Unsupported: why},
		`tier_minimum: "0"`:                          {NotSet: "hours"},
	} {
		lines := []string{fields, `quantity: usage("hours")`}
		if !strings.HasPrefix(fields, "where:") {
			lines = append(lines, `where: {Kind: '"x"'}`)
		}
		parts, err := mustLoad(t, lines...).Evaluate(Input{After: object(t, `{}`, `{}`), MonthHours: 744, Region: "a", Usage: func(string) (Value, bool) { return Value{}, false }})
		if err != nil {
			t.Fatal(err)
		}
		if len(parts) != 1 || parts[0].Unsupported != want.Unsupported || parts[0].NotSet != want.NotSet {
			t.Errorf("%s: %+v, want %+v", fields, parts, want)
		}
	}
}

// TestReferrerNumbersListsTheNumberOfEach takes the widest pool that refers to
// a disk. A width only the apply tells is left out and lowers the quality, one
// the provider fills in is none, and so does a plan that does not tell which
// pools refer to it.
func TestReferrerNumbersListsTheNumberOfEach(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'math.greatest([1] + referrer_numbers("example_pool", "network", "width"))'`)
	two, five := pool(t, `{"width": 2}`, `{}`), pool(t, `{"width": 5}`, `{}`)
	unset, later := pool(t, `{}`, `{}`), pool(t, `{}`, `{"width": true}`)
	for _, tc := range []struct {
		name    string
		pools   []plan.Object
		told    bool
		refers  bool
		want    string
		quality Quality
		why     string
	}{
		{"none", nil, true, false, "1", Complete, ""},
		{"two", []plan.Object{two, five, unset}, true, false, "5", Complete, ""},
		{"the provider picks it", []plan.Object{two, later}, true, false, "2", Complete, ""},
		{"not known", []plan.Object{two, later}, true, true, "2", DefaultedAttribute, "width of one example_pool that refers to it is not known until apply, so it is not counted"},
		{"not told", []plan.Object{five}, false, false, "1", DefaultedAttribute, "the plan does not tell whether each example_pool refers to it through network, so its width is not counted"},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
			Referrers:      func(string, string) ([]plan.Object, bool) { return tc.pools, tc.told },
			ReferrerRefers: func(string, string, string) bool { return tc.refers }})
		if err != nil {
			t.Fatal(err)
		}
		if part := parts[0]; part.Unsupported != "" || part.Quantity.String() != tc.want || part.Quality != tc.quality || strings.Join(part.Reasons, "; ") != tc.why {
			t.Errorf("%s: %q, %s, %s, %q", tc.name, part.Unsupported, part.Quantity, part.Quality, part.Reasons)
		}
	}
	for quantity, want := range map[string]string{
		`referrer_numbers("example_nope", "network", "width").size()`: "schema.json holds no type example_nope",
		`referrer_numbers("example_pool", "network", "fast").size()`:  "the provider's schema defines no number attribute fast of example_pool",
	} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, "quantity: '"+quantity+"'")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", quantity, err, want)
		}
	}
}
