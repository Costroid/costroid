package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/focus"
)

// The tag set and the row contract that define costroid/workload, as
// Costroid/costroid-schemas publishes them, each copied and held to its
// SHA-256:
//
//	git show 5ac7522:tags/v0.7/tags.schema.json | sha256sum
//	git show main:focus-row/v0.11/row.schema.json | sha256sum
const (
	// writtenRowContract and writtenTagSet are the versions run and
	// ingest-run write.
	writtenRowContract = "focus-row/v0.11"
	writtenTagSet      = "tags/v0.7"

	workloadRowContract       = "testdata/focus-row-v0.11.schema.json"
	workloadRowContractSHA256 = "0982b929060089d93a0f454239e283062de566ff4ad6a93bfa671d40307df4a9"
	workloadTagSet            = "testdata/tags-v0.7.schema.json"
	workloadTagSetSHA256      = "50007a6c34604af75494d44f88fcdd73711208817ea5c36c174491b89a9f1d81"
	workloadTagSetAddress     = "https://raw.githubusercontent.com/Costroid/costroid-schemas/main/tags/v0.7/tags.schema.json"
)

// workloadsOf reads costroid/workload from every row of a rows file, empty
// where a row states none.
func workloadsOf(t *testing.T, path string) []string {
	t.Helper()
	var workloads []string
	for _, line := range rowsOfFile(t, path) {
		var row struct {
			Tags map[string]string `json:"Tags"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		workloads = append(workloads, row.Tags[focus.TagWorkload])
	}
	return workloads
}

// TestAWorkloadReachesEveryRow runs the recorded Claude Code run in a
// directory whose costroid.yml names a workload, and holds each row to
// focus-row/v0.11 with tags/v0.7 beside it. A --tag workload= for the run takes
// the file's place, and a workload that is the row's own agent is not written,
// because a row without the tag is counted to its agent already.
func TestAWorkloadReachesEveryRow(t *testing.T) {
	contract := publishedContract{
		path: workloadRowContract, sha256: workloadRowContractSHA256,
		beside: map[string]publishedContract{workloadTagSetAddress: {path: workloadTagSet, sha256: workloadTagSetSHA256}},
	}.compile(t)
	source := "execution-file=" + recordedExecution
	for name, test := range map[string]struct {
		head string
		more []string
		want string
	}{
		"named in costroid.yml":           {head: "workload: payments-assist\n", want: "payments-assist"},
		"named for the run":               {more: []string{"--tag", "workload=billing"}, want: "billing"},
		"the run's name takes the file's": {head: "workload: payments-assist\n", more: []string{"--tag", "workload=billing"}, want: "billing"},
		"named as the agent":              {head: "workload: claude-code\n", want: ""},
		"named nowhere":                   {head: "comment:\n  show_cost: true\n", want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			rows, _ := ingestIn(t, test.head, source, test.more...)
			workloads := workloadsOf(t, rows)
			if len(workloads) == 0 {
				t.Fatal("the run wrote no rows")
			}
			for index, workload := range workloads {
				if workload != test.want {
					t.Errorf("line %d: costroid/workload is %q, want %q", index+1, workload, test.want)
				}
			}
			for index, row := range rowsOfFile(t, rows) {
				if err := breaks(t, contract, row); err != nil {
					t.Errorf("line %d breaks %s: %v", index+1, writtenRowContract, err)
				}
			}
		})
	}
}

// TestAWorkloadTheRuleRefusesIsLeftOut gives costroid.yml a workload that
// reads like a key and one that misses the allowlist. The run still writes
// its rows, none of them names a workload, and the warning never repeats the
// value.
func TestAWorkloadTheRuleRefusesIsLeftOut(t *testing.T) {
	for _, value := range []string{`"sk-ant-example-0001"`, `"payments assist"`, `42`} {
		rows, stderr := ingestIn(t, "workload: "+value+"\n", "execution-file="+recordedExecution)
		for index, workload := range workloadsOf(t, rows) {
			if workload != "" {
				t.Errorf("%s: line %d names the workload %q", value, index+1, workload)
			}
		}
		if !strings.Contains(stderr, "costroid.yml: workload is not applied: workload takes") {
			t.Errorf("%s: no warning: %s", value, stderr)
		}
		// Only the warning lines are read: the run's other lines name a
		// temporary path, whose random digits can hold a value such as 42.
		bare := strings.Trim(value, `"`)
		for _, line := range strings.Split(stderr, "\n") {
			if strings.Contains(line, "workload") && strings.Contains(line, bare) {
				t.Errorf("%s: the warning repeats the value: %s", value, line)
			}
		}
	}
}

// TestExportLeavesTheWorkloadOut sends rows that name a workload by
// integration/v0.7, whose tag set is tags/v0.5 and defines no such key. The
// batch carries every other tag as the rows state it, and export says how many
// rows lost the workload.
func TestExportLeavesTheWorkloadOut(t *testing.T) {
	stub := newPlatformStub(t, http.StatusAccepted, `{"batch_id":"903114-16873409921-1","status":"accepted"}`)
	stub.states = speaksBefore10()
	rows := writeRows(t, func(row int, tags map[string]string) {
		if row < 3 {
			tags[focus.TagWorkload] = "payments-assist"
		}
	})
	code, stderr := exportBy(t, stub, pullRequestRun(stub), "--rows", rows)
	if code != 0 || len(stub.exports) != 1 {
		t.Fatalf("exit %d, %d exports: %s", code, len(stub.exports), stderr)
	}
	for index, tags := range sentTags(t, stub.bodies[0]) {
		if _, sent := tags[focus.TagWorkload]; sent {
			t.Errorf("row %d went with %s", index+1, focus.TagWorkload)
		}
		if tags[focus.TagAgent] == "" {
			t.Errorf("row %d went without its agent", index+1)
		}
	}
	if line := "costroid: the batch leaves costroid/workload out of 3 rows: integration 0.7 does not define it\n"; !strings.Contains(stderr, line) {
		t.Errorf("stderr lacks %q:\n%s", line, stderr)
	}
}
