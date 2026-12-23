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
				bill[part.SkuID] = BilledQuantity{bill[part.SkuID].Quantity.Add(part.Quantity), part.Unit}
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
	skus, err := BilledSKUs(there, estimatetest.At)
	if err != nil {
		t.Fatal(err)
	}
	const address = "aws_nat_gateway.main"
	if len(skus[address]) == 0 {
		t.Fatal("the gateway asks a bill for no SKU")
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
	if !slices.Contains(skus[address], data) {
		t.Errorf("the SKUs asked for are %v, without %s", skus[address], data)
	}
	of := func(quantity, unit string) Billed {
		return Billed{data: {decimal.MustParse(quantity), unit}}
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
	created := options(natPlan(t, `["create"]`, "null", nat))
	keys, err := KeysFromBill(created, estimatetest.At, map[string]Billed{address: of("1", unit)})
	if err != nil || len(keys) != 0 {
		t.Errorf("a resource no bill can know has %v, %v", keys, err)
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
			bill[sku] = BilledQuantity{held.is, held.unit}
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
