package main

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/mcpserver"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// versionNotRead is the line costroid result, costroid approve and the MCP
// server's pull_result print for the object of a recording. A preview of the
// demo's recorded run writes result/0.17, for its prompt-cache figures, and
// states rows_origin, which no check run's object of that version does.
const versionNotRead = `comment: the result object states rows_origin "recording", and no job posts the object of a recording`

// recordingObject is the result object a preview of the demo's recorded run
// prints, as the comment's machine block carries it. No job posts one. The
// tests below put it where a check run's object stands, to hold every reader
// of check runs to leaving it unread.
func recordingObject(t *testing.T) string {
	t.Helper()
	object := previewedObject(t, "--rows", demoOut(t))
	if stated := statedOf(t, object); stated.Schema != "costroid.result/0.17" || stated.RowsOrigin != "recording" || !strings.Contains(object, `"list_cost": "`+demoTotal+`"`) {
		t.Fatalf("the preview's object is no recording's:\n%s", object)
	}
	return object
}

// onCheckRun is the object as check run id on commit would carry it: fenced,
// and naming the commit, as a job's report names its head.
func onCheckRun(t *testing.T, object, commit string, id int64) scmtest.Check {
	t.Helper()
	named := strings.Replace(object, `"head_sha": ""`, `"head_sha": "`+commit+`"`, 1)
	if named == object {
		t.Fatal("the object names a commit already")
	}
	return scmtest.Check{ID: id, Name: comment.CheckName, HeadSHA: commit, Conclusion: policy.Neutral, Text: "```json\n" + named + "\n```", App: "github-actions"}
}

// TestAPullRequestsTotalAndABaselineLeaveOutARecordingsObject runs the report
// on a pull request one of whose commits carries a check run with the object
// of the demo's recorded run. The total adds up the pull request's own two
// reports and not the recording's USD 0.0391529, and the comment counts that
// check run among those it cannot read, in the line it has for one. The
// posted object counts it unread too. With a rule that reads a baseline set
// and the same object on a merged pull request's head, the baseline is left
// out whole, with the warning for a head whose objects this release does not
// read, and the rule is unproven.
func TestAPullRequestsTotalAndABaselineLeaveOutARecordingsObject(t *testing.T) {
	recording := recordingObject(t)
	stub := reportEnvironment(t, pullRequestEventOn("main"))
	pullWithAnEarlierRun(t, stub)
	stub.Checks = append(stub.Checks, onCheckRun(t, recording, earlierCommit, 78))
	if code, _, stderr := execute(t, "report", "--rows", realRows); code != 0 || len(stub.Comments) != 1 {
		t.Fatalf("exit %d, %d comments: %s", code, len(stub.Comments), stderr)
	}
	body := stub.Comments[0].Body
	const unread = "1 check run is left out of these totals: this release cannot read or add up its result object."
	if !strings.Contains(body, lifetimeLine) || !strings.Contains(body, unread) || strings.Contains(body, demoTotal) {
		t.Errorf("the total reads the recording's object, or does not count it unread:\n%s", body)
	}
	if posted := checkBlock(t, stub.Checks[len(stub.Checks)-1].Text); !strings.Contains(posted, `"unread": 1`) || !strings.Contains(posted, `"list_cost": "0.003619725"`) {
		t.Errorf("the posted object's total:\n%s", posted)
	}

	merged := reportEnvironment(t, pullRequestEventOn("main"))
	pullWithAnEarlierRun(t, merged)
	merged.SetPrivate(true)
	merged.Files[configFile] = baselineConfig
	ranMerged(t, merged, 9, mergedHead(9), 400, 10)
	merged.Checks = append(merged.Checks, onCheckRun(t, recording, mergedHead(9), 410))
	want := verdictWords{policy.Neutral, []string{"run_increase unproven no_baseline"}}
	got, stderr := postedVerdict(t, merged)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("verdict %+v, want %+v", got, want)
	}
	if warning := fmt.Sprintf("costroid: warning: the baseline is left out: history: 1 costroid check run on %s holds no result object this release reads\n", mergedHead(9)); !strings.Contains(stderr, warning) {
		t.Errorf("stderr lacks %q:\n%s", warning, stderr)
	}
}

// TestResultApproveAndPullResultRefuseARecordingsObject makes the object of
// the demo's recorded run the newest costroid check on a pull request's head.
// costroid result prints nothing on standard output and exits 125, the MCP
// server's pull_result answers an error and no object, and costroid approve
// posts no check under an approval that counts. Each says the line for a
// version this release does not read, and none states the recording's USD
// 0.0391529.
func TestResultApproveAndPullResultRefuseARecordingsObject(t *testing.T) {
	recording := recordingObject(t)
	repository := approvalEnvironment(t)
	report := reportOn(t, repository, headCommit)
	newest := onCheckRun(t, recording, headCommit, report.ID+1)
	repository.Checks = append(repository.Checks, newest)
	refusal := fmt.Sprintf("history: check run %d: %s", newest.ID, versionNotRead)

	for _, args := range [][]string{{"result", "--pr", "7"}, {"result", "--pr", "7", "--json"}} {
		code, stdout, stderr := execute(t, args...)
		if code != exitFailure || stdout != "" || !strings.Contains(stderr, "costroid: "+refusal) || strings.Contains(stderr, demoTotal) {
			t.Errorf("costroid %s: exit %d, stdout %q, stderr %q", strings.Join(args, " "), code, stdout, stderr)
		}
	}

	answer, err := serveMCP(t).CallTool(context.Background(), &mcp.CallToolParams{Name: mcpserver.PullResult, Arguments: map[string]any{"pull_request": 7}})
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, content := range answer.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			said = append(said, text.Text)
		}
	}
	if text := strings.Join(said, "\n"); !answer.IsError || !strings.Contains(text, refusal) || strings.Contains(text, demoTotal) || answer.StructuredContent != nil {
		t.Errorf("pull_result answered %q, an error %t, with %v", text, answer.IsError, answer.StructuredContent)
	}

	repository.Reviews = []map[string]any{review(31, approver, "APPROVED", headCommit, approvedAt)}
	before := len(repository.Checks)
	if code, stderr := approve(t, reviewEventJSON("submitted", approver, headCommit)); code != 0 || len(repository.Checks) != before || !strings.Contains(stderr, "costroid: not posted: "+refusal) {
		t.Errorf("approve: exit %d, %d checks after %d: %s", code, len(repository.Checks), before, stderr)
	}
}

// TestPolicyLeavesARecordingsObjectOutOfAHistoryFile gives costroid policy a
// file of check runs' objects in which one is the object of the demo's
// recorded run. As a preview prints it, the object names no check run, and
// the file is refused at its line, as any object that names none is. With a
// check run's id written in, as a job would have named it, --history leaves
// it out of the pull request's total, which is the earlier run's and this
// run's alone, and --baseline leaves the baseline out with the warning the
// report prints.
func TestPolicyLeavesARecordingsObjectOutOfAHistoryFile(t *testing.T) {
	clearCI(t)
	recording := recordingObject(t)
	dir := t.TempDir()
	earlier := earlierReports(t, 400, 10)
	budget := filepath.Join(dir, "budget.yml")
	writeFile(t, budget, "policy:\n  pr_budget_usd: \"5\"\n")
	printed := writeObjects(t, filepath.Join(dir, "printed.jsonl"), append(slices.Clone(earlier), recording))
	code, stdout, stderr := execute(t, "policy", "--rows", realRows, "--config", budget, "--history", printed)
	if code != exitFailure || stdout != "" || !strings.HasPrefix(stderr, "costroid: --history line 11: the result object names no check run\n") {
		t.Errorf("the object as printed: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	named := strings.Replace(recording, "{\n", "{\n  \"check_run_id\": 410,\n", 1)
	posted := writeObjects(t, filepath.Join(dir, "posted.jsonl"), append(slices.Clone(earlier), named))
	_, with, stderr := execute(t, "policy", "--rows", realRows, "--config", budget, "--history", posted)
	_, without, _ := execute(t, "policy", "--rows", realRows, "--config", budget, "--history", writeObjects(t, filepath.Join(dir, "earlier.jsonl"), earlier))
	if with != without || !strings.Contains(with, "this pull request's runs cost USD 0.011619725 at list") || stderr != "" {
		t.Errorf("--history beside a recording's object prints\n%s\nand without it\n%s\nstderr %q", with, without, stderr)
	}
	increase := filepath.Join(dir, "increase.yml")
	writeFile(t, increase, "policy:\n  max_increase_usd: \"0.01\"\n")
	_, stdout, stderr = execute(t, "policy", "--rows", realRows, "--config", increase, "--baseline", posted)
	if warning := "costroid: warning: the baseline is left out: history: 1 costroid check run on " + baselineFileCommit + " holds no result object this release reads\n"; stderr != warning || !strings.Contains(stdout, "Not decided: the increase over baseline could not be checked.") {
		t.Errorf("--baseline beside a recording's object: stderr %q, stdout:\n%s", stderr, stdout)
	}
}

// TestPolicyRefusesAHistoryOrABaselineBesideTheDemosRows gives costroid
// policy the demo's recorded run beside --history, beside --baseline and
// beside both. Each reads this run among a pull request's runs or a base
// branch's, and a recording is neither, so the command line is wrong: the
// command exits 2, prints no verdict, and says which flag to leave out and
// why, naming the file. The same rows without their mark are a run's own, and
// the same command line gives its verdict on them.
func TestPolicyRefusesAHistoryOrABaselineBesideTheDemosRows(t *testing.T) {
	clearCI(t)
	dir := t.TempDir()
	rows, own := demoOut(t), filepath.Join(dir, "own.jsonl")
	writeFile(t, own, demoRows)
	budget := filepath.Join(dir, "budget.yml")
	writeFile(t, budget, "policy:\n  pr_budget_usd: \"5\"\n")
	earlier := writeObjects(t, filepath.Join(dir, "earlier.jsonl"), earlierReports(t, 400, 10))
	history := "costroid: --history adds this run to a pull request's earlier runs, and " + rows + " holds the demo's recorded run, which no pull request spent: leave --history out\n"
	baseline := "costroid: --baseline holds this run to the base branch's runs, and " + rows + " holds the demo's recorded run, which is no run of this repository: leave --baseline out\n"
	for name, refused := range map[string]struct {
		flags []string
		says  string
	}{
		"--history":  {[]string{"--history", earlier}, history},
		"--baseline": {[]string{"--baseline", earlier}, baseline},
		"both":       {[]string{"--history", earlier, "--baseline", earlier}, history},
	} {
		for _, form := range [][]string{nil, {"--json"}} {
			args := slices.Concat([]string{"policy", "--rows", rows, "--config", budget}, refused.flags, form)
			if code, stdout, stderr := execute(t, args...); code != exitUsage || stdout != "" || stderr != refused.says+seeUsage("policy") {
				t.Errorf("%s %v: exit %d, stdout %q, stderr %q", name, form, code, stdout, stderr)
			}
			args[2] = own
			if code, stdout, stderr := execute(t, args...); code != 0 || stdout == "" || stderr != "" {
				t.Errorf("%s %v, a run's own rows: exit %d, stdout %q, stderr %q", name, form, code, stdout, stderr)
			}
		}
	}
}
