package estimate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// blockAt is a resource's block in the configuration of a plan, with the
// address of the module it is in.
type blockAt struct {
	module      string
	expressions map[string]any
}

// blocks answers the resource blocks of the document's configuration, by
// address without indexes.
func (d document) blocks() map[string]blockAt {
	out := map[string]blockAt{}
	var read func(module map[string]any, at string)
	read = func(module map[string]any, at string) {
		resources, _ := module["resources"].([]any)
		for _, resource := range resources {
			r := resource.(map[string]any)
			expressions, _ := r["expressions"].(map[string]any)
			out[at+r["address"].(string)] = blockAt{at, expressions}
		}
		calls, _ := module["module_calls"].(map[string]any)
		for name, call := range calls {
			if inner, ok := call.(map[string]any)["module"].(map[string]any); ok {
				read(inner, at+"module."+name+".")
			}
		}
	}
	configuration, _ := d["configuration"].(map[string]any)
	root, _ := configuration["root_module"].(map[string]any)
	read(root, "")
	return out
}

var (
	instanceKey = regexp.MustCompile(`\[[^\]]*\]`)
	attributeOf = regexp.MustCompile(`^([a-z][a-z0-9_]*\.[A-Za-z0-9_-]+)(\[[^\]]*\])?(?:\.([a-z_0-9]+))?(.*)$`)
)

// applying makes a plan what an apply would leave.
type applying struct {
	// at are the changes by address without indexes.
	at map[string][]map[string]any
	// blocks are those of the configuration.
	blocks map[string]blockAt
	// untold says an attribute takes a value from what the plan does not state,
	// as a local.
	untold bool
}

// applied is the plan as an apply would leave it: each value it does not know
// is one invented, the same wherever a resource names another, or left out. It
// is not whole when the plan does not state what a value comes from.
func (d document) applied() (changes []map[string]any, whole bool) {
	a := &applying{at: map[string][]map[string]any{}, blocks: d.blocks()}
	for _, change := range d.changes() {
		change = maps.Clone(change)
		inner := maps.Clone(change["change"].(map[string]any))
		change["change"] = inner
		changes = append(changes, change)
		letGo(change["type"].(string), inner["before"])
		letGo(change["type"].(string), inner["after"])
		after, stands := known(inner["after"], inner["after_unknown"]).(map[string]any)
		if !stands {
			continue
		}
		inner["after"] = after
		plain := instanceKey.ReplaceAllString(change["address"].(string), "")
		a.at[plain] = append(a.at[plain], change)
	}
	for _, change := range changes {
		inner := change["change"].(map[string]any)
		if after, stands := inner["after"].(map[string]any); stands {
			for _, name := range []string{"id", "arn", "self_link"} {
				if member(inner["after_unknown"], name) == true {
					after[name] = a.nameOf(change, name)
				}
			}
			if change["type"] == "aws_launch_template" {
				// A change makes the next version.
				last, _ := strconv.Atoi(fmt.Sprint(member(inner["before"], "latest_version")))
				for _, name := range []string{"latest_version", "default_version"} {
					if member(inner["after_unknown"], name) == true {
						after[name] = json.Number(strconv.Itoa(last + 1))
					}
				}
			}
		}
	}
	for _, change := range changes {
		inner := change["change"].(map[string]any)
		if after, stands := inner["after"].(map[string]any); stands {
			address := change["address"].(string)
			block := a.blocks[instanceKey.ReplaceAllString(address, "")]
			a.fill(after, inner["after_unknown"], block.expressions, block.module, instanceKey.FindString(address[len(block.module):]))
		}
		inner["after_unknown"] = map[string]any{}
	}
	return changes, !a.untold
}

// member is the named member of an object, nil for any other value.
func member(of any, name string) any {
	all, _ := of.(map[string]any)
	return all[name]
}

// nameOf is the value invented for an attribute of a resource. The id of an
// Azure resource starts with that of the one it is a part of.
func (a *applying) nameOf(change map[string]any, name string) string {
	address, kind := change["address"].(string), change["type"].(string)
	after := member(change["change"], "after")
	if stated, _ := member(after, "type").(string); kind == "azapi_resource" {
		kind, _, _ = strings.Cut(stated, "@")
	}
	if identifier, _ := member(after, "cluster_identifier").(string); name == "id" && identifier != "" && strings.HasSuffix(kind, "_cluster") {
		return identifier
	}
	if !strings.HasPrefix(kind, "azurerm_") && !strings.Contains(kind, "/") {
		return address + "/" + name
	}
	own := kind[strings.LastIndex(kind, "/")+1:] + "/" + strings.ReplaceAll(address, "/", "-")
	block := a.blocks[instanceKey.ReplaceAllString(address, "")]
	if parent, _ := block.expressions["parent_id"].(map[string]any); parent != nil && strings.Count(kind, "/") > 1 {
		if ids := a.values(parent, false, block.module, instanceKey.FindString(address[len(block.module):])); len(ids) == 1 {
			return ids[0].(string) + "/" + own
		}
	}
	return "/subscriptions/s/resourceGroups/g/providers/test/" + own
}

// fill gives the attributes marked as not known the values of what they refer
// to. own is the index of the resource.
func (a *applying) fill(into map[string]any, marks any, expressions map[string]any, module, own string) {
	all, _ := marks.(map[string]any)
	for name, mark := range all {
		list, isList := mark.([]any)
		if instances, isBlock := expressions[name].([]any); isBlock {
			items, _ := into[name].([]any)
			for n, item := range items {
				if values, isObject := item.(map[string]any); isObject && n < len(list) {
					a.fill(values, list[n], instanceOf(values, instances, n), module, own)
				}
			}
			continue
		}
		expression, stated := expressions[name].(map[string]any)
		if !stated {
			continue
		}
		if name == "body" {
			into[name] = a.body(into[name], mark, "", a.values(expression, true, module, own))
			continue
		}
		many := isList || strings.HasSuffix(name, "s") && name != "alias" || name == "vpc_zone_identifier"
		if mark != true && !isList {
			continue
		}
		switch found := a.values(expression, many, module, own); {
		case len(found) > 0 && many:
			into[name] = found
		case len(found) == 1:
			into[name] = found[0]
		case len(found) > 1:
			a.untold = true
		}
	}
}

// instanceOf is the instance of a block that states the values: a set has them
// in an order of its own.
func instanceOf(values map[string]any, instances []any, n int) map[string]any {
	for _, instance := range instances {
		same, constants := true, 0
		for name, expression := range instance.(map[string]any) {
			if constant := member(expression, "constant_value"); constant != nil {
				constants++
				same = same && fmt.Sprint(constant) == fmt.Sprint(values[name])
			}
		}
		if same && constants > 0 {
			return instance.(map[string]any)
		}
	}
	if n >= len(instances) {
		n = len(instances) - 1
	}
	return instances[n].(map[string]any)
}

// values answers what the references of an expression give. With all it answers
// one of each instance, where no index chooses.
func (a *applying) values(expression map[string]any, all bool, module, own string) (found []any) {
	references, _ := expression["references"].([]any)
	for _, reference := range references {
		text := reference.(string)
		if slices.ContainsFunc(references, func(other any) bool {
			return len(other.(string)) > len(text) && strings.HasPrefix(other.(string), text)
		}) {
			// Terraform lists aws_lb.web behind aws_lb.web.arn.
			continue
		}
		parts := attributeOf.FindStringSubmatch(text)
		kind, _, _ := strings.Cut(text, ".")
		switch {
		case kind == "var" || kind == "local" || kind == "module" || kind == "terraform_data":
			a.untold = true
			continue
		case parts == nil:
			continue
		}
		targets, index := a.at[module+parts[1]], parts[2]
		if index == "" && !all || strings.HasPrefix(index, "[each.") || strings.HasPrefix(index, "[count.") {
			index = own
		}
		if n := slices.IndexFunc(targets, func(target map[string]any) bool { return strings.HasSuffix(target["address"].(string), index) }); index != "" && n >= 0 {
			targets = targets[n : n+1]
		}
		for _, target := range targets {
			after := target["change"].(map[string]any)["after"].(map[string]any)
			name := parts[3]
			if name == "" {
				name = "id"
			}
			if parts[4] != "" {
				// It is of a part of the resource, as a frontend.
				found = append(found, a.nameOf(target, "id")+"/"+name+"/one")
				continue
			}
			if after[name] == nil {
				after[name] = a.nameOf(target, name)
			}
			value := after[name]
			if number, isNumber := value.(json.Number); isNumber {
				// What refers to a version takes its number as a text.
				value = number.String()
			}
			found = append(found, value)
		}
	}
	return found
}

// body fills the body of an azapi resource, whose references do not say which
// property each is of: the kind of the resource in its id tells.
func (a *applying) body(value, mark any, path string, found []any) any {
	switch v := value.(type) {
	case map[string]any:
		marks, _ := mark.(map[string]any)
		for name, inner := range marks {
			if filled := a.body(v[name], inner, path+"."+strings.ToLower(name), found); filled != nil {
				v[name] = filled
			}
		}
		return v
	case []any:
		marks, _ := mark.([]any)
		for n := range min(len(v), len(marks)) {
			v[n] = a.body(v[n], marks[n], path, found)
		}
		return v
	}
	if mark != true {
		return value
	}
	var of []any
	for _, one := range found {
		steps := strings.Split(fmt.Sprint(one), "/")
		if len(steps) < 3 || strings.Contains(path, strings.TrimSuffix(strings.ToLower(steps[len(steps)-2]), "s")) {
			of = append(of, one)
		}
	}
	if len(of) == 0 && len(found) == 1 {
		of = found
	}
	if len(of) != 1 {
		a.untold = true
		return nil
	}
	return of[0]
}

// turned is a plan of the same configuration that takes back what the change
// does.
func turned(changes []map[string]any) []map[string]any {
	other := map[string]string{"create": "delete", "delete": "create"}
	return remade(changes, func(inner map[string]any) map[string]any {
		actions := slices.Clone(inner["actions"].([]any))
		if len(actions) == 1 {
			if back := other[actions[0].(string)]; back != "" {
				actions[0] = back
			}
		}
		return map[string]any{"actions": actions, "before": inner["after"], "after": inner["before"], "after_unknown": map[string]any{}}
	})
}

// remade answers the changes, each made another. It leaves out one that has
// become nil.
func remade(changes []map[string]any, change func(map[string]any) map[string]any) []map[string]any {
	var out []map[string]any
	for _, one := range changes {
		copied := maps.Clone(one)
		if copied["change"] = change(one["change"].(map[string]any)); copied["change"].(map[string]any) != nil {
			out = append(out, copied)
		}
	}
	return out
}

// sideText is one side of an estimate as text.
func sideText(r *Result, after bool) map[string]string {
	out := map[string]string{}
	for _, resource := range r.Resources {
		parts := resource.Before
		if after {
			parts = resource.After
		}
		var lines []string
		for _, part := range parts {
			lines = append(lines, fmt.Sprintf("%s: %s x %s = %s of %s", part.Component, part.Quantity, part.UnitPrice, part.Cost, part.SkuPriceID))
		}
		out[resource.Address] = strings.Join(lines, "\n")
	}
	return out
}

// withoutBlocks is the document with no block of any resource in its
// configuration, as when the change takes the blocks of what it deletes away.
func (d document) withoutBlocks() document {
	configuration := maps.Clone(d["configuration"].(map[string]any))
	configuration["root_module"] = map[string]any{}
	copied := maps.Clone(d)
	copied["configuration"] = configuration
	return copied
}

// alike holds a side of one estimate to a side of another. When the plan does
// not state all it holds, a resource may have no price, which is then named,
// and never another.
func alike(t *testing.T, what string, one, other *Result, after, otherAfter, whole bool) {
	t.Helper()
	is, was := sideText(one, after), sideText(other, otherAfter)
	for _, address := range slices.Sorted(maps.Keys(is)) {
		if is[address] == was[address] {
			continue
		}
		// The side with fewer lines says which it lacks.
		short, onAfter := other, otherAfter
		if partOf(is[address], was[address]) {
			short, onAfter = one, after
		}
		named := slices.ContainsFunc(short.Resources, func(r Resource) bool {
			return r.Address == address && (r.Unsupported != "" || onAfter && len(r.LeftOut) > 0 || !onAfter && len(r.notPricedBefore)+len(r.unpricedBefore) > 0)
		})
		if whole || !named || !partOf(was[address], is[address]) && !partOf(is[address], was[address]) {
			t.Errorf("%s: %s is\n%s\nand\n%s\nand the parts that lack a price are named: %v", what, address, is[address], was[address], named)
		}
	}
}

// partOf says every line of some is one of all.
func partOf(some, all string) bool {
	return some == "" || !slices.ContainsFunc(strings.Split(some, "\n"), func(line string) bool { return !slices.Contains(strings.Split(all, "\n"), line) })
}

// TestAPlanAndItsReverseSwapTheirSides holds each golden Terraform plan to the
// one that takes it back, to the one that deletes all it leaves together with
// the blocks, and to one that changes nothing.
func TestAPlanAndItsReverseSwapTheirSides(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		doc := readDocument(t, dir)
		if doc.ofStack() || doc.ofPreview() || doc.ofWhatIf() {
			t.Skip()
		}
		changes, whole := doc.applied()
		// A plan that goes back to an image it did not read, or takes away what
		// runs on one, does not tell what is in it.
		whole = whole && filepath.Base(dir) != "image-changed" && filepath.Base(dir) != "instance-templates-over-image"
		file := usageOf(t, dir)
		there, back := estimateOf(t, f, doc.with(changes), file), estimateOf(t, f, doc.with(turned(changes)), file)
		withoutShield(there, back)
		alike(t, "before, reversed", there, back, false, true, whole)
		alike(t, "after, reversed", there, back, true, false, whole)
		gone := remade(turned(changes), func(inner map[string]any) map[string]any {
			if inner["before"] == nil {
				return nil
			}
			return map[string]any{"actions": []any{"delete"}, "before": inner["before"], "after": nil, "after_unknown": map[string]any{}}
		})
		alike(t, "after, deleted with its block", there, estimateOf(t, f, doc.withoutBlocks().with(gone), file), true, false, false)
		stays := remade(changes, func(inner map[string]any) map[string]any {
			if inner["after"] == nil {
				return nil
			}
			return map[string]any{"actions": []any{"no-op"}, "before": inner["after"], "after": inner["after"], "after_unknown": map[string]any{}}
		})
		same := estimateOf(t, f, doc.with(stays), file)
		alike(t, "with no change", same, same, true, false, true)
	})
}

// planning is a resource of a plan written for a test: its sides, the marks of
// what only the apply tells, and its block, nil for one the configuration no
// longer has.
type planning struct {
	address, actions, before, after, unknown, block string
}

// planText is a plan of the providers its types are of, AWS's in eu-central-1.
func planText(resources ...planning) []byte {
	var changes, blocks []string
	or := func(text, other string) string { return map[bool]string{true: other, false: text}[text == ""] }
	for _, r := range resources {
		kind, name, _ := strings.Cut(r.address, ".")
		provider, _, _ := strings.Cut(kind, "_")
		changes = append(changes, fmt.Sprintf(`{"address": %q, "mode": "managed", "type": %q, "name": %q, "provider_name": "registry.terraform.io/hashicorp/%s",
			"change": {"actions": ["%s"], "before": %s, "after": %s, "after_unknown": %s}}`,
			r.address, kind, name, provider, strings.ReplaceAll(r.actions, " ", `", "`), or(r.before, "null"), or(r.after, "null"), or(r.unknown, "{}")))
		if r.block != "" {
			blocks = append(blocks, fmt.Sprintf(`{"address": %q, "mode": "managed", "type": %q, "name": %q, "provider_config_key": %q, "expressions": %s}`, r.address, kind, name, provider, r.block))
		}
	}
	return fmt.Appendf(nil, `{"format_version": "1.2", "resource_changes": [%s], "configuration": {
		"provider_config": {"aws": {"name": "aws", "full_name": "registry.terraform.io/hashicorp/aws", "expressions": {"region": {"constant_value": "eu-central-1"}}},
			"google": {"name": "google", "full_name": "registry.terraform.io/hashicorp/google", "expressions": {"region": {"constant_value": "europe-west3"}}},
			"azurerm": {"name": "azurerm", "full_name": "registry.terraform.io/hashicorp/azurerm"}},
		"root_module": {"resources": [%s]}}}`, strings.Join(changes, ","), strings.Join(blocks, ","))
}

// TestTheMonthBeforeAChangeIsOfWhatStoodThen prices changes that make or
// remove what another resource takes its price from.
func TestTheMonthBeforeAChangeIsOfWhatStoodThen(t *testing.T) {
	f := newFixture(t)
	const (
		arn      = "arn:aws:ecs:eu-central-1:123456789012:task-definition/app:"
		instance = `{"id": "i-1", "instance_type": "m7i.xlarge", "root_block_device": [{"volume_type": "gp3", "volume_size": 8}]}`
		service  = `{"id": "s", "name": "app", "launch_type": "FARGATE", "desired_count": 3, "task_definition": %s}`
		small    = `{"id": "app", "family": "app", "revision": 1, "arn": "` + arn + `1", "requires_compatibilities": ["FARGATE"], "cpu": "1024", "memory": "2048"}`
		large    = `{"id": "app", "family": "app", "revision": 2, "arn": "` + arn + `2", "requires_compatibilities": ["FARGATE"], "cpu": "4096", "memory": "8192"}`
		refers   = `{"launch_type": {"constant_value": "FARGATE"}, "desired_count": {"constant_value": 3}, "task_definition": {"references": ["aws_ecs_task_definition.app.arn", "aws_ecs_task_definition.app"]}}`
		task     = `{"family": {"constant_value": "app"}, "cpu": {}, "memory": {}, "requires_compatibilities": {}}`
		group    = `{"id": "web", "desired_capacity": 4, "min_size": 4, "max_size": 4, "availability_zones": ["eu-central-1a"], "launch_template": [{"id": "lt-1", "version": "$Latest"}]}`
		names    = `{"cluster_identifier": {"references": ["aws_rds_cluster.reports.id", "aws_rds_cluster.reports"]}, "engine": {}, "instance_class": {}}`
		database = `{"cluster_identifier": {}, "engine": {}, "storage_type": {}, "master_username": {}}`
		mixed    = `"mixed_instances_policy": [{"instances_distribution": [{"on_demand_percentage_above_base_capacity": 100}], "launch_template": [{"launch_template_specification": [{"launch_template_id": "lt-1", "version": "$Default"}], "override": [{"instance_type": "m7i.xlarge", "weighted_capacity": "", "instance_requirements": []}]}]}]`
		few      = `{"id": "web", "desired_capacity": 2, "min_size": 2, "max_size": 2, "availability_zones": ["eu-central-1a"], "launch_template": %s, ` + mixed + `}`
		nodes    = `{"id": "n", "cluster_name": "c", "node_group_name": %q, "scaling_config": [{"desired_size": 2, "max_size": 2, "min_size": 2}]%s}`
		cache    = `{"id": "c", "node_type": "cache.r7g.large", "engine": "valkey", "num_node_groups": %d, "replicas_per_node_group": 1, "num_cache_clusters": 2}`
		spanner  = `{"id": "s", "name": "s", "config": "regional-europe-west3", "edition": "STANDARD", "instance_type": %q, "num_nodes": %d, "processing_units": %d}`
		disk     = `{"id": "d", "name": "d", "location": "westeurope", "storage_account_type": "Premium_LRS", "create_option": "Empty", "tier": "P10", "disk_size_gb": %d}`
		shown    = `{"id": "i-1", "instance_type": "m7i.xlarge", "associate_public_ip_address": true, "root_block_device": [{"volume_type": "gp3", "volume_size": 8}]}`
		sized    = `{"min_size": {}, "max_size": {}, "availability_zones": {"constant_value": ["eu-central-1a"]}, "launch_template": [{"id": {"references": ["aws_launch_template.web.id", "aws_launch_template.web"]}, "version": {"constant_value": "$Latest"}}]}`
		watched  = `{"cluster_identifier": {}, "engine": {}, "engine_version": {}, "performance_insights_enabled": {}, "performance_insights_retention_period": {}}`
		server   = `{"instance_type": {"constant_value": "m7i.xlarge"}}`
		held     = `{"id": "eipalloc-1", "allocation_id": "eipalloc-1", "domain": "vpc", "instance": "i-1", "network_interface": "eni-1"}`
		attaches = `{"instance_id": {"references": ["aws_instance.web.id", "aws_instance.web"]}, "allocation_id": {"references": ["aws_eip.web.id", "aws_eip.web"]}}`
		source   = `{"id": "m", "event_source_arn": "arn:aws:sqs:eu-central-1:123456789012:orders", "provisioned_poller_config": %s}`
	)
	quote := func(revision string) string { return `"` + arn + revision + `"` }
	template := func(kind string) string {
		return `{"id": "lt-1", "name": "web", "latest_version": 1, "default_version": 1, "instance_type": "` + kind + `"}`
	}
	cluster := func(id, region, storage, user string) string {
		return fmt.Sprintf(`{"id": %q, "cluster_identifier": %[1]q, "region": %q, "engine": "aurora-postgresql", "storage_type": %q, "master_username": %q}`, id, region, storage, user)
	}
	writer := func(cluster string) string {
		return fmt.Sprintf(`{"id": "w", "identifier": "w", "region": "eu-central-1", "cluster_identifier": %q, "engine": "aurora-postgresql", "instance_class": "db.r7g.large"}`, cluster)
	}
	kept := func(least, most, wanted int) string {
		return fmt.Sprintf(`{"id": "web", "min_size": %d, "max_size": %d, "desired_capacity": %d, "availability_zones": ["eu-central-1a"], "launch_template": [{"id": "lt-1", "version": "$Latest"}]}`, least, most, wanted)
	}
	insights := func(of, version string, on bool, days int) string {
		return fmt.Sprintf(`{"id": %q, "identifier": "w", "cluster_identifier": "app", "engine": "aurora-postgresql", "instance_class": "db.r7g.large", "engine_version": %q, "performance_insights_enabled": %t, "performance_insights_retention_period": %d}`, of, version, on, days)
	}
	zoned := func(of string, zones ...string) string {
		in := make([]string, len(zones))
		for n, zone := range zones {
			in[n] = strconv.Quote("europe-west3-" + zone)
		}
		return fmt.Sprintf(`{"id": %q, "name": %q, "cluster": "c", "project": "p", "location": "europe-west3", "remove_default_node_pool": true, "node_count": 1, "node_locations": [%s], "node_config": [{"machine_type": "e2-standard-2", "disk_size_gb": 100, "disk_type": "pd-standard"}]}`, of, of, strings.Join(in, ", "))
	}
	asWas := func(version string, on bool, days int) planning {
		return planning{"aws_rds_cluster_instance.w", "no-op", insights("w", version, on, days), insights("w", version, on, days), "", `{"cluster_identifier": {"references": ["aws_rds_cluster.app.id", "aws_rds_cluster.app"]}, "engine": {}, "instance_class": {}}`}
	}
	moved := planning{"aws_rds_cluster_instance.w", "update", writer("app"), writer("reports"), "", names}
	for _, c := range []struct {
		name, before, after, usage string
		plan                       []byte
		// oneSide are the parts with a price after the change alone.
		oneSide []string
	}{
		{"a launch template of a group that stays", "297.6", "645.79", "", planText(
			planning{"aws_launch_template.web", "update", template("m7i.large"), template("m7i.xlarge"), `{"latest_version": true}`, `{"instance_type": {"constant_value": "m7i.xlarge"}}`},
			planning{"aws_autoscaling_group.web", "no-op", group, group, "", `{"desired_capacity": {"constant_value": 4}, "availability_zones": {"constant_value": ["eu-central-1a"]}, "launch_template": [{"id": {"references": ["aws_launch_template.web.id", "aws_launch_template.web"]}, "version": {"constant_value": "$Latest"}}]}`},
		), nil},
		{"a log group whose block is gone", "365", "0", "resources:\n  aws_cloudwatch_log_group.audit:\n    ingested_gb: 1000\n    stored_gb: 1000\n", planText(
			planning{"aws_cloudwatch_log_group.audit", "delete", `{"id": "audit", "name": "audit", "log_group_class": "INFREQUENT_ACCESS"}`, "", "", ""},
		), nil},
		{"an instance that is forgotten and made again", "162.09", "324.18", "", planText(
			planning{"aws_instance.web", "create forget", instance, instance, `{"id": true}`, `{"instance_type": {"constant_value": "m7i.xlarge"}}`},
		), nil},
		{"an instance that is forgotten", "162.09", "162.09", "", planText(
			planning{"aws_instance.web", "forget", instance, "", "", ""},
		), nil},
		{"a task that grows", "138.38", "553.54", "", planText(
			planning{"aws_ecs_task_definition.app", "delete create", small, large, `{"arn": true, "id": true, "revision": true}`, task},
			planning{"aws_ecs_service.app", "update", fmt.Sprintf(service, quote("1")), fmt.Sprintf(service, "null"), `{"task_definition": true}`, refers},
		), nil},
		{"a service that goes with its task", "553.54", "0", "", planText(
			planning{"aws_ecs_task_definition.app", "delete", large, "", "", ""},
			planning{"aws_ecs_service.app", "delete", fmt.Sprintf(service, quote("2")), "", "", ""},
		), nil},
		{"a service that goes and leaves its task", "553.54", "0", "", planText(
			planning{"aws_ecs_task_definition.app", "no-op", large, large, "", task},
			planning{"aws_ecs_service.app", "delete", fmt.Sprintf(service, quote("2")), "", "", ""},
		), nil},
		{"pollers turned on", "0", "882.38", "", planText(
			planning{"aws_lambda_event_source_mapping.orders", "update", fmt.Sprintf(source, "[]"), fmt.Sprintf(source, `[{"minimum_pollers": 20}]`), "", `{"event_source_arn": {}, "provisioned_poller_config": [{"minimum_pollers": {"constant_value": 20}}]}`},
		), nil},
		{"pollers turned off", "882.38", "0", "", planText(
			planning{"aws_lambda_event_source_mapping.orders", "update", fmt.Sprintf(source, `[{"minimum_pollers": 20}]`), fmt.Sprintf(source, "[]"), "", `{"event_source_arn": {}}`},
		), nil},
		{"a service that ran a task of another family", "0", "553.54", "", planText(
			planning{"aws_ecs_task_definition.app", "no-op", large, large, "", task},
			planning{"aws_ecs_service.app", "update", fmt.Sprintf(service, `"arn:aws:ecs:eu-central-1:123456789012:task-definition/old:7"`), fmt.Sprintf(service, quote("2")), "", refers},
		), []string{"vcpu", "memory"}},
		{"an instance that leaves a cluster whose name is a user of the next", "290.16", "223.2", "", planText(
			planning{"aws_rds_cluster.app", "no-op", cluster("app", "eu-central-1", "aurora-iopt1", "root"), cluster("app", "eu-central-1", "aurora-iopt1", "root"), "", database},
			planning{"aws_rds_cluster.reports", "no-op", cluster("reports", "eu-central-1", "", "app"), cluster("reports", "eu-central-1", "", "app"), "", database},
			moved,
		), nil},
		{"an instance that leaves a cluster with a namesake in another Region", "290.16", "223.2", "", planText(
			planning{"aws_rds_cluster.app", "no-op", cluster("app", "eu-central-1", "aurora-iopt1", "root"), cluster("app", "eu-central-1", "aurora-iopt1", "root"), "", database},
			planning{"aws_rds_cluster.far", "no-op", cluster("app", "us-east-1", "", "root"), cluster("app", "us-east-1", "", "root"), "", database},
			planning{"aws_rds_cluster.reports", "no-op", cluster("reports", "eu-central-1", "", "root"), cluster("reports", "eu-central-1", "", "root"), "", database},
			moved,
		), nil},
		{"an instance that leaves one of two clusters nothing tells apart", "0", "223.2", "", planText(
			planning{"aws_rds_cluster.app", "no-op", cluster("app", "eu-central-1", "aurora-iopt1", "root"), cluster("app", "eu-central-1", "aurora-iopt1", "root"), "", database},
			planning{"aws_rds_cluster.other", "no-op", cluster("app", "eu-central-1", "", "root"), cluster("app", "eu-central-1", "", "root"), "", database},
			planning{"aws_rds_cluster.reports", "no-op", cluster("reports", "eu-central-1", "", "root"), cluster("reports", "eu-central-1", "", "root"), "", database},
			moved,
		), []string{"instance hours"}},
		{"a service that leaves its launch type for Spot", "138.38", "138.38", "", planText(
			planning{"aws_ecs_task_definition.app", "no-op", small, small, "", task},
			planning{"aws_ecs_service.app", "update", fmt.Sprintf(service, quote("1")), strings.Replace(fmt.Sprintf(service, quote("1")), "{", `{"capacity_provider_strategy": [{"capacity_provider": "FARGATE_SPOT", "weight": 1, "base": null}], `, 1), "",
				strings.Replace(refers, `"launch_type": {"constant_value": "FARGATE"}`, `"capacity_provider_strategy": [{"capacity_provider": {"constant_value": "FARGATE_SPOT"}, "weight": {"constant_value": 1}}]`, 1)},
		), nil},
		{"a group that leaves its policy for a template", "322.9", "148.8", "", planText(
			planning{"aws_launch_template.web", "no-op", template("m7i.large"), template("m7i.large"), "", `{"instance_type": {"constant_value": "m7i.large"}}`},
			planning{"aws_autoscaling_group.web", "update", fmt.Sprintf(few, "[]"), fmt.Sprintf(few, `[{"id": "lt-1", "version": "$Latest"}]`), "", `{"desired_capacity": {"constant_value": 2}, "availability_zones": {"constant_value": ["eu-central-1a"]}, "launch_template": [{"id": {"references": ["aws_launch_template.web.id", "aws_launch_template.web"]}, "version": {"constant_value": "$Latest"}}]}`},
		), nil},
		{"nodes made again without their type", "148.8", "74.4", "", planText(
			planning{"aws_eks_node_group.n", "delete create", fmt.Sprintf(nodes, "n", `, "instance_types": ["m7i.large"]`), fmt.Sprintf(nodes, "m", ""), `{"id": true, "instance_types": true}`, `{"cluster_name": {}, "node_group_name": {}, "scaling_config": [{"desired_size": {}, "max_size": {}, "min_size": {}}]}`},
		), nil},
		{"nodes whose type leaves the configuration", "148.8", "148.8", "", planText(
			planning{"aws_eks_node_group.n", "no-op", fmt.Sprintf(nodes, "n", `, "instance_types": ["m7i.large"]`), fmt.Sprintf(nodes, "n", `, "instance_types": ["m7i.large"]`), "", `{"cluster_name": {}, "node_group_name": {}, "scaling_config": [{"desired_size": {}, "max_size": {}, "min_size": {}}]}`},
		), nil},
		{"a log group whose class leaves the configuration", "365", "365", "resources:\n  aws_cloudwatch_log_group.audit:\n    ingested_gb: 1000\n    stored_gb: 1000\n", planText(
			planning{"aws_cloudwatch_log_group.audit", "update", `{"id": "audit", "name": "audit", "retention_in_days": 7, "log_group_class": "INFREQUENT_ACCESS"}`, `{"id": "audit", "name": "audit", "retention_in_days": 30, "log_group_class": "INFREQUENT_ACCESS"}`, "", `{"name": {}, "retention_in_days": {}}`},
		), nil},
		{"a cache whose count of nodes stays in the state beside its shards", "334.8", "1004.4", "", planText(
			planning{"aws_elasticache_replication_group.c", "update", fmt.Sprintf(cache, 1), fmt.Sprintf(cache, 3), "", `{"node_type": {}, "engine": {}, "num_node_groups": {}, "replicas_per_node_group": {}}`},
		), nil},
		{"a group whose new minimum is above what it runs", "148.8", "446.4", "", planText(
			planning{"aws_launch_template.web", "no-op", template("m7i.large"), template("m7i.large"), "", `{"instance_type": {}}`},
			planning{"aws_autoscaling_group.web", "update", kept(2, 10, 2), kept(6, 10, 2), "", sized},
		), nil},
		{"a group whose new maximum is below what it runs", "595.2", "297.6", "", planText(
			planning{"aws_launch_template.web", "no-op", template("m7i.large"), template("m7i.large"), "", `{"instance_type": {}}`},
			planning{"aws_autoscaling_group.web", "update", kept(2, 10, 8), kept(2, 4, 8), "", sized},
		), nil},
		// 731 days are the first month at 1,488 x 0.0566 and 23 more at 0.2758.
		{"an instance whose cluster turns insights on", "223.2", "9746.4", "", planText(
			planning{"aws_rds_cluster.app", "update", insights("app", "16.4", false, 0), insights("app", "16.4", true, 731), "", watched}, asWas("16.4", false, 0),
		), nil},
		{"an instance whose cluster keeps insights for less long", "9746.4", "223.2", "", planText(
			planning{"aws_rds_cluster.app", "update", insights("app", "16.4", true, 731), insights("app", "16.4", true, 7), "", watched}, asWas("16.4", true, 731),
		), nil},
		{"an instance whose cluster leaves an old version", "372", "223.2", "", planText(
			planning{"aws_rds_cluster.app", "update", insights("app", "13.9", false, 0), insights("app", "16.4", false, 0), "", watched}, asWas("13.9", false, 0),
		), nil},
		{"a node pool whose cluster takes a third zone", "319.03", "414.56", "", planText(
			planning{"google_container_cluster.c", "update", zoned("c", "a", "b"), zoned("c", "a", "b", "c"), "", `{"name": {"constant_value": "c"}, "location": {}, "node_locations": {}, "remove_default_node_pool": {}}`},
			planning{"google_container_node_pool.p", "no-op", zoned("p", "a", "b"), zoned("p", "a", "b"), "", `{"cluster": {"references": ["google_container_cluster.c.name", "google_container_cluster.c"]}, "location": {}, "node_count": {}, "node_config": [{"machine_type": {}}]}`},
		), nil},
		// An address in use costs 744 x 0.006, and an idle one 744 x 0.004. The
		// instance is 744 x 0.217 and 8 x 0.08 of storage, and has no other public address
		// while it holds this one.
		{"an address that an association takes over from its instance", "166.55", "166.55", "", planText(
			planning{"aws_instance.web", "no-op", shown, shown, "", server},
			planning{"aws_eip.web", "no-op", held, held, "", `{}`},
			planning{"aws_eip_association.web", "create", "", `{"instance_id": "i-1", "allocation_id": "eipalloc-1"}`, `{"id": true}`, attaches},
		), nil},
		{"an address whose association goes", "166.55", "169.53", "", planText(
			planning{"aws_instance.web", "no-op", shown, shown, "", server},
			planning{"aws_eip.web", "no-op", held, held, "", `{}`},
			planning{"aws_eip_association.web", "delete", `{"id": "eipassoc-1", "instance_id": "i-1", "allocation_id": "eipalloc-1"}`, "", "", ""},
		), nil},
		{"an address whose instance goes", "166.55", "2.98", "", planText(
			planning{"aws_instance.web", "delete", shown, "", "", ""},
			planning{"aws_eip.web", "no-op", held, held, "", `{}`},
		), nil},
		// Both providers plan these with the old value of what the new one
		// decides. A regional Spanner instance has 3 replicas of each node.
		{"a Spanner instance that grows beside its old processing units", "1272.24", "3816.72", "", planText(
			planning{"google_spanner_instance.s", "update", fmt.Sprintf(spanner, "PROVISIONED", 1, 1000), fmt.Sprintf(spanner, "PROVISIONED", 3, 1000), "", `{"config": {}, "num_nodes": {}}`},
		), nil},
		{"a free Spanner instance that takes a node", "0", "1272.24", "", planText(
			planning{"google_spanner_instance.s", "update", fmt.Sprintf(spanner, "FREE_INSTANCE", 0, 0), fmt.Sprintf(spanner, "FREE_INSTANCE", 1, 0), "", `{"config": {}, "num_nodes": {}}`},
		), nil},
		{"a disk that grows beside its old tier", "30.42", "208.21", "", planText(
			planning{"azurerm_managed_disk.d", "update", fmt.Sprintf(disk, 128), fmt.Sprintf(disk, 1024), "", `{"location": {}, "storage_account_type": {}, "disk_size_gb": {}}`},
		), nil},
	} {
		file := &usage.File{}
		if c.usage != "" {
			var err error
			if file, err = usage.Parse([]byte("version: 1\n" + c.usage)); err != nil {
				t.Fatal(err)
			}
		}
		result := estimateOf(t, f, c.plan, file)
		before, after := result.Totals()
		if before.Round(2).String() != c.before || after.Round(2).String() != c.after {
			t.Errorf("%s: %s before and %s after, want %s and %s\n%s", c.name, before.Round(2), after.Round(2), c.before, c.after, summary(result))
		}
		var oneSide []string
		for _, r := range result.Resources {
			oneSide = append(oneSide, r.PricedAfterOnly()...)
		}
		if !slices.Equal(oneSide, c.oneSide) {
			t.Errorf("%s: %q have a price after the change alone, want %q", c.name, oneSide, c.oneSide)
		}
	}
}

// TestASettingThatLeavesTheConfigurationIsPricedAsItStands takes each setting
// that a mapping reads with stands() out of the configuration of a resource
// that stays, one at a time. The provider keeps its value, so no price moves.
func TestASettingThatLeavesTheConfigurationIsPricedAsItStands(t *testing.T) {
	f := newFixture(t)
	reads := settingsThatStand(t)
	var tried atomic.Int64
	eachGolden(t, func(t *testing.T, dir string) {
		doc := readDocument(t, dir)
		if doc.ofStack() || doc.ofPreview() || doc.ofWhatIf() {
			t.Skip()
		}
		applied, _ := doc.applied()
		state := doc.with(remade(applied, func(inner map[string]any) map[string]any {
			if inner["after"] == nil {
				return nil
			}
			return map[string]any{"actions": []any{"no-op"}, "before": inner["after"], "after": inner["after"], "after_unknown": map[string]any{}}
		}))
		file := usageOf(t, dir)
		var stated map[string]string
		for address, block := range doc.blocks() {
			kind, _, _ := strings.Cut(address[len(block.module):], ".")
			for _, name := range slices.Compact(slices.Sorted(slices.Values(reads[kind]))) {
				if block.expressions[name] == nil {
					continue
				}
				if stated == nil {
					stated = sideText(estimateOf(t, f, state, file), true)
				}
				without := documentOf(t, state)
				delete(without.blocks()[address].expressions, name)
				result := estimateOf(t, f, without.with(without.changes()), file)
				for _, after := range []bool{false, true} {
					if got := sideText(result, after); !maps.Equal(got, stated) {
						t.Errorf("%s without %s, after the change %t:\n%v\nwith it:\n%v", address, name, after, got, stated)
					}
				}
				tried.Add(1)
			}
		}
	})
	if raceSlowdown == 1 && tried.Load() < 40 {
		t.Errorf("%d settings were taken out, want 40 or more", tried.Load())
	}
}

// settingsThatStand are the settings the mappings read with stands(), by the types of
// Terraform.
func settingsThatStand(t *testing.T) map[string][]string {
	t.Helper()
	reads := map[string][]string{}
	files, err := filepath.Glob("../mappings/*/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	asked := regexp.MustCompile(`\bstands\("(\w+)"`)
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, found := range asked.FindAllSubmatch(data, -1) {
			kind := strings.TrimSuffix(filepath.Base(name), ".yaml")
			reads[kind] = append(reads[kind], string(found[1]))
		}
	}
	// Azure fills in the type of what an alert watches, so one that stands says
	// less than one the configuration states.
	delete(reads, "azurerm_monitor_metric_alert")
	return reads
}

// TestASettingThatLeavesAProgramIsPricedAsItStands does the same with the
// program of a Pulumi stack. The preview states the inputs after the update
// without the setting, and says nowhere that its provider keeps it.
func TestASettingThatLeavesAProgramIsPricedAsItStands(t *testing.T) {
	f := newFixture(t)
	reads, w := settingsThatStand(t), previewWriter{types: pulumiTypes(t)}
	var tried atomic.Int64
	eachGolden(t, func(t *testing.T, dir string) {
		doc := readDocument(t, dir)
		if doc["format_version"] == nil {
			t.Skip()
		}
		applied, _ := doc.applied()
		state := doc.with(remade(applied, func(inner map[string]any) map[string]any {
			if inner["after"] == nil {
				return nil
			}
			return map[string]any{"actions": []any{"update"}, "before": inner["after"], "after": inner["after"], "after_unknown": map[string]any{}}
		}))
		p, err := plan.Parse(state)
		if err != nil {
			t.Fatal(err)
		}
		text, renamed := w.write(t, p, state)
		if len(renamed) == 0 {
			t.Skip()
		}
		usageText, err := os.ReadFile(filepath.Join(dir, "usage.yaml"))
		if err != nil {
			usageText = []byte("version: 1\n")
		}
		file, err := usage.Parse(usageInStacks(t, p, usageText, renamed))
		if err != nil {
			t.Fatal(err)
		}
		var stated map[string]string
		for n, step := range list(decoded(t, text)["steps"]) {
			kind := ""
			for as, of := range w.types {
				if of.token == object(step["newState"])["type"] && reads[as] != nil {
					kind = as
				}
			}
			for _, setting := range slices.Compact(slices.Sorted(slices.Values(reads[kind]))) {
				name := w.types[kind].name(setting)
				if step["oldState"] == nil || object(object(step["oldState"])["inputs"])[name] == nil {
					continue
				}
				if stated == nil {
					stated = sideText(estimateOf(t, f, text, file), true)
				}
				without := decoded(t, text)
				made := object(list(without["steps"])[n]["newState"])
				delete(object(made["inputs"]), name)
				delete(object(made["propertyDependencies"]), name)
				result := estimateOf(t, f, fileOf([]map[string]any{without}), file)
				for _, after := range []bool{false, true} {
					if got := sideText(result, after); !maps.Equal(got, stated) {
						t.Errorf("%s without %s, after the update %t:\n%v\nwith it:\n%v", step["urn"], name, after, got, stated)
					}
				}
				tried.Add(1)
			}
		}
	})
	if raceSlowdown == 1 && tried.Load() < 40 {
		t.Errorf("%d settings were taken out, want 40 or more", tried.Load())
	}
}

// TestAPropertyTakenOutOfATemplateIsSaid takes each property out of the change
// sets of the goldens, one at a time. AWS does not say whether the value then
// stays, so a part that costs another amount without it says that a default
// stands in, and so does the resource when a part of it goes.
func TestAPropertyTakenOutOfATemplateIsSaid(t *testing.T) {
	f := newFixture(t)
	w := stackWriter{types: stackTypes(t), properties: stackProperties(t)}
	var tried, moved, lost atomic.Int64
	eachGolden(t, func(t *testing.T, dir string) {
		doc := readDocument(t, dir)
		if doc["format_version"] == nil {
			t.Skip()
		}
		applied, _ := doc.applied()
		state := doc.with(remade(applied, func(inner map[string]any) map[string]any {
			if inner["after"] == nil {
				return nil
			}
			return map[string]any{"actions": []any{"update"}, "before": inner["after"], "after": inner["after"], "after_unknown": map[string]any{}}
		}))
		p, err := plan.Parse(state)
		if err != nil {
			t.Fatal(err)
		}
		text, renamed, _ := w.write(t, p, state)
		if len(renamed) == 0 {
			t.Skip()
		}
		stated := estimateOf(t, f, text, &usage.File{})
		was, had := map[string]bool{}, map[string][]Priced{}
		for _, r := range stated.Resources {
			had[r.Address] = r.After
			for _, part := range r.After {
				was[partText(r.Address, part)] = true
			}
		}
		seen := map[any]bool{}
		for n, value := range valuesOf(t, text) {
			for m, change := range changesIn(value) {
				// One resource of each type is enough for a golden.
				var context map[string]any
				if seen[change["ResourceType"]] {
					continue
				}
				seen[change["ResourceType"]] = true
				if text, _ := change["AfterContext"].(string); json.Unmarshal([]byte(text), &context) != nil {
					continue
				}
				for name := range object(context["Properties"]) {
					values := valuesOf(t, text)
					without := changesIn(values[n])[m]
					left := maps.Clone(object(context["Properties"]))
					delete(left, name)
					after, err := json.Marshal(map[string]any{"Properties": left})
					if err != nil {
						t.Fatal(err)
					}
					without["AfterContext"] = string(after)
					template := object(object(values[n+1]["TemplateBody"])["Resources"])
					delete(object(object(template[change["LogicalResourceId"].(string)])["Properties"]), name)
					tried.Add(1)
					for _, r := range estimateOf(t, f, fileOf(values), &usage.File{}).Resources {
						for _, part := range r.After {
							if was[partText(r.Address, part)] || !strings.HasSuffix(r.Address, "/"+change["LogicalResourceId"].(string)) {
								continue
							}
							moved.Add(1)
							if part.Quality != mapping.DefaultedAttribute {
								t.Errorf("without %s of %s, %s is %s: %v", name, change["ResourceType"], partText(r.Address, part), part.Quality, part.Reasons)
							}
						}
						if !strings.HasSuffix(r.Address, "/"+change["LogicalResourceId"].(string)) || r.Unsupported != "" || name == "TaskDefinition" {
							// No task runs without its definition.
							continue
						}
						for _, part := range had[r.Address] {
							same := func(other Priced) bool { return other.Component == part.Component }
							left := func(left LeftOut) bool {
								return left.Component == part.Component || slices.Contains(left.Parts, part.Component)
							}
							if slices.ContainsFunc(r.After, same) || slices.ContainsFunc(r.LeftOut, left) {
								continue
							}
							lost.Add(1)
							if len(r.After) == 0 || r.After[0].Quality != mapping.DefaultedAttribute {
								t.Errorf("without %s of %s, %s is gone, and nothing says so: %+v", name, change["ResourceType"], partText(r.Address, part), r.After)
							}
						}
					}
				}
			}
		}
	})
	if raceSlowdown == 1 && (tried.Load() < 1000 || moved.Load() < 100 || lost.Load() < 70) {
		t.Errorf("%d properties were taken out, %d parts moved and %d were lost", tried.Load(), moved.Load(), lost.Load())
	}
}

// TestWhatTheChangeTakesOutIsNamed prices a volume that loses its IOPS in each
// form, and says in the form's own words that the month after rests on a
// default. Azure states what it does, and Terraform's providers keep the value.
func TestWhatTheChangeTakesOutIsNamed(t *testing.T) {
	f := newFixture(t)
	const set = `{"ChangeSetId": "arn:aws:cloudformation:eu-central-1:111122223333:changeSet/x/1", "ChangeSetName": "x", "StackId": "arn:aws:cloudformation:eu-central-1:111122223333:stack/web/1",
		"StackName": "web", "Status": "CREATE_COMPLETE", "CreationTime": "2026-12-01T00:00:00+00:00", "Changes": [{"Type": "Resource", "ResourceChange": {"Action": "Modify", "LogicalResourceId": "Data", "PhysicalResourceId": "vol-1", "ResourceType": "AWS::EC2::Volume", "Replacement": "False",
		"BeforeContext": "{\"Properties\":{\"VolumeType\":\"gp3\",\"Size\":100,\"Iops\":6000}}", "AfterContext": "{\"Properties\":{\"VolumeType\":\"gp3\",\"Size\":100}}"}}]}
		{"TemplateBody": {"Resources": {"Data": {"Type": "AWS::EC2::Volume", "Properties": {"VolumeType": "gp3", "Size": 100}}}}}`
	preview := func(token, before, after string) string {
		return fmt.Sprintf(`{"config": {"aws:region": "eu-central-1", "aws-native:region": "eu-central-1", "azure-native:location": "germanywestcentral"}, "steps": [{"op": "update", "urn": "urn:pulumi:dev::shop::%s::data",
			"oldState": {"custom": true, "type": "%[1]s", "id": "vol-1", "inputs": %[2]s, "outputs": %[2]s}, "newState": {"custom": true, "type": "%[1]s", "inputs": %[3]s}}], "changeSummary": {"update": 1}}`, token, before, after)
	}
	for name, c := range map[string]struct {
		text, after string
		quality     mapping.Quality
		reasons     []string
	}{
		"a change set": {set, "8", mapping.DefaultedAttribute, []string{"the change takes out Properties.Iops, so a default stands in for it"}},
		"aws-native": {preview("aws-native:ec2:Volume", `{"volumeType": "gp3", "size": 100, "iops": 6000}`, `{"volumeType": "gp3", "size": 100}`),
			"8", mapping.DefaultedAttribute, []string{"the change takes out iops, so a default stands in for it"}},
		"aws": {preview("aws:ebs/volume:Volume", `{"type": "gp3", "size": 100, "iops": 6000}`, `{"type": "gp3", "size": 100}`),
			"23", mapping.Complete, nil},
	} {
		result := estimateOf(t, f, []byte(c.text), &usage.File{})
		if before, after := result.Totals(); before.String() != "23" || after.String() != c.after {
			t.Errorf("%s: %s a month before and %s after, want 23 and %s", name, before, after, c.after)
		}
		if part := result.Resources[0].After[0]; part.Quality != c.quality || !slices.Equal(part.Reasons, c.reasons) {
			t.Errorf("%s: %s, %q, want %s, %q", name, part.Quality, part.Reasons, c.quality, c.reasons)
		}
	}
}

// partText is a priced part of the resource at address, as text.
func partText(address string, part Priced) string {
	return fmt.Sprintf("%s %s: %s x %s = %s of %s", address, part.Component, part.Quantity, part.UnitPrice, part.Cost, part.SkuPriceID)
}

// TestAHealthCheckIsReadByTheNameAWSGives prices a health check that a change
// set takes away. The name in it says that it was of a load balancer, or of
// something else on AWS, which no resource of the stack tells.
func TestAHealthCheckIsReadByTheNameAWSGives(t *testing.T) {
	f := newFixture(t)
	for name, want := range map[string]string{
		"web-1234567890.eu-central-1.elb.amazonaws.com":           "",
		"dualstack.web-1234567890.eu-central-1.elb.amazonaws.com": "",
		"web-1234567890abcdef.elb.eu-central-1.amazonaws.com":     "",
		"Web-1234567890.cn-north-1.elb.amazonaws.com.cn.":         "",
		"ec2-192-0-2-1.eu-central-1.compute.amazonaws.com":        "health check",
		"d111111abcdef8.cloudfront.net":                           "health check",
		// Nothing tells whose name these are: they may be of a load balancer.
		"elb.amazonaws.com.example.com": "not told",
		"www.example.com":               "not told",
	} {
		result := estimateOf(t, f, fmt.Appendf(nil, `{"ChangeSetId": "arn:aws:cloudformation:eu-central-1:111122223333:changeSet/x/1", "ChangeSetName": "x", "StackId": "arn:aws:cloudformation:eu-central-1:111122223333:stack/web/1",
			"StackName": "web", "Status": "CREATE_COMPLETE", "CreationTime": "2026-12-01T00:00:00+00:00", "Changes": [{"Type": "Resource", "ResourceChange": {"Action": "Remove", "LogicalResourceId": "Check", "PhysicalResourceId": "hc-1", "ResourceType": "AWS::Route53::HealthCheck",
			"BeforeContext": "{\"Properties\":{\"HealthCheckConfig\":{\"Type\":\"HTTP\",\"FullyQualifiedDomainName\":\"%s\"}}}"}}]}
			{"TemplateBody": {"Resources": {}}}
			`, name), &usage.File{})
		var parts []string
		for _, r := range result.Resources {
			for _, part := range r.Before {
				parts = append(parts, part.Component)
			}
			if len(r.unpricedBefore) > 0 {
				parts = append(parts, "not told")
			}
		}
		if got := strings.Join(parts, ", "); got != want {
			t.Errorf("a check of %s is priced as %q, want %q\n%s", name, got, want, summary(result))
		}
	}
}

// TestAChangeSetReadsWhatStoodByItsARN takes away a flow log and the log group
// it wrote to, whose class sets the price. Its ARN has slashes in the name and
// ends in a part for the streams, and a stack of another Region has a log group
// of the same name.
func TestAChangeSetReadsWhatStoodByItsARN(t *testing.T) {
	stack := func(region, class string, more ...string) string {
		group := fmt.Sprintf(`{"Type": "Resource", "ResourceChange": {"Action": "Remove", "LogicalResourceId": "Group", "PhysicalResourceId": "/flows/app", "ResourceType": "AWS::Logs::LogGroup",
			"BeforeContext": "{\"Properties\":{\"LogGroupName\":\"/flows/app\",\"LogGroupClass\":\"%s\"}}"}}`, class)
		return fmt.Sprintf(`{"ChangeSetId": "arn:aws:cloudformation:%[1]s:111122223333:changeSet/x/%[1]s", "ChangeSetName": "x", "StackId": "arn:aws:cloudformation:%[1]s:111122223333:stack/flows/1",
			"StackName": "flows-%[1]s", "Status": "CREATE_COMPLETE", "CreationTime": "2026-12-01T00:00:00+00:00", "Changes": [%[2]s]}
			{"TemplateBody": {"Resources": {}}}
			`, region, strings.Join(append(more, group), ", "))
	}
	flow := `{"Type": "Resource", "ResourceChange": {"Action": "Remove", "LogicalResourceId": "Flow", "PhysicalResourceId": "fl-1", "ResourceType": "AWS::EC2::FlowLog",
		"BeforeContext": "{\"Properties\":{\"LogDestinationType\":\"cloud-watch-logs\",\"LogDestination\":\"arn:aws:logs:eu-central-1:111122223333:log-group:/flows/app:*\"}}"}}`
	file, err := usage.Parse([]byte("version: 1\nresources:\n  flows-eu-central-1/Flow:\n    log_gb: 1000\n"))
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	price := func(class, elsewhere string) string {
		result := estimateOf(t, f, []byte(stack("us-east-1", elsewhere)+stack("eu-central-1", class, flow)), file)
		for address, text := range sideText(result, false) {
			if strings.HasSuffix(address, "/Flow") && text != "" {
				return text
			}
		}
		t.Fatalf("the flow log has no price before the change:\n%s", summary(result))
		return ""
	}
	standard, rare := price("STANDARD", "INFREQUENT_ACCESS"), price("INFREQUENT_ACCESS", "STANDARD")
	if !strings.Contains(standard, "= 365.9 ") || !strings.Contains(rare, "= 267.5 ") {
		t.Errorf("a flow log to a log group of the standard class costs\n%s\nand to one of infrequent access\n%s", standard, rare)
	}
}

// TestAPreviewGivesAnEmptyListForNone prices the writes of a table whose
// program lists no replica as those of any table.
func TestAPreviewGivesAnEmptyListForNone(t *testing.T) {
	table := func(replicas string) string {
		return `{"steps": [{"op": "delete", "urn": "urn:pulumi:prod::shop::aws:dynamodb/table:Table::orders", "oldState": {
			"urn": "urn:pulumi:prod::shop::aws:dynamodb/table:Table::orders", "custom": true, "type": "aws:dynamodb/table:Table", "id": "orders", "provider": "urn:pulumi:prod::shop::pulumi:providers:aws::eu::1",
			"inputs": {"name": "orders", "billingMode": "PROVISIONED", "readCapacity": 10, "writeCapacity": 5` + replicas + `}, "outputs": {"name": "orders", "billingMode": "PROVISIONED", "readCapacity": 10, "writeCapacity": 5` + replicas + `}}},
			{"op": "same", "urn": "urn:pulumi:prod::shop::pulumi:providers:aws::eu", "newState": {"urn": "urn:pulumi:prod::shop::pulumi:providers:aws::eu", "custom": true, "type": "pulumi:providers:aws", "id": "1", "inputs": {"region": "eu-central-1"}}}], "changeSummary": {"delete": 1}}`
	}
	f := newFixture(t)
	none, _ := estimateOf(t, f, []byte(table("")), &usage.File{}).Totals()
	empty, _ := estimateOf(t, f, []byte(table(`, "replicas": []`)), &usage.File{}).Totals()
	if none.Sign() == 0 || none.String() != empty.String() {
		t.Errorf("a table costs %s and with an empty list of replicas %s", none, empty)
	}
}

// valuesOf decodes the JSON values of a file, one after another.
func valuesOf(t *testing.T, data []byte) []map[string]any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var values []map[string]any
	for decoder.More() {
		var value map[string]any
		if err := decoder.Decode(&value); err != nil {
			t.Fatal(err)
		}
		values = append(values, value)
	}
	return values
}

// changesIn answers the changes a change set, a preview or the result of a
// what-if lists.
func changesIn(value map[string]any) []map[string]any {
	doc := document(value)
	switch {
	case doc.ofStack():
		var out []map[string]any
		for _, change := range doc.changes() {
			if of, _ := change["ResourceChange"].(map[string]any); of != nil {
				out = append(out, of)
			}
		}
		return out
	case doc.ofPreview(), value["changes"] != nil, value["properties"] != nil:
		return doc.changes()
	}
	return nil
}

// deploying makes a change set what the deployment leaves: a value is the
// physical id of the resource its template names there.
func deploying(values []map[string]any) {
	for n, value := range values {
		if !document(value).ofStack() || n+1 == len(values) {
			continue
		}
		resources := member(values[n+1], "Resources")
		if body, isObject := values[n+1]["TemplateBody"].(map[string]any); isObject {
			resources = member(body, "Resources")
		}
		if resources == nil {
			continue
		}
		physical := map[string]string{}
		for _, change := range changesIn(value) {
			name := change["LogicalResourceId"].(string)
			if physical[name], _ = change["PhysicalResourceId"].(string); physical[name] == "" {
				physical[name] = name + "-id"
				change["PhysicalResourceId"] = physical[name]
			}
		}
		var fill func(value, template any) any
		fill = func(value, template any) any {
			switch v := value.(type) {
			case string:
				name, _ := member(template, "Ref").(string)
				if of, isList := member(template, "Fn::GetAtt").([]any); isList {
					name = fmt.Sprint(of[0])
				}
				if id := physical[name]; id != "" {
					return id
				}
				items, isList := template.([]any)
				if joined, isJoin := member(template, "Fn::Join").([]any); isJoin && strings.Contains(v, "{{changeSet:") {
					items, isList = joined[1].([]any)
				}
				if isList {
					list := make([]any, len(items))
					for n, item := range items {
						list[n] = fill(v, item)
					}
					return list
				}
			case map[string]any:
				for name := range v {
					v[name] = fill(v[name], member(template, name))
				}
			case []any:
				list, _ := template.([]any)
				for n := range v {
					if n < len(list) {
						v[n] = fill(v[n], list[n])
					}
				}
			}
			return value
		}
		for _, change := range changesIn(value) {
			name := change["LogicalResourceId"].(string)
			text, _ := change["AfterContext"].(string)
			var context map[string]any
			decoder := json.NewDecoder(strings.NewReader(text))
			decoder.UseNumber()
			if decoder.Decode(&context) == nil {
				context["Properties"] = fill(context["Properties"], member(member(resources, name), "Properties"))
				filled, _ := json.Marshal(context)
				change["AfterContext"] = string(filled)
			}
		}
	}
}

// stayFilled leaves in the state after an update what the provider filled in
// before it and the program does not state, which a preview does not write. A
// property that leaves the program stays too, but for the clouds' own
// providers, which ask the cloud to remove it.
func stayFilled(change map[string]any) {
	old, _ := change["oldState"].(map[string]any)
	made, _ := change["newState"].(map[string]any)
	filled, _ := old["outputs"].(map[string]any)
	if filled == nil || made == nil || change["op"] == "replace" {
		return
	}
	token, _ := made["type"].(string)
	native := strings.HasPrefix(token, "aws-native:") || strings.HasPrefix(token, "azure-native:")
	outputs := map[string]any{}
	for name, value := range filled {
		if member(made["inputs"], name) == nil && !(native && member(old["inputs"], name) != nil) {
			outputs[name] = value
		}
	}
	made["outputs"] = outputs
}

// swap makes a change the one that takes it back.
func swap(change map[string]any, kind, before, after string, other map[string]string) {
	if back := other[fmt.Sprint(change[kind])]; back != "" {
		change[kind] = back
	}
	was, is := change[before], change[after]
	delete(change, before)
	delete(change, after)
	if is != nil {
		change[before] = is
	}
	if was != nil {
		change[after] = was
	}
}

// fileOf writes values one after another, as valuesOf reads them.
func fileOf(values []map[string]any) []byte {
	var out []byte
	for _, value := range values {
		text, err := json.Marshal(value)
		if err != nil {
			panic(err)
		}
		out = append(append(out, text...), '\n')
	}
	return out
}

// untoldInStack are the resources that a change set which removes them does not
// tell, each with the reason.
var untoldInStack = map[string]string{
	"spot-typical: golden-eu-central-1/instanceXfromtemplate":  "its template asks for the Spot market, and which version was the default is not stated",
	"monitoring-typical: golden-eu-central-1/instanceXcounted": "a group whose template asks for monitoring counts in the same tier, and which version was the default is not stated",
	"monitoring-typical: golden-eu-central-1/instanceXwatched": "a group whose template asks for monitoring counts in the same tier, and which version was the default is not stated",
}

// TestAChangeOfAnyFormAndItsReverseSwapTheirSides does the same with the change
// sets, the previews and the what-if results.
func TestAChangeOfAnyFormAndItsReverseSwapTheirSides(t *testing.T) {
	f := newFixture(t)
	stacks, stated := stackWriter{types: stackTypes(t), properties: stackProperties(t)}, previewWriter{types: pulumiTypes(t)}
	eachGolden(t, func(t *testing.T, dir string) {
		data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
		if err != nil {
			t.Fatal(err)
		}
		hold := func(form string, data []byte, file *usage.File) {
			values := valuesOf(t, data)
			deploying(values)
			for _, value := range values {
				for _, change := range changesIn(value) {
					// One that stays when the stack lets go of it does not
					// come back.
					delete(change, "PolicyAction")
					stayFilled(change)
					letGo("", change["before"])
					letGo("", change["after"])
					for _, side := range []string{"oldState", "newState"} {
						if state, _ := change[side].(map[string]any); state != nil {
							delete(state, "retainOnDelete")
							kind, _ := state["type"].(string)
							letGo(kind, state["inputs"])
							letGo(kind, state["outputs"])
						}
					}
					if state, _ := change["newState"].(map[string]any); state != nil && state["type"] == "aws:ec2/launchTemplate:LaunchTemplate" {
						// The provider numbers the version it makes.
						last, _ := strconv.Atoi(fmt.Sprint(member(member(change["oldState"], "outputs"), "latestVersion")))
						outputs := map[string]any{}
						maps.Copy(outputs, state["inputs"].(map[string]any))
						outputs["latestVersion"], outputs["defaultVersion"] = last+1, 1
						state["outputs"] = outputs
					}
				}
			}
			there := estimateOf(t, f, fileOf(values), file)
			for _, value := range values {
				for _, change := range changesIn(value) {
					switch {
					case change["op"] != nil:
						swap(change, "op", "oldState", "newState", map[string]string{"create": "delete", "delete": "create"})
					case change["changeType"] != nil:
						swap(change, "changeType", "before", "after", map[string]string{"Create": "Delete", "Delete": "Create"})
					default:
						swap(change, "Action", "BeforeContext", "AfterContext", map[string]string{"Add": "Remove", "Remove": "Add"})
					}
				}
			}
			back := estimateOf(t, f, fileOf(values), file)
			for _, side := range []*Result{there, back} {
				side.Resources = slices.DeleteFunc(side.Resources, func(r Resource) bool {
					return untoldInStack[filepath.Base(dir)+": "+r.Address] != ""
				})
			}
			withoutShield(there, back)
			alike(t, form+", before", there, back, false, true, false)
			alike(t, form+", after", there, back, true, false, false)
		}
		if !bytes.Contains(data, []byte(`"format_version"`)) {
			hold("as written", data, usageOf(t, dir))
			return
		}
		p, err := plan.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		usageText, err := os.ReadFile(filepath.Join(dir, "usage.yaml"))
		if err != nil {
			usageText = []byte("version: 1\n")
		}
		usageAs := func(renamed map[string]string) *usage.File {
			file, err := usage.Parse(usageInStacks(t, p, usageText, renamed))
			if err != nil {
				t.Fatal(err)
			}
			return file
		}
		if bytes.Contains(data, []byte(`hashicorp/aws"`)) {
			if text, renamed, _ := stacks.write(t, p, data); len(renamed) > 0 {
				hold("as a change set", text, usageAs(renamed))
			}
		}
		if text, renamed := stated.write(t, p, data); len(renamed) > 0 {
			hold("as a preview", text, usageAs(renamed))
		}
	})
}

// TestAMoveToAnotherSystemSaysThatTheImageBeforeWasAssumed prices servers that
// move from an image the plan did not read to one of Windows. The month before is
// priced as Windows too, so each resource says that the image was assumed, and
// the rows say it once. A server whose change keeps the image says nothing.
func TestAMoveToAnotherSystemSaysThatTheImageBeforeWasAssumed(t *testing.T) {
	f := newFixture(t)
	doc := readDocument(t, filepath.Join("testdata", "plans", "image-changed"))
	windows := []byte(strings.NewReplacer(`"platform":""`, `"platform":"windows"`, `"platform_details":"Linux/UNIX"`, `"platform_details":"Windows"`, `"usage_operation":"RunInstances"`, `"usage_operation":"RunInstances:0002"`).
		Replace(string(doc.with(doc.changes()))))
	if !bytes.Contains(windows, []byte(`"RunInstances:0002"`)) {
		t.Fatal("the plan's image is not one of Windows")
	}
	noted := func(data []byte) (addresses []string, rows int) {
		result := estimateOf(t, f, data, nil)
		for _, resource := range result.Resources {
			for _, left := range resource.LeftOut {
				if left.Note && left.Component == "the image before the change" {
					addresses = append(addresses, resource.Address)
				}
			}
		}
		for _, row := range result.Rows(RowOptions{}) {
			if focusfile.ReadNotes(row.ChargeDescription).AssumedImage {
				rows++
			}
		}
		return addresses, rows
	}
	if addresses, rows := noted(windows); !slices.Equal(addresses, []string{"aws_autoscaling_group.web", "aws_instance.web"}) || rows != 1 {
		t.Errorf("%v say that the image was assumed, and %d rows do", addresses, rows)
	}
	stays := remade(doc.changes(), func(inner map[string]any) map[string]any {
		inner = maps.Clone(inner)
		inner["before"] = inner["after"]
		return inner
	})
	if addresses, rows := noted(doc.with(stays)); len(addresses) != 0 || rows != 0 {
		t.Errorf("no image changes, and %v say that one was assumed, and %d rows do", addresses, rows)
	}
}

// TestAnImageThatStaysIsNotTakenToBeTheOneThePlanRead prices a group that grows
// on the image it had, which the plan did not read, beside a server that moves
// to the image it did. What the group's image holds is not known on either side,
// so nothing of it is said to go.
func TestAnImageThatStaysIsNotTakenToBeTheOneThePlanRead(t *testing.T) {
	doc := readDocument(t, filepath.Join("testdata", "plans", "image-changed"))
	stays := doc.with(remade(doc.changes(), func(inner map[string]any) map[string]any {
		before, _ := inner["before"].(map[string]any)
		if after, ok := inner["after"].(map[string]any); ok && before["image_id"] != nil {
			after = maps.Clone(after)
			after["image_id"] = before["image_id"]
			inner = maps.Clone(inner)
			inner["after"] = after
		}
		return inner
	}))
	f := newFixture(t)
	parts := func(data []byte, address string) string {
		result := estimateOf(t, f, data, nil)
		at := slices.IndexFunc(result.Resources, func(r Resource) bool { return r.Address == address })
		var named []string
		for _, side := range [][]Priced{result.Resources[at].Before, result.Resources[at].After} {
			for _, part := range side {
				named = append(named, part.Component)
			}
			named = append(named, "|")
		}
		return strings.Join(named, " ")
	}
	for _, c := range []struct {
		what    string
		data    []byte
		address string
		want    string
	}{
		{"a group that moves to the image read", doc.with(doc.changes()), "aws_autoscaling_group.web", "compute root volume | compute root volume |"},
		{"a group that stays on its own", stays, "aws_autoscaling_group.web", "compute | compute |"},
		{"a server that moves", stays, "aws_instance.web", "compute root volume | compute root volume |"},
	} {
		if got := parts(c.data, c.address); got != c.want {
			t.Errorf("%s has the parts %q, want %q", c.what, got, c.want)
		}
	}
}
