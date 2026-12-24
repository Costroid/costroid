package plan

import (
	"slices"
	"strings"
)

// Some of what stays is told by another resource than the one that goes, or by
// the features of its provider.

const (
	// scheduledDisk and scheduledBoot are the notes of a disk that a schedule
	// takes snapshots of, and of a VM whose boot disk is one.
	scheduledDisk = "A schedule takes snapshots of the disk, and by default they stay when the disk goes. They are billed by their size until they are deleted."
	scheduledBoot = "A schedule takes snapshots of its boot disk, and by default they stay when the disk goes. They are billed by their size until they are deleted."
	// backupsKept is the note of a VM of Azure whose backups its provider keeps,
	// and backupsUntold of one whose provider the plan does not tell.
	backupsKept   = "The provider's features keep the backups when the protection of the VM goes. They go on being billed by their size until somebody deletes them."
	backupsUntold = "The plan does not tell whether the provider deletes the backups with the protection of the VM, as its features are not known here. Backups that stay go on being billed."
	// bodyDisks is the note of a VM of Azure whose body makes data disks.
	bodyDisks = "Azure deletes a data disk with its VM where deleteOption is Delete, and the body does not say so of each disk that it makes. A disk that stays goes on being billed, and is not priced here."
)

// nameKept notes on each resource that goes what another one of the plan, its
// provider or its body tells to stay, and no plan sizes.
func (p *Plan) nameKept() {
	if p.stood == nil {
		return
	}
	for n, r := range p.Resources {
		if !slices.Contains(r.Actions, "delete") || r.CloudFormation != nil {
			continue
		}
		_, was := p.Stood(r)
		note := func(name, reason string) {
			if reason != "" {
				r.Notes = append(slices.Clip(r.Notes), Part{Name: name, Reason: reason})
			}
		}
		note("scheduled snapshots", p.scheduled(was))
		if was.Type == "azurerm_backup_protected_vm" {
			for _, feature := range []string{"vm_backup_stop_protection_and_retain_data_on_destroy", "vm_backup_suspend_protection_and_retain_data_on_destroy"} {
				told := p.feature(was, "recovery_service", feature, false)
				if told != fails {
					note("backups of the vm", map[truth]string{holds: backupsKept, untold: backupsUntold}[told])
					break
				}
			}
		}
		if was.Azure != nil && strings.HasSuffix(was.Type, "_virtual_machine") && was.Azure.keepsDataDisks() {
			note("data disks that stay", bodyDisks)
		}
		p.Resources[n] = r
	}
}

// scheduled says a schedule takes snapshots of a disk of Google, or of the boot
// disk that a VM takes with it.
func (p *Plan) scheduled(was Resource) string {
	text := func(of Resource, path string) string {
		value, _ := pathIn(of.After.value, path).(string)
		return value
	}
	name, note, policies := text(was, "name"), scheduledDisk, any(nil)
	switch was.Type {
	case "google_compute_disk", "google_compute_region_disk":
	case "google_compute_instance", "google_compute_instance_from_template":
		if pathIn(was.After.value, "boot_disk.0.auto_delete") == false {
			return ""
		}
		name, note, policies = last(text(was, "boot_disk.0.source")), scheduledBoot, pathIn(was.After.value, "boot_disk.0.initialize_params.0.resource_policies")
	default:
		return ""
	}
	named, _ := policies.([]any)
	for _, r := range p.stood.Resources {
		switch r.Type {
		case "google_compute_disk_resource_policy_attachment", "google_compute_region_disk_resource_policy_attachment":
			// Two disks of one name can stand in two zones or projects.
			same := name != "" && last(text(r, "disk")) == name
			for _, place := range []string{"zone", "region", "project"} {
				own, its := last(text(was, place)), last(text(r, place))
				same = same && (own == "" || its == "" || own == its)
			}
			if same {
				return note
			}
		case "google_compute_resource_policy":
			// A policy can do other things to a disk than take its snapshots.
			if len(items(r.After.value, "snapshot_schedule_policy")) > 0 && slices.ContainsFunc(named, func(policy any) bool {
				link, _ := policy.(string)
				return link != "" && last(link) == text(r, "name")
			}) {
				return note
			}
		}
	}
	return ""
}

// last is the name at the end of a link of Google.
func last(link string) string { return link[strings.LastIndex(link, "/")+1:] }

// keepsDataDisks says a body makes a data disk that Azure is not told to delete
// with the VM. One with an id is a disk of its own.
func (a *Azure) keepsDataDisks() bool {
	disks, _ := a.body.property("properties.storageProfile.dataDisks")
	made, _ := disks.Raw.([]any)
	return slices.ContainsFunc(made, func(disk any) bool {
		option, _ := member(disk, "deleteOption").(string)
		return member(member(disk, "managedDisk"), "id") == nil && !strings.EqualFold(option, "Delete")
	})
}
