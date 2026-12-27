package aws

import (
	"path/filepath"
	"testing"

	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws/awstest"
)

// TestAConfigUnitIsReadWithoutItsRegion reads the unit AWS Config states with
// a Region's four characters in front. No other unit loses its first word.
func TestAConfigUnitIsReadWithoutItsRegion(t *testing.T) {
	for provider, want := range map[string]string{
		"ConfigurationItemRecorded": "ConfigurationItems", "EUC1-ConfigurationItemRecorded": "ConfigurationItems", "GB-Mo": units["GB-Mo"],
		"EUC1-Hrs": "", "EU-ConfigurationItemRecorded": "", "EUC1-ConfigurationItemDeleted": "",
	} {
		if got, ok := Unit(provider); got != want || ok != (want != "") {
			t.Errorf("%s reads as %q, %t, want %q", provider, got, ok, want)
		}
	}
}

// TestARowKeepsTheEndOfItsTierAndWhatItsPriceIsOf builds four prices: an
// hour's first 1,000, the hours past them, a reservation's hour and its fee.
// The first tier alone ends, and the fee alone is one amount for the whole
// term.
func TestARowKeepsTheEndOfItsTierAndWhatItsPriceIsOf(t *testing.T) {
	record := func(region string, n int) []string {
		of := []int{0, 4, 1, 2}[n]
		r := awstest.Record(region, of)
		switch n {
		case 0:
			r[6], r[7] = "0", "1000"
		case 1:
			r[0], r[6], r[7] = awstest.Record(region, 0)[0], "1000", "Inf"
		case 3:
			r[8] = "Quantity"
		}
		return r
	}
	list := awstest.NewPriceList(map[[2]string][]byte{{"AmazonEC2", "eu-central-1"}: awstest.File("AmazonEC2", "eu-central-1", 4, awstest.Header, record)})
	out := t.TempDir()
	m, err := runBuild(t, testOptions(awstest.Client(list), awstest.Base, "eu-central-1"), out)
	if err != nil {
		t.Fatal(err)
	}
	read := func(class string) []prices.Row {
		rows, err := prices.ReadShard(filepath.Join(out, m.BundleID, "aws/AmazonEC2/eu-central-1", class+".parquet"))
		if err != nil || len(rows) != 2 {
			t.Fatalf("%s: %d rows, %v", class, len(rows), err)
		}
		return rows
	}
	for _, row := range read(prices.ClassOnDemand) {
		end := ""
		if row.QuantityTierMaximum != nil {
			end = *row.QuantityTierMaximum
		}
		if want := map[string]string{"0": "1000", "1000": ""}[row.QuantityTierMinimum]; end != want || row.PriceBasis != prices.BasisPerUnit {
			t.Errorf("the tier from %s ends at %q and is a price %s, want %q", row.QuantityTierMinimum, end, row.PriceBasis, want)
		}
	}
	for _, row := range read(prices.ClassCommitment) {
		want := map[string]string{"Hrs": prices.BasisPerUnit, "Quantity": prices.BasisTermTotal}[row.ProviderUnit]
		if row.PriceBasis != want {
			t.Errorf("a reservation's price of %s is a price %s, want %s", row.ProviderUnit, row.PriceBasis, want)
		}
	}
}
