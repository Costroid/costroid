package comment

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/policy"
)

// Searches are web searches a model provider ran and what they cost at list.
type Searches struct {
	Count decimal.Decimal
	Cost  decimal.Decimal
	// Unpriced counts those the catalog states no price for, which Cost does
	// not hold.
	Unpriced decimal.Decimal
}

func (s *Searches) add(other Searches) {
	s.Count = s.Count.Add(other.Count)
	s.Cost = s.Cost.Add(other.Cost)
	s.Unpriced = s.Unpriced.Add(other.Unpriced)
}

func (s Searches) ran() bool {
	return s.Count.Sign() > 0
}

// The marks on the basis of an amount that leaves web searches out: every one
// of them, or some beside others it holds. Each is a mark for basisLabel
// alone: no row and no result object states it.
const (
	tokensOnly   = " without web searches"
	someSearches = " without some web searches"
)

// basisLabel is how a person reads a basis. An amount measured from tokens
// that leaves web searches out is not what the run cost, so it never reads
// as measured.
func basisLabel(basis string) string {
	if stated, partial := strings.CutSuffix(basis, someSearches); partial {
		if stated == "measured" {
			return "Some web searches left out"
		}
		return basisLabels[stated] + ", some web searches left out"
	}
	stated, partial := strings.CutSuffix(basis, tokensOnly)
	switch {
	case !partial:
		return basisLabels[basis]
	case stated == "measured":
		return "Tokens only, web searches left out"
	}
	return basisLabels[stated] + ", web searches left out"
}

// BasisLabel is basisLabel for a terminal's own lines. partial says the
// amount leaves web searches out, and searched that it holds others.
func BasisLabel(basis string, partial, searched bool) string {
	return basisLabel(basis + mark(partial, searched))
}

func mark(partial, searched bool) string {
	switch {
	case partial && searched:
		return someSearches
	case partial:
		return tokensOnly
	}
	return ""
}

// partial holds the mark of each currency and basis whose figures leave web
// searches out.
func (l Ledger) partial() map[spendKey]string {
	left, searched := map[spendKey]bool{}, map[spendKey]bool{}
	for _, figure := range l.Figures {
		key := spendKey{figure.Currency, figure.Basis}
		left[key] = left[key] || figure.SearchesLeft.ran()
		searched[key] = searched[key] || figure.Searched.ran()
	}
	marks := map[spendKey]string{}
	for key, partial := range left {
		if partial {
			marks[key] = mark(partial, searched[key])
		}
	}
	return marks
}

// markedBasis is the basis an amount in the currency is named by, marked when the
// figures it adds leave web searches out.
func markedBasis(partial map[spendKey]string, currency, basis string) string {
	return basis + partial[spendKey{currency, basis}]
}

func (f Figure) basis() string {
	return f.Basis + mark(f.SearchesLeft.ran(), f.Searched.ran())
}

const searchesUnread = "The budgets of this check do not count them."

// searchesParagraph says how many web searches the figures leave out, what
// they cost, and what the run cost with them. A figure with searches the
// catalog cannot price gets no total. It is empty when no figure leaves one
// out. Withheld, it names no count: a count times the public price is an
// amount.
func (l Ledger) searchesParagraph(shown bool, limits limitsBy) string {
	var sentences []string
	for _, figure := range l.Figures {
		if !figure.SearchesLeft.ran() {
			continue
		}
		if !shown {
			return "The figures leave out web searches that no row prices. " + searchesUnread
		}
		sentences = append(sentences, figure.SearchesLeft.leftOut(figure, limits))
	}
	if len(sentences) == 0 {
		return ""
	}
	return strings.Join(sentences, " ") + " " + searchesUnread
}

func (s Searches) leftOut(figure Figure, limits limitsBy) string {
	cost := limits.cents(figure.Currency, figure.Cost.String())
	none, costs, them := "no row prices them", "they cost ", "them"
	if s.one() {
		none, costs, them = "no row prices it", "it costs ", "it"
	}
	head := s.counted("web search is", "web searches are") + " left out of " + cost
	if s.Unpriced.Sign() > 0 {
		return head + ", and the catalog states no price for " + them + ", so the run cost more than that."
	}
	return fmt.Sprintf("%s: %s. At list %s, so the run comes to %s with %s.",
		head, none, costs+limits.cents(figure.Currency, s.Cost.String()), limits.cents(figure.Currency, figure.Cost.Add(s.Cost).String()), them)
}

// searchedLine says what part of the figures web searches are, a sentence for
// each figure that holds one.
func (l Ledger) searchedLine(limits limitsBy) string {
	var sentences []string
	for _, figure := range l.Figures {
		if figure.Searched.ran() {
			sentences = append(sentences, fmt.Sprintf("%s %s of %s%s.", figure.Searched.counted("web search is", "web searches are"),
				limits.cents(figure.Currency, figure.Searched.Cost.String()), limits.cents(figure.Currency, figure.Cost.String()), atList([]string{figure.basis()})))
		}
	}
	return strings.Join(sentences, " ")
}

func (s Searches) one() bool {
	return s.Count.Cmp(decimal.FromInt(1)) == 0
}

func (s Searches) counted(one, many string) string {
	if s.one() {
		return "1 " + one
	}
	return s.Count.String() + " " + many
}

// overSearches are the web searches the run's budgets count, and which of the
// broken rules they took it over. They are read before amounts are withheld,
// so a copy that withholds them still names the searches.
type overSearches struct {
	Searches
	verdict *policy.Verdict
	shown   bool
}

func (i Input) searches() overSearches {
	return i.Ledger.budgetSearches().over(i.Verdict, i.Amounts == AmountsShown)
}

func (s Searches) over(verdict *policy.Verdict, shown bool) overSearches {
	return overSearches{Searches: s, verdict: verdict, shown: shown}
}

// tookOver reports a rule whose figure the web searches took over its limit.
func (s overSearches) tookOver(rule string) bool {
	return s.verdict != nil && slices.ContainsFunc(s.verdict.Results, func(result policy.Result) bool {
		return result.Rule == rule && s.broke(result)
	})
}

// sentence is what the verdict sentence says of them, with their number and
// what they cost where amounts are shown. It is empty where they took the
// rule's figure over nothing. whose names the run they are of.
func (s overSearches) sentence(rule, whose string) string {
	switch {
	case !s.tookOver(rule):
		return ""
	case s.shown:
		return s.tookOverAt(whose)
	}
	return tookOver(whose)
}

// budgetSearches are the web searches the figures hold in the currency every
// budget is in.
func (l Ledger) budgetSearches() Searches {
	var searched Searches
	for _, figure := range l.Figures {
		if figure.Currency == budgetCurrency {
			searched.add(figure.Searched)
		}
	}
	return searched
}

// budgetSearches are Ledger.budgetSearches read from the object.
func (b Block) budgetSearches() Searches {
	var searched Searches
	for _, figure := range b.Figures {
		if figure.Currency != budgetCurrency || figure.WebSearches == nil {
			continue
		}
		count, countErr := decimal.Parse(figure.WebSearches.Count)
		cost, costErr := decimal.Parse(figure.WebSearches.ListCost)
		if countErr == nil && costErr == nil {
			searched.add(Searches{Count: count, Cost: cost})
		}
	}
	return searched
}

// took reports web searches that took a cost over a limit: with theirs
// off it, it is within.
func (s Searches) took(cost, limit decimal.Decimal) bool {
	return s.ran() && cost.Cmp(limit) > 0 && cost.Sub(s.Cost).Cmp(limit) <= 0
}

// broke reports web searches that took the figure a broken rule read over the
// rule's limit.
func (s Searches) broke(result policy.Result) bool {
	cost, err := decimal.Parse(result.CostUSD)
	limit, held := costLimit(result)
	// A total that leaves something out says nothing of what it was without
	// the searches.
	return broken(result) && !result.InPart && err == nil && held && s.took(cost, limit)
}

// costLimit is the amount a rule let a cost reach: the one it states, or what
// it makes of the baseline.
func costLimit(result policy.Result) (decimal.Decimal, bool) {
	parsed := func(texts ...string) ([]decimal.Decimal, bool) {
		amounts := make([]decimal.Decimal, len(texts))
		for index, text := range texts {
			amount, err := decimal.Parse(text)
			if err != nil {
				return nil, false
			}
			amounts[index] = amount
		}
		return amounts, true
	}
	switch result.Rule {
	case policy.RuleRunBudget, policy.RuleRunCostThreshold, policy.RulePullRequestBudget, policy.RuleMonthlyBudget:
		if of, ok := parsed(result.LimitUSD); ok {
			return of[0], true
		}
	case policy.RuleRunIncrease:
		if of, ok := parsed(result.BaselineUSD, result.LimitUSD); ok {
			return of[0].Add(of[1]), true
		}
	case policy.RuleRunIncreasePercent:
		if of, ok := parsed(result.BaselineUSD, result.LimitPercent); ok {
			return of[0].Add(of[0].Mul(of[1]).DivPow10(2)), true
		}
	case policy.RuleRunP95:
		if of, ok := parsed(result.P95USD, result.LimitFactor); ok {
			return of[0].Mul(of[1]), true
		}
	case policy.RuleInfrastructureBudget, policy.RuleInfrastructureIncrease:
		if of, ok := parsed(result.LimitAmount); ok {
			return of[0], true
		}
	}
	return decimal.Decimal{}, false
}

// tookOver says that the web searches of the run whose names took a figure
// over its limit.
func tookOver(whose string) string {
	return capital(whose) + "'s web searches took it over."
}

// tookOverAt is tookOver with their number and what they cost.
func (s Searches) tookOverAt(whose string) string {
	return fmt.Sprintf("%s's %s, which cost %s at list, took it over.", capital(whose), s.counted("web search", "web searches"), Cents(budgetCurrency, s.Cost.String()))
}
