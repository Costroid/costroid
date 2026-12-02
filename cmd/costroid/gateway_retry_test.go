package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/gateway"
	"github.com/Costroid/costroid/internal/gateway/gatewaytest"
)

// outage is a ledger that is down for one kind of statement: for the first
// sends of it, or for every send. It answers costroid serve's own 503
// ISSUER_KEYS_UNAVAILABLE with serve's Retry-After of 60 s, or another status
// and code, or it hangs up. Serve holds its port the while, so no other
// server can answer in its place. It counts the sends and keeps the bearer of
// each.
type outage struct {
	// path ends the path of the statements it is down for.
	path string
	// left is how many sends it still fails, and every send when below 0.
	left int
	// hangUp hangs up in place of an answer.
	hangUp bool
	// status and code answer in place of serve's 503, with retry as the
	// Retry-After when it is set.
	status      int
	code, retry string

	mu      sync.Mutex
	bearers []string
}

const (
	attestationPath = "/v1/credentials"
	spendPath       = "/spend"
)

// keysDown is serve unable to read the signing keys of GitHub's tokens, for
// the first sends of the statements whose path ends so.
func keysDown(path string, sends int) *outage {
	return &outage{path: path, left: sends, status: http.StatusServiceUnavailable, code: "ISSUER_KEYS_UNAVAILABLE", retry: "60"}
}

// hangsUp is a ledger that hangs up on the first sends of the statements
// whose path ends so.
func hangsUp(path string, sends int) *outage {
	return &outage{path: path, left: sends, hangUp: true}
}

// answers answers r in serve's place while the ledger is down for it, and
// reports whether it did.
func (o *outage) answers(w http.ResponseWriter, r *http.Request) bool {
	if o == nil || !strings.HasSuffix(r.URL.Path, o.path) {
		return false
	}
	o.mu.Lock()
	o.bearers = append(o.bearers, r.Header.Get("Authorization"))
	down := o.left != 0
	if o.left > 0 {
		o.left--
	}
	o.mu.Unlock()
	switch {
	case !down:
		return false
	case o.hangUp:
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			panic(err)
		}
		_ = conn.Close()
		return true
	}
	if o.retry != "" {
		w.Header().Set("Retry-After", o.retry)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(o.status)
	fmt.Fprintf(w, `{"error":{"code":%q,"message":"An outage of this test."}}`, o.code)
	return true
}

// sent is the bearers of the sends the outage saw, interrupted or not.
func (o *outage) sent() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.bearers...)
}

// quickSecond is a second of the statements' waits in these tests.
const quickSecond = 5 * time.Millisecond

// quickStatements makes a second of the statements' waits last second, so a
// test waits their bound and a Retry-After at that scale.
func quickStatements(t *testing.T, second time.Duration) {
	t.Helper()
	pace, was := statementPace, retryAfterSecond
	statementPace = verdictPace{interval: 2 * second, limit: 150 * second, every: 10 * second}
	retryAfterSecond = second
	t.Cleanup(func() { statementPace, retryAfterSecond = pace, was })
}

// exitOf is the code gateway mint and close exit with when they end on err.
func exitOf(err error) int {
	switch {
	case err == nil:
		return 0
	case refusedByLedger(err), errors.Is(err, errStatementRefused):
		return exitRejected
	}
	return cli.Fail(io.Discard, err)
}

// holdsTheKey reports whether the gateway holds a key under the run's alias.
func (j *gatewayJobs) holdsTheKey() bool {
	_, held := j.stub.Key(gatewayAlias)
	return held
}

// attested reports whether the ledger holds an attestation of the key.
func (l *memoryLedger) attested(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, found := l.minted[id]
	return found
}

// mintedAndSpent mints the run's key in the recipe's mint job, spends USD
// 0.018 on it and completes the run, as the close job finds it.
func (j *gatewayJobs) mintedAndSpent(t *testing.T, key string) string {
	t.Helper()
	id := gateway.KeyID(key)
	if code, stdout, stderr := j.mint(t, "1"); code != 0 || strings.TrimSpace(stdout) != id {
		t.Fatalf("mint: exit %d, %q: %s", code, stdout, stderr)
	}
	j.stub.SetSpend(gatewayAlias, "0.018")
	j.github.complete(gatewayRunID)
	return id
}

// TestALedgerThatAsksForTheCountLaterIsSentItAgain closes a run's key while
// the ledger cannot take the figure at first: costroid serve answers 503
// ISSUER_KEYS_UNAVAILABLE with a Retry-After of 60 s, or the ledger hangs up.
// Close sends the same figure again under the same token, after the
// Retry-After where one was named, says what it waits for, and the ledger
// holds the figure. The key is deleted once the ledger has taken it.
func TestALedgerThatAsksForTheCountLaterIsSentItAgain(t *testing.T) {
	for name, tc := range map[string]struct {
		down   *outage
		waited time.Duration
		said   string
	}{
		"serve's 503 once": {keysDown(spendPath, 1), 60, "costroid: gateway: the ledger's spend attestation answered 503: ISSUER_KEYS_UNAVAILABLE, so it is sent again for up to " + span(150*quickSecond) + "\n" +
			"costroid: still waiting for the ledger to take the gateway's count, " + span(10*quickSecond) + " of at most " + span(150*quickSecond) + "\n"},
		"a hang-up at once": {hangsUp(spendPath, 1), 2, "costroid: gateway: ask for the ledger's spend attestation: EOF, so it is sent again for up to " + span(150*quickSecond) + "\n"},
	} {
		t.Run(name, func(t *testing.T) {
			const second = quickSecond
			quickStatements(t, second)
			jobs, key := newGatewayJobs(t)
			id := jobs.mintedAndSpent(t, key)
			jobs.world.down.Store(tc.down)
			started := time.Now()
			stdout, stderr, err := jobs.close(t, "1")
			took := time.Since(started)
			held, found := jobs.world.ledger.heldSpend(id)
			t.Logf("close: exit %d, stdout %q, the ledger holds USD %q (%t), the gateway holds the key: %t; said:\n%s%v", exitOf(err), stdout, held, found, jobs.holdsTheKey(), stderr, err)
			if err != nil || stdout != "deleted\n" || held != "0.018" {
				t.Fatalf("close: exit %d, %q, the ledger holds USD %q: %s", exitOf(err), stdout, held, stderr)
			}
			bearers := tc.down.sent()
			if len(bearers) != 2 || bearers[0] != bearers[1] || took < tc.waited*second {
				t.Errorf("the figure went %d times, in %s, want twice under one token after %d s", len(bearers), took, tc.waited)
			}
			if !strings.Contains(stderr, tc.said) {
				t.Errorf("close did not say what it waits for, %q: %s", tc.said, stderr)
			}
		})
	}
}

// TestACountTheLedgerCannotTakeWithinTheBoundKeepsTheKey closes a run's key
// while the ledger is down for the whole bound of 150 s: it answers serve's
// 503 with a Retry-After of 60 s each time, so the figure goes three times,
// or it hangs up each time. Close keeps the key, prints kept, names the key,
// the run, the attempt and the figure as the ledger takes them, and exits 1
// or 125. Once the ledger is back, the close job run again reads the same
// settled figure from the key it kept, states it, and deletes the key. The
// ledger holds the run's figure.
func TestACountTheLedgerCannotTakeWithinTheBoundKeepsTheKey(t *testing.T) {
	for name, tc := range map[string]struct {
		down  *outage
		exit  int
		sends int
	}{
		"serve's 503 each time": {keysDown(spendPath, -1), exitRejected, 3},
		"a hang-up each time":   {hangsUp(spendPath, -1), exitFailure, 0},
	} {
		t.Run(name, func(t *testing.T) {
			const second = quickSecond
			quickStatements(t, second)
			jobs, key := newGatewayJobs(t)
			id := jobs.mintedAndSpent(t, key)
			jobs.world.down.Store(tc.down)
			started := time.Now()
			stdout, stderr, err := jobs.close(t, "1")
			took := time.Since(started)
			held, found := jobs.world.ledger.heldSpend(id)
			t.Logf("close: exit %d, stdout %q, the ledger holds USD %q (%t), the gateway holds the key: %t; said:\n%s%v", exitOf(err), stdout, held, found, jobs.holdsTheKey(), stderr, err)
			if exitOf(err) != tc.exit || stdout != "kept\n" || found || !jobs.holdsTheKey() {
				t.Errorf("close: exit %d, %q, the ledger holds USD %q, the gateway holds the key: %t: %s", exitOf(err), stdout, held, jobs.holdsTheKey(), stderr)
			}
			if sends := len(tc.down.sent()); tc.sends > 0 && sends != tc.sends || sends < 2 || took > 150*second+5*time.Second {
				t.Errorf("the figure went %d times in %s, want %d within the bound", sends, took, tc.sends)
			}
			form := "costroid: the ledger takes it as POST /v1/credentials/" + id + `/spend {"repository":"github.com/acme/widgets","run_id":"` + gatewayRunID + `","run_attempt":"1","currency":"USD","spend":"0.018"}` + "\n"
			kept := "costroid: close keeps the key " + id + " of run " + gatewayRunID + ", attempt 1, blocked at the gateway's settled count of USD 0.018, so the close job run again can state it: nothing can spend on the key, and the gateway holds it until a close deletes it\n"
			if !strings.Contains(stderr, kept) || !strings.Contains(stderr, form) {
				t.Errorf("close did not name the key, the run, the attempt and the figure:\n%s", stderr)
			}
			if !jobs.stub.Blocked(gatewayAlias) {
				t.Error("the key close keeps is not blocked")
			}

			jobs.world.down.Store(nil)
			stdout, stderr, err = jobs.close(t, "2")
			held, found = jobs.world.ledger.heldSpend(id)
			t.Logf("the close job run again: exit %d, stdout %q, the ledger holds USD %q (%t), the gateway holds the key: %t; said:\n%s%v", exitOf(err), stdout, held, found, jobs.holdsTheKey(), stderr, err)
			if err != nil || stdout != "deleted\n" || held != "0.018" || jobs.holdsTheKey() {
				t.Errorf("the close job run again: exit %d, %q, the ledger holds USD %q: %s", exitOf(err), stdout, held, stderr)
			}
		})
	}
}

// TestARefusalOfAStatementIsNeverSentAgain answers the key's attestation and
// the gateway's count with a status that says the request is wrong, or that
// names a Retry-After beside a 4xx. Each is sent once: mint exits 1 with the
// key registered, and close exits 1 with the key deleted, as before.
func TestARefusalOfAStatementIsNeverSentAgain(t *testing.T) {
	for name, refused := range map[string]func(path string) *outage{
		"409 CREDENTIAL_SPEND_HELD": func(path string) *outage {
			return &outage{path: path, left: -1, status: http.StatusConflict, code: "CREDENTIAL_SPEND_HELD"}
		},
		"429 with a Retry-After of 1 s": func(path string) *outage {
			return &outage{path: path, left: -1, status: http.StatusTooManyRequests, code: "TOO_MANY", retry: "1"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			quickStatements(t, quickSecond)
			jobs, key := newGatewayJobs(t)
			attestation := refused(attestationPath)
			jobs.world.down.Store(attestation)
			code, stdout, stderr := jobs.mint(t, "1")
			if code != exitRejected || strings.TrimSpace(stdout) != gateway.KeyID(key) || len(attestation.sent()) != 1 {
				t.Errorf("mint: exit %d, the attestation went %d times: %s", code, len(attestation.sent()), stderr)
			}

			id := gateway.KeyID(key)
			jobs.stub.SetSpend(gatewayAlias, "0.018")
			jobs.github.complete(gatewayRunID)
			count := refused(spendPath)
			jobs.world.down.Store(count)
			stdout, stderr, err := jobs.close(t, "1")
			if exitOf(err) != exitRejected || stdout != "deleted\n" || len(count.sent()) != 1 || jobs.holdsTheKey() {
				t.Errorf("close: exit %d, %q, the figure went %d times: %s", exitOf(err), stdout, len(count.sent()), stderr)
			}
			if _, found := jobs.world.ledger.heldSpend(id); found {
				t.Error("the ledger holds a figure it refused")
			}
		})
	}
}

// TestALedgerThatAsksForTheAttestationLaterIsSentItAgain mints a run's key
// while the ledger cannot take the attestation at first, and while it is
// down for the whole bound. Within the bound, mint sends the same attestation
// again and the ledger holds it. Past it, mint exits 1 or 125 and the key
// stays registered for the mint job run again, as before.
func TestALedgerThatAsksForTheAttestationLaterIsSentItAgain(t *testing.T) {
	for name, tc := range map[string]struct {
		down  *outage
		exit  int
		sends int
	}{
		"serve's 503 once":      {keysDown(attestationPath, 1), 0, 2},
		"a hang-up at once":     {hangsUp(attestationPath, 1), 0, 2},
		"serve's 503 each time": {keysDown(attestationPath, -1), exitRejected, 3},
		"a hang-up each time":   {hangsUp(attestationPath, -1), exitFailure, 0},
	} {
		t.Run(name, func(t *testing.T) {
			quickStatements(t, quickSecond)
			jobs, key := newGatewayJobs(t)
			jobs.world.down.Store(tc.down)
			code, stdout, stderr := jobs.mint(t, "1")
			attested := jobs.world.ledger.attested(gateway.KeyID(key))
			t.Logf("mint: exit %d, stdout %q, the ledger holds the attestation: %t; said:\n%s", code, stdout, attested, stderr)
			if code != tc.exit || strings.TrimSpace(stdout) != gateway.KeyID(key) || attested != (tc.exit == 0) || !jobs.holdsTheKey() {
				t.Fatalf("mint: exit %d, %q, attested %t: %s", code, stdout, attested, stderr)
			}
			if sends := len(tc.down.sent()); tc.sends > 0 && sends != tc.sends || sends < 2 {
				t.Errorf("the attestation went %d times, want %d", sends, tc.sends)
			}
		})
	}
}

// TestTheLedgerAndThePlatformWaitOneBoundBetweenThem mints the key of the run
// a workflow_run event follows, with a ledger and Costroid Platform named,
// while both answer 503 with a Retry-After of 60 s each time. Each is sent
// the attestation three times, in turns, and the command ends once the bound
// of 150 s has passed, not after a bound for each: the worst case of two
// destinations down is one bound.
func TestTheLedgerAndThePlatformWaitOneBoundBetweenThem(t *testing.T) {
	platform := newStatementPlatform(t)
	job, _ := exampleJob(t)
	platform.names(t)
	const second = 5 * time.Millisecond
	quickStatements(t, second)
	unavailable := statementTurn{status: http.StatusServiceUnavailable, body: refusalExample("INSTALLATION_PROOF_KEYS_UNAVAILABLE", attestationWrite), retry: "60"}
	platform.turns = []statementTurn{unavailable, unavailable, unavailable}
	var mu sync.Mutex
	ledgerSends := 0
	ledger := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		ledgerSends++
		mu.Unlock()
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(`{"error":{"code":"ISSUER_KEYS_UNAVAILABLE"}}`))
	}))
	t.Cleanup(ledger.Close)
	t.Setenv(ingestURLVariable, ledger.URL+"/v1/rows")

	started := time.Now()
	code, _, stderr := job.mintFor(t, gatewaytest.New(t, gatewayAdmin))
	took := time.Since(started)
	writes, _ := platform.sent()
	mu.Lock()
	sends := ledgerSends
	mu.Unlock()
	if code != exitRejected || sends != 3 || len(writes) != 3 {
		t.Errorf("exit %d, the ledger was sent the attestation %d times and the platform %d, want 3 each: %s", code, sends, len(writes), stderr)
	}
	if took < 120*second || took >= 200*second {
		t.Errorf("mint took %s, want the 120 s of two waits inside one bound of 150 s, at %s a second", took, second)
	}
	if !strings.Contains(stderr, "costroid: still waiting for the ledger and Costroid Platform to take the key's attestation, "+span(10*second)+" of at most "+span(150*second)+"\n") {
		t.Errorf("mint did not say it waits for both: %s", stderr)
	}
}

// TestCloseBlocksTheKeyBeforeItReadsTheCount closes a run's key with a
// ledger named. Close reads the key once to learn its id, blocks it, and only
// then reads the spend until it settles: every read of the settling figure
// finds the key blocked, and the key authenticates no request of its own. A
// request that passed the gateway before the block and ends after it lands
// its spend during the wait, and the figure sent holds it.
func TestCloseBlocksTheKeyBeforeItReadsTheCount(t *testing.T) {
	newGatewayJob(t)
	w := newAttestWorld(t)
	t.Setenv(ingestURLVariable, w.ledger.URL+"/ledger/v1/rows")
	run := gateway.Binding{Repository: "github.com/acme/widgets", Run: gatewayRunID, Attempt: "1"}
	key := "sk-a-run-key-of-sixteen-or-more"
	stub := gatewaytest.New(t, gatewayAdmin)
	stub.Add(gatewaytest.Key{Key: key, Alias: gatewayAlias})
	stub.SetSpend(gatewayAlias, "0.012")
	var mu sync.Mutex
	var readsBlocked []bool
	ownStatus := 0
	stub.BeforeList = func(call int) {
		blocked := stub.Blocked(gatewayAlias)
		if call == 2 {
			request, _ := http.NewRequest(http.MethodGet, stub.URL+"/key/info", nil)
			request.Header.Set("Authorization", "Bearer "+key)
			if answer, err := http.DefaultClient.Do(request); err == nil {
				answer.Body.Close()
				mu.Lock()
				ownStatus = answer.StatusCode
				mu.Unlock()
			}
		}
		mu.Lock()
		defer mu.Unlock()
		readsBlocked = append(readsBlocked, blocked)
		if call == 3 {
			stub.SetSpend(gatewayAlias, "0.018")
		}
	}
	counter := gateway.Counter{
		Client: gateway.NewClient(stub.URL), AdminKey: gatewayAdmin, Run: run,
		Poll: time.Millisecond, Stable: 50 * time.Millisecond, Settle: 2 * time.Second,
	}
	var stdout, stderr bytes.Buffer
	if err := closeKey(context.Background(), counter, 0, w.ledger.Client(), false, statementPace.limit, &stdout, &stderr); err != nil {
		t.Fatalf("%v: %s", err, stderr.String())
	}
	mu.Lock()
	reads, own := append([]bool(nil), readsBlocked...), ownStatus
	mu.Unlock()
	if len(reads) < 3 || reads[0] || slices.Contains(reads[1:], false) || own != http.StatusUnauthorized {
		t.Errorf("the key was blocked at the reads %v, and its own request answered %d; want blocked after the first read, which finds its id, at every read after, and 401", reads, own)
	}
	var body gateway.SpendAttestation
	if err := json.Unmarshal(w.raw, &body); err != nil || body.Spend != "0.018" || stdout.String() != "deleted\n" {
		t.Errorf("the ledger read %s, close printed %q; want the spend that landed after the block, USD 0.018", w.raw, stdout.String())
	}
}

// TestSendForSetsTheBoundAndIsRefusedPastFourMinutes mints against a ledger
// that hangs up on every send, with --send-for of 20 ms on a test clock whose
// default bound is 300 ms: mint stops sending within the shorter bound and
// says so. A bound of no time, or past 4 minutes, which the statement's
// token would not outlive, is refused as a wrong command line.
func TestSendForSetsTheBoundAndIsRefusedPastFourMinutes(t *testing.T) {
	// The bound leaves the first send half a second on a slow machine, and is
	// a third of the 150 of these seconds that mint would wait without it.
	const second = 10 * time.Millisecond
	quickStatements(t, second)
	jobs, key := newGatewayJobs(t)
	down := hangsUp(attestationPath, -1)
	jobs.world.down.Store(down)
	started := time.Now()
	code, stdout, stderr := jobs.mint(t, "1", "--send-for", "500ms")
	took := time.Since(started)
	if code != exitFailure || strings.TrimSpace(stdout) != gateway.KeyID(key) || !strings.Contains(stderr, "so it is sent again for up to 500ms\n") || took >= 150*second {
		t.Errorf("mint with --send-for 500ms: exit %d in %s, %d sends: %s", code, took, len(down.sent()), stderr)
	}
	for _, bound := range []string{"0s", "4m1s"} {
		code, _, stderr := execute(t, "gateway", "close", "--url", "https://gateway.example", "--send-for", bound)
		if code != exitUsage || !strings.Contains(stderr, "--send-for must be above 0 and at most 4m0s, inside the 300 s a statement's token lives") {
			t.Errorf("--send-for %s: exit %d: %s", bound, code, stderr)
		}
	}
}

// TestAGatewayThatDoesNotBlockGetsTheOrderOfTheReleaseBefore closes a run's
// key on a gateway that does not block it: an admin key limited to the nine
// routes earlier releases called, which LiteLLM answers 403, a gateway that
// does not serve /key/block, 404, and one whose block fails, 500. Close warns
// once, naming the route to add where the key may not call it, then does what
// the release before did: it reads the settled count, deletes the key before
// the ledger has any figure, and sends the figure, which the ledger holds.
// With the ledger down for the whole bound, close has deleted the key, so it
// names the figure as a record and exits 125.
func TestAGatewayThatDoesNotBlockGetsTheOrderOfTheReleaseBefore(t *testing.T) {
	const nineRoutes = "costroid: warning: gateway: the key was not blocked: gateway: the admin key may not call the route: POST /key/block answered 403. Close read the count of a key that could still spend, then deleted the key and sent the figure, as releases before this one did: add /key/block to the admin key's allowed_routes, so that close blocks the key before it reads the figure it states, as https://docs.costroid.com/gateway says\n"
	for name, tc := range map[string]struct {
		status int
		warned string
	}{
		"a key limited to the nine routes": {http.StatusForbidden, nineRoutes},
		"a gateway with no /key/block":     {http.StatusNotFound, "costroid: warning: gateway: the key was not blocked: gateway: not found: POST /key/block. Close read the count of a key that could still spend"},
		"a block that fails":               {http.StatusInternalServerError, "costroid: warning: gateway: the key was not blocked: gateway: POST /key/block answered 500. Close read the count all the same, then deleted the key and sent the figure, as releases before this one did\n"},
	} {
		t.Run(name, func(t *testing.T) {
			quickStatements(t, quickSecond)
			jobs, key := newGatewayJobs(t)
			jobs.stub.Refuse("/key/block", tc.status)
			id := jobs.mintedAndSpent(t, key)
			var heldAtDelete []string
			jobs.stub.BeforeDelete = func(int) {
				held, _ := jobs.world.ledger.heldSpend(id)
				heldAtDelete = append(heldAtDelete, held)
			}
			stdout, stderr, err := jobs.close(t, "1")
			held, _ := jobs.world.ledger.heldSpend(id)
			if err != nil || stdout != "deleted\n" || held != "0.018" || jobs.holdsTheKey() || jobs.stub.Blocked(gatewayAlias) {
				t.Fatalf("close: exit %d, %q, the ledger holds USD %q: %s", exitOf(err), stdout, held, stderr)
			}
			if len(heldAtDelete) != 1 || heldAtDelete[0] != "" {
				t.Errorf("at the delete the ledger held %q, want no figure yet: the key goes first", heldAtDelete)
			}
			if strings.Count(stderr, "costroid: warning: gateway: the key was not blocked") != 1 || !strings.Contains(stderr, tc.warned) {
				t.Errorf("close did not warn once, %q: %s", tc.warned, stderr)
			}
		})
	}
	t.Run("a key limited to the nine routes, with the ledger down", func(t *testing.T) {
		quickStatements(t, quickSecond)
		jobs, key := newGatewayJobs(t)
		jobs.stub.Refuse("/key/block", http.StatusForbidden)
		id := jobs.mintedAndSpent(t, key)
		jobs.world.down.Store(hangsUp(spendPath, -1))
		stdout, stderr, err := jobs.close(t, "1")
		record := "costroid: close deleted the key " + id + " of run " + gatewayRunID + ", attempt 1, at the gateway's settled count of USD 0.018, so no close can read the figure again: the lines below are its record\n" +
			"costroid: the ledger takes it as POST /v1/credentials/" + id + "/spend "
		if exitOf(err) != exitFailure || stdout != "deleted\n" || jobs.holdsTheKey() || !strings.Contains(stderr, nineRoutes) || !strings.Contains(stderr, record) {
			t.Errorf("close: exit %d, %q: %s", exitOf(err), stdout, stderr)
		}
	})
}
