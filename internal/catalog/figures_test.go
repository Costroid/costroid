package catalog

import (
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// TestTheFallbackTakesTheLargestMultiplierOfItsRegion prices a model no sheet
// names in a region with three multipliers. The dearest price is 600 a
// million, and 1.3 is the largest multiplier: 780. The multiplier of another
// region, 2, is none of its.
func TestTheFallbackTakesTheLargestMultiplierOfItsRegion(t *testing.T) {
	c := lineCatalog(t)
	s := c.sheets["openai"]
	in := func(region, factor string, models ...string) row {
		return row{RowType: "multiplier", SkuPriceID: "openai:" + region + ":" + factor, ModifierKind: "data_residency", RegionID: region, Multiplier: factor, AppliesToModels: models}
	}
	s.Rows = append(s.Rows, in("us", "1.1"), in("us", "1.3", "gpt-6-sol"), in("us", "1.2", "gpt-5.5-pro"), in("eu", "2"))
	for _, want := range []struct{ model, region, price, factor string }{
		{"another", "us", "780", "1.3"},
		{"another", "eu", "1200", "2"},
		{"another", "ap", "600", ""},
		// The sheet names this model, so the multipliers of other models are
		// none of its.
		{"gpt-6-astra", "us", "660", "1.1"},
	} {
		got, err := c.Lookup(Query{Provider: "openai", Model: want.model, Class: focus.Output, ServiceTier: "batch", Region: want.region, At: mustDay(t, "2026-12-10")})
		if err != nil {
			t.Fatal(err)
		}
		factor := ""
		if got.ResidencyMultiplier != nil {
			factor = got.ResidencyMultiplier.String()
		}
		if !got.Fallback || got.ListUnitPrice.Cmp(decimal.MustParse(want.price)) != 0 || factor != want.factor {
			t.Errorf("%s in %s: %s times %q, fallback %t; want %s times %q", want.model, want.region, got.ListUnitPrice, factor, got.Fallback, want.price, want.factor)
		}
	}
}

// TestACachePriceCountsOnlyWhileItHolds asks of a model whose cache price
// ended, and of one no unit price names, which the fallback prices.
func TestACachePriceCountsOnlyWhileItHolds(t *testing.T) {
	c := lineCatalog(t)
	s := c.sheets["openai"]
	ended := "2026-12-20"
	s.Rows = append(s.Rows, row{RowType: "unit_price", SkuPriceID: "read", ModelID: "gpt-6-sol", TokenClass: "cache_read", ServiceTier: TierStandard, RegionID: RegionGlobal, ListUnitPrice: "1", EffectiveStart: "2026-12-01", EffectiveEnd: &ended})
	for _, want := range []struct {
		model, day string
		priced     bool
	}{
		{"gpt-6-sol", "2026-12-19", true}, {"gpt-6-sol", "2026-12-20", false}, {"gpt-6-astra", "2026-12-19", false}, {"", "2026-12-19", false},
	} {
		if got := c.PricesCache("openai", want.model, mustDay(t, want.day)); got != want.priced {
			t.Errorf("a cache of %q is priced on %s: %t, want %t", want.model, want.day, got, want.priced)
		}
	}
	s.Rows = append(s.Rows, row{RowType: "fallback", SkuPriceID: "fallback read", TokenClass: "cache_read", ListUnitPrice: "9", EffectiveStart: "2026-12-05"})
	for day, priced := range map[string]bool{"2026-12-05": true, "2026-11-30": false} {
		if got := c.PricesCache("openai", "", mustDay(t, day)); got != priced {
			t.Errorf("the fallback prices a cache on %s: %t, want %t", day, got, priced)
		}
	}
	if c.PricesCache("openai", "another", mustDay(t, "2026-12-05")) {
		t.Error("the fallback's cache price counts for a model that is named")
	}
}

// TestAnEarlierVersionIsReadOnTheSheetNamed finds a version before the model
// on the sheet its name states, and on any sheet where it states none.
func TestAnEarlierVersionIsReadOnTheSheetNamed(t *testing.T) {
	c := lineCatalog(t)
	c.sheets["anthropic"] = &sheet{Provider: "anthropic"}
	for model, earlier := range map[string]bool{
		"gpt-6.3-astra": true, "openai/gpt-6.3-astra": true, "anthropic/gpt-6.3-astra": false, "none/gpt-6.3-astra": false,
		"gpt-6.2-astra": false, "openai/gpt-6.2-astra": false, "gpt-5.9-astra": false,
	} {
		if got := c.Earlier(model); got != earlier {
			t.Errorf("%s has an earlier version priced: %t, want %t", model, got, earlier)
		}
	}
}

// TestAModelThatEndsOnTheSheetsDayIsNotNamed names a model whose last price
// ended after the day of its sheet, and leaves out one that ended on it.
func TestAModelThatEndsOnTheSheetsDayIsNotNamed(t *testing.T) {
	c := lineCatalog(t)
	s := c.sheets["openai"]
	at := mustDay(t, "2026-12-25")
	if got := c.Ended(at); len(got) != 1 || got[0].Model != "gpt-6.1-sol" || got[0].On != "2026-12-20" {
		t.Errorf("ended %+v, want gpt-6.1-sol on 2026-12-20", got)
	}
	s.SheetDate = "2026-12-20"
	if got := c.Ended(at); len(got) != 0 {
		t.Errorf("ended %+v, want none", got)
	}
}
