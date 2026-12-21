package export

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	catalogdata "github.com/Costroid/costroid/catalog"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// pricingReleases are the two catalog releases the tests below price with,
// parsed once per test binary, on first use. Anthropic's fallback for output
// is 75 per million tokens in 0.3.0 and 80 in 0.4.6, and both releases hold
// its data-residency multiplier of 1.1 in the region us. OpenAI's
// gpt-6-rosalind output, up to 272,000 input tokens, is 75 in 0.3.0 and 50 in
// 0.4.6 under one id, which 0.4.3 changed in place.
var pricingReleases = sync.OnceValues(func() (map[string]*catalog.Catalog, error) {
	releases := map[string]*catalog.Catalog{}
	for _, version := range []string{"0.3.0", "0.4.6"} {
		sheets, err := fs.Sub(catalogdata.Sheets, version)
		if err != nil {
			return nil, err
		}
		if releases[version], err = catalog.Parse(version, sheets); err != nil {
			return nil, err
		}
	}
	return releases, nil
})

// pricedAt is the instant every request below starts, unless it states its own.
var pricedAt = time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)

// request is one token class of one request, priced as a run prices it.
type request struct {
	id, provider, model, tier, region, version, credential string
	// reported is the name the agent reported, when the repository's
	// prices.models priced it as model; empty when the two are one.
	reported string
	class    focus.TokenClass
	at       time.Time
}

// unnamedOutput is Anthropic output of a model the catalog never names, so the
// fallback tier prices it: 80 per million tokens in catalog 0.4.6.
var unnamedOutput = request{
	id: "req-fallback-a", provider: "anthropic", model: "example-model-a", tier: "standard",
	version: "0.4.6", class: focus.Output, at: pricedAt,
}

// namedOutsideItsTier is a model catalog 0.4.6 prices, in a service tier it
// does not, so the fallback tier prices it too. The sheet's multiplier for the
// region us names its models and leaves this one out, so in us its fallback
// price is not multiplied, where an unnamed model's is.
var namedOutsideItsTier = request{
	id: "req-fallback-named", provider: "anthropic", model: "claude-haiku-4-5-20251001", tier: "example-tier",
	version: "0.4.6", class: focus.Output, at: pricedAt,
}

// with is the request with one field changed.
func (r request) with(change func(*request)) request {
	change(&r)
	return r
}

// pricedRow is the row a run writes of one request: the price the catalog
// release answers, the notes a run adds, and the row focus.NewRow builds.
func pricedRow(t *testing.T, r request) map[string]any {
	t.Helper()
	releases, err := pricingReleases()
	if err != nil {
		t.Fatal(err)
	}
	prices := releases[r.version]
	price, err := prices.Lookup(catalog.Query{
		Provider: r.provider, Model: r.model, Class: r.class, ServiceTier: r.tier, Region: r.region, At: r.at,
	})
	if err != nil {
		t.Fatal(err)
	}
	provider, err := prices.ServiceProviderName(r.provider)
	if err != nil {
		t.Fatal(err)
	}
	var notes []string
	tagged := r.model
	if r.reported != "" {
		notes, tagged = append(notes, focus.MappedNote(r.model)), r.reported
	}
	if price.Fallback {
		notes = append(notes, price.FallbackNote())
	}
	if price.ResidencyMultiplier != nil {
		notes = append(notes, focus.ResidencyNote(*price.ResidencyMultiplier, r.region))
	}
	written := focus.NewRow(focus.Charge{
		RowID: focus.RowIdentity(r.id, r.class), Provider: r.provider, ServiceProviderName: provider,
		Model: r.model, Class: r.class, Tokens: 250000, Start: r.at, End: r.at.Add(time.Second),
		Account: "org-example-0001", Credential: r.credential, Region: r.region, ServiceTier: r.tier,
		CatalogVersion: prices.Version(), Basis: focus.Measured, Notes: notes,
		Price: &focus.Price{SkuPriceID: price.SkuPriceID, PricingUnit: price.PricingUnit, ListUnitPrice: price.ListUnitPrice},
		Tags:  map[string]string{focus.TagModel: tagged, focus.TagCostBasis: string(focus.Measured)},
	})
	var encoded bytes.Buffer
	if err := focus.NewWriter(&encoded).Write(written); err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

// pricedRows are the rows of the requests, in order.
func pricedRows(t *testing.T, requests ...request) []map[string]any {
	t.Helper()
	rows := make([]map[string]any, len(requests))
	for i, r := range requests {
		rows[i] = pricedRow(t, r)
	}
	return rows
}

// focus15Data is the data file of the FOCUS 1.5 export of the rows.
func focus15Data(t *testing.T, rows []map[string]any) []byte {
	t.Helper()
	return focus15File(t, write(t, Focus15, encodeLines(t, rows)))["data/cost-and-usage.csv"].Body
}

// skuPriceIDFaults reads a FOCUS file whole and names each SkuPriceId that
// breaks what FOCUS 1.5 asks of every one, in
// specification/datasets/cost_and_usage/columns/skupriceid.md at the tag v1.5
// (commit 09d09ab07fbbb098eea09452222154c5d14eb407): one parent SkuId (line
// 22) and one PricingUnit (line 23) for a ServiceProviderName; one
// ListUnitPrice for a ServiceProviderName, BillingCurrency and
// ChargePeriodStart (line 31); and one ContractedUnitPrice for those and a
// BillingAccountId (line 32), whose contract no row states. Two prices that
// are one number are one price.
func skuPriceIDFaults(t *testing.T, body []byte) []string {
	t.Helper()
	header, records := parsedCSV(t, body)
	first := map[string][]string{}
	var faults []string
	for _, record := range records {
		cell := func(column string) string { return cellOf(t, header, record, column) }
		id, provider, currency, start := cell("SkuPriceId"), cell("ServiceProviderName"), cell("BillingCurrency"), cell("ChargePeriodStart")
		for _, rule := range []struct{ column, key string }{
			{"SkuId", provider},
			{"PricingUnit", provider},
			{"ListUnitPrice", provider + " " + currency + " " + start},
			{"ContractedUnitPrice", provider + " " + currency + " " + start + " " + cell("BillingAccountId")},
		} {
			key := strings.Join([]string{id, rule.column, rule.key}, " | ")
			value := cell(rule.column)
			seen, known := first[key]
			if !known {
				first[key] = []string{value}
				continue
			}
			if !sameValue(t, rule.column, seen[0], value) && !slices.Contains(seen, value) {
				first[key] = append(seen, value)
				faults = append(faults, fmt.Sprintf("SkuPriceId %q has %s %q and %q for %s", id, rule.column, seen[0], value, rule.key))
			}
		}
	}
	return faults
}

// sameValue compares two cells of a column, a price as a number.
func sameValue(t *testing.T, column, a, b string) bool {
	t.Helper()
	if !strings.HasSuffix(column, "UnitPrice") || a == "" || b == "" {
		return a == b
	}
	return decimal.MustParse(a).Cmp(decimal.MustParse(b)) == 0
}

// TestNoSkuPriceIdInAFocus15FileHasTwoParentsOrTwoPrices reads the whole FOCUS
// 1.5 file of each set of rows and finds no SkuPriceId with two parent SkuIds,
// two PricingUnits, or two unit prices at one ChargePeriodStart: fallback rows
// of two models; the same in a region with a data-residency multiplier, with a
// model whose name ends as that region's does; fallback rows of two catalog
// releases whose fallbacks differ, at two starts; the format's example rows;
// and all of them in one file. Two releases at one start are the departure
// TestTwoReleasesPricingOneInstantCanGiveOneIdTwoPrices states. The rows file of each set but the example rows breaks the rule
// under the catalog's own ids, so the sets hold what the file's ids cure.
func TestNoSkuPriceIdInAFocus15FileHasTwoParentsOrTwoPrices(t *testing.T) {
	modelB := unnamedOutput.with(func(r *request) { r.id, r.model = "req-fallback-b", "example-model-b" })
	inUS := func(r request) request {
		return r.with(func(r *request) { r.id, r.region = r.id+"-us", "us" })
	}
	sets := map[string][]map[string]any{
		"two models at one fallback": pricedRows(t, unnamedOutput, modelB),
		"a residency multiplier": pricedRows(t, unnamedOutput, inUS(unnamedOutput), inUS(modelB),
			namedOutsideItsTier, inUS(namedOutsideItsTier),
			unnamedOutput.with(func(r *request) { r.id, r.model = "req-fallback-colon", "example-model-a:us" })),
		"two catalog releases at two starts": pricedRows(t, unnamedOutput, modelB,
			unnamedOutput.with(func(r *request) { r.id, r.version, r.at = "req-fallback-earlier", "0.3.0", pricedAt.Add(-time.Hour) })),
	}
	every := slices.Concat(slices.Collect(maps.Values(sets))...)
	for name, rows := range sets {
		if faults := skuPriceIDFaults(t, write(t, FocusCSV, encodeLines(t, rows)).Files[0].Body); len(faults) == 0 {
			t.Errorf("%s: the rows file breaks no rule under the catalog's ids, so the set proves nothing", name)
		}
	}
	sets["the example rows"] = exampleLines(t)
	sets["every set in one file"] = slices.Concat(every, exampleLines(t), mappedAliases(t))
	for name, rows := range sets {
		for _, fault := range skuPriceIDFaults(t, focus15Data(t, rows)) {
			t.Errorf("%s: %s", name, fault)
		}
	}
}

// mappedAliases are the rows of two names a repository's prices.models prices
// as claude-haiku-5-5, beside a row of claude-haiku-5-5 itself: one class at
// one tier, so the three share one SkuPriceId.
func mappedAliases(t *testing.T) []map[string]any {
	t.Helper()
	haiku := request{
		id: "req-haiku", provider: "anthropic", model: "claude-haiku-5-5", tier: "standard",
		version: "0.4.6", class: focus.Output, at: pricedAt,
	}
	return pricedRows(t, haiku,
		haiku.with(func(r *request) { r.id, r.reported = "req-alias-a", "corp-haiku" }),
		haiku.with(func(r *request) { r.id, r.reported = "req-alias-b", "team_haiku@v1" }))
}

// TestAMappedRowsFocus15ModelIdIsTheModelItIsPricedAs writes the FOCUS 1.5
// file of two names prices.models prices as claude-haiku-5-5, beside a row of
// that model. The three rows share one SkuPriceId, and its SkuPriceDetails
// name one ModelId, claude-haiku-5-5, on each, while each row's Tags keep the
// name its agent reported.
func TestAMappedRowsFocus15ModelIdIsTheModelItIsPricedAs(t *testing.T) {
	header, records := parsedCSV(t, focus15Data(t, mappedAliases(t)))
	if len(records) != 3 {
		t.Fatalf("%d records", len(records))
	}
	ids, models := map[string]bool{}, map[string]bool{}
	var reported []string
	for _, record := range records {
		ids[cellOf(t, header, record, "SkuPriceId")] = true
		var details struct{ ModelId string }
		if err := json.Unmarshal([]byte(cellOf(t, header, record, "SkuPriceDetails")), &details); err != nil {
			t.Fatal(err)
		}
		models[details.ModelId] = true
		var tags map[string]string
		if err := json.Unmarshal([]byte(cellOf(t, header, record, "Tags")), &tags); err != nil {
			t.Fatal(err)
		}
		reported = append(reported, tags[focus.TagModel])
	}
	if len(ids) != 1 || !maps.Equal(models, map[string]bool{"claude-haiku-5-5": true}) {
		t.Errorf("SkuPriceIds %v name the ModelIds %v", slices.Collect(maps.Keys(ids)), slices.Collect(maps.Keys(models)))
	}
	slices.Sort(reported)
	if !slices.Equal(reported, []string{"claude-haiku-5-5", "corp-haiku", "team_haiku@v1"}) {
		t.Errorf("the rows' costroid/model read %v", reported)
	}
}

// changedInPlace counts, for each embedded catalog release, the unit-price
// ids whose price differs from the release before it.
func changedInPlace(t *testing.T) map[string]int {
	t.Helper()
	versions, err := fs.Glob(catalogdata.Sheets, "*")
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(versions, func(a, b string) int {
		var x, y [3]int
		fmt.Sscanf(a, "%d.%d.%d", &x[0], &x[1], &x[2])
		fmt.Sscanf(b, "%d.%d.%d", &y[0], &y[1], &y[2])
		return slices.Compare(x[:], y[:])
	})
	changed := map[string]int{}
	var before map[string]decimal.Decimal
	for _, version := range versions {
		prices := map[string]decimal.Decimal{}
		sheets, err := fs.Glob(catalogdata.Sheets, version+"/*.json")
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range sheets {
			data, err := fs.ReadFile(catalogdata.Sheets, name)
			if err != nil {
				t.Fatal(err)
			}
			var sheet struct {
				Rows []struct{ RowType, SkuPriceId, ListUnitPrice string } `json:"rows"`
			}
			if err := json.Unmarshal(data, &sheet); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			for _, r := range sheet.Rows {
				if r.RowType != "unit_price" {
					continue
				}
				prices[r.SkuPriceId] = decimal.MustParse(r.ListUnitPrice)
				if earlier, held := before[r.SkuPriceId]; held && earlier.Cmp(prices[r.SkuPriceId]) != 0 {
					changed[version]++
				}
			}
		}
		before = prices
	}
	return changed
}

// TestTwoReleasesPricingOneInstantCanGiveOneIdTwoPrices states a departure of
// the FOCUS 1.5 file as it is. FOCUS 1.5 asks of a SkuPriceId one
// ListUnitPrice for a ServiceProviderName, BillingCurrency and
// ChargePeriodStart (skupriceid.md, line 31, tag v1.5). Where two catalog
// releases priced rows of one start, an id whose price moved between their
// catalogs holds two there: a fallback's id, and an id an earlier catalog
// changed in place. Each row names the catalog that priced it in
// x_CostroidCatalogVersion, and the rows of either release alone break nothing.
// Of the embedded releases, 0.4.3 changed 10 ids' prices in place and 0.4.4
// changed 3, and no other release changed one, as the export page says.
func TestTwoReleasesPricingOneInstantCanGiveOneIdTwoPrices(t *testing.T) {
	if changed := changedInPlace(t); fmt.Sprint(changed) != fmt.Sprint(map[string]int{"0.4.3": 10, "0.4.4": 3}) {
		t.Errorf("the releases that changed an id's price in place, and how many: %v", changed)
	}
	rosalind := request{
		id: "req-rosalind", provider: "openai", model: "gpt-6-rosalind", tier: "standard",
		version: "0.4.6", class: focus.Output, at: pricedAt,
	}
	earlier := func(r request) request {
		return r.with(func(r *request) { r.id, r.version = r.id+"-earlier", "0.3.0" })
	}
	releases := map[string][]map[string]any{
		"0.3.0": pricedRows(t, earlier(unnamedOutput), earlier(rosalind)),
		"0.4.6": pricedRows(t, unnamedOutput, rosalind),
	}
	for version, rows := range releases {
		for _, fault := range skuPriceIDFaults(t, focus15Data(t, rows)) {
			t.Errorf("catalog %s alone: %s", version, fault)
		}
	}
	header, records := parsedCSV(t, focus15Data(t, slices.Concat(releases["0.3.0"], releases["0.4.6"])))
	prices := map[string][]string{}
	for _, record := range records {
		id := cellOf(t, header, record, "SkuPriceId")
		prices[id] = append(prices[id], cellOf(t, header, record, "x_CostroidCatalogVersion")+" at "+cellOf(t, header, record, "ListUnitPrice"))
	}
	want := map[string][]string{
		"anthropic:fallback:output:global:example-model-a":       {"0.3.0 at 75", "0.4.6 at 80"},
		"openai:gpt-6-rosalind:global:standard:to-272000:output": {"0.3.0 at 75", "0.4.6 at 50"},
	}
	if fmt.Sprint(prices) != fmt.Sprint(want) {
		t.Errorf("at %s the file holds %v, want %v", pricedAt.Format(time.RFC3339), prices, want)
	}
}

// TestAFallbackRowsDerivedIdNamesWhatDecidesItsPrice holds each part of a
// fallback row's id in the FOCUS 1.5 file, with a row that differs from the
// first in that part alone: the catalog's id, which names the provider and the
// class; the region, global where the row states none; and the model, last. Rows that differ in what does not decide a fallback
// price, a service tier, a day or a credential, keep the first row's id. A
// model whose name holds a colon keeps an id of its own. A row with the
// fallback's note and no catalog version keeps the id it states, and one with
// no SkuPriceId is given none. The export page's example is the region's row.
func TestAFallbackRowsDerivedIdNamesWhatDecidesItsPrice(t *testing.T) {
	const pageExample = "anthropic:fallback:output:us:example-model-a"
	cases := []struct {
		part  string
		from  request
		id    string
		price string
	}{
		{"the first row", unnamedOutput, "anthropic:fallback:output:global:example-model-a", "80"},
		{"the class", unnamedOutput.with(func(r *request) { r.class = focus.InputUncached }),
			"anthropic:fallback:input_uncached:global:example-model-a", "16"},
		{"the provider", unnamedOutput.with(func(r *request) { r.provider = "openai" }),
			"openai:fallback:output:global:example-model-a", "600"},
		{"the region", unnamedOutput.with(func(r *request) { r.region = "us" }), pageExample, "88"},
		{"the model", unnamedOutput.with(func(r *request) { r.model = "example-model-b" }),
			"anthropic:fallback:output:global:example-model-b", "80"},
		{"a model the region's multiplier leaves out", namedOutsideItsTier.with(func(r *request) { r.region = "us" }),
			"anthropic:fallback:output:us:claude-haiku-4-5-20251001", "80"},
		{"a model whose name holds a colon", unnamedOutput.with(func(r *request) { r.model = "example-model-a:us" }),
			"anthropic:fallback:output:global:example-model-a:us", "80"},
		{"an earlier version's price", unnamedOutput.with(func(r *request) { r.model = "claude-opus-5-6" }),
			"anthropic:claude-opus-5-5:global:standard:all:output:global:claude-opus-5-6", "20"},
		{"a service tier", unnamedOutput.with(func(r *request) { r.tier = "batch" }),
			"anthropic:fallback:output:global:example-model-a", "80"},
		{"a day", unnamedOutput.with(func(r *request) { r.at = pricedAt.AddDate(0, 0, 3) }),
			"anthropic:fallback:output:global:example-model-a", "80"},
		{"a credential", unnamedOutput.with(func(r *request) { r.credential = "workspace-ci" }),
			"anthropic:fallback:output:global:example-model-a", "80"},
	}
	requests := make([]request, len(cases))
	for i, c := range cases {
		requests[i] = c.from.with(func(r *request) { r.id = fmt.Sprintf("req-part-%d", i) })
	}
	header, records := parsedCSV(t, focus15Data(t, pricedRows(t, requests...)))
	if len(records) != len(cases) {
		t.Fatalf("%d rows, want %d", len(records), len(cases))
	}
	for i, c := range cases {
		id, price := cellOf(t, header, records[i], "SkuPriceId"), cellOf(t, header, records[i], "ListUnitPrice")
		if id != c.id || decimal.MustParse(price).Cmp(decimal.MustParse(c.price)) != 0 {
			t.Errorf("%s: SkuPriceId %q at %s, want %q at %s", c.part, id, price, c.id, c.price)
		}
	}
	if page := readFile(t, filepath.Join("..", "..", "docs", "export.md")); !bytes.Contains(page, []byte("`"+pageExample+"`")) {
		t.Errorf("docs/export.md does not give %s as its example", pageExample)
	}
	unpriced := exampleLines(t)[9]
	unpriced["ChargeDescription"] = unpriced["ChargeDescription"].(string) + "; " + focus.NoteFallback
	unstated := pricedRow(t, unnamedOutput)
	unstated["SkuPriceId"] = nil
	header, records = parsedCSV(t, focus15Data(t, []map[string]any{unpriced, unstated}))
	for i, want := range []any{unpriced["SkuPriceId"], ""} {
		if id := cellOf(t, header, records[i], "SkuPriceId"); id != want {
			t.Errorf("a row with the fallback's note and no catalog version or no SkuPriceId: SkuPriceId %q, want %q", id, want)
		}
	}
}

// TestAFallbackRowKeepsItsCatalogIdReadable holds the custom property that
// joins a fallback row of the FOCUS 1.5 file back to its sheet:
// x_CatalogSkuPriceId is the id the rows file states, and a row the catalog
// priced by its own row states none. Each charge of one SkuPriceId states the
// same SkuPriceDetails, which FOCUS 1.5 asks of the column (skupricedetails.md,
// line 7, tag v1.5), and each custom key opens with "x_" (line 40).
func TestAFallbackRowKeepsItsCatalogIdReadable(t *testing.T) {
	priced := namedOutsideItsTier.with(func(r *request) { r.id, r.tier = "req-priced", "standard" })
	rows := pricedRows(t, unnamedOutput,
		unnamedOutput.with(func(r *request) { r.id, r.at = "req-fallback-later", pricedAt.Add(time.Hour) }),
		unnamedOutput.with(func(r *request) { r.id, r.tier, r.credential = "req-fallback-batch", "batch", "workspace-ci" }),
		unnamedOutput.with(func(r *request) { r.id, r.model = "req-fallback-b", "example-model-b" }),
		unnamedOutput.with(func(r *request) { r.id, r.class = "req-fallback-read", focus.CacheRead }),
		priced)
	source := sourceRows(rows)
	header, records := parsedCSV(t, focus15Data(t, rows))
	details := map[string]string{}
	for i, record := range records {
		from := source[cellOf(t, header, record, "x_CostroidRowId")]
		id, cell := cellOf(t, header, record, "SkuPriceId"), cellOf(t, header, record, "SkuPriceDetails")
		var properties map[string]string
		if err := json.Unmarshal([]byte(cell), &properties); err != nil {
			t.Fatalf("row %d: SkuPriceDetails %q: %v", i+1, cell, err)
		}
		for key := range properties {
			if !customColumn.MatchString(key) && !slices.Contains([]string{"ModelId", "TokenCacheAction", "TokenDirection"}, key) {
				t.Errorf("row %d: SkuPriceDetails holds %s, neither a FOCUS property nor a custom one", i+1, key)
			}
		}
		stated := from["SkuPriceId"].(string)
		switch catalogID, kept := properties["x_CatalogSkuPriceId"]; {
		case strings.Contains(stated, ":fallback:") && (catalogID != stated || id == stated):
			t.Errorf("row %d: SkuPriceId %q keeps %q of the rows file's %q", i+1, id, catalogID, stated)
		case !strings.Contains(stated, ":fallback:") && (kept || id != stated):
			t.Errorf("row %d: the catalog priced it by its own row, %q, and the file states %q and %s", i+1, stated, id, cell)
		}
		if first, seen := details[id]; seen && first != cell {
			t.Errorf("SkuPriceId %q states %s on one charge and %s on another", id, first, cell)
		}
		details[id] = cell
	}
	want := `{"ModelId":"example-model-a","TokenDirection":"Output","x_CatalogSkuPriceId":"anthropic:fallback:output"}`
	if got := details["anthropic:fallback:output:global:example-model-a"]; got != want {
		t.Errorf("the first row's SkuPriceDetails are %s, want %s", got, want)
	}
	if len(details) != 4 {
		t.Errorf("%d SkuPriceIds, want 4: %v", len(details), slices.Sorted(maps.Keys(details)))
	}
}

// TestOnlyTheFocus15FileDerivesAFallbackId writes fallback rows in every other
// format and finds the catalog's id wherever a file holds SkuPriceId, and no
// id the FOCUS 1.5 file makes and no x_CatalogSkuPriceId in any file. The
// rows the export read are as they were.
func TestOnlyTheFocus15FileDerivesAFallbackId(t *testing.T) {
	rows := encodeLines(t, pricedRows(t, unnamedOutput,
		unnamedOutput.with(func(r *request) { r.id, r.model = "req-fallback-b", "example-model-b" }),
		unnamedOutput.with(func(r *request) { r.id, r.region = "req-fallback-us", "us" })))
	read := bytes.Clone(rows)
	if !bytes.Contains(focus15File(t, write(t, Focus15, rows))["data/cost-and-usage.csv"].Body, []byte("anthropic:fallback:output:us:example-model-a")) {
		t.Fatal("the FOCUS 1.5 file makes no id of its own, so this test proves nothing")
	}
	for _, format := range Formats {
		if format == Focus15 {
			continue
		}
		written := write(t, format, rows)
		holders := 0
		for _, file := range written.Files {
			body := file.Body
			if strings.HasSuffix(file.Name, ".gz") {
				body = gunzipped(t, body)
			}
			if bytes.Contains(body, []byte("anthropic:fallback:output:")) || bytes.Contains(body, []byte("x_CatalogSkuPriceId")) {
				t.Errorf("%s %s holds an id the FOCUS 1.5 file makes", format, file.Name)
			}
			if !strings.HasSuffix(file.Name, ".csv") && !strings.HasSuffix(file.Name, ".csv.gz") && file.Name != "" {
				continue
			}
			header, records := parsedCSV(t, body)
			if !slices.Contains(header, "SkuPriceId") {
				continue
			}
			holders++
			for i, record := range records {
				if id := cellOf(t, header, record, "SkuPriceId"); id != "anthropic:fallback:output" {
					t.Errorf("%s %s row %d: SkuPriceId %q, want the catalog's", format, file.Name, i+1, id)
				}
			}
		}
		if slices.Contains([]Format{FocusCSV, Cloudability, Ternary}, format) && holders == 0 {
			t.Errorf("%s holds no SkuPriceId", format)
		}
	}
	if !bytes.Equal(rows, read) {
		t.Error("the export changed the rows it read")
	}
}
