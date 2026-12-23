package copilot

import (
	"bytes"
	"encoding/json"
)

// serverTools are the provider's own tool items Copilot CLI keeps with an
// assistant message, in the provider's own shape.
type serverTools struct {
	Items    []json.RawMessage `json:"items"`
	Contents []json.RawMessage `json:"rawContentBlocks"`
}

// providerItem is what the reader wants of one item: its type, and what tells
// a search that ran. Nothing a search asked or found is kept.
type providerItem struct {
	Type   string `json:"type"`
	Action struct {
		Type string `json:"type"`
	} `json:"action"`
	Content json.RawMessage `json:"content"`
}

// searches counts the web searches the provider ran. OpenAI writes one
// web_search_call for each, and one for a page it opens or looks inside, which
// is no search. Anthropic writes one web_search_tool_result for each, whose
// content is a list when the search ran and an error, which it does not
// charge for, when it did not.
func (t serverTools) searches() int64 {
	var count int64
	for _, raw := range append(t.Items[:len(t.Items):len(t.Items)], t.Contents...) {
		var item providerItem
		if json.Unmarshal(raw, &item) != nil {
			continue
		}
		switch item.Type {
		case "web_search_call":
			if item.Action.Type != "open_page" && item.Action.Type != "find_in_page" {
				count++
			}
		case "web_search_tool_result":
			if bytes.HasPrefix(bytes.TrimSpace(item.Content), []byte("[")) {
				count++
			}
		}
	}
	return count
}
