package main

import (
	"io"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const (
	mergeNamespace   = "gitlab-namespace:4410287"
	gitLabMergeID    = "gitlab-4242-12"
	gitLabSweepID    = "gitlab-4242-88120-731905"
	gitLabSwept      = "costroid: sweep " + gitLabSweepID + " of gitlab.com/example/tools/widgets: every merge request closed without a merge from " + sweepFrom + " to " + sweepTo + " is sent, stored as unverified\n"
	gitLabMergedFact = `{"repo":"gitlab.com/example/tools/widgets","pull_request":12,"merged_at":"2026-11-21T10:07:52Z","merge_commit_sha":"` + tipCommit + `"}`
)

// newV14MergeStub is a platform that states every version merged sends by,
// with its closure paths.
func newV14MergeStub(t *testing.T) *mergeStub {
	t.Helper()
	stub := newV11MergeStub(t)
	stub.states[contractV14.path()] = contractV14
	return stub
}

// gitLabMerges is a GitLab whose merge request 12 the pushed commit closed,
// before the 14 days a sweep reads on the clock it sets.
func gitLabMerges(t *testing.T) *scmtest.GitLab {
	t.Helper()
	atSweepNow(t)
	host := scmtest.NewGitLab(t)
	host.Token, host.JobToken = "", "stub-job-token"
	host.Merges = []scmtest.MergeRequest{{Number: 12, State: "merged", MergedAt: tipMerged.Add(418 * time.Millisecond), Head: branchWork, MergeCommitSHA: tipCommit}}
	return host
}

// gitLabPushEnv is a job of a GitLab.com pipeline for a push to main, with the
// ID token the template gives it, and without the variables unset names.
func gitLabPushEnv(host *scmtest.GitLab, changed map[string]string) map[string]string {
	env := map[string]string{
		"GITLAB_CI": "true", "CI_SERVER_HOST": "gitlab.com", "CI_API_V4_URL": host.API(), "CI_JOB_TOKEN": host.JobToken,
		"CI_PIPELINE_SOURCE": "push", "CI_COMMIT_BRANCH": "main", "CI_COMMIT_SHA": tipCommit, "CI_COMMIT_REF_PROTECTED": "true",
		"CI_PROJECT_ID": host.Project, "CI_PROJECT_PATH": "Example/Tools/Widgets", "CI_PROJECT_NAMESPACE_ID": "4410287",
		"CI_PIPELINE_ID": "88120", "CI_JOB_ID": "731905",
		mergeTokenVariable: testRunToken, platformTokenVariable: testIntegrationToken,
	}
	maps.Copy(env, changed)
	return env
}

// A merge on GitLab.com goes as one fact of integration/v0.14, under GitLab's
// form of the merge id, with the job's ID token, and reads token_verified.
func TestMergedOnGitLabSendsTheFactWithTheJobsIDToken(t *testing.T) {
	stub, host := newV14MergeStub(t), gitLabMerges(t)
	host.Merges[0].Description = "Smaller nodes\n\nCostroid-Opportunity: 3f6c2a8e-91d4-4b0f-a2e7-5c18d9b04e61\n"
	code, stdout, stderr := stub.merged(t, gitLabPushEnv(host, nil), "--installation-id", mergeNamespace, "--json")
	want := mergedVersionLine(contractV14) +
		"costroid: merge gitlab-4242-12, merge request 12 of gitlab.com/example/tools/widgets: stored as token_verified, from a push to the protected branch main\n" +
		"costroid: merge gitlab-4242-12 names 1 opportunity: 3f6c2a8e-91d4-4b0f-a2e7-5c18d9b04e61\n" +
		noRevertPath(contractV14) + gitLabSwept
	if code != 0 || stderr != want {
		t.Fatalf("exit %d, stderr %q, want %q", code, stderr, want)
	}
	if want := `{"schema":"costroid.merged/0.1","merge_id":"gitlab-4242-12","pull_request":12,"status":201,"run_identity":"token_verified","ref":"refs/heads/main"}` + "\n"; stdout != want {
		t.Errorf("--json printed %q, want %q", stdout, want)
	}
	if want := []string{"GET /api/integration/v0.22/identity", "GET /api/integration/v0.15/identity", "GET /api/integration/v0.14/identity", "PUT /api/integration/v0.14/merges/" + gitLabMergeID, "PUT /api/integration/v0.14/sweeps/" + gitLabSweepID}; !slices.Equal(stub.requests, want) {
		t.Errorf("requests %q, want %q", stub.requests, want)
	}
	sent := stub.puts[0].Header
	if sent.Get("Costroid-Run-Token") != testRunToken || sent.Get("Costroid-Installation-Id") != mergeNamespace {
		t.Errorf("the fact went with the headers %v", sent)
	}
	validMergeDocument(t, contractSchema(t, contractV14, "MergeDocument"), stub.bodies[0])
	if want := strings.TrimSuffix(gitLabMergedFact, "}") + `,"opportunities":["3f6c2a8e-91d4-4b0f-a2e7-5c18d9b04e61"]}`; string(stub.bodies[0]) != want {
		t.Errorf("the fact is %s, want %s", stub.bodies[0], want)
	}

	code, _, stderr = stub.merged(t, gitLabPushEnv(host, nil), "--installation-id", mergeNamespace)
	if code != 0 || !strings.Contains(stderr, "already held as token_verified, from a push to the protected branch main, so nothing changed") {
		t.Errorf("the job run again: exit %d, %s", code, stderr)
	}
}

func TestTheGitLabFactOfTheDocsIsWhatMergedSends(t *testing.T) {
	stub := newV14MergeStub(t)
	if code, _, stderr := stub.merged(t, gitLabPushEnv(gitLabMerges(t), nil), "--installation-id", mergeNamespace); code != 0 || len(stub.bodies) != 1 {
		t.Fatalf("exit %d, %d facts sent: %s", code, len(stub.bodies), stderr)
	}
	if page := readFile(t, filepath.Join(repositoryRoot, "docs", "export.md")); !strings.Contains(page, "```json\n"+string(stub.bodies[0])+"\n```\n") {
		t.Errorf("docs/export.md does not show the fact merged sends: %s", stub.bodies[0])
	}
}

// The merge id merged sends holds to the contract's MergeId.
func TestTheGitLabMergeIDHoldsToTheContract(t *testing.T) {
	schema := contractSchema(t, contractV14, "MergeId")
	if err := schema.Validate(gitLabMergeID); err != nil {
		t.Error(err)
	}
	if schema.Validate("gitlab.com/example/12") == nil {
		t.Error("the schema takes an id that is a path")
	}
}

// Each fact that reads unverified says why: the platform's version takes no
// run token from GitLab, the job holds none, or the branch is not protected.
func TestMergedOnGitLabSaysWhyAFactIsUnverified(t *testing.T) {
	const reads = "costroid: merge gitlab-4242-12 reads unverified because "
	for name, check := range map[string]struct {
		stub     func(*testing.T) *mergeStub
		version  contract
		env      map[string]string
		runToken string
		want     string
	}{
		"an earlier platform": {newV11MergeStub, contractV11, nil, "", reads + "integration/v0.11 takes no run token from GitLab CI\n"},
		"no ID token": {newV14MergeStub, contractV14, map[string]string{mergeTokenVariable: ""}, "",
			reads + "no run token went with it: give the job an ID token named COSTROID_PLATFORM_RUN_TOKEN, as https://docs.costroid.com/export shows\n"},
		"a branch that is not protected": {newV14MergeStub, contractV14, map[string]string{"CI_COMMIT_REF_PROTECTED": "false"}, testRunToken,
			reads + "the push was to a branch that is not protected, and a merge fact reads token_verified only from a protected branch\n"},
	} {
		t.Run(name, func(t *testing.T) {
			stub := check.stub(t)
			stub.unprotected = check.env["CI_COMMIT_REF_PROTECTED"] == "false"
			code, _, stderr := stub.merged(t, gitLabPushEnv(gitLabMerges(t), check.env), "--installation-id", mergeNamespace)
			if code != 0 || strings.Count(stderr, "\n") != 5 || !strings.HasSuffix(stderr, "merge request 12 of gitlab.com/example/tools/widgets: stored as unverified\n"+check.want+noRevertPath(check.version)+gitLabSwept) {
				t.Errorf("exit %d, stderr %q", code, stderr)
			}
			if got := stub.puts[0].Header.Get("Costroid-Run-Token"); got != check.runToken || string(stub.bodies[0]) != gitLabMergedFact {
				t.Errorf("sent %s with the run token %q", stub.bodies[0], got)
			}
		})
	}
}

// A refusal names a merge request, and the code's meaning.
func TestMergedOnGitLabNamesARefusal(t *testing.T) {
	stub := newV14MergeStub(t)
	stub.held[gitLabMergeID] = mergeDocument{Repo: "gitlab.com/example/tools/widgets", PullRequest: 12, MergedAt: "2026-11-20T00:00:00Z", MergeCommitSHA: tipCommit}
	stub.grades[gitLabMergeID] = tokenVerified
	code, _, stderr := stub.merged(t, gitLabPushEnv(gitLabMerges(t), map[string]string{"CI_COMMIT_REF_PROTECTED": "false", mergeTokenVariable: ""}), "--installation-id", mergeNamespace)
	if want := "409 MERGE_FACT_CONFLICT. Merge request 12 of gitlab.com/example/tools/widgets already holds a different fact, and a merge request merges once, so merged does not send it again\n"; code != exitRejected || !strings.Contains(stderr, want) {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

// What merged cannot send from GitLab CI ends before the platform is asked.
func TestMergedOnGitLabThatHasNothingToSendAsksThePlatformNothing(t *testing.T) {
	for name, check := range map[string]struct {
		env  map[string]string
		code int
		want string
	}{
		"a merge request's pipeline": {map[string]string{"CI_PIPELINE_SOURCE": "merge_request_event"}, 0,
			"costroid: on GitLab CI merged sends the merge facts of a push and the closures of a push, a schedule or a start by hand, and CI_PIPELINE_SOURCE is \"merge_request_event\", so nothing was sent\n"},
		"a tag": {map[string]string{"CI_COMMIT_BRANCH": ""}, 0,
			"costroid: on GitLab CI merged runs in the pipeline of a branch, and this pipeline is for a tag, so nothing was sent\n"},
		"a GitLab of the team's own under a namespace": {map[string]string{"CI_SERVER_HOST": "gitlab.example"}, exitFailure,
			"costroid: CI_SERVER_HOST is \"gitlab.example\", so this job sends under --installation-id gitlab-instance:gitlab.example, not gitlab-namespace:4410287\n"},
		"no job token": {map[string]string{"CI_JOB_TOKEN": ""}, exitFailure,
			"costroid: CI_JOB_TOKEN is not set: run merged in a GitLab CI job, which GitLab gives one\n"},
		"no job's number": {map[string]string{"CI_JOB_ID": ""}, exitFailure,
			"costroid: CI_PIPELINE_ID is \"88120\" and CI_JOB_ID \"\", not numbers, so no sweep id can be derived\n"},
		"a short commit": {map[string]string{"CI_COMMIT_SHA": "9f2c6e1"}, exitFailure,
			"costroid: CI_COMMIT_SHA is \"9f2c6e1\", not a full commit, so no pushed commit can be read\n"},
		"no project's number": {map[string]string{"CI_PROJECT_ID": "widgets"}, exitFailure,
			"costroid: CI_PROJECT_ID is \"widgets\", not a number, so no merge id can be derived\n"},
		"no project's path": {map[string]string{"CI_PROJECT_PATH": ""}, exitFailure,
			"costroid: CI_SERVER_HOST and CI_PROJECT_PATH name no repository that costroid/repo can hold\n"},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newV14MergeStub(t)
			code, stdout, stderr := stub.merged(t, gitLabPushEnv(gitLabMerges(t), check.env), "--installation-id", mergeNamespace)
			want := check.want
			if check.code != 0 {
				want += seeTroubleshooting
			}
			if code != check.code || stdout != "" || stderr != want || len(stub.requests) != 0 {
				t.Errorf("exit %d, stdout %q, stderr %q, want %q; the platform was asked %q", code, stdout, stderr, want, stub.requests)
			}
		})
	}
}

// A refused read, a token that is no ID token, and a --since that names no
// day each end with a line, and send nothing.
func TestMergedOnGitLabStopsAtWhatItCannotRead(t *testing.T) {
	stub, host := newV14MergeStub(t), gitLabMerges(t)
	host.Fail = map[string]int{"GET /repository/commits/": http.StatusForbidden}
	code, _, stderr := stub.merged(t, gitLabPushEnv(host, nil), "--installation-id", mergeNamespace)
	if code != exitFailure || !strings.HasPrefix(stderr, "costroid: ask GitLab which merge requests commit "+tipCommit+" closed: ") {
		t.Errorf("a refused list: exit %d, %s", code, stderr)
	}
	host.Fail = nil
	code, _, stderr = stub.merged(t, gitLabPushEnv(host, map[string]string{mergeTokenVariable: "$NOT_SET"}), "--installation-id", mergeNamespace)
	if code != exitFailure || !strings.Contains(stderr, "costroid: COSTROID_PLATFORM_RUN_TOKEN does not hold an ID token: set it only through the job's id_tokens\n") {
		t.Errorf("no ID token: exit %d, %s", code, stderr)
	}
	code, _, stderr = stub.merged(t, gitLabPushEnv(host, nil), "--installation-id", mergeNamespace, "--since", "2026-13-01")
	if code != 2 || !strings.Contains(stderr, "--since takes a day as YYYY-MM-DD") {
		t.Errorf("--since: exit %d, %s", code, stderr)
	}
	if len(stub.puts) != 0 {
		t.Errorf("%d facts were sent", len(stub.puts))
	}
}

// sweepGitLab is a GitLab with, inside the sweep's 14 days: 14 closed without
// a merge, 15 open again after a close, 16 merged by a push whose job failed,
// and 17 open. 18 closed without a merge before them.
func sweepGitLab(t *testing.T) *scmtest.GitLab {
	t.Helper()
	host := gitLabMerges(t)
	day := func(n int) time.Time { return sweepNow.Add(-time.Duration(n) * 24 * time.Hour) }
	host.Merges = append(host.Merges,
		scmtest.MergeRequest{Number: 14, State: "closed", UpdatedAt: day(2), ClosedAt: day(3)},
		scmtest.MergeRequest{Number: 15, State: "opened", UpdatedAt: day(1)},
		scmtest.MergeRequest{Number: 16, State: "merged", MergedAt: day(4), MergeCommitSHA: merge1488},
		scmtest.MergeRequest{Number: 17, State: "opened", UpdatedAt: day(5)},
		scmtest.MergeRequest{Number: 18, State: "closed", UpdatedAt: day(20), ClosedAt: day(20)},
	)
	return host
}

// After the facts of a push, merged sends the merge a failed job missed, asks
// which merge requests hold a closure, withdraws that of the one open again,
// sends the one that closed without a merge, and states the sweep. The
// contract takes GitLab's ID token with a merge fact alone, so the closure
// paths get none.
func TestMergedOnGitLabSweepsWhatClosedWithoutAMerge(t *testing.T) {
	const repo = "gitlab.com/example/tools/widgets"
	stub, host := newV14MergeStub(t), sweepGitLab(t)
	stub.closures.held["gitlab-4242-15"] = storedClosure{closureDocument{repo, 15, "2026-12-01T09:00:00Z"}, unverified}
	code, _, stderr := stub.merged(t, gitLabPushEnv(host, nil), "--installation-id", mergeNamespace)
	const at = " of " + repo + ": "
	want := mergedVersionLine(contractV14) +
		"costroid: merge gitlab-4242-12, merge request 12" + at + "stored as token_verified, from a push to the protected branch main\n" +
		"costroid: merge gitlab-4242-16, merge request 16" + at + "no push job sent it, so the sweep did; stored as unverified\n" +
		"costroid: closure gitlab-4242-15, merge request 15" + at + "withdrawn, because the merge request is open again\n" +
		"costroid: closure gitlab-4242-14, merge request 14" + at + "stored as unverified\n" + noRevertPath(contractV14) + gitLabSwept
	if code != 0 || stderr != want {
		t.Fatalf("exit %d, stderr %q, want %q", code, stderr, want)
	}
	if want := []string{"GET /closures", "DELETE /closures/gitlab-4242-15", "PUT /closures/gitlab-4242-14", "PUT /sweeps/" + gitLabSweepID}; !slices.Equal(stub.closures.calls, want) {
		t.Errorf("the closure paths were asked %q, want %q", stub.closures.calls, want)
	}
	if slices.ContainsFunc(stub.closures.tokens, func(token string) bool { return token != "" }) {
		t.Errorf("a closure path was given a run token: %q", stub.closures.tokens)
	}
	if got, want := string(stub.closures.bodies["PUT /closures/gitlab-4242-14"]), `{"repo":"`+repo+`","pull_request":14,"closed_at":"2026-12-03T03:17:04Z"}`; got != want {
		t.Errorf("the closure is %s, want %s", got, want)
	}
	if got := stub.closures.sweeps[gitLabSweepID]; got != (sweepDocument{repo, sweepFrom, sweepTo, false}) {
		t.Errorf("the sweep is %+v", got)
	}

	// The next job sends no closure the platform holds, and states its sweep.
	stub.closures.calls = nil
	code, _, stderr = stub.merged(t, gitLabPushEnv(host, map[string]string{"CI_JOB_ID": "731906"}), "--installation-id", mergeNamespace)
	if want := []string{"GET /closures", "PUT /sweeps/gitlab-4242-88120-731906"}; code != 0 || !slices.Equal(stub.closures.calls, want) {
		t.Errorf("the job run again: exit %d, asked %q, want %q:\n%s", code, stub.closures.calls, want, stderr)
	}
}

// A push that merged nothing, a schedule and a pipeline started by hand each
// sweep, and the last two ask about no commit.
func TestMergedOnGitLabSweepsWithNoMergeToState(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"a push that merged nothing": {"CI_COMMIT_SHA": otherMerge},
		"a schedule":                 {"CI_PIPELINE_SOURCE": "schedule"},
		"a start by hand":            {"CI_PIPELINE_SOURCE": "web"},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newV14MergeStub(t)
			want := mergedVersionLine(contractV14) + noRevertPath(contractV14) + gitLabSwept
			if env["CI_COMMIT_SHA"] != "" {
				want = "costroid: the push to " + otherMerge + " closed no merge request, so no merge fact was sent\n" + want
			}
			code, _, stderr := stub.merged(t, gitLabPushEnv(gitLabMerges(t), env), "--installation-id", mergeNamespace)
			if code != 0 || stderr != want || len(stub.puts) != 0 {
				t.Errorf("exit %d, stderr %q, want %q", code, stderr, want)
			}
		})
	}
}

// --since reaches past the 14 days, here to the merge request that closed 20
// days ago and to the merge of 12.
func TestMergedOnGitLabSweepsFromSince(t *testing.T) {
	stub := newV14MergeStub(t)
	code, _, stderr := stub.merged(t, gitLabPushEnv(sweepGitLab(t), map[string]string{"CI_PIPELINE_SOURCE": "web"}), "--installation-id", mergeNamespace, "--since", "2026-11-01")
	if code != 0 || stub.closures.sweeps[gitLabSweepID].From != "2026-11-01T00:00:00Z" || stub.held[gitLabMergeID].PullRequest != 12 || stub.closures.held["gitlab-4242-18"].grade != unverified {
		t.Errorf("exit %d, the sweep %+v, the closures %v:\n%s", code, stub.closures.sweeps, stub.closures.held, stderr)
	}
}

// Each line of a sweep on GitLab names a merge request and GitLab.
func TestMergedOnGitLabSaysWhyItSentNoSweep(t *testing.T) {
	for name, check := range map[string]struct {
		set  func(*mergeStub, *scmtest.GitLab)
		code int
		want string
	}{
		"a refused list": {func(_ *mergeStub, host *scmtest.GitLab) {
			host.Fail = map[string]int{"GET /merge_requests": http.StatusForbidden}
		}, exitFailure, "costroid: ask GitLab for the closed merge requests: "},
		"a merge with no commit": {func(_ *mergeStub, host *scmtest.GitLab) { host.Merges[3].MergeCommitSHA = "" }, 0,
			"costroid: warning: GitLab names merge request 16 merged with no merge commit, so the sweep sends no merge fact for it\n"},
		"a merge fact in a closure's place": {func(stub *mergeStub, _ *scmtest.GitLab) { stub.closures.merged[14] = true }, 0,
			"costroid: closure gitlab-4242-14, merge request 14 of gitlab.com/example/tools/widgets: the merge request holds a merge fact, so the merge stands and no closure was stored\n"},
	} {
		t.Run(name, func(t *testing.T) {
			stub, host := newV14MergeStub(t), sweepGitLab(t)
			check.set(stub, host)
			code, _, stderr := stub.merged(t, gitLabPushEnv(host, map[string]string{"CI_PIPELINE_SOURCE": "schedule"}), "--installation-id", mergeNamespace)
			if code != check.code || !strings.Contains(stderr, check.want) || strings.Contains(stderr, "pull request") {
				t.Errorf("exit %d, stderr lacks %q:\n%s", code, check.want, stderr)
			}
		})
	}
}

// --dry-run prints the fact and reaches GitLab alone, on a self-managed
// instance too, where a person can see what a push merged.
func TestMergedOnGitLabDryRunReachesGitLabAlone(t *testing.T) {
	stub := newV14MergeStub(t)
	code, stdout, stderr := stub.merged(t, gitLabPushEnv(gitLabMerges(t), map[string]string{"CI_SERVER_HOST": "gitlab.example", platformTokenVariable: ""}), "--installation-id", mergeNamespace, "--dry-run")
	want := `{"schema":"costroid.merged-fact/0.1","merge_id":"gitlab-1822b35e810d-4242-12","document":` + strings.Replace(gitLabMergedFact, "gitlab.com/", "gitlab.example/", 1) + "}\n"
	if code != 0 || stdout != want || stderr != "costroid: --dry-run printed 1 merge facts and sent none\n" || len(stub.requests) != 0 {
		t.Errorf("exit %d, stdout %q, want %q, stderr %q, requests %q", code, stdout, want, stderr, stub.requests)
	}
	code, stdout, _ = stub.merged(t, gitLabPushEnv(sweepGitLab(t), nil), "--installation-id", mergeNamespace, "--dry-run")
	closure := `{"schema":"costroid.merged-closure/0.1","closure_id":"gitlab-4242-14","document":{"repo":"gitlab.com/example/tools/widgets","pull_request":14,"closed_at":"2026-12-03T03:17:04Z"}}` + "\n"
	if code != 0 || strings.Count(stdout, "\n") != 3 || !strings.HasSuffix(stdout, closure) || len(stub.requests) != 0 {
		t.Errorf("exit %d, stdout %q lacks %q", code, stdout, closure)
	}
}

// The template's job runs what merged reads: the command line, the variable of
// its ID token, and the audience the contract gives it.
func TestTheGitLabTemplateRunsMergedAsItReadsItsJob(t *testing.T) {
	var template struct {
		Merged struct {
			IDTokens map[string]struct {
				Aud string `yaml:"aud"`
			} `yaml:"id_tokens"`
			Script []string `yaml:"script"`
		} `yaml:"costroid:merged"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, filepath.Join(repositoryRoot, "recipes", "gitlab-ci.yml"))), &template); err != nil {
		t.Fatal(err)
	}
	filled := strings.NewReplacer(`"`, "", "$COSTROID_PLATFORM_URL", "https://app.costroid.com", "$installation", mergeNamespace,
		"$COSTROID_PLATFORM_AUDIENCE", "https://app.costroid.com/tenants/"+testTenant)
	const installation = `installation="gitlab-namespace:$CI_PROJECT_NAMESPACE_ID"
[ "$CI_SERVER_HOST" = gitlab.com ] || installation="gitlab-instance:$CI_SERVER_HOST"
`
	if len(template.Merged.Script) != 1 || len(template.Merged.IDTokens) != 1 {
		t.Fatalf("the job holds %+v", template.Merged)
	}
	for expansion, since := range map[string]string{"": "", "--since 2026-09-07": "2026-09-07"} {
		script, named := strings.CutPrefix(template.Merged.Script[0], installation)
		line, optional := strings.CutSuffix(script, " ${COSTROID_SINCE:+--since \"$COSTROID_SINCE\"}\n")
		words, found := strings.CutPrefix(filled.Replace(line)+" "+expansion, "costroid merged ")
		flags, err := parseMerged(strings.Fields(words), io.Discard, io.Discard)
		if !named || !found || !optional || err != nil || flags.installation != mergeNamespace || flags.since != since {
			t.Errorf("the job runs %q: %+v, %v", template.Merged.Script[0], flags, err)
		}
	}
	if got, want := filled.Replace(template.Merged.IDTokens[mergeTokenVariable].Aud), rowsAudience+testTenant+"/rows"; got != want {
		t.Errorf("the ID token's audience is %q, want %q", got, want)
	}
}
