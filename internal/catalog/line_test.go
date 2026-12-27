package catalog

import (
	"errors"
	"slices"
	"testing"
	"time"

	catalogdata "github.com/Costroid/costroid/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

func TestALineIsReadFromAModelsName(t *testing.T) {
	for model, want := range map[string]struct {
		same, other string
	}{
		"claude-opus-5-6":            {"claude-opus-5-5", "claude-sonnet-5-5"},
		"claude-opus-5.6":            {"claude-opus-4.8", "claude-haiku-4.5"},
		"claude-haiku-5-5":           {"claude-haiku-4-5-20251001", "claude-3-5-haiku-20241022"},
		"claude-opus-4-20250514":     {"claude-opus-4", "claude-opus-4-1-20250805-fast"},
		"gpt-6.3-astra":              {"gpt-6-astra", "gpt-6.2-astra-law"},
		"gpt-6.3-astra-law":          {"gpt-6.2-astra-law", "gpt-6.2-astra"},
		"gpt-6.2-cyber":              {"gpt-5.5-cyber-preview", "gpt-6.2-sol"},
		"gpt-5.6":                    {"gpt-5.5", "gpt-5.5-pro"},
		"gemini-4-flash":             {"gemini-3-flash-preview", "gemini-3.5-flash-lite"},
		"gemini-3.2-pro-preview":     {"gemini-3.1-pro-preview", "gemini-3.1-pro-preview-customtools"},
		"gemini-4.1-carbon":          {"gemini-4-carbon", "gemini-4-neon"},
		"gpt-6.3-astra-2026-12-15":   {"gpt-6.3-astra", "gpt-6.3-astra-pro"},
		"claude-sonnet-5-6-20261215": {"claude-sonnet-5-5", "claude-fable-5-2"},
	} {
		line, _, ok := lineOf(model)
		if !ok {
			t.Errorf("%s: no line", model)
		}
		if same, _, ok := lineOf(want.same); !ok || same != line {
			t.Errorf("%s and %s: lines %q and %q, want one", model, want.same, line, same)
		}
		if other, _, ok := lineOf(want.other); ok && other == line {
			t.Errorf("%s and %s share the line %q", model, want.other, line)
		}
	}
	for _, model := range []string{"gemini-helium", "chat-latest", "gpt-4o", "o4-mini", "kimi-k3.1-pro", "grok-4.7", "corp-claude-opus-5-5", "unknown", ""} {
		if line, _, ok := lineOf(model); ok {
			t.Errorf("%q: line %q, want none", model, line)
		}
	}
}

// Codex answers approval requests on codex-auto-review, which OpenAI's sheet
// does not name, when it is signed in with ChatGPT. The price is then that of
// the model the same work takes on a key, and never the sheet's highest.
func TestCodexsReviewerIsPricedAsTheModelItTakesOnAKey(t *testing.T) {
	prices, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for class, want := range map[focus.TokenClass]string{focus.InputUncached: "0.2", focus.CacheRead: "0.02", focus.Output: "1.2"} {
		query := Query{Provider: "openai", Model: "codex-auto-review", Class: class, ServiceTier: "standard", Region: RegionGlobal, ContextInputTokens: 6000, At: time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)}
		price, err := prices.Lookup(query)
		if err != nil {
			t.Fatal(err)
		}
		if !price.Fallback || price.StandIn != "gpt-5.6-luna" || price.ListUnitPrice.Cmp(decimal.MustParse(want)) != 0 {
			t.Errorf("%s: %s as %q, want %s as gpt-5.6-luna", class, price.ListUnitPrice, price.StandIn, want)
		}
		query.Bound = true
		if bound, err := prices.Lookup(query); err != nil || bound.StandIn != "" {
			t.Errorf("%s: a bound on spend took the price of %q, %v", class, bound.StandIn, err)
		}
	}
}

// lineCatalog prices three versions of one line, a variant of it, and a dear
// model that sets the fallback.
func lineCatalog(t *testing.T) *Catalog {
	t.Helper()
	unit := func(model, tier, price, start string, end *string) row {
		return row{RowType: "unit_price", SkuPriceID: "openai:" + model + ":global:" + tier + ":all:output", ModelID: model, TokenClass: "output",
			ServiceTier: tier, RegionID: RegionGlobal, ListUnitPrice: price, PricingUnit: "1000000 Tokens", EffectiveStart: start, EffectiveEnd: end}
	}
	const seen = "2026-12-01"
	ended := "2026-12-20"
	s := &sheet{Provider: "openai", ServiceProviderName: "OpenAI", SheetDate: seen, Rows: []row{
		unit("gpt-6.2-astra", TierStandard, "40", seen, nil),
		unit("gpt-6.2-astra", TierFast, "80", seen, nil),
		unit("gpt-6-astra", TierStandard, "50", seen, nil),
		unit("gpt-6.4-astra", TierStandard, "70", seen, nil),
		unit("gpt-6.2-astra-law", TierStandard, "44", seen, nil),
		unit("gpt-6.1-sol", TierStandard, "10", seen, &ended),
		unit("gpt-6-sol", TierStandard, "12", seen, nil),
		unit("gpt-5.5-pro", TierStandard, "600", seen, nil),
		unit("gpt-6-nano", TierStandard, "0", seen, nil),
		{RowType: "fallback", SkuPriceID: "openai:fallback:output", TokenClass: "output", ListUnitPrice: "600", PricingUnit: "1000000 Tokens", EffectiveStart: seen, FallbackBasis: "highest"},
	}}
	return &Catalog{version: "0.0.0", sheets: map[string]*sheet{"openai": s}}
}

func TestAnEarlierVersionsPriceStandsInForAModelTheSheetDoesNotName(t *testing.T) {
	const sheets = "openai:fallback:output"
	for _, tc := range []struct {
		name, model, tier string
		at                string
		bound             bool
		id, price         string
		standIn           string
	}{
		{name: "the newest earlier version, not a later one", model: "gpt-6.3-astra", id: "openai:gpt-6.2-astra:global:standard:all:output", price: "40", standIn: "gpt-6.2-astra"},
		{name: "a variant takes its own line's price", model: "gpt-6.3-astra-law", id: "openai:gpt-6.2-astra-law:global:standard:all:output", price: "44", standIn: "gpt-6.2-astra-law"},
		{name: "a variant the sheet names no version of", model: "gpt-6.3-astra-cyber", id: sheets, price: "600"},
		{name: "a tier the earlier version has", model: "gpt-6.3-astra", tier: TierFast, id: "openai:gpt-6.2-astra:global:fast:all:output", price: "80", standIn: "gpt-6.2-astra"},
		{name: "a tier the earlier version lacks", model: "gpt-6.3-astra", tier: "batch", id: sheets, price: "600"},
		{name: "a snapshot of a version the sheet names", model: "gpt-6.4-astra-2026-12-10", id: "openai:gpt-6.4-astra:global:standard:all:output", price: "70", standIn: "gpt-6.4-astra"},
		{name: "older than every version the sheet names", model: "gpt-5.9-astra", id: sheets, price: "600"},
		{name: "the earlier version's price holds that day", model: "gpt-6.2-sol", at: "2026-12-19", id: "openai:gpt-6.1-sol:global:standard:all:output", price: "10", standIn: "gpt-6.1-sol"},
		{name: "the earlier version's price has ended", model: "gpt-6.2-sol", at: "2026-12-20", id: sheets, price: "600"},
		{name: "a free earlier version", model: "gpt-6.1-nano", id: sheets, price: "600"},
		{name: "a name that shows no version", model: "gemini-helium", id: sheets, price: "600"},
		{name: "a bound is never an earlier version's price", model: "gpt-6.3-astra", bound: true, id: sheets, price: "600"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := Query{Provider: "openai", Model: tc.model, Class: focus.Output, ServiceTier: TierStandard, Region: RegionGlobal, Bound: tc.bound, At: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)}
			if tc.tier != "" {
				q.ServiceTier = tc.tier
			}
			if tc.at != "" {
				q.At = mustDay(t, tc.at)
			}
			got, err := lineCatalog(t).Lookup(q)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Fallback || got.SkuPriceID != tc.id || got.ListUnitPrice.Cmp(decimal.MustParse(tc.price)) != 0 || got.StandIn != tc.standIn || got.EndedOn != "" {
				t.Errorf("%s at %s, fallback %t, stand-in %q, ended %q; want %s at %s, stand-in %q", got.SkuPriceID, got.ListUnitPrice, got.Fallback, got.StandIn, got.EndedOn, tc.id, tc.price, tc.standIn)
			}
		})
	}
	named, err := lineCatalog(t).Lookup(Query{Provider: "openai", Model: "gpt-6-astra", Class: focus.Output, ServiceTier: TierStandard, At: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)})
	if err != nil || named.Fallback || named.ListUnitPrice.String() != "50" {
		t.Errorf("a model the sheet names: %+v, %v", named, err)
	}
	free, err := lineCatalog(t).Lookup(Query{Provider: "openai", Model: "gpt-6-nano", Class: focus.Output, ServiceTier: TierStandard, At: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)})
	if err != nil || free.Fallback || free.ListUnitPrice.Sign() != 0 {
		t.Errorf("a model the sheet names as free: %+v, %v", free, err)
	}
	_, err = lineCatalog(t).Lookup(Query{Provider: "openai", Model: "gpt-6.3-astra", Class: focus.CacheRead, ServiceTier: TierStandard, At: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)})
	if !errors.Is(err, ErrNoPrice) {
		t.Errorf("a class no row prices: %v, want ErrNoPrice", err)
	}
}

func mustDay(t *testing.T, day string) time.Time {
	t.Helper()
	at, err := time.Parse(dayLayout, day)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// TestAnEarlierVersionsPriceIsNearerOverTheReleases prices each model a release
// added from the release before it, by the earlier version's price and by the
// sheet's highest, and compares both with the price the release then stated.
// The stand-in was between half and four times that price. The highest was up to
// 300 times it, and was nearer once, for the input of gpt-6-cyber, whose price
// the provider raised by three fifths.
func TestAnEarlierVersionsPriceIsNearerOverTheReleases(t *testing.T) {
	entries, err := catalogdata.Sheets.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	classes := []focus.TokenClass{focus.InputUncached, focus.CacheRead, focus.Output}
	var before *Catalog
	models := 0
	var farther []string
	for _, entry := range entries {
		after, err := Release(entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		if before == nil {
			before = after
			continue
		}
		for provider, s := range after.sheets {
			earlier := before.sheets[provider]
			if earlier == nil {
				continue
			}
			at := mustDay(t, s.SheetDate)
			seen := map[string]bool{}
			for _, r := range s.Rows {
				if r.RowType != "unit_price" || seen[r.ModelID] || earlier.names(r.ModelID) || earlier.standIn(r.ModelID) == "" {
					continue
				}
				seen[r.ModelID] = true
				stood := false
				for _, class := range classes {
					q := Query{Provider: provider, Model: r.ModelID, Class: class, ServiceTier: TierStandard, Region: RegionGlobal, At: at}
					stated, err := after.Lookup(q)
					if err != nil || stated.Fallback {
						t.Fatalf("%s %s %s in %s: %+v, %v", provider, r.ModelID, class, entry.Name(), stated, err)
					}
					guess, err := before.Lookup(q)
					if err != nil {
						t.Fatal(err)
					}
					if guess.StandIn == "" {
						continue
					}
					stood = true
					q.Bound = true
					highest, err := before.Lookup(q)
					if err != nil {
						t.Fatal(err)
					}
					price, near, far := stated.ListUnitPrice, guess.ListUnitPrice, highest.ListUnitPrice
					t.Logf("%s %s %s %s as %s: %s times the price, the highest %s", entry.Name(), provider, r.ModelID, class, guess.StandIn, near.Quo(price, 2), far.Quo(price, 2))
					if near.Mul(decimal.FromInt(2)).Cmp(price) < 0 || near.Cmp(price.Mul(decimal.FromInt(4))) > 0 {
						t.Errorf("%s %s %s: %s's price is %s, and the one stated %s", entry.Name(), r.ModelID, class, guess.StandIn, near, price)
					}
					if fartherOff(near, far, price) {
						farther = append(farther, provider+" "+r.ModelID+" "+string(class))
					}
				}
				if stood {
					models++
				}
			}
		}
		before = after
	}
	if models < 25 {
		t.Errorf("an earlier version's price stood in for %d models, want the 25 models that releases 0.2.0 to 0.4.9 add, one for each sheet that names one", models)
	}
	slices.Sort(farther)
	if want := []string{"openai gpt-6-cyber input_uncached"}; !slices.Equal(farther, want) {
		t.Errorf("the highest price was nearer for %q, want %q", farther, want)
	}
}

// fartherOff says whether a is off the price by a larger factor than b is, up
// or down.
func fartherOff(a, b, price decimal.Decimal) bool {
	order := func(x, y decimal.Decimal) (low, high decimal.Decimal) {
		if x.Cmp(y) > 0 {
			return y, x
		}
		return x, y
	}
	lowA, highA := order(a, price)
	lowB, highB := order(b, price)
	return highA.Mul(lowB).Cmp(highB.Mul(lowA)) > 0
}
