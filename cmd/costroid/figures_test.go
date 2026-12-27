package main

import (
	"reflect"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/reconcile"
)

// TestAnAmountIsWrittenToTheCentWithItsThousands holds the savings screen to
// what a person writes. A half cent goes to the even one.
func TestAnAmountIsWrittenToTheCentWithItsThousands(t *testing.T) {
	for amount, want := range map[string]string{
		"0": "USD 0.00", "0.004": "USD 0.00", "0.005": "USD 0.00", "0.015": "USD 0.02", "7.5": "USD 7.50", "999.994": "USD 999.99",
		"999.995": "USD 1,000.00", "1000": "USD 1,000.00", "12345.6": "USD 12,345.60", "123456.789": "USD 123,456.79",
		"1234567.1": "USD 1,234,567.10",
	} {
		if got := toTheCent(decimal.MustParse(amount)); got != want {
			t.Errorf("%s is written %s, want %s", amount, got, want)
		}
	}
}

// TestAnEstimatesBillIsCountedByWhoseItIs: a quantity is of the resource's own
// month, or of the like ones the bill has.
func TestAnEstimatesBillIsCountedByWhoseItIs(t *testing.T) {
	got := fromBill(&estimate.Result{Resources: []estimate.Resource{
		{FromBill: []estimate.FromBill{{Month: "2026-10"}, {Month: "2026-10", Similar: 1}, {Month: "2026-11", Similar: 9}}},
		{FromBill: []estimate.FromBill{{Month: "2026-10"}, {Month: "2026-10"}}},
	}})
	want := []focusfile.BillQuantities{{Month: "2026-10", Own: 3, Similar: 1}, {Month: "2026-11", Similar: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("counted %+v, want %+v", got, want)
	}
}

// TestTheRowsThePlatformTookAreTotalled adds two answers to what was sent.
func TestTheRowsThePlatformTookAreTotalled(t *testing.T) {
	two, three, five, seven, eleven := 2, 3, 5, 7, 11
	sent := sentRows{}.
		add(reconcile.Body{Keys: make([]reconcile.Key, 10)}, receipt{Stored: &two, Unchanged: &three, Ignored: &five}).
		add(reconcile.Body{Keys: make([]reconcile.Key, 25)}, receipt{Stored: &seven, Unchanged: &seven, Ignored: &eleven})
	if want := (sentRows{bodies: 2, rows: 35, stored: 9, unchanged: 10, ignored: 16}); sent != want {
		t.Errorf("totalled %+v, want %+v", sent, want)
	}
}

// TestASavingIsStatedToTheTwelfthPlace: a result holds no more places, and a
// figure of as many or fewer is stated as it is.
func TestASavingIsStatedToTheTwelfthPlace(t *testing.T) {
	for less, want := range map[string]string{
		"0.1234567890126": "0.123456789013", "0.123456789012": "0.123456789012", "12.5": "12.5", "41.00000000000049": "41",
	} {
		if got := statedLess(decimal.MustParse(less)).String(); got != want {
			t.Errorf("%s is stated as %s, want %s", less, got, want)
		}
	}
}

// TestAComparisonNamesTheCredentialsThatMatchNothing: a credential of a report
// that no run used is in the document by its source and its id.
func TestAComparisonNamesTheCredentialsThatMatchNothing(t *testing.T) {
	got := comparisonOf(reconcile.Result{Unmatched: []reconcile.Unmatched{{Source: "anthropic", Credential: "apikey_01A"}, {Source: "openai", Credential: "key_B"}}})
	want := []unmatchedCredential{{Source: "anthropic", Credential: "apikey_01A"}, {Source: "openai", Credential: "key_B"}}
	if !reflect.DeepEqual(got.Unmatched, want) || got.Rows == nil || got.Refused == nil {
		t.Errorf("the document holds %+v, want the credentials %+v", got, want)
	}
}
