package plan

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// A server is made with volumes, and each is told whether it goes with it. One
// that does not is billed on its own once its server is removed or replaced,
// and no change of the plan names it. It is read here as a resource that stays.

// lasting is a block of a server whose volumes can stay without it.
type lasting struct {
	// block holds the volumes, and as is the type of one on its own.
	block, as string
	// goes is the attribute of the block that is false of a volume that stays.
	goes string
	// device and id are the attributes that name the volume.
	device, id string
	// of are the attributes of the volume by those of the block, and beside
	// those it has of its server.
	of     map[string]string
	beside []string
	// leaves is the item that stays in the block for the volume, nil for none. A
	// block that a server always has would read as one that the plan does not
	// tell.
	leaves map[string]any
}

// volumeAttributes are those of a volume by the ones of a server's block.
var volumeAttributes = map[string]string{"volume_id": "id", "volume_type": "type", "volume_size": "size", "iops": "iops", "throughput": "throughput"}

var volumesOfServers = []lasting{
	{
		block: "root_block_device", as: "aws_ebs_volume", goes: "delete_on_termination", device: "device_name", id: "volume_id",
		of: volumeAttributes, beside: []string{"availability_zone", "region"}, leaves: map[string]any{"volume_size": json.Number("0")},
	},
	{
		block: ebsVolumes, as: "aws_ebs_volume", goes: "delete_on_termination", device: "device_name", id: "volume_id",
		of: volumeAttributes, beside: []string{"availability_zone", "region"},
	},
}

// outlasting are the blocks by the type of the server.
var outlasting = map[string][]lasting{
	"aws_instance":              volumesOfServers,
	"aws_spot_instance_request": volumesOfServers,
}

// outlasts is the note of a volume that stays without its server.
const outlasts = "It is set to stay when its server goes, so it goes on costing the same."

// outlast gives each volume that stays without its server a resource of its
// own, before the change and after it, and takes it out of what the server was.
func (p *Plan) outlast() {
	if p.stood == nil {
		return
	}
	servers := len(p.Resources)
	// of are the volumes that stay, by the place of their server.
	of := map[int][]Resource{}
	for at := range servers {
		r := p.Resources[at]
		n, stood := p.was[r.n]
		if !stood || !slices.Contains(r.Actions, "delete") {
			continue
		}
		was := p.stood.Resources[n]
		values, _ := was.After.value.(map[string]any)
		for _, l := range outlasting[was.Type] {
			items, _ := values[l.block].([]any)
			marks, _ := descend(was.After.sensitive, step{key: l.block}).([]any)
			for i := 0; i < len(items); i++ {
				item, _ := items[i].(map[string]any)
				if item[l.goes] != false || p.hasVolume(item[l.id]) {
					continue
				}
				p.stays(was, l, item, descend(was.After.sensitive, step{key: l.block}), i)
				of[at] = append(of[at], p.Resources[len(p.Resources)-1])
				if items = slices.Clone(items); l.leaves != nil {
					items[i] = l.leaves
				} else {
					items = slices.Delete(items, i, i+1)
					if i < len(marks) {
						marks = slices.Delete(slices.Clone(marks), i, i+1)
					}
					i--
				}
				was.After = was.After.having(l.block, items, marks)
			}
		}
		if len(of[at]) > 0 {
			gaps := r.Before.gaps
			was.Before, r.Before = was.After, was.After
			r.Before.gaps = gaps
			p.stood.replace(n, was)
			p.replace(at, r)
		}
	}
	if len(of) == 0 {
		return
	}
	// Each stands after its server.
	ordered := make([]Resource, 0, len(p.Resources))
	for at, r := range p.Resources[:servers] {
		ordered = append(append(ordered, r), of[at]...)
	}
	p.Resources = ordered
}

// having is a copy of the attributes with other items in a block, and their
// marks where the block's are a list.
func (o Object) having(block string, items, marks []any) Object {
	values, _ := o.value.(map[string]any)
	values = maps.Clone(values)
	values[block] = items
	o.value = values
	if sensitive, _ := o.sensitive.(map[string]any); marks != nil && sensitive != nil {
		sensitive = maps.Clone(sensitive)
		sensitive[block] = marks
		o.sensitive = sensitive
	}
	return o
}

// stays adds the volume of a block of was that stays, to the plan and to what
// stood before it.
func (p *Plan) stays(was Resource, l lasting, item map[string]any, marks any, at int) {
	of, _ := was.After.value.(map[string]any)
	values, sensitive, set := map[string]any{}, map[string]any{}, map[string]bool{}
	give := func(name string, value any, marked bool) {
		if !holdsValue(value) {
			return
		}
		values[name], set[name] = value, true
		if marked {
			sensitive[name] = true
		}
	}
	for _, name := range l.beside {
		give(name, of[name], descend(was.After.sensitive, step{key: name}) == true)
	}
	mark := marks
	if mark != true {
		mark = descend(marks, step{index: at})
	}
	for name, as := range l.of {
		give(as, item[name], mark == true || descend(mark, step{key: name}) == true)
	}
	name := fmt.Sprintf("%d", at+1)
	for _, by := range []string{l.device, l.id} {
		if text, _ := item[by].(string); text != "" && (mark == nil || mark != true && descend(mark, step{key: by}) != true) {
			name = text
			break
		}
	}
	region, err := p.stood.Region(was)
	if err != nil {
		region = ""
	}
	address := strings.TrimSuffix(was.Address, keptSuffix)
	side := Object{value: values, sensitive: sensitive, gaps: was.After.gaps}
	kept := Resource{
		Address: address + " volume " + name + keptSuffix, Type: l.as, Provider: was.Provider, Actions: []string{"no-op"},
		Before: side, After: side, region: cmp.Or(was.region, region), configAddress: fmt.Sprintf("%s.kept%d", l.as, len(p.Resources)),
	}
	kept.steps = []addressStep{{name: kept.configAddress}}
	for _, in := range []*Plan{p.stood, p} {
		one := kept
		if in == p {
			one.Notes = []Part{{Name: "what stays", Reason: outlasts}}
			p.was[p.number+1] = len(p.stood.Resources) - 1
		} else {
			one.After.gaps, one.Before.gaps = p.stood.redactedGaps(), p.stood.redactedGaps()
		}
		in.add(one)
		in.links[in.number] = &linked{whole: true, references: map[string][]string{}, blocks: map[string][][]string{}, unproven: map[string]bool{}, set: set}
	}
}

// hasVolume says the volume of an id is one that a resource of the plan makes
// or attaches, before the change or after it.
func (p *Plan) hasVolume(id any) bool {
	if text, _ := id.(string); text == "" {
		return false
	}
	for _, r := range p.Resources {
		by := map[string]string{"aws_ebs_volume": "id", "aws_ebs_volume_copy": "id", "aws_volume_attachment": "volume_id"}[r.Type]
		if by == "" {
			continue
		}
		for _, side := range []Object{r.Before, r.After} {
			if descend(side.value, step{key: by}) == id {
				return true
			}
		}
	}
	return false
}
