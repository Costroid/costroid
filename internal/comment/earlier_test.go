package comment

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/reason"
)

// earlierCheck is the check run that an earlier report on the commit posted.
const earlierCheck int64 = 88001

// saidBefore is what a report's check run says to a later run on its commit.
func saidBefore(t *testing.T, report Input) Earlier {
	t.Helper()
	object, err := Result(report)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ParseResult(fenced(object))
	if err != nil {
		t.Fatal(err)
	}
	said, _ := block.Estimated(earlierCheck)
	said.Clusters, said.Asked = block.Asked(earlierCheck)
	said.Failed, said.FailedRules = block.Failure(earlierCheck)
	return said
}

// earlierStates are the reports of a run that a comment started on a commit
// that a push had reported: with an estimate within and over the limit, and
// with a run over its budget.
func earlierStates(t *testing.T) map[string]Input {
	t.Helper()
	increase := func(amount string) string {
		return "policy:\n  infrastructure_increase:\n    amount: \"" + amount + "\"\n    currency: USD\n"
	}
	keeps := func(run, before Input) Input {
		note := focusfile.NotAvailableFor(focusfile.DefaultSource, focusfile.ReasonNoFile)
		run.EstimateNote = &note
		return run.WithEarlier(saidBefore(t, before))
	}
	within := withVerdict(t, goldenVerdict(t, increase("200")+"  run_budget_usd: \"5\"\n", policy.Unverified, afterPeriod))
	over := withVerdict(t, goldenVerdict(t, increase("40"), policy.Unverified, afterPeriod))
	lines := hcpEstimateLines(t, "USD")
	cheap := withVerdict(t, goldenVerdict(t, underBudget, policy.Unverified, afterPeriod))
	failed := saidBefore(t, withVerdict(t, goldenVerdict(t, overBudget, policy.Unverified, afterPeriod)))
	states := map[string]Input{
		"keeps-an-estimate":             keeps(within, increaseInput(t, lines, "200", afterPeriod)),
		"keeps-an-estimate-over":        keeps(over, increaseInput(t, lines, "40", afterPeriod)),
		"keeps-an-estimate-and-failure": cheap.WithEarlier(Earlier{Failed: earlierCheck - 1, FailedRules: failed.FailedRules, Estimated: earlierCheck, Estimates: saidBefore(t, increaseInput(t, lines, "200", afterPeriod)).Estimates}),
		"keeps-a-failure":               cheap.WithEarlier(failed),
	}
	approved := states["keeps-a-failure"]
	approved.Approval = &Approval{Approver: "octocat", HeadSHA: sampleHead, At: time.Date(2026, 11, 12, 9, 30, 0, 0, time.UTC)}
	states["keeps-a-failure-approved"] = approved
	empty := emptyRun(reason.NoUsage)
	empty.Verdict = verdictOver(t, policy.Usage{}, underBudget, policy.Unverified, afterPeriod)
	states["keeps-a-failure-with-no-figures"] = empty.WithEarlier(failed)
	for _, name := range []string{"keeps-an-estimate", "keeps-a-failure"} {
		states[name+"-withheld"] = withheld(states[name])
	}
	return states
}

// TestACommentsRunKeepsWhatTheCommitShowed reads the conclusion, the title and
// the words of each state.
func TestACommentsRunKeepsWhatTheCommitShowed(t *testing.T) {
	const (
		estimate = "Infrastructure, estimated: USD 164.27 for 2026-12, as [an earlier report](https://github.com/example/widgets/runs/88001) on the same commit states it."
		failure  = "[An earlier report](https://github.com/example/widgets/runs/88001) on this commit failed on the run budget."
		keeps    = "A run that a comment or a review starts does not clear it."
	)
	states := earlierStates(t)
	for name, c := range map[string]struct {
		concludes, title string
		says, never      []string
	}{
		"keeps-an-estimate":               {policy.Neutral, "Within budget, by the job's own figures: this run cost ", []string{estimate, "Infrastructure increase: "}, []string{"holds no infrastructure estimate", "not available", keeps}},
		"keeps-an-estimate-over":          {policy.Failure, "Over limit: an infrastructure estimate adds USD 45.85 a month for 2026-12, over the USD 40.00 infrastructure increase limit.", []string{estimate}, []string{failure, keeps, "holds no infrastructure estimate"}},
		"keeps-an-estimate-and-failure":   {policy.Failure, "Failed by an earlier report on this commit: this run cost ", []string{estimate, strings.Replace(failure, "88001", "88000", 1)}, nil},
		"keeps-a-failure":                 {policy.Failure, "Failed by an earlier report on this commit: this run cost USD 0.001619725 at list (List-equivalent, not billed). " + keeps, []string{failure, "Run budget: ", "[The approval page]"}, []string{failure + " " + keeps}},
		"keeps-a-failure-approved":        {policy.Neutral, "Failed by an earlier report on this commit, approved by octocat: this run cost USD 0.001619725 at list (List-equivalent, not billed). The approval covers commit 9f2c6e1 and ends with a new push.", []string{failure + " " + keeps, "`octocat` approved commit"}, []string{"[The approval page]"}},
		"keeps-a-failure-with-no-figures": {policy.Failure, "Failed by an earlier report on this commit: this run has no figures. " + keeps, []string{failure, "No figure (no_usage)"}, nil},
		"keeps-an-estimate-withheld":      {policy.Neutral, "Within budget, by the job's own figures: ", []string{"Infrastructure, estimated, in USD for 2026-12, as [an earlier report]"}, []string{"164.27", "45.85"}},
		"keeps-a-failure-withheld":        {policy.Failure, "Failed by an earlier report on this commit: this run was priced at list", []string{failure}, []string{"0.0016"}},
	} {
		input := states[name]
		body, err := Comment(input)
		if err != nil {
			t.Fatal(err)
		}
		if got := input.Conclusion(); got != c.concludes {
			t.Errorf("%s concludes %s, want %s", name, got, c.concludes)
		}
		if title := VerdictSentence(input); !strings.HasPrefix(title, c.title) {
			t.Errorf("%s: the title is %q", name, title)
		}
		people, _, _ := strings.Cut(body, "<summary>Machine")
		for _, want := range c.says {
			if !strings.Contains(people, want) {
				t.Errorf("%s: the comment does not say %q:\n%s", name, want, people)
			}
		}
		for _, never := range c.never {
			if strings.Contains(people, never) {
				t.Errorf("%s: the comment says %q:\n%s", name, never, people)
			}
		}
	}
}

// TestAKeptFailureIsReadAgain reads each report as the next run on the commit
// does, and as an approval does.
func TestAKeptFailureIsReadAgain(t *testing.T) {
	states := earlierStates(t)
	next := saidBefore(t, states["keeps-an-estimate-and-failure"])
	if next.Failed != earlierCheck-1 || next.Estimated != earlierCheck || len(next.Estimates) != 1 {
		t.Errorf("a third run reads %+v, and the first two check runs hold the failure and the estimate", next)
	}
	if again := saidBefore(t, states["keeps-a-failure-approved"]); again.Failed != earlierCheck {
		t.Errorf("an approved failure is read as %+v", again)
	}
	object, err := Result(states["keeps-a-failure"])
	if err != nil {
		t.Fatal(err)
	}
	block, err := ParseResult(fenced(object))
	if err != nil {
		t.Fatal(err)
	}
	approval := states["keeps-a-failure-approved"].Approval
	if got := block.ApprovedConclusion(approval); got != policy.Neutral {
		t.Errorf("an approval concludes %s", got)
	}
	posted, err := Reconclude(block, approval, AmountsShown, earlierCheck)
	if err != nil {
		t.Fatal(err)
	}
	if want := VerdictSentence(states["keeps-a-failure-approved"]); posted.Title != want {
		t.Errorf("approve titles the check %q, and a report %q", posted.Title, want)
	}
}

// TestARefusedArtifactIsAFailureToKeep reads a check that failed with no
// verdict.
func TestARefusedArtifactIsAFailureToKeep(t *testing.T) {
	refused := noFigures(NoRows, NoRowsFile)
	refused.Refused = &RefusedArtifact{Count: 1, Entries: []string{"run.sh"}}
	if said := saidBefore(t, refused); said.Failed != earlierCheck || len(said.FailedRules) != 0 {
		t.Errorf("a refused artifact is read as %+v", said)
	}
}

// TestALimitThePeriodHeldFailsOnceItHasEnded keeps a limit that a report in the
// warn-only period found passed.
func TestALimitThePeriodHeldFailsOnceItHasEnded(t *testing.T) {
	before := saidBefore(t, increaseInput(t, hcpEstimateLines(t, "USD"), "40", insidePeriod))
	if before.Failed != 0 || len(before.Limits) != 1 || !before.Limits[0].HeldByWarnOnly {
		t.Fatalf("the period does not hold the limit: %+v", before)
	}
	const config = "policy:\n  infrastructure_increase:\n    amount: \"40\"\n    currency: USD\n"
	for at, want := range map[time.Time]string{insidePeriod: policy.Neutral, afterPeriod: policy.Failure} {
		if got := withVerdict(t, goldenVerdict(t, config, policy.Unverified, at)).WithEarlier(before).Conclusion(); got != want {
			t.Errorf("at %s the check concludes %s, want %s", at, got, want)
		}
	}
}

// TestAnEstimateOutOfFormIsNotTaken changes one word of an earlier object. A
// job of the repository can post any text as a check run, so no word that a
// report would not write reaches the comment.
func TestAnEstimateOutOfFormIsNotTaken(t *testing.T) {
	object, err := Result(increaseInput(t, hcpEstimateLines(t, "USD"), "40", afterPeriod))
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`"currency": "USD",` + "\n" + `      "charge_period_start"`, `"currency": "[x](https://example.com)",` + "\n" + `      "charge_period_start"`},
		{`"list_cost": "164.27"`, `"list_cost": "[1](https://example.com)"`}, {`"charge_period_end": "2027`, `"charge_period_end": "x2027`},
	} {
		altered := strings.Replace(object, change[0], change[1], 1)
		if altered == object {
			t.Fatalf("the object holds no %q:\n%s", change[0], object)
		}
		block, err := ParseResult(fenced(altered))
		if err != nil {
			t.Fatal(err)
		}
		if said, taken := block.Estimated(earlierCheck); taken {
			t.Errorf("%q is taken: %+v", change[1], said)
		}
	}
	altered := strings.Replace(object, `"limit_amount": "40"`, `"limit_amount": "[40](https://example.com)"`, 1)
	block, err := ParseResult(fenced(altered))
	if err != nil || altered == object {
		t.Fatalf("%v", err)
	}
	if said, _ := block.Estimated(earlierCheck); len(said.Limits) != 0 {
		t.Errorf("a limit out of form is taken: %+v", said.Limits)
	}
}

// TestManyEarlierEstimatesAreCounted names three figures and counts the rest,
// as the section of this run's own does, and says that one was missing.
func TestManyEarlierEstimatesAreCounted(t *testing.T) {
	one := saidBefore(t, increaseInput(t, hcpEstimateLines(t, "USD"), "200", afterPeriod)).Estimates[0]
	estimates := []BlockEstimate{}
	for _, cost := range []string{"1", "2", "3", "4"} {
		one.ListCost = decimal.MustParse(cost).String()
		estimates = append(estimates, one)
	}
	estimates = append(estimates, BlockEstimate{Source: one.Source, Reason: focusfile.ReasonPlanFailed})
	input := withVerdict(t, goldenVerdict(t, underBudget, policy.Unverified, afterPeriod)).WithEarlier(Earlier{Estimated: earlierCheck, Estimates: estimates, EstimatesOmitted: 2})
	lines := input.earlierEstimates(true)
	if len(lines) != 5 || lines[3] != "3 more infrastructure figures are in that report." || !strings.HasPrefix(lines[4], "Another infrastructure estimate was not available there (the plan ended in an error") {
		t.Errorf("the lines are %q", lines)
	}
	if slices.ContainsFunc(lines, func(line string) bool { return strings.Contains(line, "USD 4.00") }) {
		t.Errorf("the fourth figure is named: %q", lines)
	}
}

// TestALinkNeedsTheRunsPage names the check run by its number where the
// environment names no run of GitHub's.
func TestALinkNeedsTheRunsPage(t *testing.T) {
	for page, want := range map[string]string{
		"https://github.com/example/widgets/actions/runs/1": "[report](https://github.com/example/widgets/runs/88001)",
		"":                                     "report (check run 88001)",
		"https://ci.example.com/build/4":       "report (check run 88001)",
		"https://github.com/a)/actions/runs/1": "report (check run 88001)",
	} {
		if got := (Input{RunURL: page}).checkLink("report", earlierCheck); got != want {
			t.Errorf("%q links as %q, want %q", page, got, want)
		}
	}
}

// TestWhatAReportTakesIsWrittenAsV025 holds each object to the copied schema,
// reads it and writes it again byte for byte. An object that says it is older is
// refused, and so is a 0.25 object that takes nothing.
func TestWhatAReportTakesIsWrittenAsV025(t *testing.T) {
	schema := compileSchemaFile(t, resultV025SchemaPath)
	for name, input := range earlierStates(t) {
		input = whole(input)
		for copied, object := range copies(t, input) {
			var block Block
			if err := json.Unmarshal([]byte(object), &block); err != nil {
				t.Fatal(err)
			}
			if err := resultSchemaErrors(schema, object); err != nil || block.Schema != schemaV025 {
				t.Errorf("%s, %s: written as %s, which breaks result/v0.25: %v\n%s", name, copied, block.Schema, err, object)
			}
		}
		object, err := Result(input)
		if err != nil {
			t.Fatal(err)
		}
		block, err := ParseResult(fenced(object))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if again, err := block.encode(); err != nil || again != object {
			t.Errorf("%s: written again as\n%s\nwant\n%s (%v)", name, again, object, err)
		}
		older := strings.Replace(object, `"`+schemaV025+`"`, `"`+schemaV024+`"`, 1)
		if _, err := ParseResult(fenced(older)); err == nil || !strings.Contains(err.Error(), "the field earlier, which only costroid.result/0.25 defines") {
			t.Errorf("%s, stated as 0.24: %v", name, err)
		}
	}
	object, err := Result(goldenStates(t)["neutral-shown"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseResult(fenced(strings.Replace(object, `"`+schemaV09+`"`, `"`+schemaV025+`"`, 1))); err == nil || !strings.Contains(err.Error(), "holds nothing only costroid.result/0.25 defines") {
		t.Errorf("an object that takes nothing, stated as 0.25: %v", err)
	}
}
