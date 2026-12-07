package comment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/catalog"
	"github.com/Costroid/costroid/internal/focus"
)

// renamedFields is a row of a name the sheet given does not name, priced by
// that sheet's fallback row the way the run writes it.
func renamedFields(sheet, name, cost string) rowFields {
	fields := sampleFields()
	fields.model, fields.cost = name, cost
	fields.priceID = sheet + ":fallback:output"
	fields.description = name + " output tokens; " + focus.NoteFallback
	return fields
}

// cureSentence is the sentence the comment says of a name the catalog does
// not name.
func cureSentence(name string) string {
	return "If `" + name + "` is a name your gateway or cloud gives a model, say which model it is under [`prices.models`](" + namesPage + ") in `costroid.yml`."
}

// renderedFallback is what the comment and the job summary say of a ledger's
// figures, with amounts shown.
func renderedFallback(t *testing.T, ledger Ledger) map[string]string {
	t.Helper()
	input := Input{Ledger: ledger, State: Reported, HeadSHA: sampleHead, Amounts: AmountsShown}
	output, err := Check(input)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{"comment": visiblePart(commentOf(t, input)), "summary": output.Summary}
}

// TestTheFallbackLineSaysWhereToNameTheModel holds the comment and the job
// summary to say, once for each model the fallback tier priced because the
// catalog does not name it, where to say which model it is. A model whose
// price ended gets no such sentence, since the catalog names it, and neither
// does a name the comment does not show. The link is to a heading of the
// configuration page, as GitHub names it, and that section writes the
// sentence and the key.
func TestTheFallbackLineSaysWhereToNameTheModel(t *testing.T) {
	ledger := ledgerOf(t, sampleFields(), renamedFields("openai", "my-gpt-deployment", "180"), renamedFields("openai", "corp-gpt", "90"),
		renamedFields("openai", "corp-gpt", "90"), endedFields("gpt-5.6-sol", "2026-12-01"), renamedFields("openai", "corp gpt", "45"))
	for where, text := range renderedFallback(t, ledger) {
		for _, name := range []string{"my-gpt-deployment", "corp-gpt"} {
			if count := strings.Count(text, cureSentence(name)); count != 1 {
				t.Errorf("the %s says where to name %s %d times, want once:\n%s", where, name, count, text)
			}
		}
		if count := strings.Count(text, "is a name your gateway or cloud gives a model"); count != 2 {
			t.Errorf("the %s says where to name a model %d times, want 2, none for gpt-5.6-sol or a name not shown:\n%s", where, count, text)
		}
		if strings.Contains(text, "It reads as") {
			t.Errorf("the %s reads a name of no cloud's shape as a model:\n%s", where, text)
		}
	}

	page, err := os.ReadFile(filepath.Join("..", "..", "docs", "configuration.md"))
	if err != nil {
		t.Fatal(err)
	}
	address, anchor, _ := strings.Cut(namesPage, "#")
	var section string
	for heading := range strings.SplitSeq(string(page), "\n## ") {
		if title, body, _ := strings.Cut(heading, "\n"); githubAnchor(title) == anchor {
			section, _, _ = strings.Cut(body, "\n## ")
		}
	}
	if address != "https://docs.costroid.com/configuration" || !strings.Contains(section, "say which model it is under `prices.models` in `costroid.yml`") ||
		!strings.Contains(section, "price_as: anthropic/") {
		t.Errorf("%s names no section of docs/configuration.md that writes the sentence and an entry", namesPage)
	}
}

// TestACloudsIdIsSuggestedAsItsModelAndNeverApplied holds the comment to name
// the entry a cloud's id reads as, beside the fallback line, while the figure
// stays the fallback's: the rows are read as written, the figure is marked,
// and no statement prices the name as the model it reads as.
func TestACloudsIdIsSuggestedAsItsModelAndNeverApplied(t *testing.T) {
	const name = "us.anthropic.claude-opus-5-5-v1:0"
	ledger := ledgerOf(t, renamedFields("anthropic", name, "80"))
	if len(ledger.Figures) != 1 || ledger.Figures[0].FallbackRows != 1 || ledger.Figures[0].Cost.String() != "80" {
		t.Fatalf("the figure of the fallback row reads %+v", ledger.Figures)
	}
	for where, text := range renderedFallback(t, ledger) {
		if want := cureSentence(name) + " It reads as `anthropic/claude-opus-5-5`."; !strings.Contains(text, want) {
			t.Errorf("the %s does not say %q:\n%s", where, want, text)
		}
		if !strings.Contains(text, "USD 80.00, fallback price") {
			t.Errorf("the %s does not keep the fallback's figure and mark:\n%s", where, text)
		}
	}
	if _, stated := (catalog.Names{}).PriceAs(name); stated {
		t.Errorf("a statement of nothing prices %s", name)
	}
	pinned, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	if names, problems := pinned.Names(nil); len(problems) != 0 {
		t.Fatal(problems)
	} else if _, stated := names.PriceAs(name); stated {
		t.Errorf("the catalog's statement of no entry prices %s", name)
	}
}

// TestANameOnTwoSheetsIsGivenNoModel holds the comment to suggest no entry
// for a name whose rows two sheets priced, since an entry names one sheet,
// nor for a cloud's id of one developer whose rows another sheet priced.
func TestANameOnTwoSheetsIsGivenNoModel(t *testing.T) {
	const name = "us.anthropic.claude-opus-5-5"
	for label, ledger := range map[string]Ledger{
		"two sheets":      ledgerOf(t, renamedFields("anthropic", name, "80"), renamedFields("openai", name, "60")),
		"the other sheet": ledgerOf(t, renamedFields("openai", name, "60")),
	} {
		for where, text := range renderedFallback(t, ledger) {
			if !strings.Contains(text, cureSentence(name)) || strings.Contains(text, "It reads as") {
				t.Errorf("%s: the %s does not say where to name %s alone:\n%s", label, where, name, text)
			}
		}
	}
}
