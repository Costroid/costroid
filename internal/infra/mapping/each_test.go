package mapping

import (
	"strings"
	"testing"
)

// blocksOf evaluates a mapping and answers each part as its name, quantity
// and quality, or why it has none.
func blocksOf(t *testing.T, m *Mapping, after, unknown string) string {
	t.Helper()
	parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, after, unknown), MonthHours: 744,
		Usage: func(string) (Value, bool) { return Value{}, false }})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, part := range parts {
		switch {
		case part.Unsupported != "":
			out = append(out, part.Component+": "+part.Unsupported)
		case part.NotSet != "":
			out = append(out, part.Component+": needs "+part.NotSet)
		default:
			out = append(out, part.Component+" "+part.Quantity.String()+" "+part.Quality.String())
		}
	}
	return strings.Join(out, "; ")
}

// TestAComponentWithEachIsPricedOnceForEveryBlock prices a disk's blocks one
// by one: the second says its number, one the condition leaves out keeps the
// others' numbers, one with a value the plan does not know is named alone,
// and what lowers the quality of the count lowers each part's.
func TestAComponentWithEachIsPricedOnceForEveryBlock(t *testing.T) {
	m := mustLoadLet(t, []string{`width: 'attr("block[each].size")'`},
		`each: {name: disk, blocks: 'attr("block", []).size()'}`, `when: 'attr("block[each].subnet", "") != "none"'`,
		`where: {Kind: '"x"'}`, `tier_minimum: "0"`, `tiers: [{from: "100", name: disk past 100}]`, `quantity: width`)
	for _, tc := range []struct{ after, unknown, want string }{
		{`{"block": []}`, `{}`, ""},
		{`{}`, `{}`, ""},
		{`{"block": [{"size": 10}]}`, `{}`, "disk 10 complete"},
		{`{"block": [{"size": 10}, {"size": 20, "subnet": "none"}, {"size": 130}]}`, `{}`, "disk 10 complete; disk 3 100 complete; disk 3 past 100 30 complete"},
		{`{"block": [{"size": 10}, {}]}`, `{"block": [{}, {"size": true}]}`, "disk 10 complete; disk 2: block[1].size is not known until apply, and the mapping gives no default"},
	} {
		if got := blocksOf(t, m, tc.after, tc.unknown); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.after, got, tc.want)
		}
	}
	m = mustLoad(t, `each: {name: disk, blocks: 'attr("size", 2)'}`, `where: {Kind: '"x" + string(attr("block[each].size", 0))'}`, `quantity: "1"`)
	if got, want := blocksOf(t, m, `{"block": []}`, `{"size": true}`), "disk 1 defaulted_attribute; disk 2 1 defaulted_attribute"; got != want {
		t.Errorf("a count from a default: %q, want %q", got, want)
	}
	m = mustLoad(t, `each: {name: disk, blocks: 'attr("block").size()'}`, `where: {Kind: '"x"'}`, `quantity: 'attr("block[each].size")'`)
	if got, want := blocksOf(t, m, `{}`, `{"block": true}`), "disk: block is not known until apply, and the mapping gives no default"; got != want {
		t.Errorf("a count the plan does not know: %q, want %q", got, want)
	}
	m = mustLoad(t, `each: {name: disk, blocks: usage("hours")}`, `where: {Kind: '"x"'}`, `quantity: 'attr("block[each].size")'`)
	if got, want := blocksOf(t, m, `{}`, `{}`), "disk: hours is not set in the usage file, and the price depends on it"; got != want {
		t.Errorf("a count no one gave: %q, want %q", got, want)
	}
}

// TestBlocksThatMayNotBeThereWaitInSilence prices the blocks of a list that is
// no path by their places, and says nothing of them while what decides their
// count waits for the apply.
func TestBlocksThatMayNotBeThereWaitInSilence(t *testing.T) {
	for optional, want := range map[string]string{
		"":                 "disk: kind decides, and is not known until apply",
		", optional: true": "",
	} {
		m := mustLoadLet(t, []string{`sizes: 'attr("kind", "") == "two" ? [10, 20] : []'`},
			`each: {name: disk, blocks: 'sizes.size()'`+optional+`}`, `where: {Kind: '"x"'}`, `quantity: 'int(sizes[place("[each]")])'`)
		if got, want := blocksOf(t, m, `{"kind": "two"}`, `{}`), "disk 10 complete; disk 2 20 complete"; got != want {
			t.Errorf("%q: %q, want %q", optional, got, want)
		}
		parts, err := m.Evaluate(Input{After: object(t, `{}`, `{"kind": true}`), MonthHours: 744, Refers: func(string) bool { return true }})
		if err != nil {
			t.Fatal(err)
		}
		var got string
		for _, part := range parts {
			got += part.Component + ": " + part.Unsupported
		}
		if got != want {
			t.Errorf("%q, not known: %q, want %q", optional, got, want)
		}
	}
}

// TestKnownLaterReadsTheBlockAPartIsPricedFor tells a size the apply tells
// from one the provider fills in, block by block.
func TestKnownLaterReadsTheBlockAPartIsPricedFor(t *testing.T) {
	m := mustLoad(t, `each: {name: disk, blocks: 'attr("block").size()'}`, `where: {Kind: '"x"'}`, `quantity: 'known_later("block[each].size") ? 1 : 2'`)
	parts, err := m.Evaluate(Input{
		After: object(t, `{"block": [{}, {}]}`, `{"block": [{"size": true}, {"size": true}]}`), MonthHours: 744,
		Refers: func(path string) bool { return path == "block[1].size" },
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 2 || parts[0].Quantity.String() != "2" || parts[1].Quantity.String() != "1" {
		t.Errorf("%+v; want the second alone known later", parts)
	}
}

func TestAPathWithEachIsRefusedWhereNoBlockIsMeant(t *testing.T) {
	where := `where: {Kind: '"x"'}`
	size := `quantity: 'attr("block[each].size")'`
	for _, tc := range []struct {
		fields []string
		want   string
	}{
		{[]string{where, size}, "only a component that states each has a block to read"},
		{[]string{where, `quantity: 'place("[each]")'`}, "only a component that states each has a block to read"},
		{[]string{`each: {name: disk, blocks: "2"}`, where, `quantity: "1"`}, "each: no expression reads a path with [each]"},
		{[]string{`each: {name: disk, blocks: 'attr("block[each].size")'}`, where, size}, "only a component that states each has a block to read"},
		{[]string{`each: {name: dis, blocks: "2"}`, where, size}, `the component's name does not start with "dis"`},
		{[]string{`each: {name: disk, blocks: "2"}`, where, size, `tier_minimum: "0"`, `tiers: [{from: "5", name: more disk}]`}, `"more disk" does not start with "disk"`},
		{[]string{`each: {name: disk, blocks: '"2"'}`, where, size}, "it must be a int"},
	} {
		if _, err := load(t, testMapping(tc.fields...)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: %v, want %q", tc.fields, err, tc.want)
		}
	}
	// A name reads the block of the part that reads it, and a part with none
	// is refused through any number of names.
	_, err := load(t, letMapping([]string{`size: 'attr("block[each].size")'`, `twice: size * 2`}, where, `quantity: twice`))
	if want := "only a component that states each"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("through names: %v, want %q", err, want)
	}
}
