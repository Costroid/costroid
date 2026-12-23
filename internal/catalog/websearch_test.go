package catalog

import (
	"testing"
	"testing/fstest"
	"time"
)

// TestTheEmbeddedSheetsPriceAWebSearch holds the embedded release to the two
// providers' pages: Anthropic and OpenAI each state USD 10 per 1,000 searches.
// Google's sheet states no price for one, and a provider with no sheet is an
// error.
func TestTheEmbeddedSheetsPriceAWebSearch(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	for _, provider := range []string{"anthropic", "openai"} {
		price, ok, err := c.WebSearch(provider, day)
		if err != nil || !ok || price.ListUnitPrice.String() != "10" || price.PricingUnit != "1000 Requests" || price.SkuPriceID != provider+":fee:web-search" {
			t.Errorf("%s: %+v, %t, %v", provider, price, ok, err)
		}
	}
	if price, ok, err := c.WebSearch("google", day); err != nil || ok {
		t.Errorf("google: %+v, %t, %v", price, ok, err)
	}
	if _, _, err := c.WebSearch("nobody", day); err == nil {
		t.Error("a provider with no sheet has a price")
	}
}

func TestAWebSearchTakesTheFeeThatHoldsInTheUnitItKnows(t *testing.T) {
	const sheet = `{"Provider":"anthropic","ServiceProviderName":"Anthropic","SheetDate":"2026-12-21","rows":[
{"RowType":"fee","SkuPriceId":"a","FeeName":"code_execution","ListUnitPrice":"5","PricingUnit":"1000 Requests","EffectiveStart":"2026-12-21","EffectiveEnd":null},
{"RowType":"fee","SkuPriceId":"b","FeeName":"web_search","ListUnitPrice":"7","PricingUnit":"Requests","EffectiveStart":"2026-12-21","EffectiveEnd":null},
{"RowType":"fee","SkuPriceId":"c","FeeName":"web_search","ListUnitPrice":"10","PricingUnit":"1000 Requests","EffectiveStart":"2026-12-21","EffectiveEnd":"2027-01-01"}]}`
	c, err := Parse("0.0.1", fstest.MapFS{"anthropic-2026-12-21.json": {Data: []byte(sheet)}})
	if err != nil {
		t.Fatal(err)
	}
	for day, want := range map[string]string{"2026-12-31": "c", "2027-01-01": ""} {
		at, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		price, ok, err := c.WebSearch("anthropic", at)
		if err != nil || ok != (want != "") || price.SkuPriceID != want {
			t.Errorf("%s: %+v, %t, %v", day, price, ok, err)
		}
	}
}
