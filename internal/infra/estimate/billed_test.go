package estimate

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// standing makes each resource the plan creates one that was there before.
func standing(p *plan.Plan) *plan.Plan {
	for n := range p.Resources {
		if r := &p.Resources[n]; r.Creates() && !r.Deletes() {
			r.Before, r.Actions = r.After, []string{"no-op"}
		}
	}
	return p
}

// TestABillGivesBackTheKeysItWasMadeFrom prices resources with a number for
// every key, takes the quantities for a bill, and reads the keys from it.
func TestABillGivesBackTheKeysItWasMadeFrom(t *testing.T) {
	f := newFixture(t)
	numbers := []string{"812.4", "37.25", "1234.5", "7.5", "98765.4"}
	for golden, least := range map[string]int{"lambda-typical": 5, "run-typical": 6, "keys-typical": 5, "az-dns-minimal": 1} {
		p, _ := readGolden(t, filepath.Join("testdata", "plans", golden))
		solved := 0
		err := eachBilled(Options{Plan: standing(p), Mappings: f.mappings, Bundle: f.bundle, At: estimatetest.At}, estimatetest.At, func(s *solver) error {
			stated := map[string]mapping.Value{}
			for n, name := range s.open {
				whole, err := s.whole(name)
				if err != nil {
					return err
				}
				value := decimal.MustParse(numbers[n%len(numbers)])
				if whole {
					value = value.Round(0)
				}
				stated[name] = mapping.Value{Number: &value}
			}
			priced, _, err := s.on.with(stated)
			if err != nil {
				return err
			}
			bill := Billed{}
			for _, part := range priced.After {
				bill[part.SkuID] = BilledQuantity{Quantity: bill[part.SkuID].Quantity.Add(part.Quantity), Unit: part.Unit}
			}
			keys, err := s.solve(bill)
			if err != nil {
				return err
			}
			for name, value := range stated {
				got, ok := keys.Values[name]
				switch {
				case ok && got.Cmp(*value.Number) != 0:
					t.Errorf("%s: %s of %s is %s, and the bill was made with %s", golden, name, keys.Address, got, value.Number)
				case ok:
					solved++
				case keys.Open[name] == "":
					t.Errorf("%s: %s of %s has no value and no reason", golden, name, keys.Address)
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("%s: %v", golden, err)
		}
		if solved < least {
			t.Errorf("%s: %d keys were read from the bill, and %d can be", golden, solved, least)
		}
	}
}

const natID = "nat-0abc"

// natPlan is a NAT gateway with the actions given.
func natPlan(t *testing.T, actions, before, after string) *plan.Plan {
	t.Helper()
	p, err := plan.Parse(fmt.Appendf(nil, `{"format_version":"1.2","terraform_version":"1.9.0",
		"configuration":{"provider_config":{"aws":{"name":"aws","full_name":"registry.terraform.io/hashicorp/aws","expressions":{"region":{"constant_value":"eu-central-1"}}}},
		"root_module":{"resources":[{"address":"aws_nat_gateway.main","mode":"managed","type":"aws_nat_gateway","name":"main","provider_config_key":"aws"}]}},
		"resource_changes":[{"address":"aws_nat_gateway.main","mode":"managed","type":"aws_nat_gateway","name":"main",
		"provider_name":"registry.terraform.io/hashicorp/aws","change":{"actions":%s,"before":%s,"after":%s,"after_unknown":{}}}]}`, actions, before, after))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestABillIsReadForAResourceThatIsThere(t *testing.T) {
	const nat = `{"id":"` + natID + `","connectivity_type":"public","availability_mode":"zonal","region":"eu-central-1"}`
	f := newFixture(t)
	file, err := usage.Parse([]byte("version: 1\nresources:\n  aws_nat_gateway.main:\n    data_processed_gb: 5\n"))
	if err != nil {
		t.Fatal(err)
	}
	options := func(p *plan.Plan) Options {
		return Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: estimatetest.At}
	}
	there := options(natPlan(t, `["no-op"]`, nat, nat))
	asked, err := AskBill(there)
	if err != nil {
		t.Fatal(err)
	}
	const address = "aws_nat_gateway.main"
	if len(asked.New) != 0 || len(asked.Resources) != 1 || asked.Resources[0].Address != address || asked.Resources[0].Provider != "aws" || !slices.Equal(asked.Resources[0].IDs, []string{natID}) {
		t.Fatalf("the bill is asked %+v", asked)
	}
	// The SKU of the data is the one that a gigabyte more moves.
	var data, unit string
	if err := eachBilled(there, estimatetest.At, func(s *solver) error {
		moved, err := s.moves("data_processed_gb")
		for sku, held := range moved {
			data, unit = sku, held.unit
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(asked.Resources[0].SKUs, data) {
		t.Errorf("the SKUs asked for are %v, without %s", asked.Resources[0].SKUs, data)
	}
	of := func(quantity, unit string) Billed {
		return Billed{data: {Quantity: decimal.MustParse(quantity), Unit: unit}}
	}
	for name, tc := range map[string]struct {
		plan  *plan.Plan
		bill  Billed
		value string
		open  string
	}{
		"unchanged": {there.Plan, of("812.4371924", unit), "812.437", ""},
		"replaced":  {natPlan(t, `["delete","create"]`, nat, nat), of("812.4", unit), "812.4", ""},
		"deleted":   {natPlan(t, `["delete"]`, nat, "null"), of("812.4", unit), "812.4", ""},
		"no data":   {there.Plan, of("0", unit), "0", ""},
		"no row":    {there.Plan, Billed{}, "", "the bill holds no quantity of its SKU"},
		"a unit":    {there.Plan, of("812.4", "Bytes"), "", "the bill counts SKU " + data + " in Bytes, and the price is per " + unit},
	} {
		keys, err := KeysFromBill(options(tc.plan), estimatetest.At, map[string]Billed{address: tc.bill})
		if err != nil || len(keys) != 1 {
			t.Errorf("%s: %d resources, %v", name, len(keys), err)
			continue
		}
		value, ok := keys[0].Values["data_processed_gb"]
		if ok != (tc.value != "") || ok && value.String() != tc.value || !strings.HasPrefix(keys[0].Open["data_processed_gb"], tc.open) {
			t.Errorf("%s: %v, open %v", name, keys[0].Values, keys[0].Open)
		}
	}

	// A new gateway is asked of others: those the bill holds at the same
	// hours as it, for data alone is a SKU of many kinds.
	created := options(natPlan(t, `["create"]`, "null", nat))
	asked, err = AskBill(created)
	if err != nil || len(asked.Resources) != 0 || !asked.Creates(address) {
		t.Fatalf("a bill is asked of a new gateway %+v, %v", asked, err)
	}
	n := slices.IndexFunc(asked.New, func(n NewQuantity) bool { return n.SKU == data })
	if n < 0 || len(asked.New[n].With) == 0 || slices.Contains(asked.New[n].With, data) {
		t.Fatalf("a bill is asked of a new gateway %+v", asked.New)
	}
	keys, err := KeysFromBill(created, estimatetest.At, map[string]Billed{address: {data: {Quantity: decimal.FromInt(640), Unit: unit, Similar: 4}}})
	if err != nil || len(keys) != 1 || keys[0].Similar["data_processed_gb"] != 4 || keys[0].Values["data_processed_gb"].String() != "640" {
		t.Errorf("a new gateway has %+v, %v", keys, err)
	}
}

// TestWhatANewResourceIsAskedOf asks only what tells the resource's kind: data
// sent out is the same SKU for all kinds, and a resource with no fixed part
// has nothing else to be known by.
func TestWhatANewResourceIsAskedOf(t *testing.T) {
	f := newFixture(t)
	withKind, alone := 0, 0
	for _, golden := range []string{"typical", "lambda-typical"} {
		p, _ := readGolden(t, filepath.Join("testdata", "plans", golden))
		options := Options{Plan: p, Mappings: f.mappings, Bundle: f.bundle, At: estimatetest.At}
		asked, err := AskBill(options)
		if err != nil {
			t.Fatal(err)
		}
		egress := map[string]bool{}
		if err := eachBilled(options, estimatetest.At, func(s *solver) error {
			for _, name := range s.open {
				if traffic.MatchString(name) {
					moved, err := s.moves(name)
					if err != nil {
						return err
					}
					for sku := range moved {
						egress[sku] = true
					}
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		for _, n := range asked.New {
			switch {
			case len(n.With) > 0:
				withKind++
			case egress[n.SKU]:
				t.Errorf("%s: %s is asked of every kind at %s", golden, n.Address, n.SKU)
			default:
				alone++
			}
		}
	}
	if withKind == 0 || alone == 0 {
		t.Errorf("%d quantities are asked of a kind and %d of a SKU alone", withKind, alone)
	}
}

// TestTheIDsOfABillAreThoseThePlanStates leaves out an id no plan knows yet
// and one that would fit any row.
func TestTheIDsOfABillAreThoseThePlanStates(t *testing.T) {
	f := newFixture(t)
	for state, want := range map[string][]string{
		`{"id":"api","arn":"arn:aws:lambda:eu-central-1:111122223333:function:api"}`: {"api", "arn:aws:lambda:eu-central-1:111122223333:function:api"},
		`{"id":"arn:aws:x","arn":"ARN:aws:x"}`:                                       {"arn:aws:x"},
		`{"id":"*","arn":""}`:                                                        nil,
		`{"id":5}`:                                                                   nil,
		`{}`:                                                                         nil,
	} {
		p := natPlan(t, `["update"]`, state, state)
		m, _ := f.mappings.Lookup(p.Resources[0].Provider, p.Resources[0].Type)
		k := &keyReader{o: Options{Plan: p, Usage: &usage.File{}, At: estimatetest.At}, r: &Result{}, m: m, resource: p.Resources[0]}
		if got, err := k.billIDs(); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", state, got, want)
		}
	}
}

// TestAQuantityThatFitsSeveralValuesGivesNone reads a key AWS charges for at
// most a few of: the bill says there were as many, and not how many.
func TestAQuantityThatFitsSeveralValuesGivesNone(t *testing.T) {
	f := newFixture(t)
	p, _ := readGolden(t, filepath.Join("testdata", "plans", "keys-typical"))
	found := false
	err := eachBilled(Options{Plan: standing(p), Mappings: f.mappings, Bundle: f.bundle, At: estimatetest.At}, estimatetest.At, func(s *solver) error {
		if !slices.Contains(s.open, "key_rotations") || found {
			return nil
		}
		many, err := s.quantities("key_rotations", decimal.FromInt(500))
		if err != nil {
			return err
		}
		bill := Billed{}
		for sku, held := range many {
			bill[sku] = BilledQuantity{Quantity: held.is, Unit: held.unit}
		}
		keys, err := s.solve(bill)
		if why := keys.Open["key_rotations"]; why != "" {
			found = true
			if !strings.Contains(why, "is the same for") {
				t.Errorf("the reason is %q", why)
			}
		}
		return err
	})
	if err != nil || !found {
		t.Errorf("found %v, %v", found, err)
	}
}

func TestTheRoundingOfAValueFromABill(t *testing.T) {
	for in, want := range map[string]string{"812.4371924": "812.437", "0.000123456789": "0.000123457", "40000000.4": "40000000", "0": "0", "1234567.8": "1234568"} {
		if got := significant(decimal.MustParse(in), digits).String(); got != want {
			t.Errorf("%s is %s, want %s", in, got, want)
		}
	}
	for in, want := range map[string]string{"3": "3", "2.2": "3", "2.8": "3", "0.3": "1", "40000000.0000001": "40000000", "0": "0"} {
		if got := up(decimal.MustParse(in)).String(); got != want {
			t.Errorf("%s in whole units is %s, want %s", in, got, want)
		}
	}
}

// TestTwoValuesOfAKeyAgree holds two values one in a hundred apart to be the
// same, from below and from above, and for a key counted whole two that are one
// apart.
func TestTwoValuesOfAKeyAgree(t *testing.T) {
	for _, c := range []struct {
		a, b  string
		whole bool
		want  bool
	}{
		{"100", "100", false, true}, {"101", "100", false, true}, {"99", "100", false, true}, {"101.01", "100", false, false}, {"98.99", "100", false, false},
		{"5", "6", false, false}, {"5", "6", true, true}, {"6", "5", true, true}, {"4", "6", true, false}, {"6", "4", true, false}, {"990", "1000", true, true},
	} {
		if got := near(decimal.MustParse(c.a), decimal.MustParse(c.b), c.whole); got != c.want {
			t.Errorf("%s and %s agree: %t, want %t (whole units: %t)", c.a, c.b, got, c.want, c.whole)
		}
	}
}
