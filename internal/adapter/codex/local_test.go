package codex

import (
	"strings"
	"testing"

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
	last, found, unread, err := ReadLastLocal(home, []string{"/work"})
	if err != nil || unread != 0 || !found {
		t.Fatalf("found %t, %d unread, err %v", found, unread, err)
	}
	report := last.Report
	if report.SessionID != actionThread || len(report.Requests) != 3 || report.Requests[2].ID != "response-sub-1" || report.CostBasis != focus.ListEquivalent {
		t.Errorf("report %+v", report)
	}
	if other, found, _, err := ReadLastLocal(home, []string{"/elsewhere"}); err != nil || found {
		t.Errorf("session %s of another directory, err %v", other.Report.SessionID, err)
	}
}
