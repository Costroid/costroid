package estimate

import (
	"strings"
	"testing"
)

// partsAre prices a golden's plan with the edit and compares each part named,
// written as its quantity, unit and quality. A part wanted as "" is not there.
func partsAre(t *testing.T, golden string, edit func(change map[string]any), want map[string]string) {
	t.Helper()
	priced, _ := azureParts(t, golden, edit)
	for part, wanted := range want {
		if priced[part] != wanted {
			t.Errorf("%s: %q, want %q", part, priced[part], wanted)
		}
	}
}

// TestAnAutoscaleSettingThatIsOffSetsNoCount prices each resource that an
// autoscale setting scales at the count its own plan states, once the
// setting has enabled = false: Azure then scales nothing.
func TestAnAutoscaleSettingThatIsOffSetsNoCount(t *testing.T) {
	off := func(change map[string]any) {
		if change["type"] == "azurerm_monitor_autoscale_setting" {
			change["change"].(map[string]any)["after"].(map[string]any)["enabled"] = false
		}
	}
	for golden, want := range map[string]map[string]string{
		"az-batch": {"azurerm_virtual_machine_scale_set.scales compute": "744 Hours complete"},
		"az-messaging-typical": {
			"azurerm_signalr_service.scaled units":   "155 Days complete",
			"azurerm_web_pubsub.scaled units":        "124 Days complete",
			"azurerm_web_pubsub_socketio.race units": "186 Days complete",
		},
		"az-plan-typical": {"azurerm_service_plan.scaled instance hours": "1488 Hours complete"},
		"az-spot-typical": {
			"azurerm_linux_virtual_machine_scale_set.workers spot compute":      "2232 Hours complete",
			"azurerm_orchestrated_virtual_machine_scale_set.mixed spot compute": "2976 Hours complete",
			"azurerm_windows_virtual_machine_scale_set.win spot compute":        "1488 Hours complete",
		},
	} {
		partsAre(t, golden, off, want)
	}
}

// TestAHyperscaleDatabasePaysTodaysPriceOfItsStorage reads the storage of a
// Hyperscale database from the product of databases made since November 2023.
// The price list keeps the older product beside it, at a lower price.
func TestAHyperscaleDatabasePaysTodaysPriceOfItsStorage(t *testing.T) {
	priced, _ := azurePriced(t, "az-sql-typical", nil)
	part, ok := priced["azurerm_mssql_database.events hyperscale storage"]
	if !ok || part.UnitPrice.String() != "0.36213" {
		t.Errorf("hyperscale storage: %+v", part)
	}
}

// TestAHyperscalePoolHasOneReplicaUnlessItStatesAnother prices a Hyperscale
// elastic pool that leaves its replicas to Azure with the one Azure gives it.
func TestAHyperscalePoolHasOneReplicaUnlessItStatesAnother(t *testing.T) {
	const pool = "azurerm_mssql_elasticpool.hyperscale"
	for replicas, want := range map[any]string{nil: "5952 Hours defaulted_attribute", 0: "2976 Hours complete", 1: "5952 Hours complete"} {
		partsAre(t, "az-sql-typical", func(change map[string]any) {
			sqlEdit(pool, map[string]any{"high_availability_replica_count": replicas})(change)
			if change["address"] == pool && replicas == nil {
				change["change"].(map[string]any)["after_unknown"].(map[string]any)["high_availability_replica_count"] = true
			}
		}, map[string]string{pool + " hyperscale compute": want})
	}
}

// TestAStandbyReplicaPaysNoLicence prices a database kept as a standby
// replica: its compute and storage, and no SQL Server licence.
func TestAStandbyReplicaPaysNoLicence(t *testing.T) {
	const database = "azurerm_mssql_database.catalog"
	for kind, licence := range map[string]string{"Geo": "2976 Hours complete", "Standby": ""} {
		partsAre(t, "az-sql-typical", sqlEdit(database, map[string]any{"secondary_type": kind, "sku_name": "GP_Gen5_4", "zone_redundant": false}), map[string]string{
			database + " compute":     "744 Hours complete",
			database + " sql licence": licence,
		})
	}
}

// TestAPoolStatesItsSizeInBytes prices the storage of an elastic pool that
// states max_size_bytes, which leaves max_size_gb for Azure to answer, and
// names what an eDTU pool of such a size may owe past its included storage.
func TestAPoolStatesItsSizeInBytes(t *testing.T) {
	inBytes := func(address string, bytes int64) func(change map[string]any) {
		return func(change map[string]any) {
			sqlEdit(address, map[string]any{"max_size_bytes": bytes})(change)
			if change["address"] == address {
				delete(change["change"].(map[string]any)["after"].(map[string]any), "max_size_gb")
				change["change"].(map[string]any)["after_unknown"].(map[string]any)["max_size_gb"] = true
			}
		}
	}
	const pool, shared = "azurerm_mssql_elasticpool.single_zone", "azurerm_mssql_elasticpool.shared"
	partsAre(t, "az-sql-typical", inBytes(pool, 107374182400), map[string]string{
		pool + " storage":     "100 GB-Months complete",
		pool + " log storage": "30 GB-Months complete",
	})
	if _, left := azureParts(t, "az-sql-typical", inBytes(shared, 805306368000)); left[shared+" extra storage"] == "" {
		t.Errorf("the extra storage of an eDTU pool is not named: %v", left)
	}
}

// TestAMachineLearningClusterIsPricedInItsOwnRegion prices the nodes of a
// compute cluster that stands in another region than its workspace.
func TestAMachineLearningClusterIsPricedInItsOwnRegion(t *testing.T) {
	const cluster = "azurerm_machine_learning_compute_cluster.kept"
	priced, _ := azurePriced(t, "az-ml", sqlEdit(cluster, map[string]any{"location": "North Europe"}))
	if part := priced[cluster+" nodes"]; part.Region != "northeurope" {
		t.Errorf("nodes: %+v", part)
	}
}

// TestAPoolThatMayScaleToNoNodeIsNamed names what the nodes of a pool cost
// that scales from zero: the plan keeps none, and the pool runs what its pods
// need. A pool of no node that does not scale costs nothing.
func TestAPoolThatMayScaleToNoNodeIsNamed(t *testing.T) {
	const pool = "azurerm_kubernetes_cluster_node_pool.burst"
	priced, left := azureParts(t, "az-aks-unknowns", sqlEdit(pool, map[string]any{"min_count": 0}))
	for _, part := range []string{pool + " nodes", pool + " os disks"} {
		if priced[part] != "" || !strings.Contains(left[part], "nodes is not set in the usage file") {
			t.Errorf("%s: %q, left out %q", part, priced[part], left[part])
		}
	}
	_, left = azureParts(t, "az-aks-unknowns", sqlEdit(pool, map[string]any{"auto_scaling_enabled": false, "min_count": nil, "node_count": 0}))
	if reason := left[pool+" nodes"]; reason != "" {
		t.Errorf("a pool of no node: %q", reason)
	}
}

// TestWindowsNodesUnderHybridBenefitPayNoWindows prices the Windows nodes of a
// cluster at the price without Windows once the cluster's windows_profile
// states the customer's own licence.
func TestWindowsNodesUnderHybridBenefitPayNoWindows(t *testing.T) {
	const cluster, pool = "azurerm_kubernetes_cluster.prod", "azurerm_kubernetes_cluster_node_pool.windows"
	price := func(license, system string) string {
		priced, _ := azurePriced(t, "az-aks-typical", func(change map[string]any) {
			if license != "" {
				sqlEdit(cluster, map[string]any{"windows_profile": []any{map[string]any{"license": license}}})(change)
			}
			sqlEdit(pool, map[string]any{"os_type": system})(change)
		})
		return priced[pool+" nodes"].UnitPrice.String()
	}
	windows, linux := price("", "Windows"), price("", "Linux")
	if windows == linux || price("None", "Windows") != windows || price("Windows_Server", "Windows") != linux {
		t.Errorf("windows %s, linux %s, None %s, Windows_Server %s", windows, linux, price("None", "Windows"), price("Windows_Server", "Windows"))
	}
}

// TestAClusterWithAddressesOfThePlanGetsNoneFromAKS prices no address for the
// egress of a cluster that the plan hands two addresses, or a prefix, whose
// ids wait for the apply. They are priced where they stand.
func TestAClusterWithAddressesOfThePlanGetsNoneFromAKS(t *testing.T) {
	partsAre(t, "az-aks-egress", nil, map[string]string{
		"azurerm_kubernetes_cluster.addresses egress public ip": "",
		"azurerm_kubernetes_cluster.prefix egress public ip":    "",
		"azurerm_public_ip.egress[0] address":                   "744 Hours complete",
		"azurerm_public_ip.egress[1] address":                   "744 Hours complete",
	})
}

// TestASharedDiskPaysWhatItGivesMachinesThatOnlyRead prices the IOPS and the
// throughput of a shared Ultra Disk and Premium SSD v2: those of the machines
// that write and of those that only read, together. A v2 disk has 3,000 IOPS
// and 125 MB/s of them free.
func TestASharedDiskPaysWhatItGivesMachinesThatOnlyRead(t *testing.T) {
	const ultra, v2 = "azurerm_managed_disk.ultra", "azurerm_managed_disk.v2"
	shared := func(address string, iops, mbps int) func(change map[string]any) {
		return sqlEdit(address, map[string]any{"max_shares": 3, "disk_iops_read_write": 5000, "disk_mbps_read_write": 200, "disk_iops_read_only": iops, "disk_mbps_read_only": mbps})
	}
	partsAre(t, "az-disk-typical", shared(ultra, 20000, 800), map[string]string{
		ultra + " ultra iops":       "18600000 Hours complete",
		ultra + " ultra throughput": "744000 Hours complete",
	})
	partsAre(t, "az-disk-typical", shared(v2, 10000, 400), map[string]string{
		v2 + " premium ssd v2 iops":       "8928000 Hours complete",
		v2 + " premium ssd v2 throughput": "353400 Hours complete",
	})
	partsAre(t, "az-disk-typical", sqlEdit(ultra, map[string]any{"max_shares": 1, "disk_iops_read_write": 5000, "disk_iops_read_only": 0}), map[string]string{
		ultra + " ultra iops": "3720000 Hours complete",
	})
	for address, named := range map[string]bool{ultra: false, v2: false, "azurerm_managed_disk.database": true} {
		_, left := azureParts(t, "az-disk-typical", sqlEdit(address, map[string]any{"max_shares": 2}))
		if (left[address+" shared disk mounts"] != "") != named {
			t.Errorf("%s: mounts named %q", address, left[address+" shared disk mounts"])
		}
	}
}

// TestAProvisionedV2ShareIsNotPaidByUse leaves a share of a provisioned v2
// account out whole: it pays for what the account sets aside, whatever the
// usage file says it holds.
func TestAProvisionedV2ShareIsNotPaidByUse(t *testing.T) {
	const share = "azurerm_storage_share.team"
	priced, _ := azureParts(t, "az-storage-typical", nil)
	if priced[share+" capacity"] == "" {
		t.Fatal("the golden's share has no capacity to leave out")
	}
	priced, left := azureParts(t, "az-storage-typical", sqlEdit("azurerm_storage_account.media", map[string]any{"account_kind": "FileStorage", "provisioned_billing_model_version": "V2"}))
	for part := range priced {
		if strings.HasPrefix(part, share+" ") {
			t.Errorf("%s: %s", part, priced[part])
		}
	}
	for part := range left {
		if strings.HasPrefix(part, share+" ") && part != share+" provisioned v2 share" && part != share+" geo replication data transfer" {
			t.Errorf("%s is named: %s", part, left[part])
		}
	}
}

// TestAnOSDiskMadeBesideItsVMIsPricedOnce prices the OS disk of a VM that
// starts from an azurerm_managed_disk on that disk alone, though the VM
// states its type and its size again.
func TestAnOSDiskMadeBesideItsVMIsPricedOnce(t *testing.T) {
	partsAre(t, "az-vm-os-disks", nil, map[string]string{
		"azurerm_linux_virtual_machine.restored os disk": "",
		"azurerm_virtual_machine.restored os disk":       "",
		"azurerm_managed_disk.restored[0] disk":          "1 Months complete",
		"azurerm_managed_disk.restored[1] disk":          "1 Months complete",
	})
}

// TestTheEncryptionOfAConfidentialDiskIsNamed names the charge for the
// encryption of a disk by a confidential VM, on the disk, on a VM and on a
// scale set.
func TestTheEncryptionOfAConfidentialDiskIsNamed(t *testing.T) {
	encrypted := func(change map[string]any) {
		after, _ := change["change"].(map[string]any)["after"].(map[string]any)
		switch change["type"] {
		case "azurerm_managed_disk":
			after["security_type"] = "ConfidentialVM_DiskEncryptedWithPlatformKey"
		case "azurerm_linux_virtual_machine", "azurerm_linux_virtual_machine_scale_set", "azurerm_windows_virtual_machine", "azurerm_windows_virtual_machine_scale_set":
			after["os_disk"].([]any)[0].(map[string]any)["security_encryption_type"] = "DiskWithVMGuestState"
		}
	}
	for golden, address := range map[string]string{
		"az-disk-typical": "azurerm_managed_disk.database",
		"az-vm-typical":   "azurerm_linux_virtual_machine.api",
		"az-vmss-typical": "azurerm_linux_virtual_machine_scale_set.workers",
		"az-spot-typical": "azurerm_windows_virtual_machine_scale_set.win",
	} {
		_, before := azureParts(t, golden, nil)
		_, left := azureParts(t, golden, encrypted)
		if part := address + " confidential disk encryption"; before[part] != "" || !strings.Contains(left[part], "by the provisioned GiB") {
			t.Errorf("%s: %q, and %q unencrypted", part, left[part], before[part])
		}
	}
}

// TestAHubOfNoVirtualWANIsARouteServer prices a hub that states no virtual
// WAN as the route server it is, and as no hub.
func TestAHubOfNoVirtualWANIsARouteServer(t *testing.T) {
	priced, left := azurePriced(t, "az-route-server-hub", nil)
	const hub = "azurerm_virtual_hub.server"
	server, ok := priced[hub+" route server"]
	if !ok || server.Quantity.String() != "744" || server.Service != "Azure Route Server" || server.Region != "Global" {
		t.Errorf("route server: %+v", server)
	}
	if part, ok := priced[hub+" hub"]; ok {
		t.Errorf("hub: %+v", part)
	}
	if left[hub+" data processed"] != "" {
		t.Errorf("a route server has the data of a hub: %v", left)
	}
}

// TestTheLargestZoneRedundantGatewaysPayTheirConnections prices the tunnels
// past ten and the client connections past 128 of the two SKUs under which
// the price list states neither, from the SKU without zones.
func TestTheLargestZoneRedundantGatewaysPayTheirConnections(t *testing.T) {
	for _, sku := range []string{"VpnGw4AZ", "VpnGw5AZ"} {
		partsAre(t, "az-gateway-typical", func(change map[string]any) {
			sqlEdit("azurerm_virtual_network_gateway.branches", map[string]any{"sku": sku})(change)
			sqlEdit("azurerm_virtual_network_gateway.people", map[string]any{"sku": sku})(change)
		}, map[string]string{
			"azurerm_virtual_network_gateway.branches tunnels past ten": "744 Hours complete",
			"azurerm_virtual_network_gateway.people client connections": "744 Hours assumed_usage",
		})
	}
}

// TestAWAFGatewaySaysWhatDDoSProtectionTakesOff notes on a WAF gateway, and on
// no other, that Azure charges it less in a network with DDoS protection.
func TestAWAFGatewaySaysWhatDDoSProtectionTakesOff(t *testing.T) {
	for sku, noted := range map[string]bool{"Standard_v2": false, "WAF_v2": true} {
		_, left := azureParts(t, "az-appgw-typical", func(change map[string]any) {
			if change["type"] == "azurerm_application_gateway" {
				change["change"].(map[string]any)["after"].(map[string]any)["sku"].([]any)[0].(map[string]any)["name"] = sku
			}
		})
		found := false
		for part, reason := range left {
			found = found || strings.HasSuffix(part, " ddos protected network") && strings.Contains(reason, "at the lower rate")
		}
		if found != noted {
			t.Errorf("%s: noted %v: %v", sku, found, left)
		}
	}
}

// TestAWorkspaceOfAClusterPaysForWhatItKeeps prices the data that a workspace
// joined to a dedicated cluster keeps, and none of what it takes in, which
// the cluster pays for.
func TestAWorkspaceOfAClusterPaysForWhatItKeeps(t *testing.T) {
	seen := false
	parts, left := azureParts(t, "az-logs-typical", nil)
	for part := range parts {
		address, found := strings.CutSuffix(part, " data retained")
		if !found || !strings.HasPrefix(address, "azurerm_log_analytics_workspace.") {
			continue
		}
		seen = true
		partsAre(t, "az-logs-typical", sqlEdit(address, map[string]any{"sku": "LACluster"}), map[string]string{
			part:                       parts[part],
			address + " data ingested": "",
			address + " commitment":    "",
		})
	}
	if !seen {
		t.Errorf("no workspace of the golden keeps data: %v, left out %v", parts, left)
	}
}

// TestAWorkspaceThatALinkedServiceNamesSaysWhoPays says on a workspace that a
// linked service may move what it takes in to the bill of a cluster.
func TestAWorkspaceThatALinkedServiceNamesSaysWhoPays(t *testing.T) {
	_, left := azureParts(t, "az-logs-cluster", nil)
	if reason := left["azurerm_log_analytics_workspace.linked linked cluster"]; !strings.Contains(reason, "on the cluster alone") {
		t.Errorf("linked: %v", left)
	}
	if reason := left["azurerm_log_analytics_workspace.alone linked cluster"]; reason != "" {
		t.Errorf("alone: %s", reason)
	}
}

// TestAMetricRuleOnGroupsCountsNoResource asks the usage file for the time
// series of a rule that watches two resource groups: the plan does not say
// how many resources stand in them.
func TestAMetricRuleOnGroupsCountsNoResource(t *testing.T) {
	const rule, group = "azurerm_monitor_metric_alert.learned", "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/"
	priced, left := azureParts(t, "az-alerts-typical", sqlEdit(rule, map[string]any{"scopes": []any{group + "a", group + "b"}}))
	for _, part := range []string{rule + " metric time series", rule + " dynamic thresholds"} {
		if priced[part] != "" || !strings.Contains(left[part], "time_series is not set") {
			t.Errorf("%s: %q, left out %q", part, priced[part], left[part])
		}
	}
}

// TestAPlanWithZoneBalancingRunsTwoInstances charges for the two instances
// that Azure keeps at least, whatever count the plan states below that.
func TestAPlanWithZoneBalancingRunsTwoInstances(t *testing.T) {
	const site, orders, app = "azurerm_service_plan.site", "azurerm_service_plan.orders", "azurerm_function_app_flex_consumption.orders"
	for _, workers := range []any{nil, 1, 3} {
		want := "1488 Hours complete"
		if workers == 3 {
			want = "2232 Hours complete"
		}
		partsAre(t, "az-functions-typical", sqlEdit(site, map[string]any{"sku_name": "P1v3", "zone_balancing_enabled": true, "worker_count": workers}),
			map[string]string{site + " instance hours": want})
	}
	priced, left := azureParts(t, "az-functions-typical", sqlEdit(orders, map[string]any{"zone_balancing_enabled": true}))
	// The plan states two instances for one group and one for the other.
	if got := priced[app+" always ready instances"]; got != "42854400 GB-Seconds complete" {
		t.Errorf("two groups of two instances: %q", got)
	}
	if part := app + " instances of zone redundancy"; !strings.Contains(left[part], "two always ready instances") {
		t.Errorf("%s: %q", part, left[part])
	}
}

// TestWhatASwitchAddsToABillIsNamed names the charges that one attribute
// turns on beside those of the resource.
func TestWhatASwitchAddsToABillIsNamed(t *testing.T) {
	for _, c := range []struct {
		golden, address, part, says string
		set                         map[string]any
		named                       bool
	}{
		{"az-firewall-typical", "azurerm_firewall_policy.branch", "policy analytics", "by the hour for each policy", map[string]any{"insights": []any{map[string]any{"enabled": true}}}, true},
		{"az-firewall-typical", "azurerm_firewall_policy.branch", "policy analytics", "", map[string]any{"insights": []any{map[string]any{"enabled": false}}}, false},
		{"az-mysql-typical", "azurerm_mysql_flexible_server.shop", "accelerated logs", "General Purpose", map[string]any{"storage": []any{map[string]any{"log_on_disk_enabled": true, "size_gb": 64}}}, true},
		{"az-mysql-typical", "azurerm_mysql_flexible_server.shop", "accelerated logs", "", map[string]any{"sku_name": "MO_Standard_E2ds_v4", "storage": []any{map[string]any{"log_on_disk_enabled": true, "size_gb": 64}}}, false},
		{"az-fabric", "azurerm_fabric_capacity.main", "compute on demand", "charged on demand", map[string]any{"sku": []any{map[string]any{"name": "F0", "tier": "Fabric"}}}, true},
	} {
		_, left := azureParts(t, c.golden, sqlEdit(c.address, c.set))
		if got := left[c.address+" "+c.part]; (got != "") != c.named || !strings.Contains(got, c.says) {
			t.Errorf("%s with %v: %q", c.address, c.set, got)
		}
	}
}

// TestAnAutoscaleSettingSetsTheUnitsOfAnIntegrationService counts the units
// a setting keeps at least. It moves an API Management instance in its main
// location alone.
func TestAnAutoscaleSettingSetsTheUnitsOfAnIntegrationService(t *testing.T) {
	const bus, api = "azurerm_servicebus_namespace.", "azurerm_api_management."
	partsAre(t, "az-integration-scaled", nil, map[string]string{
		bus + "payments messaging units": "2976 Hours defaulted_attribute",
		bus + "orders messaging units":   "2232 Hours assumed_usage",
		api + "main units":               "744 Hours complete",
		api + "main further units":       "1488 Hours defaulted_attribute",
		api + "main region":              "1488 Hours complete",
		api + "standard units":           "1488 Hours defaulted_attribute",
	})
}

// TestADatabricksWorkspaceNamesTheGatewayAzureMakes names the NAT gateway of
// a workspace that brings no network of its own and keeps its nodes private.
func TestADatabricksWorkspaceNamesTheGatewayAzureMakes(t *testing.T) {
	const workspace = "azurerm_databricks_workspace.premium"
	network := "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/a/providers/Microsoft.Network/virtualNetworks/own"
	for _, c := range []struct {
		parameters any
		named      bool
	}{
		{nil, true},
		{[]any{map[string]any{"no_public_ip": true}}, true},
		{[]any{map[string]any{"no_public_ip": false}}, false},
		{[]any{map[string]any{"no_public_ip": true, "virtual_network_id": network}}, false},
	} {
		_, left := azureParts(t, "az-databricks", sqlEdit(workspace, map[string]any{"custom_parameters": c.parameters}))
		if got := left[workspace+" nat gateway of the workspace"]; strings.Contains(got, "NAT gateway and its public address") != c.named {
			t.Errorf("%v: %q", c.parameters, got)
		}
	}
}

// TestAStandardDatabricksWorkspaceSaysThatTheTierHasEnded puts the end of the
// tier beside prices that Azure's list still holds.
func TestAStandardDatabricksWorkspaceSaysThatTheTierHasEnded(t *testing.T) {
	const workspace = "azurerm_databricks_workspace."
	_, left := azureParts(t, "az-databricks", nil)
	if got := left[workspace+"standard standard tier"]; !strings.Contains(got, "has to be Premium since 2026-04-01") {
		t.Errorf("standard: %q", got)
	}
	if got := left[workspace+"premium standard tier"]; got != "" {
		t.Errorf("premium: %q", got)
	}
}

// TestTheLastTierOfAnAzurePriceHasNoEnd prices 100 TB where the price list has
// one price for the first GB on, and not the lower one of other regions past 50
// TB: 102,400 GB at 0.0713 are 7,301.12.
func TestTheLastTierOfAnAzurePriceHasNoEnd(t *testing.T) {
	const account = "azurerm_storage_account.data"
	priced, left := azurePriced(t, "az-storage-flat-price", nil)
	for _, part := range []string{"capacity", "capacity next 450 tb"} {
		if got := priced[account+" "+part]; got.Quantity.String() != "51200" || got.UnitPrice.String() != "0.0713" || got.Cost.String() != "3650.56" {
			t.Errorf("%s: %+v, %q", part, got, left[account+" "+part])
		}
	}
	// Another region's price has an end, and its next one starts there.
	priced, _ = azurePriced(t, "az-storage-flat-price", func(change map[string]any) {
		change["change"].(map[string]any)["after"].(map[string]any)["location"] = "westeurope"
	})
	for part, price := range map[string]string{"capacity": "0.06768", "capacity next 450 tb": "0.0649728"} {
		if got := priced[account+" "+part]; got.Quantity.String() != "51200" || got.UnitPrice.String() != price {
			t.Errorf("in West Europe, %s: %+v", part, got)
		}
	}
}

// TestAServerlessDatabaseIsBilledForItsLeastMemory prices a serverless
// database of half a vCore at least that never pauses. Azure bills the memory
// it keeps at 3 GB a vCore where that is more.
func TestAServerlessDatabaseIsBilledForItsLeastMemory(t *testing.T) {
	const database = "azurerm_mssql_database.reports"
	for _, c := range []struct {
		sku   string
		least any
		want  string
	}{
		{"GP_S_Gen5_1", 0.5, "500.96"}, // 2.02 / 3 vCores x 744 hours
		{"GP_S_Gen5_2", 0.5, "508.4"},  // 2.05 / 3
		{"GP_S_Gen5_4", 0.5, "520.8"},  // 2.1 / 3
		{"GP_S_Gen5_2", 0.75, "558"},   // the 2.25 GB of 0.75 vCores
		{"GP_S_Gen5_8", 1, "744"},
	} {
		priced, left := azurePriced(t, "az-sql-typical", sqlEdit(database, map[string]any{"sku_name": c.sku, "min_capacity": c.least, "auto_pause_delay_in_minutes": -1}))
		if got := priced[database+" serverless compute"]; got.Quantity.String() != c.want {
			t.Errorf("%s of %v vCores at least: %s hours, want %s: %q", c.sku, c.least, got.Quantity, c.want, left[database+" serverless compute"])
		}
	}
}

// TestThePlanOfAPortHoldsTheDataOfItsCircuits prices a metered circuit on a
// port of ExpressRoute Direct under each plan of the port. The fee of the
// Unlimited Data plan holds the data, and the metered one's does not.
func TestThePlanOfAPortHoldsTheDataOfItsCircuits(t *testing.T) {
	const circuit = "azurerm_express_route_circuit.carried"
	for plan, want := range map[string]string{"UnlimitedData": "", "MeteredData": "9000 GB assumed_usage"} {
		partsAre(t, "az-expressroute-typical", func(change map[string]any) {
			if change["address"] == "azurerm_express_route_port.unlimited" {
				change["change"].(map[string]any)["after"].(map[string]any)["billing_type"] = plan
			}
		}, map[string]string{circuit + " data out": want})
	}
}

// TestARuleOfABalancerElsewhereCountsForNoneOfThePlan prices a load balancer
// beside rules of two others, whose ids a variable and a local value hold. A
// rule whose id has the name of the plan's own may be one of its rules.
func TestARuleOfABalancerElsewhereCountsForNoneOfThePlan(t *testing.T) {
	const balancer = "azurerm_lb.web rules"
	priced, left := azurePriced(t, "az-lb-elsewhere", nil)
	if got := priced[balancer]; got.Quantity.String() != "744" || got.Quality.String() != "complete" {
		t.Errorf("%+v, %q", got, left[balancer])
	}
	priced, left = azurePriced(t, "az-lb-elsewhere", func(change map[string]any) {
		if change["address"] == "azurerm_lb_rule.shared" {
			change["change"].(map[string]any)["after"].(map[string]any)["loadbalancer_id"] = whatIfGroup + "/providers/Microsoft.Network/loadBalancers/web"
		}
	})
	if got, ok := priced[balancer]; ok || left[balancer] == "" {
		t.Errorf("with a rule that may be of it: %+v, %q", got, left[balancer])
	}
}

// TestAnElasticPremiumPlanBillsWhatItsAppsKeepReady prices plans of EP2, of 2
// vCPUs and 7 GiB an instance, whose apps keep instances ready: the most that
// one of them asks for, or the plan's own count where that is more.
func TestAnElasticPremiumPlanBillsWhatItsAppsKeepReady(t *testing.T) {
	partsAre(t, "az-functions-ready", nil, map[string]string{
		"azurerm_service_plan.orders elastic premium vcpus":  "7440 Hours defaulted_attribute",      // 5 x 2 x 744
		"azurerm_service_plan.orders elastic premium memory": "26040 GiB-Hours defaulted_attribute", // 5 x 7 x 744
		"azurerm_service_plan.mail elastic premium vcpus":    "4464 Hours defaulted_attribute",      // 3 x 2 x 744
	})
	partsAre(t, "az-azapi-prescaled", nil, map[string]string{
		"azapi_resource.functions elastic premium vcpus": "7440 Hours defaulted_attribute",
	})
}

// TestAPrescaledFirewallPaysForItsInstancesPastTwo prices firewalls that keep
// ten, three and two instances: eight and one are charged by the hour.
func TestAPrescaledFirewallPaysForItsInstancesPastTwo(t *testing.T) {
	partsAre(t, "az-azapi-prescaled", nil, map[string]string{
		"azapi_resource.edge capacity units":  "5952 Hours complete", // 8 x 744
		"azapi_resource.hub capacity units":   "744 Hours complete",
		"azapi_resource.least capacity units": "",
	})
	_, left := azurePriced(t, "az-azapi-prescaled", nil)
	for firewall, grows := range map[string]bool{"edge": true, "hub": false, "least": true} {
		if _, named := left["azapi_resource."+firewall+" capacity units past the least"]; named != grows {
			t.Errorf("%s: the instances its load adds are named: %v, want %v", firewall, named, grows)
		}
	}
}
