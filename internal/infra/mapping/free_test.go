package mapping

import (
	"os"
	"regexp"
	"strconv"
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
		}, nil)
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
		after, unknown, refers, want string
	}{
		{`{}`, `{}`, "tier", ""},
		{`{}`, `{"tier": true}`, "", ""},
		{`{"tier": "Standard"}`, `{}`, "tier", ""},
		{`{}`, `{"tier": true}`, "tier", "tier"},
		{`{}`, `{"arn": true}`, "arn", ""},
		{`{}`, `{"fast": true}`, "fast", "fast"},
		{`{}`, `{"fast": true}`, "tier", ""},
	} {
		if got := free.Waits(object(t, c.after, c.unknown), func(path string) bool { return path == c.refers }); got != c.want {
			t.Errorf("%s with %s unknown, %q given: %q, want %q", c.after, c.unknown, c.refers, got, c.want)
		}
	}
}

// TestTheBetaProvidersFreeTypesAreGoogles reads a type of the google-beta
// provider as Google's.
func TestTheBetaProvidersFreeTypesAreGoogles(t *testing.T) {
	set, err := Load(mappings.Files, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, provider := range []string{"hashicorp/google", "hashicorp/google-beta"} {
		for _, resourceType := range []string{"google_service_account", "google_project_service_identity"} {
			if _, ok := set.Free(provider, resourceType); !ok {
				t.Errorf("%s: %s is not free", provider, resourceType)
			}
		}
	}
}

// TestADeploymentIsFreeUntilItMakesAResource reads the shipped list of the
// types of the azapi provider alone, in any case, and tells the empty
// deployment a module counts its use with from one that makes something.
func TestADeploymentIsFreeUntilItMakesAResource(t *testing.T) {
	set, err := Load(mappings.Files, []string{})
	if err != nil {
		t.Fatal(err)
	}
	free, ok := set.Free("azure/azapi", "microsoft.resources/Deployments")
	if !ok {
		t.Fatal("a deployment is not in the list")
	}
	for _, c := range []struct{ body, want string }{
		{`{"properties": {"mode": "Incremental", "template": {"resources": [], "outputs": {}}}}`, ""},
		{`{"properties": {"mode": "Incremental", "template": {"resources": {}}}}`, ""},
		{`{"properties": {"template": {"resources": [{"type": "Microsoft.Compute/disks"}]}}}`, "body.properties.template.resources is set"},
		{`{"properties": {"template": {"resources": {"data": {"type": "Microsoft.Compute/disks"}}}}}`, "body.properties.template.resources is set"},
		{`{"properties": {"templateLink": {"uri": "https://example.com/a.json"}}}`, "body.properties.templateLink is set"},
	} {
		if got := free.Charged(object(t, `{"body": `+c.body+`}`, `{}`)); got != c.want {
			t.Errorf("%s: %q, want %q", c.body, got, c.want)
		}
	}
	if _, ok := set.Free("hashicorp/azurerm", "Microsoft.Resources/deployments"); ok {
		t.Error("a type of the azapi provider is one of azurerm")
	}
}

// guideCount is how docs/priced-resources.md counts the resource types of AWS.
var guideCount = regexp.MustCompile(`Version ([0-9.]+) of the AWS provider has [0-9,]+ resource types\. Costroid prices more than ([0-9]+) of them, and knows that more than ([0-9]+) others `)

// TestTheGuideCountsNoMoreTypesThanThereAre holds the guide to the mapping
// files: at least as many AWS types have a price as it says, and at least as
// many others are known to have none of their own, at the provider's version
// the files are read from.
func TestTheGuideCountsNoMoreTypesThanThereAre(t *testing.T) {
	text, err := os.ReadFile("../../../docs/priced-resources.md")
	if err != nil {
		t.Fatal(err)
	}
	said := guideCount.FindStringSubmatch(string(text))
	if said == nil {
		t.Fatal("docs/priced-resources.md no longer counts the resource types of AWS")
	}
	set, err := Load(mappings.Files, []string{})
	if err != nil {
		t.Fatal(err)
	}
	priced, others := 0, 0
	for key, m := range set.byType {
		if strings.Contains(m.file, "/"+KubernetesTypes+"/") {
			continue // no type of the provider's
		}
		set.usage(m)
		if strings.HasPrefix(key, "hashicorp/aws ") && len(m.Components) > 0 {
			priced++
		}
		if m.Provider == "hashicorp/aws" && m.ProviderVersion != said[1] {
			t.Errorf("%s is read from version %s of the provider, and the guide says %s", m.Type, m.ProviderVersion, said[1])
		}
	}
	for key := range set.free {
		if _, mapped := set.byType[key]; !mapped && strings.HasPrefix(key, "hashicorp/aws ") {
			others++
		}
	}
	for i, have := range []int{priced, others} {
		if want, _ := strconv.Atoi(said[2+i]); have <= want {
			t.Errorf("the guide says more than %d, and there are %d", want, have)
		}
	}
	t.Logf("%d types of AWS have a price and %d others have none of their own", priced, others)
}

// TestAProviderOfNoCloudIsFreeInEveryType reads the shipped list of the
// providers that make nothing in a cloud, and refuses one that leaves out what
// makes its claim checkable.
func TestAProviderOfNoCloudIsFreeInEveryType(t *testing.T) {
	set, err := Load(mappings.Files, []string{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"hashicorp/random", "random_id"}, {"hashicorp/null", "null_resource"}, {"hashicorp/time", "time_sleep"}, {"builtin/terraform", "terraform_data"}, {"azure/modtm", "modtm_telemetry"}} {
		if free, ok := set.Free(c[0], c[1]); !ok || free.Source.Quote == "" || free.PartOf != "" {
			t.Errorf("%s of %s: %+v, %v", c[1], c[0], free, ok)
		}
	}
	for _, c := range [][2]string{{"hashicorp/aws", "aws_no_such_type"}, {"hashicorp/helm", "helm_release"}, {"example/random", "random_id"}} {
		if _, ok := set.Free(c[0], c[1]); ok {
			t.Errorf("%s of %s is free", c[1], c[0])
		}
	}
	text, err := mappings.Files.ReadFile(LogicalProviders)
	if err != nil {
		t.Fatal(err)
	}
	list := string(text)
	for name, c := range map[string][3]string{
		"another schema":  {"schema: " + Schema, "schema: costroid.mapping/v9", "this release reads"},
		"no quote":        {`      quote: "The null provider`, `      sha256: "The null provider`, "hashicorp/null needs an https url"},
		"no page":         {"url: https://github.com/hashicorp/terraform-provider-null", "url: github.com/hashicorp/terraform-provider-null", "hashicorp/null needs an https url"},
		"twice":           {"provider: hashicorp/null", "provider: hashicorp/random", "lists hashicorp/random twice"},
		"no provider":     {"provider: hashicorp/null", "provider: null_resource", `"null_resource" is not a provider`},
		"a key not known": {"providers:", "groups: []\nproviders:", "field groups not found"},
	} {
		if strings.Count(list, c[0]) != 1 {
			t.Fatalf("%s: the list holds %q %d times", name, c[0], strings.Count(list, c[0]))
		}
		if _, err := Load(fstest.MapFS{LogicalProviders: {Data: []byte(strings.Replace(list, c[0], c[1], 1))}}, nil); err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%s: %v, want %q", name, err, c[2])
		}
	}
}
