package mapping

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Costroid/costroid/internal/infra/mappings"
)

const testFree = `schema: costroid.mapping/v1
provider: example/cloud
provider_version: 1.0.0
groups:
  - source:
      url: https://example.com/network
      retrieved: 2026-12-21
      for: a network is free
      quote: "Networks are free."
    unless: [fast, size, mode, note]
    types: [example_network, example_route]
  - source:
      url: https://example.com/disk
      retrieved: 2026-12-21
      for: a snapshot is billed on its disk
      quote: "A snapshot is part of the disk."
    part_of: example_disk
    types: [example_snapshot]
`

// TestAFreeTypeIsListedOnceWithThePageThatSaysSo reads a free.yaml and
// refuses one that leaves out what makes its claim checkable.
func TestAFreeTypeIsListedOnceWithThePageThatSaysSo(t *testing.T) {
	load := func(free string) (*Set, error) {
		return Load(fstest.MapFS{
			"example/schema.json":       {Data: []byte(testSchema)},
			"example/free.yaml":         {Data: []byte(free)},
			"example/example_disk.yaml": {Data: []byte(testMapping(`where: {Kind: '"x"'}`, `quantity: "1"`))},
		})
	}
	set, err := load(testFree)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ kind, page, partOf string }{
		{"example_network", "https://example.com/network", ""},
		{"example_route", "https://example.com/network", ""},
		{"example_snapshot", "https://example.com/disk", "example_disk"},
	} {
		if free, ok := set.Free("example/cloud", c.kind); !ok || free.Source.URL != c.page || free.PartOf != c.partOf {
			t.Errorf("%s: %+v, %v", c.kind, free, ok)
		}
	}
	both, err := load(strings.Replace(testFree, "example_route", "example_disk", 1))
	if err != nil {
		t.Fatal(err)
	}
	_, isFree := both.Free("example/cloud", "example_disk")
	if _, mapped := both.Lookup("example/cloud", "example_disk"); !isFree || !mapped {
		t.Errorf("a type with an attribute that turns a charge on: free %v, mapped %v, want both", isFree, mapped)
	}
	for _, other := range [][2]string{{"example/cloud", "example_disk"}, {"example/cloud", "example_other"}, {"another/cloud", "example_network"}} {
		if free, ok := set.Free(other[0], other[1]); ok {
			t.Errorf("%v is free: %+v", other, free)
		}
	}
	replace := func(from, to string) string {
		if !strings.Contains(testFree, from) {
			t.Fatalf("the test's free.yaml holds no %q", from)
		}
		return strings.Replace(testFree, from, to, 1)
	}
	for name, c := range map[string]struct{ free, want string }{
		"schema":        {replace("mapping/v1", "mapping/v0"), `schema is "costroid.mapping/v0"`},
		"provider":      {replace("example/cloud", "example/other"), "is not the provider of schema.json"},
		"version":       {replace("1.0.0", "1.0.1"), "is not the provider of schema.json"},
		"no group":      {testFree[:strings.Index(testFree, "  - source")], "lists no type"},
		"no quote":      {replace(`"Networks are free."`, `""`), "the words that say the types have no charge"},
		"no page":       {replace("https://example.com/network", "example.com"), "needs an https url"},
		"no types":      {replace("[example_network, example_route]", "[]"), "lists no type"},
		"not a type":    {replace("example_route", "Example-Route"), `"Example-Route" is not a resource type`},
		"twice":         {replace("example_snapshot", "example_network"), "lists example_network twice"},
		"mapped":        {strings.Replace(testFree, "[example_snapshot]", "[example_disk]", 1), "example_disk is free here with no attribute that turns a charge on, and a mapping prices it"},
		"part of none":  {replace("part_of: example_disk", "part_of: example_pool"), "no mapping prices example_pool"},
		"unknown field": {replace("part_of", "partof"), "field partof not found"},
	} {
		if _, err := load(c.free); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

// TestAnAttributeTurnsAChargeOnOnlyWhenThePlanSetsIt tells a value the
// configuration gives from an empty one and from one the provider fills in.
func TestAnAttributeTurnsAChargeOnOnlyWhenThePlanSetsIt(t *testing.T) {
	free := Free{unless: []string{"fast", "size", "mode", "note", "tier=Advanced", "options[0].export=ENABLED", "arn~:bus/"}}
	for _, c := range []struct{ after, unknown, want string }{
		{`{}`, `{}`, ""},
		{`{"fast": false, "size": null, "mode": [], "note": "None"}`, `{}`, ""},
		{`{"note": ""}`, `{"fast": true, "mode": true}`, ""},
		{`{"fast": true}`, `{}`, "fast is set"},
		{`{"size": 1}`, `{}`, "size is set"},
		{`{"mode": [{"kind": "a"}]}`, `{}`, "mode is set"},
		{`{"note": "A1"}`, `{}`, "note is set"},
		{`{"tier": "Standard", "options": [{"export": "DISABLED"}]}`, `{}`, ""},
		{`{"options": []}`, `{"tier": true}`, ""},
		{`{"options": [{}]}`, `{"options": [{"export": true}]}`, ""},
		{`{"tier": "Advanced"}`, `{}`, "tier is Advanced"},
		{`{"options": [{"export": "ENABLED"}]}`, `{}`, "options[0].export is ENABLED"},
		{`{"arn": "arn:queue/a"}`, `{}`, ""},
		{`{"arn": 7}`, `{"tier": true}`, ""},
		{`{"arn": "arn:bus/a"}`, `{}`, "arn holds :bus/"},
	} {
		if got := free.Charged(object(t, c.after, c.unknown)); got != c.want {
			t.Errorf("%s with %s unknown: %q, want %q", c.after, c.unknown, got, c.want)
		}
	}
}

// TestAChargeWaitsForTheApplyOnlyWhereTheConfigurationGivesIt tells an
// unknown value that comes from another resource from one the provider fills
// in, which turns nothing on.
func TestAChargeWaitsForTheApplyOnlyWhereTheConfigurationGivesIt(t *testing.T) {
	free := Free{unless: []string{"fast", "tier=Advanced", "arn~:bus/"}}
	for _, c := range []struct {
		after, unknown, refers string
		want                   bool
	}{
		{`{}`, `{}`, "tier", false},
		{`{}`, `{"tier": true}`, "", false},
		{`{"tier": "Standard"}`, `{}`, "tier", false},
		{`{}`, `{"tier": true}`, "tier", true},
		{`{}`, `{"arn": true}`, "arn", true},
		{`{}`, `{"fast": true}`, "fast", true},
		{`{}`, `{"fast": true}`, "tier", false},
	} {
		if got := free.Waits(object(t, c.after, c.unknown), func(path string) bool { return path == c.refers }); got != c.want {
			t.Errorf("%s with %s unknown, %q given: %v, want %v", c.after, c.unknown, c.refers, got, c.want)
		}
	}
}

// TestTheBetaProvidersFreeTypesAreGoogles reads a type of the google-beta
// provider as Google's.
func TestTheBetaProvidersFreeTypesAreGoogles(t *testing.T) {
	set, err := Load(mappings.Files)
	if err != nil {
		t.Fatal(err)
	}
	for _, provider := range []string{"hashicorp/google", "hashicorp/google-beta"} {
		if _, ok := set.Free(provider, "google_service_account"); !ok {
			t.Errorf("%s: a service account is not free", provider)
		}
	}
}
