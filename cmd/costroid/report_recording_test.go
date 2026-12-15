package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/policy"
)

// previewedObject previews a rows file and answers the result object the
// comment carries.
func previewedObject(t *testing.T, args ...string) string {
	t.Helper()
	code, stdout, stderr := execute(t, append([]string{"report", "--preview"}, args...)...)
	if code != 0 {
		t.Fatalf("report --preview %s: exit %d: %s", strings.Join(args, " "), code, stderr)
	}
	return commentBlock(t, stdout)
}

// statedOf reads a result object's fields.
func statedOf(t *testing.T, object string) comment.Block {
	t.Helper()
	var stated comment.Block
	if err := json.Unmarshal([]byte(object), &stated); err != nil {
		t.Fatalf("%v\n%s", err, object)
	}
	return stated
}

// TestAPreviewOfTheDemosRowsWritesTheObjectOfARecording previews the rows
// demo --out writes, as a person does in a directory of their own, and holds
// the object in the comment's machine block to result/v0.15 as it is
// published: with no costroid.yml, under a budget the run exceeds, for the
// capped run and under a cap. Each states rows_origin recording, reports
// every row of the file, and names no check run, no pull request's total and
// no run in recorded.
//
// An object is one of a recording only when every row it reports states the
// tag. The same rows without their mark give the object a run's own rows
// gave before, as do a file of no rows and a recording mixed with other rows,
// which is read as no rows at all.
//
// --recorded beside the demo's rows is a wrong command line: the flag names a
// CI run whose rows a report shows, and a recording is no CI run's. The
// preview exits 2, prints no comment, and says to leave the flag out. Beside
// a run's own rows the flag is taken as before.
func TestAPreviewOfTheDemosRowsWritesTheObjectOfARecording(t *testing.T) {
	clearCI(t)
	noKeyNoSettings(t)
	contract := publishedContract{path: recordingResultContract, sha256: recordingResultSHA256}.compile(t)
	t.Chdir(t.TempDir())
	for file, state := range map[string]string{"rows.jsonl": demoNeutral, "capped.jsonl": demoCapped} {
		if code, _, stderr := execute(t, "demo", "--state", state, "--out", file); code != 0 {
			t.Fatalf("demo --out %s: exit %d: %s", file, code, stderr)
		}
	}
	recording := func(name string, rows int, args ...string) []policy.Result {
		t.Helper()
		object := previewedObject(t, args...)
		if err := breaks(t, contract, object); err != nil {
			t.Errorf("%s: the object breaks %s: %v\n%s", name, recordingResultVersion, err, object)
		}
		stated := statedOf(t, object)
		if stated.Schema != "costroid."+strings.Replace(recordingResultVersion, "/v", "/", 1) || stated.RowsOrigin != "recording" || stated.State != comment.Reported || stated.Rows != rows ||
			stated.CheckRunID != nil || stated.Lifetime != nil || stated.Recorded != nil || stated.Policy == nil {
			t.Fatalf("%s: the object states:\n%s", name, object)
		}
		return stated.Policy.Results
	}
	if results := recording("no costroid.yml", 12, "--rows", "rows.jsonl"); len(results) != 0 {
		t.Errorf("with no costroid.yml a rule ran: %+v", results)
	}
	recording("the capped run", 4, "--rows", "capped.jsonl")
	recording("the capped run under its cap", 4, "--rows", "capped.jsonl", "--budget-usd", "0.001")
	writeFile(t, configFile, "policy:\n  run_budget_usd: \"0.01\"\n")
	if results := recording("over its budget", 12, "--rows", "rows.jsonl"); len(results) != 1 || results[0].Rule != policy.RuleRunBudget || results[0].Outcome != policy.Warn {
		t.Errorf("under a budget of USD 0.01 the verdict holds %+v", results)
	}

	writeFile(t, "own.jsonl", demoRows)
	writeFile(t, "empty.jsonl", "")
	writeFile(t, "mixed.jsonl", readFile(t, "rows.jsonl")+demoCappedRows)
	for name, args := range map[string][]string{
		"the rows without their mark":       {"--rows", "own.jsonl"},
		"a file of no rows":                 {"--rows", "empty.jsonl"},
		"a recording mixed with rows":       {"--rows", "mixed.jsonl"},
		"a run's own rows under --recorded": {"--rows", "own.jsonl", "--recorded", "42368537950,2026-11-07"},
	} {
		object := previewedObject(t, args...)
		stated := statedOf(t, object)
		// Rows that read as none hold no prompt-cache figure.
		want := "costroid.result/0.17"
		if name == "a file of no rows" || name == "a recording mixed with rows" {
			want = "costroid.result/0.9"
		}
		if stated.Schema != want || strings.Contains(object, "rows_origin") {
			t.Errorf("%s: the object is %s and states rows_origin:\n%s", name, stated.Schema, object)
		}
		if named := strings.HasSuffix(name, "--recorded"); named != (stated.Recorded != nil) {
			t.Errorf("%s: the object names the run %+v", name, stated.Recorded)
		}
	}

	const refusal = "costroid: --recorded names a CI run whose rows these are, and rows.jsonl holds the demo's recorded run, which is no CI run's: leave --recorded out\n"
	code, stdout, stderr := execute(t, "report", "--preview", "--rows", "rows.jsonl", "--recorded", "42368537950,2026-11-07")
	if code != exitUsage || stdout != "" || stderr != refusal+seeUsage("report") {
		t.Errorf("--recorded beside a recording: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
