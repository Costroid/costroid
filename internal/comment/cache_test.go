package comment

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// inputRow is one input row of a run on claude-opus-5-5 as costroid run
// writes it from catalog 0.4.6, whose sheet of 2026-12-06 prices the model per
// million tokens at 4 uncached, 0.20 a cache read, 5 a 5-minute and 8 a 1-hour
// cache write.
type inputRow struct {
	model, class, unit, uncached, basis, assumed string
	tokens                                       int64
	// tier is the price id's context tier, all unless the sheet splits the
	// model's prices by context length.
	tier string
}

func opusRow(class string, tokens int64) inputRow {
	unit := map[string]string{"input_uncached": "4", "cache_read": "0.20", "cache_write_5m": "5", "cache_write_1h": "8"}[class]
	row := inputRow{model: "claude-opus-5-5", class: class, unit: unit, basis: "measured", tokens: tokens}
	if class != "input_uncached" {
		row.uncached = "4"
	}
	return row
}

func (r inputRow) line(t testing.TB) string {
	t.Helper()
	quantity := decimal.FromInt(r.tokens).Quo(decimal.FromInt(1_000_000), 6)
	cost := decimal.MustParse(r.unit).Mul(quantity).String()
	effective := cost
	if r.basis != "measured" {
		effective = "0"
	}
	tags := map[string]string{
		"costroid/agent": "claude-code", "costroid/model": r.model, "costroid/cost_basis": r.basis,
		"costroid/attribution_grade": "unattributed", "costroid/enforcement_grade": "none",
		"costroid/cost_source": "agent_session_file", "costroid/run_identity": "unverified",
	}
	if r.uncached != "" {
		tags[focus.TagUncachedUnitPrice] = r.uncached
	}
	if r.assumed != "" {
		tags[focus.TagAssumedTTL] = r.assumed
	}
	tier := cmp.Or(r.tier, "all")
	provider := strings.SplitN(r.model, "-", 2)[0]
	sheet := map[string]string{"claude": "anthropic", "gpt": "openai"}[provider]
	row := map[string]any{
		"BilledCost": "0", "BillingCurrency": "USD", "ChargeCategory": "Usage",
		"ChargePeriodStart": "2026-12-07T10:00:00Z", "ChargePeriodEnd": "2026-12-07T10:00:04Z",
		"ChargeDescription": r.model + " " + r.class + " tokens",
		"ConsumedQuantity":  fmt.Sprint(r.tokens), "ConsumedUnit": "Tokens",
		"ListCost": cost, "ListUnitPrice": r.unit, "ContractedCost": cost, "ContractedUnitPrice": r.unit, "EffectiveCost": effective,
		"PricingQuantity": quantity.String(), "PricingUnit": "1000000 Tokens",
		"SkuId": sheet + "/" + r.model + "/" + r.class, "SkuMeter": r.class,
		"SkuPriceId": sheet + ":" + r.model + ":global:standard:" + tier + ":" + r.class,
		"Tags":       tags, "x_CostroidCatalogVersion": "0.4.6", "x_CostroidServiceTier": "standard",
	}
	line, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	return string(line)
}

func inputLedger(t testing.TB, rows ...inputRow) Ledger {
	t.Helper()
	lines := make([]string, len(rows))
	for index, row := range rows {
		lines[index] = row.line(t)
	}
	ledger, err := ReadRows(strings.NewReader(strings.Join(lines, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	return ledger
}

// ratio is a/b rounded to four places, half to even, as the figures are.
func ratio(a, b string) string {
	return decimal.MustParse(a).Quo(decimal.MustParse(b), 4).Fixed(4)
}

// oneFigure is the ledger's only figure.
func oneFigure(t *testing.T, ledger Ledger) CacheFigure {
	t.Helper()
	if len(ledger.Cache) != 1 {
		t.Fatalf("the ledger holds %d cache figures: %+v", len(ledger.Cache), ledger.Cache)
	}
	return ledger.Cache[0]
}

func figureOf(t *testing.T, figures []CacheFigure, model string) CacheFigure {
	t.Helper()
	for _, figure := range figures {
		if string(figure.Model) == model {
			return figure
		}
	}
	t.Fatalf("no figure for %s in %+v", model, figures)
	return CacheFigure{}
}

func assertFigure(t *testing.T, figure CacheFigure, state CacheState, hit, efficiency, prompt, equivalent string) {
	t.Helper()
	if figure.State != state {
		t.Errorf("%s: state %s, want %s", figure.Model, figure.State, state)
	}
	if got := fixedOrNone(figure.HitRate); got != hit {
		t.Errorf("%s: hit rate %s, want %s", figure.Model, got, hit)
	}
	if got := fixedOrNone(figure.Efficiency); got != efficiency {
		t.Errorf("%s: cost efficiency %s, want %s", figure.Model, got, efficiency)
	}
	if got := figure.PromptCost.String(); got != prompt {
		t.Errorf("%s: input cost %s, want %s", figure.Model, got, prompt)
	}
	if got := figure.UncachedEquivalent.String(); got != equivalent {
		t.Errorf("%s: uncached equivalent %s, want %s", figure.Model, got, equivalent)
	}
}

func fixedOrNone(figure *decimal.Decimal) string {
	if figure == nil {
		return "none"
	}
	return figure.Fixed(4)
}

// TestCacheFiguresOfAMeasuredRun reads the recorded claude-code-action run the
// demo embeds. On claude-opus-5-5 it read 28767 tokens from the cache, wrote
// 5959 for 5 minutes and sent 4 uncached, so 34730 input tokens. Its input
// cost 4 × 4 + 28767 × 0.20 + 5959 × 5 = 35564.4 per million, USD 0.0355644,
// and as uncached input 34730 × 4 = 138920 per million, USD 0.13892.
func TestCacheFiguresOfAMeasuredRun(t *testing.T) {
	data, err := os.ReadFile(demoRows)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := ReadRows(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	opus := figureOf(t, ledger.Cache, "claude-opus-5-5")
	// 1 − 35564.4 / 138920 = 103355.6 / 138920.
	assertFigure(t, opus, CacheFigured, ratio("28767", "34730"), ratio("103355.6", "138920"), "0.0355644", "0.13892")
	if hit, efficiency := Percent(*opus.HitRate), Percent(*opus.Efficiency); hit != "82.8%" || efficiency != "74.4%" {
		t.Errorf("drawn as %s and %s", hit, efficiency)
	}
	// Haiku read and wrote nothing: 1200 uncached tokens, the same cost
	// either way.
	haiku := figureOf(t, ledger.Cache, "claude-haiku-5-5")
	assertFigure(t, haiku, CacheFigured, "0.0000", "0.0000", "0.00012", "0.00012")
	if lines := cacheLines(ledger.Cache); len(lines) != 1 || lines[0].Model != "claude-opus-5-5" {
		t.Errorf("a line for %+v; haiku's USD 0.00012 is under 1%% of USD 0.0356764", lines)
	}
}

// TestCacheFiguresOfASubscriptionRun reads a run on a subscription, priced
// list-equivalent. On claude-haiku-5-5, at 0.1 uncached, 0.01 a read, 0.125 a
// 5-minute and 0.2 a 1-hour write per million: 8 uncached, 15605 read, 3495
// and 4450 written, so 23558 input tokens. The input cost 0.8 + 156.05 +
// 436.875 + 890 = 1483.725 per million, and as uncached input 2355.8.
func TestCacheFiguresOfASubscriptionRun(t *testing.T) {
	haiku := oneFigure(t, cachedLedger(t))
	if haiku.Basis != string(focus.ListEquivalent) {
		t.Fatalf("basis %s", haiku.Basis)
	}
	// 1 − 1483.725 / 2355.8 = 872.075 / 2355.8.
	assertFigure(t, haiku, CacheFigured, ratio("15605", "23558"), ratio("872.075", "2355.8"), "0.001483725", "0.0023558")
	want := "Prompt cache, `claude-haiku-5-5`: hit rate 66.2%, cost efficiency 37.0% at list prices (List-equivalent, not billed, catalog `0.4.6`)."
	if line := cacheLine(haiku, false, true); line != want {
		t.Errorf("line\n%s\nwant\n%s", line, want)
	}
}

// TestCacheFiguresOfAnAssumedLifetime holds a run whose agent did not state
// how long its cache writes last, so the adapter's rule priced them at 5
// minutes. 2000 uncached, 30000 read, 8000 written: 40000 input tokens. The
// input cost 2000 × 4 + 30000 × 0.20 + 8000 × 5 = 54000 per million, and as
// uncached input 160000.
func TestCacheFiguresOfAnAssumedLifetime(t *testing.T) {
	written := opusRow("cache_write_5m", 8000)
	written.assumed = "5m"
	figure := oneFigure(t, inputLedger(t, opusRow("input_uncached", 2000), opusRow("cache_read", 30000), written))
	// 1 − 54000 / 160000 = 106000 / 160000 = 0.6625, which is 66.25% and is
	// drawn at one place, half to even, as 66.2%.
	assertFigure(t, figure, CacheFigured, ratio("30000", "40000"), ratio("106000", "160000"), "0.054", "0.16")
	want := "Prompt cache, `claude-opus-5-5`: hit rate 75.0%, cost efficiency 66.2% at list prices, if its cache writes lasted 5 minutes, which the agent did not state (Measured, catalog `0.4.6`)."
	if line := cacheLine(figure, false, true); line != want {
		t.Errorf("line\n%s\nwant\n%s", line, want)
	}
}

// TestCacheFiguresOfACacheThatCostMore holds a run whose 1-hour cache writes
// were read too little to pay for themselves. 500 uncached, 1000 read, 10000
// written for an hour: 11500 input tokens. The input cost 500 × 4 + 1000 ×
// 0.20 + 10000 × 8 = 82200 per million, and as uncached input 46000.
func TestCacheFiguresOfACacheThatCostMore(t *testing.T) {
	figure := oneFigure(t, inputLedger(t, opusRow("input_uncached", 500), opusRow("cache_read", 1000), opusRow("cache_write_1h", 10000)))
	// 1 − 82200 / 46000 = −(36200 / 46000) = −0.78695…
	assertFigure(t, figure, CacheFigured, ratio("1000", "11500"), "-"+ratio("36200", "46000"), "0.0822", "0.046")
	want := "Prompt cache, `claude-opus-5-5`: hit rate 8.7%, cost efficiency −78.7% at list prices. The cache writes cost more than the cache reads saved (Measured, catalog `0.4.6`)."
	if line := cacheLine(figure, false, true); line != want {
		t.Errorf("line\n%s\nwant\n%s", line, want)
	}
}

// TestAModelTheCatalogPricesNoCacheForStatesNone holds gpt-5.5-pro, whose
// sheet prices no cache read or write. A run on it read nothing from a cache
// because there is none, which is not a hit rate of 0%.
func TestAModelTheCatalogPricesNoCacheForStatesNone(t *testing.T) {
	row := inputRow{model: "gpt-5.5-pro", class: "input_uncached", unit: "30.00", basis: "measured", tokens: 9000, tier: "to-272000"}
	figure := oneFigure(t, inputLedger(t, row))
	assertFigure(t, figure, CacheNoPrices, "none", "none", "0.27", "0")
	line := cacheLine(figure, false, true)
	if want := "Prompt cache, `gpt-5.5-pro`: none. Catalog `0.4.6` prices no prompt cache for this model."; line != want {
		t.Errorf("line\n%s\nwant\n%s", line, want)
	}
	cell := cacheRowOf(figure, true)
	for _, text := range []string{line, cell.HitRate, cell.Efficiency} {
		if strings.Contains(text, "0%") || strings.Contains(text, "0.0") {
			t.Errorf("states a zero: %q", text)
		}
	}
	// Opus prices a cache, so the same uncached input on it is a cache that
	// read nothing.
	opus := oneFigure(t, inputLedger(t, opusRow("input_uncached", 9000)))
	assertFigure(t, opus, CacheFigured, "0.0000", "0.0000", "0.036", "0.036")
}

// TestCacheRowsThatStateNoUncachedPriceStateTheHitRateAlone reads rows a
// release before the tag wrote: the hit rate counts tokens, and the
// efficiency needs the uncached price no row states. On claude-sonnet-5-5,
// 28899 read of 28899 + 6341 + 4 = 35244.
func TestCacheRowsThatStateNoUncachedPriceStateTheHitRateAlone(t *testing.T) {
	file, err := os.Open("testdata/subscription-rows.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	ledger, err := ReadRows(file)
	if err != nil {
		t.Fatal(err)
	}
	sonnet := figureOf(t, ledger.Cache, "claude-sonnet-5-5")
	assertFigure(t, sonnet, CacheUnpriced, ratio("28899", "35244"), "none", "0.0282619", "0")
	want := "Prompt cache, `claude-sonnet-5-5`: hit rate 82.0%. No cost efficiency: 4 cache rows state no uncached price, so the uncached cost is unknown (List-equivalent, not billed, catalog `0.3.0`)."
	if line := cacheLine(sonnet, false, true); line != want {
		t.Errorf("line\n%s\nwant\n%s", line, want)
	}
}

// TestAWithheldCacheFigureStatesTheHitRateAlone: the hit rate counts tokens,
// so it shows; the efficiency is a ratio of amounts, so it is withheld with
// them, and so is every token count and amount in the object.
func TestAWithheldCacheFigureStatesTheHitRateAlone(t *testing.T) {
	figure := oneFigure(t, inputLedger(t, opusRow("input_uncached", 500), opusRow("cache_read", 1000), opusRow("cache_write_1h", 10000)))
	want := "Prompt cache, `claude-opus-5-5`: hit rate 8.7% (Measured, catalog `0.4.6`)."
	if line := cacheLine(figure, false, false); line != want {
		t.Errorf("line\n%s\nwant\n%s", line, want)
	}
	entry := blockCache([]CacheFigure{figure}, false)[0]
	if entry.HitRate != "0.0870" || entry.CostEfficiency != "" || entry.PromptCost != "" || entry.UncachedEquivalent != "" || entry.Tokens != nil {
		t.Errorf("withheld entry %+v", entry)
	}
	row := cacheRowOf(figure, false)
	if row.Efficiency != "" || row.PromptCost != "" || row.Read != "" {
		t.Errorf("withheld row %+v", row)
	}
}

// TestAnInvalidUncachedPriceRefusesTheRow: a tag a reader cannot take as an
// amount is a row that is not valid, never one priced at zero.
func TestAnInvalidUncachedPriceRefusesTheRow(t *testing.T) {
	for _, value := range []string{`"-4"`, `"4e0"`, `4`, `""`} {
		line := opusRow("cache_read", 1000).line(t)
		line = strings.Replace(line, `"costroid/uncached_unit_price":"4"`, `"costroid/uncached_unit_price":`+value, 1)
		if _, err := ReadRows(strings.NewReader(opusRow("input_uncached", 10).line(t) + "\n" + line)); err == nil {
			t.Errorf("%s: read", value)
		}
	}
}

// TestPercentRoundsOnceMoreHalfToEven draws the stored figure, already four
// places, at one place.
func TestPercentRoundsOnceMoreHalfToEven(t *testing.T) {
	for ratio, want := range map[string]string{
		"0.8283": "82.8%", "0.7440": "74.4%", "-0.7870": "−78.7%", "0.0000": "0.0%",
		"1.0000": "100.0%", "0.1225": "12.2%", "0.1235": "12.4%", "-0.0004": "0.0%",
	} {
		figure := decimal.Decimal{}
		if magnitude, negative := strings.CutPrefix(ratio, "-"); negative {
			figure = figure.Sub(decimal.MustParse(magnitude))
		} else {
			figure = decimal.MustParse(ratio)
		}
		if got := Percent(figure); got != want {
			t.Errorf("%s: %s, want %s", ratio, got, want)
		}
	}
}

// cacheStates are the golden states whose prompt-cache figures are the point:
// a measured run, a run on a subscription, a cache that cost more than it
// saved beside a model the catalog prices no cache for, and rows a release
// before the uncached price wrote. Each other state leaves the figures out.
func cacheStates(t *testing.T) map[string]Input {
	t.Helper()
	measured := realInput(t)
	data, err := os.ReadFile(demoRows)
	if err != nil {
		t.Fatal(err)
	}
	if measured.Ledger, err = ReadRows(strings.NewReader(string(data))); err != nil {
		t.Fatal(err)
	}
	subscription := realInput(t)
	subscription.Ledger = cachedLedger(t)
	costMore := realInput(t)
	costMore.Ledger = inputLedger(t,
		opusRow("input_uncached", 500), opusRow("cache_read", 1000), opusRow("cache_write_1h", 10000),
		inputRow{model: "gpt-5.5-pro", class: "input_uncached", unit: "30.00", basis: "measured", tokens: 9000, tier: "to-272000"},
	)
	unpriced := realInput(t)
	file, err := os.Open("testdata/subscription-rows.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if unpriced.Ledger, err = ReadRows(file); err != nil {
		t.Fatal(err)
	}
	return map[string]Input{
		"prompt-cache-measured": measured, "prompt-cache-measured-withheld": withheld(measured),
		"prompt-cache-subscription": subscription,
		"prompt-cache-cost-more":    costMore, "prompt-cache-cost-more-withheld": withheld(costMore),
		"prompt-cache-unpriced": unpriced,
	}
}

// TestThePromptCachePageWorksTheDemosFigures holds the worked example of
// docs/prompt-cache.md to the figure the demo's recorded run gives on
// claude-opus-5-5: each class's tokens and cost, and each step of both
// figures, as the page writes them.
func TestThePromptCachePageWorksTheDemosFigures(t *testing.T) {
	page, err := os.ReadFile("../../docs/prompt-cache.md")
	if err != nil {
		t.Fatal(err)
	}
	opus := figureOf(t, cacheStates(t)["prompt-cache-measured"].Ledger.Cache, "claude-opus-5-5")
	input := decimal.Decimal{}
	for _, tokens := range opus.Tokens {
		input = input.Add(tokens)
	}
	read := opus.Tokens[focus.CacheRead]
	for _, want := range []string{
		"| Uncached input | " + opus.Tokens[focus.InputUncached].String() + " | 4.00 | USD 0.000016 |",
		"| Cache read | " + read.String() + " | 0.20 | USD 0.0057534 |",
		"| Cache write, 5 minutes | " + opus.Tokens[focus.CacheWrite5m].String() + " | 5.00 | USD 0.029795 |",
		"| All input | " + input.String() + " | | USD " + opus.PromptCost.String() + " |",
		input.String() + " × 4.00 ÷ 1000000 = USD " + opus.UncachedEquivalent.String(),
		read.String() + " ÷ " + input.String() + " = " + opus.HitRate.Fixed(4) + ", shown as " + Percent(*opus.HitRate),
		"1 − " + opus.PromptCost.String() + " ÷ " + opus.UncachedEquivalent.String() + " = " + opus.Efficiency.Fixed(4) + ", shown as " + Percent(*opus.Efficiency),
	} {
		if !strings.Contains(string(page), want) {
			t.Errorf("docs/prompt-cache.md does not hold %q", want)
		}
	}
}
