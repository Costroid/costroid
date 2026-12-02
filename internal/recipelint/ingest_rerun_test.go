package recipelint

import (
	"bytes"
	"encoding/csv"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	osexec "os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

const (
	rerunRepository   = "example/widgets"
	rerunRepositoryID = "903114"
	rerunRun          = "16873409921"
)

// rerunPlatform stands for Costroid Platform under integration/v0.7, and
// answers a batch as the contract's table of a batch id does. The same bytes
// again answer 200 and change nothing, whichever attempt's run token carries
// them. Other bytes replace the batch's rows, unless the batch holds
// token_verified rows and the token names another attempt: that is 409
// EXPORT_BATCH_RUN_BOUND, and nothing is stored. It also issues the job's
// OIDC token, which names the attempt of the job that asks for it.
type rerunPlatform struct {
	server *httptest.Server

	mu       sync.Mutex
	attempt  string
	batches  map[string]rerunBatch
	sent     []string
	answered []int
}

// rerunBatch is a batch's active bytes, the attempt whose token sent them, and
// the rows they hold.
type rerunBatch struct {
	body     []byte
	attempt  string
	rows     int
	verified bool
}

func newRerunPlatform(t *testing.T) *rerunPlatform {
	t.Helper()
	p := &rerunPlatform{batches: map[string]rerunBatch{}}
	p.server = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.server.Close)
	return p
}

func (p *rerunPlatform) serve(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	batch, export := strings.CutPrefix(r.URL.Path, "/api/integration/v0.7/exports/")
	switch {
	case r.URL.Path == "/oidc":
		w.Write([]byte(`{"value":"run-token-of-attempt-` + p.attempt + `"}`))
	case r.URL.Path == "/api/integration/v0.7/identity":
		w.Write([]byte(`{"contract":{"version":"0.7","tag_set":"tags/v0.5","focus_row":"focus-row/v0.6"},"tenant":{"id":"org_01JEXAMPLE0001"}}`))
	case export && r.Method == http.MethodPut:
		status, answer := p.put(batch, r)
		p.sent, p.answered = append(p.sent, batch), append(p.answered, status)
		w.WriteHeader(status)
		w.Write([]byte(answer))
	case export:
		w.Write([]byte(`{"status":"ingested","rows":1,"dropped_tag_keys":0,"failure":null}`))
	default:
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"Not found."}}`))
	}
}

// put answers PUT /exports/{batch_id} by the contract's table: a repeat, then
// a batch bound to another attempt, then a new batch or a restatement.
func (p *rerunPlatform) put(batch string, r *http.Request) (int, string) {
	attempt := strings.TrimPrefix(r.Header.Get("Costroid-Run-Token"), "run-token-of-attempt-")
	body, err := io.ReadAll(r.Body)
	records, csvErr := csv.NewReader(bytes.NewReader(body)).ReadAll()
	held, found := p.batches[batch]
	switch {
	case err != nil || csvErr != nil || len(records) < 2:
		return http.StatusBadRequest, `{"error":{"code":"TOOL_INPUT_INVALID","message":"Not a CSV of rows."}}`
	case found && bytes.Equal(held.body, body):
		return http.StatusOK, `{"status":"ingested","rows":1,"dropped_tag_keys":0,"failure":null}`
	case found && held.verified && held.attempt != attempt:
		return http.StatusConflict, `{"error":{"code":"EXPORT_BATCH_RUN_BOUND","message":"This batch belongs to attempt ` + held.attempt + ` of its run."}}`
	}
	p.batches[batch] = rerunBatch{body: body, attempt: attempt, rows: len(records) - 1, verified: bytes.Contains(body, []byte("token_verified"))}
	return http.StatusAccepted, `{"status":"ingested","rows":1,"dropped_tag_keys":0,"failure":null}`
}

// stored counts the rows of every batch the platform holds: what its totals
// count.
func (p *rerunPlatform) stored() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	rows := 0
	for _, batch := range p.batches {
		rows += batch.rows
	}
	return rows
}

// job is the environment GitHub gives a job of attempt of the example run.
func job(attempt string, more ...string) []string {
	return append([]string{
		"GITHUB_ACTIONS=true", "GITHUB_REPOSITORY=" + rerunRepository, "GITHUB_REPOSITORY_ID=" + rerunRepositoryID,
		"GITHUB_RUN_ID=" + rerunRun, "GITHUB_RUN_ATTEMPT=" + attempt, "GITHUB_EVENT_NAME=push", "GITHUB_REF=refs/heads/main",
	}, more...)
}

// keepAndFetch writes the agent's rows as the read stage does in a job of
// attempt 1, then carries every file the action keeps into the directory the
// ingest stage fetches the artifact to, as GitHub does for each attempt of the
// ingest job. It returns the rows path the ingest step reads.
func keepAndFetch(t *testing.T, s *shell) string {
	t.Helper()
	execution, err := filepath.Abs("../adapter/claudecode/testdata/2.1.316/execution-file/claude-execution-output.json")
	if err != nil {
		t.Fatal(err)
	}
	read := runBuilt(t, filepath.Join(s.bin, "costroid"), []string{"ingest-run", "--from", "execution-file=" + execution, "--out", filepath.Join(s.root, "costroid-rows.jsonl")}, job("1")...)
	if !strings.Contains(read, "rows") {
		t.Fatalf("the read stage wrote no rows: %s", read)
	}
	fetched := filepath.Join(s.root, "costroid-rows-in")
	if err := os.Mkdir(fetched, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, kept := range keptFiles(t, s.root) {
		if data, err := os.ReadFile(kept); err == nil {
			write(t, filepath.Join(fetched, filepath.Base(kept)), string(data))
		}
	}
	return onRunner(scalarField(field(actionSteps(t)["Send the rows to the ledger"].node, "env"), "COSTROID_ROWS"), s.root)
}

// runBuilt runs a built costroid with an empty HOME and returns what it
// printed.
func runBuilt(t *testing.T, binary string, args []string, env ...string) string {
	t.Helper()
	command := osexec.Command(binary, args...)
	command.Env = append([]string{"PATH=/usr/bin:/bin", "HOME=" + t.TempDir()}, env...)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("costroid %s: %v: %s", strings.Join(args, " "), err, output)
	}
	return string(output)
}

// onTheRunner puts the built binary where the action installs it under the
// runner's temp directory, temp.
func onTheRunner(t *testing.T, s *shell, temp string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(temp, "costroid-bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(s.bin, "costroid"), filepath.Join(temp, "costroid-bin", "costroid")); err != nil {
		t.Fatal(err)
	}
}

// ingest runs the ingest stage to the platform as a job of attempt on a
// runner whose temp directory is temp, and returns what it printed.
func (p *rerunPlatform) ingest(t *testing.T, s *shell, temp, rows, attempt string) string {
	t.Helper()
	code, output := p.stage(s, temp, rows, attempt, job(attempt))
	if code != 0 || strings.Contains(output, "::warning::") {
		t.Fatalf("attempt %s: exit %d: %s", attempt, code, output)
	}
	return output
}

// stage runs the ingest stage to the platform with the built binary, as a job
// of attempt whose environment GitHub gives as env, on a runner whose temp
// directory is temp, and returns its exit and what it printed.
func (p *rerunPlatform) stage(s *shell, temp, rows, attempt string, env []string) (int, string) {
	s.t.Helper()
	p.mu.Lock()
	p.attempt = attempt
	p.mu.Unlock()
	return s.run("ingest.sh", append(slices.Clone(env),
		"RUNNER_TEMP="+temp, "HOME="+s.t.TempDir(), "COSTROID_ROWS="+rows,
		"COSTROID_PLATFORM_URL="+p.server.URL, "COSTROID_PLATFORM_INSTALLATION_ID=github-owner:7204411",
		"COSTROID_PLATFORM_TOKEN="+testPlatformToken,
		"ACTIONS_ID_TOKEN_REQUEST_URL="+p.server.URL+"/oidc", "ACTIONS_ID_TOKEN_REQUEST_TOKEN=request-token")...)
}

// TestTheIngestStageRunAgainSendsTheFirstAttemptsBatch writes a run's rows in
// attempt 1, keeps them as the action does, and runs the ingest stage with the
// built binary as attempt 1's job and again as that job run alone in attempt
// 2, which fetches attempt 1's artifact. Both send attempt 1's batch with the
// same bytes, so the platform answers the second as a repeat.
func TestTheIngestStageRunAgainSendsTheFirstAttemptsBatch(t *testing.T) {
	s := newShell(t)
	costroidOnPath(t, s)
	onTheRunner(t, s, s.root)
	rows := keepAndFetch(t, s)
	platform := newRerunPlatform(t)
	var said string
	for _, attempt := range []string{"1", "2"} {
		said = platform.ingest(t, s, s.root, rows, attempt)
	}
	batch := rerunRepositoryID + "-" + rerunRun + "-1"
	if !slices.Equal(platform.sent, []string{batch, batch}) || !slices.Equal(platform.answered, []int{http.StatusAccepted, http.StatusOK}) {
		t.Errorf("the stage sent %q, answered %v; want %s twice, answered 202 then 200", platform.sent, platform.answered, batch)
	}
	if !strings.Contains(said, "already held, so nothing changed") {
		t.Errorf("the job run again: %s", said)
	}
}

// TestTheIngestStageRunAgainPostsTheSameRowsToTheLedger runs the ingest stage
// to a ledger as attempt 1's job and as that job run alone in attempt 2. Each
// posts the fetched rows file byte for byte under its own job's token, and
// names no attempt: a ledger holds a row once per repository and run, which
// TestALedgerHoldsARowOnceWhenItsSendJobRunsAgain holds.
func TestTheIngestStageRunAgainPostsTheSameRowsToTheLedger(t *testing.T) {
	s := newShell(t)
	// The stage pipes each request's bearer to curl, which reads it as curl
	// does with --header @-. A stand-in that answered without reading could
	// end before the stage wrote, and the stage would then read a broken pipe
	// as no token.
	s.stub("curl", `[ "$1" = --version ] && { echo "curl 8.5.0"; exit 0; }
cat > /dev/null
for arg; do [ "$arg" = --get ] && { echo '{"value":"a-token"}'; exit 0; }; done
n=$(ls "`+s.root+`" | grep -c '^posted-' || true)
printf '%s\n' "$@" > "`+s.root+`/argv-$n"
while [ $# -gt 0 ]; do [ "$1" = --data-binary ] && cat "${2#@}" > "`+s.root+`/posted-$n"; shift; done
printf '200 '`)
	rows := filepath.Join(s.root, "costroid-rows.jsonl")
	write(t, rows, `{"x_CostroidRowId":"`+strings.Repeat("a", 64)+`"}`+"\n")
	for _, attempt := range []string{"1", "2"} {
		code, output := s.run("ingest.sh", "COSTROID_ROWS="+rows, "COSTROID_INGEST_URL=https://ledger.example/v1/rows",
			"COSTROID_INGEST_AUDIENCE=costroid", "ACTIONS_ID_TOKEN_REQUEST_URL=https://oidc.example/token",
			"ACTIONS_ID_TOKEN_REQUEST_TOKEN=request-token", "GITHUB_RUN_ID="+rerunRun, "GITHUB_RUN_ATTEMPT="+attempt)
		if code != 0 || strings.Contains(output, "::warning::") {
			t.Fatalf("attempt %s: exit %d: %s", attempt, code, output)
		}
	}
	want := read(t, rows)
	for n := range 2 {
		if got := read(t, filepath.Join(s.root, "posted-"+string(rune('0'+n)))); got != want {
			t.Errorf("post %d sent %q, want the rows file %q", n, got, want)
		}
	}
	if first, again := read(t, filepath.Join(s.root, "argv-0")), read(t, filepath.Join(s.root, "argv-1")); first != again {
		t.Errorf("the job run again posts otherwise:\n%s\nthe first:\n%s", again, first)
	}
}
