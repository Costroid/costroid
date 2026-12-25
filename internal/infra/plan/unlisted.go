package plan

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
)

// Terraform and OpenTofu leave each block that a dynamic one makes out of the
// configuration in their plans, at any depth, and state what comes of it with
// the resource alone. A provider also fills in blocks of a resource that nobody
// wrote, so a block the configuration does not list may be either. What tells
// them apart is the change:
//
//   - Of a resource the change makes, what a provider fills in is not known until
//     apply. A block that is known was written.
//   - Of one that stays, a block that is another than before is the change's.
//   - One that stays as it was exists, whoever wrote it, unless another resource
//     of the plan is what it lists.
//   - A block not known at all was written where its provider never fills it in,
//     and waits for the apply. Of any other the plan does not tell.

// neverFilled are the blocks no provider fills in, by the type of the resource:
// the plan of a new one that leaves them out states them as empty, and not as
// known after apply. Only those a mapping asks about are here.
var neverFilled = map[string][]string{
	"aws_appsync_graphql_api":                {"enhanced_metrics_config", "log_config"},
	"aws_autoscaling_group":                  {"warm_pool"},
	"aws_codebuild_fleet":                    {"scaling_configuration"},
	"aws_dynamodb_table":                     {"import_table", "replica"},
	"aws_ecs_service":                        {"capacity_provider_strategy", "volume_configuration"},
	"aws_ecs_task_set":                       {"capacity_provider_strategy"},
	"aws_efs_file_system":                    {"lifecycle_policy"},
	"aws_eks_node_group":                     {"launch_template", "warm_pool_config"},
	"aws_emr_cluster":                        {"auto_termination_policy"},
	"aws_instance":                           {"launch_template"},
	"aws_kinesis_firehose_delivery_stream":   {"extended_s3_configuration", "kinesis_source_configuration", "msk_source_configuration"},
	"aws_lambda_function":                    {"capacity_provider_config"},
	"aws_route53_zone":                       {"vpc"},
	"aws_sagemaker_feature_group":            {"offline_store_config"},
	"aws_secretsmanager_secret":              {"replica"},
	"aws_spot_instance_request":              {"launch_template"},
	"aws_transfer_connector":                 {"as2_config", "sftp_config"},
	"aws_wafv2_rule_group":                   {"rule"},
	"aws_wafv2_web_acl":                      {"association_config", "rule"},
	"azurerm_eventgrid_namespace":            {"topic_spaces_configuration"},
	"azurerm_managed_lustre_file_system":     {"hsm_setting"},
	"google_app_engine_flexible_app_version": {"resources"},
	"google_cloudbuild_trigger":              {"build"},
}

// alwaysFilled are the blocks a provider lists of whatever runs, by the type of
// the resource, and that say nothing of what was written: an instance's own
// root volume, or the units a table was once warmed to. One that stays as it
// was reads as not written.
var alwaysFilled = map[string][]string{
	"aws_dynamodb_global_secondary_index":   {"warm_throughput"},
	"aws_dynamodb_table":                    {"warm_throughput"},
	"aws_elasticache_replication_group":     {"node_group_configuration"},
	"aws_instance":                          {"root_block_device"},
	"aws_spot_instance_request":             {"root_block_device"},
	"google_compute_instance_from_template": {"attached_disk", "boot_disk", "guest_accelerator", "network_interface", "scheduling", "scratch_disk"},
}

// ebsVolumes are the volumes of a server beside its root's. AWS fills in those
// that the image maps.
const ebsVolumes = "ebs_block_device"

// ofSnapshots says a volume of r beside its root's was made from a snapshot, as
// those are that an image maps. One of no snapshot has a block of its own.
func (r Resource) ofSnapshots() bool {
	values, _ := r.Before.value.(map[string]any)
	volumes, _ := values[ebsVolumes].([]any)
	return slices.ContainsFunc(volumes, func(volume any) bool {
		snapshot, _ := descend(volume, step{key: "snapshot_id"}).(string)
		return snapshot != ""
	})
}

// holdsImageOf says the plan holds the image that values name, and with it the
// volumes that the image maps.
func (p *Plan) holdsImageOf(values map[string]any) bool {
	_, held := p.MachineImage(text(values, "ami"))
	return held
}

// ofTheImage is why the volumes of a server made again are not told.
const ofTheImage = "The server ran with a volume made from a snapshot, which its configuration does not state. An image maps such volumes, and the plan does not say whether the new server has one too."

// rivals are the blocks of which a group has one. When a change takes the one
// for the other, the plan goes on stating the one it takes away.
var rivals = map[string]string{"launch_template": "mixed_instances_policy", "mixed_instances_policy": "launch_template"}

// findUnlisted notes the blocks that stand though the configuration does not
// list them, of what the change leaves and of what stood before it.
func (p *Plan) findUnlisted() {
	for at, r := range p.Resources {
		listed, declared := p.set[r.configAddress]
		if !declared || r.Deletes() || r.Body() != nil {
			continue
		}
		before, _ := r.Before.value.(map[string]any)
		after, _ := r.After.value.(map[string]any)
		unknown, _ := r.After.unknown.(map[string]any)
		now, then := map[string]bool{}, map[string]bool{}
		for name, value := range after {
			if listed[name] || unknown[name] == true || blocksIn(value) == 0 {
				continue
			}
			now[name] = r.written(name, listed, before, after)
			// Where the two sides differ, the links of the one before tell.
			then[name] = blocksIn(before[name]) > 0 && (now[name] || r.hasRival(name, after) && !r.hasRival(name, before))
		}
		for _, name := range neverFilled[r.Type] {
			if !listed[name] && unknown[name] == true {
				now[name] = true
			}
		}
		if len(outlasting[r.Type]) > 0 && unknown[ebsVolumes] == true && !listed[ebsVolumes] && !listed["launch_template"] && r.ofSnapshots() && !p.holdsImageOf(after) {
			p.Resources[at].Again = append(p.Resources[at].Again, Part{Name: "volume", Reason: ofTheImage})
		}
		p.unlisted[r.n] = now
		if was, there := p.was[r.n]; there {
			p.stood.unlisted[p.stood.Resources[was].n] = then
		}
	}
}

// hasRival says the values of a group hold the block it has in place of name.
func (r Resource) hasRival(name string, values map[string]any) bool {
	return r.Type == "aws_autoscaling_group" && blocksIn(values[rivals[name]]) > 0
}

// written says that a block r has and its configuration does not list is to be
// read as one that it sets.
func (r Resource) written(name string, listed map[string]bool, before, after map[string]any) bool {
	changes := func(name string) bool { return r.Creates() || !reflect.DeepEqual(before[name], after[name]) }
	if other := rivals[name]; r.hasRival(name, after) && (listed[other] || changes(name) != changes(other)) {
		return !listed[other] && changes(name)
	}
	switch {
	case changes(name):
		return true
	case slices.Contains(alwaysFilled[r.Type], name):
		return false
	case name == "ebs_block_device":
		// The volumes of a launch template are listed too, and priced from it.
		return !listed["launch_template"] && blocksIn(after["launch_template"]) == 0
	case r.Type == "google_container_cluster" && name == "node_pool":
		// Where the cluster runs its default pool, or took it away, its nodes
		// are in pools of their own.
		pools, _ := after[name].([]any)
		return after["remove_default_node_pool"] != true && after["enable_autopilot"] != true &&
			!slices.ContainsFunc(pools, func(pool any) bool { return descend(pool, step{key: "name"}) == "default-pool" })
	}
	return true
}

// blocksIn counts the blocks of a value, 0 for one that is no list of blocks.
func blocksIn(value any) int {
	list, _ := value.([]any)
	if len(list) == 0 {
		return 0
	}
	if _, block := list[0].(map[string]any); !block {
		return 0
	}
	return len(list)
}

// listBlocks counts the blocks a configuration lists at each path, those inside
// others too, as network_interface.access_config.
func listBlocks(expressions map[string]json.RawMessage, prefix string, counts map[string]int) {
	for name, raw := range expressions {
		var blocks []map[string]json.RawMessage
		if json.Unmarshal(raw, &blocks) != nil {
			continue
		}
		counts[prefix+name] += len(blocks)
		for _, block := range blocks {
			listBlocks(block, prefix+name+".", counts)
		}
	}
}

// unlistedAt answers the values of the attribute at path, as
// subnet_mapping.allocation_id, where the configuration of r lists fewer blocks
// than r has, and gives none of them a reference there. later counts the values
// that wait for the apply, of which the plan does not tell what they name.
func (p *Plan) unlistedAt(r Resource, path string) (values []any, later int) {
	counts, declared := p.listed[r.configAddress]
	end := strings.LastIndex(path, ".")
	if !declared || end < 0 || r.Body() != nil || p.links[r.n].told(path) || len(p.blocks[r.configAddress][path]) > 0 {
		return nil, 0
	}
	if blocks, _ := valuesAt(r.After.value, nil, strings.Split(path[:end], ".")); len(blocks) <= counts[path[:end]] {
		return nil, 0
	}
	steps := strings.Split(path, ".")
	values, _ = valuesAt(r.After.value, r.After.unknown, steps)
	return values, unknownAt(r.After.unknown, steps)
}

// unknownAt counts the values at a path that goes through blocks that the marks
// say are not known.
func unknownAt(unknown any, steps []string) int {
	list, isList := unknown.([]any)
	switch {
	case isList:
		count := 0
		for _, item := range list {
			count += unknownAt(item, steps)
		}
		return count
	case len(steps) > 0:
		return unknownAt(descend(unknown, step{key: steps[0]}), steps[1:])
	case unknown == true:
		return 1
	}
	return 0
}

// namesOf answers the resources of a type by what the values of others can name
// them by.
func (p *Plan) namesOf(resourceType string) map[string]Resource {
	names := map[string]Resource{}
	for _, r := range p.ofType[resourceType] {
		attributes, _ := r.After.value.(map[string]any)
		for _, id := range (&stood{Resource: r, values: attributes}).ids() {
			names[id] = r
		}
	}
	return names
}

// apart takes out of the blocks of each resource what another resource of the
// plan is, on both sides of the change, so that none counts twice. A resource
// whose configuration lists the block keeps it: a provider lets nobody write
// the one beside the other.
func (p *Plan) apart(changes []resourceChange) {
	ofType, wanted := map[string][]*stood{}, map[string]bool{}
	for _, change := range changes {
		for _, beside := range listedBeside[change.Type] {
			wanted[beside.of] = true
		}
	}
	for _, change := range changes {
		if !wanted[change.Type] || change.Mode != "managed" {
			continue
		}
		// One the change removes or replaces is still in the blocks of what
		// stays, so its values before the change name it too.
		for _, side := range []any{change.Change.Before, change.Change.After} {
			if values, _ := side.(map[string]any); values != nil {
				ofType[change.Type] = append(ofType[change.Type], &stood{Resource: Resource{Type: change.Type}, values: values})
			}
		}
	}
	for n := range changes {
		c := &changes[n]
		for _, beside := range listedBeside[c.Type] {
			if p.set[BlockAddress(c.Address)][beside.block] || len(ofType[beside.of]) == 0 {
				continue
			}
			for _, side := range []struct{ values, marks, sensitive any }{
				{c.Change.Before, nil, c.Change.BeforeSensitive}, {c.Change.After, c.Change.AfterUnknown, c.Change.AfterSensitive},
			} {
				values, _ := side.values.(map[string]any)
				items, _ := values[beside.block].([]any)
				of := &stood{Resource: Resource{Type: c.Type}, values: values}
				for n := len(items) - 1; n >= 0; n-- {
					if !of.isBeside(beside, items[n], ofType) {
						continue
					}
					for _, lists := range []any{side.values, side.marks, side.sensitive} {
						if in, _ := lists.(map[string]any); in != nil {
							if list, _ := in[beside.block].([]any); n < len(list) {
								in[beside.block] = slices.Delete(list, n, n+1)
							}
						}
					}
				}
			}
		}
	}
}
