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
		each, ok, err := c.WebSearch(provider, day)
		if err != nil || !ok || each.String() != "0.01" {
			t.Errorf("%s: %s, %t, %v", provider, each, ok, err)
		}
	}
	if each, ok, err := c.WebSearch("google", day); err != nil || ok {
		t.Errorf("google: %s, %t, %v", each, ok, err)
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
	for day, want := range map[string]string{"2026-12-31": "0.01", "2027-01-01": ""} {
		at, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		each, ok, err := c.WebSearch("anthropic", at)
		if err != nil || ok != (want != "") || ok && each.String() != want {
			t.Errorf("%s: %s, %t, %v", day, each, ok, err)
		}
	}
}
