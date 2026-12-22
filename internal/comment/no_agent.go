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

// noAgent is the sentence for a workflow that runs no agent, when no rule is
// broken: the infrastructure rule the estimate stands within, else the
// estimate itself with what the change moves, else why there is none.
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
	figure += onlyChanges(first.Covers == coversChanges)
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
