package run

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter/claudecode"
	"github.com/Costroid/costroid/internal/focus"
)

// The made-up run of these tests, worked out by hand at catalog 0.4.8's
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
	searchedOpus   = `"claude-opus-5-5":{"inputTokens":2000,"outputTokens":1000,"cacheReadInputTokens":8500,"cacheCreationInputTokens":4000,"cacheCreationEphemeral5mInputTokens":4000,`
	searchedHaiku  = `"claude-haiku-5-5":{"inputTokens":15000,"outputTokens":1000,"cacheReadInputTokens":0,"cacheCreationInputTokens":0,`
	searchedTokens = "0.0517"
	searchedNote   = "web searches left out: 3, at USD 0.01 each"
	searchedID     = "00000000-0000-4000-8000-0000000000e1"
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

// TestARunsWebSearchesAreNeverPartOfAWholeCost holds each place Claude Code
// states a search to one answer: the rows come to the tokens, one row notes
// the three searches the total leaves out, and the two together are the run's
// own total.
func TestARunsWebSearchesAreNeverPartOfAWholeCost(t *testing.T) {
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
			if got := read.ListTotal.String(); got != searchedTokens {
				t.Errorf("the tokens come to USD %s, want %s", got, searchedTokens)
			}
			if left := read.LeftOut; left.WebSearches != 3 || left.Cost.String() != "0.03" || left.Unpriced != 0 {
				t.Errorf("left out %+v", left)
			}
			if got := read.ListTotal.Add(read.LeftOut.Cost).String(); got != "0.0817" {
				t.Errorf("with the searches the run comes to USD %s", got)
			}
			var noted int64
			for _, row := range rows {
				searches, _ := focus.WebSearchesNoted(row["ChargeDescription"].(string))
				noted += searches.Count
			}
			if noted != 3 {
				t.Errorf("the rows note %d searches", noted)
			}
		})
	}
}

func TestARunWithNoWebSearchNotesNone(t *testing.T) {
	read, rows := readSearched(t, searchedResult(`{"server_tool_use":{"web_search_requests":0,"web_fetch_requests":4}}`, `"webSearchRequests":0`, `"webSearchRequests":0`))
	if read.LeftOut.WebSearches != 0 {
		t.Errorf("left out %+v", read.LeftOut)
	}
	for _, row := range rows {
		if strings.Contains(row["ChargeDescription"].(string), "web search") {
			t.Errorf("%v", row["ChargeDescription"])
		}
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
		"Claude Code's own figure for it, USD 0.0405001 less USD 0.03 for its web searches, is its tokens at the prices up to 100000 input tokens", searchedNote)
	if got := rowsTotal(t, rows).String(); got != "0.0105001" {
		t.Errorf("the rows come to USD %s", got)
	}
}
