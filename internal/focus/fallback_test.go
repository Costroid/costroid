package focus

import "testing"

// TestAFallbackNoteSaysWhyTheFallbackPriced holds the notes of a row the
// catalog's fallback tier priced, and what a reader of the row reads back: a
// model, tier and class the sheet never named, a sheet price that ended, with
// its day, or an earlier version whose price stood in. A note that gives a day
// or a model counts only as a whole note, and a day only as a calendar day; the note a sheet that never named the model writes counts wherever it
// stands, as rows written before the ended note did.
func TestAFallbackNoteSaysWhyTheFallbackPriced(t *testing.T) {
	ended := "priced at the catalog fallback tier: the sheet's price for this model, tier and class ended on 2026-12-01"
	notNamed := "priced at the catalog fallback tier: the sheet does not name this model, tier and class"
	if got := (Fallback{}).Note(); got != notNamed || NoteFallback != notNamed {
		t.Errorf("a model the sheet never named: %q, and NoteFallback reads %q", got, NoteFallback)
	}
	if got := (Fallback{EndedOn: "2026-12-01"}).Note(); got != ended {
		t.Errorf("a price that ended: %q", got)
	}
	stoodIn := "priced at the catalog fallback tier: the sheet does not name this model, so it is priced as gpt-6.2-astra, the nearest version the sheet prices"
	if got := (Fallback{StandIn: "gpt-6.2-astra"}).Note(); got != stoodIn {
		t.Errorf("an earlier version's price: %q", got)
	}
	for description, want := range map[string]struct {
		noted    bool
		fallback Fallback
	}{
		"gpt-6.3-astra output tokens; " + stoodIn + "; none: the budget was not enforced":                                                                                 {true, Fallback{StandIn: "gpt-6.2-astra"}},
		"gpt-6.3-astra output tokens; quoted " + stoodIn:                                                                                                                  {false, Fallback{}},
		"gpt-6.3-astra output tokens; " + stoodIn + " today":                                                                                                              {false, Fallback{}},
		"gpt-6.3-astra output tokens; priced at the catalog fallback tier: gpt-6.2-astra, the nearest version the sheet prices":                                           {false, Fallback{}},
		"gpt-6.3-astra output tokens; priced at the catalog fallback tier: the sheet does not name this model, so it is priced as , the nearest version the sheet prices": {false, Fallback{}},
		"gpt-6.3-astra output tokens; " + Fallback{StandIn: ""}.Note():                                                                                                    {true, Fallback{}},
		"gpt-5.6-sol output tokens; " + ended + "; none: the budget was not enforced":                                                                                     {true, Fallback{EndedOn: "2026-12-01"}},
		"gpt-5.6-sol output tokens; " + ended:                                                                                                                             {true, Fallback{EndedOn: "2026-12-01"}},
		"gpt-9-preview output tokens; " + NoteFallback:                                                                                                                    {true, Fallback{}},
		"gpt-9-preview output tokens, " + NoteFallback + ", as noted":                                                                                                     {true, Fallback{}},
		"gpt-5.6-sol output tokens; " + ended + " UTC":                                                                                                                    {false, Fallback{}},
		"gpt-5.6-sol output tokens; " + Fallback{EndedOn: "2026-13-01"}.Note():                                                                                            {false, Fallback{}},
		"gpt-5.6-sol output tokens; quoted " + ended:                                                                                                                      {false, Fallback{}},
		"gpt-5.5 output tokens": {false, Fallback{}},
	} {
		if fallback, noted := FallbackNoted(description); noted != want.noted || fallback != want.fallback {
			t.Errorf("%q: noted %t as %+v, want %t as %+v", description, noted, fallback, want.noted, want.fallback)
		}
	}
}
