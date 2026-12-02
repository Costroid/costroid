package recipelint

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	osexec "os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	rerunRepository   = "example/widgets"
	rerunRepositoryID = "903114"
	rerunRun          = "16873409921"
)

// rerunPlatform stands for Costroid Platform under integration/v0.7: it keeps
// each batch's bytes and answers the same bytes again 200, as the contract's
// table of a batch id says, and any other PUT 202. It also issues the job's
// OIDC token.
type rerunPlatform struct {
	server *httptest.Server

	mu       sync.Mutex
	batches  map[string][]byte
	sent     []string
	answered []int
}

func newRerunPlatform(t *testing.T) *rerunPlatform {
	t.Helper()
	p := &rerunPlatform{batches: map[string][]byte{}}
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
		w.Write([]byte(`{"value":"a-run-token"}`))
	case r.URL.Path == "/api/integration/v0.7/identity":
		w.Write([]byte(`{"contract":{"version":"0.7","tag_set":"tags/v0.5","focus_row":"focus-row/v0.6"},"tenant":{"id":"org_01JEXAMPLE0001"}}`))
	case export && r.Method == http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		status := http.StatusAccepted
		if held, found := p.batches[batch]; found && bytes.Equal(held, body) {
			status = http.StatusOK
		}
		p.batches[batch] = body
		p.sent, p.answered = append(p.sent, batch), append(p.answered, status)
		w.WriteHeader(status)
		w.Write([]byte(`{"status":"ingested","rows":1,"dropped_tag_keys":0,"failure":null}`))
	case export:
		w.Write([]byte(`{"status":"ingested","rows":1,"dropped_tag_keys":0,"failure":null}`))
	default:
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"Not found."}}`))
	}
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
	code, output := s.run("ingest.sh", job(attempt,
		"RUNNER_TEMP="+temp, "HOME="+t.TempDir(), "COSTROID_ROWS="+rows,
		"COSTROID_PLATFORM_URL="+p.server.URL, "COSTROID_PLATFORM_INSTALLATION_ID=github-owner:7204411",
		"COSTROID_PLATFORM_TOKEN="+testPlatformToken,
		"ACTIONS_ID_TOKEN_REQUEST_URL="+p.server.URL+"/oidc", "ACTIONS_ID_TOKEN_REQUEST_TOKEN=request-token")...)
	if code != 0 || strings.Contains(output, "::warning::") {
		t.Fatalf("attempt %s: exit %d: %s", attempt, code, output)
	}
	return output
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
	s.stub("curl", `[ "$1" = --version ] && { echo "curl 8.5.0"; exit 0; }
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

// TestAGhAwFollowUpReadJobRunAgainSendsItsRowsAsASecondBatch runs the gh-aw
// follow-up's read step, the recipe's own command, as the read job of attempt
// 1 and again as that job run alone in attempt 2, each on a runner of its own
// that fetched the same finished run's usage. GitHub re-runs the jobs that
// need a job run again, so the ingest job runs in attempt 2 too, and sends
// the rows attempt 2 kept. The agent did not run again: the rows are byte for
// byte the first attempt's, and only the result object's attempt differs. No
// file the read job is given states the attempt of the run that spent, so
// export names a second batch for the same charges. docs/export.md states
// this. A guard that reads a batch whose bytes are an earlier batch's once
// rests on the bytes being equal, which this test holds.
func TestAGhAwFollowUpReadJobRunAgainSendsItsRowsAsASecondBatch(t *testing.T) {
	recipe := read(t, filepath.Join(recipesDir, ghAwFollowUpRecipe))
	if !strings.Contains(recipe, "        run: "+ghAwIngestRun+"\n") {
		t.Fatalf("the recipe's read step no longer runs %s", ghAwIngestRun)
	}
	s := newShell(t)
	costroidOnPath(t, s)
	platform := newRerunPlatform(t)
	var rows, objects []string
	for _, attempt := range []string{"1", "2"} {
		temp := t.TempDir()
		onTheRunner(t, s, temp)
		if err := os.CopyFS(filepath.Join(temp, "gh-aw-usage"), os.DirFS("../adapter/ghaw/testdata/0.29.0/claude/usage")); err != nil {
			t.Fatal(err)
		}
		command := osexec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", ghAwIngestRun)
		command.Env = job(attempt, "PATH="+s.bin+":/usr/bin:/bin", "HOME="+t.TempDir(), "RUNNER_TEMP="+temp, "GITHUB_EVENT_NAME=workflow_run")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("attempt %s: the read step: %v: %s", attempt, err, output)
		}
		fetched := filepath.Join(temp, "costroid-rows-in")
		if err := os.Mkdir(fetched, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"costroid-rows.jsonl", "costroid-rows.run.json"} {
			write(t, filepath.Join(fetched, name), read(t, filepath.Join(temp, name)))
		}
		rows = append(rows, read(t, filepath.Join(temp, "costroid-rows.jsonl")))
		objects = append(objects, read(t, filepath.Join(temp, "costroid-rows.run.json")))
		platform.ingest(t, s, temp, filepath.Join(fetched, "costroid-rows.jsonl"), attempt)
	}
	if rows[0] == "" || rows[0] != rows[1] {
		t.Errorf("the job run again wrote other rows:\n%s\nthe first:\n%s", rows[1], rows[0])
	}
	for i, object := range objects {
		var stated struct {
			CIRun struct {
				ID      int64 `json:"id"`
				Attempt int   `json:"attempt"`
			} `json:"ci_run"`
		}
		if err := json.Unmarshal([]byte(object), &stated); err != nil || strconv.FormatInt(stated.CIRun.ID, 10) != rerunRun || stated.CIRun.Attempt != i+1 {
			t.Errorf("attempt %d's result object states run %d, attempt %d: %v", i+1, stated.CIRun.ID, stated.CIRun.Attempt, err)
		}
	}
	first, second := rerunRepositoryID+"-"+rerunRun+"-1", rerunRepositoryID+"-"+rerunRun+"-2"
	if !slices.Equal(platform.sent, []string{first, second}) || !slices.Equal(platform.answered, []int{http.StatusAccepted, http.StatusAccepted}) {
		t.Errorf("the stage sent %q, answered %v; want %s and %s, each a batch of its own", platform.sent, platform.answered, first, second)
	}
	if !bytes.Equal(platform.batches[first], platform.batches[second]) {
		t.Error("the two batches hold other bytes")
	}
}
