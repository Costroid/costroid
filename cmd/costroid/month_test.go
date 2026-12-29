package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// monthConfig holds a month's runs to USD 7.00, with no warn-only period.
const monthConfig = "policy:\n  monthly_budget_usd: 7\n  enforce: true\n"

// madeRows writes the rows of a made run whose output tokens cost usd: the
// recorded run's output row, with its quantity and its amounts replaced.
func madeRows(t *testing.T, name, usd string) string {
	t.Helper()
	row := map[string]any{}
	for line := range strings.SplitSeq(readFile(t, realRows), "\n") {
		if strings.Contains(line, `"SkuMeter":"output"`) {
			if err := json.Unmarshal([]byte(line), &row); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	tokens := map[string]string{"0.50": "1000000", "1.50": "3000000", "2.00": "4000000"}[usd]
	if tokens == "" || row["ListUnitPrice"] != "0.5" {
		t.Fatalf("no made run costs USD %s at %v per million tokens", usd, row["ListUnitPrice"])
	}
	row["ConsumedQuantity"], row["PricingQuantity"], row["ListCost"], row["ContractedCost"] = tokens, strings.TrimSuffix(tokens, "000000"), usd, usd
	row["x_CostroidRowId"] = fmt.Sprintf("%064x", []byte(name))
	line, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name+".jsonl")
	writeFile(t, path, string(line)+"\n")
	return path
}

func monthHead(number int) string { return fmt.Sprintf("%040x", 0xabc000+number) }

// reportsOn runs costroid report on a pull request with made rows, as the
// workflow of that pull request does, and returns the object it posts.
func reportsOn(t *testing.T, stub *scmtest.Stub, number int, usd string) (comment.Block, string) {
	t.Helper()
	event := strings.Replace(strings.Replace(pullRequestEventOn("main"), `"number":7`, fmt.Sprintf(`"number":%d`, number), 1), headCommit, monthHead(number), 1)
	path := filepath.Join(t.TempDir(), "event.json")
	writeFile(t, path, event)
	t.Setenv("GITHUB_EVENT_PATH", path)
	t.Setenv("GITHUB_RUN_ID", fmt.Sprint(9000+number))
	t.Setenv("GITHUB_RUN_ATTEMPT", "1")
	if number > len(stub.Pulls) {
		stub.Pulls = append(stub.Pulls, scmtest.Pull{Number: number, State: "open", BaseBranch: "main", HeadRepository: "example/widgets", HeadSHA: monthHead(number), Commits: []string{monthHead(number)}, UpdatedAt: time.Now()})
	}
	posted := len(stub.Checks)
	code, _, stderr := execute(t, "report", "--rows", madeRows(t, fmt.Sprintf("run-%d-%d", number, posted), usd))
	if code != 0 || len(stub.Checks) != posted+1 {
		t.Fatalf("exit %d, %d checks: %s", code, len(stub.Checks), stderr)
	}
	block, err := comment.ParseResult(stub.Checks[posted].Text)
	if err != nil || block.Policy == nil {
		t.Fatalf("the check carries no verdict: %v\n%s", err, stub.Checks[posted].Text)
	}
	if block.Policy.Conclusion != stub.Checks[posted].Conclusion {
		t.Errorf("the check concludes %s, and its object %s", stub.Checks[posted].Conclusion, block.Policy.Conclusion)
	}
	return block, stderr
}

// monthOfThree is a repository whose three merged pull requests each reported
// one run of USD 2.00 this month, and one of USD 2.00 on the last day of the
// month before.
func monthOfThree(t *testing.T, config string) *scmtest.Stub {
	t.Helper()
	stub := reportEnvironment(t, pullRequestEventOn("main"))
	stub.SetPrivate(true)
	now := time.Now().UTC()
	before := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Add(-time.Second)
	for number := 1; number <= 3; number++ {
		reportsOn(t, stub, number, "2.00")
		stub.Checks[len(stub.Checks)-1].StartedAt = before
	}
	stub.Files[configFile] = config
	for number := 1; number <= 3; number++ {
		reportsOn(t, stub, number, "2.00")
		stub.Pulls[number-1].State, stub.Pulls[number-1].MergedAt = "closed", time.Now()
	}
	return stub
}

// TestTheFourthRunOfAMonthIsHeldToTheMonthlyBudget has three merged pull
// requests of USD 2.00 each this month and a budget of USD 7.00. A fourth run of
// USD 1.50 fails and one of USD 0.50 does not: its check is neutral, because the
// jobs' own figures never pass a rule. What the month before cost counts for
// nothing.
func TestTheFourthRunOfAMonthIsHeldToTheMonthlyBudget(t *testing.T) {
	for usd, want := range map[string]policy.Result{
		"1.50": {Rule: policy.RuleMonthlyBudget, Outcome: policy.Fail, Reason: policy.ReasonOverLimit, LimitUSD: "7", CostUSD: "7.5"},
		"0.50": {Rule: policy.RuleMonthlyBudget, Outcome: policy.Unproven, Reason: policy.ReasonUnverifiedRows, LimitUSD: "7", CostUSD: "6.5"},
	} {
		t.Run(usd, func(t *testing.T) {
			stub := monthOfThree(t, monthConfig)
			block, stderr := reportsOn(t, stub, 4, usd)
			if !reflect.DeepEqual(block.Policy.Results, []policy.Result{want}) || strings.Contains(stderr, "the month's total") {
				t.Errorf("the rule answers %+v, want %+v: %s", block.Policy.Results, want, stderr)
			}
			conclusion, said := policy.Neutral, "of the USD 7.00 monthly budget"
			if want.Outcome == policy.Fail {
				conclusion, said = policy.Failure, "over the USD 7.00 monthly budget"
			}
			body := stub.Comments[len(stub.Comments)-1].Body
			if block.Policy.Conclusion != conclusion || !strings.Contains(body, "this month's runs on pull requests (UTC)") || !strings.Contains(body, said) {
				t.Errorf("the check concludes %s, and the comment says\n%s", block.Policy.Conclusion, body)
			}
		})
	}
}

// TestAMonthThatCannotBeReadNeverPasses makes a check run of the month one
// nobody can read, and then has GitHub refuse the whole month. A run within the
// budget is never let through as one that kept it, a run over it still fails,
// and the check says what it could not read.
func TestAMonthThatCannotBeReadNeverPasses(t *testing.T) {
	stub := monthOfThree(t, monthConfig)
	stub.Checks[4].Text = "no object"
	block, _ := reportsOn(t, stub, 4, "0.50")
	if got := block.Policy.Results[0]; got.Outcome != policy.Unproven || got.Reason != policy.ReasonMonthInPart || !got.InPart || got.CostUSD != "4.5" || block.Policy.Conclusion != policy.Neutral {
		t.Errorf("with one check run unread the rule answers %+v", got)
	}

	refused := monthOfThree(t, monthConfig)
	refused.PullsRefused = func(int) bool { return true }
	block, stderr := reportsOn(t, refused, 4, "0.50")
	if got := block.Policy.Results[0]; got.Outcome != policy.Unproven || got.Reason != policy.ReasonNoMonth || got.CostUSD != "" || block.Month != nil || block.Policy.Conclusion != policy.Neutral {
		t.Errorf("with no check run read the rule answers %+v", got)
	}
	if !strings.Contains(stderr, "costroid: warning: the month's total is missing or read in part: ") {
		t.Errorf("stderr does not say why: %s", stderr)
	}

	refused = monthOfThree(t, monthConfig)
	refused.Fail["POST /graphql"] = http.StatusForbidden
	if block, _ := reportsOn(t, refused, 4, "2.00"); block.Policy.Results[0].Reason != policy.ReasonNoMonth || block.Policy.Conclusion != policy.Neutral {
		t.Errorf("without the list the rule answers %+v", block.Policy.Results[0])
	}

	over := monthOfThree(t, monthConfig)
	over.Checks[3].Text = "no object"
	if block, _ := reportsOn(t, over, 4, "2.00"); block.Policy.Results[0].CostUSD != "6" || block.Policy.Conclusion != policy.Neutral {
		t.Errorf("under the budget in part: %+v", block.Policy.Results[0])
	}
	over.Files[configFile] = strings.Replace(monthConfig, "7", "5", 1)
	if block, _ := reportsOn(t, over, 5, "0.50"); block.Policy.Results[0].Outcome != policy.Fail || !block.Policy.Results[0].InPart || block.Policy.Conclusion != policy.Failure {
		t.Errorf("over the budget in part: %+v", block.Policy.Results[0])
	}
}

// TestABudgetRaisedAboveAWrongTotalStopsTheFailures forges the month's total in
// one check run. Every later run fails on it, because the largest kept total
// stands, until the budget on the base branch is above it.
func TestABudgetRaisedAboveAWrongTotalStopsTheFailures(t *testing.T) {
	stub := monthOfThree(t, monthConfig)
	forged := regexp.MustCompile(`("month": \{[^}]*"list_cost_usd": )"[0-9.]+"`).ReplaceAllString(stub.Checks[5].Text, `${1}"900"`)
	if forged == stub.Checks[5].Text {
		t.Fatalf("the check run keeps no month:\n%s", forged)
	}
	stub.Checks[5].Text = forged

	block, _ := reportsOn(t, stub, 4, "0.50")
	if got := block.Policy.Results[0]; got.Outcome != policy.Fail || got.Reason != policy.ReasonOverLimit || block.Policy.Conclusion != policy.Failure {
		t.Fatalf("over a forged total the rule answers %+v", got)
	}
	stub.Files[configFile] = strings.Replace(monthConfig, ": 7", ": 1000", 1)
	block, _ = reportsOn(t, stub, 5, "0.50")
	if got := block.Policy.Results[0]; got.Outcome != policy.Unproven || got.Reason != policy.ReasonUnverifiedRows || block.Policy.Conclusion != policy.Neutral {
		t.Errorf("under a budget above the forged total the rule answers %+v", got)
	}
}

// TestARepositoryThatHidesAmountsKeepsNoMonth reports on a public repository
// that shows no cost. The rule is still held to the month, and neither the
// check's object nor the comment states what the month cost.
func TestARepositoryThatHidesAmountsKeepsNoMonth(t *testing.T) {
	stub := monthOfThree(t, monthConfig+"comment:\n  show_cost: false\n")
	stub.SetPrivate(false)
	block, _ := reportsOn(t, stub, 4, "1.50")
	if got := block.Policy.Results[0]; got.Outcome != policy.Fail || got.CostUSD != "" || block.Month != nil {
		t.Errorf("the rule answers %+v, and the object keeps %+v", got, block.Month)
	}
	if shown := stub.Checks[len(stub.Checks)-1].Text + stub.Comments[len(stub.Comments)-1].Body; strings.Contains(shown, "7.5") {
		t.Errorf("the month's total is out in the open:\n%s", shown)
	}
}

// TestNoMonthIsReadWithoutTheRule asks GitHub for no pull request's month where
// no monthly budget is set.
func TestNoMonthIsReadWithoutTheRule(t *testing.T) {
	stub := monthOfThree(t, "policy:\n  run_budget_usd: 5\n")
	stub.PullsRefused = func(int) bool { t.Error("the month was read"); return false }
	if block, _ := reportsOn(t, stub, 4, "1.50"); block.Month != nil {
		t.Errorf("the object keeps %+v", block.Month)
	}
}

// TestPolicyReadsTheMonthFromAFile gives costroid policy the objects that the
// month's reports posted. It answers as the report does.
func TestPolicyReadsTheMonthFromAFile(t *testing.T) {
	stub := monthOfThree(t, monthConfig)
	var objects []string
	for _, check := range stub.Checks[3:] {
		var line strings.Builder
		if err := json.NewEncoder(&line).Encode(json.RawMessage(strings.TrimSuffix(strings.TrimPrefix(check.Text, "```json\n"), "\n```"))); err != nil {
			t.Fatal(err)
		}
		objects = append(objects, strings.TrimSpace(line.String()))
	}
	directory := t.TempDir()
	month, config := filepath.Join(directory, "month.jsonl"), filepath.Join(directory, configFile)
	writeFile(t, month, strings.Join(objects, "\n")+"\n")
	writeFile(t, config, monthConfig)
	for usd, want := range map[string]struct {
		code int
		cost string
	}{"1.50": {exitRejected, "7.5"}, "0.50": {0, "6.5"}} {
		code, stdout, stderr := execute(t, "policy", "--rows", madeRows(t, "own", usd), "--config", config, "--month", month, "--json")
		var verdict policy.Verdict
		if err := json.Unmarshal([]byte(stdout), &verdict); err != nil {
			t.Fatalf("%v: %s%s", err, stdout, stderr)
		}
		if code != want.code || len(verdict.Results) != 1 || verdict.Results[0].CostUSD != want.cost {
			t.Errorf("USD %s: exit %d, %+v: %s", usd, code, verdict.Results, stderr)
		}
	}
	code, stdout, stderr := execute(t, "policy", "--rows", madeRows(t, "own", "0.50"), "--config", config)
	if code != 0 || !strings.Contains(stdout, "Monthly budget: this check read no total for this month's runs on pull requests (UTC), so the rule did not run.") {
		t.Errorf("without --month: exit %d: %s%s", code, stdout, stderr)
	}
	if err := os.WriteFile(month, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := execute(t, "policy", "--rows", madeRows(t, "own", "0.50"), "--config", config, "--month", month); code != exitFailure || !strings.Contains(stderr, "--month line 1: the result object names no check run") {
		t.Errorf("an object that names no check run: exit %d: %s", code, stderr)
	}
	recording := filepath.Join(directory, "demo.jsonl")
	if code, _, stderr := execute(t, "demo", "--out", recording); code != 0 {
		t.Fatalf("demo: exit %d: %s", code, stderr)
	}
	if code, _, stderr := execute(t, "policy", "--rows", recording, "--config", config, "--month", month); code != exitUsage || !strings.Contains(stderr, "leave --month out") {
		t.Errorf("beside a recording: exit %d: %s", code, stderr)
	}
}
