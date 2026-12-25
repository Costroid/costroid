package estimate

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestAResourceCostsTheVersionItUses prices what names a launch template, a
// launch configuration or a task definition that a change edits. The one it
// uses may be the version from before the change, the new one, or one that the
// plan does not state.
//
// An m7i.large with a root volume of 8 GB is 744 x 0.1 + 8 x 0.08 = 75.04 a
// month and an m7i.xlarge 744 x 0.217 + 0.64 = 162.088. Four are 300.16 and
// 648.352, and two 150.08 and 324.176. A fleet's volumes are not priced, so four
// are 297.6 and 645.792. Three tasks of 1 vCPU and 2 GB are 138.38,
// and of 4 vCPU and 8 GB 553.54.
func TestAResourceCostsTheVersionItUses(t *testing.T) {
	const (
		grows = "aws_launch_template.t"
		names = `{"references": ["aws_launch_template.t.id", "aws_launch_template.t"]}`
		later = `{"latest_version": true}`
		both  = `{"latest_version": true, "default_version": true}`
		arn   = "arn:aws:ecs:eu-central-1:123456789012:task-definition/"
	)
	template := func(kind string, versions string) string {
		return `{"id": "lt-1", "arn": "arn:aws:ec2:eu-central-1:123456789012:launch-template/lt-1", "name": "web", "instance_type": "` + kind + `",
			"block_device_mappings": [{"device_name": "/dev/xvda", "ebs": [{"volume_type": "gp3", "volume_size": 8}]}],
			"network_interfaces": [{"associate_public_ip_address": "false"}]` + versions + `}`
	}
	const block = `{"instance_type": {}, "block_device_mappings": [{"device_name": {}, "ebs": [{"volume_type": {}, "volume_size": {}}]}], "network_interfaces": [{"associate_public_ip_address": {}}]}`
	// edited is a template whose newest version is the last one, and of which
	// the change makes one more.
	edited := func(from, to string, last, standard int) planning {
		of := fmt.Sprintf(`, "default_version": %d`, standard)
		return planning{grows, "update", template(from, of+fmt.Sprintf(`, "latest_version": %d`, last)), template(to, of), later, block}
	}
	doubled, halved := edited("m7i.large", "m7i.xlarge", 1, 1), edited("m7i.xlarge", "m7i.large", 1, 1)
	// version writes a version in the values and in the block that names it, with
	// nothing for one that the configuration leaves out.
	version := func(text string) string {
		if text == "" {
			return ""
		}
		return `, "version": {"constant_value": "` + text + `"}`
	}
	group := func(held, stated string) planning {
		values := `{"id": "web", "desired_capacity": 4, "min_size": 1, "max_size": 9, "availability_zones": ["eu-central-1a"], "mixed_instances_policy": [], "launch_template": [{"id": "lt-1", "name": "web", "version": "` + held + `"}]}`
		return planning{"aws_autoscaling_group.g", "no-op", values, values, "",
			`{"desired_capacity": {"constant_value": 4}, "availability_zones": {"constant_value": ["eu-central-1a"]}, "launch_template": [{"id": ` + names + version(stated) + `}]}`}
	}
	moved := func(before, after, unknown, stated string) planning {
		g := group("1", "")
		g.actions, g.unknown = "update", unknown
		g.before = strings.Replace(g.before, `"version": "1"`, `"version": "`+before+`"`, 1)
		g.after = strings.Replace(g.after, `, "version": "1"`, after, 1)
		g.block = strings.Replace(g.block, names, names+stated, 1)
		return g
	}
	mixed := func(held string) planning {
		values := `{"id": "web", "desired_capacity": 4, "min_size": 4, "max_size": 4, "availability_zones": ["eu-central-1a"], "launch_template": [],
			"mixed_instances_policy": [{"instances_distribution": [{"on_demand_percentage_above_base_capacity": 100}], "launch_template": [{"launch_template_specification": [{"launch_template_id": "lt-1", "launch_template_name": "web", "version": "` + held + `"}], "override": []}]}]}`
		return planning{"aws_autoscaling_group.g", "no-op", values, values, "",
			`{"desired_capacity": {"constant_value": 4}, "availability_zones": {"constant_value": ["eu-central-1a"]}, "mixed_instances_policy": [{"instances_distribution": [{"on_demand_percentage_above_base_capacity": {"constant_value": 100}}],
				"launch_template": [{"launch_template_specification": [{"launch_template_id": ` + names + version(held) + `}]}]}]}`}
	}
	// leaves is a group that had a template and takes a policy, and returns the
	// other way round. The provider goes on stating what the change takes out.
	leaves := func(g planning, held string) planning {
		g.actions = "update"
		g.before = group(held, held).before
		g.after = strings.Replace(g.after, `"launch_template": [],`, `"launch_template": [{"id": "lt-1", "name": "web", "version": "`+held+`"}],`, 1)
		return g
	}
	returns := func(held, version string) planning {
		g := group(version, version)
		g.actions, g.before = "update", mixed(held).before
		policy := g.before[strings.Index(g.before, `"mixed_instances_policy": [`):]
		g.after = strings.Replace(g.after, `"mixed_instances_policy": []`, strings.TrimSuffix(policy, "}"), 1)
		return g
	}
	nodes := func(held string) planning {
		values := `{"id": "c:n", "cluster_name": "c", "node_group_name": "n", "scaling_config": [{"desired_size": 2, "max_size": 2, "min_size": 2}], "launch_template": [{"id": "lt-1", "name": "web", "version": "` + held + `"}]}`
		return planning{"aws_eks_node_group.n", "no-op", values, values, "",
			`{"cluster_name": {}, "node_group_name": {}, "scaling_config": [{"desired_size": {}, "max_size": {}, "min_size": {}}], "launch_template": [{"id": ` + names + version(held) + `}]}`}
	}
	fleet := func(held string) planning {
		values := `{"id": "fleet-1", "type": "maintain", "launch_template_config": [{"launch_template_specification": [{"launch_template_id": "lt-1", "version": "` + held + `"}], "override": []}],
			"target_capacity_specification": [{"default_target_capacity_type": "on-demand", "total_target_capacity": 4}]}`
		return planning{"aws_ec2_fleet.f", "no-op", values, values, "",
			`{"type": {}, "launch_template_config": [{"launch_template_specification": [{"launch_template_id": ` + names + version(held) + `}]}], "target_capacity_specification": [{"default_target_capacity_type": {}, "total_target_capacity": {}}]}`}
	}
	spots := func(held string) planning {
		values := `{"id": "sfr-1", "fleet_type": "maintain", "target_capacity": 4, "on_demand_target_capacity": 4, "launch_specification": [], "launch_template_config": [{"launch_template_specification": [{"id": "lt-1", "name": null, "version": "` + held + `"}], "overrides": []}]}`
		return planning{"aws_spot_fleet_request.f", "no-op", values, values, "",
			`{"target_capacity": {}, "on_demand_target_capacity": {}, "launch_template_config": [{"launch_template_specification": [{"id": ` + names + version(held) + `}]}]}`}
	}
	made := func(version, stated, unknown string) planning {
		return planning{"aws_instance.i", "create", "", `{"launch_template": [{"id": "lt-1"` + version + `}]}`,
			`{"id": true, "instance_type": true, "root_block_device": true, "ebs_block_device": true, "launch_template": [{"name": true` + unknown + `}]}`, `{"launch_template": [{"id": ` + names + stated + `}]}`}
	}
	newest := `, "version": {"references": ["aws_launch_template.t.latest_version", "aws_launch_template.t"]}`

	configuration := func(id, kind string) string {
		return `{"id": "` + id + `", "name": "` + id + `", "instance_type": "` + kind + `", "root_block_device": [{"volume_type": "gp3", "volume_size": 8}], "associate_public_ip_address": false, "enable_monitoring": false}`
	}
	configured := planning{"aws_launch_configuration.c", "create delete", configuration("web-1", "m7i.large"), configuration("web-2", "m7i.xlarge"), "", `{"instance_type": {}, "associate_public_ip_address": {}, "enable_monitoring": {}, "root_block_device": [{"volume_type": {}, "volume_size": {}}]}`}
	launched := func(held string) planning {
		values := `{"id": "web", "desired_capacity": 4, "min_size": 4, "max_size": 4, "availability_zones": ["eu-central-1a"], "launch_template": [], "mixed_instances_policy": [], "launch_configuration": "` + held + `"}`
		return planning{"aws_autoscaling_group.g", "no-op", values, values, "",
			`{"desired_capacity": {}, "availability_zones": {}, "launch_configuration": {"references": ["aws_launch_configuration.c.name", "aws_launch_configuration.c"]}}`}
	}

	task := func(revision, cpu, memory string) string {
		return `{"family": "web", "requires_compatibilities": ["FARGATE"], "cpu": "` + cpu + `", "memory": "` + memory + `"` + revision + `}`
	}
	replaced := planning{"aws_ecs_task_definition.t", "delete create", task(`, "id": "web", "revision": 5, "arn": "`+arn+`web:5"`, "1024", "2048"), task("", "4096", "8192"),
		`{"id": true, "arn": true, "revision": true}`, `{"family": {"constant_value": "web"}, "cpu": {}, "memory": {}, "requires_compatibilities": {}}`}
	service := func(held string) planning {
		values := `{"id": "web", "name": "web", "desired_count": 3, "launch_type": "FARGATE", "capacity_provider_strategy": [], "task_definition": "` + held + `"}`
		return planning{"aws_ecs_service.s", "no-op", values, values, "",
			`{"desired_count": {"constant_value": 3}, "launch_type": {"constant_value": "FARGATE"}, "task_definition": {"references": ["aws_ecs_task_definition.t.arn", "aws_ecs_task_definition.t"]}}`}
	}

	taskSet := func(held string) planning {
		values := `{"id": "ts-1", "service": "web", "launch_type": "FARGATE", "capacity_provider_strategy": [], "scale": [{"unit": "PERCENT", "value": 100}], "task_definition": "` + held + `"}`
		return planning{"aws_ecs_task_set.s", "no-op", values, values, "",
			`{"service": {"references": ["aws_ecs_service.owner.id", "aws_ecs_service.owner"]}, "launch_type": {}, "scale": [{"unit": {}, "value": {}}], "task_definition": {"references": ["aws_ecs_task_definition.t.arn", "aws_ecs_task_definition.t"]}}`}
	}
	owner := planning{"aws_ecs_service.owner", "no-op", `{"id": "web", "name": "web", "desired_count": 3, "deployment_controller": [{"type": "EXTERNAL"}]}`, `{"id": "web", "name": "web", "desired_count": 3, "deployment_controller": [{"type": "EXTERNAL"}]}`, "", `{"desired_count": {"constant_value": 3}, "deployment_controller": [{"type": {"constant_value": "EXTERNAL"}}]}`}

	f := newFixture(t)
	for _, c := range []struct {
		name          string
		plan          []byte
		before, after string
		// untold is in the reason for a part that has no figure.
		untold string
	}{
		{"a group on version 1", planText(doubled, group("1", "1")), "300.16", "300.16", ""},
		{"a group on $Default", planText(doubled, group("$Default", "$Default")), "300.16", "300.16", ""},
		{"a group that names no version", planText(doubled, group("$Default", "")), "300.16", "300.16", ""},
		{"a group that names no version of a template that is halved", planText(halved, group("$Default", "")), "648.35", "648.35", ""},
		{"a group on $Latest", planText(doubled, group("$Latest", "$Latest")), "300.16", "648.35", ""},
		{"a group on $Latest of a template that is halved", planText(halved, group("$Latest", "$Latest")), "648.35", "300.16", ""},
		{"a group that follows latest_version", planText(doubled, moved("1", "", `{"launch_template": [{"version": true}]}`, newest)), "300.16", "648.35", ""},
		{"a group on $Default that every change moves", planText(
			planning{grows, "update", template("m7i.large", `, "default_version": 1, "latest_version": 1, "update_default_version": true`), template("m7i.xlarge", `, "update_default_version": true`), both, block},
			group("$Default", "$Default")), "300.16", "648.35", ""},
		{"a group on $Default that default_version moves to the new one", planText(
			planning{grows, "update", template("m7i.large", `, "default_version": 1, "latest_version": 1`), template("m7i.xlarge", `, "default_version": 2`), later, block},
			group("$Default", "")), "300.16", "648.35", ""},
		{"a group on version 1 that takes the number of the new one", planText(doubled, moved("1", `, "version": "2"`, "", version("2"))), "300.16", "648.35", ""},
		{"a group on version 5 of five", planText(edited("m7i.large", "m7i.xlarge", 5, 5), group("5", "5")), "300.16", "300.16", ""},
		{"a group on version 1 of five", planText(edited("m7i.large", "m7i.xlarge", 5, 5), group("1", "1")), "0", "0", "aws_autoscaling_group.g uses version 1 of aws_launch_template.t, and the plan does not state what that one holds"},
		{"a group on $Default, the first of five", planText(edited("m7i.large", "m7i.xlarge", 5, 1), group("$Default", "")), "0", "0", "aws_autoscaling_group.g uses version 1 of aws_launch_template.t"},
		{"a group that goes from version 1 of five to the newest", planText(edited("m7i.large", "m7i.xlarge", 5, 5), moved("1", `, "version": "$Latest"`, "", version("$Latest"))), "0", "648.35", ""},
		{"a group on version 1 of five that no change edits", planText(
			planning{grows, "no-op", template("m7i.large", `, "default_version": 5, "latest_version": 5`), template("m7i.large", `, "default_version": 5, "latest_version": 5`), "", block}, group("1", "1")), "0", "0", "uses version 1"},
		{"a group on version 5 of five that no change edits", planText(
			planning{grows, "no-op", template("m7i.large", `, "default_version": 1, "latest_version": 5`), template("m7i.large", `, "default_version": 1, "latest_version": 5`), "", block}, group("5", "5")), "300.16", "300.16", ""},
		{"a group named by id whose template takes a new name", planText(
			planning{grows, "delete create", template("m7i.large", `, "default_version": 1, "latest_version": 1`),
				strings.NewReplacer(`"id": "lt-1", "arn": "arn:aws:ec2:eu-central-1:123456789012:launch-template/lt-1", "name": "web"`, `"name": "shop"`).Replace(template("m7i.xlarge", "")),
				`{"id": true, "arn": true, "latest_version": true, "default_version": true}`, block},
			// The provider keeps the name that the group had.
			func() planning {
				g := moved("1", `, "version": "1"`, `{"launch_template": [{"id": true}]}`, `, "version": {"constant_value": "1"}`)
				g.after = strings.Replace(g.after, `"id": "lt-1", "name"`, `"name"`, 1)
				return g
			}()), "300.16", "648.35", ""},
		{"a group on version 1 of a template that is replaced", planText(
			planning{grows, "delete create", template("m7i.large", `, "default_version": 1, "latest_version": 1`), strings.Replace(strings.Replace(template("m7i.xlarge", ""), `"id": "lt-1", `, "", 1), `"arn": "arn:aws:ec2:eu-central-1:123456789012:launch-template/lt-1", "name": "web"`, `"name": "next"`, 1), `{"id": true, "arn": true, "latest_version": true, "default_version": true}`, block},
			group("1", "1")), "300.16", "300.16", ""},
		{"a group of another template than the one it refers to", planText(doubled, func() planning {
			g := group("1", "1")
			g.before, g.after = strings.ReplaceAll(g.before, `"lt-1", "name": "web"`, `"lt-9", "name": "old"`), strings.ReplaceAll(g.after, `"lt-1", "name": "web"`, `"lt-9", "name": "old"`)
			return g
		}()), "0", "0", "aws_autoscaling_group.g uses another aws_launch_template than aws_launch_template.t, and the plan does not state it"},

		{"a mixed policy on version 1", planText(doubled, mixed("1")), "300.16", "300.16", ""},
		{"a mixed policy on $Latest", planText(doubled, mixed("$Latest")), "300.16", "648.35", ""},
		{"a group that goes from a template to a mixed policy on version 1 of five", planText(edited("m7i.large", "m7i.xlarge", 5, 5), leaves(mixed("1"), "$Latest")), "300.16", "0", "aws_autoscaling_group.g uses version 1 of aws_launch_template.t"},
		{"a group that goes from a template to a mixed policy on version 1", planText(doubled, leaves(mixed("1"), "$Latest")), "300.16", "300.16", ""},
		{"a group that goes from a mixed policy to version 1 of five", planText(edited("m7i.large", "m7i.xlarge", 5, 5), returns("5", "1")), "300.16", "0", "aws_autoscaling_group.g uses version 1 of aws_launch_template.t"},
		{"a group that goes from a mixed policy to the newest version", planText(doubled, returns("1", "$Latest")), "300.16", "648.35", ""},
		{"nodes on version 1", planText(doubled, nodes("1")), "150.08", "150.08", ""},
		{"nodes on version 1 of five", planText(edited("m7i.large", "m7i.xlarge", 5, 5), nodes("1")), "0", "0", "aws_eks_node_group.n uses version 1"},
		{"nodes that follow latest_version", planText(doubled, func() planning {
			n := nodes("1")
			n.actions, n.unknown = "update", `{"launch_template": [{"version": true}]}`
			n.after = strings.Replace(n.after, `, "version": "1"`, "", 1)
			n.block = strings.Replace(n.block, version("1"), newest, 1)
			return n
		}()), "150.08", "324.18", ""},
		{"a fleet on version 1", planText(doubled, fleet("1")), "300.16", "300.16", ""},
		{"a fleet on $Latest", planText(doubled, fleet("$Latest")), "300.16", "648.35", ""},
		{"a spot fleet on version 1", planText(doubled, spots("1")), "300.16", "300.16", ""},
		{"a spot fleet on $Latest", planText(doubled, spots("$Latest")), "300.16", "648.35", ""},
		{"a new instance on version 1", planText(doubled, made(`, "version": "1"`, version("1"), "")), "0", "75.04", ""},
		{"a new instance that names no version", planText(doubled, made(`, "version": "$Default"`, "", "")), "0", "75.04", ""},
		{"a new instance on latest_version", planText(doubled, made("", newest, `, "version": true`)), "0", "162.09", ""},

		{"a group that stays with its launch configuration", planText(configured, launched("web-1")), "300.16", "300.16", ""},
		{"a group of a launch configuration that no plan states", planText(configured, launched("web-0")), "0", "0", "aws_autoscaling_group.g uses another aws_launch_configuration than aws_launch_configuration.c"},

		{"a service that ignores the new task", planText(replaced, service(arn+"web:5")), "138.38", "138.38", ""},
		{"a service that names family and revision", planText(replaced, service("web:5")), "138.38", "138.38", ""},
		{"a service that names the family alone", planText(replaced, service("web")), "138.38", "553.54", ""},
		{"a service on a revision that a pipeline made", planText(replaced, service(arn+"web:57")), "0", "0", "aws_ecs_service.s uses another aws_ecs_task_definition than aws_ecs_task_definition.t, and the plan does not state it"},
		{"a task set that ignores the new task", planText(replaced, owner, taskSet(arn+"web:5")), "138.38", "138.38", ""},
	} {
		result := estimateOf(t, f, c.plan, &usage.File{})
		before, after := result.Totals()
		text := summary(result)
		if before.Round(2).String() != c.before || after.Round(2).String() != c.after {
			t.Errorf("%s: %s before and %s after, want %s and %s\n%s", c.name, before.Round(2), after.Round(2), c.before, c.after, text)
		}
		if !strings.Contains(text, c.untold) || c.untold == "" && strings.Contains(text, "the plan does not state what that one holds") {
			t.Errorf("%s: want the reason %q in\n%s", c.name, c.untold, text)
		}
	}
}

// TestAGroupOfGooglesCostsTheTemplateItUses replaces an instance template, which
// Google never edits, while a group follows it or stays. Two n2-standard-2
// with 10 GB are 2 x (744 x (2 x 0.0558 + 8 x 0.00729) + 10 x 0.0744) = 254.33 a
// month, and two n2-standard-4 507.17.
func TestAGroupOfGooglesCostsTheTemplateItUses(t *testing.T) {
	const (
		block   = `{"machine_type": {}, "disk": [{"disk_size_gb": {}, "disk_type": {}, "source_image": {}}], "network_interface": [{"network": {}}]}`
		link    = "https://www.googleapis.com/compute/v1/projects/example/global/instanceTemplates/"
		created = `{"id": true, "name": true, "self_link": true, "self_link_unique": true}`
	)
	template := func(names, kind string) string {
		return `{"project": "example"` + names + `, "machine_type": "` + kind + `", "disk": [{"auto_delete": true, "boot": true, "disk_size_gb": 10, "disk_type": "pd-standard", "source_image": "debian-cloud/debian-12"}], "network_interface": [{"network": "default", "access_config": []}], "scheduling": []}`
	}
	replaced := planning{"google_compute_instance_template.t", "create delete",
		template(`, "id": "projects/example/global/instanceTemplates/web-1", "name": "web-1", "self_link": "`+link+`web-1", "self_link_unique": "`+link+`web-1?uniqueId=77"`, "n2-standard-2"), template("", "n2-standard-4"), created, block}
	group := func(action, held, after, unknown string) planning {
		values := func(template string) string {
			return `{"id": "g", "name": "g", "base_instance_name": "g", "project": "example", "zone": "europe-west3-b", "target_size": 2, "version": [{"name": null, "target_size": []` + template + `}]}`
		}
		return planning{"google_compute_instance_group_manager.g", action, values(`, "instance_template": "` + held + `"`), values(after), unknown,
			`{"name": {}, "zone": {"constant_value": "europe-west3-b"}, "target_size": {"constant_value": 2}, "version": [{"instance_template": {"references": ["google_compute_instance_template.t.self_link_unique", "google_compute_instance_template.t"]}}]}`}
	}
	stays := func(held string) planning { return group("no-op", held, `, "instance_template": "`+held+`"`, "") }
	f := newFixture(t)
	for _, c := range []struct {
		name          string
		group         planning
		before, after string
	}{
		{"one that follows", group("update", link+"web-1?uniqueId=77", "", `{"version": [{"instance_template": true}]}`), "254.33", "507.17"},
		{"one that stays, by the unique link", stays(link + "web-1?uniqueId=77"), "254.33", "254.33"},
		{"one that stays, by the link", stays(link + "web-1"), "254.33", "254.33"},
		{"one that stays, by the id", stays("projects/example/global/instanceTemplates/web-1"), "254.33", "254.33"},
		{"one on a template that no plan states", stays(link + "web-0"), "0", "0"},
	} {
		text := strings.NewReplacer("hashicorp/aws", "hashicorp/google", `"aws"`, `"google"`, "eu-central-1", "europe-west3").Replace(string(planText(replaced, c.group)))
		result := estimateOf(t, f, []byte(text), &usage.File{})
		before, after := result.Totals()
		if before.Round(2).String() != c.before || after.Round(2).String() != c.after {
			t.Errorf("%s: %s before and %s after, want %s and %s\n%s", c.name, before.Round(2), after.Round(2), c.before, c.after, summary(result))
		}
	}
}

// TestAStackCostsTheVersionItUses edits the launch template of a group in a
// stack. A change set states no number of a template's versions, so a group
// whose template takes the number from the launch template follows, and the
// version of one that states a number has no figure.
func TestAStackCostsTheVersionItUses(t *testing.T) {
	quoted := func(properties string) string {
		text, err := json.Marshal(`{"Properties": ` + properties + `}`)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	data := func(kind string) string {
		return `{"LaunchTemplateName": "web", "LaunchTemplateData": {"InstanceType": "` + kind + `", "BlockDeviceMappings": [{"DeviceName": "/dev/xvda", "Ebs": {"VolumeType": "gp3", "VolumeSize": "8"}}], "NetworkInterfaces": [{"DeviceIndex": "0", "AssociatePublicIpAddress": "false"}]}}`
	}
	group := func(size, id, version string) string {
		return `{"MinSize": "` + size + `", "MaxSize": "` + size + `", "DesiredCapacity": "` + size + `", "AvailabilityZones": ["eu-central-1a"], "LaunchTemplate": {"LaunchTemplateId": ` + id + `, "Version": ` + version + `}}`
	}
	stack := func(held, after, stated, details string) []byte {
		return []byte(`{"ChangeSetId": "arn:aws:cloudformation:eu-central-1:111122223333:changeSet/x/1", "ChangeSetName": "x", "StackId": "arn:aws:cloudformation:eu-central-1:111122223333:stack/web/1", "StackName": "web", "Status": "CREATE_COMPLETE", "CreationTime": "2026-12-01T00:00:00+00:00", "Changes": [
			{"Type": "Resource", "ResourceChange": {"Action": "Modify", "Replacement": "False", "LogicalResourceId": "Template", "PhysicalResourceId": "lt-1", "ResourceType": "AWS::EC2::LaunchTemplate", "Scope": ["Properties"], "Details": [],
				"BeforeContext": ` + quoted(data("m7i.large")) + `, "AfterContext": ` + quoted(data("m7i.xlarge")) + `}},
			{"Type": "Resource", "ResourceChange": {"Action": "Modify", "Replacement": "False", "LogicalResourceId": "Group", "PhysicalResourceId": "web-group", "ResourceType": "AWS::AutoScaling::AutoScalingGroup", "Scope": ["Properties"], "Details": [` + details + `],
				"BeforeContext": ` + quoted(group("2", `"lt-1"`, held)) + `, "AfterContext": ` + quoted(group("4", `"lt-1"`, after)) + `}}]}
			{"TemplateBody": {"Resources": {"Template": {"Type": "AWS::EC2::LaunchTemplate", "Properties": ` + data("m7i.xlarge") + `}, "Group": {"Type": "AWS::AutoScaling::AutoScalingGroup", "Properties": ` + group("4", `{"Ref": "Template"}`, stated) + `}}}}`)
	}
	// renamed is a template that a new name replaces.
	renamed := func(after string) []byte {
		text := string(stack(`"1"`, `"1"`, `"1"`, ""))
		first, second, _ := strings.Cut(text, `"AfterContext"`)
		second = strings.Replace(second, "web", "shop", 1)
		at := strings.LastIndex(second, `{"LaunchTemplateName": "web"`)
		second = second[:at] + strings.Replace(second[at:], "web", "shop", 1)
		text = strings.Replace(first, `"Replacement": "False"`, `"Replacement": "True"`, 1) + `"AfterContext"` + second
		at = strings.LastIndex(text, `"AfterContext"`)
		return []byte(text[:at] + strings.Replace(text[at:], "lt-1", after, 1))
	}
	const newest = `{"Fn::GetAtt": ["Template", "LatestVersionNumber"]}`
	edits := `{"Target": {"Attribute": "Properties", "Name": "LaunchTemplate", "Path": "/Properties/LaunchTemplate/Version", "RequiresRecreation": "Never"}, "Evaluation": "Static", "ChangeSource": "DirectModification"}`
	f := newFixture(t)
	for _, c := range []struct {
		name          string
		plan          []byte
		before, after string
	}{
		{"a group that follows", stack(`"3"`, `"{{changeSet:KNOWN_AFTER_APPLY}}"`, newest, ""), "150.08", "648.35"},
		{"a group that follows from now on", stack(`"3"`, `"{{changeSet:KNOWN_AFTER_APPLY}}"`, newest, edits), "0", "648.35"},
		{"a group on version 3", stack(`"3"`, `"3"`, `"3"`, ""), "0", "0"},
		{"a group that refers to a template which takes a new name", renamed("{{changeSet:KNOWN_AFTER_APPLY}}"), "0", "648.35"},
		{"a group on the default version", stack(`"1"`, `"1"`, `{"Fn::GetAtt": ["Template", "DefaultVersionNumber"]}`, ""), "0", "0"},
	} {
		result := estimateOf(t, f, c.plan, &usage.File{})
		before, after := result.Totals()
		text := summary(result)
		if before.Round(2).String() != c.before || after.Round(2).String() != c.after {
			t.Errorf("%s: %s before and %s after, want %s and %s\n%s", c.name, before.Round(2), after.Round(2), c.before, c.after, text)
		}
		if untold := "the plan does not state what that one holds"; (c.after == "0") != strings.Contains(text, untold) {
			t.Errorf("%s: want %q in it where there is no figure\n%s", c.name, untold, text)
		}
	}
}

// TestAProgramCostsTheVersionItUses does the same with a preview of Pulumi, whose
// state holds the numbers.
func TestAProgramCostsTheVersionItUses(t *testing.T) {
	const (
		provider = "urn:pulumi:prod::web::pulumi:providers:aws::eu"
		unknown  = "04da6b54-80e4-46f7-96ec-b56ff0331ba9"
	)
	template := func(kind string) string {
		return `"name": "web", "instanceType": "` + kind + `", "blockDeviceMappings": [{"deviceName": "/dev/xvda", "ebs": {"volumeType": "gp3", "volumeSize": 8}}], "networkInterfaces": [{"associatePublicIpAddress": "false"}]`
	}
	group := func(version string) string {
		return `"desiredCapacity": 4, "minSize": 4, "maxSize": 4, "availabilityZones": ["eu-central-1a"], "launchTemplate": {"id": "lt-1"` + version + `}`
	}
	state := func(kind, name, id, inputs, outputs string) string {
		return `{"urn": "urn:pulumi:prod::web::` + kind + `::` + name + `", "custom": true, "type": "` + kind + `", "id": "` + id + `", "provider": "` + provider + `::1", "inputs": {` + inputs + `}, "outputs": {` + inputs + outputs + `},
			"propertyDependencies": {"launchTemplate": ["urn:pulumi:prod::web::aws:ec2/launchTemplate:LaunchTemplate::web"]}}`
	}
	preview := func(op, before, after string) []byte {
		const lt, asg = "aws:ec2/launchTemplate:LaunchTemplate", "aws:autoscaling/group:Group"
		return []byte(`{"steps": [
			{"op": "same", "urn": "` + provider + `", "newState": {"urn": "` + provider + `", "custom": true, "type": "pulumi:providers:aws", "id": "1", "inputs": {"region": "eu-central-1"}}},
			{"op": "update", "urn": "urn:pulumi:prod::web::` + lt + `::web", "oldState": ` + state(lt, "web", "lt-1", template("m7i.large"), `, "latestVersion": 1, "defaultVersion": 1`) + `, "newState": ` + state(lt, "web", "lt-1", template("m7i.xlarge"), "") + `},
			{"op": "` + op + `", "urn": "urn:pulumi:prod::web::` + asg + `::web", "oldState": ` + state(asg, "web", "web", group(before), "") + `, "newState": ` + state(asg, "web", "web", group(after), "") + `}],
			"changeSummary": {"update": 2}}`)
	}
	// renamed is a template that a new name replaces, and a group that names it by
	// one of the two. The state of the group has both.
	renamed := func(after string) []byte {
		const old = `"launchTemplate": {"id": "lt-1"}`
		text := strings.Replace(string(preview("update", "", "")), `"op": "update"`, `"op": "replace"`, 1)
		at := strings.Index(text, `"newState": {"urn": "urn:pulumi:prod::web::aws:ec2`)
		first, second := text[:at], strings.NewReplacer(`"name": "web"`, `"name": "shop"`, `"id": "lt-1", "provider"`, `"id": "`+unknown+`", "provider"`).Replace(text[at:])
		at = strings.LastIndex(second, `"newState"`)
		return []byte(first + strings.ReplaceAll(second[:at], old, `"launchTemplate": {"id": "lt-1", "name": "web", "version": "1"}`) + strings.ReplaceAll(second[at:], old, `"launchTemplate": {`+after+`, "version": "1"}`))
	}
	f := newFixture(t)
	for _, c := range []struct {
		name          string
		plan          []byte
		before, after string
	}{
		{"a group on version 1", preview("same", `, "version": "1"`, `, "version": "1"`), "300.16", "300.16"},
		{"a group on $Default", preview("same", `, "version": "$Default"`, `, "version": "$Default"`), "300.16", "300.16"},
		{"a group on $Latest", preview("same", `, "version": "$Latest"`, `, "version": "$Latest"`), "300.16", "648.35"},
		{"a group named by id whose template takes a new name", renamed(`"id": "` + unknown + `"`), "300.16", "648.35"},
		{"a group named by name whose template takes a new name", renamed(`"name": "shop"`), "300.16", "648.35"},
		{"a group that follows latestVersion", preview("update", `, "version": "1"`, `, "version": "`+unknown+`"`), "300.16", "648.35"},
	} {
		result := estimateOf(t, f, c.plan, &usage.File{})
		before, after := result.Totals()
		if before.Round(2).String() != c.before || after.Round(2).String() != c.after {
			t.Errorf("%s: %s before and %s after, want %s and %s\n%s", c.name, before.Round(2), after.Round(2), c.before, c.after, summary(result))
		}
	}
}
