package mapping

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/plan"
)

// TestRefAttrReadsANumberABoolAndAList reads a whole number, a bool and a
// list of the pool a disk refers to, each by the kind the pool's schema
// gives it: a value the plan knows comes back at full quality, one it does
// not know gives the default at defaulted_attribute, and a value of another
// kind leaves the part unpriced.
func TestRefAttrReadsANumberABoolAndAList(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'ref_attr("pool", "example_pool", "fast", false) ? "fast" : "slow"'}`,
		`quantity: 'ref_attr("pool", "example_pool", "width", 1) * ref_attr("pool", "example_pool", "zones", []).size()'`)
	resolved := func(object plan.Object) func(string, string) (plan.Object, bool) {
		return func(string, string) (plan.Object, bool) { return object, true }
	}
	for _, tc := range []struct {
		name, after, unknown string
		kind, quantity       string
		quality              Quality
		reason               string
	}{
		{"known", `{"fast": true, "width": 4, "zones": ["a", "b", "c"]}`, `{}`, "fast", "12", Complete, ""},
		{"not known", `{"fast": true, "width": 4}`, `{"zones": true}`, "fast", "0", DefaultedAttribute,
			"zones of the example_pool that pool refers to is not known until apply, so zones defaulted to []"},
		{"not set", `{"zones": ["a"]}`, `{}`, "slow", "1", DefaultedAttribute,
			"width of the example_pool that pool refers to is not set, so width defaulted to 1"},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
			Referenced: resolved(pool(t, tc.after, tc.unknown))})
		if err != nil {
			t.Fatal(err)
		}
		part := parts[0]
		reasons := strings.Join(append(part.Reasons, part.Unsupported), "; ")
		if part.Where["Kind"] != tc.kind || part.Quantity.String() != tc.quantity || part.Quality != tc.quality || tc.reason != "" && !strings.Contains(reasons, tc.reason) {
			t.Errorf("%s: Kind %q, quantity %s at %s, %q; want %q, %s at %s, %q", tc.name, part.Where["Kind"], part.Quantity, part.Quality, reasons, tc.kind, tc.quantity, tc.quality, tc.reason)
		}
	}
	parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
		Referenced: resolved(pool(t, `{"fast": "yes"}`, `{}`))})
	if err != nil {
		t.Fatal(err)
	}
	if want := "fast of the example_pool that pool refers to is not true or false"; parts[0].Unsupported != want {
		t.Errorf("a text where a bool is: %q, want %q", parts[0].Unsupported, want)
	}
}

// TestRefStateTellsANestedAttribute says what the plan tells of an
// attribute inside a block of the resource a path refers to: known, not
// known until apply, or not set.
func TestRefStateTellsANestedAttribute(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'ref_state("pool", "example_pool", "mode[0].kind")'}`, `quantity: "1"`)
	for want, referenced := range map[string]plan.Object{
		"known":   pool(t, `{"mode": [{"kind": "spot"}]}`, `{}`),
		"unknown": pool(t, `{"mode": [{}]}`, `{"mode": [{"kind": true}]}`),
		"unset":   pool(t, `{"mode": []}`, `{}`),
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
			Referenced: func(string, string) (plan.Object, bool) { return referenced, true }})
		if err != nil {
			t.Fatal(err)
		}
		if got := parts[0].Where["Kind"]; got != want || parts[0].Quality != Complete {
			t.Errorf("ref_state is %q at %s, want %q", got, parts[0].Quality, want)
		}
	}
}

// TestRefKnownLaterTellsAnApplysValueFromTheProviders is known_later of an
// attribute inside a block of the resource a path refers to.
func TestRefKnownLaterTellsAnApplysValueFromTheProviders(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'ref_known_later("pool", "example_pool", "mode[0].kind") ? "later" : "not later"'}`, `quantity: "1"`)
	known, unknown := pool(t, `{"mode": [{"kind": "spot"}]}`, `{}`), pool(t, `{"mode": [{}]}`, `{"mode": [{"kind": true}]}`)
	for _, test := range []struct {
		name       string
		referenced plan.Object
		held       bool
		refers     string
		want       string
	}{
		{"a value the apply tells", unknown, true, "mode[0].kind", "later"},
		{"a value the provider fills in", unknown, true, "", "not later"},
		{"a known value that refers to something", known, true, "mode[0].kind", "not later"},
		{"a pool that the plan does not hold", unknown, false, "mode[0].kind", "not later"},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
			Referenced: func(string, string) (plan.Object, bool) { return test.referenced, test.held },
			RefRefers:  func(_, _, attribute string) bool { return attribute == test.refers }})
		if err != nil {
			t.Fatal(err)
		}
		if got := parts[0].Where["Kind"]; got != test.want || parts[0].Quality != Complete {
			t.Errorf("%s: %q at %s, want %q", test.name, got, parts[0].Quality, test.want)
		}
	}
}

// TestRefCountCountsTheResourcesAnAttributeNames counts what the plan's
// RefCount answers, and 0 with no reader; an attribute that is neither a
// text nor a list is refused when the mapping loads.
func TestRefCountCountsTheResourcesAnAttributeNames(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'ref_count("pool", "example_pool")'`)
	for want, count := range map[string]func(string, string) int{
		"3": func(path, resourceType string) int {
			if path != "pool" || resourceType != "example_pool" {
				t.Errorf("RefCount(%q, %q)", path, resourceType)
			}
			return 3
		},
		"0": nil,
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, RefCount: count})
		if err != nil {
			t.Fatal(err)
		}
		if parts[0].Quantity.String() != want || parts[0].Quality != Complete {
			t.Errorf("ref_count: %s at %s, want %s", parts[0].Quantity, parts[0].Quality, want)
		}
	}
	for quantity, want := range map[string]string{
		`ref_count("size", "example_pool")`: "no text or list attribute size that refers to resources",
		`ref_count("pool", "example_nope")`: "schema.json holds no type example_nope",
	} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: '`+quantity+`'`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", quantity, err, want)
		}
	}
}

// TestRefNumbersListsANumberOfEachResource adds up what the resources an
// attribute names state, and leaves the part unpriced where one waits for the
// apply or holds a fraction. With no reader the list is empty.
func TestRefNumbersListsANumberOfEachResource(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'sum(ref_numbers("pool", "example_pool", "size"))'`)
	known, later, half := object(t, `{"size": 64}`, `{}`), object(t, `{}`, `{"size": true}`), object(t, `{"size": 0.5}`, `{}`)
	for _, c := range []struct {
		named      []plan.Object
		want, fail string
	}{
		{[]plan.Object{known, known, known}, "192", ""},
		{nil, "0", ""},
		{[]plan.Object{known, later}, "", "size of one example_pool that pool refers to is not known until apply"},
		{[]plan.Object{object(t, `{}`, `{}`)}, "", "size of one example_pool that pool refers to is not set"},
		{[]plan.Object{half}, "", "size of one example_pool that pool refers to is not a whole number"},
	} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, ReferencedAll: func(string, string) []plan.Object { return c.named }})
		if err != nil {
			t.Fatal(err)
		}
		if c.fail != "" {
			if !strings.Contains(parts[0].Unsupported, c.fail) {
				t.Errorf("%v: %q, want %q", c.named, parts[0].Unsupported, c.fail)
			}
			continue
		}
		if parts[0].Quantity.String() != c.want || parts[0].Quality != Complete {
			t.Errorf("ref_numbers: %s at %s, want %s", parts[0].Quantity, parts[0].Quality, c.want)
		}
	}
	if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: 'sum(ref_numbers("pool", "example_pool", "name"))'`)); err == nil || !strings.Contains(err.Error(), "no number attribute name of example_pool") {
		t.Errorf("a text: %v", err)
	}
}

// TestReferredByCountsTheItemsOfAList loads referred_by over a list of
// texts, as a NAT gateway's nat_ips, and refuses one over an attribute that
// is no list, in a block or not.
func TestReferredByCountsTheItemsOfAList(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'referred_by("example_pool", "disks[]", 0)'`)
	parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
		Referring: func(resourceType, path string) (int, bool) {
			if resourceType != "example_pool" || path != "disks[]" {
				t.Errorf("Referring(%q, %q)", resourceType, path)
			}
			return 2, true
		}})
	if err != nil {
		t.Fatal(err)
	}
	if parts[0].Quantity.String() != "2" {
		t.Errorf("referred_by over a list: %s, want 2", parts[0].Quantity)
	}
	for _, path := range []string{"width[]", "mode[].kind[]"} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: 'referred_by("example_pool", "`+path+`", 0)'`)); err == nil || !strings.Contains(err.Error(), "no text attribute "+path) {
			t.Errorf("%s: %v", path, err)
		}
	}
}

// notesMapping is testMapping with the not_priced entries given, each a
// YAML block of lines.
func notesMapping(entries ...string) string {
	return testMapping(`where: {Kind: '"x"'}`, `quantity: "1"`) + "not_priced:\n" + strings.Join(entries, "")
}

// TestANoteAndTheResourceThatPricesAPartAreTold reads a note, a part the
// first resource of the region prices, and a part a referrer prices: the
// note is marked as one, and each part priced elsewhere names the address
// that prices it, the first in address order, or none when the plan does
// not tell the references.
func TestANoteAndTheResourceThatPricesAPartAreTold(t *testing.T) {
	set, err := load(t, notesMapping(
		"  - name: discount\n    note: true\n    reason: A discount the estimate does not take off.\n",
		"  - name: shared\n    elsewhere: true\n    priced_on: first_in_region()\n    reason: The first prices it.\n",
		"  - name: used\n    elsewhere: true\n    priced_on: 'referrer(\"example_pool\", \"disks[]\")'\n    reason: The pool prices it.\n",
	))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	in := Input{Address: "example_disk.b", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, Rank: 2, First: "example_disk.a",
		ReferrerAddresses: func(resourceType, path string) ([]string, bool) {
			if resourceType != "example_pool" || path != "disks[]" {
				t.Errorf("ReferrerAddresses(%q, %q)", resourceType, path)
			}
			return []string{"example_pool.z", "example_pool.c"}, true
		}}
	unpriced, err := m.Unpriced(in)
	if err != nil {
		t.Fatal(err)
	}
	want := []Unpriced{
		{Name: "discount", Reason: "A discount the estimate does not take off.", Note: true},
		{Name: "shared", Reason: "The first prices it.", Elsewhere: true, On: "example_disk.a"},
		{Name: "used", Reason: "The pool prices it.", Elsewhere: true, On: "example_pool.c"},
	}
	if !reflect.DeepEqual(unpriced, want) {
		t.Errorf("unpriced %+v, want %+v", unpriced, want)
	}
	in.ReferrerAddresses = func(string, string) ([]string, bool) { return []string{"example_pool.c"}, false }
	if unpriced, err := m.Unpriced(in); err != nil || unpriced[2].On != "" {
		t.Errorf("references the plan does not tell name %q: %v", unpriced[2].On, err)
	}
}

// TestANoteIsNeverPricedElsewhere refuses an entry that is both a note and
// priced elsewhere, one that names the resource it is priced on and is not
// priced elsewhere, and a priced_on that is not a text.
func TestANoteIsNeverPricedElsewhere(t *testing.T) {
	for entry, want := range map[string]string{
		"  - name: both\n    note: true\n    elsewhere: true\n    reason: R.\n":                    "is a note, and a note is not priced elsewhere",
		"  - name: here\n    priced_on: first_in_region()\n    reason: R.\n":                       "names the resource it is priced on, and is not priced elsewhere",
		"  - name: number\n    elsewhere: true\n    priced_on: rank_in_region()\n    reason: R.\n": "priced_on",
	} {
		if _, err := load(t, notesMapping(entry)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", entry, err, want)
		}
	}
}

// TestAPartNotPricedSaysWhatBringsItsCharge reads whether each part a mapping
// does not price is charged for its use: as the entry states it, and without a
// charge, where every resource of the type has the part or its when reads the
// usage file. A note and a part priced elsewhere state none, and no other word
// is one.
func TestAPartNotPricedSaysWhatBringsItsCharge(t *testing.T) {
	set, err := load(t, notesMapping(
		"  - name: every one\n    reason: R.\n",
		"  - name: every one at a fixed price\n    charge: fixed\n    reason: R.\n",
		"  - name: a setting\n    when: \"true\"\n    reason: R.\n",
		"  - name: a setting for use\n    when: \"true\"\n    charge: use\n    reason: R.\n",
		"  - name: a note\n    note: true\n    reason: R.\n",
	))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	unpriced, err := m.Unpriced(Input{Address: "example_disk.b", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744})
	if err != nil {
		t.Fatal(err)
	}
	var byUse []string
	for _, part := range unpriced {
		if part.ByUse {
			byUse = append(byUse, part.Name)
		}
	}
	if want := []string{"every one", "a setting for use"}; len(unpriced) != 5 || !slices.Equal(byUse, want) {
		t.Errorf("of %d parts, %q are charged for their use, want %q", len(unpriced), byUse, want)
	}
	for entry, want := range map[string]string{
		"  - name: other\n    charge: monthly\n    reason: R.\n":                  `charge "monthly" is not use or fixed`,
		"  - name: noted\n    note: true\n    charge: use\n    reason: R.\n":      "states a charge",
		"  - name: there\n    elsewhere: true\n    charge: use\n    reason: R.\n": "states a charge",
	} {
		if _, err := load(t, notesMapping(entry)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", entry, err, want)
		}
	}
}

// TestValuesListsWhatTheBlocksOfAListHold lists an attribute of each block
// of a list in the plan's order, leaves out the blocks that do not set it,
// and fails the part on a block or a value the plan does not know.
func TestValuesListsWhatTheBlocksOfAListHold(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'values("block[].size").size() * 100 + (values("block[].size").exists(s, s < 10) ? 1 : 0)'`)
	for _, tc := range []struct{ name, after, unknown, quantity, unsupported string }{
		{"each block", `{"block": [{"size": 30}, {"size": 5}]}`, `{}`, "201", ""},
		{"a block that sets none", `{"block": [{"size": 30}, {"size": null}, {}]}`, `{}`, "100", ""},
		{"no blocks", `{}`, `{}`, "0", ""},
		{"a value not known", `{"block": [{"size": 30}, {}]}`, `{"block": [{}, {"size": true}]}`, "", "block[1].size is not known until apply"},
		{"a list not known", `{}`, `{"block": true}`, "", "block is not known until apply"},
	} {
		parts, err := m.Evaluate(Input{After: object(t, tc.after, tc.unknown), MonthHours: 744})
		if err != nil {
			t.Fatal(err)
		}
		if part := parts[0]; tc.unsupported == "" && (part.Quantity.String() != tc.quantity || part.Quality != Complete) || !strings.Contains(part.Unsupported, tc.unsupported) {
			t.Errorf("%s: %s at %s, %q; want %s, %q", tc.name, part.Quantity, part.Quality, part.Unsupported, tc.quantity, tc.unsupported)
		}
	}
	for _, path := range []string{"size", "block[].nope", "mode[].kind"} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: 'values("`+path+`").size()'`)); err == nil || !strings.Contains(err.Error(), "in a list of blocks at "+path) {
			t.Errorf("values(%q): %v", path, err)
		}
	}
}

// TestQuantitiesAddsUpWhatTheContainersAskFor adds up the quantities of a
// map's key over the blocks of a list, exactly and rounded up to whole
// units, with the default for a block that states none. A value only the
// apply tells fails the part when the configuration gives it, and a text
// that is no quantity always does.
func TestQuantitiesAddsUpWhatTheContainersAskFor(t *testing.T) {
	refers := func(path string) bool { return path == "block[0].limits" }
	for _, tc := range []struct {
		name, after, unknown, unit string
		refers                     func(string) bool
		quantity, unsupported      string
	}{
		{"thousandths", `{"block": [{"limits": {"cpu": "1500m"}}, {"limits": {"cpu": "0.25"}}]}`, `{}`, "m", nil, "1750", ""},
		{"a block with no key", `{"block": [{"limits": {"cpu": "2"}}, {"limits": {"memory": "1Gi"}}, {"limits": null}, {}]}`, `{}`, "m", nil, "3500", ""},
		{"no blocks", `{"block": []}`, `{}`, "m", nil, "0", ""},
		{"powers of 1,024", `{"block": [{"limits": {"cpu": "1Gi"}}, {"limits": {"cpu": "1Mi"}}, {"limits": {"cpu": "1Ki"}}]}`, `{}`, "Ki", nil, "1049601", ""},
		{"powers of 1,000, rounded up", `{"block": [{"limits": {"cpu": "256M"}}, {"limits": {"cpu": "1k"}}]}`, `{}`, "Ki", nil, "250001", ""},
		{"the largest", `{"block": [{"limits": {"cpu": "1G"}}, {"limits": {"cpu": "1T"}}, {"limits": {"cpu": "1Ti"}}]}`, `{}`, "Ki", nil, "2051280887", ""},
		{"a map the provider fills in", `{"block": [{}]}`, `{"block": [{"limits": true}]}`, "m", func(string) bool { return false }, "500", ""},
		{"a map not known", `{"block": [{}]}`, `{"block": [{"limits": true}]}`, "m", refers, "", "block[0].limits.cpu is not known until apply"},
		{"a list not known", `{}`, `{"block": true}`, "m", nil, "", "block is not known until apply"},
		{"a text that is none", `{"block": [{"limits": {"cpu": "512 MB"}}]}`, `{}`, "Ki", nil, "", `"512 MB" is not a quantity such as 500m or 512Mi`},
		{"a negative one", `{"block": [{"limits": {"cpu": "-1"}}]}`, `{}`, "m", nil, "", `"-1" is not a quantity`},
	} {
		m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'quantities("block[].limits.cpu", "500m", "`+tc.unit+`")'`)
		parts, err := m.Evaluate(Input{After: object(t, tc.after, tc.unknown), MonthHours: 744, Refers: tc.refers})
		if err != nil {
			t.Fatal(err)
		}
		if part := parts[0]; tc.unsupported == "" && (part.Quantity.String() != tc.quantity || part.Quality != Complete) || !strings.Contains(part.Unsupported, tc.unsupported) || tc.unsupported == "" && part.Unsupported != "" {
			t.Errorf("%s: %s at %s, %q; want %s, %q", tc.name, part.Quantity, part.Quality, part.Unsupported, tc.quantity, tc.unsupported)
		}
	}
	for arguments, want := range map[string]string{
		`"tags.cpu", "1", "m"`:           "no text, number or map in one list of blocks at tags.cpu",
		`"block[].nope", "1", "m"`:       "no text, number or map in one list of blocks at block[].nope",
		`"block", "1", "m"`:              "no text, number or map in one list of blocks at block",
		`"block[].limits.cpu", "x", "m"`: "x is not a quantity",
		`"block[].limits.cpu", "1", "M"`: "adds up in m or Ki, not M",
	} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: 'quantities(`+arguments+`)'`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("quantities(%s): %v, want %q", arguments, err, want)
		}
	}
}

// TestQuantitiesAddsUpAnAttributeOfEachBlock adds up a number and a text
// that are attributes of the blocks, and fails a part on one only the apply
// tells.
func TestQuantitiesAddsUpAnAttributeOfEachBlock(t *testing.T) {
	for _, tc := range []struct{ path, unit, after, unknown, quantity, unsupported string }{
		{"block[].size", "m", `{"block": [{"size": 0.25}, {"size": 1.5}, {}]}`, `{}`, "2250", ""},
		{"block[].subnet", "Ki", `{"block": [{"subnet": "0.5Gi"}, {"subnet": "2Gi"}]}`, `{}`, "2621440", ""},
		{"block[].size", "m", `{"block": [{"size": 1}, {}]}`, `{"block": [{}, {"size": true}]}`, "", "block[1].size is not known until apply"},
	} {
		m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'quantities("`+tc.path+`", "500m", "`+tc.unit+`")'`)
		parts, err := m.Evaluate(Input{After: object(t, tc.after, tc.unknown), MonthHours: 744, Refers: func(path string) bool { return path == "block[1].size" }})
		if err != nil {
			t.Fatal(err)
		}
		if part := parts[0]; tc.unsupported == "" && part.Quantity.String() != tc.quantity || !strings.Contains(part.Unsupported, tc.unsupported) || tc.unsupported == "" && part.Unsupported != "" {
			t.Errorf("%s: %s, %q; want %s, %q", tc.path, part.Quantity, part.Unsupported, tc.quantity, tc.unsupported)
		}
	}
}

// TestARegionThatStandsInForAPlaceNotKnownIsADefault reads the provider's
// region in place of a zone or region the configuration sets and the plan
// does not know. One the configuration leaves out is the provider's own.
func TestARegionThatStandsInForAPlaceNotKnownIsADefault(t *testing.T) {
	m := mustLoad(t, `location: region()`, `where: {Kind: '"x"'}`, `quantity: '1'`)
	for _, tc := range []struct {
		name, after, unknown, set, reason string
	}{
		{"a zone not known", `{}`, `{"zone": true}`, "zone", "zone is not known until apply, so the region defaulted to north-1, the provider's"},
		{"a location not known", `{}`, `{"location": true}`, "location", "location is not known until apply"},
		{"a region known", `{"region": "north-1"}`, `{"zone": true}`, "zone", ""},
		{"a zone known", `{"zone": "north-1-a"}`, `{}`, "zone", ""},
		{"a zone the provider fills in", `{}`, `{"zone": true}`, "", ""},
	} {
		parts, err := m.Evaluate(Input{After: object(t, tc.after, tc.unknown), MonthHours: 744, Region: "north-1", Refers: func(path string) bool { return path == tc.set }})
		if err != nil {
			t.Fatal(err)
		}
		part, want := parts[0], Complete
		if tc.reason != "" {
			want = DefaultedAttribute
		}
		if part.Quality != want || part.Location != "north-1" || !strings.Contains(strings.Join(part.Reasons, ", "), tc.reason) {
			t.Errorf("%s: %s in %q, %v; want %s, %q", tc.name, part.Quality, part.Location, part.Reasons, want, tc.reason)
		}
	}
}

func TestKnownLaterTellsAnApplysValueFromTheProviders(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'known_later("size") ? 1 : known_later("tags[\"minScale\"]") ? 2 : 3'`)
	for _, test := range []struct{ name, after, unknown, refers, want string }{
		{"a value the apply tells", `{}`, `{"size": true}`, "size", "1"},
		{"a value the provider fills in", `{}`, `{"size": true}`, "", "3"},
		{"a known value that refers to something", `{"size": 5}`, `{}`, "size", "3"},
		{"a key the apply tells", `{}`, `{"tags": true}`, "tags", "2"},
		{"a map the provider fills in", `{}`, `{"tags": true}`, "", "3"},
	} {
		in := Input{After: object(t, test.after, test.unknown), MonthHours: 744, Refers: func(path string) bool { return path == test.refers }}
		parts, err := m.Evaluate(in)
		if err != nil {
			t.Fatal(err)
		}
		if parts[0].Quantity.String() != test.want || parts[0].Quality != Complete {
			t.Errorf("%s: %s at %s, %q; want %s", test.name, parts[0].Quantity, parts[0].Quality, parts[0].Unsupported, test.want)
		}
	}
	for path, want := range map[string]string{`sise`: "no attribute sise", `zone[\"a\"]`: "no attribute zone"} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: 'known_later("`+path+`") ? 1 : 2'`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", path, err)
		}
	}
}

// TestAttrReadsTheKeyOfAMapAsAText reads a key that holds dots and a slash,
// a number as the text it is written as, and falls back when the map has no
// such key. A key of what is no map fails the load.
func TestAttrReadsTheKeyOfAMapAsAText(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'int(attr("tags[\"run.example.com/minScale\"]", "7"))'`)
	for after, want := range map[string]string{
		`{"tags": {"run.example.com/minScale": "3"}}`: "3",
		`{"tags": {"run.example.com/minScale": 4}}`:   "4",
		`{"tags": {"run.example.com": "5"}}`:          "7",
		`{}`:                                          "7",
	} {
		parts, err := m.Evaluate(Input{After: object(t, after, `{}`), MonthHours: 744})
		if err != nil {
			t.Fatal(err)
		}
		if parts[0].Quantity.String() != want || parts[0].Quality != Complete {
			t.Errorf("%s: %s at %s, %q; want %s", after, parts[0].Quantity, parts[0].Quality, parts[0].Unsupported, want)
		}
	}
	if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: 'int(attr("zone[\"a\"]", "7"))'`)); err == nil || !strings.Contains(err.Error(), "no attribute zone") {
		t.Errorf("a key of a text: %v", err)
	}
}

// TestThousandthsReadsANumberWithAFraction reads a number of the plan
// exactly, in thousandths, and fails the part on one that is not set, not
// known or finer than a thousandth.
func TestThousandthsReadsANumberWithAFraction(t *testing.T) {
	for _, tc := range []struct{ after, unknown, quantity, unsupported string }{
		{`{"size": 0.5}`, `{}`, "500", ""},
		{`{"size": 2}`, `{}`, "2000", ""},
		{`{"size": 1.125}`, `{}`, "1125", ""},
		{`{"size": 7.5e-1}`, `{}`, "750", ""},
		{`{"size": 0.0005}`, `{}`, "", "0.0005 is not a whole number of thousandths"},
		{`{}`, `{}`, "", "size is not set in the plan"},
		{`{}`, `{"size": true}`, "", "size is not known until apply"},
	} {
		parts, err := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'thousandths("size")'`).Evaluate(Input{After: object(t, tc.after, tc.unknown), MonthHours: 744})
		if err != nil {
			t.Fatal(err)
		}
		if part := parts[0]; tc.unsupported == "" && (part.Quantity.String() != tc.quantity || part.Quality != Complete || part.Unsupported != "") || !strings.Contains(part.Unsupported, tc.unsupported) {
			t.Errorf("%s: %s at %s, %q; want %s, %q", tc.after, part.Quantity, part.Quality, part.Unsupported, tc.quantity, tc.unsupported)
		}
	}
	for _, path := range []string{"zone", "nope", "block"} {
		if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: 'thousandths("`+path+`")'`)); err == nil || !strings.Contains(err.Error(), "no number at "+path) {
			t.Errorf("thousandths(%q): %v", path, err)
		}
	}
}
