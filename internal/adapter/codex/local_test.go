package codex

import (
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focus"
)

// TestReadNewestLocalCountsASessionsSubagents reads a developer's Codex home:
// the session with its subagent's request, never the subagent as a session of
// its own, and a line Codex has not finished writing left for later.
func TestReadNewestLocalCountsASessionsSubagents(t *testing.T) {
	const subagent = "00000000-0000-4000-8000-0000000000c1"
	home := homeWith(t,
		rollout{actionThread, fixture(t, actionFixture) + `{"timestamp":"2026-11-07T13:28:5`, actionEnd},
		rollout{subagent, strings.ReplaceAll(fixture(t, "testdata/not-recorded/subagent/rollout.jsonl"), "@parent", actionThread), actionEnd},
	)
	sessions, unread, err := ReadNewestLocal(home, []string{"/work"})
	if err != nil || unread != 0 || len(sessions) != 1 {
		t.Fatalf("%d sessions, %d unread, err %v", len(sessions), unread, err)
	}
	report := sessions[0].Report
	if report.SessionID != actionThread || len(report.Requests) != 3 || report.Requests[2].ID != "response-sub-1" || report.CostBasis != focus.ListEquivalent {
		t.Errorf("report %+v", report)
	}
	if sessions, _, err := ReadNewestLocal(home, []string{"/elsewhere"}); err != nil || len(sessions) != 0 {
		t.Errorf("%d sessions of another directory, err %v", len(sessions), err)
	}
}
