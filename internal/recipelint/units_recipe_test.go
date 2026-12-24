package recipelint

import (
	"path/filepath"
	"strings"
	"testing"
)

const unitsRecipe = "github-units.yml"

// TestAJobThatSendsCountsRunsForTheDefaultBranchAlone takes the recipe's job
// past its least, one edit at a time.
func TestAJobThatSendsCountsRunsForTheDefaultBranchAlone(t *testing.T) {
	source := read(t, filepath.Join(recipesDir, unitsRecipe))
	const (
		branch = "    if: >-\n      (github.event_name == 'schedule'\n      || github.ref == format('refs/heads/{0}', github.event.repository.default_branch))\n"
		token  = "          COSTROID_PLATFORM_TOKEN: ${{ secrets.COSTROID_UNIT_COUNTS_TOKEN }}\n"
		send   = "      - name: Send the counts\n"
	)
	for _, change := range []edit{
		{"a pull_request event", "  workflow_dispatch:\n", "  pull_request:\n  workflow_dispatch:\n", RuleUnitsJob},
		{"no default branch", branch, "", RuleUnitsJob},
		{"no environment", "    environment: costroid-units\n", "", RuleUnitsJob},
		{"an agent", send, "      - run: claude -p hello\n" + send, RuleUnitsJob},
		{"no token on the step", token, "", RuleUnitsJob},
		{"a token in the file", token, "          COSTROID_PLATFORM_TOKEN: not-a-secret\n", RuleUnitsJob},
	} {
		t.Run(change.name, func(t *testing.T) { expectRule(t, source, change) })
	}
}

// TestAJobThatPrintsCountsIsFree takes a pull request's job that tries its
// query and sends nothing.
func TestAJobThatPrintsCountsIsFree(t *testing.T) {
	for run, sends := range map[string]bool{
		"costroid units send --counts orders.csv --dry-run":               false,
		"costroid units send --counts orders.csv --metric 1f0c":           true,
		"costroid units send --counts orders.csv \\\n  --dry-run":         false,
		"costroid units send --counts a --dry-run\ncostroid units send b": true,
		"costroid help units": false,
	} {
		step := document(t, "run: |\n  "+strings.ReplaceAll(run, "\n", "\n  ")+"\n")
		if got := sendsCounts(step); got != sends {
			t.Errorf("%q sends counts: %t, want %t", run, got, sends)
		}
	}
}
