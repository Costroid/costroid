package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// The Claude GitHub App refuses the pull request that changes the workflow
// claude-code-action runs from, and the job still ends in success. The comment
// says so when the two files show it, and in no other case.
func TestReportSaysWhenTheAppRefusedTheRun(t *testing.T) {
	const (
		path  = workflowDir + "/claude-code-review.yml"
		token = "          github_token: ${{ github.token }}\n"
		line  = "claude-code-action ran no agent: it signs in as the Claude GitHub App, which refuses a run whose `" + path + "` differs from the default branch's. Once this pull request is merged, the next pull request can show a figure."
	)
	app := strings.Replace(existingReview, token, "", 1)
	patched := app + "# patched\n"
	conditional := strings.Replace(patched, "      - uses: anthropics/", "      - if: github.actor == 'octocat'\n        uses: anthropics/", 1)
	if app == existingReview || conditional == patched {
		t.Fatal("the review workflow of init's tests changed its layout: change this test's edits")
	}
	for name, test := range map[string]struct {
		ran, held, result string
		says              bool
	}{
		"the pull request changes the workflow": {patched, app, agentSucceeded, true},
		"the pull request adds the workflow":    {patched, "", agentSucceeded, true},
		"the workflow is the default branch's":  {app, app, agentSucceeded, false},
		"the step holds a token":                {existingReview + "# patched\n", existingReview, agentSucceeded, false},
		"the step has a condition":              {conditional, app, agentSucceeded, false},
		"no agent's action":                     {"on: pull_request\njobs: {}\n", "", agentSucceeded, false},
		"not YAML":                              {"\t", "", agentSucceeded, false},
		"the agent's job failed":                {patched, app, agentFailed, false},
		"the workflow cannot be read":           {"", app, agentSucceeded, false},
	} {
		t.Run(name, func(t *testing.T) {
			event, err := json.Marshal(map[string]any{
				"repository":   map[string]string{"default_branch": "trunk"},
				"pull_request": map[string]any{"number": 7, "head": map[string]string{"sha": headCommit}, "base": map[string]string{"sha": baseCommit}},
			})
			if err != nil {
				t.Fatal(err)
			}
			stub := reportEnvironment(t, string(event))
			t.Setenv("GITHUB_WORKFLOW_REF", "example/widgets/"+path+"@refs/pull/7/merge")
			t.Setenv("GITHUB_WORKFLOW_SHA", mergeSHA)
			for ref, source := range map[string]string{mergeSHA: test.ran, "trunk": test.held} {
				stub.FilesAt[ref] = map[string]string{}
				if source != "" {
					stub.FilesAt[ref][path] = source
				}
			}
			code, _, stderr := execute(t, "report", "--rows", filepath.Join(t.TempDir(), "absent.jsonl"), "--agent-result", test.result)
			if code != 0 || len(stub.Checks) != 1 || len(stub.Comments) != 1 {
				t.Fatalf("exit %d, %d checks, %d comments: %s", code, len(stub.Checks), len(stub.Comments), stderr)
			}
			for where, text := range map[string]string{"comment": stub.Comments[0].Body, "check": stub.Checks[0].Summary} {
				if !strings.Contains(text, "No figure (no_rows_file)") || strings.Contains(text, line) != test.says {
					t.Errorf("the %s says the line %t, want %t:\n%s", where, !test.says, test.says, text)
				}
			}
		})
	}
}
