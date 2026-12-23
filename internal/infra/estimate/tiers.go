package estimate

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/prices"
)

// shareKey names a part whose price falls as the plan uses more of it: the
// resource, mapping.Part's Shares and the side of the change.
type shareKey struct {
	address, shares string
	after           bool
}

// share is what one part uses of a price in tiers.
type share struct {
	key  shareKey
	uses decimal.Decimal
	// created says the change makes the part's resource.
	created bool
}

// sharedPrice is one price in tiers on one side of the change, whose tiers
// every part that pays it fills. Its id is the SKU's, or the meter's on Azure,
// where one meter stands for the SKUs of several regions and products. Project
// is empty but for a price of Google's that counts each project alone.
type sharedPrice struct {
	id, project string
	after       bool
}

// shares collects the parts of a plan that pay each price in tiers.
type shares map[sharedPrice][]*share

// add notes a part and one of the prices it pays.
func (s shares) add(provider string, resource plan.Resource, after bool, part mapping.Part, priced Priced) {
	object, _ := sideOf(resource, after)
	price := sharedPrice{id: priced.SkuID, after: after}
	if provider == "azure" {
		price.id, _, _ = strings.Cut(priced.SkuPriceID, "/")
	}
	if priced.eachProject {
		price.project = knownText(object, "project")
	}
	s[price] = append(s[price], &share{key: shareKey{resource.Address, part.Shares, after}, uses: part.Uses(), created: resource.Creates()})
}

// past answers how much the plan's other parts fill of the tiers of one part,
// before it. The parts of resources that stand before the change come first,
// so a new resource moves the price of none of them.
func (r *Result) past(o Options, key shareKey) decimal.Decimal {
	if o.eachAlone {
		return decimal.Decimal{}
	}
	if r.filled == nil {
		r.filled = r.fill(o)
	}
	return r.filled[key]
}

// fill reads each resource of the plan that has a price in tiers, and answers
// what those before each part use of its price. It keeps what it read in
// o.read, when that is set.
func (r *Result) fill(o Options) map[shareKey]decimal.Decimal {
	keep := o.read
	o.probe, o.instead, o.read = nil, nil, nil
	of := shares{}
	for _, resource := range o.Plan.Resources {
		if m, mapped := o.Mappings.Lookup(resource.Provider, resource.Type); !mapped || !m.SharesTiers() {
			continue
		}
		var m *mapping.Mapping
		var provider string
		note := func(p *plan.Plan, read func()) { r.unfilled = p.Missed(read) != "" || r.unfilled }
		note(o.Plan, func() {
			o.Plan.Miss(resource.Untold)
			m, provider = o.readable(resource, &Resource{})
		})
		if m == nil {
			continue
		}
		for _, after := range []bool{false, true} {
			if !o.costs(resource, after) {
				continue
			}
			var read reading
			var err error
			evaluate := func() { read.parts, err = m.Evaluate(r.asks(o, m, provider, resource, after, &read.fromBill)) }
			if after {
				note(o.Plan, evaluate)
			} else {
				evaluate()
			}
			if err != nil {
				// The resource says so in its own turn.
				continue
			}
			if keep != nil {
				key := groupKey{resource.Address, after}
				keep[key] = append(keep[key], read)
			}
			last := ""
			for _, part := range read.parts {
				if part.Shares == "" || part.Shares == last || part.Undecided || part.Gone {
					continue
				}
				// The tiers of a part are of one SKU, so the first that has a
				// price tells which.
				if priced, left := (&Result{}).lookup(o, provider, part.Location, part); left == nil {
					of.add(provider, resource, after, part, priced)
					last = part.Shares
				}
			}
		}
	}
	return of.before()
}

// before answers what the parts before each part use of its price.
func (s shares) before() map[shareKey]decimal.Decimal {
	filled := map[shareKey]decimal.Decimal{}
	for _, of := range s {
		slices.SortStableFunc(of, func(a, b *share) int {
			if a.created != b.created {
				if a.created {
					return 1
				}
				return -1
			}
			return cmp.Compare(a.key.address, b.key.address)
		})
		var before decimal.Decimal
		for _, one := range of {
			if _, found := filled[one.key]; !found {
				filled[one.key] = before
			}
			before = before.Add(one.uses)
		}
	}
	return filled
}

// eachProject says a price of Google's counts the use of each project towards
// its tiers, and not of the billing account.
func eachProject(row prices.Row) bool {
	var stated struct {
		Level string `json:"aggregationLevel"`
	}
	return json.Unmarshal([]byte(row.TermAttributes), &stated) == nil && stated.Level == "PROJECT"
}

// stepsNotes say whose use a provider counts towards the tiers of a price, of
// which a plan holds only a part. The last is of a price of Google's that
// counts each project alone.
var stepsNotes = map[string]string{
	"aws":     "AWS counts the use of the whole account, and of its organization's other accounts," + stepsNote,
	"azure":   "Azure counts the use of the whole billing profile" + stepsNote,
	"google":  "Google counts the use of the whole billing account" + stepsNote,
	"project": "Google counts the use of the whole project" + stepsNote,
}

const stepsNote = " towards the steps of a price that changes with volume. " +
	"The estimate counts the resources of this plan together and starts them at the first step. Other use moves the bill to a later step sooner."

// unfilledNote is added to it for a plan that does not tell what one of its
// resources uses of a price in tiers.
const unfilledNote = " A resource of this plan that is not priced may use the same price, and this one is then at a later step."

// noteSteps notes on the resource what stepsNotes say, each once.
func (r *Resource) noteSteps(provider string, priced Priced, unfilled bool) {
	if priced.eachProject {
		provider = "project"
	}
	note := LeftOut{Component: "price steps", Note: true, Reason: stepsNotes[provider]}
	if unfilled {
		note.Reason += unfilledNote
	}
	if !slices.ContainsFunc(r.LeftOut, func(left LeftOut) bool { return left.Reason == note.Reason }) {
		r.LeftOut = append(r.LeftOut, note)
	}
}
