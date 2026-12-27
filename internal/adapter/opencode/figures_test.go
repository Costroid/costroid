package opencode

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/focus"
)

// TestAStepsOutputHoldsItsReasoning maps one step of 1,000 input tokens, 300
// read from the cache, 200 written to it, 50 of output and 20 of reasoning.
// OpenCode counts the five apart, so the model read 1,500 and wrote 70.
func TestAStepsOutputHoldsItsReasoning(t *testing.T) {
	finished := func(input, read, written, output, reasoning int64) step {
		t.Helper()
		var s step
		text, err := json.Marshal(map[string]any{"id": "one", "tokens": map[string]any{
			"input": input, "output": output, "reasoning": reasoning, "cache": map[string]int64{"read": read, "write": written}}})
		if err == nil {
			err = json.Unmarshal(text, &s)
		}
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	end := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	parts := adapter.Tokens{InputUncached: 1000, CacheRead: 300, Output: 70, ReasoningOutput: 20}
	five, half := parts, parts
	five.CacheWrite5m, half.CacheWrite30m = 200, 200
	for _, c := range []struct {
		provider string
		want     adapter.Tokens
		class    focus.TokenClass
	}{{"anthropic", five, focus.CacheWrite5m}, {"openai", half, focus.CacheWrite30m}} {
		s := &Session{model: model{provider: c.provider, id: "m"}, sessionID: "ses"}
		got, err := s.request(finished(1000, 300, 200, 50, 20), end)
		if err != nil || got.Tokens != c.want || got.AssumedWrite != c.class || got.ContextInputTokens != 1500 || got.ID != "ses:one" || !got.Start.Equal(end) {
			t.Errorf("%s: %+v (%v), want %+v as %q", c.provider, got, err, c.want, c.class)
		}
	}
	s := &Session{model: model{provider: "anthropic", id: "m"}, stepOpen: true, stepStart: end.Add(-time.Minute)}
	if got, err := s.request(finished(1, 0, 0, 1, 0), end); err != nil || !got.Start.Equal(end.Add(-time.Minute)) || got.AssumedWrite != "" {
		t.Errorf("a step without a cache write: %+v (%v)", got, err)
	}
	if got, err := s.request(finished(math.MaxInt64-10, 1, 2, 3, 4), end); err != nil || got.ContextInputTokens != math.MaxInt64-7 {
		t.Errorf("counts that fill what is held: %+v (%v)", got, err)
	}
	for _, refused := range []step{
		finished(-1, 5, 5, 5, 5), finished(5, -1, 5, 5, 5), finished(5, 5, -1, 5, 5), finished(5, 5, 5, -1, 5), finished(5, 5, 5, 5, -1),
		finished(math.MaxInt64-9, 1, 2, 3, 4),
	} {
		if got, err := s.request(refused, end); err == nil {
			t.Errorf("%+v gives %+v", refused.Tokens, got.Tokens)
		}
	}
}

// TestAStepsTotalIsComparedWithItsParts counts a step whose stated total is
// not the sum of its parts, and no other.
func TestAStepsTotalIsComparedWithItsParts(t *testing.T) {
	s := &Session{model: model{provider: "anthropic", id: "m"}}
	for _, c := range []struct {
		total      string
		mismatched int
	}{{`"total":15,`, 0}, {``, 0}, {`"total":14,`, 1}, {`"total":16,`, 2}} {
		var finished step
		if err := json.Unmarshal([]byte(`{"tokens":{`+c.total+`"input":1,"output":2,"reasoning":3,"cache":{"read":4,"write":5}}}`), &finished); err != nil {
			t.Fatal(err)
		}
		if _, err := s.request(finished, time.Time{}); err != nil || s.mismatched != c.mismatched {
			t.Errorf("after %s %d steps differ (%v), want %d", c.total, s.mismatched, err, c.mismatched)
		}
	}
}

// TestAStatedCostOfNothingIsACost adds the costs OpenCode states, one of them
// zero, and counts the steps that state none.
func TestAStatedCostOfNothingIsACost(t *testing.T) {
	s := &Session{model: model{provider: "anthropic", id: "m"}, notify: make(chan struct{}, 1)}
	for id, cost := range map[string]string{"a": `"cost":0.25,`, "b": `"cost":0,`, "c": `"cost":-1,`, "d": ``, "e": `"cost":0.5,`} {
		s.readStep([]byte(`{"id":"`+id+`",`+cost+`"tokens":{"input":1,"output":2,"reasoning":0,"cache":{"read":0,"write":0}}}`), time.Time{})
	}
	if s.unreadStep != nil || s.stated.String() != "0.75" || s.unstated != 2 || len(s.steps) != 5 {
		t.Errorf("%s stated, %d steps without a cost of %d, %v", s.stated, s.unstated, len(s.steps), s.unreadStep)
	}
	// Milliseconds since the epoch, by date -ud '2026-12-01 10:00:00' +%s.
	at := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for text, want := range map[string]time.Time{"1796119200500": time.Date(2026, 12, 1, 10, 0, 0, 5e8, time.UTC), "1": time.UnixMilli(1), "0": at, "-1": at, "": at, `"x"`: at} {
		if got := timestamp(json.RawMessage(text), at); !got.Equal(want) {
			t.Errorf("%s reads %s, want %s", text, got, want)
		}
	}
}
