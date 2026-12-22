package estimate

import (
	"path/filepath"
	"testing"
	"time"
)

// TestACachePaysForExtendedSupportFromTheDayItStarts follows Redis OSS 5 and
// 6 through their Extended Support: version 5's starts in February 2026, its
// third year's price in February 2028, and it ends with January 2029; version
// 6's starts a year after.
func TestACachePaysForExtendedSupportFromTheDayItStarts(t *testing.T) {
	f := newFixture(t)
	p, file := readGolden(t, filepath.Join("testdata", "plans", "cache-typical"))
	const five, reader, six = "aws_elasticache_replication_group.old", "aws_elasticache_cluster.reader", "aws_elasticache_replication_group.six"
	for _, c := range []struct {
		address         string
		year            int
		month           time.Month
		early, late     string
		supportHasEnded bool
	}{
		{address: five, year: 2026, month: time.December, early: "1488 Hours"},
		{address: five, year: 2028, month: time.January, early: "1488 Hours"},
		{address: five, year: 2028, month: time.February, late: "1392 Hours"},
		{address: five, year: 2029, month: time.January, late: "1488 Hours"},
		{address: five, year: 2029, month: time.February, supportHasEnded: true},
		{address: reader, year: 2028, month: time.February, late: "696 Hours"},
		{address: reader, year: 2029, month: time.February, supportHasEnded: true},
		{address: six, year: 2027, month: time.January},
		{address: six, year: 2027, month: time.February, early: "672 Hours"},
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
