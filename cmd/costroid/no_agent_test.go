package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// TestAWorkflowWithNoAgentReportsItsPlanAlone reports what the recipe with no
// agent keeps: a plan's rows and nothing else. The check and the comment open
// with the estimate, hold what the change adds to its limit, and say nothing
// of a run or a figure that is missing. The object names the reason.
func TestAWorkflowWithNoAgentReportsItsPlanAlone(t *testing.T) {
	inPullRequest(t)
	bundle := estimatetest.Bundle(t)
	rows := filepath.Join(t.TempDir(), "costroid-rows.jsonl")
	if err := os.WriteFile(rows, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := execute(t, "infra", "estimate", "--plan", goldenPlan(t, "update"), "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--out", rows); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	stub := reportEnvironment(t, pullRequestEvent())
	code, reported, stderr := execute(t, "report", "--rows", rows, "--agent-result", "none", "--json")
	if code != 0 || len(stub.Checks) != 1 || len(stub.Comments) != 1 {
		t.Fatalf("report exit %d, %d checks, %d comments: %s", code, len(stub.Checks), len(stub.Comments), stderr)
	}
	validateResult(t, reported)
	body, check := stub.Comments[0].Body, stub.Checks[0]
	const opening = "Infrastructure, estimated: USD "
	if !strings.HasPrefix(check.Title, opening) || !strings.Contains(check.Title, "The change ") || !strings.Contains(body, "**"+opening) {
		t.Errorf("title %q, comment:\n%s", check.Title, body)
	}
	people, _, _ := strings.Cut(body, "<details>\n<summary>Machine")
	for _, never := range []string{"No figure", "No agent run", "The rows file holds no rows", "job log"} {
		if strings.Contains(check.Title+check.Summary+people, never) {
			t.Errorf("the report says %q:\n%s", never, people)
		}
	}
	if !strings.Contains(reported, `"reason": "no_agent"`) || strings.Contains(reported, `"agent_skipped": true`) {
		t.Errorf("the object:\n%s", reported)
	}
}

// TestAWorkflowWithNoAgentAndNoEstimateSaysSo previews an empty rows file and
// one that is not there.
func TestAWorkflowWithNoAgentAndNoEstimateSaysSo(t *testing.T) {
	inPullRequest(t)
	empty := writeTemp(t, "costroid-rows.jsonl", "")
	for name, rows := range map[string]string{"an empty file": empty, "no file": filepath.Join(t.TempDir(), "none.jsonl")} {
		code, stdout, stderr := execute(t, "report", "--rows", rows, "--agent-result", "none", "--preview")
		if code != 0 || !strings.Contains(stdout, "No infrastructure estimate") || strings.Contains(stdout, "No agent run") {
			t.Errorf("%s: exit %d\n%s%s", name, code, stdout, stderr)
		}
	}
}

// TestInitWithNoAgentRefusesWhatNeedsOne asks init for a workflow with no
// agent beside each flag that only an agent takes, and in a repository whose
// other workflow posts the check already. It writes nothing.
func TestInitWithNoAgentRefusesWhatNeedsOne(t *testing.T) {
	for flag, want := range map[string]string{
		"--post-review": "--agent none runs no agent",
		"--pr":          "a plan needs your cloud's credential first",
	} {
		root := t.TempDir()
		if code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", noAgent, flag); code == 0 || stdout != "" || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", flag, code, stdout, stderr)
		}
		if left, err := os.ReadDir(root); err != nil || len(left) != 0 {
			t.Errorf("%s: init wrote %v: %v", flag, left, err)
		}
	}
	root := t.TempDir()
	recipe, err := costroid.Recipes.ReadFile("recipes/github-claude-code-action.yml")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, ".github", "workflows", "review.yml"), string(recipe))
	code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", noAgent)
	if want := ".github/workflows/review.yml posts the costroid check already, and a second workflow would write over it: set infrastructure-plan on its run or read step instead"; code == 0 || !strings.Contains(stderr, want) {
		t.Errorf("beside an agent's workflow: exit %d, %s", code, stderr)
	}
	if left, err := os.ReadDir(filepath.Join(root, ".github", "workflows")); err != nil || len(left) != 1 {
		t.Errorf("beside an agent's workflow init wrote %v: %v", left, err)
	}
}

// TestInitWithNoAgentWritesARecipeAndItsLimit runs init and reads what it
// leaves to the person: the cloud's two secrets, no model key, and the limit
// on what a change adds, ready to uncomment.
func TestInitWithNoAgentWritesARecipeAndItsLimit(t *testing.T) {
	root := t.TempDir()
	code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", noAgent)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	said := stdout + stderr
	flat := strings.Join(strings.Fields(said), " ")
	for _, want := range []string{planRecipeNeeds, firstPlanComment, "gh secret set AWS_ACCESS_KEY_ID", "gh secret set AWS_SECRET_ACCESS_KEY"} {
		if !strings.Contains(flat, want) {
			t.Errorf("init does not say %q:\n%s", want, said)
		}
	}
	if strings.Contains(said, "ANTHROPIC_API_KEY") || strings.Contains(said, "OPENAI_API_KEY") || strings.Contains(said, agentLabel) {
		t.Errorf("init speaks of an agent:\n%s", said)
	}
	if config := readFile(t, filepath.Join(root, configFile)); !strings.Contains(config, "infrastructure_increase:") {
		t.Errorf("%s names no limit on the increase:\n%s", configFile, config)
	}
}
