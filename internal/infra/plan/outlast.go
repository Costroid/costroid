package plan

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/infra/pulumi"
)

// A server is made with volumes, and each is told whether it goes with it. One
// that does not is billed on its own once its server is removed or replaced,
// and no change of the plan names it. It is read here as a resource that stays.

// lasting is a block of a server whose volumes can stay without it.
type lasting struct {
	// block holds the volumes, as is the type of one on its own, and noun is
	// what its cloud calls it.
	block, as, noun string
	// fate says what becomes of the volume of an item once its server goes.
	fate func(p *Plan, server Resource, item map[string]any) fate
	// device and id are the attributes that name the volume.
	device, id string
	// of are the attributes of the volume by the paths in the block, and beside
	// those it has of its server.
	of     map[string]string
	beside []string
	// kind is the path of the type of the disk. One without it has no price: it
	// is a disk of its own, or a file in a storage account.
	kind string
	// leaves is the item that stays in the block for the volume, nil for none. A
	// block that a server always has would read as one that the plan does not
	// tell, and the image in it can carry a licence.
	leaves func(item map[string]any) map[string]any
	// why is the note of a volume that stays.
	why string
}

// fate is what becomes of a volume when its server goes.
type fate int

const (
	goes fate = iota
	stays
	// unsure is of one whose fate the plan does not tell.
	unsure
)

// unless answers the fate that a server's own flag gives: its volumes stay
// unless the flag is true.
func unless(flag string) func(*Plan, Resource, map[string]any) fate {
	return func(_ *Plan, server Resource, _ map[string]any) fate {
		if descend(server.After.value, step{key: flag}) == true {
			return goes
		}
		return stays
	}
}

// told answers the fate that the block's own flag gives: its volume goes unless
// the flag is false.
func told(flag string) func(*Plan, Resource, map[string]any) fate {
	return func(_ *Plan, _ Resource, item map[string]any) fate {
		if item[flag] == false {
			return stays
		}
		return goes
	}
}

const (
	// outlasts is the note of a volume that is told to stay.
	outlasts = "It is set to stay when its server goes, so it goes on costing the same."
	// azureOutlasts is the one of a disk of azurerm_virtual_machine, which keeps
	// its disks where nothing is said.
	azureOutlasts = "Terraform deletes the disks of an azurerm_virtual_machine only where delete_os_disk_on_termination and delete_data_disks_on_termination say so, so it goes on costing the same."
	// osDiskOutlasts is the one of the OS disk of the newer types, and
	// bodyOutlasts of a VM that is written as the body of a call to Azure.
	osDiskOutlasts = "The provider's features set delete_os_disk_on_deletion to false, so the disk stays when its VM goes. It goes on costing the same."
	bodyOutlasts   = "Azure deletes an OS disk with its VM only where deleteOption is Delete, so it goes on costing the same."
	// osDiskUntold is the note of a VM whose OS disk may stay.
	osDiskUntold = "The plan does not tell whether the provider deletes the OS disk with the VM, as its delete_os_disk_on_deletion is not known here. A disk that stays goes on being billed."
)

var volumesOfServers = []lasting{
	{
		block: "root_block_device", as: "aws_ebs_volume", noun: "volume", fate: told("delete_on_termination"), device: "device_name", id: "volume_id",
		of: volumeAttributes, beside: []string{"availability_zone", "region"}, why: outlasts,
		leaves: func(map[string]any) map[string]any { return map[string]any{"volume_size": json.Number("0")} },
	},
	{
		block: ebsVolumes, as: "aws_ebs_volume", noun: "volume", fate: told("delete_on_termination"), device: "device_name", id: "volume_id",
		of: volumeAttributes, beside: []string{"availability_zone", "region"}, why: outlasts,
	},
}

// volumeAttributes are those of a volume by the ones of a server's block, and
// azureDisk and googleDisk those of the disks of the other clouds.
var (
	volumeAttributes = map[string]string{"volume_id": "id", "volume_type": "type", "volume_size": "size", "iops": "iops", "throughput": "throughput"}
	azureDisk        = map[string]string{"managed_disk_id": "id", "managed_disk_type": "storage_account_type", "disk_size_gb": "disk_size_gb"}
	googleDisk       = map[string]string{
		"source": "self_link", "initialize_params.0.type": "type", "initialize_params.0.size": "size", "initialize_params.0.storage_pool": "storage_pool",
		"initialize_params.0.provisioned_iops": "provisioned_iops", "initialize_params.0.provisioned_throughput": "provisioned_throughput",
	}
)

// osDisk is the OS disk of the newer types of azurerm.
var osDisk = []lasting{{
	block: "os_disk", as: "azurerm_managed_disk", noun: "disk", fate: (*Plan).osDiskFate, device: "name", id: "id",
	of:     map[string]string{"id": "id", "storage_account_type": "storage_account_type", "disk_size_gb": "disk_size_gb"},
	kind:   "storage_account_type",
	beside: []string{"location"}, leaves: without("storage_account_type"), why: osDiskOutlasts,
}}

// bootDisk is the one of Google's VMs. A size of -1 stands for a disk that
// stays, as 0 is one that the image sizes.
var bootDisk = []lasting{{
	block: "boot_disk", as: "google_compute_disk", noun: "disk", fate: told("auto_delete"), device: "source", id: "source",
	of: googleDisk, kind: "initialize_params.0.type", beside: []string{"zone", "project"}, why: outlasts,
	leaves: func(item map[string]any) map[string]any {
		return map[string]any{"initialize_params": []any{map[string]any{"image": pathIn(item, "initialize_params.0.image"), "size": json.Number("-1")}}}
	},
}}

// outlasting are the blocks by the type of the server.
var outlasting = map[string][]lasting{
	"aws_instance":              volumesOfServers,
	"aws_spot_instance_request": volumesOfServers,
	"azurerm_virtual_machine": {
		{
			block: "storage_os_disk", as: "azurerm_managed_disk", noun: "disk", fate: unless("delete_os_disk_on_termination"), device: "name", id: "managed_disk_id",
			of: azureDisk, kind: "managed_disk_type", beside: []string{"location"}, leaves: without("managed_disk_type"), why: azureOutlasts,
		},
		{
			block: "storage_data_disk", as: "azurerm_managed_disk", noun: "disk", fate: unless("delete_data_disks_on_termination"), device: "name", id: "managed_disk_id",
			of: azureDisk, kind: "managed_disk_type", beside: []string{"location"}, why: azureOutlasts,
		},
	},
	"azurerm_linux_virtual_machine":   osDisk,
	"azurerm_windows_virtual_machine": osDisk,
	"google_compute_instance":         bootDisk,
	// The state of a VM made from a template holds the disk that it got.
	"google_compute_instance_from_template": bootDisk,
}

// without is an item whose type of disk is taken away.
func without(kind string) func(map[string]any) map[string]any {
	return func(item map[string]any) map[string]any {
		item = maps.Clone(item)
		item[kind] = ""
		return item
	}
}

// pathIn is the value at a path of names and places, as
// initialize_params.0.size, or true where the marks on it say so of all of it.
func pathIn(value any, path string) any {
	for part := range strings.SplitSeq(path, ".") {
		at := step{key: part}
		if n, err := strconv.Atoi(part); err == nil {
			at = step{index: n}
		}
		if value == true {
			return true
		}
		value = descend(value, at)
	}
	return value
}

// osDiskFate says what becomes of the OS disk of a VM of azurerm. Its provider
// deletes the disk unless its features say otherwise. Azure keeps the disk of a
// VM that is deleted by any other means, unless the VM's body has it deleted. A
// disk of the VM's own host goes with it.
func (p *Plan) osDiskFate(server Resource, item map[string]any) fate {
	if holdsValue(item["diff_disk_settings"]) {
		return goes
	}
	if server.Azure != nil {
		switch option, _ := server.Azure.body.property("properties.storageProfile.osDisk.deleteOption"); {
		case option.State == Unknown:
			return unsure
		case strings.EqualFold(fmt.Sprint(option.Raw), "Delete"):
			return goes
		}
		return stays
	}
	return map[truth]fate{holds: goes, fails: stays, untold: unsure}[p.feature(server, "virtual_machine", "delete_os_disk_on_deletion", true)]
}

// feature is a setting of a block of the features of the provider that a
// resource of azurerm goes by, and preset is what the provider does where they
// do not set it.
func (p *Plan) feature(r Resource, block, name string, preset bool) truth {
	if p.Preview != nil {
		value := descend(descend(r.features, step{key: pulumi.Name(block, false)}), step{key: pulumi.Name(name, false)})
		if text := fmt.Sprint(value); text == "true" || text == "false" {
			return truthOf(text == "true")
		}
		return truthOf(preset)
	}
	// The blocks of the provider that the resource may use, which are all of them
	// where its own block is gone. A plan also lists a provider that a module
	// only asks for, with no features.
	var may []provider
	if config := p.providers[p.configured[r.configAddress]]; len(config.features) > 0 {
		may = append(may, config)
	} else {
		for _, config := range p.providers {
			if len(config.features) > 0 && source(config.fullName) == r.Provider {
				may = append(may, config)
			}
		}
	}
	if len(may) == 0 {
		return truthOf(preset)
	}
	first := p.featureOf(may[0], block, name, preset)
	for _, config := range may[1:] {
		if p.featureOf(config, block, name, preset) != first {
			return untold
		}
	}
	return first
}

// featureOf is the setting that one block of the provider gives.
func (p *Plan) featureOf(config provider, block, name string, preset bool) truth {
	var features []map[string]json.RawMessage
	if json.Unmarshal(config.features, &features) != nil {
		return untold
	}
	if len(features) == 0 || features[0][block] == nil {
		return truthOf(preset)
	}
	var inner []map[string]*expression
	if json.Unmarshal(features[0][block], &inner) != nil {
		return untold
	}
	if len(inner) == 0 || inner[0][name] == nil {
		return truthOf(preset)
	}
	by := inner[0][name]
	value := by.ConstantValue
	if len(by.References) == 1 {
		if name, isVariable := strings.CutPrefix(by.References[0], "var."); isVariable {
			value = p.variables[name]
		}
	}
	switch value {
	case true, "true":
		return holds
	case false, "false":
		return fails
	}
	return untold
}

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
		if !stood {
			continue
		}
		was := p.stood.Resources[n]
		notes := p.groupLeaves(r, was)
		var blocks []lasting
		if slices.Contains(r.Actions, "delete") {
			blocks = outlasting[was.Type]
		}
		values, _ := was.After.value.(map[string]any)
		for _, l := range blocks {
			items, _ := values[l.block].([]any)
			marks, _ := descend(was.After.sensitive, step{key: l.block}).([]any)
			for i := 0; i < len(items); i++ {
				item, _ := items[i].(map[string]any)
				fate := l.fate(p, was, item)
				if fate == goes || p.hasVolume(item[l.id]) || l.kind != "" && cmp.Or(pathIn(item, l.kind), any("")) == "" {
					continue
				}
				if fate == unsure {
					notes = append(notes, Part{Name: "OS disk", Reason: osDiskUntold})
					continue
				}
				p.stays(was, l, item, descend(was.After.sensitive, step{key: l.block}), i)
				of[at] = append(of[at], p.Resources[len(p.Resources)-1])
				if items = slices.Clone(items); l.leaves != nil {
					items[i] = l.leaves(item)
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
		if len(notes) > 0 {
			r.Notes = append(slices.Clip(r.Notes), notes...)
			p.Resources[at] = r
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
		if value == "" || !holdsValue(value) {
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
	for path, as := range l.of {
		give(as, pathIn(item, path), pathIn(mark, path) == true)
	}
	name := fmt.Sprintf("%d", at+1)
	for _, by := range []string{l.device, l.id} {
		if text, _ := item[by].(string); text != "" && (mark == nil || mark != true && descend(mark, step{key: by}) != true) {
			// A disk that is named by its address goes by its own name.
			if _, last, of := strings.Cut(text, "/disks/"); of {
				text = last
			}
			name = text
			break
		}
	}
	region, err := p.stood.Region(was)
	if err != nil {
		region = ""
	}
	why := l.why
	if was.Azure != nil {
		why = bodyOutlasts
	}
	address := strings.TrimSuffix(was.Address, keptSuffix)
	side := Object{value: values, sensitive: sensitive, gaps: was.After.gaps}
	kept := Resource{
		Address: address + " " + l.noun + " " + name + keptSuffix, Type: l.as, Provider: was.Provider, Actions: []string{"no-op"},
		Before: side, After: side, region: cmp.Or(was.region, region), configAddress: fmt.Sprintf("%s.kept%d", l.as, len(p.Resources)),
	}
	kept.steps = []addressStep{{name: kept.configAddress}}
	for _, in := range []*Plan{p.stood, p} {
		one := kept
		if in == p {
			one.Notes = []Part{{Name: "what stays", Reason: why}}
			p.was[p.number+1] = len(p.stood.Resources) - 1
		} else {
			one.After.gaps, one.Before.gaps = p.stood.redactedGaps(), p.stood.redactedGaps()
		}
		in.add(one)
		in.links[in.number] = &linked{whole: true, references: map[string][]string{}, blocks: map[string][][]string{}, unproven: map[string]bool{}, set: set}
	}
}

// ownVolumes are the types of a volume of its own, or of one that is attached,
// each with the attribute that names the volume.
var ownVolumes = map[string]string{
	"aws_ebs_volume": "id", "aws_ebs_volume_copy": "id", "aws_volume_attachment": "volume_id",
	"azurerm_managed_disk": "id", "azurerm_virtual_machine_data_disk_attachment": "managed_disk_id",
	"google_compute_disk": "self_link", "google_compute_region_disk": "self_link",
}

// hasVolume says the volume of an id is one that a resource of the plan makes
// or attaches, before the change or after it. Azure writes an id in any case.
func (p *Plan) hasVolume(id any) bool {
	name, _ := id.(string)
	if name == "" {
		return false
	}
	for _, r := range p.Resources {
		by := ownVolumes[r.Type]
		if by == "" {
			continue
		}
		for _, side := range []Object{r.Before, r.After} {
			if own, _ := descend(side.value, step{key: by}).(string); strings.EqualFold(own, name) {
				return true
			}
		}
	}
	return false
}
