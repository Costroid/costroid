package estimate

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

func keysOf(t *testing.T, f fixture, data []byte, file *usage.File) []ResourceKeys {
	t.Helper()
	p, err := plan.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := Keys(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: estimatetest.At})
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

// say writes a key as a line: what the estimate does without it, and what one
// more unit costs.
func (k Key) say() string {
	line := k.Name
	switch {
	case k.Assumed:
		line += ", taken as " + k.Default
	case k.Optional:
		line += ", not counted"
	default:
		line += ", left out"
	}
	if k.Beside {
		line += ", beside others"
	}
	if k.PerUnit.Sign() > 0 {
		line += ", " + k.PerUnit.String()
	}
	if k.WithOthers {
		line += " with others"
	}
	return line
}

func TestKeysSaysWhatEachKeyIsWorth(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct {
		golden, address string
		want            []string
		replaces        int
	}{
		// availability_zones takes the place of the plan's own zones.
		{"typical", "aws_instance.web", []string{
			"operating_system, taken as Linux",
			"public_ipv4_addresses, left out, 4.464",
			"internet_egress_gb, left out, 0.08",
			"cross_zone_gb, left out, 0.022",
			"cross_region_gb, left out",
			"cross_region_to, left out",
		}, 1},
		// A duration is asked for once the requests are stated.
		{"lambda-typical", "aws_lambda_function.hook", []string{
			"requests, left out, 0.0000003",
			"average_duration_ms, left out, beside others, 0.0000000025 with others",
		}, 0},
		// The group's size is not in the plan, which states the least of it.
		{"asg-typical", "aws_autoscaling_group.batch", []string{
			"operating_system, taken as Linux",
			"instances, taken as 0, 2505.77",
			"public_ipv4_addresses, left out, 4.464",
			"internet_egress_gb, left out, 0.08",
			"cross_zone_gb, left out, 0.022",
			"cross_region_gb, left out",
			"cross_region_to, left out",
		}, 1},
		// The volume type picks a price once it is stated, and no word stands
		// in for it. node_volume_gb takes the place of the plan's own size.
		{"nodes-typical", "aws_eks_node_group.general", []string{
			"node_volume_type, left out",
			"public_ipv4_addresses, left out, 4.464",
			"internet_egress_gb, left out, 0.08",
			"cross_zone_gb, left out, 0.022",
			"cross_region_gb, left out",
			"cross_region_to, left out",
		}, 1},
		// Two words serve one number.
		{"accelerator-minimal", "aws_globalaccelerator_accelerator.api", []string{
			"accelerated_gb, left out, 0.019",
			"client_location, taken as NA, beside others",
			"endpoint_location, taken as EU, beside others",
		}, 0},
		// The data waits for the tasks, whose launch type the plan does not
		// know, and its Region still stands below it.
		{"ecs-unknowns", "aws_ecs_service.default", []string{
			"fargate_spot_tasks, not counted, 11.532",
			"fargate_tasks, not counted, 11.532",
			"spot_price_percent, taken as 100, beside others, 0.11532 with others",
			"internet_egress_gb, left out, beside others, 0.08 with others",
			"cross_zone_gb, left out, beside others, 0.022 with others",
			"cross_region_gb, left out, beside others",
			"cross_region_to, left out, beside others",
		}, 0},
	} {
		doc := readDocument(t, filepath.Join("testdata/plans", tc.golden))
		keys := keysOf(t, f, doc.with(doc.changes()), nil)
		n := slices.IndexFunc(keys, func(r ResourceKeys) bool { return r.Address == tc.address })
		if n < 0 {
			t.Errorf("%s: %s asks for nothing", tc.golden, tc.address)
			continue
		}
		var got []string
		for _, key := range keys[n].Keys {
			got = append(got, key.say())
		}
		if !slices.Equal(got, tc.want) || keys[n].Replaces != tc.replaces || len(keys[n].Asked) != len(got)+tc.replaces {
			t.Errorf("%s: %d keys replace a value of the plan, %d are asked for, and the others are\n%s", tc.address, keys[n].Replaces, len(keys[n].Asked), strings.Join(got, "\n"))
		}
	}
}

// TestAKeySaysItsWordsInAzuresNames asks for the keys of resources of azapi: what
// a key is, and why the estimate takes a value without it, name the properties
// of the body.
func TestAKeySaysItsWordsInAzuresNames(t *testing.T) {
	const resource = `{"address": "azapi_resource.%[1]s", "mode": "managed", "type": "azapi_resource", "name": "%[1]s",
		"provider_name": "registry.terraform.io/azure/azapi", "change": {"actions": ["create"], "before": null,
			"after_unknown": {"parent_id": true}, "after": {"type": "%[2]s@2025-02-01", "location": %[3]s, "body": {"properties": %[4]s}}}}`
	const refers = `{"address": "azapi_resource.%[1]s", "mode": "managed", "type": "azapi_resource", "name": "%[1]s",
		"provider_config_key": "azapi", "expressions": {"parent_id": {"references": ["azapi_resource.%[2]s.id", "azapi_resource.%[2]s"]}}}`
	data := fmt.Sprintf(`{"format_version": "1.2", "resource_changes": [%s, %s, %s, %s], "configuration": {"root_module": {"resources": [%s, %s]}}}`,
		fmt.Sprintf(resource, "cluster", "Microsoft.ContainerService/managedClusters", `"westeurope"`, "{}"),
		fmt.Sprintf(resource, "pool", "Microsoft.ContainerService/managedClusters/agentPools", "null", `{"enableAutoScaling": true, "minCount": 2, "vmSize": "Standard_D2s_v5"}`),
		fmt.Sprintf(resource, "logs", "Microsoft.OperationalInsights/workspaces", `"westeurope"`, "{}"),
		fmt.Sprintf(resource, "table", "Microsoft.OperationalInsights/workspaces/tables", "null", `{"plan": "Basic", "retentionInDays": 30, "totalRetentionInDays": 90}`),
		fmt.Sprintf(refers, "pool", "cluster"), fmt.Sprintf(refers, "table", "logs"))
	said := map[string]string{}
	for _, r := range keysOf(t, newFixture(t), []byte(data), nil) {
		for _, key := range r.Keys {
			said[r.Address+" "+key.Name] = key.Description + " " + key.Reason
		}
	}
	for key, want := range map[string]string{
		"azapi_resource.pool nodes":         "the pool scales, and is priced at body.properties.minCount",
		"azapi_resource.table long_term_gb": "past its body.properties.retentionInDays, up to its body.properties.totalRetentionInDays, on average",
	} {
		if !strings.Contains(said[key], want) {
			t.Errorf("%s says %q, want %q", key, said[key], want)
		}
	}
}

// TestASensitiveValueIsInNoKey marks the least size of an Auto Scaling group
// and its instance type as sensitive: neither the value the estimate takes
// without the count of instances nor the price of one more is told.
func TestASensitiveValueIsInNoKey(t *testing.T) {
	f := newFixture(t)
	doc := readDocument(t, "testdata/plans/asg-typical")
	of := func() Key {
		for _, r := range keysOf(t, f, doc.with(doc.changes()), nil) {
			for _, key := range r.Keys {
				if r.Address == "aws_autoscaling_group.batch" && key.Name == "instances" {
					return key
				}
			}
		}
		t.Fatal("the group asks for no count of instances")
		return Key{}
	}
	for _, change := range doc.changes() {
		if change["address"] == "aws_autoscaling_group.batch" {
			inner := change["change"].(map[string]any)
			inner["after"].(map[string]any)["min_size"] = 7
			if key := of(); key.Default != "7" || key.PerUnit.Sign() == 0 {
				t.Fatalf("a least size the plan shows: %s", key.say())
			}
			inner["after_sensitive"] = map[string]any{"min_size": true}
		}
	}
	if key := of(); !key.Assumed || key.Default != "" {
		t.Errorf("a sensitive least size is told: %s", key.say())
	}
	for _, change := range doc.changes() {
		if change["type"] == "aws_launch_template" {
			change["change"].(map[string]any)["after_sensitive"] = map[string]any{"instance_type": true}
		}
	}
	if key := of(); key.PerUnit.Sign() != 0 {
		t.Errorf("the price of a sensitive instance type is told: %s", key.say())
	}
}

// TestAWrittenUsageFileChangesNoFigure writes each golden's keys into a new
// usage file, and into the golden's own: the estimate reads both, and gives
// the same rows and the same parts left out as without them. The golden's own
// file keeps every line, and a file that names every key takes no more.
func TestAWrittenUsageFileChangesNoFigure(t *testing.T) {
	f := newFixture(t)
	var written atomic.Int64
	eachGolden(t, func(t *testing.T, dir string) {
		doc := readDocument(t, dir)
		data := doc.with(doc.changes())
		same := func(got, want *Result) {
			t.Helper()
			if !bytes.Equal(rowsOf(t, got, data), rowsOf(t, want, data)) || !reflect.DeepEqual(leftOut(got), leftOut(want)) {
				t.Errorf("%s: the keys with no value changed the estimate", dir)
			}
		}
		parsed := func(text []byte) *usage.File {
			t.Helper()
			file, err := usage.Parse(text)
			if err != nil {
				t.Fatalf("%s: %v:\n%s", dir, err, text)
			}
			return file
		}
		keys := keysOf(t, f, data, nil)
		if len(keys) == 0 {
			return
		}
		text, err := usage.Write([]string{"head"}, []string{"foot"}, blocksOf(keys, nil))
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		file := parsed(text)
		same(estimateOf(t, f, data, file), estimateOf(t, f, data, &usage.File{}))
		if more := blocksOf(keys, file); len(more) > 0 {
			t.Errorf("%s: the file lacks %v", dir, more)
		}
		written.Add(1)

		own, err := os.ReadFile(filepath.Join(dir, "usage.yaml"))
		if err != nil {
			return
		}
		file = parsed(own)
		more := blocksOf(keysOf(t, f, data, file), file)
		added, err := usage.Add(own, []string{"foot"}, more)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		same(estimateOf(t, f, data, parsed(added)), estimateOf(t, f, data, file))
		rest := strings.SplitAfter(string(added), "\n")
		for _, line := range strings.SplitAfter(string(own), "\n") {
			n := slices.Index(rest, line)
			if n < 0 {
				t.Errorf("%s: the file lost the line %q:\n%s", dir, line, added)
				break
			}
			rest = rest[n+1:]
		}
	})
	if written.Load() < 100 {
		t.Errorf("only %d goldens ask for a key", written.Load())
	}
}

// blocksOf makes an entry of each resource, with the keys file does not name.
func blocksOf(keys []ResourceKeys, file *usage.File) []usage.Block {
	var out []usage.Block
	for _, r := range keys {
		block := usage.Block{Key: r.Address}
		for _, key := range r.Keys {
			if !file.Names(r.Of, key.Name) {
				block.Lines = append(block.Lines, usage.Line{Name: key.Name, Comment: []string{key.Description}})
			}
		}
		if len(block.Lines) > 0 {
			out = append(out, block)
		}
	}
	return out
}

func leftOut(r *Result) []LeftOut {
	var out []LeftOut
	for _, resource := range r.Resources {
		out = append(out, resource.LeftOut...)
	}
	return out
}
