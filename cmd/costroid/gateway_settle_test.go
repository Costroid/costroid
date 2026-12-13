package main

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/gateway"
)

// litellmWriteAt is the longest interval at which one LiteLLM worker writes
// its queued spend to the store by default: PROXY_BATCH_WRITE_AT, 10 seconds,
// plus a random 0 to 5 drawn once at its startup
// (initialize_scheduled_background_jobs in litellm/proxy/proxy_server.py at
// v1.108.1). Each worker holds a queue of its own and writes it on its own
// schedule. With use_redis_transaction_buffer set, each worker writes its queue
// to Redis on that schedule instead, and only the worker that holds the lock
// writes Redis to the store, on its own (_commit_spend_updates_to_db_with_redis
// in litellm/proxy/db/db_spend_update_writer.py).
const litellmWriteAt = 15 * time.Second

// settleScale shrinks the timeline of TestCloseStatesNoFigureTheStoreHasNotWritten,
// so that a test second is 20 ms, and close's own waits shrink with it.
const settleScale = 50

// TestCloseStatesNoFigureTheStoreHasNotWritten closes a key whose spend
// reaches LiteLLM's store as LiteLLM's code allows it to, with no slow store
// and no setting changed: by more than one worker, or through the Redis buffer.
// A ledger and Costroid Platform keep the first figure they take for a key and
// never a later one, so close must never state a figure that lacks spend the
// store had still to write. Here every write lands inside close's wait, so
// close states the whole figure.
func TestCloseStatesNoFigureTheStoreHasNotWritten(t *testing.T) {
	newGatewayJob(t)
	w := newAttestWorld(t)
	t.Setenv(ingestURLVariable, w.ledger.URL+"/ledger/v1/rows")
	run := gateway.Binding{Repository: "github.com/acme/widgets", Run: gatewayRunID, Attempt: "1"}
	at := func(d time.Duration) time.Duration { return d / settleScale }
	for name, written := range map[string]func(since time.Duration) string{
		// Two workers served the run. The first writes its share 2 s after
		// close first reads the key; the second writes its own one write
		// interval later, less half a second, within the interval as it must.
		"two workers, each writing on its own schedule": func(since time.Duration) string {
			switch {
			case since < at(2*time.Second):
				return "0"
			case since < at(2*time.Second+litellmWriteAt-time.Second/2):
				return "0.012"
			}
			return "0.018"
		},
		// The worker that served the run writes its queue to Redis at most one
		// interval after close first reads the key, and the worker that holds
		// the lock writes Redis to the store at most one interval after that,
		// in a transaction that takes the store 2 s.
		"one worker, through the Redis buffer": func(since time.Duration) string {
			if since < at(2*litellmWriteAt+2*time.Second) {
				return "0"
			}
			return "0.018"
		},
	} {
		t.Run(name, func(t *testing.T) {
			w.raw = nil
			_, counter := settlingGateway(t, run, func(since time.Duration, _ int) string { return written(since) })
			counter.Poll = gatewayPoll / settleScale
			counter.Stable = closeSpendStable / settleScale
			counter.Settle = closeSpendSettle / settleScale
			var stdout, stderr bytes.Buffer
			if err := closeKey(context.Background(), counter, 0, w.ledger.Client(), false, statementPace.limit, &stdout, &stderr); err != nil {
				t.Fatalf("%v: %s", err, stderr.String())
			}
			var body gateway.SpendAttestation
			if err := json.Unmarshal(w.raw, &body); err != nil {
				t.Fatalf("close stated no figure, though the store's last write came inside its wait: %v: %s", err, stderr.String())
			}
			if body.Spend != "0.018" {
				t.Errorf("close stated USD %s to the ledger, before the store held the run's USD 0.018", body.Spend)
			}
		})
	}
}
