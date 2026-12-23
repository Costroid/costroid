package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid"
)

// TestInitPutsItsJobsInAStageThePipelineHas runs init for GitLab beside a
// pipeline that lists its own stages. GitLab refuses a pipeline with a job in a
// stage it does not have, so doctor fails the template as it is shipped there.
func TestInitPutsItsJobsInAStageThePipelineHas(t *testing.T) {
	const placed = "\n.costroid-agent:\n  stage: x\n.costroid-plan:\n  stage: x\n"
	for name, c := range map[string]struct{ pipeline, stage string }{
		"no stages":              {"build:\n  script: make\n", "test"},
		"the template's":         {"stages: [build, test, deploy]\n", "test"},
		"one that plans":         {"stages:\n  - validate\n  - plan\n  - apply\n", "plan"},
		"none that plans":        {"stages: [.pre, terraform, deploy]\n", "terraform"},
		"a name to quote":        {"stages: [\"1: plan\", deploy]\n", `"1: plan"`},
		"stages of another file": {"stages: !reference [.shared, stages]\n", "test"},
		"a stage they state":     {"stages: [x, y]\n" + placed, "test"},
	} {
		t.Run(name, func(t *testing.T) {
			root := doctorRepository(t, map[string]string{"main.tf": "", gitlabCI: c.pipeline})
			code, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, gitlabHost, "--agent", noAgent)
			template := readFile(t, filepath.Join(root, filepath.FromSlash(initOut[gitlabHost])))
			if code != 0 || strings.Count(template, "\n  stage: "+c.stage+"\n") != 2 || !strings.Contains(template, "run in the stage "+strings.Trim(c.stage, `"`)+",") {
				t.Fatalf("exit %d, and the jobs are not in %s: %s", code, c.stage, stderr)
			}
			if says := strings.Contains(stderr, "lists no stage test, so Costroid's jobs run in its stage "+strings.Trim(c.stage, `"`)+"\n"); says != (c.stage != "test") {
				t.Errorf("init says:\n%s", stderr)
			}
			const refused = "GitLab refuses the whole pipeline"
			if _, stdout, _ := runDoctor(t, root, ghHost("", "")); strings.Contains(stdout, refused) {
				t.Errorf("doctor says:\n%s", stdout)
			}
			if c.stage == "test" {
				return
			}
			writeFile(t, filepath.Join(root, filepath.FromSlash(initOut[gitlabHost])), strings.ReplaceAll(template, "\n  stage: "+c.stage+"\n", "\n  stage: test\n"))
			if code, stdout, _ := runDoctor(t, root, ghHost("", "")); code == 0 || !strings.Contains(stdout, "fail: .gitlab-ci.yml lists no stage test, which the jobs of .gitlab/costroid.yml are in, so "+refused) || !strings.Contains(stdout, "such as "+strings.Trim(c.stage, `"`)+"\n") {
				t.Errorf("exit %d, and doctor says:\n%s", code, stdout)
			}
		})
	}
}

// TestInitReadsTheStatesAddressInThePipeline: a variable of the whole pipeline
// reaches the plan's job, and one of another job does not.
func TestInitReadsTheStatesAddressInThePipeline(t *testing.T) {
	const asks = "no file gives the address"
	for pipeline, says := range map[string]bool{
		"variables:\n  TF_HTTP_ADDRESS: https://gitlab.example/state\n":            false,
		"plan:\n  variables:\n    TF_HTTP_ADDRESS: https://gitlab.example/state\n": true,
	} {
		root := doctorRepository(t, map[string]string{"main.tf": "terraform {\n  backend \"http\" {}\n}\n", gitlabCI: pipeline})
		if _, _, stderr := runInit(t, root, releaseBuild, costroid.Recipes, gitlabHost, "--agent", noAgent); strings.Contains(stderr, asks) != says {
			t.Errorf("beside\n%sinit says:\n%s", pipeline, stderr)
		}
	}
}
