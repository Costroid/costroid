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

// TestInitPlansTerragruntOnTheOtherSystems runs init for GitLab, Azure
// Pipelines and Jenkins in a repository of Terragrunt. Each file plans the
// units that change, and doctor asks for no directory of Terraform.
func TestInitPlansTerragruntOnTheOtherSystems(t *testing.T) {
	const units = " plans every unit "
	files := terragruntRepository("provider \"aws\" {\n}\n", "live/dev/.terraform.lock.hcl", "provider \"registry.opentofu.org/hashicorp/aws\" {\n}\n")
	for name, c := range map[string]struct {
		args        []string
		file, says  string
		sets, other string
	}{
		"GitLab": {[]string{gitlabHost, "--agent", noAgent}, initOut[gitlabHost],
			"so the job costroid:terragrunt" + units + "a merge request changes, and one note states them all. Set AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY as CI/CD variables",
			"\n  COSTROID_PLAN: terragrunt\n", "TERRAFORM_DISTRIBUTION: opentofu\n"},
		"GitLab with the job's token": {[]string{gitlabHost, "--agent", noAgent, "--auth", oidcAuth}, initOut[gitlabHost],
			"so the job costroid:terragrunt" + units + "a merge request changes, and one note states them all. The job signs in with its ID token, so GitLab stores no key of your cloud. Set AWS_ROLE_ARN as CI/CD variables",
			"\n  COSTROID_PLAN: terragrunt\n", "TERRAFORM_DISTRIBUTION: opentofu\n"},
		"Azure Pipelines": {[]string{azureHost, "--agent", noAgent}, initOut[azureHost],
			"so the pipeline" + units + "a pull request changes, and one comment states them all. ",
			"\n    default: terragrunt\n", "TERRAFORM_DISTRIBUTION: opentofu\n"},
		"Jenkins": {[]string{"--ci", jenkinsCI}, jenkinsOut,
			"so the file" + units + "a pull request changes, and one comment states them all. Name",
			"\n    COSTROID_PLAN = 'terragrunt'\n", "TERRAFORM_DISTRIBUTION = 'opentofu'\n"},
	} {
		t.Run(name, func(t *testing.T) {
			root := doctorRepository(t, files)
			code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, c.args...)
			said := strings.Join(strings.Fields(stderr), " ")
			if code != 0 || !strings.Contains(said, "This repository runs Terraform through Terragrunt, "+c.says) || !strings.Contains(said, "/infrastructure#terragrunt says more.") || strings.Contains(said, "TF_DIRECTORY") {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			written := readFile(t, filepath.Join(root, filepath.FromSlash(c.file)))
			if strings.Count(written, c.sets) != 1 || !strings.Contains(written, c.other) {
				t.Errorf("%s does not set %q and %q", c.file, c.sets, c.other)
			}
			if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Contains(stdout, "TF_DIRECTORY") {
				t.Errorf("doctor says:\n%s", stdout)
			}
		})
	}
}

// TestInitAndTheTemplatePinOneTerragrunt holds the release init writes in a
// workflow to the one the template pins, which scripts/pins watches.
func TestInitAndTheTemplatePinOneTerragrunt(t *testing.T) {
	template := string(shippedRecipe(t, "gitlab-ci.yml"))
	if want := "    TERRAGRUNT_VERSION: " + terragruntVersion + "\n    TERRAGRUNT_SHA256: " + terragruntSHA256 + "\n"; strings.Count(template, want) != 1 {
		t.Errorf("the template does not hold %q once", want)
	}
}
