package estimate

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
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
// 12,000 IOPS and 500 MiBps from 400 GiB, 3,000 and 125 below. Oracle's
// higher baseline starts at 200 GiB, and SQL Server's never. Throughput is
// priced in MiBps-Months, the unit RDS's MBPS-Mo price states. An instance
// at the baseline pays neither.
func TestGP3StoragePerformanceAboveTheBaselineIsPriced(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join("testdata", "plans", "rds-typical")
	parts := partsOf(estimateOf(t, f, readPlan(t, dir), usageOf(t, dir)))
	for key, want := range map[string]string{
		"aws_db_instance.orders gp3 iops":        "3000 IOPS-Months",
		"aws_db_instance.orders gp3 throughput":  "100 MiBps-Months",
		"aws_db_instance.reports gp3 iops":       "",
		"aws_db_instance.reports gp3 throughput": "",
		// Oracle on 300 GiB: 15,000 IOPS and 600 MiBps above 12,000 and 500.
		"aws_db_instance.archive gp3 iops":       "3000 IOPS-Months",
		"aws_db_instance.archive gp3 throughput": "100 MiBps-Months",
		// SQL Server on 500 GiB: 15,000 IOPS and 600 MiBps above 3,000 and 125.
		"aws_db_instance.intranet gp3 iops":       "12000 IOPS-Months",
		"aws_db_instance.intranet gp3 throughput": "475 MiBps-Months",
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
	if got := starting(slices.Clone(values), "InstanceUsage:", false); !slices.Equal(got, []string{"EUC1-InstanceUsage:db.m7i.12xl", "InstanceUsage:db.r7g.large"}) {
		t.Errorf("InstanceUsage: %v", got)
	}
	if got := starting(slices.Clone(values), "Multi-AZUsage:", false); !slices.Equal(got, []string{"EUC1-Multi-AZUsage:db.m7i.12xl"}) {
		t.Errorf("Multi-AZUsage: %v", got)
	}
	if got := starting(slices.Clone(values), "AZUsage:", false); len(got) != 0 {
		t.Errorf("a start inside a word matched %v", got)
	}
}

// resourceOf answers the resource at the address, or fails the test.
func resourceOf(t *testing.T, r *Result, address string) Resource {
	t.Helper()
	i := slices.IndexFunc(r.Resources, func(r Resource) bool { return r.Address == address })
	if i < 0 {
		t.Fatalf("%s is not in the result", address)
	}
	return r.Resources[i]
}

// leftOutOf answers the reason each part of the resource is left out, by
// component.
func leftOutOf(resource Resource) map[string]string {
	out := map[string]string{}
	for _, l := range resource.LeftOut {
		out[l.Component] = l.Reason
		for _, part := range l.Parts {
			out[part] = l.Reason
		}
	}
	return out
}

// TestSQLServerWithNoLicenceModelIsPricedLicenceIncludedAndOracleIsLeftOut:
// AWS states no default licence model, so SQL Server, which it sells with
// the licence included, is priced so with the reason, and Oracle, sold both
// ways, is left out.
func TestSQLServerWithNoLicenceModelIsPricedLicenceIncludedAndOracleIsLeftOut(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join("testdata", "plans", "rds-unknowns")
	result := estimateOf(t, f, readPlan(t, dir), usageOf(t, dir))
	erp := resourceOf(t, result, "aws_db_instance.erp")
	if len(erp.After) == 0 || erp.After[0].Component != "instance hours" || erp.After[0].Quality != mapping.DefaultedAttribute ||
		!slices.Contains(erp.After[0].Reasons, "license_model defaulted to license-included: AWS states no default for SQL Server, so licence included is assumed") {
		t.Errorf("erp: %+v", erp.After)
	}
	oracle := resourceOf(t, result, "aws_db_instance.oracle")
	if len(oracle.After) != 0 || leftOutOf(oracle)["instance hours"] != "license_model is not known until apply, and the mapping gives no default" {
		t.Errorf("oracle: %+v %+v", oracle.After, oracle.LeftOut)
	}
}

// TestExtendedSupportOfAVersionNotKnownUntilApplyIsLeftOut: a version the
// configuration sets but the plan does not know, and an Aurora instance
// whose cluster is not in the plan, name Extended Support as left out. An
// instance that does not set its version takes AWS's default, which is in
// standard support, and names nothing.
func TestExtendedSupportOfAVersionNotKnownUntilApplyIsLeftOut(t *testing.T) {
	f := newFixture(t)
	const notPriced = "extended support of an unknown version"
	for _, c := range []struct{ golden, address, part, want string }{
		{"rds-unknowns", "aws_db_instance.follower", "extended support", "engine_version decides, and is not known until apply"},
		{"rds-unknowns", "aws_db_instance.follower", "extended support year 3", "engine_version decides, and is not known until apply"},
		{"cluster-unknowns", "aws_rds_cluster_instance.orphan", notPriced, "The cluster the instance belongs to is not in the plan"},
		{"rds-unknowns", "aws_db_instance.watched", "extended support", ""},
		{"cluster-unknowns", "aws_rds_cluster_instance.plain", "extended support", ""},
		{"cluster-unknowns", "aws_rds_cluster_instance.plain", notPriced, ""},
	} {
		dir := filepath.Join("testdata", "plans", c.golden)
		resource := resourceOf(t, estimateOf(t, f, readPlan(t, dir), usageOf(t, dir)), c.address)
		reason, named := leftOutOf(resource)[c.part]
		if named != (c.want != "") || !strings.Contains(reason, c.want) {
			t.Errorf("%s: %s named %t, %q, want %q", c.address, c.part, named, reason, c.want)
		}
	}
}

// TestAnAuroraInstanceWithNoZoneTakesItsClustersPlace: an Aurora instance
// that names neither a zone nor a subnet group is where its cluster's
// subnet group is, so one whose cluster is in Istanbul is left out there.
func TestAnAuroraInstanceWithNoZoneTakesItsClustersPlace(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join("testdata", "plans", "rds-istanbul")
	reader := resourceOf(t, estimateOf(t, f, readPlan(t, dir), usageOf(t, dir)), "aws_rds_cluster_instance.aurora_reader")
	want := "Turkey (Istanbul), eu-central-1-ist-1, sells no aurora-postgresql instance of class db.r7g.large"
	if len(reader.After) != 0 || leftOutOf(reader)["instance hours"] != want {
		t.Errorf("aurora_reader: %+v %+v", reader.After, reader.LeftOut)
	}
}

// TestAnInstanceThatOptsOutOfExtendedSupportPaysNone: in April 2027,
// PostgreSQL 14 is past standard support. The instance that opts out pays
// no Extended Support; the same instance enrolled pays it.
func TestAnInstanceThatOptsOutOfExtendedSupportPaysNone(t *testing.T) {
	f := newFixture(t)
	data := readPlan(t, filepath.Join("testdata", "plans", "rds-typical"))
	enrolled := bytes.ReplaceAll(data, []byte(`"open-source-rds-extended-support-disabled"`), []byte(`"open-source-rds-extended-support"`))
	if bytes.Equal(enrolled, data) {
		t.Fatal("the plan names no opt-out")
	}
	at := time.Date(2027, time.April, 15, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		data []byte
		want string
	}{{data, ""}, {enrolled, "1440 vCPU-Hours"}} {
		p, err := plan.Parse(c.data)
		if err != nil {
			t.Fatal(err)
		}
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: usageOf(t, filepath.Join("testdata", "plans", "rds-typical")), Bundle: f.bundle, At: at})
		if err != nil {
			t.Fatal(err)
		}
		if got := partsOf(result)["aws_db_instance.optout extended support"]; got != c.want {
			t.Errorf("extended support %q, want %q", got, c.want)
		}
		for component := range leftOutOf(resourceOf(t, result, "aws_db_instance.optout")) {
			if strings.HasPrefix(component, "extended support") {
				t.Errorf("%s is left out", component)
			}
		}
	}
}

// TestAnInstancePastItsExtendedSupportSaysSo: PostgreSQL 11's Extended Support
// ends with March 2027. From April on the instance pays none, and the estimate
// says that AWS upgrades it to a version the plan does not state.
func TestAnInstancePastItsExtendedSupportSaysSo(t *testing.T) {
	f := newFixture(t)
	p, file := readGolden(t, filepath.Join("testdata", "plans", "rds-notes"))
	for _, c := range []struct {
		month      time.Month
		pays, ends bool
	}{{time.March, true, false}, {time.April, false, true}} {
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: time.Date(2027, c.month, 15, 12, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		if _, pays := partsOf(result)["aws_db_instance.ending extended support year 3"]; pays != c.pays {
			t.Errorf("in %s it pays for Extended Support: %t, want %t", c.month, pays, c.pays)
		}
		if _, ends := leftOutOf(resourceOf(t, result, "aws_db_instance.ending"))["support after extended support"]; ends != c.ends {
			t.Errorf("in %s the end of Extended Support is named: %t, want %t", c.month, ends, c.ends)
		}
	}
}
