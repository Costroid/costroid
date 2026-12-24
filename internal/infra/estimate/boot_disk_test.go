package estimate

import (
	"testing"

	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestABootDiskIsPricedOnce prices a VM of Google as its state writes it, with an
// empty text for the storage pool that it is not in.
func TestABootDiskIsPricedOnce(t *testing.T) {
	f := newFixture(t)
	const (
		link = "https://www.googleapis.com/compute/v1/projects/x/zones/europe-west3-b/disks/web"
		vm   = `{"id": "web", "name": "web", "zone": "europe-west3-b", "machine_type": "n2-standard-2", "boot_disk": [{"auto_delete": true, "source": "` + link + `",
			"initialize_params": [{"image": "debian-12", "type": "pd-ssd", "size": 100, "storage_pool": ""}]}]}`
		disk = `{"id": "web", "name": "web", "zone": "europe-west3-b", "type": "pd-ssd", "size": 100, "self_link": "` + link + `"}`
	)
	for name, c := range map[string]struct {
		plan []byte
		want string
	}{
		"the VM's own": {planText(planning{"google_compute_instance.web", "no-op", vm, vm, "", `{"machine_type": {}, "boot_disk": [{"initialize_params": [{"size": {}, "type": {}}]}]}`}), "google_compute_instance.web: 156.42048, 156.42048"},
		"a resource of its own": {planText(
			planning{"google_compute_disk.web", "no-op", disk, disk, "", `{"type": {}, "size": {}}`},
			planning{"google_compute_instance.web", "no-op", vm, vm, "", `{"machine_type": {}, "boot_disk": [{"source": {"references": ["google_compute_disk.web.self_link", "google_compute_disk.web"]}}]}`},
		), "google_compute_disk.web: 30, 30\ngoogle_compute_instance.web: 126.42048, 126.42048"},
	} {
		if got := costs(estimateOf(t, f, c.plan, &usage.File{})); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, c.want)
		}
	}
}
