package estimate

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// notesOf are the names of what each resource leaves out, for the names given.
func notesOf(result *Result, names ...string) string {
	var lines []string
	for _, r := range result.Resources {
		for _, left := range r.LeftOut {
			if slices.Contains(names, left.Component) {
				lines = append(lines, r.Address+": "+left.Component)
			}
		}
	}
	return strings.Join(lines, "\n")
}

// letGo has a resource leave nothing behind when it goes, for the tests that
// take a change back: what stays is not taken back. state are its attributes, or
// its properties as Pulumi names them.
func letGo(kind string, state any) {
	of, _ := state.(map[string]any)
	if of == nil {
		return
	}
	switch kind {
	case "aws_ec2_fleet":
		of["terminate_instances"] = true
	case "aws:ec2/fleet:Fleet":
		of["terminateInstances"] = true
	case "aws_spot_fleet_request":
		of["terminate_instances_on_delete"] = "true"
	case "aws:ec2/spotFleetRequest:SpotFleetRequest":
		of["terminateInstancesOnDelete"] = "true"
	case "azurerm_virtual_machine":
		of["delete_os_disk_on_termination"], of["delete_data_disks_on_termination"] = true, true
	case "azure:compute/virtualMachine:VirtualMachine":
		of["deleteOsDiskOnTermination"], of["deleteDataDisksOnTermination"] = true, true
	}
	for _, name := range []string{"deletion_policy", "deletionPolicy"} {
		if of[name] == "ABANDON" {
			of[name] = "DELETE"
		}
	}
	for _, body := range []any{of, of["body"]} {
		for _, properties := range []any{body, member(body, "properties")} {
			if disk, _ := member(member(properties, "storageProfile"), "osDisk").(map[string]any); disk != nil {
				disk["deleteOption"] = "Delete"
			}
		}
	}
}

// withoutShield leaves out the subscription to Shield, which runs to the end of
// its year whatever its block says.
func withoutShield(results ...*Result) {
	for _, result := range results {
		result.Resources = slices.DeleteFunc(result.Resources, func(r Resource) bool { return strings.Contains(r.Address, "aws_shield_subscription") })
	}
}

// whatOutlasts are the names of the notes on what goes on being billed.
var whatOutlasts = []string{
	"OS disk", "volumes that stay", "final snapshot", "final backup", "backups that stay", "what it holds", "soft-deleted objects", "key versions",
	"soft-deleted hsm", "what its workloads made", "stateful disks", "addresses that stay", "scheduled snapshots", "snapshots of the schedule",
	"backups of the vm", "backups it holds", "data disks that stay", "home file system",
}

func outlasting(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "volumes-that-stay", name, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestADiskOutlastsItsVM prices plans that Terraform 1.17.3 wrote with azurerm
// 5.16.0 and google 8.12.0 of the main.tf and the state beside each, with no
// account.
func TestADiskOutlastsItsVM(t *testing.T) {
	f := newFixture(t)
	const (
		// The kept disks are 128 GB and, of data, 1,024 GB.
		azure = `azurerm_virtual_machine.goes: 139.57568, 0
azurerm_virtual_machine.removed: 109.15968, 0
azurerm_virtual_machine.removed disk removed-os (kept): 30.416, 30.416
azurerm_virtual_machine.removed disk removed-data0 (kept): 208.208, 208.208
azurerm_virtual_machine.replaced: 109.15968, 139.57568
azurerm_virtual_machine.replaced disk replaced-os (kept): 30.416, 30.416`
		stays = `azurerm_linux_virtual_machine.kept_new: 109.15968, 0
azurerm_linux_virtual_machine.kept_new disk kept_new-os (kept): 30.416, 30.416
azurerm_linux_virtual_machine.removed_new: 109.15968, 0
azurerm_linux_virtual_machine.removed_new disk removed_new-os (kept): 30.416, 30.416
`
		goes = `azurerm_linux_virtual_machine.kept_new: 139.57568, 0
azurerm_linux_virtual_machine.removed_new: 139.57568, 0
`
		keeps  = `"features":[{"virtual_machine":[{"delete_os_disk_on_deletion":{"constant_value":false}}]}]`
		silent = `"features":[{}]`
	)
	plan := string(outlasting(t, "azure"))
	if !strings.Contains(plan, keeps) || !strings.Contains(plan, silent) {
		t.Fatal("the plan does not hold one provider that keeps the disks and one that says nothing")
	}
	const doubt = "azurerm_linux_virtual_machine.kept_new: OS disk\nazurerm_linux_virtual_machine.removed_new: OS disk"
	asked := func(rest string) string {
		return `"features":[{"virtual_machine":[{"delete_os_disk_on_deletion":{"references":["var.deletes"]}}]}]` + rest
	}
	for _, c := range []struct{ name, plan, want, doubt string }{
		// The two providers differ, and no plan says which one a VM had whose
		// block is gone.
		{"azurerm", plan, goes + azure, doubt},
		{"every provider keeps it", strings.ReplaceAll(plan, silent, keeps), stays + azure, ""},
		{"a module asks for the provider too", strings.ReplaceAll(strings.Replace(plan, `"provider_config":{`, `"provider_config":{"module.vm:azurerm":{"name":"azurerm","full_name":"registry.terraform.io/hashicorp/azurerm","module_address":"module.vm"},`, 1), silent, keeps), stays + azure, ""},
		{"no provider keeps it", strings.ReplaceAll(plan, keeps, silent), goes + azure, ""},
		{"a variable that is not known", strings.NewReplacer(keeps, asked(""), silent, asked("")).Replace(plan), goes + azure, doubt},
		{"a variable", strings.NewReplacer(keeps, asked(""), silent, asked(""), `"resource_changes":`, `"variables":{"deletes":{"value":false}},"resource_changes":`).Replace(plan), stays + azure, ""},
		{"google", string(outlasting(t, "google")), `google_compute_address.web: 0, 12.7968
google_compute_disk.own: 30, 30
google_compute_instance.abandoned: 156.42048, 156.42048
google_compute_instance.goes: 161.42016, 0
google_compute_instance.on_own: 126.42048, 0
google_compute_instance.removed: 126.42048, 0
google_compute_instance.removed disk removed (kept): 30, 30
google_compute_instance.replaced: 126.42048, 156.42048
google_compute_instance.replaced disk replaced (kept): 30, 30`, ""},
	} {
		result := estimateOf(t, f, []byte(c.plan), &usage.File{})
		if got := costs(result); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", c.name, got, c.want)
		}
		if got := notesOf(result, whatOutlasts...); got != c.doubt {
			t.Errorf("%s names\n%s\nwant\n%s", c.name, got, c.doubt)
		}
	}
}

// TestADiskOutlastsTheVMOfABody does it with the body of a call to Azure, which
// keeps the disk unless the body says otherwise.
func TestADiskOutlastsTheVMOfABody(t *testing.T) {
	f := newFixture(t)
	const body = `{"type": "Microsoft.Compute/virtualMachines@2024-07-01", "name": "web", "location": "westeurope", "body": {"properties": {
		"hardwareProfile": {"vmSize": "Standard_D2s_v5"}, "osProfile": {"linuxConfiguration": {}},
		"storageProfile": {"osDisk": {"name": "web-os", "diskSizeGB": 128, "managedDisk": {"storageAccountType": "Premium_LRS"}%s}}}}}`
	for option, want := range map[string]string{
		``:                           "azapi_resource.web: 109.15968, 0\nazapi_resource.web disk web-os (kept): 30.416, 30.416",
		`, "deleteOption": "Detach"`: "azapi_resource.web: 109.15968, 0\nazapi_resource.web disk web-os (kept): 30.416, 30.416",
		`, "deleteOption": "Delete"`: "azapi_resource.web: 139.57568, 0",
		`, "diffDiskSettings": {"option": "Local"}`: "azapi_resource.web: 109.15968, 0",
	} {
		plan := strings.ReplaceAll(string(planText(planning{"azapi_resource.web", "delete", fmt.Sprintf(body, option), "", "", ""})), "hashicorp/azapi", "azure/azapi")
		result := estimateOf(t, f, []byte(plan), &usage.File{})
		if got := costs(result); got != want {
			t.Errorf("%q:\n%s\nwant\n%s", option, got, want)
		}
	}
}

// TestWhatItsDestroyLeaves prices a plan that Terraform 1.17.3 and its AWS
// provider 6.75.0 wrote: a fleet whose instances go on, and groups whose
// template keeps the volumes of their instances.
func TestWhatItsDestroyLeaves(t *testing.T) {
	f := newFixture(t)
	result := estimateOf(t, f, outlasting(t, "aws-left"), &usage.File{})
	if got, want := costs(result), `aws_autoscaling_group.removed: 164.8, 0
aws_autoscaling_group.shrinks: 247.2, 82.4
aws_ec2_fleet.ends: 148.8, 0
aws_ec2_fleet.runs_on: 148.8, 148.8`; got != want {
		t.Errorf("%s\nwant\n%s", got, want)
	}
	if got, want := notesOf(result, append([]string{"what stays"}, whatOutlasts...)...), `aws_autoscaling_group.removed: volumes that stay
aws_autoscaling_group.shrinks: volumes that stay
aws_cloudwatch_log_group.skipped: what stays
aws_ec2_fleet.runs_on: what stays`; got != want {
		t.Errorf("%s\nwant\n%s", got, want)
	}
}

// TestWhatIsLeftIsNamed names what goes on being billed and no plan sizes.
func TestWhatIsLeftIsNamed(t *testing.T) {
	f := newFixture(t)
	const template = `{"id": "t", "name": "t", "self_link": "https://www.googleapis.com/compute/v1/projects/x/global/instanceTemplates/t", "machine_type": "n2-standard-2", "disk": [{"boot": true, "disk_type": "pd-ssd", "disk_size_gb": 100, "auto_delete": %s}]}`
	group := func(size int, more string) string {
		return fmt.Sprintf(`{"id": "g", "name": "g", "zone": "europe-west3-b", "target_size": %d, "version": [{"instance_template": "https://www.googleapis.com/compute/v1/projects/x/global/instanceTemplates/t"}]%s}`, size, more)
	}
	const stateful = `, "stateful_disk": [{"device_name": "data", "delete_rule": "NEVER"}], "stateful_external_ip": [{"interface_name": "nic0", "delete_rule": "NEVER"}]`
	for _, c := range []struct{ of, actions, before, after, want string }{
		{"aws_db_instance", "delete", `{"final_snapshot_identifier": "last"}`, "", "final snapshot"},
		{"aws_db_instance", "delete create", `{"skip_final_snapshot": false, "final_snapshot_identifier": "last"}`, `{"engine": "postgres"}`, "final snapshot"},
		{"aws_db_instance", "delete", `{"skip_final_snapshot": true, "final_snapshot_identifier": "last"}`, "", ""},
		{"aws_db_instance", "update", `{"final_snapshot_identifier": "last"}`, `{"final_snapshot_identifier": "last"}`, ""},
		{"aws_db_instance", "delete", `{"skip_final_snapshot": true, "delete_automated_backups": false, "backup_retention_period": 7}`, "", "backups that stay"},
		{"aws_db_instance", "delete", `{"skip_final_snapshot": true, "delete_automated_backups": false, "backup_retention_period": 0}`, "", ""},
		{"aws_ebs_volume", "delete", `{"final_snapshot": true}`, "", "final snapshot"},
		{"aws_ebs_volume", "delete", `{"final_snapshot": false}`, "", ""},
		{"aws_fsx_windows_file_system", "delete", `{}`, "", "final backup"},
		{"aws_fsx_lustre_file_system", "delete", `{}`, "", ""},
		{"aws_s3_bucket", "delete", `{"force_destroy": false}`, "", "what it holds"},
		{"aws_s3_bucket", "delete", `{"force_destroy": true}`, "", ""},
		{"google_storage_bucket", "delete", `{"force_destroy": true, "soft_delete_policy": [{"retention_duration_seconds": 604800}]}`, "", "soft-deleted objects"},
		{"google_storage_bucket", "delete", `{"force_destroy": true, "soft_delete_policy": [{"retention_duration_seconds": 0}]}`, "", ""},
		{"google_sql_database_instance", "delete", `{"settings": [{"retain_backups_on_delete": true, "final_backup_config": [{"enabled": true}]}]}`, "", "final backup, backups that stay"},
		{"google_kms_crypto_key", "delete", `{}`, "", "key versions"},
		{"azurerm_mssql_database", "delete", `{}`, "", "backups that stay"},
		{"azurerm_key_vault_managed_hardware_security_module", "delete", `{"purge_protection_enabled": true}`, "", "soft-deleted hsm"},
		{"azurerm_key_vault_managed_hardware_security_module", "delete", `{"purge_protection_enabled": false}`, "", ""},
		{"aws_eks_cluster", "delete", `{}`, "", "what its workloads made"},
		{"google_compute_instance_group_manager", "delete", group(3, `, "stateful_disk": [{"device_name": "data", "delete_rule": "NEVER"}]`), "", "stateful disks"},
		{"google_compute_instance_group_manager", "delete", group(3, `, "stateful_external_ip": [{"interface_name": "nic0", "delete_rule": "NEVER"}]`), "", "addresses that stay"},
		{"google_compute_instance_group_manager", "delete", group(3, `, "stateful_external_ip": [{"interface_name": "nic0", "delete_rule": "ON_PERMANENT_INSTANCE_DELETION"}]`), "", ""},
		{"google_compute_instance_group_manager", "delete", group(3, `, "stateful_internal_ip": [{"interface_name": "nic0", "delete_rule": "NEVER"}]`), "", ""},
		{"google_compute_instance_group_manager", "update", group(3, stateful), group(2, stateful), "stateful disks, addresses that stay"},
		// A VM that is made again under its name keeps both.
		{"google_compute_instance_group_manager", "update", group(3, stateful), strings.Replace(group(3, stateful), "instanceTemplates/t", "instanceTemplates/u", 1), ""},
		{"google_bigtable_instance", "delete", `{"force_destroy": false}`, "", "backups it holds"},
		{"google_spanner_instance", "delete", `{"force_destroy": false, "instance_type": "PROVISIONED"}`, "", "backups it holds"},
		{"google_spanner_instance", "delete", `{"force_destroy": true}`, "", ""},
		{"google_spanner_instance", "delete", `{"instance_type": "FREE_INSTANCE"}`, "", ""},
		{"aws_fsx_ontap_volume", "delete", `{"ontap_volume_type": "RW"}`, "", "final backup"},
		{"aws_fsx_ontap_volume", "delete", `{"ontap_volume_type": "DP"}`, "", ""},
		{"google_compute_instance_group_manager", "delete", group(0, stateful), "", ""},
		{"google_compute_instance_group_manager", "delete", group(0, stateful+`, "target_stopped_size": 2`), "", "stateful disks, addresses that stay"},
		{"google_backup_dr_backup_vault", "delete", `{}`, "", "what it holds"},
		{"google_compute_resource_policy", "delete", `{"name": "daily", "snapshot_schedule_policy": [{"schedule": []}]}`, "", "snapshots of the schedule"},
		{"google_compute_resource_policy", "delete", `{"name": "near", "snapshot_schedule_policy": [], "group_placement_policy": [{}]}`, "", ""},
		{"google_compute_instance_group_manager", "delete", group(3, `, "stateful_disk": [{"device_name": "data", "delete_rule": "ON_PERMANENT_INSTANCE_DELETION"}]`), "", ""},
	} {
		result := estimateOf(t, f, planText(planning{c.of + ".x", c.actions, c.before, c.after, "", ""}), &usage.File{})
		got := strings.ReplaceAll(strings.ReplaceAll(notesOf(result, whatOutlasts...), c.of+".x: ", ""), "\n", ", ")
		if got != c.want {
			t.Errorf("%s of %s %s names %q, want %q", c.actions, c.of, c.before, got, c.want)
		}
	}
	for _, c := range []struct {
		name, keep string
		to         int
		want       string
	}{
		{"a group that shrinks", "false", 1, "volumes that stay"},
		{"a group that grows", "false", 5, ""},
		{"a group whose disks go", "true", 1, ""},
	} {
		disks := fmt.Sprintf(template, c.keep)
		result := estimateOf(t, f, planText(
			planning{"google_compute_instance_template.t", "no-op", disks, disks, "", `{"machine_type": {}}`},
			planning{"google_compute_instance_group_manager.g", "update", group(3, ""), group(c.to, ""), "", `{"target_size": {}, "version": [{"instance_template": {"references": ["google_compute_instance_template.t.self_link", "google_compute_instance_template.t"]}}]}`},
		), &usage.File{})
		if got := strings.TrimPrefix(notesOf(result, whatOutlasts...), "google_compute_instance_group_manager.g: "); got != c.want {
			t.Errorf("%s names %q, want %q", c.name, got, c.want)
		}
	}
}

// TestAWholeResourceIsLeft prices the resources that their destroy leaves in the
// cloud, and those of the same types that it deletes.
func TestAWholeResourceIsLeft(t *testing.T) {
	f := newFixture(t)
	const (
		disk  = `{"id": "d", "name": "d", "zone": "europe-west3-b", "type": "pd-ssd", "size": 100, "deletion_policy": %q}`
		fleet = `{"id": "sfr-1", "target_capacity": 2, "spot_price": "", "terminate_instances_on_delete": %s, "terminate_instances_with_expiration": %s, "launch_specification": [{"instance_type": "m7i.large", "weighted_capacity": ""}]}`
	)
	for _, c := range []struct{ name, of, actions, before, after, want string }{
		{"abandoned", "google_compute_disk", "delete", fmt.Sprintf(disk, "ABANDON"), "", "google_compute_disk.x: 30, 30"},
		{"deleted", "google_compute_disk", "delete", fmt.Sprintf(disk, "DELETE"), "", "google_compute_disk.x: 30, 0"},
		{"abandoned and made again", "google_compute_disk", "delete create", fmt.Sprintf(disk, "ABANDON"), fmt.Sprintf(disk, "DELETE"), "google_compute_disk.x: 0, 30\ngoogle_compute_disk.x (kept): 30, 30"},
		{"a Spot fleet by default", "aws_spot_fleet_request", "delete", fmt.Sprintf(fleet, "null", "null"), "", "aws_spot_fleet_request.x: 148.8, 148.8"},
		{"one that ends them with its expiry", "aws_spot_fleet_request", "delete", fmt.Sprintf(fleet, `""`, "true"), "", "aws_spot_fleet_request.x: 148.8, 0"},
		{"one that is told to end them", "aws_spot_fleet_request", "delete", fmt.Sprintf(fleet, `"true"`, "false"), "", "aws_spot_fleet_request.x: 148.8, 0"},
		{"one that is told to leave them", "aws_spot_fleet_request", "delete", fmt.Sprintf(fleet, `"false"`, "true"), "", "aws_spot_fleet_request.x: 148.8, 148.8"},
	} {
		result := estimateOf(t, f, planText(planning{c.of + ".x", c.actions, c.before, c.after, "", ""}), &usage.File{})
		if got := costs(result); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s\n%s", c.name, got, c.want, summary(result))
		}
	}
	const stack = `{"config": {"gcp:region": "europe-west3", "azure:location": "westeurope", "azure:features": %q}, "steps": [{"op": "delete", "urn": "urn:pulumi:prod::web::%s::web",
		"oldState": {"custom": true, "type": "%[2]s", "id": "x", "inputs": %[3]s, "outputs": %[3]s}}], "changeSummary": {"delete": 1}}`
	const (
		vm   = `{"name": "web", "location": "westeurope", "size": "Standard_D2s_v5", "osDisk": {"name": "web-os", "caching": "None", "storageAccountType": "Premium_LRS", "diskSizeGb": 128}}`
		app  = `{"project": "x", "service": "web", "versionId": "v1", "runtime": "nodejs", "noopOnDestroy": true, "resources": {"cpu": 2, "memoryGb": 4, "diskGb": 10}, "manualScaling": {"instances": 1}}`
		pool = `{"name": "d", "zone": "europe-west3-b", "type": "pd-ssd", "size": 100, "deletionPolicy": "ABANDON"}`
	)
	for _, c := range []struct{ features, of, state, want string }{
		{"{}", "gcp:compute/disk:Disk", pool, "gcp:compute:Disk::web: 30, 30"},
		{"{}", "azure:compute/linuxVirtualMachine:LinuxVirtualMachine", vm, "azure:compute:LinuxVirtualMachine::web: 139.57568, 0"},
		{"{}", "gcp:appengine/flexibleAppVersion:FlexibleAppVersion", app, "gcp:appengine:FlexibleAppVersion::web: 175.584, 175.584"},
		{`{"virtualMachine": {"deleteOsDiskOnDeletion": false}}`, "azure:compute/linuxVirtualMachine:LinuxVirtualMachine", vm,
			"azure:compute:LinuxVirtualMachine::web: 109.15968, 0\nazure:compute:LinuxVirtualMachine::web disk web-os (kept): 30.416, 30.416"},
	} {
		result := estimateOf(t, f, fmt.Appendf(nil, stack, c.features, c.of, c.state), &usage.File{})
		if got := costs(result); got != c.want {
			t.Errorf("%s with %s:\n%s\nwant\n%s", c.of, c.features, got, c.want)
		}
	}
}

// TestALogGroupThatStaysKeepsItsUse replaces a log group whose destroy leaves
// the old one. The use stated for its address is of what stands there today, so
// the month before the change holds it, and the old group goes on with it.
func TestALogGroupThatStaysKeepsItsUse(t *testing.T) {
	f, doc := newFixture(t), readDocument(t, filepath.Join("testdata", "plans", "cloudwatch-minimal"))
	const address = "aws_cloudwatch_log_group.app"
	changes := doc.changes()
	for _, change := range changes {
		if change["address"] == address {
			body := change["change"].(map[string]any)
			body["after"].(map[string]any)["skip_destroy"] = true
			body["actions"], body["before"] = []any{"delete", "create"}, body["after"]
		}
	}
	total := func(parts []Priced) string {
		var sum decimal.Decimal
		for _, part := range parts {
			sum = sum.Add(part.Cost)
		}
		return sum.String()
	}
	costs := func(text string) map[string][2]string {
		t.Helper()
		file, err := usage.Parse([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		got := map[string][2]string{}
		for _, r := range estimateOf(t, f, doc.with(changes), file).Resources {
			if strings.HasPrefix(r.Address, address) {
				got[strings.TrimPrefix(r.Address, address)] = [2]string{total(r.Before), total(r.After)}
			}
		}
		return got
	}
	stated := "version: 1\nresources:\n  " + address + ":\n    stored_gb: 500\n"
	one := costs(stated)
	if use := one[""][1]; use == "0" || one[""][0] != "0" || one[" (kept)"] != [2]string{use, use} {
		t.Errorf("one entry: %v", one)
	}
	own := costs(stated + "  " + address + " (kept):\n    stored_gb: 0\n")
	if own[""] != one[""] || own[" (kept)"] != [2]string{"0", "0"} {
		t.Errorf("an entry of its own: %v", own)
	}
}

// TestWhatAnotherResourceTellsToStay prices plans that Terraform 1.17.3 wrote
// with google 8.12.0, azurerm 5.16.0 and aws 6.75.0 of the main.tf and the state
// beside each, with no account. What stays is told by a template, by a schedule,
// by the features of a provider or by what a destroy does not ask for.
func TestWhatAnotherResourceTellsToStay(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct{ name, plan, costs, notes string }{
		{"google-more", string(outlasting(t, "google-more")), `google_app_engine_flexible_app_version.goes: 175.584, 0
google_app_engine_flexible_app_version.stays: 175.584, 175.584
google_bigtable_instance.events: 900.24, 0
google_compute_disk.data: 60, 0
google_compute_instance_from_template.goes: 156.42048, 0
google_compute_instance_from_template.removed: 126.42048, 0
google_compute_instance_from_template.removed disk removed (kept): 30, 30
google_compute_instance_group_manager.db: 312.84096, 0`, `google_app_engine_flexible_app_version.stays: what stays
google_bigtable_instance.events: backups it holds
google_compute_disk.data: scheduled snapshots
google_compute_instance_from_template.removed disk removed (kept): what stays
google_compute_instance_group_manager.db: addresses that stay
google_compute_instance_group_manager.db: volumes that stay`},
		{"azure-backups", string(outlasting(t, "azure-backups")), "", "azurerm_backup_protected_vm.web: backups of the vm"},
		{"a version that is stopped", strings.ReplaceAll(string(outlasting(t, "google-more")), `"serving_status":"SERVING"`, `"serving_status":"STOPPED"`), `google_bigtable_instance.events: 900.24, 0
google_compute_disk.data: 60, 0
google_compute_instance_from_template.goes: 156.42048, 0
google_compute_instance_from_template.removed: 126.42048, 0
google_compute_instance_from_template.removed disk removed (kept): 30, 30
google_compute_instance_group_manager.db: 312.84096, 0`, `google_bigtable_instance.events: backups it holds
google_compute_disk.data: scheduled snapshots
google_compute_instance_from_template.removed disk removed (kept): what stays
google_compute_instance_group_manager.db: addresses that stay
google_compute_instance_group_manager.db: volumes that stay`},
		{"aws-more", string(outlasting(t, "aws-more")), "", `aws_fsx_ontap_volume.silent: final backup
aws_fsx_ontap_volume.takes: final backup
aws_sagemaker_domain.keeps: home file system
aws_sagemaker_domain.silent: home file system`},
	} {
		result := estimateOf(t, f, []byte(c.plan), &usage.File{})
		if got := costs(result); got != c.costs {
			t.Errorf("%s:\n%s\nwant\n%s", c.name, got, c.costs)
		}
		if got := notesOf(result, append([]string{"what stays"}, whatOutlasts...)...); got != c.notes {
			t.Errorf("%s names\n%s\nwant\n%s", c.name, got, c.notes)
		}
	}
}

// TestAScheduleKeepsTheSnapshotsOfADisk removes disks that a schedule takes
// snapshots of, or may, or does not.
func TestAScheduleKeepsTheSnapshotsOfADisk(t *testing.T) {
	f := newFixture(t)
	const (
		data     = `{"id": "d", "name": "data", "zone": "europe-west3-b", "project": "x", "type": "pd-ssd", "size": 100}`
		attached = `{"id": "a", "name": "daily", "disk": "data", "zone": %q, "project": "x"}`
		vm       = `{"id": "v", "name": "web", "zone": "europe-west3-b", "project": "x", "machine_type": "n2-standard-2", "boot_disk": [{"auto_delete": %s, "source": "https://www.googleapis.com/compute/v1/projects/x/zones/europe-west3-b/disks/data", "initialize_params": [{"image": "debian-12", "size": 100, "type": "pd-ssd", "resource_policies": %s}]}]}`
		linked   = `["https://www.googleapis.com/compute/v1/projects/x/regions/europe-west3/resourcePolicies/daily"]`

		schedule = `"snapshot_schedule_policy": [{"schedule": [], "retention_policy": [%s]}]`
		together = `"snapshot_schedule_policy": [], "disk_consistency_group_policy": [{"enabled": true}]`

		stays   = "A schedule takes snapshots of the disk, and by default they stay when the disk goes. They are billed by their size until they are deleted."
		expires = "A schedule takes snapshots of the disk, and deletes each by its age, also once the disk is gone. They are billed by their size until then, which is 3 days after they were made."
		untold  = "The plan does not hold the resource policy of the disk. Where that is a schedule of snapshots, they stay by default when the disk goes, and are billed by their size until they are deleted."
	)
	keeps, byAge := fmt.Sprintf(schedule, ""), fmt.Sprintf(schedule, `{"max_retention_days": 3, "on_source_disk_delete": "APPLY_RETENTION_POLICY"}`)
	policy := func(actions, region, does string) planning {
		text := fmt.Sprintf(`{"id": "p", "name": "daily", "region": %q, "project": "x", %s}`, region, does)
		after := text
		if actions == "delete" {
			after = ""
		}
		return planning{"google_compute_resource_policy.daily", actions, text, after, "", ""}
	}
	attachment := func(zone string) planning {
		return planning{"google_compute_disk_resource_policy_attachment.data", "delete", fmt.Sprintf(attached, zone), "", "", ""}
	}
	disk, vmOf := planning{"google_compute_disk.data", "delete", data, "", "", ""}, func(goes, policies string) planning {
		return planning{"google_compute_instance.web", "delete", fmt.Sprintf(vm, goes, policies), "", "", ""}
	}
	const region = "europe-west3"
	boot := func(reason string) string {
		return strings.Replace(strings.Replace(reason, "snapshots of the disk", "snapshots of its boot disk", 1), "policy of the disk", "policy of its boot disk", 1)
	}
	for name, c := range map[string]struct {
		plan []planning
		want string
	}{
		"a disk":                             {[]planning{disk, attachment(region + "-b"), policy("no-op", region, keeps)}, stays},
		"a disk with none":                   {[]planning{disk, policy("no-op", region, keeps)}, ""},
		"another disk of its name":           {[]planning{disk, attachment(region + "-a"), policy("no-op", region, keeps)}, ""},
		"a disk that is made anew":           {[]planning{{disk.address, "delete create", data, data, "", ""}, attachment(region + "-b"), policy("no-op", region, keeps)}, stays},
		"a consistency group":                {[]planning{disk, attachment(region + "-b"), policy("no-op", region, together)}, ""},
		"a policy of another region":         {[]planning{disk, attachment(region + "-b"), policy("no-op", "us-east1", together)}, untold},
		"a policy that is not in the plan":   {[]planning{disk, attachment(region + "-b")}, untold},
		"snapshots that expire":              {[]planning{disk, attachment(region + "-b"), policy("no-op", region, byAge)}, expires},
		"snapshots that would have expired":  {[]planning{disk, attachment(region + "-b"), policy("delete", region, byAge)}, stays},
		"a boot disk":                        {[]planning{vmOf("true", "[]"), attachment(region + "-b"), policy("no-op", region, keeps)}, boot(stays)},
		"a boot disk that stays":             {[]planning{vmOf("false", "[]"), attachment(region + "-b"), policy("no-op", region, keeps)}, ""},
		"a policy of the VM":                 {[]planning{vmOf("true", linked), policy("no-op", region, keeps)}, boot(stays)},
		"a policy that takes none":           {[]planning{vmOf("true", linked), policy("no-op", region, together)}, ""},
		"a policy that the plan has none of": {[]planning{vmOf("true", linked)}, boot(untold)},
	} {
		if got := reasonOf(estimateOf(t, f, planText(c.plan...), &usage.File{}), "scheduled snapshots"); got != c.want {
			t.Errorf("%s says %q, want %q", name, got, c.want)
		}
	}
}

// reasonOf is what the notes of a name say, one a line.
func reasonOf(result *Result, name string) string {
	var said []string
	for _, r := range result.Resources {
		for _, left := range r.LeftOut {
			if left.Component == name {
				said = append(said, left.Reason)
			}
		}
	}
	return strings.Join(said, "\n")
}

// TestAzureKeepsTheBackupsOfAVM reads what the features of the provider do with
// the backups of a VM that is no longer protected.
func TestAzureKeepsTheBackupsOfAVM(t *testing.T) {
	f := newFixture(t)
	text := string(outlasting(t, "azure-backups"))
	const stop, suspend = "vm_backup_stop_protection_and_retain_data_on_destroy", "vm_backup_suspend_protection_and_retain_data_on_destroy"
	for features, want := range map[string]string{
		`"` + stop + `":{"constant_value":true}`:                                "The provider's features keep the backups when",
		`"` + suspend + `":{"constant_value":true}`:                             "The provider's features suspend the backups when",
		`"` + stop + `":{"references":["var.keeps"]}`:                           "The plan does not tell whether the provider deletes the backups",
		`"` + stop + `":{"constant_value":false}`:                               "",
		`"purge_protected_items_from_vault_on_destroy":{"constant_value":true}`: "",
	} {
		written := strings.Replace(text, `"`+stop+`":{"constant_value":true}`, features, 1)
		got := reasonOf(estimateOf(t, f, []byte(written), &usage.File{}), "backups of the vm")
		if !strings.HasPrefix(got, want) || (got == "") != (want == "") {
			t.Errorf("%s says %q, want %q", features, got, want)
		}
	}
}

// TestADataDiskOfABodyMayStay removes a VM whose body makes data disks. They
// have no price, so the note is all that is said of them.
func TestADataDiskOfABodyMayStay(t *testing.T) {
	f := newFixture(t)
	const body = `{"type": "Microsoft.Compute/virtualMachines@2024-07-01", "name": "web", "location": "westeurope", "body": {"properties": {
		"hardwareProfile": {"vmSize": "Standard_D2s_v5"}, "osProfile": {"linuxConfiguration": {}},
		"storageProfile": {"osDisk": {"name": "web-os", "diskSizeGB": 128, "deleteOption": "Delete", "managedDisk": {"storageAccountType": "Premium_LRS"}}, "dataDisks": [%s]}}}}`
	for disks, want := range map[string]string{
		``: "",
		`{"lun": 0, "createOption": "Empty", "diskSizeGB": 256}`:                                     "azapi_resource.web: data disks that stay",
		`{"lun": 0, "createOption": "Empty", "diskSizeGB": 256, "deleteOption": "Detach"}`:           "azapi_resource.web: data disks that stay",
		`{"lun": 0, "createOption": "Empty", "diskSizeGB": 256, "deleteOption": "Delete"}`:           "",
		`{"lun": 0, "createOption": "Attach", "managedDisk": {"id": "/subscriptions/0/disks/data"}}`: "",
	} {
		plan := strings.ReplaceAll(string(planText(planning{"azapi_resource.web", "delete", fmt.Sprintf(body, disks), "", "", ""})), "hashicorp/azapi", "azure/azapi")
		if got := notesOf(estimateOf(t, f, []byte(plan), &usage.File{}), whatOutlasts...); got != want {
			t.Errorf("%q names %q, want %q", disks, got, want)
		}
	}
}
