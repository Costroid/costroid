package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/recipelint"
)

const (
	agentsFile = ".github/workflows/review.yml"
	// ownWorkflow is a person's own, in four spaces, which starts on a comment too.
	ownWorkflow = `name: Claude
on:
  pull_request:
  issue_comment:
    types: [created]
jobs:
    review:
        runs-on: ubuntu-latest
        steps:
            - uses: anthropics/claude-code-action@v1
              with:
                  anthropic_api_key: ${{ secrets.ANTHROPIC_API_KEY }}
                  prompt: Review this.
`
)

// reportingAgent is a workflow that reports its agent's runs: a shipped recipe, or a
// person's own with the patch of --existing in it.
func reportingAgent(t *testing.T, recipe string, args ...string) string {
	t.Helper()
	if recipe != "" {
		return string(shippedRecipe(t, recipe))
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, agentsFile), ownWorkflow)
	code, patch, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{githubHost, "--existing", agentsFile}, args...)...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	return applyPatch(t, agentsFile, ownWorkflow, patch)
}

// besidePatch runs init for a plan in a repository that holds the workflow and
// the files, and gives the workflow with the patch in it.
func besidePatch(t *testing.T, workflow string, files map[string]string, args ...string) (patched, said string) {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, agentsFile), workflow)
	for file, text := range files {
		writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
	}
	before := tree(t, root)
	code, patch, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{githubHost, "--agent", noAgent}, args...)...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if after := tree(t, root); fmt.Sprint(before) != fmt.Sprint(after) {
		t.Fatalf("init changed the repository: %v", after)
	}
	return applyPatch(t, agentsFile, workflow, patch), strings.Join(strings.Fields(stderr), " ")
}

// TestInitAddsAPlanToTheWorkflowOfAnAgent takes each shape of an agent's
// workflow and each thing a repository can plan. The plan is the one of the
// recipe, in jobs of its own, and the jobs that read the rows know of both.
func TestInitAddsAPlanToTheWorkflowOfAnAgent(t *testing.T) {
	const aws = "provider \"aws\" {\n  region = \"us-east-1\"\n}\n"
	many := map[string]string{}
	for i := range 14 {
		many[fmt.Sprintf("stacks/s%02d/main.tf", i)] = aws
	}
	workflows := map[string]string{
		"the patch of --existing":       reportingAgent(t, ""),
		"its short form":                reportingAgent(t, "", "--report-workflow"),
		"with an ingest job":            reportingAgent(t, "", "--platform-url", "https://app.example.com"),
		"the recipe of the action":      reportingAgent(t, "github-claude-code-action.yml"),
		"the recipe of the program":     reportingAgent(t, "github-claude-code.yml"),
		"needs as a list on its line":   strings.Replace(reportingAgent(t, ""), "needs: review", "needs: [review]", 1),
		"needs as a list over lines":    strings.Replace(reportingAgent(t, ""), "needs: review", "needs:\n            - review", 1),
		"a job named plan of their own": strings.Replace(reportingAgent(t, ""), "jobs:\n", "jobs:\n    plan:\n        runs-on: ubuntu-latest\n        steps:\n            - run: make plan\n", 1),
	}
	for name, workflow := range workflows {
		for planned, c := range map[string]struct {
			files   map[string]string
			project string
		}{
			"one directory":         {map[string]string{"infra/main.tf": aws}, "${{ env.TF_DIRECTORY }}"},
			"the root":              {map[string]string{"main.tf": aws}, "root"},
			"several directories":   {map[string]string{"dev/main.tf": aws, "prod/main.tf": aws}, "${{ matrix.directory }}"},
			"more than ten":         {many, "${{ matrix.directory }}"},
			"Pulumi":                {map[string]string{"Pulumi.yaml": "name: shop\nruntime: nodejs\n"}, "${{ env.PULUMI_STACK }}"},
			"Bicep":                 {map[string]string{"infra/main.bicep": "param x string\n"}, "${{ env.BICEP_FILE }}"},
			"two stacks of the CDK": {map[string]string{"cdk.json": "{}", "bin/shop.js": "new cdk.Stack(app, 'Shop');\nnew cdk.Stack(app, 'Jobs');\n"}, "${{ env.STACK_NAME }}"},
			"CloudFormation":        {map[string]string{"template.yaml": "AWSTemplateFormatVersion: '2010-09-09'\nResources: {}\n"}, "${{ env.STACK_NAME }}"},
		} {
			t.Run(name+", "+planned, func(t *testing.T) {
				patched, said := besidePatch(t, workflow, c.files)
				held := len(recipelint.LintBytes(agentsFile, []byte(workflow)).Findings)
				if findings := recipelint.LintBytes(agentsFile, []byte(patched)).Findings; len(findings) != held {
					t.Fatalf("%v\n%s", findings, patched)
				}
				jobs := decodeYAML(t, patched)["jobs"].(map[string]any)
				waits := []string{"plan"}
				if name == "a job named plan of their own" {
					waits[0] = "costroid-plan"
				}
				result := "${{ needs." + waits[0] + ".result }}"
				if planned == "more than ten" {
					waits = append([]string{"changed"}, waits...)
					result = renamed(changedResult, map[string]string{"plan": waits[1]})
				}
				readers := 0
				for job, value := range jobs {
					body := value.(map[string]any)
					inputs, _ := body["with"].(map[string]any)
					steps, _ := body["steps"].([]any)
					for _, step := range steps {
						with, _ := step.(map[string]any)["with"].(map[string]any)
						switch with["stage"] {
						case "report", "ingest":
							inputs = with
						case "estimate":
							if job != waits[len(waits)-1] || with["infrastructure-project"] != c.project {
								t.Errorf("job %s estimates the project %v", job, with["infrastructure-project"])
							}
						}
					}
					if inputs == nil {
						continue
					}
					readers++
					var needs []string
					for _, one := range body["needs"].([]any) {
						needs = append(needs, one.(string))
					}
					if inputs["plan-result"] != result || !slices.Equal(needs[1:], waits) {
						t.Errorf("job %s needs %v and is told %v", job, needs, inputs["plan-result"])
					}
				}
				if want := strings.Count(workflow, "stage: ingest") + 1; readers != want {
					t.Errorf("%d jobs read the rows, want %d", readers, want)
				}
				if condition := fmt.Sprint(jobs[waits[0]].(map[string]any)["if"]); strings.HasPrefix(condition, "github.event_name == 'pull_request' && ") != strings.Contains(workflow, "issue_comment") {
					t.Errorf("the plan runs if %s", condition)
				}
				for _, pin := range actionPin.FindAllString(patched, -1) {
					if !strings.Contains(pin, releaseBuild.commit) {
						t.Errorf("the patch leaves %s", pin)
					}
				}
				if !strings.Contains(said, "beside the agent's, and the one comment states both") || strings.Contains(said, "ANTHROPIC_API_KEY") || !strings.Contains(said, "gh secret set ") {
					t.Errorf("init says %s", said)
				}
			})
		}
	}
}

// TestAPlanBesideAnAgentCanTurnReceiptsOn has one patch add the plan and the
// receipts. The report alone reads receipts, and a workflow that states the
// input keeps its own word.
func TestAPlanBesideAnAgentCanTurnReceiptsOn(t *testing.T) {
	files := map[string]string{"main.tf": "provider \"aws\" {\n  region = \"us-east-1\"\n}\n"}
	for name, c := range map[string]struct {
		workflow string
		added    int
	}{
		"a step":           {reportingAgent(t, ""), 1},
		"a call":           {reportingAgent(t, "", "--report-workflow"), 1},
		"beside an ingest": {reportingAgent(t, "", "--platform-url", "https://app.example.com"), 1},
		"on already":       {reportingAgent(t, "", "--receipts"), 0},
	} {
		plain, _ := besidePatch(t, c.workflow, files)
		patched, said := besidePatch(t, c.workflow, files, "--receipts")
		if added := strings.Count(patched, receiptsInput) - strings.Count(plain, receiptsInput); added != c.added || strings.Count(patched, receiptsInput) != 1 {
			t.Errorf("%s: %d inputs added, want %d:\n%s", name, added, c.added, patched)
		}
		if findings := recipelint.LintBytes(agentsFile, []byte(patched)).Findings; len(findings) != len(recipelint.LintBytes(agentsFile, []byte(c.workflow)).Findings) {
			t.Errorf("%s: %v", name, findings)
		}
		if !strings.Contains(said, receiptSteps) {
			t.Errorf("%s: init says %s", name, said)
		}
	}
}

// TestInitHasNoPatchForEveryWorkflow gives init the workflows it does not add a
// plan to. It says why, and prints no part of a patch.
func TestInitHasNoPatchForEveryWorkflow(t *testing.T) {
	own := reportingAgent(t, "")
	for name, c := range map[string]struct {
		workflow string
		files    map[string]string
		args     []string
		want     string
	}{
		"a plan already":         {strings.Replace(own, "stage: read\n", "stage: read\n                  infrastructure-plan: plan.json\n", 1), nil, nil, "prices a plan already, so init has nothing to add"},
		"no push starts it":      {strings.Replace(own, "  pull_request:\n", "", 1), nil, nil, "add pull_request to its events"},
		"Terragrunt":             {own, map[string]string{"live/terragrunt.hcl": "terraform {\n  source = \"./app\"\n}\n"}, nil, "Terragrunt makes its plans in one job"},
		"needs on other lines":   {strings.Replace(own, "needs: review", "needs: [\n            review ]", 1), nil, nil, "in a layout init does not write into"},
		"one job for everything": {strings.ReplaceAll(own, "    report:\n        needs: review\n", "    report:\n        needs: review\n        # with the agent's\n")[:strings.Index(own, "\n    report:")] + "\n            - uses: " + releaseBuildPin.uses() + "\n              with:\n                  stage: report\n", nil, nil, "one job there runs the agent and reports it"},
		"the platform's address": {own, nil, []string{"--platform-url", "https://app.example.com"}, "leave out --pr, --skills and --platform-url"},
	} {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, agentsFile), c.workflow)
		for file, text := range c.files {
			writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
		}
		code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{githubHost, "--agent", noAgent}, c.args...)...)
		if code == 0 || stdout != "" || !strings.Contains(strings.Join(strings.Fields(stderr), " "), c.want) {
			t.Errorf("%s: exit %d, stdout %q: %s", name, code, stdout, stderr)
		}
	}
}

// TestExistingNamesTheWorkflowThatPlans patches an agent's workflow in a
// repository whose own plans already. Two reports would write over each other.
func TestExistingNamesTheWorkflowThatPlans(t *testing.T) {
	root := t.TempDir()
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	writeFile(t, filepath.Join(root, agentsFile), ownWorkflow)
	code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--existing", agentsFile)
	if want := fmt.Sprintf(twoReports, initOut[githubHost]); code != 0 || !strings.Contains(strings.Join(strings.Fields(stderr), " "), want) {
		t.Errorf("exit %d: %s", code, stderr)
	}
}
