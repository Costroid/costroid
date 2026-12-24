package plan

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// unlistedPlan is a plan of one resource, in the module web, whose configuration
// sets what listed holds.
func unlistedPlan(t *testing.T, kind, actions, before, after, unknown, listed string) (*Plan, Resource) {
	t.Helper()
	p, err := Parse(fmt.Appendf(nil, `{"format_version": "1.2", "resource_changes": [{"address": "module.web[\"a\"].%[1]s.r[0]", "mode": "managed", "type": %[1]q, "name": "r",
		"provider_name": "registry.terraform.io/hashicorp/any", "change": {"actions": [%[2]s], "before": %[3]s, "after": %[4]s, "after_unknown": %[5]s}}],
		"configuration": {"root_module": {"module_calls": {"web": {"module": {"resources": [{"address": "%[1]s.r", "mode": "managed", "type": %[1]q, "name": "r", "expressions": %[6]s}]}}}}}}`,
		kind, actions, before, after, unknown, listed))
	if err != nil {
		t.Fatal(err)
	}
	return p, p.Resources[0]
}

func TestConfiguredOfABlockADynamicOneMakes(t *testing.T) {
	const (
		create, update, stays = `"create"`, `"update"`, `"no-op"`
		template, other       = `"launch_template": [{"id": "lt-1"}]`, `"launch_template": [{"id": "lt-2"}]`
		mixed                 = `"mixed_instances_policy": [{"launch_template": []}]`
		none                  = `"launch_template": [], "mixed_instances_policy": []`
		pool                  = `"node_pool": [{"name": "work"}]`
	)
	for _, c := range []struct {
		name, kind, actions, before, after, unknown, listed string
		block                                               string
		now, was                                            bool
	}{
		{"made", "aws_instance", create, `null`, `{"ebs_block_device": [{"volume_size": 5}]}`, `{"ebs_block_device": [{"volume_id": true}]}`, `{}`, "ebs_block_device", true, false},
		{"made and filled in", "aws_instance", create, `null`, `{}`, `{"ebs_block_device": true}`, `{}`, "ebs_block_device", false, false},
		{"made and empty", "aws_wafv2_web_acl", create, `null`, `{"rule": []}`, `{"rule": []}`, `{}`, "rule", false, false},
		{"made and waiting", "aws_wafv2_web_acl", create, `null`, `{}`, `{"rule": true}`, `{}`, "rule", true, false},
		{"an attribute is no block", "aws_lambda_function", create, `null`, `{"architectures": ["arm64"]}`, `{}`, `{}`, "architectures", false, false},
		{"stays", "aws_wafv2_web_acl", stays, `{"rule": [{"name": "a"}]}`, `{"rule": [{"name": "a"}]}`, `{}`, `{}`, "rule", true, true},
		{"added", "aws_wafv2_web_acl", update, `{"rule": []}`, `{"rule": [{"name": "a"}]}`, `{}`, `{}`, "rule", true, false},
		{"taken away", "aws_wafv2_web_acl", update, `{"rule": [{"name": "a"}]}`, `{"rule": []}`, `{}`, `{}`, "rule", false, true},
		{"resized, with what the apply tells", "aws_instance", update, `{"ebs_block_device": [{"volume_id": "v", "volume_size": 5}]}`, `{"ebs_block_device": [{"volume_size": 9}]}`, `{"ebs_block_device": [{"volume_id": true}]}`, `{}`, "ebs_block_device", true, true},
		{"of a server that is replaced", "aws_instance", `"delete", "create"`, `{"ebs_block_device": [{"volume_id": "v"}]}`, `{}`, `{"ebs_block_device": true}`, `{}`, "ebs_block_device", false, true},
		{"filled in again by a replacement", "aws_launch_configuration", `"delete", "create"`, `{"ebs_block_device": [{"snapshot_id": "snap-1"}]}`, `{}`, `{"ebs_block_device": true}`, `{}`, "ebs_block_device", false, false},
		{"a root volume that runs", "aws_instance", stays, `{"root_block_device": [{"volume_size": 8}]}`, `{"root_block_device": [{"volume_size": 8}]}`, `{}`, `{}`, "root_block_device", false, false},
		{"a root volume that grows", "aws_instance", update, `{"root_block_device": [{"volume_size": 8}]}`, `{"root_block_device": [{"volume_size": 9}]}`, `{}`, `{}`, "root_block_device", true, true},
		{"what a table was warmed to", "aws_dynamodb_table", stays, `{"warm_throughput": [{"read_units_per_second": 9}]}`, `{"warm_throughput": [{"read_units_per_second": 9}]}`, `{}`, `{}`, "warm_throughput", false, false},

		{"pools of a new cluster", "google_container_cluster", create, `null`, `{` + pool + `}`, `{}`, `{}`, "node_pool", true, false},
		{"pools with no default one", "google_container_cluster", stays, `{` + pool + `}`, `{` + pool + `}`, `{}`, `{}`, "node_pool", true, true},
		{"pools beside the default one", "google_container_cluster", stays, `{"node_pool": [{"name": "default-pool"}, {"name": "work"}]}`, `{"node_pool": [{"name": "default-pool"}, {"name": "work"}]}`, `{}`, `{}`, "node_pool", false, false},
		{"pools in place of the default one", "google_container_cluster", stays, `{"remove_default_node_pool": true, ` + pool + `}`, `{"remove_default_node_pool": true, ` + pool + `}`, `{}`, `{}`, "node_pool", false, false},

		{"a group's policy", "aws_autoscaling_group", stays, `{"launch_template": [], ` + mixed + `}`, `{"launch_template": [], ` + mixed + `}`, `{}`, `{}`, "mixed_instances_policy", true, true},
		{"the policy a group moves to", "aws_autoscaling_group", update, `{` + template + `}`, `{` + template + `, ` + mixed + `}`, `{}`, `{}`, "mixed_instances_policy", true, false},
		{"the template it leaves", "aws_autoscaling_group", update, `{` + template + `}`, `{` + template + `, ` + mixed + `}`, `{}`, `{}`, "launch_template", false, true},
		{"the policy a group leaves for a listed template", "aws_autoscaling_group", update, `{` + mixed + `}`, `{` + other + `, ` + mixed + `}`, `{}`, `{"launch_template": [{}]}`, "mixed_instances_policy", false, true},
		{"neither", "aws_autoscaling_group", stays, `{` + none + `}`, `{` + none + `}`, `{}`, `{}`, "launch_template", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, r := unlistedPlan(t, c.kind, c.actions, c.before, c.after, c.unknown, c.listed)
			if got := p.Configured(r, c.block); got != c.now {
				t.Errorf("configured after the change: %v, want %v", got, c.now)
			}
			if r.Creates() {
				return
			}
			if stood, before := p.Stood(r); stood.Configured(before, c.block) != c.was {
				t.Errorf("configured before the change: %v, want %v", !c.was, c.was)
			}
		})
	}
}

// TestNeverFilledIsWhatRealPlansShow holds the table to the golden plans, which
// Terraform wrote: a new resource that leaves the block out states it as empty,
// and one that a provider fills in would state it as known after apply.
func TestNeverFilledIsWhatRealPlansShow(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "estimate", "testdata", "plans", "*", "plan.json"))
	if err != nil || len(files) == 0 {
		t.Fatal("no golden plans", err)
	}
	seen := map[string]bool{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var doc document
		if json.Unmarshal(data, &doc) != nil || doc.FormatVersion == "" {
			continue // Several plans of another program in one file.
		}
		p := newPlan()
		p.configure("", doc.Configuration.RootModule, 0)
		for _, change := range doc.ResourceChanges {
			if r := change.resource(); r.Creates() {
				for _, name := range neverFilled[r.Type] {
					switch listed := p.set[r.configAddress]; {
					case listed == nil || listed[name]:
					case descend(r.After.unknown, step{key: name}) == true:
						t.Errorf("%s: %s of %s is known after apply, though its configuration leaves it out", file, name, r.Address)
					default:
						seen[r.Type+"."+name] = true
					}
				}
			}
		}
	}
	for kind, names := range neverFilled {
		for _, name := range names {
			if !seen[kind+"."+name] {
				t.Errorf("no golden plan has a new %s without %s", kind, name)
			}
		}
	}
}
