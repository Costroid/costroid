package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/recipelint"
)

// TestInitPlansEachDirectoryInAJobOfItsOwn runs init where several directories
// hold Terraform. The workflow plans each, the report reads them all, and init
// names the ones it did not write.
func TestInitPlansEachDirectoryInAJobOfItsOwn(t *testing.T) {
	twelve := map[string]string{}
	for n := range 12 {
		twelve[fmt.Sprintf("stacks/%c/main.tf", 'a'+n)] = ""
	}
	const asks = "terraform {\n  required_version = \"~> 1.9.0\"\n}\n"
	for name, c := range map[string]struct {
		files              map[string]string
		planned            []string
		says, holds, never string
	}{
		"two": {map[string]string{"dev/main.tf": "", "prod/main.tf": ""}, []string{"dev", "prod"},
			"The plan step runs terraform in dev and prod, each in a job of its own, and one comment states them all. To leave one out, take it out of matrix in the workflow. The two secrets below",
			"          infrastructure-project: ${{ matrix.directory }}\n", "terraform_version:"},
		"the root and another": {map[string]string{"main.tf": "", "prod/main.tf": ""}, []string{".", "prod"}, "runs terraform in the root and prod, each",
			"          infrastructure-project: ${{ matrix.directory == '.' && 'root' || matrix.directory }}\n", "terraform_version:"},
		"more than ten": {twelve, strings.Fields("stacks/a stacks/b stacks/c stacks/d stacks/e stacks/f stacks/g stacks/h stacks/i stacks/j"),
			"init found 12 directories and wrote 10. Add there each other one you want planned: stacks/k and stacks/l. The two", "", "terraform_version:"},
		"one it cannot name": {map[string]string{"dev/main.tf": "", "prod/main.tf": "", "my x/main.tf": ""}, []string{"dev", "prod"},
			`init found 3 directories and wrote 2. Add there each other one you want planned: "my x".`, "", "terraform_version:"},
		"one Terraform for all": {map[string]string{"dev/main.tf": asks, "prod/main.tf": asks}, []string{"dev", "prod"}, "", "          terraform_version: \"~1.9.0\"\n", "matrix.terraform"},
		"a Terraform for each": {map[string]string{"dev/main.tf": asks, "prod/main.tf": ""}, []string{"dev", "prod"}, "",
			"        include:\n          - directory: dev\n            terraform: \"~1.9.0\"\n          - directory: prod\n            terraform: \"latest\"\n", "        directory:\n"},
		"Azure": {map[string]string{"dev/main.tf": "provider \"azurerm\" {\n}\n", "prod/main.tf": ""}, []string{"dev", "prod"}, "each in a job of its own, and one comment states them all. To leave one out, take it out of matrix in the workflow. The Terraform is Azure's", "ARM_CLIENT_ID", "AWS_"},
	} {
		workflow, said := initPlanWorkflow(t, c.files)
		if got := matrixDirectories(workflow); strings.Join(got, " ") != strings.Join(c.planned, " ") {
			t.Errorf("%s: the workflow plans %q, want %q", name, got, c.planned)
		}
		text := string(workflow)
		if !strings.Contains(said, c.says) || strings.Contains(said, "to your own directory.") {
			t.Errorf("%s: init says: %s", name, said)
		}
		if !strings.Contains(text, c.holds) || strings.Contains(strings.ReplaceAll(text, "whose terraform_version names", ""), c.never) {
			t.Errorf("%s: the workflow lacks %q or holds %q:\n%s", name, c.holds, c.never, text)
		}
		// The directory is each job's own, and both jobs that read the rows know
		// of the projects.
		if strings.Count(text, "TF_DIRECTORY: ") != 1 || strings.Contains(text, "\nenv:\n") || strings.Count(text, planResultInput+"\n") != 2 {
			t.Errorf("%s: the workflow reads:\n%s", name, text)
		}
		if findings := recipelint.LintBytes("costroid.yml", workflow).Findings; len(findings) != 0 {
			t.Errorf("%s: %v", name, findings)
		}
	}
}

// TestTheReportReadsEveryProjectOfAMatrix posts what the jobs of a matrix keep.
// The comment is of all of them. When the job did not succeed, one plan is
// missing: the note names it where the job could still write one, and the
// result says it where the job ended before.
func TestTheReportReadsEveryProjectOfAMatrix(t *testing.T) {
	inPullRequest(t)
	plan := projectPlan(t)
	directory := t.TempDir()
	for _, project := range []string{"dev", "prod"} {
		done(t, append(plan(filepath.Join(directory, project+".jsonl")), "--project", project)...)
	}
	posted := func(rows, result string) string {
		t.Helper()
		stub := reportEnvironment(t, pullRequestEvent())
		code, _, stderr := execute(t, "report", "--rows", rows, "--agent-result", noAgentRuns, "--plan-result", result)
		if code != 0 || len(stub.Checks) != 1 || len(stub.Comments) != 1 {
			t.Fatalf("exit %d, %d checks, %d comments: %s", code, len(stub.Checks), len(stub.Comments), stderr)
		}
		return stub.Comments[0].Body
	}
	const missing = "\nAnother infrastructure estimate: not available"
	ended := " (" + focusfile.MissingProject{Reason: focusfile.ReasonPlanFailed}.Sentence() + ")"
	// Twice USD 91.68.
	if body := posted(directory, "success"); !strings.Contains(body, "USD 183.36 for 2026-12") || strings.Contains(body, missing) || !strings.Contains(body, "| `prod` | `aws_instance.app` |") {
		t.Errorf("two plans that ended well read as\n%s", body)
	}
	for _, result := range []string{"failure", "cancelled"} {
		if body := posted(directory, result); !strings.Contains(body, "USD 183.36 for 2026-12") || !strings.Contains(body, missing+ended+".") {
			t.Errorf("with the result %s and no note, the report reads\n%s", result, body)
		}
	}
	// The job wrote a note, so the project has a name and is counted once.
	absent := filepath.Join(t.TempDir(), "plan.tfplan")
	done(t, "infra", "estimate", "--plan", absent, "--optional", "--project", "edge", "--out", filepath.Join(directory, "edge.jsonl"))
	if body := posted(directory, "failure"); !strings.Contains(body, missing+" for `edge` (") || strings.Contains(body, ended) {
		t.Errorf("a project that says it is missing reads as\n%s", body)
	}
	// No job could keep anything.
	if body := posted(t.TempDir(), "failure"); !strings.Contains(body, "No infrastructure estimate") || !strings.Contains(body, focusfile.MissingProject{Reason: focusfile.ReasonPlanFailed}.Sentence()) {
		t.Errorf("no rows at all read as\n%s", body)
	}
}

// TestAPlansResultIsRefusedWhereItSaysNothing gives --plan-result a word no job
// ends with, an agent's rows, and a pull request the job states.
func TestAPlansResultIsRefusedWhereItSaysNothing(t *testing.T) {
	rows := writeTemp(t, "rows.jsonl", "")
	for want, args := range map[string][]string{
		"--plan-result is success, failure, cancelled or skipped": {"--agent-result", noAgentRuns, "--plan-result", "broken"},
		"it needs --agent-result none":                            {"--agent-result", "success", "--plan-result", "success"},
		"name the status of the plans with --plan-status":         {"--plan-result", "success", "--pull-request", "https://github.com/example/shop/pull/7", "--commit", strings.Repeat("a", 40)},
	} {
		code, _, stderr := execute(t, append([]string{"report", "--rows", rows}, args...)...)
		if code != 2 || !strings.Contains(strings.Join(strings.Fields(stderr), " "), want) {
			t.Errorf("%v: exit %d: %s", args, code, stderr)
		}
	}
	// The action hands the result on in the environment, empty for one plan.
	t.Setenv(planResultVariable, "")
	if code, _, stderr := execute(t, "report", "--preview", "--rows", rows); code != 0 {
		t.Errorf("an empty result: exit %d: %s", code, stderr)
	}
	if _, err := os.Stat(rows); err != nil {
		t.Error(err)
	}
}

// TestInitPlansEachDirectoryOnTheOtherSystems runs init for GitLab, Azure
// Pipelines and Jenkins where several directories hold Terraform. Each file
// plans them all, and doctor holds each directory to the repository.
func TestInitPlansEachDirectoryOnTheOtherSystems(t *testing.T) {
	const own = "in a job of its own, and one comment states them all. To leave one out, take it out of matrix in the "
	for name, c := range map[string]struct {
		args                []string
		file, says, planned string
	}{
		"GitLab": {[]string{gitlabHost, "--agent", noAgent}, initOut[gitlabHost],
			"The job costroid:terraform runs terraform in the root and live/shop-eu, each " + own + "template. Then set",
			"  parallel:\n    matrix:\n      - TF_DIRECTORY:\n          - .\n          - live/shop-eu\n  rules:\n"},
		"Azure Pipelines": {[]string{azureHost, "--agent", noAgent}, initOut[azureHost],
			"The pipeline runs terraform in the root and live/shop-eu, each " + own + "file.",
			"    strategy:\n      matrix:\n        root:\n          TF_DIRECTORY: .\n          COSTROID_PROJECT: root\n        live_shop_eu:\n          TF_DIRECTORY: live/shop-eu\n          COSTROID_PROJECT: live/shop-eu\n"},
		"Jenkins": {[]string{"--ci", jenkinsCI}, jenkinsOut,
			"The file runs terraform in the root and live/shop-eu, one after another, and one comment states them all. To leave one out, take it out of TF_DIRECTORY. Then name",
			"    TF_DIRECTORY = '., live/shop-eu'\n"},
	} {
		t.Run(name, func(t *testing.T) {
			root := doctorRepository(t, map[string]string{"main.tf": "", "live/shop-eu/main.tf": ""})
			code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, c.args...)
			if said := strings.Join(strings.Fields(stderr), " "); code != 0 || !strings.Contains(said, c.says) {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if written := readFile(t, filepath.Join(root, filepath.FromSlash(c.file))); !strings.Contains(written, c.planned) || strings.Contains(written, "infra\n") {
				t.Errorf("%s does not hold %q, or still names infra", c.file, c.planned)
			}
			const absent = "which this repository does not hold"
			if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Contains(stdout, absent) {
				t.Errorf("doctor says:\n%s", stdout)
			}
			if err := os.Rename(filepath.Join(root, "live"), filepath.Join(root, "gone")); err != nil {
				t.Fatal(err)
			}
			if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Count(stdout, absent) != 1 || !strings.Contains(stdout, "sets TF_DIRECTORY to live/shop-eu, "+absent) {
				t.Errorf("doctor says:\n%s", stdout)
			}
		})
	}
}

// TestADirectoryInitQuotesKeepsItsDollarSign writes the note of a directory no
// file can name as it is.
func TestADirectoryInitQuotesKeepsItsDollarSign(t *testing.T) {
	said := projectNeeds("The step runs terraform in infra/. Set TF_DIRECTORY in the workflow to your own directory.", []planJob{{directory: "a"}, {directory: "b"}}, []planJob{{directory: "$1"}})
	if !strings.Contains(said, "take it out of matrix in the workflow. init found") || !strings.HasSuffix(said, `planned: "$1".`) {
		t.Errorf("init says %q", said)
	}
}
