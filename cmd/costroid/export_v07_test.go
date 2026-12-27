package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/focus"
)

// pullRequestRun is a pull_request run of the example rows, whose token names
// pull request 1423 in its ref.
func pullRequestRun(stub *platformStub) map[string]string {
	env := stub.githubEnv()
	env["GITHUB_EVENT_NAME"], env["GITHUB_REF"] = "pull_request", "refs/pull/1423/merge"
	return env
}

// otherPullRequest writes the example rows with rows 1 and 2 naming pull
// request 1424, beside the token's 1423.
func otherPullRequest(t *testing.T) string {
	t.Helper()
	return writeRows(t, func(row int, tags map[string]string) {
		if row == 1 || row == 2 {
			tags["costroid/pr"] = "1424"
		}
	})
}

// exportBy runs export against the stub and returns its exit and stderr
// whole, the version line included.
func exportBy(t *testing.T, stub *platformStub, env map[string]string, extra ...string) (int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := append([]string{"--platform-url", stub.server.URL, "--installation-id", testInstallation}, extra...)
	code := export(context.Background(), args, stub.server.Client(), func(name string) string { return env[name] }, testPace, stdio{stdout: &stdout, stderr: &stderr})
	if stdout.String() != "" {
		t.Errorf("export printed on stdout: %q", stdout.String())
	}
	return code, stderr.String()
}

// identitiesOf are the run identity and grade each row of the example rows
// goes with, from a run of the example, where the rows named by other are
// another pull request's, and the two windowed rows go as unverified.
func identitiesOf(other ...int) [][2]string {
	var want [][2]string
	for row := range 11 {
		switch {
		case row == 8 || row == 10 || slices.Contains(other, row):
			want = append(want, [2]string{"unverified", "unattributed"})
		default:
			want = append(want, [2]string{"token_verified", "exact"})
		}
	}
	return want
}

// TestExportSendsByVersion07WhenThePlatformStatesIt sends a pull_request
// run's rows to a platform that states integration/v0.7 beside every earlier
// version. Export reads GET /identity once, under v0.7, names v0.7, and sends
// the batch and asks its verdict under v0.7's path. The token names pull
// request 1423, so the two rows that name 1424 go as unverified, and a batch
// never holds a token_verified row of another pull request than the token's.
func TestExportSendsByVersion07WhenThePlatformStatesIt(t *testing.T) {
	stub := newPlatformStub(t, http.StatusAccepted, `{"batch_id":"903114-16873409921-1","status":"accepted"}`)
	stub.states = speaksBefore10()
	code, stderr := exportBy(t, stub, pullRequestRun(stub), "--rows", otherPullRequest(t))
	if code != 0 || len(stub.exports) != 1 || !strings.HasPrefix(stderr, versionLine(contractV07)) {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	batch := contractV07.path() + "/exports/903114-16873409921-1"
	if path := stub.exports[0].URL.Path; path != batch || len(stub.identity) != 1 || len(stub.verdict) != 1 || stub.verdict[0] != batch {
		t.Errorf("the batch went to %s after %d identity answers, and its verdict was asked at %q; want %s", path, len(stub.identity), stub.verdict, batch)
	}
	if got := sentIdentities(t, stub.bodies[0]); !slices.Equal(got, identitiesOf(1, 2)) {
		t.Errorf("sent %v, want %v", got, identitiesOf(1, 2))
	}
	if line := "costroid: 7 of 11 rows name run 16873409921 of github.com/example/widgets and pull request 1423, so they went as token_verified and the rest as unverified\n"; !strings.Contains(stderr, line) {
		t.Errorf("stderr lacks %q:\n%s", line, stderr)
	}
	if len(stub.audience) != 1 || stub.audience[0] != rowsAudience+testTenant+"/rows" {
		t.Errorf("the run token's audience: %q", stub.audience)
	}

	t.Run("the contract's ingest vectors", func(t *testing.T) {
		for name, want := range map[string][]string{
			"IngestCase.rows-of-the-tokens-pull-request.json":                     {tokenVerified, tokenVerified},
			"IngestCase.a-stated-pull-request-under-pull-request-target.json":     {tokenVerified},
			"rejected/IngestCase.ROW_IDENTITY_MISMATCH.another-pull-request.json": {tokenVerified, unverified, unverified},
		} {
			stub := newPlatformStub(t, http.StatusAccepted, `{"status":"accepted"}`)
			run, rows := ingestCase(t, name)
			code, stderr := exportBy(t, stub, run.env(stub), "--rows", rows)
			if code != 0 || len(stub.exports) != 1 {
				t.Fatalf("%s: exit %d: %s", name, code, stderr)
			}
			sent := sentTags(t, stub.bodies[0])
			var got []string
			for _, tags := range sent {
				got = append(got, tags["costroid/run_identity"])
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s: the rows went as %v, want %v", name, got, want)
			}
			if code := run.ingestRefusal(sent); code != "" {
				t.Errorf("%s: the batch export sent fails %s at a platform of integration/v0.7", name, code)
			}
		}
	})
}

// TestATokenNamesAPullRequestOnlyOnAPullRequestRun sends the example rows by
// integration/v0.7 from a job whose ref is a pull request's merge ref under
// another event than pull_request, and with none. The token names no pull
// request there, so the rows of pull request 1424 are neither downgraded nor
// bound by the ref alone: they go as token_verified, each its own statement.
func TestATokenNamesAPullRequestOnlyOnAPullRequestRun(t *testing.T) {
	for _, event := range []string{"workflow_run", "push", ""} {
		t.Run("event "+event, func(t *testing.T) {
			stub := newPlatformStub(t, http.StatusAccepted, `{"batch_id":"903114-16873409921-1","status":"accepted"}`)
			stub.states = speaksBefore10()
			env := pullRequestRun(stub)
			env["GITHUB_EVENT_NAME"], env["GITHUB_EVENT_PATH"] = event, filepath.Join(t.TempDir(), "event.json")
			// The run that workflow_run follows is the repository's own.
			if err := os.WriteFile(env["GITHUB_EVENT_PATH"], []byte(`{"workflow_run":{"head_repository":{"full_name":"`+testRepository+`"}}}`), 0o644); err != nil {
				t.Fatal(err)
			}
			code, stderr := exportBy(t, stub, env, "--rows", otherPullRequest(t))
			if code != 0 || len(stub.exports) != 1 || !strings.HasPrefix(stderr, versionLine(contractV07)) {
				t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
			}
			if got := sentIdentities(t, stub.bodies[0]); !slices.Equal(got, identitiesOf()) {
				t.Errorf("sent %v, want %v", got, identitiesOf())
			}
			if strings.Contains(stderr, "and pull request") {
				t.Errorf("export names a pull request from the ref alone: %s", stderr)
			}
		})
	}
}

// TestExportFallsBackFromVersion07 sends the same pull_request run's rows to
// a platform that does not mount integration/v0.7, whose path answers 404
// NOT_FOUND as the contract says. Export asks v0.7, then sends by the newest
// version the platform states, as before it knew v0.7: by v0.6 or by v0.4,
// whose rows are held to their run and repository alone, so the rows of
// pull request 1424 still go as token_verified there.
func TestExportFallsBackFromVersion07(t *testing.T) {
	v06 := speaksBefore06()
	v06[contractV06.path()] = contractV06
	for name, check := range map[string]struct {
		states map[string]contract
		want   contract
	}{
		"a platform of integration/v0.6": {v06, contractV06},
		"a platform of integration/v0.4": {speaksBefore06(), contractV04},
	} {
		t.Run(name, func(t *testing.T) {
			stub := newPlatformStub(t, http.StatusAccepted, `{"batch_id":"903114-16873409921-1","status":"accepted"}`)
			stub.states = check.states
			code, stderr := exportBy(t, stub, pullRequestRun(stub), "--rows", otherPullRequest(t))
			if code != 0 || len(stub.exports) != 1 || !strings.HasPrefix(stderr, versionLine(check.want)) {
				t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
			}
			if path := stub.exports[0].URL.Path; path != check.want.path()+"/exports/903114-16873409921-1" {
				t.Errorf("the batch went to %s", path)
			}
			if got := sentIdentities(t, stub.bodies[0]); !slices.Equal(got, identitiesOf()) {
				t.Errorf("sent %v, want %v", got, identitiesOf())
			}
			if line := "costroid: 9 of 11 rows name run 16873409921 of github.com/example/widgets, so they went as token_verified and the rest as unverified\n"; !strings.Contains(stderr, line) {
				t.Errorf("stderr lacks %q:\n%s", line, stderr)
			}
		})
	}
}

// attemptPlatform is a platform of one version, integration/v0.7 unless a test
// sets another, that keeps each batch's
// bytes and the attempt whose run token sent them, and answers a batch as the
// contract's table of a batch id does. The same bytes again answer 200 and
// change nothing, whichever attempt's token carries them. Other bytes replace
// the batch's rows, unless the batch holds token_verified rows and the token
// names another attempt: that is EXPORT_BATCH_RUN_BOUND, and nothing is
// stored. The token GitHub issues names the attempt of the job that sends.
type attemptPlatform struct {
	server  *httptest.Server
	env     map[string]string
	version contract

	mu      sync.Mutex
	attempt string
	batches map[string]heldBatch
	sent    []string
	// answered is the status each PUT was answered with, in order.
	answered []int
}

// heldBatch is a batch's active bytes, the attempt that sent them, and its
// rows.
type heldBatch struct {
	body     []byte
	attempt  string
	rows     int
	verified bool
}

// newAttemptPlatform serves run 16873409921 of example/widgets, repository
// 903114, as the contract's restatement vectors name it.
func newAttemptPlatform(t *testing.T) *attemptPlatform {
	t.Helper()
	p := &attemptPlatform{version: contractV07, batches: map[string]heldBatch{}}
	p.server = httptest.NewTLSServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.server.Close)
	p.env = map[string]string{
		"GITHUB_ACTIONS": "true", "GITHUB_REPOSITORY": testRepository, "GITHUB_REPOSITORY_ID": "903114",
		"GITHUB_RUN_ID": testRun, "ACTIONS_ID_TOKEN_REQUEST_URL": p.server.URL + "/oidc?api-version=2.0",
		"ACTIONS_ID_TOKEN_REQUEST_TOKEN": testRequestToken, platformTokenVariable: testIntegrationToken,
	}
	return p
}

func (p *attemptPlatform) serve(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	batch, put := strings.CutPrefix(r.URL.Path, p.version.path()+"/exports/")
	switch {
	case r.URL.Path == "/oidc":
		w.Write([]byte(`{"value":"run-token-of-attempt-` + p.attempt + `"}`))
	case r.URL.Path == p.version.path()+"/identity":
		stated, _ := json.Marshal(p.version)
		w.Write([]byte(`{"contract":` + string(stated) + `,"tenant":{"id":"` + testTenant + `"}}`))
	case put && r.Method == http.MethodPut:
		p.sent = append(p.sent, batch)
		status, answer := p.put(batch, r)
		p.answered = append(p.answered, status)
		w.WriteHeader(status)
		w.Write([]byte(answer))
	case put:
		w.Write([]byte(ingested(p.batches[batch].rows, 0).body))
	default:
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(contractExamples["Error.not-mounted.json"].body))
	}
}

// put answers PUT /exports/{batch_id} by the contract's table.
func (p *attemptPlatform) put(batch string, r *http.Request) (int, string) {
	attempt := strings.TrimPrefix(r.Header.Get("Costroid-Run-Token"), "run-token-of-attempt-")
	body, err := io.ReadAll(r.Body)
	records, csvErr := csv.NewReader(bytes.NewReader(body)).ReadAll()
	if err != nil || csvErr != nil || len(records) < 2 {
		return http.StatusBadRequest, `{"error":{"code":"TOOL_INPUT_INVALID","message":"Not a CSV of rows."}}`
	}
	held, found := p.batches[batch]
	switch {
	case found && bytes.Equal(held.body, body):
		return http.StatusOK, ingested(held.rows, 0).body
	case found && held.verified && held.attempt != attempt:
		return http.StatusConflict, `{"error":{"code":"EXPORT_BATCH_RUN_BOUND","message":"This batch belongs to attempt ` + held.attempt + ` of its run."}}`
	}
	p.batches[batch] = heldBatch{body: body, attempt: attempt, rows: len(records) - 1, verified: bytes.Contains(body, []byte(tokenVerified))}
	return http.StatusAccepted, `{"status":"accepted"}`
}

// stored counts the rows of every batch the platform holds: what its totals
// count.
func (p *attemptPlatform) stored() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	rows := 0
	for _, batch := range p.batches {
		rows += batch.rows
	}
	return rows
}

// send runs export from a job of attempt, whose run token names that attempt,
// and returns its exit and everything it printed.
func (p *attemptPlatform) send(t *testing.T, attempt string, args ...string) (int, string) {
	t.Helper()
	p.mu.Lock()
	p.attempt, p.env["GITHUB_RUN_ATTEMPT"] = attempt, attempt
	p.mu.Unlock()
	var stdout, stderr bytes.Buffer
	args = append([]string{"--platform-url", p.server.URL, "--installation-id", testInstallation}, args...)
	code := export(context.Background(), args, p.server.Client(), func(name string) string { return p.env[name] }, testPace, stdio{stdout: &stdout, stderr: &stderr})
	return code, stdout.String() + stderr.String()
}

// rowsOfAttempt writes rows as the run of attempt wrote them: the rows file in
// a directory of its own, and beside it the two fields export reads of the
// result object costroid run writes there, the run and its attempt and the
// digest of the rows file. TestTheRunsResultObjectStatesTheAttemptExportReads
// holds the writer to them.
func rowsOfAttempt(t *testing.T, rows []byte, attempt int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "costroid-rows.jsonl")
	if err := os.WriteFile(path, rows, 0o644); err != nil {
		t.Fatal(err)
	}
	object := fmt.Sprintf(`{"ci_run":{"id":%s,"attempt":%d},"rows_file_sha256":"%x"}`+"\n", testRun, attempt, sha256.Sum256(rows))
	if err := os.WriteFile(runResultPath(path), []byte(object), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestTheRunsResultObjectStatesTheAttemptExportReads writes a run's rows and
// its result object as costroid run does, in attempt 3 of the example's run,
// and reads back the attempt export names a batch for. An object as releases
// before rows_file_sha256 wrote it names its attempt too.
func TestTheRunsResultObjectStatesTheAttemptExportReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "costroid-rows.jsonl")
	rows := []byte(readFile(t, filepath.Join("..", "..", "internal", "comment", "testdata", "rows.jsonl")))
	if err := os.WriteFile(path, rows, 0o644); err != nil {
		t.Fatal(err)
	}
	run, err := strconv.ParseInt(testRun, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if recordRunResult(io.Discard, &stderr, runRecord{out: path, ciRun: &comment.BlockCIRun{ID: run, Attempt: 3}}) == "" || stderr.Len() > 0 {
		t.Fatalf("the result object was not written: %s", stderr.String())
	}
	if attempt, err := recordedAttempt(rowsFile{path: path}, rows, testRun); attempt != "3" || err != nil {
		t.Errorf("export reads attempt %q, %v, from %s", attempt, err, readFile(t, runResultPath(path)))
	}

	earlier := `{"schema":"costroid.result/0.5","ci_run":{"id":` + testRun + `,"attempt":2}}` + "\n"
	if err := os.WriteFile(runResultPath(path), []byte(earlier), 0o644); err != nil {
		t.Fatal(err)
	}
	if attempt, err := recordedAttempt(rowsFile{path: path}, rows, testRun); attempt != "2" || err != nil {
		t.Errorf("export reads attempt %q, %v, from an object that states no rows_file_sha256", attempt, err)
	}
}

// otherRows are the example rows of another session, as a later attempt that
// ran the agent again wrote them.
func otherRows(t *testing.T) []byte {
	t.Helper()
	return []byte(readFile(t, writeRows(t, func(_ int, tags map[string]string) {
		tags[focus.TagSessionID] = "5a2d0b81-3c2f-4d66-8b2e-8cf1b4d2e3f0"
	})))
}

// vectorRun is the run token of one of the contract's ingest vectors.
type vectorRun struct {
	Repository   string `json:"repository"`
	RepositoryID string `json:"repository_id"`
	RunID        string `json:"run_id"`
	RunAttempt   string `json:"run_attempt"`
	Ref          string `json:"ref"`
	EventName    string `json:"event_name"`
}

// env is the GitHub Actions job whose token the vector's run token is.
func (r vectorRun) env(stub *platformStub) map[string]string {
	env := stub.githubEnv()
	for name, value := range map[string]string{
		"GITHUB_REPOSITORY": r.Repository, "GITHUB_REPOSITORY_ID": r.RepositoryID, "GITHUB_RUN_ID": r.RunID,
		"GITHUB_RUN_ATTEMPT": r.RunAttempt, "GITHUB_REF": r.Ref, "GITHUB_EVENT_NAME": r.EventName,
	} {
		env[name] = value
	}
	return env
}

// ingestRefusal is the code a platform of integration/v0.7 fails a batch on
// for its rows' identities, as its row checks read them under this run
// token, or empty.
func (r vectorRun) ingestRefusal(rows []map[string]string) string {
	match := pullRef.FindStringSubmatch(r.Ref)
	for _, tags := range rows {
		switch {
		case tags["costroid/run_identity"] != tokenVerified:
		case tags["costroid/workflow_run_id"] != r.RunID, tags["costroid/repo"] != "github.com/"+strings.ToLower(r.Repository),
			r.EventName == "pull_request" && match != nil && tags["costroid/pr"] != match[1]:
			return "ROW_IDENTITY_MISMATCH"
		}
	}
	return ""
}

// ingestCase reads one of the contract's ingest vectors as a run token and a
// rows file: the first example row, once for each of the vector's rows, with
// that row's Tags.
func ingestCase(t *testing.T, name string) (vectorRun, string) {
	t.Helper()
	var vector struct {
		Run  vectorRun           `json:"run"`
		Rows []map[string]string `json:"rows"`
	}
	if err := json.Unmarshal(example(t, name), &vector); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exampleRows)
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := bytes.Cut(data, []byte("\n"))
	var out bytes.Buffer
	for _, tags := range vector.Rows {
		var row map[string]any
		if err := json.Unmarshal(first, &row); err != nil {
			t.Fatal(err)
		}
		row["Tags"] = tags
		line, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(append(line, '\n'))
	}
	path := filepath.Join(t.TempDir(), "rows.jsonl")
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return vector.Run, path
}

// sentTags reads the Tags cell of each row in a batch's CSV.
func sentTags(t *testing.T, body []byte) []map[string]string {
	t.Helper()
	records, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
	if err != nil || len(records) < 2 {
		t.Fatalf("the body is not a CSV of rows: %v", err)
	}
	column := slices.Index(records[0], "Tags")
	var rows []map[string]string
	for _, record := range records[1:] {
		var tags map[string]string
		if err := json.Unmarshal([]byte(record[column]), &tags); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, tags)
	}
	return rows
}
