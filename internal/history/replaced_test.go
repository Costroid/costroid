package history_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/history"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

const fourthCommit = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"

// TestTheTotalReadsWhatAForcePushReplaced adds up the reports on the commits
// that the pull request holds and on those a force push took out of it, each
// once.
func TestTheTotalReadsWhatAForcePushReplaced(t *testing.T) {
	const short = "Reports on commits that a force push replaced can be missing from these totals."
	set := func(t *testing.T) *scmtest.Stub {
		stub := scmtest.New(t)
		pullWith(stub, recordedCommit, thirdCommit)
		stub.Pulls[0].Replaced = [][]string{{recordedCommit, secondCommit}, {recordedCommit, secondCommit, fourthCommit}}
		for _, commit := range []string{recordedCommit, secondCommit, fourthCommit} {
			posted(stub, commit, checkText(t, figure("USD", "measured", "0.1")))
		}
		return stub
	}
	for name, c := range map[string]struct {
		change func(*scmtest.Stub)
		cost   string
		count  int
		short  bool
	}{
		"every commit is read":                {func(*scmtest.Stub) {}, "0.3", 3, false},
		"one of them is not answered":         {func(s *scmtest.Stub) { s.Fail["GET /commits/"+fourthCommit+"/check-runs"] = http.StatusBadGateway }, "0.2", 2, true},
		"GitHub does not say what it was":     {func(s *scmtest.Stub) { s.Fail["POST /graphql"] = http.StatusForbidden }, "0.1", 1, true},
		"a comparison is not answered":        {func(s *scmtest.Stub) { s.Fail["GET /compare/"] = http.StatusNotFound }, "0.1", 1, true},
		"there were more force pushes":        {func(s *scmtest.Stub) { s.Pulls[0].ReplacedMore = true }, "0.3", 3, true},
		"GitHub no longer holds one of them":  {func(s *scmtest.Stub) { s.Pulls[0].ReplacedGone = true }, "0.3", 3, true},
		"no force push":                       {func(s *scmtest.Stub) { s.Pulls[0].Replaced = nil }, "0.1", 1, false},
		"a force push back to an old commit ": {func(s *scmtest.Stub) { s.Pulls[0].Replaced = [][]string{{recordedCommit, thirdCommit}} }, "0.1", 1, false},
	} {
		stub := set(t)
		c.change(stub)
		lifetime := read(t, stub, thirdCommit)
		if len(lifetime.Figures) != 1 || lifetime.Figures[0].Cost.String() != c.cost || lifetime.Figures[0].Reports != c.count || lifetime.ReplacedShort != c.short || lifetime.Capped {
			t.Errorf("%s: %+v", name, lifetime)
		}
		body, err := comment.CommentWithLifetime(comment.Input{State: comment.NoRows, Amounts: comment.AmountsShown}, &lifetime)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(body, "\n"+short+"\n") != c.short {
			t.Errorf("%s: the comment says\n%s", name, body)
		}
	}
}

// TestALongReplacedBranchIsShort reads the first hundred commits of a
// comparison and the head after them.
func TestALongReplacedBranchIsShort(t *testing.T) {
	stub := scmtest.New(t)
	pullWith(stub, thirdCommit)
	commits := make([]string, 150)
	for index := range commits {
		commits[index] = fmt.Sprintf("%040x", index+1)
	}
	stub.Pulls[0].Replaced = [][]string{append(commits, secondCommit)}
	posted(stub, secondCommit, checkText(t, figure("USD", "measured", "0.1")))
	if lifetime := read(t, stub, thirdCommit); !lifetime.ReplacedShort || len(lifetime.Figures) != 1 {
		t.Errorf("read %+v", lifetime)
	}
}

// TestLastEstimateReadsWhatAForcePushReplaced orders what was replaced after
// the commits that both branches hold and before the new ones.
func TestLastEstimateReadsWhatAForcePushReplaced(t *testing.T) {
	stub := scmtest.New(t)
	pullWith(stub, recordedCommit, thirdCommit)
	stub.Pulls[0].Replaced = [][]string{{recordedCommit, secondCommit}}
	for _, commit := range []string{secondCommit, recordedCommit} {
		posted(stub, commit, estimatedText(t, commit, figure("USD", "measured", "0.1")))
	}
	last, err := history.LastEstimate(context.Background(), adapter(t, stub), pullNumber, thirdCommit)
	if err != nil || last == nil || last.Commit != secondCommit {
		t.Errorf("read %+v: %v", last, err)
	}
	stub.Fail["POST /graphql"] = http.StatusForbidden
	if last, err = history.LastEstimate(context.Background(), adapter(t, stub), pullNumber, thirdCommit); err == nil {
		t.Errorf("read %+v though a replaced commit may hold a newer one", last)
	}
}

// TestStandingReadsEachFailureNobodyCleared posts reports of several CI runs on
// one commit, and reads the failures that a further run keeps.
func TestStandingReadsEachFailureNobodyCleared(t *testing.T) {
	type report struct {
		run, attempt int
		reason       string
		conclusion   string
	}
	over := func(run, attempt int) report { return report{run, attempt, policy.ReasonOverLimit, policy.Failure} }
	within := func(run, attempt int) report {
		return report{run, attempt, policy.ReasonUnverifiedRows, policy.Neutral}
	}
	nothing := func(run, attempt int) report { return report{run, attempt, policy.ReasonNoRows, policy.Neutral} }
	for name, c := range map[string]struct {
		posts []report
		stand []int64
	}{
		"no report":                                 {},
		"a failure":                                 {[]report{over(1, 1)}, []int64{500}},
		"another run after it":                      {[]report{over(1, 1), within(2, 1)}, []int64{500}},
		"a second report of the same attempt":       {[]report{over(1, 1), within(1, 1)}, []int64{500}},
		"a later attempt within the limit":          {[]report{over(1, 1), within(1, 2)}, nil},
		"a later attempt with no figure":            {[]report{over(1, 1), nothing(1, 2)}, []int64{500}},
		"a later attempt that fails too":            {[]report{over(1, 1), over(1, 2)}, []int64{501}},
		"two runs that failed, and one tried again": {[]report{over(1, 1), over(2, 1), within(2, 2)}, []int64{500}},
		"two runs that failed":                      {[]report{over(1, 1), over(2, 1)}, []int64{501, 500}},
	} {
		stub := scmtest.New(t)
		for _, each := range c.posts {
			output, err := comment.Check(comment.Input{
				State: comment.Reported, HeadSHA: thirdCommit, CIRun: &comment.BlockCIRun{ID: int64(each.run), Attempt: each.attempt},
				Ledger:  comment.Ledger{Rows: 1, Figures: []comment.Figure{figure("USD", "measured", "0.1")}},
				Verdict: &policy.Verdict{Conclusion: each.conclusion, Config: policy.ConfigFound, Results: []policy.Result{{Rule: policy.RuleRunBudget, Outcome: map[string]string{policy.Failure: policy.Fail, policy.Neutral: policy.Unproven}[each.conclusion], Reason: each.reason}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			posted(stub, thirdCommit, output.Text)
		}
		posted(stub, thirdCommit, "no object")
		standing, err := history.Standing(context.Background(), adapter(t, stub), thirdCommit, &comment.BlockCIRun{ID: 2, Attempt: 3})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var stand []int64
		for _, failed := range standing {
			stand = append(stand, failed.Check)
			if run := c.posts[failed.Check-500].run; failed.Repeated != (run == 2) || !slices.Equal(failed.Rules, []string{policy.RuleRunBudget}) {
				t.Errorf("%s: read %+v", name, failed)
			}
		}
		if !slices.Equal(stand, c.stand) {
			t.Errorf("%s: %v stand, want %v", name, stand, c.stand)
		}
	}
}
