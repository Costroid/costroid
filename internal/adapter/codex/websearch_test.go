package codex

import (
	"testing"
	"time"
)

// webCall is a rollout file's line for one call of OpenAI's web search tool,
// in the shape Codex declares it.
func webCall(action string) string {
	return `{"timestamp":"2026-11-01T11:17:12.000Z","type":"response_item","payload":{"type":"web_search_call","status":"completed","action":` + action + `}}`
}

// TestTheRolloutsSearchesAreTheNextSettledRequests holds a search to the
// request whose usage follows it. A page opened or searched inside is no
// search, and a second line of the same running total settles nothing.
func TestTheRolloutsSearchesAreTheNextSettledRequests(t *testing.T) {
	const second = `{"timestamp":"2026-11-01T11:17:19.000Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":300,"cached_input_tokens":40,"output_tokens":9},"last_token_usage":{"input_tokens":200,"output_tokens":2}}}}`
	log := applied(watchedSession(""), metaLine, contextLine,
		webCall(`{"type":"search","query":"a"}`), webCall(`{"type":"search","queries":["b","c"]}`),
		webCall(`{"type":"open_page","url":"https://example.com"}`), webCall(`{"type":"find_in_page","pattern":"d"}`),
		countLine, countLine, webCall(`null`), second).log
	if log.problem != "" || len(log.requests) != 2 {
		t.Fatalf("%q, %d requests", log.problem, len(log.requests))
	}
	if first, next := log.requests[0].WebSearches, log.requests[1].WebSearches; first != 2 || next != 1 {
		t.Errorf("the first request ran %d searches and the second %d, want 2 and 1", first, next)
	}
}

func TestTheStreamsSearchesAreTheTurns(t *testing.T) {
	session := replaySession("gpt-5.6-sol")
	for _, line := range []string{
		`{"type":"thread.started","thread_id":"` + thread + `"}`,
		`{"type":"turn.started"}`,
		`{"type":"item.started","item":{"id":"ws_1","type":"web_search","query":"a","action":{"type":"search","query":"a"}}}`,
		`{"type":"item.completed","item":{"id":"ws_1","type":"web_search","query":"a","action":{"type":"search","query":"a"}}}`,
		`{"type":"item.completed","item":{"id":"ws_2","type":"web_search","query":"","action":{"type":"open_page","url":"https://example.com"}}}`,
		`{"type":"item.completed","item":"odd"}`,
		`{"type":"turn.completed","usage":{"input_tokens":100,"output_tokens":7}}`,
	} {
		if err := session.Feed([]byte(line), time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	if len(session.turns) != 1 || session.turns[0].WebSearches != 1 {
		t.Errorf("%+v", session.turns)
	}
}
