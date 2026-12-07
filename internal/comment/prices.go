package comment

import (
	"fmt"
	"strings"

	"github.com/Costroid/costroid/internal/policy"
)

// Prices is what holding a run's rows to costroid.yml's prices.models at
// the base found, with every name cleaned for the comment. Unheld says the
// rows could not be held at all, so the figures are as the run priced them.
// Unpriced counts the rows priced as another model than the base states that
// could not be priced again.
type Prices struct {
	Mapped          []MappedName
	MappedOmitted   int
	Repriced        []RepricedName
	RepricedOmitted int
	Unheld          bool
	Unpriced        int
}

// MappedName is a name the base's statement prices as Model, on the sheet
// of ServiceProvider, the provider as the catalog this binary carries names
// it.
type MappedName struct {
	Name, Model     Data
	ServiceProvider string
}

// RepricedName is a name whose rows the run priced as RowSaid, and the
// report priced again as Stated, the model the base's statement gives it,
// or as the name itself when Stated is empty.
type RepricedName struct {
	Name, RowSaid, Stated Data
}

// PricesHeld cleans what policy.HoldRows found, and keeps the first names of
// each list, as every list of names is capped.
func PricesHeld(held policy.Held) Prices {
	prices := Prices{Unpriced: held.Unpriced}
	for _, mapped := range held.Mapped {
		if len(prices.Mapped) == maxNames {
			prices.MappedOmitted++
			continue
		}
		prices.Mapped = append(prices.Mapped, MappedName{Name: Clean(mapped.Name), Model: Clean(mapped.Target.Model), ServiceProvider: mapped.ServiceProvider})
	}
	for _, repriced := range held.Repriced {
		if len(prices.Repriced) == maxNames {
			prices.RepricedOmitted++
			continue
		}
		name := RepricedName{Name: Clean(repriced.Name), RowSaid: Clean(repriced.RowSaid)}
		if repriced.Stated != nil {
			name.Stated = Clean(repriced.Stated.Model)
		}
		prices.Repriced = append(prices.Repriced, name)
	}
	return prices
}

// mappedSentences say, once for each name the base maps, what it is priced
// as and that who bills it is not stated.
func (p Prices) mappedSentences() []string {
	var sentences []string
	for _, mapped := range p.Mapped {
		sentences = append(sentences, fmt.Sprintf("%s is priced as %s at %s's list, by `prices.models` in `costroid.yml` at the base. Who bills it is not stated.",
			mapped.Name.Code(), mapped.Model.Code(), mapped.ServiceProvider))
	}
	if p.MappedOmitted > 0 {
		sentences = append(sentences, fmt.Sprintf("%d more %s priced the same way.", p.MappedOmitted, plural(p.MappedOmitted, "name is", "names are")))
	}
	return sentences
}

// unheldSentence stands beside the figures of a report that could not hold
// the rows to the base's prices.models.
const unheldSentence = "The rows could not be held to the base branch's `prices.models`, so this figure is as the run priced it."

// repricedParagraph says, for each name the report priced again, what the
// run's rows priced it as and what the base says, so the figure is the
// base's, and how many rows could not be priced again. A report that could
// not hold the rows says that alone.
func (p Prices) repricedParagraph() string {
	if p.Unheld {
		return unheldSentence
	}
	var sentences []string
	for _, repriced := range p.Repriced {
		says := "nothing of it"
		if repriced.Stated != "" {
			says = repriced.Stated.Code()
		}
		sentences = append(sentences, fmt.Sprintf("This run's rows priced %s as %s. The base branch's `costroid.yml` says %s, so the figure here is priced as the base says.",
			repriced.Name.Code(), repriced.RowSaid.Code(), says))
	}
	if p.RepricedOmitted > 0 {
		sentences = append(sentences, fmt.Sprintf("%d more %s priced again the same way.", p.RepricedOmitted, plural(p.RepricedOmitted, "name was", "names were")))
	}
	switch {
	case p.Unpriced == 1:
		sentences = append(sentences, "1 row priced as another model than the base branch's `costroid.yml` states could not be priced again, so it counts as the run priced it.")
	case p.Unpriced > 1:
		sentences = append(sentences, fmt.Sprintf("%d rows priced as another model than the base branch's `costroid.yml` states could not be priced again, so they count as the run priced them.", p.Unpriced))
	}
	return strings.Join(sentences, " ")
}
