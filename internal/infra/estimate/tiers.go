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
type shares struct {
	of    map[sharedPrice][]*share
	byKey map[shareKey]*share
}

func newShares() *shares {
	return &shares{of: map[sharedPrice][]*share{}, byKey: map[shareKey]*share{}}
}

// add notes a part priced as if it were the plan's only one. One that reaches
// several tiers comes once for each, from the first, and is one share.
func (s *shares) add(provider string, resource plan.Resource, object plan.Object, after bool, part mapping.Part, priced Priced) {
	key := shareKey{resource.Address, part.Shares, after}
	if of, found := s.byKey[key]; found {
		of.uses = of.uses.Add(part.Quantity)
		return
	}
	price := sharedPrice{id: priced.SkuID, after: after}
	if provider == "azure" {
		price.id, _, _ = strings.Cut(priced.SkuPriceID, "/")
	}
	if priced.eachProject {
		price.project = knownText(object, "project")
	}
	of := &share{key: key, uses: part.Quantity, created: resource.Creates()}
	s.byKey[key], s.of[price] = of, append(s.of[price], of)
}

// past answers how much the plan's other parts fill of the tiers of one part,
// before it. The parts of resources that stand before the change come first,
// so a new resource moves the price of none of them.
func (r *Result) past(o Options, key shareKey) decimal.Decimal {
	if o.shares != nil || o.eachAlone {
		return decimal.Decimal{}
	}
	if r.filled == nil {
		r.filled = r.fill(o)
	}
	return r.filled[key]
}

// fill prices each resource of the plan with a price in tiers alone, and
// answers what those before each part use of its price.
func (r *Result) fill(o Options) map[shareKey]decimal.Decimal {
	alone := &Result{Start: r.Start, End: r.End, Hours: r.Hours}
	o.probe, o.instead = nil, nil
	o.shares = newShares()
	for _, resource := range o.Plan.Resources {
		if m, mapped := o.Mappings.Lookup(resource.Provider, resource.Type); mapped && m.SharesTiers() {
			// A resource that cannot be priced says so in its own turn.
			_, _ = alone.sides(o, resource)
		}
	}
	return o.shares.before()
}

// before answers what the parts before each part use of its price.
func (s *shares) before() map[shareKey]decimal.Decimal {
	filled := map[shareKey]decimal.Decimal{}
	for _, of := range s.of {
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
			filled[one.key] = before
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

// noteSteps says whose use a provider counts towards the tiers of a price, of
// which a plan holds only a part, once for a resource.
func (r *Resource) noteSteps(provider string, priced Priced) {
	whole := map[string]string{
		"aws":    "AWS counts the use of the whole account, and of its organization's other accounts,",
		"azure":  "Azure counts the use of the whole billing profile",
		"google": "Google counts the use of the whole billing account",
	}[provider]
	if priced.eachProject {
		whole = "Google counts the use of the whole project"
	}
	note := LeftOut{Component: "price steps", Note: true, Reason: whole + " towards the steps of a price that changes with volume. " +
		"The estimate counts the resources of this plan together and starts them at the first step. Other use moves the bill to a later step sooner."}
	if !slices.ContainsFunc(r.LeftOut, func(left LeftOut) bool { return left.Reason == note.Reason }) {
		r.LeftOut = append(r.LeftOut, note)
	}
}
