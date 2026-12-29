package codex

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/adapter"
)

// The ids and lines below are those of a thread and a fork of it as Codex
// 0.145.0 writes them: the fork's file opens with the thread's own lines,
// written anew, which name no response.
const (
	parentThread = "01a2c1c1-e0d4-7e22-b872-3d86aeb3bc9e"
	parentTurn   = "01a2c1c1-e101-7670-a44b-193dee9b43c2"
	forkedThread = "01a2c1c1-ead0-7b00-927a-c67cf42a784e"
	forkedTurn   = "01a2c1c1-eb2a-7fa2-8a0f-ca3a41a61bf7"
)

// parentTurnAt is when the thread's turn began, as the turn's id states it.
var parentTurnAt = time.Date(2026, 12, 29, 12, 23, 58, 465e6, time.UTC)

func threadLine(at, id, forkedFrom string) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"session_meta","payload":{"id":%q,"session_id":%q,"forked_from_id":%q,"cwd":"/work","cli_version":"0.145.0","thread_source":"user","git":{"branch":"main"}}}`+"\n", at, id, id, forkedFrom)
}

func turnLines(at, turn string, total int) string {
	return fmt.Sprintf(`{"timestamp":%[1]q,"type":"event_msg","payload":{"type":"task_started","turn_id":%[2]q}}
{"timestamp":%[1]q,"type":"turn_context","payload":{"turn_id":%[2]q,"cwd":"/work/service","model":"gpt-6.1-sol"}}
{"timestamp":%[1]q,"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":%[3]d,"total_tokens":%[3]d},"last_token_usage":{"input_tokens":1000,"total_tokens":1000}}}}
`, at, turn, total)
}

func readPast(t *testing.T, home string, since time.Time) adapter.Past {
	t.Helper()
	past, err := ReadPast(home, since)
	if err != nil {
		t.Fatal(err)
	}
	return past
}

// TestReadPastCountsAForksCopiesOnce: the copies are the thread's own requests,
// and where its file is gone they are the fork's, at the time they were made.
func TestReadPastCountsAForksCopiesOnce(t *testing.T) {
	const began, copied = "2026-12-29T12:23:58.500Z", "2026-12-29T12:24:01.045Z"
	parent := rollout{parentThread, threadLine(began, parentThread, "") + turnLines(began, parentTurn, 1000), actionEnd}
	fork := rollout{forkedThread, threadLine(copied, forkedThread, parentThread) + threadLine(copied, parentThread, "") + turnLines(copied, parentTurn, 1000) +
		turnLines("2026-12-29T12:24:01.074Z", forkedTurn, 2000), actionEnd}
	for name, c := range map[string]struct {
		files []rollout
		first string
	}{
		"both":                  {[]rollout{parent, fork}, parentThread},
		"the thread's own gone": {[]rollout{fork}, forkedThread},
	} {
		past := readPast(t, homeWith(t, c.files...), time.Time{})
		if len(past.Requests) != 2 || len(past.Unread) != 0 {
			t.Fatalf("%s: %+v", name, past)
		}
		slices.SortFunc(past.Requests, func(a, b adapter.PastRequest) int { return a.Start.Compare(b.Start) })
		if first := past.Requests[0]; first.Session != c.first || first.Start.Sub(parentTurnAt).Abs() > 50*time.Millisecond {
			t.Errorf("%s: the copied request is of %s at %s", name, first.Session, first.Start)
		}
		if own := past.Requests[1]; own.Session != forkedThread || own.Dir != "/work/service" || own.Branch != "main" || own.Tokens.InputUncached != 1000 {
			t.Errorf("%s: the fork's own request: %+v", name, own)
		}
	}
}

// TestReadPastPutsASubagentUnderItsSession counts a thread with its subagent,
// and leaves both out where the subagent's file cannot be read.
func TestReadPastPutsASubagentUnderItsSession(t *testing.T) {
	const subagent = "00000000-0000-4000-8000-0000000000c1"
	started := strings.ReplaceAll(fixture(t, "testdata/not-recorded/subagent/rollout.jsonl"), "@parent", actionThread)
	main := rollout{actionThread, fixture(t, actionFixture) + `{"timestamp":"2026-11-07T13:28:5`, actionEnd}
	past := readPast(t, homeWith(t, main, rollout{subagent, started, actionEnd}), time.Time{})
	if len(past.Requests) != 3 || slices.ContainsFunc(past.Requests, func(r adapter.PastRequest) bool { return r.Session != actionThread }) {
		t.Errorf("%+v", past)
	}
	home := homeWith(t, main, rollout{subagent, started + "{}x\n", actionEnd})
	past = readPast(t, home, time.Time{})
	if len(past.Requests) != 0 || len(past.Unread) != 1 || !strings.Contains(past.Unread[0], subagent) {
		t.Errorf("with a subagent's file that is broken: %+v", past)
	}
	past = readPast(t, home, actionEnd.Add(time.Second))
	if len(past.Requests)+len(past.Unread) != 0 {
		t.Errorf("files last written before the time asked for: %+v", past)
	}
}

func TestReadPastReadsArchivedThreadsAndNoHome(t *testing.T) {
	home := homeWith(t, rollout{actionThread, fixture(t, actionFixture), actionEnd})
	archived := filepath.Join(home, "archived_sessions")
	if err := os.Mkdir(archived, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(home, "sessions", "2026", "11", "07", rolloutName(actionThread)), filepath.Join(archived, rolloutName(actionThread))); err != nil {
		t.Fatal(err)
	}
	if past := readPast(t, home, time.Time{}); len(past.Requests) != 2 {
		t.Errorf("%+v", past)
	}
	if past := readPast(t, filepath.Join(home, "absent"), time.Time{}); len(past.Requests)+len(past.Unread) != 0 {
		t.Errorf("no home: %+v", past)
	}
}

// TestReadPastCountsAReviewOnce: the asking thread names each review, and the
// reviewer's own file holds one of them. An older Codex names none.
func TestReadPastCountsAReviewOnce(t *testing.T) {
	asking, reviewer := fixture(t, askingFixture), fixture(t, reviewFixture)
	home := func(asking string) string {
		return homeWith(t, rollout{askingThread, asking, reviewedAt}, rollout{reviewerThread, reviewer, reviewedAt})
	}
	past := readPast(t, home(asking), time.Time{})
	var sum adapter.Tokens
	for _, request := range past.Requests {
		if request.Session != askingThread {
			t.Errorf("a request of session %s", request.Session)
		}
		sum.InputUncached += request.Tokens.InputUncached
		sum.CacheRead += request.Tokens.CacheRead
		sum.CacheWrite30m += request.Tokens.CacheWrite30m
		sum.Output += request.Tokens.Output
		sum.ReasoningOutput += request.Tokens.ReasoningOutput
		sum.CachedInputReported += request.Tokens.CachedInputReported
	}
	if len(past.Requests) != 5 || sum != reviewed || past.ReviewsUnseen != 0 {
		t.Errorf("%d requests of %+v, %d sessions with unseen reviews", len(past.Requests), sum, past.ReviewsUnseen)
	}
	if past := readPast(t, home(withoutReviews(asking)), time.Time{}); past.ReviewsUnseen != 1 {
		t.Errorf("an older Codex: %d sessions with unseen reviews", past.ReviewsUnseen)
	}
}
