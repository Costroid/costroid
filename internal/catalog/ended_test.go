package catalog

import (
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Costroid/costroid/internal/focus"
)

// endingSheet is an OpenAI sheet dated 2026-11-21. Model ends' standard price
// is a promotion that ends on 2026-12-01, after an earlier price that ended
// on 2026-11-25, with no row after it; its fast tier prices cache reads as a
// multiple of its fast input price, which ends on 2026-12-01 too. Model steps'
// price ends on 2026-12-01 and its next price starts that day; the next one
// comes first, so row order cannot pass a test. Model later's only price
// starts on 2027-01-01. Model gone's only price ended on 2026-11-15, before
// the sheet's date. A data residency multiplier of 1.1 in region us applies to
// ends and steps.
const endingSheet = `{"Provider":"openai","ServiceProviderName":"OpenAI","SheetDate":"2026-11-21","rows":[
{"RowType":"unit_price","SkuPriceId":"openai:ends:global:standard:all:output:first","ModelId":"ends","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"8","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":"2026-11-25"},
{"RowType":"unit_price","SkuPriceId":"openai:ends:global:standard:all:output","ModelId":"ends","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"10","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-25","EffectiveEnd":"2026-12-01"},
{"RowType":"unit_price","SkuPriceId":"openai:ends:global:fast:all:input_uncached","ModelId":"ends","RegionId":"global","ServiceTier":"fast","TokenClass":"input_uncached","ListUnitPrice":"4","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":"2026-12-01"},
{"RowType":"multiplier","SkuPriceId":"openai:prompt-cache:cache_read","ModifierKind":"prompt_cache","Multiplier":"0.1","AppliesToTokenClasses":["cache_read"],"RegionId":"global","EffectiveStart":"2026-11-01","EffectiveEnd":null},
{"RowType":"unit_price","SkuPriceId":"openai:steps:global:standard:all:output:from-2026-12-01","ModelId":"steps","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"12","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-12-01","EffectiveEnd":null},
{"RowType":"unit_price","SkuPriceId":"openai:steps:global:standard:all:output","ModelId":"steps","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"10","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":"2026-12-01"},
{"RowType":"unit_price","SkuPriceId":"openai:gone:global:standard:all:output","ModelId":"gone","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"10","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":"2026-11-15"},
{"RowType":"unit_price","SkuPriceId":"openai:later:global:standard:all:output","ModelId":"later","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"10","PricingUnit":"1000000 Tokens","EffectiveStart":"2027-01-01","EffectiveEnd":null},
{"RowType":"multiplier","SkuPriceId":"openai:multiplier:data-residency-us","ModifierKind":"data_residency","Multiplier":"1.1","AppliesToModels":["ends","steps"],"RegionId":"us","EffectiveStart":"2026-11-01","EffectiveEnd":null},
{"RowType":"fallback","SkuPriceId":"openai:fallback:output","TokenClass":"output","ListUnitPrice":"600","PricingUnit":"1000000 Tokens","FallbackBasis":"openai:x:global:standard:all:output","EffectiveStart":"2026-11-01","EffectiveEnd":null},
{"RowType":"fallback","SkuPriceId":"openai:fallback:cache_read","TokenClass":"cache_read","ListUnitPrice":"12","PricingUnit":"1000000 Tokens","FallbackBasis":"openai:x:global:standard:all:cache_read","EffectiveStart":"2026-11-01","EffectiveEnd":null}]}`

func endingCatalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := Parse("0.0.1", fstest.MapFS{"openai-2026-11-21.json": {Data: []byte(endingSheet)}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func day(t *testing.T, text string) time.Time {
	t.Helper()
	at, err := time.Parse(dayLayout, text)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// TestAnEndedPriceSaysTheDayItEnded holds the day a fallback price carries:
// the day the last of the sheet's rows for the model, tier and class ended,
// on that day and after it. Before it, the model's own row prices it. A model
// the sheet never names, a price that steps to a new row, and a price that has
// not started carry no day: none of them is a price that ended. A price that
// ended before the sheet's date carries its day like any other. The figure is
// the fallback's either way.
func TestAnEndedPriceSaysTheDayItEnded(t *testing.T) {
	c := endingCatalog(t)
	cases := []struct {
		name, model, tier, on string
		class                 focus.TokenClass
		price, endedOn        string
		fallback              bool
	}{
		{"the last day of the price", "ends", TierStandard, "2026-11-30", focus.Output, "10", "", false},
		{"the day it ended", "ends", TierStandard, "2026-12-01", focus.Output, "600", "2026-12-01", true},
		{"a later day", "ends", TierStandard, "2027-03-01", focus.Output, "600", "2026-12-01", true},
		{"a composed fast price, the last day", "ends", TierFast, "2026-11-30", focus.CacheRead, "0.4", "", false},
		{"a composed fast price, ended", "ends", TierFast, "2026-12-01", focus.CacheRead, "12", "2026-12-01", true},
		{"a model the sheet never names", "unknown", TierStandard, "2026-12-01", focus.Output, "600", "", true},
		{"a price that steps to a new row", "steps", TierStandard, "2026-12-01", focus.Output, "12", "", false},
		{"a price that has not started", "later", TierStandard, "2026-12-01", focus.Output, "600", "", true},
		{"a price that ended before the sheet's date", "gone", TierStandard, "2026-11-30", focus.Output, "600", "2026-11-15", true},
	}
	for _, tc := range cases {
		q := query("openai", tc.model, tc.class)
		q.ServiceTier, q.At = tc.tier, day(t, tc.on)
		got, err := c.Lookup(q)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got.Fallback != tc.fallback || got.EndedOn != tc.endedOn || got.ListUnitPrice.String() != tc.price {
			t.Errorf("%s: %s at %s, fallback %t, ended on %q; want %s, fallback %t, ended on %q", tc.name, got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.EndedOn, tc.price, tc.fallback, tc.endedOn)
		}
	}
}

// TestARegionalRequestEndsWhenItsGlobalPriceDoes holds why the ended day is
// read from the global rows alone. No sheet states a regional unit price: a
// request in a region is priced at the model's global row times the region's
// data residency multiplier, so it reaches the fallback only when no global
// row holds, and never while a live global row exists. In region us, ends is
// priced at its own row times 1.1 on its last day, and at the fallback, with
// the day its global price ended, from that day; steps, whose global price
// steps to a new row, is priced at that row times 1.1 and never ends.
func TestARegionalRequestEndsWhenItsGlobalPriceDoes(t *testing.T) {
	c := endingCatalog(t)
	cases := []struct {
		model, on, price, endedOn string
		fallback                  bool
	}{
		{"ends", "2026-11-30", "11", "", false},
		{"ends", "2026-12-01", "660", "2026-12-01", true},
		{"steps", "2026-12-01", "13.2", "", false},
	}
	for _, tc := range cases {
		q := query("openai", tc.model, focus.Output)
		q.Region, q.At = "us", day(t, tc.on)
		got, err := c.Lookup(q)
		if err != nil {
			t.Fatalf("%s on %s: %v", tc.model, tc.on, err)
		}
		if got.Fallback != tc.fallback || got.EndedOn != tc.endedOn || got.ListUnitPrice.String() != tc.price || got.ResidencyMultiplier == nil {
			t.Errorf("%s in us on %s: %s at %s, fallback %t, ended on %q, multiplier %v; want %s, fallback %t, ended on %q", tc.model, tc.on, got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.EndedOn, got.ResidencyMultiplier, tc.price, tc.fallback, tc.endedOn)
		}
	}
	for _, version := range embeddedVersions(t) {
		for provider, s := range embedded(t, version).sheets {
			for i := range s.Rows {
				if r := &s.Rows[i]; r.RowType == "unit_price" && r.RegionID != RegionGlobal {
					t.Errorf("release %s, %s: %s states region %s; the lookup reads global unit prices alone", version, provider, r.SkuPriceID, r.RegionID)
				}
			}
		}
	}
}

// TestEndedNamesEachModelNoRowPricesAnyLonger holds the list doctor and
// version read: a model whose every price ended by the day asked, the last of
// them after its sheet's date, with the day the last one ended. A model whose
// price steps to a new row, whose price has not started, or whose prices had
// all ended by the sheet's date is not on it. On the default release, 0.4.6,
// read on 2026-12-06, no model is on it before 2027-01-01: GPT-5.6 Sol's price
// on Cursor ended on 2026-11-22, by the sheet's date; Gemini 4 Argon's on
// GitHub Copilot ended on 2026-12-01 and priced again from 2026-12-03; Claude
// Opus 4.8 on GitHub Copilot keeps its standard price when its fast mode ends
// on 2026-12-02; and Gemini 4 Argon on Google keeps its other tiers' prices
// when its Contributor tier ends on 2026-12-15. On 2027-01-01 seven OpenAI
// models' and Gemini 3.8 Flash's on GitHub Copilot end.
func TestEndedNamesEachModelNoRowPricesAnyLonger(t *testing.T) {
	c := endingCatalog(t)
	for on, want := range map[string][]Ended{
		"2026-11-30": nil,
		"2026-12-01": {{Provider: "openai", ServiceProviderName: "OpenAI", Model: "ends", On: "2026-12-01"}},
		"2027-03-01": {{Provider: "openai", ServiceProviderName: "OpenAI", Model: "ends", On: "2026-12-01"}},
	} {
		if got := c.Ended(day(t, on)); !slices.Equal(got, want) {
			t.Errorf("%s: %+v, want %+v", on, got, want)
		}
	}
	release := pinned(t)
	if release.Version() != "0.4.6" {
		t.Fatalf("the days of this test are catalog 0.4.6's, and the binary carries %s: state the new catalog's", release.Version())
	}
	newYear := func(provider, name, model string) Ended {
		return Ended{Provider: provider, ServiceProviderName: name, Model: model, On: "2027-01-01"}
	}
	for on, want := range map[string][]Ended{
		"2026-11-21": nil,
		"2026-11-22": nil,
		"2026-12-01": nil,
		"2026-12-02": nil,
		"2026-12-03": nil,
		"2026-12-06": nil,
		"2026-12-15": nil,
		"2026-12-31": nil,
		"2027-01-01": {
			newYear("github-copilot", "GitHub", "gemini-3.8-flash"),
			newYear("openai", "OpenAI", "gpt-6-astra-healthcare"),
			newYear("openai", "OpenAI", "gpt-6-astra-law"),
			newYear("openai", "OpenAI", "gpt-6-rosalind"),
			newYear("openai", "OpenAI", "gpt-6.1-sol-healthcare"),
			newYear("openai", "OpenAI", "gpt-6.2-astra-healthcare"),
			newYear("openai", "OpenAI", "gpt-6.2-astra-law"),
			newYear("openai", "OpenAI", "gpt-6.2-sol-healthcare"),
		},
	} {
		if got := release.Ended(day(t, on)); !slices.Equal(got, want) {
			t.Errorf("catalog 0.4.6 on %s: %+v, want %+v", on, got, want)
		}
	}
}
