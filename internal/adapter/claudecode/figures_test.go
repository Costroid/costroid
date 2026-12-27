package claudecode

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/focus"
)

// TestADurationIsReadToTheNanosecond reads a result's duration in
// milliseconds, written as a number or as text of one.
func TestADurationIsReadToTheNanosecond(t *testing.T) {
	for raw, want := range map[string]time.Duration{
		`1500`: 1500 * time.Millisecond, `"1500"`: 1500 * time.Millisecond, `1.5e3`: 1500 * time.Millisecond, `0`: 0,
		`2.5`: 2500 * time.Microsecond, `0.000001`: time.Nanosecond, `12.3456789`: 12345678 * time.Nanosecond, `0.0000009`: 0, `1e-9`: 0,
	} {
		if got, read := milliseconds(json.RawMessage(raw)); !read || got != want {
			t.Errorf("%s ms reads %s (%t), want %s", raw, got, read, want)
		}
	}
	for _, raw := range []string{``, `null`, `"soon"`, `true`, `1e20`} {
		if got, read := milliseconds(json.RawMessage(raw)); read {
			t.Errorf("%s was read as %s", raw, got)
		}
	}
}

// TestARunsWindowHoldsItsMessagesAndItsDuration takes the earlier of the first
// message and the save time less the duration, and the later of the last
// message and the save time.
func TestARunsWindowHoldsItsMessagesAndItsDuration(t *testing.T) {
	at := func(minute int) time.Time { return time.Date(2026, 12, 1, 10, minute, 0, 0, time.UTC) }
	for _, c := range []struct {
		name        string
		first, last int
		minutes     int
		saved       int
		from, to    int
	}{
		{"the duration reaches further back", 5, 9, 8, 10, 2, 10},
		{"the first message is earlier", 1, 9, 8, 10, 1, 10},
		{"a message after the save", 5, 12, 2, 10, 5, 12},
	} {
		span := executionSpan{first: at(c.first), last: at(c.last), duration: time.Duration(c.minutes) * time.Minute}
		if from, to := span.window(at(c.saved)); !from.Equal(at(c.from)) || !to.Equal(at(c.to)) {
			t.Errorf("%s: %s to %s, want minute %d to %d", c.name, from, to, c.from, c.to)
		}
	}
	span := executionSpan{}
	for _, stamp := range []string{"2026-12-01T10:04:00Z", "2026-12-01T10:02:00Z", "2026-12-01T10:06:00Z", "2026-12-01T10:05:00Z"} {
		span.add(executionMessage{Timestamp: json.RawMessage(`"` + stamp + `"`), Duration: json.RawMessage(`60000`)})
	}
	span.add(executionMessage{Timestamp: json.RawMessage(`null`), Duration: json.RawMessage(`0`)})
	if !span.first.Equal(at(2)) || !span.last.Equal(at(6)) || span.duration != time.Minute || span.untimed != 0 {
		t.Errorf("%+v, want minutes 2 to 6 and one minute", span)
	}
}

// TestARunThatSpentItsWholeCapWasHeld grades a run by its own total: one that
// ended at the cap was held, and one a cent past it was not.
func TestARunThatSpentItsWholeCapWasHeld(t *testing.T) {
	stated := Cap{USD: usd("5"), Args: "--max-budget-usd 5"}
	for total, grade := range map[string]string{"4.99": adapter.GradeAgentFlag, "5": adapter.GradeAgentFlag, "5.01": adapter.GradeNone} {
		if got := stated.grade(runEnding{total: usd(total)}); got.Grade != grade {
			t.Errorf("a run of USD %s under a cap of 5 grades %s, want %s: %s", total, got.Grade, grade, got.Note)
		}
	}
	if total := statedUSD(json.RawMessage(`0`)); total == nil || total.Sign() != 0 {
		t.Errorf("a run of USD 0 states %v", total)
	}
	if total := statedUSD(json.RawMessage(`-0.01`)); total != nil {
		t.Errorf("a total below zero states %s", total)
	}
}

// TestTheBudgetFlagIsReadAsAShellReadsIt finds the last --max-budget-usd in the
// words a POSIX shell makes of the stated arguments.
func TestTheBudgetFlagIsReadAsAShellReadsIt(t *testing.T) {
	for args, want := range map[string]string{
		"--max-budget-usd 5":                             "5",
		"--max-budget-usd\t5":                            "5",
		"--max-budget-usd\r\n5\r\n":                      "5",
		"--max-budget-usd  '5' --x":                      "5",
		`--max-budget-usd=5 --max-budget-usd 6`:          "6",
		`--max-budget-usd 6 --max-budget-usd=5`:          "5",
		`--max-budget-usd \5`:                            "5",
		`"--max-budget-usd" 5`:                           "5",
		`--max-budget"-usd" 5`:                           "5",
		`--p "say \"--max-budget-usd 9\"" --max-turns 1`: "none",
		`--p 'a\' --max-budget-usd 5`:                    "5",
		`--p "a\\" --max-budget-usd 5`:                   "5",
		`--p "" --max-budget-usd 5`:                      "5",
		`--p "--max-budget-usd" 7`:                       "7",
		`--max-budget-usd`:                               "",
		`--max-budget-usd --max-turns 5`:                 "",
		`--max-budget-usd --max-budget-usd=5`:            "5",
		`--max-budget-usd "5\.0"`:                        `5\.0`,
		`--max-budget-usd "\$5"`:                         `$5`,
		`--max-budget-usd '\$5'`:                         `\$5`,
		`--max-budget-usd 5\`:                            `5\`,
	} {
		value, stated, err := budgetFlag(args)
		if err != nil {
			t.Errorf("%q: %v", args, err)
			continue
		}
		if !stated {
			value = "none"
		}
		if value != want {
			t.Errorf("%q states %q, want %q", args, value, want)
		}
	}
	for _, args := range []string{`--p "a\"`, `--p 'a`, `"`} {
		if value, _, err := budgetFlag(args); err == nil {
			t.Errorf("%q was read as %q", args, value)
		}
	}
}

// TestEachCountOfARequestIsHeldToTheBound refuses a request where any one of
// its counts, or their sum, is past what one request can hold.
func TestEachCountOfARequestIsHeldToTheBound(t *testing.T) {
	if got, err := contextInput(1, 20, 300); err != nil || got != 321 {
		t.Errorf("1, 20 and 300 tokens hold %d (%v), want 321", got, err)
	}
	if got, err := contextInput(requestBound-2, 1, 1); err != nil || got != requestBound {
		t.Errorf("the bound itself was refused: %d, %v", got, err)
	}
	for _, c := range [][3]int64{{requestBound + 1, 0, 0}, {0, requestBound + 1, 0}, {0, 0, requestBound + 1}, {requestBound - 1, 1, 1}, {1 << 62, 1 << 62, 1 << 62}} {
		if got, err := contextInput(c[0], c[1], c[2]); err == nil {
			t.Errorf("%v holds %d", c, got)
		}
	}
}

// TestWritesWithNoLifetimeGoToTheClassTheRunAssumes splits 100 written tokens.
func TestWritesWithNoLifetimeGoToTheClassTheRunAssumes(t *testing.T) {
	for _, c := range []struct {
		created, five, one int64
		unsplit            focus.TokenClass
		wantFive, wantOne  int64
		assumed            focus.TokenClass
	}{
		{100, 60, 40, focus.CacheWrite5m, 60, 40, ""},
		{100, 60, 10, focus.CacheWrite5m, 90, 10, focus.CacheWrite5m},
		{100, 60, 10, focus.CacheWrite1h, 60, 40, focus.CacheWrite1h},
		{0, 0, 0, focus.CacheWrite1h, 0, 0, ""},
	} {
		five, one, assumed, err := splitWrites(c.created, c.five, c.one, c.unsplit)
		if err != nil || five != c.wantFive || one != c.wantOne || assumed != c.assumed {
			t.Errorf("%+v: %d and %d, %q assumed, %v", c, five, one, assumed, err)
		}
	}
	for _, c := range [][3]int64{{100, 101, 0}, {100, 0, 101}, {100, 60, 41}} {
		if _, _, _, err := splitWrites(c[0], c[1], c[2], focus.CacheWrite5m); err == nil {
			t.Errorf("%v was split", c)
		}
	}
}

// TestTheTotalsAreHeldToTheFilesByClass compares a run's totals with its
// session files' 100 uncached input, 50 read, 20 and 5 written, 30 output and
// 7 thinking tokens.
func TestTheTotalsAreHeldToTheFilesByClass(t *testing.T) {
	requests := []adapter.Request{
		{Model: "m", Tokens: adapter.Tokens{InputUncached: 60, CacheRead: 50, CacheWrite5m: 20, Output: 10, ReasoningOutput: 7}},
		{Model: "m", Tokens: adapter.Tokens{InputUncached: 40, CacheWrite1h: 5, Output: 20}},
	}
	held := modelUsage{InputTokens: 100, CacheRead: 50, CacheCreated: 25, OutputTokens: 30, Thinking: 7}
	for _, c := range []struct {
		name    string
		change  func(*modelUsage)
		agrees  bool
		outside modelUsage
	}{
		{"the same", func(*modelUsage) {}, true, modelUsage{}},
		{"a request outside the conversation", func(u *modelUsage) { u.InputTokens, u.OutputTokens, u.Thinking = 1300, 33, 9 }, true,
			modelUsage{InputTokens: 1200, OutputTokens: 3, Thinking: 2, context: 1200}},
		{"fewer thinking tokens", func(u *modelUsage) { u.InputTokens, u.Thinking = 101, 5 }, true, modelUsage{InputTokens: 1, context: 1}},
		{"more output alone", func(u *modelUsage) { u.OutputTokens = 31 }, false, modelUsage{}},
		{"less output", func(u *modelUsage) { u.InputTokens, u.OutputTokens = 200, 29 }, false, modelUsage{}},
		{"less input", func(u *modelUsage) { u.InputTokens = 99 }, false, modelUsage{}},
		{"more reads", func(u *modelUsage) { u.InputTokens, u.CacheRead = 200, 51 }, false, modelUsage{}},
		{"fewer reads", func(u *modelUsage) { u.InputTokens, u.CacheRead = 200, 49 }, false, modelUsage{}},
		{"more writes", func(u *modelUsage) { u.InputTokens, u.CacheCreated = 200, 26 }, false, modelUsage{}},
	} {
		usage := held
		c.change(&usage)
		outside, agrees := outsideConversation(requests, map[string]modelUsage{"m": usage}, nil)
		if agrees != c.agrees || agrees && outside["m"] != c.outside {
			t.Errorf("%s: agrees %t with %+v outside; want %t with %+v", c.name, agrees, outside["m"], c.agrees, c.outside)
		}
	}
	if _, agrees := outsideConversation(requests, map[string]modelUsage{"another": held}, nil); agrees {
		t.Error("a model the totals do not name agrees")
	}
}

// TestACountIsAWholeNumberOfTokens reads a count as a result writes it.
func TestACountIsAWholeNumberOfTokens(t *testing.T) {
	for raw, want := range map[string]int64{
		``: 0, `null`: 0, `0`: 0, `-0`: 0, `7`: 7, `"7"`: 7, `7.0`: 7, `70`: 70, `1.20e2`: 120, `1200e-2`: 12, `9223372036854775807`: 9223372036854775807,
	} {
		if got, err := wholeCount(json.RawMessage(raw)); err != nil || got != want {
			t.Errorf("%q counts %d (%v), want %d", raw, got, err, want)
		}
	}
	for _, raw := range []string{`-1`, `1.5`, `15e-1`, `9223372036854775808`, `1e19`, `1e99999999999`, `1e-99999999999`, `"many"`, `{}`} {
		if got, err := wholeCount(json.RawMessage(raw)); err == nil {
			t.Errorf("%s counts %d", raw, got)
		}
	}
}

// TestAFilesSpanIsItsEarliestAndLatestLine reads the span of a session file
// whose lines are out of order.
func TestAFilesSpanIsItsEarliestAndLatestLine(t *testing.T) {
	at := func(minute int) time.Time { return time.Date(2026, 12, 1, 10, minute, 0, 0, time.UTC) }
	facts := fileFacts{sessions: map[string]bool{}}
	for _, minute := range []int{4, 2, 6, 5} {
		facts.observe(sessionLine{at: at(minute), sidechain: minute == 4})
	}
	facts.observe(sessionLine{sessionID: "s"})
	if !facts.first.Equal(at(2)) || !facts.last.Equal(at(6)) || !facts.sidechain || !facts.sessions["s"] {
		t.Errorf("%+v, want minutes 2 to 6 of a side chain", facts)
	}
}
