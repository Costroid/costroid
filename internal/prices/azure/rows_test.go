package azure

import (
	"testing"

	"github.com/Costroid/costroid/internal/prices"
)

// TestATierEndsWhereTheNextLargerOneStarts reads tiers in the order a page may
// state them, which is not by size: 1000 comes before 200 as text. The last
// tier has no end, and neither has the one tier of another SKU.
func TestATierEndsWhereTheNextLargerOneStarts(t *testing.T) {
	rows := []prices.Row{
		{SkuId: "two", QuantityTierMinimum: "5"}, {SkuId: "two", QuantityTierMinimum: "0"},
		{SkuId: "three", QuantityTierMinimum: "1000"}, {SkuId: "three", QuantityTierMinimum: "0"}, {SkuId: "three", QuantityTierMinimum: "200"},
		{SkuId: "one", QuantityTierMinimum: "0"},
	}
	setTierMaximums(rows)
	for i, want := range []string{"", "5", "", "200", "1000", ""} {
		got := ""
		if rows[i].QuantityTierMaximum != nil {
			got = *rows[i].QuantityTierMaximum
		}
		if got != want {
			t.Errorf("%s from %s ends at %q, want %q", rows[i].SkuId, rows[i].QuantityTierMinimum, got, want)
		}
	}
}
