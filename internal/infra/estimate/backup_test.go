package estimate

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestAVaultIsPricedByAnyOneKindOfBackup states one kind of backup at a time
// for each vault: it is priced, and no line says that nothing was stated.
func TestAVaultIsPricedByAnyOneKindOfBackup(t *testing.T) {
	f := newFixture(t)
	p, _ := readGolden(t, filepath.Join("testdata", "plans", "backups-typical"))
	both := []string{"ebs_backup_gb", "efs_backup_gb", "efs_cold_backup_gb", "s3_backup_gb", "dynamodb_backup_gb", "dynamodb_cold_backup_gb"}
	for address, keys := range map[string][]string{
		"aws_backup_vault.main":                      both,
		"aws_backup_logically_air_gapped_vault.safe": append([]string{"rds_backup_gb", "aurora_backup_gb"}, both...),
	} {
		for _, key := range keys {
			file, err := usage.Parse([]byte("version: 1\nresources:\n  " + address + ":\n    " + key + ": 100\n"))
			if err != nil {
				t.Fatal(err)
			}
			result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: time.Date(2026, time.December, 15, 12, 0, 0, 0, time.UTC)})
			if err != nil {
				t.Fatal(err)
			}
			resource := resourceOf(t, result, address)
			if len(resource.After) != 1 {
				t.Errorf("%s with %s has %d prices, want 1", address, key, len(resource.After))
			}
			if reason, named := leftOutOf(resource)["backups"]; named {
				t.Errorf("%s with %s names its backups as left out: %s", address, key, reason)
			}
		}
	}
}
