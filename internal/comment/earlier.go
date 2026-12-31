package comment

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/vcs"
)

// Earlier is what the reports before this one said of the same commit, which a
// run that a person's comment or review starts does not replace: the failure
// of the newest, the newest infrastructure estimate, and what the change asks of
// the clusters it is deployed to.
type Earlier struct {
	// Failed is the check run that failed, 0 for none, and FailedRules the
	// rules it failed, none when a customer pack or a refused artifact failed
	// it.
	Failed      int64
	FailedRules []string
	// FailedCommit is the earlier commit that check run is on, where an
	// infrastructure limit failed there and this commit has no estimate. It is
	// empty for a check run on the report's own commit.
	FailedCommit string
	// Unasked says that no person's words started the run that keeps the
	// failure.
	Unasked bool
	// Estimated is the check run whose rows the estimates are, 0 for none.
	Estimated        int64
	Estimates        []BlockEstimate
	EstimatesOmitted int
	// Use is what that check run says the change does to the price of use, and
	// LeftOut what it says the estimates leave out.
	Use     *focusfile.UsePrices
	LeftOut *BlockLeftOut
	// Asked is the check run that says first what the change asks of its
	// clusters, 0 for none.
	Asked    int64
	Clusters *focusfile.Kubernetes
	// Limits are the results of the infrastructure rules on the estimates.
	Limits []policy.Result
	// Held says that a limit failed on them and the check did not, as on a
	// fork's own rows.
	Held bool
	// Judged says that the report's own commit has a report already that kept no
	// failure of an earlier commit, as the one a push starts. A push is judged
	// by itself.
	Judged bool
	// ActsOn are the ids of the opportunities that check run says the change
	// acts on. The comment names them again, because it takes the place of the
	// one costroid merged would have read them from.
	ActsOn []string
}

// BlockEarlier names the check runs that a report took a failure, the estimates
// or the clusters from: on this commit, or on FailedHeadSHA where it names one.
// No object before result/0.25 holds it, none before 0.26 FailedHeadSHA, and none
// before 0.27 KubernetesCheckRunID.
type BlockEarlier struct {
	FailedCheckRunID     int64  `json:"failed_check_run_id,omitempty"`
	FailedHeadSHA        string `json:"failed_head_sha,omitempty"`
	EstimatesCheckRunID  int64  `json:"estimates_check_run_id,omitempty"`
	KubernetesCheckRunID int64  `json:"kubernetes_check_run_id,omitempty"`
}

// block is what the object states of it, nil when the report took nothing.
func (e Earlier) block() *BlockEarlier {
	if e.Failed == 0 && e.Estimated == 0 && e.Asked == 0 {
		return nil
	}
	return &BlockEarlier{FailedCheckRunID: e.Failed, FailedHeadSHA: e.FailedCommit, EstimatesCheckRunID: e.Estimated, KubernetesCheckRunID: e.Asked}
}

// Failure is the check run that failed, by the object check run id carries,
// and the rules it failed. A report that keeps an earlier failure names that
// check run and no rule. It is 0 on an object that did not fail, and on one
// that keeps the failure of an earlier commit: the next report reads that commit
// itself. An approval leaves the failure of the policy as it is, and so does
// this.
func (b Block) Failure(id int64) (check int64, rules []string) {
	if b.Policy != nil {
		for _, result := range b.Policy.Results {
			if result.Outcome == policy.Fail && ruleNouns[result.Rule] != "" || result.Outcome == policy.Fail && result.Rule == policy.RulePullRequestBudget {
				rules = append(rules, result.Rule)
			}
		}
	}
	switch {
	case b.verdict() != policy.Failure && b.RunReason != ArtifactRefused:
		return 0, nil
	case b.keepsFailure() && b.Earlier.FailedHeadSHA != "":
		return 0, nil
	case b.keepsFailure():
		return b.Earlier.FailedCheckRunID, nil
	}
	return id, rules
}

// Estimated is what the object check run id carries says of the
// infrastructure, false when it states no estimate a reader can take. A check
// run is a claim, so every word of it that a comment would repeat is held to
// its form first.
func (b Block) Estimated(id int64) (Earlier, bool) {
	if b.Earlier != nil && b.Earlier.EstimatesCheckRunID != 0 {
		id = b.Earlier.EstimatesCheckRunID
	}
	taken := Earlier{Estimated: id, Estimates: b.Estimates, EstimatesOmitted: b.EstimatesOmitted}
	figures := false
	for _, estimate := range b.Estimates {
		if !estimate.wellFormed() {
			return Earlier{}, false
		}
		figures = figures || estimate.Reason == ""
	}
	if !figures {
		return Earlier{}, false
	}
	if b.PriceOfUse != nil {
		if b.PriceOfUse.Check() != nil {
			return Earlier{}, false
		}
		taken.Use = b.PriceOfUse
	}
	if b.LeftOut != nil {
		if b.LeftOut.check() != nil {
			return Earlier{}, false
		}
		taken.LeftOut = b.LeftOut
	}
	if b.Policy != nil {
		for _, result := range b.Policy.Results {
			if slices.Contains(infrastructureRules, result.Rule) && limitWellFormed(result) {
				taken.Limits = append(taken.Limits, result)
				taken.Held = taken.Held || result.Outcome == policy.Fail && b.verdict() != policy.Failure
			}
		}
	}
	return taken, true
}

// Asked is what the object check run id carries says the change asks of its
// clusters, and the check run that says so first. It is nil when the object says
// nothing of them that a reader can take. An object older than result/v0.29 does
// not say what the estimate leaves out of them.
func (b Block) Asked(id int64) (*focusfile.Kubernetes, int64) {
	if b.Kubernetes == nil || b.Kubernetes.Check() != nil {
		return nil, 0
	}
	if b.Earlier != nil && b.Earlier.KubernetesCheckRunID != 0 {
		id = b.Earlier.KubernetesCheckRunID
	}
	asked := *b.Kubernetes
	if slices.Index(knownSchemas, b.Schema) < slices.Index(knownSchemas, schemaV029) {
		asked.Deployments = slices.Clone(asked.Deployments)
		for n := range asked.Deployments {
			asked.Deployments[n].NotPriced.Of = focusfile.NotPricedUntold
		}
	}
	return &asked, id
}

// ActsOn are the ids of the opportunities the object says the change acts on,
// each once.
func (b Block) ActsOn() []string {
	if b.Opportunities == nil {
		return nil
	}
	return actsOn(b.Opportunities.Entries)
}

// wellFormed holds an estimate of a check run's object to what a report writes.
func (e BlockEstimate) wellFormed() bool {
	if e.Reason != "" {
		return e.Reason != focusfile.ReasonNoTime && focusfile.EstimateNote{Reason: e.Reason}.Sentence() != "" && len(e.Projects) <= focusfile.MaxMissing && e.ProjectsOmitted >= 0 &&
			!slices.ContainsFunc(e.Projects, func(project focusfile.MissingProject) bool {
				return project.Reason == focusfile.ReasonNoTime || project.Check() != nil
			})
	}
	_, err := decimal.Parse(e.ListCost)
	_, timed := e.period()
	return err == nil && timed && currencyPattern.MatchString(e.Currency) && (e.Covers == "" || Covered(e.Covers) != "") && e.LeftOut.wellFormed()
}

// limitWellFormed is wellFormed for the amounts of an infrastructure rule.
func limitWellFormed(result policy.Result) bool {
	for _, amount := range []string{result.LimitAmount, result.IncreaseAmount} {
		if _, err := decimal.ParseNumber(amount); amount != "" && err != nil {
			return false
		}
	}
	return result.LimitCurrency == "" || currencyPattern.MatchString(result.LimitCurrency)
}

// WithEarlier keeps what earlier reports said of this commit. An earlier
// failure stays one: the verdict concludes failure, and only an approval of the
// commit lets the check conclude neutral. Earlier estimates stand in place of
// the word that this run has none, and the infrastructure rules say of them
// what they said there. A run that priced a plan of its own, or that failed to,
// passes none. What the change asks of its clusters stands where this run read no
// manifests.
func (i Input) WithEarlier(earlier Earlier) Input {
	if earlier.Clusters == nil || len(i.clusters()) > 0 {
		earlier.Asked, earlier.Clusters = 0, nil
	}
	if i.refused() || i.recorded() != nil || i.Verdict == nil || earlier.block() == nil {
		return i
	}
	verdict := *i.Verdict
	if earlier.Estimated != 0 {
		i.EstimateNote = i.EstimateNote.OfClusters()
		verdict.Results = slices.Clone(verdict.Results)
		for index, result := range verdict.Results {
			at := slices.IndexFunc(earlier.Limits, func(limit policy.Result) bool { return limit.Rule == result.Rule })
			if at < 0 {
				continue
			}
			limit := earlier.Limits[at]
			if limit.HeldByWarnOnly && !verdict.WarnOnly.Active {
				// The warn-only period has ended since.
				limit.Outcome, limit.HeldByWarnOnly = policy.Fail, false
			}
			if verdict.Results[index] = limit; limit.Outcome == policy.Fail && !earlier.Held {
				verdict.Conclusion = policy.Failure
			}
		}
	}
	if earlier.Clusters != nil {
		i.EstimateNote = i.EstimateNote.AskedOf(*earlier.Clusters)
	}
	if earlier.Failed != 0 {
		verdict.Conclusion = policy.Failure
	}
	i.Verdict, i.earlier = &verdict, earlier
	return i
}

// Failed is a check run that failed on the report's own commit and the rules it
// failed, none when a customer pack or a refused artifact failed it. Repeated
// says that this report is of a later attempt of the CI run that posted it.
type Failed struct {
	Check    int64
	Rules    []string
	Repeated bool
}

// WithStanding keeps the newest failure of standing that this run does not
// clear, so that its check does not hide it. An attempt that judges the rules
// that failed clears an earlier attempt's failure. No other run does, because
// what failed there was that run's own.
func (i Input) WithStanding(standing []Failed) Input {
	for _, failed := range standing {
		if !failed.Repeated || !Judges(i.Verdict, failed.Rules) {
			return i.WithEarlier(Earlier{Failed: failed.Check, FailedRules: failed.Rules, Unasked: true})
		}
	}
	return i
}

// unjudged are the reasons of a rule that had no figure to hold to its limit.
var unjudged = []string{
	policy.ReasonNoRows, policy.ReasonNoRunRows, policy.ReasonNoEstimate, policy.ReasonNoBaseline, policy.ReasonNoLifetime,
	policy.ReasonNoLedger, policy.ReasonOtherPeriod, policy.ReasonOtherCurrency, policy.ReasonNoPriorCost,
	policy.ReasonNoMonth, policy.ReasonMonthInPart,
}

// Judges reports a verdict that held a figure to each of the rules, or whose
// settings no longer set it. A failure that names no rule needs a run that was
// held to one, or to a pack.
func Judges(verdict *policy.Verdict, rules []string) bool {
	if verdict == nil || verdict.Config == policy.ConfigUnread || verdict.Config == policy.ConfigInvalid {
		return false
	}
	judged := func(result policy.Result) bool { return !slices.Contains(unjudged, result.Reason) }
	if len(rules) == 0 {
		return slices.ContainsFunc(verdict.Results, judged) || verdict.Pack != nil && len(verdict.Pack.Results) > 0
	}
	return !slices.ContainsFunc(verdict.Results, func(result policy.Result) bool {
		return slices.Contains(rules, result.Rule) && !judged(result)
	})
}

// Repeats reports a later attempt of the run before. Two reports of one attempt
// are two reports. A build system that names no run, as every one but GitHub
// Actions, builds a commit again to try again, so there a later report is one.
func (r *BlockCIRun) Repeats(before *BlockCIRun) bool {
	if r == nil && before == nil {
		return true
	}
	return r != nil && before != nil && r.ID == before.ID && r.Attempt > before.Attempt
}

// WithLastEstimate names the last estimate of an earlier commit where this one
// has none. In a run that a person's comment or review started, as started
// says, a limit that failed there still fails the check: the agent's own push
// must not clear it. An estimate of this commit does, and so do an approval of
// it, a report that a push starts, and a limit that is set no more.
func (i Input) WithLastEstimate(last *LastEstimate, started bool) Input {
	i.LastEstimate = last
	switch {
	case !started || last == nil || last.Held || last.Judged || last.figure(true, nil) == "" || !vcs.IsCommit(last.Commit):
		return i
	case i.refused() || i.recorded() != nil || i.Verdict == nil || i.Verdict.WarnOnly.Active:
		return i
	case i.earlier.Failed != 0 || i.earlier.Estimated != 0 || len(i.Ledger.Infrastructure.Figures) > 0:
		return i
	}
	rules := last.failedLimits(i.Verdict)
	if len(rules) == 0 {
		return i
	}
	i.earlier.Failed, i.earlier.FailedRules, i.earlier.FailedCommit = last.Estimated, rules, last.Commit
	verdict := *i.Verdict
	verdict.Conclusion = policy.Failure
	i.Verdict = &verdict
	return i
}

// failedLimits are the infrastructure rules that failed on the estimate and
// have none to read in the verdict.
func (l LastEstimate) failedLimits(verdict *policy.Verdict) []string {
	var rules []string
	for _, limit := range l.Limits {
		if limit.Outcome == policy.Fail && slices.ContainsFunc(verdict.Results, func(result policy.Result) bool {
			return result.Rule == limit.Rule && result.Reason == policy.ReasonNoEstimate
		}) {
			rules = append(rules, limit.Rule)
		}
	}
	return rules
}

// keepsFailure reports an object whose failure is an earlier report's.
func (b Block) keepsFailure() bool {
	return b.Earlier != nil && b.Earlier.FailedCheckRunID != 0 && !failsItself(b.Policy)
}

// failsItself reports a verdict that one of its own results fails.
func failsItself(verdict *policy.Verdict) bool {
	if verdict == nil {
		return false
	}
	return slices.ContainsFunc(verdict.Results, func(result policy.Result) bool { return result.Outcome == policy.Fail }) ||
		verdict.Pack != nil && slices.ContainsFunc(verdict.Pack.Results, func(result policy.PackResult) bool { return result.Outcome == policy.PackFail })
}

// keepsFailure reports a run that broke no rule on a commit an earlier report
// failed.
func (i Input) keepsFailure() bool {
	return i.earlier.Failed != 0 && !failsItself(i.Verdict)
}

// notCleared says what a run that a person's words start leaves as it is.
const notCleared = "A run that a comment or a review starts does not clear it."

// notHidden says what any other run leaves as it is.
const notHidden = "Another run does not clear it, and an approval of this commit does."

// stands says why the failure is still there.
func (e Earlier) stands() string {
	if e.Unasked {
		return notHidden
	}
	return notCleared
}

// noEstimate says that nobody priced the infrastructure at the commit.
const noEstimate = "this commit has no infrastructure estimate"

// keptFailure is the sentence for a run that broke no rule on a commit an earlier
// report failed.
func (b telling) keptFailure(said cut) claim {
	kept := claim{state: "Failed by an earlier report on this commit", figure: "this run has no figures", closing: Earlier{Unasked: b.unasked}.stands()}
	if b.State == Reported {
		kept.figure = b.runCost(said)
	}
	if b.Earlier.FailedHeadSHA != "" {
		kept.state, kept.closing = "Failed by an infrastructure limit on an earlier commit", "Run the plan on this commit, or approve it."
		if kept.figure = noEstimate; b.State == Reported {
			kept.figure += ". " + capital(b.runCost(said))
		}
	}
	if b.approval != nil {
		kept.state += ", approved by " + b.approval.Approver
		kept.closing = approvalCloses(*b.approval)
	}
	return kept
}

// earlierFailure is the paragraph that names the check run that failed and the
// rules it failed. It is empty where the infrastructure limits this report took
// from the same check run say it already.
func (i Input) earlierFailure() string {
	if i.earlier.Failed == 0 {
		return ""
	}
	if i.earlier.FailedCommit != "" {
		return i.earlierCommitFailure()
	}
	said := func(rule string) bool {
		return i.earlier.Failed == i.earlier.Estimated && slices.ContainsFunc(i.earlier.Limits, func(limit policy.Result) bool {
			return limit.Rule == rule && limit.Outcome == policy.Fail
		})
	}
	var nouns []string
	repeated := len(i.earlier.FailedRules) > 0
	for _, rule := range i.earlier.FailedRules {
		nouns = append(nouns, "the "+ruleNoun(rule, i.request()))
		repeated = repeated && said(rule)
	}
	if repeated {
		return ""
	}
	on, clears := "", " "+i.earlier.stands()
	if i.keepsFailure() && !i.approved() {
		// The verdict sentence says it.
		clears = ""
	}
	if len(nouns) > 0 {
		on = " on " + listed(nouns, 0)
	}
	return i.checkLink("An earlier report", i.earlier.Failed) + " on this commit failed" + on + "." + clears
}

// earlierCommitFailure is the paragraph on a limit that failed on an earlier
// commit: the estimate that broke it, why it stands, and the two ways out.
func (i Input) earlierCommitFailure() string {
	var nouns []string
	for _, rule := range i.earlier.FailedRules {
		nouns = append(nouns, "the "+ruleNoun(rule, i.request()))
	}
	text := i.checkLink("The last infrastructure estimate", i.earlier.Failed) + " of this " + i.request() + ", on commit `" + i.earlier.FailedCommit[:shortCommitLength] + "`, failed on " + listed(nouns, 0) +
		i.LastEstimate.figure(i.Amounts == AmountsShown, i.limits()) + ". " + capital(noEstimate) + ", and a push by an agent that a comment or a review started does not clear the failure."
	if !i.approved() {
		text += " Run the plan on this commit, or have a reviewer approve it."
	}
	return text
}

// earlierEstimates are the lines for the estimates of an earlier report, in the
// place and the words of this run's own. The check run holds the table.
func (i Input) earlierEstimates(shown bool) []string {
	source := ", as " + i.checkLink("an earlier report", i.earlier.Estimated) + " on the same commit states it."
	var lines []string
	missing := ""
	for _, estimate := range i.earlier.Estimates {
		if estimate.Reason != "" {
			missing = "Another infrastructure estimate was not available there" + missingProjects(&focusfile.EstimateNote{Reason: estimate.Reason, Projects: estimate.Projects, ProjectsMore: estimate.ProjectsOmitted}, i.OwnBranch) + "."
			continue
		}
		period, _ := estimate.period()
		figure := ": " + i.limits().cents(estimate.Currency, estimate.ListCost)
		if !shown {
			figure = ", in " + estimate.Currency
		}
		lines = append(lines, "Infrastructure, estimated"+figure+" for "+period.String()+aside(estimate.Covers)+source)
	}
	if left := len(lines) - maxOpenInfrastructure; left > 0 {
		i.earlier.EstimatesOmitted += left
		lines = lines[:maxOpenInfrastructure]
	}
	if more := i.earlier.EstimatesOmitted; more > 0 {
		lines = append(lines, strconv.Itoa(more)+" more infrastructure "+plural(more, "figure is", "figures are")+" in that report.")
	}
	if left := i.earlier.LeftOut; left != nil && left.Unchanged != nil {
		lines = append(lines, left.Unchanged.Sentence(i.request()))
	}
	if missing != "" {
		lines = append(lines, missing)
	}
	if i.earlier.Use != nil && shown {
		lines = append(lines, "That report says of the change that "+i.earlier.Use.Said()+".")
	}
	if acts := len(i.earlier.ActsOn); acts > 0 && len(lines) > 0 {
		lines = append(lines, "The change acts on "+strconv.Itoa(acts)+" "+plural(acts, "opportunity", "opportunities")+" of Costroid Platform, which that report names.")
	}
	return lines
}

// LastEstimate is the newest infrastructure estimate a report gave an earlier
// commit of the pull request, for a report whose own commit has none.
type LastEstimate struct {
	Commit string
	Earlier
}

// lastEstimate is the line that says the commit has no estimate and names the
// last one, with each limit it broke. It is empty where the commit has one,
// where the job says that there was nothing to price, and where no earlier
// commit had one.
func (i Input) lastEstimate(shown bool) string {
	last := i.LastEstimate
	switch {
	case last == nil || !vcs.IsCommit(last.Commit) || i.refused() || i.recorded() != nil:
		return ""
	case len(i.Ledger.Infrastructure.Figures) > 0 || i.earlier.Estimated != 0:
		return ""
	case i.earlier.FailedCommit != "":
		// The reason under the verdict says it.
		return ""
	case i.EstimateNote != nil && (i.EstimateNote.Reason == focusfile.ReasonNoProject || i.EstimateNote.Reason == focusfile.ReasonUnchanged):
		return ""
	}
	figure := last.figure(shown, i.limits())
	if figure == "" {
		return ""
	}
	var over []string
	for _, limit := range last.Limits {
		if limit.Reason == policy.ReasonOverLimit {
			over = append(over, "the "+ruleNoun(limit.Rule, i.request()))
		}
	}
	if len(over) > 0 {
		figure += ", over " + listed(over, 0)
	}
	return capital(noEstimate) + ". " + i.checkLink("The last one", last.Estimated) + " is on commit `" + last.Commit[:shortCommitLength] + "`" + figure + "."
}

// figure is the estimate's first figure and how many more there are, after the
// words that name it. It is empty when it has none.
func (l LastEstimate) figure(shown bool, limits limitsBy) string {
	at := slices.IndexFunc(l.Estimates, func(estimate BlockEstimate) bool { return estimate.Reason == "" })
	if at < 0 {
		return ""
	}
	estimate := l.Estimates[at]
	period, _ := estimate.period()
	figure := ": " + limits.cents(estimate.Currency, estimate.ListCost) + " estimated"
	if !shown {
		figure = ", estimated in " + estimate.Currency
	}
	figure += " for " + period.String() + aside(estimate.Covers)
	more := l.EstimatesOmitted
	for _, other := range l.Estimates[at+1:] {
		if other.Reason == "" {
			more++
		}
	}
	if more > 0 {
		figure += fmt.Sprintf(", and %d more %s", more, plural(more, "figure", "figures"))
	}
	return figure
}

// checkLink links text to a check run's page. GitHub shows a check run at
// /runs/<id> of its repository, which the run's own page names. Without one the
// text names the check run by its number.
func (i Input) checkLink(text string, id int64) string {
	number := strconv.FormatInt(id, 10)
	repository, _, found := strings.Cut(i.RunURL, "/actions/runs/")
	if !found || !runURLPattern.MatchString(i.RunURL) || len(i.RunURL) > maxRunURLLength {
		return text + " (check run " + number + ")"
	}
	return "[" + text + "](" + repository + "/runs/" + number + ")"
}
