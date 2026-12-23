package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestARunsWebSearchesAreInItsCost ingests a made-up
// execution file whose model searched the web three times. Worked out by hand
// at the catalog's prices for up to 100000 input tokens: 1000 output tokens
// of claude-opus-5-5 at USD 20 per million are USD 0.02, and three searches
// at USD 10 per 1000 are USD 0.03. The run costs USD 0.05, as the agent itself
// says, and the report on the same rows names the searches in it.
func TestARunsWebSearchesAreInItsCost(t *testing.T) {
	clearCI(t)
	messages := `[{"type":"system","subtype":"init","session_id":"` + sessionID + `","apiKeySource":"ANTHROPIC_API_KEY","claude_code_version":"2.1.319"},` +
		`{"type":"result","subtype":"success","is_error":false,"session_id":"` + sessionID + `","total_cost_usd":0.05,"modelUsage":{"claude-opus-5-5":{` +
		`"inputTokens":0,"outputTokens":1000,"cacheReadInputTokens":0,"cacheCreationInputTokens":0,"webSearchRequests":3,"costUSD":0.05}}}]`
	execution := filepath.Join(t.TempDir(), "execution.json")
	if err := os.WriteFile(execution, []byte(messages), 0o644); err != nil {
		t.Fatal(err)
	}
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	code, _, stderr := execute(t, "ingest-run", "--execution-file", execution, "--out", rows)
	if code != 0 || strings.Contains(stderr, "web searches") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if want := "costroid: USD 0.05 at list (Measured)\n"; !strings.Contains(stderr, want) {
		t.Errorf("standard error lacks %q:\n%s", want, stderr)
	}

	stub := reportEnvironment(t, pullRequestEvent())
	code, _, stderr = execute(t, "report", "--rows", rows)
	if code != 0 || len(stub.Comments) != 1 {
		t.Fatalf("exit %d, %d comments: %s", code, len(stub.Comments), stderr)
	}
	body, _, _ := strings.Cut(stub.Comments[0].Body, "```json")
	if !strings.Contains(body, "USD 0.05 at list (Measured)") || !strings.Contains(body, "3 web searches are USD 0.03 of USD 0.05 at list (Measured).") || strings.Contains(body, "left out") {
		t.Errorf("the comment reads:\n%s", body)
	}
}
