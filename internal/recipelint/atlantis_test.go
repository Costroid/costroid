package recipelint

import (
	"os"
	"testing"
)

// TestEveryAtlantisRuleBitesTheShippedRecipe breaks the real file, so a rule
// that stopped reading its shape cannot pass.
func TestEveryAtlantisRuleBitesTheShippedRecipe(t *testing.T) {
	data, err := os.ReadFile("../../recipes/atlantis.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const (
		report = "costroid report --rows \"$directory\""
		hidden = "              fi\n            output: hide\n"
	)
	for _, change := range []edit{
		{"the pricing is shown", hidden, "              fi\n", RulePlanOutput},
		{"the mark is shown", "--out \"$COSTROID_ROWS\"\n            output: hide\n", "--out \"$COSTROID_ROWS\"\n", RulePlanOutput},
		{"a report for each project", hidden, hidden + "        - run: " + report + "\n", RuleReportHook},
		{"a report before the plans", "    post_workflow_hooks:\n", "    pre_workflow_hooks:\n", RuleReportHook},
		{"no plan of its own", "        commands: plan, autoplan\n", "        commands: plan\n", RuleReportHook},
		{"a locked project is forgotten", " --plan-status \"$status\"", "", RuleReportHook},
	} {
		t.Run(change.name, func(t *testing.T) { expectRule(t, string(data), change) })
	}
}
