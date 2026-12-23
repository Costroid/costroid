package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// TestServeKeepsTheWebSearchesARowLeavesOut sends rows with a note of web
// searches in the run's form and with other words. The ledger's row, which
// serve prices and describes itself, keeps the note and not the words, and
// its cost is the tokens' alone.
func TestServeKeepsTheWebSearchesARowLeavesOut(t *testing.T) {
	each := decimal.MustParse("0.01")
	note := focus.WebSearches{Count: 3, Each: &each}.Note()
	for description, want := range map[string]int64{
		"claude-opus-5-5 output tokens; " + note:                         3,
		"claude-opus-5-5 output tokens; web searches left out: a few":    0,
		"claude-opus-5-5 output tokens; " + note + " by the run's count": 0,
	} {
		sent := row("req-1", focus.Output, 1000000)
		sent["ChargeDescription"] = description
		w, ledger := memoryWorld(t)
		w.rows(w.token(), lines(t, sent)).want(t, http.StatusOK)
		stored := ledger.only(t, tenantA).Row
		searches, _ := focus.WebSearchesNoted(stored.ChargeDescription)
		if searches.Count != want || stored.ListCost.String() != "20" {
			t.Errorf("%q is stored as %q, at USD %s", description, stored.ChargeDescription, stored.ListCost)
		}
	}
}

// TestServePricesARowOfWebSearches sends a request's searches as a row. Serve
// prices them itself, by the catalog's fee, whatever the row says they cost,
// and a provider whose sheet states no price for a search is refused by name.
func TestServePricesARowOfWebSearches(t *testing.T) {
	sent := row("req-1", focus.WebSearch, 3)
	sent["ChargeDescription"] = "claude-opus-5-5 web searches"
	sent["ConsumedUnit"], sent["SkuPriceId"], sent["ListCost"] = "Requests", "anthropic:fee:web-search", "9"
	w, ledger := memoryWorld(t)
	w.rows(w.token(), lines(t, sent)).want(t, http.StatusOK)
	stored := ledger.only(t, tenantA).Row
	if stored.ListCost.String() != "0.03" || stored.EffectiveCost.String() != "0.03" || stored.ConsumedUnit != "Requests" ||
		stored.PricingQuantity.String() != "0.003" || stored.SkuPriceID != "anthropic:fee:web-search" ||
		stored.ChargeDescription != "claude-opus-5-5 web searches" {
		t.Errorf("stored %+v", stored)
	}

	unpriced := row("req-2", focus.WebSearch, 3)
	unpriced["SkuId"] = "google/gemini-3.5-flash/web_search"
	tags(unpriced)[focus.TagModel] = "gemini-3.5-flash"
	answer := w.rows(w.token(), lines(t, unpriced))
	answer.want(t, http.StatusUnprocessableEntity)
	if !strings.Contains(string(answer.body), "The catalog has no price for this row's web searches.") {
		t.Errorf("the refusal reads %s", answer.body)
	}
}
