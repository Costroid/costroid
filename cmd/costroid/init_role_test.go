package main

import (
	"cmp"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	// appliesWithRole is the job after it, which applies the plan it saved.
	appliesWithRole = `  apply:
    if: github.ref == 'refs/heads/main'
    needs: plan
    runs-on: ubuntu-latest
    steps:
      - uses: aws-actions/configure-aws-credentials@v5
        with:
          role-to-assume: arn:aws:iam::111122223333:role/terraform-apply
          aws-region: eu-west-1
      - run: terraform apply plan.bin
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
		// from is what the workflow reads the role from where no command sets it.
		from string
	}{
		"a role":                                           {workflow: plansWithRole, role: true},
		"the same role in two workflows":                   {workflow: plansWithRole, more: plansWithRole, role: true},
		"a role and --auth oidc":                           {workflow: plansWithRole, args: []string{"--auth", oidcAuth}, role: true},
		"a role and --auth api-key":                        {workflow: plansWithRole, args: []string{"--auth", apiKeyAuth}},
		"two roles":                                        {workflow: plansWithRole, more: other, note: true},
		"a role in a secret":                               {workflow: strings.Replace(plansWithRole, planRole, "${{ secrets.PLAN_ROLE }}", 1), role: true, from: "${{ secrets.PLAN_ROLE }}"},
		"a role in the recipe's variable":                  {workflow: strings.Replace(plansWithRole, planRole, "${{ vars.AWS_ROLE_ARN }}", 1), role: true, from: "${{ vars.AWS_ROLE_ARN }}"},
		"a role in an expression":                          {workflow: strings.Replace(plansWithRole, planRole, "${{ matrix.role }}", 1), note: true},
		"a role of an environment":                         {workflow: strings.Replace(plansWithRole, "    steps:", "    environment: production\n    steps:", 1), note: true},
		"a role that a shell could read":                   {workflow: strings.Replace(plansWithRole, "terraform-plan", "$(id)", 1), note: true},
		"a role that a stored key opens":                   {workflow: strings.Replace(plansWithRole, "          aws-region", "          aws-access-key-id: ${{ secrets.KEY }}\n          aws-region", 1)},
		"a workflow that deploys":                          {workflow: strings.Replace(plansWithRole, "terraform plan", "terraform apply", 1)},
		"a role beside the one that applies":               {workflow: plansWithRole + appliesWithRole, role: true},
		"a role beside one that applies in an environment": {workflow: plansWithRole + strings.Replace(appliesWithRole, "    steps:", "    environment: production\n    steps:", 1), role: true},
		"a role that plans and applies":                    {workflow: plansWithRole + "      - run: terraform apply -auto-approve\n        if: github.ref == 'refs/heads/main'\n", role: true},
		"a key that plans and a role that applies":         {workflow: strings.Replace(plansWithRole, "role-to-assume: "+planRole, "aws-access-key-id: ${{ secrets.KEY }}", 1) + appliesWithRole},
		"a workflow of the main branch":                    {workflow: strings.Replace(plansWithRole, "  pull_request:", "  push:", 1)},
		"a workflow that is not YAML":                      {workflow: "on: [pull_request\n"},
		"no workflow":                                      {},
		"a role where AWS is one of two":                   {workflow: plansWithRole, terraform: onAWS + "provider \"google\" {\n}\n"},
		"a role where the cloud is Azure":                  {workflow: plansWithRole, terraform: "provider \"azurerm\" {\n}\nresource \"azurerm_resource_group\" \"a\" {\n}\n"},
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
		if strings.Contains(said, named) != (c.role && c.from == "") || strings.Contains(said, "terraform.yml plans with an AWS role and stores no key, so this workflow signs in with the same role.") != c.role {
			t.Errorf("%s: init uses the role: %t, want %t: %s", name, !c.role, c.role, said)
		}
		if from := cmp.Or(c.from, "${{ vars.AWS_ROLE_ARN }}"); strings.Contains(workflow, "AWS_ROLE_ARN: "+from+"\n") != c.role || strings.Contains(said, "gh variable set AWS_ROLE_ARN") && c.from != "" || c.role && strings.Contains(said, "gh secret set") {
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

// TestInitSignsInWithTheIdentityOfEachCloud runs init where a workflow plans
// with an identity of Azure or Google Cloud. What the team's workflow reads
// from the repository is read by the new one too, and a literal is set by a
// command. A value that a shell could read is written nowhere.
func TestInitSignsInWithTheIdentityOfEachCloud(t *testing.T) {
	const (
		azure    = "provider \"azurerm\" {\n  features {}\n}\nresource \"azurerm_managed_disk\" \"a\" {\n}\n"
		google   = "provider \"google\" {\n}\nresource \"google_compute_disk\" \"a\" {\n}\n"
		id       = "11111111-2222-3333-4444-555555555555"
		provider = "projects/123456/locations/global/workloadIdentityPools/github/providers/costroid"
		account  = "plan@example.iam.gserviceaccount.com"
	)
	workflow := func(uses string, inputs ...string) string {
		return "on: [pull_request]\njobs:\n  plan:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: " + uses + "\n        with:\n          " + strings.Join(inputs, "\n          ") + "\n      - run: terraform plan\n"
	}
	// provided is a workflow whose Terraform signs in to Azure by itself, by what
	// the env of the workflow, of the job and of the step hold.
	provided := func(all []string, job, step string) string {
		return "on: [pull_request]\nenv:\n  " + strings.Join(all, "\n  ") + "\njobs:\n  plan:\n    runs-on: ubuntu-latest\n    env:\n      A: b\n      " + job +
			"\n    steps:\n      - run: terraform plan\n        env:\n          C: d\n          " + step + "\n"
	}
	ids := func(client, tenant, subscription string) []string {
		return []string{`ARM_USE_OIDC: "true"`, "ARM_CLIENT_ID: " + client, "ARM_TENANT_ID: " + tenant, "ARM_SUBSCRIPTION_ID: " + subscription}
	}
	// block is a Terraform whose provider's block states the sign-in.
	block := func(states ...string) string {
		return "provider \"azurerm\" {\n  features {}\n  " + strings.Join(states, "\n  ") + "\n}\nresource \"azurerm_managed_disk\" \"a\" {\n}\n"
	}
	const declared = "variable \"use_oidc\" {\n  default = false\n}\nvariable \"secret\" {\n  default = null\n}\n" +
		"variable \"client\" {\n  default = null\n}\nvariable \"tenant\" {\n  default = null\n}\nvariable \"subscription\" {\n  default = null\n}\n"
	none := []string{"E: f"}
	stored := []string{"ARM_CLIENT_ID", "ARM_CLIENT_SECRET", "ARM_SUBSCRIPTION_ID", "ARM_TENANT_ID"}
	for name, c := range map[string]struct {
		terraform, workflow string
		// writes is in the workflow, commands are all that set something of the
		// identity, and says is what init says.
		writes, commands []string
		says             string
	}{
		"Azure, from secrets": {azure, workflow("azure/login@v2", "client-id: ${{ secrets.AZURE_CLIENT_ID }}", "tenant-id: ${{ secrets.AZURE_TENANT_ID }}", "subscription-id: ${{ vars.SUBSCRIPTION }}"),
			[]string{"ARM_CLIENT_ID: ${{ secrets.AZURE_CLIENT_ID }}\n", "ARM_TENANT_ID: ${{ secrets.AZURE_TENANT_ID }}\n", "ARM_SUBSCRIPTION_ID: ${{ vars.SUBSCRIPTION }}\n", "ARM_USE_OIDC: \"true\"\n"}, nil,
			"plans with an Azure identity and stores no key, so this workflow signs in with the same identity. It reads the identity from where that workflow does, so there is no identity to set. The identity's federated credential must accept this workflow too."},
		"Azure, as literals": {azure, workflow("Azure/login@v2", "client-id: "+id, "tenant-id: "+id, "subscription-id: ${{ secrets.SUBSCRIPTION }}"),
			[]string{"ARM_CLIENT_ID: ${{ vars.ARM_CLIENT_ID }}\n", "ARM_SUBSCRIPTION_ID: ${{ secrets.SUBSCRIPTION }}\n"},
			[]string{`ARM_CLIENT_ID --body "` + id + `"`, `ARM_TENANT_ID --body "` + id + `"`}, "The commands below name it."},
		"Azure, a stored key": {azure, workflow("azure/login@v2", "creds: ${{ secrets.AZURE_CREDENTIALS }}"), []string{"secrets.ARM_CLIENT_SECRET"}, []string{"ARM_CLIENT_ID", "ARM_CLIENT_SECRET", "ARM_SUBSCRIPTION_ID", "ARM_TENANT_ID"}, ""},
		"Azure, no subscription": {azure, workflow("azure/login@v2", "client-id: "+id, "tenant-id: "+id, "allow-no-subscriptions: true"), []string{"secrets.ARM_CLIENT_SECRET"}, []string{"ARM_CLIENT_ID", "ARM_CLIENT_SECRET", "ARM_SUBSCRIPTION_ID", "ARM_TENANT_ID"},
			"plans with an Azure identity and stores no key. With --auth oidc, init writes such a sign-in here too, and ARM_CLIENT_ID, ARM_SUBSCRIPTION_ID and ARM_TENANT_ID then name the identity."},
		"Azure, by the provider": {azure, provided(ids(id, "${{ secrets.TENANT }}", "${{ vars.SUBSCRIPTION }}"), "", ""),
			[]string{"ARM_CLIENT_ID: ${{ vars.ARM_CLIENT_ID }}\n", "ARM_TENANT_ID: ${{ secrets.TENANT }}\n", "ARM_SUBSCRIPTION_ID: ${{ vars.SUBSCRIPTION }}\n", "ARM_USE_OIDC: \"true\"\n"},
			[]string{`ARM_CLIENT_ID --body "` + id + `"`}, "plans with an Azure identity and stores no key, so this workflow signs in with the same identity. The command below names it."},
		"Azure, by the provider in each place": {azure, provided([]string{"ARM_USE_OIDC: true", "ARM_CLIENT_ID: " + id}, "ARM_TENANT_ID: "+id, "ARM_SUBSCRIPTION_ID: ${{ vars.SUBSCRIPTION }}"),
			[]string{"ARM_SUBSCRIPTION_ID: ${{ vars.SUBSCRIPTION }}\n", "ARM_USE_OIDC: \"true\"\n"},
			[]string{`ARM_CLIENT_ID --body "` + id + `"`, `ARM_TENANT_ID --body "` + id + `"`}, "The commands below name it."},
		"Azure, by the provider and one that applies": {azure, provided(ids("${{ vars.PLANS }}", "${{ vars.TENANT }}", "${{ vars.SUBSCRIPTION }}"), "", "") +
			"      - run: terraform apply plan.bin\n        env:\n          ARM_CLIENT_ID: ${{ vars.APPLIES }}\n",
			[]string{"ARM_CLIENT_ID: ${{ vars.PLANS }}\n"}, nil, "so there is no identity to set."},
		"Azure, by the provider beside the action": {azure, strings.Replace(provided(ids("${{ vars.PLANS }}", "${{ vars.TENANT }}", "${{ vars.SUBSCRIPTION }}"), "", ""), "    steps:\n",
			"    steps:\n      - uses: azure/login@v2\n        with:\n          client-id: ${{ vars.OTHER }}\n          tenant-id: ${{ vars.TENANT }}\n          subscription-id: ${{ vars.SUBSCRIPTION }}\n", 1),
			[]string{"ARM_CLIENT_ID: ${{ vars.PLANS }}\n"}, nil, "so there is no identity to set."},
		"Azure, by the provider in an environment": {azure, strings.Replace(provided(ids(id, id, id), "", ""), "    steps:\n", "    environment: production\n    steps:\n", 1),
			[]string{"secrets.ARM_CLIENT_SECRET"}, stored, "With --auth oidc, init writes such a sign-in here too"},
		"Azure, by the provider with no subscription": {azure, provided(ids(id, id, `""`), "", ""), []string{"secrets.ARM_CLIENT_SECRET"}, stored, "With --auth oidc, init writes such a sign-in here too"},
		"Azure, by the provider with a stored key":    {azure, provided(ids(id, id, id), "ARM_CLIENT_SECRET: ${{ secrets.ARM_CLIENT_SECRET }}", ""), []string{"secrets.ARM_CLIENT_SECRET"}, stored, ""},
		"Azure, a provider that is told not to":       {azure, provided(ids(id, id, id), "ARM_USE_OIDC: false", ""), []string{"secrets.ARM_CLIENT_SECRET"}, stored, ""},
		"Azure, by the provider's block": {block(`use_oidc = true`, `client_id = "`+id+`"`, `tenant_id = "`+id+`"`, `subscription_id = "`+id+`"`), provided(none, "", ""),
			[]string{"ARM_CLIENT_ID: ${{ vars.ARM_CLIENT_ID }}\n", "ARM_USE_OIDC: \"true\"\n"},
			[]string{`ARM_CLIENT_ID --body "` + id + `"`, `ARM_SUBSCRIPTION_ID --body "` + id + `"`, `ARM_TENANT_ID --body "` + id + `"`}, "plans with an Azure identity and stores no key, so this workflow signs in with the same identity. The commands below name it."},
		"Azure, by the block and the env": {block(`use_oidc = true`, `subscription_id = "`+id+`"`), provided([]string{"ARM_USE_OIDC: false", "ARM_CLIENT_ID: ${{ vars.PLANS }}"}, "ARM_TENANT_ID: ${{ vars.TENANT }}", ""),
			[]string{"ARM_CLIENT_ID: ${{ vars.PLANS }}\n", "ARM_TENANT_ID: ${{ vars.TENANT }}\n"}, []string{`ARM_SUBSCRIPTION_ID --body "` + id + `"`}, "The command below names it."},
		"Azure, by the block's variables": {block(`use_oidc = var.use_oidc`, `client_id = var.client`, `tenant_id = var.tenant`, `subscription_id = var.subscription`, `client_secret = var.secret`) + declared,
			provided([]string{"TF_VAR_use_oidc: true", "TF_VAR_client: ${{ secrets.CLIENT }}", "TF_VAR_tenant: ${{ secrets.TENANT }}", "TF_VAR_subscription: ${{ vars.SUBSCRIPTION }}"}, "", ""),
			[]string{"ARM_CLIENT_ID: ${{ secrets.CLIENT }}\n", "ARM_TENANT_ID: ${{ secrets.TENANT }}\n", "ARM_SUBSCRIPTION_ID: ${{ vars.SUBSCRIPTION }}\n"}, nil, "so there is no identity to set."},
		"Azure, by variables of a file":        {block(`use_oidc = true`, `client_id = var.client`, `tenant_id = var.tenant`, `subscription_id = var.subscription`) + declared, provided(none, "", ""), []string{"secrets.ARM_CLIENT_SECRET"}, stored, "With --auth oidc, init writes such a sign-in here too"},
		"Azure, a block with a stored key":     {block(`use_oidc = true`, `client_secret = var.secret`) + declared, provided(append(ids(id, id, id), "TF_VAR_secret: ${{ secrets.KEY }}"), "", ""), []string{"secrets.ARM_CLIENT_SECRET"}, stored, ""},
		"Azure, a block that says not to":      {block(`use_oidc = false`), provided(ids(id, id, id), "", ""), []string{"secrets.ARM_CLIENT_SECRET"}, stored, ""},
		"Azure, a block that names no client":  {block(`use_oidc = true`, `tenant_id = "`+id+`"`, `subscription_id = "`+id+`"`), provided(none, "", ""), []string{"secrets.ARM_CLIENT_SECRET"}, stored, ""},
		"Azure, no client beside the action":   {block(`use_oidc = true`, `subscription_id = "`+id+`"`), workflow("azure/login@v2", "client-id: ${{ vars.CLIENT }}", "tenant-id: ${{ vars.TENANT }}", "subscription-id: ${{ vars.SUBSCRIPTION }}"), []string{"ARM_CLIENT_ID: ${{ vars.CLIENT }}\n"}, nil, "so there is no identity to set."},
		"Azure, a block that a shell can read": {block(`use_oidc = true`, `client_id = "$(id)"`, `tenant_id = "$${{ secrets.TENANT }}"`, `subscription_id = "`+id+`"`), provided(none, "", ""), []string{"secrets.ARM_CLIENT_SECRET"}, stored, "With --auth oidc, init writes such a sign-in here too"},
		"Google Cloud, by itself": {google, workflow("google-github-actions/auth@v3", "workload_identity_provider: "+provider),
			[]string{"GOOGLE_WORKLOAD_IDENTITY_PROVIDER: ${{ vars.GOOGLE_WORKLOAD_IDENTITY_PROVIDER }}\n"}, []string{`GOOGLE_WORKLOAD_IDENTITY_PROVIDER --body "` + provider + `"`}, "The workload identity provider's condition must accept this workflow too."},
		"Google Cloud, as an account": {google, workflow("google-github-actions/auth@v3", "workload_identity_provider: ${{ vars.WIF }}", "service_account: "+account),
			[]string{"GOOGLE_WORKLOAD_IDENTITY_PROVIDER: ${{ vars.WIF }}\n", googleAccount + ": ${{ vars." + googleAccount + " }}\n", `serviceAccounts/\(env.` + googleAccount + `):generateAccessToken",` + "\n"}, []string{googleAccount + ` --body "` + account + `"`}, "The command below names it."},
		"Google Cloud, a shell's words": {google, workflow("google-github-actions/auth@v3", "workload_identity_provider: projects/$(id)"), nil, []string{"GOOGLE_CREDENTIALS"},
			"plans with a Google Cloud identity and stores no key. With --auth oidc, init writes such a sign-in here too, and GOOGLE_WORKLOAD_IDENTITY_PROVIDER then names the identity."},
	} {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "infra", "main.tf"), c.terraform)
		writeFile(t, filepath.Join(root, workflowDir, "terraform.yml"), c.workflow)
		code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent)
		if code != 0 {
			t.Fatalf("%s: init exited %d: %s", name, code, stderr)
		}
		written := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[githubHost])))
		for _, line := range c.writes {
			if !strings.Contains(written, line) {
				t.Errorf("%s: the workflow does not hold %q:\n%s", name, line, written)
			}
		}
		var commands []string
		for line := range strings.Lines(stderr) {
			if command, found := strings.CutPrefix(line, "  gh "); found && strings.Contains(command, " set ") && !strings.Contains(command, "COSTROID_") {
				_, set, _ := strings.Cut(strings.TrimSpace(command), " set ")
				commands = append(commands, set)
			}
		}
		slices.Sort(commands)
		if !slices.Equal(commands, c.commands) {
			t.Errorf("%s: init asks for %q, want %q", name, commands, c.commands)
		}
		if said := strings.Join(strings.Fields(stderr), " "); !strings.Contains(said, c.says) || strings.Contains(said, "$(id)") {
			t.Errorf("%s: init says %s\nwant %s", name, said, c.says)
		}
		if findings := recipelint.LintBytes("costroid.yml", []byte(written)).Findings; len(findings) != 0 {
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

// TestThePlanActsAsTheTeamsServiceAccount runs the plan's step that
// signs in to Google Cloud as a service account, against a stand-in for
// terraform: the file Google's library reads names the account.
func TestThePlanActsAsTheTeamsServiceAccount(t *testing.T) {
	workflow, _ := oidcWorkflow(t, githubHost, "infra/main.tf", "provider \"google\" {\n}\n")
	held := heldIdentity{cloud: "google", values: map[string]string{googleAccount: "plan@example.iam.gserviceaccount.com"}}
	_, script := planStep(t, string(held.into([]byte(workflow))), "Plan")
	bin, temp := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "terraform"), []byte("#!/bin/sh\ncp \"$GOOGLE_APPLICATION_CREDENTIALS\" \"$RUNNER_TEMP/read.json\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("bash", "-e", "-c", script)
	command.Dir = t.TempDir()
	command.Env = []string{
		"PATH=" + bin + ":" + os.Getenv("PATH"), "RUNNER_TEMP=" + temp, "GOOGLE_APPLICATION_CREDENTIALS=" + filepath.Join(temp, "google.json"),
		"GOOGLE_WORKLOAD_IDENTITY_PROVIDER=projects/1/locations/global/workloadIdentityPools/costroid/providers/github", googleAccount + "=plan@example.iam.gserviceaccount.com",
		"ACTIONS_ID_TOKEN_REQUEST_URL=https://token.example/id?v=2", "ACTIONS_ID_TOKEN_REQUEST_TOKEN=may-ask",
	}
	if printed, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, printed)
	}
	googleReads(t, filepath.Join(temp, "read.json"))
	const url = `"service_account_impersonation_url": "https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/plan@example.iam.gserviceaccount.com:generateAccessToken"`
	if read := readFile(t, filepath.Join(temp, "read.json")); !strings.Contains(read, url) {
		t.Errorf("the file names no account to act as:\n%s", read)
	}
}

// TestStatedByAllKeepsWhatEveryBlockStates joins the blocks of two directories.
func TestStatedByAllKeepsWhatEveryBlockStates(t *testing.T) {
	one := map[string]string{"use_oidc": "true", "tenant_id": "a", "client_id": "b"}
	other := map[string]string{"use_oidc": "true", "tenant_id": "c", "subscription_id": "d"}
	want := map[string]string{"use_oidc": "true", "tenant_id": "${}", "client_id": "${}", "subscription_id": "${}"}
	if got := statedByAll(statedByAll(nil, one), other); !maps.Equal(got, want) {
		t.Errorf("both state %v, want %v", got, want)
	}
	if got := statedByAll(one, nil); !maps.Equal(got, one) {
		t.Errorf("a directory with no block leaves %v, want %v", got, one)
	}
}
