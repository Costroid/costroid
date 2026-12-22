package estimate

import "testing"

// TestALustreFileSystemPaysForTheMetadataIOPSOfItsSize holds the two tables of
// what the automatic mode gives a Lustre file system. An SSD one, sized by its
// storage, pays for what is above it. An Intelligent-Tiering one, sized by its
// throughput, pays for all of it.
func TestALustreFileSystemPaysForTheMetadataIOPSOfItsSize(t *testing.T) {
	const ssd, tiering = "aws_fsx_lustre_file_system.training", "aws_fsx_lustre_file_system.tiering"
	for _, c := range []struct {
		address, size string
		of, iops      int
		paid          string
	}{
		{address: ssd, size: "storage_capacity", of: 1200, iops: 1500},
		{address: ssd, size: "storage_capacity", of: 1200, iops: 3000, paid: "1500"},
		{address: ssd, size: "storage_capacity", of: 2400, iops: 3000},
		{address: ssd, size: "storage_capacity", of: 2400, iops: 12000, paid: "9000"},
		{address: ssd, size: "storage_capacity", of: 4800, iops: 12000, paid: "6000"},
		{address: ssd, size: "storage_capacity", of: 9600, iops: 12000, paid: "6000"},
		{address: ssd, size: "storage_capacity", of: 12000, iops: 24000, paid: "12000"},
		{address: ssd, size: "storage_capacity", of: 45600, iops: 24000, paid: "12000"},
		{address: ssd, size: "storage_capacity", of: 48000, iops: 36000, paid: "12000"},
		{address: ssd, size: "storage_capacity", of: 72000, iops: 48000, paid: "12000"},
		{address: tiering, size: "throughput_capacity", of: 1000, paid: "1500"},
		{address: tiering, size: "throughput_capacity", of: 2000, paid: "3000"},
		{address: tiering, size: "throughput_capacity", of: 4000, paid: "6000"},
		{address: tiering, size: "throughput_capacity", of: 8000, paid: "6000"},
		{address: tiering, size: "throughput_capacity", of: 12000, paid: "12000"},
		{address: tiering, size: "throughput_capacity", of: 44000, paid: "12000"},
		{address: tiering, size: "throughput_capacity", of: 48000, paid: "24000"},
		{address: tiering, size: "throughput_capacity", of: 72000, paid: "36000"},
	} {
		metadata := map[string]any{"mode": "AUTOMATIC"}
		if c.iops > 0 {
			metadata = map[string]any{"mode": "USER_PROVISIONED", "iops": c.iops}
		}
		parts, _ := azureParts(t, "files-typical", sqlEdit(c.address, map[string]any{c.size: c.of, "metadata_configuration": []any{metadata}}))
		want := ""
		if c.paid != "" {
			want = c.paid + " IOPS-Months complete"
		}
		if got := parts[c.address+" metadata iops"]; got != want {
			t.Errorf("%s with %s %d and %d IOPS pays for %q, want %q", c.address, c.size, c.of, c.iops, got, want)
		}
	}
}
