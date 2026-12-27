package codex

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/decimal"
)

const (
	askingThread   = "00000000-0000-4000-8000-0000000000d1"
	reviewerThread = "00000000-0000-4000-8000-0000000000d2"
	askingFixture  = "testdata/not-recorded/reviews/rollout.jsonl"
	reviewFixture  = "testdata/not-recorded/reviews/reviewer.jsonl"
	// reviewedCost prices the five requests by hand, as the fixture's README
	// does.
	reviewedCost = "0.0097175"
)

// reviewed is what the five requests were served.
var reviewed = adapter.Tokens{InputUncached: 265, CacheRead: 15000, CacheWrite30m: 1015, Output: 515, ReasoningOutput: 215, CachedInputReported: 15000}

var reviewedAt = time.Date(2026, 12, 27, 13, 30, 6, 0, time.UTC)

// withoutReviews is the asking thread's file as Codex 0.164.0 writes it, which
// names no review.
func withoutReviews(content string) string {
	lines := slices.DeleteFunc(strings.SplitAfter(content, "\n"), func(line string) bool { return strings.Contains(line, "raw_response_completed") })
	return strings.Join(lines, "")
}

// watchReviewed runs the watch over a home, as costroid run does, on the
// stream of the thread that asked. It returns the run's report and the largest
// number of requests the watch priced against the cap.
func watchReviewed(t *testing.T, asking, reviewer string) (adapter.Report, int) {
	t.Helper()
	session := watchedSession(homeWith(t, rollout{askingThread, asking, reviewedAt}, rollout{reviewerThread, reviewer, reviewedAt}))
	fed(t, session, `{"type":"thread.started","thread_id":"`+askingThread+`"}`, `{"type":"turn.started"}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var priced int
	session.Tail(ctx, func(requests []adapter.Request) { priced = max(priced, len(requests)) })
	fed(t, session, `{"type":"turn.completed","usage":{"input_tokens":6512,"cached_input_tokens":6000,"cache_write_input_tokens":406,"output_tokens":206,"reasoning_output_tokens":86}}`)
	report, err := session.Finish()
	if err != nil {
		t.Fatal(err)
	}
	return report, priced
}

// holdReviewed holds that a report counts every request once.
func holdReviewed(t *testing.T, report adapter.Report) {
	t.Helper()
	ids := make([]string, len(report.Requests))
	for i, request := range report.Requests {
		ids[i] = request.ID
	}
	slices.Sort(ids)
	if want := []string{"response-1", "response-2", "response-3", "response-4", "response-5"}; !slices.Equal(ids, want) {
		t.Errorf("requests %q, want %q", ids, want)
	}
	if got := requestSum(report.Requests); got != reviewed {
		t.Errorf("%+v, want %+v", got, reviewed)
	}
	if got := listCost(t, report.Requests); got.Cmp(decimal.MustParse(reviewedCost)) != 0 {
		t.Errorf("list cost %s USD, want %s", got, reviewedCost)
	}
	if report.SessionID != askingThread || slices.Contains(report.Warnings, reviewsUnseenWarning) {
		t.Errorf("session %s, warnings %q", report.SessionID, report.Warnings)
	}
}

// What Codex's reviewer spends on a run's approval requests is the run's, and
// counts toward its cap, also for the reviews that ran in a thread with no
// file of its own.
func TestTheReviewersRequestsAreTheRuns(t *testing.T) {
	asking, reviewer := fixture(t, askingFixture), fixture(t, reviewFixture)
	t.Run("codex exec", func(t *testing.T) {
		report, priced := watchReviewed(t, asking, reviewer)
		holdReviewed(t, report)
		if report.Enforcement.Grade != adapter.GradeWrapperWatchdog || priced != 5 {
			t.Errorf("%+v, the watch priced %d requests", report.Enforcement, priced)
		}
	})
	t.Run("a Codex home", func(t *testing.T) {
		report, err := Agent{}.ReadHome(homeWith(t, rollout{askingThread, asking, reviewedAt}, rollout{reviewerThread, reviewer, reviewedAt}), time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		holdReviewed(t, report)
	})
	t.Run("the Codex SDK", func(t *testing.T) {
		home := sdkHome(t)
		t.Setenv("GITHUB_ACTIONS", "true")
		session := startSDK(t, "/work")
		writeRollout(t, home, sdkDay+"/rollout-2026-12-27T13-30-03-"+askingThread+".jsonl", asking)
		writeRollout(t, home, sdkDay+"/rollout-2026-12-27T13-30-03-"+reviewerThread+".jsonl", reviewer)
		report, settled, err := endSDK(t, session, nil)
		if err != nil {
			t.Fatal(err)
		}
		holdReviewed(t, report)
		if len(report.Nested) != 0 || len(settled) != 1 || len(settled[0]) != 5 {
			t.Errorf("%d nested reports, the watch saw %d settlements", len(report.Nested), len(settled))
		}
	})
}

// Codex 0.164.0 names no review in the thread's own file. The reviewer's file
// is then the one record, and the run says what it cannot show.
func TestAReviewNoFileNamesIsSaid(t *testing.T) {
	asking, reviewer := withoutReviews(fixture(t, askingFixture)), fixture(t, reviewFixture)
	report, _ := watchReviewed(t, asking, reviewer)
	if len(report.Requests) != 3 || !slices.Contains(report.Warnings, reviewsUnseenWarning) {
		t.Errorf("codex exec: %d requests, warnings %q", len(report.Requests), report.Warnings)
	}
	read, err := Agent{}.ReadHome(homeWith(t, rollout{askingThread, asking, reviewedAt}, rollout{reviewerThread, reviewer, reviewedAt}), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(read.Requests) != 3 || !slices.Contains(read.Warnings, reviewsUnseenWarning) {
		t.Errorf("a Codex home: %d requests, warnings %q", len(read.Requests), read.Warnings)
	}
}

// receipt --last takes the thread the developer worked in, with its reviews,
// and never the reviewer's thread, though that file was written last.
func TestTheLastSessionHoldsItsReviews(t *testing.T) {
	inWork := func(content string) string {
		return strings.Replace(content, `"cli_version"`, `"cwd":"/work","cli_version"`, 1)
	}
	asking, reviewer := inWork(fixture(t, askingFixture)), inWork(fixture(t, reviewFixture))
	last := func(asking string) adapter.Report {
		t.Helper()
		home := homeWith(t, rollout{askingThread, asking, reviewedAt}, rollout{reviewerThread, reviewer, reviewedAt.Add(time.Second)})
		session, found, unread, err := ReadLastLocal(home, []string{"/work"})
		if err != nil || unread != 0 || !found {
			t.Fatalf("found %t, %d unread, err %v", found, unread, err)
		}
		return session.Report
	}
	holdReviewed(t, last(asking))
	if report := last(withoutReviews(asking)); report.SessionID != askingThread || len(report.Requests) != 3 || !slices.Contains(report.Warnings, reviewsUnseenWarning) {
		t.Errorf("session %s, %d requests, warnings %q", report.SessionID, len(report.Requests), report.Warnings)
	}
}

// The reviewer's last message is its verdict on a command, never the run's
// answer.
func TestTheReviewersVerdictIsNotTheAnswer(t *testing.T) {
	home := homeWith(t,
		rollout{askingThread, withAnswer(t, fixture(t, askingFixture), finalAnswer, false), reviewedAt},
		rollout{reviewerThread, strings.ReplaceAll(withAnswer(t, fixture(t, reviewFixture), `{"outcome":"allow"}`, false), "2026-12-27T13:30:05", "2026-12-27T13:30:09"), reviewedAt},
	)
	if answer, err := ReadHomeAnswer(home, time.Time{}); err != nil || answer != finalAnswer {
		t.Errorf("answer %q, error %v", answer, err)
	}
}

// A review whose usage cannot be read leaves a part of the run's spend
// unknown, so the reading stops. An event of the same name that is no review
// stops nothing.
func TestAReviewThatCannotBeReadStopsTheReading(t *testing.T) {
	event := func(fields string) string {
		return `{"timestamp":"2026-12-27T13:30:05.300Z","type":"event_msg","payload":{"type":"raw_response_completed",` + fields + `}}`
	}
	for _, test := range []struct{ name, line, problem string }{
		{"no response id", event(`"guardian":{"model":"gpt-6.2-sol"},"token_usage":{"input_tokens":1}`), "an approval review's response could not be read"},
		{"usage that is no object", event(`"response_id":"r","guardian":{"model":"gpt-6.2-sol"},"token_usage":7`), "an approval review's response could not be read"},
		{"more cached than input", event(`"response_id":"r","guardian":{"model":"gpt-6.2-sol"},"token_usage":{"input_tokens":1,"cached_input_tokens":2}`), "an approval review's usage does not add up"},
		{"no usage reported", event(`"response_id":"r","guardian":{"model":"gpt-6.2-sol"},"token_usage":null`), ""},
		{"no review", event(`"response_id":7,"guardian":null,"token_usage":{"input_tokens":1}`), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			session := applied(watchedSession(""), currentMeta, currentTurn, test.line)
			if session.log.problem != test.problem || len(session.log.reviews) != 0 {
				t.Errorf("problem %q, want %q; %d reviews", session.log.problem, test.problem, len(session.log.reviews))
			}
		})
	}
}
