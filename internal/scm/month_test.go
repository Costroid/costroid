package scm_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/scm"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// commitOfPull is a synthetic commit, the nth of a pull request.
func commitOfPull(number, n int) string { return fmt.Sprintf("%030d%010d", number, n) }

func updatedNumbers(pulls []scm.UpdatedPull) []int {
	numbers := make([]int, len(pulls))
	for index, pull := range pulls {
		numbers[index] = pull.Number
	}
	return numbers
}

func checkIDs(pulls []scm.PullChecks) map[int][]int64 {
	ids := map[int][]int64{}
	for _, pull := range pulls {
		ids[pull.Number] = []int64{}
		for _, check := range pull.Checks {
			ids[pull.Number] = append(ids[pull.Number], check.ID)
		}
		slices.Sort(ids[pull.Number])
	}
	return ids
}

func TestPullsUpdatedSinceReadsTheListBackToTheInstant(t *testing.T) {
	stub := scmtest.New(t)
	for number := 1; number <= 250; number++ {
		stub.Pulls = append(stub.Pulls, scmtest.Pull{Number: number, HeadSHA: commitOfPull(number, 1), UpdatedAt: minute(number)})
	}
	host := adapter(t, stub)
	for name, c := range map[string]struct {
		since, limit int
		count, last  int
		more         bool
	}{
		"one page":                {200, 1000, 51, 200, false},
		"three pages":             {20, 1000, 231, 20, false},
		"all of them":             {0, 1000, 250, 1, false},
		"cut on a page":           {0, 100, 100, 151, true},
		"cut inside a page":       {0, 120, 120, 131, true},
		"a page nobody read":      {151, 100, 100, 151, true},
		"nothing changed since":   {251, 100, 0, 0, false},
		"the limit ends the list": {1, 250, 250, 1, false},
	} {
		pulls, more, err := host.PullsUpdatedSince(context.Background(), minute(c.since), c.limit)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		numbers := updatedNumbers(pulls)
		if len(numbers) != c.count || more != c.more || c.count > 0 && (numbers[0] != 250 || numbers[len(numbers)-1] != c.last) {
			t.Errorf("%s: %d pull requests, %v, more %t", name, len(numbers), numbers, more)
		}
	}
}

// TestPullsUpdatedSinceMissesNoneThatMoves changes a pull request of the third
// page while the second is read. It moves to the top of GitHub's list, past what
// was read, and the last read of the first page finds it.
func TestPullsUpdatedSinceMissesNoneThatMoves(t *testing.T) {
	stub := scmtest.New(t)
	for number := 1; number <= 250; number++ {
		stub.Pulls = append(stub.Pulls, scmtest.Pull{Number: number, HeadSHA: commitOfPull(number, 1), UpdatedAt: minute(number)})
	}
	stub.PullsAnswered = func(stub *scmtest.Stub, answered int) {
		if answered == 2 {
			stub.Pulls[4].UpdatedAt = minute(300)
		}
	}
	pulls, more, err := adapter(t, stub).PullsUpdatedSince(context.Background(), minute(0), 1000)
	if err != nil || more || len(pulls) != 250 || pulls[0].Number != 5 {
		t.Errorf("read %d pull requests, more %t: %v", len(pulls), more, err)
	}
}

// TestCheckRunsOfPullsReadsEachCommitOnce reads the last commits alone, and the
// whole of each pull request: its commits, the head that a force push replaced,
// the commit behind that head, a check run that is not over, and none of another
// App or name. GitHub lists a suite once for each of its check runs, and each is
// read once.
func TestCheckRunsOfPullsReadsEachCommitOnce(t *testing.T) {
	stub := scmtest.New(t)
	stub.Pulls = []scmtest.Pull{
		{Number: 1, HeadRepository: "example/widgets", UpdatedAt: minute(1), Commits: []string{commitOfPull(1, 1), commitOfPull(1, 2)}, Replaced: [][]string{{commitOfPull(1, 8), commitOfPull(1, 9)}}},
		{Number: 2, HeadRepository: "octocat/widgets", Commits: []string{commitOfPull(2, 1)}},
		{Number: 3, HeadRepository: "example/widgets", Commits: []string{commitOfPull(3, 1)}, ReplacedGone: true},
	}
	check := func(id int64, commit, name, app string) scmtest.Check {
		return scmtest.Check{ID: id, Name: name, HeadSHA: commit, App: app, Text: fmt.Sprint("text ", id), StartedAt: minute(int(id))}
	}
	running := check(16, commitOfPull(2, 1), "costroid", "github-actions")
	running.Running = true
	stub.Checks = []scmtest.Check{
		check(11, commitOfPull(1, 1), "costroid", "github-actions"), check(12, commitOfPull(1, 2), "costroid", "github-actions"),
		check(13, commitOfPull(1, 2), "costroid", "github-actions"), check(14, commitOfPull(1, 9), "costroid", "github-actions"),
		check(15, commitOfPull(1, 1), "costroid", "another-app"), running, check(17, commitOfPull(2, 1), "tests", "github-actions"),
		check(18, commitOfPull(1, 8), "costroid", "github-actions"),
	}
	host := adapter(t, stub)
	pushed := stub.Pulls[0].UpdatedAt
	for reach, want := range map[scm.Reach]map[int][]int64{
		scm.Heads: {1: {12, 13}, 2: {16}, 3: {}},
		scm.Whole: {1: {11, 12, 13, 14, 18}, 2: {16}, 3: {}},
	} {
		pulls, err := host.CheckRunsOfPulls(context.Background(), []int{1, 2, 3}, "costroid", reach, pushed)
		if err != nil {
			t.Fatal(err)
		}
		if got := checkIDs(pulls); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("reach %d: read %v, want %v", reach, got, want)
		}
		if len(pulls) != 3 || pulls[0].Fork || !pulls[1].Fork || pulls[0].Short || pulls[0].Older || pulls[2].Older != (reach == scm.Whole) {
			t.Fatalf("reach %d: %+v", reach, pulls)
		}
		if on := pulls[1].Checks[0]; on.Completed || on.Text != "text 16" || !on.Started.Equal(minute(16)) || !pulls[0].Checks[0].Completed {
			t.Errorf("reach %d: the check run reads %+v", reach, on)
		}
		for _, check := range pulls[0].Checks {
			if check.Behind != (check.ID == 18) {
				t.Errorf("reach %d: check run %d is behind a replaced head: %t", reach, check.ID, check.Behind)
			}
		}
	}
	// Nobody pushed since, so the commits behind the replaced head were read by
	// the report before.
	pulls, err := host.CheckRunsOfPulls(context.Background(), []int{1}, "costroid", scm.Whole, pushed.Add(time.Second))
	if got := checkIDs(pulls)[1]; err != nil || !slices.Equal(got, []int64{11, 12, 13, 14}) {
		t.Errorf("without a new push: read %v: %v", got, err)
	}
}

// TestCheckRunsOfPullsAsksAgainForMore reads a pull request that holds more
// commits, more force pushes or more check runs than a common query asks for.
// What passes the largest query is said to be left out.
func TestCheckRunsOfPullsAsksAgainForMore(t *testing.T) {
	stub := scmtest.New(t)
	next := int64(1000)
	pull := func(number, commits, forced, runs int) {
		of := scmtest.Pull{Number: number, HeadRepository: "example/widgets"}
		for n := range commits {
			of.Commits = append(of.Commits, commitOfPull(number, n))
		}
		for n := range forced {
			of.Replaced = append(of.Replaced, []string{commitOfPull(number, 5000+n)})
		}
		for _, commit := range append(slices.Clone(of.Commits), slices.Concat(of.Replaced...)...) {
			for range runs {
				next++
				stub.Checks = append(stub.Checks, scmtest.Check{ID: next, Name: "costroid", HeadSHA: commit, App: "github-actions", StartedAt: minute(1)})
			}
		}
		stub.Pulls = append(stub.Pulls, of)
	}
	pull(1, 230, 0, 1)
	pull(2, 1, 60, 1)
	pull(3, 1, 0, 45)
	pull(4, 310, 0, 1)
	pull(5, 1, 120, 1)
	pull(6, 1, 0, 60)
	pulls, err := adapter(t, stub).CheckRunsOfPulls(context.Background(), []int{1, 2, 3, 4, 5, 6}, "costroid", scm.Whole, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []struct {
		checks       int
		short, older bool
	}{{230, false, false}, {61, false, true}, {45, false, false}, {300, false, true}, {101, false, true}, {50, true, false}} {
		if got := pulls[index]; got.Number != index+1 || len(got.Checks) != want.checks || got.Short != want.short || got.Older != want.older {
			t.Errorf("pull request %d: %d check runs, short %t, older %t, want %+v", got.Number, len(got.Checks), got.Short, got.Older, want)
		}
	}
}

// TestCheckRunsOfPullsHalvesAQuestionThatTakesTooLong has GitHub answer 502 to a
// question about more than three pull requests, and to every question. What was
// read stands beside the error.
func TestCheckRunsOfPullsHalvesAQuestionThatTakesTooLong(t *testing.T) {
	stub := scmtest.New(t)
	numbers := []int{}
	for number := 1; number <= 10; number++ {
		numbers = append(numbers, number)
		stub.Pulls = append(stub.Pulls, scmtest.Pull{Number: number, HeadSHA: commitOfPull(number, 1), HeadRepository: "example/widgets"})
		stub.Checks = append(stub.Checks, scmtest.Check{ID: int64(number), Name: "costroid", HeadSHA: commitOfPull(number, 1), App: "github-actions"})
	}
	host := adapter(t, stub)
	stub.PullsRefused = func(pulls int) bool { return pulls > 3 }
	pulls, err := host.CheckRunsOfPulls(context.Background(), numbers, "costroid", scm.Whole, time.Time{})
	if err != nil || len(checkIDs(pulls)) != 10 {
		t.Errorf("read %v: %v", checkIDs(pulls), err)
	}
	stub.PullsRefused = nil
	stub.Pulls = stub.Pulls[:9]
	pulls, err = host.CheckRunsOfPulls(context.Background(), numbers, "costroid", scm.Whole, time.Time{})
	if err == nil || !strings.Contains(err.Error(), "answered no pull request 10") || len(checkIDs(pulls)) != 9 {
		t.Errorf("without pull request 10: read %v: %v", checkIDs(pulls), err)
	}
	stub.Fail["POST /graphql"] = http.StatusForbidden
	stub.Requests = nil
	if _, err := host.CheckRunsOfPulls(context.Background(), numbers, "costroid", scm.Whole, time.Time{}); err == nil || len(stub.Requests) != 1 {
		t.Errorf("a refused question was asked %d times: %v", len(stub.Requests), err)
	}
	if _, _, err := host.PullsUpdatedSince(context.Background(), time.Time{}, 100); err == nil {
		t.Error("a refused list is no error")
	}
}
