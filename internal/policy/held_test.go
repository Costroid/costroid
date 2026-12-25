package policy

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	"github.com/Costroid/costroid/internal/catalog"
)

// heldCatalog parses the embedded catalog once for the test binary.
var heldCatalog = sync.OnceValues(catalog.Load)

// TestHoldingKeepsEveryOtherLineAsItWas holds a file of an agent row priced
// as another model than the statement says, an estimate's row, a blank line,
// a line that is no JSON and a row with a carriage return. Only the agent row
// changes: every other line is the bytes it was, at its line number, so a
// reader still names the line at fault. The row priced again carries the
// statement's model in its SkuId and its price, and the name it reported.
func TestHoldingKeepsEveryOtherLineAsItWas(t *testing.T) {
	agent := `{"BillingCurrency":"USD","ChargePeriodStart":"2026-11-01T00:00:00Z","ConsumedQuantity":"1000000","ChargeDescription":"corp-haiku output tokens; priced at the catalog fallback tier: the sheet does not name this model, tier and class","SkuId":"anthropic/corp-haiku/output","SkuPriceId":"anthropic:fallback:output","PricingQuantity":"1","PricingUnit":"1000000 Tokens","ListUnitPrice":"80","ListCost":"80","Tags":{"costroid/agent":"claude-code","costroid/model":"corp-haiku","costroid/cost_basis":"measured"}}`
	estimate := `{"BillingCurrency":"USD","SkuId":"aws/x/y","Tags":{"costroid/cost_source":"infracost"}}`
	file := strings.Join([]string{agent, "", estimate, "not json", agent + "\r", ""}, "\n")
	prices, err := heldCatalog()
	if err != nil {
		t.Fatal(err)
	}
	names, problems := prices.Names([]catalog.Entry{{Name: "corp-haiku", PriceAs: "anthropic/claude-haiku-5-5"}})
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	held, found, err := HoldRows([]byte(file), names, heldCatalog)
	if err != nil {
		t.Fatal(err)
	}
	before, after := strings.Split(file, "\n"), strings.Split(string(held), "\n")
	if len(after) != len(before) {
		t.Fatalf("%d lines, want %d", len(after), len(before))
	}
	for _, index := range []int{1, 2, 3, 5} {
		if after[index] != before[index] {
			t.Errorf("line %d reads %q, want %q", index+1, after[index], before[index])
		}
	}
	for _, index := range []int{0, 4} {
		line := after[index]
		for _, want := range []string{`"SkuId":"anthropic/claude-haiku-5-5/output"`, `"costroid/model":"corp-haiku"`, `"ListCost":"2.5"`, "priced as claude-haiku-5-5 by prices.models in costroid.yml"} {
			if !strings.Contains(line, want) {
				t.Errorf("line %d holds no %s: %s", index+1, want, line)
			}
		}
		if strings.Contains(line, "fallback") {
			t.Errorf("line %d still notes the fallback: %s", index+1, line)
		}
	}
	if !bytes.HasSuffix([]byte(after[4]), []byte("\r")) {
		t.Error("the carriage return was dropped")
	}
	if len(found.Repriced) != 1 || found.Repriced[0].RowSaid != "corp-haiku" || len(found.Mapped) != 1 || found.Mapped[0].ServiceProvider != "Anthropic" {
		t.Errorf("%+v", found)
	}
}

// TestHoldingPricesWebSearchesByTheSearch holds a request's row of searches to
// the statement's model. The searches keep the provider's own fee, 10 USD for
// 1,000, whatever the model, and the row stays one of searches.
func TestHoldingPricesWebSearchesByTheSearch(t *testing.T) {
	searched := `{"BillingCurrency":"USD","ChargePeriodStart":"2026-11-01T00:00:00Z","ConsumedQuantity":"3","ConsumedUnit":"Requests","ChargeDescription":"corp-haiku web searches","SkuId":"anthropic/corp-haiku/web_search","SkuMeter":"web_search","SkuPriceId":"anthropic:fee:web-search","PricingQuantity":"0.003","PricingUnit":"1000 Requests","ListUnitPrice":"10","ListCost":"0.03","Tags":{"costroid/agent":"claude-code","costroid/model":"corp-haiku","costroid/cost_basis":"measured"}}`
	prices, err := heldCatalog()
	if err != nil {
		t.Fatal(err)
	}
	names, problems := prices.Names([]catalog.Entry{{Name: "corp-haiku", PriceAs: "anthropic/claude-haiku-5-5"}})
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	held, _, err := HoldRows([]byte(searched+"\n"), names, heldCatalog)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"SkuId":"anthropic/claude-haiku-5-5/web_search"`, `"SkuPriceId":"anthropic:fee:web-search"`, `"ListCost":"0.03"`,
		`"PricingQuantity":"0.003"`, `"EffectiveCost":"0.03"`, `"ChargeDescription":"claude-haiku-5-5 web searches; priced as claude-haiku-5-5`,
	} {
		if !strings.Contains(string(held), want) {
			t.Errorf("the row holds no %s: %s", want, held)
		}
	}
}

// TestHoldingKeepsTheContextTierOfAGitHubServedWrite holds a cache write row
// GitHub served, in the lower context tier of GPT-5.6 Sol, to GPT-5.6 Luna. Its
// price names the one class GitHub prices writes under, and the row stays in
// the lower tier: USD 0.25 for a million tokens, not the 0.50 above it.
func TestHoldingKeepsTheContextTierOfAGitHubServedWrite(t *testing.T) {
	written := `{"BillingCurrency":"USD","ChargePeriodStart":"2026-12-23T00:00:00Z","ConsumedQuantity":"1000000","ConsumedUnit":"Tokens","ChargeDescription":"corp-luna cache_write_30m tokens","SkuId":"github-copilot/gpt-5.6-sol/cache_write_30m","SkuMeter":"cache_write_30m","SkuPriceId":"github-copilot:gpt-5.6-sol:global:standard:to-272000:cache_write_unspecified","PricingQuantity":"1","PricingUnit":"1000000 Tokens","ListUnitPrice":"5","ListCost":"5","Tags":{"costroid/agent":"copilot","costroid/model":"corp-luna","costroid/cost_basis":"list_equivalent"}}`
	prices, err := heldCatalog()
	if err != nil {
		t.Fatal(err)
	}
	names, problems := prices.Names([]catalog.Entry{{Name: "corp-luna", PriceAs: "github-copilot/gpt-5.6-luna"}})
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	held, _, err := HoldRows([]byte(written+"\n"), names, heldCatalog)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"SkuPriceId":"github-copilot:gpt-5.6-luna:global:standard:to-200000:cache_write_unspecified"`, `"ListCost":"0.25"`} {
		if !strings.Contains(string(held), want) {
			t.Errorf("the row holds no %s: %s", want, held)
		}
	}
}
