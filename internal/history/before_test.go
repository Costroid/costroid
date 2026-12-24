package history_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/history"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// concludedText is the check run text of a report with no estimate, whose run
// budget had the outcome.
func concludedText(t *testing.T, head, outcome string) string {
	t.Helper()
	conclusion := policy.Neutral
	if outcome == policy.Fail {
		conclusion = policy.Failure
	}
	output, err := comment.Check(comment.Input{
		State: comment.Reported, HeadSHA: head,
		Ledger:  comment.Ledger{Rows: 1, Figures: []comment.Figure{figure("USD", "measured", "0.1")}},
		Verdict: &policy.Verdict{Conclusion: conclusion, Results: []policy.Result{{Rule: policy.RuleRunBudget, Outcome: outcome, Reason: policy.ReasonOverLimit, LimitUSD: "0.05", CostUSD: "0.1"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return output.Text
}

// TestBeforeReadsTheNewestFailureAndTheNewestEstimate posts check runs on one
// commit in order, and reads what the next run on it keeps.
func TestBeforeReadsTheNewestFailureAndTheNewestEstimate(t *testing.T) {
	estimate := estimatedText(t, thirdCommit, figure("USD", "measured", "0.1"))
	red, neutral := concludedText(t, thirdCommit, policy.Fail), concludedText(t, thirdCommit, policy.Unproven)
	for name, c := range map[string]struct {
		posts             []string
		failed, estimated int64
	}{
		"no check":                               {},
		"a failure":                              {posts: []string{red}, failed: 500},
		"a failure that a push cleared":          {posts: []string{red, neutral}},
		"an estimate before two that have none":  {posts: []string{estimate, neutral, red}, failed: 502, estimated: 500},
		"an older check that nobody can read":    {posts: []string{"no object", estimate, red}, failed: 502, estimated: 501},
		"an older check that names another head": {posts: []string{estimatedText(t, secondCommit, figure("USD", "measured", "0.1")), red}, failed: 501},
	} {
		stub := scmtest.New(t)
		for _, text := range c.posts {
			posted(stub, thirdCommit, text)
		}
		before, err := history.Before(context.Background(), adapter(t, stub), thirdCommit)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if before.Failed != c.failed || before.Estimated != c.estimated || (len(before.Estimates) == 2) != (c.estimated != 0) {
			t.Errorf("%s: read %+v", name, before)
		}
		if c.failed != 0 && !slices.Equal(before.FailedRules, []string{policy.RuleRunBudget}) {
			t.Errorf("%s: the failure names the rules %v", name, before.FailedRules)
		}
	}
}

// TestBeforeRefusesANewestCheckItCannotRead says nothing of a commit whose
// newest check may have failed.
func TestBeforeRefusesANewestCheckItCannotRead(t *testing.T) {
	stub := scmtest.New(t)
	posted(stub, thirdCommit, concludedText(t, thirdCommit, policy.Fail))
	posted(stub, thirdCommit, strings.Replace(concludedText(t, thirdCommit, policy.Fail), "costroid.result/0.9", "costroid.result/9.9", 1))
	before, err := history.Before(context.Background(), adapter(t, stub), thirdCommit)
	if err == nil || !strings.HasPrefix(err.Error(), fmt.Sprintf("history: check run %d, the newest: ", 501)) || before.Failed != 0 {
		t.Errorf("read %+v: %v", before, err)
	}
}
