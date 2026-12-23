package main

import (
	"path/filepath"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
)

// TestTerraformDirectory finds the one directory a repository runs Terraform
// in, and answers nothing where the files leave more than one, or none.
func TestTerraformDirectory(t *testing.T) {
	calls := func(sources ...string) string {
		var text strings.Builder
		for _, source := range sources {
			text.WriteString("module \"a\" {\n  source = \"" + source + "\"\n}\n")
		}
		return text.String()
	}
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"none":                            {map[string]string{"README.md": ""}, ""},
		"the root":                        {map[string]string{"main.tf": "", "outputs.tf": ""}, "."},
		"one directory":                   {map[string]string{"environments/prod/main.tf": ""}, "environments/prod"},
		"OpenTofu":                        {map[string]string{"tofu/main.tofu": ""}, "tofu"},
		"JSON":                            {map[string]string{"stacks/main.tf.json": "{}"}, "stacks"},
		"JSON beside another":             {map[string]string{"stacks/main.tf.json": "{}", "prod/main.tf": "resource \"aws_vpc\" \"a\" {\n}\n"}, ""},
		"two":                             {map[string]string{"dev/main.tf": "", "prod/main.tf": ""}, ""},
		"infra and another":               {map[string]string{"infra/main.tf": "", "prod/main.tf": ""}, ""},
		"what a tool downloaded":          {map[string]string{"prod/main.tf": "", "prod/.terraform/modules/a/main.tf": "", "node_modules/a/main.tf": ""}, "prod"},
		"a module it calls":               {map[string]string{"main.tf": calls("./network", "terraform-aws-modules/vpc/aws"), "network/main.tf": ""}, "."},
		"a module beside it":              {map[string]string{"prod/main.tf": calls("../network"), "network/main.tf": calls("./subnets"), "network/subnets/main.tf": ""}, "prod"},
		"a module nobody calls":           {map[string]string{"prod/main.tf": "", "modules/network/main.tf": ""}, "prod"},
		"modules alone":                   {map[string]string{"modules/network/main.tf": ""}, ""},
		"a call in a comment":             {map[string]string{"prod/main.tf": "/*\n" + calls("../old") + "*/\n# " + strings.ReplaceAll(calls("../old"), "\n", "\n# "), "old/main.tf": ""}, ""},
		"a file under a source":           {map[string]string{"prod/main.tf": "resource \"aws_s3_object\" \"a\" {\n  source = \"../old\"\n}\n", "old/main.tf": "resource \"aws_vpc\" \"a\" {\n}\n"}, ""},
		"a call after another block":      {map[string]string{"prod/main.tf": "module \"a\" {\n  providers = { aws = aws.b }\n  source = \"../network\"\n}\n", "network/main.tf": ""}, ""},
		"an example":                      {map[string]string{"main.tf": "", "examples/small/main.tf": "", "example/main.tf": ""}, "."},
		"a module that its example calls": {map[string]string{"main.tf": "", "examples/small/main.tf": calls("../..")}, ""},
		"what a test plans":               {map[string]string{"prod/main.tf": "", "tests/setup/main.tf": "", "internal/testdata/a.tf": ""}, "prod"},
		"an environment for tests":        {map[string]string{"prod/main.tf": "", "test/main.tf": ""}, ""},
		"a module that calls itself":      {map[string]string{"prod/main.tf": calls(".")}, "prod"},
		"Terragrunt":                      {map[string]string{"catalog/network/main.tf": "", "live/prod/terragrunt.hcl": ""}, ""},
		"a name a shell would read":       {map[string]string{"$(id)/main.tf": ""}, ""},
		"a name that opens a flag":        {map[string]string{"-prod/main.tf": ""}, ""},
		"a name with a space":             {map[string]string{"my stack/main.tf": ""}, ""},
		"a name YAML reads as nothing":    {map[string]string{"null/main.tf": ""}, ""},
	} {
		root := t.TempDir()
		for file, text := range c.files {
			writeFile(t, filepath.Join(root, filepath.FromSlash(file)), text)
		}
		if got := findTerraform(root).directory(); got != c.want {
			t.Errorf("%s: the directory is %q, want %q", name, got, c.want)
		}
	}
}

// TestInitWritesTheTerraformDirectory runs init for each host, and for Jenkins,
// where one directory holds Terraform. The file it writes runs terraform there,
// and init says so. doctor then has nothing to say of the directory. Of two, it
// takes the one whose name a file can hold, and names the other. Where it can
// name neither, the file and the note stay as they are shipped.
func TestInitWritesTheTerraformDirectory(t *testing.T) {
	const set, note = "TF_DIRECTORY", "to your own directory."
	for _, c := range []struct {
		args        []string
		file, state string
	}{
		{[]string{githubHost, "--agent", noAgent}, initOut[githubHost], "  TF_DIRECTORY: %\n"},
		{[]string{gitlabHost, "--agent", noAgent}, initOut[gitlabHost], "    TF_DIRECTORY: %\n"},
		{[]string{azureHost, "--agent", noAgent}, initOut[azureHost], "  TF_DIRECTORY: %\n"},
		{[]string{"--ci", jenkinsCI}, jenkinsOut, "    TF_DIRECTORY = '%'\n"},
	} {
		for _, at := range []struct{ files, writes, says string }{
			{"environments/prod/main.tf", "environments/prod", "runs terraform in environments/prod/, the one directory of Terraform init found. If you run it in another, set TF_DIRECTORY in "},
			{"main.tf examples/a/main.tf", ".", "runs terraform in the repository's root, the one directory of Terraform init found. If you run it in another, set TF_DIRECTORY in "},
			{"-dev/main.tf prod/main.tf", "prod", `runs terraform in prod. init found 2 directories and wrote one. The other: "-dev". `},
			{"-dev/main.tf -prod/main.tf", "infra", "runs terraform in infra/. Set TF_DIRECTORY in "},
		} {
			files := map[string]string{}
			for _, file := range strings.Fields(at.files) {
				files[file] = ""
			}
			root := doctorRepository(t, files)
			code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, c.args...)
			if code != 0 {
				t.Fatalf("%v: init exited %d: %s", c.args, code, stderr)
			}
			flat := strings.Join(strings.Fields(stderr), " ")
			if !strings.Contains(flat, at.says) || strings.Contains(flat, note) != (at.writes == "infra") {
				t.Errorf("%v with %s: init says:\n%s", c.args, at.files, stderr)
			}
			if want := strings.ReplaceAll(c.state, "%", at.writes); strings.Count(readFile(t, filepath.Join(root, filepath.FromSlash(c.file))), want) != 1 {
				t.Errorf("%v with %s: the file does not hold %q once", c.args, at.files, want)
			}
			if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Contains(stdout, set) != (at.writes == "infra") {
				t.Errorf("%v with %s: doctor says:\n%s", c.args, at.files, stdout)
			}
		}
	}
}

// TestInitReadsPastAComment reads a file whose first line is a comment: what
// follows it still names the cloud, the release and the module that is called.
func TestInitReadsPastAComment(t *testing.T) {
	workflow, _ := initPlanWorkflow(t, map[string]string{
		"live/main.tf": "# The live environment.\nterraform {\n  required_version = \"~> 1.9.0\"\n}\n// The cloud.\nprovider \"azurerm\" {\n}\n/* module \"old\" {\n  source = \"../unused\"\n} */\nmodule \"app\" {\n  source = \"../app\"\n}\n",
		"app/main.tf":  "",
	})
	for _, want := range []string{"TF_DIRECTORY: live\n", "ARM_CLIENT_ID: ", "terraform_version: \"~1.9.0\"\n"} {
		if !strings.Contains(string(workflow), want) {
			t.Errorf("the workflow holds no %q:\n%s", want, workflow)
		}
	}
}
