package comment

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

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
func (b telling) estimateMissing(rule string) string {
	if !slices.Contains(infrastructureRules, rule) {
		return ""
	}
	for _, estimate := range b.Estimates {
		if estimate.Reason == "" || estimate.Reason == focusfile.ReasonUnchanged && rule == policy.RuleInfrastructureIncrease {
			continue
		}
		return b.why(estimate.Reason)
	}
	return ""
}

// noAgent is the sentence for a workflow that runs no agent, when no rule is
// broken: the infrastructure rule the estimate stands within, else the
// estimate itself with what the change moves, else what stood before a change
// that leaves nothing with a price, else what the change asks of a
// Kubernetes cluster, else why there is no estimate.
func (b telling) noAgent(said cut) string {
	withheld := b.Amounts != amountsShown
	if decided, ruled := infrastructureDeciding(b.Policy); ruled && standsWithin(decided) {
		return b.keptClaim(decided, said).text(said, withheld)
	}
	missing := "the job that prices the plan left no estimate, and its log says why"
	for _, estimate := range b.Estimates {
		if estimate.Reason != "" {
			missing = b.why(estimate.Reason)
		}
	}
	if b.lost != "" {
		return b.lost
	}
	// An estimate that found nothing to price says less than what the change
	// asks for, and so does one that lacks only deployments nobody could read,
	// which the lines on Kubernetes name. The section on the estimate states it.
	if b.cluster != "" && !slices.ContainsFunc(b.Estimates, func(estimate BlockEstimate) bool {
		return estimate.Reason != focusfile.ReasonNothingPriced && (estimate.Reason == "" || !b.unreadAlone)
	}) {
		return b.cluster
	}
	text := b.estimated(said)
	if text == "" {
		return "No infrastructure estimate: " + missing + "."
	}
	if said.closing && b.use != "" {
		text += " " + b.use
	}
	note := ""
	if withheld {
		note = " Amounts are withheld here."
	}
	if whole := text + " " + noLimit + note; b.unlimited() && utf8.RuneCountInString(whole) <= StatusLimit {
		return whole
	}
	return text + note
}

// estimated is the sentence that states the infrastructure estimate and what
// the change moves in it, empty where no estimate has a figure.
func (b telling) estimated(said cut) string {
	var figures []BlockEstimate
	for _, estimate := range b.Estimates {
		if estimate.Reason == "" {
			figures = append(figures, estimate)
		}
	}
	if len(figures) == 0 {
		return ""
	}
	withheld := b.Amounts != amountsShown
	first := figures[0]
	figure := ": " + b.lead + b.limits().cents(first.Currency, first.ListCost)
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
	return "Infrastructure, estimated" + figure + b.lacking(said) + "."
}

// planLeads reports an agent's run beside an infrastructure estimate where no
// rule holds either and the run stayed within its cap. What the change does to
// the bill each month then comes before what the run cost once.
func (b telling) planLeads() bool {
	if b.State != Reported || b.keepsFailure() || b.RunReason == ArtifactRefused || b.overCap() != "" || b.estimated(cuts[0]) == "" {
		return false
	}
	if b.Policy != nil && (b.Policy.Config == policy.ConfigInvalid || b.Policy.Config == policy.ConfigUnread) {
		return false
	}
	_, ruled := b.deciding()
	_, packDecides := packDeciding(b.Policy, b.State)
	return !ruled && !packDecides
}

// planFirst is the sentence of a report that planLeads is true of.
func (b telling) planFirst(said cut) string {
	run := strings.Replace(b.runCost(said), "this run", "the agent's run", 1)
	text := b.estimated(said) + " " + strings.ToUpper(run[:1]) + run[1:] + "."
	if said.closing {
		text += " " + noBudget
	}
	if b.Amounts != amountsShown {
		text += " Amounts are withheld here."
	}
	return text
}

// noBudget closes a sentence on a run that no rule holds to an amount, where
// the state it opens with does not say so.
const noBudget = "No budget is set, so no rule decides this check."

// why is a reason's sentence. On a branch of the repository itself it names no
// fork as a cause.
func (b telling) why(reason string) string {
	if reason == focusfile.ReasonPastMost && b.outOfTime {
		reason = focusfile.ReasonNoTime
	}
	return whyMissing(reason, b.ownBranch)
}

func whyMissing(reason string, ownBranch bool) string {
	sentence := focusfile.EstimateNote{Reason: reason}.Sentence()
	if ownBranch {
		return focusfile.WithoutFork(sentence)
	}
	return sentence
}

// noLimit closes the sentence on an estimate that no rule holds to an amount,
// so that a reviewer knows what the check wants of them.
const noLimit = "No infrastructure limit is set, so this estimate asks nothing of you."

// unlimited reports a policy that was read, sets no infrastructure rule and has
// no other that broke, over estimates of which none is missing.
func (b Block) unlimited() bool {
	if b.Policy == nil || b.Policy.Config == policy.ConfigInvalid || b.Policy.Config == policy.ConfigUnread || b.Policy.Conclusion == policy.Failure {
		return false
	}
	if slices.ContainsFunc(b.Policy.Results, func(result policy.Result) bool { return broken(result) || result.Demoted != nil }) {
		return false
	}
	if _, packDecides := packDeciding(b.Policy, b.State); packDecides {
		return false
	}
	_, ruled := infrastructureDeciding(b.Policy)
	return !ruled && b.lacking(cuts[0]) == ""
}

// lacking names the projects that failed to give an estimate, after the figure
// that does not hold them. A reader of the title alone would take the figure
// for the whole.
func (b Block) lacking(said cut) string {
	at := slices.IndexFunc(b.Estimates, func(estimate BlockEstimate) bool { return focusfile.EstimateNote{Reason: estimate.Reason}.Failed() })
	if at < 0 {
		return ""
	}
	missing := b.Estimates[at]
	all := len(missing.Projects) + missing.ProjectsOmitted
	if all == 0 {
		return ", and another estimate is missing"
	}
	var named []string
	for _, project := range missing.Projects {
		if len(named) < said.figures && inTitle(project.Project) {
			named = append(named, project.Project)
		}
	}
	projects := fmt.Sprintf("%d %s", all, plural(all, "project", "projects"))
	if len(named) > 0 {
		projects = listed(named, all-len(named))
	}
	return ", without " + projects + ", which " + plural(all, "has", "have") + " no estimate"
}

var (
	titleName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9 ._/=()+-]*[A-Za-z0-9)])?$`)
	// titleMark is what a comment would not show as it stands: an underscore
	// that opens or closes emphasis, and the start of a web address.
	titleMark = regexp.MustCompile(`(^|[^A-Za-z0-9])_|_([^A-Za-z0-9]|$)|(?i:www\.)`)
)

// inTitle says that a project's name reads the same in the check's title, which
// is plain text, and in the comment, which is Markdown. A project with any other
// name is counted there, and the line under the title names it as code.
func inTitle(name string) bool { return titleName.MatchString(name) && !titleMark.MatchString(name) }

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

// unchanged is what the month of the estimates leaves out because the change does
// not reach it, by this run's note or by the report they are from. It is nil for
// nothing.
func (i Input) unchanged() *focusfile.Unchanged {
	switch {
	case i.EstimateNote != nil && i.EstimateNote.Unchanged != nil:
		return i.EstimateNote.Unchanged
	case i.earlier.LeftOut != nil:
		return i.earlier.LeftOut.Unchanged
	}
	return nil
}

// PartWithin reports, of a report that PlanWithin is true of, that a budget for
// the month was held to less than the month, because the change does not reach
// the rest.
func (i Input) PartWithin() bool {
	return i.unchanged() != nil && slices.ContainsFunc(i.Verdict.Results, func(result policy.Result) bool {
		return result.Rule == policy.RuleInfrastructureBudget
	})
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
		// What the change leaves alone adds nothing, so without a price
		// it is short of a budget for the month and not of a limit on the
		// increase. The title says when it is, and this follows it.
		return stated.Unpriced > 0 || budget && i.budgetNoPrice().titled() || stated.PricesAge > focusfile.Stale
	})
}
