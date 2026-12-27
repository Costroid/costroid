package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/focusfile"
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
	const opening = "Infrastructure, estimated: the change "
	if !strings.HasPrefix(check.Title, opening) || !strings.Contains(check.Title, " for 2026-12") || !strings.Contains(body, "**"+opening) {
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

// TestTheNoteOffGitHubSaysEveryStateOfAPlan reports what the plan jobs of the
// GitLab and Azure Pipelines templates keep, as their report jobs do. A plan
// over its limit fails the pipeline. Every other state shows a warning and never a
// clean pass, one within its limit included, because the job that priced the
// plan runs what the branch says. The note states each.
func TestTheNoteOffGitHubSaysEveryStateOfAPlan(t *testing.T) {
	bundle := estimatetest.Bundle(t)
	whole := readFile(t, goldenPlan(t, "update"))
	part := writeTemp(t, "part.json", strings.Replace(whole, `"complete":true`, `"complete":false`, 1))
	unchanged := writeTemp(t, "unchanged.json", `{"Changes": []}`)
	free := writeTemp(t, "free.json", `{"format_version":"1.2","terraform_version":"1.17.3","resource_changes":[{"address":"terraform_data.one","mode":"managed","type":"terraform_data","provider_name":"terraform.io/builtin/terraform","change":{"actions":["create"],"before":null,"after":{},"after_unknown":{}}}]}`)
	unknown := writeTemp(t, "unknown.json", strings.NewReplacer(`]}`, `,{"address":"aws_workspaces_workspace.logs","mode":"managed","type":"aws_workspaces_workspace","provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":["create"],"before":null,"after":{},"after_unknown":{}}}]}`).Replace(strings.TrimSpace(readFile(t, free))))
	freeStack := writeTemp(t, "free-stack.json", `{"StackId": "arn:aws:cloudformation:eu-central-1:123456789012:stack/shop/1", "ChangeSetId": "arn:aws:cloudformation:eu-central-1:123456789012:changeSet/costroid/1", "StackName": "shop", "Status": "CREATE_COMPLETE", "Changes": [{"Type": "Resource", "ResourceChange": {"Action": "Add", "LogicalResourceId": "Role", "ResourceType": "AWS::IAM::Role", "Scope": [], "Details": [], "AfterContext": "{\"Properties\":{}}"}}]}`)
	limit := func(rule, amount string) string {
		return "policy:\n  " + rule + ":\n    amount: " + amount + "\n    currency: USD\n  enforce: true\n"
	}
	plan := func(path string) []string {
		return []string{"--plan", path, "--prices", bundle, "--at", "2026-12-15T12:00:00Z"}
	}
	for _, state := range []struct {
		name     string
		estimate []string
		settings string
		exit     int
		opens    string
		says     string
	}{
		{"no limit set", plan(goldenPlan(t, "update")), "", 3, "**Infrastructure, estimated: the change takes USD 18.88 a month off, to USD 91.68 for 2026-12. No infrastructure limit is set, so this estimate asks nothing of you.**", ""},
		{"within the limit", plan(goldenPlan(t, "update")), limit("infrastructure_budget", "200"), 0, "**Within budget, by the job's own figures: the change takes USD 18.88 a month off, to an estimate of USD 91.68 for 2026-12, within the USD 200.00 infrastructure budget. Nothing outside the job checked the figures, so the check is neutral.**", ""},
		{"over the limit", plan(goldenPlan(t, "update")), limit("infrastructure_budget", "50"), 1, "**Over budget: the change takes USD 18.88 a month off, to an estimate of USD 91.68 for 2026-12, over the USD 50.00 infrastructure budget.**", ""},
		{"part of the resources, within the budget", plan(part), limit("infrastructure_budget", "200"), 3, "", "could not be judged"},
		{"within the increase", plan(goldenPlan(t, "update")), limit("infrastructure_increase", "200"), 0, "", "Nothing outside the job checked the figures"},
		{"an agent's rule beside the limit", plan(goldenPlan(t, "update")), limit("infrastructure_budget", "200") + "  run_budget_usd: 5\n", 3, "", "no rule on an agent's run was checked"},
		{"part of the resources", plan(part), limit("infrastructure_increase", "200"), 3, "", "could not be judged"},
		{"the plan failed", []string{"--unavailable", "plan_failed"}, limit("infrastructure_budget", "200"), 3, "**No infrastructure estimate: the plan ended in an error, so it holds nothing to price, as the job log says.**", ""},
		{"no price list answered", []string{"--unavailable", "prices_not_built"}, limit("infrastructure_budget", "200"), 3, "**No infrastructure estimate: the prices the plan needs could not be built, as the job log says", ""},
		{"nothing priced", plan(unknown), limit("infrastructure_budget", "200"), 3, "**No infrastructure estimate: each resource of the plan is free, waits for a quantity that the plan does not hold or has no price yet, as the job log says", ""},
		{"nothing costs anything", plan(free), limit("infrastructure_budget", "200"), 0, "**Within budget, by the job's own figures: the change does not move the month, an estimate of USD 0.00 for 2026-12, within the USD 200.00 infrastructure budget.", "1 resource is known and has no charge of its own: it is free."},
		{"a change set of free resources, with a limit on the increase", plan(freeStack), limit("infrastructure_increase", "200"), 0, "**Within limit, by the job's own figures: an infrastructure estimate adds nothing for 2026-12,", ""},
		{"a change set of free resources, with a budget", plan(freeStack), limit("infrastructure_budget", "200"), 3, "", "an estimate holds only the resources that change, so whether the whole month is within the USD 200.00 budget could not be judged"},
		{"no project planned", []string{"--unavailable", "no_project"}, limit("infrastructure_budget", "200"), 0, "", ""},
		{"nothing changed, with a limit on the increase", plan(unchanged), limit("infrastructure_increase", "200"), 0, "", "the template changes nothing in the stack, so there is nothing to price"},
		{"nothing changed, with both limits", plan(unchanged), limit("infrastructure_increase", "200") + "  infrastructure_budget:\n    amount: 200\n    currency: USD\n", 3, "", "the template changes nothing in the stack, so there is nothing to price"},
		{"nothing changed, with no limit", plan(unchanged), "", 3, "", "the template changes nothing in the stack, so there is nothing to price"},
		{"the plan failed under a limit on the increase", []string{"--unavailable", "plan_failed"}, limit("infrastructure_increase", "200"), 3, "", "the plan ended in an error"},
		{"nothing changed", plan(unchanged), limit("infrastructure_budget", "200"), 3, "", "the template changes nothing in the stack, so there is nothing to price"},
	} {
		stated := func(t *testing.T, notes func() []string) {
			t.Setenv(agentResultVariable, noAgentRuns)
			rows := filepath.Join(t.TempDir(), "costroid-rows.jsonl")
			if code, _, stderr := execute(t, append([]string{"infra", "estimate", "--out", rows}, state.estimate...)...); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			// The template's report job starts with a touch of the rows file.
			file, err := os.OpenFile(rows, os.O_CREATE|os.O_APPEND, 0o644)
			if err != nil {
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
			code, _, stderr := execute(t, "report", "--rows", rows, "--exit-on-verdict")
			posted := notes()
			if slices.Contains(state.estimate, "no_project") {
				if code != 0 || len(posted) != 0 || !strings.Contains(stderr, "no project was planned at this commit, which no limit holds back") {
					t.Errorf("exit %d, %d notes: %s", code, len(posted), stderr)
				}
				return
			}
			if len(posted) != 1 {
				t.Fatalf("%d notes: %s", len(posted), stderr)
			}
			people, _, _ := strings.Cut(posted[0], "<summary>Machine")
			if code != state.exit || !strings.Contains(people, state.says) || !strings.HasPrefix(people, "<!-- costroid:comment -->\n"+state.opens) {
				t.Errorf("exit %d, want %d, and the note reads\n%s", code, state.exit, people)
			}
			for _, never := range []string{"No agent run", "No figure", "The rows file holds no rows"} {
				if strings.Contains(people, never) {
					t.Errorf("the note says %q:\n%s", never, people)
				}
			}
		}
		t.Run("GitLab, "+state.name, func(t *testing.T) {
			stub := gitLabEnvironment(t)
			stub.Files[baseCommit] = map[string]string{configFile: state.settings}
			stated(t, func() (bodies []string) {
				for _, note := range stub.Notes {
					bodies = append(bodies, note.Body)
				}
				return bodies
			})
		})
		t.Run("Azure, "+state.name, func(t *testing.T) {
			stub := azureEnvironment(t)
			stub.Files[baseHead] = map[string]string{configFile: state.settings}
			stated(t, func() (bodies []string) {
				for _, thread := range stub.Threads {
					bodies = append(bodies, thread.Body)
				}
				return bodies
			})
		})
	}
}

// TestAMissingEstimateIsNotForgottenBesideAnother prices two plans into one
// rows file, one of which fails, in both orders. The plan that is there stands
// within the limit, and the report never says that the whole does. The guide
// shows the title, and costroid policy ends on it.
func TestAMissingEstimateIsNotForgottenBesideAnother(t *testing.T) {
	guide := readFile(t, "../../docs/infrastructure.md")
	bundle := estimatetest.Bundle(t)
	priced := []string{"--plan", goldenPlan(t, "update"), "--prices", bundle, "--at", "2026-12-15T12:00:00Z", "--source", "edge"}
	broken := writeTemp(t, "broken.json", `{"format_version":"1.2","errored":true}`)
	unchanged := []string{"--plan", writeTemp(t, "unchanged.json", `{"Changes": []}`), "--source", "network"}
	const increase, budget = "infrastructure_increase", "infrastructure_budget"
	for _, c := range []struct {
		name    string
		other   []string
		code    int
		rule    string
		exit    int
		opens   string
		because string
	}{
		{"a plan that failed", []string{"--unavailable", "plan_failed", "--source", "network"}, 0, increase, 3, "**Not decided, because another estimate is missing: an infrastructure estimate takes USD 18.88 a month off for 2026-12, ", "The plan ended in an error"},
		{"a plan the command refuses", []string{"--plan", broken, "--prices", bundle, "--source", "network"}, 125, budget, 3, "**Not decided, because another estimate is missing: the change takes USD 18.88 a month off, to an estimate of USD 91.68 for 2026-12, ", "Costroid could not read the plan"},
		{"a plan that is not there", []string{"--plan", filepath.Join(t.TempDir(), "none.json"), "--prices", bundle, "--source", "network"}, 125, budget, 3, "**Not decided, because another estimate is missing: ", "The step before it failed or did not run"},
		{"no price bundle", []string{"--plan", goldenPlan(t, "update"), "--prices", t.TempDir(), "--source", "network"}, 125, budget, 3, "**Not decided, because another estimate is missing: ", "The prices the workflow names hold no price bundle"},
		{"no change, under a budget", unchanged, 0, budget, 3, "**Not decided, because another estimate is missing: ", "The template changes nothing"},
		{"no change, under the increase", unchanged, 0, increase, 0, "**Within limit, by the job's own figures: ", "the template changes nothing"},
	} {
		for order, failsFirst := range map[string]bool{"first": true, "last": false} {
			t.Run(c.name+", "+order, func(t *testing.T) {
				stub := gitLabEnvironment(t)
				stub.Files[baseCommit] = map[string]string{configFile: "policy:\n  " + c.rule + ":\n    amount: 200\n    currency: USD\n"}
				t.Setenv(agentResultVariable, noAgentRuns)
				rows := filepath.Join(t.TempDir(), "costroid-rows.jsonl")
				estimate := func(args []string, want int) string {
					code, _, stderr := execute(t, append([]string{"infra", "estimate", "--out", rows}, args...)...)
					if code != want {
						t.Fatalf("exit %d, want %d: %s", code, want, stderr)
					}
					return stderr
				}
				if failsFirst {
					estimate(c.other, c.code)
				}
				said := strings.Contains(estimate(priced, 0), "costroid: warning: an earlier estimate for "+rows+" is not available: ")
				if want := failsFirst && !strings.HasPrefix(c.name, "no change"); said != want {
					t.Errorf("the estimate warns of the earlier one %t, want %t", said, want)
				}
				if !failsFirst {
					estimate(c.other, c.code)
				}
				code, _, stderr := execute(t, "report", "--rows", rows, "--exit-on-verdict")
				if len(stub.Notes) != 1 {
					t.Fatalf("%d notes: %s", len(stub.Notes), stderr)
				}
				people, _, _ := strings.Cut(stub.Notes[0].Body, "<summary>Machine")
				if code != c.exit || !strings.HasPrefix(people, "<!-- costroid:comment -->\n"+c.opens) || !strings.Contains(people, c.because) || !strings.Contains(people, "\nAnother infrastructure estimate: ") {
					t.Errorf("exit %d, want %d, and the note reads\n%s", code, c.exit, people)
				}
				title, _, _ := strings.Cut(strings.TrimPrefix(people, "<!-- costroid:comment -->\n**"), "**")
				if c.name == "a plan that failed" && !strings.Contains(guide, "\n"+title+"\n") {
					t.Errorf("the guide does not show the title %q", title)
				}
				held := []string{"policy", "--rows", rows, "--config", writeBaseConfig(t, stub.Files[baseCommit][configFile])}
				if _, stdout, _ := execute(t, held...); lastLine(stdout) != title {
					t.Errorf("costroid policy ends on\n%s\nand the check's title is\n%s", lastLine(stdout), title)
				}
				// The verdict alone holds no word of an estimate that is missing.
				_, _, warned := execute(t, append(held, "--json")...)
				if want := !strings.HasPrefix(c.name, "no change"); strings.Contains(warned, "costroid: warning: an estimate for "+rows+" is not available: ") != want {
					t.Errorf("costroid policy --json warns of the estimate %t, want %t: %s", !want, want, warned)
				}
			})
		}
	}
}

// TestAPlanWithinItsLimitExitsThreeWhenItsNoteIsNotPosted holds the report to
// its note: with no warning on the job, nobody would see that it is missing.
func TestAPlanWithinItsLimitExitsThreeWhenItsNoteIsNotPosted(t *testing.T) {
	stub := gitLabEnvironment(t)
	stub.Files[baseCommit] = map[string]string{configFile: "policy:\n  infrastructure_budget:\n    amount: 200\n    currency: USD\n"}
	stub.Fail["POST /notes"] = http.StatusForbidden
	t.Setenv(agentResultVariable, noAgentRuns)
	rows := filepath.Join(t.TempDir(), "costroid-rows.jsonl")
	if code, _, stderr := execute(t, "infra", "estimate", "--out", rows, "--plan", goldenPlan(t, "update"), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	code, _, stderr := execute(t, "report", "--rows", rows, "--exit-on-verdict")
	if code != exitVerdictNeutral || !strings.Contains(stderr, "comment not posted") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

// TestABudgetPassesTheJobOnAMonthThatLeavesPlansOut holds a budget for the month
// to one plan of three. The job ends well and its log says what was held to
// the budget, since a warning on each merge request is one nobody reads.
func TestABudgetPassesTheJobOnAMonthThatLeavesPlansOut(t *testing.T) {
	stub := gitLabEnvironment(t)
	stub.Files[baseCommit] = map[string]string{configFile: "policy:\n  infrastructure_budget:\n    amount: 200\n    currency: USD\n"}
	t.Setenv(agentResultVariable, noAgentRuns)
	rows := filepath.Join(t.TempDir(), "costroid-rows.jsonl")
	note := focusfile.LeftOut(focusfile.DefaultSource, nil, 0)
	note.Unchanged = &focusfile.Unchanged{Plans: 2}
	if err := putEstimateNote(rows, note); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := execute(t, "infra", "estimate", "--out", rows, "--plan", goldenPlan(t, "update"), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	code, _, stderr := execute(t, "report", "--rows", rows, "--exit-on-verdict")
	if code != 0 || !strings.Contains(stderr, "what the change reaches is not over the budget by the job's own figures") || len(stub.Notes) != 1 ||
		!strings.Contains(stub.Notes[0].Body, "**Not over budget in what this merge request changes, by the job's own figures: an infrastructure estimate is USD 91.68 for 2026-12, against the USD 200.00 infrastructure budget. This month leaves out 2 Terraform plans.**") {
		t.Errorf("exit %d: %s\n%v", code, stderr, stub.Notes)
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
	if want := "costroid: printed a patch for .github/workflows/review.yml, and wrote nothing"; code != 0 || !strings.Contains(stderr, want) {
		t.Errorf("beside an agent's workflow: exit %d, %s", code, stderr)
	}
	if left, err := os.ReadDir(filepath.Join(root, ".github", "workflows")); err != nil || len(left) != 1 {
		t.Errorf("beside an agent's workflow init wrote %v: %v", left, err)
	}
	// The agent's workflow stands where init would write its own.
	root = t.TempDir()
	agents := filepath.Join(root, filepath.FromSlash(initOut[githubHost]))
	writeFile(t, agents, string(recipe))
	code, _, stderr = runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", noAgent)
	if want := "costroid: printed a patch for " + initOut[githubHost] + ", and wrote nothing"; code != 0 || !strings.Contains(stderr, want) || readFile(t, agents) != string(recipe) {
		t.Errorf("over an agent's workflow: exit %d, %s", code, stderr)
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

// TestInitWithNoAgentPricesWhatTheRepositoryDeploys runs init in repositories
// that hold Pulumi projects, Bicep files, CloudFormation templates, Terraform files, several of
// them and none. A file of a hidden directory, or of a package npm installed,
// is not the repository's own. On GitHub each has a recipe of its own, on
// GitLab a job of the one template, and on Azure DevOps a value of the one
// pipeline's parameter.
func TestInitWithNoAgentPricesWhatTheRepositoryDeploys(t *testing.T) {
	const template, sam = "AWSTemplateFormatVersion: \"2010-09-09\"\nResources: {}\n", "Transform: AWS::Serverless-2016-10-31\n"
	forms := map[string]struct {
		needs, runs string
		secrets     []string
	}{
		"Terraform":      {planRecipeNeeds, " plan -input=false -lock=false ", []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"}},
		"Bicep":          {bicepRecipeNeeds, "az deployment group what-if", []string{"AZURE_CLIENT_ID", "AZURE_CLIENT_SECRET", "AZURE_TENANT_ID", "AZURE_SUBSCRIPTION_ID"}},
		"Pulumi":         {pulumiRecipeNeeds, "pulumi preview", []string{"PULUMI_ACCESS_TOKEN", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"}},
		"CloudFormation": {stackRecipeNeeds, "aws cloudformation deploy", []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"}},
	}
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"Bicep":                           {map[string]string{"infra/main.bicep": ""}, "Bicep"},
		"Bicep, and Terraform's cache":    {map[string]string{"infra/main.bicep": "", ".terraform/modules/a/main.tf": "", "node_modules/a/main.tf": ""}, "Bicep"},
		"Bicep and Terraform":             {map[string]string{"a/main.bicep": "", "infra/main.tf": ""}, "Terraform"},
		"Bicep and OpenTofu":              {map[string]string{"main.bicep": "", "main.tofu": ""}, "Terraform"},
		"Terraform":                       {map[string]string{"infra/main.tf": ""}, "Terraform"},
		"none":                            {nil, "Terraform"},
		"Bicep in a hidden directory":     {map[string]string{".cache/main.bicep": ""}, "Terraform"},
		"parameters and no file to them":  {map[string]string{"main.bicepparam": ""}, "Terraform"},
		"a template":                      {map[string]string{"infra/stack.yml": template}, "CloudFormation"},
		"a template in JSON":              {map[string]string{"infra/stack.json": `{"AWSTemplateFormatVersion": "2010-09-09"}`}, "CloudFormation"},
		"SAM":                             {map[string]string{"template.yaml": sam}, "CloudFormation"},
		"SAM's settings":                  {map[string]string{"samconfig.toml": ""}, "CloudFormation"},
		"the CDK":                         {map[string]string{"cdk.json": "{}"}, "CloudFormation"},
		"a template and Terraform":        {map[string]string{"a.yaml": template, "main.tf": ""}, "Terraform"},
		"a template and Bicep":            {map[string]string{"a.yaml": template, "main.bicep": ""}, "Bicep"},
		"a template npm installed":        {map[string]string{"node_modules/a/stack.yml": template}, "Terraform"},
		"YAML that is no template":        {map[string]string{"values.yaml": "replicas: 2\n"}, "Terraform"},
		"a page that shows a template":    {map[string]string{"README.md": template}, "Terraform"},
		"a Pulumi project":                {map[string]string{"infra/Pulumi.yaml": "name: shop\n"}, "Pulumi"},
		"a Pulumi project's short ending": {map[string]string{"Pulumi.yml": ""}, "Pulumi"},
		"a Pulumi stack with no project":  {map[string]string{"Pulumi.dev.yaml": ""}, "Terraform"},
		"Pulumi and what it deploys":      {map[string]string{"Pulumi.yaml": "", "a.yaml": template, "main.bicep": ""}, "Pulumi"},
		"Pulumi and Terraform":            {map[string]string{"Pulumi.yaml": "", "main.tf": ""}, "Terraform"},
		"a template under another ending": {map[string]string{"shop.template": template}, "CloudFormation"},
	} {
		root := t.TempDir()
		for file, text := range c.files {
			writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
		}
		code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "github", "--agent", noAgent)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", name, code, stderr)
		}
		found := findTerraform(root)
		said, want, directory := stdout+stderr, forms[c.want], found.directory()
		if c.want == "CloudFormation" {
			want.needs = findStack(root).needs(want.needs)
		}
		if flat := strings.Join(strings.Fields(said), " "); !strings.Contains(flat, found.named(inDirectory(want.needs, directory))) || strings.Count(said, "gh secret set ") != len(want.secrets) {
			t.Errorf("%s: init says:\n%s", name, said)
		}
		for _, secret := range want.secrets {
			if !strings.Contains(said, "gh secret set "+secret+"\n") {
				t.Errorf("%s: init does not name %s", name, secret)
			}
		}
		written := readFile(t, filepath.Join(root, ".github", "workflows", "costroid.yml"))
		if !strings.Contains(written, want.runs) || strings.Contains(written, "Copy to") {
			t.Errorf("%s: init wrote:\n%s", name, written)
		}

		// On GitLab the one template names the plan, and init says what that
		// job needs. Nothing it says is of an agent, a label or a budget.
		code, stdout, stderr = runInit(t, root, releaseBuild, costroid.Recipes, "gitlab", "--agent", noAgent, "--out", "ci/costroid.yml")
		if code != 0 {
			t.Fatalf("%s: on GitLab, exit %d: %s", name, code, stderr)
		}
		plan := strings.ToLower(c.want)
		said = strings.Join(strings.Fields(stdout+stderr), " ")
		for _, sentence := range []string{found.named(inDirectory(gitlabPlanNeeds[plan], directory)), gitlabPlanToken} {
			if sentence == "" || !strings.Contains(said, sentence) {
				t.Errorf("%s: on GitLab, init does not say %q:\n%s", name, sentence, said)
			}
		}
		for _, never := range []string{"ANTHROPIC_API_KEY", "CODEX_API_KEY", agentLabel, "Each push"} {
			if strings.Contains(said, never) {
				t.Errorf("%s: on GitLab, init says %q:\n%s", name, never, said)
			}
		}
		written = readFile(t, filepath.Join(root, "ci", "costroid.yml"))
		if again := deployedPlanOnAzure(t, name, root); again != plan {
			t.Errorf("%s: on Azure DevOps, the pipeline prices %q, want %q", name, again, plan)
		}
		for _, line := range []string{"\n  COSTROID_AGENT: none\n", "\n  COSTROID_PLAN: " + plan + "\n", "\ncostroid:" + plan + ":\n"} {
			if strings.Count(written, line) != 1 {
				t.Errorf("%s: on GitLab, the template holds %q %d times", name, line, strings.Count(written, line))
			}
		}
	}
}

// deployedPlanOnAzure runs init for Azure DevOps in the repository at root and
// answers the plan the pipeline it wrote prices. init says what that plan
// needs, where its credential goes and the steps left in the project, and
// prints no command of another host's.
func deployedPlanOnAzure(t *testing.T, name, root string) string {
	t.Helper()
	code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, azureHost, "--agent", noAgent)
	if code != 0 {
		t.Fatalf("%s: on Azure DevOps, exit %d: %s", name, code, stderr)
	}
	settings := map[string]string{}
	for _, match := range azureParameter.FindAllStringSubmatch(readFile(t, filepath.Join(root, initOut[azureHost])), -1) {
		settings[match[1]] = match[2]
	}
	said := strings.Join(strings.Fields(stdout+stderr), " ")
	found := findTerraform(root)
	for _, sentence := range []string{found.named(inDirectory(azurePlanNeeds[settings["plan"]], found.directory())), azureCredential, fmt.Sprintf(azureProjectSteps, initOut[azureHost]), "git add " + initOut[azureHost]} {
		if sentence == "" || !strings.Contains(said, sentence) {
			t.Errorf("%s: on Azure DevOps, init does not say %q:\n%s", name, sentence, stderr)
		}
	}
	for _, never := range []string{"gh ", "ANTHROPIC_API_KEY", agentLabel, "merge request", "CI/CD variable"} {
		if strings.Contains(said, never) {
			t.Errorf("%s: on Azure DevOps, init says %q:\n%s", name, never, stderr)
		}
	}
	return settings["plan"]
}

// TestInitOnAzureDevOpsRefusesWhatItDoesNotDo asks init for a pipeline with an
// agent, and with each flag whose work is another host's. It writes nothing.
func TestInitOnAzureDevOpsRefusesWhatItDoesNotDo(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--agent", "claude"}, `--agent on azure is one of none, not "claude"`},
		{[]string{"--agent", noAgent, "--pr"}, "--pr opens a pull request with gh, which works on GitHub alone"},
		{[]string{"--agent", noAgent, "--post-review"}, "--post-review posts the agent's answer on GitHub alone"},
		{[]string{"--agent", noAgent, "--receipts"}, "--receipts has the report read receipts, which it does on GitHub alone"},
		{[]string{"--agent", noAgent, "--platform-url", "https://app.costroid.com"}, "the pipeline on Azure DevOps sends nothing to Costroid Platform"},
		{[]string{"--agent", noAgent, "--skills"}, "the pipeline on Azure DevOps runs no agent"},
		{[]string{"--agent", noAgent, "--action-ref", otherCommit}, "the Azure DevOps template installs a release by its version"},
		{[]string{"--existing", "review.yml", "--agent", "claude"}, "and the host is azure"},
	} {
		root := t.TempDir()
		code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{azureHost}, c.args...)...)
		if code != exitUsage || stdout != "" || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, want %q", c.args, code, stdout, stderr, c.want)
		}
		if files := tree(t, root); len(files) != 0 {
			t.Errorf("%v: init wrote %v", c.args, files)
		}
	}
}
