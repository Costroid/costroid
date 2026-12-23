package estimate

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// CheaperOffer is one resource the plan adds or changes that one rule of
// mapping.CheaperRules offers other settings for, at a lower list price.
type CheaperOffer struct {
	Address string
	// Rule is the rule's name.
	Rule string
	// Runs says the resource runs before the change, and the change does not
	// replace it.
	Runs     bool
	Settings []CheaperSetting
	// Until, when set, is the moment from which the settings keep the cost
	// away no longer.
	Until time.Time
	// Less is what the resource costs less a month, at list price, with every
	// one of Settings changed. It is above zero, and in no total of a Result.
	Less decimal.Decimal
	// Quality is the worst quality of the parts Less comes from.
	Quality mapping.Quality
}

// CheaperSetting is one setting of an offer.
type CheaperSetting struct {
	// Path is the setting's name in the form the resource is written in.
	Path string
	// From is what the plan states after the change, nil when it states
	// nothing, and To the value to give it: a text, an int64 or a bool.
	From, To any
}

// CheaperOffers is what the rules offer a plan's resources.
type CheaperOffers struct {
	// Offers are in the byte order of the addresses, then of the rules.
	Offers []CheaperOffer
	// Unknown counts the resources one rule or more has no offer for because
	// the plan does not state a value it reads.
	Unknown int
}

// Cheaper answers what the rules offer each resource the plan adds or changes.
// It prices the resource a second time with the settings of the rule changed,
// from the same bundle and for the same month, and offers nothing where a side
// has no complete price or the second costs no less. The Result is the one Run
// answered for the same options, and stays as it is.
func (r *Result) Cheaper(o Options) (CheaperOffers, error) {
	var out CheaperOffers
	priced := make(map[string]Resource, len(r.Resources))
	for _, resource := range r.Resources {
		priced[resource.Address] = resource
	}
	for _, resource := range o.Plan.Resources {
		m, mapped := o.Mappings.Lookup(resource.Provider, resource.Type)
		planned := priced[resource.Address]
		if !mapped || len(m.Cheaper) == 0 || !changes(resource) || resource.Deletes() {
			continue
		}
		region, err := regionOf(o.Plan, resource, resource.After)
		if err != nil {
			return CheaperOffers{}, fmt.Errorf("%s: %w", resource.Address, err)
		}
		in := input(o.Plan, o.Usage, resource, resource.After, true, region, r.Hours, o.At)
		unknown := false
		for _, rule := range m.Cheaper {
			offer, known, err := r.cheaper(o, m, rule, resource, planned, in)
			switch {
			case err != nil:
				return CheaperOffers{}, fmt.Errorf("%s: %w", resource.Address, err)
			case offer != nil:
				out.Offers = append(out.Offers, *offer)
			}
			unknown = unknown || !known
		}
		if unknown {
			out.Unknown++
		}
	}
	slices.SortFunc(out.Offers, func(a, b CheaperOffer) int {
		return cmp.Or(cmp.Compare(a.Address, b.Address), cmp.Compare(a.Rule, b.Rule))
	})
	return out, nil
}

// cheaper answers what one rule offers one resource, nil for nothing, and
// whether the plan states all the answer depends on.
func (r *Result) cheaper(o Options, m *mapping.Mapping, rule mapping.Cheaper, resource plan.Resource, planned Resource, in mapping.Input) (offer *CheaperOffer, known bool, err error) {
	runs := !resource.Creates() && !slices.Contains(resource.Actions, "delete")
	if runs && (rule.Running == mapping.RunsNone || rule.StackReplaces && resource.CloudFormation != nil) {
		return nil, true, nil
	}
	found, known, err := m.OfferOf(rule, in)
	if found == nil || err != nil {
		return nil, known, err
	}
	offer = &CheaperOffer{Address: resource.Address, Rule: rule.Name, Runs: runs, Until: found.Until}
	changed := resource
	for n, value := range found.Values {
		stated, err := resource.After.Get(value.Path)
		if err != nil {
			return nil, false, err
		}
		if stated.Sensitive || n == 0 && stated.State != plan.Known {
			return nil, false, nil
		}
		from := plainly(stated)
		if n == 0 && from == value.To {
			return nil, true, nil
		}
		if changed.After, err = changed.After.With(value.Path, value.To); err != nil {
			return nil, false, err
		}
		path := o.words(resource)(resource.Setting(value.Path))
		if path == "" {
			// The form the resource is written in has no such setting.
			return nil, true, nil
		}
		offer.Settings = append(offer.Settings, CheaperSetting{Path: path, From: from, To: value.To})
	}
	if len(rule.Parts) > 0 && !holds(planned, rule.Parts) {
		return nil, true, nil
	}
	again, err := r.price(o, changed)
	if err != nil {
		return nil, false, err
	}
	if len(rule.Parts) > 0 && holds(again, rule.Parts) {
		return nil, true, nil
	}
	// A part with no price that the settings end only adds to what they take
	// off, so the figure stands as the least of it.
	d := difference(m, planned, again, "with the settings changed", func(before, after []string) bool {
		return !slices.ContainsFunc(after, func(part string) bool {
			return !slices.Contains(before, part) && !slices.ContainsFunc(before, func(old string) bool { return rule.Becomes[old] == part })
		})
	})
	if d.refused != "" {
		return nil, true, nil
	}
	offer.Less, offer.Quality = d.less, qualityOf(planned.After, again.After)
	return offer, true, nil
}

// qualityOf is the worst quality of the parts that are not the same on both
// sides. One that is, as the storage of a database whose version changes, is no
// part of the difference, whatever its price rests on.
func qualityOf(planned, changed []Priced) mapping.Quality {
	same := func(a, b Priced) bool {
		return a.Component == b.Component && a.SkuPriceID == b.SkuPriceID && a.Quantity.Cmp(b.Quantity) == 0 && a.Cost.Cmp(b.Cost) == 0
	}
	worst := mapping.Complete
	for _, sides := range [][2][]Priced{{planned, changed}, {changed, planned}} {
		for _, part := range sides[0] {
			if !slices.ContainsFunc(sides[1], func(other Priced) bool { return same(part, other) }) {
				worst = max(worst, part.Quality)
			}
		}
	}
	return worst
}

// plainly is a value the plan states as a CheaperSetting writes it, nil for
// one that is no text, whole number or bool.
func plainly(value plan.Value) any {
	if value.State != plan.Known {
		return nil
	}
	switch raw := value.Raw.(type) {
	case string, bool:
		return raw
	case json.Number:
		if whole, err := strconv.ParseInt(raw.String(), 10, 64); err == nil {
			return whole
		}
	}
	return nil
}
