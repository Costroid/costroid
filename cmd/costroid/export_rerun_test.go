package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/adapter/ghaw"
	"github.com/Costroid/costroid/internal/focus"
)

// laterAttempt is the contract's restatement vector of a later attempt that
// restates an earlier attempt's batch: batch 903114-16873409921-1, under a run
// token of attempt 2 of the same run, refused with EXPORT_BATCH_RUN_BOUND.
type laterAttempt struct {
	BatchID string `json:"batch_id"`
	Run     struct {
		RunAttempt string `json:"run_attempt"`
	} `json:"run"`
	Refusal string `json:"refusal"`
}

func laterAttemptVector(t *testing.T) laterAttempt {
	t.Helper()
	var vector laterAttempt
	if err := json.Unmarshal(example(t, "rejected/RestatementCase.EXPORT_BATCH_RUN_BOUND.a-later-attempt.json"), &vector); err != nil {
		t.Fatal(err)
	}
	return vector
}

// TestASendJobRunAgainRestatesItsBatch sends the rows attempt 1 wrote from a
// job of attempt 1, then from the same job run again alone as attempt 2,
// which reads attempt 1's artifact. Both name attempt 1's batch with the same
// bytes, so the second is answered 200 as a repeat and the platform counts the
// rows once. Other bytes sent as attempt 1's batch under attempt 2's token
// are the contract's EXPORT_BATCH_RUN_BOUND, as its vector of a later attempt
// states: nothing is stored, and the rows file is kept.
func TestASendJobRunAgainRestatesItsBatch(t *testing.T) {
	vector := laterAttemptVector(t)
	platform := newAttemptPlatform(t)
	rows := rowsOfAttempt(t, []byte(readFile(t, exampleRows)), 1)
	code, said := platform.send(t, "1", "--rows", rows)
	if code != 0 || strings.Contains(said, "wrote the rows") {
		t.Fatalf("attempt 1: exit %d: %s", code, said)
	}
	code, said = platform.send(t, vector.Run.RunAttempt, "--rows", rows)
	if code != 0 {
		t.Fatalf("the job run again: exit %d: %s", code, said)
	}
	for _, line := range []string{
		"costroid: attempt 1 of run 16873409921 wrote the rows, so the batch is named for that attempt, not for this job's attempt 2\n",
		": already held, so nothing changed\n",
		"costroid: batch " + vector.BatchID + " ingested, 11 rows\n",
	} {
		if !strings.Contains(said, line) {
			t.Errorf("the job run again does not say %q:\n%s", line, said)
		}
	}
	if want := []string{vector.BatchID, vector.BatchID}; !slices.Equal(platform.sent, want) || !slices.Equal(platform.answered, []int{http.StatusAccepted, http.StatusOK}) {
		t.Errorf("sent %q, answered %v; want %q, answered 202 then 200", platform.sent, platform.answered, want)
	}
	if stored := platform.stored(); stored != 11 || len(platform.batches) != 1 {
		t.Errorf("the platform holds %d batches of %d rows, want one of 11", len(platform.batches), stored)
	}

	other := rowsOfAttempt(t, otherRows(t), 2)
	before := readFile(t, other)
	code, said = platform.send(t, vector.Run.RunAttempt, "--rows", other, "--batch-id", vector.BatchID)
	line := "costroid: Costroid Platform refused batch " + vector.BatchID + ": 409 " + vector.Refusal + ". The batch holds token_verified rows, so it belongs to the run and the attempt that sent it, and only that attempt restates it. Nothing was stored, and " + other + " is kept. On GitHub Actions export names a batch for each attempt itself, so drop --batch-id there\n"
	if code != exitRejected || !strings.HasSuffix(said, line) || strings.Contains(said, "belongs to attempt") {
		t.Errorf("other bytes as attempt 1's batch under attempt 2's token: exit %d: %s", code, said)
	}
	if stored := platform.stored(); stored != 11 || readFile(t, other) != before {
		t.Errorf("after the refusal the platform holds %d rows, or the rows file changed", stored)
	}
}

// TestARunWhoseAgentRanAgainSendsABatchOfItsOwn sends the rows attempt 1
// wrote, then the rows attempt 2 wrote when it ran the agent again. Each names
// a batch for the attempt that wrote it, never the first attempt's, so both
// stand and both count, as the contract's restatement vector of a later
// attempt requires.
func TestARunWhoseAgentRanAgainSendsABatchOfItsOwn(t *testing.T) {
	vector := laterAttemptVector(t)
	platform := newAttemptPlatform(t)
	first := rowsOfAttempt(t, []byte(readFile(t, exampleRows)), 1)
	second := rowsOfAttempt(t, otherRows(t), 2)
	for attempt, rows := range map[string]string{"1": first, vector.Run.RunAttempt: second} {
		if code, said := platform.send(t, attempt, "--rows", rows); code != 0 || strings.Contains(said, exportBatchRunBound) || strings.Contains(said, "wrote the rows") {
			t.Fatalf("attempt %s: exit %d: %s", attempt, code, said)
		}
	}
	slices.Sort(platform.sent)
	want := []string{vector.BatchID, "903114-16873409921-2"}
	if !slices.Equal(platform.sent, want) || len(platform.batches) != 2 || platform.stored() != 22 {
		t.Errorf("the attempts sent %q into %d batches of %d rows, want %q, each attempt's batch its own", platform.sent, len(platform.batches), platform.stored(), want)
	}
}

// TestAFileOfTwoAttemptsRowsIsNotOneBatch sends rows files that hold rows of
// two attempts where export can tell: the rows the result object beside them
// names are not the file's first bytes, because another attempt's rows stand
// ahead of them or the file is another attempt's. Export sends nothing, exits
// 1, and says what the file holds.
func TestAFileOfTwoAttemptsRowsIsNotOneBatch(t *testing.T) {
	example, later := []byte(readFile(t, exampleRows)), otherRows(t)
	for name, write := range map[string]func(t *testing.T) (string, string){
		"attempt 1's rows ahead of attempt 2's": func(t *testing.T) (string, string) {
			rows := rowsOfAttempt(t, later, 2)
			return rows, string(example) + string(later)
		},
		"attempt 2's rows beside attempt 1's object": func(t *testing.T) (string, string) {
			return rowsOfAttempt(t, example, 1), string(later)
		},
	} {
		t.Run(name, func(t *testing.T) {
			platform := newAttemptPlatform(t)
			rows, holds := write(t)
			if err := os.WriteFile(rows, []byte(holds), 0o644); err != nil {
				t.Fatal(err)
			}
			code, said := platform.send(t, "2", "--rows", rows)
			attempt := "2"
			if strings.HasPrefix(name, "attempt 2's rows beside") {
				attempt = "1"
			}
			line := "costroid: " + rows + " does not begin with the rows attempt " + attempt + " of run 16873409921 wrote, as the run's result object " + runResultPath(rows) + " states them, so export cannot tell which attempts wrote its rows, and sends them as no batch. Nothing was sent\n"
			if code != exitRejected || said != line || len(platform.sent) != 0 {
				t.Errorf("exit %d, %d batches sent: %q, want %q", code, len(platform.sent), said, line)
			}
		})
	}
}

// TestASecondSendInOneAttemptAfterRowsWereAddedReplacesItsBatch sends the rows
// attempt 1 wrote, then adds a row after them, as the job's own estimate step
// adds one, and sends again from the same attempt. The batch's name comes from
// the attempt and never from the rows, so the second send names the same
// batch with other bytes, and the platform replaces its rows.
func TestASecondSendInOneAttemptAfterRowsWereAddedReplacesItsBatch(t *testing.T) {
	platform := newAttemptPlatform(t)
	example := []byte(readFile(t, exampleRows))
	rows := rowsOfAttempt(t, example, 1)
	if code, said := platform.send(t, "1", "--rows", rows); code != 0 {
		t.Fatalf("exit %d: %s", code, said)
	}
	first, _, _ := bytes.Cut(example, []byte("\n"))
	if err := os.WriteFile(rows, append(append(example, first...), '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, said := platform.send(t, "1", "--rows", rows); code != 0 || strings.Contains(said, "already held") {
		t.Fatalf("the second send: exit %d: %s", code, said)
	}
	want := []string{"903114-16873409921-1", "903114-16873409921-1"}
	if !slices.Equal(platform.sent, want) || !slices.Equal(platform.answered, []int{http.StatusAccepted, http.StatusAccepted}) || platform.stored() != 12 {
		t.Errorf("sent %q, answered %v, the platform holds %d rows; want %q, each accepted, and 12 rows", platform.sent, platform.answered, platform.stored(), want)
	}
}

// TestRowsAreTakenAsReadFromAnEndedRunOnlyWhenBothStatementsHold sends gh-aw
// rows that attempt 1 of the example run wrote, from a job of attempt 2 of a
// run that workflow_run started when attempt 3 of run 16873400517 completed:
// the batch is named for attempt 3. When either statement fails, as when a
// row names another agent, the event is another, the run had not completed,
// the event file cannot be read or names no attempt, or no result object of
// this run stands beside the rows, the batch is named as before, and export
// says nothing of an ended run.
func TestRowsAreTakenAsReadFromAnEndedRunOnlyWhenBothStatementsHold(t *testing.T) {
	completed := `{"action":"completed","workflow_run":{"id":16873400517,"run_attempt":3}}`
	ghAw := func(int, map[string]string) {}
	oneOther := func(row int, tags map[string]string) {
		if row == 4 {
			tags[focus.TagAgent] = "claude-code"
		}
	}
	for name, test := range map[string]struct {
		event, eventFile string
		agent            func(row int, tags map[string]string)
		object           bool
		want             string
	}{
		"both hold":                    {"workflow_run", completed, ghAw, true, "903114-16873409921-3"},
		"a row of another agent":       {"workflow_run", completed, oneOther, true, "903114-16873409921-1"},
		"a push":                       {"push", completed, ghAw, true, "903114-16873409921-1"},
		"a run that has not completed": {"workflow_run", strings.Replace(completed, "completed", "in_progress", 1), ghAw, true, "903114-16873409921-1"},
		"no event file":                {"workflow_run", "", ghAw, true, "903114-16873409921-1"},
		"an attempt of 0":              {"workflow_run", strings.Replace(completed, `"run_attempt":3`, `"run_attempt":0`, 1), ghAw, true, "903114-16873409921-1"},
		"no result object":             {"workflow_run", completed, ghAw, false, "903114-16873409921-2"},
	} {
		t.Run(name, func(t *testing.T) {
			platform := newAttemptPlatform(t)
			platform.env["GITHUB_EVENT_NAME"] = test.event
			if test.eventFile != "" {
				platform.env["GITHUB_EVENT_PATH"] = filepath.Join(t.TempDir(), "event.json")
				if err := os.WriteFile(platform.env["GITHUB_EVENT_PATH"], []byte(test.eventFile), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			rows := []byte(readFile(t, writeRows(t, func(row int, tags map[string]string) {
				tags[focus.TagAgent] = ghaw.Name
				test.agent(row, tags)
			})))
			path := rowsOfAttempt(t, rows, 1)
			if !test.object {
				if err := os.Remove(runResultPath(path)); err != nil {
					t.Fatal(err)
				}
			}
			code, said := platform.send(t, "2", "--rows", path)
			if code != 0 || !slices.Equal(platform.sent, []string{test.want}) {
				t.Fatalf("sent %q, want %s: exit %d: %s", platform.sent, test.want, code, said)
			}
			if line := "costroid: the rows were read from attempt 3 of run 16873400517, which had ended, so the batch is named for that attempt, whichever attempt of this run sends it\n"; strings.Contains(said, line) != (name == "both hold") {
				t.Errorf("export says of an ended run:\n%s", said)
			}
		})
	}
}

// TestAnObjectOfAnotherRunNamesNoAttempt sends rows from a job of attempt 2
// beside a result object of another run, as a job that fetched another run's
// artifact holds, whose digest is these rows'. The object names no attempt of
// this run, so the batch is named for the job's own attempt, as for rows
// beside no object, and export says nothing of it.
func TestAnObjectOfAnotherRunNamesNoAttempt(t *testing.T) {
	platform := newAttemptPlatform(t)
	rows := rowsOfAttempt(t, []byte(readFile(t, exampleRows)), 1)
	object := strings.Replace(readFile(t, runResultPath(rows)), `"id":`+testRun, `"id":16873421764`, 1)
	if err := os.WriteFile(runResultPath(rows), []byte(object), 0o644); err != nil {
		t.Fatal(err)
	}
	code, said := platform.send(t, "2", "--rows", rows)
	if code != 0 || strings.Contains(said, "wrote the rows") || strings.Contains(said, "does not begin") {
		t.Fatalf("exit %d: %s", code, said)
	}
	if want := []string{"903114-16873409921-2"}; !slices.Equal(platform.sent, want) {
		t.Errorf("sent %q, want %q, the job's own attempt", platform.sent, want)
	}
}
