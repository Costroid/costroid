package catalog

import (
	"testing"
	"testing/fstest"
)

// TestTheShapesASuggestionReads holds Suggest to the shapes Amazon Bedrock
// gives a model, as its pages name them on 2026-12-07: a model id, a
// geography's inference profile id and the global one, with the version
// suffix some models carry and without it. A name of any other shape, a
// shape whose model the developer's sheet does not price, and a developer
// with no sheet read as nothing.
func TestTheShapesASuggestionReads(t *testing.T) {
	pinned, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"anthropic.claude-opus-5-5":                        "anthropic/claude-opus-5-5",
		"us.anthropic.claude-opus-5-5":                     "anthropic/claude-opus-5-5",
		"us.anthropic.claude-opus-5-5-v1:0":                "anthropic/claude-opus-5-5",
		"eu.anthropic.claude-sonnet-4-5-20250929-v1:0":     "anthropic/claude-sonnet-4-5-20250929",
		"apac.anthropic.claude-sonnet-4-5-20250929-v1:0":   "anthropic/claude-sonnet-4-5-20250929",
		"au.anthropic.claude-haiku-5-5":                    "anthropic/claude-haiku-5-5",
		"jp.anthropic.claude-haiku-5-5":                    "anthropic/claude-haiku-5-5",
		"in.anthropic.claude-haiku-5-5":                    "anthropic/claude-haiku-5-5",
		"global.anthropic.claude-sonnet-4-5-20250929-v1:0": "anthropic/claude-sonnet-4-5-20250929",
		"openai.gpt-6.1-sol":                               "openai/gpt-6.1-sol",
		"us.openai.gpt-6.1-sol":                            "openai/gpt-6.1-sol",
		"global.openai.gpt-6.1-sol":                        "openai/gpt-6.1-sol",
		"corp-claude-opus":                                 "",
		"claude-opus-5-5":                                  "",
		"anthropic/claude-opus-5-5":                        "",
		"us.anthropic.claude-opus-9-9":                     "",
		"us.anthropic.claude-opus-5-5-v1":                  "",
		"xx.anthropic.claude-opus-5-5":                     "",
		"us.anthropic.gpt-6.1-sol":                         "",
		"us.google.gemini-2.5-pro":                         "",
		"us.meta.llama3-3-70b-instruct-v1:0":               "",
		"US.anthropic.claude-opus-5-5":                     "",
	} {
		target, found := pinned.Suggest(name)
		if got := map[bool]string{true: target.String()}[found]; got != want {
			t.Errorf("Suggest(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestNoSuggestionWhenTwoModelsFit holds Suggest to say nothing of a name two
// models of the sheet fit: one whose exact name is the name with its version
// suffix, and one whose exact name is the name without it. Without the
// second model the name reads as the first.
func TestNoSuggestionWhenTwoModelsFit(t *testing.T) {
	sheet := func(models ...string) fstest.MapFS {
		rows := ""
		for index, model := range models {
			if index > 0 {
				rows += ","
			}
			rows += `{"RowType":"unit_price","SkuPriceId":"anthropic:` + model + `:global:standard:output","ModelId":"` + model +
				`","RegionId":"global","ServiceTier":"standard","TokenClass":"output","ListUnitPrice":"1","PricingUnit":"1000000 Tokens","EffectiveStart":"2026-11-01"}`
		}
		return fstest.MapFS{"anthropic-2026-11-01.json": {Data: []byte(`{"Provider":"anthropic","ServiceProviderName":"Anthropic","SheetDate":"2026-11-01","rows":[` + rows + `]}`)}}
	}
	const name = "us.anthropic.claude-haiku-9-v1:0"
	both, err := Parse("0.0.1", sheet("claude-haiku-9", "claude-haiku-9-v1:0"))
	if err != nil {
		t.Fatal(err)
	}
	if target, found := both.Suggest(name); found {
		t.Errorf("two models fit %s, and it reads as %s", name, target)
	}
	one, err := Parse("0.0.1", sheet("claude-haiku-9"))
	if err != nil {
		t.Fatal(err)
	}
	if target, found := one.Suggest(name); !found || target.String() != "anthropic/claude-haiku-9" {
		t.Errorf("one model fits %s, and it reads as %v, %v", name, target, found)
	}
}

// TestUnpricedReadsEverySheetAndAnOpenCodeModel holds Unpriced to a name no
// unit price of any sheet names. A provider/model name is read on that
// provider's sheet, as OpenCode names a model.
func TestUnpricedReadsEverySheetAndAnOpenCodeModel(t *testing.T) {
	pinned, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for model, want := range map[string]bool{
		"claude-opus-5-5":              false,
		"gpt-6.1-sol":                  false,
		"composer-2.5":                 false,
		"anthropic/claude-haiku-5-5":   false,
		"corp-claude-opus":             true,
		"anthropic/corp-claude":        true,
		"litellm/claude-haiku-5-5":     true,
		"us.anthropic.claude-opus-5-5": true,
		"openai/gpt-6.1-sol-flex":      false,
		"gpt-6.1-sol-flex":             true,
	} {
		if got := pinned.Unpriced(model); got != want {
			t.Errorf("Unpriced(%q) = %v, want %v", model, got, want)
		}
	}
}
