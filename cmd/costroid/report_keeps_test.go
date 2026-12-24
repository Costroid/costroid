package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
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
	setEvent(t, "pull_request", pullEvent(pushedCommit))
	directory := agentAndPlan(t, projectPlan(t))
	repository := &reviewedRepository{Stub: writtenEnvironment(t, "issue_comment", "dana")}
	server := httptest.NewServer(repository)
	t.Cleanup(server.Close)
	t.Setenv("GITHUB_API_URL", server.URL)
	repository.Author = pullAuthor
	repository.Pulls = []scmtest.Pull{{Number: 7, State: "open", HeadSHA: pushedCommit, Commits: []string{pushedCommit}}}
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

	pushOver(repository, agentCommit)
	check, block, body := commentRun(t, repository, "--plan-result", "skipped")
	if check.HeadSHA != agentCommit || check.Conclusion != policy.Neutral || block.Earlier != nil || strings.Contains(body, planCost) {
		t.Errorf("the next commit concludes %s and names %+v:\n%s", check.Conclusion, block.Earlier, body)
	}
}

// TestAPushIsJudgedByItself builds a commit that failed again where the build
// system names no run: a later report is then the build tried again, and no
// person's words started it.
func TestAPushIsJudgedByItself(t *testing.T) {
	t.Setenv("GITHUB_RUN_ID", "")
	t.Setenv("GITHUB_RUN_ATTEMPT", "")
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
	setEvent(t, "pull_request", pullEvent(pushedCommit))
	directory := agentAndPlan(t, projectPlan(t))
	note, err := ledgerNote(opportunity.Ended).Encode()
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, opportunityNotePath(filepath.Join(directory, planFile)), note)
	stub := writtenEnvironment(t, "issue_comment", "dana")
	stub.SetPrivate(true)
	stub.Pulls = []scmtest.Pull{{Number: 7, State: "open", HeadSHA: pushedCommit, Commits: []string{pushedCommit}}}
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

// TestACommentNamesTheProjectWithNoEstimate reports the plan of one project
// beside that of another, which failed, and then two runs that a comment starts.
// Each names the project, and so does the object.
func TestACommentNamesTheProjectWithNoEstimate(t *testing.T) {
	inPullRequest(t)
	setEvent(t, "pull_request", pullEvent(pushedCommit))
	directory := t.TempDir()
	writeFile(t, filepath.Join(directory, defaultRowsFile), readFile(t, realRows))
	rows := filepath.Join(directory, planFile)
	done(t, "infra", "estimate", "--plan", goldenPlan(t, "ecs-tasks"), "--project", "shop", "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z", "--out", rows)
	done(t, "infra", "estimate", "--unavailable", "plan_failed", "--project", "network", "--out", rows)
	stub := writtenEnvironment(t, "issue_comment", "dana")
	stub.SetPrivate(true)
	stub.Pulls = []scmtest.Pull{{Number: 7, State: "open", HeadSHA: pushedCommit, Commits: []string{pushedCommit}}}
	stub.FilesAt[defaultCommit] = map[string]string{"costroid.yml": planLimit}
	if code, _, stderr := execute(t, "report", "--rows", directory, "--agent-result", "success", "--plan-result", "success"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	repository := &reviewedRepository{Stub: stub}
	for range 2 {
		_, block, body := commentRun(t, repository, "--plan-result", "skipped")
		want := comment.BlockEstimate{Source: focusfile.DefaultSource, Reason: focusfile.ReasonPlanFailed, Projects: []focusfile.MissingProject{{Project: "network", Reason: focusfile.ReasonPlanFailed}}}
		if len(block.Estimates) != 2 || !reflect.DeepEqual(block.Estimates[1], want) {
			t.Errorf("the object holds the estimates %+v", block.Estimates)
		}
		if want := "Another infrastructure estimate was not available there for `network` (the plan ended in an error, so it holds nothing to price, as the job log says)."; !strings.Contains(body, want) {
			t.Errorf("the comment does not say %q:\n%s", want, body)
		}
	}
}

// TestACommentKeepsThePriceOfUseAndTheCluster reports a plan that moves the
// price of use beside manifests that ask for more, and then two runs that a
// comment starts. Neither has a plan or manifests, and both say what the first
// report said.
func TestACommentKeepsThePriceOfUseAndTheCluster(t *testing.T) {
	inPullRequest(t)
	setEvent(t, "pull_request", pullEvent(pushedCommit))
	directory := t.TempDir()
	writeFile(t, filepath.Join(directory, defaultRowsFile), readFile(t, realRows))
	chart, rows := filepath.Join("..", "..", "internal", "infra", "manifests", "testdata"), filepath.Join(directory, planFile)
	done(t, "infra", "manifests", "--before", filepath.Join(chart, "before.yaml"), "--after", filepath.Join(chart, "after.yaml"), "--out", rows)
	done(t, "infra", "estimate", "--plan", goldenPlan(t, "ecs-tasks"), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z", "--out", rows)
	stub := writtenEnvironment(t, "issue_comment", "dana")
	stub.SetPrivate(true)
	stub.Pulls = []scmtest.Pull{{Number: 7, State: "open", HeadSHA: pushedCommit, Commits: []string{pushedCommit}}}
	stub.FilesAt[defaultCommit] = map[string]string{"costroid.yml": planLimit}
	if code, _, stderr := execute(t, "report", "--rows", directory, "--agent-result", "success", "--plan-result", "success"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	first := stub.Checks[0]
	repository := &reviewedRepository{Stub: stub}
	for range 2 {
		_, block, body := commentRun(t, repository, "--plan-result", "skipped")
		if block.Earlier == nil || block.Earlier.EstimatesCheckRunID != first.ID || block.Earlier.KubernetesCheckRunID != first.ID || block.PriceOfUse == nil || block.Kubernetes == nil {
			t.Errorf("the object names %+v and holds %+v and %+v, and the first check is %d", block.Earlier, block.PriceOfUse, block.Kubernetes, first.ID)
		}
		for _, want := range []string{
			"That report says of the change that the use of 1 resource costs up to 100% more.",
			"Kubernetes: the change asks the cluster for 4.5 vCPU and 9.75 GiB more, and for 6.5 vCPU and 13.75 GiB more when it is scaled out.",
			fmt.Sprintf("That is what [an earlier report](https://github.com/example/widgets/runs/%d) on the same commit says of Kubernetes.", first.ID),
		} {
			if !strings.Contains(body, want) {
				t.Errorf("the comment does not say %q:\n%s", want, body)
			}
		}
	}
}

// agentCommit is what the agent of a comment's run pushes: no plan was made for
// it.
const agentCommit = "6666666666666666666666666666666666666666"

// pushOver moves the pull request on to a commit no plan was made for.
func pushOver(repository *reviewedRepository, head string) {
	pull := scmtest.Pull{Number: 7, State: "open", HeadSHA: head, Commits: []string{head}}
	if len(repository.Pulls) > 0 {
		pull.Commits = append(slices.Clone(repository.Pulls[0].Commits), head)
	}
	repository.Pulls = []scmtest.Pull{pull}
	repository.Head, repository.Branches["queue"] = head, head
}

const (
	failsBefore = "Failed by an infrastructure limit on an earlier commit: this commit has no infrastructure estimate. This run cost USD "
	saysBefore  = "[The last infrastructure estimate](https://github.com/example/widgets/runs/1001) of this pull request, on commit `4444444`, failed on the infrastructure budget: USD 91.68 estimated for 2026-12. This commit has no infrastructure estimate, and a push by an agent that a comment or a review started does not clear the failure. Run the plan on this commit, or have a reviewer approve it."
)

// TestAnAgentsPushDoesNotClearAnInfrastructureLimit fails a commit on the
// infrastructure budget, and then reports two runs whose agent pushed another
// that no plan was made for, and one that pushed a third. A run on the push of a
// person is judged by itself, and so is a limit no longer set.
func TestAnAgentsPushDoesNotClearAnInfrastructureLimit(t *testing.T) {
	for name, args := range map[string][]string{"skipped": {"--plan-result", "skipped"}, "failed": {"--plan-result", "failure"}, "none": nil} {
		repository := reportedCommit(t, planLimit)
		if first := repository.Checks[0]; first.Conclusion != policy.Failure || first.HeadSHA != pushedCommit {
			t.Fatalf("%s: the push's check concludes %s on %s", name, first.Conclusion, first.HeadSHA)
		}
		for _, head := range []string{agentCommit, agentCommit, "7777777777777777777777777777777777777777"} {
			if repository.Head != head {
				pushOver(repository, head)
			}
			check, block, body := commentRun(t, repository, args...)
			if check.HeadSHA != head || check.Conclusion != policy.Failure || !strings.HasPrefix(check.Title, failsBefore) || !strings.HasSuffix(check.Title, "Run the plan on this commit, or approve it.") || !strings.Contains(body, saysBefore) {
				t.Errorf("%s, on %s: the check concludes %s, %q:\n%s", name, head[:7], check.Conclusion, check.Title, body)
			}
			if want := (comment.BlockEarlier{FailedCheckRunID: 1001, FailedHeadSHA: pushedCommit}); block.Earlier == nil || *block.Earlier != want {
				t.Errorf("%s: the object names %+v", name, block.Earlier)
			}
		}
	}
}

// TestWhatClearsAnInfrastructureLimitOfAnEarlierCommit takes each way out.
func TestWhatClearsAnInfrastructureLimitOfAnEarlierCommit(t *testing.T) {
	const undecided = "Not decided: this commit has no infrastructure estimate, so the infrastructure budget could not be checked. "
	setup := func() *reviewedRepository {
		repository := reportedCommit(t, planLimit)
		pushOver(repository, agentCommit)
		return repository
	}
	judged := func(way string, repository *reviewedRepository, title string) string {
		t.Helper()
		check, block, body := commentRun(t, repository)
		if check.Conclusion != policy.Neutral || !strings.HasPrefix(check.Title, title) || block.Earlier != nil {
			t.Errorf("%s: the check concludes %s, %q, and names %+v", way, check.Conclusion, check.Title, block.Earlier)
		}
		return body
	}

	repository := setup()
	repository.Reviews = []map[string]any{review(31, approver, "APPROVED", agentCommit, time.Now().Add(-time.Hour))}
	check, block, body := commentRun(t, repository)
	if check.Conclusion != policy.Neutral || !strings.HasPrefix(check.Title, "Failed by an infrastructure limit on an earlier commit, approved by "+approver+": ") || block.Earlier == nil || strings.Contains(body, "Run the plan on this commit") {
		t.Errorf("an approval: the check concludes %s, %q, and names %+v:\n%s", check.Conclusion, check.Title, block.Earlier, body)
	}
	repository.Reviews[0] = review(31, approver, "APPROVED", pushedCommit, time.Now().Add(-time.Hour))
	if check, _, _ = commentRun(t, repository); check.Conclusion != policy.Failure {
		t.Errorf("an approval of the earlier commit: the check concludes %s", check.Conclusion)
	}

	repository = setup()
	repository.FilesAt[defaultCommit]["costroid.yml"] = "policy:\n  enforce: true\n  run_budget_usd: 5\n"
	body = judged("a limit that is set no more", repository, "Within budget, by the job's own figures: ")
	if want := "This commit has no infrastructure estimate. [The last one](https://github.com/example/widgets/runs/1001) is on commit `4444444`: USD 91.68 estimated for 2026-12, over the infrastructure budget."; !strings.Contains(body, want) {
		t.Errorf("the comment does not say %q:\n%s", want, body)
	}

	// The report of a push stands on the commit, and says nothing of the limit.
	repository = setup()
	name, event := os.Getenv("GITHUB_EVENT_NAME"), os.Getenv("GITHUB_EVENT_PATH")
	setEvent(t, "pull_request", pullEvent(agentCommit))
	repository.FilesAt[baseCommit] = map[string]string{"costroid.yml": planLimit}
	if !strings.Contains(judged("a push", repository, undecided), "[The last one](") {
		t.Error("a push's report does not name the last estimate")
	}
	t.Setenv("GITHUB_EVENT_NAME", name)
	t.Setenv("GITHUB_EVENT_PATH", event)
	judged("a comment after the push's report", repository, undecided)
}

// TestOnlyALimitOnTheInfrastructureOutlastsAPush leaves a limit on the run to
// each run.
func TestOnlyALimitOnTheInfrastructureOutlastsAPush(t *testing.T) {
	repository := reportedCommit(t, runLimit)
	if repository.Checks[0].Conclusion != policy.Failure {
		t.Fatalf("the first run concludes %s", repository.Checks[0].Conclusion)
	}
	pushOver(repository, agentCommit)
	check, block, body := commentRun(t, repository)
	if check.Conclusion != policy.Neutral || !strings.HasPrefix(check.Title, "Within budget") || block.Earlier != nil || !strings.Contains(body, "This commit has no infrastructure estimate. [The last one](") {
		t.Errorf("the check concludes %s, %q, and names %+v:\n%s", check.Conclusion, check.Title, block.Earlier, body)
	}
}

// TestNothingIsPostedWhenAnEarlierCommitCannotBeRead holds the report back where
// a limit on the infrastructure may have failed before, and nowhere else.
func TestNothingIsPostedWhenAnEarlierCommitCannotBeRead(t *testing.T) {
	for settings, posts := range map[string]bool{planLimit: false, runLimit: true} {
		repository := reportedCommit(t, settings)
		pushOver(repository, agentCommit)
		repository.Fail["GET /repos/example/widgets/commits/"+pushedCommit+"/check-runs"] = http.StatusBadGateway
		before := len(repository.Checks)
		code, _, stderr := execute(t, "report", "--rows", cheapRun(t), "--agent-result", "success")
		if said := strings.Contains(stderr, "costroid: not posted: whether an infrastructure limit failed on an earlier commit could not be read: "); code != 0 || said == posts || (len(repository.Checks) > before) != posts {
			t.Errorf("exit %d, %d checks: %s", code, len(repository.Checks), stderr)
		}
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

// TestAnotherRunDoesNotHideAFailedCheck fails a commit in one CI run. Another
// run on the same commit leaves the check red, and so does a later attempt that
// has no figure. A later attempt that is within the budget clears it.
func TestAnotherRunDoesNotHideAFailedCheck(t *testing.T) {
	const (
		closes = " Another run does not clear it, and an approval of this commit does."
		names  = "[An earlier report](https://github.com/example/widgets/runs/1001) on this commit failed on the run budget."
	)
	none := filepath.Join(t.TempDir(), defaultRowsFile)
	writeFile(t, none, "")
	for name, c := range map[string]struct {
		run, attempt string
		args         []string
		concludes    string
		title        string
	}{
		"another run of the workflow":    {run: "902", attempt: "1", concludes: policy.Failure, title: "Failed by an earlier report on this commit: this run cost USD "},
		"a second report of the run":     {run: "1", attempt: "1", concludes: policy.Failure, title: "Failed by an earlier report on this commit: this run cost USD "},
		"a later attempt with no figure": {run: "1", attempt: "2", args: []string{"--rows", none}, concludes: policy.Failure, title: "Failed by an earlier report on this commit: this run has no figures."},
		"a later attempt within budget":  {run: "1", attempt: "2", concludes: policy.Neutral, title: "Within budget, by the job's own figures: this run cost USD "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("GITHUB_RUN_ID", "1")
			t.Setenv("GITHUB_RUN_ATTEMPT", "1")
			repository := reportedCommit(t, runLimit)
			setEvent(t, "pull_request", pullEvent(pushedCommit))
			repository.FilesAt[baseCommit] = map[string]string{"costroid.yml": runLimit}
			t.Setenv("GITHUB_RUN_ID", c.run)
			t.Setenv("GITHUB_RUN_ATTEMPT", c.attempt)
			check, block, body := commentRun(t, repository, c.args...)
			if check.Conclusion != c.concludes || !strings.HasPrefix(check.Title, c.title) {
				t.Errorf("the check concludes %s, %q", check.Conclusion, check.Title)
			}
			kept := c.concludes == policy.Failure
			if strings.HasSuffix(check.Title, closes) != kept || strings.Contains(body, names) != kept || strings.Contains(body, "a comment or a review starts") {
				t.Errorf("the comment says\n%s", body)
			}
			if (block.Earlier != nil && block.Earlier.FailedCheckRunID == 1001) != kept {
				t.Errorf("the object names %+v", block.Earlier)
			}
			if !kept {
				return
			}
			// The failure stands however many runs follow, until its own run is
			// tried again within the budget.
			t.Setenv("GITHUB_RUN_ID", "903")
			if check, block, _ = commentRun(t, repository); check.Conclusion != policy.Failure || block.Earlier.FailedCheckRunID != 1001 {
				t.Errorf("a third run concludes %s and names %+v", check.Conclusion, block.Earlier)
			}
			t.Setenv("GITHUB_RUN_ID", "1")
			t.Setenv("GITHUB_RUN_ATTEMPT", "3")
			if check, block, _ = commentRun(t, repository); check.Conclusion != policy.Neutral || block.Earlier != nil {
				t.Errorf("the run tried again concludes %s and names %+v", check.Conclusion, block.Earlier)
			}
			t.Setenv("GITHUB_RUN_ID", "904")
			if check, block, _ = commentRun(t, repository); check.Conclusion != policy.Neutral || block.Earlier != nil {
				t.Errorf("a run after that concludes %s and names %+v", check.Conclusion, block.Earlier)
			}
		})
	}
}

// TestALimitThatWasNotReadClearsNothing tries a failed run again when its
// settings cannot be read, so that no rule is held to anything.
func TestALimitThatWasNotReadClearsNothing(t *testing.T) {
	t.Setenv("GITHUB_RUN_ID", "1")
	t.Setenv("GITHUB_RUN_ATTEMPT", "1")
	repository := reportedCommit(t, runLimit)
	setEvent(t, "pull_request", pullEvent(pushedCommit))
	repository.FilesAt[defaultCommit] = map[string]string{"costroid.yml": "policy: [\n"}
	t.Setenv("GITHUB_RUN_ATTEMPT", "2")
	if check, _, _ := commentRun(t, repository); check.Conclusion != policy.Failure {
		t.Errorf("the check concludes %s, %q", check.Conclusion, check.Title)
	}
	repository.FilesAt[defaultCommit] = map[string]string{"costroid.yml": "policy:\n  enforce: true\n"}
	if check, _, _ := commentRun(t, repository); check.Conclusion != policy.Neutral {
		t.Errorf("a budget that was taken out: the check concludes %s, %q", check.Conclusion, check.Title)
	}
}

// TestTheTotalOutlastsAForcePush holds a pull request to its budget after a
// force push took the commit of its first run out of the branch.
func TestTheTotalOutlastsAForcePush(t *testing.T) {
	const budget = "policy:\n  enforce: true\n  pr_budget_usd: 0.003\n"
	set := func(t *testing.T) *scmtest.Stub {
		stub := reportEnvironment(t, pullRequestEvent())
		pullWithAnEarlierRun(t, stub)
		stub.Checks[0].Text = strings.Replace(stub.Checks[0].Text, `"rows_sha256": null`, `"rows_sha256": "`+strings.Repeat("7", 64)+`"`, 1)
		stub.Files[configFile] = budget
		stub.Pulls[0].Commits = []string{headCommit}
		return stub
	}
	t.Run("the replaced commit is read", func(t *testing.T) {
		stub := set(t)
		stub.Pulls[0].Replaced = [][]string{{earlierCommit}}
		code, _, stderr := execute(t, "report", "--rows", realRows)
		if code != 0 || len(stub.Comments) != 1 || stub.Checks[1].Conclusion != policy.Failure {
			t.Fatalf("exit %d, %d checks: %s", code, len(stub.Checks), stderr)
		}
		if body := stub.Comments[0].Body; !strings.Contains(body, "Across this pull request: USD 0.003619725 at list (List-equivalent, not billed), from 2 reports") || strings.Contains(body, "force push") {
			t.Errorf("the comment says\n%s", body)
		}
	})
	t.Run("GitHub does not say what was replaced", func(t *testing.T) {
		stub := set(t)
		stub.Fail["POST /graphql"] = http.StatusForbidden
		code, _, stderr := execute(t, "report", "--rows", realRows)
		if code != 0 || len(stub.Comments) != 1 || stub.Checks[1].Conclusion != policy.Neutral {
			t.Fatalf("exit %d, %d checks: %s", code, len(stub.Checks), stderr)
		}
		if body := stub.Comments[0].Body; !strings.Contains(body, "from 1 report.\n") || !strings.Contains(body, "\nReports on commits that a force push replaced can be missing from these totals.\n") {
			t.Errorf("the comment says\n%s", body)
		}
	})
}
