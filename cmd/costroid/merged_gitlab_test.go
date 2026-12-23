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
	gitLabMergedFact = `{"repo":"gitlab.com/example/tools/widgets","pull_request":12,"merged_at":"2026-11-21T10:07:52Z","merge_commit_sha":"` + tipCommit + `"}`
)

// newV14MergeStub is a platform that states every version merged sends by.
func newV14MergeStub(t *testing.T) *mergeStub {
	t.Helper()
	stub := newV11MergeStub(t)
	stub.states[contractV14.path()] = contractV14
	return stub
}

// gitLabMerges is a GitLab whose merge request 12 the pushed commit closed.
func gitLabMerges(t *testing.T) *scmtest.GitLab {
	t.Helper()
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
		"costroid: merge gitlab-4242-12 names 1 opportunity: 3f6c2a8e-91d4-4b0f-a2e7-5c18d9b04e61\n"
	if code != 0 || stderr != want {
		t.Fatalf("exit %d, stderr %q, want %q", code, stderr, want)
	}
	if want := `{"schema":"costroid.merged/0.1","merge_id":"gitlab-4242-12","pull_request":12,"status":201,"run_identity":"token_verified","ref":"refs/heads/main"}` + "\n"; stdout != want {
		t.Errorf("--json printed %q, want %q", stdout, want)
	}
	if want := []string{"GET /api/integration/v0.14/identity", "PUT /api/integration/v0.14/merges/" + gitLabMergeID}; !slices.Equal(stub.requests, want) {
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
		env      map[string]string
		runToken string
		want     string
	}{
		"an earlier platform": {newV11MergeStub, nil, "", reads + "integration/v0.11 takes no run token from GitLab CI\n"},
		"no ID token": {newV14MergeStub, map[string]string{mergeTokenVariable: ""}, "",
			reads + "no run token went with it: give the job an ID token named COSTROID_PLATFORM_RUN_TOKEN, as https://docs.costroid.com/export shows\n"},
		"a branch that is not protected": {newV14MergeStub, map[string]string{"CI_COMMIT_REF_PROTECTED": "false"}, testRunToken,
			reads + "the push was to a branch that is not protected, and a merge fact reads token_verified only from a protected branch\n"},
	} {
		t.Run(name, func(t *testing.T) {
			stub := check.stub(t)
			stub.unprotected = check.env["CI_COMMIT_REF_PROTECTED"] == "false"
			code, _, stderr := stub.merged(t, gitLabPushEnv(gitLabMerges(t), check.env), "--installation-id", mergeNamespace)
			if code != 0 || strings.Count(stderr, "\n") != 3 || !strings.HasSuffix(stderr, "merge request 12 of gitlab.com/example/tools/widgets: stored as unverified\n"+check.want) {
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
			"costroid: on GitLab CI merged sends the merge facts of a push, and CI_PIPELINE_SOURCE is \"merge_request_event\", so nothing was sent\n"},
		"a tag": {map[string]string{"CI_COMMIT_BRANCH": ""}, 0,
			"costroid: on GitLab CI merged sends the merge facts of a push to a branch, and this pipeline is for a tag, so nothing was sent\n"},
		"a push that merged nothing": {map[string]string{"CI_COMMIT_SHA": otherMerge}, 0,
			"costroid: the push to " + otherMerge + " closed no merge request, so no merge fact was sent\n"},
		"a self-managed GitLab": {map[string]string{"CI_SERVER_HOST": "gitlab.example"}, exitFailure,
			"costroid: CI_SERVER_HOST is \"gitlab.example\", and Costroid Platform binds a GitLab namespace only on gitlab.com, so it takes no merge fact from here\n"},
		"no job token": {map[string]string{"CI_JOB_TOKEN": ""}, exitFailure,
			"costroid: CI_JOB_TOKEN is not set: run merged in a GitLab CI job, which GitLab gives one\n"},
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

// A refused read, a token that is no ID token, and --since each end with a
// line, and send nothing.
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
	code, _, stderr = stub.merged(t, gitLabPushEnv(host, nil), "--installation-id", mergeNamespace, "--since", "2026-12-01")
	if code != 2 || !strings.Contains(stderr, "on GitLab CI merged sends the merge facts of a push alone") {
		t.Errorf("--since: exit %d, %s", code, stderr)
	}
	if len(stub.puts) != 0 {
		t.Errorf("%d facts were sent", len(stub.puts))
	}
}

// --dry-run prints the fact and reaches GitLab alone, on a self-managed
// instance too, where a person can see what a push merged.
func TestMergedOnGitLabDryRunReachesGitLabAlone(t *testing.T) {
	stub := newV14MergeStub(t)
	code, stdout, stderr := stub.merged(t, gitLabPushEnv(gitLabMerges(t), map[string]string{"CI_SERVER_HOST": "gitlab.example", platformTokenVariable: ""}), "--installation-id", mergeNamespace, "--dry-run")
	want := `{"schema":"costroid.merged-fact/0.1","merge_id":"gitlab-4242-12","document":` + strings.Replace(gitLabMergedFact, "gitlab.com/", "gitlab.example/", 1) + "}\n"
	if code != 0 || stdout != want || stderr != "costroid: --dry-run printed 1 merge facts and sent none\n" || len(stub.requests) != 0 {
		t.Errorf("exit %d, stdout %q, want %q, stderr %q, requests %q", code, stdout, want, stderr, stub.requests)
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
	filled := strings.NewReplacer(`"`, "", "$COSTROID_PLATFORM_URL", "https://app.costroid.com", "$CI_PROJECT_NAMESPACE_ID", "4410287",
		"$COSTROID_PLATFORM_AUDIENCE", "https://app.costroid.com/tenants/"+testTenant)
	if len(template.Merged.Script) != 1 || len(template.Merged.IDTokens) != 1 {
		t.Fatalf("the job holds %+v", template.Merged)
	}
	words, found := strings.CutPrefix(filled.Replace(template.Merged.Script[0]), "costroid merged ")
	flags, err := parseMerged(strings.Fields(words), io.Discard, io.Discard)
	if !found || err != nil || flags.installation != mergeNamespace {
		t.Errorf("the job runs %q: %+v, %v", template.Merged.Script[0], flags, err)
	}
	if got, want := filled.Replace(template.Merged.IDTokens[mergeTokenVariable].Aud), rowsAudience+testTenant+"/rows"; got != want {
		t.Errorf("the ID token's audience is %q, want %q", got, want)
	}
}
