package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/cicontext"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// azureEnvironment states a pull request's build on Azure Pipelines against a
// stub. The build is on the merge commit, and headCommit is the change's own.
func azureEnvironment(t *testing.T) *scmtest.Azure {
	t.Helper()
	stub := scmtest.NewAzure(t)
	stub.Branches[scmtest.AzureTarget], stub.TargetSHA = baseHead, baseCommit
	stub.Files[baseHead] = map[string]string{}
	stub.Visibility = "private"
	for name, value := range map[string]string{
		"GITHUB_ACTIONS":                    "",
		"GITLAB_CI":                         "",
		"TF_BUILD":                          "True",
		azureTokenVariable:                  stub.Token,
		"SYSTEM_COLLECTIONURI":              stub.Collection(),
		"SYSTEM_TEAMPROJECTID":              stub.Project(),
		"SYSTEM_JOBID":                      "12f1170f-54f2-53f3-20dd-22fc7dff55f9",
		"SYSTEM_PULLREQUEST_PULLREQUESTID":  strconv.Itoa(scmtest.AzurePullRequest),
		"SYSTEM_PULLREQUEST_SOURCECOMMITID": headCommit,
		"SYSTEM_PULLREQUEST_ISFORK":         "False",
		"SYSTEM_PULLREQUEST_TARGETBRANCH":   "refs/heads/" + scmtest.AzureTarget,
		"BUILD_REASON":                      "PullRequest",
		"BUILD_BUILDID":                     "901",
		"BUILD_REPOSITORY_ID":               stub.Repository(),
		"BUILD_REPOSITORY_PROVIDER":         "TfsGit",
		"BUILD_REPOSITORY_URI":              "https://fabrikam@dev.azure.com/fabrikam/shop/_git/widgets",
		"BUILD_SOURCEVERSION":               mergeSHA,
		installationVariable:                "",
		platformVariable:                    "",
	} {
		t.Setenv(name, value)
	}
	return stub
}

// azurePlan estimates the golden change into a rows file, as the plan's job
// does, and tells the report that no agent runs.
func azurePlan(t *testing.T, estimate ...string) string {
	t.Helper()
	t.Setenv(agentResultVariable, noAgentRuns)
	rows := filepath.Join(t.TempDir(), "costroid-rows.jsonl")
	if err := os.WriteFile(rows, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if len(estimate) == 0 {
		estimate = []string{"--plan", goldenPlan(t, "update"), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z"}
	}
	if code, _, stderr := execute(t, append([]string{"infra", "estimate", "--out", rows}, estimate...)...); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	return rows
}

func infrastructureLimit(amount string) map[string]string {
	return map[string]string{configFile: "policy:\n  infrastructure_budget:\n    amount: " + amount + "\n    currency: USD\n  enforce: true\n"}
}

// TestAPullRequestOnAzureFromItsFirstPushToItsLast follows one pull request:
// a plan within its limit, a push that breaks the limit, one that keeps it
// again, one whose plan failed. One thread says each in turn. It is open while
// the limit is broken and closed at every other time.
func TestAPullRequestOnAzureFromItsFirstPushToItsLast(t *testing.T) {
	stub := azureEnvironment(t)
	rows := azurePlan(t)
	for _, push := range []struct {
		name, limit string
		estimate    []string
		exit        int
		status      string
		says        string
	}{
		{"first push", "200", nil, 0, "closed", "Within budget, by the job's own figures"},
		{"over the limit", "50", nil, exitRejected, "active", "Over budget: the change takes USD 18.88 a month off, to an estimate of USD 91.68"},
		{"within it again", "200", nil, 0, "closed", "Within budget, by the job's own figures"},
		{"the plan failed", "200", []string{"--unavailable", "plan_failed"}, exitVerdictNeutral, "closed", "No infrastructure estimate: the plan ended in an error"},
	} {
		stub.Files[baseHead] = infrastructureLimit(push.limit)
		stub.Files[headCommit] = infrastructureLimit("100000")
		from := rows
		if push.estimate != nil {
			from = azurePlan(t, push.estimate...)
		}
		code, _, stderr := execute(t, "report", "--rows", from, "--exit-on-verdict")
		if code != push.exit || len(stub.Threads) != 1 {
			t.Fatalf("%s: exit %d, %d threads: %s", push.name, code, len(stub.Threads), stderr)
		}
		thread := stub.Threads[0]
		if thread.Status != push.status || !strings.Contains(thread.Body, push.says) || !strings.Contains(thread.Body, `"head_sha": "`+headCommit+`"`) {
			t.Errorf("%s: %s, and the thread reads\n%s", push.name, thread.Status, thread.Body)
		}
	}
}

// TestTheCommentOnAzureNamesNothingOfAnotherHost holds the words a person
// reads to Azure DevOps: a pull request, a link to the build, and no check
// run, approval or account that this host does not have.
func TestTheCommentOnAzureNamesNothingOfAnotherHost(t *testing.T) {
	stub := azureEnvironment(t)
	stub.Files[baseHead] = infrastructureLimit("50")
	_, _, stderr := execute(t, "report", "--rows", azurePlan(t), "--exit-on-verdict")
	if len(stub.Threads) != 1 || !strings.Contains(stderr, "costroid: comment on pull request 22\n") {
		t.Fatalf("%d threads: %s", len(stub.Threads), stderr)
	}
	body := stub.Threads[0].Body
	for _, never := range []string{"check run", "merge request", "GitHub", "GitLab", "approval", "installation=", "check_run_id"} {
		if strings.Contains(body, never) {
			t.Errorf("%q is in\n%s", never, body)
		}
	}
	t.Setenv("SYSTEM_COLLECTIONURI", "https://dev.azure.com/fabrikam/")
	want := "https://dev.azure.com/fabrikam/" + stub.Project() + "/_build/results?buildId=901"
	if got := runURL(cicontext.AzurePipelines); got != want {
		t.Errorf("the build's page is %s, want %s", got, want)
	}
}

func TestAzureLinksTheBuild(t *testing.T) {
	stub := azureEnvironment(t)
	execute(t, "report", "--rows", realRows)
	want := "[CI run](" + stub.Collection() + stub.Project() + "/_build/results?buildId=901)"
	if len(stub.Threads) != 1 || !strings.Contains(stub.Threads[0].Body, want) {
		t.Errorf("no %q in %+v", want, stub.Threads)
	}
}

// TestAzureReadsTheBranchTheServiceNames gives the job a target branch of its
// own. The pull request's, as Azure Repos states it, holds.
func TestAzureReadsTheBranchTheServiceNames(t *testing.T) {
	stub := azureEnvironment(t)
	t.Setenv("SYSTEM_PULLREQUEST_TARGETBRANCH", "refs/heads/mine")
	stub.Branches["mine"] = headCommit
	stub.Files[headCommit] = infrastructureLimit("100000")
	stub.Files[baseHead] = infrastructureLimit("50")
	code, _, stderr := execute(t, "report", "--rows", azurePlan(t), "--exit-on-verdict")
	if code != exitRejected || len(stub.Threads) != 1 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if conclusion, verdict := blockVerdict(t, stub.Threads[0].Body); conclusion != policy.Failure || verdict.ConfigRef != baseHead {
		t.Errorf("conclusion %s, config read at %s", conclusion, verdict.ConfigRef)
	}
}

func TestAzureWithoutWhatAPostNeedsSaysSo(t *testing.T) {
	for name, change := range map[string]struct {
		variable, value, says string
		fork                  bool
		sent                  int
	}{
		"no token":             {azureTokenVariable, "", "SYSTEM_ACCESSTOKEN is not set", false, 0},
		"no pull request":      {"SYSTEM_PULLREQUEST_PULLREQUESTID", "", "no pull request", false, 0},
		"no head":              {"SYSTEM_PULLREQUEST_SOURCECOMMITID", "", "no head commit", false, 0},
		"another host's":       {"BUILD_REPOSITORY_PROVIDER", "GitHub", "names no repository of Azure Repos", false, 0},
		"plain http":           {"SYSTEM_COLLECTIONURI", "http://tfs.corp.example/tfs/Default/", "https", false, 0},
		"a fork":               {"SYSTEM_PULLREQUEST_ISFORK", "True", "this build is for a fork's pull request", false, 0},
		"a fork the job hides": {"SYSTEM_PULLREQUEST_ISFORK", "", "this build is for a fork's pull request", true, 1},
	} {
		t.Run(name, func(t *testing.T) {
			stub := azureEnvironment(t)
			stub.Fork = change.fork
			t.Setenv(change.variable, change.value)
			code, _, stderr := execute(t, "report", "--rows", realRows, "--exit-on-verdict")
			if code != exitVerdictNeutral || !strings.Contains(stderr, "costroid: not posted: ") || !strings.Contains(stderr, change.says) || len(stub.Requests) != change.sent || len(stub.Threads) != 0 {
				t.Errorf("exit %d, sent %v: %s", code, stub.Requests, stderr)
			}
		})
	}
}

// TestAnAzureCommentThatIsNotPostedIsNoPass breaks each request of a post. A
// plan within its limit then exits 3, because nobody would see the comment.
func TestAnAzureCommentThatIsNotPostedIsNoPass(t *testing.T) {
	for _, failure := range []string{"POST /threads", "GET /threads"} {
		stub := azureEnvironment(t)
		stub.Files[baseHead] = infrastructureLimit("200")
		stub.Fail[failure] = http.StatusForbidden
		code, _, stderr := execute(t, "report", "--rows", azurePlan(t), "--exit-on-verdict")
		if code != exitVerdictNeutral || !strings.Contains(stderr, "comment not posted") || strings.Contains(stderr, stub.Token) {
			t.Errorf("%s: exit %d: %s", failure, code, stderr)
		}
	}
}

// TestNoTextOfTheRowsIsACommandToTheAzureAgent reports rows that hold the
// agent's logging commands. The report quotes them in its log, where no line
// may hold a command, and the object on standard output keeps its values.
func TestNoTextOfTheRowsIsACommandToTheAzureAgent(t *testing.T) {
	azureEnvironment(t)
	rows := azurePlan(t)
	object := strings.TrimSuffix(rows, ".jsonl") + ".run.json"
	forged := `{"run_reason":"##vso[task.setvariable variable=PATH]/tmp","agent_error":{"class":"x\n#\u200b#vso[task.complete result=Succeeded]\n##[error]"}}`
	if err := os.WriteFile(object, []byte(forged), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rows, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, stdout, stderr := execute(t, "report", "--rows", rows, "--json")
	if !strings.Contains(stderr, "vso[task.setvariable") {
		t.Fatalf("the log quotes nothing of the rows, so the test holds nothing: %s", stderr)
	}
	if strings.Contains(stdout+stderr, "##") || strings.Contains(stderr, "\u200b") {
		t.Errorf("a command is in the log: %s\n%s", stdout, stderr)
	}
	var result comment.Block
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Errorf("the object does not read: %v\n%s", err, stdout)
	}
}

func TestTheAzureLogKeepsWhatItSays(t *testing.T) {
	for text, want := range map[string]string{
		"##vso[x]":             "# #vso[x]",
		"####[y]":              "# # # #[y]",
		"#\u200b\u2060#vso[x]": "# #vso[x]",
		"page.md#section":      "page.md#section",
	} {
		var out strings.Builder
		if n, err := (azureLog{to: &out}).Write([]byte(text)); err != nil || n != len(text) || out.String() != want {
			t.Errorf("%q is written as %q, %d, %v", text, out.String(), n, err)
		}
		out.Reset()
		data, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := (azureLog{to: &out, json: true}).Write(data); err != nil || strings.Contains(out.String(), "#") {
			t.Errorf("JSON holds %s, %v", out.String(), err)
		}
		var read string
		if err := json.Unmarshal([]byte(out.String()), &read); err != nil || read != text {
			t.Errorf("%q reads back as %q, %v", text, read, err)
		}
	}
}

func TestReviewPostsNoAnswerOnAzure(t *testing.T) {
	stub := azureEnvironment(t)
	answer := writeTemp(t, "answer.md", "Two bugs.\n")
	code, _, stderr := execute(t, "review", "--post", "--file", answer)
	if code != exitFailure || !strings.Contains(stderr, "on GitHub and GitLab alone") || len(stub.Requests) != 0 {
		t.Errorf("exit %d, sent %v: %s", code, stub.Requests, stderr)
	}
}
