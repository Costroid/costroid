package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// Repriced is one resource the plan leaves with a kind of waste, priced again
// with the one setting changed that ends it.
type Repriced struct {
	Address string
	// Remedy is the remedy's name in the resource type's mapping, and
	// Pattern the waste it ends.
	Remedy, Pattern string
	// Setting is the setting to change, by its name in the form the resource is
	// written in, and Value the value to give it. Both are empty when Refused is NoValue.
	Setting, Value string
	// Until, when set, is the moment from which Value ends the cost no
	// longer: the moment after its last day of standard support, from the
	// table the price reads.
	Until time.Time
	// Less is what the resource costs less a month, at list price, with the
	// setting changed: nil when Refused is set, and otherwise above zero.
	// The plan does not make the change, so Less is in no total of a Result.
	Less *decimal.Decimal
	// Quality is the worst quality of the parts Less comes from.
	Quality mapping.Quality
	// Refused says why Less is nil, and Reason the same in words that name
	// the parts it is about.
	Refused Refusal
	Reason  string
}

// Refusal is why a repriced resource has no figure.
type Refusal string

const (
	// NoValue is a remedy with no value to give the setting: none ends the
	// cost, or the plan does not tell one or marks it sensitive.
	NoValue Refusal = "no_value"
	// RefusedUnsupported is a part with no price, as planned or with the
	// setting changed.
	RefusedUnsupported Refusal = "unsupported"
	// RefusedDefaulted is a part priced on a default, because the plan does
	// not state a value.
	RefusedDefaulted Refusal = "defaulted_attribute"
	// RefusedNotLower is a resource that costs no less with the setting
	// changed.
	RefusedNotLower Refusal = "not_lower"
)

// Reprice prices the resource at the address a second time for each remedy
// of its mapping whose part it has after the change, with that one setting
// changed, from the same bundle and for the same month. The cost as planned
// less the cost so changed is the figure, over every part of the resource, so
// a setting that ends one cost and raises another tells the difference. A
// resource with no such part, as one the change deletes or one with no charge
// of its own, answers none.
//
// A part with no price is never counted as zero: the answer refuses the
// figure and names the part. A resource the plan does not hold, or that no
// mapping or region prices, is an error that names it.
//
// It reads the options alone: a Result of the same plan stays as it is.
func Reprice(o Options, address string) ([]Repriced, error) {
	n := slices.IndexFunc(o.Plan.Resources, func(r plan.Resource) bool { return r.Address == address })
	if n < 0 {
		return nil, fmt.Errorf("%s is not a resource of the plan", address)
	}
	resource := o.Plan.Resources[n]
	r := &Result{}
	r.Start, r.End = monthOf(o.At)
	r.Hours = int(r.End.Sub(r.Start) / time.Hour)
	planned, err := r.price(o, resource)
	if err != nil {
		return nil, err
	}
	if len(planned.After) == 0 && len(planned.LeftOut) == 0 && planned.Unsupported != "" {
		return nil, fmt.Errorf("%s is not priced: %s", address, planned.Unsupported)
	}
	if resource.Deletes() || planned.Free != "" {
		return nil, nil
	}
	m, _ := o.Mappings.Lookup(resource.Provider, resource.Type)
	in := inPlace(o.Plan, o.Usage, resource, resource.After, r.Hours, o.At)
	var out []Repriced
	for _, name := range slices.Sorted(maps.Keys(m.Remedies)) {
		remedy := m.Remedies[name]
		if !holds(planned, remedy.Parts) {
			continue
		}
		answer := Repriced{Address: address, Remedy: name, Pattern: remedy.Pattern}
		to, why, err := settingValue(m, name, resource, in)
		if err != nil {
			return nil, err
		}
		if why != "" {
			answer.Refused, answer.Reason = NoValue, why
			out = append(out, answer)
			continue
		}
		changed := resource
		if changed.After, err = resource.After.With(remedy.Setting, to.Value); err != nil {
			return nil, err
		}
		repriced, err := r.price(o, changed)
		if err != nil {
			return nil, err
		}
		written := o.words(resource)(resource.Setting(remedy.Setting))
		if written == "" {
			answer.Refused, answer.Reason = NoValue, "the form the resource is written in has no "+remedy.Setting
			out = append(out, answer)
			continue
		}
		if holds(repriced, remedy.Parts) {
			answer.Refused, answer.Reason = NoValue, fmt.Sprintf("%s %s does not end the cost", remedy.Setting, to.Value)
			out = append(out, answer)
			continue
		}
		answer.Setting, answer.Value, answer.Until = written, to.Value, to.Until
		answer.compare(m, planned, repriced)
		out = append(out, answer)
	}
	return out, nil
}

// settingValue answers the value a remedy gives its setting. A setting the
// plan does not state for the resource, as the version a read replica takes
// from its source, or marks sensitive is not the resource's to change or not
// ours to tell.
func settingValue(m *mapping.Mapping, name string, resource plan.Resource, in mapping.Input) (to mapping.Answer, why string, err error) {
	setting := m.Remedies[name].Setting
	stated, err := resource.After.Get(setting)
	switch {
	case err != nil:
		return mapping.Answer{}, "", err
	case stated.Sensitive:
		return mapping.Answer{}, fmt.Sprintf("the plan marks %s sensitive", setting), nil
	case stated.State != plan.Known:
		return mapping.Answer{}, fmt.Sprintf("the plan does not state %s for the resource", setting), nil
	}
	return m.RemedyValue(name, in)
}

// holds says the resource has one of the components after the change, priced
// or left out.
func holds(resource Resource, components []string) bool {
	return slices.ContainsFunc(resource.After, func(part Priced) bool { return slices.Contains(components, part.Component) }) ||
		slices.ContainsFunc(resource.LeftOut, func(left LeftOut) bool { return slices.ContainsFunc(components, left.isOf) })
}

// compare sets the figure from the resource as planned and with the setting
// changed, or why there is none.
func (a *Repriced) compare(m *mapping.Mapping, planned, changed Resource) {
	with := fmt.Sprintf("with %s %s", a.Setting, a.Value)
	d := difference(with, slices.Equal, compared{m, planned, changed})
	a.Refused, a.Reason, a.Quality = d.refused, d.reason, mapping.Complete
	if d.refused == RefusedUnsupported {
		return
	}
	quality := mapping.Complete
	for _, side := range []struct {
		name  string
		parts []Priced
	}{{"as planned", planned.After}, {with, changed.After}} {
		for _, part := range side.parts {
			if part.Quality >= mapping.DefaultedAttribute {
				a.Refused, a.Reason = RefusedDefaulted, fmt.Sprintf("%s is priced on a default %s: %s", part.Component, side.name, strings.Join(part.Reasons, "; "))
				return
			}
			quality = max(quality, part.Quality)
		}
	}
	if d.refused == "" {
		a.Less, a.Quality = &d.less, quality
	}
}

// lower is what a resource costs less a month priced one way than another, or
// why no figure says so.
type lower struct {
	less    decimal.Decimal
	refused Refusal
	reason  string
}

// compared is a resource priced as planned and changed, by its type's mapping.
type compared struct {
	m                *mapping.Mapping
	planned, changed Resource
}

// difference compares the cost of the resources as planned with their cost
// changed, which with says how. alike says whether the parts neither cost
// holds, as planned and changed, leave the difference as it is.
func difference(with string, alike func(before, after []string) bool, resources ...compared) lower {
	refuse := func(why Refusal, reason string) lower {
		return lower{refused: why, reason: reason}
	}
	var costs [2]decimal.Decimal
	for _, of := range resources {
		for n, side := range []struct {
			name     string
			resource Resource
		}{{"as planned", of.planned}, {with, of.changed}} {
			if left, found := unpriced(of.m, side.resource); found {
				return refuse(RefusedUnsupported, fmt.Sprintf("%s has no price %s: %s", left.Component, side.name, left.Reason))
			}
			for _, part := range side.resource.After {
				costs[n] = costs[n].Add(part.Cost)
			}
		}
		// A part the mapping names and does not price, as data transfer, is on
		// both sides alike. One that is on one side alone is a cost the
		// difference would miss.
		if before, after := missed(of.planned), missed(of.changed); !alike(before, after) {
			return refuse(RefusedUnsupported, fmt.Sprintf("the parts not priced differ: %s as planned, %s %s", listed(before), listed(after), with))
		}
	}
	less := costs[0].Sub(costs[1])
	if less.Sign() <= 0 {
		return refuse(RefusedNotLower, fmt.Sprintf("it costs %s %s a month as planned and %s %s %s", currency, costs[0], currency, costs[1], with))
	}
	return lower{less: less}
}

// unpriced answers the first component of the resource that has no price. A
// part left out for want of a usage value, or because its mapping says so,
// has one, and is no difference between the two sides.
func unpriced(m *mapping.Mapping, resource Resource) (LeftOut, bool) {
	for _, left := range resource.LeftOut {
		n := slices.IndexFunc(m.Components, func(c mapping.Component) bool { return left.isOf(c.Name) })
		if n >= 0 && left.Missing == nil && m.Components[n].LeftOut == "" {
			return left, true
		}
	}
	return LeftOut{}, false
}

// missed are the names of the parts left out of the resource's cost, sorted.
func missed(resource Resource) []string {
	var names []string
	for _, left := range resource.LeftOut {
		if !left.Note {
			names = append(names, left.Component)
		}
	}
	slices.Sort(names)
	return names
}

func listed(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}
