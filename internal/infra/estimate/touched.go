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
	// Construct is the path of the CDK construct that makes the resource, empty
	// when no template states one.
	Construct string
	// BillIDs are the ids the bill charges the resource under before the
	// change: its own, and those of the parts a remedy ends. A cache group
	// has none of its own, and stands under its nodes'.
	BillIDs []string
	Wastes  []Waste
	// Set are the settings the rules of mapping.CheaperRules can change on the
	// resource, as they stand after the change, none when it changes none of
	// them. Billed are the ids the bill charges for them, before the change: the
	// resource's own, and those of its parts and of the resources that pay.
	Set    []Set
	Billed []string
}

// Set is one setting after a change.
type Set struct {
	// Path is the setting's name in the form the resource is written in, and To
	// a text, an int64 or a bool.
	Path string
	To   any
	// Changed says that the change gave it this value.
	Changed bool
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
	// WasteKept is a cost the resource has before the change and after it, or
	// one that only a default ends, in place of a setting the change takes out.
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
	// PastBound counts the changed ones whose ids are past the first limit.
	PastBound int
	// Unchanged counts the ones the change leaves as they are. One the
	// configuration forgets is among them: it goes on running. One whose
	// waste the change of another resource ends is not, as an Aurora instance
	// whose cluster the plan upgrades.
	Unchanged int
}

// Touched says which resources the plan changes, by the ids the bill writes
// for them, and what the change does about the waste their mappings know. It
// answers the resources of at most limit ids and counts the rest. The Result is
// the one Run answered for the same options.
func (r *Result) Touched(o Options, limit int) (Touches, error) {
	var out Touches
	priced := make(map[string]Resource, len(r.Resources))
	for _, resource := range r.Resources {
		priced[resource.Address] = resource
	}
	resources := slices.Clone(o.Plan.Resources)
	slices.SortStableFunc(resources, func(a, b plan.Resource) int { return strings.Compare(a.Address, b.Address) })
	left := limit
	for _, resource := range resources {
		m, mapped := o.Mappings.Lookup(resource.Provider, resource.Type)
		if !mapped {
			continue
		}
		ids := partIDs(m, priced[resource.Address])
		switch {
		case !changes(resource) && !endedByAnother(m, resource, priced[resource.Address]):
			out.Unchanged++
			continue
		case !m.HasBillID() && len(ids) == 0 || m.BillID.Off != "":
			out.NoRule++
			continue
		case resource.Creates():
			out.NoBillID++
			continue
		}
		if m.HasBillID() {
			// The rule reads the attributes and no price, so it needs no region.
			was, stood := o.Plan.Stood(resource)
			id, _, err := m.BillIDOf(input(was, o.Usage, stood, stood.After, "", r.Hours, o.At))
			if err != nil {
				return Touches{}, fmt.Errorf("%s: %w", resource.Address, err)
			}
			if id != "" && !slices.Contains(ids, id) {
				ids = slices.Insert(ids, 0, id)
			}
		}
		switch {
		case len(ids) == 0:
			out.NoBillID++
			continue
		case len(ids) > left:
			out.PastBound++
			continue
		}
		left -= len(ids)
		wastes, err := wastesOf(o, m, resource, priced[resource.Address])
		if err != nil {
			return Touches{}, fmt.Errorf("%s: %w", resource.Address, err)
		}
		touched := Touched{Address: resource.Address, Construct: constructOf(resource), BillIDs: ids, Wastes: wastes}
		if touched.Set, touched.Billed, err = o.settled(m, resource, priced); err != nil {
			return Touches{}, fmt.Errorf("%s: %w", resource.Address, err)
		}
		out.Resources = append(out.Resources, touched)
	}
	return out, nil
}

// partIDs are the ids the bill charges parts of the resource under before the
// change, each once: those of its waste, and every part's where no rule gives
// an id of the resource itself.
func partIDs(m *mapping.Mapping, priced Resource) []string {
	var ids []string
	for _, part := range priced.Before {
		if m.HasBillID() && !isWaste(m, part.Component) {
			continue
		}
		for _, id := range part.BillIDs {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// isWaste says a remedy ends the component.
func isWaste(m *mapping.Mapping, component string) bool {
	for _, remedy := range m.Remedies {
		if slices.Contains(remedy.Parts, component) {
			return true
		}
	}
	return false
}

// endedByAnother says that the plan leaves the resource as it is and ends a
// waste of it all the same, through a resource it reads: the version of an
// Aurora instance is its cluster's. One the plan forgets stays as it is.
func endedByAnother(m *mapping.Mapping, resource plan.Resource, priced Resource) bool {
	if resource.Deletes() || len(priced.After) == 0 && len(priced.LeftOut) == 0 {
		return false
	}
	for _, remedy := range m.Remedies {
		if priced.held(remedy.Parts) && !holds(priced, remedy.Parts) && !priced.loses(remedy.Parts) {
			return true
		}
	}
	return false
}

// constructOf is the construct that a stack's template says makes the resource.
func constructOf(resource plan.Resource) string {
	if resource.CloudFormation == nil {
		return ""
	}
	return resource.CloudFormation.Construct
}

// settled answers the settings the rules of the mapping can change on the
// resource, as they stand after the change, and the ids the bill charges for
// them, none of either when the change makes none of them. A rule whose settings
// reach only resources that do not run yet has none.
func (o Options) settled(m *mapping.Mapping, resource plan.Resource, priced map[string]Resource) (set []Set, billed []string, err error) {
	if resource.Deletes() {
		return nil, nil, nil
	}
	paying := []string{resource.Address}
	made := false
	for _, rule := range m.Cheaper {
		if rule.Apply.When == "" || rule.Apply.When == mapping.ApplyToNew {
			continue
		}
		for _, setting := range slices.Concat(rule.Set, rule.Apply.Also) {
			before, err := resource.Before.Get(setting.Path)
			if err != nil {
				return nil, nil, err
			}
			after, err := resource.After.Get(setting.Path)
			if err != nil {
				return nil, nil, err
			}
			path, to := o.words(resource)(resource.Setting(setting.Path)), plainly(after)
			if path == "" || to == nil || before.Sensitive || after.Sensitive || slices.ContainsFunc(set, func(s Set) bool { return s.Path == path }) {
				continue
			}
			changed := plainly(before) != to
			set, made = append(set, Set{Path: path, To: to, Changed: changed}), made || changed
		}
		payers, _ := payers(o.Plan, rule, resource)
		for _, payer := range payers {
			paying = append(paying, payer.Address)
		}
	}
	if !made {
		return nil, nil, nil
	}
	for _, address := range paying {
		for _, part := range priced[address].Before {
			billed = append(billed, part.BillIDs...)
		}
	}
	slices.Sort(billed)
	return set, slices.Compact(billed), nil
}

// changes says the plan changes the resource itself. Reading one does not, and
// neither does taking one out of the configuration and leaving it to run, which
// is a no-op here.
func changes(resource plan.Resource) bool {
	return slices.ContainsFunc(resource.Actions, func(action string) bool {
		return action == "create" || action == "update" || action == "delete"
	})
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
		case priced.loses(remedy.Parts):
			waste.Change, waste.Repriced = WasteKept, Repriced{Remedy: name, Pattern: remedy.Pattern, Refused: NoValue, Reason: "the change takes out a setting, and nothing says that the cost ends with it"}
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

// loses says one of the components is gone with a default alone.
func (r Resource) loses(components []string) bool {
	return slices.ContainsFunc(r.goneByDefault, func(component string) bool { return slices.Contains(components, component) })
}
