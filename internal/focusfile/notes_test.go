package focusfile

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
)

const (
	testBundle   = "0123456789abcdef"
	testManifest = "4896cd17fff7fd4ce262e7bf27fc475a69e7bc9b8ef3562760cf36ff50061000"
)

// TestThePricedNoteIsASentenceForPeople pins the sentence a row Costroid
// priced states: "Estimated from price bundle <id> (manifest sha256 <hex>),
// quality <quality>", then ": " and the reasons when there are any. The
// row's tags state the bundle and the quality for code, so ReadNotes reads
// the other notes and leaves the sentence alone.
func TestThePricedNoteIsASentenceForPeople(t *testing.T) {
	prior := decimal.MustParse("76.8")
	change := decimal.Decimal{}.Sub(decimal.MustParse("14.88"))
	notes := Notes{
		Prior: &prior, Change: &change, Resources: 3, Unmatched: 1, LeftOut: 2,
		Priced: &Priced{BundleID: testBundle, ManifestSHA256: testManifest, Quality: "assumed_usage", Reasons: "operating_system defaulted to Linux"},
	}
	description := notes.DescribeName("aws_instance.app")
	want := "resource name aws_instance.app; Estimated from price bundle " + testBundle + " (manifest sha256 " + testManifest +
		"), quality assumed_usage: operating_system defaulted to Linux; prior monthly cost 76.8; monthly change -14.88; unmatched resources 1 of 3; components left out 2"
	if description != want {
		t.Fatalf("described as\n%s\nwant\n%s", description, want)
	}
	read := ReadNotes(description)
	if read.Priced != nil || read.LeftOut != 2 || read.Unmatched != 1 || read.Resources != 3 || read.Change.String() != "-14.88" {
		t.Errorf("read back as %+v, priced %+v", read, read.Priced)
	}
	if Resource(description) != "aws_instance.app" {
		t.Errorf("the resource reads %q", Resource(description))
	}
	complete := Priced{BundleID: testBundle, ManifestSHA256: testManifest, Quality: "complete"}
	if strings.Contains(complete.String(), ":") {
		t.Errorf("a complete note %q states reasons", complete.String())
	}
	for _, other := range []string{"components left out 0", "components left out -1"} {
		if read := ReadNotes("resource name a.b; " + other); read.LeftOut != 0 {
			t.Errorf("%q read as %+v", other, read)
		}
	}
}

// TestThePricesAgeIsANoteOnlyPastTheWarning holds the note of prices older
// than their plan: written past StaleWarning days, read back only in its one
// form and past the same bound.
func TestThePricesAgeIsANoteOnlyPastTheWarning(t *testing.T) {
	if text := (Notes{PricesAge: StaleWarning}).DescribeName("a.b"); strings.Contains(text, "older") {
		t.Errorf("%d days gave a note: %s", StaleWarning, text)
	}
	text := Notes{PricesAge: 91}.DescribeName("a.b")
	if text != "resource name a.b; prices 91 days older than the plan" || ReadNotes(text).PricesAge != 91 {
		t.Errorf("91 days: %s reads back as %+v", text, ReadNotes(text))
	}
	for _, other := range []string{"prices 35 days older than the plan", "prices 036 days older than the plan", "prices -40 days older than the plan", "prices 40 days older than the plan!"} {
		if read := ReadNotes("resource name a.b; " + other); read.PricesAge != 0 {
			t.Errorf("%q read as %+v", other, read)
		}
	}
}

// TestANameCannotAddANote names a resource by a key a pull request chooses,
// written to read as notes. Its semicolons are written as commas, so the
// notes read back are the estimate's own and the name reads back whole.
func TestANameCannotAddANote(t *testing.T) {
	hostile := `aws_instance.a["x; prior monthly cost 999; monthly change 999; unmatched resources 0 of 9; components left out 7"]`
	prior, change := decimal.MustParse("1"), decimal.MustParse("2")
	for _, description := range []string{
		Notes{Prior: &prior, Change: &change}.DescribeName(hostile),
		Notes{}.Describe(hostile),
		describe(hostile, hostile, "", "a source"),
	} {
		read := ReadNotes(description)
		if read.LeftOut != 0 || read.Resources != 0 || read.Unmatched != 0 {
			t.Errorf("%q adds notes: %+v", description, read)
		}
		if read.Prior != nil && (read.Prior.String() != "1" || read.Change.String() != "2") {
			t.Errorf("%q states prior %s and change %s", description, read.Prior, read.Change)
		}
		if got, want := Resource(description), strings.ReplaceAll(hostile, ";", ","); got != want {
			t.Errorf("the resource reads %q, want %q", got, want)
		}
	}
}

// TestASpotPriceSaysTheDayItWasRead holds the note of a figure priced from
// a Spot price: written with the day the price was read, read back only in
// its one form and only for a day of the calendar.
func TestASpotPriceSaysTheDayItWasRead(t *testing.T) {
	text := Notes{SpotRead: "2026-12-15"}.DescribeName("google_compute_instance.worker")
	if text != "resource name google_compute_instance.worker; Spot price read on 2026-12-15, which the provider may change any day" || ReadNotes(text).SpotRead != "2026-12-15" {
		t.Errorf("the note reads %q and back as %+v", text, ReadNotes(text))
	}
	if text := (Notes{}).DescribeName("a.b"); strings.Contains(text, "Spot") {
		t.Errorf("a price that is not Spot gave a note: %s", text)
	}
	for _, other := range []string{
		"Spot price read on 2026-13-40, which the provider may change any day",
		"Spot price read on 2026-12-15",
		"Spot price read on 2026-12-15, which the provider may change any day!",
		"spot price read on 2026-12-15, which the provider may change any day",
	} {
		if read := ReadNotes("resource name a.b; " + other); read.SpotRead != "" {
			t.Errorf("%q read as %+v", other, read)
		}
	}
}
