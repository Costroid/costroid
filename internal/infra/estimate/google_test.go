package estimate

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/google"
)

// TestAGoogleBetaResourceIsPricedAsTheGoogleOne prices two VMs alike but
// for their provider, hashicorp/google and hashicorp/google-beta: the beta
// provider's resource types are the GA provider's, so each part, price and
// part left out is the same.
func TestAGoogleBetaResourceIsPricedAsTheGoogleOne(t *testing.T) {
	result, _ := newFixture(t).run(t, "testdata/plans/beta-instance")
	byAddress := map[string]Resource{}
	for _, resource := range result.Resources {
		byAddress[resource.Address] = resource
	}
	ga, beta := byAddress["google_compute_instance.ga"], byAddress["google_compute_instance.beta"]
	if len(ga.After) == 0 || ga.Unsupported != "" {
		t.Fatalf("the GA VM is not priced: %+v", ga)
	}
	if beta.Unsupported != "" || !reflect.DeepEqual(ga.After, beta.After) || !reflect.DeepEqual(ga.LeftOut, beta.LeftOut) {
		t.Errorf("the beta VM is priced\n%+v\n%+v, and the GA one\n%+v\n%+v", beta.After, beta.LeftOut, ga.After, ga.LeftOut)
	}
}

// TestAGoogleResourceIsInTheRegionOfItsZone places a VM that states only its
// zone in that zone's region, though its provider's region is another, and
// one that states neither in its provider's region.
func TestAGoogleResourceIsInTheRegionOfItsZone(t *testing.T) {
	p, err := plan.Parse([]byte(`{"format_version": "1.2",
"resource_changes": [
 {"address": "google_compute_instance.zoned", "mode": "managed", "type": "google_compute_instance", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {"zone": "europe-west3-b"}, "after_unknown": {}}},
 {"address": "google_compute_instance.plain", "mode": "managed", "type": "google_compute_instance", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {}, "after_unknown": {"zone": true}}}
],
"configuration": {"provider_config": {"google": {"name": "google", "full_name": "registry.terraform.io/hashicorp/google",
  "expressions": {"region": {"constant_value": "europe-west1"}}}},
 "root_module": {"resources": [
  {"address": "google_compute_instance.zoned", "mode": "managed", "type": "google_compute_instance", "name": "zoned", "provider_config_key": "google"},
  {"address": "google_compute_instance.plain", "mode": "managed", "type": "google_compute_instance", "name": "plain", "provider_config_key": "google"}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for n, want := range []string{"europe-west3", "europe-west1"} {
		resource := p.Resources[n]
		if got, err := regionOf(p, resource, resource.After); got != want || err != nil {
			t.Errorf("%s is in %q, %v, want %s", resource.Address, got, err, want)
		}
	}
	for zone, want := range map[string]string{"europe-west3-a": "europe-west3", "us-central1-f": "us-central1", "europe-west3": "", "europe-west3-ab": "", "": ""} {
		if got := zoneRegion(zone); got != want {
			t.Errorf("zone %q is in %q, want %q", zone, got, want)
		}
	}
}

// TestARankCountsOnlyTheResourcesOfItsRegion ranks three forwarding rules,
// two in europe-west3 and one in europe-west1, and one disk: each rule's
// place is among the rules of its own region alone, a resource of another
// type is not counted, and a rule deleted by the change is not counted
// after it, though its provider's region is theirs. The first of each
// region is the one the others name as pricing their shared minimum.
func TestARankCountsOnlyTheResourcesOfItsRegion(t *testing.T) {
	rule := func(name, region, action string) string {
		after := `{"region": "` + region + `"}`
		before := `null`
		if action == "delete" {
			after, before = `null`, `{"region": "`+region+`"}`
		}
		return `{"address": "google_compute_forwarding_rule.` + name + `", "mode": "managed", "type": "google_compute_forwarding_rule",
  "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["` + action + `"], "before": ` + before + `, "after": ` + after + `, "after_unknown": {}}}`
	}
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "resource_changes": [` +
		rule("c", "europe-west3", "create") + `,` + rule("a", "europe-west1", "create") + `,` + rule("b", "europe-west3", "create") + `,` +
		rule("0", "europe-west3", "delete") + `,` +
		`{"address": "google_compute_disk.a", "mode": "managed", "type": "google_compute_disk", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {"zone": "europe-west3-a"}, "after_unknown": {}}}],
"configuration": {"provider_config": {"google": {"name": "google", "full_name": "registry.terraform.io/hashicorp/google",
  "expressions": {"region": {"constant_value": "europe-west3"}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	r := &Result{}
	for _, c := range []struct {
		n     int
		after bool
		want  int
		first string
	}{
		{0, true, 2, "google_compute_forwarding_rule.b"}, {1, true, 1, "google_compute_forwarding_rule.a"},
		{2, true, 1, "google_compute_forwarding_rule.b"}, {4, true, 1, "google_compute_disk.a"},
		{3, false, 1, "google_compute_forwarding_rule.0"},
	} {
		p, resource := p, p.Resources[c.n]
		if !c.after {
			p, resource = p.Stood(resource)
		}
		region, err := regionOf(p, resource, resource.After)
		if err != nil {
			t.Fatal(err)
		}
		if got, first := r.rank(p, resource, region, c.after, "", asOne); got != c.want || first != c.first {
			t.Errorf("%s in %s ranks %d after %s, want %d after %s", resource.Address, region, got, first, c.want, c.first)
		}
	}
}

// TestARankByANameCountsOnlyTheResourcesThatStateTheSame ranks an Azure
// namespace among those of its tier in the whole plan, whatever their
// region: a Basic one before it, and one whose tier the plan does not know,
// do not move it.
func TestARankByANameCountsOnlyTheResourcesThatStateTheSame(t *testing.T) {
	namespace := func(name, after, unknown string) string {
		return `{"address": "azurerm_servicebus_namespace.` + name + `", "mode": "managed", "type": "azurerm_servicebus_namespace",
  "provider_name": "registry.terraform.io/hashicorp/azurerm",
  "change": {"actions": ["create"], "before": null, "after": ` + after + `, "after_unknown": ` + unknown + `}}`
	}
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "resource_changes": [` + strings.Join([]string{
		namespace("a", `{"sku": "Basic", "location": "westeurope"}`, `{}`), namespace("b", `{"location": "westeurope"}`, `{"sku": true}`),
		namespace("c", `{"sku": "Standard", "location": "westeurope"}`, `{}`), namespace("d", `{"sku": "Standard", "location": "northeurope"}`, `{}`),
	}, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	r := &Result{}
	for n, want := range []string{"1 a", "1 b", "1 c", "2 c"} {
		rank, first := r.rank(p, p.Resources[n], "", true, "sku", asOne)
		if got := fmt.Sprintf("%d %s", rank, strings.TrimPrefix(first, "azurerm_servicebus_namespace.")); got != want {
			t.Errorf("%s ranks %s, want %s", p.Resources[n].Address, got, want)
		}
	}
	if rank, first := r.rank(p, p.Resources[3], "", true, "", asOne); rank != 4 || first != "azurerm_servicebus_namespace.a" {
		t.Errorf("without a name it ranks %d after %s", rank, first)
	}
}

// TestARankEverywhereCountsEveryRegion ranks three spokes of two regions
// for a price that is the same in every region: they count together, and
// within a region alone.
func TestARankEverywhereCountsEveryRegion(t *testing.T) {
	spoke := func(name, location string) string {
		return `{"address": "google_network_connectivity_spoke.` + name + `", "mode": "managed", "type": "google_network_connectivity_spoke",
  "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "before": null, "after": {"location": "` + location + `"}, "after_unknown": {}}}`
	}
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "resource_changes": [` + strings.Join([]string{
		spoke("a", "europe-west3"), spoke("b", "me-west1"), spoke("c", "europe-west3"),
	}, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	r := &Result{}
	for n, want := range []int{1, 2, 3} {
		if rank, _ := r.rank(p, p.Resources[n], everywhere, true, "", asOne); rank != want {
			t.Errorf("%s ranks %d among all regions, want %d", p.Resources[n].Address, rank, want)
		}
	}
	if rank, _ := r.rank(p, p.Resources[2], "europe-west3", true, "", asOne); rank != 2 {
		t.Errorf("the second spoke of a region ranks %d in it, want 2", rank)
	}
}

// asOne is what a mapping with no rank_by says of every resource.
func asOne(plan.Resource, plan.Object) string { return "" }

// TestARankCountsOnlyTheResourcesOfItsGroup ranks four forwarding rules of one
// region, in two groups a mapping's rank_by names: each rule's place and the
// first are its own group's.
func TestARankCountsOnlyTheResourcesOfItsGroup(t *testing.T) {
	rule := func(name, scheme string) string {
		return `{"address": "google_compute_forwarding_rule.` + name + `", "mode": "managed", "type": "google_compute_forwarding_rule",
  "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "before": null, "after": {"region": "europe-west3", "load_balancing_scheme": "` + scheme + `"}, "after_unknown": {}}}`
	}
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "resource_changes": [` + strings.Join([]string{
		rule("a", "INTERNAL"), rule("b", "EXTERNAL"), rule("c", "INTERNAL"), rule("d", "EXTERNAL"),
	}, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	r := &Result{}
	scheme := func(_ plan.Resource, object plan.Object) string { return knownText(object, "load_balancing_scheme") }
	for n, want := range []string{"1 a", "1 b", "2 a", "2 b"} {
		rank, first := r.rank(p, p.Resources[n], "europe-west3", true, "", scheme)
		if got := fmt.Sprintf("%d %s", rank, strings.TrimPrefix(first, "google_compute_forwarding_rule.")); got != want {
			t.Errorf("%s ranks %s, want %s", p.Resources[n].Address, got, want)
		}
	}
}

// TestAGoogleNameStartsAlikeInAnyCase matches "RAM" and "Ram" as Google
// writes them from one region to the next, and only with anyCase: AWS's
// and Azure's names keep their case.
func TestAGoogleNameStartsAlikeInAnyCase(t *testing.T) {
	values := []string{"N2 Sole Tenancy Instance Ram running in Israel", "N2 Sole Tenancy Instance Core running in Israel"}
	if got := starting(slices.Clone(values), "N2 Sole Tenancy Instance RAM", true); !slices.Equal(got, values[:1]) {
		t.Errorf("in any case: %q", got)
	}
	if got := starting(slices.Clone(values), "N2 Sole Tenancy Instance RAM", false); len(got) != 0 {
		t.Errorf("in its own case: %q", got)
	}
}

// TestANoteIsNotAPartLeftOut counts the parts left out of a resource's
// figure: a note and a part another resource prices are not among them.
func TestANoteIsNotAPartLeftOut(t *testing.T) {
	r := Resource{LeftOut: []LeftOut{{Component: "discount", Note: true}, {Component: "shared", Elsewhere: true}, {Component: "data transfer"}}}
	if got := r.Missed(); got != 1 {
		t.Errorf("%d parts left out, want 1", got)
	}
}

// TestANoteIsNoReasonAResourceIsNotPriced estimates a VM of an N1 type no
// table holds, with no boot disk to price: it is not priced, for its
// machine type and its data transfer, and its sustained use note is not
// among the reasons.
func TestANoteIsNoReasonAResourceIsNotPriced(t *testing.T) {
	f := newFixture(t)
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "timestamp": "2026-12-15T12:00:00Z", "resource_changes": [
{"address": "google_compute_instance.odd", "mode": "managed", "type": "google_compute_instance", "provider_name": "registry.terraform.io/hashicorp/google",
  "change": {"actions": ["create"], "after": {"machine_type": "n1-unheard-7", "zone": "europe-west3-a", "boot_disk": [{"initialize_params": []}], "network_interface": [{"access_config": []}]}, "after_unknown": {}}}],
"configuration": {"provider_config": {"google": {"name": "google", "full_name": "registry.terraform.io/hashicorp/google"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
	if err != nil {
		t.Fatal(err)
	}
	odd := result.Resources[0]
	if !strings.Contains(odd.Unsupported, "machine type: ") || strings.Contains(odd.Unsupported, "sustained") {
		t.Errorf("the VM is not priced for: %q", odd.Unsupported)
	}
	if !slices.ContainsFunc(odd.LeftOut, func(left LeftOut) bool { return left.Note && left.Component == "sustained use discount" }) {
		t.Errorf("the note is not named: %+v", odd.LeftOut)
	}
}

// TestASpotPriceIsDynamic writes the rows of gce-typical and gpu-typical,
// which each run VMs on Spot, the second with GPUs, and of az-spot-typical,
// whose VMs, scale sets and node pools run on Azure's. Each Spot row states
// PricingCategory Dynamic, as FOCUS requires of a price the provider varies,
// and keeps the day its price was read; every other row states Standard.
func TestASpotPriceIsDynamic(t *testing.T) {
	f := newFixture(t)
	for dir, want := range map[string]int{"testdata/plans/gce-typical": 3, "testdata/plans/gpu-typical": 4, "testdata/plans/az-spot-typical": 12} {
		result, data := f.run(t, dir)
		dynamic := 0
		for _, row := range result.Rows(RowOptions{Source: "infrastructure", Plan: data}) {
			spot := strings.Contains(row.ChargeDescription, "Spot price read on 2026-12-15")
			want := "Standard"
			if spot {
				want, dynamic = "Dynamic", dynamic+1
			}
			if row.PricingCategory != want {
				t.Errorf("%s %s states %s, want %s", row.ChargeDescription[:60], row.SkuMeter, row.PricingCategory, want)
			}
		}
		if dynamic != want {
			t.Errorf("%s: %d rows are priced at a Spot price, want %d", dir, dynamic, want)
		}
	}
}

// TestAGoogleResourceWhosePricesWaitForAKeySaysSo estimates gce-minimal from
// a bundle of AWS's prices alone whose manifest names the Google prices the
// build set aside for want of a key: its VM is not priced for the key, in
// the one sentence that names what to set, not once for each part, and no
// command that fails without it, and the result counts it. From a bundle that never set them aside, the same VM is
// not priced for want of their shards, and nothing is counted.
func TestAGoogleResourceWhosePricesWaitForAKeySaysSo(t *testing.T) {
	f := newFixture(t)
	dir := estimatetest.BundleOf(t, estimatetest.Services, estimatetest.Regions, nil, nil)
	for _, key := range []bool{true, false} {
		bundle, err := prices.Open(dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if key {
			bundle.Manifest.NeedsKey = []prices.Absent{{Provider: "google", Service: "Compute Engine", Region: "europe-west3"}}
		}
		f.bundle = bundle
		result, _ := f.run(t, "testdata/plans/gce-minimal")
		vm := result.Resources[0]
		if key && vm.Unsupported != google.NeedsKey || !key && (!strings.Contains(vm.Unsupported, "--provider google") || strings.Contains(vm.Unsupported, google.NeedsKey)) {
			t.Errorf("set aside %t: the VM is not priced for %q", key, vm.Unsupported)
		}
		if want := map[bool]int{true: 1, false: 0}[key]; result.WaitForKey != want {
			t.Errorf("set aside %t: %d resources wait for a key, want %d", key, result.WaitForKey, want)
		}
	}
}

// TestABigtableInstanceOfAnOlderProviderIsEnterprise prices the plan of a
// provider that knows no editions as the one of the same instance that states
// the default: the plan leaves the attribute out altogether.
func TestABigtableInstanceOfAnOlderProviderIsEnterprise(t *testing.T) {
	f := newFixture(t)
	cost := func(edition string) string {
		p, err := plan.Parse([]byte(`{"format_version": "1.2", "resource_changes": [{"address": "google_bigtable_instance.a", "mode": "managed", "type": "google_bigtable_instance",
  "provider_name": "registry.terraform.io/hashicorp/google", "change": {"actions": ["create"], "before": null, "after_unknown": {},
  "after": {` + edition + `"cluster": [{"zone": "europe-west3-a", "num_nodes": 2, "storage_type": "SSD"}]}}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
		if err != nil {
			t.Fatal(err)
		}
		if priced := result.Resources[0].After; len(priced) != 1 || len(priced[0].Reasons) > 0 {
			t.Fatalf("with %q: %+v", edition, result.Resources[0])
		}
		_, after := result.Totals()
		return after.String()
	}
	older, stated, plus := cost(""), cost(`"edition": "ENTERPRISE", `), cost(`"edition": "ENTERPRISE_PLUS", `)
	if older != stated || older == plus {
		t.Errorf("%s with no edition, %s for Enterprise and %s for Enterprise Plus", older, stated, plus)
	}
}

// TestTheFirstFiveGlobalRulesAreOfTheWholeProject puts the price that covers
// five rules on one of two, though each stands under a provider block of
// another region: a global rule is in none.
func TestTheFirstFiveGlobalRulesAreOfTheWholeProject(t *testing.T) {
	rule := func(name string) string {
		return `{"address": "google_compute_global_forwarding_rule.` + name + `", "mode": "managed", "type": "google_compute_global_forwarding_rule",
  "provider_name": "registry.terraform.io/hashicorp/google", "change": {"actions": ["create"], "before": null, "after_unknown": {},
  "after": {"load_balancing_scheme": "EXTERNAL_MANAGED", "target": "projects/p/global/targetHttpProxies/a"}}}`
	}
	p, err := plan.Parse([]byte(`{"format_version": "1.2", "resource_changes": [` + rule("a") + `, ` + rule("b") + `],
"configuration": {"provider_config": {
  "google": {"full_name": "registry.terraform.io/hashicorp/google", "expressions": {"region": {"constant_value": "europe-west3"}}},
  "google.second": {"full_name": "registry.terraform.io/hashicorp/google", "expressions": {"region": {"constant_value": "europe-west1"}}}},
"root_module": {"resources": [{"address": "google_compute_global_forwarding_rule.a", "provider_config_key": "google"},
  {"address": "google_compute_global_forwarding_rule.b", "provider_config_key": "google.second"}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: &usage.File{}, Bundle: f.bundle, At: estimatetest.At})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := result.Resources[0], result.Resources[1]; len(a.After) != 1 || len(b.After) != 0 {
		t.Errorf("the first rule has %d prices and the second %d, want 1 and 0", len(a.After), len(b.After))
	}
}

// TestATemplateGivesTheDisksAMachineDoesNotSet makes VMs of a template with a
// boot disk, a data disk and two local SSDs. The provider takes each of the
// three kinds from the template by itself, so a VM that sets one of them still
// gets the others. The state of a VM that runs tells the disks it has.
func TestATemplateGivesTheDisksAMachineDoesNotSet(t *testing.T) {
	f := newFixture(t)
	template := `{"id": "t", "name": "t", "machine_type": "n2-standard-2", "region": "europe-west3", "self_link": "t", "disk": [
		{"boot": true, "disk_type": "pd-balanced", "disk_size_gb": 100, "source_image": "debian-12", "type": "PERSISTENT"},
		{"boot": false, "disk_type": "pd-ssd", "disk_size_gb": 1000, "type": "PERSISTENT"},
		{"boot": false, "disk_type": "local-ssd", "disk_size_gb": 375, "type": "SCRATCH"},
		{"boot": false, "disk_type": "local-ssd", "disk_size_gb": 375, "type": "SCRATCH"}]}`
	const (
		boot      = `"boot_disk": [{"initialize_params": [{"image": "debian-12", "size": 50, "type": "pd-ssd"}]}]`
		scratch   = `"scratch_disk": [{"interface": "NVME", "size": 375}]`
		attached  = `"attached_disk": [{"source": "another"}]`
		vm        = `{"name": "app", "zone": "europe-west3-b", "source_instance_template": "t", "machine_type": "n2-standard-2", %s}`
		reference = `"source_instance_template": {"references": ["google_compute_instance_template.t.self_link", "google_compute_instance_template.t"]}`
	)
	for _, c := range []struct{ name, actions, disks, unknown, sets, want string }{
		{"a boot disk", "create", boot, `{"scratch_disk": true, "attached_disk": true}`, `"boot_disk": [{}]`, "boot disk 50, local ssds 750; not priced: other disks"},
		{"a local SSD", "create", scratch, `{"boot_disk": true, "attached_disk": true}`, `"scratch_disk": [{}]`, "first disk 100, local ssds 375; not priced: other disks"},
		{"an attached disk", "create", attached, `{"boot_disk": true, "scratch_disk": true}`, `"attached_disk": [{}]`, "first disk 100, local ssds 750; not priced: attached disks"},
		{"all three", "create", boot + ", " + scratch + ", " + attached, "", `"boot_disk": [{}], "scratch_disk": [{}], "attached_disk": [{}]`, "boot disk 50, local ssds 375; not priced: attached disks"},
		{"a boot disk, and it runs", "no-op", boot + `, "scratch_disk": [], "attached_disk": []`, "", `"boot_disk": [{}]`, "boot disk 50"},
	} {
		after, before := fmt.Sprintf(vm, c.disks), ""
		if c.actions == "no-op" {
			before = after
		}
		result := estimateOf(t, f, planText(
			planning{"google_compute_instance_template.t", "no-op", template, template, "", ""},
			planning{"google_compute_instance_from_template.app", c.actions, before, after, c.unknown, "{" + reference + ", " + c.sets + "}"},
		), &usage.File{})
		var priced, left []string
		for _, r := range result.Resources {
			for _, part := range r.After {
				if strings.Contains(part.Component, "disk") || strings.Contains(part.Component, "ssd") {
					priced = append(priced, part.Component+" "+part.Quantity.String())
				}
			}
			for _, part := range r.LeftOut {
				if strings.Contains(part.Component, "disk") {
					left = append(left, part.Component)
				}
			}
		}
		got := strings.Join(priced, ", ")
		if len(left) > 0 {
			got += "; not priced: " + strings.Join(left, ", ")
		}
		if got != c.want {
			t.Errorf("%s of its own: %s, want %s", c.name, got, c.want)
		}
	}
}

// TestAPartThatTakesThePlaceOfAPricedOneHadAPrice changes a VM to a machine
// type that has no price, and back. The vCPUs and the memory of the one type
// have not ended with it, so their cost is no saving, and no rise on the way
// back. The boot disk has a price on both sides.
func TestAPartThatTakesThePlaceOfAPricedOneHadAPrice(t *testing.T) {
	f := newFixture(t)
	vm := func(machine string) string {
		return fmt.Sprintf(`{"name": "app", "zone": "europe-west3-b", "machine_type": %q, "boot_disk": [{"auto_delete": true, "initialize_params": [{"image": "debian-12", "size": 100, "type": "pd-ssd"}]}], "network_interface": [{"network": "default"}]}`, machine)
	}
	for _, c := range []struct {
		before, after, month, oneSided string
		noPrice                        []NoPrice
		unpriced                       []string
	}{
		{"n2-standard-2", "c3-standard-4-lssd", "156.42048 to 30", "-126.42048", []NoPrice{{Part: "machine type", HadPrice: true}}, []string{"machine type"}},
		{"c3-standard-4-lssd", "n2-standard-2", "30 to 156.42048", "126.42048", nil, []string{"vcpus", "memory"}},
		{"c3-standard-4-lssd", "c3-standard-8-lssd", "30 to 30", "0", []NoPrice{{Part: "machine type"}}, nil},
	} {
		result := estimateOf(t, f, planText(planning{"google_compute_instance.app", "update", vm(c.before), vm(c.after), "", ""}), &usage.File{})
		r, name := result.Resources[0], c.before+" to "+c.after
		before, after := result.Totals()
		if got := fmt.Sprintf("%s to %s", before, after); got != c.month {
			t.Errorf("%s: the month goes from %s, want %s", name, got, c.month)
		}
		if got := r.OneSided.String(); got != c.oneSided || !slices.Equal(r.NoPrice, c.noPrice) || !slices.Equal(r.Unpriced, c.unpriced) {
			t.Errorf("%s: one-sided %s, no price %+v, unpriced %q, want %s, %+v and %q", name, got, r.NoPrice, r.Unpriced, c.oneSided, c.noPrice, c.unpriced)
		}
	}
}
