package estimate

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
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
	// Construct is the path of the CDK construct that makes the resource, empty
	// when no template states one.
	Construct string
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

	// Applies is when a change reaches the resource, one of the mapping
	// package's names for it, and Also are the settings the provider refuses
	// it without. Both are of an offer on a plan read from states.
	Applies string
	Also    []CheaperSetting
	// Billed are the ids the bill charges under what the settings change.
	Billed OnBill

	// by is the rule, and values what it gives, in the attributes' own names.
	by     mapping.Cheaper
	values []mapping.CheaperValue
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
	// Look are the changes, in the same order, that would cost less and can
	// lose data or need what a state does not say. A plan read from states has
	// them, and no figure holds what they take off.
	Look []CheaperOffer
	// Unknown counts the resources one rule or more has no offer for because
	// the plan does not state a value it reads.
	Unknown int
}

// Cheaper answers what the rules offer each resource the plan adds or changes,
// and each one whose settings such a resource pays for. Of a plan read from
// states it answers for every resource. It prices the ones that
// pay a second time with the settings of the rule changed, from the same bundle
// and for the same month, and offers nothing where a side has no complete price
// or the second costs no less. The Result is the one Run answered for the same
// options, and stays as it is.
func (r *Result) Cheaper(o Options) (CheaperOffers, error) {
	var out CheaperOffers
	priced := make(map[string]Resource, len(r.Resources))
	for _, resource := range r.Resources {
		priced[resource.Address] = resource
	}
	for _, resource := range o.Plan.Resources {
		m, mapped := o.Mappings.Lookup(resource.Provider, resource.Type)
		if !mapped || len(m.Cheaper) == 0 || resource.Deletes() {
			continue
		}
		unknown := false
		for _, rule := range m.Cheaper {
			offer, known, err := r.cheaper(o, m, rule, resource, priced)
			switch {
			case err != nil:
				return CheaperOffers{}, fmt.Errorf("%s: %w", resource.Address, err)
			case offer != nil && rule.Look != (mapping.Look{}) && o.Plan.Standing != nil:
				out.Look = append(out.Look, *offer)
			case offer != nil:
				out.Offers = append(out.Offers, *offer)
			}
			unknown = unknown || !known
		}
		if unknown {
			out.Unknown++
		}
	}
	for _, offers := range [][]CheaperOffer{out.Offers, out.Look} {
		slices.SortFunc(offers, func(a, b CheaperOffer) int {
			return cmp.Or(cmp.Compare(a.Address, b.Address), cmp.Compare(a.Rule, b.Rule))
		})
	}
	return out, nil
}

// cheaper answers what one rule offers one resource, nil for nothing, and
// whether the plan states all the answer depends on.
func (r *Result) cheaper(o Options, m *mapping.Mapping, rule mapping.Cheaper, resource plan.Resource, priced map[string]Resource) (offer *CheaperOffer, known bool, err error) {
	paying, payersKnown := payers(o.Plan, rule, resource)
	if !o.asks(resource) && !slices.ContainsFunc(paying, o.asks) {
		return nil, true, nil
	}
	runs := running(resource) || slices.ContainsFunc(paying, running)
	if runs && (rule.Running == mapping.RunsNone && o.Plan.Standing == nil || rule.StackReplaces && resource.CloudFormation != nil) {
		return nil, true, nil
	}
	in := inPlace(o.Plan, o.Usage, resource, resource.After, r.Hours, o.At)
	// A reference that picks one of several by the resource's own key counts as
	// stated here, as it does for the ones that pay.
	in.ReferrerByKey = nil
	found, known, err := m.OfferOf(rule, in)
	if found == nil || err != nil {
		return nil, known, err
	}
	offer = &CheaperOffer{Address: resource.Address, Construct: constructOf(resource), Rule: rule.Name, Runs: runs, Until: found.Until, by: rule, values: found.Values}
	changed := resource
	for n, value := range found.Values {
		stated, err := resource.After.Get(value.Path)
		if err != nil {
			return nil, false, err
		}
		if stated.Sensitive || n == 0 && stated.State != plan.Known && !rule.Unset {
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
	if o.Plan.Standing != nil {
		if err := offer.applied(resource, found.Also); err != nil {
			return nil, false, err
		}
	}
	if !payersKnown {
		return nil, false, nil
	}
	if len(rule.PaidBy) > 0 {
		o.instead = map[string]plan.Object{resource.Address: changed.After}
		for n, payer := range paying {
			suits := false
			if paying[n], suits, known, err = paysFor(rule, payer, found.Values[0].To); err != nil || !suits {
				return nil, known, err
			}
		}
	} else {
		paying = []plan.Resource{changed}
	}
	return r.lower(o, rule, offer, paying, priced)
}

// applied states when the offer reaches a resource that runs, and the settings
// it needs beside its own that the resource does not have.
func (c *CheaperOffer) applied(resource plan.Resource, also []mapping.CheaperValue) error {
	c.Applies = c.by.Apply.When
	if c.Applies == mapping.ApplyInWindow {
		now, err := resource.After.Get(mapping.ApplyImmediately)
		if err != nil {
			return err
		}
		if now.Raw == true {
			c.Applies = mapping.ApplyAtOnce
		}
	}
	for _, value := range also {
		stated, err := resource.After.Get(value.Path)
		if err != nil {
			return err
		}
		if from := plainly(stated); from != value.To {
			c.Also = append(c.Also, CheaperSetting{Path: value.Path, From: from, To: value.To})
		}
	}
	return nil
}

// lower sets the offer's figure from the resources that pay, given with the
// settings changed, and answers nil where they cost no less.
func (r *Result) lower(o Options, rule mapping.Cheaper, offer *CheaperOffer, paying []plan.Resource, priced map[string]Resource) (*CheaperOffer, bool, error) {
	var both []compared
	ends := len(rule.Parts) == 0
	for _, changed := range paying {
		m, mapped := o.Mappings.Lookup(changed.Provider, changed.Type)
		planned := priced[changed.Address]
		if !mapped || holds(planned, rule.Without) {
			return nil, true, nil
		}
		ends = ends || holds(planned, rule.Parts)
		both = append(both, compared{m: m, planned: planned})
	}
	if !ends {
		return nil, true, nil
	}
	for n, changed := range paying {
		again, err := r.price(o, changed)
		if err != nil {
			return nil, false, err
		}
		if len(rule.Parts) > 0 && holds(again, rule.Parts) {
			return nil, true, nil
		}
		both[n].planned, both[n].changed = without(rule.Apart, both[n].planned, again)
		offer.Quality = max(offer.Quality, qualityOf(both[n].planned.After, again.After))
	}
	// A part with no price that the settings end only adds to what they take
	// off, so the figure stands as the least of it.
	d := difference("with the settings changed", func(before, after []string) bool {
		return !slices.ContainsFunc(after, func(part string) bool {
			return !slices.Contains(before, part) && !slices.ContainsFunc(before, func(old string) bool { return rule.Becomes[old] == part })
		})
	}, both...)
	if d.refused != "" {
		return nil, true, nil
	}
	offer.Less, offer.Billed = d.less, billedUnder(rule, both)
	return offer, true, nil
}

// without leaves out of both sides the parts of the components named that have
// no price on either, for one reason.
func without(components []string, planned, changed Resource) (Resource, Resource) {
	outside := func(from, other Resource) []LeftOut {
		return slices.DeleteFunc(slices.Clone(from.LeftOut), func(left LeftOut) bool {
			return slices.ContainsFunc(components, left.isOf) && slices.ContainsFunc(other.LeftOut, func(same LeftOut) bool {
				return same.Component == left.Component && same.Reason == left.Reason
			})
		})
	}
	before, after := outside(planned, changed), outside(changed, planned)
	planned.LeftOut, changed.LeftOut = before, after
	return planned, changed
}

// asks says that an offer or a charge is looked for on the resource: on one the
// plan changes, and on each of a plan read from states, which changes none.
func (o Options) asks(resource plan.Resource) bool {
	// The settings of a rule are Terraform's, and a manifest has others.
	return resource.Kubernetes == nil && (o.Plan.Standing != nil || changes(resource))
}

// running says the resource runs before the change, which does not replace it.
func running(resource plan.Resource) bool {
	return !resource.Creates() && !slices.Contains(resource.Actions, "delete")
}

// payers are the resources that pay for the settings of resource by the rule,
// none where it pays itself. known is false when the plan does not tell which
// resource one of a payer's type names.
func payers(p *plan.Plan, rule mapping.Cheaper, resource plan.Resource) (paying []plan.Resource, known bool) {
	known = true
	for _, payer := range rule.PaidBy {
		if payer.KeepsItsOwn && p.Standing != nil {
			continue
		}
		for _, path := range payer.Paths() {
			found, told := p.ReferrerResources(resource, payer.Type, path)
			known = known && told
			for _, one := range found {
				if !slices.ContainsFunc(paying, func(other plan.Resource) bool { return other.Address == one.Address }) {
					paying = append(paying, one)
				}
			}
		}
	}
	return paying, known
}

// paysFor answers a payer with the attribute that repeats the rule's first
// setting changed too. suits is false for one the new value is not for, or one
// that does not state what says so, and known is then false.
func paysFor(rule mapping.Cheaper, payer plan.Resource, to any) (changed plan.Resource, suits, known bool, err error) {
	n := slices.IndexFunc(rule.PaidBy, func(p mapping.Payer) bool { return p.Type == payer.Type })
	of := rule.PaidBy[n]
	for path, pattern := range of.Unlike {
		value, err := payer.After.Get(path)
		text, is := value.Raw.(string)
		if err != nil || value.State != plan.Known || value.Sensitive || !is {
			return payer, false, false, err
		}
		if matched, err := regexp.MatchString(pattern, text); matched || err != nil {
			return payer, false, true, err
		}
	}
	if of.Repeats == "" {
		return payer, true, true, nil
	}
	value, err := payer.After.Get(of.Repeats)
	if err == nil && value.State == plan.Known {
		payer.After, err = payer.After.With(of.Repeats, to)
	}
	return payer, true, true, err
}

// referencedInstead reads the attributes of o.instead for the resources it
// names, and the plan's for any other.
func (o Options) referencedInstead(resource plan.Resource, planned func(path, resourceType string) (plan.Object, bool)) func(path, resourceType string) (plan.Object, bool) {
	return func(path, resourceType string) (plan.Object, bool) {
		if object, changed := o.instead[o.Plan.ReferencedAddress(resource, path, resourceType)]; changed {
			return object, true
		}
		return planned(path, resourceType)
	}
}

// qualityOf is the worst quality of the parts that are not the same on both
// sides. One that is, as the storage of a database whose version changes, is no
// part of the difference, whatever its price rests on.
func qualityOf(planned, changed []Priced) mapping.Quality {
	worst := mapping.Complete
	for _, sides := range [][2][]Priced{{planned, changed}, {changed, planned}} {
		for _, part := range sides[0] {
			if !slices.ContainsFunc(sides[1], part.same) {
				worst = max(worst, part.Quality)
			}
		}
	}
	return worst
}

// same says that a part costs the same amount for the same thing.
func (p Priced) same(other Priced) bool {
	return p.Component == other.Component && p.SkuPriceID == other.SkuPriceID && p.Quantity.Cmp(other.Quantity) == 0 && p.Cost.Cmp(other.Cost) == 0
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
