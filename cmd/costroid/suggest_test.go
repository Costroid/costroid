package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid"
)

const planOnPull = `on:
  pull_request:
jobs:
  terraform:
    runs-on: ubuntu-24.04
    steps:
      - run: terraform init
      - run: terraform plan -input=false
`

// TestARepositoryOfTerraformIsSentToThePlan holds the first command init and
// doctor name to what the repository holds: a plan's price where there is
// infrastructure and no trace of a coding agent, and an agent's elsewhere. The
// command init names is one that runs.
func TestARepositoryOfTerraformIsSentToThePlan(t *testing.T) {
	const holds = "This repository holds Terraform, and nothing in it names a coding agent."
	terraform := map[string]string{"infra/main.tf": onAWS}
	with := func(name, text string) map[string]string {
		return map[string]string{"infra/main.tf": onAWS, name: text}
	}
	for name, c := range map[string]struct {
		files map[string]string
		plan  bool
	}{
		"Terraform alone":            {files: terraform, plan: true},
		"Terraform it plans already": {files: with(workflowDir+"/terraform.yml", planOnPull), plan: true},
		"Terraform and a CLAUDE.md":  {files: with("CLAUDE.md", "# Notes\n")},
		"Terraform and an agent's job on GitLab": {
			files: with(gitlabCI, "review:\n  script:\n    - claude -p \"Review it.\"\n"),
		},
		"no Terraform": {files: map[string]string{"main.go": "package main\n"}},
	} {
		for _, host := range []string{githubHost, gitlabHost} {
			root := doctorRepository(t, c.files)
			want := initExample(host)
			if c.plan {
				want = "costroid init " + host + " --agent none"
			}
			code, _, refusal := runInit(t, root, releaseBuild, costroid.Recipes, host)
			if code != exitUsage || !strings.Contains(refusal, "\nExample:\n  "+want+"\n") || strings.Contains(refusal, holds) != c.plan {
				t.Errorf("%s: init %s exits %d and names no %q:\n%s", name, host, code, want, refusal)
				continue
			}
			runsTheExample(t, root, refusal, host)
		}
		_, stdout, _ := runDoctor(t, doctorRepository(t, c.files), ghHost("", ""))
		want := "run costroid init github --agent claude"
		if c.files[gitlabCI] != "" {
			want = "run costroid init gitlab --agent claude"
		}
		if c.plan {
			want = "run costroid init github --agent none, which prices the Terraform here on each pull request"
		}
		if !strings.Contains(stdout, want+"\n") {
			t.Errorf("%s: doctor does not say %q:\n%s", name, want, stdout)
		}
	}
	troubleshootingLists(t, holds)
}

// TestInitSaysWhenAPlanIsMadeTwice runs init where a workflow of the team
// plans pull requests, and where none does.
func TestInitSaysWhenAPlanIsMadeTwice(t *testing.T) {
	said := secondPlan(workflowDir+"/terraform.yml", initOut[githubHost])
	for name, c := range map[string]struct {
		workflow string
		twice    bool
	}{
		"a plan on pull requests":     {workflow: planOnPull, twice: true},
		"a plan on the main branch":   {workflow: strings.Replace(planOnPull, "pull_request", "push", 1)},
		"a comment that names a plan": {workflow: strings.Replace(planOnPull, "- run: terraform plan -input=false", "- run: |\n          # terraform plan runs elsewhere\n          terraform validate", 1)},
	} {
		root := doctorRepository(t, map[string]string{"infra/main.tf": onAWS, workflowDir + "/terraform.yml": c.workflow})
		code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent)
		if code != 0 {
			t.Fatalf("%s: init exited %d: %s", name, code, stderr)
		}
		if strings.Contains(strings.Join(strings.Fields(stderr), " "), said) != c.twice {
			t.Errorf("%s: init says that it is planned twice: %t, want %t:\n%s", name, !c.twice, c.twice, stderr)
		}
	}
	_, anchor, _ := strings.Cut(said, "/infrastructure#")
	page := readFile(t, filepath.Join(filepath.Dir(troubleshootingPage), "infrastructure.md"))
	if anchor == "" || !strings.Contains(strings.ToLower(page), "\n### "+strings.ReplaceAll(anchor, "-", " ")+"\n") {
		t.Errorf("docs/infrastructure.md has no part %q", anchor)
	}
}

// TestInitOnGitLabSaysWhenAnAgentRunsTwice runs init in projects whose
// pipeline runs an agent in no job, in one and in two.
func TestInitOnGitLabSaysWhenAnAgentRunsTwice(t *testing.T) {
	const (
		review = "review:\n  script:\n    - npx @anthropic-ai/claude-code --version\n    - git diff | claude -p \"Review it.\"\n"
		fix    = "fix:\n  before_script:\n    - codex --version\n  script: codex exec \"Fix it.\"\n"
	)
	for pipeline, jobs := range map[string][]string{
		"build:\n  script:\n    - claude --version\n    # claude -p\n": nil,
		review:       {"review"},
		review + fix: {"review", "fix"},
	} {
		root := doctorRepository(t, map[string]string{gitlabCI: pipeline})
		code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, gitlabHost, "--agent", "claude")
		if code != 0 {
			t.Fatalf("init exited %d: %s", code, stderr)
		}
		flat := strings.Join(strings.Fields(stderr), " ")
		if len(jobs) == 0 {
			if strings.Contains(flat, "runs another") {
				t.Errorf("init says that an agent runs twice in\n%s\n%s", pipeline, stderr)
			}
			continue
		}
		if !strings.Contains(flat, secondAgent(jobs)) {
			t.Errorf("init does not say %q:\n%s", secondAgent(jobs), stderr)
		}
	}
}

// TestInitOnGitLabSaysWhenThePipelinePlansAlready runs init --agent none in
// projects whose pipeline makes no plan, one of its own and two that share
// their lines.
func TestInitOnGitLabSaysWhenThePipelinePlansAlready(t *testing.T) {
	const shared = ".plan:\n  script:\n    - terraform init\n    - terraform plan -out=plan.cache\n"
	for name, c := range map[string]struct {
		pipeline string
		jobs     []string
	}{
		"a job that only validates": {pipeline: "validate:\n  script: terraform validate\n"},
		"a job that applies a plan": {pipeline: "apply:\n  script:\n    - terraform apply -input=false plan.bin\n"},
		"a job that plans":          {pipeline: "plan:\n  script:\n    - gitlab-tofu plan\n", jobs: []string{"plan"}},
		"two that extend one":       {pipeline: shared + "dev:\n  extends: .plan\nprod:\n  extends: [.plan, .other]\n", jobs: []string{"dev", "prod"}},
		"one with a script of its own": {
			pipeline: shared + "docs:\n  extends: .plan\n  script: make docs\n",
		},
		"one that extends itself": {pipeline: "plan:\n  extends: plan\n"},
	} {
		root := doctorRepository(t, map[string]string{"infra/main.tf": onAWS, gitlabCI: c.pipeline})
		code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, gitlabHost, "--agent", noAgent, "--out", initOut[gitlabHost])
		if code != 0 {
			t.Fatalf("%s: init exited %d: %s", name, code, stderr)
		}
		flat := strings.Join(strings.Fields(stderr), " ")
		if len(c.jobs) == 0 {
			if strings.Contains(flat, "plans once more") {
				t.Errorf("%s: init says that the pipeline plans already:\n%s", name, stderr)
			}
			continue
		}
		if said := ownPlan(c.jobs, terraformPlan); !strings.Contains(flat, said) {
			t.Errorf("%s: init does not say %q:\n%s", name, said, stderr)
		}
	}
	_, anchor, _ := strings.Cut(ownPlan([]string{"plan"}, terraformPlan), "/gitlab-infrastructure#")
	page := readFile(t, filepath.Join(filepath.Dir(troubleshootingPage), "gitlab-infrastructure.md"))
	if anchor == "" || !strings.Contains(strings.ToLower(page), "\n### "+strings.ReplaceAll(anchor, "-", " ")+"\n") {
		t.Errorf("docs/gitlab-infrastructure.md has no part %q", anchor)
	}
}

// TestALineThatPlansIsToldFromOneThatUsesAPlan reads lines as teams write them.
func TestALineThatPlansIsToldFromOneThatUsesAPlan(t *testing.T) {
	for _, line := range []string{
		"terraform plan",
		"terraform -chdir=infra plan -out=plan.bin",
		"terraform plan|tee plan.txt",
		"terraform plan>plan.txt",
		"terraform plan&&terraform show plan.bin",
		`bash -c "terraform plan"`,
		"sh -c 'cd infra && tofu plan'",
		"(cd infra; terraform plan)",
		"text=$(terraform plan)",
		"text=`terraform plan`",
		"terraform init && terraform plan",
		"terraform workspace select live; terraform plan;",
		"terragrunt run-all plan",
		"terragrunt run --all plan",
		"terragrunt --working-dir live plan",
		"docker run --rm hashicorp/terraform:1.9 plan",
		"gitlab-tofu plan",
	} {
		if !runsAPlan(line) {
			t.Errorf("%q makes no plan", line)
		}
	}
	for _, line := range []string{
		"terraform apply plan",
		"terraform apply plan.bin",
		"terraform -chdir=infra apply -input=false plan",
		"terraform show -json plan",
		"terraform init&&terraform apply plan",
		`bash -c "terraform apply plan"`,
		"terraform validate",
		"terraform workspace select plan",
		"terraform init -backend-config=plan",
		"cat plan",
	} {
		if runsAPlan(line) {
			t.Errorf("%q makes a plan", line)
		}
	}
}

// TestDoctorKnowsAPlanOfThePipelinesOwn follows init's advice on GitLab: with
// COSTROID_PLAN own, the template plans no directory and signs in to no cloud,
// so doctor asks for neither.
func TestDoctorKnowsAPlanOfThePipelinesOwn(t *testing.T) {
	const (
		plan       = "plan:\n  script:\n    - terraform plan -out=plan.cache\n"
		unplanned  = " does not plan the Terraform in "
		credential = "the template needs your cloud's credential"
	)
	root := doctorRepository(t, map[string]string{"infra/main.tf": onAWS, gitlabCI: plan})
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, gitlabHost, "--agent", noAgent, "--out", initOut[gitlabHost]); code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	include := "include:\n  - local: " + initOut[gitlabHost] + "\n"
	writeFile(t, filepath.Join(root, "network", "main.tf"), onAWS)
	for pipeline, own := range map[string]bool{
		include + plan: false,
		include + "variables:\n  COSTROID_PLAN: own\n" + plan: true,
	} {
		writeFile(t, filepath.Join(root, gitlabCI), pipeline)
		_, stdout, _ := runDoctor(t, root, ghHost("", ""))
		if strings.Contains(stdout, unplanned) == own || strings.Contains(stdout, credential) == own {
			t.Errorf("doctor on\n%s\nsays:\n%s", pipeline, stdout)
		}
		if said := "costroid:own prices the plan your own job makes, so the template needs no credential of your cloud, only COSTROID_GITLAB_TOKEN"; strings.Contains(stdout, said) != own {
			t.Errorf("doctor on\n%s\nand %q:\n%s", pipeline, said, stdout)
		}
	}
}

// TestInitOnAzureSaysWhenAPipelinePlansAlready asks for a pipeline of
// Costroid's own by its path, beside one where a script or a task makes the
// plan. Costroid's own pipeline is not one.
func TestInitOnAzureSaysWhenAPipelinePlansAlready(t *testing.T) {
	const task = "jobs:\n  - job: plan\n    steps:\n      - task: %s\n        inputs:\n          command: %s\n"
	for name, c := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"no pipeline":                {},
		"the templates in place":     {files: map[string]string{"azure-pipelines.yml": "jobs:\n  - job: plan\n    steps:\n      - bash: terraform plan\n      - template: /.azuredevops/costroid-own-plan.yml\n"}, want: []string{"azure-pipelines.yml"}},
		"a script that plans":        {files: map[string]string{"azure-pipelines.yml": "steps:\n  - bash: |\n      terraform init\n      terraform plan -out=plan.bin\n"}, want: []string{"azure-pipelines.yml"}},
		"a script in a task":         {files: map[string]string{"azure-pipelines.yml": "steps:\n  - task: AzureCLI@2\n    inputs:\n      inlineScript: tofu plan\n"}, want: []string{"azure-pipelines.yml"}},
		"a script that applies":      {files: map[string]string{"azure-pipelines.yml": "steps:\n  - script: terraform apply plan.bin\n"}},
		"a task that plans":          {files: map[string]string{".azuredevops/infra.yml": fmt.Sprintf(task, "TerraformTask@5", "plan"), "azure-pipelines-live.yml": fmt.Sprintf(task, "TerraformCLI@2", "plan")}, want: []string{".azuredevops/infra.yml", "azure-pipelines-live.yml"}},
		"a task that only validates": {files: map[string]string{"azure-pipelines.yml": fmt.Sprintf(task, "TerraformTask@5", "validate")}},
		"a file that is not YAML":    {files: map[string]string{"azure-pipelines.yml": "steps: [\n"}},
	} {
		files := map[string]string{"infra/main.tf": onAWS}
		maps.Copy(files, c.files)
		root := doctorRepository(t, files)
		code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, azureHost, "--agent", noAgent, "--out", initOut[azureHost])
		if code != 0 {
			t.Fatalf("%s: init exited %d: %s", name, code, stderr)
		}
		flat := strings.Join(strings.Fields(stderr), " ")
		if len(c.want) == 0 && strings.Contains(flat, "plans once more") {
			t.Errorf("%s: init says that a pipeline plans already:\n%s", name, stderr)
		}
		if len(c.want) > 0 && !strings.Contains(flat, ownAzurePlan(root, c.want, initOut[azureHost])) {
			t.Errorf("%s: init does not say %q:\n%s", name, ownAzurePlan(root, c.want, initOut[azureHost]), stderr)
		}
		if done := strings.Contains(flat, "azure-pipelines.yml has Costroid price the plan it makes already."); done != (name == "the templates in place") {
			t.Errorf("%s: that init says the plan is priced already is %v:\n%s", name, done, stderr)
		}
	}
	_, anchor, _ := strings.Cut(ownAzurePlan("", []string{"a"}, "b"), "/azure-devops#")
	page := readFile(t, filepath.Join(filepath.Dir(troubleshootingPage), "azure-devops.md"))
	if anchor == "" || !strings.Contains(strings.ToLower(page), "\n### "+strings.ReplaceAll(anchor, "-", " ")+"\n") {
		t.Errorf("docs/azure-devops.md has no part %q", anchor)
	}
}
