package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/infra/tffiles"
	"github.com/Costroid/costroid/internal/recipelint"
)

const (
	vpc       = "resource \"aws_vpc\" \"a\" {\n}\n"
	inBucket  = "terraform {\n  backend \"s3\" {}\n}\n"
	wholeS3   = "terraform {\n  backend \"s3\" {\n    bucket = \"b\"\n    key = \"k\"\n    region = \"eu-west-1\"\n  }\n}\n"
	oneState  = "bucket = \"b\"\nkey = \"k\"\nregion = \"eu-west-1\"\n"
	sizeAsked = "variable \"size\" {}\n"
)

// TestInitFindsTheEnvironmentsOfADirectory lays the files of variables and of
// settings out in the ways teams do, and reads what each plan is given.
func TestInitFindsTheEnvironmentsOfADirectory(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"no such files": {map[string]string{"infra/main.tf": vpc}, nil},
		"a file for each": {map[string]string{"infra/main.tf": vpc + inBucket + sizeAsked,
			"infra/dev.tfvars": "size = 1\n", "infra/prod.tfvars": "size = 2\n", "infra/dev.s3.tfbackend": oneState, "infra/prod.s3.tfbackend": oneState}, []string{
			"infra|prod|-backend-config=prod.s3.tfbackend|-var-file=prod.tfvars|", "infra|dev|-backend-config=dev.s3.tfbackend|-var-file=dev.tfvars|"}},
		"a directory for each, with a file for all": {map[string]string{"infra/main.tf": vpc + inBucket + sizeAsked + "variable \"name\" {}\n",
			"infra/env/common.tfvars": "name = \"a\"\n", "infra/env/dev/terraform.tfvars": "size = 1\n", "infra/env/dev/backend.hcl": oneState,
			"infra/env/production/terraform.tfvars": "size = 1\n", "infra/env/production/backend.hcl": oneState}, []string{
			"infra|production|-backend-config=env/production/backend.hcl|-var-file=env/common.tfvars -var-file=env/production/terraform.tfvars|",
			"infra|dev|-backend-config=env/dev/backend.hcl|-var-file=env/common.tfvars -var-file=env/dev/terraform.tfvars|"}},
		"files beside the directory": {map[string]string{"terraform/app/main.tf": vpc + inBucket + sizeAsked, "terraform/config/dev.tfvars": "size = 1\n", "terraform/config/dev.tfbackend": oneState}, []string{
			"terraform/app|dev|-backend-config=../config/dev.tfbackend|-var-file=../config/dev.tfvars|"}},
		"a state with a workspace for each": {map[string]string{"infra/main.tf": vpc + wholeS3 + sizeAsked, "infra/dev.tfvars": "size = 1\n", "infra/prod.tfvars": "size = 1\n"}, []string{
			"infra|prod||-var-file=prod.tfvars|prod", "infra|dev||-var-file=dev.tfvars|dev"}},
		"one file and one state": {map[string]string{"infra/main.tf": vpc + inBucket, "infra/remote.tfbackend": oneState}, []string{"infra||-backend-config=remote.tfbackend||"}},
		"a variable that names the environment": {map[string]string{"infra/main.tf": vpc + inBucket + "variable \"env\" {}\n", "infra/dev.tfbackend": oneState, "infra/prod.tfbackend": oneState}, []string{
			"infra|prod|-backend-config=prod.tfbackend|-var=env=prod|", "infra|dev|-backend-config=dev.tfbackend|-var=env=dev|"}},
		"what a tool or a person reads": {map[string]string{"infra/main.tf": vpc + sizeAsked, "infra/example.tfvars": "size = 1\n", "infra/terraform.tfvars": "size = 1\n", "infra/a.auto.tfvars": "size = 1\n",
			"infra/other.tfvars": "unknown = 1\n", "infra/a b.tfvars": "size = 1\n", "infra/tflint.hcl": "a = 1\n"}, nil},
		"files that another directory owns": {map[string]string{"net/main.tf": vpc + sizeAsked, "app/main.tf": vpc + sizeAsked, "vars/net.tfvars": "size = 1\n", "vars/app.tfvars": "size = 1\n"}, []string{
			"app|||-var-file=../vars/app.tfvars|", "net|||-var-file=../vars/net.tfvars|"}},
		"a workspace of HCP Terraform": {map[string]string{"infra/main.tf": vpc + sizeAsked + "terraform {\n  cloud {\n  }\n}\n", "infra/dev.tfvars": "size = 1\n"}, nil},
	} {
		root := t.TempDir()
		for file, text := range c.files {
			writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
		}
		found := findTerraform(root)
		var got []string
		for _, directory := range found.directories {
			for _, e := range found.environments[directory] {
				got = append(got, strings.Join([]string{directory, e.name, strings.Join(e.init, " "), strings.Join(e.plan, " "), e.workspace}, "|"))
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: the environments are\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
}

// TestTheValueOfAnEnvironmentsVariable gives a variable the name of its
// environment, or the part of it that its validation allows.
func TestTheValueOfAnEnvironmentsVariable(t *testing.T) {
	for _, c := range []struct{ name, allowed, want string }{
		{"prod", "", "prod"},
		{"shop-prod", "", "shop-prod"},
		{"eu/prod", "", ""},
		{"shop-prod", "test prod", "prod"},
		{"eu/prod", "test prod", "prod"},
		{"shop-prod", "shop-prod prod", "shop-prod"},
		{"test-prod", "test prod", ""},
		{"live", "test prod", ""},
	} {
		if got := allowedName(c.name, strings.Fields(c.allowed)); got != c.want {
			t.Errorf("%s of %q is given %q, want %q", c.name, c.allowed, got, c.want)
		}
	}
}

// TestInitPlansEachEnvironmentInAJobOfItsOwn runs init where a directory has
// environments, on both hosts. Each job has Terraform's own variables, and the
// comment tells the plans apart.
func TestInitPlansEachEnvironmentInAJobOfItsOwn(t *testing.T) {
	files := map[string]string{"infra/main.tf": vpc + wholeS3 + sizeAsked + "variable \"token\" {}\n", "infra/123.tfvars": "size = 1\n", "infra/prod.tfvars": "size = 1\n"}
	workflow, said := initPlanWorkflow(t, files)
	for _, want := range []string{
		"        include:\n          - directory: infra\n            environment: prod\n            workspace: prod\n            plan: -var-file=prod.tfvars\n" +
			"          - directory: infra\n            environment: \"123\"\n            workspace: \"123\"\n            plan: -var-file=123.tfvars\n",
		"      TF_DIRECTORY: ${{ matrix.directory }}\n      TF_WORKSPACE: ${{ matrix.workspace }}\n      TF_CLI_ARGS_plan: ${{ matrix.plan }}\n",
		"          infrastructure-project: ${{ matrix.directory }} ${{ matrix.environment }}\n",
		"          TF_VAR_token: ${{ secrets.TF_VAR_TOKEN }}\n",
	} {
		if strings.Count(string(workflow), want) != 1 {
			t.Errorf("the workflow does not hold\n%sonce:\n%s", want, workflow)
		}
	}
	for _, want := range []string{"runs terraform in infra (prod and 123), each in a job of its own", "The plan asks for a value that no file gives, so the commands below set it.",
		"One credential plans every environment.", "gh secret set TF_VAR_TOKEN", "gh variable set AWS_REGION"} {
		if !strings.Contains(said, want) {
			t.Errorf("init does not say %q: %s", want, said)
		}
	}
	if findings := recipelint.LintBytes("costroid.yml", workflow).Findings; len(findings) != 0 {
		t.Error(findings)
	}

	root := t.TempDir()
	for file, text := range files {
		writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
	}
	code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, gitlabHost, "--agent", noAgent)
	if code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	template := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[gitlabHost])))
	const want = "      - TF_DIRECTORY: infra\n        COSTROID_PROJECT: infra prod\n        TF_WORKSPACE: prod\n        TF_CLI_ARGS_plan: -var-file=prod.tfvars\n" +
		"      - TF_DIRECTORY: infra\n        COSTROID_PROJECT: infra 123\n        TF_WORKSPACE: \"123\"\n        TF_CLI_ARGS_plan: -var-file=123.tfvars\n"
	if !strings.Contains(template, want) {
		t.Errorf("the template does not hold\n%s:\n%s", want, template)
	}
	if said := strings.Join(strings.Fields(stdout+stderr), " "); !strings.Contains(said, "Set TF_VAR_token as CI/CD variables too.") {
		t.Errorf("init on GitLab says %s", said)
	}

	root = t.TempDir()
	for file, text := range files {
		writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
	}
	code, stdout, stderr = runInit(t, root, releaseBuild, costroid.Recipes, azureHost, "--agent", noAgent)
	if code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	const matrix = "        infra_prod:\n          TF_DIRECTORY: infra\n          COSTROID_PROJECT: infra prod\n          TF_WORKSPACE: prod\n          TF_CLI_ARGS_PLAN: -var-file=prod.tfvars\n" +
		"        infra_123:\n          TF_DIRECTORY: infra\n          COSTROID_PROJECT: infra 123\n          TF_WORKSPACE: \"123\"\n          TF_CLI_ARGS_PLAN: -var-file=123.tfvars\n"
	if pipeline := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[azureHost]))); !strings.Contains(pipeline, matrix) {
		t.Errorf("the pipeline does not hold\n%s:\n%s", matrix, pipeline)
	}
	if said := strings.Join(strings.Fields(stdout+stderr), " "); !strings.Contains(said, "In each entry of the matrix, add -var token=VALUE to TF_CLI_ARGS_PLAN, with your own") {
		t.Errorf("init on Azure DevOps says %s", said)
	}
}

// TestInitOnAzureDevOpsGivesTheOnePlanWhatItAsksFor runs init over one directory
// that has one file of values, or leaves a value and its state's settings to the
// command.
func TestInitOnAzureDevOpsGivesTheOnePlanWhatItAsksFor(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		holds string
		says  []string
	}{
		"a file of values": {map[string]string{"infra/main.tf": vpc + sizeAsked + "variable \"token\" {}\n", "infra/prod.tfvars": "size = 1\n"},
			"  TF_DIRECTORY: infra\n  TF_CLI_ARGS_PLAN: -var-file=prod.tfvars\n",
			[]string{"Add -var token=VALUE to TF_CLI_ARGS_PLAN in the file, with your own"}},
		"a state in part": {map[string]string{"infra/main.tf": vpc + inBucket}, "  TF_DIRECTORY: infra\n",
			[]string{"leaves bucket and key of its state to the command", "Set TF_CLI_ARGS_INIT under variables in the file to -backend-config=bucket=BUCKET -backend-config=key=KEY, with"}},
		"no file": {map[string]string{"infra/main.tf": vpc + sizeAsked}, "  TF_DIRECTORY: infra\n",
			[]string{"Set TF_CLI_ARGS_PLAN under variables in the file to -var size=VALUE, with", "set AWS_REGION in the file"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			for file, text := range c.files {
				writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
			}
			code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, azureHost, "--agent", noAgent)
			if pipeline := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[azureHost]))); code != 0 || !strings.Contains(pipeline, c.holds) {
				t.Errorf("exit %d, and the pipeline does not hold\n%s:\n%s", code, c.holds, pipeline)
			}
			said := strings.Join(strings.Fields(stdout+stderr), " ")
			for _, want := range c.says {
				if !strings.Contains(said, want) {
					t.Errorf("init does not say %q: %s", want, said)
				}
			}
		})
	}
}

// TestInitGivesTheOnePlanItsState runs init over one directory that leaves its
// state's settings to the command. A repository variable gives them.
func TestInitGivesTheOnePlanItsState(t *testing.T) {
	workflow, said := initPlanWorkflow(t, map[string]string{"infra/main.tf": vpc + inBucket})
	if !strings.Contains(string(workflow), "  TF_DIRECTORY: infra\n  TF_CLI_ARGS_init: ${{ vars.TF_CLI_ARGS_INIT }}\n") {
		t.Errorf("the workflow reads:\n%s", workflow)
	}
	const command = `gh variable set TF_CLI_ARGS_INIT --body "-backend-config=bucket=BUCKET -backend-config=key=KEY"`
	if !strings.Contains(said, "leaves bucket and key of its state to the command") || !strings.Contains(said, command) {
		t.Errorf("init says %s", said)
	}
	// Two states cannot share a key, and init names what each needs.
	workflow, said = initPlanWorkflow(t, map[string]string{"a/main.tf": vpc + inBucket, "b/main.tf": vpc + inBucket})
	if strings.Contains(string(workflow), "TF_CLI_ARGS") || !strings.Contains(said, "they fail until you write it: a and b need bucket and key for the state.") {
		t.Errorf("init says %s", said)
	}
}

// TestInitLeavesOutThePlansThatWouldFail runs init where one directory needs
// what only a person knows, and another nothing.
func TestInitLeavesOutThePlansThatWouldFail(t *testing.T) {
	workflow, said := initPlanWorkflow(t, map[string]string{
		"a/main.tf":    vpc,
		"b/main.tf":    vpc + "provider \"aws\" {\n  profile = \"shop\"\n}\n",
		"c/main.tf":    vpc + "resource \"acme_thing\" \"a\" {\n}\n",
		"d/main.tf":    vpc + inBucket + "resource \"acme_thing\" \"a\" {\n}\n",
		"d/dev.tfvars": "a = 1\n", "d/dev.tfbackend": "bucket = \"b\"\nregion = \"r\"\n", "d/prod.tfbackend": oneState,
		"dns/main.tf":  "resource \"cloudflare_record\" \"a\" {\n}\n",
		"none/main.tf": sizeAsked,
	})
	if !strings.Contains(string(workflow), "  TF_DIRECTORY: a\n") {
		t.Errorf("the workflow reads:\n%s", workflow)
	}
	for _, want := range []string{
		"runs terraform in a. init found 5 plans to make and wrote one. The others: b, c and d (prod and dev).",
		"init left out dns and none: they hold no resource of AWS, Azure or Google Cloud that a plan could show, or are modules for others to call.",
		"The workflow leaves out the plans that would fail as they stand: b needs a profile of the AWS CLI, which the job does not have. c needs the host and the credential of acme. d needs the host and the credential of acme, and key for the state.",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("init does not say %q: %s", want, said)
		}
	}
}

// TestInitOpensWhatElseThePlansReach runs init over providers beside the
// clouds. The job may reach the service, and the plan step has its credential
// from the names the provider reads.
func TestInitOpensWhatElseThePlansReach(t *testing.T) {
	for name, c := range map[string]struct {
		text         string
		holds, never []string
	}{
		"Cloudflare":                       {"resource \"cloudflare_record\" \"a\" {\n}\n", []string{" api.cloudflare.com:443\n", " CLOUDFLARE_API_TOKEN: ${{ secrets.CLOUDFLARE_API_TOKEN }}\n"}, nil},
		"Cloudflare with a token stated":   {"provider \"cloudflare\" {\n  api_token = var.a\n}\nvariable \"a\" {}\n", []string{" api.cloudflare.com:443\n", " TF_VAR_a: ${{ vars.TF_VAR_A }}\n"}, []string{"CLOUDFLARE_API_TOKEN"}},
		"GitHub":                           {"resource \"github_repository\" \"a\" {\n}\n", []string{" GITHUB_TOKEN: ${{ secrets.GH_PROVIDER_TOKEN }}\n", " GITHUB_OWNER: ${{ github.repository_owner }}\n"}, nil},
		"GitHub with an owner":             {"provider \"github\" {\n  owner = \"a\"\n}\n", []string{"GH_PROVIDER_TOKEN"}, []string{"GITHUB_OWNER"}},
		"a cluster of Azure and its vault": {"resource \"azurerm_key_vault_secret\" \"a\" {\n}\nresource \"kubernetes_namespace\" \"a\" {\n}\n", []string{" *.azmk8s.io:443\n", " *.vault.azure.net:443\n", " *.amazonaws.com:443\n"}, nil},
		"a cluster of AWS":                 {"resource \"kubernetes_namespace\" \"a\" {\n}\n", nil, []string{"azmk8s"}},
		"a chart":                          {"resource \"helm_release\" \"a\" {\n  repository = \"https://charts.example.com/a\"\n}\n", []string{" charts.example.com:443\n"}, nil},
	} {
		workflow, _ := initPlanWorkflow(t, map[string]string{"infra/main.tf": vpc + c.text})
		for _, want := range c.holds {
			if !strings.Contains(string(workflow), want) {
				t.Errorf("%s: the workflow lacks %q", name, want)
			}
		}
		for _, never := range c.never {
			if strings.Contains(string(workflow), never) {
				t.Errorf("%s: the workflow holds %q", name, never)
			}
		}
		if findings := recipelint.LintBytes("costroid.yml", workflow).Findings; len(findings) != 0 {
			t.Errorf("%s: %v", name, findings)
		}
	}
}

// TestReleaseRange writes what a configuration and its modules ask as the setup
// step reads it, and nothing where the newest release will do.
func TestReleaseRange(t *testing.T) {
	for asked, want := range map[string]string{
		"":                     "",
		">= 1.5":               "",
		"~> 1.5":               "",
		"~> 1.9.2":             ">=1.9.2 <1.10",
		"~> 0.13":              ">=0.13 <1",
		"~> 1.9.2|>= 1.9.4":    ">=1.9.2 <1.10 >=1.9.4",
		">= 1.3, < 1.8":        ">=1.3 <1.8",
		"1.9.8":                "1.9.8",
		"< 2.0.0":              "<2.0.0",
		"~> 1.9.0, != 1.9.3":   "",
		">= 1.3|a word it has": "",
	} {
		var releases []string
		if asked != "" {
			releases = strings.Split(asked, "|")
		}
		if got := releaseRange(&tffiles.Needs{Releases: releases}); got != want {
			t.Errorf("%q is %q, want %q", asked, got, want)
		}
	}
	if got := releaseRange(nil); got != "" {
		t.Errorf("no needs are %q", got)
	}
}

// TestThePlanStepOfAnEnvironment runs the plan step that init writes in a real
// shell. A value the repository does not hold is no value, a repository with no
// token reads public modules, and a workspace that is not there ends the step
// before Terraform makes one.
func TestThePlanStepOfAnEnvironment(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	root := t.TempDir()
	for file, text := range map[string]string{
		"infra/main.tf":  vpc + wholeS3 + sizeAsked + "variable \"a\" {}\nvariable \"b\" {}\nmodule \"m\" {\n  source = \"github.com/acme/modules//a\"\n}\n",
		"infra/x.tfvars": "size = 1\n", "infra/prod.tfvars": "size = 1\n",
	} {
		writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
	}
	for _, args := range [][]string{{"init", "--quiet"}, {"remote", "add", "origin", "https://github.com/acme/app.git"}} {
		if _, err := gitOutput(root, args...); err != nil {
			t.Fatal(err)
		}
	}
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent); code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	_, script := planStep(t, readFile(t, filepath.Join(root, filepath.FromSlash(initOut[githubHost]))), "Plan")
	const stub = `terraform() {
  case $1 in
    init | workspace)
      [[ -z $TF_WORKSPACE ]] || echo "$1 may make $TF_WORKSPACE"
      [[ $1 == init ]] || printf '* default\n  prod\n' ;;
    plan) echo "planned ${TF_VAR_a-unset} ${TF_VAR_b-unset} $GIT_CONFIG_COUNT" ;;
  esac
}
`
	for _, c := range []struct {
		workspace, token, want string
		passes                 bool
	}{
		{"prod", "", "planned 1 unset 2\n", true},
		{"prod", "t", "planned 1 unset 9\n", true},
		{"", "t", "planned 1 unset 9\n", true},
		{"pro", "", "::error::The state has no workspace pro: write the name of the one that holds it in this workflow\n", false},
	} {
		cmd := exec.Command(bash, "-e", "-o", "pipefail", "-c", stub+script)
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), "TF_VAR_a=1", "TF_VAR_b=", "GIT_CONFIG_COUNT=9", "MODULES_TOKEN="+c.token, "TF_WORKSPACE="+c.workspace)
		out, err := cmd.Output()
		if string(out) != c.want || (err == nil) != c.passes {
			t.Errorf("in the workspace %q with the token %q the step prints %q (%v), want %q", c.workspace, c.token, out, err, c.want)
		}
	}
}
