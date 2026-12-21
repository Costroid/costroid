package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// Touched is one resource the plan changes whose id on the bill is known,
// and what the change does about each kind of waste its mapping has a remedy
// for.
type Touched struct {
	Address string
	// BillID is the id the bill writes for the resource before the change.
	BillID string
	Wastes []Waste
}

// Waste is one kind of waste a remedy ends, on one resource.
type Waste struct {
	// Pattern is the waste's name, as the mapping's remedy gives it.
	Pattern string
	Change  WasteChange
	// Repriced is the resource with the remedy's setting changed, when the
	// change keeps the waste.
	Repriced Repriced
}

// WasteChange is what a planned change does about a kind of waste.
type WasteChange int

const (
	// WasteAbsent is a resource that has no such cost before the change.
	WasteAbsent WasteChange = iota
	// WasteKept is a cost the resource has before the change and after it.
	WasteKept
	// WasteEnded is a cost the resource has before the change and not after
	// it: a setting, a replacement or a deletion ends it.
	WasteEnded
)

// Touches is what a plan says of the resources of a type a mapping prices.
// Each is counted once: in Resources, or under the reason it is not there.
type Touches struct {
	// Resources are the changed ones with an id on the bill, in the byte
	// order of their addresses.
	Resources []Touched
	// NoBillID counts the changed ones with no id to tell: the change
	// creates them, or the plan does not state the id or marks it sensitive.
	NoBillID int
	// NoRule counts the changed ones of a type for which no rule gives the
	// id the bill writes, or whose rule is off.
	NoRule int
	// PastBound counts the changed ones with an id past the first limit.
	PastBound int
	// Unchanged counts the ones the change leaves as they are. One the
	// configuration forgets is among them: it goes on running.
	Unchanged int
}

// maxBillID bounds an id the bill writes, in bytes.
const maxBillID = 2048

// Touched says which resources the plan changes, by the ids the bill writes
// for them, and what the change does about the waste their mappings know. It
// answers at most limit resources and counts the rest. The Result is the one
// Run answered for the same options.
func (r *Result) Touched(o Options, limit int) (Touches, error) {
	var out Touches
	priced := make(map[string]Resource, len(r.Resources))
	for _, resource := range r.Resources {
		priced[resource.Address] = resource
	}
	resources := slices.Clone(o.Plan.Resources)
	slices.SortStableFunc(resources, func(a, b plan.Resource) int { return strings.Compare(a.Address, b.Address) })
	for _, resource := range resources {
		m, mapped := o.Mappings.Lookup(resource.Provider, resource.Type)
		if !mapped {
			continue
		}
		switch {
		case !changes(resource):
			out.Unchanged++
			continue
		case m.BillID == nil || m.BillID.Off != "":
			out.NoRule++
			continue
		case resource.Creates():
			out.NoBillID++
			continue
		}
		// The rule reads the attributes and no price, so it needs no region.
		id, _, err := m.BillIDOf(input(o.Plan, o.Usage, resource, resource.Before, false, "", r.Hours, o.At))
		if err != nil {
			return Touches{}, fmt.Errorf("%s: %w", resource.Address, err)
		}
		switch {
		case id == "" || len(id) > maxBillID:
			out.NoBillID++
			continue
		case len(out.Resources) == limit:
			out.PastBound++
			continue
		}
		wastes, err := wastesOf(o, m, resource, priced[resource.Address])
		if err != nil {
			return Touches{}, fmt.Errorf("%s: %w", resource.Address, err)
		}
		out.Resources = append(out.Resources, Touched{Address: resource.Address, BillID: id, Wastes: wastes})
	}
	return out, nil
}

// changes says the plan changes the resource itself. Reading one, or taking
// one out of the configuration and leaving it to run, does not.
func changes(resource plan.Resource) bool {
	return slices.ContainsFunc(resource.Actions, func(action string) bool {
		return action == "create" || action == "update" || action == "delete"
	}) && !slices.Contains(resource.Actions, "forget")
}

// wastesOf answers what the change does about each kind of waste the mapping
// has a remedy for, in the order of the remedies' names.
func wastesOf(o Options, m *mapping.Mapping, resource plan.Resource, priced Resource) ([]Waste, error) {
	var out []Waste
	var again []Repriced
	for _, name := range slices.Sorted(maps.Keys(m.Remedies)) {
		remedy := m.Remedies[name]
		waste := Waste{Pattern: remedy.Pattern}
		switch {
		case !priced.held(remedy.Parts):
		case resource.Deletes():
			waste.Change = WasteEnded
		case len(priced.After) == 0 && len(priced.LeftOut) == 0 && priced.Unsupported != "":
			// Nothing tells what the resource is after the change, as when
			// the plan does not know its region yet.
			waste.Change, waste.Repriced = WasteKept, Repriced{Remedy: name, Pattern: remedy.Pattern, Refused: NoValue, Reason: priced.Unsupported}
		case !holds(priced, remedy.Parts):
			waste.Change = WasteEnded
		default:
			if again == nil {
				var err error
				if again, err = Reprice(o, resource.Address); err != nil {
					return nil, err
				}
			}
			n := slices.IndexFunc(again, func(r Repriced) bool { return r.Remedy == name })
			if n < 0 {
				return nil, fmt.Errorf("the remedy %s is not priced again", name)
			}
			waste.Change, waste.Repriced = WasteKept, again[n]
		}
		out = append(out, waste)
	}
	return out, nil
}

// held says the resource has one of the components before the change, priced
// or with no price.
func (r Resource) held(components []string) bool {
	return slices.ContainsFunc(r.Before, func(part Priced) bool { return slices.Contains(components, part.Component) }) ||
		slices.ContainsFunc(r.unpricedBefore, func(component string) bool { return slices.Contains(components, component) })
}
