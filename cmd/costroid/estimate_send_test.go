package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
)

// pullRequestJob is the environment of a job of pull request 7's run, for the
// estimates of the test to read, and the same for export, which can also ask
// the stub for the job's token.
func pullRequestJob(t *testing.T, stub *platformStub) map[string]string {
	t.Helper()
	gitHubRun(t, `{"private":true}`)
	env := stub.githubEnv()
	for _, name := range []string{"GITHUB_EVENT_NAME", "GITHUB_EVENT_PATH", "GITHUB_SERVER_URL"} {
		env[name] = os.Getenv(name)
	}
	env["GITHUB_REF"] = "refs/pull/7/merge"
	return env
}

// estimateInto runs infra estimate on a golden plan of the project.
func estimateInto(t *testing.T, out, golden, project string, more ...string) {
	t.Helper()
	args := []string{"infra", "estimate", "--plan", goldenPlan(t, golden), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z", "--out", out}
	if project != "" {
		args = append(args, "--project", project)
	}
	if code, _, stderr := execute(t, append(args, more...)...); code != 0 {
		t.Fatalf("infra estimate %s: exit %d: %s", golden, code, stderr)
	}
}

// statedOutcomes reads a statement the stub was sent, holds it to the contract
// and to the pull request of the job, and returns its projects and outcomes.
func statedOutcomes(t *testing.T, body string) string {
	t.Helper()
	if err := breaks(t, contractSchema(t, contractV16, "EstimateDocument"), body); err != nil {
		t.Errorf("%s breaks EstimateDocument: %v", body, err)
	}
	var stated focusfile.Statement
	if err := json.Unmarshal([]byte(body), &stated); err != nil {
		t.Fatal(err)
	}
	if stated.Repository != "github.com/example/widgets" || stated.PullRequest != 7 || stated.Commit != headCommit {
		t.Errorf("the statement is of %s, pull request %d, commit %s", stated.Repository, stated.PullRequest, stated.Commit)
	}
	var said []string
	for _, plan := range stated.Outcomes {
		project := "none"
		if plan.Project != nil {
			project = *plan.Project
		}
		said = append(said, project+" "+plan.Outcome)
	}
	return strings.Join(said, ", ")
}

// TestAnEstimateThatPricedNothingIsStated estimates plans with no priced part
// and sends what they left. The platform gets the statement of each project,
// under the job's token, and no row at zero: the file with nothing else goes
// as no batch at all.
func TestAnEstimateThatPricedNothingIsStated(t *testing.T) {
	for name, check := range map[string]struct {
		estimates func(t *testing.T, out string)
		outcomes  string
		rows      int
		said      string
	}{
		"a plan of free resources": {func(t *testing.T, out string) { estimateInto(t, out, "az-static-minimal", "") },
			"none no_cost_change", 0, "1 plan of pull request 7 changes no cost"},
		"a plan that costs by its use alone": {func(t *testing.T, out string) { estimateInto(t, out, "lambda-minimal", "jobs") },
			"jobs no_price", 0, "1 plan of pull request 7 has no known price"},
		"a commit with no project to plan": {func(t *testing.T, out string) {
			if code, _, stderr := execute(t, "infra", "estimate", "--unavailable", "no_project", "--out", out); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
		}, "none no_cost_change", 0, "1 plan of pull request 7 changes no cost"},
		"three projects, one of them priced": {func(t *testing.T, out string) {
			estimateInto(t, out, "az-static-minimal", "site")
			estimateInto(t, out, "update", "network")
			estimateInto(t, out, "lambda-minimal", "jobs")
		}, "jobs no_price, site no_cost_change", 5, "1 plan of pull request 7 has no known price and 1 changes no cost"},
		"three projects, each in a file of a directory": {func(t *testing.T, out string) {
			if err := os.Mkdir(out, 0o755); err != nil {
				t.Fatal(err)
			}
			estimateInto(t, filepath.Join(out, "1.jsonl"), "az-static-minimal", "site")
			estimateInto(t, filepath.Join(out, "2.jsonl"), "update", "network")
			estimateInto(t, filepath.Join(out, "3.jsonl"), "lambda-minimal", "jobs")
		}, "jobs no_price, site no_cost_change", 5, "1 plan of pull request 7 has no known price and 1 changes no cost"},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
			env := pullRequestJob(t, stub)
			out := filepath.Join(t.TempDir(), "rows.jsonl")
			check.estimates(t, out)
			code, stderr := exportBy(t, stub, env, "--rows", out)
			if code != 0 || len(stub.stated) != 1 {
				t.Fatalf("exit %d, %d statements: %s", code, len(stub.stated), stderr)
			}
			if got := statedOutcomes(t, stub.said[0]); got != check.outcomes {
				t.Errorf("the statement says %s, want %s", got, check.outcomes)
			}
			sent := stub.stated[0]
			if sent.URL.Path != contractV16.path()+"/estimates/903114-16873409921-1" || sent.Header.Get("Costroid-Run-Token") != testRunToken || sent.Header.Get("Costroid-Installation-Id") != testInstallation {
				t.Errorf("the statement went to %s with %v", sent.URL.Path, sent.Header)
			}
			if line := "costroid: estimate 903114-16873409921-1: Costroid Platform is told that " + check.said + ", stored as token_verified\n"; !strings.Contains(stderr, line) {
				t.Errorf("export does not say %q:\n%s", line, stderr)
			}
			if check.rows == 0 {
				if line := "costroid: " + out + " holds no rows of a cost, so no batch was sent\n"; len(stub.exports) != 0 || !strings.Contains(stderr, line) {
					t.Errorf("%d batches went, and export does not say %q:\n%s", len(stub.exports), line, stderr)
				}
				return
			}
			if len(stub.exports) != 1 || strings.Contains(string(stub.bodies[0]), "az-static") || strings.Contains(string(stub.bodies[0]), focusfile.MeterNoCharge) || strings.Contains(string(stub.bodies[0]), focusfile.MeterByUse) ||
				!strings.Contains(stderr, fmt.Sprintf(", %d rows, sha256 ", check.rows)) {
				t.Errorf("%d batches, want one of %d rows with none at zero for a plan: %s", len(stub.exports), check.rows, stderr)
			}
		})
	}
}

// TestAnEarlierPlatformGetsTheRowAtZero sends the same free plan by
// integration/v0.13, which has no statement: its row at zero goes, as before.
func TestAnEarlierPlatformGetsTheRowAtZero(t *testing.T) {
	stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
	stub.states = speaksBefore16()
	env := pullRequestJob(t, stub)
	out := filepath.Join(t.TempDir(), "rows.jsonl")
	estimateInto(t, out, "az-static-minimal", "")
	if code, stderr := exportBy(t, stub, env, "--rows", out); code != 0 || len(stub.exports) != 1 || len(stub.stated) != 0 || !strings.Contains(string(stub.bodies[0]), focusfile.MeterNoCharge) {
		t.Errorf("exit %d, %d batches, %d statements: %s", code, len(stub.exports), len(stub.stated), stderr)
	}
}

// TestAPlanPricedLaterIsNotStated estimates one project twice into one file,
// first with nothing priced. The rows of the second say what it costs, so the
// statement has nothing left to say. A failed estimate takes the project out of
// it too, because nobody then knows what the commit proposes.
func TestAPlanPricedLaterIsNotStated(t *testing.T) {
	for name, later := range map[string]func(t *testing.T, out string){
		"priced": func(t *testing.T, out string) { estimateInto(t, out, "update", "network") },
		"failed": func(t *testing.T, out string) {
			if code, _, stderr := execute(t, "infra", "estimate", "--unavailable", "plan_failed", "--project", "network", "--out", out); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
			env := pullRequestJob(t, stub)
			out := filepath.Join(t.TempDir(), "rows.jsonl")
			estimateInto(t, out, "lambda-minimal", "network")
			later(t, out)
			if code, stderr := exportBy(t, stub, env, "--rows", out); code != 0 || len(stub.stated) != 0 {
				t.Errorf("exit %d, the platform is told %q: %s", code, stub.said, stderr)
			}
		})
	}
}

// TestAStatementOfAnotherRunsPullRequestIsUnverified sends the statement of a
// fork's run from the run that follows it, whose event names no pull request.
// The job's token would vouch for what the fork's job wrote, so it stays out.
func TestAStatementOfAnotherRunsPullRequestIsUnverified(t *testing.T) {
	stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
	pullRequestJob(t, stub)
	out := filepath.Join(t.TempDir(), "rows.jsonl")
	estimateInto(t, out, "az-static-minimal", "")
	env := stub.githubEnv()
	env["GITHUB_EVENT_NAME"] = "workflow_run"
	code, stderr := exportBy(t, stub, env, "--rows", out)
	if code != 0 || len(stub.stated) != 1 || len(stub.stated[0].Header.Values("Costroid-Run-Token")) != 0 || !strings.Contains(stderr, "stored as unverified\n") {
		t.Errorf("exit %d, %d statements: %s", code, len(stub.stated), stderr)
	}
}

// TestAStatementFromGitLabNamesItsJob sends the statement of a merge request on
// GitLab.com and on a GitLab the team runs, whose id holds its host's digits.
// Neither sends a run token.
func TestAStatementFromGitLabNamesItsJob(t *testing.T) {
	for host, want := range map[string]struct{ installation, id string }{
		"gitlab.com": {mergeNamespace, "gitlab-4242-88120-5150"},
		ownHost:      {ownInstallation, "gitlab-" + hostDigits(ownHost) + "-4242-88120-5150"},
	} {
		clearCI(t)
		env := map[string]string{
			"GITLAB_CI": "true", "CI_SERVER_HOST": host, "CI_PROJECT_PATH": "example/widgets", "CI_MERGE_REQUEST_IID": "7", "CI_COMMIT_SHA": headCommit,
			"CI_PROJECT_ID": "4242", "CI_PIPELINE_ID": "88120", "CI_JOB_ID": "5150",
		}
		for name, value := range env {
			t.Setenv(name, value)
		}
		env[platformTokenVariable] = testIntegrationToken
		out := filepath.Join(t.TempDir(), "rows.jsonl")
		estimateInto(t, out, "az-static-minimal", "")
		stub := newPlatformStub(t, http.StatusAccepted, `{}`)
		code, stderr := exportBy(t, stub, env, "--rows", out, "--batch-id", "4242-88120-ab", "--installation-id", want.installation)
		if code != 0 || len(stub.stated) != 1 || stub.stated[0].URL.Path != contractV16.path()+"/estimates/"+want.id || len(stub.stated[0].Header.Values("Costroid-Run-Token")) != 0 {
			t.Errorf("%s: exit %d, %d statements: %s", host, code, len(stub.stated), stderr)
		}
	}
}

// TestARefusedStatementFailsNothing answers the statement with each kind of
// refusal. The batch went, so export warns and exits 0, and asks again only
// where the platform could not answer.
func TestARefusedStatementFailsNothing(t *testing.T) {
	refusal := func(status int, code string) turn {
		return turn{status, `{"error":{"code":"` + code + `","message":"::error::forged"}}`}
	}
	for name, check := range map[string]struct {
		answers []turn
		asked   int
		want    string
	}{
		"another document": {[]turn{refusal(http.StatusConflict, "ESTIMATE_CONFLICT")}, 1,
			"costroid: warning: Costroid Platform refused estimate 903114-16873409921-1: 409 ESTIMATE_CONFLICT. The platform is not told that 1 plan of pull request 7 changes no cost\n"},
		"no binding": {[]turn{refusal(http.StatusConflict, "INSTALLATION_NOT_BOUND")}, 1,
			"costroid: warning: Costroid Platform refused estimate 903114-16873409921-1: 409 INSTALLATION_NOT_BOUND. The tenant holds no binding of " + testInstallation + ": run costroid connect, as https://docs.costroid.com/connect shows. The platform is not told that 1 plan of pull request 7 changes no cost\n"},
		"a day that is spent": {[]turn{refusal(http.StatusTooManyRequests, "QUOTA_ESTIMATES_PER_DAY")}, 1,
			"costroid: warning: Costroid Platform refused estimate 903114-16873409921-1: 429 QUOTA_ESTIMATES_PER_DAY. The tenant stored as many estimate statements today as it may, so the platform is not told that 1 plan of pull request 7 changes no cost: run this job again after midnight UTC\n"},
		"keys that cannot be read once": {[]turn{refusal(http.StatusServiceUnavailable, "INSTALLATION_PROOF_KEYS_UNAVAILABLE")}, 2,
			"costroid: estimate 903114-16873409921-1: Costroid Platform is told that 1 plan of pull request 7 changes no cost, stored as token_verified\n"},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
			stub.refusals = check.answers
			env := pullRequestJob(t, stub)
			out := filepath.Join(t.TempDir(), "rows.jsonl")
			estimateInto(t, out, "az-static-minimal", "site")
			code, stderr := exportBy(t, stub, env, "--rows", out)
			if code != 0 || len(stub.stated) != check.asked || !strings.HasSuffix(stderr, check.want) {
				t.Errorf("exit %d, asked %d times: %s\nwant %s", code, len(stub.stated), stderr, check.want)
			}
		})
	}
}

// TestAPushStatesNothing estimates a plan outside a pull request. No statement
// has a pull request to name, so the note holds none and export sends nothing.
func TestAPushStatesNothing(t *testing.T) {
	clearCI(t)
	out := filepath.Join(t.TempDir(), "rows.jsonl")
	estimateInto(t, out, "az-static-minimal", "")
	stub := newPlatformStub(t, http.StatusAccepted, acceptedBatch)
	code, stderr := exportBy(t, stub, stub.githubEnv(), "--rows", out)
	if code != 0 || len(stub.stated)+len(stub.exports) != 0 || !strings.HasSuffix(stderr, "holds no rows of a cost, so no batch was sent\n") {
		t.Errorf("exit %d, %d statements, %d batches: %s", code, len(stub.stated), len(stub.exports), stderr)
	}
}
