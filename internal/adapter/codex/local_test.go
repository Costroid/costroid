package codex

import (
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/focus"
)

// TestReadLastLocalCountsASessionsSubagents reads a developer's Codex home:
// the session with its subagent's request, never the subagent as a session of
// its own, and a line Codex has not finished writing left for later.
func TestReadLastLocalCountsASessionsSubagents(t *testing.T) {
	const subagent = "00000000-0000-4000-8000-0000000000c1"
	home := homeWith(t,
		rollout{actionThread, fixture(t, actionFixture) + `{"timestamp":"2026-11-07T13:28:5`, actionEnd},
		rollout{subagent, strings.ReplaceAll(fixture(t, "testdata/not-recorded/subagent/rollout.jsonl"), "@parent", actionThread), actionEnd},
	)
	last, found, unread, err := ReadLastLocal(home, []string{"/work"}, time.Time{})
	if err != nil || unread != 0 || !found {
		t.Fatalf("found %t, %d unread, err %v", found, unread, err)
	}
	report := last.Report
	if report.SessionID != actionThread || len(report.Requests) != 3 || report.Requests[2].ID != "response-sub-1" || report.CostBasis != focus.ListEquivalent {
		t.Errorf("report %+v", report)
	}
	if other, found, _, err := ReadLastLocal(home, []string{"/elsewhere"}, time.Time{}); err != nil || found {
		t.Errorf("session %s of another directory, err %v", other.Report.SessionID, err)
	}
}

// TestReadLastLocalTakesTheSessionWhoseSubagentWorkedLast: the main thread of
// the first session was done an hour before the second, and its subagent
// worked on until after it.
func TestReadLastLocalTakesTheSessionWhoseSubagentWorkedLast(t *testing.T) {
	const subagent, second = "00000000-0000-4000-8000-0000000000c1", "00000000-0000-4000-8000-0000000000d1"
	later := strings.NewReplacer("2026-11-07T13:", "2026-11-07T14:")
	other := later.Replace(strings.ReplaceAll(fixture(t, actionFixture), actionThread, second))
	worked := strings.NewReplacer("@parent", actionThread, "2026-11-01T11:", "2026-11-07T15:").Replace(fixture(t, "testdata/not-recorded/subagent/rollout.jsonl"))
	home := homeWith(t,
		rollout{actionThread, fixture(t, actionFixture), actionEnd},
		rollout{second, other, actionEnd.Add(time.Hour)},
		rollout{subagent, worked, actionEnd.Add(2 * time.Hour)},
	)
	last, found, unread, err := ReadLastLocal(home, []string{"/work"}, time.Time{})
	if err != nil || unread != 0 || !found || last.Report.SessionID != actionThread || len(last.Report.Requests) != 3 {
		t.Errorf("found %t, %d unread, err %v, session %s of %d requests", found, unread, err, last.Report.SessionID, len(last.Report.Requests))
	}
	if last, found, _, err := ReadLastLocal(home, []string{"/work"}, actionEnd.Add(3*time.Hour)); err != nil || found {
		t.Errorf("session %s was last written before the time asked for, err %v", last.Report.SessionID, err)
	}
}

// TestReadLastLocalCountsARepeatedResponseOnce: a subagent that starts with its
// parent's history repeats the parent's responses under their own ids.
func TestReadLastLocalCountsARepeatedResponseOnce(t *testing.T) {
	const subagent = "00000000-0000-4000-8000-0000000000c1"
	parent := fixture(t, actionFixture)
	meta, _, _ := strings.Cut(strings.ReplaceAll(fixture(t, "testdata/not-recorded/subagent/rollout.jsonl"), "@parent", actionThread), "\n")
	_, history, _ := strings.Cut(parent, "\n")
	home := homeWith(t, rollout{actionThread, parent, actionEnd}, rollout{subagent, meta + "\n" + history, actionEnd})
	last, found, _, err := ReadLastLocal(home, []string{"/work"}, time.Time{})
	if err != nil || !found || len(last.Report.Requests) != 2 {
		t.Errorf("found %t, err %v, %d requests, want the parent's 2", found, err, len(last.Report.Requests))
	}
}
