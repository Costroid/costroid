package plan

import (
	"slices"
	"testing"
)

// sharedPlan holds a web ACL of two load balancers and one of a single one,
// an ACL of nothing, protections of two of the balancers, and an instance in
// a subnet of a dedicated VPC.
const sharedPlan = `{"format_version": "1.2",
"resource_changes": [
 {"address": "aws_lb.a", "mode": "managed", "type": "aws_lb", "change": {"actions": ["create"], "after": {}, "after_unknown": {"arn": true}}},
 {"address": "aws_lb.b", "mode": "managed", "type": "aws_lb", "change": {"actions": ["create"], "after": {}, "after_unknown": {"arn": true}}},
 {"address": "aws_acl.both", "mode": "managed", "type": "aws_acl", "change": {"actions": ["create"], "after": {}, "after_unknown": {"arn": true}}},
 {"address": "aws_acl.one", "mode": "managed", "type": "aws_acl", "change": {"actions": ["create"], "after": {}, "after_unknown": {"arn": true}}},
 {"address": "aws_acl.none", "mode": "managed", "type": "aws_acl", "change": {"actions": ["create"], "after": {}, "after_unknown": {"arn": true}}},
 {"address": "aws_acl.text", "mode": "managed", "type": "aws_acl", "change": {"actions": ["create"], "after": {}, "after_unknown": {"arn": true}}},
 {"address": "aws_acl_rule.one", "mode": "managed", "type": "aws_acl_rule", "change": {"actions": ["create"], "after": {}, "after_unknown": {"acl": true}}},
 {"address": "aws_acl_association.a", "mode": "managed", "type": "aws_acl_association", "change": {"actions": ["create"], "after": {}, "after_unknown": {"acl": true, "resource": true}}},
 {"address": "aws_acl_association.b", "mode": "managed", "type": "aws_acl_association", "change": {"actions": ["create"], "after": {}, "after_unknown": {"acl": true, "resource": true}}},
 {"address": "aws_acl_association.one", "mode": "managed", "type": "aws_acl_association", "change": {"actions": ["create"], "after": {}, "after_unknown": {"acl": true, "resource": true}}},
 {"address": "aws_acl_association.text", "mode": "managed", "type": "aws_acl_association", "change": {"actions": ["create"], "after": {"resource": "made-elsewhere"}, "after_unknown": {"acl": true}}},
 {"address": "aws_protection.a", "mode": "managed", "type": "aws_protection", "change": {"actions": ["create"], "after": {}, "after_unknown": {"of": true}}},
 {"address": "aws_vpc.own", "mode": "managed", "type": "aws_vpc", "change": {"actions": ["create"], "after": {"tenancy": "dedicated"}, "after_unknown": {"id": true}}},
 {"address": "aws_subnet.own", "mode": "managed", "type": "aws_subnet", "change": {"actions": ["create"], "after": {}, "after_unknown": {"id": true, "vpc": true}}},
 {"address": "aws_subnet.elsewhere", "mode": "managed", "type": "aws_subnet", "change": {"actions": ["create"], "after": {"vpc": "vpc-1"}, "after_unknown": {"id": true}}},
 {"address": "aws_site.guarded", "mode": "managed", "type": "aws_site", "change": {"actions": ["create"], "after": {}, "after_unknown": {"arn": true, "acl": true}}},
 {"address": "aws_site.bare", "mode": "managed", "type": "aws_site", "change": {"actions": ["create"], "after": {}, "after_unknown": {"arn": true, "acl": true}}},
 {"address": "aws_protection.site", "mode": "managed", "type": "aws_protection", "change": {"actions": ["create"], "after": {}, "after_unknown": {"of": true}}},
 {"address": "aws_box.own", "mode": "managed", "type": "aws_box", "change": {"actions": ["create"], "after": {}, "after_unknown": {"subnet": true}}},
 {"address": "aws_box.elsewhere", "mode": "managed", "type": "aws_box", "change": {"actions": ["create"], "after": {}, "after_unknown": {"subnet": true}}},
 {"address": "aws_box.loose", "mode": "managed", "type": "aws_box", "change": {"actions": ["create"], "after": {"subnet": "subnet-1"}, "after_unknown": {}}}
],
"configuration": {"root_module": {"resources": [
 {"address": "aws_lb.a", "mode": "managed", "type": "aws_lb", "name": "a"},
 {"address": "aws_lb.b", "mode": "managed", "type": "aws_lb", "name": "b"},
 {"address": "aws_acl.both", "mode": "managed", "type": "aws_acl", "name": "both"},
 {"address": "aws_acl.one", "mode": "managed", "type": "aws_acl", "name": "one"},
 {"address": "aws_acl.none", "mode": "managed", "type": "aws_acl", "name": "none"},
 {"address": "aws_acl.text", "mode": "managed", "type": "aws_acl", "name": "text"},
 {"address": "aws_acl_rule.one", "mode": "managed", "type": "aws_acl_rule", "name": "one", "expressions": {"acl": {"references": ["aws_acl.one.arn", "aws_acl.one"]}}},
 {"address": "aws_acl_association.a", "mode": "managed", "type": "aws_acl_association", "name": "a",
  "expressions": {"acl": {"references": ["aws_acl.both.arn", "aws_acl.both"]}, "resource": {"references": ["aws_lb.a.arn", "aws_lb.a"]}}},
 {"address": "aws_acl_association.b", "mode": "managed", "type": "aws_acl_association", "name": "b",
  "expressions": {"acl": {"references": ["aws_acl.both.arn", "aws_acl.both"]}, "resource": {"references": ["aws_lb.b.arn", "aws_lb.b"]}}},
 {"address": "aws_acl_association.one", "mode": "managed", "type": "aws_acl_association", "name": "one",
  "expressions": {"acl": {"references": ["aws_acl.one.arn", "aws_acl.one"]}, "resource": {"references": ["aws_lb.a.arn", "aws_lb.a"]}}},
 {"address": "aws_acl_association.text", "mode": "managed", "type": "aws_acl_association", "name": "text",
  "expressions": {"acl": {"references": ["aws_acl.text.arn", "aws_acl.text"]}, "resource": {"constant_value": "made-elsewhere"}}},
 {"address": "aws_protection.a", "mode": "managed", "type": "aws_protection", "name": "a", "expressions": {"of": {"references": ["aws_lb.a.arn", "aws_lb.a"]}}},
 {"address": "aws_vpc.own", "mode": "managed", "type": "aws_vpc", "name": "own"},
 {"address": "aws_subnet.own", "mode": "managed", "type": "aws_subnet", "name": "own", "expressions": {"vpc": {"references": ["aws_vpc.own.id", "aws_vpc.own"]}}},
 {"address": "aws_subnet.elsewhere", "mode": "managed", "type": "aws_subnet", "name": "elsewhere", "expressions": {"vpc": {"constant_value": "vpc-1"}}},
 {"address": "aws_site.guarded", "mode": "managed", "type": "aws_site", "name": "guarded", "expressions": {"acl": {"references": ["aws_acl.both.arn", "aws_acl.both"]}}},
 {"address": "aws_site.bare", "mode": "managed", "type": "aws_site", "name": "bare", "expressions": {"acl": {"references": ["aws_acl.one.arn", "aws_acl.one"]}}},
 {"address": "aws_protection.site", "mode": "managed", "type": "aws_protection", "name": "site", "expressions": {"of": {"references": ["aws_site.guarded.arn", "aws_site.guarded"]}}},
 {"address": "aws_box.own", "mode": "managed", "type": "aws_box", "name": "own", "expressions": {"subnet": {"references": ["aws_subnet.own.id", "aws_subnet.own"]}}},
 {"address": "aws_box.elsewhere", "mode": "managed", "type": "aws_box", "name": "elsewhere", "expressions": {"subnet": {"references": ["aws_subnet.elsewhere.id", "aws_subnet.elsewhere"]}}},
 {"address": "aws_box.loose", "mode": "managed", "type": "aws_box", "name": "loose", "expressions": {"subnet": {"constant_value": "subnet-1"}}}
]}}}`

func TestSharedSaysWhetherAnotherTypeNamesAllThatAResourceIsFor(t *testing.T) {
	p, err := Parse([]byte(sharedPlan))
	if err != nil {
		t.Fatal(err)
	}
	at := func(address string) Resource {
		return p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })]
	}
	for _, tc := range []struct {
		of, from string
		want     bool
	}{
		{"aws_acl.one", "", true},
		{"aws_acl.both", "", false}, // One of its two balancers has no protection.
		{"aws_acl.none", "", false},
		{"aws_acl.text", "", false}, // The plan does not hold what it is for.
		{"aws_acl_rule.one", "acl > aws_acl", true},
		{"aws_lb.a", "acl > aws_acl", false},
	} {
		if got := p.Shared(at(tc.of), tc.from, "aws_acl_association", "acl", "resource", "aws_protection", "of"); got != tc.want {
			t.Errorf("%s from %q: %v, want %v", tc.of, tc.from, got, tc.want)
		}
	}
	// Two types together: what each of them refers to counts. The site of both is
	// protected and one of its balancers is not, the balancer of one is protected
	// and its site is not, and the ACL of a text alone is not told.
	for _, address := range []string{"aws_acl.both", "aws_acl.one", "aws_acl.none", "aws_acl.text"} {
		for _, order := range [][3]string{
			{"aws_site or aws_acl_association", "acl or acl", " or resource"},
			{"aws_acl_association or aws_site", "acl or acl", "resource or "},
		} {
			if p.Shared(at(address), "", order[0], order[1], order[2], "aws_protection", "of") {
				t.Errorf("%s is shared by %s", address, order[0])
			}
		}
	}
	if !p.Shared(at("aws_acl.both"), "", "aws_site", "acl", "", "aws_protection", "of") {
		t.Error("the one site of the ACL of both is protected")
	}
	// Where nothing of one type refers to it, the other type decides.
	if !p.Shared(at("aws_lb.a"), "", "aws_acl_association or aws_box", "resource or subnet", "acl or ", "aws_site", "acl") {
		t.Error("each ACL of the balancer has a site, and no box refers to it")
	}
	// With no way through, the other type names the referring resource itself.
	if !p.Shared(at("aws_vpc.own"), "", "aws_subnet", "vpc", "", "aws_box", "subnet") {
		t.Error("the one subnet of the VPC has a box in it")
	}
	if p.Shared(at("aws_lb.a"), "", "aws_acl_association", "resource", "", "aws_protection", "of") {
		t.Error("no protection names an association")
	}
}

func TestAReferenceGoesThroughAnotherResource(t *testing.T) {
	p, err := Parse([]byte(sharedPlan))
	if err != nil {
		t.Fatal(err)
	}
	for address, want := range map[string]string{
		"aws_box.own":       "dedicated",
		"aws_box.elsewhere": "not told",
		"aws_box.loose":     "not told",
	} {
		i := slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })
		got := "not told"
		if vpc, ok := p.Referenced(p.Resources[i], "subnet > aws_subnet.vpc", "aws_vpc"); ok {
			value, err := vpc.Get("tenancy")
			if err != nil {
				t.Fatal(err)
			}
			got = value.Raw.(string)
		}
		if got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
		if name := p.NotStated(p.Resources[i], "subnet > aws_subnet.vpc", "aws_vpc"); name != "" {
			t.Errorf("%s: %s is not stated", address, name)
		}
	}
}

// severalPlan holds boxes that each name a list of subnets.
const severalPlan = `{"format_version": "1.2",
"resource_changes": [
 {"address": "aws_vpc.own", "mode": "managed", "type": "aws_vpc", "change": {"actions": ["create"], "after": {"tenancy": "dedicated"}, "after_unknown": {"id": true}}},
 {"address": "aws_vpc.other", "mode": "managed", "type": "aws_vpc", "change": {"actions": ["create"], "after": {"tenancy": "default"}, "after_unknown": {"id": true}}},
 {"address": "aws_subnet.own[0]", "index": 0, "mode": "managed", "type": "aws_subnet", "change": {"actions": ["create"], "after": {}, "after_unknown": {"id": true, "vpc": true}}},
 {"address": "aws_subnet.own[1]", "index": 1, "mode": "managed", "type": "aws_subnet", "change": {"actions": ["create"], "after": {}, "after_unknown": {"id": true, "vpc": true}}},
 {"address": "aws_subnet.third", "mode": "managed", "type": "aws_subnet", "change": {"actions": ["create"], "after": {}, "after_unknown": {"id": true, "vpc": true}}},
 {"address": "aws_subnet.other", "mode": "managed", "type": "aws_subnet", "change": {"actions": ["create"], "after": {}, "after_unknown": {"id": true, "vpc": true}}},
 {"address": "aws_subnet.elsewhere", "mode": "managed", "type": "aws_subnet", "change": {"actions": ["create"], "after": {"vpc": "vpc-1"}, "after_unknown": {"id": true}}},
 {"address": "aws_box.one", "mode": "managed", "type": "aws_box", "change": {"actions": ["create"], "after": {}, "after_unknown": {"subnets": true}}},
 {"address": "aws_box.across", "mode": "managed", "type": "aws_box", "change": {"actions": ["create"], "after": {}, "after_unknown": {"subnets": true}}},
 {"address": "aws_box.partly", "mode": "managed", "type": "aws_box", "change": {"actions": ["create"], "after": {}, "after_unknown": {"subnets": true}}},
 {"address": "aws_box.loose", "mode": "managed", "type": "aws_box", "change": {"actions": ["create"], "after": {"subnets": ["subnet-1"]}, "after_unknown": {}}}
],
"configuration": {"root_module": {"resources": [
 {"address": "aws_vpc.own", "mode": "managed", "type": "aws_vpc", "name": "own"},
 {"address": "aws_vpc.other", "mode": "managed", "type": "aws_vpc", "name": "other"},
 {"address": "aws_subnet.own", "mode": "managed", "type": "aws_subnet", "name": "own", "expressions": {"vpc": {"references": ["aws_vpc.own.id", "aws_vpc.own"]}}, "count_expression": {"constant_value": 2}},
 {"address": "aws_subnet.third", "mode": "managed", "type": "aws_subnet", "name": "third", "expressions": {"vpc": {"references": ["aws_vpc.own.id", "aws_vpc.own"]}}},
 {"address": "aws_subnet.other", "mode": "managed", "type": "aws_subnet", "name": "other", "expressions": {"vpc": {"references": ["aws_vpc.other.id", "aws_vpc.other"]}}},
 {"address": "aws_subnet.elsewhere", "mode": "managed", "type": "aws_subnet", "name": "elsewhere", "expressions": {"vpc": {"constant_value": "vpc-1"}}},
 {"address": "aws_box.one", "mode": "managed", "type": "aws_box", "name": "one", "expressions": {"subnets": {"references": ["aws_subnet.own", "aws_subnet.third.id", "aws_subnet.third"]}}},
 {"address": "aws_box.across", "mode": "managed", "type": "aws_box", "name": "across", "expressions": {"subnets": {"references": ["aws_subnet.own", "aws_subnet.other.id", "aws_subnet.other"]}}},
 {"address": "aws_box.partly", "mode": "managed", "type": "aws_box", "name": "partly", "expressions": {"subnets": {"references": ["aws_subnet.own", "aws_subnet.elsewhere.id", "aws_subnet.elsewhere"]}}},
 {"address": "aws_box.loose", "mode": "managed", "type": "aws_box", "name": "loose", "expressions": {"subnets": {"constant_value": ["subnet-1"]}}}
]}}}`

func TestAReferenceGoesThroughSeveralThatLeadToOne(t *testing.T) {
	p, err := Parse([]byte(severalPlan))
	if err != nil {
		t.Fatal(err)
	}
	for address, want := range map[string]string{
		"aws_box.one":    "aws_vpc.own", // Three subnets, two of them of one block.
		"aws_box.across": "",            // Two VPCs.
		"aws_box.partly": "",            // One VPC that the plan does not hold.
		"aws_box.loose":  "",
	} {
		i := slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Address == address })
		if got := p.ReferencedAddress(p.Resources[i], "subnets > aws_subnet.vpc", "aws_vpc"); got != want {
			t.Errorf("%s leads to %q, want %q", address, got, want)
		}
	}
}
