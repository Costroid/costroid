package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const agentsBranch = "claude/issue-8-20261223-1015"

// issueEnvironment is the job that person starts by writing on issue 8. The
// agent pushed pushedCommit to a branch of its own, and no pull request holds
// it yet. costroid.yml on the default branch holds a run to less than the
// recorded rows cost, and the one on the agent's branch to nothing.
func issueEnvironment(t *testing.T, name, person string) *scmtest.Stub {
	t.Helper()
	event, err := json.Marshal(map[string]any{
		"action": "opened", "sender": map[string]string{"login": person}, "issue": map[string]any{"number": 8, "body": "@claude add a queue"},
		"repository": map[string]any{"full_name": scmtest.Repository, "default_branch": "main"},
	})
	if err != nil {
		t.Fatal(err)
	}
	stub := reportEnvironment(t, string(event))
	t.Setenv("GITHUB_EVENT_NAME", name)
	t.Setenv("GITHUB_SHA", defaultCommit)
	t.Setenv(agentBranchVariable, agentsBranch)
	stub.Permission = "write"
	stub.Branches["main"], stub.Branches[agentsBranch] = defaultCommit, pushedCommit
	stub.FilesAt[defaultCommit] = map[string]string{"costroid.yml": "policy:\n  enforce: true\n  run_budget_usd: 0.0001\n"}
	stub.FilesAt[pushedCommit] = map[string]string{"costroid.yml": "policy:\n  run_budget_usd: 900\n"}
	return stub
}

// A run that an issue starts puts its check on the head of the branch its
// agent made, under the default branch's limits, and comments nowhere.
func TestReportPostsForARunAnIssueStarted(t *testing.T) {
	for _, name := range []string{"issues", "issue_comment"} {
		t.Run(name, func(t *testing.T) {
			stub := issueEnvironment(t, name, "dana")
			code, _, stderr := execute(t, "report", "--rows", realRows, "--agent-result", "success")
			if code != 0 || len(stub.Checks) != 1 || len(stub.Comments) != 0 {
				t.Fatalf("exit %d, %d checks, %d comments: %s", code, len(stub.Checks), len(stub.Comments), stderr)
			}
			check := stub.Checks[0]
			if check.HeadSHA != pushedCommit || check.Conclusion != policy.Failure || !strings.Contains(check.Summary, "0.0001") {
				t.Errorf("the check on %s concludes %s:\n%s", check.HeadSHA, check.Conclusion, check.Summary)
			}
		})
	}
}

// The first report on the pull request that the branch opens adds the issue's
// run to the pull request's total.
func TestAPullRequestCountsTheRunItsIssueStarted(t *testing.T) {
	stub := issueEnvironment(t, "issues", "dana")
	if code, _, stderr := execute(t, "report", "--rows", "../../internal/comment/testdata/subscription-rows.jsonl", "--agent-result", "success"); code != 0 || len(stub.Checks) != 1 {
		t.Fatalf("exit %d, %d checks: %s", code, len(stub.Checks), stderr)
	}
	stub.Pulls = append(stub.Pulls, scmtest.Pull{Number: 7, State: "open", HeadSHA: pushedCommit, Commits: []string{pushedCommit}})
	setEvent(t, reportEvent, pullEvent(pushedCommit))
	code, _, stderr := execute(t, "report", "--rows", realRows, "--agent-result", "success")
	if code != 0 || len(stub.Comments) != 1 {
		t.Fatalf("exit %d, %d comments: %s", code, len(stub.Comments), stderr)
	}
	if body := stub.Comments[0].Body; !strings.Contains(body, "Across this pull request: USD 0.031850625 at list (List-equivalent, not billed), from 2 reports.") {
		t.Errorf("the total is not the two runs':\n%s", body)
	}
}

// Nothing is posted where the branch is not one the agent made for the issue,
// or where the person may not write.
func TestReportOnAnIssuePostsNothing(t *testing.T) {
	none := filepath.Join(t.TempDir(), "rows.jsonl")
	for _, test := range []struct {
		label, rows, branch string
		set                 func(*scmtest.Stub)
		says                string
	}{
		{label: "a stranger", rows: realRows, branch: agentsBranch, set: func(s *scmtest.Stub) { s.Permission = "read" }, says: "dana may not write to this repository, and a run counts only when a person who may starts it"},
		{label: "no branch", rows: realRows, says: "a run that an issue starts is reported on the branch its agent made, and agent-branch names none"},
		{label: "no rows", rows: none, branch: agentsBranch, says: "the run left no rows, so there is nothing to report on its branch"},
		{label: "a name that is no branch", rows: realRows, branch: "../../pulls/7", says: `agent-branch "../../pulls/7" is not the name of a branch`},
		{label: "the default branch", rows: realRows, branch: "main", says: "agent-branch main is the default branch, and a run that an issue starts is reported on a branch of its own"},
		{label: "a branch that is gone", rows: realRows, branch: "claude/issue-9", says: "agent-branch claude/issue-9 is no branch of this repository"},
		{label: "a branch nobody can read", rows: realRows, branch: agentsBranch, set: func(s *scmtest.Stub) {
			s.Fail["GET /repos/example/widgets/git/ref/heads/claude"] = http.StatusBadGateway
		}, says: "the agent's branch could not be read: "},
		{label: "a default branch nobody can read", rows: realRows, branch: agentsBranch, set: func(s *scmtest.Stub) { s.Fail["GET /repos/example/widgets/git/ref/heads/main"] = http.StatusBadGateway }, says: "the default branch could not be read: "},
		{label: "no commit of its own", rows: realRows, branch: agentsBranch, set: func(s *scmtest.Stub) { s.Held = map[string][]string{defaultCommit: {pushedCommit}} }, says: "the default branch holds the head of " + agentsBranch + ", so the run left no commit of its own"},
		{label: "no comparison", rows: realRows, branch: agentsBranch, set: func(s *scmtest.Stub) { s.Fail["GET /repos/example/widgets/compare/"] = http.StatusBadGateway }, says: "whether the default branch holds the agent's commit could not be read: "},
		{label: "a commit with a check", rows: realRows, branch: agentsBranch, set: func(s *scmtest.Stub) {
			s.Checks = []scmtest.Check{{ID: 41, Name: comment.CheckName, HeadSHA: pushedCommit, Conclusion: "failure", App: "github-actions"}}
		}, says: "the head of " + agentsBranch + " has a costroid check already"},
		{label: "checks nobody can read", rows: realRows, branch: agentsBranch, set: func(s *scmtest.Stub) { s.Fail["GET /repos/example/widgets/commits/"] = http.StatusBadGateway }, says: "the checks of the agent's commit could not be read: "},
	} {
		t.Run(test.label, func(t *testing.T) {
			stub := issueEnvironment(t, "issues", "dana")
			t.Setenv(agentBranchVariable, test.branch)
			if test.set != nil {
				test.set(stub)
			}
			if code, _, stderr := execute(t, "report", "--rows", test.rows, "--agent-result", "success"); code != 0 || len(stub.Writes()) != 0 || !strings.Contains(stderr, "costroid: not posted: "+test.says) {
				t.Errorf("exit %d, writes %v: %s", code, stub.Writes(), stderr)
			}
		})
	}
}

// init hands the branch on beside the outputs a job has, and leaves a job whose
// outputs it cannot add to without one.
func TestInitHandsOnTheBranchAnIssueMade(t *testing.T) {
	const job, line = "    runs-on: ubuntu-24.04\n", "agent-branch: ${{ steps.claude.outputs.branch_name }}\n"
	if strings.Count(mentionWorkflow, job) != 1 {
		t.Fatal("mentionWorkflow no longer holds the line this test adds outputs after")
	}
	for label, test := range map[string]struct {
		outputs, holds string
		onBranch       bool
	}{
		"no outputs":            {"", "    outputs:\n      " + line, true},
		"outputs of its own":    {"    outputs:\n        answer: ${{ steps.claude.outputs.conclusion }}\n", "    outputs:\n        " + line + "        answer: ", true},
		"one such output":       {"    outputs:\n      agent-branch: main\n", "      agent-branch: main\n", false},
		"outputs on one line":   {"    outputs: {answer: yes}\n", "    outputs: {answer: yes}\n", false},
		"outputs with no value": {"    outputs:\n", "    outputs:\n", false},
	} {
		t.Run(label, func(t *testing.T) {
			name := workflowDir + "/claude.yml"
			root := t.TempDir()
			source := strings.Replace(mentionWorkflow, job, job+test.outputs, 1)
			writeFile(t, filepath.Join(root, name), source)
			lines, _ := splitLines([]byte(source))
			patch, err := existingEdits([]byte(source), lines, pin{commit: strings.Repeat("0", 40), version: "1.0.0"}, initFlags{})
			if err != nil {
				t.Fatal(err)
			}
			patched := strings.Join(applyEdits(lines, patch.edits), "\n") + "\n"
			if patch.onBranch != test.onBranch || !strings.Contains(patched, test.holds) || strings.Contains(patched, "agent-branch: ${{ needs.claude.outputs.agent-branch }}") != test.onBranch || strings.Contains(patched, "|| needs.claude.outputs.agent-branch ||") != test.onBranch {
				t.Errorf("handed on: %t:\n%s", patch.onBranch, patched)
			}
			if got := lintRules(name, patched); slices.Contains(got, "yaml") || slices.Contains(got, "report-job") {
				t.Errorf("costroid lint finds %v", got)
			}
		})
	}
}

// The docs give the report job's condition to a workflow that was patched
// before a comment's run was reported. It is the one that init writes.
func TestDocsStateTheConditionInitWrites(t *testing.T) {
	want := reportCondition([]byte("on:\n  issue_comment:\n  issues:\n"), "review", true)
	if page := readFile(t, "../../docs/existing-workflow.md"); !strings.Contains(page, "`"+want+"`") {
		t.Errorf("docs/existing-workflow.md does not hold %s", want)
	}
}
