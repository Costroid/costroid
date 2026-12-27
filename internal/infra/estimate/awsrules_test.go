package estimate

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/usage"
)

// pricedMonth prices resources in eu-central-1 with the usage text, and gives the
// month after the change and the names of the parts that are left out, each
// once, notes among them.
func pricedMonth(t *testing.T, f fixture, uses string, resources ...planning) (string, map[string]string) {
	t.Helper()
	file := &usage.File{}
	if uses != "" {
		var err error
		if file, err = usage.Parse([]byte("version: 1\nresources:\n" + uses)); err != nil {
			t.Fatal(err)
		}
	}
	result := estimateOf(t, f, planText(resources...), file)
	_, after := result.Totals()
	named := map[string]string{}
	for _, left := range leftOut(result) {
		named[left.Component] = left.Reason
	}
	return after.String(), named
}

// TestTheLicencesOfAnSQLServerClassAreNamed prices one instance of a class
// whose hour holds the licences and one of a class that AWS bills them apart
// for.
func TestTheLicencesOfAnSQLServerClassAreNamed(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		engine, class string
		want          bool
	}{
		{"sqlserver-se", "db.m6i.xlarge", false},
		{"sqlserver-se", "db.m7i.xlarge", true},
		{"sqlserver-ee", "db.x2m.xlarge", true},
		{"mysql", "db.m7i.xlarge", false},
	} {
		_, named := pricedMonth(t, f, "", planning{"aws_db_instance.main", "create", "",
			`{"engine": "` + c.engine + `", "instance_class": "` + c.class + `", "license_model": "license-included", "allocated_storage": 100, "storage_type": "gp3", "multi_az": false}`, "", ""})
		reason, got := named["sql server and windows licences"]
		if got != c.want || got && !strings.Contains(reason, "for each vCPU") {
			t.Errorf("%s on %s: the licences are named as %q, want them named: %v", c.engine, c.class, reason, c.want)
		}
	}
}

// TestALogGroupKeepsDataAtOnePriceInBothClasses holds AWS's words that the two
// classes differ in the price of ingestion alone.
func TestALogGroupKeepsDataAtOnePriceInBothClasses(t *testing.T) {
	f := newFixture(t)
	kept := func(class string) string {
		month, _ := pricedMonth(t, f, "  aws_cloudwatch_log_group.main: {ingested_gb: 0, stored_gb: 1000}\n",
			planning{"aws_cloudwatch_log_group.main", "create", "", `{"name": "main", "log_group_class": "` + class + `"}`, "", ""})
		return month
	}
	if standard, rare := kept("STANDARD"), kept("INFREQUENT_ACCESS"); standard == "0" || standard != rare {
		t.Errorf("1000 GB kept cost %s in the Standard class and %s in the Infrequent Access class, want one price", standard, rare)
	}
}
