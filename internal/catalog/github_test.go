package catalog

import (
	"testing"

	"github.com/Costroid/costroid/internal/focus"
)

// TestGitHubsSheetPricesACacheWriteOfAnyLifetime reads the one price GitHub
// states for a write, USD 5 for a million tokens of Claude Opus 5.6, for every
// lifetime. Anthropic's sheet keeps its own price for each, and a model GitHub
// states no price of a write for has none.
func TestGitHubsSheetPricesACacheWriteOfAnyLifetime(t *testing.T) {
	c := pinned(t)
	for _, class := range []focus.TokenClass{focus.CacheWrite5m, focus.CacheWrite1h, focus.CacheWrite30m} {
		price, err := c.Lookup(query(ProviderGitHubCopilot, "claude-opus-5.6", class))
		if err != nil {
			t.Fatal(err)
		}
		if price.Fallback || price.ListUnitPrice.String() != "5" || price.SkuPriceID != "github-copilot:claude-opus-5.6:global:standard:all:cache_write_unspecified" {
			t.Errorf("%s is priced at %s by %s, fallback %v", class, price.ListUnitPrice, price.SkuPriceID, price.Fallback)
		}
		if !PricesClass("cache_write_unspecified", class) {
			t.Errorf("the one price of a write is not read as %s's", class)
		}
	}
	if PricesClass("cache_write_unspecified", focus.Output) || PricesClass("cache_write_5m", focus.CacheWrite1h) {
		t.Error("a price is read as another class's")
	}
	own, err := c.Lookup(query(ProviderAnthropic, "claude-opus-5-6", focus.CacheWrite1h))
	if err != nil || own.Fallback || own.SkuPriceID != "anthropic:claude-opus-5-6:global:standard:all:cache_write_1h" {
		t.Errorf("Anthropic's own write is priced by %s: %v", own.SkuPriceID, err)
	}
	for _, test := range []struct {
		provider, model string
		want            bool
	}{
		{ProviderGitHubCopilot, "claude-opus-5.6", true},
		{ProviderGitHubCopilot, "gemini-3.8-flash", false},
		{ProviderGitHubCopilot, "mai-code-1.1-flash", false},
		{ProviderGitHubCopilot, "a-model-the-sheet-lacks", true},
		{ProviderAnthropic, "claude-opus-5-6", true},
		{"a-provider-with-no-sheet", "any", true},
	} {
		if got := c.PricesWrites(test.provider, test.model); got != test.want {
			t.Errorf("a write of %s on %s: %v", test.model, test.provider, got)
		}
	}
}

// TestAModelGitHubsSheetLacksIsPricedAtTheVersionBefore reads a Claude model
// newer than GitHub's sheet at the nearest earlier version of its line.
func TestAModelGitHubsSheetLacksIsPricedAtTheVersionBefore(t *testing.T) {
	price, err := pinned(t).Lookup(query(ProviderGitHubCopilot, "claude-opus-5.7", focus.CacheWrite5m))
	if err != nil || !price.Fallback || price.StandIn != "claude-opus-5.6" || price.ListUnitPrice.String() != "5" {
		t.Errorf("priced at %s as %q, fallback %v: %v", price.ListUnitPrice, price.StandIn, price.Fallback, err)
	}
}

// TestAnyNameTakesAModelOfGitHubsSheet holds that prices.models can price a
// Claude name on GitHub's sheet, which prices models of many publishers, and
// still not on another publisher's.
func TestAnyNameTakesAModelOfGitHubsSheet(t *testing.T) {
	c := pinned(t)
	names, problems := c.Names([]Entry{{Name: "claude-opus-5.7", PriceAs: "github-copilot/claude-opus-5.6"}})
	if target, stated := names.PriceAs("claude-opus-5.7"); len(problems) != 0 || !stated || target.String() != "github-copilot/claude-opus-5.6" {
		t.Errorf("priced as %v, with %v", target, problems)
	}
	if _, problems = c.Names([]Entry{{Name: "claude-opus-5.7", PriceAs: "openai/gpt-5.6-sol"}}); len(problems) != 1 {
		t.Errorf("a Claude name on OpenAI's sheet: %v", problems)
	}
}
