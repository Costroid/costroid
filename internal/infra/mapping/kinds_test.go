package mapping

import (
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
	if !slices.Equal(unpriced, want) {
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
