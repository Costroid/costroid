package run

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/focus"
)

// TestRowsPriceTheTierAsked prices one request of 1000 uncached input, 1000
// cache read and 100 output tokens in the tier its agent asked for. At the
// sheet's prices of 2026-12-23 GPT-6.1 Sol costs USD 2.00, 0.10 and 10.00 for
// a million of each at the standard tier, so 0.0031: twice that in the fast
// tier, half in flex and six times in ultrafast. Claude Opus 5.5 costs USD 4,
// 0.20 and 20, so 0.0062, and twice that in the fast tier. Claude Fable 5.2 in
// the fast tier costs USD 16, 0.40 and 80, so 0.0244.
func TestRowsPriceTheTierAsked(t *testing.T) {
	for _, test := range []struct {
		name, provider, model, tier string
		asked, named                bool
		want, wantModel, wantTier   string
		note                        string
	}{
		{"codex at the standard tier", "openai", "gpt-6.1-sol", "standard", true, false, "0.0031", "gpt-6.1-sol", "standard", ""},
		{"codex in fast", "openai", "gpt-6.1-sol", "fast", true, false, "0.0062", "gpt-6.1-sol", "fast", "priced at the fast service tier the run asked for"},
		{"codex in flex", "openai", "gpt-6.1-sol", "flex", true, false, "0.00155", "gpt-6.1-sol", "flex", "priced at the flex service tier the run asked for"},
		{"codex in a tier the sheet lacks", "openai", "gpt-6.1-terra", "ultrafast", true, false, "0.00155", "gpt-6.1-terra", "standard", "asked for the ultrafast service tier, in which the catalog holds no price for the model"},
		{"opencode's flex name", "openai", "gpt-6.1-sol-flex", "standard", false, true, "0.00155", "gpt-6.1-sol", "flex", "gpt-6.1-sol-flex is gpt-6.1-sol in the flex service tier"},
		{"opencode's ultrafast name", "openai", "gpt-6.1-sol-ultrafast", "standard", false, true, "0.0186", "gpt-6.1-sol", "ultrafast", "in the ultrafast service tier"},
		{"opencode's pro name", "openai", "gpt-6.1-sol-pro", "standard", false, true, "0.0031", "gpt-6.1-sol", "standard", "gpt-6.1-sol-pro is gpt-6.1-sol in its pro mode, at the model's own prices"},
		{"foundry's fast name", "anthropic", "claude-fable-5-2-fast", "fast", false, true, "0.0244", "claude-fable-5-2", "fast", "claude-fable-5-2-fast is claude-fable-5-2 in the fast service tier"},
		{"opencode's fast name", "anthropic", "claude-opus-5-5-fast", "standard", false, true, "0.0124", "claude-opus-5-5", "fast", "in the fast service tier"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := haikuRequest("r", adapter.Tokens{InputUncached: 1000, CacheRead: 1000, Output: 100})
			request.Provider, request.Model, request.ServiceTier = test.provider, test.model, test.tier
			request.TierAsked, request.ModeNamed = test.asked, test.named
			var rows bytes.Buffer
			result, err := Record(Options{Rows: &rows, Catalog: pinned(t)}, "codex", adapter.Report{CostBasis: focus.Measured, Requests: []adapter.Request{request}})
			if err != nil {
				t.Fatal(err)
			}
			if err := checkListTotal(result.ListTotal, test.want); err != nil {
				t.Error(err)
			}
			if len(result.FallbackModels) != 0 {
				t.Errorf("fallback for %v", result.FallbackModels)
			}
			for _, row := range parseRows(t, rows.Bytes()) {
				description := row["ChargeDescription"].(string)
				if tagOf(row, focus.TagModel) != test.wantModel || row["x_CostroidServiceTier"] != test.wantTier || !strings.Contains(description, test.note) {
					t.Errorf("%v in %v: %q", tagOf(row, focus.TagModel), row["x_CostroidServiceTier"], description)
				}
				if test.note == "" && strings.Contains(description, "service tier") {
					t.Errorf("a standard row notes a tier: %q", description)
				}
			}
		})
	}
}

// TestTheReviewerInATierItsStandInLacksIsPricedAtStandard prices Codex's
// reviewer in a run that asked for ultrafast. The sheet names neither the
// reviewer's model nor that tier for gpt-5.6-luna, whose price stands in, and
// the sheet's highest price is no measure of either.
func TestTheReviewerInATierItsStandInLacksIsPricedAtStandard(t *testing.T) {
	total := func(tier string) string {
		request := haikuRequest("r", adapter.Tokens{InputUncached: 1000, CacheRead: 1000, Output: 100})
		request.Provider, request.Model, request.ServiceTier, request.TierAsked = "openai", "codex-auto-review", tier, true
		result, err := Record(Options{Rows: &bytes.Buffer{}, Catalog: pinned(t)}, "codex", adapter.Report{CostBasis: focus.Measured, Requests: []adapter.Request{request}})
		if err != nil {
			t.Fatal(err)
		}
		return result.ListTotal.String()
	}
	if standard, asked := total("standard"), total("ultrafast"); standard != asked {
		t.Errorf("USD %s in ultrafast, want the standard tier's USD %s", asked, standard)
	}
}

// TestPricesModelsStandsAboveOpenCodesModes holds that a name costroid.yml
// says how to price is priced as it says.
func TestPricesModelsStandsAboveOpenCodesModes(t *testing.T) {
	prices := pinned(t)
	names, problems := prices.Names([]catalog.Entry{{Name: "gpt-6.1-sol-flex", PriceAs: "openai/gpt-6.1-terra"}})
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	request := haikuRequest("r", adapter.Tokens{Output: 1000})
	request.Provider, request.Model, request.ModeNamed = "openai", "gpt-6.1-sol-flex", true
	var rows bytes.Buffer
	if _, err := Record(Options{Rows: &rows, Catalog: prices, Names: names}, "opencode", adapter.Report{CostBasis: focus.Measured, Requests: []adapter.Request{request}}); err != nil {
		t.Fatal(err)
	}
	row := parseRows(t, rows.Bytes())[0]
	if tagOf(row, focus.TagModel) != "gpt-6.1-sol-flex" || row["SkuId"] != "openai/gpt-6.1-terra/output" {
		t.Errorf("%v %v", tagOf(row, focus.TagModel), row["SkuId"])
	}
}
