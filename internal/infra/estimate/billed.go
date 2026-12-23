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

// Billed is what a month's bill holds for one resource, by the id of the SKU
// it was charged at.
type Billed map[string]BilledQuantity

// BilledQuantity is the quantity of one SKU, over all of its tiers, in the
// unit the price is stated in.
type BilledQuantity struct {
	Quantity decimal.Decimal
	Unit     string
	// Similar, when set, says the quantity is the middle one of so many other
	// resources, and not the resource's own.
	Similar int
}

// BillQuestion is what a bill is asked for a plan.
type BillQuestion struct {
	// Resources are those that were there before the change.
	Resources []BilledResource
	// New are the numbers of the resources the change creates, which no bill
	// knows: each is asked of others of the resource's kind.
	New []NewQuantity
}

// Creates says the resource is one the change creates.
func (q BillQuestion) Creates(address string) bool {
	return slices.ContainsFunc(q.New, func(n NewQuantity) bool { return n.Address == address })
}

// BilledResource is a resource the bill can hold, and what to read of it.
type BilledResource struct {
	Address string
	// Provider is aws, azure or google.
	Provider string
	// IDs are those the plan states for the resource. A bill writes one of
	// them, or one that ends in it.
	IDs []string
	// SKUs are those whose quantity the resource's usage keys decide.
	SKUs []string
}

// NewQuantity is a SKU of a resource the change creates.
type NewQuantity struct {
	Address, Provider, SKU string
	// With are the SKUs of what such a resource is charged whatever its use,
	// as a gateway's hours. Only a resource the bill holds at one of them is
	// of its kind. Empty when the SKU alone tells the kind.
	With []string
}

// BilledKeys are the usage keys a bill gives a value for one resource.
type BilledKeys struct {
	usage.Of
	Values map[string]decimal.Decimal
	// Similar is of how many resources a value is the middle one, by its
	// key, for a resource the change creates.
	Similar map[string]int
	// Open holds each number the resource asks for that the bill gives no
	// value, and why.
	Open map[string]string
}

// AskBill says what to ask a bill of the plan's resources. A word the usage
// file does not state picks no SKU here.
func AskBill(o Options) (BillQuestion, error) {
	var out BillQuestion
	err := eachBilled(o, o.At, func(s *solver) error {
		moved, movers, err := s.movers()
		if err != nil {
			return err
		}
		resource := s.on.resource
		if !s.created {
			ids, err := s.on.billIDs()
			if err != nil {
				return err
			}
			skus := slices.Sorted(maps.Keys(movers))
			if len(ids) > 0 && len(skus) > 0 {
				out.Resources = append(out.Resources, BilledResource{Address: resource.Address, Provider: providers[resource.Provider], IDs: ids, SKUs: skus})
			}
			return nil
		}
		fixed, _, err := s.on.with(nil)
		if err != nil {
			return err
		}
		var with []string
		for _, part := range fixed.After {
			with = append(with, part.SkuID)
		}
		slices.Sort(with)
		with = slices.Compact(with)
		for _, name := range s.open {
			if len(with) == 0 && traffic.MatchString(name) {
				continue
			}
			for _, sku := range slices.Sorted(maps.Keys(moved[name])) {
				if len(movers[sku]) == 1 && !slices.Contains(with, sku) {
					out.New = append(out.New, NewQuantity{Address: resource.Address, Provider: providers[resource.Provider], SKU: sku, With: with[:min(len(with), maxWith)]})
				}
			}
		}
		return nil
	})
	return out, err
}

const (
	// maxWith bounds the SKUs that tell a resource's kind.
	maxWith = 16
	// maxBillIDs is how many ids a plan states for one resource.
	maxBillIDs = 3
)

// traffic names the keys of data that any resource can send, and of the
// addresses any can hold: their price tells nothing of the resource's kind.
var traffic = regexp.MustCompile(`_egress_gb$|cross_(zone|region)_gb$|^public_ipv4_addresses$`)

// billIDs are the ids of the resource before the change that its bill can
// write: those the plan states, and the one its mapping makes of them, as an
// Aurora cluster's, which the bill names by an id its ARN does not hold.
func (k *keyReader) billIDs() ([]string, error) {
	out := make([]string, 0, maxBillIDs)
	add := func(text string) {
		if text != "" && !slices.ContainsFunc(out, func(other string) bool { return strings.EqualFold(other, text) }) {
			out = append(out, text)
		}
	}
	resource := k.resource
	for _, name := range []string{"id", "arn"} {
		value, err := resource.Before.Get(name)
		text, ok := value.Raw.(string)
		if err != nil || !ok || value.State != plan.Known || value.Sensitive || text == "*" || len(text) > mapping.MaxBillID {
			continue
		}
		add(text)
	}
	was, stood := k.o.Plan.Stood(resource)
	id, _, err := k.m.BillIDOf(input(was, k.o.Usage, stood, stood.After, "", k.r.Hours, k.o.At))
	add(id)
	return out, err
}

// KeysFromBill answers the usage keys at which the estimate has the
// quantities of a month's bill, by the address of each resource. The mapping
// says what a key does to each quantity, so each number is the one at which
// the two agree. It reads a resource as it is before the change, which is the
// one the bill is of, and no number the usage file states.
//
// A resource the change creates is read as it will be, and takes only a
// number that stands on a SKU of its own: the middle of two quantities is not
// the middle of what follows from both.
func KeysFromBill(o Options, month time.Time, billed map[string]Billed) ([]BilledKeys, error) {
	var out []BilledKeys
	err := eachBilled(o, month, func(s *solver) error {
		bill, ok := billed[s.on.resource.Address]
		if !ok || len(s.open) == 0 {
			return nil
		}
		keys, err := s.solve(bill)
		if err == nil {
			out = append(out, keys)
		}
		return err
	})
	return out, err
}

// eachBilled calls do with a solver for each resource of the plan that a
// mapping reads usage keys for.
func eachBilled(o Options, month time.Time, do func(*solver) error) error {
	start, end := monthOf(month)
	r := &Result{Start: start, End: end, Hours: int(end.Sub(start) / time.Hour)}
	o.Usage = o.Usage.Words()
	for _, resource := range o.Plan.Resources {
		m, mapped := o.Mappings.Lookup(resource.Provider, resource.Type)
		if _, known := providers[resource.Provider]; !mapped || !known || len(m.Usage) == 0 {
			continue
		}
		before := &keyReader{o: o, r: r, m: m, resource: resource, before: true}
		after := &keyReader{o: o, r: r, m: m, resource: resource}
		s := &solver{on: before, after: after, values: map[string]mapping.Value{}}
		switch {
		case resource.Creates() && !resource.Deletes():
			s.on, s.after, s.created = after, nil, true
		case resource.Deletes() && !resource.Creates():
			s.after = nil
		}
		keys, err := s.on.read()
		if err != nil {
			return fmt.Errorf("%s: %w", resource.Address, err)
		}
		for _, key := range keys.Keys {
			// What the estimate takes from the plan for a new resource says
			// more of it than another resource does.
			if key.Kind == "number" && (!s.created || !key.Assumed) {
				s.open = append(s.open, key.Name)
			}
		}
		slices.Sort(s.open)
		if err := do(s); err != nil {
			return fmt.Errorf("%s: %w", resource.Address, err)
		}
	}
	return nil
}

type solver struct {
	// on prices the resource before the change, and after once it is made,
	// nil when the change deletes it. For one the change creates, on prices
	// what it makes.
	on, after *keyReader
	created   bool
	// open are the numbers with no value yet, and values those with one.
	open   []string
	values map[string]mapping.Value
}

// solve gives each key its value from a SKU that no other open key has a
// part in. A value can free the next: once a function's requests are known,
// only its duration is left in its gigabyte-seconds.
func (s *solver) solve(bill Billed) (BilledKeys, error) {
	out := BilledKeys{Of: UsageOf(s.on.resource), Values: map[string]decimal.Decimal{}, Similar: map[string]int{}, Open: map[string]string{}}
	for found := true; found && len(s.open) > 0; {
		found = false
		moved, movers, err := s.movers()
		if err != nil {
			return out, err
		}
		solved := map[string]decimal.Decimal{}
		for _, name := range s.open {
			value, similar, why, err := s.from(bill, name, moved[name], movers)
			if err != nil {
				return out, err
			}
			if why != "" {
				out.Open[name] = why
				continue
			}
			delete(out.Open, name)
			solved[name] = value
			if similar > 0 {
				out.Similar[name] = similar
			}
		}
		for name, value := range solved {
			out.Values[name], s.values[name], found = value, mapping.Value{Number: &value}, !s.created
		}
		s.open = slices.DeleteFunc(s.open, func(name string) bool { _, ok := solved[name]; return ok })
	}
	return out, nil
}

// movers answers the SKUs each open key moves, and the open keys that move
// each SKU.
func (s *solver) movers() (moved map[string]map[string]quantity, movers map[string][]string, err error) {
	moved, movers = map[string]map[string]quantity{}, map[string][]string{}
	for _, name := range s.open {
		if moved[name], err = s.moves(name); err != nil {
			return nil, nil, err
		}
		for sku := range moved[name] {
			movers[sku] = append(movers[sku], name)
		}
	}
	return moved, movers, nil
}

// from answers the value of a key by the SKUs it alone moves and of how many
// other resources it is the middle one, or why there is none.
func (s *solver) from(bill Billed, name string, moved map[string]quantity, movers map[string][]string) (value decimal.Decimal, similar int, why string, err error) {
	var none decimal.Decimal
	if len(moved) == 0 {
		return none, 0, "it moves no quantity of the estimate by itself", nil
	}
	whole, err := s.whole(name)
	if err != nil {
		return none, 0, "", err
	}
	found := false
	for _, sku := range slices.Sorted(maps.Keys(moved)) {
		if others := movers[sku]; len(others) > 1 {
			why = cmp.Or(why, "the bill does not tell it apart from "+strings.Join(slices.DeleteFunc(slices.Clone(others), func(other string) bool { return other == name }), " and "))
			continue
		}
		held, ok := bill[sku]
		if !ok {
			why = cmp.Or(why, fmt.Sprintf("the bill holds no quantity of its SKU %s", sku))
			continue
		}
		if held.Unit != moved[sku].unit {
			why = cmp.Or(why, fmt.Sprintf("the bill counts SKU %s in %s, and the price is per %s", sku, held.Unit, moved[sku].unit))
			continue
		}
		at, refused, err := s.at(name, sku, held.Quantity, whole)
		if err == nil && refused == "" {
			refused, err = s.wide(name, sku, at, whole)
		}
		switch {
		case err != nil:
			return none, 0, "", err
		case refused != "":
			return none, 0, refused, nil
		case !found:
			value, similar, found = at, held.Similar, true
		case !near(value, at, whole):
			return none, 0, fmt.Sprintf("two SKUs of the bill give it two values, %s and %s", value, at), nil
		default:
			similar = min(similar, held.Similar)
		}
	}
	if !found {
		return none, 0, why, nil
	}
	return value, similar, "", nil
}

// near says two values of a key agree: within one in a hundred, or one apart
// for a key counted in whole units, each of which was rounded up.
func near(a, b decimal.Decimal, whole bool) bool {
	apart := a.Sub(b)
	if apart.Sign() < 0 {
		apart = b.Sub(a)
	}
	return apart.Mul(decimal.FromInt(100)).Cmp(b) <= 0 || whole && apart.Cmp(decimal.FromInt(1)) <= 0
}

const (
	// digits are the significant digits of a value read from a bill.
	digits = 6
	// most is the power of ten no usage key goes past.
	most = 18
	// tries bounds the search for one value. Most quantities are a multiple
	// of their key, which the first try finds.
	tries = 100
)

// at finds the value of the key at which the estimate has the quantity of the
// SKU. A quantity never falls while its key rises, so it lies between a value
// with less and one with enough.
func (s *solver) at(name, sku string, billed decimal.Decimal, whole bool) (value decimal.Decimal, why string, err error) {
	of := func(at decimal.Decimal) (decimal.Decimal, error) {
		held, err := s.quantities(name, at)
		return held[sku].is, err
	}
	round := func(at decimal.Decimal) decimal.Decimal {
		if whole {
			return up(at)
		}
		return at
	}
	var low, high decimal.Decimal
	less, err := of(low)
	if err != nil {
		return low, "", err
	}
	if c := billed.Cmp(less); c == 0 {
		return low, "", nil
	} else if c < 0 {
		return low, fmt.Sprintf("the bill holds %s of SKU %s, less than the estimate has without it, %s", billed, sku, less), nil
	}
	high = decimal.FromInt(1)
	enough, err := of(high)
	for power := 0; err == nil && enough.Cmp(billed) < 0; power++ {
		if power == most {
			return low, fmt.Sprintf("no value of it gives the %s of SKU %s that the bill holds", billed, sku), nil
		}
		low, less = high, enough
		high = high.Mul(decimal.FromInt(10))
		enough, err = of(high)
	}
	// Each try goes where a straight line between the two would have the
	// quantity, and every other one halfway, for a quantity that goes in steps.
	for try := 0; err == nil && try < tries && enough.Cmp(billed) != 0; try++ {
		span := high.Sub(low)
		if whole && span.Cmp(decimal.FromInt(1)) <= 0 || significant(high, digits+2).Cmp(significant(low, digits+2)) == 0 {
			break
		}
		places := max(0, digits+3-magnitude(high))
		middle := low.Add(high).Quo(decimal.FromInt(2), places)
		if try%2 == 0 {
			middle = low.Add(span.Mul(billed.Sub(less)).Quo(enough.Sub(less), places))
		}
		middle = round(middle)
		if middle.Cmp(low) <= 0 || middle.Cmp(high) >= 0 {
			if middle = round(low.Add(high).Quo(decimal.FromInt(2), places)); middle.Cmp(low) <= 0 || middle.Cmp(high) >= 0 {
				break
			}
		}
		var held decimal.Decimal
		if held, err = of(middle); err != nil {
			break
		}
		if held.Cmp(billed) < 0 {
			low, less = middle, held
		} else {
			high, enough = middle, held
		}
	}
	if err != nil {
		return low, "", err
	}
	if whole {
		return high, "", nil
	}
	if !near(enough, billed, false) {
		return low, fmt.Sprintf("no value of it gives the %s of SKU %s that the bill holds", billed, sku), nil
	}
	return significant(high, digits), "", nil
}

// wide says why a value is not the key's when others near it give the same
// quantity, as every size under the least one a provider charges for does.
func (s *solver) wide(name, sku string, value decimal.Decimal, whole bool) (string, error) {
	step := value.DivPow10(2)
	if whole || value.Sign() == 0 {
		step = step.Add(decimal.FromInt(1)).Round(0)
	}
	of, err := s.quantities(name, value)
	if err != nil {
		return "", err
	}
	for _, other := range []decimal.Decimal{value.Sub(step), value.Add(step)} {
		if other.Sign() < 0 {
			continue
		}
		held, err := s.quantities(name, other)
		if err != nil {
			return "", err
		}
		if held[sku].is.Cmp(of[sku].is) == 0 {
			return fmt.Sprintf("the quantity of SKU %s on the bill is the same for %s and for %s", sku, value, other), nil
		}
	}
	return "", nil
}

// quantity is what the estimate has of a SKU.
type quantity struct {
	is   decimal.Decimal
	unit string
}

// quantities answers how much of each SKU the estimate has with the key at a
// value, the solved keys at theirs and the open ones at 1.
func (s *solver) quantities(name string, at decimal.Decimal) (map[string]quantity, error) {
	priced, _, err := s.on.with(s.beside(name, at))
	out := map[string]quantity{}
	for _, part := range priced.After {
		out[part.SkuID] = quantity{out[part.SkuID].is.Add(part.Quantity), part.Unit}
	}
	return out, err
}

func (s *solver) beside(name string, at decimal.Decimal) map[string]mapping.Value {
	values := maps.Clone(s.values)
	for _, open := range s.open {
		values[open] = standIn(s.on.m.Usage[open], 1)
	}
	values[name] = mapping.Value{Number: &at}
	return values
}

// moves answers the SKUs whose quantity the key changes. A quantity can start
// late, as the second tier of a price that has a SKU of its own.
func (s *solver) moves(name string) (map[string]quantity, error) {
	out := map[string]quantity{}
	was, err := s.quantities(name, decimal.FromInt(0))
	for at := int64(1); err == nil && at <= 1e9; at *= 1000 {
		var is map[string]quantity
		if is, err = s.quantities(name, decimal.FromInt(at)); err != nil {
			break
		}
		for sku, held := range is {
			if held.is.Cmp(was[sku].is) != 0 {
				out[sku] = held
			}
		}
	}
	return out, err
}

// whole says the mapping counts the key in whole units, before the change or
// after it: it prices one of them and not one and a half.
func (s *solver) whole(name string) (bool, error) {
	for _, side := range []*keyReader{s.on, s.after} {
		if side == nil {
			continue
		}
		var parts [2]int
		for n, at := range []string{"1", "1.5"} {
			priced, _, err := side.with(s.beside(name, decimal.MustParse(at)))
			if err != nil {
				return false, err
			}
			parts[n] = len(priced.After)
		}
		if parts[1] < parts[0] {
			return true, nil
		}
	}
	return false, nil
}

// up is the whole number from the value up, past what a division left over.
func up(value decimal.Decimal) decimal.Decimal {
	near := value.Round(0)
	if value.Sub(near).Mul(decimal.FromInt(1000000)).Cmp(value) <= 0 {
		return near
	}
	return near.Add(decimal.FromInt(1))
}

// magnitude counts the digits before the point, and below zero the zeros that
// follow it.
func magnitude(value decimal.Decimal) int {
	whole, rest, _ := strings.Cut(value.String(), ".")
	if whole != "0" {
		return len(whole)
	}
	return len(strings.TrimLeft(rest, "0")) - len(rest)
}

// significant rounds a value to its first digits.
func significant(value decimal.Decimal, digits int) decimal.Decimal {
	return value.Round(max(0, digits-magnitude(value)))
}
