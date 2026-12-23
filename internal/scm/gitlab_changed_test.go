package scm_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// TestGitLabPullsChangedSinceReadsClosedAndMergedAsOneList joins GitLab's two
// lists of merge requests that ended. Each merged one carries the commit it
// put on its target branch and its description, and each closed one the
// instant it closed. The open list holds those that are open, each updated
// since.
func TestGitLabPullsChangedSinceReadsClosedAndMergedAsOneList(t *testing.T) {
	stub := scmtest.NewGitLab(t)
	stub.ListDate = minute(95)
	stub.Merges = []scmtest.MergeRequest{
		{Number: 1, State: "closed", UpdatedAt: minute(90), ClosedAt: minute(80)},
		{Number: 2, State: "merged", MergedAt: minute(70), MergeCommitSHA: sampleSHA, Description: "Smaller"},
		{Number: 3, State: "closed", ClosedAt: minute(29)},
		{Number: 4, State: "opened", UpdatedAt: minute(60)},
		{Number: 5, State: "opened", UpdatedAt: minute(10)},
		{Number: 6, State: "merged", UpdatedAt: minute(85), MergedAt: minute(20), Head: sampleSHA},
	}
	host := gitLabAdapter(t, stub)
	list, err := host.PullsChangedSince(context.Background(), "closed", minute(30))
	if err != nil || !list.Reached.IsZero() || list.Moved || !list.AsOf.Equal(minute(95)) {
		t.Fatalf("the list %+v, %v", list, err)
	}
	want := []scm.ChangedPull{
		{Number: 1, ClosedAt: minute(80), UpdatedAt: minute(90)},
		{Number: 6, Merged: true, ClosedAt: minute(20), MergedAt: minute(20), MergeCommitSHA: sampleSHA, UpdatedAt: minute(85)},
		{Number: 2, Merged: true, ClosedAt: minute(70), MergedAt: minute(70), MergeCommitSHA: sampleSHA, Body: "Smaller", UpdatedAt: minute(70)},
	}
	if !slices.Equal(list.Pulls, want) {
		t.Errorf("ended %+v, want %+v", list.Pulls, want)
	}
	open, err := host.PullsChangedSince(context.Background(), "open", minute(30))
	if err != nil || !slices.Equal(changedNumbers(open.Pulls), []int{4}) {
		t.Errorf("open %v, %v", changedNumbers(open.Pulls), err)
	}
	if _, err := host.PullsChangedSince(context.Background(), "locked", minute(30)); err == nil {
		t.Error("a list in another state was asked for")
	}
}

// TestGitLabPullsChangedSinceTakesTheMergeOfARequestOnBothLists holds a merge
// request that closed, opened again and merged between the two reads.
func TestGitLabPullsChangedSinceTakesTheMergeOfARequestOnBothLists(t *testing.T) {
	stub := scmtest.NewGitLab(t)
	stub.Merges = []scmtest.MergeRequest{
		{Number: 7, State: "closed", ClosedAt: minute(50)},
		{Number: 7, State: "merged", MergedAt: minute(60), MergeCommitSHA: sampleSHA},
	}
	list, err := gitLabAdapter(t, stub).PullsChangedSince(context.Background(), "closed", minute(30))
	if err != nil || len(list.Pulls) != 1 || !list.Pulls[0].Merged {
		t.Errorf("the list %+v, %v", list.Pulls, err)
	}
}

// TestGitLabPullsChangedSinceSaysWhereTheBoundStoppedEither holds 1,001 merge
// requests that merged and one that closed: the list is whole only from the
// oldest merge it read.
func TestGitLabPullsChangedSinceSaysWhereTheBoundStoppedEither(t *testing.T) {
	stub := scmtest.NewGitLab(t)
	stub.Merges = []scmtest.MergeRequest{{Number: 5000, State: "closed", ClosedAt: minute(1)}}
	for number := range 1001 {
		stub.Merges = append(stub.Merges, scmtest.MergeRequest{Number: number + 1, State: "merged", MergedAt: minute(10 + number), MergeCommitSHA: sampleSHA})
	}
	list, err := gitLabAdapter(t, stub).PullsChangedSince(context.Background(), "closed", minute(0))
	if err != nil || len(list.Pulls) != 1001 || !list.Reached.Equal(minute(11)) {
		t.Errorf("%d merge requests, reached %v, %v", len(list.Pulls), list.Reached, err)
	}
}

// TestGitLabPullsChangedSinceRefusesWhatItCannotRead names a merge request
// that states no instant for its end, and a list GitLab refuses.
func TestGitLabPullsChangedSinceRefusesWhatItCannotRead(t *testing.T) {
	for _, state := range []string{"closed", "merged"} {
		stub := scmtest.NewGitLab(t)
		stub.Merges = []scmtest.MergeRequest{{Number: 8, State: state, UpdatedAt: minute(40)}}
		if _, err := gitLabAdapter(t, stub).PullsChangedSince(context.Background(), "closed", time.Time{}); err == nil || !strings.Contains(err.Error(), "names number 8 with no instant for its end") {
			t.Errorf("one %s with no instant: %v", state, err)
		}
		stub.Fail = map[string]int{"GET /merge_requests": http.StatusForbidden}
		if _, err := gitLabAdapter(t, stub).PullsChangedSince(context.Background(), "closed", minute(30)); !errors.As(err, new(*scm.StatusError)) {
			t.Errorf("a refused list: %v", err)
		}
	}
}
