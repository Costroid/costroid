package estimate

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/plan"
)

// TestAPlansZonesPastThe25thPayTheLowerPrice prices 27 DNS zones of each
// cloud. Zone 26 stands before the change, so it keeps the first price of the
// list, as do the first 24 of the others in the order of their addresses, and
// the last two pay the second. AWS counts the zones of an account, so zones
// of two regions count together.
func TestAPlansZonesPastThe25thPayTheLowerPrice(t *testing.T) {
	f := newFixture(t)
	const zones = 27
	for _, c := range []struct {
		provider, resource, component string
		values                        func(n int) string
		first, past                   string
	}{
		{"hashicorp/aws", "aws_route53_zone", "hosted zone", func(n int) string {
			return fmt.Sprintf(`{"name": "z%d.example.com", "region": "%s"}`, n, []string{"eu-central-1", "us-east-1"}[n%2])
		}, "0.6", "0.2"},
		{"hashicorp/azurerm", "azurerm_dns_zone", "zone", func(n int) string { return fmt.Sprintf(`{"name": "z%d.example.com"}`, n) }, "0.58", "0.12"},
		{"hashicorp/azurerm", "azurerm_private_dns_zone", "zone", func(n int) string { return fmt.Sprintf(`{"name": "z%d.example.com"}`, n) }, "0.57", "0.13"},
		{"hashicorp/google", "google_dns_managed_zone", "zone", func(n int) string { return fmt.Sprintf(`{"name": "z%d", "project": "shop"}`, n) }, "0.271", "0.137"},
		{"hashicorp/aws", "aws_service_discovery_public_dns_namespace", "hosted zone", func(n int) string { return fmt.Sprintf(`{"name": "z%d.example.com", "region": "eu-central-1"}`, n) }, "0.6", "0.2"},
		{"hashicorp/aws", "aws_service_discovery_private_dns_namespace", "hosted zone", func(n int) string { return fmt.Sprintf(`{"name": "z%d.example.com", "region": "eu-central-1"}`, n) }, "0.6", "0.2"},
	} {
		var changes []string
		for n := range zones {
			values, change := c.values(n), ""
			if n < zones-1 {
				change = fmt.Sprintf(`{"actions": ["create"], "before": null, "after": %s, "after_unknown": {}, "before_sensitive": false, "after_sensitive": {}}`, values)
			} else {
				change = fmt.Sprintf(`{"actions": ["no-op"], "before": %s, "after": %s, "after_unknown": {}, "before_sensitive": {}, "after_sensitive": {}}`, values, values)
			}
			changes = append(changes, fmt.Sprintf(`{"address": "%s.z%02d", "mode": "managed", "type": "%s", "name": "z%02d", "provider_name": "registry.terraform.io/%s", "change": %s}`, c.resource, n, c.resource, n, c.provider, change))
		}
		p, err := plan.Parse([]byte(`{"format_version": "1.2", "terraform_version": "1.9.0", "resource_changes": [` + strings.Join(changes, ",") + `]}`))
		if err != nil {
			t.Fatal(err)
		}
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Bundle: f.bundle, At: estimatetest.At})
		if err != nil {
			t.Fatal(err)
		}
		for n := range zones {
			address, name, price := fmt.Sprintf("%s.z%02d", c.resource, n), c.component, c.first
			if n == 24 || n == 25 {
				name, price = c.component+" past 25", c.past
			}
			after := resourceOf(t, result, address).After
			if len(after) != 1 || after[0].Component != name || after[0].Cost.String() != price {
				t.Errorf("%s: %+v, want %s at %s", address, after, name, price)
			}
		}
		standing := resourceOf(t, result, fmt.Sprintf("%s.z%02d", c.resource, zones-1))
		if len(standing.Before) != 1 || len(standing.After) != 1 || standing.Before[0].Cost.Cmp(standing.After[0].Cost) != 0 {
			t.Errorf("%s: a zone the plan leaves as it is changes its price: %+v", c.resource, standing)
		}
	}
}
