package estimate

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// ResourceKeys are the usage keys one resource of the plan asks for.
type ResourceKeys struct {
	usage.Of
	// Priced names the parts that have a price without any of Keys.
	Priced []string
	// Keys are those the usage file does not state. The words that pick a
	// price of the resource come first, then the numbers by PerUnit, the
	// largest first, with those of Beside last. A word that only serves a
	// number comes directly after it.
	Keys []Key
	// Replaces counts the keys left out of Keys because they only take the
	// place of a value the plan states, as nodes does of a group's
	// desired_size.
	Replaces int
	// Asked holds every key the resource asks for, those the usage file
	// states and those of Replaces among them.
	Asked map[string]bool
}

// Key is a usage key a resource asks for and the usage file does not state.
type Key struct {
	Name string
	mapping.UsageKey
	// Default is what the estimate takes without the key, for the Reason the
	// mapping gives. Both are empty when it takes nothing.
	Default, Reason string
	// Assumed says the estimate takes a value without the key, which Default
	// leaves out when the part reads a value the plan marks as sensitive.
	Assumed bool
	// Optional says the estimate says nothing of the part without the key.
	Optional bool
	// Beside says the key is read only once others have a value, as the
	// Region that data goes to beside its gigabytes.
	Beside bool
	// Serves is the key without which this word means nothing, as the Region
	// that data goes to means nothing without its gigabytes.
	Serves string
	// PerUnit is what one more unit costs in a month, zero when no price
	// tells it. WithOthers says it does only once other keys have a value, so
	// PerUnit, at 1 for each of them, serves the order alone.
	PerUnit    decimal.Decimal
	WithOthers bool
}

// probe prices one resource with values of its own for some usage keys, and
// keeps what its mapping asks.
type probe struct {
	values map[string]mapping.Value
	asked  map[string]mapping.Ask
	// before asks the resource as it is before the change, and left holds
	// what is left out of its cost there.
	before bool
	left   []LeftOut
	// both asks it on both sides of the change, and refused says that a part
	// on either has no price, for another reason than a quantity no one gave.
	both, refused bool
	// alone is what each side asks, when both do.
	alone [2]map[string]mapping.Ask
}

func (p *probe) usage(file func(string) (mapping.Value, bool)) func(string) (mapping.Value, bool) {
	return func(key string) (mapping.Value, bool) {
		if value, ok := p.values[key]; ok {
			return value, true
		}
		return file(key)
	}
}

// hears is what one side of the change tells of the keys it asks for.
func (p *probe) hears(after bool) func(mapping.Ask) {
	if !p.both {
		return func(ask mapping.Ask) { hear(p.asked, ask) }
	}
	side := 0
	if after {
		side = 1
	}
	p.alone[side] = map[string]mapping.Ask{}
	return func(ask mapping.Ask) {
		hear(p.asked, ask)
		hear(p.alone[side], ask)
	}
}

// hear keeps the question that says most of the key: a part that needs it,
// then one with a default, then one that asks whether it is stated.
func hear(asked map[string]mapping.Ask, ask mapping.Ask) {
	weight := func(a mapping.Ask) int {
		switch {
		case a.Needed:
			return 2
		case !a.Stated:
			return 1
		}
		return 0
	}
	if before, ok := asked[ask.Key]; !ok || weight(ask) > weight(before) {
		asked[ask.Key] = ask
	}
}

// Keys lists, for each resource that will be there after the change, the
// usage keys it asks for while it is priced. A mapping declares more: those a
// network load balancer needs are not asked for an application one. The
// resources come in the order of their dearest key.
func Keys(o Options) ([]ResourceKeys, error) {
	start, end := monthOf(o.At)
	r := &Result{Start: start, End: end, Hours: int(end.Sub(start) / time.Hour)}
	var out []ResourceKeys
	for _, resource := range o.Plan.Resources {
		m, mapped := o.Mappings.Lookup(resource.Provider, resource.Type)
		if !mapped || resource.Deletes() || len(m.Usage) == 0 {
			continue
		}
		keys, err := (&keyReader{o: o, r: r, m: m, resource: resource}).read()
		if err != nil {
			return nil, err
		}
		if len(keys.Asked) > 0 {
			out = append(out, keys)
		}
	}
	slices.SortStableFunc(out, func(a, b ResourceKeys) int {
		return cmp.Or(b.dearest().Cmp(a.dearest()), cmp.Compare(a.Address, b.Address))
	})
	return out, nil
}

func (k ResourceKeys) dearest() decimal.Decimal {
	var most decimal.Decimal
	for _, key := range k.Keys {
		if key.PerUnit.Cmp(most) > 0 {
			most = key.PerUnit
		}
	}
	return most
}

type keyReader struct {
	o        Options
	r        *Result
	m        *mapping.Mapping
	resource plan.Resource
	// before reads the resource as it is before the change.
	before bool
	// answers holds what with has answered, by the values.
	answers map[string]answer
}

type answer struct {
	priced Resource
	asked  map[string]mapping.Ask
}

// with prices the resource with the values beside the usage file's. What it
// answers of a resource before the change stands in After too.
func (k *keyReader) with(values map[string]mapping.Value) (Resource, map[string]mapping.Ask, error) {
	of := textOf(values)
	if before, ok := k.answers[of]; ok {
		return before.priced, before.asked, nil
	}
	o := k.o
	o.probe = &probe{values: values, asked: map[string]mapping.Ask{}, before: k.before}
	priced, err := k.r.price(o, k.resource)
	if k.before {
		priced.After, priced.LeftOut = priced.Before, o.probe.left
	}
	if err == nil {
		if k.answers == nil {
			k.answers = map[string]answer{}
		}
		k.answers[of] = answer{priced, o.probe.asked}
	}
	return priced, o.probe.asked, err
}

// textOf writes the values as one text, the same for the same values.
func textOf(values map[string]mapping.Value) string {
	var of strings.Builder
	for _, name := range slices.Sorted(maps.Keys(values)) {
		fmt.Fprintf(&of, "%s=%s", name, values[name].Text)
		if n := values[name].Number; n != nil {
			of.WriteString(n.String())
		}
		of.WriteByte('\n')
	}
	return of.String()
}

func (k *keyReader) read() (ResourceKeys, error) {
	out := ResourceKeys{Of: UsageOf(k.resource), Asked: map[string]bool{}}
	base, asked, err := k.with(nil)
	if err != nil {
		return out, err
	}
	for _, part := range base.After {
		if !slices.Contains(out.Priced, part.Component) {
			out.Priced = append(out.Priced, part.Component)
		}
	}
	// A key can wait behind another, as a function's duration behind its
	// requests, so each key asked for gets a value and the mapping is asked
	// again until it names no new one.
	stand, seen := map[string]mapping.Value{}, asked
	for found := true; found; {
		found = false
		for name := range seen {
			out.Asked[name] = true
			if _, has := stand[name]; has || k.stated(name) {
				continue
			}
			stand[name], found = standIn(k.m.Usage[name], 1), true
		}
		if found {
			if _, seen, err = k.with(stand); err != nil {
				return out, err
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(out.Asked)) {
		if k.stated(name) {
			continue
		}
		key, replaces, err := k.key(name, base, asked, stand)
		switch {
		case err != nil:
			return out, err
		case replaces:
			out.Replaces++
		default:
			out.Keys = append(out.Keys, key)
		}
	}
	slices.SortStableFunc(out.Keys, func(a, b Key) int {
		if a.Beside != b.Beside {
			if b.Beside {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.Kind, a.Kind), b.PerUnit.Cmp(a.PerUnit)) // text before number
	})
	out.Keys, err = k.paired(out.Keys, stand)
	return out, err
}

// paired moves each word that serves one number to the place after it. A
// word that several numbers go by, or that has a price of its own, stays
// before them. The word is tried alone first, and where that tells nothing,
// beside the other keys: a service's data has a price only where its tasks
// have one.
func (k *keyReader) paired(keys []Key, stand map[string]mapping.Value) ([]Key, error) {
	for n := range keys {
		if keys[n].Kind == "number" {
			continue
		}
		for _, beside := range []map[string]mapping.Value{nil, stand} {
			var serves []string
			for _, number := range keys {
				// The estimate has a number for itself where it assumes one.
				if number.Kind != "number" || number.Assumed {
					continue
				}
				with, err := k.serves(keys[n], number, beside)
				if err != nil {
					return nil, err
				}
				if with {
					serves = append(serves, number.Name)
				}
			}
			if len(serves) == 1 {
				keys[n].Serves = serves[0]
			}
			if len(serves) > 0 {
				break
			}
		}
	}
	var out []Key
	for _, key := range keys {
		if key.Serves != "" {
			continue
		}
		out = append(out, key)
		for _, word := range keys {
			if word.Serves == key.Name {
				out = append(out, word)
			}
		}
	}
	return out, nil
}

// serves says whether the word means nothing without the number: it changes
// no price while the number is not stated, and once it is, a part starts to
// need the word or the word says something else.
func (k *keyReader) serves(word, number Key, beside map[string]mapping.Value) (bool, error) {
	others := maps.Clone(beside)
	delete(others, word.Name)
	delete(others, number.Name)
	// The first word a key takes is often what the estimate assumes.
	value := standIn(word.UsageKey, 1)
	if len(word.Values) > 0 {
		value.Text = word.Values[len(word.Values)-1]
	}
	numbered := plus(others, number.Name, standIn(number.UsageKey, 1))
	var priced [4]Resource
	var asked [4]map[string]mapping.Ask
	for n, values := range []map[string]mapping.Value{others, plus(others, word.Name, value), numbered, plus(numbered, word.Name, value)} {
		var err error
		if priced[n], asked[n], err = k.with(values); err != nil {
			return false, err
		}
	}
	if !slices.EqualFunc(priced[0].After, priced[1].After, func(a, b Priced) bool {
		return a.Component == b.Component && a.UnitPrice.Cmp(b.UnitPrice) == 0 && a.Quantity.Cmp(b.Quantity) == 0
	}) {
		return false, nil
	}
	_, before := asked[0][word.Name]
	ask, after := asked[2][word.Name]
	if !before {
		return after && !ask.Stated, nil
	}
	return !slices.Equal(news(priced[0], priced[1]), news(priced[2], priced[3])), nil
}

// news is what the second answer says that the first does not, and the other
// way round: the parts with their costs, and those left out with the reason.
func news(before, after Resource) []string {
	say := func(r Resource) []string {
		var lines []string
		for _, part := range r.After {
			lines = append(lines, part.Component+" costs "+part.Cost.String())
		}
		for _, left := range r.LeftOut {
			lines = append(lines, left.Component+" is left out: "+left.Reason)
		}
		return lines
	}
	old, now := say(before), say(after)
	return slices.Concat(
		slices.DeleteFunc(slices.Clone(now), func(line string) bool { return slices.Contains(old, line) }),
		slices.DeleteFunc(slices.Clone(old), func(line string) bool { return slices.Contains(now, line) }))
}

func (k *keyReader) stated(name string) bool {
	_, ok := k.o.Usage.Lookup(UsageOf(k.resource), name)
	return ok
}

// key says what the estimate does without the key and what a unit of it
// costs, or that it only replaces a value of the plan.
func (k *keyReader) key(name string, without Resource, asked map[string]mapping.Ask, stand map[string]mapping.Value) (key Key, replaces bool, err error) {
	key = Key{Name: name, UsageKey: k.m.Usage[name]}
	key.Description = k.o.words(k.resource)(key.Description)
	others := maps.Clone(stand)
	delete(others, name)
	// A key that says nothing by itself, as the Region that data goes to,
	// may do so beside the others.
	replaces = true
	var beside map[string]mapping.Value
	if ask, plain := asked[name]; plain {
		if replaces, err = k.empty(&key, ask, without, nil, stand[name]); err != nil {
			return key, false, err
		}
	}
	if replaces {
		beside, key.Beside = others, true
		if without, asked, err = k.with(beside); err != nil {
			return key, false, err
		}
		ask, still := asked[name]
		if !still {
			return key, true, nil
		}
		if replaces, err = k.empty(&key, ask, without, beside, stand[name]); err != nil || replaces {
			return key, replaces, err
		}
	}
	if key.Kind != "number" {
		return key, false, nil
	}
	if beside == nil {
		if key.PerUnit, err = k.perUnit(name, key.UsageKey, nil); err != nil || key.PerUnit.Sign() > 0 {
			return key, false, err
		}
	}
	key.PerUnit, err = k.perUnit(name, key.UsageKey, others)
	key.WithOthers = key.PerUnit.Sign() > 0
	return key, false, err
}

// empty sets what the estimate does when the key stays empty beside the
// values, and answers whether the key only replaces a value of the plan: the
// mapping asks whether it is stated, no part left out waits for it, and
// stating it brings no part.
func (k *keyReader) empty(key *Key, ask mapping.Ask, without Resource, beside map[string]mapping.Value, value mapping.Value) (replaces bool, err error) {
	if !ask.Stated {
		if !ask.Needed {
			key.Assumed, key.Default, key.Reason = true, ask.Default, k.o.words(k.resource)(ask.Reason)
		}
		return false, nil
	}
	with, _, err := k.with(plus(beside, key.Name, value))
	if err != nil {
		return false, err
	}
	named := regexp.MustCompile(`\b` + key.Name + `\b`)
	waits := slices.ContainsFunc(without.LeftOut, func(left LeftOut) bool { return !left.Note && !left.Elsewhere && named.MatchString(left.Reason) })
	before, after := parts(without), parts(with)
	key.Optional = !waits && !slices.ContainsFunc(before, func(part string) bool { return !slices.Contains(after, part) })
	brings := slices.ContainsFunc(after, func(part string) bool { return !slices.Contains(before, part) })
	return !waits && !brings, nil
}

// perUnit is what one more unit of the key costs in a month. The first units
// may be free, or bought by the thousand, so it looks at larger counts when
// the first unit costs nothing. A cost a sensitive value had a part in is not
// told.
func (k *keyReader) perUnit(name string, usage mapping.UsageKey, beside map[string]mapping.Value) (decimal.Decimal, error) {
	var none decimal.Decimal
	for power := 0; power <= 6; power += 3 {
		n := int64(1)
		for range power {
			n *= 10
		}
		var costs [2]decimal.Decimal
		for i := range costs {
			priced, _, err := k.with(plus(beside, name, standIn(usage, n*int64(i+1))))
			if err != nil {
				return none, err
			}
			for _, part := range priced.After {
				if part.sensitive {
					return none, nil
				}
				costs[i] = costs[i].Add(part.Cost)
			}
		}
		if more := costs[1].Sub(costs[0]); more.Sign() > 0 {
			return more.DivPow10(power), nil
		}
	}
	return none, nil
}

func plus(values map[string]mapping.Value, name string, value mapping.Value) map[string]mapping.Value {
	out := map[string]mapping.Value{}
	maps.Copy(out, values)
	out[name] = value
	return out
}

// parts names the parts of a resource, priced or left out, that are part of
// its cost.
func parts(r Resource) []string {
	var names []string
	for _, part := range r.After {
		names = append(names, part.Component)
	}
	for _, left := range r.LeftOut {
		if !left.Note && !left.Elsewhere {
			names = append(names, left.Component)
		}
	}
	return names
}

// standIn is a value the key takes: the count, its first word, or some word
// for a key that takes any, as the name of a Region.
func standIn(key mapping.UsageKey, count int64) mapping.Value {
	if key.Kind == "number" {
		n := decimal.FromInt(count)
		return mapping.Value{Number: &n}
	}
	if len(key.Values) == 0 {
		return mapping.Value{Text: "word"}
	}
	return mapping.Value{Text: key.Values[0]}
}
