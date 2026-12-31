package comment

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// StatusLimit is the longest a verdict sentence gets, in characters. It is
// GitLab's limit on a commit status description, the shortest of the fields
// a host gives such a sentence.
const StatusLimit = 255

// The values of a result object's amounts.
const (
	amountsShown    = "shown"
	amountsWithheld = "withheld"
)

// instantLayout is how a person reads an instant, always in UTC.
const instantLayout = "2006-01-02 15:04 UTC"

// VerdictSentence says what is true of a run in one sentence of plain text.
// It is the same string on every surface a person reads: the check's title,
// the first line of the comment and of the job summary, and the last line a
// terminal prints. It states what the run is against its policy, the figure
// with its currency and basis, the budget, and one clause on what was checked
// or what follows. Withheld, it names no amount and says so.
func VerdictSentence(input Input) string {
	return input.telling().sentence()
}

// telling is a result object beside what its verdict sentence says that the
// object does not hold.
type telling struct {
	Block
	// approval is the approval that turned a failure neutral, nil for none.
	approval *Approval
	// forkRows says the rows are a fork's own, so a rule they break is held
	// at neutral, in the warn-only period and after it.
	forkRows bool
	// besideEstimates says the report shows figures that are not an agent's.
	besideEstimates bool
	// unasked says that no person's words started a run that keeps an earlier
	// failure.
	unasked bool
	// request is what the host calls the change the run was for.
	request string
	// lead says what the change moves in the report's one infrastructure figure,
	// to stand before its amount, and use what it does to the use that the figure
	// leaves out. Both are empty when there are several or the rows do not say.
	lead, use string
	// cluster says what the change asks of a Kubernetes cluster, empty where
	// no manifests were read.
	cluster string
	// lost says what stood before a change that leaves nothing with a price,
	// empty where that is not the one thing the report knows of the plan.
	lost string
	// outOfTime says that the plans the object counts as past the most a run
	// makes are ones it had no time for, which the object has no word for.
	outOfTime bool
	// unreadAlone says that what has no estimate are deployments whose manifests
	// could not be read, and nothing else.
	unreadAlone bool
	// leavesOut says what the month does not hold because the change does not
	// reach it, empty where it holds everything.
	leavesOut string
	// noPrice is what the infrastructure budget is judged without.
	noPrice noPrice
	// partial are the currencies and bases whose figures leave web searches
	// out.
	partial map[spendKey]string
	// searches are the web searches the run's budgets count.
	searches overSearches
	// ownBranch says the change comes from a branch of the repository itself.
	ownBranch bool
}

// recordingShown reports figures that are the demo's recorded run's: a
// reader holds the rows costroid demo --out writes, and no run of theirs
// spent them.
func (i Input) recordingShown() bool {
	return i.State == Reported && i.Ledger.Recording
}

// telling is the result object the report writes, so the sentence and the
// object never disagree, beside what only the report knows.
func (i Input) telling() telling {
	told := telling{
		Block:           i.fields(),
		forkRows:        i.forkRows,
		unasked:         i.earlier.Unasked,
		besideEstimates: len(i.Ledger.Infrastructure.Figures) > 0 || i.earlier.Estimated != 0,
		request:         i.request(),
		partial:         i.Ledger.partial(),
		searches:        i.searches(),
		cluster:         i.clusterTitle(),
		lost:            i.lostTitle(),
		outOfTime:       i.EstimateNote != nil && i.EstimateNote.Reason == focusfile.ReasonNoTime,
		unreadAlone:     i.lacksUnreadAlone(),
		noPrice:         i.budgetNoPrice(),
		ownBranch:       i.OwnBranch,
	}
	if unchanged := i.unchanged(); unchanged != nil {
		told.leavesOut = unchanged.Claim()
	}
	if i.approved() {
		told.approval = i.Approval
	}
	if figures := i.Ledger.Infrastructure; i.Amounts == AmountsShown && len(figures.Figures) == 1 && figures.FiguresOmitted == 0 {
		figure, use := figures.Figures[0], i.unstatedUse()
		// Where an estimate failed, a change that moves nothing here can be the
		// change to that project.
		if i.EstimateNote == nil || !i.EstimateNote.Failed() || figure.Stated.Change == nil || figure.Stated.Change.Sign() != 0 || use.prices != nil {
			told.lead, told.use = figure.lead(i.limits()), figure.use(use)
		}
	}
	return told
}

// cut is how much of a verdict sentence is said.
type cut struct {
	// figures is how many figures are named before the rest are counted.
	figures int
	// limit keeps the budget, the limit or the cap the figure is held to.
	limit bool
	// closing keeps the clause on what was checked or what follows.
	closing bool
	// lead keeps what the change moves before an estimate held to a budget.
	lead bool
}

// cuts is the order a sentence past StatusLimit is cut in: the figures after
// the first are counted, not named; then what the change moves goes, which the
// line on the estimate then says; then the closing clause; then the budget. Every cut keeps the state, the first figure with its currency and
// basis, and the note that amounts are withheld. An amount is at most 64
// characters a row and 12 decimal places, so the last cut fits.
var cuts = []cut{{firstFigures, true, true, true}, {1, true, true, true}, {1, true, true, false}, {1, true, false, false}, {1, false, false, false}}

// sentence is the verdict sentence, cut until it fits StatusLimit.
func (b telling) sentence() string {
	var text string
	for _, said := range cuts {
		text = b.sentenceAt(said)
		if utf8.RuneCountInString(text) <= StatusLimit {
			break
		}
	}
	return text
}

// claim is a verdict sentence in its parts.
type claim struct {
	// state is what is true of the run, and figure what it cost.
	state, figure string
	// limit is what the figure is held to, and closing what was checked or
	// what follows.
	limit, closing string
	// searches says the run's web searches took it over the limit.
	searches string
}

func (c claim) text(said cut, withheld bool) string {
	text := c.state + ": " + c.figure
	if said.limit {
		text += c.limit
	}
	text += "."
	if said.limit && c.searches != "" {
		text += " " + c.searches
	}
	if said.closing && c.closing != "" {
		text += " " + c.closing
	}
	if withheld {
		text += " Amounts are withheld here."
	}
	return text
}

const refusedSentence = "No figure (artifact_refused): the rows artifact held files besides the rows and the run object, so this report read none of it and the check fails."

func (b telling) sentenceAt(said cut) string {
	withheld := b.Amounts != amountsShown
	decided, ruled := b.deciding()
	pack, packDecides := packDeciding(b.Policy, b.State)
	switch {
	case b.RunReason == ArtifactRefused:
		return refusedSentence
	case b.keepsFailure():
		return b.keptFailure(said).text(said, withheld)
	case packDecides:
		return b.packClaim(pack, said).text(said, withheld)
	case ruled && decided.Demoted != nil && policy.Demotable(decided.Rule) && !b.forkRows:
		return b.demotedClaim(decided, said).text(said, withheld)
	case ruled && overRule(decided):
		return b.overClaim(decided, said).text(said, withheld)
	case ruled && broken(decided):
		return b.packStopped(decided, said).text(said, withheld)
	case b.Reason == NoAgent:
		return b.noAgent(said)
	case b.State != Reported:
		return b.noFigure(!ruled && !packAnswered(b.Policy) && said.closing)
	case b.Policy != nil && b.Policy.Config == policy.ConfigInvalid:
		return b.undecided("costroid.yml is not valid, so no rule ran", said).text(said, withheld)
	case b.Policy != nil && b.Policy.Config == policy.ConfigUnread:
		return b.undecided("costroid.yml could not be read, so no rule ran", said).text(said, withheld)
	case !ruled:
		if over := b.overCap(); over != "" {
			return claim{state: "Over the cap", figure: b.runCost(said), limit: over, closing: noBudget}.text(said, withheld)
		}
		if b.planLeads() {
			// Two amounts of the longest a row can state pass the title's room.
			if text := b.planFirst(said); said.limit || utf8.RuneCountInString(text) <= StatusLimit {
				return text
			}
		}
		return claim{state: "No budget set", figure: b.runCost(said), closing: "No rule decides this check."}.text(said, withheld)
	}
	return b.keptClaim(decided, said).text(said, withheld)
}

// rank orders the outcomes a verdict holds from the one that decides its
// conclusion down.
func rank(result policy.Result) int {
	switch {
	case result.Outcome == policy.Fail:
		return 0
	case result.Rule == policy.RuleAttribution:
		return 3
	case result.Outcome == policy.Warn:
		return 1
	case result.Outcome == policy.Unproven:
		return 2
	}
	return 4
}

// deciding is the result the verdict sentence names. The pack concludes
// failure on any rule that fails and success only when every rule passes, so
// the result that decides is the first, in the order the verdict lists its
// rules, of the worst outcome it holds: a rule that fails, then one the
// warn-only period holds, then one that could not pass, then one that passed.
// The attribution rule only warns and holds no figure, so it is named only
// after every other rule passed, and never alone.
func deciding(verdict *policy.Verdict) (policy.Result, bool) {
	if verdict == nil || !slices.ContainsFunc(verdict.Results, func(result policy.Result) bool { return result.Rule != policy.RuleAttribution }) {
		return policy.Result{}, false
	}
	return slices.MinFunc(verdict.Results, func(a, b policy.Result) int { return rank(a) - rank(b) }), true
}

// deciding is the verdict's deciding result, but for a run within its limits
// beside an infrastructure limit with no estimate to hold. That limit comes
// first: a reader of the title alone would take it for kept.
func (b telling) deciding() (policy.Result, bool) {
	decided, ruled := deciding(b.Policy)
	if ruled && decided.Reason == policy.ReasonUnverifiedRows {
		if at := slices.IndexFunc(b.Policy.Results, b.unestimated); at >= 0 {
			return b.Policy.Results[at], true
		}
	}
	return decided, ruled
}

// unestimated reports an infrastructure limit that read no estimate, unless
// the job says that there was nothing to price.
func (b Block) unestimated(result policy.Result) bool {
	return result.Outcome == policy.Unproven && result.Reason == policy.ReasonNoEstimate &&
		!slices.ContainsFunc(b.Estimates, func(estimate BlockEstimate) bool {
			return estimate.Reason == focusfile.ReasonNoProject ||
				estimate.Reason == focusfile.ReasonUnchanged && result.Rule == policy.RuleInfrastructureIncrease
		})
}

// broken reports a result that found its limit passed or a model off the
// list, or a customer pack stopped past its bound or its words, whether it
// fails the check or the warn-only period holds it.
func broken(result policy.Result) bool {
	return rank(result) < 2
}

// overRule reports a broken result of a rule that holds a figure to a limit
// or the models to a list: every broken result but customer_pack's.
func overRule(result policy.Result) bool {
	return broken(result) && result.Rule != policy.RuleCustomerPack
}

// packRank orders a customer pack's results from the one that decides a
// conclusion down, on the scale of rank times packScale: a pack's failure
// comes after a failing rule of Costroid's and before one the warn-only
// period holds, and a pack's failure the period holds, then its warning, come
// after that and before a rule that could not pass.
func packRank(result policy.PackResult) int {
	switch {
	case result.HeldByWarnOnly:
		return packScale + 1
	case result.Outcome == policy.PackFail:
		return 1
	}
	return packScale + 2
}

// packScale is how many ranks of the pack's fit between two of Costroid's.
const packScale = 4

// packDeciding is the customer pack's result the verdict sentence names: the
// first, in the order the verdict lists them, of the worst outcome, when it
// comes before every result of Costroid's. A failing rule of Costroid's always
// decides first. A report with no figures names none, because the sentence
// names the figure the pack's rule was held to.
func packDeciding(verdict *policy.Verdict, state State) (policy.PackResult, bool) {
	if state != Reported || verdict == nil || verdict.Pack == nil || len(verdict.Pack.Results) == 0 {
		return policy.PackResult{}, false
	}
	pack := slices.MinFunc(verdict.Pack.Results, func(a, b policy.PackResult) int { return packRank(a) - packRank(b) })
	if decided, ruled := deciding(verdict); ruled && rank(decided)*packScale < packRank(pack) {
		return policy.PackResult{}, false
	}
	return pack, true
}

// packAnswered reports a verdict whose customer pack returned a result.
func packAnswered(verdict *policy.Verdict) bool {
	return verdict != nil && verdict.Pack != nil && len(verdict.Pack.Results) > 0
}

// leadNouns name what each rule holds a cost to, in the state a sentence
// opens with: a budget, or a limit.
var leadNouns = map[string]string{
	policy.RuleRunBudget:              "budget",
	policy.RuleRunCostThreshold:       "limit",
	policy.RuleRunIncrease:            "limit",
	policy.RuleRunIncreasePercent:     "limit",
	policy.RuleRunP95:                 "limit",
	policy.RulePullRequestBudget:      "budget",
	policy.RuleMonthlyBudget:          "budget",
	policy.RuleInfrastructureBudget:   "budget",
	policy.RuleInfrastructureIncrease: "limit",
}

// ruleNouns name each rule inside a sentence. The budget on a change's total
// is named by ruleNoun, after the host's word for the change.
var ruleNouns = map[string]string{
	policy.RuleRunBudget:              "run budget",
	policy.RuleRunCostThreshold:       "run cost limit",
	policy.RuleRunIncrease:            "increase over baseline",
	policy.RuleRunIncreasePercent:     "percent increase over baseline",
	policy.RuleRunP95:                 "P95 limit",
	policy.RuleMonthlyBudget:          "monthly budget",
	policy.RuleInfrastructureBudget:   "infrastructure budget",
	policy.RuleInfrastructureIncrease: "infrastructure increase limit",
	policy.RuleModelAllowlist:         "model list",
	policy.RuleAttribution:            "attribution",
}

// ruleNoun names a rule inside a sentence. request is the host's word for a
// change, which the budget on a change's total is named after.
func ruleNoun(rule, request string) string {
	if rule == policy.RulePullRequestBudget {
		return request + " budget"
	}
	return ruleNouns[rule]
}

// forkClosing says why a rule a fork's own rows break leaves the check
// neutral.
const forkClosing = "A fork's rows are the fork's own claim, so the check is neutral."

// overClaim is the sentence for a rule that found its limit passed or a model
// off the list: held at neutral on a fork's own rows, held by the warn-only
// period, approved, or enforced. A fork's rows come first: their check stays
// neutral when the period ends, so the sentence never says it will fail.
func (b telling) overClaim(result policy.Result, said cut) claim {
	over := claim{state: "Over " + leadNouns[result.Rule]}
	if result.Rule == policy.RuleModelAllowlist {
		over.state = "Model not on the list"
	}
	over.figure, over.limit = b.against(result, said, true)
	over.searches = b.searches.sentence(result.Rule, b.subject())
	switch {
	case b.forkRows:
		over.state += ", on a fork's own rows"
		over.closing = forkClosing
	case result.Outcome == policy.Warn:
		over.state += ", warn-only"
		over.closing = "After " + b.warnOnlyEnd() + " this fails the check."
	case b.approval != nil:
		over.state += ", approved by " + b.approval.Approver
		over.closing = approvalCloses(*b.approval)
	}
	return over
}

// approvalCloses says which commit an approval covers and when it ends.
func approvalCloses(approval Approval) string {
	return "The approval covers commit " + approval.HeadSHA[:min(len(approval.HeadSHA), shortCommitLength)] + " and ends with a new push."
}

// demotedClaim is the sentence for a rule a ledger demoted by its override
// record. It takes the form of a rule the warn-only period holds: the figure
// against the limit it passed, so a reader of the checks list alone learns
// both, and then the instant the demotion ends and the rule fails again. The
// record that demoted it stands in the line under the sentence. Past the
// status limit it is cut as every sentence is, and its state keeps the words
// that say it is demoted.
func (b telling) demotedClaim(result policy.Result, said cut) claim {
	demoted := claim{state: "Over " + leadNouns[result.Rule] + ", demoted to a warning"}
	demoted.figure, demoted.limit = b.against(result, said, true)
	demoted.searches = b.searches.sentence(result.Rule, b.subject())
	demoted.closing = "After " + demotedUntil(*result.Demoted) + " this fails the check."
	return demoted
}

// packOwn opens the closing clause of a pack rule's sentence.
const packOwn = "The rule is this repository's own"

// packClaim is the sentence for a rule of the repository's own pack that
// decides the check: one that fails, one the warn-only period holds, one
// that warns, or one a fork's own rows break. The pack's message is the
// pack's own text, so it follows in the body and never here.
func (b telling) packClaim(result policy.PackResult, said cut) claim {
	pack := claim{state: "Pack rule warned (" + result.Rule + ")", figure: b.runCost(said), closing: packOwn + ", and a warning never fails the check."}
	switch {
	case result.Outcome == policy.PackWarn && !result.HeldByWarnOnly:
	case b.forkRows:
		pack.state, pack.closing = "Pack rule failed, on a fork's own rows ("+result.Rule+")", forkClosing
	case result.HeldByWarnOnly:
		pack.state, pack.closing = "Pack rule failed, warn-only ("+result.Rule+")", packOwn+". After "+b.warnOnlyEnd()+" this fails the check."
	default:
		pack.state, pack.closing = "Pack rule failed ("+result.Rule+")", packOwn+", read from the base branch."
	}
	return pack
}

// packStopped is the sentence for a customer pack that did not run to its
// end for a cause the rows can reach: past its bound, or an answer outside
// its words. It fails the check, or warns in the warn-only period, and says
// when it will fail. A report with no figures names none, and the reason for
// that opens the comment under it.
func (b telling) packStopped(result policy.Result, said cut) claim {
	why := "the policy pack passed its evaluation bound on this run's rows"
	if result.Reason == policy.ReasonPackResult {
		why = "the policy pack answered with something other than its results"
	}
	stopped := claim{state: "Pack stopped (" + result.Reason + ")", figure: why}
	switch {
	case b.forkRows:
		stopped.closing = forkClosing
	case result.Outcome == policy.Warn:
		stopped.closing = "After " + b.warnOnlyEnd() + " this fails the check."
	default:
		stopped.figure += ", so the check fails"
	}
	if b.State == Reported {
		stopped.figure += ". " + capital(b.runCost(said))
	}
	return stopped
}

// packUnproven is why a customer pack that the base branch alone kept from
// running ran none of its rules: a file that is not valid, at the line the
// compiler named, or one that could not be read.
func (b telling) packUnproven(result policy.Result) string {
	switch {
	case result.Reason == policy.ReasonPackInvalid && result.Line > 0:
		return fmt.Sprintf("the policy pack is not valid at line %d, so none of its rules ran", result.Line)
	case result.Reason == policy.ReasonPackInvalid:
		return "the policy pack is not valid, so none of its rules ran"
	case b.Policy.ConfigFromBase:
		return "the policy pack could not be read at the base commit, so none of its rules ran"
	}
	return "the policy pack could not be read, so none of its rules ran"
}

// demotedUntil is the instant a demotion ends, as a person reads it.
func demotedUntil(demoted policy.Demoted) string {
	if until, err := time.Parse(time.RFC3339, demoted.Until); err == nil {
		return until.UTC().Format(instantLayout)
	}
	return "its term ends"
}

// warnOnlyEnd is the instant the warn-only period ends, or the period by name
// when it has no end yet.
func (b Block) warnOnlyEnd() string {
	if ends, err := time.Parse(time.RFC3339, b.Policy.WarnOnly.Ends); err == nil {
		return ends.UTC().Format(instantLayout)
	}
	return "the warn-only period"
}

// The clauses that close the sentence of a rule nothing broke. Each says who
// vouched for the figures, so the line under the sentence does not say it
// again: uncheckedClosing of a rule that only the agent's own rows kept from
// passing, and checkedClosing of one that passed.
const (
	uncheckedClosing = "Nothing outside the job checked the figures, so the check is neutral."
	checkedClosing   = "A ledger checked the rows against the job's OIDC token."
)

// keptClaim is the sentence for a rule nothing broke: one that passed, one
// the agent's own rows kept from passing, or one that could not be checked.
func (b telling) keptClaim(result policy.Result, said cut) claim {
	kept := claim{closing: checkedClosing}
	switch {
	case result.Outcome == policy.Pass && result.Rule == policy.RuleModelAllowlist:
		kept.state, kept.figure = "Models on the list", b.runCost(said)
		return kept
	case result.Outcome == policy.Pass && leadNouns[result.Rule] != "":
		kept.state = "Within " + leadNouns[result.Rule]
	case result.Reason == policy.ReasonUnverifiedRows && leadNouns[result.Rule] != "":
		kept.state = "Within " + leadNouns[result.Rule] + ", by the job's own figures"
		kept.closing = uncheckedClosing
	case result.Rule == policy.RuleRunP95 && result.Reason == policy.ReasonNoBaseline:
		return b.undecided(fmt.Sprintf("the P95 limit needs %d earlier runs of this agent and %d reached the check, so the rule did not run", policy.MinP95Runs, baselineRuns(result)), said)
	case result.Reason == policy.ReasonMonthInPart:
		return b.undecided("part of the month could not be read, so the monthly budget could not be checked", said)
	case result.Rule == policy.RuleCustomerPack:
		return b.undecided(b.packUnproven(result), said)
	case b.unestimated(result):
		return b.undecided(noEstimate+", so the "+ruleNoun(result.Rule, b.request)+" could not be checked", said)
	default:
		return b.undecided("the "+ruleNoun(result.Rule, b.request)+" could not be checked", said)
	}
	kept.figure, kept.limit = b.against(result, said, false)
	if why := b.estimateMissing(result.Rule); why != "" {
		// What is there stands within the limit, and nobody knows the whole.
		kept.state, kept.closing = missingEstimate, capital(why)+"."
	} else if held, closing := b.heldPart(); held != "" && result.Rule == policy.RuleInfrastructureBudget {
		// The budget is for the whole month, and nobody added that up. What is
		// missing takes the room of what the change moves, which the line on the
		// estimate says.
		said.lead = false
		kept.figure, kept.limit = b.against(result, said, false)
		kept.state = strings.Replace(kept.state, "Within budget", "Not over budget in "+held, 1)
		kept.figure = strings.Replace(kept.figure, "is within", "is not over", 1)
		kept.limit = strings.Replace(kept.limit, "within", "against", 1)
		kept.closing = closing
	}
	return kept
}

// heldPart names the part of the month a budget was held to, and says what
// that leaves out. Both are empty where the budget was held to all of it.
func (b telling) heldPart() (held, closing string) {
	switch {
	case b.leavesOut != "" && b.noPrice.titled():
		return "the priced part of this " + b.request, b.leavesOut
	case b.leavesOut != "":
		return "what this " + b.request + " changes", b.leavesOut
	case b.noPrice.titled():
		return "what has a price", b.noPrice.sentence()
	}
	return "", ""
}

// undecided is the sentence for a check no rule decided, for the reason
// given, with what the run cost after it.
func (b telling) undecided(why string, said cut) claim {
	return claim{state: "Not decided", figure: why + ". " + capital(b.runCost(said))}
}

// against sets a rule's figure beside what the rule holds it to. over says
// the figure is past it. The limit comes back apart, so a long sentence can
// leave it out. Withheld, the figure names no amount.
func (b telling) against(result policy.Result, said cut, over bool) (figure, limit string) {
	shown := b.Amounts == amountsShown
	noun := ruleNoun(result.Rule, b.request)
	switch result.Rule {
	case policy.RuleInfrastructureBudget:
		return b.infrastructureAgainst(result, said, over)
	case policy.RuleInfrastructureIncrease:
		return b.increaseAgainst(result, over)
	case policy.RuleModelAllowlist:
		used := "used a model that is not on the list"
		if len(result.Models) > 1 {
			used = "used models that are not on the list"
		}
		if !shown {
			return b.subject() + " " + used + b.priced(said), ""
		}
		return b.runCost(said), " and " + used
	case policy.RuleRunIncrease, policy.RuleRunIncreasePercent:
		reach := "at most "
		if over {
			reach = "more than "
		}
		reach += allowedIncrease(result, shown) + " over the "
		switch {
		case !shown:
			return b.subject() + " is " + reach + "median of earlier runs" + b.priced(said), ""
		case result.BaselineUSD == "":
			return b.runCost(said), ", " + reach + "median of earlier runs"
		}
		return b.runCost(said), ", " + reach + baselineFigure(result, result.BaselineUSD, b.limits()) + " median of earlier runs"
	case policy.RuleRunP95:
		held := standingWord(over) + " " + p95Limit(result, shown, b.limits())
		if !shown {
			return b.subject() + " is " + held + b.priced(said), ""
		}
		return b.runCost(said), ", " + held
	case policy.RulePullRequestBudget:
		if !shown || result.CostUSD == "" || result.LimitUSD == "" {
			return "this " + b.request + "'s runs are " + standingWord(over) + " the " + noun + ", priced at list", ""
		}
		return "this " + b.request + "'s runs cost " + b.limits().cents(budgetCurrency, result.CostUSD) + atList(b.totalBases()), heldTo(result.LimitUSD, noun, over)
	case policy.RuleMonthlyBudget:
		runs := monthRuns(b.request)
		if !shown || result.CostUSD == "" || result.LimitUSD == "" {
			return runs + " are " + standingWord(over) + " the " + noun + ", priced at list", ""
		}
		return runs + " cost " + monthCost(result, b.limits()), heldTo(result.LimitUSD, noun, over)
	}
	switch {
	case !shown:
		return b.subject() + " is " + standingWord(over) + " its " + noun + b.priced(said), ""
	case result.LimitUSD == "":
		return b.runCost(said), ", " + standingWord(over) + " its " + noun
	}
	return b.runCost(said), heldTo(result.LimitUSD, noun, over)
}

// p95Limit names the limit run_p95 holds a run to: the factor times the P95 of
// the baseline, with the P95's amount when amounts are shown. The rule
// compares a run only with a baseline of MinP95Runs runs.
func p95Limit(result policy.Result, shown bool, limits limitsBy) string {
	p95 := "P95"
	if shown && result.P95USD != "" {
		p95 = baselineFigure(result, result.P95USD, limits) + " P95"
	}
	return fmt.Sprintf("%s times the %s of this agent's latest %d runs", result.LimitFactor, p95, policy.MinP95Runs)
}

// baselineFigure draws a baseline's median or P95. Each earlier run's cost is
// its figures added up at list, over every basis, so the amount has no one
// basis to name: it says at list, and the words after it say which runs it is
// the median or the P95 of.
func baselineFigure(result policy.Result, exact string, limits limitsBy) string {
	return limits.typical(result, exact) + " at list"
}

// baselineRuns is how many earlier runs run_p95's baseline held, 0 when the
// result states none.
func baselineRuns(result policy.Result) int {
	if result.BaselineRuns == nil {
		return 0
	}
	return *result.BaselineRuns
}

func standingWord(over bool) string {
	if over {
		return "over"
	}
	return "within"
}

// heldTo names the limit a figure stands against.
func heldTo(limit, noun string, over bool) string {
	if over {
		return ", over the " + Money(budgetCurrency, limit) + " " + noun
	}
	return " of the " + Money(budgetCurrency, limit) + " " + noun
}

// allowedIncrease is how far over the median a run may go: the amount when
// amounts are shown, the percent when the rule states one.
func allowedIncrease(result policy.Result, shown bool) string {
	switch {
	case shown && result.LimitUSD != "" && result.BaselineUSD != "":
		return Money(budgetCurrency, result.LimitUSD)
	case result.LimitPercent != "":
		return result.LimitPercent + "%"
	}
	return "the allowed increase"
}

// totalBases are the bases a pull request's total adds, in basisOrder. Empty
// when the object states no total.
func (b telling) totalBases() []string {
	var bases []string
	if b.Lifetime != nil {
		for _, basis := range basisOrder {
			if slices.ContainsFunc(b.Lifetime.Figures, func(figure BlockLifetimeFigure) bool {
				return figure.Currency == budgetCurrency && figure.CostBasis == basis
			}) {
				bases = append(bases, markedBasis(b.partial, budgetCurrency, basis))
			}
		}
	}
	return bases
}

// atList follows an amount that adds the bases named, as a figure names its
// one basis: at list, then the basis in brackets. Over several bases it names
// each by its first word, and over bases it was not told it says so.
func atList(bases []string) string {
	switch len(bases) {
	case 0:
		return " at list (every basis together)"
	case 1:
		return " at list (" + basisLabel(bases[0]) + ")"
	}
	labels := make([]string, len(bases))
	for index, basis := range bases {
		labels[index], _, _ = strings.Cut(basisLabel(basis), ",")
	}
	return " at list (" + listed(labels, 0) + " together)"
}

// runCost says what the run cost, figure by figure, each with its currency
// and basis. Withheld, it says how the run was priced and names no amount.
func (b telling) runCost(said cut) string {
	if b.Amounts != amountsShown {
		return b.subject() + " was priced " + b.figures(said)
	}
	return b.subject() + " cost " + b.figures(said)
}

// subject names the run the figures are: this pull request's own, or the
// recorded run a report shows in its place, so no sentence gives a recorded
// run's cost as the pull request's. The demo's recorded run is one too, and
// no spend of the reader's. Both are read from the object, so a reader that
// holds the object alone words the sentence the same.
func (b Block) subject() string {
	if b.Recorded != nil || b.RowsOrigin == policy.OriginRecording {
		return "the recorded run"
	}
	return "this run"
}

// priced ends a figure that names no amount with how the run was priced.
func (b telling) priced(said cut) string {
	if len(b.Figures) == 0 {
		return ""
	}
	return ", priced " + b.figures(said)
}

// figures lists the first figures of the run and counts the rest. Withheld,
// it lists each basis once and no amount.
func (b telling) figures(said cut) string {
	shown := b.Amounts == amountsShown
	var clauses []string
	for _, figure := range b.Figures {
		clause := "at list (" + basisLabel(markedBasis(b.partial, figure.Currency, figure.CostBasis)) + ")"
		switch {
		case shown:
			clause = b.limits().cents(figure.Currency, figure.ListCost) + " " + clause
		case slices.Contains(clauses, clause):
			continue
		}
		clauses = append(clauses, clause)
	}
	omitted := 0
	if shown {
		omitted = b.FiguresOmitted
	}
	named := min(len(clauses), said.figures)
	return listed(clauses[:named], len(clauses)-named+omitted)
}

// limits are what the title's amounts are drawn beside.
func (b Block) limits() limitsBy {
	var most *decimal.Decimal
	if b.Cap != nil && b.Cap.Currency == budgetCurrency {
		if amount, err := decimal.Parse(b.Cap.Amount); err == nil {
			most = &amount
		}
	}
	return limitsOf(b.Policy, most)
}

// overCap says how far past its cap a run went, when a grade held it to one
// and one figure compares with it.
func (b Block) overCap() string {
	if b.Cap == nil || b.Cap.Overshoot == nil || b.Cap.EnforcementGrade == nil || *b.Cap.EnforcementGrade == "none" {
		return ""
	}
	if over, err := decimal.Parse(*b.Cap.Overshoot); err != nil || over.Sign() <= 0 {
		return ""
	}
	return ", " + b.limits().cents(b.Cap.Currency, *b.Cap.Overshoot) + " over its " + Money(b.Cap.Currency, b.Cap.Amount) + " cap"
}

// noFigure is the sentence for a report with no figures: the typed reason and
// its sentence, and that no rule ran when none did. A workflow that runs no
// agent has no figure to miss.
func (b telling) noFigure(noRule bool) string {
	if b.Reason == NoAgent {
		return ""
	}
	if b.Reason == AgentSkipped {
		return "No agent run: the workflow skipped the agent's job on this " + b.request + ", so there is no cost to report."
	}
	code, why := b.absence()
	text := "No figure (" + code + "): " + why + "."
	if noRule {
		text += " No rule ran."
	}
	return text
}

// absence is the typed code for why a report has no figures, and its
// sentence. The run's own reason names it when the run stated one, then the
// report's reason, then its state.
func (b telling) absence() (code, why string) {
	code = string(b.State)
	if b.Reason != "" {
		code = string(b.Reason)
	}
	rows := "rows"
	if b.besideEstimates {
		rows = "agent rows"
	}
	switch {
	case b.RunReason.Sentence() != "":
		return string(b.RunReason), b.RunReason.Sentence()
	case b.Reason == ForkNoRows:
		return code, "this " + b.request + " comes from a fork, and its workflow run left no rows"
	case b.Reason == NoRowsFile:
		return code, "no rows file reached this report. The agent's job log says why it wrote none"
	case b.Reason == NotAFile:
		return code, "the rows path is not a regular file, so this report did not read it"
	case b.Reason == InvalidRow && b.ReasonLine > 0:
		return code, fmt.Sprintf("line %d of the rows file is not a valid row. A partial total would read as a smaller cost", b.ReasonLine)
	case b.Reason == InvalidRow:
		return code, "a line of the rows file is not a valid row. A partial total would read as a smaller cost"
	case b.State == NoRows:
		return code, "the rows file holds no " + rows + ". Either the agent printed no usage or its job stopped before it wrote a row, and that job's log says which"
	}
	return code, "the rows file could not be read"
}
