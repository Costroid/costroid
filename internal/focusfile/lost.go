package focusfile

import (
	"errors"
	"slices"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
)

// Lost is what stood before a change that leaves no resource of a plan with a
// price. Such a plan has no row, because nobody knows its month after the
// change, so the note says what is known: what its resources cost before it,
// and which they are. No budget, no limit and no ledger reads it as a cost.
type Lost struct {
	// Month is the month of the estimate, as 2026-12.
	Month    string `json:"month"`
	Currency string `json:"currency"`
	// Prior is what the resources cost in that month before the change.
	Prior string `json:"prior_monthly_cost"`
	// Resources names the first MaxUnpriced resources that had a price before
	// the change, and More counts the rest.
	Resources []LostResource `json:"resources"`
	More      int            `json:"more,omitempty"`
}

// LostResource is a resource that had a price before the change and has none
// after it.
type LostResource struct {
	// Project is the project whose plan holds the resource, when the estimate
	// names one.
	Project  string `json:"project,omitempty"`
	Resource string `json:"resource"`
}

// Count is how many resources had a price before the change.
func (l Lost) Count() int { return len(l.Resources) + l.More }

func (l Lost) check() error {
	prior, err := decimal.ParseNumber(l.Prior)
	if _, dated := time.Parse(billMonth, l.Month); dated != nil || !currencyCode.MatchString(l.Currency) || err != nil || prior.Sign() <= 0 {
		return errors.New("the cost before the change is not in its one form")
	}
	if len(l.Resources) == 0 || len(l.Resources) > MaxUnpriced || !counted(l.More) {
		return errors.New("the resources that had a price before the change are not in their one form")
	}
	for _, each := range l.Resources {
		if err := (UnpricedPart{Project: each.Project, Resource: each.Resource}).check(); err != nil {
			return err
		}
	}
	return nil
}

// maxLost bounds the months and currencies a note states a lost cost for. The
// estimates of one commit are of one month, or of two at a month's end.
const maxLost = 3

// WithLost is the note with what the resources of its plan cost before a change
// that left none of them a price, and the same note when they cost nothing.
func (u EstimateNote) WithLost(month, currency string, prior decimal.Decimal, resources []LostResource) EstimateNote {
	if prior.Sign() <= 0 || len(resources) == 0 {
		return u
	}
	kept := min(len(resources), MaxUnpriced)
	u.Lost = []Lost{{Month: month, Currency: currency, Prior: prior.String(), Resources: resources[:kept], More: bounded(len(resources) - kept)}}
	return u
}

// lostWith is what two notes state of costs before a change. Those of one month
// and currency are added up.
func (u EstimateNote) lostWith(later EstimateNote) []Lost {
	both := slices.Clone(u.Lost)
	for _, more := range later.Lost {
		n := slices.IndexFunc(both, func(l Lost) bool { return l.Month == more.Month && l.Currency == more.Currency })
		if n < 0 {
			if len(both) < maxLost {
				both = append(both, more)
			}
			continue
		}
		// Both were read by check, so both are numbers.
		one, oneErr := decimal.ParseNumber(both[n].Prior)
		other, otherErr := decimal.ParseNumber(more.Prior)
		if oneErr != nil || otherErr != nil {
			continue
		}
		both[n].Prior = one.Add(other).String()
		both[n].Resources, both[n].More = first(MaxUnpriced, both[n].Resources, more.Resources, both[n].More+more.More)
	}
	return both
}
