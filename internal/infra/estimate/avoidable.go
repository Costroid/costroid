package estimate

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// AvoidableCharge is one resource the plan adds or changes that pays by use for
// what a free resource beside it does, by one rule of mapping.AvoidableRules.
// The plan does not say how much is used, so it holds the price of one unit.
type AvoidableCharge struct {
	Address string
	// Rule is the rule's name.
	Rule string
	// Runs says the resource runs before the change, and the change does not
	// replace it.
	Runs bool
	// Unit and UnitPrice are the price of the charge, in the price list's own
	// unit and currency.
	Currency, Unit string
	UnitPrice      decimal.Decimal
	// Add is the type of the free resource and its settings, in the names of the
	// form the resource is written in.
	Add      string
	Settings []AddedSetting
	// Billed is the id the bill charges the resource under, for one of a plan
	// read from states.
	Billed OnBill
}

// AddedSetting is one setting of a resource to add, and the text to give it.
type AddedSetting struct {
	Path, To string
}

// awsRegion is a Region of AWS's by its code. A Local Zone's and a Wavelength
// Zone's have more behind the number.
var awsRegion = regexp.MustCompile(`^[a-z]{2}(?:-[a-z]+)+-[0-9]$`)

// Avoidable answers the charges of the plan's resources that the rules end. It
// answers none for a plan that leaves resources out, because the free resource
// can be one of them, and none where the plan has a resource that may be it.
// The Result is the one Run answered for the same options.
func (r *Result) Avoidable(o Options) []AvoidableCharge {
	if len(o.Mappings.Avoidable) == 0 || r.Covers != "" {
		return nil
	}
	priced := make(map[string]Resource, len(r.Resources))
	for _, resource := range r.Resources {
		priced[resource.Address] = resource
	}
	var out []AvoidableCharge
	for _, rule := range o.Mappings.Avoidable {
		if rule.Beside != "" && len(staying(o.Plan, rule.Beside)) == 0 {
			continue
		}
		networks, there := staying(o.Plan, rule.Within), o.Plan.Standing == nil && mayHold(o.Plan, rule.Add, "")
		for _, resource := range o.Plan.Resources {
			if resource.Type != rule.Type || resource.Deletes() || !o.asks(resource) || there {
				continue
			}
			network, in := within(o.Plan, resource, networks)
			// A state knows the network of each resource, and states read
			// together hold networks that have nothing to do with each other.
			if !in || o.Plan.Standing != nil && (mayHold(o.Plan, rule.Add, knownText(network.After, "id")) || rule.Beside != "" && !inRegionOf(o.Plan, resource, rule.Beside)) {
				continue
			}
			if charge, pays := o.avoidable(rule, resource, priced[resource.Address]); pays {
				if o.Plan.Standing != nil {
					charge.Billed = o.billedAs(resource, r.Hours)
				}
				out = append(out, charge)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b AvoidableCharge) int {
		return cmp.Or(cmp.Compare(a.Address, b.Address), cmp.Compare(a.Rule, b.Rule))
	})
	return out
}

// avoidable is what one resource pays by the rule. pays is false where it pays
// nothing for its use, or the plan does not say.
func (o Options) avoidable(rule mapping.Avoidable, resource plan.Resource, priced Resource) (charge AvoidableCharge, pays bool) {
	for path, ruled := range rule.Unless {
		value, err := resource.After.Get(path)
		if err != nil || value.State == plan.Unknown || value.Sensitive || value.State == plan.Known && value.Raw == ruled {
			return charge, false
		}
	}
	region, err := regionOf(o.Plan, resource, resource.After)
	if err != nil || !awsRegion.MatchString(region) {
		return charge, false
	}
	charge = AvoidableCharge{Address: resource.Address, Rule: rule.Name, Runs: running(resource), Currency: "USD"}
	// A price of another place is one of a Local Zone, for which the
	// provider's page does not say what the free resource does.
	for _, part := range priced.After {
		if slices.Contains(rule.Parts, part.Component) && part.Region == region {
			charge.Unit, charge.UnitPrice = part.Unit, part.UnitPrice
		}
	}
	for _, left := range priced.LeftOut {
		if slices.Contains(rule.Parts, left.Component) && left.Missing != nil && left.Region == region {
			charge.Currency, charge.Unit, charge.UnitPrice = left.Missing.Currency, left.Missing.Unit, left.Missing.UnitPrice
		}
	}
	if charge.UnitPrice.Sign() <= 0 {
		return charge, false
	}
	var paths []string
	for _, setting := range rule.Add.Settings {
		paths = append(paths, setting.Path)
	}
	kind, named := resource.Named(rule.Add.Type, paths...)
	if kind == "" {
		return charge, false
	}
	charge.Add = kind
	for n, setting := range rule.Add.Settings {
		charge.Settings = append(charge.Settings, AddedSetting{Path: named[n], To: setting.In(region)})
	}
	return charge, true
}

// staying are the resources of a type that stand after the change.
func staying(p *plan.Plan, resourceType string) []plan.Resource {
	var found []plan.Resource
	for _, resource := range p.Resources {
		if resource.Type == resourceType && !slices.Equal(resource.Actions, []string{"delete"}) {
			found = append(found, resource)
		}
	}
	return found
}

// inRegionOf says that one of resourceType stands in the Region of the resource.
func inRegionOf(p *plan.Plan, resource plan.Resource, resourceType string) bool {
	region, err := regionOf(p, resource, resource.After)
	return err == nil && slices.ContainsFunc(staying(p, resourceType), func(other plan.Resource) bool {
		of, err := regionOf(p, other, other.After)
		return err == nil && of == region
	})
}

// mayHold says that the plan has the free resource, or one of its type that does
// not say which it is. It is asked of the whole plan: the plan does not always
// say which network a resource is in. Where network is set, one that states
// another network does not count.
func mayHold(p *plan.Plan, free mapping.FreeResource, network string) bool {
	naming := free.Naming()
	_, ending, _ := strings.Cut(naming.To, "{region}")
	for _, resourceType := range append([]string{free.Type}, free.Also...) {
		for _, resource := range staying(p, resourceType) {
			object := resource.After
			if resource.Deletes() {
				// It is forgotten, and stands outside this configuration.
				object = resource.Before
			}
			if of := knownText(object, "vpc_id"); network != "" && of != "" && of != network {
				continue
			}
			value, err := object.Get(naming.Path)
			name, stated := value.Raw.(string)
			if err != nil || resource.Untold != "" || value.State != plan.Known || !stated || strings.HasSuffix(name, ending) {
				return true
			}
		}
	}
	return false
}

// within answers the network the resource is in where it is one of networks,
// which stand in the plan.
func within(p *plan.Plan, resource plan.Resource, networks []plan.Resource) (network plan.Resource, in bool) {
	one := func(is func(plan.Resource) bool) (plan.Resource, bool) {
		if n := slices.IndexFunc(networks, is); n >= 0 {
			return networks[n], true
		}
		return plan.Resource{}, false
	}
	of := resource
	subnet, id := p.ReferencedAddress(resource, "subnet_id", "aws_subnet"), knownText(resource.After, "subnet_id")
	if n := slices.IndexFunc(p.Resources, func(other plan.Resource) bool {
		return other.Address == subnet || id != "" && other.Type == "aws_subnet" && knownText(other.After, "id") == id
	}); n >= 0 {
		of = p.Resources[n]
	} else if id != "" {
		// The subnet is one the plan does not make, and so is its network.
		return plan.Resource{}, false
	}
	if named := p.ReferencedAddress(of, "vpc_id", "aws_vpc"); named != "" {
		return one(func(other plan.Resource) bool { return other.Address == named })
	}
	id = knownText(of.After, "vpc_id")
	return one(func(network plan.Resource) bool {
		if id != "" {
			return knownText(network.After, "id") == id
		}
		// The way from one to the other goes through a value the plan does not
		// show, as a local one of a module, whose network is then the one beside
		// the resource.
		return network.Module() == resource.Module()
	})
}
