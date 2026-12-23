package server

import (
	"net/http"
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
