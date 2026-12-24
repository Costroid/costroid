package estimate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// TestAnEndpointCountsTheSubnetsOnlyItsFilesTell makes an endpoint in the subnet
// of the plan and in others written by their ids. The plan of a new endpoint
// tells the first alone, so the .tf files beside it say how many there are.
func TestAnEndpointCountsTheSubnetsOnlyItsFilesTell(t *testing.T) {
	type object = map[string]any
	create := func(address, kind, name string, after, unknown object) object {
		return object{"address": address, "mode": "managed", "type": kind, "name": name, "provider_name": "registry.terraform.io/hashicorp/aws",
			"change": object{"actions": []any{"create"}, "before": nil, "after": after, "after_unknown": unknown, "before_sensitive": false, "after_sensitive": object{}}}
	}
	stands := func(name, id, zone string) object {
		at := object{"id": id, "availability_zone": zone, "region": "eu-central-1"}
		return object{"address": "aws_subnet." + name, "mode": "managed", "type": "aws_subnet", "name": name, "provider_name": "registry.terraform.io/hashicorp/aws",
			"change": object{"actions": []any{"no-op"}, "before": at, "after": at, "after_unknown": object{}, "before_sensitive": object{}, "after_sensitive": object{}}}
	}
	endpoint := object{"region": "eu-central-1", "vpc_endpoint_type": "Interface", "service_name": "com.amazonaws.eu-central-1.logs"}
	subnets := []any{
		create("aws_subnet.a", "aws_subnet", "a", object{"availability_zone": "eu-central-1a", "region": "eu-central-1"}, object{"id": true}),
		stands("b", "subnet-b", "eu-central-1b"), stands("c", "subnet-c", "eu-central-1c"),
	}
	const subnet = `resource "aws_subnet" "a" { availability_zone = "eu-central-1a" }` + "\n"
	refs := object{"subnet_ids": object{"references": []any{"aws_subnet.a.id", "aws_subnet.a"}}}
	inRoot := object{"resources": []any{object{"address": "aws_vpc_endpoint.logs", "mode": "managed", "type": "aws_vpc_endpoint", "name": "logs", "expressions": refs}}}
	inModule := object{"module_calls": object{"net": object{"expressions": refs, "module": object{"resources": []any{
		object{"address": "aws_vpc_endpoint.logs", "mode": "managed", "type": "aws_vpc_endpoint", "name": "logs",
			"expressions": object{"subnet_ids": object{"references": []any{"var.subnet_ids"}}}}},
		"variables": object{"subnet_ids": object{}}}}}}
	// given is a module that takes one subnet of the plan and more by their ids,
	// in a list, in a text and by default. The plan tells these by itself.
	given := func(refs ...any) object {
		return object{"module_calls": object{"net": object{"expressions": object{
			"own":  object{"references": []any{"aws_subnet.a.id", "aws_subnet.a"}},
			"ids":  object{"constant_value": []any{"subnet-b", "subnet-c"}},
			"last": object{"constant_value": "subnet-b"}, "gone": object{"constant_value": "subnet-9"}, "zone": object{"constant_value": "a"}},
			"module": object{"resources": []any{
				object{"address": "aws_vpc_endpoint.logs", "mode": "managed", "type": "aws_vpc_endpoint", "name": "logs",
					"expressions": object{"subnet_ids": object{"references": append([]any{"var.own"}, refs...)}}}},
				"variables": object{"own": object{}, "ids": object{}, "last": object{}, "gone": object{}, "zone": object{}, "usual": object{"default": []any{"subnet-c"}}}}}}}
	}
	const module = `variable "subnet_ids" {}` + "\n" + `resource "aws_vpc_endpoint" "logs" { subnet_ids = var.subnet_ids }`

	f := newFixture(t)
	for _, c := range []struct {
		name, address string
		module        object
		files         map[string]string
		// want is the price of 744 hours at USD 0.013 in each zone, and empty
		// for a part that is named and not priced.
		want string
	}{
		{"one by reference and two by their ids", "aws_vpc_endpoint.logs", inRoot, map[string]string{
			"main.tf": subnet + `resource "aws_vpc_endpoint" "logs" { subnet_ids = [aws_subnet.a.id, "subnet-b", "subnet-c"] }`}, "29.016"},
		{"two lists joined", "aws_vpc_endpoint.logs", inRoot, map[string]string{
			"main.tf": subnet + `resource "aws_vpc_endpoint" "logs" { subnet_ids = toset(concat([aws_subnet.a.id], ["subnet-b"])) }`}, "19.344"},
		{"through the input of a module", "module.net.aws_vpc_endpoint.logs", inModule, map[string]string{
			"main.tf": subnet + `module "net" {` + "\n" + `source = "./net"` + "\n" + `subnet_ids = [aws_subnet.a.id, "subnet-b"]` + "\n}", "net/main.tf": module}, "19.344"},
		{"one that the plan does not hold", "aws_vpc_endpoint.logs", inRoot, map[string]string{
			"main.tf": subnet + `resource "aws_vpc_endpoint" "logs" { subnet_ids = [aws_subnet.a.id, "subnet-9"] }`}, ""},
		{"references alone", "aws_vpc_endpoint.logs", inRoot, map[string]string{
			"main.tf": subnet + `resource "aws_vpc_endpoint" "logs" { subnet_ids = [aws_subnet.a.id] }`}, "9.672"},
		{"files of another version", "aws_vpc_endpoint.logs", inRoot, map[string]string{
			"main.tf": subnet + `resource "aws_vpc_endpoint" "logs" { subnet_ids = [aws_subnet.z.id, "subnet-9"] }`}, "9.672"},
		{"ids that a module is given", "module.net.aws_vpc_endpoint.logs", given("var.ids"), nil, "29.016"},
		{"one id that a module is given", "module.net.aws_vpc_endpoint.logs", given("var.last"), nil, "19.344"},
		{"ids that a module takes by default", "module.net.aws_vpc_endpoint.logs", given("var.usual"), nil, "19.344"},
		{"the first of a list that a module is given", "module.net.aws_vpc_endpoint.logs", given("var.ids[0]", "var.ids"), nil, "19.344"},
		{"a given id that the plan does not hold", "module.net.aws_vpc_endpoint.logs", given("var.gone"), nil, ""},
		{"an input that is no id", "module.net.aws_vpc_endpoint.logs", given("var.zone"), nil, "9.672"},
		{"an id given and another written out", "module.net.aws_vpc_endpoint.logs", given("var.last"), map[string]string{
			"main.tf":     subnet + `module "net" {` + "\n" + `source = "./net"` + "\n" + `own = aws_subnet.a.id` + "\n" + `last = "subnet-b"` + "\n}",
			"net/main.tf": `resource "aws_vpc_endpoint" "logs" { subnet_ids = [var.own, var.last, "subnet-c"] }`}, "29.016"},
		{"no files", "aws_vpc_endpoint.logs", inRoot, nil, "9.672"},
	} {
		directory := t.TempDir()
		for name, text := range c.files {
			at := filepath.Join(directory, name)
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		data, err := json.Marshal(object{"format_version": "1.2", "terraform_version": "1.9.0", "configuration": object{"root_module": c.module},
			"resource_changes": append([]any{create(c.address, "aws_vpc_endpoint", "logs", endpoint, object{"subnet_ids": true})}, subnets...)})
		if err != nil {
			t.Fatal(err)
		}
		p, err := plan.ParseBeside(data, directory)
		if err != nil {
			t.Fatal(err)
		}
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Bundle: f.bundle, At: estimatetest.At})
		if err != nil {
			t.Fatal(err)
		}
		after := resourceOf(t, result, c.address).After
		got := ""
		for _, line := range after {
			if line.Component == "endpoint hours" {
				got = line.Cost.String()
			}
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q of %+v", c.name, got, c.want, resourceOf(t, result, c.address))
		}
	}
}
