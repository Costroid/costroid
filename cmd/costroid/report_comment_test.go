package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const (
	pushedCommit  = "4444444444444444444444444444444444444444"
	defaultCommit = "5555555555555555555555555555555555555555"
)

// writtenEvent is what GitHub writes to the event file when person writes on
// pull request 7, whose head is headCommit at that moment. A comment under a
// pull request names no head at all.
func writtenEvent(t *testing.T, name, person string) string {
	t.Helper()
	pull := map[string]any{"number": 7, "body": "Adds a queue.", "head": map[string]any{"sha": headCommit}, "base": map[string]string{"sha": baseCommit, "ref": "release"}}
	event := map[string]any{
		"action": "created", "sender": map[string]string{"login": person},
		"repository": map[string]any{"full_name": scmtest.Repository, "default_branch": "main"},
	}
	switch name {
	case "issue_comment":
		event["issue"] = map[string]any{"number": 7, "body": "Adds a queue.", "pull_request": map[string]string{"url": "https://api.github.com/repos/example/widgets/pulls/7"}}
		event["comment"] = map[string]any{"body": "@claude add a test", "user": map[string]string{"login": person}}
	case "issues":
		event["issue"] = map[string]any{"number": 8}
	default:
		event["pull_request"] = pull
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

// writtenEnvironment is the job a comment on pull request 7 starts. The agent
// has pushed since, so the head is pushedCommit now. costroid.yml on the
// default branch holds a run to less than the recorded rows cost, and the one
// on the branch the pull request merges into holds it to nothing.
func writtenEnvironment(t *testing.T, name, person string) *scmtest.Stub {
	t.Helper()
	stub := reportEnvironment(t, writtenEvent(t, name, person))
	t.Setenv("GITHUB_EVENT_NAME", name)
	t.Setenv("GITHUB_SHA", defaultCommit)
	stub.Head, stub.HeadBranch, stub.HeadRepository, stub.BaseBranch = pushedCommit, "queue", scmtest.Repository, "release"
	stub.Permission = "write"
	stub.Branches["main"], stub.Branches["release"], stub.Branches["queue"] = defaultCommit, baseCommit, pushedCommit
	stub.FilesAt[defaultCommit] = map[string]string{"costroid.yml": "policy:\n  run_budget_usd: 0.0001\n"}
	stub.FilesAt[baseCommit] = map[string]string{"costroid.yml": "policy:\n  run_budget_usd: 900\n"}
	stub.FilesAt[pushedCommit] = map[string]string{"costroid.yml": "policy:\n  run_budget_usd: 900\n"}
	return stub
}

// A run that a person starts by writing on a pull request posts on the head
// the pull request has when the report is made, under the default branch's
// limits.
func TestReportPostsForARunACommentStarted(t *testing.T) {
	for _, name := range []string{"issue_comment", "pull_request_review_comment", "pull_request_review"} {
		t.Run(name, func(t *testing.T) {
			stub := writtenEnvironment(t, name, "dana")
			code, _, stderr := execute(t, "report", "--rows", realRows, "--agent-result", "success")
			if code != 0 || len(stub.Checks) != 1 || len(stub.Comments) != 1 {
				t.Fatalf("exit %d, %d checks, %d comments: %s", code, len(stub.Checks), len(stub.Comments), stderr)
			}
			if head := stub.Checks[0].HeadSHA; head != pushedCommit {
				t.Errorf("the check is on %s, not on the head the agent pushed", head)
			}
			if body := stub.Comments[0].Body; !strings.Contains(body, "0.0001") || strings.Contains(body, "900") {
				t.Errorf("the limit is not the default branch's:\n%s", body)
			}
			if asked := strings.Join(stub.Requests, "\n"); !strings.Contains(asked, "/collaborators/dana/permission") {
				t.Errorf("nobody asked whether dana may write:\n%s", asked)
			}
		})
	}
}

// Nothing is posted for a person who may not write, for one whose role cannot
// be read, on an issue, and for a comment that started no agent.
func TestReportOnACommentPostsNothing(t *testing.T) {
	none := filepath.Join(t.TempDir(), "rows.jsonl")
	for _, test := range []struct {
		label, event, rows, result string
		set                        func(*scmtest.Stub)
		says                       string
		quiet                      bool
	}{
		{label: "a stranger", event: "issue_comment", rows: realRows, set: func(s *scmtest.Stub) { s.Permission = "read" }, says: "dana may not write to this repository, and a run counts only when a person who may starts it"},
		{label: "no role", event: "issue_comment", rows: realRows, set: func(s *scmtest.Stub) { s.Fail["GET /repos/example/widgets/collaborators/"] = http.StatusNotFound }, says: "whether dana may write to the repository could not be read"},
		{label: "no pull request", event: "issue_comment", rows: realRows, set: func(s *scmtest.Stub) { s.Fail["GET /repos/example/widgets/pulls/7"] = http.StatusBadGateway }, says: "read the pull request"},
		{label: "a review on a fork", event: "pull_request_review", rows: realRows, set: func(s *scmtest.Stub) { s.HeadRepository = "mallory/widgets" }, says: "a review on a fork's pull request runs with a read-only token"},
		{label: "a fork at our branch's head", event: "issue_comment", rows: realRows, set: func(s *scmtest.Stub) { s.HeadRepository = "mallory/widgets" }, says: "the head commit is the head of a branch of this repository"},
		{label: "no agent", event: "issue_comment", rows: none, result: "success", says: "the run left no rows, so the check and the comment on the pull request stay as they are", quiet: true},
		{label: "a skipped agent", event: "issue_comment", rows: none, result: "skipped", says: "the run left no rows", quiet: true},
	} {
		t.Run(test.label, func(t *testing.T) {
			stub := writtenEnvironment(t, test.event, "dana")
			if test.set != nil {
				test.set(stub)
			}
			outputs, _ := stepFiles(t)
			code, _, stderr := execute(t, "report", "--rows", test.rows, "--agent-result", test.result)
			if code != 0 || len(stub.Writes()) != 0 || !strings.Contains(stderr, "costroid: not posted: "+test.says) {
				t.Errorf("exit %d, writes %v: %s", code, stub.Writes(), stderr)
			}
			if test.quiet {
				if written := readFile(t, outputs); written != "" || len(stub.Requests) != 0 {
					t.Errorf("a comment that starts no agent leaves outputs %q and asks %v", written, stub.Requests)
				}
			}
		})
	}
	t.Run("an issue", func(t *testing.T) {
		stub := reportEnvironment(t, strings.Replace(writtenEvent(t, "issue_comment", "dana"), `"pull_request"`, `"other"`, 1))
		t.Setenv("GITHUB_EVENT_NAME", "issue_comment")
		if code, _, stderr := execute(t, "report", "--rows", realRows); code != 0 || len(stub.Requests) != 0 || !strings.Contains(stderr, "costroid: not posted: the comment is on an issue, and report posts on a pull request") {
			t.Errorf("exit %d, requests %v: %s", code, stub.Requests, stderr)
		}
	})
}

// A fork's pull request is reported when a person who may write comments under
// it: that event runs with this repository's token.
func TestReportPostsForACommentOnAForksPullRequest(t *testing.T) {
	stub := writtenEnvironment(t, "issue_comment", "dana")
	stub.HeadRepository = "mallory/widgets"
	delete(stub.Branches, "queue")
	code, _, stderr := execute(t, "report", "--rows", realRows)
	if code != 0 || len(stub.Checks) != 1 || stub.Checks[0].HeadSHA != pushedCommit {
		t.Errorf("exit %d, checks %+v: %s", code, stub.Checks, stderr)
	}
}

// An agent that ended in an error cost something it may not have stated, so
// its empty rows are posted, as on a push.
func TestReportPostsARunThatStatesWhyItHasNoFigures(t *testing.T) {
	stub := writtenEnvironment(t, "issue_comment", "dana")
	rows := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(rows, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	writeFile(t, runResultPath(rows), `{"run_reason":"agent_error","agent_error":{"class":"billing"}}`)
	if code, _, stderr := execute(t, "report", "--rows", rows, "--agent-result", "failure"); code != 0 || len(stub.Comments) != 1 {
		t.Errorf("exit %d, %d comments: %s", code, len(stub.Comments), stderr)
	}
}
