package comment

import (
	"testing"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// TestPlanWithinNeedsAWholePlanAndNothingElseUnproven starts from a plan
// within both limits by the job's own figures and takes one thing from it at
// a time.
func TestPlanWithinNeedsAWholePlanAndNothingElseUnproven(t *testing.T) {
	within := func(rule string) policy.Result {
		return policy.Result{Rule: rule, Outcome: policy.Unproven, Reason: policy.ReasonUnverifiedRows, LimitCurrency: "USD"}
	}
	budget, increase := within(policy.RuleInfrastructureBudget), within(policy.RuleInfrastructureIncrease)
	priced := map[string]int{"complete": 1}
	limited := func(results ...policy.Result) func(*Input) {
		return func(i *Input) { i.Verdict.Results = results }
	}
	stated := func(change func(*StatedNotes)) func(*Input) {
		return func(i *Input) { change(&i.Ledger.Infrastructure.Figures[0].Stated) }
	}
	for name, c := range map[string]struct {
		changes []func(*Input)
		want    bool
	}{
		"within both limits":       {nil, true},
		"within the budget":        {[]func(*Input){limited(budget)}, true},
		"within the increase":      {[]func(*Input){limited(increase)}, true},
		"parts wait for their use": {[]func(*Input){stated(func(s *StatedNotes) { s.LeftOut = 4 })}, true},
		"prices not yet stale":     {[]func(*Input){stated(func(s *StatedNotes) { s.PricesAge = focusfile.Stale })}, true},
		"an unchanged resource has no price, under the increase": {[]func(*Input){limited(increase), stated(func(s *StatedNotes) { s.Unmatched = 1 })}, true},
		"another estimator counts a resource with no price":      {[]func(*Input){limited(budget), stated(func(s *StatedNotes) { s.Unmatched = 1 })}, true},
		"a part of a priced resource has no price": {[]func(*Input){limited(budget), stated(func(s *StatedNotes) { s.Qualities = priced }), func(i *Input) {
			i.EstimateNote = &focusfile.EstimateNote{NoteParts: focusfile.NoteParts{NoPriceMore: 1}}
		}}, true},

		"no limit":              {[]func(*Input){limited()}, false},
		"no verdict":            {[]func(*Input){func(i *Input) { i.Verdict = nil }}, false},
		"an agent's run":        {[]func(*Input){func(i *Input) { i.State, i.Reason = Reported, "" }}, false},
		"the agent was skipped": {[]func(*Input){func(i *Input) { i.Reason = AgentSkipped }}, false},
		"a refused rows file":   {[]func(*Input){func(i *Input) { i.State = Unreadable }}, false},
		"the plan failed":       {[]func(*Input){func(i *Input) { i.EstimateNote = &focusfile.EstimateNote{Reason: "plan_failed"} }}, false},
		"another change set changes nothing, under the increase": {[]func(*Input){limited(increase), func(i *Input) { i.EstimateNote = &focusfile.EstimateNote{Reason: "infrastructure_unchanged"} }}, true},
		"another change set changes nothing, under the budget":   {[]func(*Input){limited(budget), func(i *Input) { i.EstimateNote = &focusfile.EstimateNote{Reason: "infrastructure_unchanged"} }}, false},
		"no figure":           {[]func(*Input){func(i *Input) { i.Ledger.Infrastructure.Figures = nil }}, false},
		"a figure not listed": {[]func(*Input){func(i *Input) { i.Ledger.Infrastructure.FiguresOmitted = 1 }}, false},
		"stale prices":        {[]func(*Input){stated(func(s *StatedNotes) { s.PricesAge = focusfile.Stale + 1 })}, false},
		"a changed part has no price, under the increase":      {[]func(*Input){limited(increase), stated(func(s *StatedNotes) { s.Unpriced = 1 })}, false},
		"an unchanged resource has no price, under the budget": {[]func(*Input){limited(budget), stated(func(s *StatedNotes) { s.Unmatched, s.Qualities = 1, priced })}, false},
		"an unchanged part lost its price, under the budget": {[]func(*Input){limited(budget), stated(func(s *StatedNotes) { s.Qualities = priced }), func(i *Input) {
			i.EstimateNote = &focusfile.EstimateNote{NoteParts: focusfile.NoteParts{NoPriceMore: 1, HadPrice: 1}}
		}}, false},
		"part of the resources": {[]func(*Input){limited(budget, policy.Result{Rule: policy.RuleInfrastructureIncrease, Outcome: policy.Unproven, Reason: policy.ReasonPartOnly})}, false},
		"over a limit, held":    {[]func(*Input){limited(budget, policy.Result{Rule: policy.RuleInfrastructureIncrease, Outcome: policy.Warn, Reason: policy.ReasonOverLimit, HeldByWarnOnly: true})}, false},
		"a rule on an agent":    {[]func(*Input){limited(budget, policy.Result{Rule: policy.RuleRunBudget, Outcome: policy.Unproven, Reason: policy.ReasonNoRows})}, false},
		"a pack that warns": {[]func(*Input){func(i *Input) {
			i.Verdict.Pack = &policy.PackRun{Results: []policy.PackResult{{Outcome: policy.PackWarn}}}
		}}, false},
	} {
		input := Input{State: NoRows, Reason: NoAgent, Verdict: &policy.Verdict{Conclusion: policy.Neutral, Results: []policy.Result{budget, increase}}}
		input.Ledger.Infrastructure.Figures = []InfrastructureFigure{{Currency: "USD"}}
		for _, change := range c.changes {
			change(&input)
		}
		if got := input.PlanWithin(); got != c.want {
			t.Errorf("%s: %t, want %t", name, got, c.want)
		}
	}
}
