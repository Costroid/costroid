package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const (
	// runLimit is a budget the recorded run goes over and its first requests
	// do not, and planLimit one the plan goes over.
	runLimit  = "policy:\n  enforce: true\n  run_budget_usd: 0.001\n"
	planLimit = "policy:\n  enforce: true\n  run_budget_usd: 5\n  infrastructure_budget:\n    amount: \"50\"\n    currency: USD\n"
	planCost  = "Infrastructure, estimated: USD 91.68 for 2026-12, as [an earlier report](https://github.com/example/widgets/runs/"
)

// reportedCommit is a pull request whose newest commit has a report already:
// of an agent's run and of a plan that costs USD 91.68 a month. The stub then
// answers the job that a comment starts on the same commit.
func reportedCommit(t *testing.T, settings string) *reviewedRepository {
	t.Helper()
	inPullRequest(t)
	directory := agentAndPlan(t, projectPlan(t))
	repository := &reviewedRepository{Stub: writtenEnvironment(t, "issue_comment", "dana")}
	server := httptest.NewServer(repository)
	t.Cleanup(server.Close)
	t.Setenv("GITHUB_API_URL", server.URL)
	repository.Author = pullAuthor
	repository.FilesAt[defaultCommit] = map[string]string{"costroid.yml": settings}
	if code, _, stderr := execute(t, "report", "--rows", directory, "--agent-result", "success", "--plan-result", "success"); code != 0 || len(repository.Checks) != 1 {
		t.Fatalf("exit %d, %d checks: %s", code, len(repository.Checks), stderr)
	}
	return repository
}

// cheapRun is the rows of a run within runLimit: the first request of the
// recorded one.
func cheapRun(t *testing.T) string {
	t.Helper()
	rows := filepath.Join(t.TempDir(), defaultRowsFile)
	first, _, _ := strings.Cut(readFile(t, realRows), "\n")
	writeFile(t, rows, first+"\n")
	return rows
}

// commentRun reports a cheap run that a comment started, and gives the check
// it posts, the object the check holds and what a person reads of the comment.
func commentRun(t *testing.T, repository *reviewedRepository, args ...string) (check scmtest.Check, block comment.Block, body string) {
	t.Helper()
	before := len(repository.Checks)
	code, _, stderr := execute(t, append([]string{"report", "--rows", cheapRun(t), "--agent-result", "success"}, args...)...)
	if code != 0 || len(repository.Checks) != before+1 {
		t.Fatalf("exit %d, %d checks: %s", code, len(repository.Checks), stderr)
	}
	check = repository.Checks[before]
	if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(check.Text, "```json\n"), "\n```")), &block); err != nil {
		t.Fatal(err)
	}
	body, _, _ = strings.Cut(repository.Comments[0].Body, "<summary>Machine")
	return check, block, body
}

// TestACheapCommentDoesNotClearAFailedCheck fails a commit, and then runs a
// cheap agent on it twice from a comment. The check stays red until a reviewer
// approves the commit or a push makes a new one.
func TestACheapCommentDoesNotClearAFailedCheck(t *testing.T) {
	repository := reportedCommit(t, runLimit)
	failed := repository.Checks[0]
	if failed.Conclusion != policy.Failure {
		t.Fatalf("the first run concludes %s", failed.Conclusion)
	}
	const names = "[An earlier report](https://github.com/example/widgets/runs/1001) on this commit failed on the run budget."
	for range 2 {
		check, block, body := commentRun(t, repository, "--plan-result", "skipped")
		if check.Conclusion != policy.Failure || !strings.HasPrefix(check.Title, "Failed by an earlier report on this commit: this run cost USD ") || !strings.Contains(body, names) {
			t.Errorf("the check concludes %s, %q:\n%s", check.Conclusion, check.Title, body)
		}
		if block.Earlier == nil || block.Earlier.FailedCheckRunID != failed.ID || block.Earlier.EstimatesCheckRunID != failed.ID {
			t.Errorf("the object names %+v, and the first check is %d", block.Earlier, failed.ID)
		}
	}

	repository.Reviews = []map[string]any{review(31, approver, "APPROVED", pushedCommit, time.Now().Add(-time.Hour))}
	check, _, _ := commentRun(t, repository, "--plan-result", "skipped")
	if check.Conclusion != policy.Neutral || !strings.Contains(check.Title, ", approved by "+approver+": ") {
		t.Errorf("an approved commit concludes %s, %q", check.Conclusion, check.Title)
	}
	repository.Reviews = nil
	if check, _, _ = commentRun(t, repository, "--plan-result", "skipped"); check.Conclusion != policy.Failure {
		t.Errorf("a commit whose approval is gone concludes %s", check.Conclusion)
	}

	const next = "6666666666666666666666666666666666666666"
	repository.Head, repository.Branches["queue"] = next, next
	check, block, body := commentRun(t, repository, "--plan-result", "skipped")
	if check.HeadSHA != next || check.Conclusion != policy.Neutral || block.Earlier != nil || strings.Contains(body, "91.68") {
		t.Errorf("the next commit concludes %s and names %+v:\n%s", check.Conclusion, block.Earlier, body)
	}
}

// TestAPushIsJudgedByItself reports the push's run again on a commit that
// failed: that run is the commit's own, and no person's words started it.
func TestAPushIsJudgedByItself(t *testing.T) {
	repository := reportedCommit(t, runLimit)
	setEvent(t, "pull_request", pullEvent(pushedCommit))
	repository.FilesAt[baseCommit] = map[string]string{"costroid.yml": runLimit}
	if check, block, _ := commentRun(t, repository); check.HeadSHA != pushedCommit || check.Conclusion != policy.Neutral || block.Earlier != nil {
		t.Errorf("the check on %s concludes %s and names %+v", check.HeadSHA, check.Conclusion, block.Earlier)
	}
}

// TestACommentKeepsTheEstimateOfItsCommit runs an agent from a comment, which
// makes no plan. The estimate stands with the verdict it had, and a plan that
// ran and failed is no reason to state an old one.
func TestACommentKeepsTheEstimateOfItsCommit(t *testing.T) {
	repository := reportedCommit(t, planLimit)
	for name, args := range map[string][]string{"a plan job that was skipped": {"--plan-result", "skipped"}, "a workflow with no plan": nil} {
		check, block, body := commentRun(t, repository, args...)
		if check.Conclusion != policy.Failure || !strings.HasPrefix(check.Title, "Over budget: an infrastructure estimate is USD 91.68 for 2026-12, over the USD 50.00 infrastructure budget.") {
			t.Errorf("%s: the check concludes %s, %q", name, check.Conclusion, check.Title)
		}
		if !strings.Contains(body, planCost+"1001) on the same commit states it.") || len(block.Estimates) != 1 || block.Estimates[0].ListCost != "91.68" {
			t.Errorf("%s: the object holds %+v, and the comment says\n%s", name, block.Estimates, body)
		}
		if first := repository.Checks[0].ID; block.Earlier == nil || block.Earlier.FailedCheckRunID != first || strings.Contains(body, "An earlier report](") {
			t.Errorf("%s: the object names %+v, and the first check is the one the estimate failed:\n%s", name, block.Earlier, body)
		}
	}
	check, block, body := commentRun(t, repository, "--plan-result", "failure")
	if check.Conclusion != policy.Failure || strings.Contains(body, planCost) || block.Earlier == nil || block.Earlier.EstimatesCheckRunID != 0 || !strings.Contains(body, "the plan ended in an error") {
		t.Errorf("beside a plan that failed, the check concludes %s and names %+v:\n%s", check.Conclusion, block.Earlier, body)
	}
}

// TestACommentKeepsWhatTheMergeReads reports a plan that acts on an
// opportunity, and then two runs that a comment starts. costroid merged reads
// the comment that stands at the merge, so that one has to name it too.
func TestACommentKeepsWhatTheMergeReads(t *testing.T) {
	inPullRequest(t)
	directory := agentAndPlan(t, projectPlan(t))
	note, err := ledgerNote(opportunity.Ended).Encode()
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, opportunityNotePath(filepath.Join(directory, planFile)), note)
	stub := writtenEnvironment(t, "issue_comment", "dana")
	stub.SetPrivate(true)
	stub.FilesAt[defaultCommit] = map[string]string{"costroid.yml": planLimit}
	withPlatform(t, newMatcher(t, http.StatusOK, ledgerMatches))
	if code, _, stderr := execute(t, "report", "--rows", directory, "--agent-result", "success", "--plan-result", "success"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	named := func() []string { return opportunity.Reported(stub.Comments[0].Body, comment.Marker, pushedCommit) }
	if got := named(); !slices.Equal(got, []string{"opp-1"}) {
		t.Fatalf("the push's report names %q", got)
	}
	repository := &reviewedRepository{Stub: stub}
	for range 2 {
		_, block, body := commentRun(t, repository, "--plan-result", "skipped")
		if got := named(); !slices.Equal(got, []string{"opp-1"}) || block.Opportunities != nil || !strings.Contains(body, "The change acts on 1 opportunity of Costroid Platform, which that report names.") {
			t.Errorf("a comment's run names %q, and its object %+v:\n%s", got, block.Opportunities, body)
		}
	}
	if commentRun(t, repository, "--plan-result", "failure"); named() != nil {
		t.Errorf("beside a plan that failed, the comment names %q", named())
	}
}

// TestNothingIsPostedWhenAnEarlierCheckCannotBeRead leaves the check that
// stands in its place, whether GitHub does not answer or the newest check holds
// an object this release cannot read.
func TestNothingIsPostedWhenAnEarlierCheckCannotBeRead(t *testing.T) {
	for name, spoil := range map[string]func(*scmtest.Stub){
		"no answer": func(s *scmtest.Stub) {
			s.Fail["GET /repos/example/widgets/commits/"+pushedCommit+"/check-runs"] = http.StatusBadGateway
		},
		"another's release": func(s *scmtest.Stub) {
			s.Checks[0].Text = strings.Replace(s.Checks[0].Text, "costroid.result/0.", "costroid.result/9.", 1)
		},
	} {
		repository := reportedCommit(t, runLimit)
		spoil(repository.Stub)
		code, _, stderr := execute(t, "report", "--rows", cheapRun(t), "--agent-result", "success")
		if code != 0 || len(repository.Checks) != 1 || !strings.Contains(stderr, "costroid: not posted: what an earlier report said of this commit could not be read: ") {
			t.Errorf("%s: exit %d, %d checks: %s", name, code, len(repository.Checks), stderr)
		}
	}
}
