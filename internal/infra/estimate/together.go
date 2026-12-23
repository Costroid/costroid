package estimate

import (
	"maps"
	"slices"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// Together is what the resources cost less a month when every offer that can be
// taken with the others is.
type Together struct {
	Less decimal.Decimal
	// Of is the part of Less that comes from each resource, by its address.
	Of map[string]decimal.Decimal
	// Beside are the offers, by their place, that Less does not hold: they
	// change a setting that a larger one of the same resource changes too, or
	// take nothing more off with it.
	Beside []int
}

// Together answers what the offers of Cheaper come to when they are taken
// together. Two of one resource are priced as one change, because a new class
// can lower what a new version saves. The Result and the options are those the
// offers came from.
func (r *Result) Together(o Options, offers []CheaperOffer) (Together, error) {
	out := Together{Of: map[string]decimal.Decimal{}}
	priced := make(map[string]Resource, len(r.Resources))
	for _, resource := range r.Resources {
		priced[resource.Address] = resource
	}
	of := map[string][]int{}
	for n, offer := range offers {
		of[offer.Address] = append(of[offer.Address], n)
	}
	for _, resource := range o.Plan.Resources {
		places := of[resource.Address]
		if len(places) == 0 {
			continue
		}
		delete(of, resource.Address)
		slices.SortStableFunc(places, func(a, b int) int { return offers[b].Less.Cmp(offers[a].Less) })
		taken, less := []CheaperOffer{offers[places[0]]}, offers[places[0]].Less
		for _, n := range places[1:] {
			both, err := r.taking(o, resource, append(slices.Clone(taken), offers[n]), priced)
			switch {
			case err != nil:
				return Together{}, err
			case both.Cmp(less) <= 0:
				out.Beside = append(out.Beside, n)
			default:
				taken, less = append(taken, offers[n]), both
			}
		}
		out.Of[resource.Address], out.Less = less, out.Less.Add(less)
	}
	slices.Sort(out.Beside)
	return out, nil
}

// taking is what the resource costs less with the settings of every offer
// changed, and zero where they cannot be taken together or have no figure.
func (r *Result) taking(o Options, resource plan.Resource, offers []CheaperOffer, priced map[string]Resource) (decimal.Decimal, error) {
	// One rule stands for all: it is asked for the figure alone, so it needs
	// none of the parts that say whether an offer is one.
	as := mapping.Cheaper{PaidBy: offers[0].by.PaidBy, Becomes: map[string]string{}}
	changed, set := resource, map[string]bool{}
	for _, offer := range offers {
		samePayers := slices.EqualFunc(offer.by.PaidBy, as.PaidBy, func(a, b mapping.Payer) bool { return a.Type == b.Type && a.Through == b.Through })
		if !samePayers {
			return decimal.Decimal{}, nil
		}
		as.Apart = append(as.Apart, offer.by.Apart...)
		maps.Copy(as.Becomes, offer.by.Becomes)
		for _, value := range offer.values {
			if set[value.Path] {
				return decimal.Decimal{}, nil
			}
			set[value.Path] = true
			var err error
			if changed.After, err = changed.After.With(value.Path, value.To); err != nil {
				return decimal.Decimal{}, err
			}
		}
	}
	paying := []plan.Resource{changed}
	if len(as.PaidBy) > 0 {
		paying, _ = payers(o.Plan, as, resource)
		o.instead = map[string]plan.Object{resource.Address: changed.After}
		for n := range paying {
			for _, offer := range offers {
				var err error
				if paying[n], _, _, err = paysFor(offer.by, paying[n], offer.values[0].To); err != nil {
					return decimal.Decimal{}, err
				}
			}
		}
	}
	answer, _, err := r.lower(o, as, &CheaperOffer{}, paying, priced)
	if answer == nil || err != nil {
		return decimal.Decimal{}, err
	}
	return answer.Less, nil
}
