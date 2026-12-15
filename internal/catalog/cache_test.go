package catalog

import (
	"testing"
	"time"
)

func TestReleaseReadsEachVersionTheBinaryCarries(t *testing.T) {
	for _, version := range []string{"0.1.0", "0.4.6"} {
		c, err := Release(version)
		if err != nil {
			t.Fatal(err)
		}
		if c.Version() != version {
			t.Errorf("Release(%s) read %s", version, c.Version())
		}
	}
	for _, version := range []string{"", "9.9.9", "../0.4.6", "0.4.6/anthropic-2026-12-06.json", "."} {
		if _, err := Release(version); err == nil {
			t.Errorf("Release(%q) was read", version)
		}
	}
}

// TestPricesCacheTellsNoCacheFromACacheThatReadNothing holds catalog 0.4.6:
// its Anthropic sheet prices a cache read and two writes for
// claude-opus-5-5, and its OpenAI sheet prices only input and output for
// gpt-5.5-pro.
func TestPricesCacheTellsNoCacheFromACacheThatReadNothing(t *testing.T) {
	c, err := Release("0.4.6")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	for _, want := range []struct {
		provider, model string
		cache           bool
	}{
		{"anthropic", "claude-opus-5-5", true},
		{"openai", "gpt-5.5-pro", false},
		{"anthropic", "no-such-model", false},
		{"anthropic", "", true},
		{"no-such-provider", "claude-opus-5-5", false},
	} {
		if got := c.PricesCache(want.provider, want.model, day); got != want.cache {
			t.Errorf("PricesCache(%q, %q) = %v, want %v", want.provider, want.model, got, want.cache)
		}
	}
}
