package reconcile

import (
	"strings"
	"testing"
)

// TestAMappedRowIsReconciledAsTheModelThatPricedIt reads a row of corp-haiku,
// which the repository's prices.models priced as claude-haiku-5-5, beside a
// row of claude-haiku-5-5 itself. A provider's report names the model it
// billed, so both rows are read as claude-haiku-5-5: one measured record of
// its tokens and one price held per class, and no record of corp-haiku.
func TestAMappedRowIsReconciledAsTheModelThatPricedIt(t *testing.T) {
	row := func(id, model, tokens string) string {
		return `{"BillingCurrency":"USD","ChargeDescription":"claude-haiku-5-5 output tokens","ChargePeriodStart":"2026-10-14T09:31:02Z","ConsumedQuantity":"` + tokens + `","ConsumedUnit":"Tokens","HostProviderName":"Anthropic","ListCost":"0.0005","ServiceProviderName":"Anthropic","SkuId":"anthropic/claude-haiku-5-5/output","SkuMeter":"output","SkuPriceId":"anthropic:claude-haiku-5-5:global:standard:to-100000:output","SubAccountId":"apikey_01ExampleCi","Tags":{"costroid/cost_basis":"measured","costroid/model":"` + model + `"},"x_CostroidRowId":"` + id + `"}`
	}
	rows := strings.Join([]string{row("row-1", "corp-haiku", "1000"), row("row-2", "claude-haiku-5-5", "1000")}, "\n")
	ledger, err := ReadLedger(strings.NewReader(rows), sampleDay(t), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.groups) != 1 {
		t.Fatalf("%d groups", len(ledger.groups))
	}
	for _, group := range ledger.groups {
		if len(group.measured) != 1 {
			t.Errorf("%d measured records: %v", len(group.measured), group.measured)
		}
		for key, record := range group.measured {
			if key.model != "claude-haiku-5-5" || record.Tokens["output"].String() != "2000" {
				t.Errorf("a record of %s holds %v", key.model, record.Tokens)
			}
		}
		for key := range group.skus {
			if key.model != "claude-haiku-5-5" {
				t.Errorf("a price is held for %s", key.model)
			}
		}
	}
}
