package catalog

import "testing"

func TestModeReadsOpenCodesNamesAndNoModelsOwn(t *testing.T) {
	prices := pinned(t)
	for _, test := range []struct {
		provider, name, model, tier string
	}{
		{"openai", "gpt-5.6-sol-fast", "gpt-5.6-sol", "fast"},
		{"openai", "gpt-5.6-sol-flex", "gpt-5.6-sol", "flex"},
		{"openai", "gpt-6-astra-ultrafast", "gpt-6-astra", "ultrafast"},
		{"openai", "gpt-5.6-sol-pro", "gpt-5.6-sol", "standard"},
		{"anthropic", "claude-opus-5-5-fast", "claude-opus-5-5", "fast"},
		// The sheet prices these names as they stand.
		{"openai", "o3-pro", "", ""},
		{"openai", "gpt-5.5-pro", "", ""},
		{"openai", "gpt-5.6-sol", "", ""},
		// No sheet names the model behind these.
		{"openai", "gpt-99-fast", "", ""},
		{"anthropic", "claude-opus-5-5-flex", "", ""},
		{"nobody", "gpt-5.6-sol-fast", "", ""},
	} {
		mode, found := prices.Mode(test.provider, test.name)
		if found != (test.model != "") || mode.Model != test.model || mode.ServiceTier != test.tier {
			t.Errorf("%s/%s: %+v, %v", test.provider, test.name, mode, found)
		}
	}
}

func TestLacksTierIsOfAModelTheSheetNames(t *testing.T) {
	prices := pinned(t)
	for _, test := range []struct {
		provider, model, tier string
		want                  bool
	}{
		{"openai", "gpt-6.1-sol", "fast", false},
		{"openai", "gpt-6.1-terra", "ultrafast", true},
		{"openai", "gpt-99", "fast", false},
		{"openai", "codex-auto-review", "flex", false},
		{"openai", "codex-auto-review", "ultrafast", true},
		{"nobody", "gpt-6.1-sol", "fast", false},
	} {
		if got := prices.LacksTier(test.provider, test.model, test.tier); got != test.want {
			t.Errorf("%s/%s in %s: %v", test.provider, test.model, test.tier, got)
		}
	}
}
