package history_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/history"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// TestLastEstimateIsTheNewestOfAnEarlierCommit reads the pull request's commits
// from the newest, and stops at one with an estimate.
func TestLastEstimateIsTheNewestOfAnEarlierCommit(t *testing.T) {
	estimate := func(commit string) string {
		return estimatedText(t, commit, figure("USD", "measured", "0.1"))
	}
	none := func(commit string) string { return concludedText(t, commit, policy.Unproven) }
	later := strings.Replace(none(secondCommit), "costroid.result/0.9", "costroid.result/9.9", 1)
	for name, c := range map[string]struct {
		posts  map[string][]string
		commit string
		judged bool
	}{
		"no check":                     {},
		"no estimate":                  {posts: map[string][]string{recordedCommit: {none(recordedCommit)}}},
		"the first commit's":           {posts: map[string][]string{recordedCommit: {estimate(recordedCommit)}, secondCommit: {none(secondCommit)}}, commit: recordedCommit},
		"the newer of two":             {posts: map[string][]string{recordedCommit: {estimate(recordedCommit)}, secondCommit: {estimate(secondCommit)}}, commit: secondCommit},
		"the head has its own":         {posts: map[string][]string{recordedCommit: {estimate(recordedCommit)}, thirdCommit: {estimate(thirdCommit)}}},
		"the head has a report":        {posts: map[string][]string{recordedCommit: {estimate(recordedCommit)}, thirdCommit: {none(thirdCommit)}}, commit: recordedCommit, judged: true},
		"past a check nobody can read": {posts: map[string][]string{recordedCommit: {estimate(recordedCommit)}, secondCommit: {later}}, commit: recordedCommit},
	} {
		stub := scmtest.New(t)
		pullWith(stub, recordedCommit, secondCommit, thirdCommit)
		for commit, texts := range c.posts {
			for _, text := range texts {
				posted(stub, commit, text)
			}
		}
		last, err := history.LastEstimate(context.Background(), adapter(t, stub), 7, thirdCommit)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if (last == nil) != (c.commit == "") || last != nil && (last.Commit != c.commit || last.Estimated == 0 || last.Judged != c.judged) {
			t.Errorf("%s: read %+v", name, last)
		}
	}
}

// TestLastEstimateFailsWhenACommitIsNotAnswered says nothing where GitHub does
// not answer: a limit may have failed there.
func TestLastEstimateFailsWhenACommitIsNotAnswered(t *testing.T) {
	stub := scmtest.New(t)
	pullWith(stub, recordedCommit, secondCommit, thirdCommit)
	posted(stub, recordedCommit, estimatedText(t, recordedCommit))
	stub.Fail["GET /repos/example/widgets/commits/"+secondCommit+"/check-runs"] = http.StatusBadGateway
	if last, err := history.LastEstimate(context.Background(), adapter(t, stub), 7, thirdCommit); err == nil || last != nil {
		t.Errorf("read %+v: %v", last, err)
	}
}
