package mapping

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/plan"
)

func TestARulesPathMayGoThroughAnotherResource(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'ref_attr("pool > example_pool.network", "example_pool", "tier", "standard")'}`, `quantity: "1"`)
	parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
		Referenced: func(path, resourceType string) (plan.Object, bool) {
			return pool(t, `{"tier": "fast"}`, `{}`), path == "pool > example_pool.network" && resourceType == "example_pool"
		}})
	if err != nil {
		t.Fatal(err)
	}
	if kind := parts[0].Where["Kind"]; kind != "fast" {
		t.Errorf("Kind %q, want fast", kind)
	}
	// A list of texts can name several that lead to one, and a block names none.
	mustLoad(t, `where: {Kind: 'ref_state("pool > example_pool.subnets > example_pool.network", "example_pool", "tier")'}`, `quantity: "1"`)
	for path, want := range map[string]string{
		"block > example_pool.network":                       "no text attribute block that refers to a resource",
		"pool > example_pool.subnets > example_nope.network": "schema.json holds no type example_nope",
		"size > example_pool.network":                        "no text attribute size that refers to a resource",
		"pool > example_nope.network":                        "schema.json holds no type example_nope",
		"pool > example_pool.width":                          "no text attribute width that refers to a resource",
		"pool > example_pool":                                "no text attribute  that refers to a resource",
	} {
		if _, err := load(t, testMapping(`where: {Kind: 'ref_state("`+path+`", "example_pool", "tier")'}`, `quantity: "1"`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", path, err, want)
		}
	}
}

func TestSharedAndInPlanAskThePlan(t *testing.T) {
	m := mustLoad(t, `where: {Kind: 'shared("pool > example_pool", "example_disk", "pool", "zone", "example_pool", "network") ? "shared" : "own"'}`, `quantity: 'in_plan("example_pool")'`)
	for _, shared := range []bool{true, false} {
		parts, err := m.Evaluate(Input{Address: "example_disk.a", Type: "example_disk", After: object(t, `{}`, `{}`), MonthHours: 744,
			Shared: func(from, resourceType, path, through, other, otherPath string) bool {
				if got := strings.Join([]string{from, resourceType, path, through, other, otherPath}, ", "); got != "pool > example_pool, example_disk, pool, zone, example_pool, network" {
					t.Errorf("Shared(%s)", got)
				}
				return shared
			},
			OfType: func(resourceType string) []Other {
				if resourceType != "example_pool" {
					t.Errorf("OfType(%s)", resourceType)
				}
				return make([]Other, 3)
			}})
		if err != nil {
			t.Fatal(err)
		}
		if want := map[bool]string{true: "shared", false: "own"}[shared]; parts[0].Where["Kind"] != want || parts[0].Quantity.String() != "3" || parts[0].Quality != Complete {
			t.Errorf("shared %v: %+v", shared, parts[0])
		}
	}
	for call, want := range map[string]string{
		`shared("pool", "example_disk", "pool", "", "example_pool", "network")`:                         "takes a path and the type it leads to",
		`shared("size > example_pool", "example_disk", "pool", "", "example_pool", "network")`:          "no text attribute size that refers to a resource",
		`shared("", "example_nope", "pool", "", "example_pool", "network")`:                             "schema.json holds no type example_nope",
		`shared("", "example_disk", "size", "", "example_pool", "network")`:                             "no text attribute size of example_disk that refers to a resource",
		`shared("", "example_disk", "pool", "size", "example_pool", "network")`:                         "no text attribute size of example_disk that refers to a resource",
		`shared("", "example_disk", "pool", "", "example_pool", "width")`:                               "no text attribute width of example_pool that refers to a resource",
		`shared("", "example_disk or example_disk", "pool", "", "example_pool", "network")`:             "takes a path and a through for each of its types",
		`shared("", "example_disk or example_disk", "pool or size", " or ", "example_pool", "network")`: "no text attribute size of example_disk that refers to a resource",
		`in_plan("example_nope") > 0`: "schema.json holds no type example_nope",
	} {
		if _, err := load(t, testMapping(`where: {Kind: '`+call+` ? "a" : "b"'}`, `quantity: "1"`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", call, err, want)
		}
	}
}
