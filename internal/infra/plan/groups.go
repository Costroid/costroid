package plan

import (
	"encoding/json"
	"math/big"
	"reflect"
	"slices"
)

// group is a type whose servers are made from a template and go when the group
// does, grows smaller or takes another template. The volumes that the template
// keeps then stay, each on its own. No plan lists them, so they are named and
// have no figure.
type group struct {
	// from are the attributes that name a template, each with its type, and
	// sizes those that say how many servers there are.
	from  [][2]string
	sizes []string
}

var launchTemplates = [][2]string{
	{"launch_template[].id", "aws_launch_template"}, {"launch_template[].name", "aws_launch_template"},
}

var groups = map[string]group{
	"aws_autoscaling_group": {
		from: append([][2]string{
			{"mixed_instances_policy[].launch_template[].launch_template_specification[].launch_template_id", "aws_launch_template"},
			{"mixed_instances_policy[].launch_template[].launch_template_specification[].launch_template_name", "aws_launch_template"},
			{"launch_configuration", "aws_launch_configuration"},
		}, launchTemplates...),
		sizes: []string{"desired_capacity", "min_size", "max_size"},
	},
	"aws_eks_node_group":                    {from: launchTemplates, sizes: []string{"scaling_config"}},
	"google_compute_instance_group_manager": {from: [][2]string{{"version[].instance_template", "google_compute_instance_template"}}, sizes: []string{"target_size"}},
	"google_compute_region_instance_group_manager": {
		from:  [][2]string{{"version[].instance_template", "google_compute_instance_template"}, {"version[].instance_template", "google_compute_region_instance_template"}},
		sizes: []string{"target_size"},
	},
}

// The notes of a group whose servers may leave something: the volumes of its
// template, and the disks and the addresses that it holds for its servers.
const (
	groupVolumes   = "The template sets volumes to stay when their instance goes. Those of the instances that this change ends may go on being billed, and the plan does not list them."
	groupDisks     = "The group keeps the stateful disks of its instances when they go, as delete_rule is not ON_PERMANENT_INSTANCE_DELETION. They go on being billed until somebody deletes them, and the plan does not list them."
	groupAddresses = "The group keeps the static external addresses of its instances when they go, as delete_rule is not ON_PERMANENT_INSTANCE_DELETION. They go on being billed until somebody releases them, and the plan does not list them."
)

// groupLeaves are the notes of a group on what the servers that the change ends
// may leave behind.
func (p *Plan) groupLeaves(now, was Resource) []Part {
	g, isGroup := groups[was.Type]
	updates := slices.Contains(now.Actions, "update")
	if gone := slices.Contains(now.Actions, "delete"); !isGroup || !gone && !updates || isEmpty(was.After) {
		return nil
	}
	var notes []Part
	keeps := func(block string) bool {
		return slices.ContainsFunc(items(was.After.value, block), func(item map[string]any) bool {
			return item["delete_rule"] != "ON_PERMANENT_INSTANCE_DELETION"
		})
	}
	// A server that is made again under its name keeps its disks and addresses.
	forGood := !updates || g.shrinks(was.After, now.After)
	if forGood && keeps("stateful_disk") {
		notes = append(notes, Part{Name: "stateful disks", Reason: groupDisks})
	}
	if forGood && keeps("stateful_external_ip") {
		notes = append(notes, Part{Name: "addresses that stay", Reason: groupAddresses})
	}
	if updates && !g.ends(was.After, now.After) {
		return notes
	}
	for _, from := range g.from {
		in, template, _, found := p.stood.referenced(was, from[0], from[1], false)
		if found && in != nil && keepsVolumes(template.After.value) {
			return append(notes, Part{Name: "volumes that stay", Reason: groupVolumes})
		}
	}
	return notes
}

// isEmpty says a group of Google has no server, on standby or running.
func isEmpty(was Object) bool {
	size, _ := descend(was.value, step{key: "target_size"}).(json.Number)
	if size != "0" {
		return false
	}
	return !slices.ContainsFunc([]string{"target_stopped_size", "target_suspended_size"}, func(standby string) bool {
		size, _ := descend(was.value, step{key: standby}).(json.Number)
		return size != "" && size != "0"
	})
}

// shrinks says there are to be fewer servers.
func (g group) shrinks(was, is Object) bool {
	for _, size := range g.sizes {
		a, b := descend(was.value, step{key: size}), descend(is.value, step{key: size})
		if size == "scaling_config" {
			a, b = pathIn(a, "0.desired_size"), pathIn(b, "0.desired_size")
		}
		if before, isNumber := a.(json.Number); isNumber {
			after, _ := b.(json.Number)
			x, stated := new(big.Rat).SetString(before.String())
			y, known := new(big.Rat).SetString(after.String())
			if stated && known && y.Cmp(x) < 0 {
				return true
			}
		}
	}
	return false
}

// ends says an update ends servers: there are to be fewer, or they are made
// from another template.
func (g group) ends(was, is Object) bool {
	if g.shrinks(was, is) {
		return true
	}
	for _, block := range []string{"launch_template", "mixed_instances_policy", "launch_configuration", "version"} {
		at := step{key: block}
		if holdsLater(descend(is.unknown, at)) || !reflect.DeepEqual(descend(was.value, at), descend(is.value, at)) {
			return true
		}
	}
	return false
}

// holdsLater says a mark of what only the apply tells is on a value or in it.
func holdsLater(marks any) bool {
	switch v := marks.(type) {
	case bool:
		return v
	case []any:
		return slices.ContainsFunc(v, holdsLater)
	case map[string]any:
		for _, inner := range v {
			if holdsLater(inner) {
				return true
			}
		}
	}
	return false
}

// keepsVolumes says a template has a volume or a disk that stays. A launch
// template writes the flag as a text.
func keepsVolumes(template any) bool {
	stays := func(item map[string]any, flag string) bool { return item[flag] == false || item[flag] == "false" }
	for _, block := range []string{"root_block_device", ebsVolumes} {
		if slices.ContainsFunc(items(template, block), func(item map[string]any) bool { return stays(item, "delete_on_termination") }) {
			return true
		}
	}
	for _, mapped := range items(template, "block_device_mappings") {
		if slices.ContainsFunc(items(mapped, "ebs"), func(item map[string]any) bool { return stays(item, "delete_on_termination") }) {
			return true
		}
	}
	return slices.ContainsFunc(items(template, "disk"), func(item map[string]any) bool { return stays(item, "auto_delete") })
}

// items are the blocks of a name in a value.
func items(value any, block string) []map[string]any {
	list, _ := descend(value, step{key: block}).([]any)
	var out []map[string]any
	for _, item := range list {
		if of, _ := item.(map[string]any); of != nil {
			out = append(out, of)
		}
	}
	return out
}
