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

// TestThePricedNoteReadsBackInItsOneShape pins the sentence a row Costroid
// priced states: "Estimated from price bundle <id> (manifest sha256 <hex>),
// quality <quality>", then ": " and the reasons when there are any. A note
// in any other shape is left out as the estimate's own text.
func TestThePricedNoteReadsBackInItsOneShape(t *testing.T) {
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
	if read.Priced == nil || *read.Priced != *notes.Priced || read.LeftOut != 2 || read.Unmatched != 1 || read.Resources != 3 || read.Change.String() != "-14.88" {
		t.Errorf("read back as %+v, priced %+v", read, read.Priced)
	}
	if Resource(description) != "aws_instance.app" {
		t.Errorf("the resource reads %q", Resource(description))
	}
	complete := Priced{BundleID: testBundle, ManifestSHA256: testManifest, Quality: "complete"}
	if got := ReadPriced(complete.String()); got == nil || *got != complete || strings.Contains(complete.String(), ":") {
		t.Errorf("a complete note %q reads back as %+v", complete.String(), got)
	}
	for _, other := range []string{
		"Estimated from price bundle 0123456789ABCDEF (manifest sha256 " + testManifest + "), quality complete",
		"Estimated from price bundle " + testBundle + " (manifest sha256 " + testManifest[:63] + "), quality complete",
		"Estimated from price bundle " + testBundle + " (manifest sha256 " + testManifest + "), quality exact",
		"Estimated from price bundle " + testBundle + " (manifest sha256 " + testManifest + "), quality complete: ",
		"estimated from price bundle " + testBundle + " (manifest sha256 " + testManifest + "), quality complete",
		"components left out 0",
		"components left out -1",
	} {
		if read := ReadNotes("resource name a.b; " + other); read.Priced != nil || read.LeftOut != 0 {
			t.Errorf("%q read as %+v", other, read)
		}
	}
}
