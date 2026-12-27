package comment

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/hcpterraform"
	"github.com/Costroid/costroid/internal/policy"
)

// hcpSamplePath is the cost estimate written for the tests, in the shape
// HashiCorp's cost estimates API reference documents, as
// internal/hcpterraform/testdata/README.md says.
var hcpSamplePath = filepath.Join("..", "hcpterraform", "testdata", "cost-estimate.json")

// hcpEstimateLines are the row costroid ingest-run --from hcp-terraform
// writes for the test estimate, in the currency given, after the edits: each
// pair replaces the first text of the estimate with the second.
func hcpEstimateLines(t testing.TB, currency string, edits ...string) string {
	t.Helper()
	data, err := os.ReadFile(hcpSamplePath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for i := 0; i+1 < len(edits); i += 2 {
		text = strings.Replace(text, edits[i], edits[i+1], 1)
	}
	_, row, err := hcpterraform.Read(strings.NewReader(text), hcpterraform.Options{
		Currency: currency,
		Tags:     map[string]string{focus.TagPR: "7", focus.TagCommitSHA: sampleHead},
	})
	if err != nil {
		t.Fatal(err)
	}
	var rows bytes.Buffer
	if err := focus.NewWriter(&rows).Write(row); err != nil {
		t.Fatal(err)
	}
	return rows.String()
}

// withHCPEstimate is the report on the golden rows with an HCP Terraform
// estimate's row added after them, as ingest-run --from hcp-terraform adds it.
func withHCPEstimate(t testing.TB, input Input, lines string) Input {
	t.Helper()
	agent, err := os.ReadFile(goldenRowsFile)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := ReadRows(strings.NewReader(string(agent) + lines))
	if err != nil {
		t.Fatal(err)
	}
	input.Ledger = withoutCache(ledger)
	return input
}

// hcpBudgetInput is the report on the golden rows and the sample estimate's
// row in currency, under a costroid.yml that holds infrastructure estimates
// to a USD budget of amount, with the verdict the default pack gives over
// both at the time given.
func hcpBudgetInput(t *testing.T, currency, amount string, at time.Time) Input {
	t.Helper()
	lines := hcpEstimateLines(t, currency)
	input := withHCPEstimate(t, realInput(t), lines)
	agent, err := os.ReadFile(goldenRowsFile)
	if err != nil {
		t.Fatal(err)
	}
	usage, err := policy.ReadUsage(strings.NewReader(string(agent) + lines))
	if err != nil {
		t.Fatal(err)
	}
	input.Verdict = verdictOver(t, usage, "policy:\n  infrastructure_budget:\n    amount: \""+amount+"\"\n    currency: USD\n", policy.Unverified, at)
	return input
}

func TestAnHCPEstimateSaysWhoStatedItsCurrencyWhatTheChangeMovesAndWhatIsUnmatched(t *testing.T) {
	input := withHCPEstimate(t, realInput(t), hcpEstimateLines(t, "USD"))
	body, err := Comment(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"**Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12. The agent's run cost USD 0.001619725 at list (List-equivalent, not billed). No budget is set, so no rule decides this check.**\n",
		"\nInfrastructure, estimated: USD 164.27 for 2026-12, from `hcp-terraform`. 1 resource is left out of it.",
		"The estimate states no currency, so USD is the currency the workflow stated. Before the change the estimate was USD 118.42 a month. 1 of 9 resources is unmatched, and no figure here holds its cost.",
		"| `ce-W4qN7rTzK2pXv8Lc` | `HCP Terraform cost estimation` | 2026-12 | USD 164.27 | +USD 45.85 | Estimated |",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the comment lacks %q:\n%s", want, visiblePart(body))
		}
	}
	withheldBody, err := Comment(withheld(input))
	if err != nil {
		t.Fatal(err)
	}
	if want := "The estimate states no currency, so USD is the currency the workflow stated. 1 of 9 resources is unmatched, and no figure here holds its cost."; !strings.Contains(withheldBody, want) || strings.Contains(withheldBody, "Before the change") {
		t.Errorf("the withheld comment does not read %q alone:\n%s", want, visiblePart(withheldBody))
	}
}

func TestAChangeThatLowersTheEstimateIsTakenOff(t *testing.T) {
	lines := hcpEstimateLines(t, "EUR",
		`"prior-monthly-cost": "118.42"`, `"prior-monthly-cost": "190.12"`,
		`"delta-monthly-cost": "45.85"`, `"delta-monthly-cost": "-25.85"`,
		`"unmatched-resources-count": 1`, `"unmatched-resources-count": 0`)
	body, err := Comment(withHCPEstimate(t, realInput(t), lines))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"**Infrastructure, estimated: the change takes EUR 25.85 a month off, to EUR 164.27 for 2026-12. The agent's run cost ",
		"\nInfrastructure, estimated: EUR 164.27 for 2026-12, from `hcp-terraform`.\n",
		"The estimate states no currency, so EUR is the currency the workflow stated. Before the change the estimate was EUR 190.12 a month.\n",
		"| -EUR 25.85 |",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the comment does not read %q:\n%s", want, visiblePart(body))
		}
	}
}

func TestTwoEstimatesOfOneMonthAddTheirNotes(t *testing.T) {
	second := hcpEstimateLines(t, "USD",
		`"id": "ce-W4qN7rTzK2pXv8Lc"`, `"id": "ce-H8sJ3vYm6QnB2wTd"`,
		`"unmatched-resources-count": 1`, `"unmatched-resources-count": 2`,
		`"resources-count": 9`, `"resources-count": 10`)
	input := withHCPEstimate(t, realInput(t), hcpEstimateLines(t, "USD")+second)
	figures := input.Ledger.Infrastructure.Figures
	if len(figures) != 1 {
		t.Fatalf("the figures read %+v", figures)
	}
	stated := figures[0].Stated
	if figures[0].Cost.String() != "328.54" || stated.Prior.String() != "236.84" || stated.Change.String() != "91.7" || stated.Unmatched != 3 || stated.Resources != 19 {
		t.Errorf("the figure reads %s with %+v", figures[0].Cost, stated)
	}
}

func TestAFOCUSRowBesideAnHCPEstimateDropsTheChange(t *testing.T) {
	focusRow := estimateLines(t, strings.Replace(twoCurrencies, "EUR", "USD", 1))
	focusRow = strings.ReplaceAll(focusRow, `"costroid/cost_source":"infrastructure"`, `"costroid/cost_source":"hcp-terraform"`)
	input := withHCPEstimate(t, realInput(t), hcpEstimateLines(t, "USD")+focusRow)
	figures := input.Ledger.Infrastructure.Figures
	if len(figures) != 1 || figures[0].Rows != 3 {
		t.Fatalf("the figures read %+v", figures)
	}
	if stated := figures[0].Stated; stated.Prior != nil || stated.Change != nil || stated.Unmatched != 1 || !stated.CurrencyStated {
		t.Errorf("a figure whose rows do not all state the change states %+v", stated)
	}
}
