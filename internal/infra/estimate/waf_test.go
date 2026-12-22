package estimate

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestAWebACLHasNoPriceOnceAWSChangesWhatItBills prices the web ACLs of a
// plan in the last month AWS bills web ACLs and rules, and in the first in
// which it bills the resources they protect, at prices no file states yet.
func TestAWebACLHasNoPriceOnceAWSChangesWhatItBills(t *testing.T) {
	f := newFixture(t)
	p, file := readGolden(t, filepath.Join("testdata", "plans", "firewalls-typical"))
	for _, c := range []struct {
		month  time.Month
		priced bool
	}{{month: time.January, priced: true}, {month: time.February}} {
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: time.Date(2027, c.month, 15, 12, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		for _, address := range []string{"aws_wafv2_web_acl.shop", "aws_wafv2_rule_group.ours", "aws_wafv2_web_acl_rule.alone", "aws_wafv2_web_acl_rule_group_association.bots"} {
			resource := resourceOf(t, result, address)
			if priced := len(resource.After) > 0; priced != c.priced {
				t.Errorf("%s has %d prices in %s 2027", address, len(resource.After), c.month)
			}
			if _, named := leftOutOf(resource)["prices from february 2027"]; named == c.priced {
				t.Errorf("%s names the new prices in %s 2027: %t", address, c.month, named)
			}
		}
	}
}

// TestAWebACLsRequestsHaveThePriceOfItsCapacity holds the step of each 500
// WCUs past the 1,500 the base price covers.
func TestAWebACLsRequestsHaveThePriceOfItsCapacity(t *testing.T) {
	f := newFixture(t)
	p, _ := readGolden(t, filepath.Join("testdata", "plans", "firewalls-typical"))
	const address = "aws_wafv2_web_acl.app"
	for _, c := range []struct {
		capacity, price string
	}{
		{capacity: "1500", price: "WFSKU0002"},
		{capacity: "1501", price: "WFSKU0003"},
		{capacity: "2000", price: "WFSKU0003"},
		{capacity: "4501", price: "WFSKU0004"},
		{capacity: "5000", price: "WFSKU0004"},
		{capacity: "2001"},
		{capacity: "4500"},
	} {
		file, err := usage.Parse([]byte("version: 1\nresources:\n  " + address + ":\n    requests: 1000000\n    capacity_units: " + c.capacity + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: time.Date(2026, time.December, 15, 12, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, part := range resourceOf(t, result, address).After {
			if part.Component == "requests" {
				got = part.SkuID
			}
		}
		if got != c.price {
			t.Errorf("requests of %s WCUs have the price %q, want %q", c.capacity, got, c.price)
		}
	}
}
