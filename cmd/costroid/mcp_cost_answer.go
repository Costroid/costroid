package main

import (
	"cmp"
	"context"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/comment"
	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/estimate"
	"github.com/Costroid/costroid/internal/mcpserver"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/policy"
)

// answer reads what the estimate left as the policy and the comment do.
func (p pricedChange) answer(ctx context.Context, settings costSettings, stated moments) (mcpserver.CostAnswer, error) {
	read, err := readHeldRows(p.rows)
	if err != nil && read.state != comment.NoRows {
		return mcpserver.CostAnswer{}, err
	}
	usage, err := reportUsage(p.rows, read.state)
	if err != nil {
		return mcpserver.CostAnswer{}, err
	}
	verdict, err := policy.Evaluate(ctx, policy.Request{Usage: usage, Trust: policy.Unverified, Config: settings.config, Pack: settings.pack, Start: stated.start, At: stated.at})
	if err != nil {
		return mcpserver.CostAnswer{}, err
	}
	note := noteBeside(p.rows, read.ledger, io.Discard)
	answer := mcpserver.CostAnswer{
		Schema: mcpserver.CostSchema, Means: mcpserver.CostMeans,
		Month:           monthOf(read.ledger.Infrastructure.Figures),
		CheaperSettings: cheaperOf(comment.NamedCheaper(readCheaperSettings(readOpportunityNotes(p.rows, io.Discard), settings.comments(), io.Discard))),
		Prices:          p.prices(),
		Incomplete:      slices.ContainsFunc(p.results, func(r pricedResult) bool { return r.Partial }),
	}
	answer.Changes, answer.ChangesOmitted = p.changes()
	answer.NoPrice, answer.NoPriceOmitted = p.noPrice()
	answer.NeedsUsage, answer.NeedsUsageOmitted = p.needsUsage()
	if note != nil {
		answer.Kubernetes = asDrawn(note.Kubernetes)
	}
	if answer.Month == nil {
		answer.NoMonth = whyNoMonth(note)
	}
	answer.Verdict = judged{answer: answer, verdict: verdict, usage: usage, note: note, startKnown: !stated.start.At.IsZero()}.verdictOf(settings.from)
	return answer, nil
}

// asDrawn draws the price of the node that a cluster's room is worth.
func asDrawn(asks *focusfile.Kubernetes) *focusfile.Kubernetes {
	if asks == nil {
		return nil
	}
	for _, deployment := range asks.Deployments {
		if deployment.Node != nil && deployment.Node.Cost != "" {
			deployment.Node.Cost = comment.Places(deployment.Node.Cost)
		}
	}
	return asks
}

// whyNoMonth says why no figure stands, in the words of the comment.
func whyNoMonth(note *focusfile.EstimateNote) string {
	if note != nil && note.Sentence() != "" {
		return "There is no estimate: " + strings.TrimSuffix(note.Sentence()+". "+note.NoCharge(), " ")
	}
	return "There is no estimate: costroid.yml states no cluster for these manifests under kubernetes, or they ask for room on its nodes and for nothing that is billed apart."
}

// monthOf is the estimate's month as the comment states it, nil where there is
// none.
func monthOf(figures []comment.InfrastructureFigure) *mcpserver.CostMonth {
	if len(figures) == 0 {
		return nil
	}
	// One estimate has one source, one currency and one month.
	figure := figures[0]
	month := mcpserver.CostMonth{Period: figure.Period.String(), Currency: figure.Currency, Basis: figure.Basis, After: amount(figure.Cost), Covers: figure.Stated.Covers}
	if figure.Stated.Prior != nil && figure.Stated.Change != nil {
		month.Before, month.Change = amount(*figure.Stated.Prior), amount(*figure.Stated.Change)
	}
	if figure.Stated.OneSided.Sign() != 0 {
		month.PricedOnOneSide = amount(figure.Stated.OneSided)
	}
	return &month
}

// prices names the prices the results are from, nil where none needed one.
func (p pricedChange) prices() *mcpserver.CostPrices {
	var from *mcpserver.CostPrices
	var oldest time.Time
	for _, result := range p.results {
		if result.BundleID == "" {
			continue
		}
		if at := result.PricesFrom; !at.IsZero() && (oldest.IsZero() || at.Before(oldest)) {
			oldest = at
		}
		from = &mcpserver.CostPrices{Bundle: result.BundleID}
	}
	if from != nil && !oldest.IsZero() {
		from.ReadOn = oldest.Format(time.DateOnly)
	}
	return from
}

// maxCostChanges bounds the changes an answer names, and maxCostNames the
// parts with no price and those that wait for a usage key, each.
const (
	maxCostChanges = 10
	maxCostNames   = 50
)

// currencyOfPrices is the currency of every price of an estimate.
const currencyOfPrices = "USD"

// amount draws an amount as the comment does, so that an agent quotes the words
// a reader of the pull request finds there.
func amount(exact decimal.Decimal) string { return comment.Places(exact.String()) }

func total(parts []estimate.Priced) decimal.Decimal {
	var sum decimal.Decimal
	for _, part := range parts {
		sum = sum.Add(part.Cost)
	}
	return sum
}

func sizeOf(amount decimal.Decimal) decimal.Decimal {
	if amount.Sign() < 0 {
		return decimal.Decimal{}.Sub(amount)
	}
	return amount
}

// changes are the resources whose month the change moves, what it adds the most
// to first and then what it takes the most from, and how many are not named.
func (p pricedChange) changes() ([]mcpserver.CostChange, int) {
	type moved struct {
		by   decimal.Decimal
		says mcpserver.CostChange
	}
	var all []moved
	for _, result := range p.results {
		for _, resource := range result.Sorted() {
			before, after := total(resource.Before), total(resource.After)
			by := after.Sub(before).Sub(resource.OneSided)
			if by.Sign() == 0 {
				continue
			}
			all = append(all, moved{by, mcpserver.CostChange{
				Project: projectShown(result.project), Resource: addressShown(resource.Address), Type: typeShown(resource),
				Currency: currencyOfPrices, Before: amount(before), After: amount(after), Change: amount(by),
			}})
		}
	}
	slices.SortStableFunc(all, func(a, b moved) int {
		return cmp.Or(cmp.Compare(b.by.Sign(), a.by.Sign()), sizeOf(b.by).Cmp(sizeOf(a.by)))
	})
	named := []mcpserver.CostChange{}
	for _, each := range all[:min(len(all), maxCostChanges)] {
		named = append(named, each.says)
	}
	return named, len(all) - len(named)
}

// noPrice names each part with no price that the month leaves out, and each
// that the change adds, alters or removes without one, the instances of one
// block together. The ones the change moves come first.
func (p pricedChange) noPrice() ([]mcpserver.CostNoPrice, int) {
	found := tally[mcpserver.CostNoPrice]{}
	for _, result := range p.results {
		for _, resource := range result.Sorted() {
			of := mcpserver.CostNoPrice{Project: projectShown(result.project), Resource: addressShown(ofBlock(resource.Address)), Type: typeShown(resource)}
			changed := slices.Clone(resource.Unpriced)
			add := func(part string, had, byUse bool, key string) {
				of.Part, of.HadPrice, of.ByUse, of.UsageKey = part, had, byUse, key
				at := slices.Index(changed, part)
				if of.Changed = at >= 0; of.Changed {
					changed = slices.Delete(changed, at, at+1)
				}
				found.add(of, resource.Address)
			}
			for _, part := range resource.NoPrice {
				add(part.Part, part.HadPrice, false, part.Key)
			}
			for _, left := range resource.LeftOut {
				named := slices.ContainsFunc(resource.NoPrice, func(part estimate.NoPrice) bool { return part.Part == "" || part.Part == left.Component })
				if left.ByUse && left.Missing == nil && !left.Elsewhere && !left.Note && !named {
					add(left.Component, false, true, left.PickedBy)
				}
			}
			for len(changed) > 0 {
				add(changed[0], false, false, "")
			}
		}
	}
	parts, omitted := found.first(func(a, b mcpserver.CostNoPrice) bool { return a.Changed && !b.Changed })
	for n := range parts {
		parts[n].says.Count = parts[n].count
		if parts[n].count == 1 {
			parts[n].says.Resource = addressShown(parts[n].first)
		}
	}
	return says(parts), omitted
}

// needsUsage names each part charged for a use that the usage file can state.
func (p pricedChange) needsUsage() ([]mcpserver.CostUsage, int) {
	found := tally[mcpserver.CostUsage]{}
	for _, result := range p.results {
		for _, resource := range result.Sorted() {
			for _, left := range resource.LeftOut {
				if left.Missing == nil {
					continue
				}
				found.add(mcpserver.CostUsage{
					Project: projectShown(result.project), Resource: addressShown(ofBlock(resource.Address)), Type: typeShown(resource),
					Part: left.Component, UsageKey: left.Missing.Key, Currency: left.Missing.Currency, UnitPrice: amount(left.Missing.UnitPrice), Unit: left.Missing.Unit,
				}, resource.Address)
			}
		}
	}
	parts, omitted := found.first(func(_, _ mcpserver.CostUsage) bool { return false })
	for n := range parts {
		parts[n].says.Count = parts[n].count
		if parts[n].count == 1 {
			parts[n].says.Resource = addressShown(parts[n].first)
		}
	}
	return says(parts), omitted
}

// tally counts entries that say the same, in the order they came. An entry names
// the block of its resources, and keeps the address of the first.
type tally[T comparable] []tallied[T]

type tallied[T comparable] struct {
	says  T
	first string
	count int
}

func (c *tally[T]) add(entry T, address string) {
	if at := slices.IndexFunc(*c, func(held tallied[T]) bool { return held.says == entry }); at >= 0 {
		(*c)[at].count++
		return
	}
	*c = append(*c, tallied[T]{entry, address, 1})
}

// first are the maxCostNames entries to name, those that go before the others
// first, and how many are left.
func (c tally[T]) first(before func(a, b T) bool) ([]tallied[T], int) {
	slices.SortStableFunc(c, func(a, b tallied[T]) int {
		switch {
		case before(a.says, b.says):
			return -1
		case before(b.says, a.says):
			return 1
		}
		return 0
	})
	kept := min(len(c), maxCostNames)
	return c[:kept], len(c) - kept
}

func says[T comparable](entries []tallied[T]) []T {
	out := make([]T, len(entries))
	for n, entry := range entries {
		out[n] = entry.says
	}
	return out
}

// cheaperOf are the cheaper settings as the answer holds them.
func cheaperOf(entries []opportunity.CheaperEntry) []mcpserver.CostCheaper {
	out := []mcpserver.CostCheaper{}
	for _, entry := range entries {
		of := mcpserver.CostCheaper{
			Project: projectShown(entry.Project), Resource: addressShown(entry.Address), Instances: entry.Instances, AlreadyRuns: entry.AlreadyRuns,
			Currency: entry.Change.Currency, Less: comment.Places(entry.Change.ListCostDecrease), CheckFirst: []string{}, Page: entry.Page,
		}
		for _, setting := range entry.Settings {
			of.Settings = append(of.Settings, mcpserver.CostSetting(setting))
		}
		for _, kind := range entry.Check {
			of.CheckFirst = append(of.CheckFirst, entry.Words.Check[kind])
		}
		out = append(out, of)
	}
	return out
}

// An agent reads the answer, and whoever wrote the change chose the names in it.
// So a name stands in a field of its own, never in a sentence, and holds the
// characters of an address alone: no space but the one after the kind of a
// Kubernetes object, so no name reads as a sentence.
var (
	shownAddress = regexp.MustCompile(`^(?:[A-Z][A-Za-z0-9]{0,62} )?[A-Za-z0-9_][A-Za-z0-9._:/$+-]*(?:\[(?:[0-9]+|\*|"[A-Za-z0-9._:/+-]+")\][A-Za-z0-9._:/+-]*)*(?:\.\.\.#[0-9a-f]{12})?$`)
	quotedKey    = regexp.MustCompile(`\["(?:[^"\\]|\\.)*"\]`)
	plainKey     = regexp.MustCompile(`^\["[A-Za-z0-9._:/+-]+"\]$`)
)

// nameNotShown stands in for a name that passes no such test, as in the comment.
const nameNotShown = "not-shown"

func addressShown(address string) string {
	address = quotedKey.ReplaceAllStringFunc(address, func(key string) string {
		if plainKey.MatchString(key) {
			return key
		}
		return `["` + nameNotShown + `"]`
	})
	if address = estimate.RowAddress(address); !shownAddress.MatchString(address) {
		return nameNotShown
	}
	return address
}

func projectShown(project string) string {
	if project == "" {
		return ""
	}
	return string(comment.Clean(project))
}

func typeShown(resource estimate.Resource) string {
	return string(comment.Clean(cmp.Or(resource.WrittenAs, resource.Type)))
}

// judged is what a verdict is made of.
type judged struct {
	answer  mcpserver.CostAnswer
	verdict policy.Verdict
	usage   policy.Usage
	note    *focusfile.EstimateNote
	// startKnown says that the request states when the workflow was added.
	startKnown bool
}

// verdictOf says what the infrastructure limits and the repository's own pack
// make of the change, in one word where there is a limit.
func (j judged) verdictOf(from *mcpserver.CostConfig) mcpserver.CostVerdict {
	out := mcpserver.CostVerdict{Config: from, Limits: []mcpserver.CostLimit{}}
	if from == nil {
		out.Why = "This clone holds no copy of the base branch, so no limit was read and there is no word. Fetch the branch with git, or name the one the pull request goes to as base."
		return out
	}
	from.State = string(j.verdict.Config)
	for _, result := range j.verdict.Results {
		switch result.Rule {
		case policy.RuleInfrastructureBudget, policy.RuleInfrastructureIncrease:
			out.Limits = append(out.Limits, j.limit(result))
		case policy.RuleCustomerPack:
			out.Pack = append(out.Pack, mcpserver.CostPacked{Rule: result.Rule, Outcome: result.Outcome, Reason: result.Reason, HeldByWarnOnly: result.HeldByWarnOnly})
		}
	}
	if j.verdict.Pack != nil {
		for _, result := range j.verdict.Pack.Results {
			out.Pack = append(out.Pack, mcpserver.CostPacked{Rule: result.Rule, Outcome: string(result.Outcome), Reason: result.Reason, HeldByWarnOnly: result.HeldByWarnOnly})
		}
	}
	var word string
	if word, out.Why = j.word(out); word != "" {
		out.Word = &word
	}
	return out
}

// limit is one limit beside the figure the policy held to it.
func (j judged) limit(result policy.Result) mcpserver.CostLimit {
	out := mcpserver.CostLimit{
		Rule: result.Rule, Currency: result.LimitCurrency, Limit: comment.Places(result.LimitAmount),
		Outcome: result.Outcome, Reason: result.Reason, HeldByWarnOnly: result.HeldByWarnOnly,
	}
	limit, err := decimal.Parse(result.LimitAmount)
	if err != nil || result.Reason != policy.ReasonOverLimit && result.Reason != policy.ReasonUnverifiedRows && result.Reason != policy.ReasonWithinLimit {
		return out
	}
	for _, figure := range j.usage.Estimates {
		held := &figure.ListCost
		if result.Rule == policy.RuleInfrastructureIncrease {
			held = figure.Increase
		}
		if held == nil || figure.Currency != result.LimitCurrency || !figure.Monthly() {
			continue
		}
		out.Held = amount(*held)
		if left := limit.Sub(*held); left.Sign() < 0 {
			out.OverBy = amount(sizeOf(left))
		} else {
			out.Left = amount(left)
		}
	}
	return out
}

// undecided says, by the reason of the policy, why a limit can neither be said
// to hold nor to be passed.
var undecided = map[string]string{
	policy.ReasonNoEstimate:    "nothing of the change has a monthly price",
	policy.ReasonOtherCurrency: "the limit is in another currency than the prices",
	policy.ReasonOtherPeriod:   "the estimate is not of one calendar month",
	policy.ReasonNoPriorCost:   "the file does not state the cost before the change",
	policy.ReasonChangesOnly:   "the file holds only what changes, and the limit is on the whole month",
	policy.ReasonPartOnly:      "the file leaves resources out",
}

// word is the one word of a verdict and the sentence beside it. There is no word
// without a limit. No sentence holds a name of the change.
func (j judged) word(v mcpserver.CostVerdict) (word, why string) {
	switch {
	case j.verdict.Config == policy.ConfigInvalid:
		return "", "costroid.yml is not valid, so no limit was read and there is no word."
	case j.verdict.Config == policy.ConfigUnread:
		return "", "costroid.yml could not be read, so there is no word."
	case len(v.Limits)+len(v.Pack) == 0 && j.verdict.Pack == nil:
		return "", "costroid.yml sets no infrastructure limit, so there is no word: nothing here says that the change costs too much, or that it does not."
	}
	type held struct {
		outcome, reason string
		warnOnly        bool
	}
	var all []held
	for _, limit := range v.Limits {
		all = append(all, held{limit.Outcome, limit.Reason, limit.HeldByWarnOnly})
	}
	for _, result := range v.Pack {
		all = append(all, held{result.Outcome, result.Reason, result.HeldByWarnOnly})
	}
	has := func(is func(held) bool) bool { return slices.ContainsFunc(all, is) }
	switch {
	case has(func(h held) bool { return h.outcome == policy.Fail }):
		return mcpserver.WordStop, "The change passes a limit, so the check fails on it."
	case has(func(h held) bool { return h.warnOnly }):
		why = "The change passes a limit. The check only warns of it until the warn-only period ends, and fails on it after that."
		if !j.startKnown {
			why += " This answer cannot tell whether it has ended: workflow_added states when the workflow reached the base branch."
		}
		return mcpserver.WordWarn, why
	case has(func(h held) bool { return h.outcome == policy.Warn }):
		return mcpserver.WordWarn, "The repository's policy pack warns of the change."
	}
	for _, limit := range v.Limits {
		if says := undecided[limit.Reason]; says != "" {
			return mcpserver.WordWarn, "A limit cannot be held to the change: " + says + "."
		}
	}
	switch {
	case has(func(h held) bool { return h.outcome == policy.Unproven && h.reason != policy.ReasonUnverifiedRows }):
		return mcpserver.WordWarn, "The repository's policy pack did not run to its end."
	case j.note != nil && j.note.Failed():
		return mcpserver.WordWarn, "What is priced is within each limit, and a project of the change has no estimate."
	case j.answer.Incomplete:
		return mcpserver.WordWarn, "What is priced is within each limit, and the file does not hold the whole change."
	case j.answer.NoPriceOmitted > 0:
		return mcpserver.WordWarn, "What is priced is within each limit, and more parts have no price than this answer names."
	case len(j.answer.NoPrice) > 0:
		return mcpserver.WordFine, "What is priced is within each limit. The parts under no_price are not: nothing says what they cost."
	}
	return mcpserver.WordFine, "The change is within each limit."
}
