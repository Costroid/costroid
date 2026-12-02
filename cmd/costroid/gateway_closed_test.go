package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/cli"
	"github.com/Costroid/costroid/internal/gateway"
	"github.com/Costroid/costroid/internal/gateway/gatewaytest"
)

// closingRunID is the run workflow_run started on the completed event of the
// run a key is for, which runs the gateway recipe's close job.
const closingRunID = "16873410555"

// gitHubRuns is GitHub's API as the gateway recipe's mint job reads it: each
// run, its latest attempt and that attempt's status, pull request 7 by
// gatewayAuthor, and no costroid.yml at the base. It takes the token
// gh-token. A run's latest attempt is the one the job's workflow_run event
// names, in progress, until the test completes it or re-runs the run.
type gitHubRuns struct {
	server    *httptest.Server
	mu        sync.Mutex
	latest    map[string]int
	completed map[string]bool
	reads     int
}

// runRoute is the route of one run.
var runRoute = regexp.MustCompile(`^/repos/[^/]+/[^/]+/actions/runs/([0-9]+)$`)

// newGitHubRuns starts the API and names it to the job with its token.
func newGitHubRuns(t *testing.T) *gitHubRuns {
	t.Helper()
	g := &gitHubRuns{latest: map[string]int{}, completed: map[string]bool{}}
	g.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gh-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if match := runRoute.FindStringSubmatch(r.URL.Path); match != nil {
			latest, status := g.run(match[1])
			fmt.Fprintf(w, `{"id":%s,"run_attempt":%d,"status":%q}`, match[1], latest, status)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/pulls/7") {
			fmt.Fprintf(w, `{"head":{"sha":%q},"user":{"login":%q}}`, headCommit, gatewayAuthor)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(g.server.Close)
	t.Setenv("GITHUB_API_URL", g.server.URL)
	t.Setenv("GITHUB_TOKEN", "gh-token")
	return g
}

// run answers the run's latest attempt and its status. An attempt the job's
// event names past the latest is a re-run GitHub has started.
func (g *gitHubRuns) run(id string) (int, string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.reads++
	if named, err := gateway.ReadTriggeringRun(os.Getenv); err == nil && named.Run == id {
		if attempt, _ := strconv.Atoi(named.Attempt); attempt > g.latest[id] {
			g.latest[id], g.completed[id] = attempt, false
		}
	}
	if g.completed[id] {
		return g.latest[id], "completed"
	}
	return g.latest[id], "in_progress"
}

// complete ends the run's latest attempt, as GitHub does once every job of it
// has ended.
func (g *gitHubRuns) complete(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.completed[id] = true
}

// rerun starts the run's next attempt.
func (g *gitHubRuns) rerun(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.latest[id]++
	g.completed[id] = false
}

// statusReads counts the reads of a run.
func (g *gitHubRuns) statusReads() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.reads
}

// gatewayJobs runs the gateway recipe's jobs for the run gatewayRunID, attempt
// 1, against the stub gateway and costroid serve: each in a run of its own
// that workflow_run started, under its own protected token.
type gatewayJobs struct {
	job    gatewayJob
	world  *serveWorld
	github *gitHubRuns
	stub   *gatewaytest.LiteLLM
}

func newGatewayJobs(t *testing.T) (*gatewayJobs, string) {
	t.Helper()
	job := newGatewayJob(t)
	key := job.request(t)
	jobs := &gatewayJobs{job: job, world: newServeWorld(t), github: newGitHubRuns(t), stub: gatewaytest.New(t, gatewayAdmin)}
	job.triggered(t, nil)
	return jobs, key
}

// mint runs the mint job in the minting run's attempt given, with any flags
// beside the recipe's.
func (j *gatewayJobs) mint(t *testing.T, attempt string, flags ...string) (int, string, string) {
	t.Helper()
	t.Setenv("GITHUB_RUN_ID", mintingRunID)
	t.Setenv("GITHUB_RUN_ATTEMPT", attempt)
	j.world.jobToken = func() string { return j.world.protectedRunToken(mintingRunID, attempt) }
	return j.job.mint(t, j.stub, append([]string{"--for-triggering-run", "--request", filepath.Join(j.job.dir, gateway.RequestFile)}, flags...)...)
}

// close runs the close job in the closing run's attempt given, and returns
// what it printed and the error it ends on.
func (j *gatewayJobs) close(t *testing.T, attempt string) (string, string, error) {
	t.Helper()
	t.Setenv("GITHUB_RUN_ID", closingRunID)
	t.Setenv("GITHUB_RUN_ATTEMPT", attempt)
	j.world.jobToken = func() string { return j.world.protectedRunToken(closingRunID, attempt) }
	run, err := closingRun(true)
	if err != nil || run.Alias() != gatewayAlias {
		t.Fatalf("close reads the key of %q, %v", run.Alias(), err)
	}
	counter := gateway.Counter{
		Client: gateway.NewClient(j.stub.URL), AdminKey: gatewayAdmin, Run: run,
		Poll: time.Millisecond, Stable: 20 * time.Millisecond, Settle: 200 * time.Millisecond,
	}
	var stdout, stderr bytes.Buffer
	err = closeKey(context.Background(), counter, 0, j.world.serve.Client(), true, statementPace.limit, &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

// firstClose is how the first close of the run's key ended: its figure stated
// to the ledger, or never stated, as by a close whose figure had not settled,
// or by one of an earlier release that sent the figure once, to a ledger that
// could not be reached, after it had deleted the key.
type firstClose struct {
	reached bool
	// held is the figure the ledger holds for the key once it is stated.
	held string
}

// closeOnce mints the run's key, spends USD 0.018 on it, completes the run and
// closes the key once, as firstClose says. It returns the key's id and the key
// as the gateway held it.
func (j *gatewayJobs) closeOnce(t *testing.T, key string, first firstClose) (string, gatewaytest.Key) {
	t.Helper()
	id := gateway.KeyID(key)
	if code, stdout, stderr := j.mint(t, "1"); code != 0 || strings.TrimSpace(stdout) != id {
		t.Fatalf("mint: exit %d, %q: %s", code, stdout, stderr)
	}
	registered, _ := j.stub.Key(gatewayAlias)
	j.stub.SetSpend(gatewayAlias, "0.018")
	j.github.complete(gatewayRunID)
	if !first.reached {
		deleted, err := gateway.Close(context.Background(), gateway.NewClient(j.stub.URL), gatewayAdmin, gateway.Binding{Repository: "github.com/acme/widgets", Run: gatewayRunID, Attempt: "1"})
		if err != nil || !deleted {
			t.Fatalf("the key was not deleted: %v", err)
		}
		return id, registered
	}
	if stdout, stderr, err := j.close(t, "1"); stdout != "deleted\n" || err != nil {
		t.Fatalf("close: %q, %v: %s", stdout, err, stderr)
	}
	return id, registered
}

// holdsTheFirstFigure checks that the ledger holds the first close's figure
// for the key and no other, or none where it never reached the ledger.
func (j *gatewayJobs) holdsTheFirstFigure(t *testing.T, id string, first firstClose) {
	t.Helper()
	held, found := j.world.ledger.heldSpend(id)
	if held != first.held || found != first.reached || len(j.world.ledger.spent) > 1 {
		t.Errorf("the ledger holds USD %q for the key, held %t, in %d figures; want the first close's figure %q alone", held, found, len(j.world.ledger.spent), first.held)
	}
}

// TestAKeyIsNeverMintedAgainOnceItsRunHasCompleted walks the gateway recipe's
// jobs for one run, against the stub gateway and costroid serve's rules: mint,
// the agent's spend, close, then the mint job run again and the close job run
// again, as anyone who can re-run a workflow's jobs can. The attempt has
// completed when the mint job runs again, by the run's own status, or because
// a re-run of the run is in progress. So mint registers nothing, sets no
// budget, says why and exits 125, and the close job run again finds no key.
// The ledger holds one figure for the run's key, the first close's. Where the
// first close's figure never reached the ledger, it holds none, and no budget
// passes on the gateway's count.
func TestAKeyIsNeverMintedAgainOnceItsRunHasCompleted(t *testing.T) {
	for name, tc := range map[string]struct {
		first firstClose
		rerun bool
	}{
		"the first close stated its figure":              {firstClose{true, "0.018"}, false},
		"the first close stated no figure":               {firstClose{false, ""}, false},
		"a re-run of the agent's run is in progress now": {firstClose{true, "0.018"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			jobs, key := newGatewayJobs(t)
			id, _ := jobs.closeOnce(t, key, tc.first)
			if tc.rerun {
				jobs.github.rerun(gatewayRunID)
			}

			code, stdout, stderr := jobs.mint(t, "2")
			refusal := "costroid: gateway: run " + gatewayRunID + ", attempt 1, has completed, so mint registers no key for it: a key registered after the run's close would count none of its spend\n"
			if code != exitFailure || stdout != "" || !strings.Contains(stderr, refusal) {
				t.Errorf("the mint job run again: exit %d, %q: %s", code, stdout, stderr)
			}
			if generated, budgets := jobs.stub.Registrations(); generated != 1 || budgets != 0 {
				t.Errorf("the gateway registered %d keys and set %d budgets, want the first key alone", generated, budgets)
			}
			if held, ok := jobs.stub.Key(gatewayAlias); ok {
				t.Errorf("the gateway holds a key for the completed run: %+v", held)
			}
			if reads := jobs.github.statusReads(); reads != 2 {
				t.Errorf("GitHub's run was read %d times, want once at each mint", reads)
			}

			stdout, stderr, err := jobs.close(t, "2")
			if stdout != "absent\n" || err != nil || strings.Contains(stderr, "attested") {
				t.Errorf("the close job run again: %q, %v: %s", stdout, err, stderr)
			}
			jobs.holdsTheFirstFigure(t, id, tc.first)
		})
	}
}

// TestCloseStatesNoCountForAKeyRegisteredAfterTheRunsClose closes the run's
// key, then registers it again under the run's alias, as a mint that does not
// read whether the run has completed would: one of an earlier release, or one
// that read the run while it was in progress and registered after its close.
// The gateway holds the key at a spend of 0 and keeps the first key in its
// archive of deleted keys. The close job run again deletes the key, says that
// it was registered after the run's close, states no figure for it, and exits
// 125. The ledger keeps the first close's figure, or none where it never
// reached it, and never 0.
func TestCloseStatesNoCountForAKeyRegisteredAfterTheRunsClose(t *testing.T) {
	for name, first := range map[string]firstClose{
		"the first close stated its figure": {true, "0.018"},
		"the first close stated no figure":  {false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			jobs, key := newGatewayJobs(t)
			id, registered := jobs.closeOnce(t, key, first)
			jobs.stub.Add(registered)

			stdout, stderr, err := jobs.close(t, "2")
			said := "gateway: the gateway deleted the key of run " + gatewayRunID + ", attempt 1, already, and holds a key under its alias again, registered after that: close deleted it and states no count for it, because that count is not the run's spend"
			if stdout != "deleted\n" || err == nil || err.Error() != said || strings.Contains(stderr, "attested") {
				t.Fatalf("the close job run again: %q, %v: %s", stdout, err, stderr)
			}
			if code := cli.Fail(io.Discard, err); code != exitFailure {
				t.Errorf("the close job run again exits %d", code)
			}
			if _, held := jobs.stub.Key(gatewayAlias); held {
				t.Error("the key registered after the close is still registered")
			}
			jobs.holdsTheFirstFigure(t, id, first)

			stdout, stderr, err = jobs.close(t, "3")
			if stdout != "absent\n" || err != nil || strings.Contains(stderr, "attested") {
				t.Errorf("the close job run a third time: %q, %v: %s", stdout, err, stderr)
			}
		})
	}
}

// TestMintRegistersNothingForARunItCannotRead mints for the run a workflow_run
// event follows with no GITHUB_TOKEN, and with a GitHub that answers an
// error. Mint cannot tell whether the run has completed, so it registers
// nothing, sets no budget, says why and exits 125.
func TestMintRegistersNothingForARunItCannotRead(t *testing.T) {
	job := newGatewayJob(t)
	job.request(t)
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failing.Close()
	request := filepath.Join(job.dir, gateway.RequestFile)
	for name, tc := range map[string]struct {
		token, api, said string
	}{
		"no GITHUB_TOKEN":           {"", failing.URL, "costroid: gateway: mint reads whether run " + gatewayRunID + ", attempt 1, has completed through GITHUB_TOKEN, and it is not set\n"},
		"GitHub answering an error": {"gh-token", failing.URL, "costroid: gateway: fetch the run's status: GitHub answered 500\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("GITHUB_API_URL", tc.api)
			job.triggered(t, nil)
			t.Setenv("GITHUB_TOKEN", tc.token)
			stub := gatewaytest.New(t, gatewayAdmin)
			code, stdout, stderr := job.mint(t, stub, "--for-triggering-run", "--request", request)
			if code != exitFailure || stdout != "" || !strings.Contains(stderr, tc.said) {
				t.Errorf("exit %d, %q: %s", code, stdout, stderr)
			}
			if generated, budgets := stub.Registrations(); generated != 0 || budgets != 0 {
				t.Errorf("mint registered %d keys and set %d budgets", generated, budgets)
			}
		})
	}
}
