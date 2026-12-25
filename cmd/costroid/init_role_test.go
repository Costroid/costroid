package main

import (
	"path/filepath"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/recipelint"
)

const (
	onAWS    = "provider \"aws\" {\n  region = \"eu-west-1\"\n}\n" + vpc
	planRole = "arn:aws:iam::111122223333:role/terraform-plan"
	// plansWithRole is a team's own workflow that plans a pull request.
	plansWithRole = `on:
  pull_request:
permissions:
  id-token: write
jobs:
  plan:
    runs-on: ubuntu-latest
    steps:
      - uses: aws-actions/configure-aws-credentials@v5
        with:
          role-to-assume: ` + planRole + `
          aws-region: eu-west-1
      - run: terraform plan
`
)

// TestInitSignsInWithTheRoleAWorkflowPlansWith runs init where a workflow
// plans with an AWS role already. The one it writes signs in with that role,
// and no key is left to make. Where the file does not say which role trusts a
// pull request of this workflow, init keeps the recipe's keys and says what
// it saw.
func TestInitSignsInWithTheRoleAWorkflowPlansWith(t *testing.T) {
	const (
		named = `gh variable set AWS_ROLE_ARN --body "` + planRole + `"`
		noted = ".github/workflows/terraform.yml plans with an AWS role and stores no key. With --auth oidc, init writes such a sign-in here too"
	)
	other := strings.Replace(plansWithRole, "terraform-plan", "network-plan", 1)
	for name, c := range map[string]struct {
		workflow, more, terraform string
		args                      []string
		role, note                bool
	}{
		"a role":                          {workflow: plansWithRole, role: true},
		"the same role in two workflows":  {workflow: plansWithRole, more: plansWithRole, role: true},
		"a role and --auth oidc":          {workflow: plansWithRole, args: []string{"--auth", oidcAuth}, role: true},
		"a role and --auth api-key":       {workflow: plansWithRole, args: []string{"--auth", apiKeyAuth}},
		"two roles":                       {workflow: plansWithRole, more: other, note: true},
		"a role in an expression":         {workflow: strings.Replace(plansWithRole, planRole, "${{ secrets.PLAN_ROLE }}", 1), note: true},
		"a role of an environment":        {workflow: strings.Replace(plansWithRole, "    steps:", "    environment: production\n    steps:", 1), note: true},
		"a role that a shell could read":  {workflow: strings.Replace(plansWithRole, "terraform-plan", "$(id)", 1), note: true},
		"a role that a stored key opens":  {workflow: strings.Replace(plansWithRole, "          aws-region", "          aws-access-key-id: ${{ secrets.KEY }}\n          aws-region", 1)},
		"a workflow that deploys":         {workflow: strings.Replace(plansWithRole, "terraform plan", "terraform apply", 1)},
		"a workflow of the main branch":   {workflow: strings.Replace(plansWithRole, "  pull_request:", "  push:", 1)},
		"a workflow that is not YAML":     {workflow: "on: [pull_request\n"},
		"no workflow":                     {},
		"a role where AWS is one of two":  {workflow: plansWithRole, terraform: onAWS + "provider \"google\" {\n}\n"},
		"a role where the cloud is Azure": {workflow: plansWithRole, terraform: "provider \"azurerm\" {\n}\nresource \"azurerm_resource_group\" \"a\" {\n}\n"},
	} {
		root := t.TempDir()
		if c.terraform == "" {
			c.terraform = onAWS
		}
		writeFile(t, filepath.Join(root, "infra", "main.tf"), c.terraform)
		if c.workflow != "" {
			writeFile(t, filepath.Join(root, workflowDir, "terraform.yml"), c.workflow)
		}
		if c.more != "" {
			writeFile(t, filepath.Join(root, workflowDir, "terraform-network.yml"), c.more)
		}
		code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{githubHost, "--agent", noAgent}, c.args...)...)
		if code != 0 {
			t.Fatalf("%s: init exited %d: %s", name, code, stderr)
		}
		workflow := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[githubHost])))
		said := strings.ReplaceAll(strings.Join(strings.Fields(stderr), " "), "terraform-network.yml", "terraform.yml")
		if strings.Contains(said, named) != c.role || strings.Contains(said, "terraform.yml plans with an AWS role and stores no key, so this workflow signs in with the same role.") != c.role {
			t.Errorf("%s: init uses the role: %t, want %t: %s", name, !c.role, c.role, said)
		}
		if strings.Contains(workflow, "vars.AWS_ROLE_ARN") != c.role || c.role && strings.Contains(said, "gh secret set") {
			t.Errorf("%s: the workflow signs in with a role: %t, want %t: %s", name, !c.role, c.role, said)
		}
		if strings.Contains(said, noted) != c.note {
			t.Errorf("%s: init notes the workflow: %t, want %t: %s", name, !c.note, c.note, said)
		}
		if findings := recipelint.LintBytes("costroid.yml", []byte(workflow)).Findings; len(findings) != 0 {
			t.Errorf("%s: %v", name, findings)
		}
	}
}

// TestInitAsksForNoValueThatTerraformFinds runs init over the files Terraform
// reads by itself. A value in one is asked for only where Git ignores the
// file, since the job then does not have it.
func TestInitAsksForNoValueThatTerraformFinds(t *testing.T) {
	const both = sizeAsked + "variable \"name\" {}\n"
	for name, c := range map[string]struct {
		ignored string
		files   map[string]string
		asked   []string
		says    string
	}{
		"in terraform.tfvars": {"", map[string]string{"terraform.tfvars": "size = 1\nname = \"a\"\n"}, nil, ""},
		"in JSON":             {"", map[string]string{"terraform.tfvars.json": `{"size": 1}`, "b.auto.tfvars.json": `{"name": "a"}`}, nil, ""},
		"in one of them":      {"", map[string]string{"a.auto.tfvars": "size = 1\n"}, []string{"NAME"}, "The plan asks for a value that no file gives"},
		"in one Git ignores": {"*.tfvars\n", map[string]string{"terraform.tfvars": "size = 1\nname = \"a\"\n"}, []string{"NAME", "SIZE"},
			"The plan asks for 2 values that no file in Git gives, so the commands below set them. A list or a map is written as Terraform writes it. The value of an image or a release changes no price, so any will do. Git ignores infra/terraform.tfvars, so the job does not have the values it gives on this machine."},
		"of environments Git ignores": {"*.tfvars\n", map[string]string{"prod.tfvars": "size = 1\nname = \"a\"\n", "dev.tfvars": "size = 1\nname = \"a\"\n"}, []string{"NAME", "SIZE"},
			"Git ignores infra/dev.tfvars and infra/prod.tfvars, so the job does not have the values they give on this machine."},
	} {
		root := gitRepository(t)
		writeFile(t, filepath.Join(root, "infra", "main.tf"), onAWS+both)
		writeFile(t, filepath.Join(root, ".gitignore"), c.ignored)
		for file, text := range c.files {
			writeFile(t, filepath.Join(root, "infra", file), text)
		}
		code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent)
		if code != 0 {
			t.Fatalf("%s: init exited %d: %s", name, code, stderr)
		}
		workflow := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[githubHost])))
		if strings.Count(workflow, ": ${{ vars.TF_VAR_") != len(c.asked) || strings.Contains(workflow, "-var-file") {
			t.Errorf("%s: the workflow does not ask for %v:\n%s", name, c.asked, workflow)
		}
		for _, variable := range c.asked {
			if !strings.Contains(stderr, "gh variable set TF_VAR_"+variable+"\n") {
				t.Errorf("%s: init does not ask for %s:\n%s", name, variable, stderr)
			}
		}
		said := strings.Join(strings.Fields(stderr), " ")
		if !strings.Contains(said, c.says) || c.says == "" && strings.Contains(said, "The plan asks for") {
			t.Errorf("%s: init says %s\nwant %s", name, said, c.says)
		}
	}
}
