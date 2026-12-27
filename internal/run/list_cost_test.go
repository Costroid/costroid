package run

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/focus"
)

// TestARequestCostsItsTokensAtItsOwnTierAndRegion works each request out by
// hand at the list prices of its day, in USD per million tokens. Gemini 2.5
// Pro in November was 1.25 for input and 0.125 for a cache read, and 2.50 and
// 0.25 past 200,000 input tokens. GPT-5.6 Luna at GitHub is 0.20 for input and
// 0.25 for a cache write, and 0.40 and 0.50 past 200,000. A turn that states
// no whole input is priced at the tier the sum of its own input reaches.
func TestARequestCostsItsTokensAtItsOwnTierAndRegion(t *testing.T) {
	const november, december = "2026-11-25", "2026-12-23"
	for name, check := range map[string]struct {
		provider, model, region, day string
		grain                        adapter.Grain
		input                        int64
		tokens                       adapter.Tokens
		cost, uncached               string
	}{
		"a cache read at 0.20 and the United States' 1.1": {
			"anthropic", "claude-opus-5-5", "us", december, adapter.PerRequest, 1_000_000,
			adapter.Tokens{CacheRead: 1_000_000}, "0.22", "4.4",
		},
		"a cache read of a long request": {
			"google", "gemini-2.5-pro", "global", november, adapter.PerRequest, 300_000,
			adapter.Tokens{CacheRead: 300_000}, "0.075", "2.5",
		},
		"a turn of 190,000 input tokens": {
			"google", "gemini-2.5-pro", "global", november, adapter.PerTurn, 0,
			adapter.Tokens{InputUncached: 150_000, CacheRead: 40_000}, "0.1925", "1.25",
		},
		"a turn of 210,000 input tokens": {
			"google", "gemini-2.5-pro", "global", november, adapter.PerTurn, 0,
			adapter.Tokens{InputUncached: 150_000, CacheRead: 60_000}, "0.39", "2.5",
		},
		"a turn past the boundary by its cache writes": {
			"github-copilot", "gpt-5.6-luna", "global", december, adapter.PerTurn, 0,
			adapter.Tokens{InputUncached: 120_000, CacheWrite5m: 30_000, CacheWrite1h: 30_000, CacheWrite30m: 30_000}, "0.093", "0.4",
		},
	} {
		t.Run(name, func(t *testing.T) {
			at, err := time.Parse(time.DateOnly, check.day)
			if err != nil {
				t.Fatal(err)
			}
			request := adapter.Request{
				ID: "one", Provider: check.provider, Model: check.model, Grain: check.grain, ServiceTier: "standard", Region: check.region,
				Start: at, End: at, ContextInputTokens: check.input, Tokens: check.tokens,
			}
			var out bytes.Buffer
			result, err := Record(Options{Rows: &out, Catalog: pinned(t)}, "claude-code", adapter.Report{CostBasis: focus.Measured, Requests: []adapter.Request{request}})
			if err != nil {
				t.Fatal(err)
			}
			if got := result.ListTotal.String(); got != check.cost {
				t.Errorf("costs USD %s, want USD %s", got, check.cost)
			}
			for _, row := range parseRows(t, out.Bytes()) {
				class := focus.TokenClass(row["SkuMeter"].(string))
				if got := tagOf(row, focus.TagUncachedUnitPrice); class.Cached() && got != check.uncached {
					t.Errorf("%s states USD %q for uncached input, want USD %s", class, got, check.uncached)
				}
			}
		})
	}
}

// TestWritesGitHubHasNoPriceForAreInput records 100 uncached tokens, 20
// written for five minutes and 3 for an hour on a model GitHub lists no write
// price for: one input row of 123.
func TestWritesGitHubHasNoPriceForAreInput(t *testing.T) {
	at := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	request := adapter.Request{
		ID: "one", Provider: "github-copilot", Model: "gpt-5.4-nano", Grain: adapter.PerRequest, ServiceTier: "standard", Region: "global", Start: at, End: at,
		AssumedWrite: focus.CacheWrite5m, Tokens: adapter.Tokens{InputUncached: 100, CacheWrite5m: 20, CacheWrite1h: 3},
	}
	builder := rowBuilder{catalog: pinned(t), agent: "copilot", enforcement: adapter.Enforcement{Grade: adapter.GradeNone}}
	rows, err := builder.rows(adapter.Report{CostBasis: focus.Measured, Requests: []adapter.Request{request}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].SkuMeter != focus.InputUncached || rows[0].ConsumedQuantity.String() != "123" {
		t.Fatalf("%d rows: %+v", len(rows), rows)
	}
	if strings.Contains(rows[0].ChargeDescription, "lifetime") {
		t.Errorf("a row of input reads %q", rows[0].ChargeDescription)
	}
}

// TestARowSaysItsCacheLifetimeIsAssumed records the same write with its
// lifetime stated and assumed.
func TestARowSaysItsCacheLifetimeIsAssumed(t *testing.T) {
	builder := rowBuilder{catalog: pinned(t), agent: "claude-code", enforcement: adapter.Enforcement{Grade: adapter.GradeNone}}
	for _, assumed := range []focus.TokenClass{"", focus.CacheWrite5m} {
		request := haikuRequest("one", adapter.Tokens{CacheWrite5m: 10})
		request.AssumedWrite = assumed
		rows, err := builder.rows(adapter.Report{CostBasis: focus.Measured, Requests: []adapter.Request{request}})
		if err != nil || len(rows) != 1 {
			t.Fatalf("%d rows, %v", len(rows), err)
		}
		if got := strings.Contains(rows[0].ChargeDescription, "; cache lifetime assumed"); got != (assumed != "") {
			t.Errorf("a lifetime assumed as %q reads %q", assumed, rows[0].ChargeDescription)
		}
	}
}
