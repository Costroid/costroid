package estimate

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
)

// TestAMachineCostsTheSameWhateverRunsIt gives one machine type after another
// to everything of Google's that runs machines. What a machine holds is by hand,
// from its name and Google's pages: a custom type of N1 has 6.5 GB for each
// vCPU before the rest is extended memory, and one of N2, N2D, N4 and N4D has 8 GB.
// The C3 bare metal types have 192 vCPUs. A month has 744 hours.
func TestAMachineCostsTheSameWhateverRunsIt(t *testing.T) {
	machines := map[string]string{
		"n2-custom-4-40960":     "custom vcpus 4, custom memory 32, extended memory 8, vcpus -",
		"n2-custom-4-32768":     "custom vcpus 4, custom memory 32, extended memory -",
		"custom-2-20480":        "custom vcpus 2, custom memory 13, extended memory 7",
		"n2-custom-2-5120":      "custom vcpus 2, custom memory 5, extended memory -",
		"n2d-custom-2-32768":    "custom vcpus 2, custom memory 16, extended memory 16",
		"n4-custom-4-40960":     "custom vcpus 4, custom memory 32, extended memory 8",
		"n4d-custom-2-20480":    "custom vcpus 2, custom memory 16, extended memory 4",
		"n4d-custom-4-32768":    "custom vcpus 4, custom memory 32, extended memory -",
		"n2-standard-4":         "vcpus 4, memory 16, custom vcpus -, upgrade premium on vcpus -",
		"m2-ultramem-208":       "vcpus 208, memory 5888, upgrade premium on vcpus 208, upgrade premium on memory 5888",
		"g1-small":              "shared core instance 1, vcpus -",
		"f1-micro":              "shared core instance 1",
		"a2-highgpu-2g":         "vcpus 24, memory 170, gpus 2",
		"c3-highcpu-192-metal":  "vcpus 192, memory 512",
		"c3-highmem-192-metal":  "vcpus 192, memory 1536",
		"c3-standard-192-metal": "vcpus 192, memory 768",
		"c4a-standard-4-lssd":   "vcpus 4, memory 16, local ssds 375 GiB",
	}
	cases := map[string]changed{}
	for _, host := range []struct {
		name, golden, machine, address, prefix string
		set                                    map[string]string
		machines                               int64
	}{
		{name: "a VM", golden: "gce-from-template", machine: "google_compute_instance_from_template.app[0]|machine_type", address: "google_compute_instance_from_template.app[0]",
			set: map[string]string{"google_compute_instance_template.app|disk.1": `{"disk_size_gb": 10, "disk_type": "pd-ssd"}`}, machines: 1},
		{name: "a VM of a template", golden: "gce-from-template", machine: "google_compute_instance_template.app|machine_type", address: "google_compute_instance_from_template.app[1]",
			set: map[string]string{"google_compute_instance_template.app|disk.1": `{"disk_size_gb": 10, "disk_type": "pd-ssd"}`}, machines: 1},
		{name: "a group", golden: "gce-region-templates", machine: "google_compute_region_instance_template.batch|machine_type", address: "google_compute_instance_group_manager.batch",
			set: map[string]string{"google_compute_region_instance_template.batch|scheduling": `[]`, "google_compute_instance_group_manager.batch|target_size": "5"}, machines: 5},
		{name: "a regional group", golden: "gce-region-templates", machine: "google_compute_region_instance_template.web|machine_type", address: "google_compute_region_instance_group_manager.web", machines: 6},
		{name: "a node pool", golden: "machine-series", machine: "google_container_node_pool.arm|node_config.0.machine_type", address: "google_container_node_pool.arm",
			set: map[string]string{"google_container_node_pool.arm|node_config.0.spot": "false"}, machines: 2},
		{name: "a zonal cluster's own nodes", golden: "gke-minimal", machine: "google_container_cluster.dev|node_config.0.machine_type", address: "google_container_cluster.dev", prefix: "default pool ", machines: 2},
		{name: "the same in two zones more", golden: "gke-minimal", machine: "google_container_cluster.dev|node_config.0.machine_type", address: "google_container_cluster.dev", prefix: "default pool ",
			set: map[string]string{"google_container_cluster.dev|node_locations": `["europe-west3-b", "europe-west3-c"]`}, machines: 6},
		{name: "a regional cluster's own nodes", golden: "gke-minimal", machine: "google_container_cluster.dev|node_config.0.machine_type", address: "google_container_cluster.dev", prefix: "default pool ",
			set: map[string]string{"google_container_cluster.dev|location": `"europe-west3"`, "google_container_cluster.dev|initial_node_count": "null"}, machines: 3},
		{name: "a regional cluster's in one zone", golden: "gke-minimal", machine: "google_container_cluster.dev|node_config.0.machine_type", address: "google_container_cluster.dev", prefix: "default pool ",
			set: map[string]string{"google_container_cluster.dev|location": `"europe-west3"`, "google_container_cluster.dev|node_locations": `["europe-west3-b"]`}, machines: 2},
	} {
		for machine, holds := range machines {
			var want []string
			for part := range strings.SplitSeq(holds, ", ") {
				part, month := strings.CutSuffix(part, " GiB")
				space := strings.LastIndex(part, " ")
				if part[space+1:] != "-" {
					quantity := decimal.MustParse(part[space+1:]).Mul(decimal.FromInt(host.machines))
					if !month {
						quantity = quantity.Mul(decimal.FromInt(744))
					}
					part = fmt.Sprintf("%s %s", part[:space], quantity)
				}
				want = append(want, host.prefix+part)
			}
			set := map[string]string{host.machine: fmt.Sprintf("%q", machine)}
			for at, to := range host.set {
				set[at] = to
			}
			cases[host.name+" of "+machine] = changed{golden: host.golden, set: set, want: map[string]string{host.address: strings.Join(want, ", ")}}
		}
	}
	checkChanged(t, cases)
}
