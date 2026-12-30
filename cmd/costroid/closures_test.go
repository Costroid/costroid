package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// sweepNow is the clock of the sweep tests: a sweep reads from 14 days
// before it.
var sweepNow = time.Date(2026, 12, 6, 3, 17, 4, 0, time.UTC)

// atSweepNow sets merged's clock for one test.
func atSweepNow(t *testing.T) {
	t.Helper()
	mergedNow = func() time.Time { return sweepNow }
	t.Cleanup(func() { mergedNow = time.Now })
}

// storedClosure is a closure the stub holds, with its grade.
type storedClosure struct {
	document closureDocument
	grade    string
}

// closureStub answers the closure and sweep paths of integration/v0.9 as the
// contract's table says: a merge fact outranks a closure, a later close or a
// higher grade replaces one, and a token_verified closure is withdrawn only
// under a run token that would store one. Each body it takes and each answer
// it gives is held to the contract's copy.
type closureStub struct {
	t       *testing.T
	parent  *mergeStub
	schemas map[string]*jsonschema.Schema
	// held are the closures by id, merged the pull requests that hold a merge
	// fact, and sweeps the sweeps by id.
	held   map[string]storedClosure
	merged map[int]bool
	sweeps map[string]sweepDocument
	// reverts are the reverts by id, nil for a platform with no revert path.
	reverts map[string]heldRevert
	// answers, by method and path, answer in place of the table.
	answers map[string][]turn

	calls  []string
	bodies map[string][]byte
	asked  []url.Values
	tokens []string
}

func newClosureStub(t *testing.T, parent *mergeStub) *closureStub {
	t.Helper()
	schemas := map[string]*jsonschema.Schema{}
	for _, name := range []string{"ClosureDocument", "Closure", "ClosureList", "SweepDocument", "Sweep"} {
		schemas[name] = contractSchema(t, contractV09, name)
	}
	return &closureStub{
		t: t, parent: parent, schemas: schemas, held: map[string]storedClosure{}, merged: map[int]bool{},
		sweeps: map[string]sweepDocument{}, answers: map[string][]turn{}, bodies: map[string][]byte{},
	}
}

// newV09MergeStub is a platform that states integration/v0.9 beside every
// earlier version, with its closure paths.
func newV09MergeStub(t *testing.T) *mergeStub {
	t.Helper()
	stub := newV07MergeStub(t)
	stub.states[contractV09.path()] = contractV09
	stub.closures = newClosureStub(t, stub)
	return stub
}

func (c *closureStub) valid(name string, body []byte) {
	c.t.Helper()
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err == nil {
		err = c.schemas[name].Validate(instance)
	}
	if err != nil {
		c.t.Errorf("%s breaks the contract's %s: %v", body, name, err)
	}
}

func (c *closureStub) grade(r *http.Request) string {
	if r.Header.Get("Costroid-Run-Token") == c.parent.runToken && !c.parent.unprotected {
		return tokenVerified
	}
	return unverified
}

func refuse(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	w.Write([]byte(`{"error":{"code":"` + code + `","message":"x"}}`))
}

func (c *closureStub) stored(id string, held storedClosure) []byte {
	fact := map[string]any{
		"closure_id": id, "repo": held.document.Repo, "pull_request": held.document.PullRequest,
		"closed_at": held.document.ClosedAt, "run_identity": held.grade, "ref": nil,
	}
	if held.grade == tokenVerified {
		fact["ref"] = c.parent.ref
	}
	data, _ := json.Marshal(fact)
	c.valid("Closure", data)
	return data
}

func (c *closureStub) serve(w http.ResponseWriter, r *http.Request, rest string) {
	body := new(bytes.Buffer)
	body.ReadFrom(r.Body)
	call := r.Method + " " + rest
	c.calls = append(c.calls, call)
	c.bodies[call] = body.Bytes()
	c.tokens = append(c.tokens, r.Header.Get("Costroid-Run-Token"))
	if turns := c.answers[call]; len(turns) > 0 {
		c.answers[call] = turns[1:]
		w.WriteHeader(turns[0].status)
		w.Write([]byte(turns[0].body))
		return
	}
	installation, token := r.Header.Get("Costroid-Installation-Id"), r.Header.Get("Costroid-Run-Token")
	switch {
	case r.Method == http.MethodGet:
	case token != "" && (installation == ownInstallation || installation == mergeNamespace && !strings.HasPrefix(r.URL.Path, contractV15.path()+"/") && !strings.HasPrefix(r.URL.Path, contractV22.path()+"/")):
		// integration/v0.14 takes GitLab's run token with a merge fact alone,
		// and 0.15 and later GitLab.com's here and no other GitLab's.
		refuse(w, http.StatusForbidden, "RUN_TOKEN_OWNER_MISMATCH")
		return
	case installation != testInstallation && installation != mergeNamespace && installation != ownInstallation:
		refuse(w, http.StatusBadRequest, "TOOL_INPUT_INVALID")
		return
	}
	switch {
	case strings.HasPrefix(rest, "/reverts") && c.reverts != nil:
		c.serveReverts(w, r, rest, body.Bytes())
	case r.Method == http.MethodGet && rest == "/closures":
		c.list(w, r)
	case r.Method == http.MethodPut && strings.HasPrefix(rest, "/closures/"):
		c.put(w, r, strings.TrimPrefix(rest, "/closures/"), body.Bytes())
	case r.Method == http.MethodDelete && strings.HasPrefix(rest, "/closures/"):
		id := strings.TrimPrefix(rest, "/closures/")
		held, found := c.held[id]
		switch {
		case !found:
			refuse(w, http.StatusNotFound, closureNotFound)
		case held.grade == tokenVerified && c.grade(r) != tokenVerified:
			refuse(w, http.StatusConflict, closureHeld)
		default:
			delete(c.held, id)
			w.WriteHeader(http.StatusNoContent)
		}
	case r.Method == http.MethodPut && strings.HasPrefix(rest, "/sweeps/"):
		c.valid("SweepDocument", body.Bytes())
		var document sweepDocument
		json.Unmarshal(body.Bytes(), &document)
		id := strings.TrimPrefix(rest, "/sweeps/")
		c.sweeps[id] = document
		stored := map[string]any{"sweep_id": id, "repo": document.Repo, "from": document.From, "to": document.To, "run_identity": unverified, "ref": nil}
		if document.Reverts {
			stored["reverts"] = true
		}
		if c.grade(r) == tokenVerified {
			stored["run_identity"], stored["ref"] = tokenVerified, c.parent.ref
		}
		answer, _ := json.Marshal(stored)
		c.valid("Sweep", answer)
		w.WriteHeader(http.StatusCreated)
		w.Write(answer)
	default:
		refuse(w, http.StatusNotFound, "NOT_FOUND")
	}
}

func (c *closureStub) list(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	c.asked = append(c.asked, query)
	asked := strings.Split(query.Get("pull_requests"), ",")
	if len(asked) > closuresAsked {
		refuse(w, http.StatusBadRequest, "TOOL_INPUT_INVALID")
		return
	}
	var listed []json.RawMessage
	for id, held := range c.held {
		if held.document.Repo == query.Get("repo") && slices.Contains(asked, strconv.Itoa(held.document.PullRequest)) {
			listed = append(listed, c.stored(id, held))
		}
	}
	answer, _ := json.Marshal(map[string]any{"closures": append([]json.RawMessage{}, listed...)})
	c.valid("ClosureList", answer)
	w.Write(answer)
}

func (c *closureStub) put(w http.ResponseWriter, r *http.Request, id string, body []byte) {
	c.valid("ClosureDocument", body)
	var document closureDocument
	json.Unmarshal(body, &document)
	grade := c.grade(r)
	rank := map[string]int{unverified: 0, tokenVerified: 1}
	held, found := c.held[id]
	switch {
	case c.merged[document.PullRequest]:
		refuse(w, http.StatusConflict, closureMerged)
		return
	case !found:
		c.held[id] = storedClosure{document, grade}
		w.WriteHeader(http.StatusCreated)
	case document.ClosedAt == held.document.ClosedAt && rank[grade] > rank[held.grade],
		document.ClosedAt > held.document.ClosedAt && rank[grade] >= rank[held.grade]:
		c.held[id] = storedClosure{document, grade}
		w.WriteHeader(http.StatusCreated)
	case document.ClosedAt == held.document.ClosedAt:
		w.WriteHeader(http.StatusOK)
	default:
		refuse(w, http.StatusConflict, closureConflict)
		return
	}
	w.Write(c.stored(id, c.held[id]))
}

// sweepHost is GitHub with the merge queue's push, and, inside the sweep's
// 14 days: 1483 closed without a merge, 1491 open again after a close, 1488
// merged, and 1495 open. 1400 closed without a merge before the 14 days.
func sweepHost(t *testing.T) *scmtest.Stub {
	t.Helper()
	host := mergeHost(t)
	day := func(n int) time.Time { return sweepNow.Add(-time.Duration(n) * 24 * time.Hour) }
	host.Pulls = append(host.Pulls,
		scmtest.Pull{Number: 1483, State: "closed", UpdatedAt: day(2), ClosedAt: day(3).Add(-time.Hour)},
		scmtest.Pull{Number: 1491, State: "open", UpdatedAt: day(1)},
		scmtest.Pull{Number: 1488, State: "closed", UpdatedAt: day(4), MergedAt: day(4), MergeCommitSHA: merge1488},
		scmtest.Pull{Number: 1495, State: "open", UpdatedAt: day(5)},
		scmtest.Pull{Number: 1400, State: "closed", UpdatedAt: day(20), ClosedAt: day(20)},
	)
	return host
}

const (
	merge1488    = "d4e1b07a93c2f5e86b0a1d7c4f9e23b6a8c5d071"
	mergedAt1488 = "2026-12-02T03:17:04Z"
	closedAt1483 = "2026-12-03T02:17:04Z"
	sweepFrom    = "2026-11-22T03:17:04Z"
	sweepTo      = "2026-12-06T03:17:04Z"
	sweepID      = "903114-16990415532-1"
)

// TestMergedSweepsTheClosuresOfAPlatformThatStatesV09 sends a merge queue's
// push to a platform of integration/v0.9. merged sends the merge facts by
// v0.9, then asks which of the listed pull requests hold a closure, withdraws
// the closure of 1491, which is open again, sends a closure for 1483, which
// closed without a merge, and none for 1400, which closed before the 14
// days. 1488 merged in the span, and the push did not send its fact, so the
// sweep does. Last it states the sweep of those 14 days.
// Every body is the contract's, with the installation and the run token.
func TestMergedSweepsTheClosuresOfAPlatformThatStatesV09(t *testing.T) {
	atSweepNow(t)
	stub := newV09MergeStub(t)
	stub.closures.held["903114-1491"] = storedClosure{closureDocument{"github.com/" + testRepository, 1491, "2026-12-01T09:00:00Z"}, tokenVerified}
	code, stdout, stderr := stub.merged(t, stub.pushEnv(t, sweepHost(t), groupCommit, tipCommit))
	if code != 0 || stdout != "" || !strings.HasPrefix(stderr, mergedVersionLine(contractV09)) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if want := []string{
		"GET /api/integration/v0.22/identity",
		"GET /api/integration/v0.15/identity",
		"GET /api/integration/v0.11/identity",
		"GET /api/integration/v0.9/identity",
		"PUT /api/integration/v0.9/merges/903114-1481",
		"PUT /api/integration/v0.9/merges/903114-1482",
		"PUT /api/integration/v0.9/merges/903114-1488",
		"GET /api/integration/v0.9/closures",
		"DELETE /api/integration/v0.9/closures/903114-1491",
		"PUT /api/integration/v0.9/closures/903114-1483",
		"PUT /api/integration/v0.9/sweeps/" + sweepID,
	}; !slices.Equal(stub.sentRequests(), want) {
		t.Errorf("the platform was asked %q, want %q", stub.sentRequests(), want)
	}
	if len(stub.closures.asked) != 1 || stub.closures.asked[0].Get("repo") != "github.com/"+testRepository || stub.closures.asked[0].Get("pull_requests") != "1491,1495,1483" {
		t.Errorf("GET /closures asked %v", stub.closures.asked)
	}
	var sent closureDocument
	if err := json.Unmarshal(stub.closures.bodies["PUT /closures/903114-1483"], &sent); err != nil || sent != (closureDocument{"github.com/" + testRepository, 1483, closedAt1483}) {
		t.Errorf("the closure is %s", stub.closures.bodies["PUT /closures/903114-1483"])
	}
	if got := stub.closures.sweeps[sweepID]; got != (sweepDocument{"github.com/" + testRepository, sweepFrom, sweepTo, false}) {
		t.Errorf("the sweep is %+v", got)
	}
	for index, call := range stub.closures.calls {
		if token := stub.closures.tokens[index]; call != "GET /closures" && token != testRunToken {
			t.Errorf("%s went with run token %q", call, token)
		}
	}
	if _, found := stub.closures.held["903114-1491"]; found {
		t.Error("the closure of 1491, open again, is still held")
	}
	lines := []string{
		"costroid: closure 903114-1491, pull request 1491 of github.com/example/widgets: withdrawn, because the pull request is open again\n",
		"costroid: closure 903114-1483, pull request 1483 of github.com/example/widgets: stored as token_verified\n",
		"costroid: sweep " + sweepID + " of github.com/example/widgets: every pull request closed without a merge from " + sweepFrom + " to " + sweepTo + " is sent, stored as token_verified\n",
	}
	for _, line := range lines {
		if !strings.Contains(stderr, line) {
			t.Errorf("stderr lacks %q:\n%s", line, stderr)
		}
	}
	troubleshootingLists(t,
		"costroid: closure <id>, pull request <number> of <repo>: withdrawn, because the pull request is open again",
		"costroid: closure <id>, pull request <number> of <repo>: stored as <grade>",
		"costroid: sweep <id> of <repo>: every pull request closed without a merge from <from> to <to> is sent, stored as <grade>",
		"costroid: Costroid Platform states integration/v<version>, which has no closure path, so merged sent no closure",
	)

	// The same pass again sends no closure the platform holds as verified,
	// withdraws nothing, and states a sweep again.
	stub.closures.calls, stub.closures.asked = nil, nil
	code, _, stderr = stub.merged(t, stub.pushEnv(t, sweepHost(t), groupCommit, tipCommit))
	if want := []string{"GET /closures", "PUT /sweeps/" + sweepID}; code != 0 || !slices.Equal(stub.closures.calls, want) {
		t.Errorf("a second pass: exit %d, asked %q, want %q:\n%s", code, stub.closures.calls, want, stderr)
	}
}

// TestMergedSweepsAloneOnASchedule runs merged on a schedule: it reads no
// pushed commit, sends the merge fact of 1488, which merged in the span, and
// sends the closures and the sweep. 1491 holds no closure, so nothing is
// withdrawn. 1483 holds a merge fact and answers CLOSURE_MERGED, which counts
// as sent, so the sweep still goes.
func TestMergedSweepsAloneOnASchedule(t *testing.T) {
	atSweepNow(t)
	stub := newV09MergeStub(t)
	stub.closures.merged[1483] = true
	env := stub.pushEnv(t, sweepHost(t))
	env["GITHUB_EVENT_NAME"] = "schedule"
	delete(env, "GITHUB_SHA")
	code, stdout, stderr := stub.merged(t, env)
	if want := []string{"GET /closures", "PUT /closures/903114-1483", "PUT /sweeps/" + sweepID}; code != 0 || stdout != "" || len(stub.puts) != 1 || !slices.Equal(stub.closures.calls, want) {
		t.Fatalf("exit %d, %d merge facts, asked %q, want %q:\n%s", code, len(stub.puts), stub.closures.calls, want, stderr)
	}
	line := "costroid: closure 903114-1483, pull request 1483 of github.com/example/widgets: the pull request holds a merge fact, so the merge stands and no closure was stored\n"
	if !strings.Contains(stderr, line) || strings.Contains(stderr, "merge fact was sent") || strings.Contains(stderr, "pull request 1481") {
		t.Errorf("stderr %q lacks %q", stderr, line)
	}
	troubleshootingLists(t, "costroid: closure <id>, pull request <number> of <repo>: the pull request holds a merge fact, so the merge stands and no closure was stored")
}

// TestMergedSendsNoSweepPastARefusedClosure holds a pass whose closure is
// refused to exit 1 and no sweep: the sweep states that every closure of the
// span was sent, which one refusal makes untrue. A refused withdrawal is
// the same, and so is CLOSURE_HELD.
func TestMergedSendsNoSweepPastARefusedClosure(t *testing.T) {
	atSweepNow(t)
	for name, answer := range map[string]struct {
		call string
		turn turn
		line string
	}{
		"a refused closure": {"PUT /closures/903114-1483", turn{http.StatusForbidden, `{"error":{"code":"AUTH_TOKEN_SCOPE","message":"x"}}`},
			"costroid: Costroid Platform refused closure 903114-1483: 403 AUTH_TOKEN_SCOPE. The token lacks merges:write. Nothing was stored\n"},
		"a withdrawal held": {"DELETE /closures/903114-1491", turn{http.StatusConflict, `{"error":{"code":"CLOSURE_HELD","message":"x"}}`},
			"costroid: Costroid Platform refused the withdrawal of closure 903114-1491: 409 CLOSURE_HELD. A token_verified closure is withdrawn only under a run token that would store one. Nothing was stored\n"},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newV09MergeStub(t)
			stub.closures.held["903114-1491"] = storedClosure{closureDocument{"github.com/" + testRepository, 1491, "2026-12-01T09:00:00Z"}, unverified}
			stub.closures.answers[answer.call] = []turn{answer.turn}
			code, _, stderr := stub.merged(t, stub.pushEnv(t, sweepHost(t), tipCommit))
			if code != exitRejected || !strings.Contains(stderr, answer.line) {
				t.Errorf("exit %d, stderr lacks %q:\n%s", code, answer.line, stderr)
			}
			if len(stub.closures.sweeps) != 0 {
				t.Errorf("a sweep was sent: %+v", stub.closures.sweeps)
			}
			if !strings.HasSuffix(stderr, "costroid: no sweep was sent, because a merge fact, a closure or a withdrawal was not stored: the job sends it when it runs again\n") {
				t.Errorf("stderr does not end on the missing sweep:\n%s", stderr)
			}
		})
	}
	troubleshootingLists(t, "costroid: no sweep was sent, because a merge fact, a closure or a withdrawal was not stored: the job sends it when it runs again")

	// A refused merge fact stops the pass before any closure.
	stub := newV09MergeStub(t)
	stub.answers["903114-1482"] = []turn{{http.StatusForbidden, `{"error":{"code":"AUTH_TOKEN_SCOPE","message":"x"}}`}}
	if code, _, _ := stub.merged(t, stub.pushEnv(t, sweepHost(t), tipCommit)); code != exitRejected || len(stub.closures.calls) != 0 {
		t.Errorf("after a refused merge fact: exit %d, asked %q", code, stub.closures.calls)
	}
}

// TestMergedSweepsFromSince holds --since to the day it names, and refuses a
// day that is no day, one that is not before now, and one more than 400 days
// back.
func TestMergedSweepsFromSince(t *testing.T) {
	atSweepNow(t)
	stub := newV09MergeStub(t)
	code, _, stderr := stub.merged(t, stub.pushEnv(t, sweepHost(t), tipCommit), "--since", "2026-09-01")
	if got := stub.closures.sweeps[sweepID]; code != 0 || got.From != "2026-09-01T00:00:00Z" || got.To != sweepTo {
		t.Errorf("exit %d, sweep %+v:\n%s", code, got, stderr)
	}
	if !slices.Contains(stub.closures.calls, "PUT /closures/903114-1400") {
		t.Errorf("1400 closed inside the span and was not sent: %q", stub.closures.calls)
	}
	for since, want := range map[string]string{
		"2026-12":    `--since takes a day as YYYY-MM-DD, not "2026-12"`,
		"2026-12-07": "--since 2026-12-07 is not before now",
		"2025-10-01": "--since 2025-10-01 is more than 400 days back, the longest span a sweep states",
	} {
		stub := newV09MergeStub(t)
		code, _, stderr := stub.merged(t, stub.pushEnv(t, sweepHost(t), tipCommit), "--since", since)
		if code != exitUsage || !strings.Contains(stderr, want) || len(stub.requests) != 0 {
			t.Errorf("--since %s: exit %d, stderr %q, want %q, asked %q", since, code, stderr, want, stub.requests)
		}
	}
}

// TestMergedSweepsFromWhereTheListStopped lists more than a thousand closed
// pull requests, past GitHub's ten pages, so the sweep starts a second after
// the oldest one it read, and merged says so.
func TestMergedSweepsFromWhereTheListStopped(t *testing.T) {
	atSweepNow(t)
	host := mergeHost(t)
	for number := 1; number <= 1001; number++ {
		host.Pulls = append(host.Pulls, scmtest.Pull{Number: 5000 + number, State: "closed", UpdatedAt: sweepNow.Add(-time.Duration(number) * time.Minute), MergedAt: sweepNow.Add(-time.Duration(number) * time.Minute)})
	}
	stub := newV09MergeStub(t)
	code, _, stderr := stub.merged(t, stub.pushEnv(t, host, tipCommit))
	from := sweepNow.Add(-1000 * time.Minute).Add(time.Second).Format(mergedInstant)
	if got := stub.closures.sweeps[sweepID]; code != 0 || got.From != from {
		t.Errorf("exit %d, sweep %+v, want from %s:\n%s", code, got, from, stderr)
	}
	line := "costroid: warning: the list of closed pull requests stopped at 1000, so the sweep covers from " + from + "\n"
	if !strings.Contains(stderr, line) {
		t.Errorf("stderr lacks %q:\n%s", line, stderr)
	}
	troubleshootingLists(t, "costroid: warning: the list of <state> pull requests stopped at <count>, so the sweep covers from <instant>")
}

// TestMergedDryRunPrintsTheClosures prints each closure merged would send, a
// valid ClosureDocument, and reaches no platform.
func TestMergedDryRunPrintsTheClosures(t *testing.T) {
	atSweepNow(t)
	stub := newV09MergeStub(t)
	schema := contractSchema(t, contractV09, "ClosureDocument")
	code, stdout, stderr := stub.merged(t, stub.pushEnv(t, sweepHost(t), tipCommit), "--dry-run")
	if code != 0 || len(stub.requests) != 0 || !strings.HasSuffix(stderr, "costroid: --dry-run printed 1 closures and sent none\n") {
		t.Fatalf("exit %d, asked %q, stderr %q", code, stub.requests, stderr)
	}
	lines := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	var printed struct {
		Schema    string          `json:"schema"`
		ClosureID string          `json:"closure_id"`
		Document  json.RawMessage `json:"document"`
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &printed); err != nil || printed.Schema != mergedClosureSchema || printed.ClosureID != "903114-1483" {
		t.Fatalf("--dry-run printed %q: %v", lines[len(lines)-1], err)
	}
	instance, _ := jsonschema.UnmarshalJSON(bytes.NewReader(printed.Document))
	if err := schema.Validate(instance); err != nil {
		t.Errorf("the printed closure breaks ClosureDocument: %v", err)
	}
	troubleshootingLists(t, "costroid: --dry-run printed <count> closures and sent none")
}

// TestClosureDocumentSchemaRefusesTheContractsRejectedDocuments holds the
// compiled schema to documents the contract rejects, so a schema that read
// nothing cannot pass the closures merged sends.
func TestClosureDocumentSchemaRefusesTheContractsRejectedDocuments(t *testing.T) {
	schema := contractSchema(t, contractV09, "ClosureDocument")
	for _, body := range []string{
		`{"repo":"github.com/example/widgets","pull_request":1483,"closed_at":"2026-12-06T14:20:11Z","merged":false}`,
		`{"repo":"github.com/example/widgets","pull_request":1483}`,
		`{"repo":"github.com/Example/widgets","pull_request":1483,"closed_at":"2026-12-06T14:20:11Z"}`,
		`{"repo":"github.com/example/widgets","pull_request":1483,"closed_at":"2026-12-06T17:20:11+03:00"}`,
	} {
		instance, _ := jsonschema.UnmarshalJSON(strings.NewReader(body))
		if schema.Validate(instance) == nil {
			t.Errorf("the schema takes a document the contract rejects: %s", body)
		}
	}
}

// TestMergedClosureRefusalsAreTheContracts holds each meaning merged prints
// for a closure's refusal to a code integration/v0.9 lists.
func TestMergedClosureRefusalsAreTheContracts(t *testing.T) {
	var document struct {
		Components struct {
			Schemas map[string]struct {
				Enum []string `json:"enum"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(readFile(t, contractCopy(contractV22))), &document); err != nil {
		t.Fatal(err)
	}
	listed := append(slices.Clone(document.Components.Schemas["ClosureRefusalCode"].Enum), document.Components.Schemas["SweepRefusalCode"].Enum...)
	listed = append(listed, document.Components.Schemas["RevertRefusalCode"].Enum...)
	listed = append(listed, "AUTH_TOKEN_INVALID")
	for code := range closureRefusals {
		if !slices.Contains(listed, code) {
			t.Errorf("merged names %s, which integration/v0.22 does not list", code)
		}
	}
	for _, code := range []string{closureMerged, closureNotFound, closureConflict, closureHeld, revertNotFound} {
		if !slices.Contains(listed, code) {
			t.Errorf("%s is not integration/v0.22's", code)
		}
	}
}

// TestTooManyRequestsWarnAndSendNoSweep answers a closure, and then the
// sweep, with the 429 of a day that is spent and with a proxy's, and the list
// of closures with a proxy's. merged says when to run the job again and exits
// 0. A sweep says that every closure of its span was sent, so none is sent
// where one was not taken or the list was not read.
func TestTooManyRequestsWarnAndSendNoSweep(t *testing.T) {
	atSweepNow(t)
	const spent = "The tenant stored as many of these today as it may: run this job again after midnight UTC"
	const slower = "Nothing in it is wrong: run this job again later"
	for _, test := range []struct{ call, code, what, cure string }{
		{"PUT /closures/903114-1483", "QUOTA_CLOSURES_PER_DAY", "closure 903114-1483", spent},
		{"PUT /closures/903114-1483", "SLOW_DOWN", "closure 903114-1483", slower},
		{"GET /closures", "SLOW_DOWN", "the list of closures", slower},
		{"PUT /sweeps/" + sweepID, "QUOTA_SWEEPS_PER_DAY", "sweep " + sweepID, spent},
		{"PUT /sweeps/" + sweepID, "SLOW_DOWN", "sweep " + sweepID, slower},
	} {
		stub := newV09MergeStub(t)
		stub.closures.answers = map[string][]turn{test.call: {{http.StatusTooManyRequests, `{"error":{"code":"` + test.code + `","message":"::error::forged"}}`}}}
		code, _, stderr := stub.merged(t, stub.pushEnv(t, sweepHost(t), tipCommit))
		want := "costroid: warning: Costroid Platform refused " + test.what + ": 429 " + test.code + ". " + test.cure + "\n"
		if code != 0 || !strings.Contains(stderr, want) || strings.Contains(stderr, "forged") || len(stub.closures.sweeps) != 0 {
			t.Errorf("%s: exit %d, %d sweeps, stderr %q, want %q", test.call, code, len(stub.closures.sweeps), stderr, want)
		}
	}
}

// TestMergedSweepsToTheInstantGitHubAnswered ends the sweep at the Date of
// GitHub's first answer to the closed list when the runner's clock runs ahead
// of it, and at the runner's now when GitHub's clock runs ahead.
func TestMergedSweepsToTheInstantGitHubAnswered(t *testing.T) {
	atSweepNow(t)
	for _, test := range []struct {
		date time.Time
		to   string
	}{
		{sweepNow.Add(-3 * time.Second), "2026-12-06T03:17:01Z"},
		{sweepNow.Add(5 * time.Second), sweepTo},
	} {
		host := sweepHost(t)
		host.PullsDate = test.date
		stub := newV09MergeStub(t)
		code, _, stderr := stub.merged(t, stub.pushEnv(t, host, tipCommit))
		if got := stub.closures.sweeps[sweepID]; code != 0 || got.From != sweepFrom || got.To != test.to {
			t.Errorf("GitHub at %s: exit %d, sweep %+v, want to %s:\n%s", test.date.Format(mergedInstant), code, got, test.to, stderr)
		}
	}
}

// scheduleEnv is a run of the merged recipe on its schedule: no push, and a
// run token whose sha claim is the head of main, which is no merge commit of
// the span.
func (s *mergeStub) scheduleEnv(t *testing.T, host *scmtest.Stub) map[string]string {
	t.Helper()
	env := s.pushEnv(t, host)
	env["GITHUB_EVENT_NAME"] = "schedule"
	delete(env, "GITHUB_SHA")
	s.tokenSHA = branchWork
	return env
}

// TestMergedSweepSendsTheMergeAPushJobMissed holds the sweep to the merge
// fact of every merged pull request of its span: 1488 merged two days into
// the span, and no push job sent its fact. The sweep sends the fact the push
// would have sent, before the sweep, so the platform never reads 1488 as
// pending once the sweep covers its merge. The run token names another
// commit, so the fact reads unverified.
func TestMergedSweepSendsTheMergeAPushJobMissed(t *testing.T) {
	atSweepNow(t)
	stub := newV09MergeStub(t)
	code, _, stderr := stub.merged(t, stub.scheduleEnv(t, sweepHost(t)))
	requests := stub.sentRequests()
	fact := slices.Index(requests, "PUT /api/integration/v0.9/merges/903114-1488")
	sweep := slices.Index(requests, "PUT /api/integration/v0.9/sweeps/"+sweepID)
	if code != 0 || fact < 0 || sweep < fact {
		t.Fatalf("exit %d, asked %q: want the merge fact of 1488 before the sweep:\n%s", code, requests, stderr)
	}
	var sent mergeDocument
	if err := json.Unmarshal(stub.bodies[0], &sent); err != nil || !sameFact(sent, mergeDocument{"github.com/" + testRepository, 1488, mergedAt1488, merge1488, nil}) {
		t.Errorf("the fact is %s", stub.bodies[0])
	}
	if stub.grades["903114-1488"] != unverified || stub.puts[0].Header.Get("Costroid-Run-Token") != testRunToken {
		t.Errorf("the fact is held as %q", stub.grades["903114-1488"])
	}
	line := "costroid: merge 903114-1488, pull request 1488 of github.com/example/widgets: no push job sent it, so the sweep did; stored as unverified\n"
	if !strings.Contains(stderr, line) {
		t.Errorf("stderr lacks %q:\n%s", line, stderr)
	}
	troubleshootingLists(t, "costroid: merge <id>, pull request <number> of <repo>: no push job sent it, so the sweep did; stored as <grade>")

	// The next day's run sends the fact again, which the platform holds, and
	// says so once.
	code, _, stderr = stub.merged(t, stub.scheduleEnv(t, sweepHost(t)))
	held := "costroid: the platform already held the merge fact of 1 of the span's merged pull requests\n"
	if code != 0 || !strings.Contains(stderr, held) || strings.Contains(stderr, "so the sweep did") {
		t.Errorf("a second run: exit %d, stderr lacks %q:\n%s", code, held, stderr)
	}
	troubleshootingLists(t, "costroid: the platform already held the merge fact of <count> of the span's merged pull requests")
}

// TestMergedPushFactOutranksTheSweepsFact holds the grades between the two
// senders of one merge fact. The sweep of a schedule sends 1482's fact first,
// unverified, since its run token names the head of main. The push whose tip
// is 1482's commit sends the same fact token_verified, which replaces it, and
// that push's own sweep does not send 1482 twice. A later schedule's sweep
// sends it again unverified: the platform answers 200 and keeps
// token_verified.
func TestMergedPushFactOutranksTheSweepsFact(t *testing.T) {
	atSweepNow(t)
	host := func() *scmtest.Stub {
		host := sweepHost(t)
		for index := range host.Pulls {
			if host.Pulls[index].Number == 1482 {
				host.Pulls[index].UpdatedAt = sweepNow.Add(-time.Hour)
				host.Pulls[index].MergedAt = sweepNow.Add(-time.Hour)
			}
		}
		return host
	}
	stub := newV09MergeStub(t)
	if code, _, stderr := stub.merged(t, stub.scheduleEnv(t, host())); code != 0 || stub.grades["903114-1482"] != unverified {
		t.Fatalf("the schedule: exit %d, 1482 held as %q:\n%s", code, stub.grades["903114-1482"], stderr)
	}
	stub.tokenSHA = tipCommit
	puts := len(stub.puts)
	code, _, stderr := stub.merged(t, stub.pushEnv(t, host(), tipCommit))
	if code != 0 || stub.grades["903114-1482"] != tokenVerified {
		t.Fatalf("the push: exit %d, 1482 held as %q:\n%s", code, stub.grades["903114-1482"], stderr)
	}
	ids := []string{}
	for _, put := range stub.puts[puts:] {
		ids = append(ids, strings.TrimPrefix(put.URL.Path, "/api/integration/v0.9/merges/"))
	}
	if want := []string{"903114-1482", "903114-1488"}; !slices.Equal(ids, want) {
		t.Errorf("the push sent %q, want %q: its sweep sends 1482 no second time", ids, want)
	}
	if !strings.Contains(stderr, "costroid: merge 903114-1482, pull request 1482 of github.com/example/widgets: stored as token_verified, from a push to the protected branch main\n") {
		t.Errorf("the push's fact did not replace the sweep's:\n%s", stderr)
	}
	code, _, stderr = stub.merged(t, stub.scheduleEnv(t, host()))
	if code != 0 || stub.grades["903114-1482"] != tokenVerified || strings.Contains(stderr, "1482 of github.com/example/widgets: no push job") {
		t.Errorf("a later schedule: exit %d, 1482 held as %q:\n%s", code, stub.grades["903114-1482"], stderr)
	}
}

// TestMergedSendsNoSweepPastARefusedSweptMerge holds a pass whose swept
// merge fact is refused to exit 1 and no sweep, as a refused closure does,
// and a conflict, which means a fact is held, to exit 1 with the sweep.
func TestMergedSendsNoSweepPastARefusedSweptMerge(t *testing.T) {
	atSweepNow(t)
	stub := newV09MergeStub(t)
	stub.answers["903114-1488"] = []turn{{http.StatusForbidden, `{"error":{"code":"AUTH_TOKEN_SCOPE","message":"x"}}`}}
	code, _, stderr := stub.merged(t, stub.scheduleEnv(t, sweepHost(t)))
	if code != exitRejected || len(stub.closures.sweeps) != 0 || !strings.HasSuffix(stderr, "costroid: no sweep was sent, because a merge fact, a closure or a withdrawal was not stored: the job sends it when it runs again\n") {
		t.Errorf("a refused fact: exit %d, sweeps %v:\n%s", code, stub.closures.sweeps, stderr)
	}

	stub = newV09MergeStub(t)
	stub.answers["903114-1488"] = []turn{{http.StatusConflict, `{"error":{"code":"MERGE_FACT_CONFLICT","message":"x"}}`}}
	code, _, stderr = stub.merged(t, stub.scheduleEnv(t, sweepHost(t)))
	line := "costroid: Costroid Platform refused merge 903114-1488: 409 MERGE_FACT_CONFLICT. Pull request 1488 of github.com/example/widgets already holds a different fact, so the sweep counts it as sent and does not send it again\n"
	if code != exitRejected || len(stub.closures.sweeps) != 1 || !strings.Contains(stderr, line) {
		t.Errorf("a conflict: exit %d, sweeps %v, stderr lacks %q:\n%s", code, stub.closures.sweeps, line, stderr)
	}
	troubleshootingLists(t, "costroid: Costroid Platform refused merge <id>: 409 MERGE_FACT_CONFLICT. Pull request <number> of <repo> already holds a different fact, so the sweep counts it as sent and does not send it again")
}

// TestMergedSendsNoSweepWhileTheListKeepsMoving reopens a closed pull
// request after the first page of each read of a closed list of 150. No two
// reads agree, so the closures go and the sweep does not.
func TestMergedSendsNoSweepWhileTheListKeepsMoving(t *testing.T) {
	atSweepNow(t)
	host := sweepHost(t)
	for number := 1; number <= 150; number++ {
		host.Pulls = append(host.Pulls, scmtest.Pull{Number: 2000 + number, State: "closed", UpdatedAt: sweepNow.Add(-time.Duration(number) * time.Minute), ClosedAt: sweepNow.Add(-time.Duration(number) * time.Minute)})
	}
	host.PullsAnswered = func(host *scmtest.Stub, answered int) {
		if answered <= 6 && answered%2 == 1 {
			for index := range host.Pulls {
				if host.Pulls[index].Number == 2000+answered {
					host.Pulls[index].State, host.Pulls[index].UpdatedAt = "open", sweepNow.Add(-time.Second)
				}
			}
		}
	}
	stub := newV09MergeStub(t)
	code, _, stderr := stub.merged(t, stub.scheduleEnv(t, host))
	line := "costroid: no sweep was sent, because pull requests kept changing state while the list of closed pull requests was read, three times over: the job sends it when it runs again\n"
	if code != 0 || len(stub.closures.sweeps) != 0 || !strings.HasSuffix(stderr, line) || !slices.Contains(stub.closures.calls, "PUT /closures/903114-1483") {
		t.Errorf("exit %d, sweeps %v, asked %q:\n%s", code, stub.closures.sweeps, stub.closures.calls, stderr)
	}
	troubleshootingLists(t, "costroid: no sweep was sent, because pull requests kept changing state while the list of <state> pull requests was read, three times over: the job sends it when it runs again")
}
