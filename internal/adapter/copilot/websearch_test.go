package copilot_test

import (
	"testing"
)

// TestTheProvidersSearchesAreTheRequestsBeforeTheMessage gives the recorded
// session's second message the provider items of made-up searches, in each
// provider's own shape: two OpenAI searches and a page it opened, and one
// Anthropic search that ran and one that ended in an error.
func TestTheProvidersSearchesAreTheRequestsBeforeTheMessage(t *testing.T) {
	report := readEvents(t, editedEvents(t, func(events []line) {
		object(t, ofType(events, "assistant.message")[1], "data")["serverTools"] = line{
			"provider": "openai",
			"items": []any{
				line{"type": "web_search_call", "action": line{"type": "search", "query": "a"}},
				line{"type": "web_search_call"},
				line{"type": "web_search_call", "action": line{"type": "open_page"}},
				line{"type": "tool_search_call"}, "odd",
			},
			"rawContentBlocks": []any{
				line{"type": "server_tool_use", "name": "web_search"},
				line{"type": "web_search_tool_result", "content": []any{line{"type": "web_search_result"}}},
				line{"type": "web_search_tool_result", "content": line{"type": "web_search_tool_result_error"}},
			},
		}
	}), true)
	if len(report.Requests) != 3 {
		t.Fatalf("%d requests", len(report.Requests))
	}
	for i, want := range []int64{0, 3, 0} {
		if got := report.Requests[i].WebSearches; got != want {
			t.Errorf("request %d ran %d searches, want %d", i+1, got, want)
		}
	}
}
