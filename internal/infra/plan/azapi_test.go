package plan

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// azapiPlan is a plan that makes one resource of the azapi provider for each
// of changes: its name, its Azure type with a version, its body and what of it
// is not known until the apply.
func azapiPlan(t *testing.T, configuration string, changes ...[4]string) *Plan {
	t.Helper()
	var list []string
	for _, c := range changes {
		address := c[0]
		if !strings.Contains(address, ".") {
			address = "azapi_resource." + address
		}
		list = append(list, fmt.Sprintf(`{"address": %q, "mode": "managed", "type": "azapi_resource", "provider_name": "registry.terraform.io/azure/azapi",
			"change": {"actions": ["create"], "before": null, "after": {"type": %q, "name": "a", "location": "westeurope", "body": %s}, "after_unknown": {"id": true, "body": %s}}}`,
			address, c[1], c[2], c[3]))
	}
	p, err := Parse([]byte(`{"format_version": "1.2", "configuration": ` + configuration + `, "resource_changes": [` + strings.Join(list, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestABodyReadsAsTheAttributesOfAzurerm reads bodies in each form a plan
// holds them, and holds the attributes to what the azurerm provider writes.
func TestABodyReadsAsTheAttributesOfAzurerm(t *testing.T) {
	const address = "Microsoft.Network/publicIPAddresses@2024-05-01"
	for _, c := range []struct {
		name, of, body, unknown, kind, attributes, untold string
	}{
		{"an object", address, `{"sku": {"name": "Standard", "tier": "Global"}, "properties": {"publicIPAllocationMethod": "Static"}}`, "{}", "azurerm_public_ip",
			`{"allocation_method":"Static","ddos_protection_mode":"VirtualNetworkInherited","location":"westeurope","name":"a","sku":"Standard","sku_tier":"Global"}`, ""},
		{"a text", address, `"{\"sku\": {\"name\": \"Standard\"}}"`, "{}", "azurerm_public_ip",
			`{"ddos_protection_mode":"VirtualNetworkInherited","location":"westeurope","name":"a","sku":"Standard"}`, ""},
		{"another case", "microsoft.network/PublicIpAddresses@2017-08-01", `{"SKU": {"Name": "basic"}}`, "{}", "azurerm_public_ip",
			`{"ddos_protection_mode":"VirtualNetworkInherited","location":"westeurope","name":"a","sku":"Basic"}`, ""},
		{"no version", "Microsoft.Network/publicIPAddresses", `{"sku": {"name": "Standard"}}`, "{}", "azurerm_public_ip",
			`{"ddos_protection_mode":"VirtualNetworkInherited","location":"westeurope","name":"a","sku":"Standard"}`, ""},
		{"no SKU", address, `{"properties": {}}`, "{}", "azurerm_public_ip",
			`{"ddos_protection_mode":"VirtualNetworkInherited","location":"westeurope","name":"a"}`, "body.sku.name is not stated, and the price depends on it"},
		{"no body", address, `null`, "{}", "azurerm_public_ip",
			`{"ddos_protection_mode":"VirtualNetworkInherited","location":"westeurope","name":"a"}`, "body.sku.name is not stated, and the price depends on it"},
		{"a new SKU", address, `{"sku": {"name": "Invented"}}`, "{}", "azurerm_public_ip",
			`{"ddos_protection_mode":"VirtualNetworkInherited","location":"westeurope","name":"a"}`, "body.sku.name is Invented, which this release does not read"},
		{"a SKU of two lines", address, `{"sku": {"name": "In\nvented"}}`, "{}", "azurerm_public_ip",
			`{"ddos_protection_mode":"VirtualNetworkInherited","location":"westeurope","name":"a"}`, "body.sku.name has a value this release does not read"},
		{"a body that waits", address, `null`, "true", "azurerm_public_ip",
			`{"location":"westeurope","name":"a"}`, "body is not known until the apply, and the price depends on it"},
		{"properties that wait", address, `{"sku": {"name": "Standard"}}`, `{"properties": true}`, "azurerm_public_ip",
			`{"location":"westeurope","name":"a","sku":"Standard"}`, "body.properties is not known until the apply, and the price depends on it"},
		{"a SKU that waits", address, `{"sku": {}}`, `{"sku": {"name": true}}`, "azurerm_public_ip",
			`{"ddos_protection_mode":"VirtualNetworkInherited","location":"westeurope","name":"a"}`, "body.sku.name is not known until the apply, and the price depends on it"},
		{"parts of a text", "Microsoft.Storage/storageAccounts@2024-01-01", `{"kind": "FileStorage", "sku": {"name": "PremiumV2_ZRS"}}`, "{}", "azurerm_storage_account",
			`{"account_kind":"FileStorage","account_replication_type":"ZRS","account_tier":"Premium","location":"westeurope","name":"a","provisioned_billing_model_version":"V2"}`, ""},
		{"a text with no such parts", "Microsoft.Storage/storageAccounts@2024-01-01", `{"kind": "StorageV2", "sku": {"name": "Fast"}}`, "{}", "azurerm_storage_account",
			`{"account_kind":"StorageV2","location":"westeurope","name":"a"}`, "body.sku.name is Fast, which this release does not read"},
		{"a number", "Microsoft.Network/bastionHosts@2024-05-01", `{"sku": {"name": "Basic"}}`, "{}", "azurerm_bastion_host",
			`{"location":"westeurope","name":"a","scale_units":2,"sku":"Basic"}`, ""},
		{"a text for a yes", "Microsoft.RecoveryServices/vaults@2024-04-01", `{"properties": {"redundancySettings": {"crossRegionRestore": "Enabled"}}}`, "{}", "azurerm_recovery_services_vault",
			`{"cross_region_restore_enabled":true,"location":"westeurope","name":"a"}`, ""},
		{"a number that states nothing", "Microsoft.OperationalInsights/workspaces/tables@2025-07-01", `{"properties": {"retentionInDays": -1, "totalRetentionInDays": 365}}`, "{}", "azurerm_log_analytics_workspace_table",
			`{"location":"westeurope","name":"a","total_retention_in_days":365}`, ""},
		{"a block", "Microsoft.EventHub/namespaces/eventhubs@2024-01-01", `{"properties": {"captureDescription": {"enabled": true}}}`, "{}", "azurerm_eventhub",
			`{"capture_description":[{"enabled":true}],"location":"westeurope","name":"a"}`, ""},
	} {
		r := azapiPlan(t, "{}", [4]string{"a", c.of, c.body, c.unknown}).Resources[0]
		attributes, err := json.Marshal(r.After.value)
		if err != nil {
			t.Fatal(err)
		}
		if r.Type != c.kind || r.Provider != "hashicorp/azurerm" || string(attributes) != c.attributes || r.Azure.UntoldAfter != c.untold {
			t.Errorf("%s: %s of %s with %s, %q", c.name, r.Type, r.Provider, attributes, r.Azure.UntoldAfter)
		}
	}
}

// TestASensitivePropertyIsNotPrinted keeps a value the plan marks sensitive
// out of the reason it gives no price.
func TestASensitivePropertyIsNotPrinted(t *testing.T) {
	p, err := Parse([]byte(`{"format_version": "1.2", "resource_changes": [{"address": "azapi_resource.a", "mode": "managed", "type": "azapi_resource",
		"provider_name": "registry.opentofu.org/azure/azapi", "change": {"actions": ["create"], "before": null,
		"after": {"type": "Microsoft.KeyVault/vaults@2023-07-01", "body": {"properties": {"sku": {"name": "hidden"}}}}, "after_unknown": {}, "after_sensitive": {"body": true}}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if untold := p.Resources[0].Azure.UntoldAfter; untold != "body.properties.sku.name has a value this release does not read" {
		t.Errorf("the reason is %q", untold)
	}
}

// TestABodysReferenceIsTheOneOfThePropertysType follows what a body refers to
// through a module's inputs and through the other half of a peering, and
// takes none for sure when the body refers to a value the plan does not
// resolve or to two resources of the type.
func TestABodysReferenceIsTheOneOfThePropertysType(t *testing.T) {
	const peering = "Microsoft.Network/virtualNetworks/virtualNetworkPeerings@2024-07-01"
	resource := func(name, body, parent string) string {
		return fmt.Sprintf(`{"address": "azapi_resource.%s", "expressions": {"body": {"references": [%s]}, "parent_id": {"references": [%s]}}}`, name, body, parent)
	}
	configuration := `{"root_module": {"resources": [
		{"address": "azapi_resource.hub", "expressions": {}}, {"address": "azapi_resource.spoke", "expressions": {}}, {"address": "azapi_resource.logs", "expressions": {}},
		` + resource("local", `"local.far", "azapi_resource.spoke.id", "azapi_resource.spoke"`, `"azapi_resource.hub.id", "azapi_resource.hub"`) + `,
		` + resource("two", `"azapi_resource.spoke.id", "azapi_resource.spoke", "azapi_resource.hub.id", "azapi_resource.hub"`, `"azapi_resource.hub.id", "azapi_resource.hub"`) + `],
		"module_calls": {"peering": {"expressions": {"near": {"references": ["azapi_resource.hub.id", "azapi_resource.hub"]}, "far": {"references": ["azapi_resource.spoke.id", "azapi_resource.spoke"]},
			"logs": {"references": ["azapi_resource.logs.id", "azapi_resource.logs"]}, "forward": {"constant_value": true}},
		"module": {"resources": [
			` + resource("there", `"var.forward", "var.logs", "var.far"`, `"var.near"`) + `,
			` + resource("back", `"azapi_resource.there[0].parent_id", "azapi_resource.there[0]", "azapi_resource.there"`, `"var.far"`) + `]}}}}}`
	later := `{"properties": {"remoteVirtualNetwork": {"id": true}}}`
	p := azapiPlan(t, configuration,
		[4]string{"hub", "Microsoft.Network/virtualNetworks@2024-05-01", "{}", "{}"},
		[4]string{"spoke", "Microsoft.Network/virtualNetworks@2024-05-01", "{}", "{}"},
		[4]string{"logs", "Microsoft.OperationalInsights/workspaces@2023-09-01", "{}", "{}"},
		[4]string{"local", peering, "{}", later}, [4]string{"two", peering, "{}", later},
		[4]string{"module.peering.azapi_resource.there[0]", peering, "{}", later}, [4]string{"module.peering.azapi_resource.back[0]", peering, "{}", later})
	ends := map[string]string{}
	for _, r := range p.Resources {
		if r.Type != "azurerm_virtual_network_peering" {
			continue
		}
		var names []string
		for _, path := range []string{"virtual_network_name", "remote_virtual_network_id"} {
			other, _, ok := p.referenced(r, path, "azurerm_virtual_network", true)
			if !ok {
				other.Address = "?"
			}
			names = append(names, strings.TrimPrefix(other.Address, "azapi_resource."))
		}
		ends[strings.TrimPrefix(strings.TrimPrefix(r.Address, "module.peering."), "azapi_resource.")] = strings.Join(names, " to ")
	}
	want := map[string]string{"local": "hub to ?", "two": "hub to ?", "there[0]": "hub to spoke", "back[0]": "spoke to hub"}
	if fmt.Sprint(ends) != fmt.Sprint(want) {
		t.Errorf("the peerings go %v, want %v", ends, want)
	}
}

// TestEachItemOfAListThatRefersToAResourceCounts counts the addresses of an
// interface that go through a gateway load balancer, and not those that have
// another load balancer alone.
func TestEachItemOfAListThatRefersToAResourceCounts(t *testing.T) {
	through := `{"properties": {"gatewayLoadBalancer": {"id": null}, "loadBalancerBackendAddressPools": []}}`
	for _, c := range []struct {
		name, body, unknown string
		count               int
	}{
		{"none", `{"properties": {"ipConfigurations": [{"properties": {"loadBalancerBackendAddressPools": []}}]}}`,
			`{"properties": {"ipConfigurations": [{"properties": {"loadBalancerBackendAddressPools": [{"id": true}]}}]}}`, 0},
		{"two of three", `{"properties": {"ipConfigurations": [` + through + `, {"properties": {}}, ` + through + `]}}`,
			`{"properties": {"ipConfigurations": [{"properties": {"gatewayLoadBalancer": {"id": true}}}, {}, {"properties": {"gatewayLoadBalancer": {"id": true}}}]}}`, 2},
		{"a list that waits", `{"properties": {}}`, `{"properties": {"ipConfigurations": true}}`, 1},
	} {
		p, err := Parse([]byte(`{"format_version": "1.2", "configuration": {"root_module": {"resources": [{"address": "azurerm_lb.inspect", "expressions": {}},
			{"address": "azapi_resource.nic", "expressions": {"body": {"references": ["azurerm_lb.inspect.frontend_ip_configuration", "azurerm_lb.inspect"]}}}]}},
			"resource_changes": [{"address": "azurerm_lb.inspect", "mode": "managed", "type": "azurerm_lb", "provider_name": "registry.terraform.io/hashicorp/azurerm",
			"change": {"actions": ["create"], "before": null, "after": {}, "after_unknown": {}}}, {"address": "azapi_resource.nic", "mode": "managed", "type": "azapi_resource",
			"provider_name": "registry.terraform.io/azure/azapi", "change": {"actions": ["create"], "before": null,
			"after": {"type": "Microsoft.Network/networkInterfaces@2024-05-01", "body": ` + c.body + `}, "after_unknown": {"body": ` + c.unknown + `}}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		count, known := p.Referring(p.Resources[0], "azurerm_network_interface", "ip_configuration[].gateway_load_balancer_frontend_ip_configuration_id", true)
		if !known || count != c.count {
			t.Errorf("%s: %d, known %v, want %d", c.name, count, known, c.count)
		}
	}
}

// TestAResourceThatChangesAnotherSaysWhatItSets names the properties a price
// reads, and an action that is no update.
func TestAResourceThatChangesAnotherSaysWhatItSets(t *testing.T) {
	for _, c := range []struct {
		kind, attributes, unknown string
		sets                      string
		acts                      bool
	}{
		{AzapiUpdate, `"body": {"properties": {"encryption": {"keySource": "Microsoft.Keyvault"}}}`, "{}", "", false},
		{AzapiUpdate, `"body": {"sku": {"name": "Standard_GRS"}, "properties": {"accessTier": "Cool"}}`, "{}", "body.properties.accessTier body.sku.name", false},
		{AzapiUpdate, `"body": {}`, `{"body": {"properties": true}}`, "body.properties", false},
		{AzapiUpdate, `"name": "a"`, "{}", "", false},
		{AzapiAction, `"method": "PATCH", "body": {"tags": {}}`, "{}", "", false},
		{AzapiAction, `"method": "POST"`, "{}", "", true},
		{AzapiAction, `"name": "a"`, "{}", "", true},
	} {
		p, err := Parse([]byte(`{"format_version": "1.2", "resource_changes": [{"address": "` + c.kind + `.a", "mode": "managed", "type": "` + c.kind + `",
			"provider_name": "registry.terraform.io/Azure/azapi", "change": {"actions": ["create"], "before": null,
			"after": {"type": "Microsoft.Storage/storageAccounts@2024-01-01", ` + c.attributes + `}, "after_unknown": ` + c.unknown + `}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		r := p.Resources[0]
		if r.Type != c.kind || r.Provider != Azapi || strings.Join(r.Azure.Sets, " ") != c.sets || r.Azure.Acts != c.acts {
			t.Errorf("%s with %s: %s of %s sets %q, acts %v", c.kind, c.attributes, r.Type, r.Provider, r.Azure.Sets, r.Azure.Acts)
		}
	}
}

// TestTheTypesOfAzapiAreChecked refuses a file that would read a body wrongly.
func TestTheTypesOfAzapiAreChecked(t *testing.T) {
	const head = "schema: costroid.azapi/v1\ntypes:\n  Microsoft.Network/a:\n    as: azurerm_a\n"
	for _, c := range []struct{ file, want string }{
		{head, ""},
		{"schema: other\n", "reads costroid.azapi/v1"},
		{head + "    more: 1\n", "field more not found"},
		{strings.Replace(head, "azurerm_a", "aws_a", 1), "needs the form of an Azure type"},
		{strings.Replace(head, "Microsoft.Network/a", "a", 1), "needs the form of an Azure type"},
		{head + "  Microsoft.Network/A: {as: azurerm_b}\n", "is listed twice"},
		{head + "    settings: {sku: {}}\n", "needs one of from and parent"},
		{head + "    settings: {sku: {from: a, parent: true}}\n", "needs one of from and parent"},
		{head + "    settings: {sku: {from: a, match: '^a'}}\n", "needs an expression with one group"},
		{head + "    settings: {sku: {from: a, match: '('}}\n", "needs an expression with one group"},
	} {
		_, err := readAzapi([]byte(c.file))
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s\n%v, want %q", c.file, err, c.want)
		}
	}
}
