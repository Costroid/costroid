package codex

import (
	"math"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/catalog"
)

// TestATurnsInputIsSplitIntoItsParts takes the cached tokens and the cache
// writes out of a turn's input, up to an input of nothing else.
func TestATurnsInputIsSplitIntoItsParts(t *testing.T) {
	for _, c := range []struct {
		turn usage
		want adapter.Tokens
	}{
		{usage{InputTokens: 1000, CachedInput: 300, CacheWriteInput: 200, OutputTokens: 50, ReasoningOutput: 20},
			adapter.Tokens{InputUncached: 500, CacheRead: 300, CacheWrite30m: 200, Output: 50, ReasoningOutput: 20, CachedInputReported: 300}},
		{usage{InputTokens: 500, CachedInput: 300, CacheWriteInput: 200}, adapter.Tokens{CacheRead: 300, CacheWrite30m: 200, CachedInputReported: 300}},
		{usage{InputTokens: 300, CachedInput: 300}, adapter.Tokens{CacheRead: 300, CachedInputReported: 300}},
		{usage{InputTokens: 200, CacheWriteInput: 200}, adapter.Tokens{CacheWrite30m: 200}},
	} {
		if got, err := c.turn.tokens(); err != nil || got != c.want {
			t.Errorf("%+v gives %+v (%v), want %+v", c.turn, got, err, c.want)
		}
	}
	for _, turn := range []usage{
		{InputTokens: 499, CachedInput: 300, CacheWriteInput: 200}, {InputTokens: 299, CachedInput: 300}, {InputTokens: 199, CacheWriteInput: 200},
	} {
		if got, err := turn.tokens(); err == nil {
			t.Errorf("%+v gives %+v", turn, got)
		}
	}
}

// TestUsagesAddAndSubtractFieldByField adds two usages, each field with
// figures of its own, takes one from the sum again, and refuses a count below
// zero and a sum past the largest count in any field.
func TestUsagesAddAndSubtractFieldByField(t *testing.T) {
	one := usage{InputTokens: 1, CachedInput: 20, CacheWriteInput: 300, OutputTokens: 4000, ReasoningOutput: 50000}
	two := usage{InputTokens: 7, CachedInput: 60, CacheWriteInput: 500, OutputTokens: 4000, ReasoningOutput: 30000}
	sum := usage{InputTokens: 8, CachedInput: 80, CacheWriteInput: 800, OutputTokens: 8000, ReasoningOutput: 80000}
	if got, ok := one.plus(two); !ok || got != sum {
		t.Errorf("the sum is %+v (%t), want %+v", got, ok, sum)
	}
	if got := sum.minus(two); got != one {
		t.Errorf("the difference is %+v, want %+v", got, one)
	}
	for name, field := range map[string]func(*usage) *int64{
		"input": func(u *usage) *int64 { return &u.InputTokens }, "cached": func(u *usage) *int64 { return &u.CachedInput },
		"written": func(u *usage) *int64 { return &u.CacheWriteInput }, "output": func(u *usage) *int64 { return &u.OutputTokens },
		"reasoning": func(u *usage) *int64 { return &u.ReasoningOutput },
	} {
		var below, most, rest, past usage
		*field(&below), *field(&most), *field(&rest), *field(&past) = -1, math.MaxInt64-5, 5, 6
		if got, ok := below.plus(one); ok {
			t.Errorf("%s below zero gives %+v", name, got)
		}
		if got, ok := one.plus(below); ok {
			t.Errorf("%s below zero added gives %+v", name, got)
		}
		if got, ok := most.plus(rest); !ok || *field(&got) != math.MaxInt64 {
			t.Errorf("%s up to the largest count gives %+v (%t)", name, got, ok)
		}
		if got, ok := most.plus(past); ok {
			t.Errorf("%s past the largest count gives %+v", name, got)
		}
	}
}

// TestAStreamsTurnRunsFromItsStartToItsEnd dates two turns by the lines around
// them. A web search belongs to its own turn, and each turn is priced at the
// global endpoint.
func TestAStreamsTurnRunsFromItsStartToItsEnd(t *testing.T) {
	at := func(minute int) time.Time { return time.Date(2026, 12, 1, 10, minute, 0, 0, time.UTC) }
	session := replaySession("gpt-5.6-sol")
	for minute, line := range []string{
		`{"type":"thread.started","thread_id":"t"}`,
		`{"type":"turn.started"}`,
		`{"type":"item.completed","item":{"type":"web_search","action":{"type":"search","query":"q"}}}`,
		`{"type":"turn.completed","usage":{"input_tokens":100,"output_tokens":10}}`,
		`{"type":"turn.started"}`,
		`{"type":"turn.completed","usage":{"input_tokens":300,"output_tokens":15}}`,
	} {
		if err := session.Feed([]byte(line), at(minute)); err != nil {
			t.Fatal(err)
		}
	}
	report, err := session.Finish()
	if err != nil || len(report.Requests) != 2 {
		t.Fatalf("%d requests, %v", len(report.Requests), err)
	}
	for i, want := range []struct {
		start, end              time.Time
		input, output, searches int64
	}{{at(1), at(3), 100, 10, 1}, {at(4), at(5), 200, 5, 0}} {
		got := report.Requests[i]
		if !got.Start.Equal(want.start) || !got.End.Equal(want.end) || got.Region != catalog.RegionGlobal || int64(got.WebSearches) != want.searches ||
			got.Tokens != (adapter.Tokens{InputUncached: want.input, Output: want.output}) {
			t.Errorf("turn %d is %+v, want %+v", i+1, got, want)
		}
	}
}
