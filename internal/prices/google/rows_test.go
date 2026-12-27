package google

import (
	"strings"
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

// TestASKUIsReadForEveryPlaceItIsSoldIn reads SKUs for a build of two regions.
// A SKU of several regions is one name for all of them, and is read when one
// of the regions is asked for, or its own name.
func TestASKUIsReadForEveryPlaceItIsSoldIn(t *testing.T) {
	asked := map[string]bool{"europe-west3": true, "me-west1": true, "asia": true}
	for name, check := range map[string]struct {
		kind             string
		regions, service []string
		want             string
	}{
		"everywhere":                      {"GLOBAL", nil, []string{"global"}, "global"},
		"one region asked for":            {"REGIONAL", []string{"europe-west3"}, []string{"europe-west3"}, "europe-west3"},
		"two regions, one asked for":      {"REGIONAL", []string{"us-east1", "me-west1"}, []string{"us-east1", "me-west1"}, "me-west1"},
		"two regions, both asked for":     {"REGIONAL", []string{"me-west1", "europe-west3"}, nil, "europe-west3 me-west1"},
		"a multi-region with one of them": {"MULTI_REGIONAL", []string{"europe-west1", "europe-west3"}, []string{"europe"}, "europe"},
		"a multi-region by its name":      {"MULTI_REGIONAL", nil, []string{"asia"}, "asia"},
		"a multi-region with none":        {"MULTI_REGIONAL", []string{"us-east1"}, []string{"us"}, ""},
		"a multi-region with no name":     {"MULTI_REGIONAL", []string{"europe-west3"}, nil, ""},
		"no taxonomy":                     {"", nil, []string{"us-east1", "me-west1"}, "me-west1"},
	} {
		var s sku
		s.GeoTaxonomy.Type, s.GeoTaxonomy.Regions, s.ServiceRegions = check.kind, check.regions, check.service
		if got := strings.Join(placesOf(s, asked), " "); got != check.want {
			t.Errorf("%s: %q, want %q", name, got, check.want)
		}
	}
}
