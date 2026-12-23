package scm_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// personalGitHub is an adapter that may hold any account's token.
func personalGitHub(t *testing.T, stub *scmtest.Stub) *scm.GitHub {
	t.Helper()
	host, err := scm.NewGitHub(scm.GitHubOptions{API: stub.Server.URL, Repository: scmtest.Repository, Tokens: scm.StaticToken(stub.Token), Client: &http.Client{}, AnyAccount: true})
	if err != nil {
		t.Fatal(err)
	}
	return host
}

// TestReadPullSaysWhatTheHostSays reads an open pull request, a closed one and
// a fork's from each host.
func TestReadPullSaysWhatTheHostSays(t *testing.T) {
	gitHub, gitLab, azure := scmtest.New(t), scmtest.NewGitLab(t), scmtest.NewAzure(t)
	gitHub.Head, gitHub.BaseBranch, gitHub.HeadRepository, gitHub.Branches = sampleSHA, "main", scmtest.Repository, map[string]string{"main": movedSHA}
	gitLab.Head, gitLab.Target, gitLab.Branches = sampleSHA, "main", map[string]string{"main": movedSHA}
	azure.Personal, azure.Branches, azure.TargetSHA = true, map[string]string{"change": sampleSHA, "main": movedSHA}, movedSHA
	byPath, err := scm.NewGitLab(scm.GitLabOptions{API: gitLab.API(), Project: scmtest.GitLabPath, Tokens: scm.StaticToken(gitLab.Token), Client: &http.Client{}})
	if err != nil {
		t.Fatal(err)
	}
	byName, err := scm.NewAzure(scm.AzureOptions{Collection: azure.Collection(), Project: "shop", Repository: "widgets", Tokens: scm.StaticToken(azure.Token), Client: &http.Client{}, Personal: true})
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		host   scm.PullReader
		number int
		close  func()
		fork   func()
	}{
		"GitHub":      {personalGitHub(t, gitHub), 3, func() { gitHub.Closed = true }, func() { gitHub.HeadRepository = "stranger/widgets" }},
		"GitLab":      {byPath, scmtest.GitLabRequest, func() { gitLab.Closed = true }, func() { gitLab.Fork = true }},
		"Azure Repos": {byName, scmtest.AzurePullRequest, func() { azure.Closed = true }, func() { azure.Fork = true }},
	} {
		want := scm.Pull{Open: true, HeadSHA: sampleSHA, BaseBranch: "main", BaseSHA: movedSHA}
		if got, err := c.host.ReadPull(context.Background(), c.number); err != nil || got != want {
			t.Errorf("%s: %+v, %v, want %+v", name, got, err, want)
		}
		c.fork()
		if got, err := c.host.ReadPull(context.Background(), c.number); err != nil || !got.Fork {
			t.Errorf("%s, a fork: %+v, %v", name, got, err)
		}
		c.close()
		if got, err := c.host.ReadPull(context.Background(), c.number); err != nil || got.Open {
			t.Errorf("%s, closed: %+v, %v", name, got, err)
		}
	}
}

// TestAPersonsTokenPostsTheCommentAlone posts under a person's token, which
// GitHub takes no check from, and edits the same comment the second time and
// no other account's.
func TestAPersonsTokenPostsTheCommentAlone(t *testing.T) {
	ctx, stub := context.Background(), scmtest.New(t)
	stub.Person, stub.App = "octocat", "costroid-check"
	stub.Comments = []scmtest.Comment{{ID: 1, Body: marker + " another's", Login: "github-actions[bot]"}}
	host := personalGitHub(t, stub)
	if _, err := host.PostCheck(ctx, scm.CheckRun{Name: "costroid", HeadSHA: sampleSHA}); !errors.Is(err, scm.ErrNoCheck) {
		t.Errorf("the check: %v", err)
	}
	for _, body := range []string{marker + " first", marker + " second"} {
		if err := host.UpsertComment(ctx, 3, marker, body); err != nil {
			t.Fatal(err)
		}
	}
	if len(stub.Comments) != 2 || stub.Comments[0].Body != marker+" another's" || stub.Comments[1].Body != marker+" second" {
		t.Errorf("the comments: %+v", stub.Comments)
	}
	// An App whose token may write no check has no account to ask for.
	stub.Person, stub.Fail = "", map[string]int{"POST /repos/example/widgets/check-runs": http.StatusForbidden}
	host = personalGitHub(t, stub)
	if _, err := host.PostCheck(ctx, scm.CheckRun{}); !errors.Is(err, scm.ErrNoCheck) {
		t.Errorf("the check of an App that may write none: %v", err)
	}
	if err := host.UpsertComment(ctx, 3, marker, marker); err == nil || !strings.Contains(err.Error(), "the right to write checks") || len(stub.Comments) != 2 {
		t.Errorf("the comment of an App that may write no check: %v", err)
	}
	// One that may has its account in the check's answer.
	stub.Fail = map[string]int{}
	host = personalGitHub(t, stub)
	if _, err := host.PostCheck(ctx, scm.CheckRun{Name: "costroid", HeadSHA: sampleSHA}); err != nil {
		t.Fatal(err)
	}
	if err := host.UpsertComment(ctx, 3, marker, marker+" the App's"); err != nil || len(stub.Comments) != 3 {
		t.Errorf("the App's comment: %v, %+v", err, stub.Comments)
	}
}

// TestCommitStatusIsTheNewestOfItsName reads one status on each host, among
// others of the commit, and among its own at another commit.
func TestCommitStatusIsTheNewestOfItsName(t *testing.T) {
	const name = "atlantis/plan"
	gitHub, gitLab, azure := scmtest.New(t), scmtest.NewGitLab(t), scmtest.NewAzure(t)
	azure.Personal, azure.Pushes = true, []string{movedSHA, sampleSHA}
	byPath, err := scm.NewGitLab(scm.GitLabOptions{API: gitLab.API(), Project: scmtest.GitLabPath, Tokens: scm.StaticToken(gitLab.Token), Client: &http.Client{}})
	if err != nil {
		t.Fatal(err)
	}
	byName, err := scm.NewAzure(scm.AzureOptions{Collection: azure.Collection(), Project: "shop", Repository: "widgets", Tokens: scm.StaticToken(azure.Token), Client: &http.Client{}, Personal: true})
	if err != nil {
		t.Fatal(err)
	}
	for host, c := range map[string]struct {
		reader               scm.StatusReader
		statuses             *[]scmtest.CommitStatus
		open, passed, failed string
	}{
		"GitHub":      {personalGitHub(t, gitHub), &gitHub.Statuses, "pending", "success", "failure"},
		"GitLab":      {byPath, &gitLab.Statuses, "running", "success", "failed"},
		"Azure Repos": {byName, &azure.Statuses, "pending", "succeeded", "failed"},
	} {
		read := func(want scm.Status) {
			t.Helper()
			if got, err := c.reader.CommitStatus(context.Background(), scmtest.AzurePullRequest, sampleSHA, name); err != nil || got != want {
				t.Errorf("%s: %s, %v, want %s", host, got, err, want)
			}
		}
		leave := func(commit, name, state string) {
			*c.statuses = append(*c.statuses, scmtest.CommitStatus{Commit: commit, Name: name, State: state})
		}
		leave(movedSHA, name, c.passed)
		leave(sampleSHA, name+": shop/default", c.passed)
		read(scm.StatusAbsent)
		leave(sampleSHA, name, c.open)
		read(scm.StatusOpen)
		leave(sampleSHA, name, c.failed)
		read(scm.StatusFailed)
		for range 120 {
			leave(sampleSHA, "atlantis/apply", c.passed)
		}
		read(scm.StatusFailed)
		leave(sampleSHA, name, c.passed)
		leave(movedSHA, name, c.failed)
		read(scm.StatusPassed)
	}
}
