package server

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

// storedAttempts reads the run_attempt of every stored row, in row id order.
func (w restateWorld) storedAttempts(t *testing.T) []string {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, w.db.SuperURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	rows, err := conn.Query(ctx, `SELECT coalesce(run_attempt, '') FROM focus_rows ORDER BY row_id`)
	if err != nil {
		t.Fatal(err)
	}
	attempts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return attempts
}

// TestALedgerHoldsARowOnceWhenItsSendJobRunsAgain posts a run's rows on
// Postgres under the token of attempt 1's sending job, then posts the same
// rows under the token of that job run again alone as attempt 2, as the
// ingest stage does when it fetches attempt 1's artifact. A row id is held
// once per repository and run, the attempt not part of it, so the second post
// is three duplicates and nothing else: the pull request's view and verdict,
// the month, the gateway's count and the row count read as after the first,
// contested_rows reads 0, because only one run stated the rows, and each
// stored row keeps attempt 1, the attempt of the statement that stands.
func TestALedgerHoldsARowOnceWhenItsSendJobRunsAgain(t *testing.T) {
	w := newRestateWorld(t)
	if first := w.ingested(t, w.token(), runRows()...); first.Accepted != 3 || first.Duplicates != 0 || first.Contested != 0 {
		t.Fatalf("attempt 1's post: %+v, want three accepted", first)
	}
	before := w.state(t)
	again := w.pullToken(func(claims map[string]any) { claims["run_attempt"] = "2" })
	if second := w.ingested(t, again, runRows()...); second.Accepted != 0 || second.Duplicates != 3 || second.Contested != 0 || second.Outranked != 0 {
		t.Fatalf("the post of the job run again: %+v, want three duplicates and nothing else", second)
	}
	if after := w.state(t); after != before {
		t.Fatalf("after the job run again:\n%s\nafter attempt 1:\n%s", after, before)
	}
	if view := w.view(t, w.token(), acmeRepo, acmePull); view.ContestedRows != 0 || len(view.Totals) == 0 {
		t.Errorf("the view counts %d contested rows over %d totals, want 0 contested", view.ContestedRows, len(view.Totals))
	}
	if attempts := w.storedAttempts(t); len(attempts) != 3 || attempts[0] != "1" || attempts[1] != "1" || attempts[2] != "1" {
		t.Errorf("the stored rows name attempts %q, want attempt 1 for each", attempts)
	}
}
