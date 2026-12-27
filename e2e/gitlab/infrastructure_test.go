//go:build gitlab

package gitlab

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

const (
	planJob = "costroid:terraform"
	// plannedValue stands in for a secret of the plan: its artifacts, its log
	// and the note may not hold it.
	plannedValue = "the-database-password"
)

// planGate is what one pipeline that prices a plan must show: the plan job's
// status, the report's verdict and the line the note opens with.
type planGate struct {
	gate
	plan  string
	opens string
}

var (
	// overPlanBudget is the golden plan's USD 83 to 92 a month, by the days
	// of the month the test runs in, against a budget of USD 50.
	overPlanBudget = planGate{gate{"failed", "failure", 1}, "success", "**Over budget: an infrastructure estimate is USD "}
	// failedPlan is a plan that ended in an error. The report still posts.
	failedPlan = planGate{gate{"failed", "neutral", 3}, "failed", "**No infrastructure estimate: the plan ended in an error, so it holds nothing to price, as the job log says.**"}
	// withinPlanBudget is the golden plan against USD 5000: neutral, as the
	// job's own figures are no proof, and the pipeline shows no warning.
	withinPlanBudget = planGate{gate{"success", "neutral", 0}, "success", "**Within budget, by the job's own figures: an infrastructure estimate is USD "}
)

// infrastructurePricedWithNoAgent runs the template with COSTROID_AGENT none
// on a merge request with no label, across three pushes. The plan's job prices
// the plan and the report posts one note, then edits it: over the budget, then
// with a plan that failed, then within a higher budget. The cloud's key
// reaches the plan's job alone, and no artifact and no log holds the plan.
func infrastructurePricedWithNoAgent(t *testing.T, gitlab *instance, user *client) {
	project := newProject(t, gitlab, user, "infrastructure")
	for name, value := range map[string]string{"AWS_ACCESS_KEY_ID": "test-key-id", "AWS_SECRET_ACCESS_KEY": "test-key-secret"} {
		project.must(http.MethodPost, project.path+"/variables", map[string]any{
			"key": name, "value": value, "masked": true, "protected": false, "environment_scope": "costroid-plan",
		}, nil)
	}
	golden := read(t, "../../internal/infra/estimate/testdata/plans/update/plan.json")
	planned := strings.Replace(golden, "{", `{"variables":{"password":{"value":"`+plannedValue+`"}},`, 1)
	files := []action{
		create(".gitlab-ci.yml", read(t, "testdata/gitlab-ci-infrastructure.yml")),
		create("costroid-gitlab-ci.yml", read(t, "../../recipes/gitlab-ci.yml")),
		create("costroid.yml", infrastructureBudget("50")),
	}
	project.commit("main", "", "Add the pipeline, the prices and the base budget", append(files, bundleFiles(t)...)...)
	head := project.commit(sourceBranch, "main", "Start the change", create("infra/planned.json", planned))
	request := project.openMergeRequest("")

	run := project.awaitPipeline(request, head)
	jobs := project.expectPlanGate(run, overPlanBudget)
	first := project.planNote(request, head, overPlanBudget)
	project.expectKeyInThePlanJobAlone(jobs)
	project.expectNoPlanKept(jobs)
	project.expectClaims(jobs[planJob])

	head = project.commit(sourceBranch, "", "Break the plan", action{Action: "delete", FilePath: "infra/planned.json"}, create("infra/main.tf", "\n"))
	jobs = project.expectPlanGate(project.awaitPipeline(request, head), failedPlan)
	if second := project.planNote(request, head, failedPlan); second.ID != first.ID {
		t.Fatalf("the second push did not edit note %d: it left note %d", first.ID, second.ID)
	}
	project.expectNoPlanKept(jobs)

	project.commit("main", "", "Raise the base budget", update("costroid.yml", infrastructureBudget("5000")))
	head = project.commit(sourceBranch, "", "Mend the plan", create("infra/planned.json", planned))
	project.expectPlanGate(project.awaitPipeline(request, head), withinPlanBudget)
	if third := project.planNote(request, head, withinPlanBudget); third.ID != first.ID {
		t.Fatalf("the third push left note %d beside note %d", third.ID, first.ID)
	}
	project.severalDirectories(request, first.ID, planned)
	project.unitsOfTerragrunt(request, first.ID, planned)
	project.expectMerged(request)
}

// severalDirectories gives the plan's job a matrix of two directories, as the
// guide shows, where the template still names one. Each has a job of its own
// and rows of its own, and one note states both, then one of them and that the
// other has no plan.
func (p *project) severalDirectories(request int, noteID int64, planned string) {
	p.t.Helper()
	pipeline := read(p.t, "testdata/gitlab-ci-infrastructure.yml") + "\ncostroid:terraform:\n  parallel:\n    matrix:\n      - TF_DIRECTORY: [infra, live]\n"
	for _, step := range []struct {
		message, live string
		want          planGate
		says          string
		files         []action
	}{
		{"Plan two directories", "failed", planGate{gate{"failed", "neutral", 3}, "", "**Not decided, because another estimate is missing: an infrastructure estimate is USD "},
			"Another infrastructure estimate: not available for `live` (the plan ended in an error",
			[]action{update(".gitlab-ci.yml", pipeline), create("live/main.tf", "\n")}},
		{"Mend the second", "success", withinPlanBudget, "\n- In `live`, `aws_nat_gateway.main`, ", []action{create("live/planned.json", planned)}},
	} {
		head := p.commit(sourceBranch, "", step.message, step.files...)
		run := p.awaitPipeline(request, head)
		jobs := p.jobs(run)
		if len(jobs) != 3 || jobs[planJob+": [infra]"].Status != "success" || jobs[planJob+": [live]"].Status != step.live {
			p.t.Fatalf("pipeline %d ran %+v, want a plan of infra and a %s one of live", run.ID, jobs, step.live)
		}
		p.expectReport(run, jobs[reportJob], step.want.gate)
		sticky := p.planNote(request, head, step.want)
		if sticky.ID != noteID || !strings.Contains(sticky.Body, step.says) {
			p.t.Fatalf("note %d, want note %d with %q:\n%s", sticky.ID, noteID, step.says, sticky.Body)
		}
	}
}

// unitsOfTerragrunt plans with Terragrunt. The target branch gains a unit after
// the merge request left it, and the note states the two units the merge
// request adds and not that one.
func (p *project) unitsOfTerragrunt(request int, noteID int64, planned string) {
	p.t.Helper()
	unit := func(directory string) []action {
		return []action{create(directory+"/terragrunt.hcl", "\n"), create(directory+"/planned.json", planned)}
	}
	p.commit("main", "", "Add a unit to the target", unit("units/theirs")...)
	pipeline := strings.Replace(read(p.t, "testdata/gitlab-ci-infrastructure.yml"), "  COSTROID_AGENT: none\n", "  COSTROID_AGENT: none\n  COSTROID_PLAN: terragrunt\n", 1)
	head := p.commit(sourceBranch, "", "Plan with Terragrunt", slices.Concat(unit("units/ours"), unit("units/second"), []action{update(".gitlab-ci.yml", pipeline)})...)
	run := p.awaitPipeline(request, head)
	jobs := p.jobs(run)
	if ran := jobs["costroid:terragrunt"]; len(jobs) != 2 || ran.Status != "success" || strings.Contains(p.trace(ran), plannedValue) {
		p.t.Fatalf("pipeline %d ran %+v, want costroid:terragrunt to pass and its log to hold no plan:\n%s", run.ID, jobs, p.trace(ran))
	}
	p.expectReport(run, jobs[reportJob], withinPlanBudget.gate)
	sticky := p.planNote(request, head, withinPlanBudget)
	if sticky.ID != noteID || !strings.Contains(sticky.Body, "units/ours") || !strings.Contains(sticky.Body, "units/second") || strings.Contains(sticky.Body, "units/theirs") {
		p.t.Fatalf("note %d, want note %d with units/ours and units/second alone:\n%s", sticky.ID, noteID, sticky.Body)
	}
}

func infrastructureBudget(usd string) string {
	return fmt.Sprintf("policy:\n  infrastructure_budget:\n    amount: %s\n    currency: USD\n  enforce: true\n", usd)
}

// bundleFiles is a price bundle of the golden plan's one service and region,
// with invented prices, as the files of a commit.
func bundleFiles(t *testing.T) []action {
	t.Helper()
	bundle := os.DirFS(estimatetest.BundleOf(t, []string{"AmazonEC2"}, []string{"eu-central-1"}, nil, nil))
	var files []action
	err := fs.WalkDir(bundle, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(bundle, name)
		files = append(files, action{"create", path.Join("prices", name), base64.StdEncoding.EncodeToString(data), "base64"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// expectPlanGate checks that the plan's job and the report's ran and no other,
// and that both ended as the gate says. It returns them by name.
func (p *project) expectPlanGate(run pipeline, want planGate) map[string]job {
	p.t.Helper()
	jobs := p.jobs(run)
	if len(jobs) != 2 || jobs[planJob].Status != want.plan {
		p.t.Fatalf("pipeline %d ran %+v, want %s to end %s, and %s:\n%s", run.ID, jobs, planJob, want.plan, reportJob, p.trace(jobs[planJob]))
	}
	p.expectReport(run, jobs[reportJob], want.gate)
	return jobs
}

// planNote is the merge request's one note, which must open as the gate says
// and hold nothing of the plan's values.
func (p *project) planNote(request int, head string, want planGate) note {
	p.t.Helper()
	sticky := p.oneNote(request, head, want.gate)
	if !strings.HasPrefix(sticky.Body, marker+"\n"+want.opens) || strings.Contains(sticky.Body, plannedValue) || strings.Contains(sticky.Body, "No agent run") {
		p.t.Fatalf("note %d does not open with %q, or says too much:\n%s", sticky.ID, want.opens, sticky.Body)
	}
	return sticky
}

// expectKeyInThePlanJobAlone reads what the install step of each job said.
func (p *project) expectKeyInThePlanJobAlone(jobs map[string]job) {
	p.t.Helper()
	for name, want := range map[string]string{planJob: "\ncloud key: held\n", reportJob: "\ncloud key:\n"} {
		if trace := p.trace(jobs[name]); !strings.Contains(plain(trace), want) {
			p.t.Errorf("%s does not say %q:\n%s", name, want, trace)
		}
	}
}

// expectClaims reads the ID token of the plan's job, as the cloud that trades
// it for a role does: docs/gitlab-infrastructure.md gives this subject and
// this audience for a role's trust.
func (p *project) expectClaims(ran job) {
	p.t.Helper()
	trace := p.trace(ran)
	for _, claim := range []string{
		`"sub":"project_path:maintainer/infrastructure:ref_type:branch:ref:` + sourceBranch + `"`,
		`"aud":"http://127.0.0.1"`, `"iss":"http://127.0.0.1"`,
	} {
		if !strings.Contains(trace, claim) {
			p.t.Errorf("the job's ID token does not hold %s:\n%s", claim, trace)
		}
	}
}

// expectNoPlanKept is expectNoPlanKeptBy for the template's own plan job.
func (p *project) expectNoPlanKept(jobs map[string]job) {
	p.t.Helper()
	p.expectNoPlanKeptBy(jobs, planJob)
}

// expectNoPlanKeptBy downloads every artifact of a job that a member can, and
// reads the log of each. The job keeps the rows and Costroid's two notes and no
// other file.
func (p *project) expectNoPlanKeptBy(jobs map[string]job, pricing string) {
	p.t.Helper()
	for name, ran := range jobs {
		if trace := p.trace(ran); strings.Contains(trace, plannedValue) {
			p.t.Errorf("the log of %s shows the plan:\n%s", name, trace)
		}
	}
	var archive string
	p.must(http.MethodGet, fmt.Sprintf("%s/jobs/%d/artifacts", p.path, jobs[pricing].ID), nil, &archive)
	reader, err := zip.NewReader(bytes.NewReader([]byte(archive)), int64(len(archive)))
	if err != nil {
		p.t.Fatal(err)
	}
	for _, file := range reader.File {
		if !slices.Contains([]string{"costroid-rows.jsonl", "costroid-rows.infrastructure.json", "costroid-rows.opportunities.json"}, file.Name) {
			p.t.Errorf("%s keeps %s", pricing, file.Name)
		}
		opened, err := file.Open()
		if err != nil {
			p.t.Fatal(err)
		}
		data, err := io.ReadAll(opened)
		if err != nil {
			p.t.Fatal(err)
		}
		if bytes.Contains(data, []byte(plannedValue)) || bytes.Contains(data, []byte(`"resource_changes"`)) {
			p.t.Errorf("the artifact %s holds the plan:\n%s", file.Name, data)
		}
	}
	if len(reader.File) == 0 {
		p.t.Errorf("%s keeps nothing", pricing)
	}
}
