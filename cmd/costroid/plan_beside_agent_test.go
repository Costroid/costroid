package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
)

// planFile is a rows file as the action names the one of a project's plan.
const planFile = "costroid-rows-0123456789abcdef.jsonl"

// verdictTime is when a report reached its verdict, as its object states it.
var verdictTime = regexp.MustCompile(`"evaluated_at": "[^"]*"`)

// agentAndPlan is the directory the report's job reads where one job ran the
// agent and another priced the plan: the rows of each, and the run's object.
func agentAndPlan(t *testing.T, plan func(string) []string) string {
	t.Helper()
	directory := t.TempDir()
	writeFile(t, filepath.Join(directory, defaultRowsFile), readFile(t, realRows))
	done(t, append(plan(filepath.Join(directory, planFile)), "--project", "infra")...)
	return directory
}

// TestTwoJobsReportAsOneDoes prices a plan in the agent's job and in a job
// beside it. The rows are the same, so the check and the comment are too.
func TestTwoJobsReportAsOneDoes(t *testing.T) {
	inPullRequest(t)
	plan := projectPlan(t)
	together := filepath.Join(t.TempDir(), defaultRowsFile)
	writeFile(t, together, readFile(t, realRows))
	add := plan(together)
	add = append(append(add[:2:2], add[3:]...), "--project", "infra") // without --replace, as the agent's job adds them
	done(t, add...)
	posted := func(args ...string) (check, comment string) {
		t.Helper()
		stub := reportEnvironment(t, pullRequestEvent())
		code, _, stderr := execute(t, append([]string{"report", "--agent-result", "success"}, args...)...)
		if code != 0 || len(stub.Checks) != 1 || len(stub.Comments) != 1 {
			t.Fatalf("exit %d, %d checks, %d comments: %s", code, len(stub.Checks), len(stub.Comments), stderr)
		}
		// The two reports can fall in two seconds.
		return verdictTime.ReplaceAllString(stub.Checks[0].Text, "AT"), verdictTime.ReplaceAllString(stub.Comments[0].Body, "AT")
	}
	check, comment := posted("--rows", together)
	besideCheck, besideComment := posted("--rows", agentAndPlan(t, plan), "--plan-result", "success")
	if check != besideCheck || comment != besideComment {
		t.Errorf("one job reports\n%s\n%s\nand two report\n%s\n%s", comment, check, besideComment, besideCheck)
	}
	if !strings.Contains(comment, "USD 91.68 for 2026-12") || !strings.Contains(comment, "claude-") {
		t.Errorf("the comment does not hold both figures:\n%s", comment)
	}
}

// TestOneOfTheTwoJobsLeavesNothing takes the rows of one job away. The figure
// of the other stands, and the comment says why the first has none.
func TestOneOfTheTwoJobsLeavesNothing(t *testing.T) {
	inPullRequest(t)
	plan := projectPlan(t)
	const priced, ran = "USD 91.68 for 2026-12", "claude-"
	sentence := func(reason string) string { return focusfile.MissingProject{Reason: reason}.Sentence() }
	for name, c := range map[string]struct {
		agent, plan   string
		object        string
		without       string
		says, instead []string
	}{
		"the plan failed":                   {agent: "success", plan: "failure", without: planFile, says: []string{ran, sentence(focusfile.ReasonPlanFailed)}, instead: []string{priced}},
		"the plan did not run":              {agent: "success", plan: "skipped", without: planFile, says: []string{ran, "(the step before it failed or did not run, as its log says)"}, instead: []string{priced, sentence(focusfile.ReasonPlanFailed)}},
		"the agent's job was skipped":       {agent: "skipped", plan: "success", without: defaultRowsFile, says: []string{priced, "skipped the agent's job on this pull request"}},
		"the agent's job ended before rows": {agent: "failure", plan: "success", without: defaultRowsFile, says: []string{priced}, instead: []string{"skipped the agent's job on this pull request"}},
		"the run says why it has no rows":   {agent: "failure", plan: "success", without: defaultRowsFile, object: `{"run_reason":"no_usage"}`, says: []string{priced, "usage"}},
	} {
		t.Run(name, func(t *testing.T) {
			directory := agentAndPlan(t, plan)
			for _, gone := range []string{c.without, strings.TrimSuffix(c.without, rowsEnding) + noteEnding} {
				if err := os.Remove(filepath.Join(directory, gone)); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			}
			if c.object != "" {
				writeFile(t, runResultPath(filepath.Join(directory, defaultRowsFile)), c.object)
			}
			stub := reportEnvironment(t, pullRequestEvent())
			code, _, stderr := execute(t, "report", "--rows", directory, "--agent-result", c.agent, "--plan-result", c.plan)
			if code != 0 || len(stub.Checks) != 1 || len(stub.Comments) != 1 {
				t.Fatalf("exit %d, %d checks, %d comments: %s", code, len(stub.Checks), len(stub.Comments), stderr)
			}
			body, _, _ := strings.Cut(stub.Comments[0].Body, "<summary>Machine")
			for _, want := range c.says {
				if !strings.Contains(body, want) {
					t.Errorf("the comment does not say %q:\n%s", want, body)
				}
			}
			for _, never := range c.instead {
				if strings.Contains(body, never) {
					t.Errorf("the comment says %q:\n%s", never, body)
				}
			}
		})
	}
}
