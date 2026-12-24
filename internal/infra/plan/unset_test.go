package plan

import (
	"fmt"
	"testing"
)

// TestAnEmptyTextBeforeASettingIsMadeIsNoValue holds a change that sets what
// nobody had set: the state holds an empty text for it, inside a block and at
// the top of the resource, and the price before the change reads none.
func TestAnEmptyTextBeforeASettingIsMadeIsNoValue(t *testing.T) {
	const resource = `{"address": "google_compute_instance.vm", "type": "google_compute_instance", "name": "vm", "mode": "managed", "provider_name": "registry.terraform.io/hashicorp/google", "change": {"actions": ["update"], "before": {"policy": "", "disk": [{"pool": ""}]}, "after": {"policy": %[1]q, "disk": [{"pool": %[1]q}]}, "after_unknown": {}}}`
	for name, c := range map[string]struct {
		expression, after string
		held              any
	}{
		"a constant":               {`{"constant_value": "fast"}`, "fast", nil},
		"a variable":               {`{"references": ["var.pool"]}`, "fast", nil},
		"an empty text on purpose": {`{"constant_value": ""}`, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			p, err := Parse(fmt.Appendf(nil, `{"format_version": "1.2", "variables": {"pool": {"value": "fast"}}, "resource_changes": [`+resource+`], "configuration": {"root_module": {"variables": {"pool": {}}, "resources": [{"address": "google_compute_instance.vm", "type": "google_compute_instance", "name": "vm", "mode": "managed", "provider_config_key": "google", "expressions": {"policy": %[2]s, "disk": [{"pool": %[2]s}]}}]}}}`, c.after, c.expression))
			if err != nil {
				t.Fatal(err)
			}
			before := resourceAt(t, p, "google_compute_instance.vm").Before
			for _, path := range []string{"policy", "disk[0].pool"} {
				held, _ := before.Get(path)
				if held.Raw != c.held {
					t.Errorf("%s before the change is %#v, want %#v", path, held.Raw, c.held)
				}
			}
		})
	}
}

// TestADeletedResourceNamesNothingByAnEmptyID holds a resource that is deleted,
// whose block the configuration no longer holds: an id its state keeps as an
// empty text names nothing, and any other empty text can be what somebody chose.
func TestADeletedResourceNamesNothingByAnEmptyID(t *testing.T) {
	p, err := Parse([]byte(`{"format_version": "1.2", "resource_changes": [{"address": "azurerm_kubernetes_cluster_node_pool.a", "type": "azurerm_kubernetes_cluster_node_pool", "name": "a", "mode": "managed", "provider_name": "registry.terraform.io/hashicorp/azurerm", "change": {"actions": ["delete"], "before": {"node_public_ip_prefix_id": "", "priority": ""}, "after": null, "after_unknown": {}}}], "configuration": {"root_module": {}}}`))
	if err != nil {
		t.Fatal(err)
	}
	before := p.Resources[0].Before
	for path, want := range map[string]any{"node_public_ip_prefix_id": nil, "priority": ""} {
		if held, _ := before.Get(path); held.Raw != want {
			t.Errorf("%s before the deletion is %#v, want %#v", path, held.Raw, want)
		}
	}
}
