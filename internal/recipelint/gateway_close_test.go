package recipelint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestACopiedCloseJobThatEndsTooSoonIsFlagged lints the gateway recipe as
// shipped, with its close job's 10 minutes, and as a copy made before close
// sent its count again, with 5. The copy's timeout is a medium finding of
// gateway-close-timeout on the line that sets it, which says what close can
// need; the shipped recipe, and a close job with no timeout, pass.
func TestACopiedCloseJobThatEndsTooSoonIsFlagged(t *testing.T) {
	shipped, err := os.ReadFile(filepath.Join("..", "..", "recipes", gatewayJobsRecipe))
	if err != nil {
		t.Fatal(err)
	}
	const ten = "    timeout-minutes: 10\n"
	if !strings.Contains(string(shipped), ten) {
		t.Fatalf("%s sets no close timeout of 10 minutes", gatewayJobsRecipe)
	}
	for name, tc := range map[string]struct {
		recipe   string
		findings int
	}{
		"as shipped":              {string(shipped), 0},
		"a copy with 5 minutes":   {strings.Replace(string(shipped), ten, "    timeout-minutes: 5\n", 1), 1},
		"a close with no timeout": {strings.Replace(string(shipped), ten, "", 1), 0},
	} {
		t.Run(name, func(t *testing.T) {
			report := LintCustomer("costroid-gateway.yml", []byte(tc.recipe))
			var flagged []Finding
			for _, finding := range report.Findings {
				if finding.Rule == RuleGatewayCloseTimeout {
					flagged = append(flagged, finding)
				}
			}
			if len(flagged) != tc.findings {
				t.Fatalf("%d gateway-close-timeout findings, want %d: %v", len(flagged), tc.findings, report.Findings)
			}
			if tc.findings == 1 && (flagged[0].Severity != Medium || !strings.Contains(flagged[0].Message, "ends after 5 minutes") ||
				strings.Split(tc.recipe, "\n")[flagged[0].Line-1] != "    timeout-minutes: 5") {
				t.Errorf("the finding is %+v", flagged[0])
			}
		})
	}
}
