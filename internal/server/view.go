package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focus"
	"github.com/Costroid/costroid/internal/store"
)

// labels are the accuracy labels of the specification's section C.
var labels = map[string]string{
	string(focus.Measured):       "Measured",
	string(focus.ListEquivalent): "List-equivalent",
	string(estimateBasis):        "Estimate",
}

// agentLine reports whether a line is an agent's. An estimate's line is not:
// it stands in the view under its own basis, and no budget reads it.
func agentLine(line *store.Line) bool {
	return line.CostBasis != string(estimateBasis)
}

type viewLine struct {
	Currency         string `json:"currency"`
	BillingAccountID string `json:"billing_account_id"`
	ServiceCategory  string `json:"service_category"`
	Agent            string `json:"agent,omitempty"`
	Model            string `json:"model,omitempty"`
	Meter            string `json:"meter"`
	Unit             string `json:"unit"`
	Label            string `json:"label"`
	CostBasis        string `json:"cost_basis"`
	CostSource       string `json:"cost_source"`
	AttributionGrade string `json:"attribution_grade"`
	RunIdentity      string `json:"run_identity"`
	BudgetEligible   bool   `json:"budget_eligible"`
	Rows             int64  `json:"rows"`
	Quantity         string `json:"quantity"`
	ListCost         string `json:"list_cost"`
	EffectiveCost    string `json:"effective_cost"`
	FirstCharge      string `json:"first_charge"`
	LastCharge       string `json:"last_charge"`
}

// basisTotal adds up one currency and one cost basis. It covers every row of
// the pull request, verified or not, so it is a reading and never a budget's
// evidence.
type basisTotal struct {
	Currency  string `json:"currency"`
	CostBasis string `json:"cost_basis"`
	Label     string `json:"label"`
	ListCost  string `json:"list_cost"`
}

type currencySpend struct {
	Currency string `json:"currency"`
	ListCost string `json:"list_cost"`
}

// The bases a budget's evidence can rest on.
const (
	budgetBasisNone       = "none"
	budgetBasisAgent      = "agent_counts"
	budgetBasisGateway    = "gateway_measured"
	budgetBasisReconciled = "reconciled"
)

// budgetView is the only part of the answer a budget rule may read. Spend is
// the eligible rows' list cost, which the agent's job counted. Evidence is
// true only when something other than the agent stands behind that spend:
// the gateway's own count for the keys of the pull request's runs, or a
// provider's report. GatewayUSD is the gateway's count, present on gateway
// evidence, and on any other basis when the counts that stand add up to more
// than nothing: pr_budget is held to it either way. A pull request with no
// eligible row has no spend for a rule to pass.
type budgetView struct {
	Evidence   bool            `json:"evidence"`
	Basis      string          `json:"basis"`
	Spend      []currencySpend `json:"spend"`
	GatewayUSD string          `json:"gateway_usd,omitempty"`
}

// measuredSpend is what the store holds of the gateway's attested spend for
// one pull request. kept is false when the store keeps none.
type measuredSpend struct {
	kept bool
	rows int64
	usd  decimal.Decimal
}

// pullRequestView is one pull request's answer. ContestedRows counts its rows
// whose id another run also stated, the ledger verifying both: each counts
// here all the same. OutrankedRows counts its rows whose charge a row sent
// with an ingest key also held, which gave way and counts nowhere.
type pullRequestView struct {
	Repository    string       `json:"repository"`
	PullRequest   string       `json:"pull_request"`
	Totals        []basisTotal `json:"totals"`
	Budget        budgetView   `json:"budget"`
	ContestedRows int64        `json:"contested_rows"`
	OutrankedRows int64        `json:"outranked_rows"`
	Lines         []viewLine   `json:"lines"`
}

func (s *Server) pullRequest(ctx context.Context, tenant store.TenantID, repo store.Repo, pr string) (pullRequestView, error) {
	lines, err := s.Ledger.PullRequest(ctx, tenant, repo, pr)
	if err != nil {
		return pullRequestView{}, err
	}
	measured, err := s.measuredSpend(ctx, tenant, repo, pr)
	if err != nil {
		return pullRequestView{}, err
	}
	view := pullRequestView{
		Repository: repo.Name, PullRequest: pr, Lines: make([]viewLine, 0, len(lines)), Totals: totalsOf(lines), Budget: budgetOf(lines, measured),
	}
	for i := range lines {
		view.Lines = append(view.Lines, viewLineOf(&lines[i]))
		view.ContestedRows += lines[i].Contested
		view.OutrankedRows += lines[i].Outranked
	}
	return view, nil
}

// totalsOf sums list cost per currency and cost basis. Neither boundary is ever
// crossed: a measured figure and a list-equivalent one are different claims.
func totalsOf(lines []store.Line) []basisTotal {
	type key struct{ currency, basis string }
	sums := map[key]decimal.Decimal{}
	var order []key
	for i := range lines {
		group := key{lines[i].Currency, lines[i].CostBasis}
		if _, seen := sums[group]; !seen {
			order = append(order, group)
		}
		sums[group] = sums[group].Add(lines[i].ListCost)
	}
	totals := make([]basisTotal, 0, len(order))
	for _, group := range order {
		totals = append(totals, basisTotal{group.currency, group.basis, labels[group.basis], sums[group].String()})
	}
	return totals
}

// readOf is the repository a request reads: the name it asks for, and under
// a CI token the id the token states for that repository, which is the
// token's own. Under an ingest key, which names a repository by its name
// alone, it is the name.
func readOf(who caller, name string) store.Repo {
	if who.identity == nil {
		return store.Repo{Name: name}
	}
	return store.Repo{Name: name, ID: who.identity.RepositoryID}
}

// measuredSpend reads the gateway's attested spend for a pull request, none
// when the store keeps no such thing.
func (s *Server) measuredSpend(ctx context.Context, tenant store.TenantID, repo store.Repo, pr string) (measuredSpend, error) {
	if s.Spend == nil {
		return measuredSpend{}, nil
	}
	rows, usd, err := s.Spend.GatewaySpend(ctx, tenant, repo, pr)
	if err != nil {
		return measuredSpend{}, fmt.Errorf("server: read the gateway's spend: %w", err)
	}
	return measuredSpend{kept: true, rows: rows, usd: usd}, nil
}

// budgetOf sums list cost per currency over an agent's eligible lines only. An
// estimate's line never counts, whatever its grade. Informational
// lines carry zero, so they never move the figure. The basis is reconciled
// when a provider's report wrote every eligible line, and gateway_measured
// when the gateway's attested count covers every eligible row and each is in
// USD, the currency of the count. Anything less is agent counts. The
// gateway's count is stated beside any basis it is more than nothing on.
func budgetOf(lines []store.Line, measured measuredSpend) budgetView {
	budget := budgetView{Basis: budgetBasisNone, Spend: []currencySpend{}}
	totals := map[string]decimal.Decimal{}
	var order []string
	var eligible int64
	found, reconciled, inUSD := false, true, true
	for i := range lines {
		line := &lines[i]
		if !line.BudgetEligible || !agentLine(line) {
			continue
		}
		found = true
		eligible += line.Rows
		reconciled = reconciled && line.CostSource == sourceProviderReport
		inUSD = inUSD && line.Currency == "USD"
		if _, seen := totals[line.Currency]; !seen {
			order = append(order, line.Currency)
		}
		totals[line.Currency] = totals[line.Currency].Add(line.ListCost)
	}
	for _, code := range order {
		budget.Spend = append(budget.Spend, currencySpend{Currency: code, ListCost: totals[code].String()})
	}
	switch {
	case !found:
	case reconciled:
		budget.Basis, budget.Evidence = budgetBasisReconciled, true
	case measured.kept && inUSD && measured.rows == eligible && measured.usd.Sign() >= 0:
		budget.Basis, budget.Evidence = budgetBasisGateway, true
	default:
		budget.Basis = budgetBasisAgent
	}
	if measured.kept && (budget.Basis == budgetBasisGateway || measured.usd.Sign() > 0) {
		budget.GatewayUSD = measured.usd.String()
	}
	return budget
}

func viewLineOf(line *store.Line) viewLine {
	return viewLine{
		Currency:         line.Currency,
		BillingAccountID: line.BillingAccountID,
		ServiceCategory:  line.ServiceCategory,
		Agent:            line.Agent,
		Model:            line.Model,
		Meter:            line.SkuMeter,
		Unit:             line.ConsumedUnit,
		Label:            labels[line.CostBasis],
		CostBasis:        line.CostBasis,
		CostSource:       line.CostSource,
		AttributionGrade: line.AttributionGrade,
		RunIdentity:      line.RunIdentity,
		BudgetEligible:   line.BudgetEligible,
		Rows:             line.Rows,
		Quantity:         line.ConsumedQuantity.String(),
		ListCost:         line.ListCost.String(),
		EffectiveCost:    line.EffectiveCost.String(),
		FirstCharge:      line.FirstCharge.UTC().Format(time.RFC3339),
		LastCharge:       line.LastCharge.UTC().Format(time.RFC3339),
	}
}

func (s *Server) handlePullRequest(w http.ResponseWriter, r *http.Request) {
	who, err := s.authenticate(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	repo, pr := r.URL.Query().Get("repo"), r.PathValue("pr")
	if !repoTag.MatchString(repo) || !prTag.MatchString(pr) {
		s.fail(w, r, refuse(http.StatusBadRequest, codeBadQuery, "repo must be a lower-case host and path, and the pull request a number."))
		return
	}
	if who.identity != nil && who.identity.Repository != repo {
		s.fail(w, r, refuse(http.StatusForbidden, codeWrongRepo, "This CI token reads its own repository only."))
		return
	}
	view, err := s.pullRequest(r.Context(), who.tenant, readOf(who, repo), pr)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
