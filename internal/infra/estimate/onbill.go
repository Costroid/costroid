package estimate

import (
	"slices"

	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// OnBill are the ids a bill charges something under, in byte order. A bill
// shows what a change saves only where all of them are known, so there are
// either all or none, and Unknown then says why.
type OnBill struct {
	IDs     []string
	Unknown string
}

// The reasons for which no id is known. Each keeps its name, because the object
// of infra savings states it.
const (
	// NoRuleForID says that no public page or bill shows how a bill names a
	// resource of this kind.
	NoRuleForID = "form_unknown"
	// NoIDStated says that the state leaves out what the id is made of.
	NoIDStated = "not_in_state"
	// NewResources says that the change reaches resources that do not run yet.
	NewResources = "new_resources"
)

// And is what both are charged under.
func (b OnBill) And(other OnBill) OnBill {
	switch {
	case b.Unknown != "":
		return b
	case other.Unknown != "":
		return other
	}
	return onBill(slices.Concat(b.IDs, other.IDs))
}

func onBill(ids []string) OnBill {
	slices.Sort(ids)
	return OnBill{IDs: slices.Compact(ids)}
}

// billedUnder are the ids of what the settings of a rule change of the
// resources that pay: of each part that is not the same with them.
func billedUnder(rule mapping.Cheaper, resources []compared) OnBill {
	if rule.Apply.When == mapping.ApplyToNew {
		return OnBill{Unknown: NewResources}
	}
	var ids []string
	for _, resource := range resources {
		for _, part := range resource.planned.After {
			switch {
			case slices.ContainsFunc(resource.changed.After, part.same):
			case len(part.BillIDs) > 0:
				ids = append(ids, part.BillIDs...)
			case resource.m.HasBillIDFor(part.Component):
				return OnBill{Unknown: NoIDStated}
			default:
				return OnBill{Unknown: NoRuleForID}
			}
		}
	}
	if len(ids) == 0 {
		return OnBill{Unknown: NoIDStated}
	}
	return onBill(ids)
}

// billedAs is the id the bill writes for a resource that runs. One that cannot
// be worked out is one the state does not tell.
func (o Options) billedAs(resource plan.Resource, hours int) OnBill {
	m, mapped := o.Mappings.Lookup(resource.Provider, resource.Type)
	if !mapped || !m.HasBillID() || m.BillID.Off != "" {
		return OnBill{Unknown: NoRuleForID}
	}
	id, _, err := m.BillIDOf(input(o.Plan, o.Usage, resource, resource.After, false, "", hours, o.At))
	if id == "" || err != nil {
		return OnBill{Unknown: NoIDStated}
	}
	return onBill([]string{id})
}
