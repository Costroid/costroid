package estimate

import (
	"path/filepath"
	"testing"
	"time"
)

// TestDocumentDBPaysForExtendedSupportFromTheDayItStarts follows version 3.6
// through its Extended Support, billed for each of an instance's vCPUs: it
// starts on 31 March 2026, its third year's price on 31 March 2028, and it
// ends with 30 March 2029.
func TestDocumentDBPaysForExtendedSupportFromTheDayItStarts(t *testing.T) {
	f := newFixture(t)
	p, file := readGolden(t, filepath.Join("testdata", "plans", "documentdb-typical"))
	const old, app = "aws_docdb_cluster_instance.old", "aws_docdb_cluster_instance.app[0]"
	for _, c := range []struct {
		address         string
		year            int
		month           time.Month
		early, late     string
		supportHasEnded bool
	}{
		{address: old, year: 2026, month: time.December, early: "5952 vCPU-Hours"},
		{address: old, year: 2028, month: time.March, early: "5760 vCPU-Hours", late: "192 vCPU-Hours"},
		{address: old, year: 2028, month: time.April, late: "5760 vCPU-Hours"},
		{address: old, year: 2029, month: time.March, late: "5760 vCPU-Hours", supportHasEnded: true},
		{address: old, year: 2029, month: time.April, supportHasEnded: true},
		{address: app, year: 2028, month: time.April},
	} {
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: time.Date(c.year, c.month, 15, 12, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		parts := partsOf(result)
		for component, want := range map[string]string{"extended support": c.early, "extended support year 3": c.late} {
			if got := parts[c.address+" "+component]; got != want {
				t.Errorf("%s pays %q of %s in %s %d, want %q", c.address, got, component, c.month, c.year, want)
			}
		}
		if _, ended := leftOutOf(resourceOf(t, result, c.address))["support after extended support"]; ended != c.supportHasEnded {
			t.Errorf("%s names the end of Extended Support in %s %d: %t, want %t", c.address, c.month, c.year, ended, c.supportHasEnded)
		}
	}
}
