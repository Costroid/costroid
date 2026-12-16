package estimate

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/prices"
)

// TestPremiumSSDv2PerformanceIsPricedFromTheTierAboveTheFreeBaseline prices
// the IOPS and throughput a Premium SSD v2 disk has above its free 3,000
// IOPS and 125 MB/s. Azure states each in two tiers, free from 0 and priced
// from the baseline, as the fixtures do: the mapping names the tier, and a
// mapping that names none leaves both parts out.
func TestPremiumSSDv2PerformanceIsPricedFromTheTierAboveTheFreeBaseline(t *testing.T) {
	f := newFixture(t)
	for meter, tier := range map[string]string{"Premium LRS Provisioned IOPS": "3000.0", "Premium LRS Provisioned Throughput (MBps)": "125"} {
		_, err := f.bundle.Lookup(prices.Query{
			Provider: "azure", Service: "Storage", Region: "westeurope", Class: prices.ClassOnDemand, At: estimatetest.At,
			Attributes: map[string]string{"productName": "Azure Premium SSD v2", "meterName": meter},
		})
		var refusal *prices.Refusal
		if !errors.As(err, &refusal) || refusal.Kind != prices.Ambiguous {
			t.Fatalf("%s with no tier gave %v, want two tiers to choose from", meter, err)
		}
		answer, err := f.bundle.Lookup(prices.Query{
			Provider: "azure", Service: "Storage", Region: "westeurope", Class: prices.ClassOnDemand, At: estimatetest.At, TierMinimum: strings.TrimSuffix(tier, ".0"),
			Attributes: map[string]string{"productName": "Azure Premium SSD v2", "meterName": meter},
		})
		if err != nil || answer.Row.QuantityTierMinimum != tier {
			t.Fatalf("%s from tier %s gave %v, %v", meter, tier, answer, err)
		}
	}

	dir := filepath.Join("testdata", "plans", "az-disk-typical")
	result := estimateOf(t, f, readPlan(t, dir), usageOf(t, dir))
	want := map[string]string{"premium ssd v2 iops": "/3000.0", "premium ssd v2 throughput": "/125"}
	for _, resource := range result.Resources {
		if resource.Address != "azurerm_managed_disk.v2" {
			continue
		}
		for _, left := range resource.LeftOut {
			if _, ok := want[left.Component]; ok {
				t.Errorf("%s is left out: %s", left.Component, left.Reason)
			}
		}
		for _, part := range resource.After {
			if end, ok := want[part.Component]; ok {
				if !strings.HasSuffix(part.SkuPriceID, end) || part.UnitPrice.Sign() <= 0 {
					t.Errorf("%s is priced from %s at %s, want the tier ending %s", part.Component, part.SkuPriceID, part.UnitPrice, end)
				}
				delete(want, part.Component)
			}
		}
	}
	if len(want) > 0 {
		t.Errorf("no priced part %v", want)
	}
}
