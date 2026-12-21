package mapping

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
)

// letMapping is testMapping with the let names given, each a YAML line.
func letMapping(let []string, fields ...string) string {
	return strings.Replace(testMapping(fields...), "components:\n", "let:\n  "+strings.Join(let, "\n  ")+"\ncomponents:\n", 1)
}

func mustLoadLet(t *testing.T, let []string, fields ...string) *Mapping {
	t.Helper()
	set, err := load(t, letMapping(let, fields...))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	return m
}

// TestALetNameReadsAsItsExpressionWrittenOut prices one disk through names,
// in any order and one through another, and through the expressions
// themselves: the part is the same, its quality and its reasons included.
func TestALetNameReadsAsItsExpressionWrittenOut(t *testing.T) {
	named := mustLoadLet(t, []string{
		`count: 'big ? size * 2 : size'`,
		`size: 'attr("size", 7)'`,
		`big: 'kind == "big"'`,
		`kind: 'attr("kind", "small")'`,
	}, `when: 'size > 0'`, `where: {Kind: kind}`, `quantity: 'count + usage("hours", 1)'`)
	written := mustLoad(t, `when: 'attr("size", 7) > 0'`, `where: {Kind: 'attr("kind", "small")'}`,
		`quantity: '(attr("kind", "small") == "big" ? attr("size", 7) * 2 : attr("size", 7)) + usage("hours", 1)'`)
	for _, tc := range []struct{ after, unknown, quantity string }{
		{`{"size": 10, "kind": "big"}`, `{}`, "21"},
		{`{"size": 10}`, `{"kind": true}`, "11"},
		{`{}`, `{"size": true, "kind": true}`, "8"},
	} {
		got, want := evaluate(t, named, tc.after, tc.unknown, nil), evaluate(t, written, tc.after, tc.unknown, nil)
		if got.Quantity.String() != tc.quantity || got.Where["Kind"] != want.Where["Kind"] || got.Quality != want.Quality || strings.Join(got.Reasons, "; ") != strings.Join(want.Reasons, "; ") {
			t.Errorf("%s: %s of %q at %s, %q; want %s of %q at %s, %q", tc.after, got.Quantity, got.Where["Kind"], got.Quality, got.Reasons, tc.quantity, want.Where["Kind"], want.Quality, want.Reasons)
		}
	}
}

// TestALetNameNoExpressionReachesLowersNoQuality states a name whose value
// the plan does not know: a part that does not come to it is complete, and
// one that does is not priced, with the reason the attribute gives.
func TestALetNameNoExpressionReachesLowersNoQuality(t *testing.T) {
	m := mustLoadLet(t, []string{`size: 'attr("size")'`}, `where: {Kind: '"x"'}`, `quantity: 'attr("kind") == "fixed" ? 5 : size'`)
	if part := evaluate(t, m, `{"kind": "fixed"}`, `{"size": true}`, nil); part.Quality != Complete || part.Quantity.String() != "5" {
		t.Errorf("a name not reached: %s at %s, %q", part.Quantity, part.Quality, part.Reasons)
	}
	part := evaluate(t, m, `{"kind": "sized"}`, `{"size": true}`, nil)
	if want := "size is not known until apply, and the mapping gives no default"; part.Unsupported != want {
		t.Errorf("a name the plan does not know: %q, want %q", part.Unsupported, want)
	}
	m = mustLoadLet(t, []string{`width: '{"small": 1}[attr("kind")]'`}, `where: {Kind: '"x"'}`, `quantity: width`)
	if part := evaluate(t, m, `{"kind": "wide"}`, `{}`, nil); !strings.Contains(part.Unsupported, "no such key: wide") {
		t.Errorf("a name that fails: %s at %s, %q", part.Quantity, part.Quality, part.Unsupported)
	}
}

// TestAFixedChargeThePlanDoesNotTellIsNotCostByUse asks whether a disk of a
// size of 0 costs by its use alone: a size the plan does not know may be
// another, though the expression gives a default for it.
func TestAFixedChargeThePlanDoesNotTellIsNotCostByUse(t *testing.T) {
	set, err := load(t, strings.Replace(testMapping(`where: {Kind: '"x"'}`, `quantity: usage("hours")`), "components:\n", "by_use: 'attr(\"size\", 0) == 0'\ncomponents:\n", 1))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	for _, tc := range []struct {
		after, unknown string
		want           bool
	}{
		{`{"size": 0}`, `{}`, true},
		{`{}`, `{}`, true},
		{`{"size": 5}`, `{}`, false},
		{`{}`, `{"size": true}`, false},
	} {
		if got, err := m.OnlyByUse(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, tc.after, tc.unknown), Usage: func(string) (Value, bool) { return Value{}, false }}); err != nil || got != tc.want {
			t.Errorf("%s, unknown %s: %v, %v", tc.after, tc.unknown, got, err)
		}
	}
}

// TestByUseReadsALetName states by_use through a name: it answers as the
// expression written out would, it counts as reading the name, and a value
// the plan does not know says no.
func TestByUseReadsALetName(t *testing.T) {
	text := strings.Replace(letMapping([]string{`idle: 'attr("kind") == "idle"'`}, `where: {Kind: '"x"'}`, `quantity: '1'`),
		"let:\n", "by_use: idle\nlet:\n", 1)
	set, err := load(t, text)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := set.Lookup("example/cloud", "example_disk")
	for _, tc := range []struct {
		after, unknown string
		want           bool
	}{
		{`{"kind": "idle"}`, `{}`, true},
		{`{"kind": "busy"}`, `{}`, false},
		{`{}`, `{"kind": true}`, false},
	} {
		got, err := m.OnlyByUse(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, tc.after, tc.unknown), MonthHours: 744,
			Usage: func(string) (Value, bool) { return Value{}, false }})
		if err != nil || got != tc.want {
			t.Errorf("%s, unknown %s: %v, %v; want %v", tc.after, tc.unknown, got, err, tc.want)
		}
	}
}

// TestALetNameOfAUsageKeyKeepsItsFraction reads a usage number with a
// fraction through a name, and through a name of that name, as a quantity on
// its own, and leaves a key no one gave out by its name.
func TestALetNameOfAUsageKeyKeepsItsFraction(t *testing.T) {
	m := mustLoadLet(t, []string{`hours: 'usage("hours")'`, `all: hours`}, `where: {Kind: '"x"'}`, `quantity: all`)
	stated, err := decimal.Parse("1.25")
	if err != nil {
		t.Fatal(err)
	}
	if part := evaluate(t, m, `{}`, `{}`, map[string]Value{"hours": {Number: &stated, From: "example_disk.a"}}); part.Quantity.String() != "1.25" || part.Quality != AssumedUsage {
		t.Errorf("a fraction through a name: %s at %s, %q", part.Quantity, part.Quality, part.Unsupported)
	}
	if part := evaluate(t, m, `{}`, `{}`, nil); part.NotSet != "hours" {
		t.Errorf("a key no one gave: %q, want hours", part.NotSet)
	}
}

// TestALetNameReadForAnUnsoldSentenceCountsForTheQuantity reads one name in
// the sentence that names the part, which changes no quality, and in the
// quantity after it, which does.
func TestALetNameReadForAnUnsoldSentenceCountsForTheQuantity(t *testing.T) {
	m := mustLoadLet(t, []string{`size: 'attr("size", 7)'`}, `where: {Kind: '"x"'}`, `unsold: '"a disk of " + string(size)'`, `quantity: size`)
	part := evaluate(t, m, `{}`, `{"size": true}`, nil)
	if part.Unsold != "a disk of 7" || part.Quality != DefaultedAttribute || part.Quantity.String() != "7" {
		t.Errorf("%q, %s at %s, %q", part.Unsold, part.Quantity, part.Quality, part.Reasons)
	}
}

func TestALetThatIsUnusedLoopsOrHidesANameIsRefusedAtLoad(t *testing.T) {
	where := `where: {Kind: '"x"'}`
	for _, tc := range []struct {
		let      []string
		quantity string
		want     string
	}{
		{[]string{`size: 'attr("size")'`}, `1`, `let size: no expression reads it`},
		{[]string{`a: b`, `b: c + 1`, `c: a`}, `a`, `let a reads itself: a, b, c, a`},
		{[]string{`a: a + 1`}, `a`, `let a reads itself: a, a`},
		{[]string{`Size: "1"`}, `1`, `let "Size" needs a name in lower-case words joined by _`},
		{[]string{`in: "1"`}, `1`, `let in: CEL keeps the word for itself`},
		{[]string{`int: "1"`}, `1`, `let int: CEL has a type of that name`},
		{[]string{`a: '1 +'`}, `a`, `let a: `},
		{[]string{`a: 'attr("nope")'`}, `a`, `the provider's schema defines no attribute nope`},
		{[]string{`a: '"ten"'`}, `a`, `is a string, and it must be a int`},
		{[]string{`a: "1"`}, `cel.bind(a, 2, a)`, `it gives a a value of its own, and a is a name let states`},
		{[]string{`a: "1"`, `b: '[1].map(a, a * 2).size()'`}, `a + b`, `let b: it gives a a value of its own`},
		{[]string{`a: 'sku_attr("disk", "size")'`}, `a`, `no component before it has that name`},
	} {
		_, err := load(t, letMapping(tc.let, where, `quantity: '`+tc.quantity+`'`))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: %v, want %q", tc.let, err, tc.want)
		}
	}
}
