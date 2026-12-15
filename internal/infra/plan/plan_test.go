package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func golden(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "estimate", "testdata", "plans", name, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAPlanReadsItsManagedResourcesAndTheirSides(t *testing.T) {
	p, err := Parse(golden(t, "update"))
	if err != nil {
		t.Fatal(err)
	}
	if p.FormatVersion != "1.2" || p.Version != "1.17.3" || p.Partial || len(p.Resources) != 3 {
		t.Fatalf("read %+v", p)
	}
	deleted, updated := p.Resources[0], p.Resources[1]
	if deleted.Address != "aws_ebs_volume.old" || !deleted.Deletes() || deleted.Creates() || updated.Deletes() || updated.Creates() {
		t.Errorf("actions read %v and %v", deleted.Actions, updated.Actions)
	}
	if updated.Provider != "hashicorp/aws" {
		t.Errorf("the provider reads %q", updated.Provider)
	}
	for side, want := range map[string]Object{"m7i.large": updated.Before, "c7i.large": updated.After} {
		value, err := want.Get("instance_type")
		if err != nil || value.State != Known || value.Raw != side {
			t.Errorf("instance_type reads %+v, %v, want %s", value, err, side)
		}
	}
	size, err := updated.After.Get("root_block_device[0].volume_size")
	if err != nil || size.State != Known || size.Raw.(interface{ String() string }).String() != "30" {
		t.Errorf("root_block_device[0].volume_size reads %+v, %v", size, err)
	}
	if region, err := p.Region(updated); err != nil || region != "eu-central-1" {
		t.Errorf("the region reads %q, %v", region, err)
	}
}

func TestAnAttributeIsKnownUnknownOrNull(t *testing.T) {
	p, err := Parse(golden(t, "minimal"))
	if err != nil {
		t.Fatal(err)
	}
	after := p.Resources[0].After
	for path, want := range map[string]State{
		"instance_type":                    Known,
		"tenancy":                          Unknown,
		"root_block_device[0].volume_size": Unknown,
		"availability_zone":                Unknown,
		"hibernation":                      Null,
	} {
		value, err := after.Get(path)
		if err != nil || value.State != want {
			t.Errorf("%s reads %+v, %v, want state %d", path, value, err, want)
		}
	}
	if _, err := after.Get("root_block_device.0"); err == nil {
		t.Error("a path in another grammar was read")
	}
}

func TestAPlanOfAnotherFormatOrShapeIsRefused(t *testing.T) {
	for text, want := range map[string]string{
		`{"format_version":"2.0","resource_changes":[]}`: `the plan's format_version is "2.0", and this release reads 1.x`,
		`{"resource_changes":[]}`:                        "the plan states no format_version",
		`{"format_version":"1.2"} {}`:                    "more than one JSON value",
		`[1]`:                                            "not the JSON of terraform show -json",
		`{"format_version":"1.2","resource_changes":`:    "not the JSON of terraform show -json",
	} {
		if _, err := Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", text, err, want)
		}
	}
	if _, err := Parse(make([]byte, MaxBytes+1)); err == nil || !strings.Contains(err.Error(), "over") {
		t.Errorf("an oversized plan: %v", err)
	}
}

func TestAPlanThatErroredOrDefersIsPartial(t *testing.T) {
	for _, text := range []string{
		`{"format_version":"1.2","complete":false}`,
		`{"format_version":"1.2","errored":true}`,
		`{"format_version":"1.2","deferred_changes":[{"reason":"provider_config_unknown"}]}`,
	} {
		p, err := Parse([]byte(text))
		if err != nil || !p.Partial {
			t.Errorf("%s: partial %v, %v", text, p != nil && p.Partial, err)
		}
	}
}

func TestTheRegionComesFromAVariableOrIsSaidUnknown(t *testing.T) {
	plan := func(region string) string {
		return `{"format_version":"1.2","variables":{"region":{"value":"eu-west-1"}},
"configuration":{"provider_config":{"aws":{"full_name":"registry.terraform.io/hashicorp/aws","expressions":{"region":` + region + `}}},
"root_module":{"resources":[{"address":"aws_instance.a","provider_config_key":"aws"}]}},
"resource_changes":[{"address":"aws_instance.a","mode":"managed","type":"aws_instance","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"after":{}}}]}`
	}
	for expression, want := range map[string]string{
		`{"constant_value":"eu-central-1"}`: "eu-central-1",
		`{"references":["var.region"]}`:     "eu-west-1",
		`{"references":["local.region"]}`:   "",
	} {
		p, err := Parse([]byte(plan(expression)))
		if err != nil {
			t.Fatal(err)
		}
		region, err := p.Region(p.Resources[0])
		if region != want || (want == "") != (err != nil) {
			t.Errorf("%s: %q, %v, want %q", expression, region, err, want)
		}
	}
}

// FuzzParsePlan reads any bytes as a plan, from the golden plans on, and
// every path of every resource it reads: neither may panic.
func FuzzParsePlan(f *testing.F) {
	for _, name := range []string{"istanbul", "instances", "minimal", "typical", "unknowns", "update", "volumes"} {
		f.Add(golden(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Parse(data)
		if err != nil {
			return
		}
		for _, r := range p.Resources {
			_, _ = p.Region(r)
			for _, path := range []string{"instance_type", "root_block_device[0].volume_size", "availability_zone_address", "tags.name", "a[1][2].b"} {
				_, _ = r.Before.Get(path)
				_, _ = r.After.Get(path)
			}
		}
	})
}
