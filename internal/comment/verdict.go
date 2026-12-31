package comment

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/policy"
)

func blockVerdict(verdict *policy.Verdict, shown bool) *policy.Verdict {
	if verdict == nil || shown {
		return verdict
	}
	withheld := verdict.WithoutAmounts()
	return &withheld
}

// ruleLabels open each rule's own line. The budget on a change's total is
// labelled by ruleLabel, after the host's word for the change.
var ruleLabels = map[string]string{
	policy.RuleRunBudget:              "Run budget",
	policy.RuleRunCostThreshold:       "Run cost limit",
	policy.RuleRunIncrease:            "Increase over baseline",
	policy.RuleRunIncreasePercent:     "Percent increase over baseline",
	policy.RuleRunP95:                 "P95 limit",
	policy.RuleMonthlyBudget:          "Monthly budget",
	policy.RuleInfrastructureBudget:   "Infrastructure budget",
	policy.RuleInfrastructureIncrease: "Infrastructure increase",
	policy.RuleModelAllowlist:         "Model allowlist",
	policy.RuleAttribution:            "Attribution",
	policy.RuleCustomerPack:           "Policy pack",
}

// ruleLabel opens a rule's own line. request is the host's word for a change.
func ruleLabel(rule, request string) string {
	if rule == policy.RulePullRequestBudget {
		return capital(request) + " budget"
	}
	return ruleLabels[rule]
}

// Capital is text with its first letter in upper case.
func Capital(text string) string { return capital(text) }

// capital is text with its first letter in upper case.
func capital(text string) string {
	if text == "" {
		return ""
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

var limitNouns = map[string]string{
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

// The costroid.yml a verdict reads: a report reads the pull request's base
// branch's, and a preview the working directory's.
const (
	baseBranchConfig = "`costroid.yml` on the base branch"
	directoryConfig  = "`costroid.yml` in this directory"
)

// configRead names the costroid.yml the verdict read.
func (i Input) configRead() string {
	if i.Preview {
		return directoryConfig
	}
	return baseBranchConfig
}

// reading is what stands between the verdict sentence and the evidence, a
// paragraph each: the parts an infrastructure increase leaves out, the line
// for a recorded run or for the demo's, one sentence of reason, the rules the sentence does not name, and a next step only when
// the reader must act. The reason is the approval when one turned the check
// neutral, then who vouched for the rows, or what a report with no figures
// leaves unsaid.
// sentence is the verdict sentence as it is said: where it closes on who
// vouched for the rows, no paragraph says so a second time.
func (i Input) reading(sentence string, shown bool) []string {
	var paragraphs []string
	add := func(paragraph string) {
		if paragraph != "" {
			paragraphs = append(paragraphs, paragraph)
		}
	}
	add(i.earlierFailure())
	add(i.budgetWithout())
	add(i.unpricedChanges())
	add(i.recordedLine())
	add(i.recordingLine())
	if i.approved() {
		add(approvalLine(*i.Approval))
	}
	for _, line := range demotionLines(i.Verdict, i.request()) {
		add(line)
	}
	if i.forkHeld() {
		add(forkHeldLine(i.request()))
	}
	if i.State == Reported {
		if trust := i.trustLine(); !strings.Contains(sentence, trustClosings[trust]) {
			add(trust)
		}
	} else {
		add(i.why())
	}
	if lines := packLines(i.Verdict, shown); len(lines) > 0 {
		add(lines[0])
		add(strings.Join(lines[1:], "\n"))
	}
	add(packChangeSentence(i.Verdict, i.request()))
	add(strings.Join(i.otherRules(shown, false), " "))
	add(i.nextStep())
	return paragraphs
}

// demotionLines state the record behind each rule a ledger demoted, under the
// title: how many of the pull requests the rule failed reviewers approved, and
// when the demotion ends. The object does not count the approvers, so the
// line says what a demotion needs of them.
func demotionLines(verdict *policy.Verdict, request string) []string {
	if verdict == nil {
		return nil
	}
	var lines []string
	for _, result := range verdict.Results {
		if result.Demoted == nil {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s demoted to a warning: by the ledger's own record, reviewers from at least 2 accounts approved %d of the last %d %ss it failed, more than one in five. It warns until %s, then fails again. Add `auto_demote: false` under `policy` in `costroid.yml` to keep every rule as written.",
			ruleLabel(result.Rule, request), result.Demoted.Approved, result.Demoted.Failing, request, demotedUntil(*result.Demoted)))
	}
	return lines
}

// named reports a result the verdict sentence states in full: its figure
// against its limit, or the P95 limit's short history, which the sentence
// counts. Any other rule that could not be checked is explained by its own
// line, and so is the model list, whose line names the models.
func named(result policy.Result) bool {
	switch {
	case result.Rule == policy.RuleCustomerPack:
		return true
	case leadNouns[result.Rule] == "":
		return false
	case broken(result) || result.Outcome == policy.Pass:
		return true
	case result.Rule == policy.RuleRunP95 && result.Reason == policy.ReasonNoBaseline:
		return true
	}
	return result.Reason == policy.ReasonUnverifiedRows
}

// otherRules are the lines of the rules the verdict sentence leaves to the
// body: every rule but the one it states in full. The attribution rule only
// warns, and the reason line already says nothing outside the job checked the
// rows, so its line is left to the fold unless attribution asks for it.
func (i Input) otherRules(shown, attribution bool) []string {
	if i.Verdict == nil {
		return nil
	}
	decided, ruled := i.telling().deciding()
	_, packDecides := packDeciding(i.Verdict, i.State)
	stated := !packDecides && ruled && named(decided) && (i.State == Reported || broken(decided))
	if i.Reason == NoAgent && !packDecides && (!ruled || !broken(decided)) {
		decided, ruled = infrastructureDeciding(i.Verdict)
		stated = ruled && standsWithin(decided)
	}
	// The sentence names the earlier report, and no rule of this run.
	stated = stated && !i.keepsFailure()
	unread := false
	var lines []string
	for _, result := range i.Verdict.Results {
		switch {
		case stated && result.Rule == decided.Rule:
		case i.agentRuleUnread(result):
			unread = true
		case result.Rule == policy.RuleAttribution && !attribution && result.Rule != decided.Rule:
		default:
			line := resultSentence(result, i.Verdict.JoinableRows, shown, i.addedBases(), i.request(), i.budgetNoPrice().titled())
			if i.searches().tookOver(result.Rule) {
				line += " " + tookOver(i.fields().subject())
			}
			lines = append(lines, line)
		}
	}
	if unread {
		lines = append(lines, noAgentRules)
	}
	return lines
}

// attributionNote is the attribution rule's line, which the fold holds, and
// empty when the rule said nothing or the reading states it.
func (i Input) attributionNote() string {
	decided, _ := deciding(i.Verdict)
	for _, result := range i.Verdict.Results {
		if result.Rule == policy.RuleAttribution && result.Rule != decided.Rule {
			return resultSentence(result, i.Verdict.JoinableRows, false, addedBases{}, i.request(), false)
		}
	}
	return ""
}

// approvalPage says how a reviewer approves a failed check.
const approvalPage = "https://docs.costroid.com/approval"

// refusedPage is the section of the troubleshooting page that holds a refused
// artifact's line and its fix.
const refusedPage = "https://docs.costroid.com/troubleshooting#installing-the-binary"

// refusedStep is the next step after a refused artifact. No approval turns
// that check neutral, so the sentence says so and sends the reader to the
// workflow: a step of the agent's job wrote what the artifact held.
const refusedStep = "An approval does not change this check: find the step in the agent's job that wrote those entries, as [the troubleshooting page](" + refusedPage + ") says."

// nextStep is the one sentence for a reader who must act: where to look
// after a refused artifact, the file to fix when costroid.yml kept every rule
// from running, how a failure is approved, or when the warn-only period ends.
// It is empty for any other verdict. Only GitHub's check takes an approval. A
// fork's own rows leave nothing to act on: their check is neutral whether or
// not the period runs.
func (i Input) nextStep() string {
	switch {
	case i.refused():
		return refusedStep
	case i.Verdict == nil:
		return ""
	case configSentence(*i.Verdict, i.configRead()) != "":
		return configSentence(*i.Verdict, i.configRead())
	case i.forkRows:
		return ""
	case i.Verdict.Conclusion == policy.Failure && !i.approved() && i.onGitHub():
		return "[The approval page](" + approvalPage + ") says how a reviewer approves a failed check."
	case heldByWarnOnly(i.Verdict):
		return warnOnlySentence(i.Verdict.WarnOnly, i.Preview)
	}
	return ""
}

// heldByWarnOnly reports a verdict that holds a failure back for the
// warn-only period: one of Costroid's rules, or one of the pack's.
func heldByWarnOnly(verdict *policy.Verdict) bool {
	held := slices.ContainsFunc(verdict.Results, func(result policy.Result) bool { return result.HeldByWarnOnly })
	if verdict.Pack != nil {
		held = held || slices.ContainsFunc(verdict.Pack.Results, func(result policy.PackResult) bool { return result.HeldByWarnOnly })
	}
	return held
}

// packOutcomes are what a pack's result concluded, in the words of its line.
var packOutcomes = map[policy.PackOutcome]string{
	policy.PackFail: "failed",
	policy.PackWarn: "warned",
}

// packLines are the customer pack's results as a person reads them: a line
// that names the pack, then one item each with the rule, what it concluded,
// its reason and, where amounts are shown, its message as a code span, which
// is the pack's own text and can echo an amount it read. A pack that returned none says so
// in one line. A pack that did not run to its end has none, and Costroid's
// own line says why.
func packLines(verdict *policy.Verdict, shown bool) []string {
	if verdict == nil || verdict.Pack == nil || slices.ContainsFunc(verdict.Results, func(result policy.Result) bool { return result.Rule == policy.RuleCustomerPack }) {
		return nil
	}
	pack := "The policy pack `" + verdict.Pack.Path + "`"
	if len(verdict.Pack.Results) == 0 {
		return []string{pack + " returned no warning and no failure."}
	}
	lines := []string{pack + " returned:"}
	for _, result := range verdict.Pack.Results {
		line := "- `" + result.Rule + "` " + packOutcomes[result.Outcome] + " with `" + result.Reason + "`"
		if result.HeldByWarnOnly {
			line = "- `" + result.Rule + "` failed with `" + result.Reason + "`, held to a warning in the warn-only period"
		}
		if shown && result.Message != "" {
			line += ": `" + result.Message + "`"
		}
		lines = append(lines, line)
	}
	return lines
}

// packChangeSentence says why a change the pull request makes to its pack,
// or to the key that names it, does not reach its own verdict, in the words
// fromBase uses for costroid.yml. It is empty when the pull request changes
// neither.
func packChangeSentence(verdict *policy.Verdict, request string) string {
	switch {
	case verdict == nil:
		return ""
	case verdict.PackChange == policy.PackKeyChanged:
		return "A change to `" + policy.PackKey + "` in `costroid.yml` in this " + request + " applies after the merge, because the verdict reads the base branch's file."
	case verdict.PackChange == policy.PackFileChanged && verdict.Pack != nil:
		return "A change to `" + verdict.Pack.Path + "` in this " + request + " applies after the merge, because the verdict reads the base branch's file."
	}
	return ""
}

// policyNotes are the sentences on the policy that a reader opens the fold
// for: that no policy ran or no rule applied, what a budget kept on the
// agent's own rows would conclude when broken, the page that says what lets a
// rule pass, the attribution rule's line, and where the settings were read.
func (i Input) policyNotes() string {
	if i.Verdict == nil {
		return "No policy ran on this change."
	}
	var notes []string
	if unruled(*i.Verdict) && !i.NothingPlanned() {
		notes = append(notes, noRuleApplied(i.configRead(), i.Verdict.Config == policy.ConfigAbsent))
	}
	notes = append(notes, passNotes(*i.Verdict, i.forkRows)...)
	if attribution := i.attributionNote(); attribution != "" {
		notes = append(notes, attribution)
	}
	if i.Verdict.ConfigFromBase {
		notes = append(notes, fromBase(i.request()))
	}
	return strings.Join(notes, " ")
}

// LocalConfig names a costroid.yml read from the working tree at path: the
// default file as the one in this directory, any other by its path.
func LocalConfig(path string) string {
	if filepath.Clean(path) == "costroid.yml" {
		return directoryConfig
	}
	return "`" + path + "`"
}

// VerdictLines are what a terminal prints above the verdict sentence, one
// sentence a line: why no rule ran or that none applied, each rule the
// sentence does not name, and the warn-only period when it holds a rule. config
// names the costroid.yml the verdict read, as LocalConfig does. The verdict is
// an offline one, and the period's line is the one for it. The lines carry no
// link. They are built from the verdict's closed fields and its amounts. The
// one text from the pull request that reaches them is the address of a part
// with no price, held to the allowlist the comment holds it to.
func VerdictLines(input Input, config string) []string {
	if input.Verdict == nil {
		return nil
	}
	verdict := *input.Verdict
	var lines []string
	if problem := configSentence(verdict, config); problem != "" {
		lines = append(lines, problem)
	}
	if unruled(verdict) {
		lines = append(lines, noRuleApplied(config, verdict.Config == policy.ConfigAbsent))
	}
	lines = append(lines, packLines(&verdict, input.Amounts == AmountsShown)...)
	if change := packChangeSentence(&verdict, input.request()); change != "" {
		lines = append(lines, change)
	}
	lines = append(lines, input.otherRules(input.Amounts == AmountsShown, true)...)
	for _, left := range []string{input.budgetWithout(), input.unpricedChanges()} {
		if left != "" {
			lines = append(lines, left)
		}
	}
	if heldByWarnOnly(&verdict) {
		lines = append(lines, warnOnlySentence(verdict.WarnOnly, true))
	}
	if verdict.ConfigFromBase {
		lines = append(lines, fromBase(input.request()))
	}
	return lines
}

// fromBase says why a change to costroid.yml in the pull request does not
// reach its own verdict.
func fromBase(request string) string {
	return "A change to `costroid.yml` in this " + request + " applies after the merge, because the verdict reads the base branch's file."
}

// configSentence says why no rule ran when the costroid.yml named could not
// be used, and is empty when it could.
func configSentence(verdict policy.Verdict, config string) string {
	switch verdict.Config {
	case policy.ConfigInvalid:
		return "No rule ran, so the check concludes neutral: " + config + " is not valid, and `costroid validate` names the problem."
	case policy.ConfigUnread:
		return "No rule ran, so the check concludes neutral: " + config + " could not be read, and a missing input never blocks a merge."
	}
	return ""
}

// unruled reports a verdict whose costroid.yml was read and set nothing a
// rule reads: no rule ran but attribution, which needs no setting, and no
// customer pack.
func unruled(verdict policy.Verdict) bool {
	_, ruled := deciding(&verdict)
	return !ruled && verdict.Pack == nil && configSentence(verdict, "") == ""
}

// noRuleApplied says why no rule applied, and names the key that sets a run
// budget: the costroid.yml named sets nothing a rule reads. noFile says the
// verdict found no file where config names one, as on the pull request that
// adds it, and then the defaults are what set no budget and no limit.
func noRuleApplied(config string, noFile bool) string {
	if noFile {
		return "No rule applied: there is no " + config + ", and the defaults set no budget and no limit. " + setBudget
	}
	return "No rule applied: " + config + " sets no budget and no limit. " + setBudget
}

// addedBases are the bases a rule's USD cost adds, which its line names beside
// the amount: the run's own figures for a rule on the run, and the change's
// total for the budget on it.
type addedBases struct {
	run, total []string
	// limits are what the line's amounts are drawn beside.
	limits limitsBy
}

// addedBases are the bases of this report's run and of its change's total.
func (i Input) addedBases() addedBases {
	return addedBases{run: i.runBases(), total: i.lifetimeBases(), limits: i.limits()}
}

// runBases are the bases of the run's USD figures, which a rule on the run
// adds together, in basisOrder. Empty when the table leaves a figure out,
// whose basis the report then does not name.
func (i Input) runBases() []string {
	if i.Ledger.FiguresOmitted > 0 {
		return nil
	}
	var bases []string
	partial := i.Ledger.partial()
	for _, basis := range basisOrder {
		if slices.ContainsFunc(i.Ledger.Figures, func(figure Figure) bool {
			return figure.Currency == budgetCurrency && figure.Basis == basis
		}) {
			bases = append(bases, markedBasis(partial, budgetCurrency, basis))
		}
	}
	return bases
}

// resultSentence is a rule's own line. request is the host's word for a
// change, bases are the bases each amount it names adds, and lacks says that the
// infrastructure budget is judged without a part that has no price.
func resultSentence(result policy.Result, joinable int, shown bool, bases addedBases, request string, lacks bool) string {
	label, noun, neutral := ruleLabel(result.Rule, request), limitNouns[result.Rule], neutralClause(result.Reason)
	switch {
	case result.Rule == policy.RuleCustomerPack:
		return label + ": " + packFaultSentence(result)
	case result.Rule == policy.RuleModelAllowlist:
		return label + ": " + allowlistSentence(result)
	case result.Rule == policy.RuleInfrastructureBudget || result.Rule == policy.RuleInfrastructureIncrease:
		return label + ": " + infrastructureSentence(result, shown, lacks)
	case neutral != "" && result.CostUSD == "":
		return label + ": " + neutralWithoutFigure(result.Reason)
	case result.Rule == policy.RuleRunIncrease || result.Rule == policy.RuleRunIncreasePercent:
		if sentence := increaseSentence(result, shown, bases); sentence != "" {
			return label + ": " + sentence
		}
	case result.Rule == policy.RuleRunP95:
		if sentence := p95Sentence(result, shown, bases); sentence != "" {
			return label + ": " + sentence
		}
	case result.Rule == policy.RulePullRequestBudget:
		if sentence := pullRequestSentence(result, shown, bases, request); sentence != "" {
			return label + ": " + sentence
		}
	case result.Rule == policy.RuleMonthlyBudget:
		if sentence := monthSentence(result, shown, bases.limits, request); sentence != "" {
			return label + ": " + sentence
		}
	}
	amounts := shown && result.CostUSD != "" && result.LimitUSD != ""
	cost := bases.limits.cents(budgetCurrency, result.CostUSD) + atList(bases.run)
	switch result.Reason {
	case policy.ReasonOverLimit:
		if amounts {
			return fmt.Sprintf("%s: %s is over the %s %s.", label, cost, Money(budgetCurrency, result.LimitUSD), noun)
		}
		return fmt.Sprintf("%s: the run is over the %s.", label, noun)
	case policy.ReasonWithinLimit, policy.ReasonUnverifiedRows, policy.ReasonUnattributedRows:
		if amounts {
			return fmt.Sprintf("%s: %s is within the %s %s%s.", label, cost, Money(budgetCurrency, result.LimitUSD), noun, neutral)
		}
		return fmt.Sprintf("%s: the run is within the %s%s.", label, noun, neutral)
	case policy.ReasonNoRows:
		return label + ": this check read no rows, so it cannot pass."
	case policy.ReasonOtherCurrency:
		return label + ": rows in another currency are never held to a USD " + noun + ", so it cannot pass."
	case policy.ReasonNoLedger:
		return label + ": the month to date comes only from a ledger, and this check has none, so the rule did not run."
	}
	rows := "rows name"
	if joinable == 1 {
		rows = "row names"
	}
	return fmt.Sprintf("%s: %d %s a credential, a %s and a head commit, and stay unattributed until a ledger checks them against the job's OIDC token.", label, joinable, rows, request)
}

// packFaultSentence says why the customer pack did not run to its end, and
// what that concludes.
func packFaultSentence(result policy.Result) string {
	switch {
	case result.Reason == policy.ReasonPackInvalid && result.Line > 0:
		return fmt.Sprintf("it is not valid at line %d, so none of its rules ran.", result.Line)
	case result.Reason == policy.ReasonPackInvalid:
		return "it is not valid, so none of its rules ran."
	case result.Reason == policy.ReasonPackUnread:
		return "it could not be read, so none of its rules ran."
	}
	what := "it passed its evaluation bound on this run's rows"
	if result.Reason == policy.ReasonPackResult {
		what = "it answered with something other than its results"
	}
	if result.HeldByWarnOnly {
		return what + ", so the rule warns until the warn-only period ends, then fails."
	}
	return what + ", so the rule fails."
}

// budgetRules are the rules that hold a figure to a USD budget or threshold.
var budgetRules = []string{policy.RuleRunBudget, policy.RuleRunCostThreshold, policy.RulePullRequestBudget, policy.RuleMonthlyBudget}

// neutralClause ends the line of a rule whose limit holds, on rows that cannot
// let it pass: only the agent's job wrote them, or a ledger that checked them
// did not attribute each one. It is empty for any other reason. The pack
// reaches the two reasons only after it found the figure not over the limit.
func neutralClause(reason string) string {
	switch reason {
	case policy.ReasonUnverifiedRows:
		return ", by the job's own figures, so this rule stays neutral"
	case policy.ReasonUnattributedRows:
		return ", but a ledger did not attribute every row, so this rule stays neutral"
	}
	return ""
}

// neutralWithoutFigure says the same of a rule that states no figure.
func neutralWithoutFigure(reason string) string {
	if reason == policy.ReasonUnattributedRows {
		return "a ledger did not attribute every row, so this rule stays neutral."
	}
	return "only the job itself wrote the figures, so this rule stays neutral."
}

// policyPage says what lets a rule pass, on each trust path.
const policyPage = "https://docs.costroid.com/policy"

// setBudget names the key that sets a run budget.
const setBudget = "Set `policy.run_budget_usd` to hold each run to a budget."

// onAgentRows reports a neutral verdict that only the agent's own rows kept
// from success: each rule that ran passed, or was within its limit on rows
// the agent's job wrote. The attribution rule warns of those same rows, so
// its warning does not count against it. budget says one of the rules is a
// budget rule.
func onAgentRows(verdict policy.Verdict) (neutral, budget bool) {
	if verdict.Conclusion != policy.Neutral || packAnswered(&verdict) {
		return false, false
	}
	for _, result := range verdict.Results {
		switch {
		case result.Outcome == policy.Pass, result.Rule == policy.RuleAttribution:
		case result.Outcome == policy.Unproven && result.Reason == policy.ReasonUnverifiedRows:
			neutral = true
			budget = budget || slices.Contains(budgetRules, result.Rule)
		default:
			return false, false
		}
	}
	return neutral, budget
}

// passNotes say what a budget kept on the agent's own rows would conclude
// when broken, and which page says what lets a rule pass. They are empty for
// any verdict but one only the agent's own rows kept from success. forkRows
// says the rows are a fork's own, whose check a broken budget leaves neutral.
func passNotes(verdict policy.Verdict, forkRows bool) []string {
	neutral, budget := onAgentRows(verdict)
	if !neutral {
		return nil
	}
	var notes []string
	rule := "rule"
	if budget {
		rule = "budget"
		over := "Over budget, the rule would fail."
		switch {
		case forkRows:
			over = forkOverBudget
		case verdict.WarnOnly.Active:
			over = "Over budget, the rule would warn until the warn-only period ends, then fail."
		}
		notes = append(notes, over)
	}
	return append(notes, "[The policy page]("+policyPage+") says what lets a "+rule+" pass.")
}

// allowlistSentence names the models off the list as code spans, each through
// the allowlist every pull request string passes.
func allowlistSentence(result policy.Result) string {
	switch result.Reason {
	case policy.ReasonOutsideAllowlist:
		names := make([]string, 0, len(result.Models))
		for _, model := range result.Models {
			names = append(names, Clean(model).Code())
		}
		switch len(names) {
		case 0:
			return "the run used a model that is not on the list."
		case 1:
			return "the run used " + names[0] + ", which is not on the list."
		}
		return "the run used " + strings.Join(names, ", ") + ", which are not on the list."
	case policy.ReasonOnAllowlist:
		return "every row names a model on the list."
	case policy.ReasonUnreadableModel:
		return "a row names no model this check can read, so the rule cannot pass."
	case policy.ReasonUnverifiedRows:
		return "unchecked rows cannot show that every model was on the list."
	case policy.ReasonUnattributedRows:
		return "unattributed rows cannot show that every model was on the list."
	}
	return "this check read no rows, so it cannot pass."
}

// increaseSentence states a run against the median of earlier runs, or is
// empty for a reason every rule states alike.
func increaseSentence(result policy.Result, shown bool, bases addedBases) string {
	allowed := "the allowed increase"
	if result.LimitPercent != "" {
		allowed = result.LimitPercent + "%"
	}
	amounts := shown && result.CostUSD != "" && result.BaselineUSD != ""
	if amounts && result.LimitUSD != "" {
		allowed = Money(budgetCurrency, result.LimitUSD)
	}
	switch result.Reason {
	case policy.ReasonOverBaseline:
		if amounts {
			return fmt.Sprintf("%s%s is more than %s over the %s median of earlier runs.", bases.limits.cents(budgetCurrency, result.CostUSD), atList(bases.run), allowed, baselineFigure(result, result.BaselineUSD, bases.limits))
		}
		return fmt.Sprintf("the run is more than %s over the median of earlier runs.", allowed)
	case policy.ReasonWithinLimit, policy.ReasonUnverifiedRows, policy.ReasonUnattributedRows:
		if amounts {
			return fmt.Sprintf("%s%s is at most %s over the %s median of earlier runs%s.", bases.limits.cents(budgetCurrency, result.CostUSD), atList(bases.run), allowed, baselineFigure(result, result.BaselineUSD, bases.limits), neutralClause(result.Reason))
		}
		return fmt.Sprintf("the run is at most %s over the median of earlier runs%s.", allowed, neutralClause(result.Reason))
	case policy.ReasonNoBaseline:
		return fmt.Sprintf("no baseline of %d or more earlier runs reached this check, so the rule did not run.", policy.MinBaselineRuns)
	}
	return ""
}

// p95Sentence states a run against its P95 limit, or is empty for a reason
// every rule states alike.
func p95Sentence(result policy.Result, shown bool, bases addedBases) string {
	cost := "the run"
	if shown && result.CostUSD != "" && result.P95USD != "" {
		cost = bases.limits.cents(budgetCurrency, result.CostUSD) + atList(bases.run)
	}
	switch result.Reason {
	case policy.ReasonOverBaseline:
		return cost + " is over " + p95Limit(result, shown, bases.limits) + "."
	case policy.ReasonWithinLimit, policy.ReasonUnverifiedRows, policy.ReasonUnattributedRows:
		return cost + " is within " + p95Limit(result, shown, bases.limits) + neutralClause(result.Reason) + "."
	case policy.ReasonNoBaseline:
		return fmt.Sprintf("%d earlier runs of this agent reached this check, and the rule needs %d, so it did not run.", baselineRuns(result), policy.MinP95Runs)
	}
	return ""
}

// pullRequestSentence states the pull request's total against its budget, or
// is empty for a reason every rule states alike. The total names the bases it
// adds beside its amount, and in a sentence of their own where the amount is
// withheld.
func pullRequestSentence(result policy.Result, shown bool, bases addedBases, request string) string {
	amounts := shown && result.CostUSD != "" && result.LimitUSD != ""
	total := bases.limits.cents(budgetCurrency, result.CostUSD) + atList(bases.total)
	switch result.Reason {
	case policy.ReasonOverLimit:
		if amounts {
			return fmt.Sprintf("%s over this %s's runs is over the %s budget.", total, request, Money(budgetCurrency, result.LimitUSD))
		}
		return "this " + request + "'s runs are over the budget. " + totalBases(bases.total)
	case policy.ReasonWithinLimit, policy.ReasonUnverifiedRows, policy.ReasonUnattributedRows:
		if amounts {
			return fmt.Sprintf("%s over this %s's runs is within the %s budget%s.", total, request, Money(budgetCurrency, result.LimitUSD), neutralClause(result.Reason))
		}
		return "this " + request + "'s runs are within the budget" + neutralClause(result.Reason) + ". " + totalBases(bases.total)
	case policy.ReasonNoLifetime:
		return "this check read no total for the " + request + "'s earlier runs, so the rule did not run."
	case policy.ReasonRepeatPossible:
		return "the " + request + "'s total may count a report twice, so it cannot show the budget broken or kept."
	}
	return ""
}

// monthRuns names the runs a month's total adds up.
func monthRuns(request string) string {
	return "this month's runs on " + request + "s (UTC)"
}

// monthCost is a month's total as a sentence states it. It adds every cost
// basis, and it is the least the month can have cost where part of it was not
// read.
func monthCost(result policy.Result, limits limitsBy) string {
	cost := limits.cents(budgetCurrency, result.CostUSD) + atList(nil)
	if result.InPart {
		return "at least " + cost
	}
	return cost
}

// monthSentence states the month's total against the monthly budget, or is
// empty for a reason every rule states alike.
func monthSentence(result policy.Result, shown bool, limits limitsBy, request string) string {
	amounts := shown && result.CostUSD != "" && result.LimitUSD != ""
	runs := monthRuns(request)
	switch result.Reason {
	case policy.ReasonOverLimit:
		if amounts {
			return fmt.Sprintf("%s over %s is over the %s budget.", monthCost(result, limits), runs, Money(budgetCurrency, result.LimitUSD))
		}
		return runs + " are over the budget. " + totalBases(nil)
	case policy.ReasonWithinLimit, policy.ReasonUnverifiedRows, policy.ReasonUnattributedRows:
		if amounts {
			return fmt.Sprintf("%s over %s is within the %s budget%s.", monthCost(result, limits), runs, Money(budgetCurrency, result.LimitUSD), neutralClause(result.Reason))
		}
		return runs + " are within the budget" + neutralClause(result.Reason) + ". " + totalBases(nil)
	case policy.ReasonMonthInPart:
		if amounts {
			return fmt.Sprintf("%s over %s is within the %s budget, but part of the month could not be read, so this rule cannot pass.", monthCost(result, limits), runs, Money(budgetCurrency, result.LimitUSD))
		}
		return "part of the month could not be read, so " + runs + " cannot show the budget kept."
	case policy.ReasonNoMonth:
		return "this check read no total for " + runs + ", so the rule did not run."
	}
	return ""
}

// basisOrder is the order totalBases names the bases in.
var basisOrder = []string{"measured", "list_equivalent", "billed", "estimate", "derived"}

// lifetimeBases are the bases of the pull request's USD figures, which the
// pull request budget adds together, in basisOrder. Empty when no lifetime
// was read.
func (i Input) lifetimeBases() []string {
	if i.Lifetime == nil {
		return nil
	}
	var bases []string
	partial := i.Ledger.partial()
	for _, basis := range basisOrder {
		for _, figure := range i.Lifetime.Figures {
			if figure.Currency == budgetCurrency && figure.Basis == basis {
				bases = append(bases, markedBasis(partial, budgetCurrency, basis))
				break
			}
		}
	}
	return bases
}

// totalBases says which bases the pull request's total adds where its amount
// is withheld, so the total never reads as one basis when it holds several.
// Beside an amount, atList names them.
func totalBases(bases []string) string {
	switch len(bases) {
	case 0:
		return "The total adds every basis together, at list."
	case 1:
		return "The total is at list (" + basisLabel(bases[0]) + ")."
	}
	labels := make([]string, len(bases))
	for index, basis := range bases {
		labels[index], _, _ = strings.Cut(basisLabel(basis), ",")
	}
	return "The total adds " + listed(labels, 0) + " together, at list."
}

// enforceNow is the one line that ends the warn-only period.
const enforceNow = "Add `enforce: true` under `policy` in `costroid.yml` to enforce now."

// warnOnlySentence says why a rule that fails only warns, and the one line
// that ends the period. A report in a job speaks of its own workflow. offline
// says the verdict is costroid policy's or a preview's: no host was asked for
// the commit that starts the period, and the reader may have no workflow, so
// the line states the rule and that no such commit is read.
func warnOnlySentence(period policy.WarnOnly, offline bool) string {
	days := int(policy.WarnOnlyPeriod.Hours() / 24)
	switch period.Reason {
	case policy.PeriodNotOnBase:
		return "Warn-only: this workflow is not on the base branch yet, so a rule that fails warns. " + enforceNow
	case policy.PeriodRunning:
		ends, err := time.Parse(time.RFC3339, period.Ends)
		if err == nil {
			return fmt.Sprintf("Warn-only until %s: for %d days from the commit that added this workflow to the base branch, a rule that fails warns. %s",
				ends.UTC().Format(instantLayout), days, enforceNow)
		}
	}
	if offline {
		return fmt.Sprintf("Warn-only: for %d days from the commit that adds the workflow to the base branch, a rule that fails warns, and no such commit is read here. %s", days, enforceNow)
	}
	return "Warn-only: the commit that added this workflow to the base branch could not be read, so a rule that fails warns. " + enforceNow
}
