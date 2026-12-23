package plan

import (
	"encoding/json"
	"fmt"
	"slices"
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
	const (
		address  = "Microsoft.Network/publicIPAddresses@2024-05-01"
		plan     = "Microsoft.Web/serverfarms@2024-11-01"
		database = "Microsoft.Sql/servers/databases@2023-08-01"
		postgres = "Microsoft.DBforPostgreSQL/flexibleServers@2024-08-01"
	)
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
		{"a yes for a text", plan, `{"sku": {"name": "p1V3", "capacity": 2}, "properties": {"reserved": true, "hyperV": false}}`, "{}", "azurerm_service_plan",
			`{"location":"westeurope","name":"a","os_type":"Linux","sku_name":"P1v3","worker_count":2}`, ""},
		{"a price azurerm has no attribute for", plan, `{"sku": {"name": "P1v3"}, "properties": {"isSpot": true}}`, "{}", "azurerm_service_plan",
			`{"location":"westeurope","name":"a","os_type":"Windows","sku_name":"P1v3"}`, "The plan owns spot instances, which have a price of their own that is not read yet."},
		{"an object for a value", plan, `{"sku": {"name": "P1v3"}, "properties": {"kubeEnvironmentProfile": {"id": "a"}}}`, "{}", "azurerm_service_plan",
			`{"location":"westeurope","name":"a","os_type":"Windows","sku_name":"P1v3"}`, "The plan runs on a Kubernetes cluster of the customer's, whose machines pay for it."},
		{"such a property that waits", plan, `{"sku": {"name": "P1v3"}}`, `{"properties": {"isSpot": true}}`, "azurerm_service_plan",
			`{"location":"westeurope","name":"a","os_type":"Windows","sku_name":"P1v3"}`, "body.properties.isSpot is not known until the apply. The plan owns spot instances, which have a price of their own that is not read yet."},
		{"bytes for GB, and a size apart from its name", database, `{"sku": {"name": "GP_S_Gen5", "capacity": 2}, "properties": {"maxSizeBytes": 34628173824}}`, "{}", "azurerm_mssql_database",
			`{"location":"westeurope","max_size_gb":32.25,"name":"a","sku_name":"GP_S_Gen5_2"}`, ""},
		{"a size in its name", database, `{"sku": {"name": "GP_Gen5_2", "capacity": 2}}`, "{}", "azurerm_mssql_database",
			`{"location":"westeurope","name":"a","sku_name":"GP_Gen5_2"}`, ""},
		{"a tier and its DTUs", database, `{"sku": {"name": "standard", "capacity": 50}}`, "{}", "azurerm_mssql_database",
			`{"location":"westeurope","name":"a","sku_name":"S2"}`, ""},
		{"a name of no size", database, `{"sku": {"name": "BC_Gen5"}}`, "{}", "azurerm_mssql_database",
			`{"location":"westeurope","name":"a"}`, "body.sku.capacity is not stated, and the price depends on it"},
		{"a size that waits", database, `{"sku": {"name": "BC_Gen5"}}`, `{"sku": {"capacity": true}}`, "azurerm_mssql_database",
			`{"location":"westeurope","name":"a"}`, "body.sku.capacity is not known until the apply, and the price depends on it"},
		{"a size that is no number", database, `{"sku": {"name": "BC_Gen5", "capacity": []}}`, "{}", "azurerm_mssql_database",
			`{"location":"westeurope","name":"a"}`, "body.sku.capacity has a value this release does not read"},
		{"a tier before a size", postgres, `{"sku": {"name": "Standard_B2s", "tier": "burstable"}, "properties": {"storage": {"storageSizeGB": 32}, "highAvailability": {"mode": "disabled"}}}`, "{}",
			"azurerm_postgresql_flexible_server", `{"location":"westeurope","name":"a","sku_name":"B_Standard_B2s","storage_mb":32768}`, ""},
		{"a new tier", postgres, `{"sku": {"name": "Standard_B2s", "tier": "Invented"}, "properties": {"storage": {"storageSizeGB": 32}}}`, "{}",
			"azurerm_postgresql_flexible_server", `{"location":"westeurope","name":"a","storage_mb":32768}`, "body.sku.tier is Invented, which this release does not read"},
		{"a standby that waits", postgres, `{"sku": {"name": "Standard_B2s", "tier": "Burstable"}, "properties": {"storage": {"storageSizeGB": 32}}}`, `{"properties": {"highAvailability": {"mode": true}}}`,
			"azurerm_postgresql_flexible_server", `{"location":"westeurope","name":"a","sku_name":"B_Standard_B2s","storage_mb":32768}`, "body.properties.highAvailability.mode is not known until the apply, and the price depends on it"},
		{"a word for another", "Microsoft.Sql/managedInstances@2023-08-01", `{"sku": {"name": "BC_G8IM"}, "properties": {"vCores": 4, "storageSizeInGB": 32, "requestedBackupStorageRedundancy": "Invented"}}`, "{}",
			"azurerm_mssql_managed_instance", `{"location":"westeurope","name":"a","sku_name":"BC_Gen8IM","storage_size_in_gb":32,"vcores":4}`, "body.properties.requestedBackupStorageRedundancy is Invented, which this release does not read"},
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

// TestTheParentOfAParentIsRead finds the account of a container, which only
// the container's database names, whichever provider makes the database.
func TestTheParentOfAParentIsRead(t *testing.T) {
	const account, container = "Microsoft.DocumentDB/databaseAccounts@2025-10-15", "Microsoft.DocumentDB/databaseAccounts/sqlDatabases/containers@2025-10-15"
	child := func(address, attribute, refs string) string {
		return fmt.Sprintf(`{"address": %q, "expressions": {%q: {"references": [%s]}}}`, address, attribute, refs)
	}
	configuration := `{"root_module": {"resources": [
		{"address": "azapi_resource.a", "expressions": {}}, {"address": "azapi_resource.b", "expressions": {}},
		` + child("azapi_resource.db", "parent_id", `"azapi_resource.a.id", "azapi_resource.a"`) + `,
		` + child("azapi_resource.in_db", "parent_id", `"azapi_resource.db.id", "azapi_resource.db"`) + `,
		` + child("azapi_resource.in_a", "parent_id", `"azapi_resource.a.id", "azapi_resource.a"`) + `,
		` + child("azapi_resource.in_b", "parent_id", `"azapi_resource.b.id", "azapi_resource.b"`) + `]}}`
	p := azapiPlan(t, configuration,
		[4]string{"a", account, `{"properties": {"enableFreeTier": true}}`, "{}"},
		[4]string{"b", "Microsoft.Storage/storageAccounts@2024-01-01", "{}", "{}"},
		[4]string{"db", "Microsoft.DocumentDB/databaseAccounts/sqlDatabases@2025-10-15", "{}", "{}"},
		[4]string{"in_db", container, "{}", "{}"},
		[4]string{"in_a", container, "{}", "{}"},
		[4]string{"in_b", container, "{}", "{}"})
	for address, want := range map[string]bool{"in_db": true, "in_a": true, "in_b": false} {
		for _, r := range p.Resources {
			if r.Address != "azapi_resource."+address {
				continue
			}
			found, ok := p.Referenced(r, "account_name", "azurerm_cosmosdb_account")
			if free, _ := found.Get("free_tier_enabled"); ok != want || want && free.Raw != true {
				t.Errorf("the account of %s is %v, %v", address, free.Raw, ok)
			}
		}
	}
}

// TestAShareIsOfTheAccountOfItsFileService climbs from a share to the account,
// through the file service between them, whether the plan makes it or the
// share's parent_id only names it.
func TestAShareIsOfTheAccountOfItsFileService(t *testing.T) {
	const share = "Microsoft.Storage/storageAccounts/fileServices/shares@2024-01-01"
	child := func(address, parent string) string {
		return fmt.Sprintf(`{"address": "azapi_resource.%s", "expressions": {"parent_id": {"references": ["azapi_resource.%[2]s.id", "azapi_resource.%[2]s"]}}}`, address, parent)
	}
	configuration := `{"root_module": {"resources": [{"address": "azapi_resource.account", "expressions": {}}, {"address": "azapi_resource.group", "expressions": {}},
		` + child("files", "account") + `, ` + child("of_files", "files") + `, ` + child("of_account", "account") + `, ` + child("of_group", "group") + `]}}`
	p := azapiPlan(t, configuration,
		[4]string{"group", "Microsoft.Resources/resourceGroups@2024-03-01", "{}", "{}"},
		[4]string{"account", "Microsoft.Storage/storageAccounts@2024-01-01", `{"kind": "FileStorage"}`, "{}"},
		[4]string{"files", "Microsoft.Storage/storageAccounts/fileServices@2024-01-01", "{}", "{}"},
		[4]string{"of_files", share, "{}", "{}"},
		[4]string{"of_account", share, "{}", "{}"},
		[4]string{"of_group", share, "{}", "{}"})
	for address, want := range map[string]bool{"of_files": true, "of_account": true, "of_group": false} {
		for _, r := range p.Resources {
			if r.Address != "azapi_resource."+address {
				continue
			}
			account, ok := p.Referenced(r, "storage_account_id", "azurerm_storage_account")
			if kind, _ := account.Get("account_kind"); ok != want || want && kind.Raw != "FileStorage" {
				t.Errorf("the account of %s is %v, %v", address, kind.Raw, ok)
			}
		}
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
		count, known := p.Referring(p.Resources[0], "azurerm_network_interface", "ip_configuration[].gateway_load_balancer_frontend_ip_configuration_id")
		if !known || count != c.count {
			t.Errorf("%s: %d, known %v, want %d", c.name, count, known, c.count)
		}
	}
}

// TestTheRulesALoadBalancerHoldsCount counts the rules in the body of a load
// balancer beside those that are resources of their own, on each side of a
// change, and none for sure when the list waits for the apply.
func TestTheRulesALoadBalancerHoldsCount(t *testing.T) {
	const two = `{"properties": {"loadBalancingRules": [{"name": "a"}, {"name": "b"}]}}`
	for _, c := range []struct {
		name, before, after, unknown string
		was, is                      int
		known                        bool
	}{
		{"none", `{"properties": {}}`, `null`, "{}", 0, 1, true},
		{"two more", `{"properties": {"loadBalancingRules": []}}`, two, "{}", 0, 3, true},
		{"two fewer", two, `{"properties": {}}`, "{}", 2, 1, true},
		{"a list that waits", two, `{"properties": {}}`, `{"properties": {"loadBalancingRules": true}}`, 2, 0, false},
		{"rules that wait in part", two, two, `{"properties": {"loadBalancingRules": [{"id": true}, {}]}}`, 2, 3, true},
	} {
		const kind = `"type": "Microsoft.Network/loadBalancers@2024-05-01"`
		p, err := Parse([]byte(`{"format_version": "1.2", "configuration": {"root_module": {"resources": [{"address": "azapi_resource.edge", "expressions": {}},
			{"address": "azurerm_lb_rule.apart", "expressions": {"loadbalancer_id": {"references": ["azapi_resource.edge.id", "azapi_resource.edge"]}}}]}},
			"resource_changes": [{"address": "azurerm_lb_rule.apart", "mode": "managed", "type": "azurerm_lb_rule", "provider_name": "registry.terraform.io/hashicorp/azurerm",
			"change": {"actions": ["create"], "before": null, "after": {}, "after_unknown": {"loadbalancer_id": true}}}, {"address": "azapi_resource.edge", "mode": "managed", "type": "azapi_resource",
			"provider_name": "registry.terraform.io/azure/azapi", "change": {"actions": ["update"], "before": {` + kind + `, "body": ` + c.before + `},
			"after": {` + kind + `, "body": ` + c.after + `}, "after_unknown": {"body": ` + c.unknown + `}}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		edge := p.Resources[slices.IndexFunc(p.Resources, func(r Resource) bool { return r.Type == "azurerm_lb" })]
		stood, before := p.Stood(edge)
		was, wasKnown := stood.Referring(before, "azurerm_lb_rule", "loadbalancer_id")
		is, known := p.Referring(edge, "azurerm_lb_rule", "loadbalancer_id")
		if was != c.was || !wasKnown || is != c.is || known != c.known {
			t.Errorf("%s: %d before, known %v, and %d after, known %v", c.name, was, wasKnown, is, known)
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
		{AzapiAction, `"action": "listKeys", "body": {"sku": {"name": "a"}}`, "{}", "", false},
		{AzapiAction, `"action": "listKeys", "method": "PUT", "body": {"sku": {"name": "a"}}`, "{}", "body.sku.name", false},
		{AzapiAction, `"action": "failover"`, "{}", "", true},
		{AzapiAction, `"name": "a"`, `{"action": true}`, "", true},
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

// TestAnUpdateNamesEveryPropertyThatSetsAPrice names those that make up a
// SKU's name, those a load balancer holds and those azurerm has no attribute
// for.
func TestAnUpdateNamesEveryPropertyThatSetsAPrice(t *testing.T) {
	for _, c := range []struct{ kind, body, sets string }{
		{"Microsoft.Sql/servers/databases", `{"sku": {"capacity": 4}, "properties": {"useFreeLimit": true, "collation": "a"}}`, "body.sku.capacity body.properties.useFreeLimit"},
		{"Microsoft.Network/loadBalancers", `{"properties": {"outboundRules": [], "probes": []}}`, "body.properties.outboundRules"},
		{"Microsoft.DBforMySQL/flexibleServers", `{"sku": {"tier": "Burstable"}}`, "body.sku.tier"},
	} {
		p, err := Parse([]byte(`{"format_version": "1.2", "resource_changes": [{"address": "azapi_update_resource.a", "mode": "managed", "type": "azapi_update_resource",
			"provider_name": "registry.terraform.io/Azure/azapi", "change": {"actions": ["create"], "before": null,
			"after": {"type": "` + c.kind + `@2024-01-01", "body": ` + c.body + `}, "after_unknown": {}}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		if sets := strings.Join(p.Resources[0].Azure.Sets, " "); sets != c.sets {
			t.Errorf("an update of %s sets %q, want %q", c.kind, sets, c.sets)
		}
	}
}

// TestTheTypesOfAzapiAreChecked refuses a file that would read a body wrongly.
func TestTheTypesOfAzapiAreChecked(t *testing.T) {
	const head = "schema: costroid.azapi/v1\ntypes:\n  Microsoft.Network/a:\n    as: azurerm_a\n"
	const kinds = "schema: costroid.azapi/v1\ntypes:\n  Microsoft.Network/a:\n    kinds: "
	for _, c := range []struct{ file, want string }{
		{head, ""},
		{"schema: other\n", "reads costroid.azapi/v1"},
		{head + "    more: 1\n", "field more not found"},
		{strings.Replace(head, "azurerm_a", "aws_a", 1), "needs the azurerm type that makes the same thing"},
		{strings.Replace(head, "Microsoft.Network/a", "a", 1), "needs the form of a type"},
		{head + "  Microsoft.Network/A: {as: azurerm_b}\n", "is listed twice"},
		{head + "    settings: {sku: {}}\n", "needs one of from and parent"},
		{head + "    settings: {sku: {from: a, parent: true}}\n", "needs one of from and parent"},
		{head + "    settings: {account: {parent: true, of: database}, database: {parent: true}}\n", ""},
		{head + "    settings: {account: {parent: true, of: database}, database: {from: a}}\n", "account: of needs parent"},
		{head + "    settings: {account: {from: a, of: database}, database: {parent: true}}\n", "account: of needs parent"},
		{head + "    settings: {account: {parent: true, of: database}}\n", "account: of needs parent"},
		{head + "    settings: {sku: {from: a, match: '^a'}}\n", "needs an expression with one group"},
		{head + "    settings: {sku: {from: a, match: '('}}\n", "needs an expression with one group"},
		{head + "    settings: {sku: {from: a, items: {name: {}}}}\n", "sku: name needs one of from and parent"},
		{head + "    settings: {sku: {from: a, where: {b: stated}, items: {}}}\n", ""},
		{head + "    settings: {sku: {from: a, where: {b: stated}}}\n", "sku: where and by_key need items"},
		{head + "    settings: {sku: {from: a, to: [azurerm_b, azurerm_c]}, tier: {from: b, to: azurerm_b}}\n", ""},
		{head + "    kinds: [{as: azurerm_b, when: {a: stated}}]\n", "needs one of as and kinds"},
		{kinds + "[{as: azurerm_b, when: {a: stated, b: not stated, c: [d]}}, {when: {a: stated}, reason: It is not told.}]\n    else: the body tells nothing\n", ""},
		{kinds + "[{as: azurerm_b, when: {a: stated, b: stated}}]\n", "needs what a body of no kind does not tell"},
		{kinds + "[{as: azurerm_b, when: {a: stated}}]\n    else: the body tells nothing\n", "needs what a body of no kind does not tell"},
		{kinds + "[{as: azurerm_b}]\n", "a kind needs what a body states"},
		{kinds + "[{as: azurerm_b, when: {a: stated}}, {when: {b: stated}}]\n", "and a type or a reason"},
		{kinds + "[{as: b, when: {a: stated}}]\n", "needs the azurerm type that makes the same thing"},
		{kinds + "[{as: azurerm_b, when: {a: b}}]\n", "is not stated, not stated or a list of texts"},
		{head + "    unread: [{name: disks, from: disks, reason: They are not read.}, {when: {a: stated}, reason: It is not read.}]\n", ""},
		{head + "    unread: [{name: disks, from: disks}]\n", "a part that is not read needs a reason"},
		{head + "    unread: [{name: disks, reason: They are not read.}]\n", "a part that is not read needs a reason"},
		{head + "    unread: [{from: disks, reason: They are not read.}]\n", "a part that is not read needs a reason"},
		{head + "    settings: {sku: {from: a, prefix: {to: '^a'}}}\n", "needs a from"},
		{head + "    settings: {sku: {from: a, suffix: {from: b, to: '('}}}\n", "needs a from"},
		{head + "    settings: {sku: {from: a, per: -1}}\n", "need a number over 0"},
	} {
		_, err := readAzapi([]byte(c.file))
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s\n%v, want %q", c.file, err, c.want)
		}
	}
}

// TestAVirtualMachineIsOfTheSystemItsBodyTells reads the system from each
// property that tells it, and names a body that tells none.
func TestAVirtualMachineIsOfTheSystemItsBodyTells(t *testing.T) {
	const linux, windows = "azurerm_linux_virtual_machine", "azurerm_windows_virtual_machine"
	image := func(publisher string) string {
		return `{"properties": {"osProfile": {"linuxConfiguration": null}, "storageProfile": {"imageReference": {"publisher": "` + publisher + `"}}}}`
	}
	for _, c := range []struct{ body, unknown, kind, untold string }{
		{`{"properties": {"osProfile": {"windowsConfiguration": {}}}}`, "{}", windows, ""},
		{`{"properties": {"osProfile": {"linuxConfiguration": {"disablePasswordAuthentication": true}}}}`, "{}", linux, ""},
		{`{"properties": {"storageProfile": {"osDisk": {"osType": "windows"}}}}`, "{}", windows, ""},
		{`{"properties": {"storageProfile": {"osDisk": {"osType": "Linux"}}}}`, "{}", linux, ""},
		{image("microsoftwindowsserver"), "{}", windows, ""},
		{image("Canonical"), "{}", linux, ""},
		{image("cisco"), "{}", windows, "the body does not tell whether it runs Linux or Windows, and the price depends on it"},
		{image(""), `{"properties": {"storageProfile": {"osDisk": {"osType": true}}}}`, windows, "body.properties.storageProfile.osDisk.osType is not known until the apply, and the price depends on it"},
		{`{}`, `{"properties": true}`, windows, "body.properties is not known until the apply, and the price depends on it"},
	} {
		r := azapiPlan(t, "{}", [4]string{"a", "Microsoft.Compute/virtualMachines@2024-11-01", c.body, c.unknown}).Resources[0]
		if r.Type != c.kind || r.Azure.UntoldAfter != c.untold {
			t.Errorf("%s with %s waiting is a %s, %q, want %s, %q", c.body, c.unknown, r.Type, r.Azure.UntoldAfter, c.kind, c.untold)
		}
	}
}

// TestAChangeOfTheSystemIsNotCompared names a machine that was one of
// another type before the change, and compares one that was not.
func TestAChangeOfTheSystemIsNotCompared(t *testing.T) {
	for _, c := range []struct{ was, untold string }{
		{"windowsConfiguration", "the change makes it another kind of resource, and the two are not compared yet"},
		{"linuxConfiguration", ""},
	} {
		p, err := Parse([]byte(`{"format_version": "1.2", "resource_changes": [{"address": "azapi_resource.a", "mode": "managed", "type": "azapi_resource",
			"provider_name": "registry.terraform.io/azure/azapi", "change": {"actions": ["delete", "create"],
			"before": {"type": "Microsoft.Compute/virtualMachines@2024-11-01", "body": {"properties": {"osProfile": {"` + c.was + `": {}}}}},
			"after": {"type": "Microsoft.Compute/virtualMachines@2024-11-01", "body": {"properties": {"osProfile": {"linuxConfiguration": {}}}}}, "after_unknown": {}}}]}`))
		if err != nil {
			t.Fatal(err)
		}
		if of := p.Resources[0].Azure; of.UntoldBefore != c.untold || of.UntoldAfter != "" {
			t.Errorf("from %s: %q, then %q", c.was, of.UntoldBefore, of.UntoldAfter)
		}
	}
}

// TestABlockHoldsWhatItsObjectsState reads the blocks of a body: one object, a
// list of them, blocks inside, and those that wait for the apply. It reads the
// parts beside them that no attribute states.
func TestABlockHoldsWhatItsObjectsState(t *testing.T) {
	types, err := readAzapi([]byte(`schema: costroid.azapi/v1
types:
  Microsoft.Network/a:
    as: azurerm_a
    settings:
      disk:
        from: properties.disks
        items:
          size: {from: size, unset: 0}
          kind: {from: sku.name, unless: [id]}
          nic: {from: nics, items: {public: {from: public, items: {}}}}
      image: {from: image.id, or: [image.shared]}
      least: {from: least, number: true}
      plan: {from: plan, unless: [free], items: {}}
      tier: {from: tier, means: {Basic: B, Standard: S}}
    unread:
      - {name: disks, from: properties.disks, after: 1, unless: id, reason: Only the first is priced.}
      - {when: {automatic: ["true"]}, reason: An automatic one has another price.}
`))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ body, unknown, value, later, parts, untold string }{
		{`{}`, `{}`, `{"disk":[],"plan":[]}`, `{"disk":[],"plan":[]}`, "", ""},
		{`{"plan": {"name": "a"}, "image": {"shared": "s"}, "least": "3", "tier": "standard"}`, `{}`,
			`{"disk":[],"image":"s","least":3,"plan":[{}],"tier":"S"}`, `{"disk":[],"plan":[{}]}`, "", ""},
		{`{"plan": {"name": "a"}, "free": true, "tier": "Premium"}`, `{}`, `{"disk":[],"plan":[]}`, `{"disk":[],"plan":[]}`, "", "body.tier is Premium, which this release does not read"},
		{`{"least": "PT1H"}`, `{}`, `{"disk":[],"plan":[]}`, `{"disk":[],"plan":[]}`, "", "body.least is PT1H, which this release does not read"},
		{`{"properties": {"disks": [{"size": 0, "sku": {"name": "P"}}, {"size": 8, "id": "x", "sku": {"name": "P"}}]}}`, `{}`,
			`{"disk":[{"kind":"P","nic":[]},{"nic":[],"size":8}],"plan":[]}`, `{"disk":[{"nic":[]},{"nic":[]}],"plan":[]}`, "", ""},
		{`{"properties": {"disks": [{"nics": [{"public": {}}, {}]}, {}]}}`, `{"properties": {"disks": [{"size": true}, {}]}}`,
			`{"disk":[{"nic":[{"public":[{}]},{"public":[]}]},{"nic":[]}],"plan":[]}`, `{"disk":[{"nic":[{"public":[{}]},{"public":[]}],"size":true},{"nic":[]}],"plan":[]}`, "disks: Only the first is priced.", ""},
		{`{"properties": {"disks": [null, null]}}`, `{"properties": {"disks": [true, {"id": true}]}}`,
			`{"disk":[{},{"nic":[]}],"plan":[]}`, `{"disk":[true,{"nic":[]}],"plan":[]}`, "", ""},
		{`{"properties": {}}`, `{"properties": {"disks": true}}`, `{"plan":[]}`, `{"disk":true,"plan":[]}`, "disks: body.properties.disks is not known until the apply. Only the first is priced.", ""},
		{`{"automatic": true}`, `{}`, `{"disk":[],"plan":[]}`, `{"disk":[],"plan":[]}`, "", "An automatic one has another price."},
	} {
		var side [2]any
		for i, text := range []string{`{"body": ` + c.body + `}`, `{"body": ` + c.unknown + `}`} {
			decoder := json.NewDecoder(strings.NewReader(text))
			decoder.UseNumber()
			if err := decoder.Decode(&side[i]); err != nil {
				t.Fatal(err)
			}
		}
		a := Azure{later: map[string]bool{}, given: map[string]bool{}, Body: Body{at: map[string]string{}}}
		object := Object{value: side[0], unknown: side[1]}
		of := types["microsoft.network/a"]
		out, untold := a.translate(object, of)
		value, _ := json.Marshal(out.value)
		later, _ := json.Marshal(out.unknown)
		if string(value) != c.value || string(later) != c.later || untold != c.untold {
			t.Errorf("%s with %s waiting:\n%s\n%s\n%q, want\n%s\n%s\n%q", c.body, c.unknown, value, later, untold, c.value, c.later, c.untold)
		}
		var parts []string
		found, _ := of.parts(bodyOf(object))
		for _, part := range found {
			parts = append(parts, part.Name+": "+part.Reason)
		}
		if strings.Join(parts, "; ") != c.parts {
			t.Errorf("%s with %s waiting: the parts not read are %q, want %q", c.body, c.unknown, parts, c.parts)
		}
		if at := a.Property("disk[0].kind"); strings.Contains(c.body, "sku") && at != "body.properties.disks[0].sku.name" {
			t.Errorf("the kind of the first disk is at %q", at)
		}
	}
}

// TestAFlexibleScaleSetTellsItsSystem reads the kind of a scale set by its
// orchestration mode first, and gives the reason of a kind that has one.
func TestAFlexibleScaleSetTellsItsSystem(t *testing.T) {
	profile := func(inner string) string {
		return `{"properties": {"orchestrationMode": "Flexible", "virtualMachineProfile": ` + inner + `}}`
	}
	const flexible = "azurerm_orchestrated_virtual_machine_scale_set"
	for _, c := range []struct{ body, kind, untold string }{
		{profile("null"), flexible, ""},
		{profile(`{"osProfile": {"windowsConfiguration": {}}}`), flexible, ""},
		{profile(`{"storageProfile": {"osDisk": {"osType": "Linux"}}}`), flexible, ""},
		{profile(`{"storageProfile": {"osDisk": {"osType": "Windows"}}}`), flexible, "the body does not tell the system of the VMs by a linuxConfiguration or a windowsConfiguration, and the price depends on it"},
		{`{"properties": {"orchestrationMode": "Uniform", "virtualMachineProfile": {"storageProfile": {"osDisk": {"osType": "Windows"}}}}}`, "azurerm_windows_virtual_machine_scale_set", ""},
		{`{"properties": {"virtualMachineProfile": {"osProfile": {"linuxConfiguration": {}}}}}`, "azurerm_linux_virtual_machine_scale_set", ""},
	} {
		r := azapiPlan(t, "{}", [4]string{"a", "Microsoft.Compute/virtualMachineScaleSets@2024-07-01", c.body, "{}"}).Resources[0]
		if r.Type != c.kind || r.Azure.UntoldAfter != c.untold {
			t.Errorf("%s is a %s, %q, want %s, %q", c.body, r.Type, r.Azure.UntoldAfter, c.kind, c.untold)
		}
	}
}

// TestABlockTakesTheItemsThatMeetItsConditions shares one list of the body
// between two blocks, and reads a property that is false as no instance.
func TestABlockTakesTheItemsThatMeetItsConditions(t *testing.T) {
	const kind = "Microsoft.Insights/metricAlerts@2018-03-01"
	for _, c := range []struct{ name, of, body, unknown, value, later, untold string }{
		{"two kinds of threshold", kind, `{"properties": {"criteria": {"allOf": [{"criterionType": "DynamicThresholdCriterion"}, {"criterionType": "staticthresholdcriterion", "dimensions": [{}]}, {"name": "a"}]}}}`, `{}`,
			`{"criteria":[{"dimension":[{}]}],"dynamic_criteria":[{"dimension":[]}]}`, `{"criteria":[{"dimension":[{}]}],"dynamic_criteria":[{"dimension":[]}]}`, ""},
		{"a threshold that waits", kind, `{"properties": {"criteria": {"allOf": [{}]}}}`, `{"properties": {"criteria": {"allOf": [{"criterionType": true}]}}}`,
			`{"criteria":[{}],"dynamic_criteria":[{}]}`, `{"criteria":[true],"dynamic_criteria":[true]}`, ""},
		{"a query", kind, `{"properties": {"criteria": {"odata.type": "Microsoft.Azure.Monitor.PromQLCriteria"}}}`, `{}`,
			`{"criteria":[],"dynamic_criteria":[]}`, `{"criteria":[],"dynamic_criteria":[]}`, "An alert on the answer of a PromQL query is not priced yet."},
		{"criteria whose type waits", kind, `{"properties": {"criteria": {}}}`, `{"properties": {"criteria": {"odata.type": true}}}`,
			`{"criteria":[],"dynamic_criteria":[]}`, `{"criteria":[],"dynamic_criteria":[]}`, "body.properties.criteria.odata.type is not known until the apply. An alert on the answer of a PromQL query is not priced yet."},
		{"a yes and a no", "Microsoft.Insights/actionGroups@2023-01-01", `{"properties": {"webhookReceivers": [{"useAadAuth": true}, {"useAadAuth": false}, {}]}}`, `{}`,
			`{"webhook_receiver":[{"aad_auth":[{}]},{"aad_auth":[]},{"aad_auth":[]}]}`, `{"webhook_receiver":[{"aad_auth":[{}]},{"aad_auth":[]},{"aad_auth":[]}]}`, ""},
	} {
		r := azapiPlan(t, "{}", [4]string{"a", c.of, c.body, c.unknown}).Resources[0]
		written := func(side any) string {
			blocks := map[string]any{}
			attributes, _ := side.(map[string]any)
			for name, value := range attributes {
				if list, isList := value.([]any); isList && (strings.Contains(c.value, `"`+name+`"`) || len(list) > 0) {
					blocks[name] = value
				}
			}
			text, _ := json.Marshal(blocks)
			return string(text)
		}
		value, later := written(r.After.value), written(r.After.unknown)
		if value != c.value || later != c.later || r.Azure.UntoldAfter != c.untold {
			t.Errorf("%s:\n%s\n%s\n%q", c.name, value, later, r.Azure.UntoldAfter)
		}
	}
}

// TestAKindTheBodyDoesNotTellIsNamed names a type with one azurerm type and a
// body that does not say it is of that type.
func TestAKindTheBodyDoesNotTellIsNamed(t *testing.T) {
	for _, c := range []struct{ body, untold string }{
		{`{"sku": {"name": "premium_azurefrontdoor"}}`, ""},
		{`{"sku": {"name": "Standard_Microsoft"}}`, "it is a CDN profile of a SKU other than Front Door's Standard and Premium, whose price is not read yet"},
		{`{}`, "body.sku.name is not stated, and the price depends on it"},
	} {
		r := azapiPlan(t, "{}", [4]string{"a", "Microsoft.Cdn/profiles@2024-09-01", c.body, "{}"}).Resources[0]
		if r.Type != "azurerm_cdn_frontdoor_profile" || r.Azure.UntoldAfter != c.untold {
			t.Errorf("%s is a %s, %q", c.body, r.Type, r.Azure.UntoldAfter)
		}
	}
}

// TestASentenceNamesAzuresOwnNames reads what a mapping says, in azurerm's
// names, as a team that writes azapi or Bicep knows it.
func TestASentenceNamesAzuresOwnNames(t *testing.T) {
	pool := azapiPlan(t, "{}", [4]string{"pool", "Microsoft.ContainerService/managedClusters/agentPools@2025-01-01",
		`{"properties": {"enableAutoScaling": true, "minCount": 2, "vmSize": "Standard_D2s_v5"}}`, "{}"}).Resources[0]
	container := azapiPlan(t, "{}", [4]string{"events", "Microsoft.DocumentDB/databaseAccounts/sqlDatabases/containers@2024-05-15", "{}", "{}"}).Resources[0]
	disk := azapiPlan(t, "{}", [4]string{"vm", "Microsoft.Compute/virtualMachines@2024-11-01",
		`{"properties": {"osProfile": {"linuxConfiguration": {}}, "storageProfile": {"osDisk": {"diskSizeGB": 64}}}}`, "{}"}).Resources[0]
	for _, c := range []struct {
		of          Resource
		said, wants string
	}{
		{pool, "the pool scales, and is priced at min_count", "the pool scales, and is priced at body.properties.minCount"},
		{container, "geo_location[0].zone_redundant of the azurerm_cosmosdb_account that account_name refers to is not set, so geo_location[0].zone_redundant defaulted to false",
			"body.properties.locations.isZoneRedundant of the Microsoft.DocumentDB/databaseAccounts it belongs to is not set, so body.properties.locations.isZoneRedundant defaulted to false"},
		{disk, "disk_size_gb is not set in the plan", "body.properties.storageProfile.osDisk.diskSizeGB is not set in the plan"},
		{disk, "its price is that of the azurerm_managed_disk, and of the azurerm_of_no_table", "its price is that of the Microsoft.Compute/disks, and of the azurerm_of_no_table"},
		{disk, "disk_size_gb is 64, from the usage file's azurerm_linux_virtual_machine", "disk_size_gb is 64, from the usage file's azurerm_linux_virtual_machine"},
		{disk, "no_attribute of the azurerm_managed_disk that other_name refers to is not set", "no_attribute of the Microsoft.Compute/disks that other_name refers to is not set"},
	} {
		if says := c.of.Words(c.said); says != c.wants {
			t.Errorf("%q is said as\n%q, want\n%q", c.said, says, c.wants)
		}
	}
}

// TestAKeyOfTheUsageFileTellsItsType reads Azure's type at the start of an
// address, of a pattern, and of an address with the resource's group first,
// and CloudFormation's, whose addresses hold none.
func TestAKeyOfTheUsageFileTellsItsType(t *testing.T) {
	database := []string{"azurerm_mssql_database"}
	for key, want := range map[string]struct {
		name string
		as   []string
	}{
		"Microsoft.Sql/servers/databases":                {"Microsoft.Sql/servers/databases", database},
		"microsoft.sql/Servers/databases":                {"microsoft.sql/Servers/databases", database},
		"Microsoft.Sql/servers/databases.stock":          {"Microsoft.Sql/servers/databases", database},
		"Microsoft.Sql/servers/databases.*":              {"Microsoft.Sql/servers/databases", database},
		"Microsoft.Sql/servers/databases*":               {"Microsoft.Sql/servers/databases", database},
		"Microsoft.Sql/servers/databases/shop.sql/stock": {"Microsoft.Sql/servers/databases", database},
		"shop.eu/Microsoft.Sql/servers/databases/a/b":    {"Microsoft.Sql/servers/databases", database},
		"Microsoft.Compute/virtualMachines.api":          {"Microsoft.Compute/virtualMachines", []string{"azurerm_linux_virtual_machine", "azurerm_windows_virtual_machine"}},
		"Microsoft.Sql/*":                                {},
		"Microsoft.None/such":                            {},
		"azurerm_mssql_database.stock":                   {},
		`azapi_resource.db["a/b"]`:                       {},
		"":                                               {},
		"AWS::EC2::NatGateway":                           {"AWS::EC2::NatGateway", []string{"aws_nat_gateway"}},
		"aws::ec2::natgateway":                           {"aws::ec2::natgateway", []string{"aws_nat_gateway"}},
		"AWS::KMS::Key":                                  {"AWS::KMS::Key", []string{"aws_kms_external_key", "aws_kms_key"}},
		"AWS::None::Such":                                {},
		"shop/Web":                                       {},
	} {
		if name, as := WrittenType(key); name != want.name || !slices.Equal(as, want.as) {
			t.Errorf("%q is of %q, priced as %q, want %q and %q", key, name, as, want.name, want.as)
		}
	}
}
