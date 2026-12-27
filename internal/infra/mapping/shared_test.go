package mapping

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Costroid/costroid/internal/infra/mappings"
)

// TestRankInRegionIsThePlaceTheEstimateGives answers the rank the input
// carries, and 1 for an input that carries none, as one resource alone is
// the first.
func TestRankInRegionIsThePlaceTheEstimateGives(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: "rank_in_region()"`)
	for rank, want := range map[int]string{0: "1", 1: "1", 6: "6"} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, Rank: rank})
		if err != nil {
			t.Fatal(err)
		}
		if got := parts[0].Quantity.String(); got != want {
			t.Errorf("rank %d: %s, want %s", rank, got, want)
		}
	}
}

// TestRankInRegionWithANameCountsAmongTheOnesThatStateTheSame asks for the
// rank and the first among the resources that state the same kind, and
// refuses a name the schema does not hold at the top level.
func TestRankInRegionWithANameCountsAmongTheOnesThatStateTheSame(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'first_in_region("kind")'}`, `quantity: 'rank_in_region("kind")'`)
	in := Input{Address: "example_disk.b", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744, Rank: 5, First: "example_disk.z"}
	for _, among := range []func(string) (int, string){nil, func(name string) (int, string) {
		if name != "kind" {
			t.Errorf("RankAmong(%q)", name)
		}
		return 2, "example_disk.a"
	}} {
		in.RankAmong = among
		parts, err := m.Evaluate(in)
		if err != nil {
			t.Fatal(err)
		}
		want := map[bool]string{true: "1 ", false: "2 example_disk.a"}[among == nil]
		if got := parts[0].Quantity.String() + " " + parts[0].Where["Kind"]; got != want {
			t.Errorf("ranks %q, want %q", got, want)
		}
	}
	if _, err := load(t, testMapping(`where: {Kind: '"x"'}`, `quantity: 'rank_in_region("nope")'`)); err == nil || !strings.Contains(err.Error(), "defines no top-level attribute nope") {
		t.Errorf("a name the schema does not hold: %v", err)
	}
}

// TestRankGroupIsWhatRankByAnswers reads rank_by for a resource: the text it
// answers, nothing when the file states none or the plan does not tell what it
// reads, and an expression that is no text does not load.
func TestRankGroupIsWhatRankByAnswers(t *testing.T) {
	with := func(rankBy string) (*Mapping, error) {
		set, err := load(t, strings.Replace(testMapping(`where: {Kind: '"x"'}`, `quantity: "rank_in_region()"`), "components:\n", rankBy+"components:\n", 1))
		if err != nil {
			return nil, err
		}
		m, _ := set.Lookup("example/cloud", "example_disk")
		return m, nil
	}
	for _, c := range []struct{ rankBy, after, unknown, want string }{
		{"rank_by: 'attr(\"kind\") + \"s\"'\n", `{"kind": "disk"}`, `{}`, "disks"},
		{"rank_by: 'attr(\"kind\") + \"s\"'\n", `{}`, `{"kind": true}`, ""},
		{"", `{"kind": "disk"}`, `{}`, ""},
	} {
		m, err := with(c.rankBy)
		if err != nil {
			t.Fatal(err)
		}
		if got := m.RankGroup(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, c.after, c.unknown)}); got != c.want {
			t.Errorf("%q of %s: %q, want %q", c.rankBy, c.after, got, c.want)
		}
	}
	if _, err := with("rank_by: \"1\"\n"); err == nil || !strings.Contains(err.Error(), "rank_by") {
		t.Errorf("a number: %v", err)
	}
	for _, alone := range []string{"rank_with: [example_disk_group]\n", "rank_by: attr(\"kind\")\nrank_with: [example_disk]\n"} {
		if _, err := with(alone); err == nil || !strings.Contains(err.Error(), "rank_with needs a rank_by") {
			t.Errorf("%q: %v", alone, err)
		}
	}
}

// TestTypesCountedTogetherNameEachOther holds rank_with to both ends: each type
// that a shipped mapping counts with its own has a mapping that counts that one
// too, so that both find the same first resource.
func TestTypesCountedTogetherNameEachOther(t *testing.T) {
	set, err := Load(mappings.Files, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, m := range set.byType {
		if len(m.RankWith) == 0 {
			continue
		}
		found++
		together := slices.Sorted(slices.Values(append([]string{m.Type}, m.RankWith...)))
		for _, name := range m.RankWith {
			other, mapped := set.byType[m.Provider+" "+name]
			if !mapped {
				t.Errorf("%s counts with %s, which has no mapping", m.Type, name)
			} else if got := slices.Sorted(slices.Values(append([]string{other.Type}, other.RankWith...))); !slices.Equal(got, together) {
				t.Errorf("%s counts %v together, and %s %v", m.Type, together, name, got)
			}
		}
	}
	if found == 0 {
		t.Error("no mapping counts another type with its own")
	}
}

// TestNumbersAnswersTheWholeNumbersOfAText reads a custom machine type's
// vCPUs and MiB, and leaves out every word that is not all digits.
func TestNumbersAnswersTheWholeNumbersOfAText(t *testing.T) {
	for kind, want := range map[string]string{
		"n2-custom-4-8192":     "2:8192",
		"custom-6-23040-ext":   "2:23040",
		"e2-standard-4":        "1:4",
		"e2-medium":            "0:0",
		"n2-custom--4x-0012-7": "2:7",
	} {
		m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'cel.bind(v, numbers(attr("kind"), "-"), v.size() == 0 ? 0 : v[v.size() - 1])'`)
		part := evaluate(t, m, `{"kind": "`+kind+`"}`, `{}`, nil)
		count := strings.SplitN(want, ":", 2)
		if part.Quantity.String() != count[1] {
			t.Errorf("%s: last number %s, want %s", kind, part.Quantity, count[1])
		}
		m = mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'numbers(attr("kind"), "-").size()'`)
		if part := evaluate(t, m, `{"kind": "`+kind+`"}`, `{}`, nil); part.Quantity.String() != count[0] {
			t.Errorf("%s: %s numbers, want %s", kind, part.Quantity, count[0])
		}
	}
}

// TestSumAddsWhatTheBlocksOfAListHold adds a number of each block up, none of
// an empty list, and refuses a list of texts and a sum no whole number holds.
func TestSumAddsWhatTheBlocksOfAListHold(t *testing.T) {
	m := mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'sum(values("block[].size"))'`)
	for after, want := range map[string]string{
		`{"block": [{"size": 3}, {"size": 4}, {"size": 5}]}`: "12",
		`{"block": []}`: "0",
	} {
		if part := evaluate(t, m, after, `{}`, nil); part.Quantity.String() != want || part.Quality != Complete {
			t.Errorf("%s: %s at %s, %q, want %s", after, part.Quantity, part.Quality, part.Unsupported, want)
		}
	}
	part := evaluate(t, m, `{"block": [{"size": 9223372036854775807}, {"size": 1}]}`, `{}`, nil)
	if !strings.Contains(part.Unsupported, "overflow") {
		t.Errorf("a sum too large: %s, %q", part.Quantity, part.Unsupported)
	}
	m = mustLoad(t, `where: {Kind: '"x"'}`, `quantity: 'sum(values("block[].subnet"))'`)
	if part := evaluate(t, m, `{"block": [{"subnet": "wide"}]}`, `{}`, nil); !strings.Contains(part.Unsupported, "sum reads whole numbers alone") {
		t.Errorf("a list of texts: %s, %q", part.Quantity, part.Unsupported)
	}
}

// sharedTables is a tables.yaml for the example provider, with the table
// and source fields given.
func sharedTables(sources, tables string) string {
	return "schema: costroid.mapping/v1\n" + sources + tables
}

const (
	sharedSource = `sources:
  - url: https://example.com/sizes
    retrieved: 2026-12-20
    for: the sizes
    quote: "a size"
`
	sharedSizes = `tables:
  sizes:
    description: Each kind's size.
    values:
      small: "10"
`
)

// TestASharedTableIsReadByEveryMappingOfTheProvider reads a table of
// tables.yaml from a mapping that does not declare it, refuses a mapping
// that declares a table of the same name, and refuses a tables.yaml without
// its sources or tables.
func TestASharedTableIsReadByEveryMappingOfTheProvider(t *testing.T) {
	files := func(shared, mapping string) fstest.MapFS {
		return fstest.MapFS{
			"example/schema.json":       {Data: []byte(testSchema)},
			"example/tables.yaml":       {Data: []byte(shared)},
			"example/example_disk.yaml": {Data: []byte(mapping)},
		}
	}
	text := testMapping(`where: {Kind: '"x"'}`, `quantity: 'int(table("sizes")[attr("kind")])'`)
	set, err := Load(files(sharedTables(sharedSource, sharedSizes), text), nil)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	if part := evaluate(t, m, `{"kind": "small"}`, `{}`, nil); part.Quantity.String() != "10" {
		t.Errorf("a shared table answers %s, want 10", part.Quantity)
	}
	clash := strings.Replace(text, "components:", sharedSizes+"components:", 1)
	for name, tc := range map[string]struct{ shared, mapping, want string }{
		"clash":      {sharedTables(sharedSource, sharedSizes), clash, "table sizes is also a table of tables.yaml"},
		"no source":  {sharedTables("", sharedSizes), text, "tables.yaml: needs its sources and at least one table"},
		"no table":   {sharedTables(sharedSource, ""), text, "tables.yaml: needs its sources and at least one table"},
		"bad source": {sharedTables(strings.Replace(sharedSource, "https://", "http://", 1), sharedSizes), text, "source http://example.com/sizes needs an https url"},
		"bad table":  {sharedTables(sharedSource, strings.Replace(sharedSizes, "Each kind's size.", "", 1)), text, "table sizes needs a name in lower-case words"},
		"bad schema": {strings.Replace(sharedTables(sharedSource, sharedSizes), "v1", "v0", 1), text, `tables.yaml: schema is "costroid.mapping/v0"`},
	} {
		if _, err := Load(files(tc.shared, tc.mapping), nil); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
}

// TestAMappingOfNoComponentNamesAPart loads a mapping that prices nothing when
// a not_priced entry says why, answers that entry with what brings its charge
// or as priced elsewhere, and refuses a mapping that has a note at most.
func TestAMappingOfNoComponentNamesAPart(t *testing.T) {
	text := func(entry string) string {
		whole := testMapping(`where: {Kind: '"x"'}`, `quantity: "1"`)
		return whole[:strings.Index(whole, "components:")] + "not_priced:\n  - name: nodes\n" + entry + "    reason: The pool prices them.\n"
	}
	for _, c := range []struct {
		entry            string
		elsewhere, byUse bool
	}{
		{entry: "    elsewhere: true\n", elsewhere: true},
		{entry: "    charge: fixed\n"},
		{entry: "    charge: use\n", byUse: true},
	} {
		set, err := load(t, text(c.entry))
		if err != nil {
			t.Fatal(err)
		}
		m, _ := set.Lookup("example/cloud", "example_disk")
		unpriced, err := m.Unpriced(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744})
		if err != nil {
			t.Fatal(err)
		}
		if len(unpriced) != 1 || unpriced[0].Elsewhere != c.elsewhere || unpriced[0].ByUse != c.byUse || unpriced[0].Name != "nodes" {
			t.Errorf("%q: unpriced %+v, want nodes, elsewhere %t, by use %t", c.entry, unpriced, c.elsewhere, c.byUse)
		}
	}
	if _, err := load(t, text("    note: true\n")); err == nil || !strings.Contains(err.Error(), "prices no component, and names no part that is not priced") {
		t.Errorf("a mapping that prices nothing: %v", err)
	}
}
