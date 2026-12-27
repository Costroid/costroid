package run

import (
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/gateway"
)

// TestTheOvershootBoundTakesTheHighestRateARequestCanMeet works the bound out
// by hand: the parallel requests and one more, each as large as the key lets a
// request be, at the highest list price per million tokens such a request can
// meet. In November Gemini 2.5 Pro had a long tier for requests of over 200,000
// tokens. The United States residency multiplier is 1.1. A model that the
// sheet does not name may be dearer than the version whose price stands in
// for it, so its bound is at the sheet's fallback.
func TestTheOvershootBoundTakesTheHighestRateARequestCanMeet(t *testing.T) {
	for name, check := range map[string]struct {
		provider, model, region string
		day                     string
		parallel, largest       int64
		want                    string
	}{
		"up to the boundary, output at USD 10":   {"google", "gemini-2.5-pro", "global", "2026-11-25", 4, 200_000, "10"},
		"past the boundary, output at USD 15":    {"google", "gemini-2.5-pro", "global", "2026-11-25", 4, 300_000, "22.5"},
		"no residency, output at USD 20":         {"anthropic", "claude-opus-5-5", "global", "2026-12-23", 4, 200_000, "20"},
		"United States residency, USD 20 by 1.1": {"anthropic", "claude-opus-5-5", "us", "2026-12-23", 4, 200_000, "22"},
		"a version not named, USD 80":            {"anthropic", "claude-opus-5-9", "global", "2026-12-23", 4, 200_000, "80"},
	} {
		at, err := time.Parse(time.DateOnly, check.day)
		if err != nil {
			t.Fatal(err)
		}
		request := adapter.Request{Provider: check.provider, Model: check.model, ServiceTier: "standard", Region: check.region, Start: at, End: at}
		bound, err := overshootBound(pinned(t), gateway.Grant{MaxParallel: check.parallel, MaxRequestTokens: check.largest}, request)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if bound.String() != check.want {
			t.Errorf("%s: USD %s, want USD %s", name, bound, check.want)
		}
	}
}
