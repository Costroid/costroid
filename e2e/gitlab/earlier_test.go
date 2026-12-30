//go:build gitlab

package gitlab

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// earlierRunsCounted runs the template on two merge requests of one project,
// each push a run of its own of the recorded USD 0.0391529. The report knows
// the runs before its own from the notes alone: the second run breaks the merge
// request's budget, the third, on another merge request, the month's, and the
// last one finds the runs of the merge request that merged, and five in all.
func earlierRunsCounted(t *testing.T, gitlab *instance, user *client) {
	project := newProject(t, gitlab, user, "earlier")
	budgets := func(month, request, more string) string {
		return fmt.Sprintf("policy:\n  monthly_budget_usd: %s\n  pr_budget_usd: %s\n  enforce: true\n%s", month, request, more)
	}
	project.commit("main", "", "Add the pipeline and the budgets",
		create(".gitlab-ci.yml", read(t, "testdata/gitlab-ci-earlier.yml")),
		create("costroid-gitlab-ci.yml", read(t, "../../recipes/gitlab-ci.yml")),
		create("costroid.yml", budgets("0.1", "0.07", "")),
		create("recorded-rows.jsonl", read(t, "../../cmd/costroid/demo/rows.jsonl")))
	expect := func(request int, head string, want gate, said ...string) {
		t.Helper()
		project.expectGate(project.awaitPipeline(request, head), want)
		sticky := project.stickyNote(request, head, want)
		for _, words := range said {
			if !strings.Contains(sticky.Body, words) {
				t.Errorf("no %q in note %d:\n%s", words, sticky.ID, sticky.Body)
			}
		}
	}

	head := project.commit(sourceBranch, "main", "Start the change", create("change.txt", "one\n"))
	first := project.openMergeRequest(agentLabel)
	expect(first, head, withinBudget, "this month's runs on merge requests (UTC)", "from 1 report")
	head = project.commit(sourceBranch, "", "Change it again", update("change.txt", "two\n"))
	expect(first, head, overBudget, "from 2 reports", "over the USD 0.07 merge request budget")

	project.commit("other", "main", "Start another change", create("other.txt", "one\n"))
	var second struct {
		IID int    `json:"iid"`
		SHA string `json:"sha"`
	}
	project.must(http.MethodPost, project.path+"/merge_requests", map[string]any{
		"source_branch": "other", "target_branch": "main", "title": "Another change", "labels": agentLabel,
	}, &second)
	expect(second.IID, second.SHA, overBudget, "over the USD 0.10 monthly budget")

	project.commit("main", "", "Raise the budgets, and compare each run with earlier ones", update("costroid.yml", budgets("9", "9", "  max_p95_factor: 2\n")))
	head = project.commit(sourceBranch, "", "Change it a third time", update("change.txt", "three\n"))
	expect(first, head, withinBudget, "from 3 reports")
	project.expectMerged(first)
	head = project.commit("other", "", "Go on with the other change", update("other.txt", "two\n"))
	expect(second.IID, head, withinBudget, "the P95 limit needs 20 earlier runs of this agent and 3 reached the check", "USD 0.1957645 at list (every basis together) over this month's runs")
}

// crossingReportsStayListed has three reports at a time on one merge request.
// GitLab lets the later write replace the earlier one, and the note still lists
// all sixteen runs.
func crossingReportsStayListed(t *testing.T, gitlab *instance, user *client) {
	project := newProject(t, gitlab, user, "crossing")
	project.commit("main", "", "Add the pipeline and the budget",
		create(".gitlab-ci.yml", read(t, "testdata/gitlab-ci-crossing.yml")),
		create("costroid-gitlab-ci.yml", read(t, "../../recipes/gitlab-ci.yml")),
		create("costroid.yml", budget("9")),
		create("recorded-rows.jsonl", read(t, "../../cmd/costroid/demo/rows.jsonl")))
	head := project.commit(sourceBranch, "main", "Start the change", create("change.txt", "one\n"))
	request := project.openMergeRequest(agentLabel)
	run := project.awaitPipeline(request, head)
	trace := project.trace(project.jobs(run)[reportJob])
	if strings.Contains(trace, "later reports can miss this run") {
		t.Errorf("a report did not keep its run listed:\n%s", trace)
	}
	sticky := project.stickyNote(request, head, withinBudget)
	if listed := strings.Count(sticky.Body[strings.LastIndex(sticky.Body, "costroid:runs"):], "rows_sha256"); listed != 16 {
		t.Errorf("note %d lists %d runs, want 16:\n%s\n%s", sticky.ID, listed, sticky.Body, trace)
	}
	if !strings.Contains(sticky.Body, "from 16 reports") {
		t.Errorf("no total from 16 reports in note %d:\n%s", sticky.ID, sticky.Body)
	}
}
