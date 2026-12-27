package catalog

import (
	"testing"

	"github.com/Costroid/costroid/internal/focus"
)

// TestEveryPriceIDNamesItsOwnRow reads the id of every unit price of the
// embedded release, with the day a changed price holds from and without one.
func TestEveryPriceIDNamesItsOwnRow(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	dated := 0
	for provider, s := range c.sheets {
		for _, r := range s.Rows {
			id, read := ReadPriceID(r.SkuPriceID)
			if r.RowType != "unit_price" {
				if read {
					t.Errorf("%s is read as a unit price", r.SkuPriceID)
				}
				continue
			}
			if !read || id.Provider != provider || id.Model != r.ModelID || id.Region != r.RegionID || id.Tier != r.ServiceTier || id.Class != r.TokenClass || id.String() != r.SkuPriceID {
				t.Errorf("%s reads %+v", r.SkuPriceID, id)
			}
			if id.From != "" {
				dated++
				if id.From != ":from-"+r.EffectiveStart {
					t.Errorf("%s starts on %s", r.SkuPriceID, r.EffectiveStart)
				}
			}
		}
	}
	if dated == 0 {
		t.Error("no price of the release states its day, so none was read")
	}
	for _, id := range []string{"", "openai:fallback:output", "a:b:c:d:e", "a:b:c:d:e:f:g", "a:b:c:d:e:f:from-2026-12-1", "a:b:c:d:e:f:from-2026-12-01:h"} {
		if got, read := ReadPriceID(id); read {
			t.Errorf("%q reads %+v", id, got)
		}
	}
}

// TestACachePriceIsComposedFromAPriceThatChanged reads a cache write at 1.25
// times an input price that took over on a day: 6 times 1.25 is 7.5. The id
// names the write's class and keeps the day.
func TestACachePriceIsComposedFromAPriceThatChanged(t *testing.T) {
	const day = "2026-12-05"
	s := &sheet{Provider: "anthropic", SheetDate: "2026-12-01", Rows: []row{
		{RowType: "unit_price", SkuPriceID: "anthropic:m:global:fast:all:input_uncached:from-" + day, ModelID: "m", TokenClass: string(focus.InputUncached), ServiceTier: TierFast, RegionID: RegionGlobal, ListUnitPrice: "6", EffectiveStart: day},
		{RowType: "multiplier", SkuPriceID: "write", ModifierKind: "prompt_cache", Multiplier: "1.25", AppliesToTokenClasses: []string{string(focus.CacheWrite5m)}, EffectiveStart: "2026-12-01"},
	}}
	c := &Catalog{sheets: map[string]*sheet{"anthropic": s}}
	got, err := c.Lookup(Query{Provider: "anthropic", Model: "m", Class: focus.CacheWrite5m, ServiceTier: TierFast, At: mustDay(t, "2026-12-10")})
	if err != nil {
		t.Fatal(err)
	}
	if got.ListUnitPrice.String() != "7.5" || got.SkuPriceID != "anthropic:m:global:fast:all:cache_write_5m:from-"+day {
		t.Errorf("%s at %s, want 7.5", got.SkuPriceID, got.ListUnitPrice)
	}
}
