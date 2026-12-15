// Package estimate prices a plan's resources a month, from the mappings, the
// usage file and a price bundle the person built.
package estimate

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
	"github.com/Costroid/costroid/internal/prices"
)

// Options are what one estimate reads.
type Options struct {
	Plan     *plan.Plan
	Mappings *mapping.Set
	Usage    *usage.File
	Bundle   *prices.Bundle
	// At is the moment the prices hold at, and its UTC month is the month
	// priced.
	At time.Time
}

// Result is a plan's resources, each priced or said not to be.
type Result struct {
	// Start and End are the UTC month priced, End exclusive, and Hours its
	// hours.
	Start, End time.Time
	Hours      int
	// Partial says the plan is not the whole change.
	Partial bool
	// BundleID and ManifestSHA256 name the prices, and Unsigned, when set,
	// says the bundle's signature was not checked, and why.
	BundleID, ManifestSHA256, Unsigned string
	Resources                          []Resource
}

// Resource is one resource of the plan.
type Resource struct {
	Address, Type string
	// Deleted says the change removes the resource.
	Deleted bool
	// Before and After are its parts priced before and after the change.
	Before, After []Priced
	// Unsupported, when set, says why no part of the resource is priced.
	Unsupported string
	// LeftOut are its parts after the change that are not priced.
	LeftOut []LeftOut
}

// Priced is one part of a resource's cost, priced.
type Priced struct {
	Component, Service, Category, Region string
	SkuID, SkuPriceID, Unit              string
	UnitPrice, Quantity, Cost            decimal.Decimal
	Quality                              mapping.Quality
	Reasons                              []string
}

// LeftOut is a part of a resource's cost left out of the total.
type LeftOut struct {
	Component string
	// Reason says why. A part whose quantity no one gave states its unit
	// price, as "0.045 USD per GB", so the person can weigh it.
	Reason string
}

// providers maps a plan's provider source to the price bundle's provider.
var providers = map[string]string{"hashicorp/aws": "aws", "hashicorp/azurerm": "azure"}

// Run prices every resource of the plan.
func Run(o Options) (*Result, error) {
	start := time.Date(o.At.UTC().Year(), o.At.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	r := &Result{
		Start: start, End: end, Hours: int(end.Sub(start) / time.Hour), Partial: o.Plan.Partial,
		BundleID: o.Bundle.Manifest.BundleID, ManifestSHA256: o.Bundle.ManifestSHA256,
	}
	switch {
	case !o.Bundle.Signed():
		r.Unsigned = "the prices come from an unsigned bundle"
	case !o.Bundle.Checked:
		r.Unsigned = "the prices come from a bundle whose signature was not checked: no trust key was named"
	}
	for _, resource := range o.Plan.Resources {
		priced, err := r.price(o, resource)
		if err != nil {
			return nil, err
		}
		r.Resources = append(r.Resources, priced)
	}
	return r, nil
}

func (r *Result) price(o Options, resource plan.Resource) (Resource, error) {
	out := Resource{Address: resource.Address, Type: resource.Type, Deleted: resource.Deletes()}
	m, mapped := o.Mappings.Lookup(resource.Provider, resource.Type)
	provider, known := providers[resource.Provider]
	if !mapped || !known {
		out.Unsupported = fmt.Sprintf("no mapping prices %s of %s yet", resource.Type, resource.Provider)
		return out, nil
	}
	sides := []struct {
		object plan.Object
		into   *[]Priced
		after  bool
	}{{resource.Before, &out.Before, false}, {resource.After, &out.After, true}}
	for _, side := range sides {
		if side.after && resource.Deletes() || !side.after && resource.Creates() {
			continue
		}
		parts, err := m.Evaluate(mapping.Input{
			Address: resource.Address, Type: resource.Type, After: side.object, MonthHours: r.Hours,
			Usage: func(key string) (mapping.Value, bool) {
				value, ok := o.Usage.Lookup(resource.Address, resource.Type, key)
				return mapping.Value{Number: value.Number, Text: value.Text, From: value.From}, ok
			},
		})
		if err != nil {
			return Resource{}, err
		}
		region, err := regionOf(o.Plan, resource, side.object)
		if err != nil {
			out.Unsupported = err.Error()
			return out, nil
		}
		location, reason := locate(region, side.object)
		for _, part := range parts {
			if reason != "" {
				part.Quality = max(part.Quality, mapping.DefaultedAttribute)
				part.Reasons = append(part.Reasons, reason)
			}
			priced, left := r.lookup(o, provider, location, part)
			switch {
			case left != nil && side.after:
				out.LeftOut = append(out.LeftOut, *left)
			case left != nil:
			case priced.Quantity.Sign() == 0:
				// A part of no quantity costs nothing and is no row; a
				// price of zero, as AWS states for an instance on a
				// Dedicated Host, is one.
			default:
				*side.into = append(*side.into, priced)
			}
		}
	}
	if !resource.Deletes() && len(out.After) == 0 && len(out.LeftOut) > 0 {
		var reasons []string
		for _, left := range out.LeftOut {
			reasons = append(reasons, left.Component+": "+left.Reason)
		}
		out.Unsupported = strings.Join(reasons, "; ")
	}
	return out, nil
}

// regionOf answers the region of one side of a resource: the region the
// resource states, as AWS's provider states one for each resource since its
// version 6, else its provider configuration's.
func regionOf(p *plan.Plan, resource plan.Resource, object plan.Object) (string, error) {
	if value, err := object.Get("region"); err == nil && value.State == plan.Known {
		if text, ok := value.Raw.(string); ok && text != "" {
			return text, nil
		}
	}
	return p.Region(resource)
}

// localZone matches an Availability Zone of a Local Zone, as
// eu-central-1-ist-1a, whose prices AWS states as a location of their own.
var localZone = regexp.MustCompile(`^([a-z]+-[a-z]+-[0-9]+)-([a-z]+-[0-9]+)[a-z]$`)

// locate answers where the resource's prices are: its region, or the Local
// Zone its availability_zone names. A zone the plan does not know prices in
// the region, and the reason says so.
func locate(region string, object plan.Object) (string, string) {
	zone, err := object.Get("availability_zone")
	if err != nil {
		return region, ""
	}
	switch zone.State {
	case plan.Unknown:
		return region, fmt.Sprintf("availability_zone is not known until apply, so the prices are %s's", region)
	case plan.Known:
		if text, ok := zone.Raw.(string); ok {
			if match := localZone.FindStringSubmatch(text); match != nil && match[1] == region {
				return region + "-" + match[2], ""
			}
		}
	}
	return region, ""
}

// lookup prices one part, or says why it is left out.
func (r *Result) lookup(o Options, provider, location string, part mapping.Part) (Priced, *LeftOut) {
	leave := func(reason string) (Priced, *LeftOut) {
		return Priced{}, &LeftOut{Component: part.Component, Reason: reason}
	}
	if part.Unsupported != "" {
		return leave(part.Unsupported)
	}
	query := prices.Query{Provider: provider, Service: part.Service, Region: location, Class: part.Class, Attributes: map[string]string{}, At: o.At}
	for key, value := range part.Where {
		query.Attributes[key] = value
	}
	for key, suffix := range part.WhereEnds {
		values, err := o.Bundle.Values(provider, part.Service, location, key)
		var refusal *prices.Refusal
		if errors.As(err, &refusal) {
			return leave(refusal.Reason + built(provider, part.Service, location))
		}
		if err != nil {
			return leave(err.Error())
		}
		matches := slices.DeleteFunc(values, func(v string) bool { return !strings.HasSuffix(v, "-"+suffix) })
		if len(matches) != 1 {
			return leave(fmt.Sprintf("the prices of %s in %s state %d values of %s that end in -%s, and one is needed", part.Service, location, len(matches), key, suffix))
		}
		query.Attributes[key] = matches[0]
	}
	answer, err := o.Bundle.Lookup(query)
	var refusal *prices.Refusal
	switch {
	case errors.As(err, &refusal) && part.Sensitive:
		return leave("no one price matches, and the attributes that pick it are sensitive, so none is named")
	case errors.As(err, &refusal) && refusal.Kind == prices.NoShard:
		return leave(refusal.Reason + built(provider, part.Service, location))
	case errors.As(err, &refusal):
		return leave(refusal.Reason)
	case err != nil:
		return leave(err.Error())
	}
	row := answer.Row
	switch {
	case row.PricingUnit != part.Unit:
		return leave(fmt.Sprintf("price %s states the unit %s, and the mapping prices %s", row.SkuPriceId, row.PricingUnit, part.Unit))
	case row.PriceBasis != prices.BasisPerUnit:
		return leave(fmt.Sprintf("price %s is not a price per unit", row.SkuPriceId))
	}
	unitPrice, err := decimal.Parse(row.UnitPrice)
	if err != nil {
		return leave(fmt.Sprintf("price %s: %v", row.SkuPriceId, err))
	}
	if part.NotSet != "" {
		return leave(fmt.Sprintf("%s is not set in the usage file, so the quantity is not known; the price is %s USD per %s", part.NotSet, unitPrice, row.PricingUnit))
	}
	cost := unitPrice.Mul(part.Quantity)
	if part.Quantity.Scale() > maxScale || cost.Scale() > maxScale {
		return leave(fmt.Sprintf("the quantity %s times the price %s has more than %d digits after the point", part.Quantity, unitPrice, maxScale))
	}
	return Priced{
		Component: part.Component, Service: part.Service, Category: part.Category, Region: location,
		SkuID: row.SkuId, SkuPriceID: row.SkuPriceId, Unit: row.PricingUnit,
		UnitPrice: unitPrice, Quantity: part.Quantity, Cost: cost,
		Quality: part.Quality, Reasons: part.Reasons,
	}, nil
}

// maxScale is the digits after the point an amount of the row contract holds.
const maxScale = 12

// built is the command that builds a group's prices, after a refusal that
// says the bundle does not hold them.
func built(provider, service, region string) string {
	return fmt.Sprintf(": build them with costroid prices build --provider %s --service %s --region %s", provider, service, region)
}

// Totals are a side's cost of every resource, priced.
func (r *Result) Totals() (before, after decimal.Decimal) {
	for _, resource := range r.Resources {
		for _, p := range resource.Before {
			before = before.Add(p.Cost)
		}
		for _, p := range resource.After {
			after = after.Add(p.Cost)
		}
	}
	return before, after
}

// Sorted answers the resources in address order.
func (r *Result) Sorted() []Resource {
	return slices.SortedFunc(slices.Values(r.Resources), func(a, b Resource) int { return cmp.Compare(a.Address, b.Address) })
}
