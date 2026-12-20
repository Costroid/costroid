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
		{Number: 2, Merged: true, ClosedAt: minute(70), UpdatedAt: minute(70)},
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
	if len(stub.Requests) != 10 {
		t.Errorf("%d pages asked, want 10", len(stub.Requests))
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
