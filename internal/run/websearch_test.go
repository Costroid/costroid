package run

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/adapter/claudecode"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/focus"
)

// The made-up run of these tests, worked out by hand at catalog 0.4.9's
// prices up to 100000 input tokens, in USD per million:
//
//	claude-opus-5-5   2000 uncached input x 4      = 0.008
//	                  4000 cache writes, 5m x 5    = 0.02
//	                  8500 cache reads x 0.20      = 0.0017
//	                  1000 output x 20             = 0.02
//	claude-haiku-5-5  15000 uncached input x 0.10  = 0.0015
//	                  1000 output x 0.50           = 0.0005
//	tokens                                         = 0.0517
//	3 web searches x USD 10 per 1000               = 0.03
//	what the run cost, its own total_cost_usd      = 0.0817
const (
	searchedOpus  = `"claude-opus-5-5":{"inputTokens":2000,"outputTokens":1000,"cacheReadInputTokens":8500,"cacheCreationInputTokens":4000,"cacheCreationEphemeral5mInputTokens":4000,`
	searchedHaiku = `"claude-haiku-5-5":{"inputTokens":15000,"outputTokens":1000,"cacheReadInputTokens":0,"cacheCreationInputTokens":0,`
	searchedTotal = "0.0817"
	searchedID    = "00000000-0000-4000-8000-0000000000e1"
)

// readSearched reads an execution file of an init line, one assistant message
// and a result, with the session file's lines beside it when there are any,
// and prices it.
func readSearched(t *testing.T, result string, session ...string) (Result, []map[string]any) {
	t.Helper()
	outsideCIForRun(t)
	config := t.TempDir()
	if len(session) > 0 {
		project := filepath.Join(config, "projects", "-work")
		if err := os.MkdirAll(project, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(project, searchedID+".jsonl"), []byte(strings.Join(session, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	execution := `[{"type":"system","subtype":"init","session_id":"` + searchedID + `","apiKeySource":"ANTHROPIC_API_KEY","claude_code_version":"2.1.319"},` +
		`{"type":"assistant","session_id":"` + searchedID + `","message":{"model":"claude-opus-5-5","usage":` + standardGlobal + `}},` + result + `]`
	report, err := claudecode.Agent{ConfigDir: config}.ReadExecutionFile(strings.NewReader(execution), pricedOn)
	if err != nil {
		t.Fatal(err)
	}
	var written bytes.Buffer
	read, err := Record(Options{Rows: &written, Catalog: pinned(t)}, claudecode.Name, report)
	if err != nil {
		t.Fatal(err)
	}
	return read, parseRows(t, written.Bytes())
}

func searchedResult(usage, opus, haiku string) string {
	return `{"type":"result","subtype":"success","is_error":false,"session_id":"` + searchedID + `","total_cost_usd":0.0817,"usage":` + usage +
		`,"modelUsage":{` + searchedOpus + opus + `},` + searchedHaiku + haiku + `}}}`
}

// searchedLine is a session file's line for one response with the made-up
// run's whole opus-5-5 usage, and the web searches the response states.
func searchedLine(searches string) string {
	return `{"type":"assistant","sessionId":"` + searchedID + `","requestId":"req_1","cwd":"/work","timestamp":"` + pricedOn.Format(time.RFC3339) + `",` +
		`"message":{"model":"claude-opus-5-5","usage":{"input_tokens":2000,"output_tokens":1000,"cache_read_input_tokens":8500,"cache_creation_input_tokens":4000,` +
		`"cache_creation":{"ephemeral_5m_input_tokens":4000,"ephemeral_1h_input_tokens":0},"server_tool_use":` + searches + `}}}`
}

// searchesOf are the rows of web searches, and how many searches they count. No
// row may leave one out.
func searchesOf(t *testing.T, rows []map[string]any) (searches []map[string]any, count int64) {
	t.Helper()
	for _, row := range rows {
		if strings.Contains(row["ChargeDescription"].(string), "left out") {
			t.Errorf("a row leaves searches out: %v", row["ChargeDescription"])
		}
		if row["SkuMeter"] != string(focus.WebSearch) {
			continue
		}
		ran, err := strconv.ParseInt(row["ConsumedQuantity"].(string), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		searches, count = append(searches, row), count+ran
	}
	return searches, count
}

// TestARunsWebSearchesArePartOfItsCost holds each place Claude Code states a
// search to one answer: a row for each request that searched, three searches
// in all, and rows that come to the run's own total.
func TestARunsWebSearchesArePartOfItsCost(t *testing.T) {
	const noUsage = `{"input_tokens":2000}`
	for name, tc := range map[string]struct {
		result  string
		session []string
	}{
		"the per-model totals alone": {searchedResult(noUsage, `"webSearchRequests":0,"costUSD":0.0497`, `"webSearchRequests":3,"costUSD":0.032`), nil},
		"the result's usage alone":   {searchedResult(`{"input_tokens":2000,"server_tool_use":{"web_search_requests":3,"web_fetch_requests":1}}`, `"costUSD":0.0497`, `"costUSD":0.032`), nil},
		"both, counted once":         {searchedResult(`{"input_tokens":2000,"server_tool_use":{"web_search_requests":3}}`, `"webSearchRequests":3`, `"webSearchRequests":0`), nil},
		"a response in the session file": {searchedResult(noUsage, `"webSearchRequests":3,"costUSD":0.0797`, `"webSearchRequests":0,"costUSD":0.002`),
			[]string{searchedLine(`{"web_search_requests":3,"web_fetch_requests":0}`)}},
		"one in the session file, three in the totals": {searchedResult(noUsage, `"webSearchRequests":3`, `"webSearchRequests":0`),
			[]string{searchedLine(`{"web_search_requests":1}`)}},
		"one in the session file, two in a request outside it": {searchedResult(noUsage, `"webSearchRequests":1`, `"webSearchRequests":2`),
			[]string{searchedLine(`{"web_search_requests":1}`)}},
	} {
		t.Run(name, func(t *testing.T) {
			read, rows := readSearched(t, tc.result, tc.session...)
			if got := read.ListTotal.String(); got != searchedTotal || !read.PricedSearches || read.UnpricedSearches != 0 {
				t.Errorf("the run comes to USD %s, want %s; %d searches have no price", got, searchedTotal, read.UnpricedSearches)
			}
			searches, count := searchesOf(t, rows)
			if count != 3 {
				t.Errorf("the rows count %d searches", count)
			}
			for _, row := range searches {
				if row["ListUnitPrice"] != "10" || row["SkuPriceId"] != "anthropic:fee:web-search" || row["ConsumedUnit"] != "Requests" || row["PricingUnit"] != "1000 Requests" {
					t.Errorf("a row of searches reads %v", row)
				}
			}
		})
	}
}

func TestARunWithNoWebSearchHasNoRowOfOne(t *testing.T) {
	read, rows := readSearched(t, searchedResult(`{"server_tool_use":{"web_search_requests":0,"web_fetch_requests":4}}`, `"webSearchRequests":0`, `"webSearchRequests":0`))
	if searches, count := searchesOf(t, rows); len(searches) != 0 || count != 0 || read.PricedSearches || read.UnpricedSearches != 0 {
		t.Errorf("a run without a search has %d rows of them", len(searches))
	}
}

// TestSearchesDoNotHideAContextTier holds the made-up haiku run past the
// 100000-token boundary to the tier its requests were billed in. Claude Code's
// own figure, USD 0.0405001, is 100001 uncached input tokens at 0.10, 0.0100001,
// 1000 output at 0.50, 0.0005, and three searches, 0.03, which is no tier's
// figure until the searches are taken off it.
func TestSearchesDoNotHideAContextTier(t *testing.T) {
	_, rows := perRunRows(t, assistantLine("claude-haiku-5-5", standardGlobal),
		resultLine(`"claude-haiku-5-5":{"inputTokens":100001,"outputTokens":1000,"webSearchRequests":3,"costUSD":0.0405001}`))
	wantRow(t, rows, "claude-haiku-5-5 input_uncached", "anthropic:claude-haiku-5-5:global:standard:to-100000:input_uncached", "0.1",
		"Claude Code's own figure for it, USD 0.0405001 less USD 0.03 for its web searches, is its tokens at the prices up to 100000 input tokens")
	if got := rowsTotal(t, rows).String(); got != "0.0405001" {
		t.Errorf("the rows come to USD %s", got)
	}
}

// TestARowOfWebSearchesReadsAsTheContractSays holds a request that ran three
// searches, whose model the repository prices as another, to focus-row/v0.14:
// the request's own columns, the fee's price, no token property, no context
// tier in its notes, and an id that hashes the class.
func TestARowOfWebSearchesReadsAsTheContractSays(t *testing.T) {
	prices := pinned(t)
	names, problems := prices.Names([]catalog.Entry{{Name: "team-opus", PriceAs: "anthropic/claude-opus-5-5"}})
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	builder := rowBuilder{catalog: prices, agent: "claude-code", enforcement: adapter.Enforcement{Grade: adapter.GradeNone, Note: "none: held by nothing"}, credential: "ci-key", names: names}
	request := adapter.Request{ID: "req_1", Provider: "anthropic", Model: "team-opus", ServiceTier: "standard", Start: pricedOn, End: pricedOn.Add(time.Second),
		Tokens: adapter.Tokens{Output: 1000}, WebSearches: 3, Grain: adapter.PerRequest}
	rows, err := builder.rows(adapter.Report{CostBasis: focus.Measured, CostSource: "agent_stream", SessionID: searchedID, Requests: []adapter.Request{request}})
	if err != nil || len(rows) != 2 {
		t.Fatalf("%d rows: %v", len(rows), err)
	}
	tokens, searches := rows[0], rows[1]
	if err := searches.Check(); err != nil {
		t.Error(err)
	}
	for column, got := range map[string][2]string{
		"ChargeDescription":    {searches.ChargeDescription, "claude-opus-5-5 web searches; priced as claude-opus-5-5 by prices.models in costroid.yml; none: held by nothing"},
		"ConsumedQuantity":     {searches.ConsumedQuantity.String() + " " + searches.ConsumedUnit, "3 Requests"},
		"PricingQuantity":      {searches.PricingQuantity.String() + " of " + searches.PricingUnit, "0.003 of 1000 Requests"},
		"ListCost":             {searches.ListCost.String(), "0.03"},
		"EffectiveCost":        {searches.EffectiveCost.String(), "0.03"},
		"SkuId":                {searches.SkuID, "anthropic/claude-opus-5-5/web_search"},
		"SkuPriceDetails":      {fmt.Sprintf("%+v", *searches.SkuPriceDetails), fmt.Sprintf("%+v", focus.SkuPriceDetails{ModelID: "claude-opus-5-5"})},
		"x_CostroidRowId":      {searches.RowID, focus.RowIdentity("req_1", focus.WebSearch)},
		"x_CostroidRequestKey": {*searches.RequestKey, *tokens.RequestKey},
		"Tags":                 {fmt.Sprint(searches.Tags), fmt.Sprint(tokens.Tags)},
	} {
		if got[0] != got[1] {
			t.Errorf("%s reads %q, want %q", column, got[0], got[1])
		}
	}
	// Google's sheet states no price for a search, so no row can.
	request.Provider, request.Model = "google", "gemini-3.1-pro-preview"
	rows, err = builder.rows(adapter.Report{CostBasis: focus.Measured, CostSource: "agent_stream", Requests: []adapter.Request{request}})
	if err != nil || len(rows) != 1 || !strings.Contains(rows[0].ChargeDescription, "web searches left out: 3, with no price in the catalog") || unpricedSearches(rows) != 3 {
		t.Errorf("%+v: %v", rows, err)
	}
}
