package ghaw

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/focus"
)

// TestEachProvidersInputIsReadItsOwnWay maps 1,000 input tokens beside 300 read
// from the cache and 200 written to it. Anthropic counts the two apart from
// its input, so the request held 1,500. OpenAI counts them inside it, and so
// does a Copilot record whose input can hold them.
func TestEachProvidersInputIsReadItsOwnWay(t *testing.T) {
	c := tokenCounts{input: 1000, output: 50, cacheRead: 300, cacheWrite: 200, reasoning: 20}
	apart := adapter.Tokens{InputUncached: 1000, CacheRead: 300, CacheWrite5m: 200, Output: 50, ReasoningOutput: 20}
	if got, class, input := c.anthropic(); got != apart || class != focus.CacheWrite5m || input != 1500 {
		t.Errorf("Anthropic: %+v as %q of %d", got, class, input)
	}
	inside := adapter.Tokens{InputUncached: 500, CacheRead: 300, CacheWrite30m: 200, Output: 50, ReasoningOutput: 20, CachedInputReported: 300}
	if got, class, input, err := c.openAI(); err != nil || got != inside || class != focus.CacheWrite30m || input != 1000 {
		t.Errorf("OpenAI: %+v as %q of %d, %v", got, class, input, err)
	}
	for _, want := range []struct {
		name, owner            string
		input, uncached, whole int64
	}{
		{"input that holds the cached tokens", providerOpenAI, 1000, 500, 1000},
		{"input of the cached tokens alone", providerOpenAI, 500, 0, 500},
		{"input too small to hold them", providerOpenAI, 499, 499, 999},
		{"an Anthropic model", providerAnthropic, 1000, 500, 1000},
		{"an Anthropic model, split", providerAnthropic, 40, 40, 540},
	} {
		c.input = want.input
		tokens := adapter.Tokens{InputUncached: want.uncached, CacheRead: 300, Output: 50, ReasoningOutput: 20}
		class := focus.CacheWrite30m
		if want.owner == providerAnthropic {
			class, tokens.CacheWrite5m = focus.CacheWrite5m, 200
		} else {
			tokens.CacheWrite30m = 200
		}
		if got, assumed, whole := c.copilot(want.owner); got != tokens || assumed != class || whole != want.whole {
			t.Errorf("%s: %+v as %q of %d, want %+v as %q of %d", want.name, got, assumed, whole, tokens, class, want.whole)
		}
	}
	for _, c := range []struct {
		tokenCounts
		held bool
	}{
		{tokenCounts{input: 500, cacheRead: 300, cacheWrite: 200}, true}, {tokenCounts{input: 499, cacheRead: 300, cacheWrite: 200}, false},
		{tokenCounts{input: 300, cacheRead: 300}, true}, {tokenCounts{input: 299, cacheRead: 300}, false}, {tokenCounts{input: 199, cacheWrite: 200}, false},
	} {
		if got, _, _, err := c.openAI(); (err == nil) != c.held {
			t.Errorf("%+v gives %+v, %v", c.tokenCounts, got, err)
		}
	}
}

// TestADurationIsReadToTheMicrosecond reads durations from nothing to a week.
func TestADurationIsReadToTheMicrosecond(t *testing.T) {
	for text, want := range map[json.Number]time.Duration{"0": 0, "1.2345678": 1234 * time.Microsecond, "604800000": 7 * 24 * time.Hour} {
		if got, err := duration(text); err != nil || got != want {
			t.Errorf("%q ms reads %s (%v), want %s", text, got, err, want)
		}
	}
	for _, text := range []json.Number{"", "-1", "604800001"} {
		if got, err := duration(text); err == nil {
			t.Errorf("%q ms reads %s", text, got)
		}
	}
}

// TestARecordLacksNothingItsFigureNeeds refuses a record without any one of
// the fields a figure is read from, and a status no HTTP answer has.
func TestARecordLacksNothingItsFigureNeeds(t *testing.T) {
	count := int64(1)
	whole := record{Schema: schemaPrefix, Event: usageEvent, RequestID: "r", Provider: "openai", Model: "m", Status: 200, DurationMS: "1",
		InputTokens: &count, OutputTokens: &count, CacheReadTokens: &count, CacheWriteTokens: &count}
	for _, status := range []int{100, 200, 599} {
		held := whole
		held.Status = status
		if err := held.check(); err != nil {
			t.Errorf("a whole record of status %d is refused: %v", status, err)
		}
	}
	for name, change := range map[string]func(*record){
		"provider": func(r *record) { r.Provider = "" }, "model": func(r *record) { r.Model = "" },
		"input": func(r *record) { r.InputTokens = nil }, "output": func(r *record) { r.OutputTokens = nil },
		"cache reads": func(r *record) { r.CacheReadTokens = nil }, "cache writes": func(r *record) { r.CacheWriteTokens = nil },
		"status 99": func(r *record) { r.Status = 99 }, "status 600": func(r *record) { r.Status = 600 },
	} {
		changed := whole
		change(&changed)
		if err := changed.check(); err == nil {
			t.Errorf("a record was read without its %s", name)
		}
	}
}
