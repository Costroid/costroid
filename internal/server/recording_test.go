package server

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/policy"
)

// demoRecording reads the rows of the recorded Codex run costroid demo
// --state capped shows, as the run wrote them, and marked as costroid demo
// --out writes them: each with costroid/origin recording added. That run
// ended on 2026-11-01, before the day the test's ledger reads as today, so
// its rows are refused for no other reason.
func demoRecording(t *testing.T) (run, recorded []byte) {
	t.Helper()
	run, err := os.ReadFile(filepath.Join("..", "..", "cmd", "costroid", "demo", "capped.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var marked bytes.Buffer
	mark := focus.Shape{Tags: map[string]string{policy.TagOrigin: policy.OriginRecording}}
	if _, err := focus.Shaped(&marked, mark).Write(run); err != nil {
		t.Fatal(err)
	}
	return run, marked.Bytes()
}

// TestALedgerRefusesTheDemosRecordedRun posts the demo's recorded run to the
// ledger as costroid demo --out writes it, and one row of it after a run's
// own row: each body is refused with 422 ROW_INVALID and nothing of it is
// stored, the run's row beside the recorded one included. The same rows
// without the mark are stored, 4 of them, so the refusal is the mark's: a
// recording is never a tenant's spend, and it cannot ride in beside rows that
// are.
func TestALedgerRefusesTheDemosRecordedRun(t *testing.T) {
	run, recorded := demoRecording(t)
	oneRecorded := bytes.SplitAfter(recorded, []byte("\n"))[0]
	for name, body := range map[string][]byte{
		"the demo's recorded run":            recorded,
		"one recorded row after a run's own": append(lines(t, row("req-1", focus.Output, 100)), oneRecorded...),
	} {
		t.Run(name, func(t *testing.T) {
			w, ledger := memoryWorld(t)
			got := w.rows(w.token(), body).want(t, http.StatusUnprocessableEntity)
			if stored := ledger.stored(t, tenantA); got.code(t) != codeInvalidRow || len(stored) != 0 {
				t.Fatalf("code %s, %d rows stored: %s", got.code(t), len(stored), got.body)
			}
		})
	}
	w, ledger := memoryWorld(t)
	w.rows(w.token(), run).want(t, http.StatusOK)
	if stored := ledger.stored(t, tenantA); len(stored) != 4 {
		t.Errorf("the same rows without the mark: %d rows stored, want 4", len(stored))
	}
}
