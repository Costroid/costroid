package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/scm/scmtest"
)

// gitLabProject is a private project whose costroid.yml on main is config.
func gitLabProject(t *testing.T, config string) *scmtest.GitLab {
	t.Helper()
	stub := gitLabEnvironment(t)
	stub.Visibility = "private"
	stub.Branches["main"] = baseCommit
	t.Setenv("CI_MERGE_REQUEST_TARGET_BRANCH_NAME", "main")
	stub.Files[baseCommit] = map[string]string{configFile: config}
	return stub
}

// reportsNote runs costroid report on a merge request with made rows, as the
// template's job does with the gate on, and returns the verdict's results by
// rule beside the note it left.
func reportsNote(t *testing.T, stub *scmtest.GitLab, number int, name, usd string, exit int) (map[string]policy.Result, string) {
	t.Helper()
	t.Setenv("CI_MERGE_REQUEST_IID", strconv.Itoa(number))
	if !slices.ContainsFunc(stub.Merges, func(m scmtest.MergeRequest) bool { return m.Number == number }) {
		stub.Merges = append(stub.Merges, scmtest.MergeRequest{Number: number, State: "opened", Head: monthHead(number), UpdatedAt: time.Now()})
	}
	code, stdout, stderr := execute(t, "report", "--json", "--exit-on-verdict", "--rows", madeRows(t, name, usd))
	var block comment.Block
	if err := json.Unmarshal([]byte(stdout), &block); err != nil || block.Policy == nil {
		t.Fatalf("the report states no verdict: %v\n%s%s", err, stdout, stderr)
	}
	validateResult(t, stdout)
	if code != exit {
		t.Errorf("merge request %d: exit %d, want %d: %s", number, code, exit, stderr)
	}
	results := map[string]policy.Result{}
	for _, result := range block.Policy.Results {
		results[result.Rule] = result
	}
	for _, note := range stub.Notes {
		if note.Request == number {
			return results, note.Body
		}
	}
	t.Fatalf("no note on merge request %d: %s", number, stderr)
	return nil, ""
}

func merges(stub *scmtest.GitLab, number int) {
	at := slices.IndexFunc(stub.Merges, func(m scmtest.MergeRequest) bool { return m.Number == number })
	stub.Merges[at].State, stub.Merges[at].MergedAt = "merged", time.Now()
}

// lastMonth dates a run that a note lists in the month before.
func lastMonth(t *testing.T, stub *scmtest.GitLab) {
	t.Helper()
	now := time.Now().UTC()
	before := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Add(-time.Second)
	note := &stub.Notes[len(stub.Notes)-1]
	head, listed, found := strings.Cut(note.Body, `"at":"`)
	if _, rest, ok := strings.Cut(listed, `"`); found && ok {
		note.Body = head + `"at":"` + before.Format(time.RFC3339) + `"` + rest
		return
	}
	t.Fatalf("the note lists no run:\n%s", note.Body)
}

// TestTheFourthRunOfAMonthOnGitLab is the month of
// TestTheFourthRunOfAMonthIsHeldToTheMonthlyBudget on a project of GitLab, where
// the notes alone say what earlier runs cost.
func TestTheFourthRunOfAMonthOnGitLab(t *testing.T) {
	for usd, want := range map[string]struct {
		result policy.Result
		exit   int
		said   string
	}{
		"1.50": {policy.Result{Outcome: policy.Fail, Reason: policy.ReasonOverLimit, CostUSD: "7.5"}, 1, "over the USD 7.00 monthly budget"},
		"0.50": {policy.Result{Outcome: policy.Unproven, Reason: policy.ReasonUnverifiedRows, CostUSD: "6.5"}, 3, "of the USD 7.00 monthly budget"},
	} {
		t.Run(usd, func(t *testing.T) {
			stub := gitLabProject(t, monthConfig)
			for number := 11; number <= 13; number++ {
				reportsNote(t, stub, number, fmt.Sprint("before-", number), "2.00", 3)
				lastMonth(t, stub)
				reportsNote(t, stub, number, fmt.Sprint("now-", number), "2.00", 3)
				merges(stub, number)
			}
			results, note := reportsNote(t, stub, 14, "fourth", usd, want.exit)
			got := results[policy.RuleMonthlyBudget]
			if got.Outcome != want.result.Outcome || got.Reason != want.result.Reason || got.CostUSD != want.result.CostUSD || got.InPart {
				t.Errorf("the rule answers %+v, want %+v", got, want.result)
			}
			if !strings.Contains(note, "this month's runs on merge requests (UTC)") || !strings.Contains(note, want.said) {
				t.Errorf("the note says\n%s", note)
			}
			if len(stub.Notes) != 4 {
				t.Errorf("the project holds %d notes, want one on each merge request", len(stub.Notes))
			}
		})
	}
}

// TestTheBudgetOfAMergeRequestAddsItsRuns runs an agent three times on one merge
// request. The note is written again each time and still knows every run.
func TestTheBudgetOfAMergeRequestAddsItsRuns(t *testing.T) {
	stub := gitLabProject(t, "policy:\n  pr_budget_usd: 5\n  enforce: true\n")
	for run, want := range []struct {
		usd, cost string
		outcome   string
		exit      int
	}{
		{"2.00", "2", policy.Unproven, 3},
		{"2.00", "4", policy.Unproven, 3},
		{"1.50", "5.5", policy.Fail, 1},
	} {
		results, note := reportsNote(t, stub, 11, fmt.Sprint("run-", run), want.usd, want.exit)
		if got := results[policy.RulePullRequestBudget]; got.Outcome != want.outcome || got.CostUSD != want.cost {
			t.Errorf("run %d: the rule answers %+v, want %s at %s", run, got, want.outcome, want.cost)
		}
		if said := fmt.Sprintf("from %d report", run+1); !strings.Contains(note, "Across this merge request: ") || !strings.Contains(note, said) {
			t.Errorf("run %d: no %q in\n%s", run, said, note)
		}
	}
}

// TestARunOnGitLabIsHeldToEarlierRuns has twenty merged merge requests of USD
// 0.50 each, which the median rules and the P95 rule read.
func TestARunOnGitLabIsHeldToEarlierRuns(t *testing.T) {
	stub := gitLabProject(t, "policy:\n  max_increase_usd: 1\n  max_increase_percent: 100\n  max_p95_factor: 2\n  enforce: true\n")
	rules := []string{policy.RuleRunIncrease, policy.RuleRunIncreasePercent, policy.RuleRunP95}
	for number := 11; number <= 30; number++ {
		results, _ := reportsNote(t, stub, number, fmt.Sprint("run-", number), "0.50", 3)
		if got := results[policy.RuleRunIncrease]; number == 11 && got.Reason != policy.ReasonNoBaseline {
			t.Errorf("with no earlier run the rule answers %+v", got)
		}
		merges(stub, number)
	}
	results, _ := reportsNote(t, stub, 31, "dear", "2.00", 1)
	for _, rule := range rules {
		if got := results[rule]; got.Outcome != policy.Fail || got.Reason != policy.ReasonOverBaseline {
			t.Errorf("%s answers %+v to a run of four times the others", rule, got)
		}
	}
	results, _ = reportsNote(t, stub, 32, "usual", "0.50", 3)
	for _, rule := range rules {
		if got := results[rule]; got.Outcome != policy.Unproven || got.Reason != policy.ReasonUnverifiedRows {
			t.Errorf("%s answers %+v to a run like the others", rule, got)
		}
	}
}

// TestAProjectThatHidesAmountsListsNoRun keeps the list, which states every
// amount, out of a note that states none.
func TestAProjectThatHidesAmountsListsNoRun(t *testing.T) {
	stub := gitLabProject(t, "policy:\n  monthly_budget_usd: 1\n  pr_budget_usd: 1\n  enforce: true\n"+showCostOff)
	stub.Visibility = "public"
	results, note := reportsNote(t, stub, 11, "hidden", "2.00", 3)
	if strings.Contains(note, "costroid:runs") || strings.Contains(note, "2.00") {
		t.Errorf("the note states an amount:\n%s", note)
	}
	if results[policy.RuleMonthlyBudget].Reason != policy.ReasonNoMonth || results[policy.RulePullRequestBudget].Reason != policy.ReasonNoLifetime {
		t.Errorf("the rules answer %+v", results)
	}
}

// TestANoteThatCannotBeReadIsNeverWithinTheMonth breaks one note's list, and then
// has GitLab refuse the list of merge requests. The report still writes its
// note, and never lets the run through as within the budget.
func TestANoteThatCannotBeReadIsNeverWithinTheMonth(t *testing.T) {
	stub := gitLabProject(t, monthConfig)
	reportsNote(t, stub, 11, "first", "2.00", 3)
	stub.Notes[0].Body = strings.Replace(stub.Notes[0].Body, `"v":1`, `"v":9`, 1)
	results, note := reportsNote(t, stub, 12, "second", "0.50", 3)
	if got := results[policy.RuleMonthlyBudget]; got.Reason != policy.ReasonMonthInPart || !got.InPart || got.CostUSD != "0.5" {
		t.Errorf("with a list unread the rule answers %+v", got)
	}
	if !strings.Contains(note, `<!-- costroid:runs {"v":1,`) {
		t.Errorf("the note lists no run:\n%s", note)
	}
	stub.ListFails = 500
	results, _ = reportsNote(t, stub, 13, "third", "0.50", 3)
	if got := results[policy.RuleMonthlyBudget]; got.Reason != policy.ReasonNoMonth || got.CostUSD != "" {
		t.Errorf("with the list of merge requests refused the rule answers %+v", got)
	}
}
