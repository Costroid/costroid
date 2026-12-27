package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// hcpEstimate is the sample response of HashiCorp's cost estimates API
// reference, made JSON, as internal/hcpterraform/testdata/README.md says.
func hcpEstimate(t *testing.T) string {
	t.Helper()
	return writeTemp(t, "cost-estimate.json", readFile(t, filepath.Join(repositoryRoot, "internal", "hcpterraform", "testdata", "cost-estimate.json")))
}

func TestAnHCPTerraformEstimateAddsOneRowInTheCurrencyStated(t *testing.T) {
	inPullRequest(t)
	out := agentRows(t)
	agent, object := readBytes(t, out), readBytes(t, runResultPath(out))
	code, _, stderr := execute(t, "ingest-run", "--from", "hcp-terraform="+hcpEstimate(t), "--currency", "USD", "--out", out)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{
		"costroid: HCP Terraform estimate ce-W4qN7rTzK2pXv8Lc: USD 118.42 a month before the change and USD 164.27 after it, a change of USD 45.85, in the currency --currency states. 1 of 9 resources is unmatched, and no figure holds its cost",
		"added 1 row from ",
		"each figure read from proposed-monthly-cost, with the basis estimate",
		"USD 164.27 for 2026-12, estimated, from hcp-terraform, 1 row",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("no %q in %s", want, stderr)
		}
	}
	if after := readBytes(t, out); !bytes.HasPrefix(after, agent) {
		t.Fatal("the agent's rows did not stay first, byte for byte")
	}
	if !bytes.Equal(readBytes(t, runResultPath(out)), object) {
		t.Error("the run's object changed")
	}
	rows := readRows(t, out)
	row := rows[len(rows)-1]
	tags, _ := row["Tags"].(map[string]any)
	for column, want := range map[string]any{
		"ListCost": "164.27", "BilledCost": "0", "BillingCurrency": "USD",
		"ChargePeriodStart": "2026-12-01T00:00:00Z", "ChargePeriodEnd": "2027-01-01T00:00:00Z",
		"ChargeDescription": "resource id ce-W4qN7rTzK2pXv8Lc; prior monthly cost 118.42; monthly change 45.85; unmatched resources 1 of 9; currency stated by the workflow",
	} {
		if row[column] != want {
			t.Errorf("%s reads %v, want %v", column, row[column], want)
		}
	}
	for tag, want := range map[string]any{
		"costroid/cost_source": "hcp-terraform", "costroid/cost_basis": "estimate", "costroid/pr": "7",
		"costroid/commit_sha": headCommit, "costroid/agent": nil,
	} {
		if tags[tag] != want {
			t.Errorf("%s reads %v, want %v", tag, tags[tag], want)
		}
	}
	code, comment, stderr := execute(t, "report", "--rows", out, "--preview")
	if code != 0 || !strings.Contains(comment, "**Infrastructure, estimated: the change adds USD 45.85 a month, to USD 164.27 for 2026-12. The agent's run cost ") ||
		!strings.Contains(comment, "\nInfrastructure, estimated: USD 164.27 for 2026-12, from `hcp-terraform`.") ||
		!strings.Contains(comment, "The estimate states no currency, so USD is the currency the workflow stated.") {
		t.Errorf("the report on those rows: exit %d: %s%s", code, comment, stderr)
	}
}

func TestAnHCPTerraformEstimateNeedsACurrency(t *testing.T) {
	clearCI(t)
	estimate := hcpEstimate(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--from", "hcp-terraform=" + estimate}, "ingest-run --from hcp-terraform needs --currency, an ISO 4217 code such as USD: HCP Terraform states no currency for its estimates"},
		{[]string{"--from", "hcp-terraform=" + estimate, "--currency", "dollars"}, "ingest-run --from hcp-terraform needs --currency"},
		{[]string{"--from", "focus=" + writeTemp(t, "plan.csv", estimateFile), "--currency", "USD"}, "ingest-run takes --currency only with hcp-terraform: a FOCUS file states BillingCurrency on every row"},
		{[]string{"--from", "execution-file=" + executionFile, "--currency", "USD"}, "ingest-run takes --currency only with hcp-terraform"},
	} {
		args := append([]string{"ingest-run", "--out", filepath.Join(t.TempDir(), "rows.jsonl")}, tc.args...)
		if code, _, stderr := execute(t, args...); code != exitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d: %s", tc.args, code, stderr)
		}
	}
}

func TestARefusedHCPTerraformEstimateAddsNoRow(t *testing.T) {
	clearCI(t)
	out := agentRows(t)
	before := readBytes(t, out)
	queued := strings.Replace(readFile(t, hcpEstimate(t)), `"status": "finished"`, `"status": "queued"`, 1)
	code, _, stderr := execute(t, "ingest-run", "--from", "hcp-terraform="+writeTemp(t, "cost-estimate.json", queued), "--currency", "USD", "--out", out)
	if code != exitFailure || !strings.Contains(stderr, `data.attributes.status "queued": the estimate has not finished`) {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if !bytes.Equal(readBytes(t, out), before) {
		t.Error("a refused estimate added a row")
	}
	gone := filepath.Join(t.TempDir(), "cost-estimate.json")
	if code, _, stderr := execute(t, "ingest-run", "--from", "hcp-terraform="+gone, "--currency", "USD", "--optional", "--out", out); code != 0 || !strings.Contains(stderr, "the infrastructure estimate is not available") {
		t.Errorf("an optional estimate that is not there: exit %d: %s", code, stderr)
	}
}

// TestAnHCPTerraformEstimateThatPricedNothingIsNoEstimate: a zero that no
// resource had a part in keeps no limit.
func TestAnHCPTerraformEstimateThatPricedNothingIsNoEstimate(t *testing.T) {
	clearCI(t)
	none := readFile(t, hcpEstimate(t))
	for attribute, to := range map[string]string{
		`"unmatched-resources-count": 1`: `"unmatched-resources-count": 9`, `"prior-monthly-cost": "118.42"`: `"prior-monthly-cost": "0.0"`,
		`"proposed-monthly-cost": "164.27"`: `"proposed-monthly-cost": "0.0"`, `"delta-monthly-cost": "45.85"`: `"delta-monthly-cost": "0.0"`,
	} {
		if !strings.Contains(none, attribute) {
			t.Fatalf("the sample holds no %s", attribute)
		}
		none = strings.Replace(none, attribute, to, 1)
	}
	out := filepath.Join(t.TempDir(), "rows.jsonl")
	code, _, stderr := execute(t, "ingest-run", "--from", "hcp-terraform="+writeTemp(t, "cost-estimate.json", none), "--currency", "USD", "--out", out)
	if code != 0 || !strings.Contains(stderr, "9 of 9 resources are unmatched") || !strings.Contains(stderr, "the infrastructure estimate is not available: each resource of the plan is free, ") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	stub := gitLabEnvironment(t)
	stub.Files[baseCommit] = map[string]string{configFile: "policy:\n  infrastructure_increase:\n    amount: 10\n    currency: USD\n"}
	t.Setenv(agentResultVariable, noAgentRuns)
	code, _, stderr = execute(t, "report", "--rows", out, "--exit-on-verdict")
	if len(stub.Notes) != 1 || code != exitVerdictNeutral || !strings.Contains(stub.Notes[0].Body, "**No infrastructure estimate: each resource of the plan is free, ") {
		t.Errorf("exit %d, %d notes: %s", code, len(stub.Notes), stderr)
	}
}
