package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// TestTelemetryOfAModelGitHubServesIsPricedAtGitHubsList sends the span Copilot
// CLI 1.0.129 writes for a request GitHub served, which names the provider
// github: 1000 input tokens, of them 600 read from the cache and 300 written to
// it, and 100 output tokens. The figures are worked by hand from GitHub's list,
// in USD per million tokens: Claude Opus 5.6 at 4, 0.2, 5 and 20 comes to
// 0.00402, and Gemini 3.8 Flash at 0.75, 0.075 and 3.75 to 0.00072, its writes
// counted as uncached input, because the list states no price of a write. GPT-5.6
// Sol at 4, 0.4, 5 and 20 comes to 0.00414. The same span with the user's own
// provider is priced at that provider's sheet, where the model cost the same on
// the span's day, 2026-11-01.
func TestTelemetryOfAModelGitHubServesIsPricedAtGitHubsList(t *testing.T) {
	for _, test := range []struct {
		provider, model, total, sheet string
		asInput                       bool
	}{
		{"github", "claude-opus-5.6", "0.00402", "github-copilot", false},
		{"github", "gemini-3.8-flash", "0.00072", "github-copilot", true},
		{"github", "gpt-5.6-sol", "0.00414", "github-copilot", false},
		{"openai", "gpt-5.6-sol", "0.00414", "openai", false},
	} {
		t.Run(test.provider+" "+test.model, func(t *testing.T) {
			w, ledger := memoryWorld(t)
			span := agentSpans(t, "github-copilot", "chat "+test.model, map[string]string{
				"gen_ai.provider.name": test.provider, "gen_ai.response.model": test.model, "gen_ai.response.id": "resp_1",
				"gen_ai.usage.input_tokens": "1000", "gen_ai.usage.output_tokens": "100",
				"gen_ai.usage.cache_read.input_tokens": "600", "gen_ai.usage.cache_write.input_tokens": "300",
			})
			w.send(http.MethodPost, "/otlp/v1/traces", w.token(), "application/json", span).want(t, http.StatusOK)
			var total decimal.Decimal
			records := ledger.stored(t, tenantA)
			for _, record := range records {
				total = total.Add(record.Row.ListCost)
				if !strings.HasPrefix(record.Row.SkuID, test.sheet+"/"+test.model+"/") || strings.Contains(record.Row.ChargeDescription, "fallback") {
					t.Errorf("a row reads %s: %q", record.Row.SkuID, record.Row.ChargeDescription)
				}
				if strings.Contains(record.Row.ChargeDescription, catalog.WritesAsInputNote) != test.asInput {
					t.Errorf("a row reads %q", record.Row.ChargeDescription)
				}
			}
			if total.Cmp(decimal.MustParse(test.total)) != 0 {
				t.Errorf("the request costs USD %s, want %s", total, test.total)
			}
			if writes := writeRows(records); (len(writes) == 0) != test.asInput {
				t.Errorf("%d write rows", len(writes))
			}
		})
	}
}

// TestServePricesAGitHubServedWriteInTheContextTierItsPriceNames sends a
// cache write row as costroid run writes it on GPT-5.6 Luna, whose write costs
// twice as much above 200,000 input tokens at GitHub. Its SkuPriceId names the one
// price GitHub states for a write, so a million tokens cost USD 0.25 in the
// lower tier and 0.5 in the upper one.
func TestServePricesAGitHubServedWriteInTheContextTierItsPriceNames(t *testing.T) {
	for tier, want := range map[string]string{"to-200000": "0.25", "over-200000": "0.5"} {
		w, ledger := memoryWorld(t)
		r := row("req-1", focus.CacheWrite30m, 1000000)
		r["SkuId"] = "github-copilot/gpt-5.6-luna/cache_write_30m"
		r["SkuPriceId"] = "github-copilot:gpt-5.6-luna:global:standard:" + tier + ":cache_write_unspecified"
		tags(r)[focus.TagModel] = "gpt-5.6-luna"
		tags(r)[focus.TagCostBasis] = string(focus.ListEquivalent)
		w.rows(w.token(), lines(t, r)).want(t, http.StatusOK)
		stored := ledger.only(t, tenantA).Row
		if stored.ListCost.String() != want || stored.SkuPriceID != r["SkuPriceId"] || stored.InvoiceIssuerName != "GitHub" {
			t.Errorf("%s: USD %s by %s from %s", tier, stored.ListCost, stored.SkuPriceID, stored.InvoiceIssuerName)
		}
	}
}
