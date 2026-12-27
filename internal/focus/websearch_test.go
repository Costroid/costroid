package focus

import (
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
)

// TestTheWebSearchNoteReadsBackAsWritten holds the note a row carries for the
// searches its cost leaves out to one form. A note in any other form, one that
// is part of a longer note, and two notes in one description read as none.
func TestTheWebSearchNoteReadsBackAsWritten(t *testing.T) {
	cent, err := decimal.Parse("0.01")
	if err != nil {
		t.Fatal(err)
	}
	const priced = "web searches left out: 3, at USD 0.01 each"
	const unpriced = "web searches left out: 3, with no price in the catalog"
	if got := (WebSearches{Count: 3, Each: &cent}).Note(); got != priced {
		t.Errorf("priced: %q", got)
	}
	if got := (WebSearches{Count: 3}).Note(); got != unpriced {
		t.Errorf("unpriced: %q", got)
	}
	for description, want := range map[string]struct {
		count int64
		cost  string
	}{
		"claude-opus-5-5 output tokens; " + priced + "; none: nothing held": {3, "0.03"},
		"claude-opus-5-5 output tokens; " + unpriced:                        {3, "0"},
		"a; web searches left out: 1, at USD 0.01 each":                     {1, "0.01"},
		"a; web searches left out: 1, with no price in the catalog":         {1, "0"},
		"a; web searches left out: 12, at USD 0.01 each":                    {12, "0.12"},
		"claude-opus-5-5 output tokens; said " + priced:                     {0, "0"},
		"claude-opus-5-5 output tokens; " + priced + "; " + priced:          {0, "0"},
		"a; web searches left out: 0, at USD 0.01 each":                     {0, "0"},
		"a; web searches left out: -3, at USD 0.01 each":                    {0, "0"},
		"a; web searches left out: 03, at USD 0.01 each":                    {0, "0"},
		"a; web searches left out: 3, at USD -1 each":                       {0, "0"},
		"a; web searches left out: 3, at EUR 0.01 each":                     {0, "0"},
		"a; web searches left out: 3":                                       {0, "0"},
		"a; web searches left out: 99999999999999999999, at USD 0.01 each":  {0, "0"},
		"claude-opus-5-5 output tokens":                                     {0, "0"},
	} {
		got, noted := WebSearchesNoted(description)
		if got.Count != want.count || got.Cost().String() != want.cost || noted != (want.count > 0) {
			t.Errorf("%q: %d searches at %s, noted %t", description, got.Count, got.Cost(), noted)
		}
	}
}
