package prices

import (
	"testing"
	"time"
)

func instant(t *testing.T, text string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// between is a price in effect from start until end, "" where it states none.
func between(start, end string) Row {
	var row Row
	if start != "" {
		row.SkuPriceEffectiveStart = &start
	}
	if end != "" {
		row.SkuPriceEffectiveEnd = &end
	}
	return row
}

// TestAPriceHoldsFromItsStartUntilItsEnd reads a price of November at the
// seconds around its two ends. The first second of its start is its own, and
// the first of its end is the next price's. A time that does not read holds at
// no moment.
func TestAPriceHoldsFromItsStartUntilItsEnd(t *testing.T) {
	const first, end = "2026-11-01T00:00:00Z", "2026-12-01T00:00:00Z"
	for _, check := range []struct {
		start, end, at string
		want           bool
	}{
		{first, end, "2026-10-31T23:59:59Z", false},
		{first, end, first, true},
		{first, end, "2026-11-30T23:59:59Z", true},
		{first, end, end, false},
		{"", end, "2020-01-01T00:00:00Z", true},
		{first, "", "2036-01-01T00:00:00Z", true},
		{"", "", first, true},
		{"soon", end, first, false},
		{first, "later", first, false},
	} {
		row := between(check.start, check.end)
		if got := holdsAt(&row, instant(t, check.at)); got != check.want {
			t.Errorf("from %q until %q, at %s: %t", check.start, check.end, check.at, got)
		}
	}
}

// TestTheFirstStartIsTheNextOneAfterTheMoment names the day a refused moment
// would have to wait for: the least start after it, not one before it, and not
// the price that states none.
func TestTheFirstStartIsTheNextOneAfterTheMoment(t *testing.T) {
	const october, november, december = "2026-10-01T00:00:00Z", "2026-11-01T00:00:00Z", "2026-12-01T00:00:00Z"
	rows := []Row{between("", october), between("soon", ""), between(october, november), between(december, ""), between(november, december)}
	for at, want := range map[string]string{"2026-09-15T00:00:00Z": october, "2026-10-15T00:00:00Z": november, november: december, december: ""} {
		got := firstStart(rows, instant(t, at))
		if want == "" && got != nil || want != "" && (got == nil || !got.Equal(instant(t, want))) {
			t.Errorf("after %s: %v, want %q", at, got, want)
		}
	}
}

// TestPricesAreAlikeOnlyInEveryPartOfThePrice compares a price with one that
// differs in one column.
func TestPricesAreAlikeOnlyInEveryPartOfThePrice(t *testing.T) {
	first := Row{SkuPriceId: "a", UnitPrice: "0.5", PricingUnit: "Hours", PricingCurrency: "USD", PriceBasis: "list"}
	unread := "the unit is not one this release reads"
	for name, check := range map[string]struct {
		edit func(*Row)
		want bool
	}{
		"another meter's id": {func(r *Row) { r.SkuPriceId = "b" }, true},
		"another price":      {func(r *Row) { r.UnitPrice = "0.6" }, false},
		"another unit":       {func(r *Row) { r.PricingUnit = "Days" }, false},
		"another currency":   {func(r *Row) { r.PricingCurrency = "EUR" }, false},
		"another basis":      {func(r *Row) { r.PriceBasis = "retail" }, false},
		"a unit not read":    {func(r *Row) { r.UnitRefusal = &unread }, false},
	} {
		other := first
		check.edit(&other)
		if got := alike([]Row{first, other}); got != check.want {
			t.Errorf("%s: alike %t", name, got)
		}
	}
}

// TestATierIsAskedForByItsAmount compares a tier's start with the one asked
// for as numbers.
func TestATierIsAskedForByItsAmount(t *testing.T) {
	for _, check := range []struct {
		stated, asked string
		want          bool
	}{
		{"3000.0", "3000", true}, {"3000", "3000", true}, {"0", "3000", false}, {"30000", "3000", false}, {"3000", "", true},
		{"Inf", "Inf", true}, {"Inf", "3000", false}, {"3000", "Inf", false},
	} {
		if got := tierHolds(check.stated, check.asked); got != check.want {
			t.Errorf("a tier from %s, asked for %q: %t", check.stated, check.asked, got)
		}
	}
}

// TestTheSetAsideNoteCountsWhatWasLeftOut holds the sentence at none, one,
// several, the most a lookup counts, and more.
func TestTheSetAsideNoteCountsWhatWasLeftOut(t *testing.T) {
	const azure = " left out: name meterName or skuName with --where to ask for "
	for n, want := range map[int]string{
		0:                "",
		1:                "1 Spot or Low Priority price matches and is" + azure + "it",
		2:                "2 Spot or Low Priority prices match and are" + azure + "one",
		candidateCap:     count(candidateCap, "", "Spot or Low Priority prices match and are") + azure + "one",
		candidateCap + 1: "more than " + count(candidateCap, "", "Spot or Low Priority prices match and are") + azure + "one",
	} {
		if got := SetAsideNote("azure", n); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
	if got, want := SetAsideNote("google", 1), "1 Spot price matches and is left out: name usageType or description with --where to ask for it"; got != want {
		t.Errorf("google: %q, want %q", got, want)
	}
}
