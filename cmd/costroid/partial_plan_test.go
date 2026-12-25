package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// TestAnEstimateSaysThatThePlanLeavesResourcesOut prices a plan from the
// command to the pull request comment: whole, stated incomplete as Terraform
// writes one made with -target, and a what-if with a warning. Each estimate
// that leaves resources out says so in its total and in the comment.
func TestAnEstimateSaysThatThePlanLeavesResourcesOut(t *testing.T) {
	inPullRequest(t)
	bundle, whole := estimatetest.Bundle(t), goldenPlan(t, "typical")
	text := readFile(t, whole)
	targeted := filepath.Join(t.TempDir(), "targeted.json")
	stated := strings.Replace(text, `"complete":true`, `"complete":false`, 1)
	if stated == text {
		t.Fatal("the golden plan does not state that it is complete")
	}
	if err := os.WriteFile(targeted, []byte(stated), 0o600); err != nil {
		t.Fatal(err)
	}
	at := []string{"--prices", bundle, "--at", "2026-12-15T12:00:00Z"}
	for _, c := range []struct {
		plan  string
		whole bool
	}{{whole, true}, {targeted, false}, {goldenPlan(t, "az-whatif-subscription"), false}} {
		code, stdout, stderr := execute(t, append([]string{"infra", "estimate", "--plan", c.plan}, at...)...)
		if code != 0 || strings.Contains(stdout, " a month for 2026-12 (744 hours) for part of the resources: ") == c.whole {
			t.Errorf("%s: exit %d:\n%s%s", c.plan, code, stdout, stderr)
		}
		rows := agentRows(t)
		if code, _, stderr = execute(t, append([]string{"infra", "estimate", "--plan", c.plan, "--out", rows}, at...)...); code != 0 {
			t.Fatalf("%s: exit %d: %s", c.plan, code, stderr)
		}
		code, stdout, stderr = execute(t, "report", "--rows", rows, "--preview")
		if code != 0 || !strings.Contains(stdout, "for 2026-12") || strings.Contains(stdout, "for 2026-12, for part of the resources, from ") == c.whole {
			t.Errorf("%s: exit %d:\n%s%s", c.plan, code, stdout, stderr)
		}
	}
}
