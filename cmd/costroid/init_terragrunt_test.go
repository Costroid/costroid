package main

import (
	"path/filepath"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/docstest"
	"go.yaml.in/yaml/v3"
)

// terragruntRepository is a repository of two units whose root file generates
// the provider and keeps the state.
func terragruntRepository(root string, more ...string) map[string]string {
	const unit = "include \"root\" {\n  path = find_in_parent_folders(\"root.hcl\")\n}\nterraform {\n  source = \"../../modules/app\"\n}\n"
	files := map[string]string{"root.hcl": root, "live/dev/terragrunt.hcl": unit, "live/prod/terragrunt.hcl": unit, "modules/app/main.tf": ""}
	for i := 0; i+1 < len(more); i += 2 {
		files[more[i]] = more[i+1]
	}
	return files
}

// TestInitPlansWhatChangedWithTerragrunt runs init in repositories of
// Terragrunt. One job plans the units a pull request changes, with the
// credential of the cloud their files name, and the estimate reads them all.
func TestInitPlansWhatChangedWithTerragrunt(t *testing.T) {
	const generated = "generate \"provider\" {\n  path = \"provider.tf\"\n  if_exists = \"overwrite\"\n  contents = <<EOF\nprovider \"%\" {\n}\nEOF\n}\n"
	provider := func(name string) string { return strings.Replace(generated, "%", name, 1) }
	state := func(backend string) string {
		return "remote_state {\n  disable_init = true\n  backend = \"" + backend + "\"\n  config = {\n    key = \"a\"\n  }\n}\n"
	}
	for name, c := range map[string]struct {
		files          map[string]string
		holds, holdsNo []string
	}{
		"AWS":                    {terragruntRepository(provider("aws")), []string{"AWS_ACCESS_KEY_ID", "hashicorp/setup-terraform@", "terraform_wrapper: false", "*.amazonaws.com:443"}, []string{"terraform_version"}},
		"Azure":                  {terragruntRepository(provider("azurerm")), []string{"ARM_CLIENT_ID", "management.azure.com:443"}, []string{"AWS_"}},
		"a provider of a module": {terragruntRepository("", "modules/app/main.tf", "provider \"google\" {\n}\n"), []string{"GOOGLE_CREDENTIALS", "COSTROID_GCP_API_KEY"}, []string{"AWS_"}},
		"the state alone":        {terragruntRepository(state("gcs")), []string{"GOOGLE_CREDENTIALS"}, []string{"AWS_"}},
		"a provider and another's state": {terragruntRepository(provider("azurerm") + state("s3")),
			[]string{"ARM_CLIENT_ID"}, []string{"AWS_"}},
		"OpenTofu by its lock files": {terragruntRepository(provider("aws"), "live/dev/.terraform.lock.hcl", "provider \"registry.opentofu.org/hashicorp/aws\" {\n}\n"),
			[]string{"opentofu/setup-opentofu@", "tofu_wrapper: false"}, []string{"setup-terraform", "terraform_wrapper"}},
		"a release of Terraform": {terragruntRepository(provider("aws"), ".terraform-version", "1.9.8\n"), []string{"terraform_version: \"1.9.8\"", "terraform_wrapper: false"}, nil},
		"a stack":                {map[string]string{"live/terragrunt.stack.hcl": provider("aws")}, []string{"AWS_ACCESS_KEY_ID"}, nil},
		"a workspace for its modules": {terragruntRepository(provider("aws"), "modules/app/main.tf", "module \"a\" {\n  source = \"app.terraform.io/acme/a/aws\"\n}\n"),
			[]string{"TF_TOKEN_app_terraform_io", "AWS_ACCESS_KEY_ID"}, nil},
	} {
		workflow, said := initPlanWorkflow(t, c.files)
		text := string(workflow)
		for _, want := range append(c.holds, "\n          terragrunt run --all ", "infrastructure-plan: "+terragruntPlans+"\n", "fetch-depth: 2\n", terragruntSHA256) {
			if !strings.Contains(text, want) {
				t.Errorf("%s: the workflow holds no %q:\n%s", name, want, text)
			}
		}
		for _, not := range append(c.holdsNo, "TF_DIRECTORY", "plan.tfplan", "working-directory", " init -input") {
			if strings.Contains(text, not) {
				t.Errorf("%s: the workflow holds %q", name, not)
			}
		}
		if err := yaml.Unmarshal(workflow, new(any)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if !strings.Contains(said, "through Terragrunt, so one job plans every unit a pull request changes, and one comment states them all. ") || !strings.Contains(said, "/infrastructure#terragrunt says more.") || strings.Contains(said, "TF_DIRECTORY") {
			t.Errorf("%s: init says %s", name, said)
		}
	}
}

// TestTerragruntSignsInWithTheJobsToken puts the sign-in before the run, in the
// step that holds it.
func TestTerragruntSignsInWithTheJobsToken(t *testing.T) {
	root := doctorRepository(t, terragruntRepository("provider \"aws\" {\n}\n"))
	code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent, "--auth", oidcAuth)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	workflow := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[githubHost])))
	signs, runs := strings.Index(workflow, "assume-role-with-web-identity"), strings.Index(workflow, "terragrunt run --all")
	if signs < 0 || runs < signs || strings.Contains(workflow, "secrets.AWS_") || !strings.Contains(workflow, "id-token: write") {
		t.Errorf("the sign-in is at %d and the run at %d:\n%s", signs, runs, workflow)
	}
}

// TestTheGuideShowsTheTerragruntStepInitWrites holds the guide's command to
// the workflow's.
func TestTheGuideShowsTheTerragruntStepInitWrites(t *testing.T) {
	page := docstest.Page(t, "../..", "docs/infrastructure.md")
	_, command, _ := strings.Cut(terragruntRun, "No unit is applied.\n")
	if !strings.Contains(page, "```sh\n"+command+"\n```\n") {
		t.Errorf("docs/infrastructure.md does not show\n%s", command)
	}
	if !strings.Contains(page, "Terragrunt "+terragruntVersion) {
		t.Errorf("docs/infrastructure.md does not name Terragrunt %s", terragruntVersion)
	}
}
