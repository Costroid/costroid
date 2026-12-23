package main

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/recipelint"
)

// TestInitPlansWithTheToolTheRepositoryRuns runs init over repositories that say
// which of the two tools they run, in each way they can. Lock files decide
// where there are any.
func TestInitPlansWithTheToolTheRepositoryRuns(t *testing.T) {
	const (
		tofuLock      = "provider \"registry.opentofu.org/hashicorp/aws\" {\n}\n"
		terraformLock = "provider \"registry.terraform.io/hashicorp/aws\" {\n}\n"
	)
	for name, c := range map[string]struct {
		files map[string]string
		tofu  bool
	}{
		"a .tofu file":                      {map[string]string{"live/main.tofu": ""}, true},
		"a .tofu.json file":                 {map[string]string{"live/main.tofu.json": "{}"}, true},
		"OpenTofu's lock file":              {map[string]string{"live/main.tf": "", "live/.terraform.lock.hcl": tofuLock}, true},
		"OpenTofu's version file":           {map[string]string{"live/main.tf": "", ".opentofu-version": "1.9.1\n"}, true},
		"Terraform alone":                   {map[string]string{"live/main.tf": ""}, false},
		"Terraform's lock beside a .tofu":   {map[string]string{"live/main.tofu": "", "live/.terraform.lock.hcl": terraformLock}, false},
		"the locks of both":                 {map[string]string{"a/main.tf": "", "a/.terraform.lock.hcl": tofuLock, "b/main.tf": "", "b/.terraform.lock.hcl": terraformLock}, false},
		"a .tofu file in a module alone":    {map[string]string{"live/main.tf": "", "modules/a/main.tofu": ""}, false},
		"a registry named in a comment":     {map[string]string{"live/main.tf": "", "live/.terraform.lock.hcl": "# provider \"registry.opentofu.org/\n"}, false},
		"several directories, all OpenTofu": {map[string]string{"dev/main.tofu": "", "prod/main.tofu": ""}, true},
	} {
		root := t.TempDir()
		for file, text := range c.files {
			writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
		}
		for _, arguments := range [][]string{{githubHost, "--agent", noAgent}, {gitlabHost, "--agent", noAgent}, {azureHost, "--agent", noAgent}, {"--ci", jenkinsCI}} {
			code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append(arguments, "--force")...)
			if code != 0 {
				t.Fatalf("%s: init %v exited %d: %s", name, arguments, code, stderr)
			}
			file, plans := initOut[arguments[0]], regexp.MustCompile(`TERRAFORM_DISTRIBUTION(?:: | = ')opentofu`)
			switch arguments[0] {
			case githubHost:
				plans = regexp.MustCompile(`\n +tofu init -input=false\n +tofu plan `)
			case "--ci":
				file = jenkinsOut
			}
			written := readFile(t, filepath.Join(root, filepath.FromSlash(file)))
			if held := plans.MatchString(written); held != c.tofu {
				t.Errorf("%s: %s plans with tofu: %t, want %t", name, file, held, c.tofu)
			}
			said := strings.Join(strings.Fields(stdout+stderr), " ")
			if held := strings.Contains(said, "runs tofu in "); held != c.tofu || strings.Contains(said, "runs terraform in ") == c.tofu {
				t.Errorf("%s: init %v says %s", name, arguments, said)
			}
		}
	}
}

// TestTheWorkflowForOpenTofuNamesNoTerraform reads the workflow init writes for
// OpenTofu. It installs, reaches and runs that tool alone, in the release each
// directory asks for, and passes the lint with no note.
func TestTheWorkflowForOpenTofuNamesNoTerraform(t *testing.T) {
	asks := func(constraint string) string {
		return "terraform {\n  required_version = \"" + constraint + "\"\n}\n"
	}
	for name, c := range map[string]struct {
		files map[string]string
		wants []string
	}{
		"any release":             {map[string]string{"main.tofu": ""}, []string{"# Installs the newest OpenTofu.", "whose tofu_version names yours"}},
		"one release":             {map[string]string{"main.tofu": asks("1.9.1")}, []string{"        with:\n          tofu_version: \"1.9.1\"\n"}},
		"a file with the release": {map[string]string{"main.tofu": asks(">= 1.6"), ".opentofu-version": "1.10.2\n", ".terraform-version": "1.5.7\n"}, []string{"          tofu_version: \"1.10.2\"\n"}},
		"two releases": {map[string]string{"dev/main.tofu": asks("~> 1.10.0"), "prod/main.tofu": asks("1.9.1")}, []string{
			"          - directory: dev\n            tofu: \"~1.10.0\"\n          - directory: prod\n            tofu: \"1.9.1\"\n", "          tofu_version: ${{ matrix.tofu }}\n"}},
	} {
		workflow, _ := initPlanWorkflow(t, c.files)
		for _, want := range append(c.wants, "      - uses: "+setupOpenTofu+"\n", " registry.opentofu.org:443\n", " get.opentofu.org:443\n") {
			if strings.Count(string(workflow), want) != 1 {
				t.Errorf("%s: the workflow does not hold %q once:\n%s", name, want, workflow)
			}
		}
		if at := regexp.MustCompile(`(?i).*(?:terraform|hashicorp).*`).FindString(string(workflow)); at != "" {
			t.Errorf("%s: the workflow still says %s", name, at)
		}
		report := recipelint.LintBytes("costroid.yml", workflow)
		if notes := slices.DeleteFunc(report.Notes, func(f recipelint.Finding) bool { return f.Rule != recipelint.RulePlanHosts }); len(report.Findings)+len(notes) != 0 {
			t.Errorf("%s: %v %v", name, report.Findings, notes)
		}
	}
}
