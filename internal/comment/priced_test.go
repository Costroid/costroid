package comment

import (
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
)

// TestAPricedFigureSaysWhatWasLeftOutAndItsRowsQualities adds the notes of
// rows Costroid priced from a price bundle: the parts left out are counted
// in one sentence, and the rows by quality in another, in the order the
// qualities run from best to worst. Neither names an amount, so both stand
// when amounts are withheld.
func TestAPricedFigureSaysWhatWasLeftOutAndItsRowsQualities(t *testing.T) {
	priced := func(quality string, leftOut int) focusfile.Notes {
		return focusfile.Notes{LeftOut: leftOut, Priced: &focusfile.Priced{BundleID: "0123456789abcdef", Quality: quality}}
	}
	for _, tc := range []struct {
		notes []focusfile.Notes
		want  string
	}{
		{[]focusfile.Notes{priced("complete", 0)}, "Rows by quality: complete 1."},
		{[]focusfile.Notes{priced("defaulted_attribute", 1), priced("complete", 0), priced("assumed_usage", 0), priced("complete", 0)},
			"1 cost component of a priced resource is left out, and no figure here holds its cost. Rows by quality: complete 2, assumed_usage 1, defaulted_attribute 1."},
		{[]focusfile.Notes{priced("complete", 2), priced("complete", 1)},
			"3 cost components of priced resources are left out, and no figure here holds their cost. Rows by quality: complete 2."},
		{[]focusfile.Notes{{}}, ""},
	} {
		var figure InfrastructureFigure
		for _, notes := range tc.notes {
			figure.Stated.add(notes)
		}
		for _, shown := range []bool{true, false} {
			if got := figure.statedLine(shown); got != tc.want {
				t.Errorf("shown %v: %q, want %q", shown, got, tc.want)
			}
		}
	}
}
