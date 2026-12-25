package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const laterCommit = "00000000000000000000000000000000000000aa"

// recordedHost is one of the three stubs, as a report that states its pull
// request sees it.
type recordedHost struct {
	page     string
	noun     string
	limit    func(amount string)
	close    func()
	fork     func()
	push     func(head string)
	comments func() []string
	writes   func() []string
	reads    func() []string
	// status leaves a status on headCommit, passed, failed or neither.
	status func(name string, passed, ended bool)
}

// statusLeft adds a status in the host's words for one that passed, failed and
// has not ended.
func statusLeft(to *[]scmtest.CommitStatus, success, failure, open string) func(string, bool, bool) {
	return func(name string, passed, ended bool) {
		state := open
		switch {
		case ended && passed:
			state = success
		case ended:
			state = failure
		}
		*to = append(*to, scmtest.CommitStatus{Commit: headCommit, Name: name, State: state})
	}
}

// withoutBuildSystem takes away every variable a report reads of a build
// system it knows, and every token.
func withoutBuildSystem(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"GITHUB_ACTIONS", "GITLAB_CI", "TF_BUILD", "BUILD_URL", "GITHUB_TOKEN", "GITHUB_API_URL", "GITHUB_REPOSITORY", "GITHUB_SHA",
		"GITHUB_EVENT_NAME", "GITHUB_EVENT_PATH", "GITHUB_OUTPUT", "GITHUB_STEP_SUMMARY", "CI_API_V4_URL", "CI_COMMIT_SHA",
		"SYSTEM_COLLECTIONURI", gitLabTokenVariable, azureTokenVariable, azurePersonalToken, pullRequestVariable, commitVariable,
		agentResultVariable, installationVariable, platformVariable, platformTokenVariable, receiptsVariable,
	} {
		t.Setenv(name, "")
	}
}

// recordedHosts are the three hosts, each with one open pull request at
// headCommit that merges into main at baseHead.
var recordedHosts = map[string]func(t *testing.T) recordedHost{
	"GitHub": func(t *testing.T) recordedHost {
		stub := scmtest.New(t)
		stub.App, stub.Person = "", "ci-comments"
		stub.Head, stub.HeadBranch, stub.HeadRepository = headCommit, "change", scmtest.Repository
		stub.BaseBranch, stub.Branches["main"] = "main", baseHead
		t.Setenv(gitHubTokenVariable, stub.Token)
		return recordedHost{
			page: stub.Server.URL + "/" + scmtest.Repository + "/pull/7", noun: "pull request 7",
			limit: func(amount string) {
				stub.FilesAt[baseHead], stub.FilesAt[headCommit] = infrastructureLimit(amount), infrastructureLimit("100000")
			},
			close: func() { stub.Closed = true }, fork: func() { stub.HeadRepository = "someone/widgets" }, push: func(head string) { stub.Head = head },
			comments: func() (bodies []string) {
				for _, posted := range stub.Comments {
					bodies = append(bodies, posted.Body)
				}
				return bodies
			},
			writes: stub.Writes, reads: func() []string { return stub.Requests },
			status: statusLeft(&stub.Statuses, "success", "failure", "pending"),
		}
	},
	"GitLab": func(t *testing.T) recordedHost {
		stub := scmtest.NewGitLab(t)
		stub.Head, stub.Target, stub.Branches["main"] = headCommit, "main", baseHead
		t.Setenv(gitLabTokenVariable, stub.Token)
		return recordedHost{
			page: stub.Server.URL + "/" + scmtest.GitLabPath + "/-/merge_requests/7", noun: "merge request 7",
			limit: func(amount string) {
				stub.Files[baseHead], stub.Files[headCommit] = infrastructureLimit(amount), infrastructureLimit("100000")
			},
			close: func() { stub.Closed = true }, fork: func() { stub.Fork = true }, push: func(head string) { stub.Head = head },
			comments: func() (bodies []string) {
				for _, posted := range stub.Notes {
					bodies = append(bodies, posted.Body)
				}
				return bodies
			},
			writes: stub.Writes, reads: func() []string { return stub.Requests },
			status: statusLeft(&stub.Statuses, "success", "failed", "running"),
		}
	},
	"Azure Repos": func(t *testing.T) recordedHost {
		stub := scmtest.NewAzure(t)
		stub.Personal, stub.Pushes = true, []string{baseCommit, headCommit}
		stub.Branches["change"], stub.Branches[scmtest.AzureTarget], stub.TargetSHA = headCommit, baseHead, baseCommit
		t.Setenv(azurePersonalToken, stub.Token)
		return recordedHost{
			page: stub.Page(), noun: "pull request 22",
			limit: func(amount string) {
				stub.Files[baseHead], stub.Files[headCommit] = infrastructureLimit(amount), infrastructureLimit("100000")
			},
			close: func() { stub.Closed = true }, fork: func() { stub.Fork = true }, push: func(head string) { stub.Branches["change"] = head },
			comments: func() (bodies []string) {
				for _, posted := range stub.Threads {
					bodies = append(bodies, posted.Body)
				}
				return bodies
			},
			writes: stub.Writes, reads: func() []string { return stub.Requests },
			status: statusLeft(&stub.Statuses, "succeeded", "failed", "pending"),
		}
	},
}

// onEachHost runs a test on each of the three hosts, outside every build
// system Costroid knows.
func onEachHost(t *testing.T, test func(t *testing.T, host recordedHost)) {
	for name, start := range recordedHosts {
		t.Run(name, func(t *testing.T) {
			withoutBuildSystem(t)
			host := start(t)
			host.limit("200")
			test(t, host)
		})
	}
}

// statedPlan estimates a plan into a new rows file, on no build system.
func statedPlan(t *testing.T, estimate ...string) string {
	t.Helper()
	rows := t.TempDir() + "/costroid-rows.jsonl"
	if len(estimate) == 0 {
		estimate = []string{"--plan", goldenPlan(t, "update"), "--prices", estimatetest.Bundle(t), "--at", "2026-12-15T12:00:00Z"}
	}
	if code, _, stderr := execute(t, append([]string{"infra", "estimate", "--out", rows}, estimate...)...); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	return rows
}

// TestAStatedPullRequestFromItsFirstPushToItsLast follows one pull request on
// each host with no build system's variable set: within its limit, over it,
// within it again, and a plan that failed. The limit is the base branch's own,
// and one comment says each in turn.
func TestAStatedPullRequestFromItsFirstPushToItsLast(t *testing.T) {
	onEachHost(t, func(t *testing.T, host recordedHost) {
		rows, failed := statedPlan(t), statedPlan(t, "--unavailable", "plan_failed")
		for _, push := range []struct {
			name, rows, limit string
			exit              int
			says              string
		}{
			{"first push", rows, "200", 0, "Within budget, by the job's own figures"},
			{"over the limit", rows, "50", exitRejected, "Over budget: the change takes USD 18.88 a month off, to an estimate of USD 91.68"},
			{"within it again", rows, "200", 0, "Within budget, by the job's own figures"},
			{"the plan failed", failed, "200", exitVerdictNeutral, "No infrastructure estimate: the plan ended in an error"},
		} {
			host.limit(push.limit)
			code, _, stderr := execute(t, "report", "--rows", push.rows, "--pull-request", host.page, "--commit", headCommit, "--exit-on-verdict")
			posted := host.comments()
			if code != push.exit || len(posted) != 1 {
				t.Fatalf("%s: exit %d, %d comments: %s", push.name, code, len(posted), stderr)
			}
			if !strings.Contains(posted[0], push.says) || !strings.Contains(posted[0], `"head_sha": "`+headCommit+`"`) {
				t.Errorf("%s: the comment reads\n%s", push.name, posted[0])
			}
			if !strings.Contains(stderr, "costroid: comment on "+host.noun+"\n") {
				t.Errorf("%s: %s", push.name, stderr)
			}
		}
	})
}

// TestAStatedPullRequestReadsItsVariables states the pull request in the
// environment, as a job does that sets it once for every step.
func TestAStatedPullRequestReadsItsVariables(t *testing.T) {
	onEachHost(t, func(t *testing.T, host recordedHost) {
		t.Setenv(pullRequestVariable, host.page)
		t.Setenv(commitVariable, headCommit)
		t.Setenv("BUILD_URL", "https://jenkins.corp.example/job/widgets/job/PR-7/12/")
		code, _, stderr := execute(t, "report", "--rows", statedPlan(t))
		if posted := host.comments(); code != 0 || len(posted) != 1 || !strings.Contains(posted[0], "[CI run](https://jenkins.corp.example/job/widgets/job/PR-7/12)") {
			t.Errorf("exit %d, %q: %s", code, posted, stderr)
		}
	})
}

// TestAStatementTheHostDoesNotBearOutPostsNothing holds what the host is asked
// before anything is written: the pull request is open, its head is the commit
// that was planned, and it is no fork's. Each has a sentence of its own, and a
// gate that nobody can read an answer for fails.
func TestAStatementTheHostDoesNotBearOutPostsNothing(t *testing.T) {
	for name, wrong := range map[string]struct {
		change func(recordedHost)
		says   string
	}{
		"a closed pull request": {func(host recordedHost) { host.close() }, "costroid: not posted: %s is closed\n"},
		"a fork's":              {func(host recordedHost) { host.fork() }, "costroid: not posted: %s comes from a fork\n"},
		"a newer push": {func(host recordedHost) { host.push(laterCommit) },
			"costroid: not posted: the head of %s is " + laterCommit + ", and --commit states " + headCommit + ": a newer push has a build of its own\n"},
	} {
		t.Run(name, func(t *testing.T) {
			onEachHost(t, func(t *testing.T, host recordedHost) {
				wrong.change(host)
				rows := statedPlan(t)
				for _, gate := range []struct {
					args []string
					exit int
				}{{nil, 0}, {[]string{"--exit-on-verdict"}, exitFailure}} {
					code, _, stderr := execute(t, append([]string{"report", "--rows", rows, "--pull-request", host.page, "--commit", headCommit}, gate.args...)...)
					if code != gate.exit || !strings.Contains(stderr, fmt.Sprintf(wrong.says, host.noun)) {
						t.Errorf("exit %d, want %d: %s", code, gate.exit, stderr)
					}
				}
				if writes := host.writes(); len(writes) != 0 || len(host.comments()) != 0 {
					t.Errorf("the host saw %v", writes)
				}
			})
		})
	}
}

// TestACommentThatIsRefusedIsNoAnswer keeps exit 3 for a report a person can
// read: a host that refuses the comment ends the job at 125.
func TestACommentThatIsRefusedIsNoAnswer(t *testing.T) {
	withoutBuildSystem(t)
	stub := scmtest.NewGitLab(t)
	stub.Head, stub.Target, stub.Branches["main"] = headCommit, "main", baseHead
	stub.Files[baseHead] = infrastructureLimit("200")
	stub.Fail["POST /notes"] = http.StatusForbidden
	t.Setenv(gitLabTokenVariable, stub.Token)
	code, _, stderr := execute(t, "report", "--rows", statedPlan(t), "--pull-request", stub.Server.URL+"/"+scmtest.GitLabPath+"/-/merge_requests/7", "--commit", headCommit, "--exit-on-verdict")
	if code != exitFailure || !strings.Contains(stderr, "costroid: nothing was posted on the pull request, so the report exits 125\n") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	stub.Files[baseHead] = infrastructureLimit("50")
	if code, _, stderr = execute(t, "report", "--rows", statedPlan(t), "--pull-request", stub.Server.URL+"/"+scmtest.GitLabPath+"/-/merge_requests/7", "--commit", headCommit, "--exit-on-verdict"); code != exitRejected {
		t.Errorf("a broken limit exits %d: %s", code, stderr)
	}
}

// TestAReportReadsTheTokenOfTheAddressAlone keeps the token of one product
// from the server of another, and names the variable that is not set.
func TestAReportReadsTheTokenOfTheAddressAlone(t *testing.T) {
	onEachHost(t, func(t *testing.T, host recordedHost) {
		variables := []string{gitHubTokenVariable, gitLabTokenVariable, azurePersonalToken}
		own := ""
		for _, name := range variables {
			if value := os.Getenv(name); value != "" {
				own = name
				t.Setenv(name, "")
			} else {
				t.Setenv(name, "another-products-token")
			}
		}
		t.Setenv(azureTokenVariable, "the-builds-token")
		_, _, stderr := execute(t, "report", "--rows", statedPlan(t), "--pull-request", host.page, "--commit", headCommit)
		if !strings.Contains(stderr, "costroid: not posted: "+own+" is not set\n") || len(host.reads()) != 0 {
			t.Errorf("the host saw %v: %s", host.reads(), stderr)
		}
	})
}

// TestATokenFollowsNoRedirect answers each host's first request with a
// redirect to another server, which must see nothing.
func TestATokenFollowsNoRedirect(t *testing.T) {
	for name, page := range map[string]string{
		"GitHub": "/example/widgets/pull/7", "GitLab": "/example/widgets/-/merge_requests/7", "Azure Repos": "/fabrikam/shop/_git/widgets/pullrequest/7",
	} {
		t.Run(name, func(t *testing.T) {
			withoutBuildSystem(t)
			seen := 0
			other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { seen++ }))
			defer other.Close()
			first := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
			defer first.Close()
			for _, variable := range []string{gitHubTokenVariable, gitLabTokenVariable, azurePersonalToken} {
				t.Setenv(variable, "a-token")
			}
			code, _, stderr := execute(t, "report", "--rows", statedPlan(t), "--pull-request", first.URL+page, "--commit", headCommit, "--exit-on-verdict")
			if code != exitFailure || seen != 0 || !strings.Contains(stderr, "costroid: not posted: ") || !strings.Contains(stderr, "302") {
				t.Errorf("exit %d, the other server saw %d requests: %s", code, seen, stderr)
			}
		})
	}
}

// TestAStatementOffItsFormIsAMistake refuses a statement before the network,
// and never repeats an address, which can hold a password.
func TestAStatementOffItsFormIsAMistake(t *testing.T) {
	const page = "https://github.com/example/widgets/pull/7"
	for name, wrong := range map[string]struct {
		args []string
		says string
	}{
		"no commit":             {[]string{"--pull-request", page}, "--pull-request needs --commit"},
		"no pull request":       {[]string{"--commit", headCommit}, "--commit states the head of a pull request, so it needs --pull-request"},
		"an empty address":      {[]string{"--pull-request", "", "--commit", headCommit}, "--pull-request is empty, so this build states no pull request"},
		"a short commit":        {[]string{"--pull-request", page, "--commit", headCommit[:7]}, "--commit takes a full commit id"},
		"a password":            {[]string{"--pull-request", "https://someone:hunter2@github.com/example/widgets/pull/7", "--commit", headCommit}, "it holds a name or a password"},
		"no https":              {[]string{"--pull-request", "http://github.com/example/widgets/pull/7", "--commit", headCommit}, "it is not https"},
		"an agent's job":        {[]string{"--pull-request", page, "--commit", headCommit, "--agent-result", "success"}, "so --agent-result is none or left out there"},
		"a recorded run":        {[]string{"--pull-request", page, "--commit", headCommit, "--recorded", "42,2026-11-07"}, "report takes --recorded or --pull-request, not both"},
		"beside --preview":      {[]string{"--pull-request", page, "--commit", headCommit, "--preview"}, "report takes --preview or --pull-request, not both"},
		"the repository's page": {[]string{"--pull-request", "https://github.com/example/widgets", "--commit", headCommit}, "its path is none of"},
	} {
		t.Run(name, func(t *testing.T) {
			withoutBuildSystem(t)
			code, _, stderr := execute(t, append([]string{"report", "--rows", realRows}, wrong.args...)...)
			if code != 2 || !strings.Contains(stderr, wrong.says) || strings.Contains(stderr, "hunter2") {
				t.Errorf("exit %d: %s", code, stderr)
			}
		})
	}
}

// TestAnAgentsRunIsNotStated keeps an agent's rows for the build systems whose
// variables say which run they are of.
func TestAnAgentsRunIsNotStated(t *testing.T) {
	onEachHost(t, func(t *testing.T, host recordedHost) {
		code, _, stderr := execute(t, "report", "--rows", realRows, "--pull-request", host.page, "--commit", headCommit, "--exit-on-verdict")
		if code != exitFailure || !strings.Contains(stderr, "costroid: not posted: "+errStatedAgent.Error()) || len(host.reads()) != 0 {
			t.Errorf("exit %d, the host saw %v: %s", code, host.reads(), stderr)
		}
	})
}

// TestAStatementOnGitHubActionsIsRefused leaves the event to say which pull
// request the job is for.
func TestAStatementOnGitHubActionsIsRefused(t *testing.T) {
	stub := reportEnvironment(t, pullRequestEvent())
	code, _, stderr := execute(t, "report", "--rows", realRows, "--pull-request", "https://github.com/example/widgets/pull/7", "--commit", headCommit)
	if code != 2 || !strings.Contains(stderr, "on GitHub Actions the event names the pull request") || len(stub.Requests) != 0 {
		t.Errorf("exit %d, the host saw %v: %s", code, stub.Requests, stderr)
	}
}

// TestAnAppsTokenPostsTheCheckToo reads the App from the check it posts, as on
// GitHub Actions, and a person's token leaves the comment alone.
func TestAnAppsTokenPostsTheCheckToo(t *testing.T) {
	withoutBuildSystem(t)
	stub := scmtest.New(t)
	stub.App = "costroid-check"
	stub.Head, stub.HeadRepository, stub.BaseBranch, stub.Branches["main"] = headCommit, scmtest.Repository, "main", baseHead
	stub.FilesAt[baseHead] = infrastructureLimit("50")
	t.Setenv(gitHubTokenVariable, stub.Token)
	page := stub.Server.URL + "/" + scmtest.Repository + "/pull/7"
	for range 2 {
		if code, _, stderr := execute(t, "report", "--rows", statedPlan(t), "--pull-request", page, "--commit", headCommit, "--exit-on-verdict"); code != exitRejected {
			t.Fatalf("exit %d: %s", code, stderr)
		}
	}
	if len(stub.Comments) != 1 || len(stub.Checks) != 2 || stub.Checks[1].Conclusion != "failure" || stub.Checks[1].Name != comment.CheckName {
		t.Errorf("%d comments and checks %+v", len(stub.Comments), stub.Checks)
	}
	// The check of a report with no agent is held to nothing it did not ask.
	for _, line := range stub.Requests {
		if slices.ContainsFunc([]string{"/pulls?", "/commits?", "/collaborators/"}, func(part string) bool { return strings.Contains(line, part) }) {
			t.Errorf("the report asked %s", line)
		}
	}
}

// TestACommitWithNothingToPlanTakesBackAnEarlierComment reports a plan over its
// limit, then a commit that leaves nothing to plan: the comment of the first
// is edited. With an App the check passes where the status of the plans has not
// failed, and is neutral on the word of the job alone.
func TestACommitWithNothingToPlanTakesBackAnEarlierComment(t *testing.T) {
	const says = "no project of this change was planned at this commit, so there is nothing to price"
	onEachHost(t, func(t *testing.T, host recordedHost) {
		rows := filepath.Join(t.TempDir(), "rows.jsonl")
		done(t, "infra", "estimate", "--unavailable", "no_project", "--replace", "--out", rows)
		report := func(rows string) string {
			code, _, stderr := execute(t, "report", "--rows", rows, "--pull-request", host.page, "--commit", headCommit, "--exit-on-verdict")
			if code != 0 {
				t.Errorf("%s: exit %d: %s", rows, code, stderr)
			}
			return stderr
		}
		if stderr := report(rows); len(host.comments()) != 0 || !strings.Contains(stderr, "has no comment of an earlier one, so none is posted") {
			t.Errorf("with no comment to edit: %v: %s", host.comments(), stderr)
		}
		report(statedPlan(t))
		report(rows)
		if posted := host.comments(); len(posted) != 1 || !strings.Contains(posted[0], says) || strings.Contains(posted[0], "Within budget") {
			t.Errorf("%d comments: %v", len(posted), posted)
		}
	})
	t.Run("an App's check", func(t *testing.T) {
		withoutBuildSystem(t)
		stub := scmtest.New(t)
		stub.App = "costroid-check"
		stub.Head, stub.HeadRepository, stub.BaseBranch, stub.Branches["main"] = headCommit, scmtest.Repository, "main", baseHead
		stub.FilesAt[baseHead] = infrastructureLimit("50")
		t.Setenv(gitHubTokenVariable, stub.Token)
		report := []string{"report", "--pull-request", stub.Server.URL + "/" + scmtest.Repository + "/pull/7", "--commit", headCommit, "--exit-on-verdict", "--rows"}
		stated := filepath.Join(t.TempDir(), "rows.jsonl")
		done(t, "infra", "estimate", "--unavailable", "no_project", "--out", stated)
		done(t, append(report, stated)...)
		done(t, append(report, t.TempDir(), "--plan-status", "builds/plan")...)
		if len(stub.Checks) != 2 || stub.Checks[0].Conclusion != "neutral" || stub.Checks[1].Conclusion != "success" || len(stub.Comments) != 0 {
			t.Errorf("%d comments and checks %+v", len(stub.Comments), stub.Checks)
		}
		stub.Statuses = append(stub.Statuses, scmtest.CommitStatus{Commit: headCommit, Name: "builds/plan", State: "failure"})
		if code, _, stderr := execute(t, append(report, t.TempDir(), "--plan-status", "builds/plan")...); code != exitVerdictNeutral || len(stub.Checks) != 3 || stub.Checks[2].Conclusion != "neutral" || len(stub.Comments) != 1 {
			t.Errorf("with a plan that failed: exit %d, checks %+v: %s", code, stub.Checks, stderr)
		}
	})
}

// TestAPlanThatNeverCameIsReadFromItsStatus names a status that says whether
// every plan ended well. The rows hold one plan within its limit throughout.
func TestAPlanThatNeverCameIsReadFromItsStatus(t *testing.T) {
	const name = "builds/plan"
	wait := statusWait
	statusWait = 0
	t.Cleanup(func() { statusWait = wait })
	onEachHost(t, func(t *testing.T, host recordedHost) {
		rows := t.TempDir()
		report := func() (int, string) {
			code, _, stderr := execute(t, "report", "--rows", rows, "--pull-request", host.page, "--commit", headCommit, "--plan-status", name, "--exit-on-verdict")
			return code, stderr
		}
		nothing := func(when string, exit int, says string) {
			t.Helper()
			if code, stderr := report(); code != exit || !strings.Contains(stderr, says) || len(host.comments()) != 0 {
				t.Errorf("%s: exit %d, %v: %s", when, code, host.comments(), stderr)
			}
		}
		nothing("no plan and no status", 0, "has no comment of an earlier one, so none is posted")
		if err := os.Rename(statedPlan(t), rows+"/shop.jsonl"); err != nil {
			t.Fatal(err)
		}
		nothing("no status", cli.ExitCouldNot, "commit "+headCommit+" has no status "+name)
		host.status(name, false, false)
		nothing("a plan still runs", cli.ExitCouldNot, "the status "+name+", which --plan-status names, has not ended at commit "+headCommit)
		for _, plan := range []struct {
			passed bool
			exit   int
			says   string
		}{{false, 3, "Not decided, because another estimate is missing"}, {true, 0, "Within budget"}} {
			host.status(name, plan.passed, true)
			code, stderr := report()
			if posted := host.comments(); code != plan.exit || len(posted) != 1 || !strings.Contains(posted[0], plan.says) {
				t.Errorf("passed %v: exit %d: %s\n%v", plan.passed, code, stderr, posted)
			}
		}
	})
}
