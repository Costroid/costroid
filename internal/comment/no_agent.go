package comment

import (
	"fmt"
	"slices"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// infrastructureRules are the rules that read an infrastructure estimate, the
// only ones with something to read where a workflow runs no agent.
var infrastructureRules = []string{policy.RuleInfrastructureBudget, policy.RuleInfrastructureIncrease}

// infrastructureDeciding is the infrastructure rule's result a report with no
// agent names first: the one that decides among them.
func infrastructureDeciding(verdict *policy.Verdict) (policy.Result, bool) {
	if verdict == nil {
		return policy.Result{}, false
	}
	held := *verdict
	held.Results = slices.DeleteFunc(slices.Clone(verdict.Results), func(result policy.Result) bool {
		return !slices.Contains(infrastructureRules, result.Rule)
	})
	return deciding(&held)
}

// standsWithin reports an infrastructure rule that found no estimate over its
// amount, whoever vouched for the rows.
func standsWithin(result policy.Result) bool {
	return result.Outcome == policy.Pass || result.Reason == policy.ReasonUnverifiedRows
}

// estimateMissing says why an estimate the workflow named is not among those
// an infrastructure rule was held to, so that no report takes the others for
// the whole. It is empty when none is missing. A change set that changes
// nothing adds nothing, so it is missing from a budget for the month and not
// from a limit on the increase.
func (b Block) estimateMissing(rule string) string {
	if !slices.Contains(infrastructureRules, rule) {
		return ""
	}
	for _, estimate := range b.Estimates {
		if estimate.Reason == "" || estimate.Reason == focusfile.ReasonUnchanged && rule == policy.RuleInfrastructureIncrease {
			continue
		}
		return focusfile.EstimateNote{Reason: estimate.Reason}.Sentence()
	}
	return ""
}

// noAgent is the sentence for a workflow that runs no agent, when no rule is
// broken: the infrastructure rule the estimate stands within, else the
// estimate itself with what the change moves, else what the change asks of a
// Kubernetes cluster, else why there is no estimate.
func (b telling) noAgent(said cut) string {
	withheld := b.Amounts != amountsShown
	if decided, ruled := infrastructureDeciding(b.Policy); ruled && standsWithin(decided) {
		return b.keptClaim(decided, said).text(said, withheld)
	}
	var figures []BlockEstimate
	missing := "the job that prices the plan left no estimate, and its log says why"
	for _, estimate := range b.Estimates {
		if estimate.Reason == "" {
			figures = append(figures, estimate)
		} else {
			missing = focusfile.EstimateNote{Reason: estimate.Reason}.Sentence()
		}
	}
	// An estimate that found nothing to price says less than what the change
	// asks for. The section on the estimate states it.
	if b.cluster != "" && !slices.ContainsFunc(b.Estimates, func(estimate BlockEstimate) bool { return estimate.Reason != focusfile.ReasonNothingPriced }) {
		return b.cluster
	}
	if len(figures) == 0 {
		return "No infrastructure estimate: " + missing + "."
	}
	first := figures[0]
	figure := ": " + Money(first.Currency, first.ListCost)
	if withheld {
		figure = " in " + first.Currency
	}
	if month, one := first.month(); one {
		figure += " for " + month.String()
	}
	figure += aside(first.Covers)
	if more := len(figures) - 1 + b.EstimatesOmitted; more > 0 {
		figure += fmt.Sprintf(", and %d more %s", more, plural(more, "figure", "figures"))
	}
	text := "Infrastructure, estimated" + figure + "."
	if said.closing && b.moves != "" {
		text += " " + b.moves
	}
	if withheld {
		text += " Amounts are withheld here."
	}
	return text
}

// titled reports a verdict sentence that states the report's one
// infrastructure figure and what the change moves, so no line under it says
// them again.
func (i Input) titled() bool {
	if i.Reason != NoAgent || i.Amounts != AmountsShown || len(i.Ledger.Infrastructure.Figures) != 1 || i.Ledger.Infrastructure.FiguresOmitted > 0 {
		return false
	}
	if decided, ruled := deciding(i.Verdict); ruled && broken(decided) {
		return false
	}
	if _, packDecides := packDeciding(i.Verdict, i.State); packDecides {
		return false
	}
	decided, ruled := infrastructureDeciding(i.Verdict)
	return !ruled || !standsWithin(decided)
}

// noAgentRules says why no rule on an agent's run has a result of its own.
const noAgentRules = "The workflow runs no agent, so no rule on an agent's run was checked."

// agentRuleUnread reports a result of a rule that reads an agent's run, in a
// report with no agent, that found nothing to read.
func (i Input) agentRuleUnread(result policy.Result) bool {
	return i.Reason == NoAgent && result.Outcome == policy.Unproven && result.Rule != policy.RuleCustomerPack &&
		result.Rule != policy.RuleAttribution && !slices.Contains(infrastructureRules, result.Rule)
}

// infrastructureAlone reports a workflow with no agent whose report has
// nothing to answer for but Costroid's own rules.
func (i Input) infrastructureAlone() bool {
	if i.State != NoRows || i.Reason != NoAgent || i.Verdict == nil || i.refused() || i.approved() {
		return false
	}
	return i.Verdict.Pack == nil || len(i.Verdict.Pack.Results) == 0
}

// ChangesNothing reports a workflow with no agent whose change set changes
// nothing, as the job says, where a limit on the increase is the one rule set.
// A change set that changes nothing lists no resource, so it says nothing of
// what the stack costs, and a budget for the month stays unproven.
func (i Input) ChangesNothing() bool {
	if !i.infrastructureAlone() || i.EstimateNote == nil || i.EstimateNote.Reason != focusfile.ReasonUnchanged {
		return false
	}
	return len(i.Ledger.Infrastructure.Figures) == 0 && len(i.Verdict.Results) > 0 &&
		!slices.ContainsFunc(i.Verdict.Results, func(result policy.Result) bool { return result.Rule != policy.RuleInfrastructureIncrease })
}

// NothingPlanned reports a workflow with no agent that says no project of the
// change was planned at this commit, and whose rows hold none.
func (i Input) NothingPlanned() bool {
	return i.State == NoRows && i.Reason == NoAgent && !i.refused() && len(i.Ledger.Infrastructure.Figures) == 0 &&
		i.EstimateNote != nil && i.EstimateNote.Reason == focusfile.ReasonNoProject
}

// WithNothingPlanned takes from the verdict of a report where nothing was
// planned the rules Costroid carries: each reads a figure, and there is none to
// read. The check passes when plansEnded says that the build system's own
// status of the plans has not failed. The word of the job alone leaves it
// neutral. A customer's pack answers for itself.
func (i Input) WithNothingPlanned(plansEnded bool) Input {
	if !i.NothingPlanned() || !i.infrastructureAlone() || configSentence(*i.Verdict, "") != "" {
		return i
	}
	verdict := *i.Verdict
	verdict.Results = []policy.Result{}
	if verdict.Conclusion = policy.Neutral; plansEnded {
		verdict.Conclusion = policy.Success
	}
	i.Verdict = &verdict
	return i
}

// PlanWithin reports a workflow with no agent whose plan stands within every
// limit set on it, by the job's own figures, with nothing else in the report
// left to prove. The check stays neutral, as nothing outside the job checked
// the figures. It is false for a plan that failed, for part of one, for a
// resource a limit holds that has no price, and for stale prices: each says
// less than the limit asks.
func (i Input) PlanWithin() bool {
	if !i.infrastructureAlone() {
		return false
	}
	budget, limited := false, false
	for _, result := range i.Verdict.Results {
		if !slices.Contains(infrastructureRules, result.Rule) || !standsWithin(result) {
			return false
		}
		limited = true
		budget = budget || result.Rule == policy.RuleInfrastructureBudget
	}
	figures := i.Ledger.Infrastructure
	if note := i.EstimateNote; note != nil && note.Reason != "" && (budget || note.Reason != focusfile.ReasonUnchanged) {
		return false
	}
	if !limited || len(figures.Figures) == 0 || figures.FiguresOmitted > 0 {
		return false
	}
	return !slices.ContainsFunc(figures.Figures, func(figure InfrastructureFigure) bool {
		stated := figure.Stated
		// A resource the change leaves alone adds nothing, so without a price
		// it is short of a budget for the month and not of a limit on the
		// increase.
		return stated.Unpriced > 0 || budget && stated.Unmatched > 0 || stated.PricesAge > focusfile.Stale
	})
}
