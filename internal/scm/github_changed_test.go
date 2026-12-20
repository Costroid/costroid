package scm_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

func changedNumbers(pulls []scm.ChangedPull) []int {
	numbers := make([]int, len(pulls))
	for index, pull := range pulls {
		numbers[index] = pull.Number
	}
	return numbers
}

// TestPullsChangedSinceStopsAtTheFirstOlderUpdate lists closed pull requests,
// the latest change first, and stops at the first one GitHub updated before
// since. A merged pull request reads merged, and each closed one carries its
// closed_at. The open list holds the open ones alone.
func TestPullsChangedSinceStopsAtTheFirstOlderUpdate(t *testing.T) {
	stub := scmtest.New(t)
	stub.Pulls = []scmtest.Pull{
		{Number: 1, State: "closed", UpdatedAt: minute(90), ClosedAt: minute(80)},
		{Number: 2, State: "closed", UpdatedAt: minute(70), MergedAt: minute(70)},
		{Number: 3, State: "closed", UpdatedAt: minute(29), ClosedAt: minute(29)},
		{Number: 4, State: "open", UpdatedAt: minute(60)},
		{Number: 5, State: "open", UpdatedAt: minute(10)},
		{Number: 6, State: "closed", UpdatedAt: minute(30), ClosedAt: minute(5)},
	}
	host := adapter(t, stub)
	list, err := host.PullsChangedSince(context.Background(), "closed", minute(30))
	if err != nil || !list.Reached.IsZero() {
		t.Fatalf("closed: reached %v, %v", list.Reached, err)
	}
	closed := list.Pulls
	want := []scm.ChangedPull{
		{Number: 1, ClosedAt: minute(80), UpdatedAt: minute(90)},
		{Number: 2, Merged: true, ClosedAt: minute(70), MergedAt: minute(70), UpdatedAt: minute(70)},
		{Number: 6, ClosedAt: minute(5), UpdatedAt: minute(30)},
	}
	if !slices.Equal(closed, want) {
		t.Errorf("closed %+v, want %+v: number 3 was updated before since", closed, want)
	}
	if want := "GET /repos/example/widgets/pulls?direction=desc&page=1&per_page=100&sort=updated&state=closed"; len(stub.Requests) != 1 || stub.Requests[0] != want {
		t.Errorf("requests = %v", stub.Requests)
	}
	open, err := host.PullsChangedSince(context.Background(), "open", minute(30))
	if err != nil || !slices.Equal(changedNumbers(open.Pulls), []int{4}) {
		t.Errorf("open %v, %v", changedNumbers(open.Pulls), err)
	}
	if _, err := host.PullsChangedSince(context.Background(), "all", minute(30)); err == nil {
		t.Error("a list in state all was asked for")
	}
}

// TestPullsChangedSinceSaysWhereTheBoundStoppedIt holds a list longer than
// ten pages of a hundred to the oldest update it read, and asks no eleventh.
// A list of more than a page is read twice, and the two reads agree.
func TestPullsChangedSinceSaysWhereTheBoundStoppedIt(t *testing.T) {
	stub := scmtest.New(t)
	for number := 1; number <= 1100; number++ {
		stub.Pulls = append(stub.Pulls, scmtest.Pull{Number: number, State: "closed", UpdatedAt: minute(2000 - number), ClosedAt: minute(1)})
	}
	host := adapter(t, stub)
	list, err := host.PullsChangedSince(context.Background(), "closed", minute(0))
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Pulls) != 1000 || !list.Reached.Equal(minute(1000)) {
		t.Errorf("%d listed, reached %v, want 1000 and %v", len(list.Pulls), list.Reached, minute(1000))
	}
	if len(stub.Requests) != 20 || list.Moved {
		t.Errorf("%d pages asked, moved %v, want 20 and false", len(stub.Requests), list.Moved)
	}
	stub.Pulls = stub.Pulls[:999]
	if list, err := host.PullsChangedSince(context.Background(), "closed", minute(0)); err != nil || !list.Reached.IsZero() {
		t.Errorf("a list of 999, which a short tenth page ends, reached %v, %v", list.Reached, err)
	}
}

// TestPullsChangedSinceRefusesAClosedPullRequestWithoutItsClose refuses an
// answer that names a closed pull request and no closed_at.
func TestPullsChangedSinceRefusesAClosedPullRequestWithoutItsClose(t *testing.T) {
	stub := scmtest.New(t)
	stub.Pulls = []scmtest.Pull{{Number: 7, State: "closed", UpdatedAt: minute(40)}}
	if _, err := adapter(t, stub).PullsChangedSince(context.Background(), "closed", time.Time{}); err == nil {
		t.Error("a closed pull request with no closed_at was listed")
	}
}

// TestPullsChangedSinceKeepsTheInstantGitHubAnswered keeps the Date header
// of the list's first answer, on GitHub's clock and to the second.
func TestPullsChangedSinceKeepsTheInstantGitHubAnswered(t *testing.T) {
	stub := scmtest.New(t)
	stub.Pulls = []scmtest.Pull{{Number: 1, State: "closed", UpdatedAt: minute(90), ClosedAt: minute(80)}}
	stub.PullsDate = minute(95).Add(7 * time.Second)
	list, err := adapter(t, stub).PullsChangedSince(context.Background(), "closed", minute(30))
	if err != nil {
		t.Fatal(err)
	}
	if !list.AsOf.Equal(stub.PullsDate) || list.AsOf.Location() != time.UTC {
		t.Errorf("as of %v, want %v in UTC", list.AsOf, stub.PullsDate)
	}
}

// TestPullsChangedSinceReadsTheMergeOfAMergedPullRequest keeps merged_at and
// merge_commit_sha of a merged pull request, and neither of one closed
// without a merge.
func TestPullsChangedSinceReadsTheMergeOfAMergedPullRequest(t *testing.T) {
	stub := scmtest.New(t)
	sha := "9f2c6e1ab47d03f58c1e7726d0b4a93e5f618c2d"
	stub.Pulls = []scmtest.Pull{
		{Number: 1, State: "closed", UpdatedAt: minute(90), MergedAt: minute(85), MergeCommitSHA: sha},
		{Number: 2, State: "closed", UpdatedAt: minute(80), ClosedAt: minute(80), MergeCommitSHA: "5b0e2f7c1d9a84e36f2c0b1a7d4e9f3c8a6b2d10"},
	}
	list, err := adapter(t, stub).PullsChangedSince(context.Background(), "closed", minute(30))
	want := []scm.ChangedPull{
		{Number: 1, Merged: true, ClosedAt: minute(85), MergedAt: minute(85), MergeCommitSHA: sha, UpdatedAt: minute(90)},
		{Number: 2, ClosedAt: minute(80), UpdatedAt: minute(80)},
	}
	if err != nil || !slices.Equal(list.Pulls, want) {
		t.Errorf("%+v, %v, want %+v", list.Pulls, err, want)
	}
}

// pages is a list of count closed pull requests, numbered from 1, the first
// updated latest, each a minute apart, all after minute(0).
func pages(count int) []scmtest.Pull {
	pulls := make([]scmtest.Pull, count)
	for index := range pulls {
		pulls[index] = scmtest.Pull{Number: index + 1, State: "closed", UpdatedAt: minute(1000 - index), ClosedAt: minute(1)}
	}
	return pulls
}

// TestPullsChangedSinceReadsAgainWhenAPullRequestLeavesTheList reopens
// pull request 50 after GitHub answered the first page of the closed list.
// Every later one moves up a place, so the first read's second page starts
// at 102 and never names 101. The second read names 101 and not 50, so the
// two differ; the third agrees with the second, and the list names 101.
func TestPullsChangedSinceReadsAgainWhenAPullRequestLeavesTheList(t *testing.T) {
	stub := scmtest.New(t)
	stub.Pulls = pages(150)
	stub.PullsDate = minute(1001)
	stub.PullsAnswered = func(stub *scmtest.Stub, answered int) {
		if answered == 1 {
			stub.Pulls[49].State, stub.Pulls[49].UpdatedAt = "open", minute(1002)
		}
	}
	list, err := adapter(t, stub).PullsChangedSince(context.Background(), "closed", minute(0))
	if err != nil {
		t.Fatal(err)
	}
	numbers := changedNumbers(list.Pulls)
	if !slices.Contains(numbers, 101) || slices.Contains(numbers, 50) || len(numbers) != 149 || list.Moved {
		t.Errorf("101 listed %v, 50 listed %v, %d listed, moved %v: want 101 and not 50, of 149", slices.Contains(numbers, 101), slices.Contains(numbers, 50), len(numbers), list.Moved)
	}
	if len(stub.Requests) != 6 {
		t.Errorf("%d pages asked, want 6: three reads of two", len(stub.Requests))
	}
	if !list.AsOf.Equal(minute(1001)) {
		t.Errorf("as of %v, want the first answer's %v", list.AsOf, minute(1001))
	}
}

// TestPullsChangedSinceLetsAnUpdateMoveAPullRequestToTheTop comments on
// pull request 120 after the first page: it moves to the top and stays in
// the list. Nothing is skipped, so the second read agrees with the first.
func TestPullsChangedSinceLetsAnUpdateMoveAPullRequestToTheTop(t *testing.T) {
	stub := scmtest.New(t)
	stub.Pulls = pages(150)
	stub.PullsDate = minute(1001)
	stub.PullsAnswered = func(stub *scmtest.Stub, answered int) {
		if answered == 1 {
			stub.Pulls[119].UpdatedAt = minute(1002)
		}
	}
	list, err := adapter(t, stub).PullsChangedSince(context.Background(), "closed", minute(0))
	if err != nil || len(list.Pulls) != 150 || list.Moved || len(stub.Requests) != 4 {
		t.Errorf("%d listed, moved %v, %d pages asked, %v: want 150, false, 4", len(list.Pulls), list.Moved, len(stub.Requests), err)
	}
}

// TestPullsChangedSinceSaysWhenTheListKeptMoving reopens one more pull
// request after the first page of each read. No two reads agree, so the
// list stops after three and says it moved.
func TestPullsChangedSinceSaysWhenTheListKeptMoving(t *testing.T) {
	stub := scmtest.New(t)
	stub.Pulls = pages(150)
	stub.PullsAnswered = func(stub *scmtest.Stub, answered int) {
		if answered%2 == 1 {
			reopened := 10 * answered
			stub.Pulls[reopened].State, stub.Pulls[reopened].UpdatedAt = "open", minute(1100+answered)
		}
	}
	list, err := adapter(t, stub).PullsChangedSince(context.Background(), "closed", minute(0))
	if err != nil || !list.Moved || len(stub.Requests) != 6 {
		t.Errorf("moved %v, %d pages asked, %v: want true and 6", list.Moved, len(stub.Requests), err)
	}
}

// TestPullsChangedSinceReadsAOnePageListOnce asks a list that fits one page
// once: one answer cannot skip.
func TestPullsChangedSinceReadsAOnePageListOnce(t *testing.T) {
	stub := scmtest.New(t)
	stub.Pulls = pages(99)
	if list, err := adapter(t, stub).PullsChangedSince(context.Background(), "closed", minute(0)); err != nil || len(list.Pulls) != 99 || len(stub.Requests) != 1 {
		t.Errorf("%d listed, %d pages asked, %v", len(list.Pulls), len(stub.Requests), err)
	}
}
