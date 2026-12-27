package copilot

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/focus"
)

// TestARecordsWritesTakeItsProvidersClass maps one record of 1,000 input
// tokens, 300 of them read from the cache and 200 written to it, by who prices
// it and how long a write lives.
func TestARecordsWritesTakeItsProvidersClass(t *testing.T) {
	counted := counts{InputTokens: 1000, OutputTokens: 50, CacheReadTokens: 300, CacheWriteTokens: 200, ReasoningTokens: 20}
	parts := adapter.Tokens{InputUncached: 500, CacheRead: 300, Output: 50, ReasoningOutput: 20, CachedInputReported: 300}
	five, hour, half, asInput := parts, parts, parts, parts
	five.CacheWrite5m, hour.CacheWrite1h, half.CacheWrite30m, asInput.InputUncached = 200, 200, 200, 700
	for _, c := range []struct {
		name, provider, model string
		seconds               int64
		want                  adapter.Tokens
		class                 focus.TokenClass
	}{
		{"Anthropic, an hour", providerAnthropic, "claude-sonnet-5", 3600, hour, focus.CacheWrite1h},
		{"Anthropic, five minutes", providerAnthropic, "claude-sonnet-5", 300, five, focus.CacheWrite5m},
		{"Anthropic, not said", providerAnthropic, "claude-sonnet-5", 0, five, focus.CacheWrite5m},
		{"GitHub with a Claude model, an hour", catalog.ProviderGitHubCopilot, "claude-sonnet-5", 3600, hour, focus.CacheWrite1h},
		{"GitHub with a GPT model", catalog.ProviderGitHubCopilot, "gpt-5.6-sol", 3600, half, focus.CacheWrite30m},
		{"OpenAI", providerOpenAI, "gpt-5.6-sol", 3600, half, focus.CacheWrite30m},
		{"OpenAI with a name of Anthropic's", providerOpenAI, "claude-sonnet-5", 3600, half, focus.CacheWrite30m},
		{"Google", providerGoogle, "gemini-3.8-flash", 3600, asInput, ""},
	} {
		got, class, err := usageRecord{counts: counted, Model: c.model, CacheTTLSeconds: c.seconds}.tokens(c.provider)
		if err != nil || got != c.want || class != c.class {
			t.Errorf("%s: %+v as %q (%v), want %+v as %q", c.name, got, class, err, c.want, c.class)
		}
	}
	for _, c := range []struct {
		counts
		held bool
	}{
		{counts{InputTokens: 500, CacheReadTokens: 300, CacheWriteTokens: 200}, true}, {counts{InputTokens: 499, CacheReadTokens: 300, CacheWriteTokens: 200}, false},
		{counts{InputTokens: 300, CacheReadTokens: 300}, true}, {counts{InputTokens: 299, CacheReadTokens: 300}, false},
		{counts{OutputTokens: -1}, false}, {counts{ReasoningTokens: -1}, false},
	} {
		if got, class, err := (usageRecord{counts: c.counts}).tokens(providerOpenAI); (err == nil) != c.held {
			t.Errorf("%+v gives %+v as %q, %v", c.counts, got, class, err)
		}
	}
	sum := counted.plus(counts{InputTokens: 1, OutputTokens: 2, CacheReadTokens: 3, CacheWriteTokens: 4, ReasoningTokens: 5})
	if want := (counts{InputTokens: 1001, OutputTokens: 52, CacheReadTokens: 303, CacheWriteTokens: 204, ReasoningTokens: 25}); sum != want {
		t.Errorf("the sum is %+v, want %+v", sum, want)
	}
}

// TestARequestStartsItsDurationBeforeItsRecord dates a request that ended at
// ten by its 1.5 seconds, and reads durations up to a day to the microsecond.
func TestARequestStartsItsDurationBeforeItsRecord(t *testing.T) {
	end := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	record := usageRecord{counts: counts{InputTokens: 10}, Model: "gpt-5.6-sol", Duration: "1500", end: end}
	record.Accounting.UsageID = "usage-1"
	got, err := record.request(false, catalog.Names{})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Start.Equal(end.Add(-1500*time.Millisecond)) || !got.End.Equal(end) || got.ID != "usage-1" {
		t.Errorf("%s from %s to %s", got.ID, got.Start, got.End)
	}
	record.APICallID = "call-1"
	if got, err := record.request(false, catalog.Names{}); err != nil || got.ID != "call-1" {
		t.Errorf("a record with a call's id is %s (%v)", got.ID, err)
	}
	for text, want := range map[json.Number]time.Duration{
		"": 0, "0": 0, "1.2345678": 1234 * time.Microsecond, "86400000": 24 * time.Hour,
	} {
		if got, err := duration(text); err != nil || got != want {
			t.Errorf("%q ms reads %s (%v), want %s", text, got, err, want)
		}
	}
	for _, text := range []json.Number{"-1", "86400001", "soon"} {
		if got, err := duration(text); err == nil {
			t.Errorf("%q ms reads %s", text, got)
		}
	}
}
