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
	// Price is how the price moves, one of focusfile's kinds. For one that moves
	// by a share, Percent is the most that the use costs more, below zero where
	// it costs less, and Least the least. They are the same for a share that
	// holds however much is used.
	Price          string
	Percent, Least decimal.Decimal
}

// UseMoves answers how the change moves the price of the use that the estimate
// leaves out, with no need to know the use: more memory for a function makes
// each millisecond of it dearer, however often it runs. A price that stays as
// it is gives no answer.
//
// It prices each such resource again on both sides of the change with units of
// its own for the keys, and compares what one more unit adds. Where a price
// falls with volume, the share depends on how much is used, and the answer holds
// the least and the most of it.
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
	// sides are the resource before the change and after it, once read, each
	// without the side that costs nothing. They hear the values and note what
	// they ask.
	sides  []*useSide
	values map[string]mapping.Value
}

// useSide is the resource on one side of the change.
type useSide struct {
	after    bool
	provider string
	in       mapping.Input
	asked    map[string]mapping.Ask
	memory   mapping.Memory
	// costs holds what each answer of a component costs.
	costs map[*mapping.Answered]componentCost
}

// componentCost is what a component costs, and whether that is not to be told.
type componentCost struct {
	cost   decimal.Decimal
	untold bool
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
	if costs, ok := u.costs[textOf(values)]; ok {
		return costs, nil
	}
	costs, _, err := u.price(values)
	return costs, err
}

// readSides reads both sides of the change, for price to ask many times.
func (u *useReader) readSides() {
	u.sides = []*useSide{}
	m, provider := u.o.readable(u.resource, &Resource{})
	if m == nil {
		return
	}
	for _, after := range []bool{false, true} {
		if !u.o.costs(u.resource, after) {
			continue
		}
		side := &useSide{after: after, provider: provider, in: u.r.reads(u.o, m, provider, u.resource, after), costs: map[*mapping.Answered]componentCost{}}
		stated := side.in.Usage
		side.in.Usage = func(key string) (mapping.Value, bool) {
			if value, ok := u.values[key]; ok {
				return value, true
			}
			return stated(key)
		}
		side.in.Asked = func(ask mapping.Ask) { hear(side.asked, ask) }
		u.sides = append(u.sides, side)
	}
}

// price is cost, with the keys that a side of the change asks for.
func (u *useReader) price(values map[string]mapping.Value) (sidesCost, map[string]mapping.Ask, error) {
	var costs sidesCost
	if u.sides == nil {
		u.readSides()
	}
	u.values = values
	asked := map[string]mapping.Ask{}
	for _, side := range u.sides {
		side.asked = map[string]mapping.Ask{}
		answers, err := u.m.EvaluateAgain(side.in, &side.memory)
		if err != nil {
			return costs, nil, err
		}
		at := 0
		if side.after {
			at = 1
		}
		for _, answered := range answers {
			of, known := side.costs[answered]
			if !known {
				of = u.costOf(side, answered.Parts)
				side.costs[answered] = of
			}
			if of.cost.Sign() != 0 {
				costs[at] = costs[at].Add(of.cost)
			}
			u.untold = u.untold || of.untold
		}
		for key, ask := range side.asked {
			hear(asked, ask)
			u.has[key] = u.has[key] || !ask.Needed
		}
	}
	u.costs[textOf(values)] = costs
	return costs, asked, nil
}

// costOf prices the parts of one component. A part with no price is not to be
// told of, but for one that waits for its use.
func (u *useReader) costOf(side *useSide, parts []mapping.Part) (of componentCost) {
	for _, part := range mapping.InTiers(parts, func(shares string) decimal.Decimal {
		return u.r.past(u.o, shareKey{u.resource.Address, shares, side.after})
	}) {
		if part.Undecided {
			of.untold = true
			continue
		}
		if part.Gone {
			continue
		}
		priced, left := u.r.lookup(u.o, side.provider, part.Location, part)
		switch {
		case left != nil:
			of.untold = of.untold || !left.ByUse
		case priced.Quantity.Sign() != 0:
			of.cost = of.cost.Add(priced.Cost)
			of.untold = of.untold || part.Sensitive
		}
	}
	return of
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
	for power, count := 0, int64(1); power <= maxPower; power, count = power+3, count*1000 {
		once, err := u.cost(plus(beside, name, standIn(u.m.Usage[name], count)))
		if err != nil {
			return first, false, err
		}
		if count == 1 && once.less(without).none() {
			// A use that costs nothing at the largest count costs nothing at all.
			if most, err := u.cost(plus(beside, name, standIn(u.m.Usage[name], 1_000_000))); err != nil || most.less(without).none() {
				return first, true, err
			}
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
		beside := [2]map[string]mapping.Value{u.beside(numbers, words, 0, false, name), u.beside(numbers, words, 0, true, name)}
		first, sure, err := u.moves(name, beside)
		if err == nil && !first[0].both() {
			beside = [2]map[string]mapping.Value{u.beside(numbers, words, 100, false, name), u.beside(numbers, words, 1000, true, name)}
			first, sure, err = u.moves(name, beside)
		}
		if err != nil {
			return nil, err
		}
		cost := first[0]
		move := UseMove{Address: u.resource.Address, Type: cmp.Or(u.resource.WrittenAs(), u.resource.Type), Key: name}
		starts, ends := cost[0].Sign() <= 0, cost[1].Sign() <= 0
		if starts != ends {
			if other, err := u.elsewhere(starts); err != nil || other {
				return nil, err
			}
		}
		switch {
		case cost.none():
			continue
		case !sure:
			move.Price = focusfile.UsePriceVaries
		case starts:
			move.Price = focusfile.UsePriceStarts
		case ends:
			move.Price = focusfile.UsePriceEnds
		default:
			move.Price = focusfile.UsePriceMoves
			move.Least, move.Percent, sure, err = u.across(name, first, beside)
			if err != nil {
				return nil, err
			}
			if !sure {
				move.Price, move.Least, move.Percent = focusfile.UsePriceVaries, decimal.Decimal{}, decimal.Decimal{}
			} else if about(cost[0], cost[1]) && focusfile.SameShare(move.Least, move.Percent) {
				continue
			}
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

// moves is unit beside each of the values, and sure where it moves by the same
// share beside both.
func (u *useReader) moves(name string, beside [2]map[string]mapping.Value) (first [2]sidesCost, sure bool, err error) {
	sure = true
	for n, values := range beside {
		one, sureOfOne, err := u.unit(name, values)
		if err != nil {
			return first, false, err
		}
		first[n], sure = one, sure && sureOfOne
	}
	return first, sure && first[0].alike(first[1]), nil
}

// The uses that a share is held to: those that cost from 1 to 10,000 a month on
// the side where they cost more. Few resources go past that, and the price lists
// go on falling there.
var leastUse, mostUse = decimal.FromInt(1), decimal.FromInt(10_000)

// across answers the least and the most by which the use of a key costs more
// after the change, from its first units to a use of mostUse a month. A price
// list falls at volumes of its own on each side, so the share can change with
// the use, and what is dearer at first can be cheaper later. It is not sure
// where one side goes on costing nothing.
func (u *useReader) across(name string, first [2]sidesCost, beside [2]map[string]mapping.Value) (least, most decimal.Decimal, sure bool, err error) {
	least = first[0].percent()
	most = least
	for n, values := range beside {
		of := &useShares{u: u, name: name, beside: values, least: least, most: most}
		if of.without, err = u.cost(values); err != nil {
			return least, most, false, err
		}
		if sure, err = of.read(first[n]); err != nil || !sure {
			return least, most, false, err
		}
		least, most = of.least, of.most
	}
	if focusfile.SameShare(least, most) {
		least, most = first[0].percent(), first[0].percent()
	}
	return least, most, true, nil
}

// useShares reads by which share the use of one key costs more after the
// change, at one count of it after another.
type useShares struct {
	u       *useReader
	name    string
	beside  map[string]mapping.Value
	without sidesCost

	// tried are the counts whose cost is between leastUse and mostUse, and
	// leastAt and mostAt the ones that gave least and most.
	tried           []int64
	least, most     decimal.Decimal
	leastAt, mostAt int
}

// useCounts are the counts tried of each power of ten, in tenths, and maxUse is
// the last such power.
var useCounts = []int64{10, 13, 16, 20, 25, 32, 40, 50, 63, 79}

const maxUse = 1_000_000_000_000

func (s *useShares) cost(count int64) (sidesCost, error) {
	number := decimal.FromInt(count)
	with, err := s.u.cost(plus(s.beside, s.name, mapping.Value{Number: &number}))
	return with.less(s.without), err
}

// read holds the shares from the first units on, whose cost it is given. It
// answers whether both sides cost something throughout.
func (s *useShares) read(first sidesCost) (bool, error) {
	// Prices that fall nowhere up to the most give the share of the first units
	// throughout.
	count := int64(1)
	for count < maxUse && first.dearer().Mul(decimal.FromInt(count)).Cmp(mostUse) < 0 {
		count *= 2
	}
	costs, err := s.cost(count)
	if err != nil {
		return false, err
	}
	if about(costs[0], first[0].Mul(decimal.FromInt(count))) && about(costs[1], first[1].Mul(decimal.FromInt(count))) {
		return true, nil
	}
	last := int64(0)
	for power := int64(1); power <= maxUse; power *= 10 {
		for _, tenths := range useCounts {
			count := tenths * power / 10
			if count == last || count > 1 && first.dearer().Mul(decimal.FromInt(count)).Cmp(leastUse) < 0 {
				continue
			}
			past, both, err := s.try(count)
			if past && err == nil {
				// The last use that costs no more than the most.
				for count-last > max(1, count/1000) && err == nil {
					middle := last + (count-last)/2
					if past, _, err = s.try(middle); past {
						count = middle
					} else {
						last = middle
					}
				}
				if err == nil {
					err = s.turns()
				}
				return true, err
			}
			if err != nil || !both {
				return false, err
			}
			last = count
		}
	}
	return true, s.turns()
}

// try takes the share at a count, and answers whether the use costs more than
// the most, and whether both sides cost something. A use that costs less than
// the least is passed over.
func (s *useShares) try(count int64) (past, both bool, err error) {
	costs, err := s.cost(count)
	switch {
	case err != nil, costs.dearer().Cmp(mostUse) > 0:
		return err == nil, true, err
	case costs.dearer().Cmp(leastUse) < 0:
		return false, true, nil
	case !costs.both():
		return false, false, nil
	}
	s.tried = append(s.tried, count)
	if share := costs.percent(); share.Cmp(s.least) < 0 {
		s.least, s.leastAt = share, len(s.tried)
	} else if share.Cmp(s.most) > 0 {
		s.most, s.mostAt = share, len(s.tried)
	}
	return false, true, nil
}

// turns comes closer to the counts where the least and the most stand, which
// are those where a price falls, between the counts tried beside them.
func (s *useShares) turns() error {
	tried := slices.Clone(s.tried)
	for _, at := range []int{s.leastAt, s.mostAt} {
		if at == 0 {
			continue // that of the first units
		}
		lowest := at == s.leastAt
		from, to := tried[max(at-2, 0)], tried[min(at, len(tried)-1)]
		for to-from > max(2, to/1000) {
			third := (to - from) / 3
			lower, err := s.cost(from + third)
			if err != nil {
				return err
			}
			upper, err := s.cost(to - third)
			if err != nil {
				return err
			}
			shares := [2]decimal.Decimal{lower.percent(), upper.percent()}
			for _, share := range shares {
				if lowest && share.Cmp(s.least) < 0 {
					s.least = share
				} else if !lowest && share.Cmp(s.most) > 0 {
					s.most = share
				}
			}
			if (shares[0].Cmp(shares[1]) < 0) == lowest {
				to -= third
			} else {
				from += third
			}
		}
	}
	return nil
}

// dearer is the cost on the side where it is higher.
func (c sidesCost) dearer() decimal.Decimal {
	if c[0].Cmp(c[1]) > 0 {
		return c[0]
	}
	return c[1]
}

// percent is by how much the cost after the change is above the one before it.
func (c sidesCost) percent() decimal.Decimal {
	return c[1].Sub(c[0]).Mul(decimal.FromInt(100)).Quo(c[0], 2)
}
