package focus

import "testing"

// TestAFallbackNoteSaysWhyTheFallbackPriced holds the two notes of a row the
// catalog's fallback tier priced, and what a reader of the row reads back: a
// model, tier and class the sheet never named, or a sheet price that ended,
// with its day. An ended note counts only as a whole note with a calendar
// day; the note a sheet that never named the model writes counts wherever it
// stands, as rows written before the ended note did.
func TestAFallbackNoteSaysWhyTheFallbackPriced(t *testing.T) {
	ended := "priced at the catalog fallback tier: the sheet's price for this model, tier and class ended on 2026-12-01"
	notNamed := "priced at the catalog fallback tier: the sheet does not name this model, tier and class"
	if got := FallbackNote(""); got != notNamed || NoteFallback != notNamed {
		t.Errorf("a model the sheet never named: %q, and NoteFallback reads %q", got, NoteFallback)
	}
	if got := FallbackNote("2026-12-01"); got != ended {
		t.Errorf("a price that ended: %q", got)
	}
	for description, want := range map[string]struct {
		noted bool
		day   string
	}{
		"gpt-5.6-sol output tokens; " + ended + "; none: the budget was not enforced": {true, "2026-12-01"},
		"gpt-5.6-sol output tokens; " + ended:                                         {true, "2026-12-01"},
		"gpt-9-preview output tokens; " + NoteFallback:                                {true, ""},
		"gpt-9-preview output tokens, " + NoteFallback + ", as noted":                 {true, ""},
		"gpt-5.6-sol output tokens; " + ended + " UTC":                                {false, ""},
		"gpt-5.6-sol output tokens; " + FallbackNote("2026-13-01"):                    {false, ""},
		"gpt-5.6-sol output tokens; quoted " + ended:                                  {false, ""},
		"gpt-5.5 output tokens":                                                       {false, ""},
	} {
		if noted, day := FallbackNoted(description); noted != want.noted || day != want.day {
			t.Errorf("%q: noted %t on %q, want %t on %q", description, noted, day, want.noted, want.day)
		}
	}
}
