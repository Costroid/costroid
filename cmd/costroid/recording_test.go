package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/mcpserver"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// refusedRecording opens the line each sender prints for a row of the demo's
// recorded run, after the line's number.
const refusedRecording = ": the row states costroid/origin recording, which marks the demo's recorded run, no spend of yours: only costroid policy and costroid report --preview read such a file\n"

// oneRecordedRowIn copies a run's rows file with one row of the demo's
// recorded run, as demo --out writes it, added as its last line. It answers
// the copy's path and that line's number.
func oneRecordedRowIn(t *testing.T, run string) (string, int) {
	t.Helper()
	recorded := strings.SplitAfter(readFile(t, demoOut(t)), "\n")[0]
	rows := readFile(t, run)
	path := filepath.Join(t.TempDir(), "costroid-rows.jsonl")
	if err := os.WriteFile(path, []byte(rows+recorded), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, strings.Count(rows, "\n") + 1
}

// recordingCases are the two files no sender takes: the file demo --out
// writes, and a run's own rows with one recorded row among them, each with
// the line the refusal names. run is a rows file the sender takes as it is.
func recordingCases(t *testing.T, run string) map[string]struct {
	rows string
	line int
} {
	t.Helper()
	mixed, line := oneRecordedRowIn(t, run)
	return map[string]struct {
		rows string
		line int
	}{
		"the demo's recorded run":            {demoOut(t), 1},
		"one recorded row among a run's own": {mixed, line},
	}
}

// refusalAt is the line a sender prints for a recorded row on a line.
func refusalAt(line int) string {
	return "costroid: rows line " + strconv.Itoa(line) + refusedRecording
}

// TestNoCommandSendsTheDemosRecordedRun gives each command that sends rows,
// or writes them for another tool, the file demo --out writes, and a run's
// own rows with one recorded row among them: export to Costroid Platform,
// export --format, reconcile and emit-otlp each exit 125 with the line that
// says what the row is, the service each would reach received no request,
// and no file was written. So a recording is refused whole and cannot ride
// in beside a run's rows. The run's rows alone go through, so each refusal
// is the mark's.
func TestNoCommandSendsTheDemosRecordedRun(t *testing.T) {
	t.Run("export to Costroid Platform", func(t *testing.T) {
		stub := newPlatformStub(t, http.StatusAccepted, `{}`)
		env := stub.githubEnv()
		send := func(rows string) (int, string) {
			var stdout, stderr bytes.Buffer
			args := []string{"--rows", rows, "--platform-url", stub.server.URL, "--installation-id", testInstallation}
			code := export(context.Background(), args, stub.server.Client(), func(name string) string { return env[name] }, testPace, stdio{stdout: &stdout, stderr: &stderr})
			return code, stdout.String() + stderr.String()
		}
		for name, file := range recordingCases(t, exampleRows) {
			if code, said := send(file.rows); code != exitFailure || !strings.HasPrefix(said, refusalAt(file.line)) || stub.timesAsked() != 0 {
				t.Errorf("%s: exit %d, %d requests: %s", name, code, stub.timesAsked(), said)
			}
		}
		if code, said := send(exampleRows); code != 0 || stub.timesAsked() == 0 {
			t.Errorf("the run's rows alone: exit %d, %d requests: %s", code, stub.timesAsked(), said)
		}
	})
	t.Run("export --format", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "costs.csv")
		for name, file := range recordingCases(t, requestRows) {
			code, stdout, stderr := execute(t, "export", "--rows", file.rows, "--format", "focus-csv", "--out", out)
			if _, err := os.Stat(out); code != exitFailure || stdout != "" || !strings.HasPrefix(stderr, refusalAt(file.line)) || err == nil {
				t.Errorf("%s: exit %d, the file written %t, stdout %q, stderr %q", name, code, err == nil, stdout, stderr)
			}
		}
		if code, _, stderr := execute(t, "export", "--rows", requestRows, "--format", "focus-csv", "--out", out); code != 0 {
			t.Errorf("the run's rows alone: exit %d: %s", code, stderr)
		}
	})
	t.Run("reconcile", func(t *testing.T) {
		doer := &replayDoer{t: t, usage: "usage.json", cost: "cost-at-list.json"}
		for name, file := range recordingCases(t, writeLedger(t, 100900)) {
			stored := filepath.Join(t.TempDir(), "reconciled.jsonl")
			code, stdout, stderr := runReconcile(t, doer, environment, "--rows", file.rows, "--from", "2026-10-14", "--to", "2026-10-14", "--out", stored)
			if _, err := os.Stat(stored); code != exitFailure || stdout != "" || !strings.HasPrefix(stderr, refusalAt(file.line)) || doer.requested != 0 || err == nil {
				t.Errorf("%s: exit %d, %d requests, the file written %t, stdout %q, stderr %q", name, code, doer.requested, err == nil, stdout, stderr)
			}
		}
		if code, _, stderr := runReconcile(t, doer, environment, "--rows", writeLedger(t, 100900), "--from", "2026-10-14", "--to", "2026-10-14"); code != 0 || doer.requested == 0 {
			t.Errorf("the run's rows alone: exit %d, %d requests: %s", code, doer.requested, stderr)
		}
	})
	t.Run("emit-otlp", func(t *testing.T) {
		var asked atomic.Int64
		collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			asked.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer collector.Close()
		getenv := func(name string) string {
			return map[string]string{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": collector.URL + "/v1/traces"}[name]
		}
		emit := func(rows string) (int, string) {
			var stdout, stderr bytes.Buffer
			code := emitOTLP(context.Background(), []string{"--rows", rows}, getenv, stdio{stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr})
			return code, stdout.String() + stderr.String()
		}
		for name, file := range recordingCases(t, requestRows) {
			if code, said := emit(file.rows); code != exitFailure || !strings.HasPrefix(said, refusalAt(file.line)) || asked.Load() != 0 {
				t.Errorf("%s: exit %d, %d requests: %s", name, code, asked.Load(), said)
			}
		}
		if code, said := emit(requestRows); code != 0 || asked.Load() == 0 {
			t.Errorf("the run's rows alone: exit %d, %d requests: %s", code, asked.Load(), said)
		}
	})
}

// TestAReportInAJobRefusesTheDemosRecordedRun gives the two commands that
// post from a job, report and the fork's follow-up, the file demo --out
// writes, and a run's own rows with one recorded row among them. Each posts a
// neutral check with no figure for invalid_row on the recorded row's line,
// and the line that says what the row is and that the report read none of
// the file. No figure of the file reaches the check: a job that tagged its
// own rows as a recording loses the whole file, and the recorded run's cost
// is posted on no pull request. The run's rows alone are reported.
func TestAReportInAJobRefusesTheDemosRecordedRun(t *testing.T) {
	jobs := map[string]func() *scmtest.Stub{
		"report": func() *scmtest.Stub { return reportEnvironment(t, pullRequestEvent()) },
		"follow-up": func() *scmtest.Stub {
			stub := followUpEnvironment(t, "stranger/widgets")
			stub.Commits[agentWorkflow] = []time.Time{time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)}
			return stub
		},
	}
	const said = "That row states `costroid/origin` `recording`, which marks the demo's recorded run. A recording is no spend of this pull request, so this report read none of the file."
	for command, environment := range jobs {
		for name, file := range recordingCases(t, realRows) {
			stub := environment()
			code, _, stderr := execute(t, command, "--rows", file.rows)
			if code != 0 || len(stub.Checks) != 1 {
				t.Fatalf("%s, %s: exit %d, %d checks: %s", command, name, code, len(stub.Checks), stderr)
			}
			check := stub.Checks[0]
			posted := check.Title + check.Summary + check.Text
			for _, comment := range stub.Comments {
				posted += comment.Body
			}
			if check.Conclusion != "neutral" || !strings.HasPrefix(check.Title, "No figure (invalid_row): line "+strconv.Itoa(file.line)+" of the rows file") ||
				!strings.Contains(check.Summary, said) || !strings.Contains(check.Text, `"reason": "invalid_row"`) || !strings.Contains(check.Text, `"rows": 0`) {
				t.Errorf("%s, %s posted %s, %q:\n%s\n%s", command, name, check.Conclusion, check.Title, check.Summary, check.Text)
			}
			if strings.Contains(posted, "USD") || strings.Contains(posted, demoTotal) {
				t.Errorf("%s, %s posted a figure of a file it refused:\n%s", command, name, posted)
			}
			if !strings.Contains(stderr, strings.TrimSuffix(refusalAt(file.line), "\n")[len("costroid: "):]) {
				t.Errorf("%s, %s: stderr does not say what the row is:\n%s", command, name, stderr)
			}
		}
		stub := environment()
		if code, _, stderr := execute(t, command, "--rows", realRows); code != 0 || len(stub.Checks) != 1 || !strings.Contains(stub.Checks[0].Title, "USD ") {
			t.Errorf("%s, the run's rows alone: exit %d, %d checks: %s", command, code, len(stub.Checks), stderr)
		}
	}
}

// TestAVerdictWithNoLineBesideItRefusesTheDemosRecordedRun asks the MCP
// server's policy tool, whose answer is a verdict and nothing else, for the
// verdict on the file demo --out writes. It refuses the file with the line
// that says what the rows are, since the answer has no place to say so. The
// same question about a run's rows is answered.
func TestAVerdictWithNoLineBesideItRefusesTheDemosRecordedRun(t *testing.T) {
	// The files are read from anywhere: what the test proves is the refusal
	// of a recording, not where policy_check reads.
	anywhere := string(filepath.Separator)
	t.Chdir(t.TempDir())
	_, err := policyAnswer(context.Background(), anywhere, mcpserver.PolicyRequest{Rows: demoOut(t)})
	if err == nil || "costroid: "+err.Error()+"\n" != refusalAt(1) {
		t.Errorf("the demo's recorded run: %v", err)
	}
	if _, err := policyAnswer(context.Background(), anywhere, mcpserver.PolicyRequest{Rows: recordedRows}); err != nil {
		t.Errorf("a run's rows: %v", err)
	}
}

// TestPolicyAndThePreviewRefuseARecordingMixedWithOtherRows gives the two
// commands that read a recording a file that is not one whole: a run's rows
// with a recorded row after them, and the demo's rows with a run's row after
// them. policy exits 125 on the line where the kinds meet and prints no
// verdict. The preview prints a comment with no figure for that line. Neither
// says that the rows are the demo's, which would be false of some of them.
func TestPolicyAndThePreviewRefuseARecordingMixedWithOtherRows(t *testing.T) {
	outsideCI(t)
	t.Chdir(t.TempDir())
	after, line := oneRecordedRowIn(t, recordedRows)
	recorded := readFile(t, demoOut(t))
	before := filepath.Join(t.TempDir(), "rows.jsonl")
	writeFile(t, before, recorded+strings.SplitAfter(readFile(t, recordedRows), "\n")[0])
	for name, file := range map[string]struct {
		rows string
		line int
	}{
		"a recorded row after a run's rows": {after, line},
		"a run's row after the demo's rows": {before, strings.Count(recorded, "\n") + 1},
	} {
		mixed := "rows line " + strconv.Itoa(file.line) + ": the file mixes rows of the demo's recorded run, marked costroid/origin recording, with rows that are not: a recording stands alone in its file\n"
		code, stdout, stderr := execute(t, "policy", "--rows", file.rows)
		if code != exitFailure || stdout != "" || !strings.HasPrefix(stderr, "costroid: "+mixed) {
			t.Errorf("policy, %s: exit %d, stdout %q, stderr %q", name, code, stdout, stderr)
		}
		code, stdout, stderr = execute(t, "report", "--preview", "--rows", file.rows)
		if code != 0 || !strings.Contains(stdout, "**No figure (invalid_row): line "+strconv.Itoa(file.line)+" of the rows file is not a valid row.") || !strings.Contains(stderr, mixed) {
			t.Errorf("report --preview, %s: exit %d, stderr %q, stdout:\n%s", name, code, stderr, stdout)
		}
		if strings.Contains(stdout+stderr, "USD") || strings.Contains(stdout+stderr, "holds the demo's recorded run") {
			t.Errorf("%s: a figure or the demo's line is printed for a file that was refused:\n%s%s", name, stdout, stderr)
		}
	}
}
