package comment

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/adapter"
	"github.com/Costroid/costroid/internal/adapter/copilot"
	"github.com/Costroid/costroid/internal/adapter/ghaw"
	"github.com/Costroid/costroid/internal/adapter/opencode"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/opportunity"
	"github.com/Costroid/costroid/internal/policy"
	"github.com/Costroid/costroid/internal/reason"
)

// Block is the result object, the machine-readable block. Strings under Data
// originate in the pull request.
type Block struct {
	Schema      string        `json:"schema"`
	CheckRunID  *int64        `json:"check_run_id,omitempty"`
	Conclusion  *string       `json:"conclusion"`
	State       State         `json:"state"`
	Reason      Reason        `json:"reason,omitempty"`
	ReasonLine  int           `json:"reason_line,omitempty"`
	RunReason   reason.Reason `json:"run_reason,omitempty"`
	ReaderError string        `json:"reader_error,omitempty"`
	// AgentError is the class of error the agent ended with, null when the
	// run stated none.
	AgentError *BlockAgentError `json:"agent_error"`
	// AgentSkipped says whether the CI system skipped the agent's job, null
	// when the report was not told.
	AgentSkipped *bool  `json:"agent_skipped"`
	HeadSHA      string `json:"head_sha"`
	// CIRun is the run the environment names, a claim, null when it names
	// none.
	CIRun *BlockCIRun `json:"ci_run"`
	// RowsSHA256 and RowsFileSHA256 name the rows and the rows file the
	// figures were built from, null when not stated. RowsSHA256 is null
	// without figures.
	RowsSHA256     *string       `json:"rows_sha256"`
	RowsFileSHA256 *string       `json:"rows_file_sha256"`
	Amounts        string        `json:"amounts"`
	Rows           int           `json:"rows"`
	RunIdentity    string        `json:"run_identity"`
	Figures        []BlockFigure `json:"figures"`
	FiguresOmitted int           `json:"figures_omitted"`
	Cap            *BlockCap     `json:"cap"`
	Data           BlockData     `json:"data"`
	// Lifetime is the pull request's total as the comment states it, null
	// off a pull request and when amounts are withheld.
	Lifetime *BlockLifetime `json:"lifetime"`
	// Month is what the runs on the repository's pull requests cost in the
	// calendar month, up to a check run, which the next report starts from.
	// Only a result/0.33 object holds it, and none whose repository withholds
	// amounts from its comment.
	Month *BlockMonth `json:"month,omitempty"`
	// AgentStated is the agent's own figure for the run, in its own unit,
	// null when it states none and when amounts are withheld.
	AgentStated *BlockAgentStated `json:"agent_stated"`
	// Recorded names the recorded run whose rows the figures are, in place of
	// the pull request's own, null on a report on the pull request's rows.
	// A withheld copy states it too: it is no amount.
	Recorded *BlockRecorded `json:"recorded"`
	// RowsOrigin says what the rows are when they are no run's own, as the
	// row tag costroid/origin states it: recording, the rows of the demo's
	// recorded run. Only a result/0.15 object holds it, and no check run
	// carries one.
	RowsOrigin string `json:"rows_origin,omitempty"`
	// Estimates are the figures of the rows that are not an agent's, and an
	// estimate the workflow named that was not available. They stand apart
	// from Figures and are never added to them. EstimatesOmitted counts the
	// figures left out past the first maxFigures. A result/0.9 object holds
	// neither.
	Estimates        []BlockEstimate `json:"estimates"`
	EstimatesOmitted int             `json:"estimates_omitted"`
	// LeftOut names what the estimates leave out. Only a result/0.29 object
	// holds it.
	LeftOut *BlockLeftOut `json:"left_out,omitempty"`
	// PriceOfUse is what the change does to the price of the use that the
	// estimates leave out, and Kubernetes what it asks of the clusters it is
	// deployed to. Only a result/0.27 object holds them, and no copy that
	// withholds amounts holds the first.
	PriceOfUse *focusfile.UsePrices  `json:"price_of_use,omitempty"`
	Kubernetes *focusfile.Kubernetes `json:"kubernetes,omitempty"`
	// Earlier names the check runs that the report takes a failure, the
	// estimates or the clusters from. Only a result/0.25 object holds it.
	Earlier *BlockEarlier `json:"earlier,omitempty"`
	// Policy is the verdict, without its amounts when amounts are withheld.
	Policy *policy.Verdict `json:"policy,omitempty"`
	// Receipts is the receipt the pull request's author posted, read or
	// refused, apart from every field above. Only a result/0.13 object holds
	// it, and nothing above reads it.
	Receipts []BlockReceipt `json:"receipts,omitempty"`
	// Cache is how well the prompt cache worked, one entry per agent, model,
	// currency and basis, and CacheOmitted counts the entries left out. Only
	// a result/0.17 object holds them, and it holds both.
	Cache        []BlockCache `json:"cache,omitempty"`
	CacheOmitted *int         `json:"cache_omitted,omitempty"`
	// Opportunities are the savings opportunities on Costroid Platform that
	// name a resource the pull request changes, or why none was read. Only a
	// result/0.19 object holds them, and it always does.
	Opportunities *opportunity.Found `json:"opportunities,omitempty"`
	// CheaperSettings are the settings a provider gives at least the same for
	// at a lower list price, for the resources the pull request adds or
	// changes. Only a result/0.21 object holds them, and no copy that
	// withholds amounts does.
	CheaperSettings *opportunity.CheaperFound `json:"cheaper_settings,omitempty"`
	// AvoidableCharges are the charges by use of those resources that a free
	// resource beside them ends, each as the price of one unit. Only a
	// result/0.23 object holds them, and no copy that withholds amounts does.
	AvoidableCharges *opportunity.AvoidableFound `json:"avoidable_charges,omitempty"`
}

// BlockCache is one entry of a result/0.17 object's cache. Each figure is a
// decimal string rounded to four places, half to even, and stands beside the
// exact amounts it was worked out from. A copy that withholds amounts keeps
// the hit rate, which counts tokens alone, and drops every amount, every
// token count and the efficiency.
type BlockCache struct {
	Agent              Data              `json:"agent"`
	Model              Data              `json:"model"`
	Currency           string            `json:"currency"`
	CostBasis          string            `json:"cost_basis"`
	State              CacheState        `json:"state"`
	Catalogs           []Data            `json:"catalog_versions"`
	Tokens             map[string]string `json:"tokens,omitempty"`
	PromptCost         string            `json:"prompt_cost,omitempty"`
	UncachedEquivalent string            `json:"uncached_equivalent,omitempty"`
	HitRate            string            `json:"hit_rate,omitempty"`
	CostEfficiency     string            `json:"cost_efficiency,omitempty"`
	AssumedTTL         []string          `json:"assumed_ttl"`
	FallbackRows       int               `json:"fallback_rows"`
	UnpricedRows       int               `json:"unpriced_rows"`
}

// BlockEstimate is one entry of a result/0.10 object's estimates. A figure
// names its source, currency, charge period, basis and rows, and its amount
// when amounts are shown. An estimate that was not available names its
// source and Reason alone.
type BlockEstimate struct {
	Source            Data   `json:"source"`
	Currency          string `json:"currency,omitempty"`
	ChargePeriodStart string `json:"charge_period_start,omitempty"`
	ChargePeriodEnd   string `json:"charge_period_end,omitempty"`
	CostBasis         string `json:"cost_basis,omitempty"`
	ListCost          string `json:"list_cost,omitempty"`
	// Covers is what a figure holds that does not hold every resource: a
	// Covers word of focusfile, and empty otherwise.
	Covers string `json:"covers,omitempty"`
	Rows   int    `json:"rows,omitempty"`
	// LeftOut counts what ListCost does not hold, nil when the rows count
	// nothing.
	LeftOut *BlockEstimateLeftOut `json:"left_out,omitempty"`
	Reason  string                `json:"reason,omitempty"`
	// Projects are the first focusfile.MaxMissing projects that Reason is of, and
	// ProjectsOmitted counts the rest. Both are left out where the job named none.
	Projects        []focusfile.MissingProject `json:"projects,omitempty"`
	ProjectsOmitted int                        `json:"projects_omitted,omitempty"`
}

// BlockLifetime is the pull request's total, one figure per currency and
// basis, as the comment's lines state it.
type BlockLifetime struct {
	Figures        []BlockLifetimeFigure `json:"figures"`
	FiguresOmitted int                   `json:"figures_omitted"`
	Capped         bool                  `json:"capped"`
	Unread         int                   `json:"unread"`
}

// MonthPeriod is the form of a month's period, in UTC.
const MonthPeriod = "2006-01"

// BlockMonth is a month's total up to a check run.
type BlockMonth struct {
	// Period is the calendar month in UTC.
	Period string `json:"period"`
	// ListCostUSD is what the runs cost in USD at list, over every cost basis,
	// and Reports counts them.
	ListCostUSD string `json:"list_cost_usd"`
	Reports     int    `json:"reports"`
	// ThroughCheckRunID is the last check run the total reaches, and Through
	// when it started.
	ThroughCheckRunID int64  `json:"through_check_run_id"`
	Through           string `json:"through"`
	// OtherCurrency says a run recorded an amount in another currency, and
	// InPart that a run could not be read. The total leaves both out.
	OtherCurrency bool `json:"other_currency,omitempty"`
	InPart        bool `json:"in_part,omitempty"`
}

// BlockLifetimeFigure is one line of the pull request's total. MayRepeat
// says the line reads "which may include a repeated report".
type BlockLifetimeFigure struct {
	Currency  string `json:"currency"`
	CostBasis string `json:"cost_basis"`
	ListCost  string `json:"list_cost"`
	Reports   int    `json:"reports"`
	MayRepeat bool   `json:"may_repeat"`
}

// BlockAgentStated is a figure the agent stated about its own run, in its own
// unit. Costroid never converts it and never adds it to an amount.
type BlockAgentStated struct {
	Unit     string `json:"unit"`
	Quantity string `json:"quantity"`
	Source   string `json:"source"`
}

// BlockRecorded is the recorded run a report's figures are: the CI run that
// wrote its rows and the day it was recorded.
type BlockRecorded struct {
	RunID int64  `json:"run_id"`
	Date  string `json:"date"`
}

// BlockAgentError names an agent's error by its class from a closed list,
// never by the agent's own text.
type BlockAgentError struct {
	Class string `json:"class"`
}

// BlockCIRun is GitHub Actions' run id and attempt as the environment states
// them.
type BlockCIRun struct {
	ID      int64 `json:"id"`
	Attempt int   `json:"attempt"`
}

// BlockFigure is one Figure. ListCost and Tokens are empty when amounts are
// withheld.
type BlockFigure struct {
	Currency         string            `json:"currency"`
	ListCost         string            `json:"list_cost,omitempty"`
	CostBasis        string            `json:"cost_basis"`
	AttributionGrade string            `json:"attribution_grade"`
	EnforcementGrade string            `json:"enforcement_grade"`
	Rows             int               `json:"rows"`
	FallbackRows     int               `json:"fallback_rows"`
	Tokens           map[string]string `json:"tokens,omitempty"`
	// WebSearches are the web searches the figure holds rows for, nil when it
	// holds none or amounts are withheld.
	WebSearches *BlockSearches `json:"web_searches,omitempty"`
	// SearchesLeft are the web searches that no row prices, nil for none, and
	// empty when amounts are withheld.
	SearchesLeft *BlockSearchesLeft `json:"web_searches_left_out,omitempty"`
}

// BlockSearches are a figure's web searches: their number, and their part of
// its list cost.
type BlockSearches struct {
	Count    string `json:"count"`
	ListCost string `json:"list_cost"`
}

// BlockCap is the run's cap beside the figure it holds. The fields after
// EnforcementGrade are null when no single figure compares with it.
type BlockCap struct {
	Currency         string  `json:"currency"`
	Amount           string  `json:"amount"`
	EnforcementGrade *string `json:"enforcement_grade"`
	Cost             *string `json:"cost"`
	CostBasis        *string `json:"cost_basis"`
	Remainder        *string `json:"remainder"`
	Overshoot        *string `json:"overshoot"`
	OvershootTokens  *string `json:"overshoot_tokens"`
}

// BlockData holds the strings that originated in the pull request, labelled as
// data. Each one passed the allowlist.
type BlockData struct {
	Agents        []Data `json:"agents"`
	Models        []Data `json:"models"`
	ModelsOmitted int    `json:"models_omitted"`
	Catalogs      []Data `json:"catalog_versions"`
	// FallbackModels and FallbackPrices name the rows priced at the catalog's
	// fallback tier.
	FallbackModels        []Data `json:"fallback_models"`
	FallbackModelsOmitted int    `json:"fallback_models_omitted"`
	FallbackPrices        []Data `json:"fallback_price_ids"`
	FallbackPricesOmitted int    `json:"fallback_price_ids_omitted"`
}

// CheckOutput is the output of the check run.
type CheckOutput struct {
	Title   string
	Summary string
	Text    string
}

// Check renders the check output. The title is the verdict sentence, and the
// summary opens on it. Text carries the result object, with every amount in
// it whatever the comment shows.
func Check(input Input) (CheckOutput, error) {
	input, err := input.fitted()
	if err != nil {
		return CheckOutput{}, err
	}
	return input.check()
}

func (i Input) check() (CheckOutput, error) {
	block, err := i.result()
	if err != nil {
		return CheckOutput{}, err
	}
	summary, err := render("facts", i.view())
	if err != nil {
		return CheckOutput{}, err
	}
	return CheckOutput{Title: VerdictSentence(i), Summary: summary, Text: fenced(block)}, nil
}

// Result renders the result object as the check run carries it: every amount
// in it, and the check run's id once the check names it.
func Result(input Input) (string, error) {
	input, err := input.fitted()
	if err != nil {
		return "", err
	}
	return input.result()
}

func (i Input) result() (string, error) {
	i.Amounts = AmountsShown
	if !i.IDInCheck {
		i.CheckRunID = nil
	}
	return i.block()
}

// block writes the object with its receipts. A receipt makes it result/0.13,
// unless it holds a demoted result, which only 0.14 holds, its rows are a
// recording, which only 0.15 states, or it holds a value a later version
// alone holds, as 0.20 an infrastructure_increase result, the reason
// no_agent or a plan that failed, and 0.21 an estimate of only the resources
// that change, a change set with no change, a commit with no project to plan,
// an opportunity that names its project or cheaper settings, 0.22 a figure
// with web searches, 0.23 avoidable charges, 0.24 an estimate of plans a run
// left out because the change reaches more than it makes, 0.25 what the report
// takes from an earlier one on the same commit, a construct, or an
// opportunity's setting in no form of an attribute of Terraform, and 0.26 an
// earlier commit's failure that it keeps or a plan of another commit, 0.27 the
// price of use or what the change asks of a cluster, 0.28 the projects whose
// estimate is not available, 0.29 what a figure, an estimate, a cluster or a
// receipt leaves out, 0.30 what was not read or is gone, 0.31 what the change does
// not reach, 0.32 what no price matched, and 0.33 the month's total.
func (i Input) block() (string, error) {
	block := i.withReceipts(i.fields(), i.Amounts == AmountsShown)
	switch {
	case addedIn(addedValues("", block), schemaV033):
		block.Schema = schemaV033
	case addedIn(addedValues("", block), schemaV032):
		block.Schema = schemaV032
	case addedIn(addedValues("", block), schemaV031):
		block.Schema = schemaV031
	case addedIn(addedValues("", block), schemaV030):
		block.Schema = schemaV030
	case addedIn(addedValues("", block), schemaV029):
		block.Schema = schemaV029
	case addedIn(addedValues("", block), schemaV028):
		block.Schema = schemaV028
	case addedIn(addedValues("", block), schemaV027):
		block.Schema = schemaV027
	case addedIn(addedValues("", block), schemaV026):
		block.Schema = schemaV026
	case addedIn(addedValues("", block), schemaV025):
		block.Schema = schemaV025
	case addedIn(addedValues("", block), schemaV024):
		block.Schema = schemaV024
	case block.AvoidableCharges != nil:
		block.Schema = schemaV023
	case addedIn(addedValues("", block), schemaV022):
		block.Schema = schemaV022
	case block.CheaperSettings != nil, addedIn(addedValues("", block), schemaV021):
		block.Schema = schemaV021
	case addedIn(addedValues("", block), schemaV020):
		block.Schema = schemaV020
	case block.Opportunities != nil:
		block.Schema = schemaV019
	case unavailableAsV018(block):
		block.Schema = schemaV018
	case len(block.Cache) > 0:
		block.Schema = schemaV017
	case addedIn(addedValues("", block), schemaV016):
		block.Schema = schemaV016
	case block.RowsOrigin != "":
		block.Schema = schemaV015
	case addedIn(addedValues("", block), schemaV014):
		block.Schema = schemaV014
	}
	return block.encode()
}

// fields is the result object before it is written: what the machine block
// states, and what the verdict sentence is built from. It holds no receipt:
// block adds one after, so no sentence, conclusion or output reads it.
func (i Input) fields() Block {
	block := Block{
		Schema:         schema,
		CheckRunID:     i.CheckRunID,
		Conclusion:     i.conclusion(),
		State:          i.State,
		Reason:         i.Reason,
		ReasonLine:     i.ReasonLine,
		RunReason:      i.runReason(),
		ReaderError:    i.readerLine(),
		AgentError:     i.blockAgentError(),
		AgentSkipped:   i.agentSkipped(),
		HeadSHA:        i.headSHA(),
		Recorded:       i.blockRecorded(),
		RowsOrigin:     i.rowsOrigin(),
		CIRun:          i.ciRun(),
		RowsSHA256:     i.rowsDigest(),
		RowsFileSHA256: digestOrNil(i.RowsFileSHA256),
		Amounts:        amountsWithheld,
		Rows:           i.Ledger.Rows,
		RunIdentity:    artifactIdentity,
		Figures:        make([]BlockFigure, 0, len(i.Ledger.Figures)),
		FiguresOmitted: i.Ledger.FiguresOmitted,
		Data: BlockData{
			Agents:                nonNil(i.Ledger.Agents),
			Models:                nonNil(i.Ledger.Models),
			ModelsOmitted:         i.Ledger.ModelsOmitted,
			Catalogs:              nonNil(i.Ledger.Catalogs),
			FallbackModels:        nonNil(i.Ledger.FallbackModels),
			FallbackModelsOmitted: i.Ledger.FallbackModelsOmitted,
			FallbackPrices:        nonNil(i.Ledger.FallbackPrices),
			FallbackPricesOmitted: i.Ledger.FallbackPricesOmitted,
		},
	}
	shown := i.Amounts == AmountsShown
	for _, figure := range i.Ledger.Figures {
		line := BlockFigure{
			Currency:         figure.Currency,
			CostBasis:        figure.Basis,
			AttributionGrade: figure.Attribution,
			EnforcementGrade: figure.Enforcement,
			Rows:             figure.Rows,
			FallbackRows:     figure.FallbackRows,
		}
		if shown {
			line.ListCost = figure.Cost.String()
			line.Tokens = tokenStrings(figure.Tokens)
			if figure.Searched.ran() {
				line.WebSearches = &BlockSearches{Count: figure.Searched.Count.String(), ListCost: figure.Searched.Cost.String()}
			}
		}
		line.SearchesLeft = figure.SearchesLeft.block(shown)
		block.Figures = append(block.Figures, line)
	}
	if len(i.Ledger.Cache) > 0 && i.State == Reported {
		cache, omitted := blockCache(i.Ledger, shown)
		block.Cache, block.CacheOmitted = cache, &omitted
	}
	if shown {
		block.Amounts = amountsShown
		block.CheaperSettings, block.AvoidableCharges = i.CheaperSettings, i.AvoidableCharges
		block.Cap = i.capCheck().block()
		block.Lifetime = i.Lifetime.block()
		block.Month = i.Month
		if stated := i.agentStated(); stated != nil {
			block.AgentStated = &BlockAgentStated{Unit: stated.Unit, Quantity: stated.Quantity, Source: stated.Source}
		}
	}
	block.Opportunities = i.Opportunities
	if !shown {
		block.Opportunities = i.Opportunities.WithoutAmounts()
	}
	block.Policy = blockVerdict(i.Verdict, shown)
	block.Estimates = i.blockEstimates(shown)
	block.EstimatesOmitted = i.Ledger.Infrastructure.FiguresOmitted + i.earlier.EstimatesOmitted
	if figured(block.Estimates) {
		block.LeftOut = i.blockLeftOut(shown)
		if shown {
			block.PriceOfUse = i.priceOfUse()
		}
	} else if len(block.Estimates) > 0 {
		block.LeftOut = i.blockLeftOut(shown).waiting()
	}
	if clusters := i.clusters(); len(clusters) > 0 {
		for n, d := range clusters {
			clusters[n] = d.ForReport()
		}
		block.Kubernetes = &focusfile.Kubernetes{Deployments: clusters, More: i.EstimateNote.Kubernetes.More}
	}
	block.Earlier = i.earlier.block()
	switch added := addedValues("", block); {
	case addedIn(added, schemaV033):
		block.Schema = schemaV033
	case addedIn(added, schemaV032):
		block.Schema = schemaV032
	case addedIn(added, schemaV031):
		block.Schema = schemaV031
	case addedIn(added, schemaV030):
		block.Schema = schemaV030
	case addedIn(added, schemaV029):
		block.Schema = schemaV029
	case addedIn(added, schemaV028):
		block.Schema = schemaV028
	case addedIn(added, schemaV027):
		block.Schema = schemaV027
	case addedIn(added, schemaV026):
		block.Schema = schemaV026
	case addedIn(added, schemaV025):
		block.Schema = schemaV025
	case addedIn(added, schemaV024):
		block.Schema = schemaV024
	case block.AvoidableCharges != nil:
		block.Schema = schemaV023
	case addedIn(added, schemaV022):
		block.Schema = schemaV022
	case block.CheaperSettings != nil, addedIn(added, schemaV021):
		block.Schema = schemaV021
	case addedIn(added, schemaV020):
		block.Schema = schemaV020
	case block.Opportunities != nil:
		block.Schema = schemaV019
	case unavailableAsV018(block):
		block.Schema = schemaV018
	case len(block.Cache) > 0:
		block.Schema = schemaV017
	case addedIn(added, schemaV016):
		block.Schema = schemaV016
	case block.RowsOrigin != "":
		block.Schema = schemaV015
	case addedIn(added, schemaV014):
		block.Schema = schemaV014
	case addedIn(added, schemaV012):
		block.Schema = schemaV012
	case addedIn(added, schemaV011):
		block.Schema = schemaV011
	case len(block.Estimates) == 0:
		block.Schema = schemaV09
	}
	return block
}

// blockEstimates are the estimate figures the comment's infrastructure
// section states, in its order, then the estimate it says was not available.
// A figure at another basis is no estimate, and result/v0.10 holds none.
// Withheld, a figure carries no amount, as an agent's figure carries none.
func (i Input) blockEstimates(shown bool) []BlockEstimate {
	var estimates []BlockEstimate
	for _, figure := range i.Ledger.Infrastructure.Figures {
		if figure.Basis != focusfile.Basis {
			continue
		}
		estimate := BlockEstimate{
			Source:            figure.Source,
			Currency:          figure.Currency,
			ChargePeriodStart: figure.Period.Start.Format(focus.InstantLayout),
			ChargePeriodEnd:   figure.Period.End.Format(focus.InstantLayout),
			CostBasis:         figure.Basis,
			Covers:            figure.Stated.Covers,
			Rows:              figure.Rows,
			LeftOut:           figure.Stated.blockLeftOut(shown),
		}
		if shown {
			estimate.ListCost = figure.Cost.String()
		}
		estimates = append(estimates, estimate)
	}
	for _, estimate := range i.earlier.Estimates {
		if !shown {
			estimate.ListCost, estimate.LeftOut = "", estimate.LeftOut.withoutAmounts()
		}
		estimates = append(estimates, estimate)
	}
	if i.estimateUnavailable() != "" {
		estimates = append(estimates, missingEntry(*i.EstimateNote))
	}
	return estimates
}

// missingEntry is the entry of an estimate that is missing. It names the first
// focusfile.MaxMissing projects and counts the rest. A plan the run had no time
// for is, in the words of the object's schema, one more than it makes.
func missingEntry(note focusfile.EstimateNote) BlockEstimate {
	published := func(reason string) string {
		if reason == focusfile.ReasonNoTime {
			return focusfile.ReasonPastMost
		}
		return reason
	}
	named := slices.Clone(note.Projects[:min(len(note.Projects), focusfile.MaxMissing)])
	for n := range named {
		named[n].Reason = published(named[n].Reason)
	}
	return BlockEstimate{Source: Clean(note.Source), Reason: published(note.Reason), Projects: named,
		ProjectsOmitted: note.ProjectsMore + len(note.Projects) - len(named)}
}

// figured says that one of the estimates has a figure.
func figured(estimates []BlockEstimate) bool {
	return slices.ContainsFunc(estimates, func(estimate BlockEstimate) bool { return estimate.Reason == "" })
}

// priceOfUse is what the change does to the price of use, by this run's note or
// by the report its estimates are from, with each address as the comment shows
// it.
func (i Input) priceOfUse() *focusfile.UsePrices {
	use := i.earlier.Use
	if i.EstimateNote != nil && i.EstimateNote.Use != nil {
		use = i.EstimateNote.Use
	}
	if use == nil {
		return nil
	}
	cleaned := *use
	cleaned.Moves = slices.Clone(use.Moves)
	for n := range cleaned.Moves {
		move := &cleaned.Moves[n]
		move.Type = string(cleanAddress(move.Type))
		if move.Resource != "" {
			move.Resource = string(cleanAddress(move.Resource))
		}
	}
	return &cleaned
}

func (i Input) blockRecorded() *BlockRecorded {
	recorded := i.recorded()
	if recorded == nil {
		return nil
	}
	return &BlockRecorded{RunID: recorded.RunID, Date: recorded.Date}
}

// rowsOrigin is what the object states of rows that are no run's own:
// recording when every row it reports is the demo's recorded run's, and
// nothing otherwise. result/v0.15 holds recorded null beside it, and the
// preview refuses --recorded beside a recording, so an input that states
// both names the run alone and never writes an object the contract refuses.
func (i Input) rowsOrigin() string {
	if !i.recordingShown() || i.recorded() != nil {
		return ""
	}
	return policy.OriginRecording
}

// verdict is the policy's conclusion, neutral when no policy ran.
func (b Block) verdict() string {
	if b.Policy == nil {
		return policy.Neutral
	}
	return b.Policy.Conclusion
}

// ApprovedConclusion is the conclusion the check that repeats this object
// gets with the approval, nil for none.
func (b Block) ApprovedConclusion(approval *Approval) string {
	return ApprovedConclusion(b.verdict(), approval, b.HeadSHA)
}

// The versions other than result/0.10. This release writes 0.14 only for an
// object that holds a demoted result, 0.13 for one that holds a receipt, 0.12
// for one that holds a customer pack, 0.11
// for one that holds a value only 0.11 defines, 0.10 for one that states an
// estimate, and 0.9 for any other, and a pull request whose newest check a
// release that wrote an older one posted can still be approved, so
// ParseResult reads them all. 0.14 holds the fields of 0.13 and a result's
// demoted, with receipts only beside a receipt. 0.13 holds the fields of 0.12
// and receipts,
// with estimates and estimates_omitted only beside an estimate. 0.12 holds
// the fields of 0.11, policy.pack, and a customer_pack result with its four
// reasons and its line. 0.11 holds the fields of 0.10, with estimates and
// estimates_omitted only beside an estimate, and a run_p95 result with its
// three fields. 0.9
// holds every field of 0.10 but estimates and estimates_omitted. 0.8 holds an
// agent_stated from gh-aw alone. 0.7 holds no recorded either, 0.6 holds no
// agent_stated, and 0.5 holds none of rows_sha256, rows_file_sha256 and
// lifetime as well.
//
// 0.15 holds the fields of 0.14 and rows_origin. This release writes it only
// for an object whose rows are a recording. A preview prints that object and
// no job posts it, so ParseResult never reads one.
//
// 0.16 holds the fields of 0.15, with rows_origin only beside a recording,
// and an infrastructure_budget result with its two reasons and its two
// fields. This release writes it for every object that holds that result
// and no cache figure. ParseResult reads it, and refuses one whose rows are
// a recording, as it refuses 0.15.
//
// 0.17 holds the fields of 0.16 and cache with cache_omitted: how well the
// prompt cache worked per agent, model, currency and basis. This release
// writes it for every object that holds a cache figure, and ParseResult
// refuses one whose rows are a recording, as it refuses 0.15.
//
// 0.18 holds the fields of 0.17, the reason price_key_not_set, and
// prices_not_built in words that name no provider, where 0.17's name AWS's
// price list. This release writes it for every object whose estimate was
// not available for either reason. ParseResult reads a 0.17 object an
// earlier release wrote with prices_not_built, and refuses
// price_key_not_set in one.
//
// 0.19 holds the fields of 0.18 and opportunities. This release writes it for
// every report that priced a Terraform plan, whatever else the object holds,
// and ParseResult refuses one whose rows are a recording, as it refuses 0.15.
//
// 0.20 holds the fields of 0.19, with opportunities only when the report
// read them or says why not, and an infrastructure_increase result with its
// reason and its two fields. This release writes it for every object that
// holds that result, whatever else the object holds.
//
// 0.21 holds the fields of 0.20, an estimate's covers, the reasons
// infrastructure_unchanged and no_project of one that was not available, the
// reason changes_only of an infrastructure_budget result and the reason
// part_only of that rule and of infrastructure_increase, the project of an
// opportunity, and cheaper_settings. This release writes it for every object
// that holds one of them, and the two reasons of a rule only stand beside
// covers.
//
// 0.22 holds the fields of 0.21, with cheaper_settings and opportunities only
// when the report states them, and web_searches of a figure: how many it holds
// rows for and their part of its list cost. This release writes it for every
// object whose figures state one, which no copy that withholds amounts does.
//
// 0.23 holds the fields of 0.22, with web_searches only where a figure has
// some, and avoidable_charges. This release writes it for every object that
// states one, which no copy that withholds amounts does.
//
// 0.24 holds the fields of 0.23, with avoidable_charges only when the report
// states them, and the reason past_most of an estimate that was not available.
// This release writes it for every object that holds the reason.
//
// 0.25 holds the fields of 0.24, with past_most only where an estimate states
// it, and earlier: the check runs on the same commit that the report takes a
// failure or the estimates from. An opportunity's setting there can be a name
// of a template's or a program's, and an opportunity and a cheaper setting can
// name the construct that makes their resource. This release writes it for
// every object that holds one of them.
//
// 0.26 holds the fields of 0.25, with what 0.25 added only where the report
// states it, the reason other_commit of an estimate that was not available, and
// earlier.failed_head_sha: the earlier commit whose failed infrastructure limit
// the report keeps. This release writes it for every object that holds one of
// the two.
//
// 0.27 holds the fields of 0.26, with what 0.26 added only where the report
// states it, and three more: price_of_use, what the change does to the price of
// the use that the estimates leave out, kubernetes, what it asks of the clusters
// it is deployed to, and earlier.kubernetes_check_run_id, the check run that says
// so first. This release writes it for every object that holds one of them.
//
// 0.28 holds the fields of 0.27, with what 0.27 added only where the report
// states it, and the projects of an estimate that was not available. This release
// writes it for every object that names one.
//
// 0.29 holds the fields of 0.28, with what 0.28 added only where the report
// states it, and what the comment says is left out: left_out at the top, of an
// estimate and of a receipt, a figure's web_searches_left_out, a deployment's
// not_priced and the note of a custom resource. This release writes it for every
// object that holds one of them.
//
// 0.30 holds the fields of 0.29, with what 0.29 added only where the report
// states it, the parts of left_out beside no figure, and a deployment's
// values_not_read, sources_not_read and gone. This release writes it for every
// object that holds one of them.
//
// 0.31 holds the fields of 0.30, with what 0.30 added only where the report
// states it, and left_out.unchanged. This release writes it for every object
// that holds that one.
//
// 0.32 holds the fields of 0.31, with what 0.31 added only where the report
// states it, and left_out.no_price. This release writes it for every object that
// holds that one.
//
// 0.33 holds the fields of 0.32, with what 0.32 added only where the report
// states it, the month's total that the report keeps for the next one, and what
// monthly_budget answers: in_part and the reasons month_in_part and no_month.
// This release writes it for every object that holds one of them.
const (
	schemaV05  = "costroid.result/0.5"
	schemaV06  = "costroid.result/0.6"
	schemaV07  = "costroid.result/0.7"
	schemaV08  = "costroid.result/0.8"
	schemaV09  = "costroid.result/0.9"
	schemaV011 = "costroid.result/0.11"
	schemaV012 = "costroid.result/0.12"
	schemaV014 = "costroid.result/0.14"
	schemaV015 = "costroid.result/0.15"
	schemaV016 = "costroid.result/0.16"
	schemaV017 = "costroid.result/0.17"
	schemaV018 = "costroid.result/0.18"
	schemaV019 = "costroid.result/0.19"
	schemaV020 = "costroid.result/0.20"
	schemaV021 = "costroid.result/0.21"
	schemaV022 = "costroid.result/0.22"
	schemaV023 = "costroid.result/0.23"
	schemaV024 = "costroid.result/0.24"
	schemaV025 = "costroid.result/0.25"
	schemaV026 = "costroid.result/0.26"
	schemaV027 = "costroid.result/0.27"
	schemaV028 = "costroid.result/0.28"
	schemaV029 = "costroid.result/0.29"
	schemaV030 = "costroid.result/0.30"
	schemaV031 = "costroid.result/0.31"
	schemaV032 = "costroid.result/0.32"
	schemaV033 = "costroid.result/0.33"
)

var (
	// postedSchemas are the versions this release writes into a check run.
	postedSchemas = []string{schemaV09, schema, schemaV011, schemaV012, schemaV013, schemaV014, schemaV016, schemaV017, schemaV018, schemaV019, schemaV020, schemaV021, schemaV022, schemaV023, schemaV024, schemaV025, schemaV026, schemaV027, schemaV028, schemaV029, schemaV030, schemaV031, schemaV032, schemaV033}
	// readSchemas are the versions ParseResult reads, oldest first: every
	// version a check run can carry.
	readSchemas = append([]string{schemaV05, schemaV06, schemaV07, schemaV08}, postedSchemas...)
	// writtenSchemas are the versions this release writes, oldest first: the
	// posted ones and 0.15, the object of a recording, which is printed and
	// never posted.
	writtenSchemas = []string{schemaV09, schema, schemaV011, schemaV012, schemaV013, schemaV014, schemaV015, schemaV016, schemaV017, schemaV018, schemaV019, schemaV020, schemaV021, schemaV022, schemaV023, schemaV024, schemaV025, schemaV026, schemaV027, schemaV028, schemaV029, schemaV030, schemaV031, schemaV032, schemaV033}
	// knownSchemas order every version this release names, oldest first.
	knownSchemas = append([]string{schemaV05, schemaV06, schemaV07, schemaV08}, writtenSchemas...)
)

// WrittenSchemas are the versions of the result object this release writes,
// oldest first.
func WrittenSchemas() []string {
	return slices.Clone(writtenSchemas)
}

// PostedSchemas are the versions of the result object a check run this
// release posts carries, oldest first. A reader of check runs reads each, and
// never result/0.15: its figures are a recording's, and no spend of any pull
// request.
func PostedSchemas() []string {
	return slices.Clone(postedSchemas)
}

// versions names a list of versions as a sentence does.
func versions(list []string) string {
	return strings.Join(list[:len(list)-1], ", ") + " and " + list[len(list)-1]
}

// blockV09 is a Block as costroid.result/0.9 and 0.8 hold it. Its fields hide
// the Block's fields of the same name, which 0.9 does not hold, and stay nil,
// so the object leaves them out.
type blockV09 struct {
	Block
	Estimates        *struct{} `json:"estimates,omitempty"`
	EstimatesOmitted *struct{} `json:"estimates_omitted,omitempty"`
}

// blockV07 is a Block as costroid.result/0.7 holds it, as blockV09 is.
type blockV07 struct {
	Block
	Recorded         *struct{} `json:"recorded,omitempty"`
	Estimates        *struct{} `json:"estimates,omitempty"`
	EstimatesOmitted *struct{} `json:"estimates_omitted,omitempty"`
}

// blockV06 is a Block as costroid.result/0.6 holds it, as blockV09 is.
type blockV06 struct {
	Block
	AgentStated      *struct{} `json:"agent_stated,omitempty"`
	Recorded         *struct{} `json:"recorded,omitempty"`
	Estimates        *struct{} `json:"estimates,omitempty"`
	EstimatesOmitted *struct{} `json:"estimates_omitted,omitempty"`
}

// blockV05 is a Block as costroid.result/0.5 holds it, as blockV09 is.
type blockV05 struct {
	Block
	RowsSHA256       *struct{} `json:"rows_sha256,omitempty"`
	RowsFileSHA256   *struct{} `json:"rows_file_sha256,omitempty"`
	Lifetime         *struct{} `json:"lifetime,omitempty"`
	AgentStated      *struct{} `json:"agent_stated,omitempty"`
	Recorded         *struct{} `json:"recorded,omitempty"`
	Estimates        *struct{} `json:"estimates,omitempty"`
	EstimatesOmitted *struct{} `json:"estimates_omitted,omitempty"`
}

// encode writes the object as its own version lays it out.
func (b Block) encode() (string, error) {
	var object any = b
	switch b.Schema {
	case schemaV05:
		object = blockV05{Block: b}
	case schemaV06:
		object = blockV06{Block: b}
	case schemaV07:
		object = blockV07{Block: b}
	case schemaV08, schemaV09:
		object = blockV09{Block: b}
	case schemaV011, schemaV012, schemaV013, schemaV014, schemaV015, schemaV016, schemaV017, schemaV018, schemaV019, schemaV020, schemaV021, schemaV022, schemaV023, schemaV024, schemaV025, schemaV026, schemaV027, schemaV028, schemaV029, schemaV030, schemaV031, schemaV032, schemaV033:
		if len(b.Estimates) == 0 {
			object = blockV09{Block: b}
		}
	}
	encoded, err := json.MarshalIndent(object, "", "  ")
	if err != nil {
		return "", fmt.Errorf("comment: encode block: %w", err)
	}
	return string(encoded), nil
}

// statedFigure is one entry of result/v0.9's closed list of the figures an
// agent states about its own run: the agent, the one unit it states them in,
// and the sentence the check and the comment state them in, apart from every
// amount. The sentence names the agent and its unit, and never calls the
// figure the run's cost.
type statedFigure struct {
	source, unit, sentence string
}

var (
	statedFigures = []statedFigure{
		{ghaw.Name, adapter.UnitAICredits, "gh-aw stated %s AI credits for this run. Costroid does not convert credits."},
		{opencode.Name, opencode.StatedUnit, "OpenCode stated USD %s for this run by its own prices, which Costroid never adds to its own figures."},
		{copilot.Name, copilot.UnitNanoAIU, "Copilot CLI stated %s nano-AI units for this run, which Costroid never converts to dollars."},
	}
	// statedAddedIn09 are the agents whose figures result/v0.9 added.
	statedAddedIn09 = []string{opencode.Name, copilot.Name}
	// statedQuantity is result/v0.9's statedQuantity: every digit the agent
	// wrote, as a decimal string.
	statedQuantity = regexp.MustCompile(`^[0-9]{1,26}(\.[0-9]{1,32})?$`)
)

// statedEntry is the entry of statedFigures that holds the figure's agent and
// unit together.
func statedEntry(stated adapter.Stated) (statedFigure, bool) {
	index := slices.IndexFunc(statedFigures, func(known statedFigure) bool {
		return known.source == stated.Source && known.unit == stated.Unit
	})
	if index < 0 {
		return statedFigure{}, false
	}
	return statedFigures[index], true
}

// KnownStated reports a figure whose agent, unit and quantity result/v0.9
// holds together. Any other is dropped, so the object never states it.
func KnownStated(stated adapter.Stated) bool {
	_, known := statedEntry(stated)
	return known && statedQuantity.MatchString(stated.Quantity)
}

// agentStated is the agent's own figure when result/v0.9 holds it, nil
// otherwise.
func (i Input) agentStated() *adapter.Stated {
	if i.AgentStated == nil || !KnownStated(*i.AgentStated) {
		return nil
	}
	return i.AgentStated
}

// agentStatedLine states the agent's own figure on a line of its own, apart
// from every amount, and nothing when amounts are withheld.
func (i Input) agentStatedLine(shown bool) string {
	stated := i.agentStated()
	if stated == nil || !shown {
		return ""
	}
	entry, _ := statedEntry(*stated)
	return fmt.Sprintf(entry.sentence, stated.Quantity)
}

// ParseResult reads the fenced result object a check run's text carries. It
// takes an object of a version in readSchemas, and only one a release that
// writes that version would write byte for byte, so a check that repeats it
// changes nothing it does not mean to. It refuses a result/0.15 object for
// its version: no job posts one.
func ParseResult(text string) (Block, error) {
	object, fencedOpen := strings.CutPrefix(text, "```json\n")
	object, fencedClose := strings.CutSuffix(object, "\n```")
	if !fencedOpen || !fencedClose {
		return Block{}, errors.New("comment: the check run's text is not a fenced result object")
	}
	if strings.Contains(object, "`") {
		return Block{}, errors.New("comment: the result object holds a backtick")
	}
	decoder := json.NewDecoder(strings.NewReader(object))
	decoder.DisallowUnknownFields()
	var block Block
	if err := decoder.Decode(&block); err != nil {
		return Block{}, fmt.Errorf("comment: read the result object: %w", err)
	}
	read := versions(readSchemas)
	if !slices.Contains(readSchemas, block.Schema) {
		return Block{}, fmt.Errorf("comment: the result object's schema is %q, and this release reads %s", string(Clean(block.Schema)), read)
	}
	added := addedValues(object, block)
	if newer, ok := newerValue(added, block); ok {
		return Block{}, fmt.Errorf("comment: the result object holds %s, which only %s defines, so it is not one %s holds, and this release reads %s", newer.name, newer.version, block.Schema, read)
	}
	if block.Schema == schema && len(block.Estimates) == 0 {
		return Block{}, fmt.Errorf("comment: the result object states no estimate, and a release writes %s only for an object that states one", schema)
	}
	if (block.Schema == schemaV016 || block.Schema == schemaV017 || block.Schema == schemaV018 || block.Schema == schemaV019 || block.Schema == schemaV020 || block.Schema == schemaV021 || block.Schema == schemaV022 || block.Schema == schemaV023 || block.Schema == schemaV024 || block.Schema == schemaV025 || block.Schema == schemaV026 || block.Schema == schemaV027 || block.Schema == schemaV028 || block.Schema == schemaV029 || block.Schema == schemaV030 || block.Schema == schemaV031 || block.Schema == schemaV032 || block.Schema == schemaV033) && block.RowsOrigin != "" {
		return Block{}, fmt.Errorf("comment: the result object states rows_origin %q, and no job posts the object of a recording", string(Clean(block.RowsOrigin)))
	}
	for _, version := range []string{schemaV011, schemaV012, schemaV013, schemaV014, schemaV016, schemaV017, schemaV019, schemaV020, schemaV021, schemaV022, schemaV023, schemaV024, schemaV025, schemaV026, schemaV027, schemaV028, schemaV029, schemaV030, schemaV031, schemaV032, schemaV033} {
		if block.Schema == version && !addedIn(added, version) {
			return Block{}, fmt.Errorf("comment: the result object holds nothing only %s defines, and a release writes %s only for an object that does", version, version)
		}
	}
	if block.Schema == schemaV018 && !unavailableAsV018(block) {
		return Block{}, fmt.Errorf("comment: the result object holds nothing only %s defines, and a release writes %s only for an object that does", schemaV018, schemaV018)
	}
	if again, err := block.encode(); err == nil && again == object {
		return block, nil
	}
	if !slices.Contains(postedSchemas, block.Schema) {
		return Block{}, fmt.Errorf("comment: the result object is not one %s holds, and this release reads %s", block.Schema, read)
	}
	return Block{}, errors.New("comment: the result object is not one this release writes")
}

// addedValue is a value a version after 0.5 defines, and the first version
// that defines it.
type addedValue struct {
	name, version string
}

// The rules and reasons of policy.results that result/v0.6 added.
var (
	rulesAddedIn06 = []string{
		policy.RuleRunIncrease, policy.RuleRunIncreasePercent, policy.RulePullRequestBudget,
		policy.RuleMonthlyBudget, policy.RuleModelAllowlist,
	}
	reasonsAddedIn06 = []string{
		policy.ReasonOverBaseline, policy.ReasonNoBaseline, policy.ReasonNoLifetime, policy.ReasonRepeatPossible,
		policy.ReasonNoLedger, policy.ReasonOutsideAllowlist, policy.ReasonUnreadableModel, policy.ReasonOnAllowlist,
	}
	// reasonsAddedIn07 are the reasons of policy.results that result/v0.7
	// added.
	reasonsAddedIn07 = []string{policy.ReasonUnmeasuredSpend, policy.ReasonNoRunRows}
	// rulesAddedIn011 are the rules of policy.results that result/v0.11
	// added.
	rulesAddedIn011 = []string{policy.RuleRunP95}
	// reasonsAddedIn016 are the reasons of policy.results that result/v0.16
	// added with the rule infrastructure_budget.
	reasonsAddedIn016 = []string{policy.ReasonNoEstimate, policy.ReasonOtherPeriod}
	// reasonsAddedIn012 are the reasons of policy.results that result/v0.12
	// added, each of the rule customer_pack, which it added too.
	reasonsAddedIn012 = []string{policy.ReasonPackUnread, policy.ReasonPackInvalid, policy.ReasonPackBound, policy.ReasonPackResult}
	// fieldsAdded are the top-level fields a later version added. Each is
	// present in every object of that version, null or not.
	fieldsAdded = []addedValue{
		{"rows_sha256", schemaV06}, {"rows_file_sha256", schemaV06}, {"lifetime", schemaV06}, {"agent_stated", schemaV07},
		{"recorded", schemaV08}, {"estimates", schema}, {"estimates_omitted", schema}, {"receipts", schemaV013},
		{"rows_origin", schemaV015}, {"cache", schemaV017}, {"cache_omitted", schemaV017},
		{"opportunities", schemaV019}, {"cheaper_settings", schemaV021}, {"avoidable_charges", schemaV023},
		{"earlier", schemaV025}, {"price_of_use", schemaV027}, {"kubernetes", schemaV027},
		{"left_out", schemaV029}, {"month", schemaV033},
	}
)

// reasonsWrittenAsV018 are the reasons an estimate is not available that
// make an object result/0.18: the one it added, and the one whose words it
// changed.
var reasonsWrittenAsV018 = []string{focusfile.ReasonPriceKeyNotSet, focusfile.ReasonPricesNotBuilt}

// unavailableAsV018 reports an object whose estimate was not available for
// a reason this release writes as result/0.18.
func unavailableAsV018(block Block) bool {
	return slices.ContainsFunc(block.Estimates, func(estimate BlockEstimate) bool {
		return slices.Contains(reasonsWrittenAsV018, estimate.Reason)
	})
}

// newerValue is the first of the values an object holds that only a version
// after its own defines. An object holding one was not written by a release
// of its version, so ParseResult names the value it refuses for.
func newerValue(values []addedValue, block Block) (addedValue, bool) {
	own := slices.Index(knownSchemas, block.Schema)
	for _, added := range values {
		if slices.Index(knownSchemas, added.version) > own {
			return added, true
		}
	}
	return addedValue{}, false
}

// addedIn reports values that hold one only version defines first.
func addedIn(values []addedValue, version string) bool {
	return slices.ContainsFunc(values, func(value addedValue) bool { return value.version == version })
}

// addedValues lists the values the object holds that a version after 0.5
// added: a top-level field, the run reason artifact_refused, an agent_stated
// source, policy.pack, and a rule, a reason or a field of policy.results. The
// fields at the top are read from the object's text, and none from an empty
// one.
func addedValues(object string, block Block) []addedValue {
	var found []addedValue
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(object), &fields) == nil {
		for _, added := range fieldsAdded {
			if _, ok := fields[added.name]; ok {
				found = append(found, addedValue{"the field " + added.name, added.version})
			}
		}
	}
	if block.Earlier != nil && object == "" {
		found = append(found, addedValue{"the field earlier", schemaV025})
	}
	if block.PriceOfUse != nil && object == "" {
		found = append(found, addedValue{"the field price_of_use", schemaV027})
	}
	if block.Kubernetes != nil && object == "" {
		found = append(found, addedValue{"the field kubernetes", schemaV027})
	}
	if block.LeftOut != nil && object == "" {
		found = append(found, addedValue{"the field left_out", schemaV029})
	}
	if block.Month != nil && object == "" {
		found = append(found, addedValue{"the field month", schemaV033})
	}
	if block.LeftOut != nil && !figured(block.Estimates) {
		found = append(found, addedValue{"the field left_out beside no figure", schemaV030})
	}
	found = append(found, leftOutValues(block)...)
	if block.Earlier != nil && block.Earlier.FailedHeadSHA != "" {
		found = append(found, addedValue{"the field earlier.failed_head_sha", schemaV026})
	}
	if block.RunReason == ArtifactRefused {
		found = append(found, addedValue{"the run reason " + string(ArtifactRefused), schemaV06})
	}
	if block.Reason == NoAgent {
		found = append(found, addedValue{"the reason " + string(NoAgent), schemaV020})
	}
	if block.AgentStated != nil && slices.Contains(statedAddedIn09, block.AgentStated.Source) {
		found = append(found, addedValue{"the agent_stated source " + string(Clean(block.AgentStated.Source)), schemaV09})
	}
	for _, estimate := range block.Estimates {
		if estimate.Reason == focusfile.ReasonPriceKeyNotSet {
			found = append(found, addedValue{"the estimate reason " + estimate.Reason, schemaV018})
		}
		if estimate.Reason == focusfile.ReasonUnchanged || estimate.Reason == focusfile.ReasonNoProject {
			found = append(found, addedValue{"the estimate reason " + estimate.Reason, schemaV021})
		}
		if estimate.Reason == focusfile.ReasonPastMost {
			found = append(found, addedValue{"the estimate reason " + estimate.Reason, schemaV024})
		}
		if estimate.Reason == focusfile.ReasonOtherCommit {
			found = append(found, addedValue{"the estimate reason " + estimate.Reason, schemaV026})
		}
		if len(estimate.Projects) > 0 {
			found = append(found, addedValue{"the field estimates.projects", schemaV028})
		}
		if estimate.Covers != "" {
			found = append(found, addedValue{"the field estimates.covers", schemaV021})
		}
		if estimate.Reason == focusfile.ReasonPlanFailed {
			found = append(found, addedValue{"the estimate reason " + estimate.Reason, schemaV020})
		}
	}
	if slices.ContainsFunc(block.Figures, func(figure BlockFigure) bool { return figure.WebSearches != nil }) {
		found = append(found, addedValue{"the field figures.web_searches", schemaV022})
	}
	if block.Opportunities != nil && slices.ContainsFunc(block.Opportunities.Entries, func(entry opportunity.Entry) bool { return entry.Project != "" }) {
		found = append(found, addedValue{"the field opportunities.entries.project", schemaV021})
	}
	if block.Opportunities != nil {
		if slices.ContainsFunc(block.Opportunities.Entries, func(entry opportunity.Entry) bool { return entry.Construct != "" }) {
			found = append(found, addedValue{"the field opportunities.entries.construct", schemaV025})
		}
		if slices.ContainsFunc(block.Opportunities.Entries, opportunity.Entry.SetsNoAttribute) {
			found = append(found, addedValue{"an opportunity's setting in no form of an attribute of Terraform", schemaV025})
		}
		if slices.ContainsFunc(block.Opportunities.Entries, opportunity.Entry.OnADefault) {
			found = append(found, addedValue{"an opportunity's figure on a default", schemaV025})
		}
	}
	if block.CheaperSettings != nil && slices.ContainsFunc(block.CheaperSettings.Entries, func(entry opportunity.CheaperEntry) bool { return entry.Construct != "" }) {
		found = append(found, addedValue{"the field cheaper_settings.entries.construct", schemaV025})
	}
	if block.Policy == nil {
		return found
	}
	if block.Policy.Pack != nil {
		found = append(found, addedValue{"the field policy.pack", schemaV012})
	}
	for _, result := range block.Policy.Results {
		if slices.Contains(rulesAddedIn06, result.Rule) {
			found = append(found, addedValue{"the rule " + result.Rule, schemaV06})
		}
		if slices.Contains(rulesAddedIn011, result.Rule) {
			found = append(found, addedValue{"the rule " + result.Rule, schemaV011})
		}
		if result.Rule == policy.RuleCustomerPack {
			found = append(found, addedValue{"the rule " + result.Rule, schemaV012})
		}
		if result.Rule == policy.RuleInfrastructureBudget {
			found = append(found, addedValue{"the rule " + result.Rule, schemaV016})
		}
		if result.Rule == policy.RuleInfrastructureIncrease {
			found = append(found, addedValue{"the rule " + result.Rule, schemaV020})
		}
		if result.Reason == policy.ReasonNoPriorCost {
			found = append(found, addedValue{"the reason " + result.Reason, schemaV020})
		}
		if result.Reason == policy.ReasonChangesOnly || result.Reason == policy.ReasonPartOnly {
			found = append(found, addedValue{"the reason " + result.Reason, schemaV021})
		}
		if result.Reason == policy.ReasonMonthInPart || result.Reason == policy.ReasonNoMonth {
			found = append(found, addedValue{"the reason " + result.Reason, schemaV033})
		}
		if slices.Contains(reasonsAddedIn016, result.Reason) {
			found = append(found, addedValue{"the reason " + result.Reason, schemaV016})
		}
		if slices.Contains(reasonsAddedIn012, result.Reason) {
			found = append(found, addedValue{"the reason " + result.Reason, schemaV012})
		}
		if slices.Contains(reasonsAddedIn06, result.Reason) {
			found = append(found, addedValue{"the reason " + result.Reason, schemaV06})
		}
		if slices.Contains(reasonsAddedIn07, result.Reason) {
			found = append(found, addedValue{"the reason " + result.Reason, schemaV07})
		}
		for _, field := range []struct {
			name, version string
			set           bool
		}{
			{"limit_percent", schemaV06, result.LimitPercent != ""}, {"baseline_usd", schemaV06, result.BaselineUSD != ""},
			{"models", schemaV06, len(result.Models) > 0}, {"p95_usd", schemaV011, result.P95USD != ""},
			{"limit_factor", schemaV011, result.LimitFactor != ""}, {"baseline_runs", schemaV011, result.BaselineRuns != nil},
			{"line", schemaV012, result.Line != 0}, {"demoted", schemaV014, result.Demoted != nil},
			{"limit_amount", schemaV016, result.LimitAmount != ""}, {"limit_currency", schemaV016, result.LimitCurrency != ""},
			{"increase_amount", schemaV020, result.IncreaseAmount != ""}, {"unpriced_changes", schemaV020, result.UnpricedChanges != 0},
			{"in_part", schemaV033, result.InPart},
		} {
			if field.set {
				found = append(found, addedValue{"the field policy.results." + field.name, field.version})
			}
		}
	}
	return found
}

// Reconclude renders a check that repeats an earlier check run's result
// object with the conclusion an approval gives it: neutral for an approved
// failure, the policy's verdict when no approval counts. previous names the
// check run that carries the report in full. The object does not say whether
// the report's comment shows amounts, so amounts says it, as the report
// decides it. Unless it reads AmountsShown, the title and the summary name
// none.
func Reconclude(block Block, approval *Approval, amounts Amounts, previous int64) (CheckOutput, error) {
	verdict := block.verdict()
	searches := block.budgetSearches().over(block.Policy, amounts == AmountsShown)
	conclusion := block.ApprovedConclusion(approval)
	block.Conclusion = &conclusion
	encoded, err := block.encode()
	// The sentence is told from the object without its receipts, as a
	// report's own is.
	block.Receipts = nil
	if err != nil {
		return CheckOutput{}, err
	}
	line := fmt.Sprintf("No approval binds commit `%s`, so the check concludes as the policy does.", block.HeadSHA[:min(len(block.HeadSHA), shortCommitLength)])
	if conclusion == verdict {
		approval = nil
	} else {
		line = approvalLine(*approval)
	}
	if amounts != AmountsShown {
		block = block.withoutAmounts()
	}
	// Only GitHub's check takes an approval.
	sentence := telling{
		Block:           block,
		approval:        approval,
		besideEstimates: figured(block.Estimates),
		request:         RequestNoun(AccountGitHub),
		searches:        searches,
		noPrice:         budgetLacks(block.Policy, lackingOf(block.Estimates, block.LeftOut)),
	}.sentence()
	summary := fmt.Sprintf("**%s**\n\n%s\n\nCheck run %d carries this report in full.\n", sentence, line, previous)
	return CheckOutput{Title: sentence, Summary: summary, Text: fenced(encoded)}, nil
}

// withoutAmounts is the object as a comment that withholds amounts copies
// it: no figure's cost, no cap, no total and no amount in the verdict.
func (b Block) withoutAmounts() Block {
	b.Amounts = amountsWithheld
	b.Figures = slices.Clone(b.Figures)
	for index := range b.Figures {
		figure := &b.Figures[index]
		figure.ListCost, figure.Tokens, figure.WebSearches = "", nil, nil
		if figure.SearchesLeft != nil {
			figure.SearchesLeft = &BlockSearchesLeft{}
		}
	}
	b.LeftOut = b.LeftOut.withoutAmounts()
	b.Cap, b.Lifetime, b.Month, b.AgentStated, b.CheaperSettings, b.AvoidableCharges, b.PriceOfUse = nil, nil, nil, nil, nil, nil, nil
	b.Kubernetes = b.Kubernetes.WithoutAmounts()
	b.Policy = blockVerdict(b.Policy, false)
	b.Opportunities = b.Opportunities.WithoutAmounts()
	b.Receipts = withoutReceiptAmounts(b.Receipts)
	b.Cache = slices.Clone(b.Cache)
	for index := range b.Cache {
		entry := &b.Cache[index]
		entry.Tokens, entry.PromptCost, entry.UncachedEquivalent, entry.CostEfficiency = nil, "", "", ""
	}
	return b
}
