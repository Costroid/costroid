package estimate

import (
	"cmp"
	"slices"
	"time"

	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// Need is one group of prices an estimate of a plan reads: a provider's
// service in one location, of one class.
type Need struct {
	Provider, Service, Location, Class string
}

// Unmapped is a resource of a plan that no mapping prices.
type Unmapped struct {
	Address, Type, Provider string
}

// Needs answers the groups of prices an estimate of the plan at the moment
// reads, sorted, and the resources no mapping prices. A part that cannot be
// priced whatever the prices, as one whose attribute the plan does not know
// and the mapping gives no default for, needs none; a part whose quantity no
// one gave needs its price, which the estimate states.
//
// A subnet of the plan in a Local Zone of a region the plan needs prices in
// makes the Local Zone's prices of the same services needed too. A resource
// whose zone the plan does not tell then reads as the estimate reads it, in
// the region at defaulted_attribute, and one that names a subnet there finds
// its price, or is left out when the Local Zone sells no such part.
func Needs(p *plan.Plan, mappings *mapping.Set, u *usage.File, at time.Time) ([]Need, []Unmapped, error) {
	start := time.Date(at.UTC().Year(), at.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	hours := int(start.AddDate(0, 1, 0).Sub(start) / time.Hour)
	localZones := map[string][]string{}
	for _, zone := range p.Zones() {
		if location, region, ok := mapping.LocalZone(zone); ok && !slices.Contains(localZones[region], location) {
			localZones[region] = append(localZones[region], location)
		}
	}
	found := map[Need]bool{}
	var unmapped []Unmapped
	for _, resource := range p.Resources {
		m, mapped := mappings.Lookup(resource.Provider, resource.Type)
		provider, known := providers[resource.Provider]
		if !mapped || !known {
			unmapped = append(unmapped, Unmapped{Address: resource.Address, Type: resource.Type, Provider: resource.Provider})
			continue
		}
		for _, side := range []struct {
			object plan.Object
			after  bool
		}{{resource.Before, false}, {resource.After, true}} {
			if side.after && resource.Deletes() || !side.after && resource.Creates() {
				continue
			}
			region, err := regionOf(p, resource, side.object)
			if err != nil {
				continue
			}
			in := input(p, u, resource, side.object, region, hours, at)
			in.HasLocalZone = func(region string) bool { return len(localZones[region]) > 0 }
			parts, err := m.Evaluate(in)
			if err != nil {
				return nil, nil, err
			}
			for _, part := range parts {
				if part.Unsupported != "" {
					continue
				}
				need := Need{Provider: provider, Service: part.Service, Location: part.Location, Class: part.Class}
				found[need] = true
				for _, location := range localZones[part.Location] {
					found[Need{Provider: provider, Service: part.Service, Location: location, Class: part.Class}] = true
				}
			}
		}
	}
	needs := make([]Need, 0, len(found))
	for need := range found {
		needs = append(needs, need)
	}
	slices.SortFunc(needs, func(a, b Need) int {
		return cmp.Or(cmp.Compare(a.Provider, b.Provider), cmp.Compare(a.Service, b.Service), cmp.Compare(a.Location, b.Location), cmp.Compare(a.Class, b.Class))
	})
	return needs, unmapped, nil
}
