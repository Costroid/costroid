package reconcile

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focus"
)

// OpenAI states list_amount from the day 2026-12-17 on, and null before it.
const (
	beforeList = "2026-12-16"
	firstList  = "2026-12-17"
)

var settledDecember = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

// billedLine is one line item of listedRows' day, as the costs report states
// it: the amount, and list_amount as raw JSON, left out when empty.
type billedLine struct {
	kind, amount, list string
}

func usd(value string) string {
	return fmt.Sprintf(`{"value":%s,"currency":"usd"}`, value)
}

// listedRows is a day's ledger at the catalog's prices from 2026-12-01, USD
// 1.13196675 at list: 5, 0.5, 6.25 and 30 per million tokens. The counts
// leave no figure a round one, so each is proven to its fifth place or past.
func listedRows(day string) []row {
	rows := []row{
		openAIRow(focus.InputUncached, 100123, "0.500615"),
		openAIRow(focus.CacheRead, 50011, "0.0250055"),
		openAIRow(focus.CacheWrite30m, 1001, "0.00625625"),
		openAIRow(focus.Output, 20003, "0.60009"),
	}
	for i := range rows {
		rows[i].day = day
		rows[i].skuPrice += ":from-2026-12-01"
	}
	return rows
}

// atList bills listedRows' day at its list price, and fivePercentOff at 95%
// of it, USD 1.0753684125.
var (
	atList = []billedLine{
		{"input_tokens", "0.500615", usd("0.500615")},
		{"input_cached_tokens", "0.0250055", usd("0.0250055")},
		{"input_cache_write_30m_tokens", "0.00625625", usd("0.00625625")},
		{"output_tokens", "0.60009", usd("0.60009")},
	}
	fivePercentOff = []billedLine{
		{"input_tokens", "0.47558425", usd("0.500615")},
		{"input_cached_tokens", "0.023755225", usd("0.0250055")},
		{"input_cache_write_30m_tokens", "0.0059434375", usd("0.00625625")},
		{"output_tokens", "0.5700855", usd("0.60009")},
	}
)

// withLists is a day's lines with every list_amount replaced.
func withLists(lines []billedLine, list string) []billedLine {
	changed := slices.Clone(lines)
	for i := range changed {
		changed[i].list = list
	}
	return changed
}

// openAIBilled answers the usage endpoint with listedRows' tokens on each day
// and the costs endpoint with the day's lines.
func openAIBilled(t *testing.T, days map[string][]billedLine) Provider {
	t.Helper()
	bucket := func(day, results string) string {
		return fmt.Sprintf(`{"object":"bucket","start_time":%d,"end_time":%d,"results":[%s]}`, parseDay(day).Unix(), endOfDay(day).Unix(), results)
	}
	var usage, costs []string
	for day, lines := range days {
		usage = append(usage, bucket(day, `{"api_key_id":"`+openAIID+`","model":"`+sol+`","batch":false,"service_tier":"default","input_tokens":151135,"input_cached_tokens":50011,"input_uncached_tokens":100123,"input_cache_write_tokens":1001,"input_cache_write_30m_tokens":1001,"input_cache_write_12h_tokens":0,"output_tokens":20003}`))
		var results []string
		for _, line := range lines {
			list := ""
			if line.list != "" {
				list = `,"list_amount":` + line.list
			}
			results = append(results, fmt.Sprintf(`{"api_key_id":"%s","line_item":"%s, %s","amount":%s%s}`, openAIID, sol, line.kind, usd(line.amount), list))
		}
		costs = append(costs, bucket(day, strings.Join(results, ",")))
	}
	page := func(buckets []string) string {
		return `{"object":"page","data":[` + strings.Join(buckets, ",") + `],"has_more":false,"next_page":null}`
	}
	return NewOpenAI(doerFunc(func(request *http.Request) (*http.Response, error) {
		body := page(costs)
		if strings.HasSuffix(request.URL.Path, "/usage/completions") {
			body = page(usage)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	}), sampleKey)
}

// openAIPass reconciles listedRows on each of the days with what they were
// billed.
func openAIPass(t *testing.T, days map[string][]billedLine) Result {
	t.Helper()
	var lines []string
	from, to := firstList, firstList
	for day := range days {
		from, to = min(from, day), max(to, day)
		for _, r := range listedRows(day) {
			lines = append(lines, r.line(t))
		}
	}
	return passOver(t, lines, from, to, openAIBilled(t, days), settledDecember)
}

func TestOpenAIDiscountIsTheContractRateAndNoPriceMiss(t *testing.T) {
	result := openAIPass(t, map[string][]billedLine{firstList: fivePercentOff})
	got := only(t, result)
	if got.State != Matched || result.Misses() != 0 {
		t.Fatalf("state %s, misses %d, notes %q", got.State, result.Misses(), got.Notes)
	}
	for class, want := range map[focus.TokenClass][2]string{
		focus.InputUncached: {"0.500615", "5"},
		focus.CacheRead:     {"0.0250055", "0.5"},
		focus.CacheWrite30m: {"0.00625625", "6.25"},
		focus.Output:        {"0.60009", "30"},
	} {
		check := priceOf(t, got, class)
		if have := [2]string{check.ProviderList.String(), implied(check)}; have != want || !check.Match {
			t.Errorf("%s: list, implied = %v, match %t, want %v and a match", class, have, check.Match, want)
		}
	}
	wantDollars(t, got, "1.13196675", "1.0753684125", "-0.0565983375", "0", Within)
	wantCauses(t, got, cause(CauseContractRate, "-0.0565983375"))
	if got.Dollars.ProviderEffective.String() != "1.0753684125" || got.Dollars.ProviderList == nil || got.Dollars.ProviderList.String() != "1.13196675" {
		t.Errorf("effective %s, list %v, want 1.0753684125 and 1.13196675", got.Dollars.ProviderEffective, got.Dollars.ProviderList)
	}
	if rounding := got.Dollars.Rounding; rounding == nil || !rounding.Within || rounding.Variance.Sign() != 0 {
		t.Errorf("rounding %+v, want a variance of 0", rounding)
	}
	for _, class := range got.Dollars.Classes {
		if class.Delta.Sign() != 0 || !class.Within {
			t.Errorf("%s dollars %+v, want no difference at list", class.Class, class)
		}
	}
	if err := validRow(t, rowSchema(t), got); err != nil {
		t.Errorf("the row breaks the contract: %v", err)
	}
	if text := rendered(t, result); !strings.Contains(text, "contract_rate -0.0565983375") || strings.Contains(text, "unattributed") {
		t.Errorf("table:\n%s", text)
	}
}

// The billed amount equals the catalog's price here, and list_amount is USD
// 0.00002 past it, so only a comparison against list_amount sees the miss.
func TestOpenAIListPriceOffTheCatalogIsAMissWhateverIsBilled(t *testing.T) {
	lines := slices.Clone(fivePercentOff)
	lines[3] = billedLine{"output_tokens", "0.60009", usd("0.60011")}
	got := only(t, openAIPass(t, map[string][]billedLine{firstList: lines}))
	output := priceOf(t, got, focus.Output)
	if got.State != PriceMiss || output.Match || implied(output) != "30.001" {
		t.Errorf("state %s, output %+v, implied %s", got.State, output, implied(output))
	}
}

func TestOpenAIDayWithNullListReadsAsADayWithoutTheField(t *testing.T) {
	read := func(result Result) string {
		data, err := json.Marshal(result.Rows)
		if err != nil {
			t.Fatal(err)
		}
		return string(data) + "\n" + rendered(t, result)
	}
	for name, lines := range map[string][]billedLine{
		"at list":    withLists(atList, ""),
		"discounted": withLists(fivePercentOff, ""),
	} {
		t.Run(name, func(t *testing.T) {
			absent := openAIPass(t, map[string][]billedLine{beforeList: lines})
			null := openAIPass(t, map[string][]billedLine{beforeList: withLists(lines, "null")})
			if read(null) != read(absent) {
				t.Errorf("null reads\n%s\nabsent reads\n%s", read(null), read(absent))
			}
			row := null.Rows[0]
			if row.Dollars.ProviderList != nil || row.Dollars.Rounding != nil || len(row.Prices) != 4 {
				t.Errorf("list %v, rounding %+v, prices %+v", row.Dollars.ProviderList, row.Dollars.Rounding, row.Prices)
			}
			wantState := map[string]State{"at list": Matched, "discounted": PriceMiss}[name]
			if row.State != wantState {
				t.Errorf("state %s, want %s: the amount is the only figure to prove a price from", row.State, wantState)
			}
		})
	}
}

func TestOpenAIListPriceStartsOnTheDayThatStatesIt(t *testing.T) {
	result := openAIPass(t, map[string][]billedLine{beforeList: withLists(fivePercentOff, "null"), firstList: fivePercentOff})
	if len(result.Rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(result.Rows))
	}
	before, from := result.Rows[0], result.Rows[1]
	if before.State != PriceMiss || before.Dollars.ProviderList != nil {
		t.Errorf("%s: state %s, list %v", before.Day, before.State, before.Dollars.ProviderList)
	}
	wantDollars(t, before, "1.13196675", "1.0753684125", "-0.0565983375", "-0.0565983375", Within)
	if from.State != Matched || from.Dollars.ProviderList == nil {
		t.Errorf("%s: state %s, list %v", from.Day, from.State, from.Dollars.ProviderList)
	}
	wantDollars(t, from, "1.13196675", "1.0753684125", "-0.0565983375", "0", Within)
}

func TestOpenAILineWithNoListOnADayThatStatesOneProvesNoPrice(t *testing.T) {
	lines := slices.Clone(fivePercentOff)
	lines[3].list = "null"
	got := only(t, openAIPass(t, map[string][]billedLine{firstList: lines}))
	if got.State != Matched || len(got.Prices) != 3 {
		t.Errorf("state %s, prices %+v: the discounted amount was read as a list price", got.State, got.Prices)
	}
	if !noted(got, "the report states no list figure for gpt-5.6-sol output, so its price is not proven") {
		t.Errorf("no note names the line: %q", got.Notes)
	}
	if got.Dollars.ProviderList != nil || got.Dollars.Classes != nil {
		t.Errorf("list %v, classes %+v, want neither from a day with a list price missing", got.Dollars.ProviderList, got.Dollars.Classes)
	}
	wantDollars(t, got, "1.13196675", "1.0753684125", "-0.0565983375", "-0.0565983375", Within)
}

func TestOpenAIPublishedListAmount(t *testing.T) {
	sample := readSample[page[openAIBucket[openAICostResult]]](t, "openai/published-costs-list-amount.json")
	if day := sample.Data[0].day(); day != firstList {
		t.Fatalf("the sample's bucket is %s, want %s", day, firstList)
	}
	cost, err := sample.Data[0].Results[0].cost(openAIKeyGrain, firstList)
	if err != nil {
		t.Fatal(err)
	}
	if cost.Amount.String() != "0.054" || cost.List == nil || cost.List.String() != "0.06" || cost.ListFigure.Unit.String() != "0.01" {
		t.Errorf("amount %s, list %v, figure %+v", cost.Amount, cost.List, cost.ListFigure)
	}
}

func TestOpenAIListAmountIsRefusedWhenItCannotBeRead(t *testing.T) {
	days, err := ParseRange(firstList, firstList)
	if err != nil {
		t.Fatal(err)
	}
	for list, want := range map[string]string{
		`{"value":0.4,"currency":"eur"}`:   `list_amount: currency "eur": reports are read in USD`,
		`{"value":null,"currency":"usd"}`:  "list_amount: ",
		`{"value":"n/a","currency":"usd"}`: "json.Number",
	} {
		provider := openAIBilled(t, map[string][]billedLine{firstList: withLists(fivePercentOff, list)})
		if _, err := provider.Fetch(context.Background(), days, []string{openAIID}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s read with the error %v, want %q", list, err, want)
		}
	}
}

func TestSavedOpenAICostsKeepTheListAmount(t *testing.T) {
	directory := t.TempDir()
	source := openAIBilled(t, map[string][]billedLine{firstList: fivePercentOff}).(openAI)
	recorder := &Recorder{Client: source.client, Directory: directory, Credentials: []string{openAIID}}
	days, err := ParseRange(firstList, firstList)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewOpenAI(recorder, sampleKey).Fetch(context.Background(), days, []string{openAIID}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(directory, "openai-costs.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"list_amount":{"value":0.00625625,"currency":"usd"}`) {
		t.Errorf("the saved report lost list_amount:\n%s", data)
	}
}
