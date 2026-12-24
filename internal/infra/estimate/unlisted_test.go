package estimate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestRealPlansOfDynamicBlocks prices plans that Terraform 1.17.3 and its AWS
// provider 6.75.0 wrote of the main.tf beside each, with no account. The
// running one reads the state beside it, whose ids are invented.
func TestRealPlansOfDynamicBlocks(t *testing.T) {
	f := newFixture(t)
	read := func(path ...string) []byte {
		data, err := os.ReadFile(filepath.Join(append([]string{"testdata", "dynamic-blocks"}, path...)...))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, c := range []struct{ name, before, after string }{
		// A server at 744 hours of USD 0.10 with 8 GB and 1,000 GB at 0.08 is
		// 155.04. A table that reads 100 units and its index 400 at 0.0002 an
		// hour, and that write 50 and 200 at 0.0009, is 241.80. A web ACL at
		// 4.10 with five rules at 0.90 is 8.60.
		{"made", "0", "405.44"},
		// The same server and web ACL, and another server with 8 GB whose
		// 500 GB are a volume of their own, attached to it: 75.04 and 40.
		{"running", "278.68", "278.68"},
	} {
		before, after := estimateOf(t, f, read(c.name, "plan.json"), &usage.File{}).Totals()
		if before.String() != c.before || after.String() != c.after {
			t.Errorf("%s: USD %s before the change and %s after it, want %s and %s", c.name, before, after, c.before, c.after)
		}
	}
	state, err := plan.ParseStates(plan.StateFile{Name: "state", Data: read("running", "terraform.tfstate")})
	if err != nil {
		t.Fatal(err)
	}
	result, err := Run(Options{Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At, Plan: state})
	if err != nil {
		t.Fatal(err)
	}
	if _, after := result.Totals(); after.String() != "278.68" {
		t.Errorf("the state comes to USD %s, want 278.68", after)
	}
}

// TestBlocksTheConfigurationDoesNotList prices changes of resources whose
// blocks a dynamic one makes, in the shape that OpenTofu 1.11.0 and Terraform
// 1.17.3 plan them.
func TestBlocksTheConfigurationDoesNotList(t *testing.T) {
	f := newFixture(t)
	const (
		server = `{"ami": {}, "instance_type": {}, "root_block_device": [{"volume_type": {}, "volume_size": {}}]}`
		volume = `{"size": {}, "type": {}, "availability_zone": {}}`
		data   = `{"id": "vol-data", "size": 500, "type": "gp3", "availability_zone": "eu-central-1a"}`
		joins  = `{"instance_id": {"references": ["aws_instance.web.id", "aws_instance.web"]}, "volume_id": {"references": ["aws_ebs_volume.data.id", "aws_ebs_volume.data"]}}`
		joined = `{"id": "a", "device_name": "/dev/sdg", "instance_id": "i-1", "volume_id": "vol-data"}`
		table  = `{"name": {}, "billing_mode": {}, "read_capacity": {}, "write_capacity": {}}`
		acl    = `{"name": {}, "scope": {}}`
		index  = `{"index_name": {}, "table_name": {"references": ["aws_dynamodb_table.t.name", "aws_dynamodb_table.t"]}, "provisioned_throughput": [{"read_capacity_units": {}, "write_capacity_units": {}}]}`
	)
	// runs is a server that runs, with 8 GB at the root and the volumes given.
	runs := func(size, more string, volumes ...string) string {
		return `{"id": "i-1", "ami": "ami-1", "instance_type": "` + size + `", "associate_public_ip_address": false, ` + more +
			`"root_block_device": [{"volume_id": "vol-root", "volume_type": "gp3", "volume_size": 8, "iops": 3000, "throughput": 125}], "ebs_block_device": [` + strings.Join(volumes, ",") + `]}`
	}
	disk := func(id string, gb int) string {
		return fmt.Sprintf(`{"device_name": "/dev/%s", "volume_id": "vol-%[1]s", "volume_type": "gp3", "volume_size": %d, "iops": 3000, "throughput": 125, "delete_on_termination": true}`, id, gb)
	}
	rules := func(names ...string) string {
		var list []string
		for n, name := range names {
			list = append(list, fmt.Sprintf(`{"name": %q, "priority": %d, "statement": []}`, name, n))
		}
		return `{"id": "acl", "arn": "arn:acl", "name": "acl", "scope": "REGIONAL", "rule": [` + strings.Join(list, ",") + `]}`
	}
	indexed := func(read int) string {
		return fmt.Sprintf(`{"id": "t", "name": "t", "billing_mode": "PROVISIONED", "read_capacity": 100, "write_capacity": 50, "replica": [], "warm_throughput": [{"read_units_per_second": 100}],
			"global_secondary_index": [{"name": "by_customer", "projection_type": "ALL", "read_capacity": %d, "write_capacity": 200}]}`, read)
	}
	attached, attachment := planning{"aws_ebs_volume.data", "no-op", data, data, "", volume}, planning{"aws_volume_attachment.data", "no-op", joined, joined, "", joins}
	for _, c := range []struct {
		name, before, after string
		named               string
		resources           []planning
	}{
		{"a server is made", "0", "155.04", "", []planning{{"aws_instance.web", "create", "",
			`{"ami": "ami-1", "instance_type": "m7i.large", "associate_public_ip_address": false, "launch_template": [], "root_block_device": [{"volume_type": "gp3", "volume_size": 8}], "ebs_block_device": [{"device_name": "/dev/sdf", "volume_size": 1000, "volume_type": "gp3", "delete_on_termination": true}]}`,
			`{"id": true, "root_block_device": [{"volume_id": true}], "launch_template": [], "ebs_block_device": [{"volume_id": true, "iops": true, "throughput": true}]}`, server}}},
		{"and removed", "155.04", "0", "", []planning{{"aws_instance.web", "delete", runs("m7i.large", "", disk("sdf", 1000)), "", "", server}}},
		{"and stays, with another type", "155.04", "242.088", "", []planning{{"aws_instance.web", "update", runs("m7i.large", "", disk("sdf", 1000)), runs("m7i.xlarge", "", disk("sdf", 1000)), "", server}}},
		{"and its volume grows", "155.04", "235.04", "", []planning{{"aws_instance.web", "update", runs("m7i.large", "", disk("sdf", 1000)), runs("m7i.large", "", disk("sdf", 2000)), "", server}}},
		{"and is replaced", "155.04", "235.04", "", []planning{{"aws_instance.web", "delete create", runs("m7i.large", "", disk("sdf", 1000)),
			`{"ami": "ami-2", "instance_type": "m7i.large", "associate_public_ip_address": false, "launch_template": [], "root_block_device": [{"volume_type": "gp3", "volume_size": 8}], "ebs_block_device": [{"device_name": "/dev/sdf", "volume_size": 2000, "volume_type": "gp3", "delete_on_termination": true}]}`,
			`{"id": true, "root_block_device": [{"volume_id": true}], "ebs_block_device": [{"volume_id": true, "iops": true, "throughput": true}]}`, server}}},
		// 75.04 of the server and 40 of a volume with a price of its own.
		{"a volume is attached", "115.04", "115.04", "", []planning{{"aws_instance.web", "no-op", runs("m7i.large", "", disk("data", 500)), runs("m7i.large", "", disk("data", 500)), "", server}, attached, attachment}},
		{"a volume is attached and the server grows", "115.04", "202.088", "", []planning{{"aws_instance.web", "update", runs("m7i.large", "", disk("data", 500)), runs("m7i.xlarge", "", disk("data", 500)), "", server}, attached, attachment}},
		{"an attached volume goes", "115.04", "75.04", "", []planning{{"aws_instance.web", "no-op", runs("m7i.large", "", disk("data", 500)), runs("m7i.large", "", disk("data", 500)), "", server},
			{"aws_ebs_volume.data", "delete", data, "", "", volume}, {"aws_volume_attachment.data", "delete", joined, "", "", joins}}},
		{"an attached volume stays without its server", "115.04", "40", "", []planning{{"aws_instance.web", "delete", runs("m7i.large", "", disk("data", 500)), "", "", server}, attached, {"aws_volume_attachment.data", "delete", joined, "", "", joins}}},
		{"a volume of another plan is attached", "75.04", "75.04", "", []planning{{"aws_instance.web", "no-op", runs("m7i.large", "", disk("data", 500)), runs("m7i.large", "", disk("data", 500)), "", server}, attachment}},
		// The template may map the volume, or someone attached it, and may ask for the Spot market.
		{"a server from a template", "75.04", "75.04", "launch template settings, volumes that run", []planning{{"aws_instance.web", "no-op", runs("m7i.large", `"launch_template": [{"id": "lt-1", "name": "web", "version": "$Latest"}], `, disk("sdf", 1000)),
			runs("m7i.large", `"launch_template": [{"id": "lt-1", "name": "web", "version": "$Latest"}], `, disk("sdf", 1000)), "", `{"ami": {}, "instance_type": {}, "launch_template": [{"id": {"constant_value": "lt-1"}}]}`}}},
		// 744 hours of 500 units read at 0.0002 and 250 written at 0.0009.
		{"a table with an index", "0", "241.8", "", []planning{{"aws_dynamodb_table.t", "create", "", indexed(400), `{"arn": true, "warm_throughput": true, "global_secondary_index": [{"warm_throughput": true}]}`, table}}},
		{"an index grows", "241.8", "301.32", "", []planning{{"aws_dynamodb_table.t", "update", indexed(400), indexed(800), "", table}}},
		// The index is a resource of its own, which the table lists too.
		{"an index of its own", "241.8", "241.8", "", []planning{{"aws_dynamodb_table.t", "no-op", indexed(400), indexed(400), "", table},
			{"aws_dynamodb_global_secondary_index.i", "no-op", gsi, gsi, "", index}}},
		{"rules", "8.6", "13.1", "", []planning{{"aws_wafv2_web_acl.w", "update", rules("a", "b", "c", "d", "e"), rules("a", "b", "c", "d", "e", "f", "g", "h", "i", "j"), "", acl}}},
		{"rules not known until apply", "0", "4.1", "rules, bot control, account takeover prevention, ddos protection, bot control requests, targeted bot control requests, fraud control requests, ddos protection requests, account creation fraud prevention, rules of other sellers", []planning{{"aws_wafv2_web_acl.w", "create", "", `{"name": "acl", "scope": "REGIONAL"}`, `{"id": true, "arn": true, "rule": true}`, acl}}},
		{"a rule of its own", "5.9", "5.9", "", []planning{{"aws_wafv2_web_acl.w", "no-op", rules("a", "b"), rules("a", "b"), "", acl},
			{"aws_wafv2_web_acl_rule.b", "no-op", `{"name": "b", "priority": 1, "web_acl_arn": "arn:acl"}`, `{"name": "b", "priority": 1, "web_acl_arn": "arn:acl"}`, "", `{"name": {}, "web_acl_arn": {"references": ["aws_wafv2_web_acl.w.arn", "aws_wafv2_web_acl.w"]}}`}}},
		// 744 hours of a network load balancer at USD 0.031 and of one address at
		// 0.004, which is a resource of its own.
		{"an address of a load balancer", "0", "26.04", "", []planning{{"aws_lb.n", "create", "",
			`{"name": "n", "load_balancer_type": "network", "subnets": null, "subnet_mapping": [{"subnet_id": "subnet-1"}]}`,
			`{"id": true, "arn": true, "internal": true, "subnets": true, "subnet_mapping": [{"allocation_id": true, "outpost_id": true}]}`, `{"name": {}, "load_balancer_type": {"constant_value": "network"}}`},
			{"aws_eip.a", "create", "", `{"domain": "vpc"}`, `{"id": true, "allocation_id": true, "instance": true, "network_interface": true, "public_ipv4_pool": true}`, `{"domain": {}}`},
			{"aws_subnet.s", "no-op", `{"id": "subnet-1", "availability_zone": "eu-central-1a"}`, `{"id": "subnet-1", "availability_zone": "eu-central-1a"}`, "", `{"availability_zone": {}}`}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			result := estimateOf(t, f, planText(c.resources...), &usage.File{})
			before, after := result.Totals()
			if before.String() != c.before || after.String() != c.after {
				t.Errorf("USD %s before the change and %s after it, want %s and %s", before, after, c.before, c.after)
			}
			// What the plan does not tell is named, and nothing else is, but for
			// what a usage file states and for notes.
			var named []string
			for _, r := range result.Resources {
				for _, part := range r.LeftOut {
					if !part.ByUse && !part.Note {
						named = append(named, part.Component)
					}
				}
			}
			if got := strings.Join(named, ", "); got != c.named {
				t.Errorf("%q left out, want %q", got, c.named)
			}
		})
	}
}

const gsi = `{"index_name": "by_customer", "table_name": "t", "arn": "arn:i", "provisioned_throughput": [{"read_capacity_units": 400, "write_capacity_units": 200}]}`

// TestAGroupReadsTheTemplateItMovesTo holds a group that moves to a mixed
// policy, and back, while the provider goes on stating the one it had.
func TestAGroupReadsTheTemplateItMovesTo(t *testing.T) {
	const (
		policy = `{"instances_distribution": [{"on_demand_base_capacity": 0, "on_demand_percentage_above_base_capacity": 100}], "launch_template": [{"launch_template_specification": [{"launch_template_id": "lt-new", "version": "$Latest"}], "override": [{"instance_type": "m7i.large", "weighted_capacity": ""}]}]}`
		size   = `"desired_capacity": {"constant_value": 4}, "min_size": {"constant_value": 4}, "max_size": {"constant_value": 4}`
		alone  = `{` + size + `, "launch_template": [{"id": {"references": ["aws_launch_template.old.id", "aws_launch_template.old"]}, "version": {"constant_value": "$Latest"}}]}`
		many   = `{` + size + `, "mixed_instances_policy": [{"launch_template": [{"launch_template_specification": [{"launch_template_id": {"references": ["aws_launch_template.new.id", "aws_launch_template.new"]}}]}]}]}`
	)
	group := func(template, mixed string) string {
		return `{"id": "web", "desired_capacity": 4, "min_size": 4, "max_size": 4, "availability_zones": ["eu-central-1a"], "launch_template": [` + template + `], "mixed_instances_policy": [` + mixed + `]}`
	}
	template := func(name, size string) planning {
		text := `{"id": "lt-` + name + `", "name": "` + name + `", "instance_type": "m7i.xlarge", "block_device_mappings": [{"device_name": "/dev/xvda", "ebs": [{"volume_type": "gp3", "volume_size": ` + size + `}]}]}`
		return planning{"aws_launch_template." + name, "no-op", text, text, "", `{"instance_type": {"constant_value": "m7i.xlarge"}, "block_device_mappings": [{"ebs": [{"volume_size": {"constant_value": ` + size + `}}]}]}`}
	}
	const one = `{"id": "lt-old", "version": "$Latest"}`
	f := newFixture(t)
	// Four instances of 744 hours at USD 0.217 with 1,000 GB each at 0.08, and
	// at 0.10 with 10 GB each.
	const large, small = "965.792", "300.8"
	for _, c := range []struct {
		name, before, after string
		group               planning
	}{
		{"to a mixed policy", large, small, planning{"aws_autoscaling_group.web", "update", group(one, ""), group(one, policy), "", many}},
		{"from a mixed policy", small, large, planning{"aws_autoscaling_group.web", "update", group("", policy), group(one, policy), "", alone}},
		// A dynamic block makes the one or the other, and the plan lists neither.
		{"to a mixed policy, by dynamic blocks", large, small, planning{"aws_autoscaling_group.web", "update", group(one, ""), group(one, policy), "", `{` + size + `}`}},
		{"from a mixed policy, by dynamic blocks", small, large, planning{"aws_autoscaling_group.web", "update", group("", policy), group(one, policy), "", `{` + size + `}`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			before, after := estimateOf(t, f, planText(template("old", "1000"), template("new", "10"), c.group), &usage.File{}).Totals()
			if before.String() != c.before || after.String() != c.after {
				t.Errorf("USD %s before the change and %s after it, want %s and %s", before, after, c.before, c.after)
			}
		})
	}
}
