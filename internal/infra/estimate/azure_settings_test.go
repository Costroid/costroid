package estimate

import (
	"fmt"
	"testing"
)

// TestAReservedUltraDiskIsPaidByEachVCPUOfTheSize is of the charge of Azure for
// a VM that may take an Ultra disk and has none. It goes by the vCPUs of the
// size, which its name states after the letters of its family, and after the
// hyphen where some are switched off.
func TestAReservedUltraDiskIsPaidByEachVCPUOfTheSize(t *testing.T) {
	cases := map[string]changed{}
	for size, vcpus := range map[string]int{
		"Standard_D2s_v3":          2,
		"Standard_L8s_v3":          8,
		"Standard_E64-16s_v5":      16,
		"Standard_D96s_v5":         96,
		"Standard_M128ms":          128,
		"Standard_M416-208s_v2":    208,
		"Standard_M8-2ms":          2,
		"Standard_DC4s_v3":         4,
		"Standard_NC24ads_A100_v4": 24,
		"Standard_EC128ads_v5":     128,
		"Standard_HB120rs_v3":      120,
		"Standard_HB120-16rs_v3":   16,
		"Standard_NVX8ads_v5":      8,
	} {
		for _, vm := range []struct {
			golden, address, size string
			count                 int
		}{
			{"az-red-hat-typical", "azurerm_linux_virtual_machine.web", "size", 1},
			{"az-spot-typical", "azurerm_windows_virtual_machine.desk", "size", 1},
			{"az-red-hat-typical", "azurerm_virtual_machine.legacy", "vm_size", 1},
			{"az-vmss-typical", "azurerm_linux_virtual_machine_scale_set.workers", "sku", 3},
			{"az-vmss-typical", "azurerm_windows_virtual_machine_scale_set.app", "sku", 3},
			{"az-vmss-typical", "azurerm_orchestrated_virtual_machine_scale_set.jobs", "sku_name", 2},
		} {
			cases[vm.address+" of "+size] = changed{golden: vm.golden, set: map[string]string{
				vm.address + "|additional_capabilities": `[{"ultra_ssd_enabled": true}]`,
				vm.address + "|" + vm.size:              fmt.Sprintf("%q", size),
			}, want: map[string]string{vm.address: fmt.Sprintf("ultra disk compatibility %d", vm.count*vcpus*744)}}
		}
	}
	checkChanged(t, cases)
}

// TestAScaleSetsPartsCountEachVM gives three scale sets every disk they can
// have, and an autoscale setting that keeps more VMs than the set states.
func TestAScaleSetsPartsCountEachVM(t *testing.T) {
	disk := `{"storage_account_type": "Premium_LRS", "disk_size_gb": 128, "lun": 1}`
	disks := "[" + disk + "," + disk + "," + disk + "," + disk + "]"
	set := func(address, scale, os string, minimum int) changed {
		return changed{golden: "az-spot-typical", set: map[string]string{
			address + "|priority":               `"Regular"`,
			address + "|data_disk":              disks,
			address + "|os_disk.0":              `{"storage_account_type": "Standard_LRS", "disk_size_gb": 128}`,
			address + "|source_image_reference": os,
			scale + "|profile.0.capacity.0":     fmt.Sprintf(`{"default": 9, "minimum": %d, "maximum": 12}`, minimum),
		}, usage: address + ":\n    os_disk_transactions: 250000",
			want: map[string]string{address: fmt.Sprintf("compute %d, os disk %d, os disk transactions 25, data disk 1 %[2]d, data disk 2 %[2]d, data disk 3 %[2]d, data disk 4 %[2]d", minimum*744, minimum)}}
	}
	windows := `[{"offer": "WindowsServer", "publisher": "MicrosoftWindowsServer", "sku": "2022-datacenter", "version": "latest"}]`
	ubuntu := `[{"offer": "ubuntu-24_04-lts", "publisher": "Canonical", "sku": "server", "version": "latest"}]`
	sql := `[{"offer": "sql2022-ws2022", "publisher": "MicrosoftSQLServer", "sku": "standard-gen2", "version": "latest"}]`
	cases := map[string]changed{
		"Linux":       set("azurerm_linux_virtual_machine_scale_set.workers", "azurerm_monitor_autoscale_setting.workers", ubuntu, 7),
		"Windows":     set("azurerm_windows_virtual_machine_scale_set.win", "azurerm_monitor_autoscale_setting.win", windows, 6),
		"of any kind": set("azurerm_orchestrated_virtual_machine_scale_set.mixed", "azurerm_monitor_autoscale_setting.mixed", ubuntu, 8),
		"SQL Server":  set("azurerm_windows_virtual_machine_scale_set.win", "azurerm_monitor_autoscale_setting.win", sql, 6),
	}
	// The licence of SQL Server is paid by the VM's hours, at the price of its size.
	cases["SQL Server"].want["azurerm_windows_virtual_machine_scale_set.win"] += ", sql server licence 4464"
	red := set("azurerm_linux_virtual_machine_scale_set.workers", "azurerm_monitor_autoscale_setting.workers", `[{"offer": "RHEL", "publisher": "RedHat", "sku": "9-lvm-gen2", "version": "latest"}]`, 7)
	red.want["azurerm_linux_virtual_machine_scale_set.workers"] += ", red hat licence 5208"
	cases["Red Hat"] = red
	checkChanged(t, cases)
}

// TestAzureCountsWhatASettingAsksFor is of settings that no plan of the tests
// has. The month has 744 hours and 31 days.
func TestAzureCountsWhatASettingAsksFor(t *testing.T) {
	checkChanged(t, map[string]changed{
		"a gateway's instance reserves ten units": {golden: "az-appgw-typical", set: map[string]string{
			"azurerm_application_gateway.shop|autoscale_configuration.0.min_capacity": "4",
		}, usage: "aws_x.none: {}", want: map[string]string{"azurerm_application_gateway.shop": "fixed hours 744, capacity units 29760"}},
		"and no fewer where fewer are used": {golden: "az-appgw-typical", set: map[string]string{
			"azurerm_application_gateway.shop|autoscale_configuration.0.min_capacity": "4",
		}, usage: "azurerm_application_gateway.shop:\n    capacity_units: 39", want: map[string]string{"azurerm_application_gateway.shop": "capacity units 29760"}},
		"and more where more are used": {golden: "az-appgw-typical", set: map[string]string{
			"azurerm_application_gateway.shop|autoscale_configuration.0.min_capacity": "4",
		}, usage: "azurerm_application_gateway.shop:\n    capacity_units: 41", want: map[string]string{"azurerm_application_gateway.shop": "capacity units 30504"}},
		"the first five scale units have their own price": {golden: "az-virtual-wan-typical", set: map[string]string{
			"azurerm_express_route_gateway.large|scale_units": "8",
			"azurerm_express_route_gateway.small|scale_units": "5",
		}, want: map[string]string{
			"azurerm_express_route_gateway.large": "scale units 3720, scale units past five 2232",
			"azurerm_express_route_gateway.small": "scale units 3720, scale units past five -",
		}},
		"a key kept by hardware has one version": {golden: "az-vault-typical", usage: "aws_x.none: {}",
			want: map[string]string{"azurerm_key_vault_key.disks": "hsm key 1"}},
		"a database that may pause pays what it uses": {golden: "az-sql-typical", set: map[string]string{
			"azurerm_mssql_database.orders|sku_name":                    `"GP_S_Gen5_2"`,
			"azurerm_mssql_database.orders|min_capacity":                "0.5",
			"azurerm_mssql_database.orders|zone_redundant":              "true",
			"azurerm_mssql_database.orders|auto_pause_delay_in_minutes": "null",
		}, usage: "azurerm_mssql_database.orders:\n    vcore_hours: 90", want: map[string]string{"azurerm_mssql_database.orders": "serverless compute 90, serverless zone redundancy 90"}},
		"which nobody can know from the plan": {golden: "az-sql-typical", set: map[string]string{
			"azurerm_mssql_database.orders|sku_name":                    `"GP_S_Gen5_2"`,
			"azurerm_mssql_database.orders|min_capacity":                "0.5",
			"azurerm_mssql_database.orders|zone_redundant":              "true",
			"azurerm_mssql_database.orders|auto_pause_delay_in_minutes": "null",
		}, usage: "aws_x.none: {}", want: map[string]string{"azurerm_mssql_database.orders": "serverless compute -, serverless zone redundancy -"}},
		"and one that never does pays its minimum": {golden: "az-sql-typical", set: map[string]string{
			"azurerm_mssql_database.orders|sku_name":                    `"GP_S_Gen5_4"`,
			"azurerm_mssql_database.orders|min_capacity":                "1.25",
			"azurerm_mssql_database.orders|zone_redundant":              "true",
			"azurerm_mssql_database.orders|auto_pause_delay_in_minutes": "-1",
		}, usage: "aws_x.none: {}", want: map[string]string{"azurerm_mssql_database.orders": "serverless compute 930, serverless zone redundancy 930"}},
		"a Hyperscale database has no replica unasked, and a pool has one": {golden: "az-sql-typical", set: map[string]string{
			"azurerm_mssql_database.events|sku_name":                               `"HS_Gen5_6"`,
			"azurerm_mssql_database.events|read_replica_count":                     "null",
			"azurerm_mssql_elasticpool.hyperscale|sku.0.capacity":                  "6",
			"azurerm_mssql_elasticpool.hyperscale|high_availability_replica_count": "null",
		}, want: map[string]string{
			"azurerm_mssql_database.events":        "hyperscale compute 4464",
			"azurerm_mssql_elasticpool.hyperscale": "hyperscale compute 8928, shared resource management 4464",
		}},
		"a pool's first 128 MiB/s are in its price": {golden: "az-nas", set: map[string]string{
			"azurerm_netapp_pool.baseline|custom_throughput_mibps": "200",
			"azurerm_netapp_pool.baseline|size_in_tb":              "2.5",
		}, want: map[string]string{"azurerm_netapp_pool.baseline": "throughput 53568, capacity 1904640"}},
		"a standby server has the vCores of its first": {golden: "az-databases-old-versions", set: map[string]string{
			"azurerm_postgresql_flexible_server.stock|sku_name": `"GP_Standard_D16s_v3"`,
			"azurerm_postgresql_flexible_server.stock|version":  `"16"`,
		}, want: map[string]string{"azurerm_postgresql_flexible_server.stock": "vcore compute 11904, vcore standby 11904, storage 32, standby storage 32"}},
	})
}

// TestAzureAutoscaleIsPaidFromItsLeastToWhatIsUsed gives each kind of Cosmos DB
// container autoscale of at most 4,000 RU/s. One region is charged for 400 when
// it is idle, at one and a half times the price of 100 RU/s: 4 x 1.5 x 744. The
// 1,000 it used on average add 6 x 1.5 x 744.
func TestAzureAutoscaleIsPaidFromItsLeastToWhatIsUsed(t *testing.T) {
	cases := map[string]changed{}
	for _, address := range []string{
		"azurerm_cosmosdb_cassandra_keyspace.metrics", "azurerm_cosmosdb_gremlin_database.people", "azurerm_cosmosdb_gremlin_graph.friends",
		"azurerm_cosmosdb_mongo_collection.users", "azurerm_cosmosdb_table.settings", "azurerm_cosmosdb_mongo_database.app",
	} {
		cases[address] = changed{golden: "az-cosmosdb-typical", set: map[string]string{
			address + "|throughput":                          "null",
			address + "|autoscale_settings.0.max_throughput": "4000",
		}, usage: address + ":\n    autoscale_ru_per_second: 1000", want: map[string]string{address: "region throughput 4464, region autoscale throughput 6696"}}
	}
	checkChanged(t, cases)
}

// TestAnAppServicePlanCountsItsInstances is of plans that an autoscale setting
// keeps at three instances, and of one that adds them by itself. A plan of size
// EP2 or WS2 has 2 vCPUs and 7 GB.
func TestAnAppServicePlanCountsItsInstances(t *testing.T) {
	const scaled, alone = "azurerm_service_plan.scaled", "azurerm_service_plan.functions"
	checkChanged(t, map[string]changed{
		"a plan":       {golden: "az-plan-typical", usage: "aws_x.none: {}", want: map[string]string{scaled: "instance hours 2232"}},
		"of functions": {golden: "az-plan-typical", set: map[string]string{scaled + "|sku_name": `"EP2"`}, usage: "aws_x.none: {}", want: map[string]string{scaled: "elastic premium vcpus 4464, elastic premium memory 15624"}},
		"of workflows": {golden: "az-plan-typical", set: map[string]string{scaled + "|sku_name": `"WS2"`}, usage: "aws_x.none: {}", want: map[string]string{scaled: "workflow standard vcpus 4464, workflow standard memory 15624"}},
		"alone":        {golden: "az-plan-typical", set: map[string]string{alone + "|sku_name": `"EP2"`, alone + "|worker_count": "null"}, usage: "aws_x.none: {}", want: map[string]string{alone: "elastic premium vcpus 1488, elastic premium memory 5208"}},
		"and measured": {golden: "az-plan-typical", set: map[string]string{alone + "|sku_name": `"WS1"`, alone + "|worker_count": "null"}, usage: alone + ":\n    instances: 5", want: map[string]string{alone: "workflow standard vcpus 3720, workflow standard memory 13020"}},
	})
}

// TestAzureChargesFromTheFirstUnitPastWhatIsIncluded is of what a price holds,
// and of the first that it does not.
func TestAzureChargesFromTheFirstUnitPastWhatIsIncluded(t *testing.T) {
	cases := map[string]changed{}
	for _, c := range []struct{ golden, address, usage, want string }{
		{"az-search-typical", "azurerm_search_service.main", "semantic_queries: 1000", "semantic ranker -"},
		{"az-search-typical", "azurerm_search_service.main", "semantic_queries: 1001", "semantic ranker 0.001"},
		{"az-search-typical", "azurerm_search_service.main", "semantic_queries: 3500", "semantic ranker 2.5"},
		{"az-apim-typical", "azurerm_api_management.basic_v2", "api_requests: 10000000", "basic v2 requests -"},
		{"az-apim-typical", "azurerm_api_management.basic_v2", "api_requests: 10000001", "basic v2 requests 0.0001"},
		{"az-apim-typical", "azurerm_api_management.standard_v2", "api_requests: 50000000", "standard v2 requests -"},
		{"az-apim-typical", "azurerm_api_management.standard_v2", "api_requests: 50000001", "standard v2 requests 0.0001"},
		{"az-gateway-typical", "azurerm_virtual_network_gateway.people", "p2s_connections: 128", "client connections -"},
		{"az-gateway-typical", "azurerm_virtual_network_gateway.people", "p2s_connections: 131", "client connections 2232"},
		{"az-service-bus-typical", "azurerm_servicebus_namespace.quiet", "operations: 13000000", "included operations 13, operations -"},
		{"az-service-bus-typical", "azurerm_servicebus_namespace.quiet", "operations: 13000001", "included operations 13, operations 0.000001"},
	} {
		cases[c.address+" "+c.usage] = changed{golden: c.golden, usage: c.address + ":\n    " + c.usage, want: map[string]string{c.address: c.want}}
	}
	checkChanged(t, cases)
}

// TestAClustersAddressesAreCounted gives each node of a cluster an address, and
// the cluster's way out three.
func TestAClustersAddressesAreCounted(t *testing.T) {
	const cluster = "azurerm_kubernetes_cluster.prod"
	checkChanged(t, map[string]changed{
		"a pool that scales": {golden: "az-aks-typical", set: map[string]string{
			cluster + "|default_node_pool.0.node_public_ip_enabled":                          "true",
			cluster + "|default_node_pool.0.min_count":                                       "3",
			cluster + "|network_profile.0.load_balancer_profile.0.managed_outbound_ip_count": "3",
		}, usage: "aws_x.none: {}", want: map[string]string{cluster: "default pool nodes 2232, default pool os disks 3, default pool public ips 2232, egress public ip 2232"}},
		"a pool of a size": {golden: "az-aks-typical", set: map[string]string{
			cluster + "|default_node_pool.0.node_public_ip_enabled": "true",
			cluster + "|default_node_pool.0.auto_scaling_enabled":   "false",
			cluster + "|default_node_pool.0.node_count":             "5",
			cluster + "|network_profile.0.load_balancer_profile":    "[]",
		}, usage: "aws_x.none: {}", want: map[string]string{cluster: "default pool nodes 3720, default pool os disks 5, default pool public ips 3720, egress public ip 744"}},
	})
}
