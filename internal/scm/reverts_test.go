package scm_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const parentSHA = "2222222222222222222222222222222222222222"

// TestGitHubReadsWhatAPullRequestReverted reads a merged pull request by its
// number and by a commit of it, its messages, and its files over more than a
// page, and takes a number and a commit GitHub does not know as none.
func TestGitHubReadsWhatAPullRequestReverted(t *testing.T) {
	stub := scmtest.New(t)
	var files []scmtest.File
	for index := range 101 {
		files = append(files, scmtest.File{Name: fmt.Sprintf("a%d", index)})
	}
	files[100].Previous = "older"
	stub.Pulls = []scmtest.Pull{
		{Number: 7, State: "closed", MergedAt: minute(10), MergeCommitSHA: sampleSHA, Title: "Add a table", Commits: []string{movedSHA}, Messages: map[string]string{movedSHA: "Add a table\n\nWith a key."}, Files: files},
		{Number: 8, State: "open", Commits: []string{movedSHA}},
	}
	host, ctx := adapter(t, stub), context.Background()
	if pull, merged, err := host.MergedPull(ctx, 7); err != nil || !merged || pull.Number != 7 || !pull.MergedAt.Equal(minute(10)) || pull.MergeCommitSHA != sampleSHA {
		t.Errorf("read %+v, %v, %v", pull, merged, err)
	}
	if pull, merged, err := host.MergedPull(ctx, 8); err != nil || merged {
		t.Errorf("read the open %+v, %v, %v", pull, merged, err)
	}
	for _, commit := range []string{movedSHA, sampleSHA} {
		if pulls, err := host.PullsWith(ctx, commit); err != nil || len(pulls) != 1 || pulls[0].Number != 7 || pulls[0].MergeCommitSHA != sampleSHA {
			t.Errorf("%s belongs to %+v, %v", commit, pulls, err)
		}
	}
	if messages, err := host.Messages(ctx, scm.ChangedPull{Number: 7}); err != nil || !slices.Equal(messages, []string{"Add a table\n\nWith a key."}) {
		t.Errorf("the messages are %q, %v", messages, err)
	}
	if read, err := host.PullFiles(ctx, 7); err != nil || len(read) != 101 || read[0].Name != "a0" || read[100].Previous != "older" {
		t.Errorf("read %d files, %v", len(read), err)
	}
	for status, known := range map[int]bool{http.StatusNotFound: true, http.StatusUnprocessableEntity: true, http.StatusForbidden: false} {
		stub.Fail = map[string]int{"GET /repos": status}
		pulls, err := host.PullsWith(ctx, parentSHA)
		if (err == nil) != known || pulls != nil {
			t.Errorf("a commit GitHub answers %d for: %+v, %v", status, pulls, err)
		}
		if _, merged, err := host.MergedPull(ctx, 9); (err == nil) != known || merged {
			t.Errorf("a number GitHub answers %d for: %v, %v", status, merged, err)
		}
	}
}

// TestALongPageOfPullRequestsIsRead reads a page of pull requests whose
// descriptions are as long as GitHub takes.
func TestALongPageOfPullRequestsIsRead(t *testing.T) {
	stub := scmtest.New(t)
	for number := 1; number <= 100; number++ {
		stub.Pulls = append(stub.Pulls, scmtest.Pull{Number: number, State: "closed", UpdatedAt: minute(50), MergedAt: minute(40), MergeCommitSHA: sampleSHA, Body: strings.Repeat("a", 65536)})
	}
	if list, err := adapter(t, stub).PullsChangedSince(context.Background(), "closed", minute(0)); err != nil || len(list.Pulls) != 100 {
		t.Errorf("read %d, %v", len(list.Pulls), err)
	}
}

// TestGitLabReadsWhatAMergeRequestReverted takes a merge request a commit
// merged whole: by a merge commit, by a squash, and by a fast-forward merge of
// one commit. A fast-forward merge of two names the last alone, so it is none.
func TestGitLabReadsWhatAMergeRequestReverted(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name    string
		request scmtest.MergeRequest
		parents []string
		whole   bool
	}{
		{"a merge commit", scmtest.MergeRequest{Head: movedSHA, MergeCommitSHA: sampleSHA}, nil, true},
		{"a squash", scmtest.MergeRequest{Head: movedSHA, SquashCommitSHA: sampleSHA}, nil, true},
		{"a fast-forward merge of one commit", scmtest.MergeRequest{Head: sampleSHA, Base: parentSHA}, []string{parentSHA}, true},
		{"a fast-forward merge of two", scmtest.MergeRequest{Head: sampleSHA, Base: parentSHA}, []string{movedSHA}, false},
	} {
		stub := scmtest.NewGitLab(t)
		stub.Landed = map[string]scmtest.Landed{sampleSHA: {Message: "Revert \"Add a table\"", Parents: c.parents}}
		c.request.Number, c.request.State, c.request.MergedAt = 3, "merged", minute(10)
		stub.Merges = []scmtest.MergeRequest{c.request, {Number: 4, State: "opened"}}
		host := gitLabAdapter(t, stub)
		if pulls, err := host.PullsWith(ctx, sampleSHA); err != nil || (len(pulls) == 1) != c.whole || c.whole && (pulls[0].Number != 3 || !pulls[0].MergedAt.Equal(minute(10))) {
			t.Errorf("%s: %+v, %v", c.name, pulls, err)
		}
		if pull, merged, err := host.MergedPull(ctx, 3); err != nil || !merged || pull.MergeCommitSHA != sampleSHA {
			t.Errorf("%s: read %+v, %v, %v", c.name, pull, merged, err)
		}
		for _, number := range []int{4, 5} {
			if _, merged, err := host.MergedPull(ctx, number); err != nil || merged {
				t.Errorf("merge request %d: %v, %v", number, merged, err)
			}
		}
		if messages, err := host.Messages(ctx, scm.ChangedPull{Number: 3, MergeCommitSHA: sampleSHA}); err != nil || !slices.Equal(messages, []string{"Revert \"Add a table\""}) {
			t.Errorf("the message is %q, %v", messages, err)
		}
		if messages, err := host.Messages(ctx, scm.ChangedPull{Number: 3, MergeCommitSHA: movedSHA}); err == nil {
			t.Errorf("a commit that is not there reads %q", messages)
		}
	}
}
