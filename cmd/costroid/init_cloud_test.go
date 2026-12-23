package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/recipelint"
)

// TestInitWritesTheSignInOfTheCloudItFinds runs init over the Terraform of each
// cloud. The workflow reads that cloud's credential in the plan step and reaches
// its hosts, and init lists its secrets. Terraform of two clouds has both, and
// Terraform of none the shipped one.
func TestInitWritesTheSignInOfTheCloudItFinds(t *testing.T) {
	const aws, azure, google = "*.amazonaws.com:443", "management.azure.com:443", "*.googleapis.com:443"
	shipped := []string{"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"}
	arm := []string{"ARM_CLIENT_ID", "ARM_CLIENT_SECRET", "ARM_SUBSCRIPTION_ID", "ARM_TENANT_ID"}
	for name, c := range map[string]struct {
		files   map[string]string
		secrets []string
		hosts   []string
		state   bool
	}{
		"AWS":                       {map[string]string{"infra/main.tf": "provider \"aws\" {\n}\n"}, shipped, []string{aws}, false},
		"Azure":                     {map[string]string{"infra/main.tf": "provider \"azurerm\" {\n  features {}\n}\n"}, arm, []string{azure}, false},
		"Azure, with its state":     {map[string]string{"infra/main.tf": "terraform {\n  backend \"azurerm\" {}\n}\n", "infra/vm.tf": "resource \"azurerm_resource_group\" \"a\" {\n}\n"}, arm, []string{azure}, true},
		"Azure's API alone":         {map[string]string{"main.tf": "resource \"azapi_resource\" \"a\" {\n}\n"}, arm, []string{azure}, false},
		"Azure in two directories":  {map[string]string{"dev/main.tf": "provider \"azurerm\" {\n}\n", "prod/main.tf": "provider \"azurerm\" {\n}\n"}, arm, []string{azure}, false},
		"Google Cloud":              {map[string]string{"main.tf": "data \"google_project\" \"a\" {\n}\n"}, []string{"GOOGLE_CREDENTIALS", "COSTROID_GCP_API_KEY"}, []string{google}, false},
		"Google Cloud's beta":       {map[string]string{"main.tf": "provider \"google-beta\" {\n}\n"}, []string{"GOOGLE_CREDENTIALS", "COSTROID_GCP_API_KEY"}, []string{google}, false},
		"two clouds":                {map[string]string{"main.tf": "provider \"azurerm\" {\n}\nprovider \"aws\" {\n}\n"}, append(slices.Clone(shipped), arm...), []string{aws, azure}, false},
		"Azure in a comment":        {map[string]string{"main.tf": "# provider \"azurerm\" {\n"}, shipped, []string{aws}, false},
		"Azure in an example alone": {map[string]string{"main.tf": "", "examples/a/main.tf": "provider \"azurerm\" {\n}\n"}, shipped, []string{aws}, false},
		"no Terraform":              {nil, shipped, []string{aws}, false},
	} {
		workflow, said := initPlanWorkflow(t, c.files)
		if got := secretNames(workflow); strings.Join(got, " ") != strings.Join(c.secrets, " ") {
			t.Errorf("%s: the workflow reads %v, want %v", name, got, c.secrets)
		}
		for _, secret := range c.secrets {
			if !strings.Contains(said, "gh secret set "+secret+" ") {
				t.Errorf("%s: init does not list %s: %s", name, secret, said)
			}
		}
		for _, host := range []string{aws, azure, google} {
			if held := strings.Contains(string(workflow), " "+host+"\n"); held != slices.Contains(c.hosts, host) {
				t.Errorf("%s: the workflow allows %s: %t", name, host, held)
			}
		}
		if held := strings.Contains(string(workflow), " *.blob.core.windows.net:443\n"); held != c.state {
			t.Errorf("%s: the workflow allows the state's storage: %t, want %t", name, held, c.state)
		}
		if findings := recipelint.LintBytes("costroid.yml", workflow).Findings; len(findings) != 0 {
			t.Errorf("%s: %v", name, findings)
		}
	}
}

// TestInitKeepsAzuresProviderFromRegistering runs init over Terraform of Azure.
// Version 4 of the provider registers services before a plan, which an identity
// that can only read may not, and refuses the variable beside its older setting.
func TestInitKeepsAzuresProviderFromRegistering(t *testing.T) {
	for provider, want := range map[string]bool{
		"provider \"azurerm\" {\n  features {}\n}\n":                                             true,
		"provider \"azurerm\" {\n  # skip_provider_registration = true\n}\n":                     true,
		"provider \"azurerm\" {\n  skip_provider_registration = true\n}\n":                       false,
		"provider \"azurerm\" {\n  resource_provider_registrations = \"core\"\n}\n":              false,
		"provider \"aws\" {\n}\n":                                                                false,
		"provider \"azurerm\" {\n}\nvariable \"note_on_resource_provider_registrations\" {\n}\n": true,
	} {
		workflow, _ := initPlanWorkflow(t, map[string]string{"main.tf": provider})
		_, plan, _ := strings.Cut(string(workflow), "      - name: Plan\n")
		plan, _, _ = strings.Cut(plan, "        run: |\n")
		if held := strings.Contains(plan, "\n          ARM_RESOURCE_PROVIDER_REGISTRATIONS: none\n"); held != want {
			t.Errorf("with %q the plan step sets the registrations: %t, want %t:\n%s", provider, held, want, plan)
		}
	}
}

// TestInitNamesTheCloudsVariablesOnGitLab runs init for GitLab over the
// Terraform of each cloud. It names that cloud's variables and no other's.
func TestInitNamesTheCloudsVariablesOnGitLab(t *testing.T) {
	names := map[string][]string{
		"aws":     {"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"},
		"azurerm": {"ARM_CLIENT_ID", "ARM_CLIENT_SECRET", "ARM_TENANT_ID", "ARM_SUBSCRIPTION_ID"},
		"google":  {"GOOGLE_CREDENTIALS", "COSTROID_GCP_API_KEY"},
	}
	for cloud := range names {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "infra", "main.tf"), "provider \""+cloud+"\" {\n}\n")
		code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, "gitlab", "--agent", noAgent)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", cloud, code, stderr)
		}
		said := strings.Join(strings.Fields(stdout+stderr), " ")
		if !strings.Contains(said, "in infra/, the one directory of Terraform init found.") {
			t.Errorf("%s: init does not name the directory: %s", cloud, said)
		}
		for of, variables := range names {
			for _, name := range variables {
				if held := strings.Contains(said, name); held != (of == cloud) {
					t.Errorf("%s: init names %s: %t", cloud, name, held)
				}
			}
		}
	}
}

// TestInitKeepsTheTerraformTheRepositoryAsksFor runs init where the newest
// Terraform may not be one the configuration takes. A constraint the newest
// meets, or one init does not read, leaves the step as it is shipped.
func TestInitKeepsTheTerraformTheRepositoryAsksFor(t *testing.T) {
	asks := func(constraint string) string {
		return "terraform {\n  required_version = \"" + constraint + "\"\n}\n"
	}
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"a patch of one minor":        {map[string]string{"infra/main.tf": asks("~> 1.9.0")}, "~1.9.0"},
		"one release":                 {map[string]string{"infra/main.tf": asks("1.9.8")}, "1.9.8"},
		"one release with its sign":   {map[string]string{"infra/main.tf": asks("= 1.9.8")}, "1.9.8"},
		"a floor":                     {map[string]string{"infra/main.tf": asks(">= 1.5.0")}, ""},
		"any minor of 1":              {map[string]string{"infra/main.tf": asks("~> 1.5")}, ""},
		"two constraints":             {map[string]string{"infra/main.tf": asks("~> 1.9.0, != 1.9.3")}, ""},
		"a file beside it":            {map[string]string{"infra/main.tf": asks("~> 1.9.0"), "infra/.terraform-version": "1.9.8\n"}, "1.9.8"},
		"a file at the root":          {map[string]string{"infra/main.tf": "", ".terraform-version": "1.9.8"}, "1.9.8"},
		"a file that names no number": {map[string]string{"infra/main.tf": "", ".terraform-version": "latest\n"}, ""},
		"two directories":             {map[string]string{"dev/main.tf": asks("1.9.8"), "prod/main.tf": asks("1.9.8")}, "1.9.8"},
		"nothing":                     {map[string]string{"infra/main.tf": ""}, ""},
	} {
		workflow, _ := initPlanWorkflow(t, c.files)
		_, after, _ := strings.Cut(string(workflow), "hashicorp/setup-terraform@")
		_, after, _ = strings.Cut(after, "\n")
		step, _, _ := strings.Cut(after, "      - name: Plan\n")
		want := ""
		if c.want != "" {
			want = "        with:\n          terraform_version: \"" + c.want + "\"\n"
		}
		if got, _, _ := strings.Cut(step, "      # The plan reads"); got != want {
			t.Errorf("%s: the step holds %q, want %q", name, got, want)
		}
	}
}

// TestInitSaysWhyItNamesNoDirectory runs init where the files leave more than
// one directory to plan, or none.
func TestInitSaysWhyItNamesNoDirectory(t *testing.T) {
	for _, c := range []struct{ files, says string }{
		{"", "init found no directory of Terraform to plan: it leaves out modules, examples and tests. The plan step"},
		{"modules/network/main.tf", "init found no directory of Terraform to plan: "},
		{"-dev/main.tf -prod/main.tf", `init found Terraform in 2 directories, "-dev" and "-prod", and the file it wrote plans one. The plan step`},
		{"-a/a.tf -b/a.tf -c/a.tf -d/a.tf -e/a.tf -f/a.tf", `init found Terraform in 6 directories, "-a", "-b", "-c", "-d" and 2 more, and `},
		{"-prod/main.tf", `init found Terraform in "-prod" alone, a name it does not write for you. `},
	} {
		files := map[string]string{}
		for _, file := range strings.Fields(c.files) {
			files[file] = ""
		}
		if _, said := initPlanWorkflow(t, files); !strings.Contains(said, c.says) || !strings.Contains(said, "to your own directory.") {
			t.Errorf("with %q init says: %s", c.files, said)
		}
	}
}

// initPlanWorkflow runs init with no agent in a repository of the files, and
// answers the workflow it wrote and what it said, on one line.
func initPlanWorkflow(t *testing.T, files map[string]string) ([]byte, string) {
	t.Helper()
	root := t.TempDir()
	for file, text := range files {
		writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
	}
	code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent)
	if code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	return []byte(readFile(t, filepath.Join(root, filepath.FromSlash(initOut[githubHost])))), strings.Join(strings.Fields(stdout+stderr), " ")
}
