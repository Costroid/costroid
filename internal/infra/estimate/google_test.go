package estimate

import (
	"reflect"
	"testing"

	"github.com/Costroid/costroid/internal/infra/plan"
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
// after it, though its provider's region is theirs.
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
	}{{0, true, 2}, {1, true, 1}, {2, true, 1}, {4, true, 1}, {3, false, 1}} {
		resource := p.Resources[c.n]
		object := resource.After
		if !c.after {
			object = resource.Before
		}
		region, err := regionOf(p, resource, object)
		if err != nil {
			t.Fatal(err)
		}
		if got := r.rank(p, resource, region, c.after); got != c.want {
			t.Errorf("%s in %s ranks %d, want %d", resource.Address, region, got, c.want)
		}
	}
}
