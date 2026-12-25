package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
)

// TestDoctorReadsAnAzurePipeline runs doctor after costroid init azure in a
// repository of each plan. It names each setting that is still the example's
// or names a path the repository does not hold, and the credential the plan
// has none of. Once each is set, nothing is left but what doctor cannot read
// in the project. It never runs gh and speaks of no agent.
func TestDoctorReadsAnAzurePipeline(t *testing.T) {
	for _, c := range []struct {
		name, file string
		left       []string
		set        [][2]string
	}{
		{
			name: "Terraform", file: "stacks/-a/main.tf",
			left: []string{"sets TF_DIRECTORY to infra, which this repository does not hold: set it to your own path"},
			set:  [][2]string{{"  TF_DIRECTORY: infra\n", "  TF_DIRECTORY: stacks\n"}},
		},
		{
			name: "Pulumi", file: "Pulumi.yaml",
			left: []string{"still sets PULUMI_STACK to my-organization/my-project/my-stack, the example's: set it to your own"},
			set:  [][2]string{{"my-organization/my-project/my-stack", "example/shop/dev"}},
		},
		{
			name: "Bicep", file: "infra/shop.bicep",
			left: []string{
				"sets BICEP_FILE to main.bicep, which this repository does not hold",
				"sets BICEP_PARAMETERS to main.bicepparam, which this repository does not hold",
				"still sets AZURE_RESOURCE_GROUP to my-group, the example's",
			},
			set: [][2]string{{"BICEP_FILE: main.bicep\n", "BICEP_FILE: infra/shop.bicep\n"}, {"BICEP_PARAMETERS: main.bicepparam", "BICEP_PARAMETERS: infra/shop.bicep"}, {"AZURE_RESOURCE_GROUP: my-group", "AZURE_RESOURCE_GROUP: $(group)"}},
		},
		{
			name: "CloudFormation", file: "cdk.json",
			left: []string{"sets TEMPLATE_FILE to template.yaml, which this repository does not hold", "still sets STACK_NAME to my-stack, the example's"},
			set:  [][2]string{{"TEMPLATE_FILE: template.yaml", "TEMPLATE_FILE: cdk.json"}, {"STACK_NAME: my-stack", "STACK_NAME: shop"}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Of two directories of Terraform, init writes the name of neither.
			files := map[string]string{c.file: ""}
			if c.name == "Terraform" {
				files["stacks/-b/main.tf"] = ""
			}
			root := doctorRepository(t, files)
			if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, azureHost, "--agent", noAgent); code != 0 {
				t.Fatalf("init exited %d: %s", code, stderr)
			}
			host := ghHost("", "")
			host.programs = []string{"gh"}
			_, stdout, stderr := runDoctor(t, root, host)
			left := append(c.left, "names no credential, so the plan reaches no cloud: set azureConnection, awsConnection or secrets at its top")
			for _, want := range left {
				if lineWith(stdout, "warn: "+initOut[azureHost]+" "+want) == "" {
					t.Errorf("no line warns that it %q:\n%s", want, stdout)
				}
			}
			if strings.Count(stdout, "warn: ") != len(left) || strings.Contains(stdout, "fail: ") || strings.Contains(stderr, "Next:") {
				t.Errorf("doctor wants more than %d settings:\n%s%s", len(left), stdout, stderr)
			}

			path := filepath.Join(root, initOut[azureHost])
			written := readFile(t, path)
			for _, set := range append(c.set, [2]string{"- name: secrets\n    type: string\n    default: \"\"", "- name: secrets\n    type: string\n    default: costroid"}) {
				if strings.Count(written, set[0]) != 1 {
					t.Fatalf("the pipeline holds %q %d times", set[0], strings.Count(written, set[0]))
				}
				written = strings.Replace(written, set[0], set[1], 1)
			}
			writeFile(t, path, written)
			code, stdout, stderr := runDoctor(t, root, host)
			if code != 0 || strings.Contains(stdout, "warn: ") || strings.Contains(stdout, "fail: ") || stderr != nextAfterDoctorOnAzure+"\n" {
				t.Errorf("exit %d once each is set:\n%s%s", code, stdout, stderr)
			}
			for _, want := range []string{
				"ok: " + initOut[azureHost] + ": costroid lint-recipes finds nothing",
				"ok: on Azure DevOps doctor reads nothing in the project; the pipeline needs build validation on the target branch, and the build service the right to contribute to pull requests, as " + azurePage + "#add-it-to-your-project says",
			} {
				if lineWith(stdout, want) == "" {
					t.Errorf("no line starts %q:\n%s", want, stdout)
				}
			}
			for _, command := range host.ran {
				if strings.HasPrefix(command, "gh ") {
					t.Errorf("doctor ran %s", command)
				}
			}
			for _, never := range []string{"claude", "ANTHROPIC_API_KEY", ".github/workflows", "GitLab"} {
				if strings.Contains(stdout, never) {
					t.Errorf("doctor speaks of %s:\n%s", never, stdout)
				}
			}
		})
	}
}

// TestDoctorFindsAnAzurePipelineAndItsPins runs doctor where the pipeline sits
// under another name Azure's own examples use, with a commit that is none, and
// where a repository in Azure Repos has no pipeline of Costroid's yet.
func TestDoctorFindsAnAzurePipelineAndItsPins(t *testing.T) {
	root := gitRepository(t)
	for _, name := range []string{"azure-pipelines-costroid.yml", ".azure-pipelines/costroid.yaml"} {
		if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, azureHost, "--agent", noAgent, "--out", name); code != 0 {
			t.Fatalf("init exited %d: %s", code, stderr)
		}
		path := filepath.Join(root, filepath.FromSlash(name))
		writeFile(t, path, strings.Replace(readFile(t, path), "COSTROID_COMMIT: "+testCommit, "COSTROID_COMMIT: main", 1))
		code, stdout, _ := runDoctor(t, root, ghHost("", ""))
		want := "fail: " + name + ":" + lineNumber(t, path, "  COSTROID_COMMIT: ") + ": COSTROID_COMMIT main is not a full commit SHA: set COSTROID_VERSION to a release and COSTROID_COMMIT to the full commit SHA its tag names, as " + azureInitCommand + " writes them"
		if code != exitRejected || lineWith(stdout, want) == "" {
			t.Errorf("exit %d, want 1 and %q:\n%s", code, want, stdout)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}

	runGit(t, root, "remote", "add", "origin", "https://dev.azure.com/example/shop/_git/widgets")
	host := gitAndGh(t, "gh was asked of a repository on Azure DevOps")
	host.getenv = func(name string) string {
		if name == platformVariable {
			return "https://app.costroid.com"
		}
		return ""
	}
	found, on, err := examine(t.Context(), root, releaseBuild, host, false)
	if err != nil || on != azureHost {
		t.Fatalf("doctor reads the host as %q: %v", on, err)
	}
	var lines []string
	for _, line := range found {
		lines = append(lines, line.String())
	}
	stdout := strings.Join(lines, "\n")
	for _, want := range []string{
		"warn: no Azure pipeline in this repository installs Costroid: run " + azureInitCommand,
		"ok: " + platformVariable + " is set in this shell, and the pipeline on Azure DevOps sends nothing to Costroid Platform, so doctor did not ask it",
	} {
		if lineWith(stdout, want) != want {
			t.Errorf("no line %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "gh was asked") {
		t.Errorf("doctor asked gh:\n%s", stdout)
	}
}

// TestDoctorAsksNoCredentialOfAPipelineThatPlansNothing copies the templates
// that price a plan of the team's own pipeline, which hold no setting.
func TestDoctorAsksNoCredentialOfAPipelineThatPlansNothing(t *testing.T) {
	root := gitRepository(t)
	for _, name := range []string{"azure-own-plan.yml", "azure-own-plan-report.yml"} {
		source := readFile(t, filepath.Join(repositoryRoot, "recipes", name))
		writeFile(t, filepath.Join(root, ".azuredevops", "costroid-"+strings.TrimPrefix(name, "azure-")), source)
	}
	const uncalled = "warn: no pipeline that doctor finds here calls .azuredevops/"
	pipeline := filepath.Join(root, "azure-pipelines.yml")
	for source, want := range map[string]int{
		"steps:\n  - bash: terraform plan\n": 2,
		"jobs:\n  - job: plan\n    steps:\n      - bash: terraform plan\n      - template: /.azuredevops/costroid-own-plan.yml\n":                                                           1,
		"jobs:\n  - job: plan\n    steps:\n      - bash: terraform plan\n      - template: /.azuredevops/costroid-own-plan.yml\n  - template: /.azuredevops/costroid-own-plan-report.yml\n": 0,
	} {
		writeFile(t, pipeline, source)
		if _, stdout, _ := runDoctor(t, root, &fakeHost{}); strings.Count(stdout, uncalled) != want {
			t.Errorf("doctor names %d templates that nothing calls, want %d:\n%s", strings.Count(stdout, uncalled), want, stdout)
		}
	}
	_, stdout, _ := runDoctor(t, root, &fakeHost{})
	for _, want := range []string{"costroid-own-plan.yml: costroid lint-recipes finds nothing", "costroid-own-plan-report.yml: costroid lint-recipes finds nothing", "ok: on Azure DevOps doctor reads nothing in the project"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("doctor does not print %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "names no credential") {
		t.Errorf("doctor asks for a credential:\n%s", stdout)
	}
}
