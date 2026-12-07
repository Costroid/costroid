package config

import (
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/catalog"
)

// TestAPriceEntryNamesAModelItsSheetPrices holds that a name a gateway gives
// a model, a cloud's id with its geography and version, and a name with an @
// version are each a valid entry when price_as names a model its sheet prices,
// and that the statement then prices each name as that model on that sheet.
func TestAPriceEntryNamesAModelItsSheetPrices(t *testing.T) {
	body := `prices:
  models:
    - name: corp-claude-opus
      price_as: anthropic/claude-opus-5-5
    - name: 'us.anthropic.claude-opus-5-5-v1:0'
      price_as: anthropic/claude-opus-5-5
    - name: my-gpt-deployment
      price_as: openai/gpt-6.1-sol
    - name: claude-opus-5-5@20261101
      price_as: anthropic/claude-opus-5-5
`
	if problems, err := Validate([]byte(body)); err != nil || len(problems) != 0 {
		t.Fatalf("%v, %v", problems, err)
	}
	names := statement(t, body)
	for name, want := range map[string]catalog.Target{
		"corp-claude-opus":                  {Provider: "anthropic", Model: "claude-opus-5-5"},
		"us.anthropic.claude-opus-5-5-v1:0": {Provider: "anthropic", Model: "claude-opus-5-5"},
		"my-gpt-deployment":                 {Provider: "openai", Model: "gpt-6.1-sol"},
		"claude-opus-5-5@20261101":          {Provider: "anthropic", Model: "claude-opus-5-5"},
	} {
		if got, stated := names.PriceAs(name); !stated || got != want {
			t.Errorf("%s is priced as %v (%t), want %v", name, got, stated, want)
		}
	}
	if _, stated := names.PriceAs("claude-opus-5-5"); stated {
		t.Error("a name no entry states is priced as another model")
	}
}

// TestAPriceEntryForAModelNoSheetPricesIsAProblem holds that an entry whose
// price_as names a model no unit price of the catalog names, a sheet the
// catalog does not hold, or no provider and model at all is a problem at its
// price_as, and is not applied.
func TestAPriceEntryForAModelNoSheetPricesIsAProblem(t *testing.T) {
	version := loaded(t).Version()
	cases := map[string]string{
		"anthropic/claude-opus-9-9":     "catalog " + version + " prices no model claude-opus-9-9 on the anthropic sheet",
		"bedrock/claude-opus-5-5":       "catalog " + version + " holds no sheet for bedrock",
		"anthropic/fallback":            "catalog " + version + " prices no model fallback on the anthropic sheet",
		"claude-opus-5-5":               "price_as must name a provider and a model as provider/model, such as anthropic/claude-opus-5-5",
		"anthropic/claude/opus":         "price_as must name a provider and a model as provider/model, such as anthropic/claude-opus-5-5",
		"openai/claude-opus-5-5":        "catalog " + version + " prices no model claude-opus-5-5 on the openai sheet",
		"anthropic/claude-opus-5-5 ":    "price_as must name a provider and a model as provider/model, such as anthropic/claude-opus-5-5",
		"Anthropic/claude-opus-5-5":     "price_as must name a provider and a model as provider/model, such as anthropic/claude-opus-5-5",
		"anthropic/Claude-Opus-5-5":     "catalog " + version + " prices no model Claude-Opus-5-5 on the anthropic sheet",
		"github-copilot/claude-opus-99": "catalog " + version + " prices no model claude-opus-99 on the github-copilot sheet",
	}
	for priceAs, want := range cases {
		body := "prices:\n  models:\n    - name: corp-model\n      price_as: '" + priceAs + "'\n"
		problems, err := Validate([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(problems, Problem{Path: "/prices/models/0/price_as", Message: want}) {
			t.Errorf("%s: %v", priceAs, problems)
		}
		names := statement(t, body)
		if target, stated := names.PriceAs("corp-model"); stated {
			t.Errorf("%s: applied as %v", priceAs, target)
		}
	}
}

// TestTwoPriceEntriesForOneNameAreAProblem holds that two entries that state
// one name are each a problem, whether they agree or not, and that neither is
// applied, so no reading of the file picks one of them.
func TestTwoPriceEntriesForOneNameAreAProblem(t *testing.T) {
	for _, second := range []string{"anthropic/claude-haiku-5-5", "anthropic/claude-opus-5-5"} {
		body := `prices:
  models:
    - name: corp-claude
      price_as: anthropic/claude-opus-5-5
    - name: corp-other
      price_as: anthropic/claude-haiku-5-5
    - name: corp-claude
      price_as: ` + second + "\n"
		problems, err := Validate([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		const said = "corp-claude is named by more than one entry, so none of them is applied"
		want := []Problem{{Path: "/prices/models/0/name", Message: said}, {Path: "/prices/models/2/name", Message: said}}
		if !slices.Equal(problems, want) {
			t.Errorf("%s: %v", second, problems)
		}
		names := statement(t, body)
		if target, stated := names.PriceAs("corp-claude"); stated {
			t.Errorf("%s: applied as %v", second, target)
		}
		if _, stated := names.PriceAs("corp-other"); !stated {
			t.Errorf("%s: the entry of another name was dropped", second)
		}
	}
}

// TestAPriceEntryIsHeldToTheSchema holds that an entry's shape is the
// schema's: a name the rows cannot carry, a missing price_as, a key the
// schema does not name and an empty list are each a problem.
func TestAPriceEntryIsHeldToTheSchema(t *testing.T) {
	cases := map[string]string{
		"a name with a plus":    "prices:\n  models:\n    - name: corp+opus\n      price_as: anthropic/claude-opus-5-5\n",
		"a name with a space":   "prices:\n  models:\n    - name: corp opus\n      price_as: anthropic/claude-opus-5-5\n",
		"a name past 128":       "prices:\n  models:\n    - name: " + strings.Repeat("m", 129) + "\n      price_as: anthropic/claude-opus-5-5\n",
		"no price_as":           "prices:\n  models:\n    - name: corp-opus\n",
		"a key of its own":      "prices:\n  models:\n    - name: corp-opus\n      price_as: anthropic/claude-opus-5-5\n      billed_by: Example\n",
		"an empty list":         "prices:\n  models: []\n",
		"a key under prices":    "prices:\n  sheets: []\n",
		"a number for the name": "prices:\n  models:\n    - name: 5\n      price_as: anthropic/claude-opus-5-5\n",
	}
	for name, body := range cases {
		problems, err := Validate([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) == 0 {
			t.Errorf("%s: valid", name)
		}
	}
}

// statement is the statement a file's prices.models makes, read as the
// report and the run read it.
func statement(t *testing.T, body string) catalog.Names {
	t.Helper()
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(body), &root); err != nil {
		t.Fatal(err)
	}
	entries, _ := priceEntries(&root)
	names, _ := loaded(t).Names(entries)
	return names
}

func loaded(t *testing.T) *catalog.Catalog {
	t.Helper()
	prices, err := embedded()
	if err != nil {
		t.Fatal(err)
	}
	return prices
}
