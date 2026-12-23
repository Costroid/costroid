package comment

import (
	"fmt"
	"strings"

	"github.com/Costroid/costroid/internal/decimal"
)

// Searches are the web searches a figure's rows say their cost leaves out.
type Searches struct {
	Count int64
	// Cost is what they cost at list. Unpriced counts those the catalog
	// states no price for, which Cost does not hold.
	Cost     decimal.Decimal
	Unpriced int64
}

func (s *Searches) add(other Searches) {
	s.Count += other.Count
	s.Cost = s.Cost.Add(other.Cost)
	s.Unpriced += other.Unpriced
}

// tokensOnly marks the basis of an amount that leaves web searches out. It is
// a mark for basisLabel alone: no row and no result object states it.
const tokensOnly = " without web searches"

// basisLabel is how a person reads a basis. An amount measured from tokens
// that leaves web searches out is not what the run cost, so it never reads
// as measured.
func basisLabel(basis string) string {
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
// amount leaves web searches out.
func BasisLabel(basis string, partial bool) string {
	if partial {
		basis += tokensOnly
	}
	return basisLabel(basis)
}

// partial are the currencies and bases whose figures leave web searches out.
func (l Ledger) partial() map[spendKey]bool {
	keys := map[spendKey]bool{}
	for _, figure := range l.Figures {
		if figure.Searches.Count > 0 {
			keys[spendKey{figure.Currency, figure.Basis}] = true
		}
	}
	return keys
}

// markedBasis is the basis an amount in the currency is named by, marked when the
// figures it adds leave web searches out.
func markedBasis(partial map[spendKey]bool, currency, basis string) string {
	if partial[spendKey{currency, basis}] {
		return basis + tokensOnly
	}
	return basis
}

func (f Figure) basis() string {
	if f.Searches.Count > 0 {
		return f.Basis + tokensOnly
	}
	return f.Basis
}

const searchesUnread = "The budgets of this check do not count web searches."

// searchesParagraph says how many web searches the figures leave out, what
// they cost, and what the run cost with them. A figure with searches the
// catalog cannot price gets no total. It is empty when no figure leaves one
// out. Withheld, it names no count: a count times the public price is an
// amount.
func (l Ledger) searchesParagraph(shown bool) string {
	var sentences []string
	for _, figure := range l.Figures {
		left := figure.Searches
		if left.Count == 0 {
			continue
		}
		if !shown {
			return "Web searches are left out: they are priced apart from the tokens, and the figures count tokens alone. " + searchesUnread
		}
		sentences = append(sentences, left.sentence(figure))
	}
	if len(sentences) == 0 {
		return ""
	}
	return strings.Join(sentences, " ") + " " + searchesUnread
}

func (s Searches) sentence(figure Figure) string {
	cost := Money(figure.Currency, figure.Cost.String())
	apart, costs, them := "they are priced apart from the tokens", "they cost ", "them"
	if s.Count == 1 {
		apart, costs, them = "it is priced apart from the tokens", "it costs ", "it"
	}
	head := counted(s.Count, "web search is", "web searches are") + " left out of " + cost
	if s.Unpriced > 0 {
		return head + ", and the catalog states no price for " + them + ", so the run cost more than that."
	}
	return fmt.Sprintf("%s: %s. At list %s, so the run comes to %s with %s.",
		head, apart, costs+Money(figure.Currency, s.Cost.String()), Money(figure.Currency, figure.Cost.Add(s.Cost).String()), them)
}

func counted(count int64, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}
