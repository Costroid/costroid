package estimate

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func readPlan(t *testing.T, dir string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// partsOf answers the priced parts after the change of each resource, by
// address and component, as quantity and unit.
func partsOf(r *Result) map[string]string {
	out := map[string]string{}
	for _, resource := range r.Resources {
		for _, part := range resource.After {
			out[resource.Address+" "+part.Component] = part.Quantity.String() + " " + part.Unit
		}
	}
	return out
}

// TestGP3StoragePerformanceAboveTheBaselineIsPriced prices the IOPS and
// throughput an RDS instance's gp3 storage has above what it includes:
// 12,000 IOPS and 500 MiBps from 400 GiB, 3,000 and 125 below. Throughput
// is priced in MiBps-Months, the unit RDS's MBPS-Mo price states. An
// instance at the baseline pays neither.
func TestGP3StoragePerformanceAboveTheBaselineIsPriced(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join("testdata", "plans", "rds-typical")
	parts := partsOf(estimateOf(t, f, readPlan(t, dir), usageOf(t, dir)))
	for key, want := range map[string]string{
		"aws_db_instance.orders gp3 iops":        "3000 IOPS-Months",
		"aws_db_instance.orders gp3 throughput":  "100 MiBps-Months",
		"aws_db_instance.reports gp3 iops":       "",
		"aws_db_instance.reports gp3 throughput": "",
	} {
		if got := parts[key]; got != want {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
}

// TestAnInstanceClassIsFoundWhereThePriceListCutsItsUsageTypeShort prices
// db.m7i.12xlarge, whose usage type the price list writes as
// InstanceUsage:db.m7i.12xl, by its Instance Type.
func TestAnInstanceClassIsFoundWhereThePriceListCutsItsUsageTypeShort(t *testing.T) {
	f := newFixture(t)
	for _, golden := range []struct{ dir, address string }{{"rds-typical", "aws_db_instance.reports"}, {"rds-istanbul", "aws_db_instance.large"}} {
		dir := filepath.Join("testdata", "plans", golden.dir)
		result := estimateOf(t, f, readPlan(t, dir), usageOf(t, dir))
		i := slices.IndexFunc(result.Resources, func(r Resource) bool { return r.Address == golden.address })
		if i < 0 || len(result.Resources[i].After) == 0 || result.Resources[i].After[0].Component != "instance hours" {
			t.Errorf("%s: %+v", golden.address, result.Resources[i])
		}
	}
}

func TestStartingKeepsTheValuesThatStartWithTheTextAfterTheLocation(t *testing.T) {
	values := []string{"EUC1-InstanceUsage:db.m7i.12xl", "EUC1-InstanceUsageIOOptimized:db.m7i.12xl", "InstanceUsage:db.r7g.large", "EUC1-Multi-AZUsage:db.m7i.12xl", "EUC1-UnusedBox:db.m7"}
	if got := starting(slices.Clone(values), "InstanceUsage:"); !slices.Equal(got, []string{"EUC1-InstanceUsage:db.m7i.12xl", "InstanceUsage:db.r7g.large"}) {
		t.Errorf("InstanceUsage: %v", got)
	}
	if got := starting(slices.Clone(values), "Multi-AZUsage:"); !slices.Equal(got, []string{"EUC1-Multi-AZUsage:db.m7i.12xl"}) {
		t.Errorf("Multi-AZUsage: %v", got)
	}
	if got := starting(slices.Clone(values), "AZUsage:"); len(got) != 0 {
		t.Errorf("a start inside a word matched %v", got)
	}
}
