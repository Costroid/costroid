package estimate

import (
	"path/filepath"
	"testing"
	"time"
)

// TestADomainPaysForExtendedSupportUntilItEnds follows three versions through
// their Extended Support. Elasticsearch 7.4 paid by the normalized instance
// hour until November 7, 2026, then pays the price of its nodes again until
// November 7, 2027. Elasticsearch 5.6 pays by the normalized hour until
// November 7, 2028, and OpenSearch 2.11 starts to a year before that.
func TestADomainPaysForExtendedSupportUntilItEnds(t *testing.T) {
	f := newFixture(t)
	p, file := readGolden(t, filepath.Join("testdata", "plans", "search-typical"))
	const old, older, logs = "aws_opensearch_domain.old", "aws_opensearch_domain.older", "aws_opensearch_domain.logs"
	for _, c := range []struct {
		address      string
		year         int
		month        time.Month
		flat, again  string
		supportEnded bool
	}{
		{address: old, year: 2026, month: time.December, again: "1488 Hours"},
		{address: old, year: 2027, month: time.November, again: "288 Hours", supportEnded: true},
		{address: old, year: 2027, month: time.December, supportEnded: true},
		{address: older, year: 2027, month: time.December, flat: "14136 Hours"},
		{address: older, year: 2028, month: time.November, flat: "2736 Hours", supportEnded: true},
		{address: logs, year: 2027, month: time.October},
		{address: logs, year: 2028, month: time.January, flat: "35712 Hours"},
	} {
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: time.Date(c.year, c.month, 15, 12, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		parts := partsOf(result)
		for component, want := range map[string]string{"extended support": c.flat, "extended support data nodes": c.again} {
			if got := parts[c.address+" "+component]; got != want {
				t.Errorf("%s pays %q of %s in %s %d, want %q", c.address, got, component, c.month, c.year, want)
			}
		}
		if _, ended := leftOutOf(resourceOf(t, result, c.address))["support after extended support"]; ended != c.supportEnded {
			t.Errorf("%s names the end of Extended Support in %s %d: %t, want %t", c.address, c.month, c.year, ended, c.supportEnded)
		}
	}
}

// TestAGp3VolumePaysPastWhatItsSizeIncludes holds the steps of what a gp3
// volume includes: 125 MiB/s up to 170 GiB, then 250 MiB/s for every 3 TiB,
// and 3,000 IOPS up to 1,024 GiB, then 3 for each GiB.
func TestAGp3VolumePaysPastWhatItsSizeIncludes(t *testing.T) {
	const address = "aws_opensearch_domain.vectors"
	for _, c := range []struct {
		size, iops, throughput int
		paidIOPS, paidSpeed    string
	}{
		{size: 170, iops: 3000, throughput: 125},
		{size: 170, iops: 3001, throughput: 126, paidIOPS: "2 IOPS-Months complete", paidSpeed: "2 MiBps-Months complete"},
		{size: 171, iops: 3000, throughput: 250},
		{size: 171, iops: 3001, throughput: 251, paidIOPS: "2 IOPS-Months complete", paidSpeed: "2 MiBps-Months complete"},
		{size: 1024, iops: 3001, throughput: 250, paidIOPS: "2 IOPS-Months complete"},
		{size: 1025, iops: 3076, throughput: 250, paidIOPS: "2 IOPS-Months complete"},
		{size: 3072, iops: 9216, throughput: 251, paidSpeed: "2 MiBps-Months complete"},
		{size: 3073, iops: 9220, throughput: 501, paidIOPS: "2 IOPS-Months complete", paidSpeed: "2 MiBps-Months complete"},
	} {
		parts, _ := azureParts(t, "search-typical", sqlEdit(address, map[string]any{"ebs_options": []any{map[string]any{
			"ebs_enabled": true, "volume_type": "gp3", "volume_size": c.size, "iops": c.iops, "throughput": c.throughput,
		}}}))
		if got := parts[address+" gp3 iops"]; got != c.paidIOPS {
			t.Errorf("%d IOPS on %d GiB pay for %q, want %q", c.iops, c.size, got, c.paidIOPS)
		}
		if got := parts[address+" gp3 throughput"]; got != c.paidSpeed {
			t.Errorf("%d MiB/s on %d GiB pay for %q, want %q", c.throughput, c.size, got, c.paidSpeed)
		}
	}
}
