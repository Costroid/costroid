package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	costroid "github.com/Costroid/costroid"
	"go.yaml.in/yaml/v3"
)

// ownAzureJob is a pipeline with one job that runs a script in infra.
const ownAzureJob = `pool:
  vmImage: ubuntu-24.04
jobs:
  - job: plan
    steps:
      - checkout: self
      - bash: |
          terraform init
          %s
        workingDirectory: infra
`

// TestReadAzureJob reads where a job saves its plan, from the ways that people
// write one.
func TestReadAzureJob(t *testing.T) {
	script := func(lines string) string {
		return "steps:\n  - bash: |\n      " + strings.ReplaceAll(lines, "\n", "\n      ") + "\n"
	}
	for name, c := range map[string]struct{ source, plan, directory string }{
		"in a working directory":   {fmt.Sprintf(ownAzureJob, "terraform plan -out=plan.tfplan"), "infra/plan.tfplan", "infra"},
		"at the root":              {script("terraform plan -out plan.bin"), "plan.bin", "."},
		"after cd":                 {script("cd live/dev\nterraform plan -input=false -out=tfplan"), "live/dev/tfplan", "live/dev"},
		"cd on the same line":      {script("cd infra && tofu plan -out=p.tfplan"), "infra/p.tfplan", "infra"},
		"cd in a shell of its own": {script("(cd modules && terraform fmt)\nterraform plan -out=p"), "p", "."},
		"with -chdir":              {script("terraform -chdir=infra plan -out=../p.tfplan"), "p.tfplan", "infra"},
		"over several lines":       {script("terraform plan \\\n  -lock=false \\\n  -out=p.tfplan"), "p.tfplan", "."},
		"in the temporary one":     {script("cd infra\nterraform plan -out=\"$AGENT_TEMPDIRECTORY/p.tfplan\""), "$(Agent.TempDirectory)/p.tfplan", "infra"},
		"under the sources":        {script("cd $(System.DefaultWorkingDirectory)/infra\nterraform plan \"-out=${BUILD_SOURCESDIRECTORY}/p.tfplan\""), "p.tfplan", "infra"},
		"a variable of theirs":     {"steps:\n  - script: terraform plan -out=p.tfplan\n    workingDirectory: $(TF_DIR)\n", "$(TF_DIR)/p.tfplan", "$(TF_DIR)"},
		"its JSON": {fmt.Sprintf(ownAzureJob, "terraform plan -out=p.tfplan 2>/dev/null\n          terraform show -json p.tfplan 2>/dev/null >\"$AGENT_TEMPDIRECTORY/plan.json\""),
			ownAzurePlanFile, "$(Agent.TempDirectory)"},
		"its JSON through tee":        {script("terraform plan -out=p\nterraform show -no-color -json p | tee out/p.json"), "out/p.json", "out"},
		"counts that jq writes":       {script("terraform plan -out=p\nterraform show -json p | jq .x > plan.json"), "p", "."},
		"a JSON it cannot place":      {script("terraform plan -out=p\nterraform show -json p > $OUT/p.json"), "p", "."},
		"with a task":                 {"steps:\n  - task: TerraformTask@5\n    inputs:\n      command: plan\n      workingDirectory: $(System.DefaultWorkingDirectory)/infra\n      commandOptions: -lock=false -out=p.tfplan\n", "infra/p.tfplan", "infra"},
		"in the script of a task":     {"steps:\n  - task: AzureCLI@2\n    inputs:\n      workingDirectory: infra\n      inlineScript: |\n        terraform plan -out=p.tfplan\n", "infra/p.tfplan", "infra"},
		"with no file":                {fmt.Sprintf(ownAzureJob, "terraform plan"), "", "infra"},
		"a task with no file":         {"steps:\n  - task: TerraformCLI@2\n    inputs:\n      command: plan\n", "", "."},
		"the last of two":             {script("terraform plan -out=a\nterraform plan -out=b"), "b", "."},
		"a commented one":             {script("terraform plan -out=a\n# terraform plan -out=b"), "a", "."},
		"a variable of the shell":     {script("terraform plan -out=\"$PLAN\""), unreadPath, "."},
		"in a loop":                   {script("for d in dev prod; do\n  cd $d; terraform plan -out=p; cd ..\ndone"), unreadPath, unreadPath},
		"cd past another command":     {script("mkdir -p x && cd x && terraform plan -out=p"), unreadPath, unreadPath},
		"cd back":                     {script("cd infra\ncd -\nterraform plan -out=p"), unreadPath, unreadPath},
		"outside the repository":      {script("terraform plan -out=../p"), unreadPath, "."},
		"a command's answer":          {script("terraform plan -out=$(pwd)/p"), unreadPath, "."},
		"an expression of a template": {"steps:\n  - bash: terraform plan -out=p\n    workingDirectory: ${{ parameters.directory }}\n", unreadPath, unreadPath},
	} {
		var document yaml.Node
		if err := yaml.Unmarshal([]byte(c.source), &document); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		jobs := planningJobs(&document)
		if len(jobs) != 1 || jobs[0].plan != c.plan || jobs[0].directory != c.directory {
			t.Errorf("%s: init reads %+v, want the plan %q made in %q", name, jobs, c.plan, c.directory)
		}
	}
}

// pasted puts the lines that init prints where it says, as a person does: the
// steps after the last step of the first job, and the report after that job.
func pasted(t *testing.T, pipeline, stderr string) string {
	t.Helper()
	_, steps, found := strings.Cut(stderr, "\nAs the last step of the job ")
	_, steps, _ = strings.Cut(steps, "\n")
	steps, rest, _ := strings.Cut(steps, "\n\n")
	_, report, _ := strings.Cut(rest, "\n")
	report, _, _ = strings.Cut(report, "\n\n")
	if !found || !strings.Contains(report, ownAzureReport) {
		t.Fatalf("init prints no lines:\n%s", stderr)
	}
	return pipeline + steps + "\n" + report + "\n"
}

// TestInitWritesTheTemplatesOfAnOwnPlan runs init beside a pipeline that plans.
// What it prints is pasted as it is, a second run changes nothing, and a file
// that somebody changed stays until --force names it.
func TestInitWritesTheTemplatesOfAnOwnPlan(t *testing.T) {
	const pipeline = "azure-pipelines.yml"
	source := fmt.Sprintf(ownAzureJob, "terraform plan -out=plan.tfplan")
	root := doctorRepository(t, map[string]string{"infra/main.tf": onAWS, pipeline: source})
	run := func(args ...string) (int, string) {
		code, stdout, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{azureHost, "--agent", noAgent}, args...)...)
		if stdout != "" {
			t.Errorf("init prints %q", stdout)
		}
		return code, stderr
	}
	held := func() map[string]string {
		files := map[string]string{}
		for _, name := range append([]string{pipeline, configFile, initOut[azureHost]}, ownAzureFiles[0].out, ownAzureFiles[1].out) {
			if text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name))); err == nil {
				files[name] = string(text)
			}
		}
		return files
	}
	code, stderr := run()
	first := held()
	if want := []string{ownAzureFiles[1].out, ownAzureFiles[0].out, pipeline, configFile}; code != 0 || !slices.Equal(slices.Sorted(maps.Keys(first)), want) || first[pipeline] != source {
		t.Fatalf("exit %d, and the repository holds %v, want %v:\n%s", code, slices.Sorted(maps.Keys(first)), want, stderr)
	}
	for _, file := range ownAzureFiles {
		for _, want := range []string{"COSTROID_VERSION: " + releaseBuild.version, "COSTROID_COMMIT: " + releaseBuild.commit} {
			if !strings.Contains(first[file.out], want) {
				t.Errorf("%s has no %s", file.out, want)
			}
		}
		if strings.Contains(first[file.out], "Copy to") {
			t.Errorf("%s says to copy it:\n%.400s", file.out, first[file.out])
		}
	}
	for _, want := range []string{"\n      - template: /.azuredevops/costroid-own-plan.yml\n        parameters:\n          plans: infra/plan.tfplan\n\n", "\n  - template: /.azuredevops/costroid-own-plan-report.yml\n    parameters:\n      job: plan\n\n", " costroid.yml azure-pipelines.yml\n"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("init does not print %q:\n%s", want, stderr)
		}
	}
	if code, stderr := run(); code != 0 || !maps.Equal(first, held()) || strings.Count(stderr, "exists as init writes it, and init left it as it is") != 2 {
		t.Errorf("a second run: exit %d, and it changed something:\n%s", code, stderr)
	}

	writeFile(t, filepath.Join(root, pipeline), pasted(t, source, stderr))
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(held()[pipeline]), &document); err != nil {
		t.Fatalf("the pipeline with the lines in it: %v\n%s", err, held()[pipeline])
	}
	if steps := field(field(document.Content[0], "jobs").Content[0], "steps"); len(steps.Content) != 3 || !calls(steps.Content[2], ownAzureSteps) || !calls(field(document.Content[0], "jobs").Content[1], ownAzureReport) {
		t.Errorf("the lines stand elsewhere:\n%s", held()[pipeline])
	}
	before := held()
	if code, stderr := run(); code != 0 || !maps.Equal(before, held()) || !strings.Contains(stderr, "azure-pipelines.yml calls both templates already, so there is nothing to paste.") || strings.Contains(stderr, "- template:") || strings.Contains(stderr, "git add") {
		t.Errorf("a run with the lines in place: exit %d:\n%s", code, stderr)
	}

	mirrored := strings.Replace(first[ownAzureFiles[0].out], `COSTROID_MIRROR: ""`, "COSTROID_MIRROR: https://mirror.example.com", 1)
	writeFile(t, filepath.Join(root, ownAzureFiles[0].out), mirrored)
	if err := os.Remove(filepath.Join(root, ownAzureFiles[1].out)); err != nil {
		t.Fatal(err)
	}
	before = held()
	if code, stderr := run(); code != exitFailure || !maps.Equal(before, held()) || !strings.Contains(stderr, ownAzureFiles[0].out+" is not what this release writes, so init left every file as it is: pass --force to replace it") {
		t.Errorf("a file that somebody changed: exit %d:\n%s", code, stderr)
	}
	if code, stderr := run("--force"); code != 0 || held()[ownAzureFiles[0].out] != first[ownAzureFiles[0].out] || !strings.Contains(stderr, "costroid: replaced "+ownAzureFiles[0].out+" from ") || !strings.Contains(stderr, "costroid: wrote "+ownAzureFiles[1].out+" from ") {
		t.Errorf("with --force: exit %d:\n%s", code, stderr)
	}
	troubleshootingHolds(t, "not what this release writes, so init left every file as it is: pass --force to replace")
}

// TestInitSaysWhatAnOwnPipelineLacks reads pipelines that need more than the
// lines, and the ones whose plan init leaves to a pipeline of Costroid's own.
func TestInitSaysWhatAnOwnPipelineLacks(t *testing.T) {
	const pipeline = "azure-pipelines.yml"
	const other = ".azuredevops/live.yml"
	saved := fmt.Sprintf(ownAzureJob, "terraform plan -out=plan.tfplan")
	for name, c := range map[string]struct {
		files map[string]string
		args  []string
		says  []string
		whole bool
	}{
		"steps alone": {files: map[string]string{pipeline: "steps:\n- bash: terraform plan -out=p.tfplan\n"},
			says: []string{"The file has steps, and no job that the report can wait for.", "jobs: - job: plan steps: # your steps", "plans: p.tfplan", "job: plan"}},
		"a job with no name": {files: map[string]string{pipeline: strings.Replace(saved, "job: plan", "job:", 1)}, says: []string{"The job that plans has no name.", "job: plan"}},
		"no saved plan":      {files: map[string]string{pipeline: fmt.Sprintf(ownAzureJob, "terraform plan")}, says: []string{"The job saves no plan. Add -out=plan.tfplan to its plan command.", "plans: infra/plan.tfplan"}},
		"a plan in a variable": {files: map[string]string{pipeline: fmt.Sprintf(ownAzureJob, "terraform plan -out=$PLAN")},
			says: []string{"init cannot read from the file where the plan is saved. In place of infra/plan.tfplan, write the path"}},
		"two jobs": {files: map[string]string{pipeline: saved + "  - job: prod\n    steps:\n      - bash: terraform plan\n"}, says: []string{"The jobs plan and prod each plan, and the report waits for one job.", "The lines are for plan."}},
		"two pipelines": {files: map[string]string{pipeline: saved, other: strings.Replace(saved, "job: plan", "job: live", 1)},
			says: []string{"azure-pipelines.yml plans too, and two pipelines would write to one comment.", "--existing azure-pipelines.yml", "job: live"}},
		"the one that is named":   {files: map[string]string{pipeline: saved, other: saved}, args: []string{"--existing", pipeline}, says: []string{"the plan that azure-pipelines.yml makes"}},
		"a plan in a file of its": {files: map[string]string{"ci/plan.yml": "jobs:\n  - job: build\n    steps:\n      - bash: ./plan.sh\n"}, args: []string{"--existing", "ci/plan.yml"}, says: []string{"init finds no terraform plan in the file."}},
		"one template in place": {files: map[string]string{pipeline: saved + "      - template: /.azuredevops/costroid-own-plan.yml\n"},
			says: []string{"As an entry of jobs, after the job plan: - template: /.azuredevops/costroid-own-plan-report.yml"}},
		"a path of its own":              {files: map[string]string{pipeline: saved}, args: []string{"--out", initOut[azureHost]}, whole: true},
		"no pipeline":                    {whole: true},
		"a pipeline that only validates": {files: map[string]string{pipeline: fmt.Sprintf(ownAzureJob, "terraform validate")}, whole: true},
		"Terragrunt":                     {files: map[string]string{pipeline: fmt.Sprintf(ownAzureJob, "terragrunt plan"), "live/terragrunt.hcl": "terraform {\n  source = \"../infra\"\n}\n"}, whole: true},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"infra/main.tf": onAWS}
			maps.Copy(files, c.files)
			root := doctorRepository(t, files)
			code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{azureHost, "--agent", noAgent}, c.args...)...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			flat := strings.Join(strings.Fields(stderr), " ")
			for _, want := range c.says {
				if !strings.Contains(flat, want) {
					t.Errorf("init does not say %q:\n%s", want, stderr)
				}
			}
			for name, want := range map[string]bool{initOut[azureHost]: c.whole, ownAzureFiles[0].out: !c.whole, ownAzureFiles[1].out: !c.whole} {
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(name))); (err == nil) != want {
					t.Errorf("that init wrote %s is %v, want %v:\n%s", name, err == nil, want, stderr)
				}
			}
		})
	}
	root := doctorRepository(t, map[string]string{"infra/main.tf": onAWS, pipeline: saved})
	for _, args := range [][]string{{"--existing", "gone.yml"}, {"--existing", pipeline, "--out", "x.yml"}, {"--existing", "../x.yml"}, {"--existing", pipeline, "--budget-usd", "5"}} {
		if code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, append([]string{azureHost, "--agent", noAgent}, args...)...); code == 0 {
			t.Errorf("init takes %v:\n%s", args, stderr)
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(root, ".azuredevops")); len(entries) > 0 {
		t.Errorf("a command that init refuses wrote %v", entries)
	}
}
