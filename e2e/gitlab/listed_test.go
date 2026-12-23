//go:build gitlab

package gitlab

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// plansOfAListReported runs the template that init writes for a repository of
// twelve plans. A push that changes none of them leaves no note. One that changes
// a plan, one that changes a module of them all and one that takes both back
// leave the same note, which states what was planned and names what was not.
func plansOfAListReported(t *testing.T, gitlab *instance, user *client) {
	project := newProject(t, gitlab, user, "listed")
	for name, value := range map[string]string{"AWS_ACCESS_KEY_ID": "test-key-id", "AWS_SECRET_ACCESS_KEY": "test-key-secret"} {
		project.must(http.MethodPost, project.path+"/variables", map[string]any{
			"key": name, "value": value, "masked": true, "protected": false, "environment_scope": "costroid-plan",
		}, nil)
	}
	planned := read(t, "../../internal/infra/estimate/testdata/plans/update/plan.json")
	const net, calls = "resource \"aws_vpc\" \"main\" {\n}\n", "module \"net\" {\n  source = \"../modules/net\"\n}\n"
	files := []action{create("modules/net/main.tf", net)}
	for n := range 12 {
		directory := fmt.Sprintf("stack-%02d", n+1)
		files = append(files, create(directory+"/main.tf", calls), create(directory+"/planned.json", planned))
	}
	files = append(files,
		create(".gitlab-ci.yml", read(t, "testdata/gitlab-ci-infrastructure.yml")),
		create("costroid-gitlab-ci.yml", templateOf(t, files)),
		create("costroid.yml", infrastructureBudget("5000")))
	project.commit("main", "", "Add twelve plans", append(files, bundleFiles(t)...)...)

	var request int
	for _, step := range []struct {
		message, from string
		change        []action
		planned       int
		report        string
		says, never   string
	}{
		{"Change no plan", "main", []action{create("NOTES.md", "x\n")}, 0,
			"has no comment of an earlier one, so none is posted", "", ""},
		{"Change one", "", []action{update("stack-03/main.tf", calls+"# x\n")}, 1,
			"so the verdict is neutral and the report exits 0", "- In `stack-03`, `aws_nat_gateway.main`, ", "stack-04"},
		{"Change the module", "", []action{update("modules/net/main.tf", net+"# x\n")},
			10, "costroid: the verdict is neutral, so the report exits 3",
			"not available for `stack-11` and `stack-12` (the change reaches more than ten plans, and one run makes ten)", "stack-13"},
		{"Take both back", "", []action{update("stack-03/main.tf", calls), update("modules/net/main.tf", net)}, 0,
			"costroid: no project was planned at this commit, which no limit holds back, so the report exits 0",
			"**No infrastructure estimate: no project of this change was planned at this commit, so there is nothing to price.**", "stack-"},
	} {
		head := project.commit(sourceBranch, step.from, step.message, step.change...)
		if request == 0 {
			request = project.openMergeRequest("")
		}
		run := project.awaitPipeline(request, head)
		jobs := project.jobs(run)
		if run.Status != "success" || len(jobs) != 12 || jobs["costroid:changed"].Status != "success" {
			t.Fatalf("%s: pipeline %d is %s and ran %+v:\n%s", step.message, run.ID, run.Status, jobs, project.trace(jobs["costroid:changed"]))
		}
		for n := 1; n <= 10; n++ {
			trace, want := project.trace(jobs[fmt.Sprintf("%s %d/10", planJob, n)]), "costroid: the merge request changes fewer plans than 10, so this job has none"
			if n <= step.planned {
				want = "Terraform has been successfully initialized!"
			}
			if !strings.Contains(trace, want) {
				t.Errorf("%s: job %d of pipeline %d does not say %q:\n%s", step.message, n, run.ID, want, trace)
			}
		}
		if trace := project.trace(jobs[reportJob]); !strings.Contains(trace, step.report) {
			t.Errorf("%s: the report does not say %q:\n%s", step.message, step.report, trace)
		}
		if step.says == "" {
			continue
		}
		body := project.oneNote(request, head, gate{verdict: "neutral"}).Body
		if !strings.Contains(body, step.says) || strings.Contains(body, step.never) {
			t.Errorf("%s: want a note with %q and without %q:\n%s", step.message, step.says, step.never, body)
		}
	}
}

// templateOf is the template init writes in a repository of the files.
func templateOf(t *testing.T, files []action) string {
	t.Helper()
	root, binary := t.TempDir(), filepath.Join(t.TempDir(), "costroid")
	for _, file := range files {
		path := filepath.Join(root, filepath.FromSlash(file.FilePath))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(file.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// init writes for a release, and refuses in a build that is none.
	stamp := "-X main.version=1.0.0-alpha.1 -X main.commit=" + strings.Repeat("a", 40)
	for _, command := range [][]string{
		{"go", "build", "-ldflags", stamp, "-o", binary, "../../cmd/costroid"},
		{"git", "init", "--quiet", root},
		{binary, "init", "gitlab", "--agent", "none"},
	} {
		run := exec.Command(command[0], command[1:]...)
		if command[0] == binary {
			run.Dir = root
		}
		if out, err := run.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", command, err, out)
		}
	}
	return read(t, filepath.Join(root, ".gitlab", "costroid.yml"))
}
