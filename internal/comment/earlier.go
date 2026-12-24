package comment

import (
	"slices"
	"strconv"
	"strings"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/policy"
)

// Earlier is what the reports before this one said of the same commit, which a
// run that a person's comment or review starts does not replace: the failure
// of the newest, and the newest infrastructure estimate.
type Earlier struct {
	// Failed is the check run that failed, 0 for none, and FailedRules the
	// rules it failed, none when a customer pack or a refused artifact failed
	// it.
	Failed      int64
	FailedRules []string
	// Estimated is the check run whose rows the estimates are, 0 for none.
	Estimated        int64
	Estimates        []BlockEstimate
	EstimatesOmitted int
	// Limits are the results of the infrastructure rules on the estimates.
	Limits []policy.Result
	// ActsOn are the ids of the opportunities that check run says the change
	// acts on. The comment names them again, because it takes the place of the
	// one costroid merged would have read them from.
	ActsOn []string
}

// BlockEarlier names the check runs on this commit that a report took a
// failure or the estimates from. Only a result/0.25 object holds it.
type BlockEarlier struct {
	FailedCheckRunID    int64 `json:"failed_check_run_id,omitempty"`
	EstimatesCheckRunID int64 `json:"estimates_check_run_id,omitempty"`
}

// block is what the object states of it, nil when the report took nothing.
func (e Earlier) block() *BlockEarlier {
	if e.Failed == 0 && e.Estimated == 0 {
		return nil
	}
	return &BlockEarlier{FailedCheckRunID: e.Failed, EstimatesCheckRunID: e.Estimated}
}

// Failure is the check run that failed, by the object check run id carries,
// and the rules it failed. A report that keeps an earlier failure names that
// check run and no rule. It is 0 on an object that did not fail. An approval
// leaves the failure of the policy as it is, and so does this.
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
	if b.Policy != nil {
		for _, result := range b.Policy.Results {
			if slices.Contains(infrastructureRules, result.Rule) && limitWellFormed(result) {
				taken.Limits = append(taken.Limits, result)
			}
		}
	}
	return taken, true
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
		return focusfile.EstimateNote{Reason: e.Reason}.Sentence() != ""
	}
	_, err := decimal.Parse(e.ListCost)
	_, timed := e.period()
	return err == nil && timed && currencyPattern.MatchString(e.Currency) && (e.Covers == "" || Covered(e.Covers) != "")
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
// passes none.
func (i Input) WithEarlier(earlier Earlier) Input {
	if i.refused() || i.recorded() != nil || i.Verdict == nil || earlier.block() == nil {
		return i
	}
	verdict := *i.Verdict
	if earlier.Estimated != 0 {
		i.EstimateNote = nil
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
			if verdict.Results[index] = limit; limit.Outcome == policy.Fail {
				verdict.Conclusion = policy.Failure
			}
		}
	}
	if earlier.Failed != 0 {
		verdict.Conclusion = policy.Failure
	}
	i.Verdict, i.earlier = &verdict, earlier
	return i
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

// keptFailure is the sentence for a run that broke no rule on a commit an earlier
// report failed.
func (b telling) keptFailure(said cut) claim {
	kept := claim{state: "Failed by an earlier report on this commit", figure: "this run has no figures", closing: notCleared}
	if b.State == Reported {
		kept.figure = b.runCost(said)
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
	on, clears := "", " "+notCleared
	if i.keepsFailure() && !i.approved() {
		// The verdict sentence says it.
		clears = ""
	}
	if len(nouns) > 0 {
		on = " on " + listed(nouns, 0)
	}
	return i.checkLink("An earlier report", i.earlier.Failed) + " on this commit failed" + on + "." + clears
}

// earlierEstimates are the lines for the estimates of an earlier report, in the
// place and the words of this run's own. The check run holds the table.
func (i Input) earlierEstimates(shown bool) []string {
	source := ", as " + i.checkLink("an earlier report", i.earlier.Estimated) + " on the same commit states it."
	var lines []string
	missing := ""
	for _, estimate := range i.earlier.Estimates {
		if estimate.Reason != "" {
			missing = "Another infrastructure estimate was not available there (" + focusfile.EstimateNote{Reason: estimate.Reason}.Sentence() + ")."
			continue
		}
		period, _ := estimate.period()
		figure := ": " + Money(estimate.Currency, estimate.ListCost)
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
	if missing != "" {
		lines = append(lines, missing)
	}
	if acts := len(i.earlier.ActsOn); acts > 0 && len(lines) > 0 {
		lines = append(lines, "The change acts on "+strconv.Itoa(acts)+" "+plural(acts, "opportunity", "opportunities")+" of Costroid Platform, which that report names.")
	}
	return lines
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
