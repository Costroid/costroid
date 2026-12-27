package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
)

// TestDoctorHoldsThePlansSettingsToTheRepository runs doctor on what init wrote
// for each kind of plan, on GitHub and on GitLab. It names a path that the
// repository does not hold and a name that is still the example's, and is
// silent once each is set, in the template or in the pipeline around it.
func TestDoctorHoldsThePlansSettingsToTheRepository(t *testing.T) {
	for _, c := range []struct {
		host, files string
		warns       []string
		set         [][2]string
	}{
		{githubHost, "stacks/-a/main.tf stacks/-b/main.tf", []string{"sets TF_DIRECTORY to infra, which this repository does not hold"}, [][2]string{{"TF_DIRECTORY: infra", "TF_DIRECTORY: stacks"}}},
		{githubHost, "infra/main.tf", nil, nil},
		{githubHost, "Pulumi.yaml", []string{"still sets PULUMI_STACK to my-organization/my-project/my-stack, the example's"}, [][2]string{{"my-organization/my-project/my-stack", "example/shop/dev"}}},
		{githubHost, "infra/main.bicep", []string{"sets BICEP_PARAMETERS to infra/main.bicepparam, which this repository does not hold", "still sets AZURE_RESOURCE_GROUP to my-resource-group, the example's"},
			[][2]string{{"BICEP_PARAMETERS: infra/main.bicepparam", "BICEP_PARAMETERS: infra/main.bicep"}, {"AZURE_RESOURCE_GROUP: my-resource-group", "AZURE_RESOURCE_GROUP: shop"}}},
		{githubHost, "cdk.json", []string{"still sets STACK_NAME to my-stack, the example's"}, [][2]string{{"STACK_NAME: my-stack", "STACK_NAME: shop"}}},
		{githubHost, "infra/shop.template", []string{"still sets STACK_NAME to my-stack, the example's"}, [][2]string{{"STACK_NAME: my-stack", "STACK_NAME: shop"}}},
		{githubHost, "sam.yaml", []string{"still sets STACK_NAME to my-stack, the example's", "names no bucket in TEMPLATE_BUCKET, and AWS reads the code of a SAM app from one"},
			[][2]string{{"STACK_NAME: my-stack", "STACK_NAME: shop"}, {`TEMPLATE_BUCKET: ""`, "TEMPLATE_BUCKET: shop-builds"}}},
		{githubHost, "large.yaml", []string{"still sets STACK_NAME to my-stack, the example's", "names no bucket in TEMPLATE_BUCKET, and AWS reads a template over 51,200 bytes from one"},
			[][2]string{{"STACK_NAME: my-stack", "STACK_NAME: shop"}, {`TEMPLATE_BUCKET: ""`, "TEMPLATE_BUCKET: shop-builds"}}},
		{gitlabHost, "infra/cdk.json", []string{"sets TEMPLATE_FILE to template.yaml, which this repository does not hold", "still sets STACK_NAME to my-stack, the example's"},
			[][2]string{{"TEMPLATE_FILE: template.yaml", "TEMPLATE_FILE: infra/cdk.out/shop.template.json"}, {"STACK_NAME: my-stack", "STACK_NAME: shop"}}},
		{gitlabHost, "stacks/-a/main.tf stacks/-b/main.tf", []string{"sets TF_DIRECTORY to infra, which this repository does not hold"}, [][2]string{{"TF_DIRECTORY: infra", "TF_DIRECTORY: stacks"}}},
		{gitlabHost, "Pulumi.yaml", []string{"still sets PULUMI_STACK to my-organization/my-project/my-stack, the example's"}, [][2]string{{"my-organization/my-project/my-stack", "example/shop/dev"}}},
	} {
		t.Run(c.host+" "+c.files, func(t *testing.T) {
			holds := map[string]string{
				"infra/shop.template": "AWSTemplateFormatVersion: '2010-09-09'\n",
				"sam.yaml":            "Transform: AWS::Serverless-2016-10-31\n",
				"large.yaml":          "AWSTemplateFormatVersion: '2010-09-09'\n" + strings.Repeat("# a line\n", 6000),
			}
			files := map[string]string{}
			for _, file := range strings.Fields(c.files) {
				files[file] = holds[file]
			}
			root := doctorRepository(t, files)
			if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, c.host, "--agent", noAgent); code != 0 {
				t.Fatalf("init exited %d: %s", code, stderr)
			}
			warned := func() (warnings []string) {
				_, stdout, _ := runDoctor(t, root, ghHost("", ""))
				for line := range strings.Lines(stdout) {
					if rest, ok := strings.CutPrefix(line, "warn: "+initOut[c.host]+" "); ok && strings.Contains(rest, "set it to ") {
						warnings = append(warnings, rest)
					}
				}
				return warnings
			}
			got := warned()
			if len(got) != len(c.warns) {
				t.Fatalf("doctor warns %q, want %d warnings", got, len(c.warns))
			}
			for i, want := range c.warns {
				if !strings.HasPrefix(got[i], want) {
					t.Errorf("doctor warns %q, want %q", got[i], want)
				}
			}
			file := filepath.Join(root, filepath.FromSlash(initOut[c.host]))
			written := readFile(t, file)
			for _, set := range c.set {
				if strings.Count(written, set[0]) != 1 {
					t.Fatalf("the file holds %q %d times", set[0], strings.Count(written, set[0]))
				}
				written = strings.Replace(written, set[0], set[1], 1)
			}
			writeFile(t, file, written)
			if left := warned(); left != nil {
				t.Errorf("doctor still warns %q", left)
			}
		})
	}
}

// TestDoctorHoldsEachDirectoryOfTheMatrixToTheRepository takes a directory away
// that the workflow plans in a job of its own, as a list names it and beside the
// Terraform it asks for.
func TestDoctorHoldsEachDirectoryOfTheMatrixToTheRepository(t *testing.T) {
	for name, asks := range map[string]string{"a list": "", "each with its Terraform": "terraform {\n  required_version = \"1.9.8\"\n}\n"} {
		root := doctorRepository(t, map[string]string{"stacks/a/main.tf": "", "stacks/b/main.tf": asks})
		if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent); code != 0 {
			t.Fatalf("%s: init exited %d: %s", name, code, stderr)
		}
		const says = "which this repository does not hold"
		if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Contains(stdout, says) {
			t.Errorf("%s: doctor says:\n%s", name, stdout)
		}
		if err := os.Rename(filepath.Join(root, "stacks", "b"), filepath.Join(root, "stacks", "c")); err != nil {
			t.Fatal(err)
		}
		if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Count(stdout, says) != 1 || !strings.Contains(stdout, "plans the directory stacks/b, "+says) {
			t.Errorf("%s: doctor says:\n%s", name, stdout)
		}
	}
}

// TestDoctorAsksForNoAgentWhereCostroidOnlyPricesPlans runs doctor on what
// init writes for a team with Terraform and no agent, on a machine that has
// neither an agent nor gh. What is left to look after are the variables that
// the plan signs in with: without them no plan is priced.
func TestDoctorAsksForNoAgentWhereCostroidOnlyPricesPlans(t *testing.T) {
	root := doctorRepository(t, map[string]string{"main.tf": "provider \"aws\" {}\n"})
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, githubHost, "--agent", noAgent, "--auth", oidcAuth); code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	host := ghHost("", "AWS_REGION\teu-central-1\nAWS_ROLE_ARN\tarn\n")
	host.programs = []string{"gh"}
	code, stdout, stderr := runDoctor(t, root, host)
	if code != 0 || strings.Contains(stdout, "claude") || strings.Contains(stdout, "ANTHROPIC_API_KEY") || strings.Contains(stdout, "warn: ") || stderr != nextAfterDoctor+"\n" {
		t.Errorf("exit %d, stderr %q:\n%s", code, stderr, stdout)
	}
	host.programs = nil
	const want = "warn: gh is not on PATH, so doctor did not list the repository's variables: install gh, or check that the repository's settings hold AWS_ROLE_ARN and AWS_REGION"
	if _, stdout, _ := runDoctor(t, root, host); lineWith(stdout, "warn: ") != want {
		t.Errorf("with no gh, want %q:\n%s", want, stdout)
	}
}

// TestDoctorLeavesASettingThePipelineSets has .gitlab-ci.yml set the directory
// in the template's place, as the guide shows.
func TestDoctorLeavesASettingThePipelineSets(t *testing.T) {
	root := doctorRepository(t, map[string]string{"stacks/main.tf": ""})
	if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, gitlabHost, "--agent", noAgent); code != 0 {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	if err := os.Rename(filepath.Join(root, "stacks"), filepath.Join(root, "live")); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, gitlabCI)
	include := readFile(t, file)
	for _, set := range []string{"  variables:\n    TF_DIRECTORY: live\n", "  parallel:\n    matrix:\n      - TF_DIRECTORY: [live, live/shop]\n", "  parallel:\n    matrix:\n      - TF_DIRECTORY:\n          - live\n"} {
		writeFile(t, file, include+"\ncostroid:terraform:\n"+set)
		if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Contains(stdout, "TF_DIRECTORY") {
			t.Errorf("doctor speaks of a directory the pipeline sets:\n%s", stdout)
		}
	}
}

// TestDoctorReadsEachStackOfAList holds the entries of STACK_NAME to the
// repository one by one: the template of its own that an entry names, and the
// one of TEMPLATE_FILE where an entry names none.
func TestDoctorReadsEachStackOfAList(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "shop.yaml"), plainTemplate)
	writeFile(t, filepath.Join(root, "sam.yaml"), samTemplate)
	const bucket = "ci.yml names no bucket in TEMPLATE_BUCKET, and AWS reads the code of a SAM app from one"
	for list, want := range map[string][]string{
		"shop jobs=shop.yaml":             nil,
		"shop=shop.yaml jobs=sam.yaml":    {bucket},
		"shop=shop.yaml jobs=$TEMPLATE":   nil,
		"shop my-stack=gone.yaml":         {"ci.yml still sets STACK_NAME to my-stack, the example's", "ci.yml gives the stack my-stack the template gone.yaml, which this repository does not hold"},
		"shop=gone.yaml jobs=/dev/null/a": {"ci.yml gives the stack shop the template gone.yaml, which this repository does not hold", "ci.yml gives the stack jobs the template /dev/null/a, which this repository does not hold"},
	} {
		template := "shop.yaml"
		if !strings.Contains(list, "shop ") {
			// No entry reads it.
			template = "none.yaml"
		}
		got := planSettingLines(root, "ci.yml", map[string]string{"plan": templatePlans[stackRecipe], stackTemplate: template, stackName: list, stackBucket: ""})
		if len(got) != len(want) {
			t.Errorf("%s: doctor says %v, want %q", list, got, want)
			continue
		}
		for i := range want {
			if !strings.Contains(got[i].fact, want[i]) {
				t.Errorf("%s: doctor says %q, want %q", list, got[i].fact, want[i])
			}
		}
	}
}
