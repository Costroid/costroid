//go:build gitlab

package gitlab

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const mergedJob = "costroid:merged"

// mergeStated merges a merge request in each way a project can, and reads what
// costroid merged states of it from the job of the push that follows: one fact
// under the merge request's number, whose commit is the pushed one, which the
// job's ID token names beside the protected branch. Then it closes a merge
// request, and the job of a schedule states its closure. The template's own job,
// which sends, says that a self-managed GitLab is not bound, and its warning
// fails no pipeline.
func mergeStated(t *testing.T, gitlab *instance, user *client) {
	project := newProject(t, gitlab, user, "merges")
	project.must(http.MethodPut, project.path, map[string]any{"only_allow_merge_if_pipeline_succeeds": false}, nil)
	first := project.commit("main", "", "Add the pipeline",
		create(".gitlab-ci.yml", read(t, "testdata/gitlab-ci-merged.yml")),
		create("costroid-gitlab-ci.yml", read(t, "../../recipes/gitlab-ci.yml")))
	if log := project.mergedLog(first, "push"); !strings.Contains(log, "costroid: the push to "+first+" closed no merge request, so no merge fact was sent") {
		t.Errorf("the push that merged nothing:\n%s", log)
	}
	for number, way := range []struct {
		name, method string
		squash       bool
	}{
		{"a merge commit", "merge", false},
		{"a squash and a merge commit", "merge", true},
		{"a fast-forward", "ff", false},
		{"a squash and a fast-forward", "ff", true},
	} {
		t.Run(way.name, func(t *testing.T) {
			project := *project
			project.client, project.t = project.client.in(t), t
			project.must(http.MethodPut, project.path, map[string]any{"merge_method": way.method, "squash_option": "default_off"}, nil)
			branch := fmt.Sprintf("change-%d", number+1)
			project.commit(branch, "main", "Start the change", create(branch+".txt", "one\n"))
			head := project.commit(branch, "", "Go on with the change", update(branch+".txt", "two\n"))
			merged := project.merge(branch, head, way.squash)

			log := project.mergedLog(merged.commit(), "push")
			for _, want := range []string{
				fmt.Sprintf(`"merge_id":"gitlab-%s-%d","document":{"repo":"127.0.0.1/maintainer/merges","pull_request":%d,"merged_at":"%sZ","merge_commit_sha":"%s"}`,
					strings.TrimPrefix(project.path, "/projects/"), merged.IID, merged.IID, merged.MergedAt[:19], merged.commit()),
				// The sweep states the merges before this one again.
				fmt.Sprintf("costroid: --dry-run printed %d merge facts and sent none", number+1),
				`"aud":"https://platform.example/tenants/a-tenant/rows"`, `"sha":"` + merged.commit() + `"`,
				`"pipeline_source":"push"`, `"ref_type":"branch"`, `"ref_path":"refs/heads/main"`, `"ref_protected":"true"`,
			} {
				if !strings.Contains(log, want) {
					t.Errorf("the job's log lacks %s:\n%s", want, log)
				}
			}
		})
	}

	project.commit("dropped", "main", "Start a change nobody wants", create("dropped.txt", "one\n"))
	var closed struct {
		IID      int    `json:"iid"`
		ClosedAt string `json:"closed_at"`
	}
	project.must(http.MethodPost, project.path+"/merge_requests", map[string]any{"source_branch": "dropped", "target_branch": "main", "title": "Drop"}, &closed)
	project.must(http.MethodPut, fmt.Sprintf("%s/merge_requests/%d", project.path, closed.IID), map[string]any{"state_event": "close"}, &closed)
	var schedule struct {
		ID int `json:"id"`
	}
	project.must(http.MethodPost, project.path+"/pipeline_schedules", map[string]any{"description": "Daily", "ref": "refs/heads/main", "cron": "17 3 * * *"}, &schedule)
	project.must(http.MethodPost, fmt.Sprintf("%s/pipeline_schedules/%d/play", project.path, schedule.ID), nil, nil)
	log := project.mergedLog("", "schedule")
	for _, want := range []string{
		"costroid: --dry-run printed 4 merge facts and sent none",
		fmt.Sprintf(`"closure_id":"gitlab-%s-%d","document":{"repo":"127.0.0.1/maintainer/merges","pull_request":%d,"closed_at":"%sZ"}`,
			strings.TrimPrefix(project.path, "/projects/"), closed.IID, closed.IID, closed.ClosedAt[:19]),
		"costroid: --dry-run printed 1 closures and sent none",
		`"pipeline_source":"schedule"`, `"ref_protected":"true"`,
	} {
		if !strings.Contains(log, want) {
			t.Errorf("the log of the schedule's job lacks %s:\n%s", want, log)
		}
	}
}

// mergedRequest is what GitLab states of a merge request once it merged.
type mergedRequest struct {
	IID      int    `json:"iid"`
	State    string `json:"state"`
	MergedAt string `json:"merged_at"`
	Merge    string `json:"merge_commit_sha"`
	Squash   string `json:"squash_commit_sha"`
	Head     string `json:"sha"`
}

func (m mergedRequest) commit() string {
	return slices.DeleteFunc([]string{m.Merge, m.Squash, m.Head}, func(sha string) bool { return sha == "" })[0]
}

// merge opens a merge request for branch and merges it once GitLab can.
func (p *project) merge(branch, head string, squash bool) mergedRequest {
	p.t.Helper()
	var opened mergedRequest
	p.must(http.MethodPost, p.path+"/merge_requests", map[string]any{"source_branch": branch, "target_branch": "main", "title": "Change"}, &opened)
	path := fmt.Sprintf("%s/merge_requests/%d", p.path, opened.IID)
	await(p.t, "the merge of "+branch, p.until, func() (bool, string) {
		status, said := p.call(http.MethodPut, path+"/merge", map[string]any{"sha": head, "squash": squash}, nil)
		return status == http.StatusOK, fmt.Sprintf("status %d: %s", status, said)
	})
	var merged mergedRequest
	p.must(http.MethodGet, path, nil, &merged)
	if merged.State != "merged" {
		p.t.Fatalf("the merge request is %+v after the merge", merged)
	}
	p.t.Logf("GitLab states %+v", merged)
	return merged
}

// mergedLog waits for the pipeline of source on main, at sha where one is
// named, checks that the template's own job warned and failed nothing, and
// returns the log of the job that prints what merged would send.
func (p *project) mergedLog(sha, source string) string {
	p.t.Helper()
	var run pipeline
	await(p.t, "the pipeline of the "+source+" "+sha, p.until, func() (bool, string) {
		var pipelines []pipeline
		p.must(http.MethodGet, p.path+"/pipelines?ref=main&source="+source+"&sha="+sha, nil, &pipelines)
		if len(pipelines) == 0 {
			return false, "no pipeline yet"
		}
		run = pipelines[0]
		return slices.Contains([]string{"success", "failed", "canceled", "skipped"}, run.Status), "status " + run.Status
	})
	jobs := p.jobs(run)
	if run.Source != source || run.Status != "success" || len(jobs) != 2 || jobs["merged-dry-run"].Status != "success" {
		p.t.Fatalf("pipeline %+v ran %+v:\n%s", run, jobs, plain(p.trace(jobs["merged-dry-run"])))
	}
	if sent, log := jobs[mergedJob], plain(p.trace(jobs[mergedJob])); sent.Status != "failed" || !strings.Contains(log, `costroid: CI_SERVER_HOST is "127.0.0.1", and Costroid Platform binds a GitLab namespace only on gitlab.com`) {
		p.t.Errorf("%s ended %s:\n%s", mergedJob, sent.Status, log)
	}
	return plain(p.trace(jobs["merged-dry-run"]))
}
