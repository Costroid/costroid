package estimate

import (
	"cmp"
	"maps"
	"slices"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// UseMove is what the change does to the price of one more unit of a usage key
// that nobody stated, for one resource that is there before the change and
// after it.
type UseMove struct {
	Address string
	// Type is the resource's, as the plan writes it, and Key the usage key.
	Type, Key string
	// Price is how the price moves, one of focusfile's kinds, and Percent, for
	// one that moves by the same share whatever the use is, by how much: above
	// zero where it is higher.
	Price   string
	Percent decimal.Decimal
}

// UseMoves answers how the change moves the price of the use that the estimate
// leaves out, with no need to know the use: more memory for a function makes
// each millisecond of it dearer, however often it runs. A price that stays as
// it is gives no answer.
//
// It prices each such resource again on both sides of the change with units of
// its own for the keys, and compares what one more unit adds. Where a price
// falls with volume, that is the price of the first units that cost anything.
func (r *Result) UseMoves(o Options) ([]UseMove, error) {
	again := r.again()
	var out []UseMove
	for n, resource := range o.Plan.Resources {
		if resource.Creates() || resource.Deletes() || slices.Contains(resource.Actions, "no-op") || n >= len(r.Resources) || !r.Resources[n].waitsForUse() {
			continue
		}
		m, mapped := o.Mappings.Lookup(resource.Provider, resource.Type)
		if !mapped {
			continue
		}
		moves, err := again.reader(o, m, resource).read()
		if err != nil {
			return nil, err
		}
		out = append(out, moves...)
	}
	return out, nil
}

// again is a result of the same month to price a resource in once more. A
// pricing counts what it leaves out, and those counts are of r's own.
func (r *Result) again() *Result {
	return &Result{Start: r.Start, End: r.End, Hours: r.Hours, filled: r.filled}
}

func (r *Result) reader(o Options, m *mapping.Mapping, resource plan.Resource) *useReader {
	return &useReader{o: o, r: r, m: m, resource: resource, has: map[string]bool{}, costs: map[string]sidesCost{}}
}

// waitsForUse says a part of the resource has a price and no quantity, before
// the change or after it.
func (r Resource) waitsForUse() bool {
	return r.usedBefore || slices.ContainsFunc(r.LeftOut, func(left LeftOut) bool { return left.Missing != nil })
}

// useReader prices one resource with units of its own for the usage keys, on
// both sides of the change.
type useReader struct {
	o        Options
	r        *Result
	m        *mapping.Mapping
	resource plan.Resource
	// untold says a cost had a part in it that is not to be told, as one a
	// sensitive value decides, or that no price answers.
	untold bool
	// has says that a side of the change does without the key: the plan states
	// it or the estimate assumes it, so the figure holds what it costs there.
	has map[string]bool
	// costs holds what cost has answered, by the values.
	costs map[string]sidesCost
}

// sidesCost is a cost before the change and after it.
type sidesCost [2]decimal.Decimal

func (c sidesCost) less(other sidesCost) sidesCost {
	return sidesCost{c[0].Sub(other[0]), c[1].Sub(other[1])}
}

func (c sidesCost) none() bool { return c[0].Sign() <= 0 && c[1].Sign() <= 0 }
func (c sidesCost) both() bool { return c[0].Sign() > 0 && c[1].Sign() > 0 }

// about says two amounts are the same but for what rounding a quantity leaves,
// which is less than a hundredth of a percent of either.
func about(a, b decimal.Decimal) bool {
	apart := a.Sub(b)
	if apart.Sign() < 0 {
		apart = b.Sub(a)
	}
	return apart.Mul(decimal.FromInt(10_000)).Cmp(a) <= 0
}

// alike says two costs move by the same share.
func (c sidesCost) alike(other sidesCost) bool {
	return about(c[0].Mul(other[1]), c[1].Mul(other[0]))
}

// cost prices the resource with the values beside the usage file's.
func (u *useReader) cost(values map[string]mapping.Value) (sidesCost, error) {
	of := textOf(values)
	if costs, ok := u.costs[of]; ok {
		return costs, nil
	}
	costs, _, err := u.price(values)
	if err == nil {
		u.costs[of] = costs
	}
	return costs, err
}

// price is cost, with the keys that a side of the change asks for.
func (u *useReader) price(values map[string]mapping.Value) (sidesCost, map[string]mapping.Ask, error) {
	var costs sidesCost
	o := u.o
	o.probe = &probe{values: values, asked: map[string]mapping.Ask{}, both: true}
	priced, err := u.r.sides(o, u.resource)
	if err != nil {
		return costs, nil, err
	}
	u.untold = u.untold || o.probe.refused
	for n, parts := range [][]Priced{priced.Before, priced.After} {
		for _, part := range parts {
			u.untold = u.untold || part.sensitive
			costs[n] = costs[n].Add(part.Cost)
		}
	}
	for _, side := range o.probe.alone {
		for key, ask := range side {
			u.has[key] = u.has[key] || !ask.Needed
		}
	}
	return costs, o.probe.asked, nil
}

// waiting finds the keys a part of the resource waits for on either side of
// the change: the numbers, and the words that pick a price. A key can wait
// behind another, as a function's duration behind its requests.
func (u *useReader) waiting() (numbers, words []string, err error) {
	values := map[string]mapping.Value{}
	for found := true; found; {
		found = false
		_, asked, err := u.price(values)
		if err != nil {
			return nil, nil, err
		}
		for _, name := range slices.Sorted(maps.Keys(asked)) {
			if _, has := values[name]; has || !asked[name].Needed || u.has[name] {
				continue
			}
			if _, stated := u.o.Usage.Lookup(UsageOf(u.resource), name); stated {
				continue
			}
			key := u.m.Usage[name]
			values[name], found = standIn(key, 1), true
			if key.Kind == "number" {
				numbers = append(numbers, name)
			} else {
				words = append(words, name)
			}
		}
	}
	numbers = slices.DeleteFunc(numbers, func(name string) bool { return u.has[name] })
	return numbers, words, nil
}

// maxPower is the largest count of units tried, as a power of ten.
const maxPower = 6

// unit is what one more unit of the key adds on each side, beside the values:
// the first units that cost anything on either side. The first may be free, or
// bought by the thousand. It is not sure of a side that costs nothing where the
// other does, and starts to at a larger count.
func (u *useReader) unit(name string, beside map[string]mapping.Value) (first sidesCost, sure bool, err error) {
	without, err := u.cost(beside)
	if err != nil {
		return first, false, err
	}
	if most, err := u.cost(plus(beside, name, standIn(u.m.Usage[name], 1_000_000))); err != nil || most.less(without).none() {
		return first, true, err
	}
	for power, count := 0, int64(1); power <= maxPower; power, count = power+3, count*1000 {
		once, err := u.cost(plus(beside, name, standIn(u.m.Usage[name], count)))
		if err != nil {
			return first, false, err
		}
		twice, err := u.cost(plus(beside, name, standIn(u.m.Usage[name], 2*count)))
		if err != nil {
			return first, false, err
		}
		more := twice.less(once)
		switch {
		case more.none():
		case first.none():
			first = sidesCost{more[0].DivPow10(power), more[1].DivPow10(power)}
			if first.both() {
				// Past a count that is free, the sides may count another free.
				return first, power == 0 || once.less(without).alike(first), nil
			}
		case more.both():
			return first, false, nil
		}
	}
	return first, true, nil
}

// beside gives each word one of its values and each number the count, but for
// one key. A count of 0 leaves the numbers out.
func (u *useReader) beside(numbers, words []string, count int64, last bool, but string) map[string]mapping.Value {
	values := map[string]mapping.Value{}
	for _, word := range words {
		key := u.m.Usage[word]
		values[word] = standIn(key, 1)
		if last && len(key.Values) > 0 {
			values[word] = mapping.Value{Text: key.Values[len(key.Values)-1]}
		}
	}
	for _, name := range numbers {
		if name != but && count > 0 {
			values[name] = standIn(u.m.Usage[name], count)
		}
	}
	return values
}

func (u *useReader) read() ([]UseMove, error) {
	numbers, words, err := u.waiting()
	if err != nil {
		return nil, err
	}
	if stays, err := u.stays(numbers, words); err != nil || stays || u.untold {
		return nil, err
	}
	var out []UseMove
	for _, name := range numbers {
		// A key that adds a cost by itself is compared by that. What it adds
		// beside the others is told with them: a run of a function costs its
		// price, and the time it takes is another key's.
		cost, sure, err := u.moves(name, u.beside(numbers, words, 0, false, name), u.beside(numbers, words, 0, true, name))
		if err == nil && !cost.both() {
			cost, sure, err = u.moves(name, u.beside(numbers, words, 100, false, name), u.beside(numbers, words, 1000, true, name))
		}
		if err != nil {
			return nil, err
		}
		move := UseMove{Address: u.resource.Address, Type: cmp.Or(u.resource.WrittenAs(), u.resource.Type), Key: name}
		starts, ends := cost[0].Sign() <= 0, cost[1].Sign() <= 0
		if starts != ends {
			if other, err := u.elsewhere(starts); err != nil || other {
				return nil, err
			}
		}
		switch {
		case cost.none(), sure && about(cost[0], cost[1]):
			continue
		case !sure:
			move.Price = focusfile.UsePriceVaries
		case starts:
			move.Price = focusfile.UsePriceStarts
		case ends:
			move.Price = focusfile.UsePriceEnds
		default:
			move.Price = focusfile.UsePriceMoves
			move.Percent = cost[1].Sub(cost[0]).Mul(decimal.FromInt(100)).Quo(cost[0], 2)
		}
		out = append(out, move)
	}
	if u.untold {
		return nil, nil
	}
	return out, nil
}

// elsewhere says another resource prices a part of this one on a side of the
// change, as the instances that run a task do. A use that costs nothing here
// then need not be free there.
func (u *useReader) elsewhere(before bool) (bool, error) {
	var noted []FromBill
	unpriced, err := u.m.Unpriced(u.r.asks(u.o, u.m, providers[u.resource.Provider], u.resource, !before, &noted))
	return slices.ContainsFunc(unpriced, func(part mapping.Unpriced) bool { return part.Elsewhere }), err
}

// stays says the use costs the same on both sides at a few, at a thousand and
// at a million of each key, as it does for most resources of a plan.
func (u *useReader) stays(numbers, words []string) (bool, error) {
	without, err := u.cost(u.beside(numbers, words, 0, false, ""))
	for _, count := range []int64{1, 1000, 1_000_000} {
		if err != nil {
			return false, err
		}
		var with sidesCost
		with, err = u.cost(u.beside(numbers, words, count, false, ""))
		if by := with.less(without); by[0].Cmp(by[1]) != 0 {
			return false, err
		}
	}
	return true, err
}

// moves is unit beside some values, and sure where it moves by the same share
// beside others.
func (u *useReader) moves(name string, some, others map[string]mapping.Value) (sidesCost, bool, error) {
	cost, sure, err := u.unit(name, some)
	if err != nil {
		return cost, false, err
	}
	other, too, err := u.unit(name, others)
	return cost, sure && too && cost.alike(other), err
}
