//go:build gitlab

package gitlab

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const ownPlanJob = "costroid:own"

// planOfTheTeamsJobPriced runs the template where a job of the team's own
// makes the plan and shows it for Costroid's, which gets the JSON though
// nobody can download it, and one note states the figure. Then the team's job
// fails, and the note says that there is no estimate. Last, the change leaves
// nothing to plan.
func planOfTheTeamsJobPriced(t *testing.T, gitlab *instance, user *client) {
	project := newProject(t, gitlab, user, "own-plan")
	for name, value := range map[string]string{"AWS_ACCESS_KEY_ID": "test-key-id", "AWS_SECRET_ACCESS_KEY": "test-key-secret"} {
		project.must(http.MethodPost, project.path+"/variables", map[string]any{
			"key": name, "value": value, "masked": true, "protected": false, "environment_scope": "*",
		}, nil)
	}
	golden := read(t, "../../internal/infra/estimate/testdata/plans/update/plan.json")
	planned := strings.Replace(golden, "{", `{"variables":{"password":{"value":"`+plannedValue+`"}},`, 1)
	pipeline := read(t, "testdata/gitlab-ci-own-plan.yml")
	project.commit("main", "", "Add the pipeline, the prices and the base budget", append([]action{
		create(".gitlab-ci.yml", pipeline),
		create("costroid-gitlab-ci.yml", read(t, "../../recipes/gitlab-ci.yml")),
		create("costroid.yml", infrastructureBudget("50")),
	}, bundleFiles(t)...)...)

	head := project.commit(sourceBranch, "main", "Start the change", create("infra/planned.json", planned))
	request := project.openMergeRequest("")
	run := project.awaitPipeline(request, head)
	jobs := project.jobs(run)
	if len(jobs) != 3 || jobs["plan"].Status != "success" || jobs[ownPlanJob].Status != "success" {
		t.Fatalf("pipeline %d ran %+v, want the team's plan, %s and %s:\n%s", run.ID, jobs, ownPlanJob, reportJob, project.trace(jobs[ownPlanJob]))
	}
	project.expectReport(run, jobs[reportJob], overPlanBudget.gate)
	first := project.planNote(request, head, overPlanBudget)
	for _, path := range []string{"", "/.costroid-plans/infra/plan.cache.json"} {
		if code, body := project.call(http.MethodGet, fmt.Sprintf("%s/jobs/%d/artifacts%s", project.path, jobs["plan"].ID, path), nil, new(string)); code != http.StatusForbidden && code != http.StatusNotFound {
			t.Errorf("GitLab answers %d for the plan's artifact%s, and nobody may read it: %s", code, path, body)
		}
	}
	project.expectNoPlanKeptBy(jobs, ownPlanJob)

	head = project.commit(sourceBranch, "", "Break the plan", action{Action: "delete", FilePath: "infra/planned.json"}, create("infra/main.tf", "\n"))
	run = project.awaitPipeline(request, head)
	jobs = project.jobs(run)
	if len(jobs) != 3 || jobs["plan"].Status != "failed" || jobs[ownPlanJob].Status != "success" || !strings.Contains(project.trace(jobs[ownPlanJob]), "costroid: there is no infra/plan.cache here") {
		t.Fatalf("pipeline %d ran %+v, want the team's plan to fail and %s to say that it is missing:\n%s", run.ID, jobs, ownPlanJob, project.trace(jobs[ownPlanJob]))
	}
	noPlan := planGate{gate{"failed", "neutral", 3}, "", "**No infrastructure estimate: the step before it failed or did not run"}
	project.expectReport(run, jobs[reportJob], noPlan.gate)
	if second := project.planNote(request, head, noPlan); second.ID != first.ID {
		t.Fatalf("the second push did not edit note %d: it left note %d", first.ID, second.ID)
	}

	// The team's job runs on a change of its directory alone.
	unchanged := strings.Replace(pipeline, "merge_request_event\"\n", "merge_request_event\"\n      changes: [elsewhere/**/*]\n", 1) +
		"  rules:\n    - if: $CI_PIPELINE_SOURCE != \"merge_request_event\"\n      when: never\n    - variables:\n        PLAN_FILES: \"\"\n"
	head = project.commit(sourceBranch, "", "Leave nothing to plan", update(".gitlab-ci.yml", unchanged))
	run = project.awaitPipeline(request, head)
	jobs = project.jobs(run)
	if len(jobs) != 2 || jobs[ownPlanJob].Status != "success" {
		t.Fatalf("pipeline %d ran %+v, want %s and %s alone:\n%s", run.ID, jobs, ownPlanJob, reportJob, project.trace(jobs[ownPlanJob]))
	}
	if trace := project.trace(jobs[reportJob]); run.Status != "success" {
		t.Fatalf("pipeline %d ended %s where there is nothing to plan:\n%s", run.ID, run.Status, trace)
	}
	project.expectMerged(request)
}
