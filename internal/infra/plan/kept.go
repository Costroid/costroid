package plan

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Some of what stays is told by another resource than the one that goes, or by
// the features of its provider.

const (
	// scheduledStay is the note of a disk that a schedule takes snapshots of,
	// scheduledExpire that of one whose schedule deletes them by their age, and
	// scheduledUntold that of one whose policy the plan does not hold.
	scheduledStay   = "A schedule takes snapshots of %s, and by default they stay when the disk goes. They are billed by their size until they are deleted."
	scheduledExpire = "A schedule takes snapshots of %s, and deletes each by its age, also once the disk is gone. They are billed by their size until then, which is %s after they were made."
	scheduledUntold = "The plan does not hold the resource policy of %s. Where that is a schedule of snapshots, they stay by default when the disk goes, and are billed by their size until they are deleted."
	// backupsKept is the note of a VM of Azure whose backups its provider keeps,
	// backupsSuspended of one whose provider suspends them, and backupsUntold of
	// one whose provider the plan does not tell.
	backupsKept      = "The provider's features keep the backups when the protection of the VM goes. They go on being billed by their size until somebody deletes them."
	backupsSuspended = "The provider's features suspend the backups when the protection of the VM goes. Its restore points expire by the backup policy, but the last ones stay and are billed by their size until somebody deletes them."
	backupsUntold    = "The plan does not tell whether the provider deletes the backups with the protection of the VM, as its features are not known here. Backups that stay go on being billed."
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
			for _, feature := range [][2]string{
				{"vm_backup_stop_protection_and_retain_data_on_destroy", backupsKept},
				{"vm_backup_suspend_protection_and_retain_data_on_destroy", backupsSuspended},
			} {
				told := p.feature(was, "recovery_service", feature[0], false)
				if told != fails {
					note("backups of the vm", map[truth]string{holds: feature[1], untold: backupsUntold}[told])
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

// scheduled says what a disk of Google leaves of the snapshots that a schedule
// took of it, or of the boot disk that a VM takes with it.
func (p *Plan) scheduled(was Resource) string {
	name, disk, policies := textIn(was, "name"), "the disk", any(nil)
	switch was.Type {
	case "google_compute_disk", "google_compute_region_disk":
	case "google_compute_instance", "google_compute_instance_from_template":
		if pathIn(was.After.value, "boot_disk.0.auto_delete") == false {
			return ""
		}
		name, disk, policies = last(textIn(was, "boot_disk.0.source")), "its boot disk", pathIn(was.After.value, "boot_disk.0.initialize_params.0.resource_policies")
	default:
		return ""
	}
	// The policies of the disk, each with its region.
	var of [][2]string
	linked, _ := policies.([]any)
	for _, policy := range linked {
		if link, _ := policy.(string); link != "" {
			region := ""
			if _, after, found := strings.Cut(link, "/regions/"); found {
				region, _, _ = strings.Cut(after, "/")
			}
			of = append(of, [2]string{last(link), region})
		}
	}
	for _, r := range p.stood.Resources {
		if r.Type != "google_compute_disk_resource_policy_attachment" && r.Type != "google_compute_region_disk_resource_policy_attachment" {
			continue
		}
		// Two disks of one name can stand in two zones or projects.
		if name == "" || last(textIn(r, "disk")) != name || !samePlace(was, r, "zone", "region", "project") {
			continue
		}
		region := last(textIn(r, "region"))
		if zone := last(textIn(r, "zone")); region == "" && strings.Contains(zone, "-") {
			region = zone[:strings.LastIndex(zone, "-")]
		}
		of = append(of, [2]string{textIn(r, "name"), region})
	}
	said := ""
	for _, policy := range of {
		held := false
		for _, r := range p.stood.Resources {
			region := last(textIn(r, "region"))
			if r.Type != "google_compute_resource_policy" || textIn(r, "name") != policy[0] || !samePlace(was, r, "project") ||
				region != "" && policy[1] != "" && region != policy[1] {
				continue
			}
			held = true
			// A policy can do other things to a disk than take its snapshots.
			if len(items(r.After.value, "snapshot_schedule_policy")) == 0 {
				continue
			}
			const retention = "snapshot_schedule_policy.0.retention_policy.0."
			days, _ := pathIn(r.After.value, retention+"max_retention_days").(json.Number)
			// A policy that goes with the disk deletes nothing any more.
			goes := slices.ContainsFunc(p.Resources, func(now Resource) bool {
				return now.Address == r.Address && slices.Contains(now.Actions, "delete")
			})
			if goes || days == "" || pathIn(r.After.value, retention+"on_source_disk_delete") != "APPLY_RETENTION_POLICY" {
				return fmt.Sprintf(scheduledStay, disk)
			}
			age := days.String() + " days"
			if days == "1" {
				age = "1 day"
			}
			said = fmt.Sprintf(scheduledExpire, disk, age)
		}
		if !held && said == "" {
			said = fmt.Sprintf(scheduledUntold, disk)
		}
	}
	return said
}

// textIn is the text at a path of a resource, empty where there is none.
func textIn(of Resource, path string) string {
	text, _ := pathIn(of.After.value, path).(string)
	return text
}

// samePlace says no attribute of a place that both state sets the two apart.
func samePlace(a, b Resource, places ...string) bool {
	return !slices.ContainsFunc(places, func(place string) bool {
		one, other := last(textIn(a, place)), last(textIn(b, place))
		return one != "" && other != "" && one != other
	})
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
