package reconcile

import (
	"slices"
	"testing"

	"github.com/Costroid/costroid/internal/focus"
)

// TestWebSearchesStandBesideTheTokens reconciles a day whose rows hold web
// searches. The report bills them on a line of their own, which stays in
// other_cost, so the tokens match to the cent and a note says what the rows
// hold beside them. Searches of a subscription were billed nowhere, and add
// nothing to the note.
func TestWebSearchesStandBesideTheTokens(t *testing.T) {
	searched := anthropicRow(focus.WebSearch, 1, "0.01")
	searched.skuPrice = "anthropic:fee:web-search"
	subscribed := searched
	subscribed.basis = focus.ListEquivalent
	for name, test := range map[string]struct {
		rows []row
		note string
	}{
		"one":  {[]row{searched}, "the rows also hold 1 web search, USD 0.01 at list, which a comparison of tokens leaves out on both sides"},
		"two":  {[]row{searched, searched, subscribed}, "the rows also hold 2 web searches, USD 0.02 at list, which a comparison of tokens leaves out on both sides"},
		"none": {[]row{subscribed}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			plain := only(t, pass(t, readRows(t, anthropicRows(), ""), anthropicReplay(t, "usage.json", "cost-by-token-type.json"), settledNow))
			got := only(t, pass(t, readRows(t, append(anthropicRows(), test.rows...), ""), anthropicReplay(t, "usage.json", "cost-by-token-type.json"), settledNow))
			if got.State != Matched || got.Dollars.Ledger.Cmp(plain.Dollars.Ledger) != 0 || got.Dollars.Verdict != plain.Dollars.Verdict {
				t.Errorf("state %s, ledger %s, verdict %s", got.State, got.Dollars.Ledger, got.Dollars.Verdict)
			}
			want := plain.Notes
			if test.note != "" {
				want = append(slices.Clone(plain.Notes), test.note)
			}
			if !slices.Equal(got.Notes, want) {
				t.Errorf("notes %q, want %q", got.Notes, want)
			}
		})
	}
}
