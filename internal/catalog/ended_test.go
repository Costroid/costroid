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
// all ended by the sheet's date is not on it. On release 0.4.6, read
// on 2026-12-06, no model is on it before 2027-01-01: GPT-5.6 Sol's price
// on Cursor ended on 2026-11-22, by the sheet's date; Gemini 4 Argon's on
// GitHub Copilot ended on 2026-12-01 and priced again from 2026-12-03; and
// Claude Opus 4.8 on GitHub Copilot keeps its standard price when its fast
// mode ends on 2026-12-02. Gemini 4 Argon on Google keeps its other tiers'
// prices when its contributor tier ends on 2026-12-15, so that tier alone is
// on it from that day. On 2027-01-01 seven OpenAI models' and Gemini 3.8
// Flash's on GitHub Copilot end. On the default release, 0.4.8, read on
// 2026-12-21, Gemini 3.8 Flash's on GitHub Copilot ends on 2027-01-01 and
// GPT-6.3 Astra Law's on OpenAI on 2027-04-01, and nothing else is on it.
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
	release := embedded(t, "0.4.6")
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
		"2026-12-15": {argonContributor},
		"2026-12-31": {argonContributor},
		"2027-01-01": {
			newYear("github-copilot", "GitHub", "gemini-3.8-flash"),
			argonContributor,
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
	latest := pinned(t)
	if latest.Version() != "0.4.8" {
		t.Fatalf("the last days of this test are catalog 0.4.8's, and the binary carries %s: state the new catalog's", latest.Version())
	}
	flash := newYear("github-copilot", "GitHub", "gemini-3.8-flash")
	for on, want := range map[string][]Ended{
		"2026-12-15": nil,
		"2026-12-21": nil,
		"2026-12-31": nil,
		"2027-01-01": {flash},
		"2027-03-31": {flash},
		"2027-04-01": {flash, {Provider: "openai", ServiceProviderName: "OpenAI", Model: "gpt-6.3-astra-law", On: "2027-04-01"}},
	} {
		if got := latest.Ended(day(t, on)); !slices.Equal(got, want) {
			t.Errorf("catalog 0.4.8 on %s: %+v, want %+v", on, got, want)
		}
	}
}

// argonContributor is Gemini 4 Argon's contributor tier on Google in catalog
// 0.4.6, whose every price ends on 2026-12-15 while the model's standard,
// batch, flex and priority prices hold.
var argonContributor = Ended{Provider: "google", ServiceProviderName: "Google", Model: "gemini-4-argon", ServiceTier: "contributor", On: "2026-12-15"}

// tierSheet is an OpenAI sheet dated 2026-12-01. Model keeps has an open
// standard price, and its contributor tier's two prices end on 2026-12-08 and
// 2026-12-10. Model both's standard price ends on 2026-12-10 and its fast
// price on 2026-12-20. Model returns has an open standard price, and its
// batch price ends on 2026-12-05 and starts again on 2026-12-08. Model early
// has an open standard price, and its fast price ended on 2026-11-25, before
// the sheet's date.
const tierSheet = `{"Provider":"openai","ServiceProviderName":"OpenAI","SheetDate":"2026-12-01","rows":[
{"RowType":"unit_price","SkuPriceId":"openai:keeps:global:standard:all:output","ModelId":"keeps","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"10","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":null},
{"RowType":"unit_price","SkuPriceId":"openai:keeps:global:contributor:all:output","ModelId":"keeps","RegionId":"global","ServiceTier":"contributor","TokenClass":"output","ListUnitPrice":"5","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":"2026-12-10"},
{"RowType":"unit_price","SkuPriceId":"openai:keeps:global:contributor:all:input_uncached","ModelId":"keeps","RegionId":"global","ServiceTier":"contributor","TokenClass":"input_uncached","ListUnitPrice":"1","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":"2026-12-08"},
{"RowType":"unit_price","SkuPriceId":"openai:both:global:standard:all:output","ModelId":"both","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"10","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":"2026-12-10"},
{"RowType":"unit_price","SkuPriceId":"openai:both:global:fast:all:output","ModelId":"both","RegionId":"global","ServiceTier":"fast","TokenClass":"output","ListUnitPrice":"20","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":"2026-12-20"},
{"RowType":"unit_price","SkuPriceId":"openai:returns:global:standard:all:output","ModelId":"returns","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"10","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":null},
{"RowType":"unit_price","SkuPriceId":"openai:returns:global:batch:all:output","ModelId":"returns","RegionId":"global","ServiceTier":"batch","TokenClass":"output","ListUnitPrice":"5","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":"2026-12-05"},
{"RowType":"unit_price","SkuPriceId":"openai:returns:global:batch:all:output:from-2026-12-08","ModelId":"returns","RegionId":"global","ServiceTier":"batch","TokenClass":"output","ListUnitPrice":"6","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-12-08","EffectiveEnd":null},
{"RowType":"unit_price","SkuPriceId":"openai:early:global:standard:all:output","ModelId":"early","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"10","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":null},
{"RowType":"unit_price","SkuPriceId":"openai:early:global:fast:all:output","ModelId":"early","RegionId":"global","ServiceTier":"fast","TokenClass":"output","ListUnitPrice":"20","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01","EffectiveEnd":"2026-11-25"},
{"RowType":"fallback","SkuPriceId":"openai:fallback:output","TokenClass":"output","ListUnitPrice":"600","PricingUnit":"1000000 Tokens","FallbackBasis":"openai:x:global:standard:all:output","EffectiveStart":"2026-11-01","EffectiveEnd":null},
{"RowType":"fallback","SkuPriceId":"openai:fallback:input_uncached","TokenClass":"input_uncached","ListUnitPrice":"60","PricingUnit":"1000000 Tokens","FallbackBasis":"openai:x:global:standard:all:input_uncached","EffectiveStart":"2026-11-01","EffectiveEnd":null}]}`

func tierCatalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := Parse("0.0.1", fstest.MapFS{"openai-2026-12-01.json": {Data: []byte(tierSheet)}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// endedTier is the tier of a model on tierSheet whose every price ended.
func endedTier(model, tier, on string) Ended {
	return Ended{Provider: "openai", ServiceProviderName: "OpenAI", Model: model, ServiceTier: tier, On: on}
}

// TestATierThatLapsesWhileItsModelKeepsOtherPricesIsNamed holds the list's
// entry for a service tier: when every price of a model in one tier ended by
// the day asked, the last of them after the sheet's date, with no later price
// in that tier, while a price of the model in another tier has not ended, the
// tier is listed with the day its last price ended. Before that day it is
// not. A tier whose price starts again after a gap has a later price, and is
// not listed. On catalog 0.4.6, Gemini 4 Argon's contributor tier on Google
// is listed from 2026-12-15, the day a request in that tier first prices at
// the fallback with that day as its ended day, and it is still listed on
// 2027-01-01 beside the eight models whose every price ends that day. Its
// standard tier prices at its own row on both sides of the day.
func TestATierThatLapsesWhileItsModelKeepsOtherPricesIsNamed(t *testing.T) {
	c := tierCatalog(t)
	for on, want := range map[string][]Ended{
		"2026-12-07": nil,
		"2026-12-09": nil,
		"2026-12-10": {endedTier("both", "standard", "2026-12-10"), endedTier("keeps", "contributor", "2026-12-10")},
		"2026-12-19": {endedTier("both", "standard", "2026-12-10"), endedTier("keeps", "contributor", "2026-12-10")},
	} {
		if got := c.Ended(day(t, on)); !slices.Equal(got, want) {
			t.Errorf("%s: %+v, want %+v", on, got, want)
		}
	}
	release := embedded(t, "0.4.6")
	for on, want := range map[string][]Ended{"2026-12-14": nil, "2026-12-15": {argonContributor}, "2026-12-31": {argonContributor}, "2027-01-01": {argonContributor}} {
		got := release.Ended(day(t, on))
		var argon []Ended
		for _, ended := range got {
			if ended.Model == argonContributor.Model {
				argon = append(argon, ended)
			}
		}
		if !slices.Equal(argon, want) {
			t.Errorf("catalog 0.4.6 on %s lists %+v for gemini-4-argon, want %+v", on, argon, want)
		}
		if on == "2027-01-01" && (len(got) != 9 || got[1] != argonContributor) {
			t.Errorf("catalog 0.4.6 on 2027-01-01: %+v, want the eight models that end that day with gemini-4-argon's contributor tier second", got)
		}
		endedOn := ""
		if want != nil {
			endedOn = argonContributor.On
		}
		for _, class := range []focus.TokenClass{focus.InputUncached, focus.Output, focus.CacheRead} {
			q := query("google", argonContributor.Model, class)
			q.At = day(t, on)
			standard, err := release.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			q.ServiceTier = argonContributor.ServiceTier
			contributor, err := release.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if standard.Fallback || contributor.Fallback != (want != nil) || contributor.EndedOn != endedOn {
				t.Errorf("catalog 0.4.6 on %s, %s: standard %s, contributor %s ended on %q; want standard at its own row, and contributor at its own row through 2026-12-14 and at the fallback ended on 2026-12-15 from that day", on, class, standard.SkuPriceID, contributor.SkuPriceID, contributor.EndedOn)
			}
		}
	}
}

// TestATierThatEndedByItsSheetsDateIsNotNamed holds the tiers the list leaves
// out: a tier whose every price had ended by its sheet's date was known when
// the release was built. On tierSheet, early's fast price ended on
// 2026-11-25. On catalog 0.4.6, read on 2026-12-06, Claude Opus 4.8's fast
// mode on Anthropic ended on 2026-12-01 and on GitHub Copilot on 2026-12-02,
// and a fast request to either prices at the fallback with that day while its
// standard price holds; neither is listed on any day. In every release the
// binary carries, Gemini 4 Argon's contributor tier in 0.4.6 is the only tier
// listed on any day.
func TestATierThatEndedByItsSheetsDateIsNotNamed(t *testing.T) {
	c := tierCatalog(t)
	for _, on := range []string{"2026-12-01", "2026-12-10", "2027-03-01"} {
		for _, ended := range c.Ended(day(t, on)) {
			if ended.Model == "early" {
				t.Errorf("%s: lists %+v, whose price ended before the sheet's date", on, ended)
			}
		}
	}
	release := embedded(t, "0.4.6")
	fastModes := []struct{ provider, model, endedOn string }{
		{"anthropic", "claude-opus-4-8", "2026-12-01"},
		{"github-copilot", "claude-opus-4.8", "2026-12-02"},
	}
	for _, mode := range fastModes {
		q := query(mode.provider, mode.model, focus.Output)
		q.At = day(t, "2026-12-06")
		standard, err := release.Lookup(q)
		if err != nil {
			t.Fatal(err)
		}
		q.ServiceTier = TierFast
		fast, err := release.Lookup(q)
		if err != nil {
			t.Fatal(err)
		}
		if standard.Fallback || !fast.Fallback || fast.EndedOn != mode.endedOn {
			t.Errorf("%s %s on 2026-12-06: standard %s, fast %s ended on %q; want the standard row and the fast fallback ended on %s", mode.provider, mode.model, standard.SkuPriceID, fast.SkuPriceID, fast.EndedOn, mode.endedOn)
		}
	}
	for _, on := range []string{"2026-12-02", "2026-12-03", "2026-12-06", "2026-12-15", "2027-01-01", "2027-06-01"} {
		for _, ended := range release.Ended(day(t, on)) {
			for _, mode := range fastModes {
				if ended.Provider == mode.provider && ended.Model == mode.model {
					t.Errorf("catalog 0.4.6 on %s lists %+v, whose fast mode ended by the sheet's date", on, ended)
				}
			}
		}
	}
	for _, version := range embeddedVersions(t) {
		var tiers []Ended
		for _, ended := range embedded(t, version).Ended(day(t, "2027-06-01")) {
			if ended.ServiceTier != "" {
				tiers = append(tiers, ended)
			}
		}
		var want []Ended
		if version == "0.4.6" {
			want = []Ended{argonContributor}
		}
		if !slices.Equal(tiers, want) {
			t.Errorf("release %s on 2027-06-01 lists the tiers %+v, want %+v", version, tiers, want)
		}
	}
}

// TestAModelWhoseEveryPriceEndedIsNamedOnceAndNotByItsTiers holds that a
// model whose every price ended is one entry with no tier, never one for each
// of its tiers. On tierSheet, both's standard tier is listed from
// 2026-12-10, and from 2026-12-20, when its fast price ends too, the model is
// listed once with that day. On catalog 0.4.6 on 2027-01-01, each of the eight
// models whose every price ends that day is listed once, with no tier.
func TestAModelWhoseEveryPriceEndedIsNamedOnceAndNotByItsTiers(t *testing.T) {
	c := tierCatalog(t)
	keeps := endedTier("keeps", "contributor", "2026-12-10")
	for on, want := range map[string][]Ended{
		"2026-12-10": {endedTier("both", "standard", "2026-12-10"), keeps},
		"2026-12-20": {endedTier("both", "", "2026-12-20"), keeps},
		"2027-03-01": {endedTier("both", "", "2026-12-20"), keeps},
	} {
		if got := c.Ended(day(t, on)); !slices.Equal(got, want) {
			t.Errorf("%s: %+v, want %+v", on, got, want)
		}
	}
	release := embedded(t, "0.4.6")
	models := map[string]int{}
	for _, ended := range release.Ended(day(t, "2027-01-01")) {
		if ended != argonContributor && (ended.ServiceTier != "" || ended.On != "2027-01-01") {
			t.Errorf("catalog 0.4.6 on 2027-01-01 lists %+v, want each model whose every price ended once, with no tier", ended)
		}
		models[ended.Provider+" "+ended.Model]++
	}
	for model, count := range models {
		if count != 1 {
			t.Errorf("catalog 0.4.6 on 2027-01-01 lists %s %d times", model, count)
		}
	}
	if len(models) != 9 {
		t.Errorf("catalog 0.4.6 on 2027-01-01 lists %d models, want the eight whose prices end that day and gemini-4-argon", len(models))
	}
}
