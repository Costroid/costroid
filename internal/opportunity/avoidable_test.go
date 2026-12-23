package opportunity

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func gateway(address string) AvoidableCharge {
	return AvoidableCharge{
		Address: address, Instances: 2, Rule: "nat_gateway_data_to_s3", Unit: "GB", UnitPrice: "0.052",
		Add: AddedFor{Type: "aws_vpc_endpoint", Settings: []AddedSetting{{Path: "service_name", To: "com.amazonaws.eu-central-1.s3"}}},
	}
}

var gatewayRule = AvoidableRule{
	Name: "nat_gateway_data_to_s3", Page: "https://example.com/endpoint", Read: "2026-12-20", Pays: "Data through", Lacks: "None.", Ends: "It ends.",
	Check: map[string]string{"source_ip_policy": "a.", "open_connections": "b."}, Running: "open_connections",
}

func TestANoteOfAvoidableChargesReadsBackAsWritten(t *testing.T) {
	note := noted()
	note.Withheld, note.Changed = true, nil
	note.Avoidable = &AvoidableNote{Charges: []AvoidableCharge{gateway("aws_nat_gateway.zone")}, Omitted: 1}
	note.Avoidable.Charges[0].Runs = true
	text, err := note.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if read, err := ParseNote([]byte(text)); err != nil || !reflect.DeepEqual(read, note) {
		t.Errorf("read %+v, %v, want %+v", read, err, note)
	}
}

// TestAnAvoidableChargeOffItsFormIsRefused changes one field of a good charge
// at a time.
func TestAnAvoidableChargeOffItsFormIsRefused(t *testing.T) {
	for name, edit := range map[string]func(*AvoidableNote){
		"no address":            func(n *AvoidableNote) { n.Charges[0].Address = "" },
		"no instance":           func(n *AvoidableNote) { n.Charges[0].Instances = 0 },
		"a rule with markup":    func(n *AvoidableNote) { n.Charges[0].Rule = "a`b" },
		"no unit":               func(n *AvoidableNote) { n.Charges[0].Unit = "" },
		"a unit with markup":    func(n *AvoidableNote) { n.Charges[0].Unit = "GB](http://127.0.0.1)" },
		"no price":              func(n *AvoidableNote) { n.Charges[0].UnitPrice = "" },
		"a price of zero":       func(n *AvoidableNote) { n.Charges[0].UnitPrice = "0" },
		"a price below zero":    func(n *AvoidableNote) { n.Charges[0].UnitPrice = "-0.052" },
		"no type to add":        func(n *AvoidableNote) { n.Charges[0].Add.Type = "" },
		"a type with markup":    func(n *AvoidableNote) { n.Charges[0].Add.Type = "aws`" },
		"no setting":            func(n *AvoidableNote) { n.Charges[0].Add.Settings = nil },
		"many settings":         func(n *AvoidableNote) { n.Charges[0].Add.Settings = slices.Repeat(n.Charges[0].Add.Settings, 5) },
		"a path with markup":    func(n *AvoidableNote) { n.Charges[0].Add.Settings[0].Path = "service_name`" },
		"a long path":           func(n *AvoidableNote) { n.Charges[0].Add.Settings[0].Path = strings.Repeat("a", 65) },
		"a value with markup":   func(n *AvoidableNote) { n.Charges[0].Add.Settings[0].To = "s3 [x](http://127.0.0.1)" },
		"an empty value":        func(n *AvoidableNote) { n.Charges[0].Add.Settings[0].To = "" },
		"omitted below zero":    func(n *AvoidableNote) { n.Omitted = -1 },
		"more than a note has":  func(n *AvoidableNote) { n.Charges = slices.Repeat(n.Charges, MaxAvoidable+1) },
		"a count past a number": func(n *AvoidableNote) { n.Charges[0].Instances = 1_000_001 },
	} {
		note := noted()
		note.Avoidable = &AvoidableNote{Charges: []AvoidableCharge{gateway("aws_nat_gateway.zone")}}
		edit(note.Avoidable)
		if _, err := note.Encode(); err == nil {
			t.Errorf("%s: written", name)
		}
		text, err := json.Marshal(note)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseNote(text); err == nil {
			t.Errorf("%s: read", name)
		}
	}
}

// TestAvoidableChargesAreOrderedAndBounded: by address, then by project, at
// most 20, with the rest counted. One the file turns off and one whose rule
// this release does not carry are not counted at all.
func TestAvoidableChargesAreOrderedAndBounded(t *testing.T) {
	keep := func(string) bool { return false }
	rules := []AvoidableRule{gatewayRule}
	if found := (Notes{noted()}).AvoidableCharges(rules, keep); found != nil {
		t.Errorf("a note with no part on them: %+v", found)
	}
	shop, network := noted(), noted()
	shop.Project, network.Project = "shop", "network"
	shop.Avoidable, network.Avoidable = &AvoidableNote{Omitted: 3}, &AvoidableNote{Charges: []AvoidableCharge{gateway("aws_nat_gateway.z02")}}
	for n := 23; n >= 0; n-- {
		shop.Avoidable.Charges = append(shop.Avoidable.Charges, gateway(fmt.Sprintf("aws_nat_gateway.z%02d", n)))
	}
	shop.Avoidable.Charges[23].Rule = "of_another_release"
	shop.Avoidable.Charges[21].Runs = true
	off := func(address string) bool { return strings.HasSuffix(address, "z01") }
	found := Notes{shop, network}.AvoidableCharges(rules, off)
	if len(found.Entries) != 20 || found.EntriesOmitted != 3+3 {
		t.Fatalf("%d entries, %d omitted", len(found.Entries), found.EntriesOmitted)
	}
	first, second := found.Entries[0], found.Entries[1]
	if first.Address != "aws_nat_gateway.z02" || first.Project != "network" || first.Charge != (AvoidableUnit{"USD", "GB", "0.052", bundle}) ||
		first.Page != gatewayRule.Page || first.PageRead != gatewayRule.Read || !slices.Equal(first.Check, []string{"source_ip_policy"}) {
		t.Errorf("the first entry is %+v", first)
	}
	if second.Address != first.Address || second.Project != "shop" || !slices.Equal(second.Check, []string{"open_connections", "source_ip_policy"}) {
		t.Errorf("the second entry, of a gateway that runs, is %+v", second)
	}
	if found := (Notes{shop, network}).AvoidableCharges(rules, func(string) bool { return true }); found != nil {
		t.Errorf("all turned off: %+v", found)
	}
}
