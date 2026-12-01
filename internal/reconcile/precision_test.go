package reconcile

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
)

// The days these tests reconcile: one on which Anthropic's cost report rounds
// to USD 0.000001, and the day before that began.
const (
	roundedDay   = "2026-11-24"
	unroundedDay = "2026-11-22"
)

// A small Haiku 5.5 day, written for these tests. At list price it costs
// 0.00059455 USD: 7 uncached input tokens at 0.1 per million, 1260 cache
// reads at 0.01, 3002 five-minute cache writes at 0.125 and 412 output tokens
// at 0.5.
var smallDay = []struct {
	class     focus.TokenClass
	tokenType string
	tokens    int64
	list      string
}{
	{focus.InputUncached, "uncached_input_tokens", 7, "0.0000007"},
	{focus.CacheRead, "cache_read_input_tokens", 1260, "0.0000126"},
	{focus.CacheWrite5m, "cache_creation.ephemeral_5m_input_tokens", 3002, "0.00037525"},
	{focus.Output, "output_tokens", 412, "0.000206"},
}

// The small day's cost report in cents, line by line: exactly, as a report
// writes it to six places, and rounded to 0.0001 cents, as Anthropic's report
// writes it from 2026-11-23, with the last two places zero.
var (
	writtenCents = map[focus.TokenClass]string{focus.InputUncached: "0.000070", focus.CacheRead: "0.001260", focus.CacheWrite5m: "0.037525", focus.Output: "0.020600"}
	roundedCents = map[focus.TokenClass]string{focus.InputUncached: "0.000100", focus.CacheRead: "0.001300", focus.CacheWrite5m: "0.037500", focus.Output: "0.020600"}
)

// with is a cost report with one line changed.
func with(cents map[focus.TokenClass]string, class focus.TokenClass, figure string) map[focus.TokenClass]string {
	changed := map[focus.TokenClass]string{}
	for each, amount := range cents {
		changed[each] = amount
	}
	changed[class] = figure
	return changed
}

// reconcileSmallDay reconciles the small day on date against a cost report
// that states cents.
func reconcileSmallDay(t *testing.T, date string, cents map[focus.TokenClass]string) Result {
	t.Helper()
	var rows []string
	usage := map[string]any{"cache_creation": map[string]int64{"ephemeral_1h_input_tokens": 0}}
	var costs []map[string]any
	at := date + "T00:00:00Z"
	group := map[string]any{"api_key_id": anthropicID, "model": haiku, "service_tier": "standard", "inference_geo": "global", "speed": "standard"}
	for _, line := range smallDay {
		ledger := row{
			provider: "Anthropic", model: haiku, class: line.class, tokens: line.tokens, list: line.list,
			credential: anthropicID, day: date, basis: focus.Measured,
			skuPrice: "anthropic:claude-haiku-5-5:global:standard:to-100000:" + string(line.class),
		}
		rows = append(rows, ledger.line(t))
		if line.class == focus.CacheWrite5m {
			usage["cache_creation"].(map[string]int64)["ephemeral_5m_input_tokens"] = line.tokens
		} else {
			usage[line.tokenType] = line.tokens
		}
		split := map[string]any{"cost_type": "tokens", "token_type": line.tokenType}
		for key, value := range group {
			split[key] = value
		}
		costs = append(costs, map[string]any{"starting_at": at, "group": split, "cost": map[string]any{"currency": "USD", "amount": cents[line.class], "list_amount": cents[line.class]}})
	}
	pages := map[string][]map[string]any{
		"/analytics/usage": {{"starting_at": at, "group": group, "usage": usage}},
		"/analytics/cost":  costs,
	}
	refreshed := parseDay(date).AddDate(0, 0, 2).Format(time.RFC3339)
	provider := NewAnthropic(doerFunc(func(request *http.Request) (*http.Response, error) {
		for route, data := range pages {
			if strings.HasSuffix(request.URL.Path, route) {
				page, err := json.Marshal(map[string]any{"data": data, "has_more": false, "next_page": nil, "data_refreshed_at": refreshed})
				if err != nil {
					return nil, err
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(page)))}, nil
			}
		}
		t.Fatalf("no page for %s", request.URL.Path)
		return nil, nil
	}), sampleKey)
	days, err := ParseRange(date, date)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := ReadLedger(strings.NewReader(strings.Join(rows, "\n")), days, "")
	if err != nil {
		t.Fatal(err)
	}
	pinned, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	result, err := Reconcile(context.Background(), ledger, Options{Range: days, Now: parseDay(date).AddDate(0, 0, 3), Catalog: pinned, Providers: []Provider{provider}})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func classDollars(t *testing.T, row Row, class focus.TokenClass) ClassDollars {
	t.Helper()
	index := slices.IndexFunc(row.Dollars.Classes, func(check ClassDollars) bool { return check.Class == class })
	if index < 0 {
		t.Fatalf("no %s dollars in %+v", class, row.Dollars.Classes)
	}
	return row.Dollars.Classes[index]
}

// TestARoundedReportIsComparedAtItsPrecision reconciles the small day in both
// forms. Written exactly, every price matches at the last digit written, and
// no line names a precision. Rounded to USD 0.000001, the same day's prices
// match at that unit, and the two classes whose rounding moves them past 1%
// are held by it, each named with its rounding.
func TestARoundedReportIsComparedAtItsPrecision(t *testing.T) {
	written := reconcileSmallDay(t, roundedDay, writtenCents)
	exact := only(t, written)
	if exact.State != Matched || len(exact.Prices) != 4 {
		t.Fatalf("written exactly: state %s, prices %+v, notes %q", exact.State, exact.Prices, exact.Notes)
	}
	if rounding := exact.Rounding(); rounding.Precision != (Precision{Places: 8}) || len(rounding.Classes) != 0 {
		t.Errorf("written exactly: rounding %+v, want USD 0.00000001 and no class held by it", rounding)
	}
	if text := rendered(t, written); strings.Contains(text, " at USD ") || strings.Contains(text, "rounding of") || noted(exact, "rounds this day's amounts") {
		t.Errorf("a day written exactly names a precision:\n%s", text)
	}

	result := reconcileSmallDay(t, roundedDay, roundedCents)
	got := only(t, result)
	if got.State != Matched || len(got.Prices) != 4 || result.Misses() != 0 {
		t.Fatalf("rounded: state %s, prices %+v, notes %q", got.State, got.Prices, got.Notes)
	}
	for _, check := range got.Prices {
		if !check.Match {
			t.Errorf("rounded: %s does not match: %+v", check.Class, check)
		}
	}
	if got.Rounding().Precision != (Precision{Places: 6, Rounded: true}) {
		t.Errorf("rounded: precision %+v, want USD 0.000001", got.Rounding().Precision)
	}
	for class, delta := range map[focus.TokenClass]string{focus.InputUncached: "0.0000003", focus.CacheRead: "0.0000004"} {
		dollars := classDollars(t, got, class)
		bound, held := got.Rounding().Within(class)
		if dollars.Within || !held || bound.String() != "0.000001" || dollars.Delta.String() != delta {
			t.Errorf("%s: %+v, held %t at %s; want outside 1%% by %s and held by USD 0.000001", class, dollars, held, bound, delta)
		}
		if !noted(got, string(class)+" list dollars differ from the cost report's by "+delta+" USD, more than 1%, and the difference is inside the report's rounding of USD 0.000001 a line") {
			t.Errorf("no note names %s's rounding: %q", class, got.Notes)
		}
	}
	if !noted(got, "the cost report rounds this day's amounts to USD 0.000001 and writes them to six places of a cent, so each price is held to USD 0.000001 per line of the report") {
		t.Errorf("no note states the precision: %q", got.Notes)
	}
	text := rendered(t, result)
	for _, want := range []string{"match at USD 0.000001", "outside 1%, inside the report's rounding of USD 0.000001 a line"} {
		if !strings.Contains(text, want) {
			t.Errorf("the table does not read %q:\n%s", want, text)
		}
	}
}

// TestAPriceWrongByMoreThanTheRoundingMissesInBothForms bills output at 0.6
// per million where the catalog says 0.5: 412 tokens move the line by USD
// 0.0000412, 41 units of USD 0.000001.
func TestAPriceWrongByMoreThanTheRoundingMissesInBothForms(t *testing.T) {
	for form, cents := range map[string]map[focus.TokenClass]string{
		"written": with(writtenCents, focus.Output, "0.024720"),
		"rounded": with(roundedCents, focus.Output, "0.024700"),
	} {
		got := only(t, reconcileSmallDay(t, roundedDay, cents))
		if got.State != PriceMiss || priceOf(t, got, focus.Output).Match {
			t.Errorf("%s: state %s, output %+v", form, got.State, priceOf(t, got, focus.Output))
		}
		if _, held := got.Rounding().Within(focus.Output); held || classDollars(t, got, focus.Output).Within {
			t.Errorf("%s: output's dollars, 17%% off, were held: %+v", form, got.Rounding())
		}
	}
}

// TestAClassOneUnitOffMissesInBothForms states output one unit of the report's
// precision above the catalog's exact USD 0.000206. No rounding to that unit,
// up, down or to the nearest, moves a figure by a whole unit, so the price
// differs from the catalog's, and it misses. A figure one step of the
// rounding above the nearest, where the catalog's amount falls between two
// steps, is the catalog's rounded up, and it matches: 3002 cache writes cost
// USD 0.00037525, which rounds up to 0.000376.
func TestAClassOneUnitOffMissesInBothForms(t *testing.T) {
	for form, cents := range map[string]map[focus.TokenClass]string{
		"written": with(writtenCents, focus.Output, "0.020601"),
		"rounded": with(roundedCents, focus.Output, "0.020700"),
	} {
		got := only(t, reconcileSmallDay(t, roundedDay, cents))
		if got.State != PriceMiss || priceOf(t, got, focus.Output).Match {
			t.Errorf("%s: output one unit above the catalog's: state %s, %+v", form, got.State, priceOf(t, got, focus.Output))
		}
	}
	up := only(t, reconcileSmallDay(t, roundedDay, with(roundedCents, focus.CacheWrite5m, "0.037600")))
	if up.State != Matched || !priceOf(t, up, focus.CacheWrite5m).Match {
		t.Errorf("0.00037525 rounded up to 0.000376: state %s, %+v", up.State, priceOf(t, up, focus.CacheWrite5m))
	}
}

// TestADayTheReportDidNotRoundKeepsTheWrittenDigit holds two days to the last
// digit the report writes: the rounded report's figures on a day before
// 2026-11-23, and on a later day a report with one figure past USD 0.000001,
// which shows the report did not round that day. Each misses where the
// rounded figures sit off the exact amounts.
func TestADayTheReportDidNotRoundKeepsTheWrittenDigit(t *testing.T) {
	for name, tc := range map[string]struct {
		date  string
		cents map[focus.TokenClass]string
	}{
		"a day before the rounding": {unroundedDay, roundedCents},
		"a digit past the rounding": {roundedDay, with(roundedCents, focus.CacheRead, "0.001260")},
	} {
		got := only(t, reconcileSmallDay(t, tc.date, tc.cents))
		if got.Rounding().Precision != (Precision{Places: 8}) {
			t.Errorf("%s: precision %+v, want the written USD 0.00000001", name, got.Rounding().Precision)
		}
		if got.State != PriceMiss || priceOf(t, got, focus.InputUncached).Match {
			t.Errorf("%s: 7 input tokens stated as USD 0.000001 at USD 0.00000001: state %s", name, got.State)
		}
	}
}

// TestTheRoundingOfAStoredRowIsTheRows reads the rounding back from the row
// --out writes, as the accuracy page reads it, and finds what reconcile found.
// The row is the contract's row: the rounding adds notes and no field.
func TestTheRoundingOfAStoredRowIsTheRows(t *testing.T) {
	schema := rowSchema(t)
	for _, cents := range []map[focus.TokenClass]string{writtenCents, roundedCents} {
		got := only(t, reconcileSmallDay(t, roundedDay, cents))
		if err := validRow(t, schema, got); err != nil {
			t.Errorf("the row is no ReconciliationRow: %v", err)
		}
		line, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		stored, err := StoredRounding(line)
		if err != nil {
			t.Fatal(err)
		}
		want := got.Rounding()
		if stored.Precision != want.Precision || stored.Known != want.Known || !slices.EqualFunc(stored.Classes, want.Classes, func(a, b ClassRounding) bool {
			return a.Class == b.Class && a.Bound.Cmp(b.Bound) == 0
		}) {
			t.Errorf("the stored row reads %+v, reconcile %+v", stored, want)
		}
	}
	if _, err := StoredRounding([]byte(`{"source":"anthropic","day":"2026-11-24","prices":[{"class":"output","provider_list":"a lot"}]}`)); err == nil {
		t.Error("a figure that is not a decimal was read")
	}
}

// TestOpenAIStatesNoPrecision holds an OpenAI row to 1% for each class alone:
// its report writes a JSON number, with no fixed places.
func TestOpenAIStatesNoPrecision(t *testing.T) {
	if _, known := precisionOf(SourceOpenAI, roundedDay, []decimal.Decimal{decimal.MustParse("0.000001")}); known {
		t.Error("an OpenAI day was given a precision")
	}
	if rounding := (Row{Key: Key{Source: SourceOpenAI, Day: roundedDay}, Dollars: &DollarCheck{Classes: []ClassDollars{{Class: focus.Output, Delta: decimal.MustParse("0.0000001")}}}}).Rounding(); rounding.Known || len(rounding.Classes) != 0 {
		t.Errorf("an OpenAI class was held by rounding: %+v", rounding)
	}
}
