package estimate

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
	"github.com/Costroid/costroid/internal/prices"
)

// TestThePartsOfAPlanFillTheTiersOfAPriceTogether prices every golden plan as
// a whole and each resource alone. The whole holds the same quantity of every
// price, and it reaches a tier only once the tiers under it are full.
func TestThePartsOfAPlanFillTheTiersOfAPriceTogether(t *testing.T) {
	f := newFixture(t)
	eachGolden(t, func(t *testing.T, dir string) {
		data, file := readPlan(t, dir), usageOf(t, dir)
		o := Options{Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: estimatetest.At}
		together := estimateWith(t, o, data)
		o.eachAlone = true
		alone := estimateWith(t, o, data)
		for _, after := range []bool{false, true} {
			whole, one := usesOf(together, after), usesOf(alone, after)
			for of, used := range whole {
				if used.total.Cmp(one[of].total) != 0 {
					t.Errorf("%s: the plan uses %s of %v, and its resources one by one %s", dir, used.total, of, one[of].total)
				}
			}
			if len(whole) != len(one) {
				t.Errorf("%s: %d prices in the whole and %d in its resources", dir, len(whole), len(one))
			}
		}
	})
}

// uses is what a side of a plan uses of one SKU, or of one meter of Azure's,
// and of each of its prices.
type uses struct {
	total   decimal.Decimal
	byPrice map[string]decimal.Decimal
}

func usesOf(r *Result, after bool) map[string]uses {
	of := map[string]uses{}
	for _, resource := range r.Resources {
		parts := resource.Before
		if after {
			parts = resource.After
		}
		for _, part := range parts {
			id := part.Provider + " " + part.SkuID
			if part.Provider == "Microsoft" {
				id, _, _ = strings.Cut(part.SkuPriceID, "/")
			}
			used := of[id]
			if used.byPrice == nil {
				used.byPrice = map[string]decimal.Decimal{}
			}
			used.total = used.total.Add(part.Quantity)
			used.byPrice[part.SkuPriceID] = used.byPrice[part.SkuPriceID].Add(part.Quantity)
			of[id] = used
		}
	}
	return of
}

// tierResource is a resource of a plan a test writes.
type tierResource struct {
	address, values, usage string
	standing               bool
	// want is the quantity of each part before the change and after it.
	want string
}

func tierPlan(t *testing.T, provider string, resources []tierResource) (*plan.Plan, *usage.File) {
	t.Helper()
	var changes []string
	stated := "version: 1\nresources:\n"
	for _, r := range resources {
		change := fmt.Sprintf(`{"actions": ["create"], "before": null, "after": %s, "after_unknown": {}, "before_sensitive": false, "after_sensitive": {}}`, r.values)
		if r.standing {
			change = fmt.Sprintf(`{"actions": ["no-op"], "before": %s, "after": %s, "after_unknown": {}, "before_sensitive": {}, "after_sensitive": {}}`, r.values, r.values)
		}
		kind, name, _ := strings.Cut(r.address, ".")
		changes = append(changes, fmt.Sprintf(`{"address": %q, "mode": "managed", "type": %q, "name": %q, "provider_name": "registry.terraform.io/%s", "change": %s}`, r.address, kind, name, provider, change))
		if r.usage != "" {
			stated += fmt.Sprintf("  %s: {%s}\n", r.address, r.usage)
		}
	}
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "terraform_version": "1.9.0", "resource_changes": [` + strings.Join(changes, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stated, "{") {
		return p, &usage.File{}
	}
	file, err := usage.Parse([]byte(stated))
	if err != nil {
		t.Fatal(err)
	}
	return p, file
}

const (
	lens = `{"config_id": "a", "region": "eu-central-1", "storage_lens_configuration": [{"enabled": true, "account_level": [{"activity_metrics": [{"enabled": true}]}]}]}`
	bus  = `{"name": "a", "location": "westeurope", "sku": "Standard"}`
)

func bastion(location string) string {
	return fmt.Sprintf(`{"name": "a", "location": %q, "sku": "Basic", "scale_units": 2}`, location)
}

// zonesOf are the first zones of a plan, whose addresses come before the other
// types' of Route 53's zones.
func zonesOf(n int) []tierResource {
	var zones []tierResource
	for i := range n {
		zones = append(zones, tierResource{address: fmt.Sprintf("aws_route53_zone.z%02d", i), values: fmt.Sprintf(`{"name": "z%d.example.com"}`, i), want: "hosted zone 1"})
	}
	return zones
}

// TestWhoseUseCountsTowardsAPricesTiers holds, for each way a provider counts
// the use of a price, which tier each resource of a plan pays.
func TestWhoseUseCountsTowardsAPricesTiers(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		name, provider string
		resources      []tierResource
	}{
		{"a price of AWS's over types, the resource that stands first", "hashicorp/aws", []tierResource{
			{address: "aws_lb.a", values: `{"load_balancer_type": "network", "region": "eu-central-1"}`, usage: "internet_egress_gb: 8000", want: "hours 744, internet egress 5240, internet egress next 40 tb 2760"},
			{address: "aws_nat_gateway.z", values: `{"region": "eu-central-1"}`, usage: "internet_egress_gb: 5000", standing: true, want: "hours 744, internet egress 5000"},
		}},
		{"a free amount of AWS's, taken off once", "hashicorp/aws", []tierResource{
			{address: "aws_macie2_classification_job.a", values: `{"job_type": "ONE_TIME", "region": "eu-central-1"}`, usage: "scanned_gb: 0.6", want: "first gigabyte read 0.6"},
			{address: "aws_macie2_classification_job.b", values: `{"job_type": "ONE_TIME", "region": "eu-central-1"}`, usage: "scanned_gb: 0.6", want: "first gigabyte read 0.4, data read 0.2"},
		}},
		{"a price of AWS's that each resource counts alone", "hashicorp/aws", []tierResource{
			{address: "aws_s3control_storage_lens_configuration.a", values: lens, usage: "objects_monitored: 26000000000", want: "objects watched 25000000000, objects watched next 75 billion 1000000000"},
			{address: "aws_s3control_storage_lens_configuration.b", values: lens, usage: "objects_monitored: 26000000000", want: "objects watched 25000000000, objects watched next 75 billion 1000000000"},
		}},
		{"zones of AWS's of two types", "hashicorp/aws", append(zonesOf(24), []tierResource{
			{address: "aws_service_discovery_private_dns_namespace.a", values: `{"name": "a.example.com", "region": "eu-central-1"}`, want: "hosted zone 1"},
			{address: "aws_service_discovery_public_dns_namespace.a", values: `{"name": "a.example.com", "region": "eu-central-1"}`, usage: "queries: 1", want: "hosted zone past 25 1, queries 1"},
		}...)},
		{"a meter of Azure's in two regions", "hashicorp/azurerm", []tierResource{
			{address: "azurerm_bastion_host.a", values: bastion("northeurope"), usage: "internet_egress_gb: 60000", want: "host 744, data out 10235, data out next 40 tb 40960, data out next 100 tb 8805"},
			{address: "azurerm_bastion_host.b", values: bastion("westeurope"), usage: "internet_egress_gb: 1000", want: "host 744, data out next 100 tb 1000"},
		}},
		{"the operations the base charge of Service Bus includes", "hashicorp/azurerm", []tierResource{
			{address: "azurerm_servicebus_namespace.a", values: bus, usage: "operations: 5000000, brokered_connections: 1500", want: "base 744, included operations 5, included connections 1000, connections 500"},
			{address: "azurerm_servicebus_namespace.b", values: bus, usage: "operations: 10000000, brokered_connections: 10", want: "included operations 8, operations 2, connections 10"},
		}},
		{"a price of Google's over a billing account", "hashicorp/google", []tierResource{
			{address: "google_datastream_stream.a", values: `{"location": "europe-west3", "project": "shop"}`, usage: "cdc_gb: 2000", want: "changes 2000"},
			{address: "google_datastream_stream.b", values: `{"location": "europe-west3", "project": "blog"}`, usage: "cdc_gb: 2000", want: "changes 500, changes next 2500 gib 1500"},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, file := tierPlan(t, c.provider, c.resources)
			result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: estimatetest.At})
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range c.resources {
				got := resourceOf(t, result, r.address)
				var parts []string
				for _, part := range got.After {
					parts = append(parts, part.Component+" "+part.Quantity.String())
				}
				if text := strings.Join(parts, ", "); text != r.want {
					t.Errorf("%s: %s, want %s\n%+v", r.address, text, r.want, got)
				}
				if r.standing && fmt.Sprint(got.Before) != fmt.Sprint(got.After) {
					t.Errorf("%s stands as it is, and its price moves from %v to %v", r.address, got.Before, got.After)
				}
			}
		})
	}
}

// TestAPriceEachProjectCountsAlone holds a price of Google's whose list says
// PROJECT to the use of one project, and not of the billing account.
func TestAPriceEachProjectCountsAlone(t *testing.T) {
	for _, c := range []struct {
		attributes, want string
	}{{`{"aggregationLevel":"PROJECT"}`, "0"}, {`{"aggregationLevel":"ACCOUNT"}`, "7"}, {``, "7"}} {
		p, _ := tierPlan(t, "hashicorp/google", []tierResource{{address: "google_x.a", values: `{"project": "blog"}`}, {address: "google_x.b", values: `{"project": "shop"}`}})
		s := shares{}
		for _, resource := range p.Resources {
			s.add("google", resource, true, mapping.Part{Shares: "x[each]0", Quantity: decimal.MustParse("7")},
				Priced{SkuID: "A", eachProject: eachProject(prices.Row{TermAttributes: c.attributes})})
		}
		if got := s.before()[shareKey{"google_x.b", "x[each]0", true}]; got.String() != c.want {
			t.Errorf("%s: %s before the second project, want %s", c.attributes, got, c.want)
		}
	}
}

// TestTheDocsShowTheNoteOnPriceSteps holds the note of docs/infrastructure.md
// to what a load balancer's data out says.
func TestTheDocsShowTheNoteOnPriceSteps(t *testing.T) {
	f := newFixture(t)
	p, file := tierPlan(t, "hashicorp/aws", []tierResource{{address: "aws_lb.shop", values: `{"load_balancer_type": "network", "region": "eu-central-1"}`, usage: "internet_egress_gb: 1"}})
	result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: f.bundle, At: estimatetest.At})
	if err != nil {
		t.Fatal(err)
	}
	left := resourceOf(t, result, "aws_lb.shop").LeftOut
	i := slices.IndexFunc(left, func(left LeftOut) bool { return left.Component == "price steps" })
	if i < 0 {
		t.Fatalf("no note on the steps: %+v", left)
	}
	page, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "infrastructure.md"))
	if err != nil {
		t.Fatal(err)
	}
	if line := "\ncostroid: aws_lb.shop, note on price steps: " + left[i].Reason + "\n"; !strings.Contains(string(page), line) {
		t.Errorf("docs/infrastructure.md does not show %q", line)
	}
}

// TestAnObjectAndItsDeposedOneKeepTheirOwnPrices holds the two objects a plan
// has at one address, when it still has to delete the one it replaced, each to
// what its own values cost.
func TestAnObjectAndItsDeposedOneKeepTheirOwnPrices(t *testing.T) {
	f := newFixture(t)
	bus := func(sku, change, more string) string {
		return fmt.Sprintf(`{"address": "azurerm_servicebus_namespace.a", "mode": "managed", "type": "azurerm_servicebus_namespace", "name": "a", "provider_name": "registry.terraform.io/hashicorp/azurerm", %s
			"change": {"actions": [%q], "before": {"name": "a", "location": "westeurope", "sku": %q, "capacity": 1, "premium_messaging_partitions": 1}, "after": %s, "after_unknown": {}, "before_sensitive": {}, "after_sensitive": {}}}`,
			more, change, sku, map[string]string{"no-op": `{"name": "a", "location": "westeurope", "sku": "` + sku + `"}`, "delete": "null"}[change])
	}
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "terraform_version": "1.9.0", "resource_changes": [` +
		bus("Standard", "no-op", "") + "," + bus("Premium", "delete", `"deposed": "0a1b2c3d",`) + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, r := range result.Resources {
		for _, part := range r.Before {
			parts = append(parts, part.Component)
		}
	}
	if got := strings.Join(parts, ", "); got != "base, messaging units" {
		t.Errorf("the two objects had %s before the change, want the base of one and the units of the other", got)
	}
}
