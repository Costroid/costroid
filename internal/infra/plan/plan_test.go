package plan

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	for path, want := range map[string]bool{"root_block_device[0].volume_size": true, "root_block_device[0].speed": false, "root_block_device[1].volume_size": false} {
		if updated.After.Names(path) != want {
			t.Errorf("%s is named: %t, want %t", path, !want, want)
		}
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
	// A plan names what the provider's release knows, with a value or without.
	for path, want := range map[string]bool{
		"instance_type": true, "tenancy": true, "hibernation": true,
		"root_block_device[0].volume_size": false, "speed": false, "": false, "a..b": false,
	} {
		if after.Names(path) != want {
			t.Errorf("%q is named: %t, want %t", path, !want, want)
		}
	}
	if _, err := after.Get("root_block_device.0"); err == nil {
		t.Error("a path in another grammar was read")
	}
}

// TestTheKeyOfAMapEndsAPath reads an annotation by its key, which holds dots
// and a slash.
func TestTheKeyOfAMapEndsAPath(t *testing.T) {
	p, err := Parse(golden(t, "run-typical"))
	if err != nil {
		t.Fatal(err)
	}
	legacy := p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == "google_cloud_run_service.legacy" })].After
	for path, want := range map[string]any{
		`template[0].metadata[0].annotations["autoscaling.knative.dev/minScale"]`: "1",
		`template[0].metadata[0].annotations["autoscaling.knative.dev"]`:          nil,
		`template[0].metadata[0].annotations["run.googleapis.com/minScale"]`:      nil,
	} {
		if value, err := legacy.Get(path); err != nil || value.Raw != want {
			t.Errorf("%s reads %+v, %v, want %v", path, value, err, want)
		}
	}
	for _, path := range []string{`annotations["a"].b`, `annotations[""]`, `["a"]`, `annotations["a"b"]`} {
		if _, err := legacy.Get(path); err == nil {
			t.Errorf("%s was read", path)
		}
	}
}

// TestRefersTellsAValueNotKnownFromOneTheProviderFillsIn: two services know
// no limits before apply. One gives them from another resource, and one
// leaves them to Google.
func TestRefersTellsAValueNotKnownFromOneTheProviderFillsIn(t *testing.T) {
	p, err := Parse(golden(t, "run-unknowns"))
	if err != nil {
		t.Fatal(err)
	}
	const path = "template[0].containers[0].resources[0].limits"
	for address, want := range map[string]bool{"google_cloud_run_v2_service.sized": true, "google_cloud_run_v2_service.unlimited": false} {
		r := p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })]
		if value, err := r.After.Get(path); err != nil || value.State != Unknown || p.Refers(r, path) != want {
			t.Errorf("%s: %+v, %v, refers %v, want unknown and %v", address, value, err, p.Refers(r, path), want)
		}
	}
	web := p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == "google_cloud_run_v2_service.sized" })]
	if p.Refers(web, "location") {
		t.Error("a value written out is read as one that refers to another")
	}
}

// TestRefersFollowsAVariableToWhatIsPassedIn: a variable of the root module
// has its value in the plan, so an attribute it gives that is still unknown
// was given null, and the provider fills it in. One a module call passes from
// a resource waits for the apply, as each.value and a local value may.
func TestRefersFollowsAVariableToWhatIsPassedIn(t *testing.T) {
	inner := `"module": {"resources": [{"address": "aws_instance.i", "mode": "managed", "type": "aws_instance", "name": "i", "expressions": {"tenancy": {"references": ["var.kind"]}}}]}`
	p, err := Parse([]byte(`{"format_version": "1.2", "variables": {"kind": {}}, "resource_changes": [
{"address": "module.made.aws_instance.i", "module_address": "module.made", "mode": "managed", "type": "aws_instance", "provider_name": "registry.terraform.io/hashicorp/aws", "change": {"actions": ["create"], "after": {}, "after_unknown": {"tenancy": true}}},
{"address": "module.passed.aws_instance.i", "module_address": "module.passed", "mode": "managed", "type": "aws_instance", "provider_name": "registry.terraform.io/hashicorp/aws", "change": {"actions": ["create"], "after": {}, "after_unknown": {"tenancy": true}}},
{"address": "module.left.aws_instance.i", "module_address": "module.left", "mode": "managed", "type": "aws_instance", "provider_name": "registry.terraform.io/hashicorp/aws", "change": {"actions": ["create"], "after": {}, "after_unknown": {"tenancy": true}}},
{"address": "aws_instance.a", "mode": "managed", "type": "aws_instance", "provider_name": "registry.terraform.io/hashicorp/aws", "change": {"actions": ["create"], "after": {}, "after_unknown": {}}}],
"configuration": {"root_module": {"module_calls": {
"made": {"expressions": {"kind": {"references": ["terraform_data.t.output", "terraform_data.t"]}}, ` + inner + `},
"passed": {"expressions": {"kind": {"references": ["var.kind"]}}, ` + inner + `},
"left": {"expressions": {}, ` + inner + `}},
"resources": [{"address": "aws_instance.a", "mode": "managed", "type": "aws_instance", "name": "a", "expressions": {
"tenancy": {"references": ["var.kind"]}, "ami": {"references": ["each.key"]}, "instance_type": {"references": ["each.value"]}, "key_name": {"references": ["local.key"]},
"user_data": {"references": ["module.made.id", "module.made"]}, "host_id": {"references": ["var.kind", "aws_ec2_host.h.id", "aws_ec2_host.h"]}, "subnet_id": {"constant_value": "s"}}}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{
		"module.made.aws_instance.i tenancy": true, "module.passed.aws_instance.i tenancy": false, "module.left.aws_instance.i tenancy": false,
		"aws_instance.a tenancy": false, "aws_instance.a ami": false, "aws_instance.a instance_type": true, "aws_instance.a key_name": true,
		"aws_instance.a user_data": true, "aws_instance.a host_id": true, "aws_instance.a subnet_id": false, "aws_instance.a monitoring": false,
	} {
		address, attribute, _ := strings.Cut(path, " ")
		r := p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })]
		if got := p.Refers(r, attribute); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}

// TestWithSetsOneAttributeAndLeavesTheObjectAsItWas: the text is known and
// not sensitive, whatever the plan said of the attribute, and every other
// attribute reads as before.
func TestWithSetsOneAttributeAndLeavesTheObjectAsItWas(t *testing.T) {
	p, err := Parse([]byte(`{"format_version": "1.2", "resource_changes": [{"address": "aws_db_instance.a", "mode": "managed", "type": "aws_db_instance",
"provider_name": "registry.terraform.io/hashicorp/aws", "change": {"actions": ["create"], "after": {"engine": "postgres", "size": 20, "disk": [{"type": "gp2"}, {"type": "io1"}]},
"after_unknown": {"version": true, "disk": [{"iops": true, "key": true}, {}]}, "after_sensitive": {"engine": true, "size": true}}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	object := p.Resources[0].After
	read := func(o Object, path string) Value {
		value, err := o.Get(path)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	changed := object
	for _, set := range []struct {
		path string
		to   any
	}{{"version", "14"}, {"engine", "mysql"}, {"disk[0].iops", int64(3000)}, {"credits[0].kind", "standard"}, {"on", true}} {
		if changed, err = changed.With(set.path, set.to); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]Value{
		"version": {Raw: "14"}, "engine": {Raw: "mysql"}, "size": read(object, "size"), "on": {Raw: true},
		"disk[0].iops": {Raw: json.Number("3000")}, "disk[0].type": {Raw: "gp2"}, "disk[0].key": {State: Unknown}, "disk[1].type": {Raw: "io1"},
		"credits[0].kind": {Raw: "standard"},
	} {
		if got := read(changed, path); got != want {
			t.Errorf("%s: %+v, want %+v", path, got, want)
		}
	}
	if version, engine, iops := read(object, "version"), read(object, "engine"), read(object, "disk[0].iops"); version.State != Unknown || engine.Raw != "postgres" || !engine.Sensitive || iops.State != Unknown {
		t.Errorf("the object changed: %+v, %+v, %+v", version, engine, iops)
	}
	if !changed.Given("disk") || !changed.Given("on") || changed.Given("size") || object.Given("version") {
		t.Error("Given does not name what With set, and nothing else")
	}
	if _, err := object.With("disk[", "gp3"); err == nil {
		t.Error("a malformed path was set")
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

// TestAPlanThatStatesNoCompleteIsReadByItsState reads plans as OpenTofu and a
// Terraform before 1.8 write them, with no word on whether they are whole. An
// action for every resource of the state says that none was left out, so one
// with no action was. What Terraform 1.8 states wins over it: a plan made with
// -refresh-only is complete and has no action at all.
func TestAPlanThatStatesNoCompleteIsReadByItsState(t *testing.T) {
	const state = `"prior_state":{"values":{"root_module":{"resources":[{"address":"aws_eip.a","mode":"managed","type":"aws_eip"},{"address":"data.aws_region.r","mode":"data","type":"aws_region"}],
"child_modules":[{"child_modules":[{"resources":[{"address":"module.m.module.n.aws_eip.b[0]","mode":"managed","type":"aws_eip"}]}]}]}}}`
	actions := func(addresses ...string) string {
		changes := []string{}
		for _, address := range addresses {
			changes = append(changes, `{"address":"`+address+`","mode":"managed","type":"aws_eip","change":{"actions":["no-op"]}}`)
		}
		return `"resource_changes":[` + strings.Join(changes, ",") + `]`
	}
	const a, b = "aws_eip.a", "module.m.module.n.aws_eip.b[0]"
	for name, c := range map[string]struct {
		fields  []string
		partial bool
	}{
		"an action for each":                 {[]string{state, actions(a, b)}, false},
		"and one for a new resource":         {[]string{state, actions(a, b, "aws_eip.c")}, false},
		"none for one of a nested module":    {[]string{state, actions(a)}, true},
		"none for one of the root":           {[]string{state, actions(b)}, true},
		"a new one alone, and no state":      {[]string{actions("aws_eip.c")}, false},
		"stated complete, with no action":    {[]string{`"complete":true`, state, actions()}, false},
		"stated incomplete, with each":       {[]string{`"complete":false`, state, actions(a, b)}, true},
		"an error beside an action for each": {[]string{`"errored":true`, state, actions(a, b)}, true},
	} {
		p, err := Parse([]byte(`{"format_version":"1.2",` + strings.Join(c.fields, ",") + `}`))
		if err != nil || p.Partial != c.partial {
			t.Errorf("%s: partial %v, %v, want %v", name, p != nil && p.Partial, err, c.partial)
		}
	}
}

func TestTheRegionComesFromAVariableOrIsSaidUnknown(t *testing.T) {
	plan := func(region string) string {
		return `{"format_version":"1.2","variables":{"region":{"value":"eu-west-1"}},
"configuration":{"provider_config":{"aws":{"full_name":"registry.terraform.io/hashicorp/aws","expressions":{` + region + `}}},
"root_module":{"resources":[{"address":"aws_instance.a","provider_config_key":"aws"}]}},
"resource_changes":[{"address":"aws_instance.a","mode":"managed","type":"aws_instance","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"after":{}}}]}`
	}
	for expression, c := range map[string]struct{ want, why string }{
		`"region":{"constant_value":"eu-central-1"}`: {"eu-central-1", ""},
		`"region":{"references":["var.region"]}`:     {"eu-west-1", ""},
		`"region":{"references":["local.region"]}`:   {"", "states its region in a way the plan does not resolve"},
		`"region":{}`:                      {"", "states its region in a way the plan does not resolve"},
		`"project":{"constant_value":"a"}`: {"", "no region is stated for aws_instance.a or for its provider"},
	} {
		p, err := Parse([]byte(plan(expression)))
		if err != nil {
			t.Fatal(err)
		}
		region, err := p.Region(p.Resources[0])
		if region != c.want || (c.why == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %q, %v, want %q, %q", expression, region, err, c.want, c.why)
		}
	}
}

// FuzzParsePlan reads any bytes as a plan, from the golden plans on, and
// every path of every resource it reads: neither may panic.
func FuzzParsePlan(f *testing.F) {
	for _, name := range []string{"istanbul", "instances", "minimal", "typical", "unknowns", "update", "volumes", "pulumi-shop", "pulumi-stacks", "pulumi-aws-native", "pulumi-written"} {
		f.Add(golden(f, name))
	}
	f.Add([]byte(`{"costroid_manifests": 1, "before": [{"address": "Pod a", "kind": "Pod", "untold": "it runs on Spot"}], "after": [{"address": "Service web", "kind": "Service", "type": "aws_elb", "provider": "hashicorp/aws", "region": "eu-central-1", "values": {"internal": false}}]}`))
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

// subnetPlan is a plan of subnets and the resources that name them, by
// reference, through a module's input, by a block, and by id.
const subnetPlan = `{"format_version": "1.2",
"resource_changes": [
 {"address": "aws_subnet.lz", "mode": "managed", "type": "aws_subnet", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"availability_zone": "eu-central-1-ist-1a"}, "after_unknown": {"id": true}}},
 {"address": "aws_subnet.az[0]", "mode": "managed", "type": "aws_subnet", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"availability_zone": "eu-central-1a"}, "after_unknown": {"id": true}}},
 {"address": "aws_subnet.az[1]", "mode": "managed", "type": "aws_subnet", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["no-op"], "before": {"id": "subnet-az1", "availability_zone": "eu-central-1b"}, "after": {"id": "subnet-az1", "availability_zone": "eu-central-1b"}, "after_unknown": {}}},
 {"address": "aws_subnet.new", "mode": "managed", "type": "aws_subnet", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {}, "after_unknown": {"id": true, "availability_zone": true}}},
 {"address": "aws_nat_gateway.lz", "mode": "managed", "type": "aws_nat_gateway", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {}, "after_unknown": {"subnet_id": true}}},
 {"address": "aws_nat_gateway.second", "mode": "managed", "type": "aws_nat_gateway", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"subnet_id": "subnet-az1"}, "after_unknown": {}}},
 {"address": "aws_nat_gateway.read", "mode": "managed", "type": "aws_nat_gateway", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"subnet_id": "subnet-read"}, "after_unknown": {}}},
 {"address": "aws_nat_gateway.byid", "mode": "managed", "type": "aws_nat_gateway", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"subnet_id": "subnet-az1"}, "after_unknown": {}}},
 {"address": "aws_nat_gateway.new", "mode": "managed", "type": "aws_nat_gateway", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {}, "after_unknown": {"subnet_id": true}}},
 {"address": "aws_nat_gateway.local", "mode": "managed", "type": "aws_nat_gateway", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {}, "after_unknown": {"subnet_id": true}}},
 {"address": "aws_nat_gateway.elsewhere", "mode": "managed", "type": "aws_nat_gateway", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"subnet_id": "subnet-elsewhere"}, "after_unknown": {}}},
 {"address": "module.edge.aws_lb.web", "mode": "managed", "type": "aws_lb", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {}, "after_unknown": {"subnets": true}}},
{"address": "aws_kinesis_firehose_delivery_stream.nested", "mode": "managed", "type": "aws_kinesis_firehose_delivery_stream", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"opensearch_configuration": [{"vpc_config": [{}]}]}, "after_unknown": {"opensearch_configuration": [{"vpc_config": [{"subnet_ids": true}]}]}}},
 {"address": "aws_kinesis_firehose_delivery_stream.stated", "mode": "managed", "type": "aws_kinesis_firehose_delivery_stream", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"opensearch_configuration": [{"vpc_config": [{"subnet_ids": ["subnet-az1"]}]}]}, "after_unknown": {}}},
  {"address": "aws_lb.mapped", "mode": "managed", "type": "aws_lb", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"subnet_mapping": [{}]}, "after_unknown": {"subnet_mapping": [{"subnet_id": true}]}}}
],
"prior_state": {"values": {"root_module": {"resources": [
 {"address": "data.aws_subnet.read", "mode": "data", "type": "aws_subnet", "values": {"id": "subnet-read", "availability_zone": "eu-central-1c"}}
]}}},
"configuration": {"root_module": {
 "resources": [
  {"address": "aws_nat_gateway.lz", "expressions": {"subnet_id": {"references": ["aws_subnet.lz.id", "aws_subnet.lz"]}}},
  {"address": "aws_nat_gateway.second", "expressions": {"subnet_id": {"references": ["aws_subnet.az[1].id", "aws_subnet.az[1]", "aws_subnet.az"]}}},
  {"address": "aws_nat_gateway.read", "expressions": {"subnet_id": {"references": ["data.aws_subnet.read.id", "data.aws_subnet.read"]}}},
  {"address": "aws_nat_gateway.byid", "expressions": {"subnet_id": {"constant_value": "subnet-az1"}}},
  {"address": "aws_nat_gateway.new", "expressions": {"subnet_id": {"references": ["aws_subnet.new.id", "aws_subnet.new"]}}},
  {"address": "aws_nat_gateway.local", "expressions": {"subnet_id": {"references": ["local.subnet"]}}},
  {"address": "aws_nat_gateway.elsewhere", "expressions": {"subnet_id": {"constant_value": "subnet-elsewhere"}}},
  {"address": "aws_lb.mapped", "expressions": {"subnet_mapping": [{"subnet_id": {"references": ["aws_subnet.lz.id", "aws_subnet.lz"]}}]}},
  {"address": "aws_kinesis_firehose_delivery_stream.nested", "expressions": {"opensearch_configuration": [{"vpc_config": [{"subnet_ids": {"references": ["aws_subnet.az[0].id", "aws_subnet.az[0]", "aws_subnet.az", "aws_subnet.lz.id", "aws_subnet.lz"]}}]}]}},
  {"address": "aws_kinesis_firehose_delivery_stream.stated", "expressions": {"opensearch_configuration": [{"vpc_config": [{"subnet_ids": {"constant_value": ["subnet-az1"]}}]}]}}
 ],
 "module_calls": {"edge": {
  "expressions": {"subnets": {"references": ["aws_subnet.az"]}},
  "module": {"resources": [{"address": "aws_lb.web", "expressions": {"subnets": {"references": ["var.subnets"]}}}]}
 }}
}}}`

func TestSubnetZonesFollowTheReferencesToTheSubnets(t *testing.T) {
	p, err := Parse([]byte(subnetPlan))
	if err != nil {
		t.Fatal(err)
	}
	for address, want := range map[string]string{
		"aws_nat_gateway.lz":                          "eu-central-1-ist-1a",
		"aws_nat_gateway.second":                      "eu-central-1b",
		"aws_nat_gateway.read":                        "eu-central-1c",
		"aws_nat_gateway.byid":                        "eu-central-1b",
		"aws_nat_gateway.new":                         "not told",
		"aws_nat_gateway.local":                       "not told",
		"aws_nat_gateway.elsewhere":                   "not told",
		"module.edge.aws_lb.web":                      "eu-central-1a eu-central-1b",
		"aws_lb.mapped":                               "eu-central-1-ist-1a",
		"aws_kinesis_firehose_delivery_stream.nested": "eu-central-1-ist-1a eu-central-1a",
		"aws_kinesis_firehose_delivery_stream.stated": "eu-central-1b",
	} {
		i := slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })
		path := "subnet_id"
		switch address {
		case "module.edge.aws_lb.web":
			path = "subnets"
		case "aws_lb.mapped":
			path = "subnet_mapping[].subnet_id"
		case "aws_kinesis_firehose_delivery_stream.nested", "aws_kinesis_firehose_delivery_stream.stated":
			path = "opensearch_configuration[].vpc_config[].subnet_ids"
		}
		zones, known := p.SubnetZones(p.Resources[i], p.Resources[i].After, path)
		got := strings.Join(zones, " ")
		if !known {
			got = "not told"
		}
		if got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
	}
}

const referencePlan = `{"format_version": "1.2",
"resource_changes": [
 {"address": "aws_subnet.az[0]", "mode": "managed", "type": "aws_subnet", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"availability_zone": "eu-central-1a"}, "after_unknown": {"id": true}}},
 {"address": "aws_subnet.az[1]", "mode": "managed", "type": "aws_subnet", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"availability_zone": "eu-central-1b"}, "after_unknown": {"id": true}}},
 {"address": "aws_db_subnet_group.data", "mode": "managed", "type": "aws_db_subnet_group", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"name": "data"}, "after_unknown": {"subnet_ids": true}}},
 {"address": "aws_rds_cluster.main", "mode": "managed", "type": "aws_rds_cluster", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"storage_type": "aurora-iopt1"}, "after_unknown": {"id": true}}},
 {"address": "aws_rds_cluster.gone", "mode": "managed", "type": "aws_rds_cluster", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["delete"], "before": {"id": "gone", "storage_type": "aurora"}, "after": null, "after_unknown": {}}},
 {"address": "aws_rds_cluster.many[0]", "mode": "managed", "type": "aws_rds_cluster", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"storage_type": "aurora"}, "after_unknown": {"id": true}}},
 {"address": "aws_rds_cluster.many[1]", "mode": "managed", "type": "aws_rds_cluster", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"storage_type": "aurora-iopt1"}, "after_unknown": {"id": true}}},
 {"address": "aws_rds_cluster_instance.main", "mode": "managed", "type": "aws_rds_cluster_instance", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {}, "after_unknown": {"cluster_identifier": true}}},
 {"address": "aws_rds_cluster_instance.gone", "mode": "managed", "type": "aws_rds_cluster_instance", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["delete"], "before": {"cluster_identifier": "gone"}, "after": null, "after_unknown": {}}},
 {"address": "aws_rds_cluster_instance.second", "mode": "managed", "type": "aws_rds_cluster_instance", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {}, "after_unknown": {"cluster_identifier": true}}},
 {"address": "aws_rds_cluster_instance.either", "mode": "managed", "type": "aws_rds_cluster_instance", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {}, "after_unknown": {"cluster_identifier": true}}},
 {"address": "aws_rds_cluster_instance.literal", "mode": "managed", "type": "aws_rds_cluster_instance", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"cluster_identifier": "made-elsewhere"}, "after_unknown": {}}},
 {"address": "aws_rds_cluster_instance.wrongtype", "mode": "managed", "type": "aws_rds_cluster_instance", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {}, "after_unknown": {"cluster_identifier": true}}},
 {"address": "aws_db_instance.grouped", "mode": "managed", "type": "aws_db_instance", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"db_subnet_group_name": "data"}, "after_unknown": {}}},
 {"address": "aws_db_instance.ungrouped", "mode": "managed", "type": "aws_db_instance", "provider_name": "registry.terraform.io/hashicorp/aws",
  "change": {"actions": ["create"], "after": {"db_subnet_group_name": "default"}, "after_unknown": {}}}
],
"configuration": {"root_module": {
 "resources": [
  {"address": "aws_db_subnet_group.data", "expressions": {"subnet_ids": {"references": ["aws_subnet.az"]}}},
  {"address": "aws_rds_cluster_instance.main", "expressions": {"cluster_identifier": {"references": ["aws_rds_cluster.main.id", "aws_rds_cluster.main"]}}},
  {"address": "aws_rds_cluster_instance.gone", "expressions": {"cluster_identifier": {"references": ["aws_rds_cluster.gone.id", "aws_rds_cluster.gone"]}}},
  {"address": "aws_rds_cluster_instance.second", "expressions": {"cluster_identifier": {"references": ["aws_rds_cluster.many[1].id", "aws_rds_cluster.many[1]", "aws_rds_cluster.many"]}}},
  {"address": "aws_rds_cluster_instance.either", "expressions": {"cluster_identifier": {"references": ["aws_rds_cluster.many"]}}},
  {"address": "aws_rds_cluster_instance.literal", "expressions": {"cluster_identifier": {"constant_value": "made-elsewhere"}}},
  {"address": "aws_rds_cluster_instance.wrongtype", "expressions": {"cluster_identifier": {"references": ["aws_db_subnet_group.data.name", "aws_db_subnet_group.data"]}}},
  {"address": "aws_db_instance.grouped", "expressions": {"db_subnet_group_name": {"references": ["aws_db_subnet_group.data.name", "aws_db_subnet_group.data"]}}},
  {"address": "aws_db_instance.ungrouped", "expressions": {"db_subnet_group_name": {"constant_value": "default"}}}
 ]
}}}`

// TestReferencedFollowsAReferenceToOneResourceAndNeverGuesses reads the
// cluster an instance refers to: one resource of the type is resolved, and one
// the change deletes in what stood before; a literal, a list of several and another
// type are not.
func TestReferencedFollowsAReferenceToOneResourceAndNeverGuesses(t *testing.T) {
	p, err := Parse([]byte(referencePlan))
	if err != nil {
		t.Fatal(err)
	}
	for address, want := range map[string]string{
		"aws_rds_cluster_instance.main":      "aurora-iopt1",
		"aws_rds_cluster_instance.gone":      "not told",
		"aws_rds_cluster_instance.second":    "aurora-iopt1",
		"aws_rds_cluster_instance.either":    "not told",
		"aws_rds_cluster_instance.literal":   "not told",
		"aws_rds_cluster_instance.wrongtype": "not told",
	} {
		i := slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })
		got := "not told"
		if other, ok := p.Referenced(p.Resources[i], "cluster_identifier", "aws_rds_cluster"); ok {
			value, err := other.Get("storage_type")
			if err != nil {
				t.Fatal(err)
			}
			got = value.Raw.(string)
		}
		if got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
	}
	gone := slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == "aws_rds_cluster_instance.gone" })
	stood, was := p.Stood(p.Resources[gone])
	if other, ok := stood.Referenced(was, "cluster_identifier", "aws_rds_cluster"); !ok || other.value.(map[string]any)["storage_type"] != "aurora" {
		t.Errorf("before the change the instance is of a cluster with %v, %v", other.value, ok)
	}
	for address, want := range map[string]string{
		"aws_db_instance.grouped":   "eu-central-1a eu-central-1b",
		"aws_db_instance.ungrouped": "not told",
	} {
		i := slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })
		zones, known := p.SubnetZonesVia(p.Resources[i], []Hop{{Path: "db_subnet_group_name", Type: "aws_db_subnet_group"}}, "subnet_ids")
		got := strings.Join(zones, " ")
		if !known {
			got = "not told"
		}
		if got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
	}
}

// TestReferencedFollowsTheSameAttributeOfAResourceBetween reads the function
// a provisioned concurrency is for when it names it through the function's
// alias, as the provider's own example does: the alias's function_name is
// the function's. Another attribute of the alias, and an alias of a function
// the plan does not hold, name none.
func TestReferencedFollowsTheSameAttributeOfAResourceBetween(t *testing.T) {
	p, err := Parse([]byte(`{"format_version": "1.2", "resource_changes": [
 {"address": "aws_lambda_function.api", "mode": "managed", "type": "aws_lambda_function", "name": "api", "change": {"actions": ["create"], "after": {"memory_size": 512}}},
 {"address": "aws_lambda_alias.live", "mode": "managed", "type": "aws_lambda_alias", "name": "live", "change": {"actions": ["create"], "after": {}}},
 {"address": "aws_lambda_alias.elsewhere", "mode": "managed", "type": "aws_lambda_alias", "name": "elsewhere", "change": {"actions": ["create"], "after": {}}},
 {"address": "aws_lambda_provisioned_concurrency_config.live", "mode": "managed", "type": "aws_lambda_provisioned_concurrency_config", "name": "live", "change": {"actions": ["create"], "after": {}}},
 {"address": "aws_lambda_provisioned_concurrency_config.other", "mode": "managed", "type": "aws_lambda_provisioned_concurrency_config", "name": "other", "change": {"actions": ["create"], "after": {}}},
 {"address": "aws_lambda_provisioned_concurrency_config.elsewhere", "mode": "managed", "type": "aws_lambda_provisioned_concurrency_config", "name": "elsewhere", "change": {"actions": ["create"], "after": {}}}
], "configuration": {"root_module": {"resources": [
 {"address": "aws_lambda_function.api", "expressions": {"function_name": {"constant_value": "api"}}},
 {"address": "aws_lambda_alias.live", "expressions": {"function_name": {"references": ["aws_lambda_function.api.arn", "aws_lambda_function.api"]}, "name": {"constant_value": "live"}}},
 {"address": "aws_lambda_alias.elsewhere", "expressions": {"function_name": {"constant_value": "made-elsewhere"}}},
 {"address": "aws_lambda_provisioned_concurrency_config.live", "expressions": {"function_name": {"references": ["aws_lambda_alias.live.function_name", "aws_lambda_alias.live"]}}},
 {"address": "aws_lambda_provisioned_concurrency_config.other", "expressions": {"function_name": {"references": ["aws_lambda_alias.live.name", "aws_lambda_alias.live"]}}},
 {"address": "aws_lambda_provisioned_concurrency_config.elsewhere", "expressions": {"function_name": {"references": ["aws_lambda_alias.elsewhere.function_name", "aws_lambda_alias.elsewhere"]}}}
]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"live": true, "other": false, "elsewhere": false} {
		i := slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == "aws_lambda_provisioned_concurrency_config."+name })
		if _, ok := p.Referenced(p.Resources[i], "function_name", "aws_lambda_function"); ok != want {
			t.Errorf("%s: resolved %t, want %t", name, ok, want)
		}
	}
}

// TestStandsTellsAValueTheProviderKept reads attributes that the configuration
// leaves out, of a resource that stays and of what goes beside it.
func TestStandsTellsAValueTheProviderKept(t *testing.T) {
	data := []byte(`{"format_version": "1.2", "configuration": {"root_module": {"resources": [
		{"address": "aws_glue_job.j", "mode": "managed", "type": "aws_glue_job", "name": "j", "expressions": {"timeout": {"constant_value": 5}, "worker_type": {"references": ["var.kind"]}}}]}},
		"resource_changes": [
		{"address": "aws_glue_job.j", "mode": "managed", "type": "aws_glue_job", "name": "j", "change": {"actions": ["update"],
			"before": {"id": "j", "timeout": 1, "max_capacity": 4, "glue_version": "5.0", "number_of_workers": 0, "connections": [], "execution_class": "", "role_arn": "old", "worker_type": "G.1X", "security_configuration": "other"},
			"after": {"id": "j", "timeout": 5, "max_capacity": 4, "glue_version": "5.0", "number_of_workers": 0, "max_retries": 0.0e5, "maintenance_window": 10, "connections": [], "execution_class": "", "role_arn": "old", "security_configuration": "other"},
			"after_unknown": {"worker_type": true, "arn": true}}},
		{"address": "aws_iam_role.r", "mode": "managed", "type": "aws_iam_role", "name": "r", "change": {"actions": ["delete", "create"], "before": {"id": "old"}, "after": {}, "after_unknown": {"id": true}}},
		{"address": "aws_iam_role.s", "mode": "managed", "type": "aws_iam_role", "name": "s", "change": {"actions": ["no-op"], "before": {"id": "other"}, "after": {"id": "other"}, "after_unknown": {}}}]}`)
	p, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	job := p.Resources[0]
	for _, c := range []struct {
		name   string
		beside []string
		want   bool
	}{
		{"timeout", nil, true},
		{"worker_type", nil, true},
		{"max_capacity", nil, true},
		{"max_capacity", []string{"glue_version"}, true},
		{"max_capacity", []string{"glue_version", "timeout"}, false},
		{"max_capacity", []string{"worker_type"}, false},
		{"timeout", []string{"worker_type"}, true},
		{"number_of_workers", nil, false},
		{"max_retries", nil, false},
		{"maintenance_window", nil, true},
		{"connections", nil, false},
		{"execution_class", nil, false},
		{"arn", nil, false},
		{"description", nil, false},
		{"role_arn", nil, false},
		{"security_configuration", nil, true},
	} {
		if got := p.Stands(job, job.After, c.name, c.beside...); got != c.want {
			t.Errorf("Stands(%s, beside %q) = %t, want %t", c.name, c.beside, got, c.want)
		}
	}
	before, was := p.Stood(job)
	if !before.Stands(was, was.After, "max_capacity", "timeout", "worker_type") || !before.Stands(was, was.After, "role_arn") {
		t.Error("before the change, a value is not said to stand")
	}
	offered, err := job.After.With("worker_type", "G.2X")
	if err != nil {
		t.Fatal(err)
	}
	if p.Stands(job, offered, "max_capacity", "worker_type") {
		t.Error("a value stands beside another that an offered change sets")
	}
}

// TestConfiguredTellsWhatTheConfigurationSets reads the attributes each
// resource's configuration sets, known or not, and follows references to
// another resource's configuration and, hop by hop, to its subnets.
func TestConfiguredTellsWhatTheConfigurationSets(t *testing.T) {
	at := func(p *Plan, address string) Resource {
		t.Helper()
		i := slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })
		if i < 0 {
			t.Fatalf("%s is not in the plan", address)
		}
		return p.Resources[i]
	}
	unknowns, err := Parse(golden(t, "rds-unknowns"))
	if err != nil {
		t.Fatal(err)
	}
	// follower sets engine_version to a value not known until apply; watched
	// leaves it to AWS.
	if !unknowns.Configured(at(unknowns, "aws_db_instance.follower"), "engine_version") {
		t.Error("follower's engine_version is not read as set")
	}
	if unknowns.Configured(at(unknowns, "aws_db_instance.watched"), "engine_version") {
		t.Error("watched's engine_version is read as set")
	}
	typical, err := Parse(golden(t, "cluster-typical"))
	if err != nil {
		t.Fatal(err)
	}
	forum := at(typical, "aws_rds_cluster_instance.forum")
	if !typical.ReferencedConfigured(forum, "cluster_identifier", "aws_rds_cluster", "engine_version") {
		t.Error("forum's cluster's engine_version is not read as set")
	}
	if typical.ReferencedConfigured(forum, "cluster_identifier", "aws_rds_cluster", "storage_type") {
		t.Error("forum's cluster's storage_type is read as set")
	}
	istanbul, err := Parse(golden(t, "rds-istanbul"))
	if err != nil {
		t.Fatal(err)
	}
	reader := at(istanbul, "aws_rds_cluster_instance.aurora_reader")
	two := []Hop{{Path: "cluster_identifier", Type: "aws_rds_cluster"}, {Path: "db_subnet_group_name", Type: "aws_db_subnet_group"}}
	if zones, known := istanbul.SubnetZonesVia(reader, two, "subnet_ids"); !known || !slices.Equal(zones, []string{"eu-central-1-ist-1a"}) {
		t.Errorf("two hops: %v %t", zones, known)
	}
	if _, known := istanbul.SubnetZonesVia(reader, two[:1], "subnet_ids"); known {
		t.Error("the cluster's own subnet_ids were read")
	}
}

// sideOf answers the plan of one side of the change, and r in it.
func sideOf(p *Plan, r Resource, after bool) (*Plan, Resource) {
	if after {
		return p, r
	}
	return p.Stood(r)
}

// TestReferringCountsTheResourcesThatReferToOne counts a load balancer's
// rules: each rule the plan resolves to it counts, on the side the rule
// exists, and one whose reference the plan does not resolve to one resource
// leaves the count not told.
func TestReferringCountsTheResourcesThatReferToOne(t *testing.T) {
	p, err := Parse(golden(t, "az-network-typical"))
	if err != nil {
		t.Fatal(err)
	}
	at := func(p *Plan, address string) Resource {
		return p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })]
	}
	for _, tc := range []struct {
		address, kind string
		after         bool
		want          int
	}{
		{"azurerm_lb.web", "azurerm_lb_rule", true, 6},
		{"azurerm_lb.web", "azurerm_lb_outbound_rule", true, 1},
		{"azurerm_lb.inspect", "azurerm_lb_rule", true, 0},
	} {
		side, r := sideOf(p, at(p, tc.address), tc.after)
		if got, known := side.Referring(r, tc.kind, "loadbalancer_id"); got != tc.want || !known {
			t.Errorf("%s, %s after %v: %d, %v, want %d", tc.address, tc.kind, tc.after, got, known, tc.want)
		}
	}
	p, err = Parse([]byte(referencePlan))
	if err != nil {
		t.Fatal(err)
	}
	if got, known := p.Referring(at(p, "aws_rds_cluster.main"), "aws_rds_cluster_instance", "cluster_identifier"); known {
		t.Errorf("with an instance that refers to one of a list, the cluster counts %d instances", got)
	}
}

// chainPlan chains a Gateway load balancer to two frontends of one load
// balancer and to a network interface, and holds a load balancer whose
// frontend names a gateway the plan passes in, which it cannot resolve.
const chainPlan = `{"format_version": "1.2",
"resource_changes": [
 {"address": "azurerm_lb.gateway", "mode": "managed", "type": "azurerm_lb", "provider_name": "registry.terraform.io/hashicorp/azurerm",
  "change": {"actions": ["create"], "after": {"sku": "Gateway"}, "after_unknown": {"id": true}}},
 {"address": "azurerm_lb.web", "mode": "managed", "type": "azurerm_lb", "provider_name": "registry.terraform.io/hashicorp/azurerm",
  "change": {"actions": ["create"], "after": {"sku": "Standard"}, "after_unknown": {"id": true}}},
 {"address": "azurerm_network_interface.vm", "mode": "managed", "type": "azurerm_network_interface", "provider_name": "registry.terraform.io/hashicorp/azurerm",
  "change": {"actions": ["create"], "after": {"name": "vm"}, "after_unknown": {"id": true}}},
 {"address": "azurerm_lb.elsewhere", "mode": "managed", "type": "azurerm_lb", "provider_name": "registry.terraform.io/hashicorp/azurerm",
  "change": {"actions": ["create"], "after": {"sku": "Standard"}, "after_unknown": {"id": true}}}
],
"configuration": {"root_module": {"resources": [
 {"address": "azurerm_lb.gateway", "mode": "managed", "type": "azurerm_lb", "name": "gateway", "expressions": {"sku": {"constant_value": "Gateway"}}},
 {"address": "azurerm_lb.web", "mode": "managed", "type": "azurerm_lb", "name": "web", "expressions": {"frontend_ip_configuration": [
  {"gateway_load_balancer_frontend_ip_configuration_id": {"references": ["azurerm_lb.gateway.frontend_ip_configuration[0].id", "azurerm_lb.gateway.frontend_ip_configuration[0]", "azurerm_lb.gateway.frontend_ip_configuration", "azurerm_lb.gateway"]}},
  {"name": {"constant_value": "plain"}},
  {"gateway_load_balancer_frontend_ip_configuration_id": {"references": ["azurerm_lb.gateway.frontend_ip_configuration[0].id", "azurerm_lb.gateway"]}}]}},
 {"address": "azurerm_network_interface.vm", "mode": "managed", "type": "azurerm_network_interface", "name": "vm", "expressions": {"ip_configuration": [
  {"gateway_load_balancer_frontend_ip_configuration_id": {"references": ["azurerm_lb.gateway.frontend_ip_configuration[0].id", "azurerm_lb.gateway"]}}]}}
]}}}`

// name is the name attribute of an object, empty when it has none.
func name(o Object) string {
	v, err := o.Get("name")
	if err != nil {
		return ""
	}
	text, _ := v.Raw.(string)
	return text
}

// TestReferringCountsEachBlockThatRefersToOne counts a Gateway load
// balancer's chains: each frontend block that names it counts, a block that
// names none does not, nor one that names a resource of another type, and a
// block whose reference the plan does not resolve leaves the count not told.
func TestReferringCountsEachBlockThatRefersToOne(t *testing.T) {
	p, err := Parse([]byte(chainPlan))
	if err != nil {
		t.Fatal(err)
	}
	at := func(address string) Resource {
		return p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })]
	}
	const frontends = "frontend_ip_configuration[].gateway_load_balancer_frontend_ip_configuration_id"
	if got, known := p.Referring(at("azurerm_lb.gateway"), "azurerm_lb", frontends); got != 2 || !known {
		t.Errorf("the gateway counts %d frontends, %v, want 2", got, known)
	}
	if got, known := p.Referring(at("azurerm_lb.gateway"), "azurerm_network_interface", "ip_configuration[].gateway_load_balancer_frontend_ip_configuration_id"); got != 1 || !known {
		t.Errorf("the gateway counts %d network interfaces, %v, want 1", got, known)
	}
	if got, known := p.Referring(at("azurerm_lb.web"), "azurerm_lb", frontends); got != 0 || !known {
		t.Errorf("the web load balancer counts %d frontends, %v, want 0", got, known)
	}
	if found, known := p.Referrers(at("azurerm_lb.gateway"), "azurerm_network_interface", "ip_configuration[].gateway_load_balancer_frontend_ip_configuration_id"); len(found) != 1 || !known || name(found[0]) != "vm" {
		t.Errorf("the gateway's network interfaces are %v, %v", found, known)
	}
	unresolved := strings.Replace(chainPlan, `"name": "vm", "expressions": {"ip_configuration": [`, `"name": "vm", "expressions": {"ip_configuration": [
  {"gateway_load_balancer_frontend_ip_configuration_id": {"references": ["var.gateway"]}},`, 1)
	if p, err = Parse([]byte(unresolved)); err != nil {
		t.Fatal(err)
	}
	if got, known := p.Referring(at("azurerm_lb.gateway"), "azurerm_network_interface", "ip_configuration[].gateway_load_balancer_frontend_ip_configuration_id"); known {
		t.Errorf("with a block that names a variable, the gateway counts %d network interfaces", got)
	}
	// A block that names a resource of the plan of another type refers to
	// that resource, which the plan knows, and not to this one.
	other := strings.Replace(chainPlan, `"name": "vm", "expressions": {"ip_configuration": [`, `"name": "vm", "expressions": {"ip_configuration": [
  {"gateway_load_balancer_frontend_ip_configuration_id": {"references": ["azurerm_network_interface.vm.id", "azurerm_network_interface.vm"]}},`, 1)
	if p, err = Parse([]byte(other)); err != nil {
		t.Fatal(err)
	}
	if got, known := p.Referring(at("azurerm_lb.gateway"), "azurerm_network_interface", "ip_configuration[].gateway_load_balancer_frontend_ip_configuration_id"); got != 1 || !known {
		t.Errorf("with a block that names a network interface, the gateway counts %d network interfaces, %v, want 1", got, known)
	}
}

// natPlan is a plan of two Google addresses and a VM whose network
// interface's access config, a block inside a block, takes one of them.
const natPlan = `{"format_version": "1.2",
"resource_changes": [
 {"address": "google_compute_address.bastion", "mode": "managed", "type": "google_compute_address", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {"name": "bastion"}, "after_unknown": {"address": true}}},
 {"address": "google_compute_address.spare", "mode": "managed", "type": "google_compute_address", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {"name": "spare"}, "after_unknown": {"address": true}}},
 {"address": "google_compute_instance.vm", "mode": "managed", "type": "google_compute_instance", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {"name": "vm"}, "after_unknown": {"id": true}}}
],
"configuration": {"root_module": {"resources": [
 {"address": "google_compute_address.bastion", "mode": "managed", "type": "google_compute_address", "name": "bastion", "expressions": {"name": {"constant_value": "bastion"}}},
 {"address": "google_compute_address.spare", "mode": "managed", "type": "google_compute_address", "name": "spare", "expressions": {"name": {"constant_value": "spare"}}},
 {"address": "google_compute_instance.vm", "mode": "managed", "type": "google_compute_instance", "name": "vm", "expressions": {"network_interface": [
  {"network": {"constant_value": "default"}, "access_config": [{"nat_ip": {"references": ["google_compute_address.bastion.address", "google_compute_address.bastion"]}}]}]}}
]}}}`

// TestReferringFollowsABlockInsideABlock counts the VM that takes an address
// through a block nested in another, and none for the address it does not
// take.
func TestReferringFollowsABlockInsideABlock(t *testing.T) {
	p, err := Parse([]byte(natPlan))
	if err != nil {
		t.Fatal(err)
	}
	at := func(address string) Resource {
		return p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })]
	}
	const natIP = "network_interface[].access_config[].nat_ip"
	for address, want := range map[string]int{"google_compute_address.bastion": 1, "google_compute_address.spare": 0} {
		if got, known := p.Referring(at(address), "google_compute_instance", natIP); got != want || !known {
			t.Errorf("%s counts %d VMs, %v, want %d", address, got, known, want)
		}
	}
}

// routerNATPlan is a plan of three Google addresses and a NAT gateway whose
// nat_ips lists two of them, which the plan does not know until apply, and
// a second gateway whose nat_ips goes through a local value.
const routerNATPlan = `{"format_version": "1.2",
"resource_changes": [
 {"address": "google_compute_address.a", "mode": "managed", "type": "google_compute_address", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {"name": "a"}, "after_unknown": {"self_link": true}}},
 {"address": "google_compute_address.b", "mode": "managed", "type": "google_compute_address", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {"name": "b"}, "after_unknown": {"self_link": true}}},
 {"address": "google_compute_address.spare", "mode": "managed", "type": "google_compute_address", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {"name": "spare"}, "after_unknown": {"self_link": true}}},
 {"address": "google_compute_router_nat.egress", "mode": "managed", "type": "google_compute_router_nat", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {"name": "egress"}, "after_unknown": {"nat_ips": true}}},
 {"address": "google_compute_router_nat.local", "mode": "managed", "type": "google_compute_router_nat", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {"name": "local"}, "after_unknown": {"nat_ips": true}}}
],
"configuration": {"root_module": {"resources": [
 {"address": "google_compute_address.a", "mode": "managed", "type": "google_compute_address", "name": "a", "expressions": {}},
 {"address": "google_compute_address.b", "mode": "managed", "type": "google_compute_address", "name": "b", "expressions": {}},
 {"address": "google_compute_address.spare", "mode": "managed", "type": "google_compute_address", "name": "spare", "expressions": {}},
 {"address": "google_compute_router_nat.egress", "mode": "managed", "type": "google_compute_router_nat", "name": "egress", "expressions": {
  "nat_ips": {"references": ["google_compute_address.a.self_link", "google_compute_address.a", "google_compute_address.b.self_link", "google_compute_address.b"]}}},
 {"address": "google_compute_router_nat.local", "mode": "managed", "type": "google_compute_router_nat", "name": "local", "expressions": {
  "nat_ips": {"references": ["local.addresses"]}}}
]}}}`

// TestTheReferencesOfABlockAreCounted counts the host group that a cluster's
// first node pool names, at the path a mapping writes for it.
func TestTheReferencesOfABlockAreCounted(t *testing.T) {
	p, err := Parse([]byte(`{"format_version": "1.2", "resource_changes": [
 {"address": "azurerm_dedicated_host_group.main", "mode": "managed", "type": "azurerm_dedicated_host_group", "name": "main", "change": {"actions": ["create"], "before": null, "after": {}}},
 {"address": "azurerm_kubernetes_cluster.main", "mode": "managed", "type": "azurerm_kubernetes_cluster", "name": "main", "change": {"actions": ["create"], "before": null, "after": {}}}
], "configuration": {"root_module": {"resources": [
 {"address": "azurerm_dedicated_host_group.main", "mode": "managed", "type": "azurerm_dedicated_host_group", "name": "main", "expressions": {}},
 {"address": "azurerm_kubernetes_cluster.main", "mode": "managed", "type": "azurerm_kubernetes_cluster", "name": "main", "expressions": {
  "default_node_pool": [{"host_group_id": {"references": ["azurerm_dedicated_host_group.main.id", "azurerm_dedicated_host_group.main"]}}]}}
]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cluster := p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Type == "azurerm_kubernetes_cluster" })]
	if got := p.RefCount(cluster, "default_node_pool[0].host_group_id", "azurerm_dedicated_host_group"); got != 1 {
		t.Errorf("the first node pool names %d host groups, want 1", got)
	}
}

// TestAListOfReferencesIsCountedItemByItem counts the gateway that lists
// each address once for that address and none for the address no gateway
// lists, while the gateway whose list the plan does not resolve makes the
// count unknown; RefCount counts the two addresses the first gateway names,
// and none for the second.
func TestAListOfReferencesIsCountedItemByItem(t *testing.T) {
	p, err := Parse([]byte(routerNATPlan))
	if err != nil {
		t.Fatal(err)
	}
	at := func(address string) Resource {
		return p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })]
	}
	if got, known := p.Referring(at("google_compute_address.a"), "google_compute_router_nat", "nat_ips[]"); known {
		t.Errorf("with a list through a local value, address a counts %d gateways and says it knows", got)
	}
	if got := p.RefCount(at("google_compute_router_nat.egress"), "nat_ips", "google_compute_address"); got != 2 {
		t.Errorf("the gateway names %d addresses, want 2", got)
	}
	if got := p.RefCount(at("google_compute_router_nat.local"), "nat_ips", "google_compute_address"); got != 0 {
		t.Errorf("the gateway through a local value names %d addresses, want 0", got)
	}
	resolved, err := Parse([]byte(strings.Replace(routerNATPlan, `"local.addresses"`, `"google_compute_address.a.self_link", "google_compute_address.a"`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	p = resolved
	for address, want := range map[string]int{"google_compute_address.a": 2, "google_compute_address.b": 1, "google_compute_address.spare": 0} {
		if got, known := p.Referring(at(address), "google_compute_router_nat", "nat_ips[]"); got != want || !known {
			t.Errorf("%s counts %d gateways, %v, want %d", address, got, known, want)
		}
	}
}

// TestEachQuestionOfWhatRefersKeepsItsOwnAnswer asks one plan the same
// question of each side of the change and of another type: the gateway that
// lists address a is new and the one that lists only b is deleted, so each
// counts on its own side, and none lists a network. A deposed object of address a, which has its address, does not
// count the gateway twice.
func TestEachQuestionOfWhatRefersKeepsItsOwnAnswer(t *testing.T) {
	const network = ` {"address": "google_compute_network.main", "mode": "managed", "type": "google_compute_network", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {"name": "main"}}},
 {"address": "google_compute_address.a", "deposed": "00000001", "mode": "managed", "type": "google_compute_address", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["delete"], "before": {"name": "a"}}},
 {"address": "google_compute_address.b"`
	text := strings.Replace(routerNATPlan, `"local.addresses"`, `"google_compute_address.b.self_link", "google_compute_address.b"`, 1)
	text = strings.Replace(text, `{"actions": ["create"], "after": {"name": "local"}, "after_unknown": {"nat_ips": true}}`, `{"actions": ["delete"], "before": {"name": "local"}}`, 1)
	p, err := Parse([]byte(strings.Replace(text, ` {"address": "google_compute_address.b"`, network, 1)))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		address string
		after   bool
		want    int
	}{
		{"google_compute_address.a", true, 1},
		{"google_compute_address.b", true, 1},
		{"google_compute_address.b", false, 1},
		{"google_compute_network.main", true, 0},
		{"google_compute_address.a", true, 1},
	} {
		r := p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == c.address })]
		side, r := sideOf(p, r, c.after)
		if got, known := side.Referring(r, "google_compute_router_nat", "nat_ips[]"); got != c.want || !known {
			t.Errorf("%s counts %d gateways, %v, want %d, on the side after the change: %v", c.address, got, known, c.want, c.after)
		}
	}
}

// keyedPlan holds groups that pick their template by their own key: with
// for_each, with count, through a module's input, and in the ways that do
// not say which template is meant.
const keyedPlan = `{"format_version": "1.2", "resource_changes": [
 {"address": "aws_launch_template.t[\"a.b\"]", "mode": "managed", "type": "aws_launch_template", "change": {"actions": ["create"], "after": {"instance_type": "one"}}},
 {"address": "aws_launch_template.t[\"c\"]", "mode": "managed", "type": "aws_launch_template", "change": {"actions": ["create"], "after": {"instance_type": "two"}}},
 {"address": "aws_launch_template.n[0]", "mode": "managed", "type": "aws_launch_template", "change": {"actions": ["create"], "after": {"instance_type": "zero"}}},
 {"address": "aws_launch_template.n[1]", "mode": "managed", "type": "aws_launch_template", "change": {"actions": ["create"], "after": {"instance_type": "first"}}},
 {"address": "aws_launch_template.one", "mode": "managed", "type": "aws_launch_template", "change": {"actions": ["create"], "after": {"instance_type": "only"}}},
 {"address": "aws_autoscaling_group.each[\"a.b\"]", "mode": "managed", "type": "aws_autoscaling_group", "change": {"actions": ["create"], "after": {}}},
 {"address": "aws_autoscaling_group.each[\"other\"]", "mode": "managed", "type": "aws_autoscaling_group", "change": {"actions": ["create"], "after": {}}},
 {"address": "aws_autoscaling_group.counted[1]", "mode": "managed", "type": "aws_autoscaling_group", "change": {"actions": ["create"], "after": {}}},
 {"address": "aws_autoscaling_group.value[\"c\"]", "mode": "managed", "type": "aws_autoscaling_group", "change": {"actions": ["create"], "after": {}}},
 {"address": "aws_autoscaling_group.both[\"c\"]", "mode": "managed", "type": "aws_autoscaling_group", "change": {"actions": ["create"], "after": {}}},
 {"address": "aws_autoscaling_group.single[\"c\"]", "mode": "managed", "type": "aws_autoscaling_group", "change": {"actions": ["create"], "after": {}}},
 {"address": "module.pool[\"c\"].aws_autoscaling_group.g[0]", "mode": "managed", "type": "aws_autoscaling_group", "change": {"actions": ["create"], "after": {}}},
 {"address": "module.pool[\"a.b\"].aws_launch_template.own", "mode": "managed", "type": "aws_launch_template", "change": {"actions": ["create"], "after": {"instance_type": "of a.b"}}},
 {"address": "module.pool[\"c\"].aws_launch_template.own", "mode": "managed", "type": "aws_launch_template", "change": {"actions": ["create"], "after": {"instance_type": "of c"}}},
 {"address": "module.pool[\"c\"].aws_autoscaling_group.own", "mode": "managed", "type": "aws_autoscaling_group", "change": {"actions": ["create"], "after": {}}}
], "configuration": {"root_module": {"resources": [
 {"address": "aws_autoscaling_group.each", "expressions": {"launch_template": [{"id": {"references": ["aws_launch_template.t", "each.key"]}}]}},
 {"address": "aws_autoscaling_group.counted", "expressions": {"launch_template": [{"id": {"references": ["aws_launch_template.n", "count.index"]}}]}},
 {"address": "aws_autoscaling_group.value", "expressions": {"launch_template": [{"id": {"references": ["aws_launch_template.t", "each.value"]}}]}},
 {"address": "aws_autoscaling_group.both", "expressions": {"launch_template": [{"id": {"references": ["aws_launch_template.t", "each.key", "each.value.old", "each.value"]}}]}},
 {"address": "aws_autoscaling_group.single", "expressions": {"launch_template": [{"id": {"references": ["aws_launch_template.one.id", "aws_launch_template.one", "each.key"]}}]}}
], "module_calls": {"pool": {"expressions": {"template": {"references": ["aws_launch_template.t", "each.key"]}}, "module": {"resources": [
 {"address": "aws_autoscaling_group.g", "expressions": {"launch_template": [{"id": {"references": ["var.template"]}}]}},
 {"address": "aws_autoscaling_group.own", "expressions": {"launch_template": [{"id": {"references": ["aws_launch_template.own.id", "aws_launch_template.own"]}}]}}
]}}}}}}`

// TestAReferenceByEachKeyIsReadAsTheOneWithTheSameKey resolves a template
// picked by the group's own key and says it did, takes the key of the module
// call for a module's input, and leaves open one picked by a value, by more
// than the key, or by a key no template has. A module's instance refers to
// its own resources, which takes no reading.
func TestAReferenceByEachKeyIsReadAsTheOneWithTheSameKey(t *testing.T) {
	p, err := Parse([]byte(keyedPlan))
	if err != nil {
		t.Fatal(err)
	}
	for address, want := range map[string][2]string{
		`aws_autoscaling_group.each["a.b"]`:           {"one", `aws_launch_template.t["a.b"]`},
		`aws_autoscaling_group.each["other"]`:         {"not told", ""},
		`aws_autoscaling_group.counted[1]`:            {"first", `aws_launch_template.n[1]`},
		`aws_autoscaling_group.value["c"]`:            {"not told", ""},
		`aws_autoscaling_group.both["c"]`:             {"not told", ""},
		`aws_autoscaling_group.single["c"]`:           {"only", ""},
		`module.pool["c"].aws_autoscaling_group.g[0]`: {"two", `aws_launch_template.t["c"]`},
		`module.pool["c"].aws_autoscaling_group.own`:  {"of c", ""},
	} {
		r := p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })]
		got := "not told"
		if template, ok := p.Referenced(r, "launch_template[].id", "aws_launch_template"); ok {
			value, err := template.Get("instance_type")
			if err != nil {
				t.Fatal(err)
			}
			got = value.Raw.(string)
		}
		if by := p.ReadByKey(r, "launch_template[].id", "aws_launch_template"); got != want[0] || by != want[1] {
			t.Errorf("%s: %s, read by its key as %q; want %s, %q", address, got, by, want[0], want[1])
		}
	}
	// A group whose template is not told may refer to any of them, so what
	// refers to one is not known.
	template := p.Resources[0]
	if _, known := p.Referring(template, "aws_autoscaling_group", "launch_template[].id"); known {
		t.Error("the groups of a template are counted beside one whose template is not told")
	}
	if from, to := p.ReferrerByKey(template, "aws_autoscaling_group", "launch_template[].id"); from != "" || to != "" {
		t.Errorf("a count that is not known was read from %s as %s", from, to)
	}
}

// TestWhatRefersByItsKeyCountsForTheOneWithTheSameKey counts the groups of
// each template where every group's is told: a group that picks its template
// by its own key counts for the one with that key and says so, and the other
// copies of the template, which no group is read as, say which reading left
// them out. A template that is one of a kind takes no reading.
func TestWhatRefersByItsKeyCountsForTheOneWithTheSameKey(t *testing.T) {
	var told []string
	for line := range strings.Lines(keyedPlan) {
		if !strings.Contains(line, `aws_autoscaling_group.each[\"other`) && !strings.Contains(line, `aws_autoscaling_group.value[`) && !strings.Contains(line, `aws_autoscaling_group.both[`) {
			told = append(told, line)
		}
	}
	p, err := Parse([]byte(strings.Join(told, "")))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		address, referrer, from, to string
	}{
		{`aws_launch_template.t["a.b"]`, `aws_autoscaling_group.each["a.b"]`, `aws_autoscaling_group.each["a.b"]`, `aws_launch_template.t["a.b"]`},
		{`aws_launch_template.t["c"]`, `module.pool["c"].aws_autoscaling_group.g[0]`, `module.pool["c"].aws_autoscaling_group.g[0]`, `aws_launch_template.t["c"]`},
		{`aws_launch_template.n[0]`, "", `aws_autoscaling_group.counted[1]`, `aws_launch_template.n[1]`},
		{`aws_launch_template.n[1]`, `aws_autoscaling_group.counted[1]`, `aws_autoscaling_group.counted[1]`, `aws_launch_template.n[1]`},
		{`aws_launch_template.one`, `aws_autoscaling_group.single["c"]`, "", ""},
		{`module.pool["c"].aws_launch_template.own`, `module.pool["c"].aws_autoscaling_group.own`, "", ""},
		{`module.pool["a.b"].aws_launch_template.own`, "", "", ""},
	} {
		r := p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == tc.address })]
		found, known := p.ReferrerAddresses(r, "aws_autoscaling_group", "launch_template[].id")
		if !known || strings.Join(found, ", ") != tc.referrer {
			t.Errorf("%s: referred to by %q, %v, want %q", tc.address, found, known, tc.referrer)
		}
		if from, to := p.ReferrerByKey(r, "aws_autoscaling_group", "launch_template[].id"); from != tc.from || to != tc.to {
			t.Errorf("%s: %q read as %q, want %q as %q", tc.address, from, to, tc.from, tc.to)
		}
	}
}

// TestReferencedAllReadsTheAttributesOfABlock reads what the blocks of a
// replicated VM name, where the configuration states the references of each
// attribute and not of the blocks together.
func TestReferencedAllReadsTheAttributesOfABlock(t *testing.T) {
	p, err := Parse([]byte(`{"format_version":"1.2","terraform_version":"1.17.3","planned_values":{},
"resource_changes":[
{"address":"azurerm_managed_disk.a","mode":"managed","type":"azurerm_managed_disk","name":"a","provider_name":"registry.terraform.io/hashicorp/azurerm","change":{"actions":["create"],"before":null,"after":{"disk_size_gb":64},"after_unknown":{"id":true}}},
{"address":"azurerm_managed_disk.b","mode":"managed","type":"azurerm_managed_disk","name":"b","provider_name":"registry.terraform.io/hashicorp/azurerm","change":{"actions":["create"],"before":null,"after":{"disk_size_gb":128},"after_unknown":{"id":true}}},
{"address":"azurerm_site_recovery_replicated_vm.a","mode":"managed","type":"azurerm_site_recovery_replicated_vm","name":"a","provider_name":"registry.terraform.io/hashicorp/azurerm","change":{"actions":["create"],"before":null,"after":{"managed_disk":[{},{}]},"after_unknown":{"managed_disk":[{"disk_id":true},{"disk_id":true}]}}}],
"configuration":{"root_module":{"resources":[
{"address":"azurerm_managed_disk.a","mode":"managed","type":"azurerm_managed_disk","name":"a","expressions":{}},
{"address":"azurerm_managed_disk.b","mode":"managed","type":"azurerm_managed_disk","name":"b","expressions":{}},
{"address":"azurerm_site_recovery_replicated_vm.a","mode":"managed","type":"azurerm_site_recovery_replicated_vm","name":"a","expressions":{"managed_disk":[
{"disk_id":{"references":["azurerm_managed_disk.b.id","azurerm_managed_disk.b"]}},{"disk_id":{"references":["azurerm_managed_disk.a.id","azurerm_managed_disk.a"]}}]}}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	r := p.Resources[2]
	var sizes []string
	for _, disk := range p.ReferencedAll(r, "managed_disk", "azurerm_managed_disk") {
		size, err := disk.Get("disk_size_gb")
		if err != nil {
			t.Fatal(err)
		}
		sizes = append(sizes, fmt.Sprint(size.Raw))
	}
	if !slices.Equal(sizes, []string{"64", "128"}) || p.RefCount(r, "managed_disk", "azurerm_managed_disk") != 2 {
		t.Errorf("the blocks name disks of %q", sizes)
	}
	if got := p.RefCount(r, "managed", "azurerm_managed_disk"); got != 0 {
		t.Errorf("a name that starts the block's counts %d", got)
	}
}
