package catalog

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	catalogdata "github.com/Costroid/costroid/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

var requestDay = time.Date(2026, 11, 1, 11, 15, 0, 0, time.UTC)

func pinned(t *testing.T) *Catalog {
	t.Helper()
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func query(provider, model string, class focus.TokenClass) Query {
	return Query{Provider: provider, Model: model, Class: class, ServiceTier: TierStandard, Region: RegionGlobal, At: requestDay}
}

// embeddedVersions are the releases the binary carries, one directory each.
func embeddedVersions(t *testing.T) []string {
	t.Helper()
	entries, err := fs.ReadDir(catalogdata.Sheets, ".")
	if err != nil {
		t.Fatal(err)
	}
	var versions []string
	for _, entry := range entries {
		if entry.IsDir() {
			versions = append(versions, entry.Name())
		}
	}
	return versions
}

// embedded parses one release the binary carries, as Load parses the one a
// run prices with.
func embedded(t *testing.T, version string) *Catalog {
	t.Helper()
	release, err := fs.Sub(catalogdata.Sheets, version)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse(version, release)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestEmbeddedReleaseCarriesTheFiveSheets holds that a run prices with
// release 0.4.9 and its Anthropic, OpenAI, Google, GitHub Copilot and Cursor
// sheets, and that the releases before it, embedded beside it, still parse on
// their own: 0.1.0 with two sheets, 0.2.0 with three, and each later one with
// five.
func TestEmbeddedReleaseCarriesTheFiveSheets(t *testing.T) {
	five := map[string]string{"anthropic": "Anthropic", "openai": "OpenAI", "google": "Google", "github-copilot": "GitHub", "cursor": "Cursor"}
	releases := []struct {
		catalog   *Catalog
		version   string
		providers map[string]string
	}{
		{pinned(t), "0.4.9", five},
		{embedded(t, "0.4.8"), "0.4.8", five},
		{embedded(t, "0.4.6"), "0.4.6", five},
		{embedded(t, "0.4.5"), "0.4.5", five},
		{embedded(t, "0.4.4"), "0.4.4", five},
		{embedded(t, "0.4.3"), "0.4.3", five},
		{embedded(t, "0.4.2"), "0.4.2", five},
		{embedded(t, "0.4.1"), "0.4.1", five},
		{embedded(t, "0.3.0"), "0.3.0", five},
		{embedded(t, "0.2.0"), "0.2.0", map[string]string{"anthropic": "Anthropic", "openai": "OpenAI", "google": "Google"}},
		{embedded(t, "0.1.0"), "0.1.0", map[string]string{"anthropic": "Anthropic", "openai": "OpenAI"}},
	}
	if versions := embeddedVersions(t); !slices.Equal(versions, []string{"0.1.0", "0.2.0", "0.3.0", "0.4.1", "0.4.2", "0.4.3", "0.4.4", "0.4.5", "0.4.6", "0.4.8", "0.4.9"}) {
		t.Errorf("the binary carries releases %v", versions)
	}
	for _, release := range releases {
		c := release.catalog
		if c.Version() != release.version || len(c.sheets) != len(release.providers) {
			t.Errorf("release %s holds %d sheets, want %s with %d", c.Version(), len(c.sheets), release.version, len(release.providers))
		}
		for provider, name := range release.providers {
			got, err := c.ServiceProviderName(provider)
			if err != nil || got != name {
				t.Errorf("%s %s: %q %v", release.version, provider, got, err)
			}
		}
	}
}

// TestGeminiProLongContextTier holds that a Gemini Pro request whose input
// passes 200,000 tokens is priced at the long-context rows, and one at the
// threshold at the rows below it, for every class the sheet prices by tier.
func TestGeminiProLongContextTier(t *testing.T) {
	cases := []struct {
		model       string
		class       focus.TokenClass
		under, over string
	}{
		{"gemini-3.1-pro-preview", focus.InputUncached, "2.00", "4.00"},
		{"gemini-3.1-pro-preview", focus.Output, "12.00", "18.00"},
		{"gemini-3.1-pro-preview", focus.CacheRead, "0.20", "0.40"},
		{"gemini-2.5-pro", focus.InputUncached, "1.25", "2.50"},
		{"gemini-2.5-pro", focus.Output, "10.00", "15.00"},
		{"gemini-2.5-pro", focus.CacheRead, "0.125", "0.25"},
	}
	c := pinned(t)
	for _, tc := range cases {
		for _, tier := range []struct {
			input int64
			sku   string
			price string
		}{
			{200000, "to-200000", tc.under},
			{200001, "over-200000", tc.over},
		} {
			q := query("google", tc.model, tc.class)
			q.ContextInputTokens = tier.input
			got, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			sku := "google:" + tc.model + ":global:standard:" + tier.sku + ":" + string(tc.class)
			if got.Fallback || got.SkuPriceID != sku || got.ListUnitPrice.Cmp(decimal.MustParse(tier.price)) != 0 {
				t.Errorf("%s %s at %d input tokens: %s at %s, want %s at %s", tc.model, tc.class, tier.input, got.SkuPriceID, got.ListUnitPrice, sku, tier.price)
			}
		}
	}
}

func TestLookupReadsThePublishedPrice(t *testing.T) {
	cases := []struct {
		provider, model string
		class           focus.TokenClass
		sku, price      string
	}{
		{"anthropic", "claude-haiku-5-5", focus.InputUncached, "anthropic:claude-haiku-5-5:global:standard:to-100000:input_uncached", "0.1"},
		{"anthropic", "claude-haiku-5-5", focus.CacheWrite5m, "anthropic:claude-haiku-5-5:global:standard:to-100000:cache_write_5m", "0.125"},
		{"anthropic", "claude-haiku-5-5", focus.CacheWrite1h, "anthropic:claude-haiku-5-5:global:standard:to-100000:cache_write_1h", "0.2"},
		{"anthropic", "claude-opus-5-5", focus.Output, "anthropic:claude-opus-5-5:global:standard:all:output", "20"},
		{"openai", "gpt-5.6-sol", focus.CacheRead, "openai:gpt-5.6-sol:global:standard:to-272000:cache_read", "0.4"},
		{"openai", "gpt-5.6-sol", focus.CacheWrite30m, "openai:gpt-5.6-sol:global:standard:to-272000:cache_write_30m", "5"},
	}
	c := pinned(t)
	for _, tc := range cases {
		got, err := c.Lookup(query(tc.provider, tc.model, tc.class))
		if err != nil {
			t.Fatal(err)
		}
		if got.SkuPriceID != tc.sku || got.ListUnitPrice.String() != tc.price || got.Fallback {
			t.Errorf("%s %s: %+v", tc.model, tc.class, got)
		}
	}
}

func TestLongContextTierStartsAboveItsBound(t *testing.T) {
	c := pinned(t)
	q := query("anthropic", "claude-haiku-5-5", focus.Output)
	q.ContextInputTokens = 100000
	at, err := c.Lookup(q)
	if err != nil {
		t.Fatal(err)
	}
	q.ContextInputTokens = 100001
	over, err := c.Lookup(q)
	if err != nil {
		t.Fatal(err)
	}
	if at.ListUnitPrice.String() != "0.5" || over.ListUnitPrice.String() != "2.5" {
		t.Errorf("at the bound %s, over it %s", at.ListUnitPrice, over.ListUnitPrice)
	}
}

func TestUnknownModelFallsToANonZeroTierAndSaysSo(t *testing.T) {
	c := pinned(t)
	got, err := c.Lookup(query("anthropic", "claude-unreleased-9", focus.Output))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Fallback || got.ListUnitPrice.Sign() <= 0 || got.SkuPriceID != "anthropic:fallback:output" || got.FallbackBasis == "" {
		t.Errorf("%+v", got)
	}
}

func TestEveryClassAnAdapterEmitsHasAFallback(t *testing.T) {
	c := pinned(t)
	classes := map[string][]focus.TokenClass{
		"anthropic": {focus.InputUncached, focus.CacheRead, focus.CacheWrite5m, focus.CacheWrite1h, focus.Output},
		"openai":    {focus.InputUncached, focus.CacheRead, focus.CacheWrite30m, focus.Output},
		"google":    {focus.InputUncached, focus.CacheRead, focus.Output},
	}
	for provider, list := range classes {
		for _, class := range list {
			got, err := c.Lookup(query(provider, "no-such-model", class))
			if err != nil {
				t.Fatalf("%s %s: %v", provider, class, err)
			}
			if !got.Fallback || got.ListUnitPrice.Sign() <= 0 {
				t.Errorf("%s %s: %+v", provider, class, got)
			}
		}
	}
}

func TestTierTheSheetDoesNotNameFallsBackRatherThanBorrowingStandard(t *testing.T) {
	for _, class := range []focus.TokenClass{focus.InputUncached, focus.CacheRead} {
		q := query("anthropic", "claude-haiku-5-5", class)
		q.ServiceTier = "fast"
		got, err := pinned(t).Lookup(q)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Fallback || got.CacheMultiplier != nil {
			t.Errorf("%s: %+v", class, got)
		}
	}
}

// TestFastModeCacheReadComposesTheMultiplier holds that a cache class the
// sheet prices at the fast tier only through its prompt_cache multiplier is
// the fast input price times that multiplier, under a price id that names the
// fast tier and the class, and that the multiplier a narrower row states for
// the model wins over the general one. From release 0.4.8 one row states it for
// Opus 5.6 and Opus 5.5, under Opus 5.6's name. Data residency stacks on top, and the
// price id then names the region.
func TestFastModeCacheReadComposesTheMultiplier(t *testing.T) {
	cases := []struct {
		model      string
		class      focus.TokenClass
		region     string
		price      string
		multiplier string
	}{
		{"claude-opus-5-5", focus.CacheRead, RegionGlobal, "0.4", "anthropic:multiplier:prompt-cache-read-claude-opus-5-6"},
		{"claude-opus-5-6", focus.CacheRead, RegionGlobal, "0.4", "anthropic:multiplier:prompt-cache-read-claude-opus-5-6"},
		{"claude-opus-5-5", focus.CacheWrite5m, RegionGlobal, "10", "anthropic:multiplier:prompt-cache-write-5m"},
		{"claude-opus-5-5", focus.CacheWrite1h, RegionGlobal, "16", "anthropic:multiplier:prompt-cache-write-1h"},
		{"claude-opus-5", focus.CacheRead, RegionGlobal, "1", "anthropic:multiplier:prompt-cache-read"},
		{"claude-opus-5-5", focus.CacheRead, "us", "0.44", "anthropic:multiplier:prompt-cache-read-claude-opus-5-6"},
	}
	c := pinned(t)
	for _, tc := range cases {
		q := query("anthropic", tc.model, tc.class)
		q.ServiceTier, q.Region = "fast", tc.region
		got, err := c.Lookup(q)
		if err != nil {
			t.Fatal(err)
		}
		sku := "anthropic:" + tc.model + ":" + tc.region + ":fast:all:" + string(tc.class)
		if got.Fallback || got.ListUnitPrice.String() != tc.price || got.SkuPriceID != sku ||
			got.CacheMultiplier == nil || got.CacheMultiplier.SkuPriceID != tc.multiplier {
			t.Errorf("%s %s in %s: %+v, multiplier %+v", tc.model, tc.class, tc.region, got, got.CacheMultiplier)
		}
	}
	q := query("anthropic", "claude-opus-5-5", focus.CacheRead)
	q.ServiceTier = "fast"
	got, err := c.Lookup(q)
	if err != nil {
		t.Fatal(err)
	}
	if note := got.CacheMultiplier.CacheNote(focus.CacheRead); note != "input price times 0.05 for cache_read, by anthropic:multiplier:prompt-cache-read-claude-opus-5-6" {
		t.Errorf("note %q", note)
	}
	standard, err := c.Lookup(query("anthropic", "claude-opus-5-5", focus.CacheRead))
	if err != nil {
		t.Fatal(err)
	}
	if standard.CacheMultiplier != nil || standard.SkuPriceID != "anthropic:claude-opus-5-5:global:standard:all:cache_read" {
		t.Errorf("a class a row prices is read from the row: %+v", standard)
	}
}

func TestDataResidencyMultipliesThePublishedPrice(t *testing.T) {
	q := query("anthropic", "claude-haiku-5-5", focus.Output)
	q.Region = "us"
	got, err := pinned(t).Lookup(q)
	if err != nil {
		t.Fatal(err)
	}
	if got.ListUnitPrice.String() != "0.55" || got.ResidencyMultiplier == nil {
		t.Errorf("%+v", got)
	}
}

func TestEveryPublishedPriceFitsTheRowScaleForAnyTokenCount(t *testing.T) {
	const tokenScale = 6
	for _, version := range embeddedVersions(t) {
		for provider, s := range embedded(t, version).sheets {
			for i := range s.Rows {
				r := &s.Rows[i]
				if r.ListUnitPrice == "" {
					continue
				}
				price, err := decimal.Parse(r.ListUnitPrice)
				if err != nil {
					t.Fatalf("%s %s %s: %v", version, provider, r.SkuPriceID, err)
				}
				if price.Scale()+1+tokenScale > focus.MaxScale {
					t.Errorf("%s: %s has %d fractional digits", version, r.SkuPriceID, price.Scale())
				}
			}
		}
	}
}

func TestSheetWithoutAFallbackRowIsAnErrorNotAZero(t *testing.T) {
	release := fstest.MapFS{"x.json": {Data: []byte(`{"Provider":"openai","ServiceProviderName":"OpenAI","rows":[]}`)}}
	c, err := Parse("0.0.1", release)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Lookup(query("openai", "gpt-5.6-sol", focus.Output))
	if !errors.Is(err, ErrNoPrice) {
		t.Errorf("err = %v", err)
	}
}

// classPrice is one price a sheet answers for one class.
type classPrice struct {
	class string
	Price
}

// everyPrice is every price a lookup can answer from a sheet without its
// fallback: each unit_price row, and each cache class composed from a row's
// input price and a prompt_cache multiplier. Each is asked on its own first
// day, inside its own context tier.
func everyPrice(t *testing.T, c *Catalog, provider string, s *sheet) []classPrice {
	t.Helper()
	var prices []classPrice
	for i := range s.Rows {
		r := &s.Rows[i]
		if r.RowType != "unit_price" {
			continue
		}
		price, err := decimal.Parse(r.ListUnitPrice)
		if err != nil {
			t.Fatalf("%s: %v", r.SkuPriceID, err)
		}
		prices = append(prices, classPrice{r.TokenClass, Price{SkuPriceID: r.SkuPriceID, ListUnitPrice: price, PricingUnit: r.PricingUnit}})
		if r.TokenClass != string(focus.InputUncached) {
			continue
		}
		for _, class := range []focus.TokenClass{focus.CacheRead, focus.CacheWrite5m, focus.CacheWrite1h, focus.CacheWrite30m} {
			q := Query{Provider: provider, Model: r.ModelID, Class: class, ServiceTier: r.ServiceTier, Region: RegionGlobal,
				ContextInputTokens: insideTier(r), At: firstDay(t, r)}
			got, err := c.Lookup(q)
			if errors.Is(err, ErrNoPrice) {
				continue
			}
			if err != nil {
				t.Fatalf("%s %s: %v", r.SkuPriceID, class, err)
			}
			if got.CacheMultiplier != nil {
				prices = append(prices, classPrice{string(class), got})
			}
		}
	}
	return prices
}

func insideTier(r *row) int64 {
	if r.ContextTierMinInputTokens != nil {
		return *r.ContextTierMinInputTokens + 1
	}
	return 0
}

func firstDay(t *testing.T, r *row) time.Time {
	t.Helper()
	day, err := time.Parse(dayLayout, r.EffectiveStart)
	if err != nil {
		t.Fatalf("%s: start %v", r.SkuPriceID, err)
	}
	return day
}

// TestFallbackBoundsEveryPrice holds that each sheet's fallback for a class
// is at or above every price the sheet states or composes for that class, so
// a model or tier the sheet does not name is never priced under one it does.
// A class with no fallback row is refused, not priced, and is not held here.
// It holds every embedded release but 0.1.0, which was published before the
// fallback had to bound every row; a published release never changes.
func TestFallbackBoundsEveryPrice(t *testing.T) {
	checked := 0
	for _, version := range embeddedVersions(t) {
		if version == "0.1.0" {
			continue
		}
		c := embedded(t, version)
		for provider, s := range c.sheets {
			fallbacks := map[string]decimal.Decimal{}
			for i := range s.Rows {
				if r := &s.Rows[i]; r.RowType == "fallback" {
					fallbacks[r.TokenClass] = decimal.MustParse(r.ListUnitPrice)
				}
			}
			for _, price := range everyPrice(t, c, provider, s) {
				bound, ok := fallbacks[price.class]
				if !ok {
					continue
				}
				checked++
				if price.ListUnitPrice.Cmp(bound) > 0 {
					t.Errorf("%s: %s at %s passes the %s fallback of %s", version, price.SkuPriceID, price.ListUnitPrice, price.class, bound)
				}
			}
		}
	}
	if checked == 0 {
		t.Error("no price was checked")
	}
}

// TestFallbackBoundsEveryRegionalPrice holds the fallback rule in every region
// and service tier a sheet of the newest embedded release names: a model the
// sheet does not name, and a named model at a tier it does not name, price at
// or above every price, stated or composed, of the same class in the same
// region. A price a residency multiplier raised names its region in its id.
func TestFallbackBoundsEveryRegionalPrice(t *testing.T) {
	versions := embeddedVersions(t)
	newest := versions[len(versions)-1]
	c := embedded(t, newest)
	checked, regional := 0, 0
	for provider, s := range c.sheets {
		regions := []string{RegionGlobal}
		for _, r := range s.Rows {
			if r.RowType == "multiplier" && r.ModifierKind == "data_residency" && !slices.Contains(regions, r.RegionID) {
				regions = append(regions, r.RegionID)
			}
		}
		for i := range s.Rows {
			r := &s.Rows[i]
			if r.RowType != "unit_price" {
				continue
			}
			classes := []focus.TokenClass{focus.TokenClass(r.TokenClass)}
			if r.TokenClass == string(focus.InputUncached) {
				classes = append(classes, focus.CacheRead, focus.CacheWrite5m, focus.CacheWrite1h, focus.CacheWrite30m)
			}
			for _, region := range regions {
				for _, class := range classes {
					q := Query{Provider: provider, Model: r.ModelID, Class: class, ServiceTier: r.ServiceTier, Region: region,
						ContextInputTokens: insideTier(r), At: firstDay(t, r)}
					named, err := c.Lookup(q)
					if errors.Is(err, ErrNoPrice) {
						continue
					}
					if err != nil {
						t.Fatalf("%s %s %s: %v", r.SkuPriceID, class, region, err)
					}
					if named.Fallback {
						continue
					}
					if named.ResidencyMultiplier != nil {
						regional++
						if fields := strings.Split(named.SkuPriceID, ":"); fields[2] != region {
							t.Errorf("%s: a price raised for %s is named %s", r.SkuPriceID, region, named.SkuPriceID)
						}
					}
					unnamedModel, unnamedTier := q, q
					unnamedModel.Model = "a-model-no-sheet-names"
					unnamedTier.ServiceTier = "a-tier-no-sheet-names"
					for _, other := range []Query{unnamedModel, unnamedTier} {
						bound, err := c.Lookup(other)
						if errors.Is(err, ErrNoPrice) {
							continue
						}
						if err != nil || !bound.Fallback {
							t.Fatalf("%s %s %s at %s: %+v %v", provider, other.Model, class, other.ServiceTier, bound, err)
						}
						checked++
						if named.ListUnitPrice.Cmp(bound.ListUnitPrice) > 0 {
							t.Errorf("%s: %s %s in %s at %s passes the fallback of %s for %s at %s", newest, named.SkuPriceID, class, region,
								named.ListUnitPrice, bound.ListUnitPrice, other.Model, other.ServiceTier)
						}
					}
				}
			}
		}
	}
	if checked == 0 || regional == 0 {
		t.Errorf("checked %d bounds, %d of them on a regional price", checked, regional)
	}
	for _, tc := range []struct {
		provider, model, region, price string
	}{
		{"openai", "a-model-no-sheet-names", "regional", "660"},
		{"openai", "a-model-no-sheet-names", RegionGlobal, "600"},
		{"anthropic", "a-model-no-sheet-names", "us", "88"},
		{"anthropic", "claude-opus-4-1-20250805", "us", "80"},
	} {
		q := query(tc.provider, tc.model, focus.Output)
		q.ServiceTier, q.Region = "a-tier-no-sheet-names", tc.region
		got, err := pinned(t).Lookup(q)
		if err != nil || !got.Fallback || got.ListUnitPrice.String() != tc.price {
			t.Errorf("%s %s output in %s: %+v %v, want the fallback at %s", tc.provider, tc.model, tc.region, got, err, tc.price)
		}
	}
}

// overlapsInContext reports whether some input falls in both rows' context
// tiers, as the lookup reads them: above min, at or below max, open on a nil
// side.
func overlapsInContext(a, b *row) bool {
	low, lowSet := a.ContextTierMinInputTokens, a.ContextTierMinInputTokens != nil
	if b.ContextTierMinInputTokens != nil && (!lowSet || *b.ContextTierMinInputTokens > *low) {
		low, lowSet = b.ContextTierMinInputTokens, true
	}
	high, highSet := a.ContextTierMaxInputTokens, a.ContextTierMaxInputTokens != nil
	if b.ContextTierMaxInputTokens != nil && (!highSet || *b.ContextTierMaxInputTokens < *high) {
		high, highSet = b.ContextTierMaxInputTokens, true
	}
	return !lowSet || !highSet || *low < *high
}

// overlapsInDays reports whether some day holds both rows, as the lookup
// reads their dates.
func (s *sheet) overlapsInDays(a, b *row) bool {
	start := max(s.startsOn(a), s.startsOn(b))
	for _, end := range []*string{a.EffectiveEnd, b.EffectiveEnd} {
		if end != nil && *end <= start {
			return false
		}
	}
	return true
}

// TestNoTwoPriceRowsOverlap holds that no two unit_price rows of a sheet of
// any embedded release can answer one query: none share a model, tier, region and class with
// context tiers and days that meet. The lookup takes the first row that
// answers, so an overlap would price by row order.
func TestNoTwoPriceRowsOverlap(t *testing.T) {
	pairs := 0
	for _, version := range embeddedVersions(t) {
		for _, s := range embedded(t, version).sheets {
			for i := range s.Rows {
				a := &s.Rows[i]
				if a.RowType != "unit_price" {
					continue
				}
				for j := i + 1; j < len(s.Rows); j++ {
					b := &s.Rows[j]
					if b.RowType != "unit_price" || a.ModelID != b.ModelID || a.ServiceTier != b.ServiceTier ||
						a.RegionID != b.RegionID || a.TokenClass != b.TokenClass {
						continue
					}
					pairs++
					if overlapsInContext(a, b) && s.overlapsInDays(a, b) {
						t.Errorf("%s: %s and %s answer the same query", version, a.SkuPriceID, b.SkuPriceID)
					}
				}
			}
		}
	}
	if pairs == 0 {
		t.Error("no two rows share a model, tier, region and class, so nothing was compared")
	}
}

// TestTwoSheetsForOneProviderAreRefused holds that one release holds one
// sheet per provider, and that two releases, each with its own sheet for one
// provider, each parse.
func TestTwoSheetsForOneProviderAreRefused(t *testing.T) {
	sheet := func(date string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte(`{"Provider":"openai","ServiceProviderName":"OpenAI","SheetDate":"` + date + `","rows":[]}`)}
	}
	release := fstest.MapFS{"openai-2026-11-01.json": sheet("2026-11-01"), "openai-2026-11-07.json": sheet("2026-11-07")}
	_, err := Parse("0.0.1", release)
	if err == nil || err.Error() != "catalog: release 0.0.1 holds two sheets for openai: openai-2026-11-01.json and openai-2026-11-07.json" {
		t.Errorf("err = %v", err)
	}
	for version, file := range map[string]string{"0.0.1": "openai-2026-11-01.json", "0.0.2": "openai-2026-11-07.json"} {
		if _, err := Parse(version, fstest.MapFS{file: release[file]}); err != nil {
			t.Errorf("release %s alone: %v", version, err)
		}
	}
}

// TestRowStartingAfterTheSheetDateHoldsFromItsStart holds that a price the
// provider announced for a later day answers from that day, and the row it
// replaces answers until then, while a row that starts on the sheet's date
// still prices a request made before it. The later row comes first, so row
// order cannot pass the test.
func TestRowStartingAfterTheSheetDateHoldsFromItsStart(t *testing.T) {
	release := fstest.MapFS{"x.json": {Data: []byte(`{"Provider":"google","ServiceProviderName":"Google","SheetDate":"2026-11-07","rows":[
{"RowType":"unit_price","SkuPriceId":"later","ModelId":"m","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"12","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-12-01","EffectiveEnd":null},
{"RowType":"unit_price","SkuPriceId":"now","ModelId":"m","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"10","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-07","EffectiveEnd":"2026-12-01"}]}`)}}
	c, err := Parse("0.0.1", release)
	if err != nil {
		t.Fatal(err)
	}
	for day, want := range map[string]string{"2026-11-01": "now", "2026-11-30": "now", "2026-12-01": "later"} {
		at, _ := time.Parse(dayLayout, day)
		q := query("google", "m", focus.Output)
		q.At = at
		got, err := c.Lookup(q)
		if err != nil || got.SkuPriceID != want {
			t.Errorf("%s: %s, %v; want %s", day, got.SkuPriceID, err, want)
		}
	}
	s := c.sheets["google"]
	if s.overlapsInDays(&s.Rows[0], &s.Rows[1]) {
		t.Error("a row and the row that replaces it overlap")
	}
}

// TestARequestBeforeTheSheetDateIsPricedByItsRow holds that a request made
// before the default release's sheet date is priced by that release's row for
// its model, not by the fallback: a row that starts on its sheet's date holds
// from any earlier day.
func TestARequestBeforeTheSheetDateIsPricedByItsRow(t *testing.T) {
	c := pinned(t)
	for _, day := range []string{"2026-10-01", "2026-11-01", "2026-11-06", "2026-11-07"} {
		at, err := time.Parse(dayLayout, day)
		if err != nil {
			t.Fatal(err)
		}
		q := query("openai", "gpt-6.1-sol", focus.Output)
		q.At = at
		got, err := c.Lookup(q)
		if err != nil {
			t.Fatal(err)
		}
		if got.Fallback || got.SkuPriceID != "openai:gpt-6.1-sol:global:standard:to-272000:output" || got.ListUnitPrice.Cmp(decimal.MustParse("10.00")) != 0 {
			t.Errorf("%s: %s at %s, fallback %t", day, got.SkuPriceID, got.ListUnitPrice, got.Fallback)
		}
	}
}

// TestAnEndedPromotionFallsToTheFallbackNotAnOlderRelease holds that once a
// promotion row of the default release ends with no row after it, the
// fallback prices the class: the page no longer guarantees the price, and an
// older release's open-ended copy of the promotion is not read in its place.
// GPT-5.6 Sol on Cursor is 20 per million output tokens on 2026-11-21, and
// Cursor's fallback of 150 from 2026-11-22; release 0.3.0 carries the same 20
// with no end.
func TestAnEndedPromotionFallsToTheFallbackNotAnOlderRelease(t *testing.T) {
	q := query("cursor", "gpt-5.6-sol", focus.Output)
	q.At = time.Date(2026, 11, 21, 23, 0, 0, 0, time.UTC)
	c := pinned(t)
	last, err := c.Lookup(q)
	if err != nil {
		t.Fatal(err)
	}
	if last.Fallback || last.ListUnitPrice.Cmp(decimal.MustParse("20")) != 0 {
		t.Errorf("2026-11-21: %s at %s", last.SkuPriceID, last.ListUnitPrice)
	}
	q.At = time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	after, err := c.Lookup(q)
	if err != nil {
		t.Fatal(err)
	}
	if !after.Fallback || after.SkuPriceID != "cursor:fallback:output" || after.ListUnitPrice.Cmp(decimal.MustParse("150")) != 0 {
		t.Errorf("2026-11-22: %s at %s, fallback %t", after.SkuPriceID, after.ListUnitPrice, after.Fallback)
	}
	older, err := embedded(t, "0.3.0").Lookup(q)
	if err != nil {
		t.Fatal(err)
	}
	if older.Fallback || older.ListUnitPrice.Cmp(decimal.MustParse("20")) != 0 {
		t.Errorf("release 0.3.0 no longer holds the open-ended promotion row this test guards against: %+v", older)
	}
}

// TestRerouteDayPricesTheSuccessor holds Google's reroute of Gemini 2.5 Pro
// to Gemini 3.8 Flash from 2026-12-01: a 2.5 Pro request on 2026-11-30 is
// priced at 2.5 Pro's own row, in its context tier, and one on 2026-12-01 at
// the price 3.8 Flash's row states that day, whatever its context, under the
// 2.5 Pro row the catalog carries for the reroute. Neither is the fallback.
func TestRerouteDayPricesTheSuccessor(t *testing.T) {
	cases := []struct {
		class focus.TokenClass
		own   [2]string
		flash string
	}{
		{focus.InputUncached, [2]string{"1.25", "2.50"}, "0.75"},
		{focus.Output, [2]string{"10.00", "15.00"}, "3.75"},
		{focus.CacheRead, [2]string{"0.125", "0.25"}, "0.075"},
	}
	ownTiers := [2]string{"to-200000", "over-200000"}
	c := pinned(t)
	before := time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC)
	reroute := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	checked := 0
	for _, tc := range cases {
		successor := query("google", "gemini-3.8-flash", tc.class)
		successor.At = reroute
		flash, err := c.Lookup(successor)
		if err != nil {
			t.Fatal(err)
		}
		if want := "google:gemini-3.8-flash:global:standard:all:" + string(tc.class); flash.Fallback || flash.SkuPriceID != want || flash.ListUnitPrice.Cmp(decimal.MustParse(tc.flash)) != 0 {
			t.Fatalf("3.8 Flash %s on 2026-12-01: %s at %s, fallback %t; want %s at %s", tc.class, flash.SkuPriceID, flash.ListUnitPrice, flash.Fallback, want, tc.flash)
		}
		for tier, input := range []int64{200000, 200001} {
			q := query("google", "gemini-2.5-pro", tc.class)
			q.ContextInputTokens = input
			q.At = before
			got, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			id := "google:gemini-2.5-pro:global:standard:" + ownTiers[tier] + ":" + string(tc.class)
			if got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(tc.own[tier])) != 0 {
				t.Errorf("2.5 Pro %s at %d input tokens on 2026-11-30: %s at %s, fallback %t; want %s at %s", tc.class, input, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, tc.own[tier])
			}
			q.At = reroute
			got, err = c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			id = "google:gemini-2.5-pro:global:standard:all:" + string(tc.class) + ":from-2026-12-01"
			if got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(flash.ListUnitPrice) != 0 {
				t.Errorf("2.5 Pro %s at %d input tokens on 2026-12-01: %s at %s, fallback %t; want %s at 3.8 Flash's %s", tc.class, input, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, flash.ListUnitPrice)
			}
			checked++
		}
	}
	if checked != 6 {
		t.Errorf("%d lookups checked", checked)
	}
}

// TestFable52PricesAtItsOwnRows holds that Claude Fable 5.2 and Claude Mythos
// 5.2 price at their own rows of the default release, in USD per million
// tokens: standard input 8, output 40, 5-minute cache write 10, 1-hour cache
// write 16 and cache read 0.20; fast input 16 and output 80. Fast-mode cache
// writes are the fast input times the sheet's cache write multipliers, 20 and
// 32, and they set the sheet's fallback for those classes, as the fast input
// and output set it for theirs. Release 0.3.0 named neither model, and bounds
// both by its fallback of 15 input and 75 output.
func TestFable52PricesAtItsOwnRows(t *testing.T) {
	prices := []struct {
		tier  string
		class focus.TokenClass
		price string
	}{
		{TierStandard, focus.InputUncached, "8"},
		{TierStandard, focus.Output, "40"},
		{TierStandard, focus.CacheWrite5m, "10"},
		{TierStandard, focus.CacheWrite1h, "16"},
		{TierStandard, focus.CacheRead, "0.20"},
		{TierFast, focus.InputUncached, "16"},
		{TierFast, focus.Output, "80"},
	}
	c := pinned(t)
	before := embedded(t, "0.3.0")
	for _, model := range []string{"claude-fable-5-2", "claude-mythos-5-2"} {
		for _, tc := range prices {
			q := query(ProviderAnthropic, model, tc.class)
			q.ServiceTier, q.At = tc.tier, time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
			got, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			id := "anthropic:" + model + ":global:" + tc.tier + ":all:" + string(tc.class)
			if got.Fallback || got.CacheMultiplier != nil || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(tc.price)) != 0 {
				t.Errorf("%s %s %s: %s at %s, fallback %t; want %s at %s", model, tc.tier, tc.class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, tc.price)
			}
		}
		for class, price := range map[focus.TokenClass]string{focus.CacheWrite5m: "20", focus.CacheWrite1h: "32"} {
			q := query(ProviderAnthropic, model, class)
			q.ServiceTier = TierFast
			got, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			id := "anthropic:" + model + ":global:fast:all:" + string(class)
			if got.Fallback || got.CacheMultiplier == nil || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
				t.Errorf("%s fast %s: %s at %s, fallback %t; want %s at %s", model, class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, price)
			}
		}
		for class, price := range map[focus.TokenClass]string{focus.InputUncached: "15", focus.Output: "75"} {
			q := query(ProviderAnthropic, model, class)
			q.Bound = true
			got, err := before.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Fallback || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
				t.Errorf("release 0.3.0 %s %s: %s at %s, fallback %t; want the fallback at %s", model, class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, price)
			}
		}
	}
	for class, price := range map[focus.TokenClass]string{focus.InputUncached: "16", focus.Output: "80", focus.CacheWrite5m: "20", focus.CacheWrite1h: "32"} {
		got, err := c.Lookup(query(ProviderAnthropic, "a-model-no-sheet-names", class))
		if err != nil {
			t.Fatal(err)
		}
		if !got.Fallback || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 || !strings.Contains(got.FallbackBasis, "claude-fable-5-2:global:fast") {
			t.Errorf("the anthropic fallback for %s: %s at %s, basis %q; want %s, set by Fable 5.2's fast mode", class, got.SkuPriceID, got.ListUnitPrice, got.FallbackBasis, price)
		}
	}
}

// TestGemini4CarbonPricesByDay holds Gemini 4 Carbon to its two dated rows in
// each tier Google prices it at, in USD per million tokens: a request on
// 2026-11-30 at the first row, and one on 2026-12-01 at the row that follows
// it. Standard input is 2.00 then 4.00, output 10.00 then 20.00 and cache
// read 0.10 then 0.20; batch and flex half that; priority 3.60 then 7.20,
// 18.00 then 36.00 and 0.18 then 0.36. None is the fallback. Release 0.3.0
// named no Gemini 4 Carbon, and priced it at its fallback of 7.20 input and
// 36.00 output.
func TestGemini4CarbonPricesByDay(t *testing.T) {
	cases := []struct {
		tier          string
		class         focus.TokenClass
		before, after string
	}{
		{TierStandard, focus.InputUncached, "2.00", "4.00"},
		{TierStandard, focus.Output, "10.00", "20.00"},
		{TierStandard, focus.CacheRead, "0.10", "0.20"},
		{"batch", focus.InputUncached, "1.00", "2.00"},
		{"batch", focus.Output, "5.00", "10.00"},
		{"batch", focus.CacheRead, "0.05", "0.10"},
		{"flex", focus.InputUncached, "1.00", "2.00"},
		{"flex", focus.Output, "5.00", "10.00"},
		{"flex", focus.CacheRead, "0.05", "0.10"},
		{"priority", focus.InputUncached, "3.60", "7.20"},
		{"priority", focus.Output, "18.00", "36.00"},
		{"priority", focus.CacheRead, "0.18", "0.36"},
	}
	c := pinned(t)
	for _, tc := range cases {
		id := "google:gemini-4-carbon:global:" + tc.tier + ":all:" + string(tc.class)
		for _, day := range []struct {
			at        time.Time
			id, price string
		}{
			{time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC), id, tc.before},
			{time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), id + ":from-2026-12-01", tc.after},
		} {
			q := query(ProviderGoogle, "gemini-4-carbon", tc.class)
			q.ServiceTier, q.At = tc.tier, day.at
			got, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if got.Fallback || got.SkuPriceID != day.id || got.ListUnitPrice.Cmp(decimal.MustParse(day.price)) != 0 {
				t.Errorf("%s %s on %s: %s at %s, fallback %t; want %s at %s", tc.tier, tc.class, day.at.Format(time.DateTime), got.SkuPriceID, got.ListUnitPrice, got.Fallback, day.id, day.price)
			}
		}
	}
	before := embedded(t, "0.3.0")
	for class, price := range map[focus.TokenClass]string{focus.InputUncached: "7.20", focus.Output: "36.00"} {
		got, err := before.Lookup(query(ProviderGoogle, "gemini-4-carbon", class))
		if err != nil {
			t.Fatal(err)
		}
		if !got.Fallback || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
			t.Errorf("release 0.3.0 %s: %s at %s, fallback %t; want the fallback at %s", class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, price)
		}
	}
}

// TestAPromotionThatEndsFallsToTheFallback holds each price of releases 0.4.6
// and 0.4.9 that ends with no later price: every row of the model ends on the
// day named, a request in the last second before it prices at the row, and
// one at the first second of it prices at the sheet's fallback for the class,
// marked as a fallback. The days are those the catalog's release reports name.
// Release 0.4.6 ended seven OpenAI models' prices on 2027-01-01. OpenAI's page
// says those prices hold at least through 2026-12-31, which states no end, so
// the releases from 0.4.8 on leave them open.
func TestAPromotionThatEndsFallsToTheFallback(t *testing.T) {
	ends := []struct{ release, provider, model, day string }{
		{"0.4.9", "github-copilot", "gemini-3.8-flash", "2027-01-01"},
		{"0.4.9", ProviderOpenAI, "gpt-6.3-astra-law", "2027-04-01"},
		{"0.4.9", "cursor", "gpt-5.6-sol", "2026-11-22"},
		{"0.4.6", ProviderOpenAI, "gpt-6-astra-law", "2027-01-01"},
		{"0.4.6", ProviderOpenAI, "gpt-6.2-astra-law", "2027-01-01"},
		{"0.4.6", ProviderOpenAI, "gpt-6-rosalind", "2027-01-01"},
		{"0.4.6", ProviderOpenAI, "gpt-6.2-astra-healthcare", "2027-01-01"},
		{"0.4.6", ProviderOpenAI, "gpt-6.2-sol-healthcare", "2027-01-01"},
		{"0.4.6", ProviderOpenAI, "gpt-6-astra-healthcare", "2027-01-01"},
		{"0.4.6", ProviderOpenAI, "gpt-6.1-sol-healthcare", "2027-01-01"},
		{"0.4.6", "github-copilot", "gemini-3.8-flash", "2027-01-01"},
		{"0.4.6", "cursor", "gpt-5.6-sol", "2026-11-22"},
	}
	releases := map[string]*Catalog{"0.4.6": embedded(t, "0.4.6"), "0.4.9": pinned(t)}
	for _, end := range ends {
		c := releases[end.release]
		s := c.sheets[end.provider]
		if s == nil {
			t.Fatalf("release %s holds no %s sheet", c.Version(), end.provider)
		}
		fallbacks := map[string]string{}
		for _, r := range s.Rows {
			if r.RowType == "fallback" {
				fallbacks[r.TokenClass] = r.ListUnitPrice
			}
		}
		last, err := time.Parse(dayLayout, end.day)
		if err != nil {
			t.Fatal(err)
		}
		rows := 0
		for i := range s.Rows {
			r := &s.Rows[i]
			if r.RowType != "unit_price" || r.ModelID != end.model {
				continue
			}
			rows++
			if r.EffectiveEnd == nil || *r.EffectiveEnd != end.day {
				t.Errorf("%s %s does not end on %s", end.provider, r.SkuPriceID, end.day)
				continue
			}
			q := Query{Provider: end.provider, Model: r.ModelID, Class: focus.TokenClass(r.TokenClass), ServiceTier: r.ServiceTier,
				Region: RegionGlobal, ContextInputTokens: insideTier(r), At: last.Add(-time.Second)}
			own, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if own.Fallback || own.SkuPriceID != r.SkuPriceID || own.ListUnitPrice.Cmp(decimal.MustParse(r.ListUnitPrice)) != 0 {
				t.Errorf("%s the day before %s: %s at %s, fallback %t; want its row at %s", r.SkuPriceID, end.day, own.SkuPriceID, own.ListUnitPrice, own.Fallback, r.ListUnitPrice)
			}
			q.At = last
			after, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			id := end.provider + ":fallback:" + r.TokenClass
			if !after.Fallback || after.SkuPriceID != id || after.ListUnitPrice.Cmp(decimal.MustParse(fallbacks[r.TokenClass])) != 0 {
				t.Errorf("%s on %s: %s at %s, fallback %t; want %s at %s", r.SkuPriceID, end.day, after.SkuPriceID, after.ListUnitPrice, after.Fallback, id, fallbacks[r.TokenClass])
			}
		}
		if rows == 0 {
			t.Errorf("the %s sheet prices no %s", end.provider, end.model)
		}
	}
}

// TestGemini4HydrogenPricesAtItsOwnRows holds Gemini 4 Hydrogen to its own
// rows of the default release on each sheet that prices it, in USD per million
// tokens of input, output and cache read: Google standard 1.50, 7.50 and
// 0.075; batch and flex 0.75, 3.75 and 0.0375; priority 2.70, 13.50 and
// 0.135; contributor 0.75, 3.75 and 0.0375; GitHub Copilot and Cursor 1.50,
// 7.50 and 0.075. None is the fallback. Release 0.4.1 named no Gemini 4
// Hydrogen, and priced it at each sheet's fallback, on Google 7.20 input,
// 36.00 output and 0.72 cache read.
func TestGemini4HydrogenPricesAtItsOwnRows(t *testing.T) {
	type prices struct{ input, output, cacheRead string }
	cases := []struct {
		provider, tier string
		prices
	}{
		{ProviderGoogle, TierStandard, prices{"1.50", "7.50", "0.075"}},
		{ProviderGoogle, "batch", prices{"0.75", "3.75", "0.0375"}},
		{ProviderGoogle, "flex", prices{"0.75", "3.75", "0.0375"}},
		{ProviderGoogle, "priority", prices{"2.70", "13.50", "0.135"}},
		{ProviderGoogle, "contributor", prices{"0.75", "3.75", "0.0375"}},
		{"github-copilot", TierStandard, prices{"1.50", "7.50", "0.075"}},
		{"cursor", TierStandard, prices{"1.50", "7.50", "0.075"}},
	}
	c := pinned(t)
	before := embedded(t, "0.4.1")
	for _, tc := range cases {
		for class, price := range map[focus.TokenClass]string{focus.InputUncached: tc.input, focus.Output: tc.output, focus.CacheRead: tc.cacheRead} {
			q := query(tc.provider, "gemini-4-hydrogen", class)
			q.ServiceTier, q.At = tc.tier, time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
			got, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			id := tc.provider + ":gemini-4-hydrogen:global:" + tc.tier + ":all:" + string(class)
			if got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
				t.Errorf("%s %s %s: %s at %s, fallback %t; want %s at %s", tc.provider, tc.tier, class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, price)
			}
			old, err := before.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if !old.Fallback || old.SkuPriceID != tc.provider+":fallback:"+string(class) {
				t.Errorf("release 0.4.1 %s %s %s: %s at %s, fallback %t; want the fallback", tc.provider, tc.tier, class, old.SkuPriceID, old.ListUnitPrice, old.Fallback)
			}
		}
	}
	for class, price := range map[focus.TokenClass]string{focus.InputUncached: "7.20", focus.Output: "36.00", focus.CacheRead: "0.72"} {
		got, err := before.Lookup(query(ProviderGoogle, "gemini-4-hydrogen", class))
		if err != nil {
			t.Fatal(err)
		}
		if !got.Fallback || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
			t.Errorf("release 0.4.1 google %s: %s at %s, fallback %t; want the fallback at %s", class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, price)
		}
	}
}

// TestAnEndedTierFallsToTheFallback holds the Contributor tier Google's page
// stopped listing for Gemini 3.8 Flash, Gemini 3.5 Flash-Lite and Gemini 3.1
// Pro Preview, which release 0.4.1 priced and 0.4.2 does not. A Contributor
// request on 2026-11-13 prices at the model's own Contributor row from 0.4.1,
// in USD per million tokens: 3.8 Flash 0.375 input, 1.875 output and 0.0375
// cache read; 3.5 Flash-Lite 0.15, 1.25 and 0.015; 3.1 Pro Preview up to
// 200,000 input tokens 1.00, 6.00 and 0.10. From 0.4.2 the same request
// prices at Google's fallback, 7.20, 36.00 and 0.72, marked as a fallback
// with its basis, and not at another tier's row of the model, so a run's row
// carries the fallback note. Gemini 4 Argon, whose Contributor tier the page
// still lists, prices at its own Contributor row in both releases.
func TestAnEndedTierFallsToTheFallback(t *testing.T) {
	type prices struct{ input, output, cacheRead string }
	ended := []struct {
		model, context string
		prices
	}{
		{"gemini-3.8-flash", "all", prices{"0.375", "1.875", "0.0375"}},
		{"gemini-3.5-flash-lite", "all", prices{"0.15", "1.25", "0.015"}},
		{"gemini-3.1-pro-preview", "to-200000", prices{"1.00", "6.00", "0.10"}},
	}
	fallback := prices{"7.20", "36.00", "0.72"}
	day := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	before, after := embedded(t, "0.4.1"), pinned(t)
	lookup := func(c *Catalog, model string, class focus.TokenClass) Price {
		t.Helper()
		q := query(ProviderGoogle, model, class)
		q.ServiceTier, q.At = "contributor", day
		got, err := c.Lookup(q)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	byClass := func(p prices) map[focus.TokenClass]string {
		return map[focus.TokenClass]string{focus.InputUncached: p.input, focus.Output: p.output, focus.CacheRead: p.cacheRead}
	}
	for _, tc := range ended {
		fallbacks := byClass(fallback)
		for class, price := range byClass(tc.prices) {
			id := "google:" + tc.model + ":global:contributor:" + tc.context + ":" + string(class)
			if got := lookup(before, tc.model, class); got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
				t.Errorf("release 0.4.1 %s contributor %s: %s at %s, fallback %t; want %s at %s", tc.model, class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, price)
			}
			got := lookup(after, tc.model, class)
			if id := "google:fallback:" + string(class); !got.Fallback || got.FallbackBasis == "" || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(fallbacks[class])) != 0 {
				t.Errorf("release 0.4.2 %s contributor %s: %s at %s, fallback %t, basis %q; want %s at %s, marked as a fallback", tc.model, class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.FallbackBasis, id, fallbacks[class])
			}
		}
	}
	for class, price := range byClass(prices{"1.00", "5.00", "0.05"}) {
		id := "google:gemini-4-argon:global:contributor:all:" + string(class)
		for _, c := range []*Catalog{before, after} {
			if got := lookup(c, "gemini-4-argon", class); got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
				t.Errorf("release %s gemini-4-argon contributor %s: %s at %s, fallback %t; want %s at %s", c.Version(), class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, price)
			}
		}
	}
}

// TestTheModelsOfCatalog043PriceAtTheirOwnRows holds the models release 0.4.3
// adds to their own standard rows on each sheet that prices them, in USD per
// million tokens of input, output and cache read. On OpenAI and GitHub
// Copilot, GPT-6.2 Astra is 8.00, 40.00 and 0.40 up to 272,000 input tokens
// and 16.00, 60.00 and 0.80 above; GPT-6.2 Sol is 2.00, 10.00 and 0.10, then
// 4.00, 15.00 and 0.20. Gemini 4 Neon is 3.00, 15.00 and 0.15 on Google,
// GitHub Copilot and Cursor. MAI Code 2 is 0.50, 2.50 and 0.025 on GitHub
// Copilot. None is the fallback. Release 0.4.2 named none of them, and bounds
// each by its sheet's fallback.
func TestTheModelsOfCatalog043PriceAtTheirOwnRows(t *testing.T) {
	type prices struct{ input, output, cacheRead string }
	cases := []struct {
		provider, model, context string
		inputTokens              int64
		prices
	}{
		{ProviderOpenAI, "gpt-6.2-astra", "to-272000", 272000, prices{"8.00", "40.00", "0.40"}},
		{ProviderOpenAI, "gpt-6.2-astra", "over-272000", 272001, prices{"16.00", "60.00", "0.80"}},
		{ProviderOpenAI, "gpt-6.2-sol", "to-272000", 272000, prices{"2.00", "10.00", "0.10"}},
		{ProviderOpenAI, "gpt-6.2-sol", "over-272000", 272001, prices{"4.00", "15.00", "0.20"}},
		{"github-copilot", "gpt-6.2-astra", "to-272000", 272000, prices{"8.00", "40.00", "0.40"}},
		{"github-copilot", "gpt-6.2-astra", "over-272000", 272001, prices{"16.00", "60.00", "0.80"}},
		{"github-copilot", "gpt-6.2-sol", "to-272000", 272000, prices{"2.00", "10.00", "0.10"}},
		{"github-copilot", "gpt-6.2-sol", "over-272000", 272001, prices{"4.00", "15.00", "0.20"}},
		{ProviderGoogle, "gemini-4-neon", "all", 0, prices{"3.00", "15.00", "0.15"}},
		{"github-copilot", "gemini-4-neon", "all", 0, prices{"3.00", "15.00", "0.15"}},
		{"cursor", "gemini-4-neon", "all", 0, prices{"3", "15", "0.15"}},
		{"github-copilot", "mai-code-2", "all", 0, prices{"0.50", "2.50", "0.025"}},
	}
	c, before := pinned(t), embedded(t, "0.4.2")
	for _, tc := range cases {
		for class, price := range map[focus.TokenClass]string{focus.InputUncached: tc.input, focus.Output: tc.output, focus.CacheRead: tc.cacheRead} {
			q := query(tc.provider, tc.model, class)
			q.ContextInputTokens, q.At = tc.inputTokens, time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
			got, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			id := tc.provider + ":" + tc.model + ":global:standard:" + tc.context + ":" + string(class)
			if got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
				t.Errorf("%s %s %s: %s at %s, fallback %t; want %s at %s", tc.provider, tc.model, class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, price)
			}
			q.Bound = true
			old, err := before.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if !old.Fallback || old.SkuPriceID != tc.provider+":fallback:"+string(class) {
				t.Errorf("release 0.4.2 %s %s %s: %s at %s, fallback %t; want the fallback", tc.provider, tc.model, class, old.SkuPriceID, old.ListUnitPrice, old.Fallback)
			}
		}
	}
}

// TestAStatedPriceStepAppliesFromItsDay holds two prices the pages announce
// for a later day, in USD per million tokens of input, output and cache read.
// GPT-6.2 Astra's Ultrafast tier is 24.00, 120.00 and 1.20 up to 272,000
// input tokens and 48.00, 180.00 and 2.40 above on 2027-02-28, and 48.00,
// 240.00 and 2.40, then 96.00, 360.00 and 4.80, from 2027-03-01. MAI Code 2
// on GitHub Copilot is 0.50, 2.50 and 0.025 on 2027-05-16, and 1.00, 5.00
// and 0.05 from 2027-05-17. Each day prices at its own row, and none at the
// fallback.
func TestAStatedPriceStepAppliesFromItsDay(t *testing.T) {
	type prices struct{ input, output, cacheRead string }
	cases := []struct {
		provider, model, tier, context, step string
		inputTokens                          int64
		before, after                        prices
	}{
		{ProviderOpenAI, "gpt-6.2-astra", "ultrafast", "to-272000", "2027-03-01", 272000, prices{"24.00", "120.00", "1.20"}, prices{"48.00", "240.00", "2.40"}},
		{ProviderOpenAI, "gpt-6.2-astra", "ultrafast", "over-272000", "2027-03-01", 272001, prices{"48.00", "180.00", "2.40"}, prices{"96.00", "360.00", "4.80"}},
		{"github-copilot", "mai-code-2", TierStandard, "all", "2027-05-17", 0, prices{"0.50", "2.50", "0.025"}, prices{"1.00", "5.00", "0.05"}},
	}
	byClass := func(p prices) map[focus.TokenClass]string {
		return map[focus.TokenClass]string{focus.InputUncached: p.input, focus.Output: p.output, focus.CacheRead: p.cacheRead}
	}
	c := pinned(t)
	for _, tc := range cases {
		step, err := time.Parse(dayLayout, tc.step)
		if err != nil {
			t.Fatal(err)
		}
		after := byClass(tc.after)
		for class, price := range byClass(tc.before) {
			id := tc.provider + ":" + tc.model + ":global:" + tc.tier + ":" + tc.context + ":" + string(class)
			for _, day := range []struct {
				at        time.Time
				id, price string
			}{
				{step.Add(-time.Second), id, price},
				{step, id + ":from-" + tc.step, after[class]},
			} {
				q := query(tc.provider, tc.model, class)
				q.ServiceTier, q.ContextInputTokens, q.At = tc.tier, tc.inputTokens, day.at
				got, err := c.Lookup(q)
				if err != nil {
					t.Fatal(err)
				}
				if got.Fallback || got.SkuPriceID != day.id || got.ListUnitPrice.Cmp(decimal.MustParse(day.price)) != 0 {
					t.Errorf("%s %s %s on %s: %s at %s, fallback %t; want %s at %s", tc.provider, tc.tier, class, day.at.Format(time.DateTime), got.SkuPriceID, got.ListUnitPrice, got.Fallback, day.id, day.price)
				}
			}
		}
	}
}

// TestAnEndedPromotionPricesAtTheFallback holds GPT-6 Rosalind in release
// 0.4.6, which reads its price as a promotion OpenAI's page states through
// 2026-12-31 and no price after it. In USD per million tokens of input, output and cache
// read, a request on 2026-12-31 prices at the promotion's rows, 10.00, 50.00
// and 1.00 up to 272,000 input tokens and 20.00, 75.00 and 2.00 above. On
// 2027-01-01 the lookup finds no row of the model, so the request prices at
// OpenAI's fallback, 150.00, 600.00 and 12.00, marked as a fallback with its
// basis and as a price that ended on 2027-01-01, and not at another model's
// or tier's row: a run's row for it says the price ended. Release 0.4.2
// priced the model at 15.00, 75.00 and 1.50, then 30.00, 112.50 and 3.00,
// with no end. Release 0.4.8 reads the page's "at least through" as no end, and
// prices the model at the promotion's rows on both days.
func TestAnEndedPromotionPricesAtTheFallback(t *testing.T) {
	type prices struct{ input, output, cacheRead string }
	cases := []struct {
		context      string
		inputTokens  int64
		promotion    prices
		earlierPrice prices
	}{
		{"to-272000", 272000, prices{"10.00", "50.00", "1.00"}, prices{"15.00", "75.00", "1.50"}},
		{"over-272000", 272001, prices{"20.00", "75.00", "2.00"}, prices{"30.00", "112.50", "3.00"}},
	}
	byClass := func(p prices) map[focus.TokenClass]string {
		return map[focus.TokenClass]string{focus.InputUncached: p.input, focus.Output: p.output, focus.CacheRead: p.cacheRead}
	}
	fallback := byClass(prices{"150.00", "600.00", "12.00"})
	lastDay := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
	ended := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	c, before, open := embedded(t, "0.4.6"), embedded(t, "0.4.2"), pinned(t)
	for _, tc := range cases {
		earlier := byClass(tc.earlierPrice)
		for class, price := range byClass(tc.promotion) {
			id := "openai:gpt-6-rosalind:global:standard:" + tc.context + ":" + string(class)
			q := query(ProviderOpenAI, "gpt-6-rosalind", class)
			q.ContextInputTokens, q.At = tc.inputTokens, lastDay
			got, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
				t.Errorf("%s on 2026-12-31: %s at %s, fallback %t; want %s at %s", id, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, price)
			}
			q.At = ended
			got, err = c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if want := "openai:fallback:" + string(class); !got.Fallback || got.FallbackBasis == "" || got.SkuPriceID != want || got.ListUnitPrice.Cmp(decimal.MustParse(fallback[class])) != 0 || got.EndedOn != "2027-01-01" {
				t.Errorf("%s on 2027-01-01: %s at %s, fallback %t, basis %q, ended on %q; want %s at %s, marked as a fallback for a price that ended on 2027-01-01", id, got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.FallbackBasis, got.EndedOn, want, fallback[class])
			}
			for _, at := range []time.Time{lastDay, ended} {
				q.At = at
				old, err := before.Lookup(q)
				if err != nil {
					t.Fatal(err)
				}
				if old.Fallback || old.SkuPriceID != id || old.ListUnitPrice.Cmp(decimal.MustParse(earlier[class])) != 0 {
					t.Errorf("release 0.4.2 %s on %s: %s at %s, fallback %t; want %s at %s", id, at.Format(dayLayout), old.SkuPriceID, old.ListUnitPrice, old.Fallback, id, earlier[class])
				}
				held, err := open.Lookup(q)
				if err != nil {
					t.Fatal(err)
				}
				if held.Fallback || held.SkuPriceID != id || held.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
					t.Errorf("release %s %s on %s: %s at %s, fallback %t; want %s at %s", open.Version(), id, at.Format(dayLayout), held.SkuPriceID, held.ListUnitPrice, held.Fallback, id, price)
				}
			}
		}
	}
}

// TestAModelThatLeftAPageKeepsItsRow holds Claude Opus 5 on GitHub Copilot,
// whose page stopped listing it after release 0.4.2 read it on 2026-11-14.
// Release 0.4.3 keeps its rows as 0.4.2 read them, so a request prices the
// same in both, in USD per million tokens: 5.00 input, 25.00 output and 0.50
// cache read, at the model's own row and not at the fallback, on the day 0.4.3
// was read and on a later one. Each of its rows still starts on 2026-11-14,
// with no end. It holds Gemini 2.5 Pro on Google the same way: its page
// stopped listing the model after release 0.4.4 read it on 2026-12-01, and
// releases 0.4.5, 0.4.6, 0.4.8 and 0.4.9 keep each of its rows with the start, end
// and price 0.4.4 gave it. A standard request prices the same in all five: 0.75 input,
// 3.75 output and 0.075 cache read on 2026-12-02, at the rows dated from
// 2026-12-01, and 1.50, 7.50 and 0.15 on 2027-02-01, at the rows dated from
// 2027-01-01. Google's reasoning row in all five releases still names Gemini
// 2.5 Pro and Gemini 2.5 Flash, and bills their thinking tokens as output.
func TestAModelThatLeftAPageKeepsItsRow(t *testing.T) {
	prices := map[focus.TokenClass]string{focus.InputUncached: "5.00", focus.Output: "25.00", focus.CacheRead: "0.50"}
	c, before := pinned(t), embedded(t, "0.4.2")
	for class, price := range prices {
		id := "github-copilot:claude-opus-5:global:standard:all:" + string(class)
		for _, at := range []time.Time{time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC), time.Date(2027, 2, 1, 12, 0, 0, 0, time.UTC)} {
			q := query("github-copilot", "claude-opus-5", class)
			q.At = at
			for _, release := range []*Catalog{before, c} {
				got, err := release.Lookup(q)
				if err != nil {
					t.Fatal(err)
				}
				if got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
					t.Errorf("release %s %s on %s: %s at %s, fallback %t; want %s at %s", release.Version(), class, at.Format(dayLayout), got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, price)
				}
			}
		}
	}
	for _, r := range c.sheets["github-copilot"].Rows {
		if r.ModelID == "claude-opus-5" && (r.EffectiveStart != "2026-11-14" || r.EffectiveEnd != nil) {
			t.Errorf("%s starts %s and ends %v, not as release 0.4.2 read it on 2026-11-14 with no end", r.SkuPriceID, r.EffectiveStart, r.EffectiveEnd)
		}
	}
	read, carried := embedded(t, "0.4.4"), []*Catalog{embedded(t, "0.4.5"), embedded(t, "0.4.6"), embedded(t, "0.4.8"), c}
	if c.Version() != "0.4.9" {
		t.Fatalf("Gemini 2.5 Pro left Google's page after catalog 0.4.4, and the binary carries %s: state what the new catalog keeps", c.Version())
	}
	for class, price := range map[focus.TokenClass][2]string{focus.InputUncached: {"0.75", "1.50"}, focus.Output: {"3.75", "7.50"}, focus.CacheRead: {"0.075", "0.15"}} {
		for i, on := range []struct {
			at   time.Time
			from string
		}{
			{time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC), "2026-12-01"},
			{time.Date(2027, 2, 1, 12, 0, 0, 0, time.UTC), "2027-01-01"},
		} {
			id := "google:gemini-2.5-pro:global:standard:all:" + string(class) + ":from-" + on.from
			q := query(ProviderGoogle, "gemini-2.5-pro", class)
			q.At = on.at
			for _, release := range append([]*Catalog{read}, carried...) {
				got, err := release.Lookup(q)
				if err != nil {
					t.Fatal(err)
				}
				if got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(price[i])) != 0 {
					t.Errorf("release %s gemini-2.5-pro %s on %s: %s at %s, fallback %t; want %s at %s", release.Version(), class, on.at.Format(dayLayout), got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, price[i])
				}
			}
		}
	}
	kept := func(release *Catalog) map[string]string {
		rows := map[string]string{}
		for _, r := range release.sheets[ProviderGoogle].Rows {
			if r.ModelID == "gemini-2.5-pro" {
				end := "open"
				if r.EffectiveEnd != nil {
					end = *r.EffectiveEnd
				}
				rows[r.SkuPriceID] = r.EffectiveStart + " to " + end + " at " + r.ListUnitPrice
			}
		}
		return rows
	}
	for _, release := range carried {
		if then, now := kept(read), kept(release); len(then) == 0 || !maps.Equal(then, now) {
			t.Errorf("release %s keeps gemini-2.5-pro's rows as %v; release 0.4.4 read them as %v", release.Version(), now, then)
		}
	}
	for _, release := range []string{"0.4.4", "0.4.5", "0.4.6", "0.4.8", c.Version()} {
		models, billedAs := reasoningRow(t, release, ProviderGoogle)
		if !slices.Contains(models, "gemini-2.5-pro") || !slices.Contains(models, "gemini-2.5-flash") || billedAs != "output" {
			t.Errorf("release %s's Google reasoning row names %v and bills thinking tokens as %q; want gemini-2.5-pro and gemini-2.5-flash among them, billed as output", release, models, billedAs)
		}
	}
}

// reasoningRow is a release's reasoning row on one provider's sheet: the
// models it names and the class it bills their thinking tokens as. No lookup
// reads the row, so it is held as the sheet states it.
func reasoningRow(t *testing.T, version, provider string) ([]string, string) {
	t.Helper()
	names, err := fs.Glob(catalogdata.Sheets, version+"/"+provider+"-*.json")
	if err != nil || len(names) != 1 {
		t.Fatalf("release %s: %s sheets %v, %v", version, provider, names, err)
	}
	data, err := fs.ReadFile(catalogdata.Sheets, names[0])
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Rows []struct {
			RowType           string   `json:"RowType"`
			AppliesToModels   []string `json:"AppliesToModels"`
			ReasoningBilledAs string   `json:"ReasoningBilledAs"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	for _, r := range s.Rows {
		if r.RowType == "reasoning" {
			return r.AppliesToModels, r.ReasoningBilledAs
		}
	}
	t.Fatalf("release %s states no reasoning row for %s", version, provider)
	return nil, ""
}

// TestAPromotionThatEndedIsFollowedByItsListPrice holds GPT-5.6 Sol on
// OpenAI's sheet of the default release, whose promotion ended on 2026-12-01
// and whose list price OpenAI's page states from that day, in USD per million
// tokens of input, output and cache read. On 2026-11-30 a request prices at
// the promotion's rows, 4.00, 20.00 and 0.40 up to 272,000 input tokens and
// 8.00, 30.00 and 0.80 above; on 2026-12-01 at the list rows, 5.00, 30.00
// and 0.50, then 10.00, 45.00 and 1.00. Neither is the fallback, and neither
// says a price ended.
func TestAPromotionThatEndedIsFollowedByItsListPrice(t *testing.T) {
	type prices struct{ input, output, cacheRead string }
	cases := []struct {
		context          string
		inputTokens      int64
		promotion, after prices
	}{
		{"to-272000", 272000, prices{"4.00", "20.00", "0.40"}, prices{"5.00", "30.00", "0.50"}},
		{"over-272000", 272001, prices{"8.00", "30.00", "0.80"}, prices{"10.00", "45.00", "1.00"}},
	}
	byClass := func(p prices) map[focus.TokenClass]string {
		return map[focus.TokenClass]string{focus.InputUncached: p.input, focus.Output: p.output, focus.CacheRead: p.cacheRead}
	}
	c := pinned(t)
	for _, tc := range cases {
		after := byClass(tc.after)
		for class, price := range byClass(tc.promotion) {
			id := "openai:gpt-5.6-sol:global:standard:" + tc.context + ":" + string(class)
			for _, day := range []struct {
				at        time.Time
				id, price string
			}{
				{time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC), id, price},
				{time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), id + ":from-2026-12-01", after[class]},
			} {
				q := query(ProviderOpenAI, "gpt-5.6-sol", class)
				q.ContextInputTokens, q.At = tc.inputTokens, day.at
				got, err := c.Lookup(q)
				if err != nil {
					t.Fatal(err)
				}
				if got.Fallback || got.EndedOn != "" || got.SkuPriceID != day.id || got.ListUnitPrice.Cmp(decimal.MustParse(day.price)) != 0 {
					t.Errorf("%s %s on %s: %s at %s, fallback %t, ended on %q; want %s at %s", tc.context, class, day.at.Format(time.DateTime), got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.EndedOn, day.id, day.price)
				}
			}
		}
	}
}

// TestAPriceThatEndedWithNothingAfterItSaysSo holds two prices of the default
// release that end with no row after them, in USD per million tokens. Claude
// Opus 4.8 in fast mode on Anthropic is 10 input and 50 output on 2026-11-30,
// with cache reads at 0.1 times the fast input, and Anthropic's fallback, 16,
// 80 and 1.50, from 2026-12-01; its standard tier still prices at its own row,
// 5 input. Claude Opus 4.8 in fast mode on GitHub Copilot is 10.00 input,
// 50.00 output, 1.00 cache read and 12.50 cache write on 2026-12-01, and GitHub
// Copilot's fallback, 20.00, 75.00, 2.00 and 25.00, from 2026-12-02. Each
// fallback says the price ended, and on which day, in the note a run's row
// carries.
func TestAPriceThatEndedWithNothingAfterItSaysSo(t *testing.T) {
	const ended = "priced at the catalog fallback tier: the sheet's price for this model, tier and class ended on "
	cases := []struct {
		provider, model, tier string
		class                 focus.TokenClass
		end                   string
		id, price, fallback   string
	}{
		{ProviderAnthropic, "claude-opus-4-8", TierFast, focus.InputUncached, "2026-12-01", "anthropic:claude-opus-4-8:global:fast:all:input_uncached", "10", "16"},
		{ProviderAnthropic, "claude-opus-4-8", TierFast, focus.Output, "2026-12-01", "anthropic:claude-opus-4-8:global:fast:all:output", "50", "80"},
		{ProviderAnthropic, "claude-opus-4-8", TierFast, focus.CacheRead, "2026-12-01", "anthropic:claude-opus-4-8:global:fast:all:cache_read", "1", "1.50"},
		{"github-copilot", "claude-opus-4.8", TierFast, focus.InputUncached, "2026-12-02", "github-copilot:claude-opus-4.8:global:fast:all:input_uncached", "10.00", "20.00"},
		{"github-copilot", "claude-opus-4.8", TierFast, focus.Output, "2026-12-02", "github-copilot:claude-opus-4.8:global:fast:all:output", "50.00", "75.00"},
		{"github-copilot", "claude-opus-4.8", TierFast, focus.CacheRead, "2026-12-02", "github-copilot:claude-opus-4.8:global:fast:all:cache_read", "1.00", "2.00"},
		{"github-copilot", "claude-opus-4.8", TierFast, "cache_write_unspecified", "2026-12-02", "github-copilot:claude-opus-4.8:global:fast:all:cache_write_unspecified", "12.50", "25.00"},
	}
	c := pinned(t)
	for _, tc := range cases {
		end := day(t, tc.end)
		q := query(tc.provider, tc.model, tc.class)
		q.ServiceTier, q.At = tc.tier, end.Add(-time.Second)
		last, err := c.Lookup(q)
		if err != nil {
			t.Fatal(err)
		}
		if last.Fallback || last.EndedOn != "" || last.SkuPriceID != tc.id || last.ListUnitPrice.Cmp(decimal.MustParse(tc.price)) != 0 {
			t.Errorf("%s %s %s %s on the day before %s: %s at %s, fallback %t; want %s at %s", tc.provider, tc.model, tc.tier, tc.class, tc.end, last.SkuPriceID, last.ListUnitPrice, last.Fallback, tc.id, tc.price)
		}
		q.At = end
		got, err := c.Lookup(q)
		if err != nil {
			t.Fatal(err)
		}
		id := tc.provider + ":fallback:" + string(tc.class)
		if !got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(tc.fallback)) != 0 || got.FallbackNote() != ended+tc.end {
			t.Errorf("%s %s %s %s on %s: %s at %s, fallback %t, note %q; want %s at %s, noted %q", tc.provider, tc.model, tc.tier, tc.class, tc.end, got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.FallbackNote(), id, tc.fallback, ended+tc.end)
		}
	}
	q := query(ProviderAnthropic, "claude-opus-4-8", focus.InputUncached)
	q.At = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	standard, err := c.Lookup(q)
	if err != nil {
		t.Fatal(err)
	}
	if standard.Fallback || standard.SkuPriceID != "anthropic:claude-opus-4-8:global:standard:all:input_uncached" || standard.ListUnitPrice.Cmp(decimal.MustParse("5")) != 0 {
		t.Errorf("claude-opus-4-8 standard input on 2026-12-01: %s at %s, fallback %t; want its own row at 5", standard.SkuPriceID, standard.ListUnitPrice, standard.Fallback)
	}
}

// excludedFromTheTokenRate lists the models a release's Cursor sheet exempts
// from Cursor's token rate. The lookup does not add the rate, so the
// exemption is held as the sheet states it.
func excludedFromTheTokenRate(t *testing.T, version string) []string {
	t.Helper()
	names, err := fs.Glob(catalogdata.Sheets, version+"/cursor-*.json")
	if err != nil || len(names) != 1 {
		t.Fatalf("release %s: Cursor sheets %v, %v", version, names, err)
	}
	data, err := fs.ReadFile(catalogdata.Sheets, names[0])
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Rows []struct {
			SkuPriceID     string   `json:"SkuPriceId"`
			ExcludedModels []string `json:"ExcludedModels"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	for _, r := range s.Rows {
		if r.SkuPriceID == "cursor:additive:cursor-token-rate" {
			return r.ExcludedModels
		}
	}
	t.Fatalf("release %s states no Cursor token rate", version)
	return nil
}

// TestARowThePageNoLongerStatesKeepsItsPrice holds three Cursor prices that
// Cursor's page stopped stating, which the default release keeps as release
// 0.4.3 read them, in USD per million tokens. Grok 4.7 above 256,000 input
// tokens is 4 input, 1 cache read and 12 output, and 6, 1.5 and 18 in fast
// mode. In region us its price is the global one times the data residency
// multiplier of 1.1: 4.4 input above 256,000 tokens. GPT-5.4 Nano is 0.2
// input, 0.02 cache read and 1.25 output, and stays exempt from Cursor's
// token rate. Both releases answer the same on 2026-12-01, and none is the
// fallback.
func TestARowThePageNoLongerStatesKeepsItsPrice(t *testing.T) {
	cases := []struct {
		model, tier, region string
		inputTokens         int64
		class               focus.TokenClass
		id, price           string
	}{
		{"grok-4.7", TierStandard, RegionGlobal, 256001, focus.InputUncached, "cursor:grok-4.7:global:standard:over-256000-to-500000:input_uncached", "4"},
		{"grok-4.7", TierStandard, RegionGlobal, 256001, focus.CacheRead, "cursor:grok-4.7:global:standard:over-256000-to-500000:cache_read", "1"},
		{"grok-4.7", TierStandard, RegionGlobal, 256001, focus.Output, "cursor:grok-4.7:global:standard:over-256000-to-500000:output", "12"},
		{"grok-4.7", TierFast, RegionGlobal, 256001, focus.InputUncached, "cursor:grok-4.7:global:fast:over-256000-to-500000:input_uncached", "6"},
		{"grok-4.7", TierFast, RegionGlobal, 256001, focus.CacheRead, "cursor:grok-4.7:global:fast:over-256000-to-500000:cache_read", "1.5"},
		{"grok-4.7", TierFast, RegionGlobal, 256001, focus.Output, "cursor:grok-4.7:global:fast:over-256000-to-500000:output", "18"},
		{"grok-4.7", TierStandard, "us", 256001, focus.InputUncached, "cursor:grok-4.7:us:standard:over-256000-to-500000:input_uncached", "4.4"},
		{"gpt-5.4-nano", TierStandard, RegionGlobal, 0, focus.InputUncached, "cursor:gpt-5.4-nano:global:standard:all:input_uncached", "0.2"},
		{"gpt-5.4-nano", TierStandard, RegionGlobal, 0, focus.CacheRead, "cursor:gpt-5.4-nano:global:standard:all:cache_read", "0.02"},
		{"gpt-5.4-nano", TierStandard, RegionGlobal, 0, focus.Output, "cursor:gpt-5.4-nano:global:standard:all:output", "1.25"},
	}
	c, before := pinned(t), embedded(t, "0.4.3")
	for _, tc := range cases {
		q := query("cursor", tc.model, tc.class)
		q.ServiceTier, q.Region, q.ContextInputTokens, q.At = tc.tier, tc.region, tc.inputTokens, time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
		for _, release := range []*Catalog{before, c} {
			got, err := release.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if got.Fallback || got.SkuPriceID != tc.id || got.ListUnitPrice.Cmp(decimal.MustParse(tc.price)) != 0 || (tc.region != RegionGlobal) != (got.ResidencyMultiplier != nil) {
				t.Errorf("release %s %s %s %s in %s: %s at %s, fallback %t, multiplier %v; want %s at %s", release.Version(), tc.model, tc.tier, tc.class, tc.region, got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.ResidencyMultiplier, tc.id, tc.price)
			}
		}
	}
	for _, release := range []*Catalog{before, c} {
		if !slices.Contains(excludedFromTheTokenRate(t, release.Version()), "gpt-5.4-nano") {
			t.Errorf("release %s does not exempt gpt-5.4-nano from Cursor's token rate", release.Version())
		}
	}
}

// TestTheModelsOfCatalog044PriceAtTheirOwnRows holds the four healthcare
// models release 0.4.4 adds to their own standard rows on OpenAI's sheet, in
// USD per million tokens of input and output, on 2026-12-01. GPT-6.2 Astra
// Healthcare is 8.00 and 40.00 up to 272,000 input tokens and 16.00 and 60.00
// above; GPT-6.2 Sol Healthcare and GPT-6.1 Sol Healthcare are 2.00 and
// 10.00, then 4.00 and 15.00; GPT-6 Astra Healthcare is 10.00 and 50.00, then
// 20.00 and 75.00. None is the fallback. Release 0.4.3 named none of them,
// and priced each at the fallback.
func TestTheModelsOfCatalog044PriceAtTheirOwnRows(t *testing.T) {
	cases := []struct {
		model, context string
		inputTokens    int64
		input, output  string
	}{
		{"gpt-6.2-astra-healthcare", "to-272000", 272000, "8.00", "40.00"},
		{"gpt-6.2-astra-healthcare", "over-272000", 272001, "16.00", "60.00"},
		{"gpt-6.2-sol-healthcare", "to-272000", 272000, "2.00", "10.00"},
		{"gpt-6.2-sol-healthcare", "over-272000", 272001, "4.00", "15.00"},
		{"gpt-6-astra-healthcare", "to-272000", 272000, "10.00", "50.00"},
		{"gpt-6-astra-healthcare", "over-272000", 272001, "20.00", "75.00"},
		{"gpt-6.1-sol-healthcare", "to-272000", 272000, "2.00", "10.00"},
		{"gpt-6.1-sol-healthcare", "over-272000", 272001, "4.00", "15.00"},
	}
	c, before := pinned(t), embedded(t, "0.4.3")
	for _, tc := range cases {
		for class, price := range map[focus.TokenClass]string{focus.InputUncached: tc.input, focus.Output: tc.output} {
			q := query(ProviderOpenAI, tc.model, class)
			q.ContextInputTokens, q.At = tc.inputTokens, time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
			got, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			id := "openai:" + tc.model + ":global:standard:" + tc.context + ":" + string(class)
			if got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
				t.Errorf("%s %s: %s at %s, fallback %t; want %s at %s", tc.model, class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, price)
			}
			old, err := before.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if !old.Fallback || old.SkuPriceID != "openai:fallback:"+string(class) {
				t.Errorf("release 0.4.3 %s %s: %s at %s, fallback %t; want the fallback", tc.model, class, old.SkuPriceID, old.ListUnitPrice, old.Fallback)
			}
		}
	}
}

// TestAPriceThePageChangedHoldsItsOldPriceBeforeTheDay holds Gemini 4 Argon's
// Contributor tier on Google's sheet of the default release. Google's page read
// on 2026-12-02 states a new price and no day for the change, so the rows
// release 0.4.4 read end on 2026-12-02 and new rows follow them from that day.
// In USD per million tokens of input, output and cache read, a request on
// 2026-12-01 prices at the earlier rows, 1.00, 5.00 and 0.05, and one on
// 2026-12-02 at the rows that follow, 2.00, 10.00 and 0.10. Neither is the
// fallback, and neither says a price ended. The release answers the same with
// each sheet's rows reversed, which puts each follower before the row it
// follows.
func TestAPriceThePageChangedHoldsItsOldPriceBeforeTheDay(t *testing.T) {
	prices := []struct {
		class         focus.TokenClass
		before, after string
	}{
		{focus.InputUncached, "1.00", "2.00"},
		{focus.Output, "5.00", "10.00"},
		{focus.CacheRead, "0.05", "0.10"},
	}
	orders := map[string]*Catalog{"file order": pinned(t), "reversed": reversedRelease(t, catalogdata.Version)}
	for order, c := range orders {
		s := c.sheets[ProviderGoogle]
		for _, p := range prices {
			id := "google:gemini-4-argon:global:contributor:all:" + string(p.class)
			earlier, follower := rowIndex(s, id), rowIndex(s, id+":from-2026-12-02")
			if earlier < 0 || follower < 0 || (order == "reversed") != (follower < earlier) {
				t.Fatalf("release %s in %s: %s at %d and its follower at %d", c.Version(), order, id, earlier, follower)
			}
			if end := s.Rows[earlier].EffectiveEnd; end == nil || *end != "2026-12-02" || s.Rows[follower].EffectiveStart != "2026-12-02" {
				t.Errorf("release %s: %s ends %v and its follower starts %s; want both on 2026-12-02", c.Version(), id, end, s.Rows[follower].EffectiveStart)
			}
			for _, on := range []struct {
				at        time.Time
				id, price string
			}{
				{time.Date(2026, 12, 1, 23, 59, 59, 0, time.UTC), id, p.before},
				{time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), id + ":from-2026-12-02", p.after},
			} {
				q := query(ProviderGoogle, "gemini-4-argon", p.class)
				q.ServiceTier, q.At = "contributor", on.at
				got, err := c.Lookup(q)
				if err != nil {
					t.Fatal(err)
				}
				if got.Fallback || got.EndedOn != "" || got.SkuPriceID != on.id || got.ListUnitPrice.Cmp(decimal.MustParse(on.price)) != 0 {
					t.Errorf("%s contributor %s on %s: %s at %s, fallback %t, ended on %q; want %s at %s", order, p.class, on.at.Format(time.DateTime), got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.EndedOn, on.id, on.price)
				}
			}
		}
	}
}

// TestAPriceDatedByAnEarlierSheetKeepsItsRow holds two prices release 0.4.4
// read on 2026-12-01 under ids dated from that day, which releases 0.4.5, read
// on 2026-12-02, 0.4.6, read on 2026-12-06, and 0.4.9, read on 2026-12-23,
// keep with the same id and start. In USD per million tokens of input, output and cache read, GPT-5.6
// Sol on OpenAI is 5.00, 30.00 and 0.50 up to 272,000 input tokens and 10.00,
// 45.00 and 1.00 above, and Gemini 4 Carbon on Cursor is 2, 10 and 0.1. On
// 2026-12-01, 2026-12-02 and 2026-12-15 each request prices at that row in
// releases 0.4.4 and 0.4.5, and in releases 0.4.6 and 0.4.9, 0.4.9 also with
// each sheet's rows reversed. Release 0.4.6 ends Carbon's row on 2026-12-03,
// when Cursor's page changed the price, so from that day both price Carbon at
// the row that follows, which TestAChangedPriceHoldsFromTheFirstReadingBeforeItsSheetsDate
// holds. None is the fallback.
func TestAPriceDatedByAnEarlierSheetKeepsItsRow(t *testing.T) {
	type prices struct{ input, output, cacheRead string }
	cases := []struct {
		provider, model, context string
		inputTokens              int64
		prices
		// ends is the day releases 0.4.6 and 0.4.9 end the row, empty for none.
		ends string
	}{
		{ProviderOpenAI, "gpt-5.6-sol", "to-272000", 272000, prices{"5.00", "30.00", "0.50"}, ""},
		{ProviderOpenAI, "gpt-5.6-sol", "over-272000", 272001, prices{"10.00", "45.00", "1.00"}, ""},
		{"cursor", "gemini-4-carbon", "all", 0, prices{"2", "10", "0.1"}, "2026-12-03"},
	}
	c := pinned(t)
	if c.Version() != "0.4.9" {
		t.Fatalf("this test holds what catalog 0.4.9 keeps of 0.4.4's dated rows, and the binary carries %s: state the new catalog's", c.Version())
	}
	releases := []struct {
		name string
		*Catalog
		ended bool
	}{
		{"release 0.4.4", embedded(t, "0.4.4"), false},
		{"release 0.4.5", embedded(t, "0.4.5"), false},
		{"release 0.4.6", embedded(t, "0.4.6"), true},
		{"release 0.4.9", c, true},
		{"release 0.4.9 reversed", reversedRelease(t, c.Version()), true},
	}
	for _, tc := range cases {
		for class, price := range map[focus.TokenClass]string{focus.InputUncached: tc.input, focus.Output: tc.output, focus.CacheRead: tc.cacheRead} {
			id := tc.provider + ":" + tc.model + ":global:standard:" + tc.context + ":" + string(class) + ":from-2026-12-01"
			for _, release := range releases[:4] {
				if i := rowIndex(release.sheets[tc.provider], id); i < 0 || release.sheets[tc.provider].Rows[i].EffectiveStart != "2026-12-01" {
					t.Errorf("%s holds %s at %d, not from 2026-12-01", release.name, id, i)
				}
			}
			s := c.sheets[tc.provider]
			if i := rowIndex(s, id); i >= 0 && !((tc.ends == "" && s.Rows[i].EffectiveEnd == nil) || (s.Rows[i].EffectiveEnd != nil && *s.Rows[i].EffectiveEnd == tc.ends)) {
				t.Errorf("release 0.4.9 ends %s on %v, want %q", id, s.Rows[i].EffectiveEnd, tc.ends)
			}
			for _, on := range []string{"2026-12-01", "2026-12-02", "2026-12-15"} {
				q := query(tc.provider, tc.model, class)
				q.ContextInputTokens, q.At = tc.inputTokens, day(t, on).Add(12*time.Hour)
				for _, release := range releases {
					got, err := release.Lookup(q)
					if err != nil {
						t.Fatal(err)
					}
					if release.ended && tc.ends != "" && on >= tc.ends {
						if got.Fallback || got.SkuPriceID == id {
							t.Errorf("%s %s %s %s on %s: %s at %s, fallback %t; want the row that follows %s from %s", release.name, tc.provider, tc.model, class, on, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, tc.ends)
						}
						continue
					}
					if got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
						t.Errorf("%s %s %s %s on %s: %s at %s, fallback %t; want %s at %s", release.name, tc.provider, tc.model, class, on, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, price)
					}
				}
			}
		}
	}
}

// inBothOrders is the default release in file order and with each sheet's rows
// reversed, which puts each row that follows another before it.
func inBothOrders(t *testing.T) map[string]*Catalog {
	t.Helper()
	return map[string]*Catalog{"file order": pinned(t), "reversed": reversedRelease(t, catalogdata.Version)}
}

// TestARouteThePageDatesPricesAtTheSuccessorFromTheDay holds Gemini 4 Argon on
// Google's sheet of the default release. Google's page states that from
// 2026-12-15 a request to the model is routed to Gemini 4 Carbon at Carbon's
// rates, so Argon's own rows end on 2026-12-15 and rows dated from that day
// follow them at Carbon's price. In USD per million tokens of input, output and
// cache read, standard is 4.00, 20.00 and 0.20, batch and flex 2.00, 10.00 and
// 0.10, and priority 7.20, 36.00 and 0.36, on both sides of the day. A request
// on 2026-12-14 prices at the row dated from 2026-12-01, and one on 2026-12-15
// and on 2027-01-15 at the row dated from 2026-12-15, at the price Carbon's own
// row states that day. None is the fallback, and none says a price ended. The
// release answers the same with each sheet's rows reversed.
func TestARouteThePageDatesPricesAtTheSuccessorFromTheDay(t *testing.T) {
	type prices struct{ input, output, cacheRead string }
	tiers := []struct {
		tier string
		prices
	}{
		{TierStandard, prices{"4.00", "20.00", "0.20"}},
		{"batch", prices{"2.00", "10.00", "0.10"}},
		{"flex", prices{"2.00", "10.00", "0.10"}},
		{"priority", prices{"7.20", "36.00", "0.36"}},
	}
	for order, c := range inBothOrders(t) {
		s := c.sheets[ProviderGoogle]
		for _, tc := range tiers {
			for class, price := range map[focus.TokenClass]string{focus.InputUncached: tc.input, focus.Output: tc.output, focus.CacheRead: tc.cacheRead} {
				base := "google:gemini-4-argon:global:" + tc.tier + ":all:" + string(class)
				own, successor := base+":from-2026-12-01", base+":from-2026-12-15"
				i, j := rowIndex(s, own), rowIndex(s, successor)
				if i < 0 || j < 0 {
					t.Fatalf("release %s in %s holds %s at %d and %s at %d", c.Version(), order, own, i, successor, j)
				}
				if end := s.Rows[i].EffectiveEnd; end == nil || *end != "2026-12-15" || s.Rows[j].EffectiveStart != "2026-12-15" || s.Rows[j].EffectiveEnd != nil {
					t.Errorf("release %s: %s ends %v, and %s starts %s and ends %v; want the route on 2026-12-15 with no end after it", c.Version(), own, end, successor, s.Rows[j].EffectiveStart, s.Rows[j].EffectiveEnd)
				}
				for _, on := range []struct {
					at time.Time
					id string
				}{
					{time.Date(2026, 12, 14, 23, 59, 59, 0, time.UTC), own},
					{time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), successor},
					{time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC), successor},
				} {
					q := query(ProviderGoogle, "gemini-4-argon", class)
					q.ServiceTier, q.At = tc.tier, on.at
					got, err := c.Lookup(q)
					if err != nil {
						t.Fatal(err)
					}
					if got.Fallback || got.EndedOn != "" || got.SkuPriceID != on.id || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
						t.Errorf("%s %s %s on %s: %s at %s, fallback %t, ended on %q; want %s at %s", order, tc.tier, class, on.at.Format(time.DateTime), got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.EndedOn, on.id, price)
					}
					if on.id != successor {
						continue
					}
					q.Model = "gemini-4-carbon"
					carbon, err := c.Lookup(q)
					if err != nil {
						t.Fatal(err)
					}
					if carbon.Fallback || carbon.ListUnitPrice.Cmp(got.ListUnitPrice) != 0 {
						t.Errorf("%s %s %s on %s: Argon routes at %s, and Carbon's own price is %s at %s, fallback %t", order, tc.tier, class, on.at.Format(time.DateTime), got.ListUnitPrice, carbon.SkuPriceID, carbon.ListUnitPrice, carbon.Fallback)
					}
				}
			}
		}
	}
}

// TestATierARouteDoesNotCarryTakesTheFallbackFromTheDay holds Gemini 4 Argon's
// Contributor tier on Google's sheet of the default release. Google's page
// routes the model to Gemini 4 Carbon from 2026-12-15 and states that
// Contributor tier eligibility does not transfer, and Carbon has no
// Contributor price, so the tier's rows end on 2026-12-15 with nothing after
// them. In USD per million tokens of input, output and cache read, a request
// on 2026-12-14 prices at the rows dated from 2026-12-02, 2.00, 10.00 and
// 0.10. On 2026-12-15 and on 2027-01-15 it prices at Google's fallback, 7.20,
// 36.00 and 0.72, marked as a fallback with its basis, and its note says the
// sheet's price for the model, tier and class ended on 2026-12-15. The release
// answers the same with each sheet's rows reversed.
func TestATierARouteDoesNotCarryTakesTheFallbackFromTheDay(t *testing.T) {
	const ended = "priced at the catalog fallback tier: the sheet's price for this model, tier and class ended on 2026-12-15"
	prices := []struct {
		class         focus.TokenClass
		own, fallback string
	}{
		{focus.InputUncached, "2.00", "7.20"},
		{focus.Output, "10.00", "36.00"},
		{focus.CacheRead, "0.10", "0.72"},
	}
	for order, c := range inBothOrders(t) {
		s := c.sheets[ProviderGoogle]
		for _, p := range prices {
			id := "google:gemini-4-argon:global:contributor:all:" + string(p.class) + ":from-2026-12-02"
			i := rowIndex(s, id)
			if i < 0 {
				t.Fatalf("release %s in %s holds no %s", c.Version(), order, id)
			}
			if end := s.Rows[i].EffectiveEnd; end == nil || *end != "2026-12-15" {
				t.Errorf("release %s: %s ends %v, want 2026-12-15", c.Version(), id, end)
			}
			for _, r := range s.Rows {
				if r.RowType == "unit_price" && r.ModelID == "gemini-4-argon" && r.ServiceTier == "contributor" && r.TokenClass == string(p.class) && (r.EffectiveEnd == nil || *r.EffectiveEnd > "2026-12-15") {
					t.Errorf("release %s prices Argon's Contributor %s after 2026-12-15 at %s", c.Version(), p.class, r.SkuPriceID)
				}
			}
			q := query(ProviderGoogle, "gemini-4-argon", p.class)
			q.ServiceTier, q.At = "contributor", time.Date(2026, 12, 14, 23, 59, 59, 0, time.UTC)
			got, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if got.Fallback || got.EndedOn != "" || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(p.own)) != 0 {
				t.Errorf("%s contributor %s on 2026-12-14: %s at %s, fallback %t, ended on %q; want %s at %s", order, p.class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.EndedOn, id, p.own)
			}
			for _, at := range []time.Time{time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)} {
				q.At = at
				got, err := c.Lookup(q)
				if err != nil {
					t.Fatal(err)
				}
				want := "google:fallback:" + string(p.class)
				if !got.Fallback || got.FallbackBasis == "" || got.SkuPriceID != want || got.ListUnitPrice.Cmp(decimal.MustParse(p.fallback)) != 0 || got.FallbackNote() != ended {
					t.Errorf("%s contributor %s on %s: %s at %s, fallback %t, basis %q, note %q; want %s at %s, noted %q", order, p.class, at.Format(time.DateTime), got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.FallbackBasis, got.FallbackNote(), want, p.fallback, ended)
				}
			}
		}
	}
}

// TestAChangedPriceHoldsFromTheFirstReadingBeforeItsSheetsDate holds Gemini 4
// Argon and Gemini 4 Carbon on Cursor's sheet of release 0.4.6, read on
// 2026-12-06, and of the default release, which keeps the rows. Cursor's page changed both prices and gave no day, so the
// catalog dates the change from the first daily reading that recorded the
// page, 2026-12-03: the earlier rows end that day, and rows dated from it
// follow them, three days before release 0.4.6's sheet. In USD per million
// tokens of input, cache read and output, a request on 2026-12-02 prices at
// the earlier rows, 2, 0.1 and 10, and one on 2026-12-03, 2026-12-06 and
// 2026-12-15 at the rows dated from 2026-12-03, 4, 0.2 and 20. Argon's
// earlier rows are undated, and Carbon's are dated from 2026-12-01. None is
// the fallback, and none says a price ended. The release answers the same with
// each sheet's rows reversed.
func TestAChangedPriceHoldsFromTheFirstReadingBeforeItsSheetsDate(t *testing.T) {
	models := []struct{ model, earlier string }{
		{"gemini-4-argon", ""},
		{"gemini-4-carbon", ":from-2026-12-01"},
	}
	prices := []struct {
		class         focus.TokenClass
		before, after string
	}{
		{focus.InputUncached, "2", "4"},
		{focus.CacheRead, "0.1", "0.2"},
		{focus.Output, "10", "20"},
	}
	releases := inBothOrders(t)
	releases["release 0.4.6"] = embedded(t, "0.4.6")
	for order, c := range releases {
		s := c.sheets["cursor"]
		for _, m := range models {
			for _, p := range prices {
				base := "cursor:" + m.model + ":global:standard:all:" + string(p.class)
				earlier, follower := base+m.earlier, base+":from-2026-12-03"
				i, j := rowIndex(s, earlier), rowIndex(s, follower)
				if i < 0 || j < 0 {
					t.Fatalf("release %s in %s holds %s at %d and %s at %d", c.Version(), order, earlier, i, follower, j)
				}
				if end := s.Rows[i].EffectiveEnd; end == nil || *end != "2026-12-03" || s.Rows[j].EffectiveStart != "2026-12-03" {
					t.Errorf("release %s: %s ends %v and %s starts %s; want both on 2026-12-03", c.Version(), earlier, end, follower, s.Rows[j].EffectiveStart)
				}
				for _, on := range []struct {
					at        time.Time
					id, price string
				}{
					{time.Date(2026, 12, 2, 23, 59, 59, 0, time.UTC), earlier, p.before},
					{time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), follower, p.after},
					{time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC), follower, p.after},
					{time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC), follower, p.after},
				} {
					q := query("cursor", m.model, p.class)
					q.At = on.at
					got, err := c.Lookup(q)
					if err != nil {
						t.Fatal(err)
					}
					if got.Fallback || got.EndedOn != "" || got.SkuPriceID != on.id || got.ListUnitPrice.Cmp(decimal.MustParse(on.price)) != 0 {
						t.Errorf("%s %s %s on %s: %s at %s, fallback %t, ended on %q; want %s at %s", order, m.model, p.class, on.at.Format(time.DateTime), got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.EndedOn, on.id, on.price)
					}
				}
			}
		}
	}
}

// TestAPriceThatReturnsAfterAGapLeavesTheGapToTheFallback holds Gemini 4 Argon
// on GitHub Copilot's sheet of the default release. Its promotional price
// ended on 2026-12-01, and the page states a price again from the first daily
// reading that recorded it, 2026-12-03, with no price for the two days
// between. In USD per million tokens of input, cache read and output, a
// request on 2026-11-30 prices at the promotion's rows, 2.00, 0.10 and 10.00.
// On 2026-12-01 and 2026-12-02 it prices at GitHub Copilot's fallback, 20.00,
// 2.00 and 75.00, and its note says the sheet's price ended on 2026-12-01. On
// 2026-12-03 and 2026-12-06 it prices at the rows dated from 2026-12-03, 4.00,
// 0.20 and 20.00. A row that follows an ended price holds from its own start,
// even when it starts by the sheet's date, so the release answers the same
// with each sheet's rows reversed.
func TestAPriceThatReturnsAfterAGapLeavesTheGapToTheFallback(t *testing.T) {
	const ended = "priced at the catalog fallback tier: the sheet's price for this model, tier and class ended on 2026-12-01"
	prices := []struct {
		class                    focus.TokenClass
		promotion, fallback, now string
	}{
		{focus.InputUncached, "2.00", "20.00", "4.00"},
		{focus.CacheRead, "0.10", "2.00", "0.20"},
		{focus.Output, "10.00", "75.00", "20.00"},
	}
	for order, c := range inBothOrders(t) {
		s := c.sheets["github-copilot"]
		for _, p := range prices {
			promotion := "github-copilot:gemini-4-argon:global:standard:all:" + string(p.class)
			again := promotion + ":from-2026-12-03"
			i, j := rowIndex(s, promotion), rowIndex(s, again)
			if i < 0 || j < 0 {
				t.Fatalf("release %s in %s holds %s at %d and %s at %d", c.Version(), order, promotion, i, again, j)
			}
			if end := s.Rows[i].EffectiveEnd; end == nil || *end != "2026-12-01" || s.Rows[j].EffectiveStart != "2026-12-03" || s.Rows[j].EffectiveStart > s.SheetDate {
				t.Errorf("release %s: %s ends %v and %s starts %s, sheet dated %s; want an end on 2026-12-01 and a start on 2026-12-03, by the sheet's date", c.Version(), promotion, end, again, s.Rows[j].EffectiveStart, s.SheetDate)
			}
			for _, on := range []struct {
				at        time.Time
				id, price string
				note      string
			}{
				{time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC), promotion, p.promotion, ""},
				{time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), "github-copilot:fallback:" + string(p.class), p.fallback, ended},
				{time.Date(2026, 12, 2, 23, 59, 59, 0, time.UTC), "github-copilot:fallback:" + string(p.class), p.fallback, ended},
				{time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), again, p.now, ""},
				{time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC), again, p.now, ""},
			} {
				q := query("github-copilot", "gemini-4-argon", p.class)
				q.At = on.at
				got, err := c.Lookup(q)
				if err != nil {
					t.Fatal(err)
				}
				note := ""
				if got.Fallback {
					note = got.FallbackNote()
				}
				if got.Fallback != (on.note != "") || note != on.note || got.SkuPriceID != on.id || got.ListUnitPrice.Cmp(decimal.MustParse(on.price)) != 0 {
					t.Errorf("%s %s on %s: %s at %s, fallback %t, note %q; want %s at %s, noted %q", order, p.class, on.at.Format(time.DateTime), got.SkuPriceID, got.ListUnitPrice, got.Fallback, note, on.id, on.price, on.note)
				}
			}
		}
	}
}

// TestTheModelsOfCatalog048PriceAtTheirOwnRows holds the models release 0.4.8
// adds to their own standard rows on each sheet that prices them, in USD per
// million tokens of input, output and cache read. None is the fallback.
// Release 0.4.6 named none of them. It priced each as the nearest earlier
// version its sheet names, and the models with no such version at the sheet's
// highest price.
func TestTheModelsOfCatalog048PriceAtTheirOwnRows(t *testing.T) {
	type prices struct{ input, output, cacheRead string }
	const under, over = "to-272000", "over-272000"
	cases := []struct {
		provider, model, context string
		inputTokens              int64
		prices
		standIn string
	}{
		{ProviderAnthropic, "claude-opus-5-6", "all", 0, prices{"4", "20", "0.20"}, "claude-opus-5-5"},
		{ProviderAnthropic, "claude-sonnet-5-6", "all", 0, prices{"2", "10", "0.10"}, "claude-sonnet-5-5"},
		{ProviderOpenAI, "gpt-6.3-astra", under, 272000, prices{"8.00", "40.00", "0.40"}, "gpt-6.2-astra"},
		{ProviderOpenAI, "gpt-6.3-astra", over, 272001, prices{"16.00", "60.00", "0.80"}, "gpt-6.2-astra"},
		{ProviderOpenAI, "gpt-6.3-astra-law", under, 272000, prices{"8.00", "40.00", "0.40"}, "gpt-6.2-astra-law"},
		{ProviderOpenAI, "gpt-6.3-astra-healthcare", under, 272000, prices{"8.00", "40.00", "0.40"}, "gpt-6.2-astra-healthcare"},
		{ProviderOpenAI, "gpt-6.2-cyber", under, 272000, prices{"40.00", "200.00", "2.00"}, "gpt-6-cyber"},
		{ProviderOpenAI, "gpt-6.2-cyber", over, 272001, prices{"80.00", "300.00", "4.00"}, "gpt-6-cyber"},
		{ProviderOpenAI, "gpt-6.1-terra-healthcare", under, 272000, prices{"1.00", "5.00", "0.05"}, ""},
		{ProviderOpenAI, "gpt-6-luna-healthcare", under, 272000, prices{"0.10", "0.50", "0.01"}, ""},
		{ProviderGoogle, "gemini-helium", "all", 0, prices{"1.50", "7.50", "0.075"}, ""},
		{"github-copilot", "gpt-6.3-astra", under, 272000, prices{"8.00", "40.00", "0.40"}, "gpt-6.2-astra"},
		{"github-copilot", "gpt-6.3-astra", over, 272001, prices{"16.00", "60.00", "0.80"}, "gpt-6.2-astra"},
		{"github-copilot", "gemini-helium", "all", 0, prices{"1.50", "7.50", "0.075"}, ""},
		{"github-copilot", "kimi-k3.1-pro", "all", 0, prices{"2.00", "10.00", "0.20"}, ""},
		{"cursor", "claude-opus-5.6", "all", 0, prices{"4", "20", "0.2"}, "claude-opus-5.5"},
		{"cursor", "claude-sonnet-5.6", "all", 0, prices{"2", "10", "0.1"}, "claude-sonnet-5.5"},
		{"cursor", "gpt-6.3-astra", "all", 0, prices{"8", "40", "0.4"}, "gpt-6.2-astra"},
		{"cursor", "gemini-helium", "all", 0, prices{"1.5", "7.5", "0.075"}, ""},
		{"cursor", "amazon-ergo", "all", 0, prices{"1.1", "3.3", "0.033"}, ""},
	}
	c, before := pinned(t), embedded(t, "0.4.6")
	for _, tc := range cases {
		for class, price := range map[focus.TokenClass]string{focus.InputUncached: tc.input, focus.Output: tc.output, focus.CacheRead: tc.cacheRead} {
			q := query(tc.provider, tc.model, class)
			q.ContextInputTokens, q.At = tc.inputTokens, time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
			got, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			id := tc.provider + ":" + tc.model + ":global:standard:" + tc.context + ":" + string(class)
			if got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
				t.Errorf("%s %s %s: %s at %s, fallback %t; want %s at %s", tc.provider, tc.model, class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, price)
			}
			old, err := before.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if !old.Fallback || old.StandIn != tc.standIn || (tc.standIn == "") != (old.SkuPriceID == tc.provider+":fallback:"+string(class)) {
				t.Errorf("release 0.4.6 %s %s %s: %s, fallback %t, priced as %q; want a fallback price of %q", tc.provider, tc.model, class, old.SkuPriceID, old.Fallback, old.StandIn, tc.standIn)
			}
		}
	}
}

// TestTheRowsOfCatalog049PriceAtTheirOwnRows holds what release 0.4.9 adds, in
// USD per million tokens of input, output and cache read. Release 0.4.8 named
// none of the three models on these sheets. It priced each Claude model on
// GitHub Copilot as the version before it, at the same figures and marked as a
// fallback. Cursor's page prints Muse Ember 1.1 as free, so its price is zero
// and not a fallback, where release 0.4.8 took the sheet's highest price.
func TestTheRowsOfCatalog049PriceAtTheirOwnRows(t *testing.T) {
	cases := []struct {
		provider, model, input, output, cacheRead, standIn string
	}{
		{"github-copilot", "claude-opus-5.6", "4.00", "20.00", "0.20", "claude-opus-5.5"},
		{"github-copilot", "claude-sonnet-5.6", "2.00", "10.00", "0.10", "claude-sonnet-5.5"},
		{"cursor", "muse-ember-1.1", "0", "0", "0", ""},
	}
	c, before := pinned(t), embedded(t, "0.4.8")
	for _, tc := range cases {
		for class, price := range map[focus.TokenClass]string{focus.InputUncached: tc.input, focus.Output: tc.output, focus.CacheRead: tc.cacheRead} {
			q := query(tc.provider, tc.model, class)
			q.At = day(t, "2026-12-23").Add(12 * time.Hour)
			got, err := c.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			id := tc.provider + ":" + tc.model + ":global:standard:all:" + string(class)
			if got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(price)) != 0 {
				t.Errorf("%s %s %s: %s at %s, fallback %t; want %s at %s", tc.provider, tc.model, class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, price)
			}
			old, err := before.Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if !old.Fallback || old.StandIn != tc.standIn {
				t.Errorf("release 0.4.8 %s %s %s: %s, fallback %t, priced as %q; want a fallback price of %q", tc.provider, tc.model, class, old.SkuPriceID, old.Fallback, old.StandIn, tc.standIn)
			}
			if tc.standIn != "" && old.ListUnitPrice.Cmp(got.ListUnitPrice) != 0 {
				t.Errorf("%s %s %s: %s in release 0.4.8 and %s in release 0.4.9, want the same", tc.provider, tc.model, class, old.ListUnitPrice, got.ListUnitPrice)
			}
		}
	}
}

// TestARowAddedByASheetPrices holds rows release 0.4.6 adds and the default
// release keeps, at the sheet's price on 2026-12-06, in USD per million tokens. GPT-6 Sol on
// Cursor is 2 input, 0.2 cache read, 2.5 cache write and 10 output. GPT-6
// Cyber on OpenAI above 272,000 input tokens is 50.00 for a 30-minute cache
// write and 100.00 for a 12-hour one. None is the fallback. Release 0.4.5
// named none of these rows, and priced each at its sheet's fallback.
func TestARowAddedByASheetPrices(t *testing.T) {
	cases := []struct {
		provider, model, context string
		inputTokens              int64
		class                    focus.TokenClass
		price                    string
	}{
		{"cursor", "gpt-6-sol", "all", 0, focus.InputUncached, "2"},
		{"cursor", "gpt-6-sol", "all", 0, focus.CacheRead, "0.2"},
		{"cursor", "gpt-6-sol", "all", 0, "cache_write_unspecified", "2.5"},
		{"cursor", "gpt-6-sol", "all", 0, focus.Output, "10"},
		{ProviderOpenAI, "gpt-6-cyber", "over-272000", 272001, focus.CacheWrite30m, "50.00"},
		{ProviderOpenAI, "gpt-6-cyber", "over-272000", 272001, focus.CacheWrite12h, "100.00"},
	}
	c, before := pinned(t), embedded(t, "0.4.5")
	for _, tc := range cases {
		q := query(tc.provider, tc.model, tc.class)
		q.ContextInputTokens, q.At = tc.inputTokens, time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
		got, err := c.Lookup(q)
		if err != nil {
			t.Fatal(err)
		}
		id := tc.provider + ":" + tc.model + ":global:standard:" + tc.context + ":" + string(tc.class)
		if got.Fallback || got.SkuPriceID != id || got.ListUnitPrice.Cmp(decimal.MustParse(tc.price)) != 0 {
			t.Errorf("%s %s %s: %s at %s, fallback %t; want %s at %s", tc.provider, tc.model, tc.class, got.SkuPriceID, got.ListUnitPrice, got.Fallback, id, tc.price)
		}
		old, err := before.Lookup(q)
		if err != nil {
			t.Fatal(err)
		}
		if !old.Fallback || old.SkuPriceID != tc.provider+":fallback:"+string(tc.class) {
			t.Errorf("release 0.4.5 %s %s %s: %s at %s, fallback %t; want the fallback", tc.provider, tc.model, tc.class, old.SkuPriceID, old.ListUnitPrice, old.Fallback)
		}
	}
}
