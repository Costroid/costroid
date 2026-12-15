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
	type stated struct {
		notes   focusfile.Notes
		quality string
	}
	priced := func(quality string, leftOut int) stated {
		return stated{focusfile.Notes{LeftOut: leftOut}, quality}
	}
	for _, tc := range []struct {
		rows []stated
		want string
	}{
		{[]stated{priced("complete", 0)}, "Rows by quality: complete 1."},
		{[]stated{priced("defaulted_attribute", 1), priced("complete", 0), priced("assumed_usage", 0), priced("complete", 0)},
			"1 cost component of a priced resource is left out, and no figure here holds its cost. The estimate's log names it, with its unit price when only its quantity is missing. Rows by quality: complete 2, assumed_usage 1, defaulted_attribute 1."},
		{[]stated{priced("complete", 2), priced("complete", 1)},
			"3 cost components of priced resources are left out, and no figure here holds their cost. The estimate's log names each, with its unit price when only its quantity is missing. Rows by quality: complete 2."},
		{[]stated{{focusfile.Notes{PricesAge: 36}, "complete"}, {focusfile.Notes{PricesAge: 0}, "complete"}},
			"Rows by quality: complete 2. The prices are from price lists published 36 days before the plan."},
		{[]stated{{focusfile.Notes{PricesAge: 91}, "complete"}},
			"Rows by quality: complete 1. The prices are stale: they are from price lists published 91 days before the plan."},
		{[]stated{{}}, ""},
	} {
		var figure InfrastructureFigure
		for _, row := range tc.rows {
			figure.Stated.add(row.notes, row.quality)
		}
		for _, shown := range []bool{true, false} {
			if got := figure.statedLine(shown); got != tc.want {
				t.Errorf("shown %v: %q, want %q", shown, got, tc.want)
			}
		}
	}
}
