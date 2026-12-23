package estimate

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// azureParts answers the parts priced after the change of each resource of
// a golden, by address and component, as quantity, unit and quality, and
// the parts left out, by address and component, as their reason.
func azureParts(t *testing.T, golden string, edit func(change map[string]any)) (map[string]string, map[string]string) {
	t.Helper()
	parts, left := azurePriced(t, golden, edit)
	priced := map[string]string{}
	for key, part := range parts {
		priced[key] = part.Quantity.String() + " " + part.Unit + " " + part.Quality.String()
	}
	return priced, left
}

// azurePriced answers the parts priced after the change of each resource of
// a golden, by address and component, and the parts left out, by address
// and component, as their reason.
func azurePriced(t *testing.T, golden string, edit func(change map[string]any)) (map[string]Priced, map[string]string) {
	t.Helper()
	f := newFixture(t)
	dir := filepath.Join("testdata", "plans", golden)
	data := readPlan(t, dir)
	if edit != nil {
		doc := readDocument(t, dir)
		changes := doc.changes()
		for _, change := range changes {
			edit(change)
		}
		data = doc.with(changes)
	}
	file := usageOf(t, dir)
	if file == nil {
		file = &usage.File{}
	}
	result := estimateOf(t, f, data, file)
	priced, left := map[string]Priced{}, map[string]string{}
	for _, resource := range result.Resources {
		for _, part := range resource.After {
			priced[resource.Address+" "+part.Component] = part
		}
		for _, part := range resource.LeftOut {
			left[resource.Address+" "+part.Component] = part.Reason
		}
	}
	return priced, left
}

// TestAnAKSClusterPaysForItsEgressAddressesAndItsNodesManagedOSDisks prices
// what AKS creates that the plan does not hold: the public IPs of the
// cluster's egress, two as the plan sets, and a managed OS disk for each
// node, sized by the node size's vCPUs unless the plan sets a size, both at
// defaulted_attribute. An ephemeral disk and a size that cannot use Premium
// SSD are named. The first five rules of the egress load balancer are priced,
// and those past them from the usage file.
func TestAnAKSClusterPaysForItsEgressAddressesAndItsNodesManagedOSDisks(t *testing.T) {
	priced, left := azureParts(t, "az-aks-typical", nil)
	for key, want := range map[string]string{
		"azurerm_kubernetes_cluster.prod egress public ip":              "1488 Hours defaulted_attribute",
		"azurerm_kubernetes_cluster.prod default pool os disks":         "4 Months defaulted_attribute",
		"azurerm_kubernetes_cluster_node_pool.memory os disks":          "1 Months defaulted_attribute",
		"azurerm_kubernetes_cluster_node_pool.windows os disks":         "2 Months defaulted_attribute",
		"azurerm_kubernetes_cluster.lts egress public ip":               "744 Hours defaulted_attribute",
		"azurerm_kubernetes_cluster.prod load balancer rules":           "744 Hours complete",
		"azurerm_kubernetes_cluster.prod load balancer rules past five": "2232 Hours assumed_usage",
		"azurerm_kubernetes_cluster_node_pool.local os disks":           "",
		"azurerm_kubernetes_cluster_node_pool.plain os disks":           "",
		"azurerm_kubernetes_cluster_node_pool.local ephemeral os disks": "",
	} {
		if got := priced[key]; got != want {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
	for _, key := range []string{
		"azurerm_kubernetes_cluster_node_pool.local ephemeral os disks",
		"azurerm_kubernetes_cluster_node_pool.plain os disks",
	} {
		if left[key] == "" {
			t.Errorf("%s is not named", key)
		}
	}
}

// TestAnAKSNodesOSDiskTierFollowsItsSize prices the default OS disk of a
// node of 2 vCPUs as a P10 of 128 GiB, and one the plan sets at 300 GiB as
// the P20 it rounds up to.
func TestAnAKSNodesOSDiskTierFollowsItsSize(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join("testdata", "plans", "az-aks-typical")
	result := estimateOf(t, f, readPlan(t, dir), usageOf(t, dir))
	want := map[string]string{
		"azurerm_kubernetes_cluster.lts default pool os disks": "/P10 LRS Disk/",
		"azurerm_kubernetes_cluster_node_pool.memory os disks": "/P20 LRS Disk/",
	}
	for _, resource := range result.Resources {
		for _, part := range resource.After {
			if meter, ok := want[resource.Address+" "+part.Component]; ok {
				if !strings.Contains(part.SkuPriceID, meter) {
					t.Errorf("%s %s is priced from %s, want %s", resource.Address, part.Component, part.SkuPriceID, meter)
				}
				delete(want, resource.Address+" "+part.Component)
			}
		}
	}
	if len(want) > 0 {
		t.Errorf("not priced: %v", want)
	}
}

// TestAHighAvailabilityServerPaysTwiceAndItsReservedIOPS prices a
// PostgreSQL standby's compute and storage as the server's own, and a MySQL
// server's 72 reserved IOPS when it has configured IOPS; with autoscale IOPS
// they are named instead. A geo-redundant backup pays its copy at the
// locally redundant price.
func TestAHighAvailabilityServerPaysTwiceAndItsReservedIOPS(t *testing.T) {
	priced, _ := azureParts(t, "az-postgres-unknowns", nil)
	for standby, own := range map[string]string{"standby": "compute", "standby storage": "storage"} {
		got, want := priced["azurerm_postgresql_flexible_server.ha "+standby], priced["azurerm_postgresql_flexible_server.ha "+own]
		if got == "" || got != want {
			t.Errorf("%s: %q, want the server's own %q", standby, got, want)
		}
	}
	priced, left := azureParts(t, "az-mysql-typical", nil)
	if got := priced["azurerm_mysql_flexible_server.shop high availability iops"]; got != "72 IOPS-Months complete" {
		t.Errorf("reserved IOPS: %q", got)
	}
	if got, want := priced["azurerm_mysql_flexible_server.cache geo redundant backup copy"], priced["azurerm_mysql_flexible_server.cache backup storage"]; got == "" || got != want {
		t.Errorf("geo-redundant copy: %q, want %q", got, want)
	}
	if left["azurerm_mysql_flexible_server.shop high availability iops"] != "" {
		t.Error("reserved IOPS both priced and named")
	}
	priced, left = azureParts(t, "az-mysql-typical", func(change map[string]any) {
		if change["address"] == "azurerm_mysql_flexible_server.shop" {
			after := change["change"].(map[string]any)["after"].(map[string]any)
			storage := after["storage"].([]any)[0].(map[string]any)
			storage["io_scaling_enabled"], storage["iops"] = true, nil
		}
	})
	if priced["azurerm_mysql_flexible_server.shop high availability iops"] != "" || left["azurerm_mysql_flexible_server.shop high availability iops"] == "" {
		t.Errorf("with autoscale IOPS the reserved IOPS are %q, named %q", priced["azurerm_mysql_flexible_server.shop high availability iops"], left["azurerm_mysql_flexible_server.shop high availability iops"])
	}
}

// TestAPaidImageIsPricedAndAClientLicenceIsTheLinuxPrice prices Red Hat's
// licence beside a VM of its image, and not beside the same image on the
// customer's own subscription or beside Ubuntu, and names the software charge
// of none of them; a Windows 11 VM with the customer's own licence pays what
// the same size pays without Windows.
func TestAPaidImageIsPricedAndAClientLicenceIsTheLinuxPrice(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join("testdata", "plans", "az-vm-typical")
	result := estimateOf(t, f, readPlan(t, dir), usageOf(t, dir))
	named, prices := map[string]bool{}, map[string]string{}
	for _, resource := range result.Resources {
		for _, part := range resource.LeftOut {
			named[resource.Address+" "+part.Component] = true
		}
		for _, part := range resource.After {
			prices[resource.Address+" "+part.Component] = part.SkuPriceID
		}
	}
	for vm, want := range map[string]bool{"rhel": true, "rhel_byos": false, "api": false} {
		vm = "azurerm_linux_virtual_machine." + vm
		if licensed := prices[vm+" red hat licence"] != ""; licensed != want {
			t.Errorf("%s pays for a licence %t, want %t", vm, licensed, want)
		}
		if named[vm+" image software"] {
			t.Errorf("%s has its image's software named", vm)
		}
	}
	if desktop, linux := prices["azurerm_windows_virtual_machine.desktop compute"], prices["azurerm_linux_virtual_machine.rhel compute"]; desktop == "" || desktop != linux {
		t.Errorf("Windows_Client is priced from %q, want the Linux price %q", desktop, linux)
	}
}

// TestAPremiumSSDv2DiskThePlanLeavesToAzureSaysItIsAtTheBaseline prices the
// capacity of a disk whose IOPS and throughput the plan leaves to Azure at
// defaulted_attribute, and prices no performance above the free baseline.
func TestAPremiumSSDv2DiskThePlanLeavesToAzureSaysItIsAtTheBaseline(t *testing.T) {
	priced, left := azureParts(t, "az-disk-unknowns", nil)
	if got := priced["azurerm_managed_disk.defaults premium ssd v2 capacity"]; !strings.HasSuffix(got, " defaulted_attribute") {
		t.Errorf("capacity: %q", got)
	}
	for _, component := range []string{"premium ssd v2 iops", "premium ssd v2 throughput"} {
		if priced["azurerm_managed_disk.defaults "+component] != "" || left["azurerm_managed_disk.defaults "+component] != "" {
			t.Errorf("%s of a disk at the baseline is priced or named", component)
		}
	}
}

// TestAMySQLServerPaysEachVCoreOfItsSize prices a General Purpose or
// Business Critical server as its size's vCores times its series' price per
// vCore, twice with high availability, and names Memory Optimized Edsv5,
// whose calculator price equals neither the price list's per-size nor its
// per-vCore price, even with a price per vCore in the bundle.
func TestAMySQLServerPaysEachVCoreOfItsSize(t *testing.T) {
	const generalPurpose, memoryOptimized, dadsv5 = "0.15696", "0.21456", "0.15312"
	for sku, want := range map[string]string{
		"GP_Standard_D2ds_v4":  "2976 Hours complete at " + generalPurpose,
		"GP_Standard_D16ds_v4": "23808 Hours complete at " + generalPurpose,
		"MO_Standard_E4ds_v4":  "5952 Hours complete at " + memoryOptimized,
		"GP_Standard_D4ads_v5": "5952 Hours complete at " + dadsv5,
		"MO_Standard_E2ds_v5":  "",
	} {
		priced, left := azurePriced(t, "az-mysql-typical", func(change map[string]any) {
			if change["address"] == "azurerm_mysql_flexible_server.shop" {
				change["change"].(map[string]any)["after"].(map[string]any)["sku_name"] = sku
			}
		})
		key := "azurerm_mysql_flexible_server.shop vcore compute"
		got := ""
		if part, ok := priced[key]; ok {
			got = part.Quantity.String() + " " + part.Unit + " " + part.Quality.String() + " at " + part.UnitPrice.String()
		}
		if got != want {
			t.Errorf("%s: %q, want %q", sku, got, want)
		}
		if want == "" && !strings.Contains(left["azurerm_mysql_flexible_server.shop memory optimized edsv5"], "equals neither") {
			t.Errorf("%s: named %q", sku, left["azurerm_mysql_flexible_server.shop memory optimized edsv5"])
		}
		if _, ok := priced["azurerm_mysql_flexible_server.shop compute"]; ok || left["azurerm_mysql_flexible_server.shop compute"] != "" {
			t.Errorf("%s: the Burstable part is priced or named: %q", sku, left["azurerm_mysql_flexible_server.shop compute"])
		}
	}
}

// TestAConfidentialPostgreSQLServerIsNamed names a server of a DC or EC
// confidential computing series and prices neither its compute nor its
// standby, even with a per-server price in the bundle: the calculator's
// price for these series equals neither the price list's per-size nor its
// per-vCore price.
func TestAConfidentialPostgreSQLServerIsNamed(t *testing.T) {
	for _, sku := range []string{"GP_Standard_DC2ads_v5", "MO_Standard_EC4ads_v5"} {
		priced, left := azurePriced(t, "az-postgres-typical", func(change map[string]any) {
			if change["address"] == "azurerm_postgresql_flexible_server.orders" {
				after := change["change"].(map[string]any)["after"].(map[string]any)
				after["sku_name"] = sku
				after["high_availability"] = []any{map[string]any{"mode": "ZoneRedundant"}}
			}
		})
		for _, component := range []string{"compute", "standby", "vcore compute", "vcore standby"} {
			if part, ok := priced["azurerm_postgresql_flexible_server.orders "+component]; ok {
				t.Errorf("%s: %s priced %+v", sku, component, part)
			}
		}
		if !strings.Contains(left["azurerm_postgresql_flexible_server.orders confidential series"], "equals neither") {
			t.Errorf("%s: named %q", sku, left["azurerm_postgresql_flexible_server.orders confidential series"])
		}
	}
	priced, left := azurePriced(t, "az-postgres-typical", nil)
	if _, ok := priced["azurerm_postgresql_flexible_server.orders compute"]; !ok {
		t.Error("a Ddsv5 server is not priced")
	}
	if reason, ok := left["azurerm_postgresql_flexible_server.orders confidential series"]; ok {
		t.Errorf("a Ddsv5 server named confidential: %q", reason)
	}
}

// TestAPostgreSQLServerPaysEachVCoreOfItsSize prices servers of the series
// whose list states the price of a vCore: the size's vCores times that
// price, once more for the standby of high availability. A Ddsv5 size keeps
// its own price, and a series no region sells is named.
func TestAPostgreSQLServerPaysEachVCoreOfItsSize(t *testing.T) {
	const server = "azurerm_postgresql_flexible_server.orders"
	for _, c := range []struct{ sku, component, standby, hours, price string }{
		{"GP_Standard_D2s_v3", "vcore compute", "vcore standby", "1488", "0.1652"},
		{"GP_Standard_D16s_v3", "vcore compute", "vcore standby", "11904", "0.1652"},
		{"GP_Standard_D128s_v6", "vcore compute", "vcore standby", "95232", "0.15888"},
		{"MO_Standard_E4s_v3", "vcore compute", "vcore standby", "2976", "0.2284"},
		{"MO_Standard_E8as_v5", "vcore compute", "vcore standby", "5952", "0.2417"},
		{"GP_Standard_D2ds_v5", "compute", "standby", "744", "0.33808"},
		{"GP_Standard_D4s_v9", "", "", "", ""},
	} {
		priced, left := azurePriced(t, "az-postgres-typical", sqlEdit(server, map[string]any{"sku_name": c.sku, "high_availability": []any{map[string]any{"mode": "ZoneRedundant"}}}))
		if c.component == "" {
			if reason := left[server+" vcore compute"]; !strings.Contains(reason, "sells no PostgreSQL flexible server size Standard_D4s_v9") {
				t.Errorf("%s: %q", c.sku, reason)
			}
			continue
		}
		for _, component := range []string{c.component, c.standby} {
			if part := priced[server+" "+component]; part.Quantity.String() != c.hours || part.UnitPrice.String() != c.price {
				t.Errorf("%s %s: %s hours at %s, want %s at %s", c.sku, component, part.Quantity, part.UnitPrice, c.hours, c.price)
			}
		}
		for _, component := range []string{"compute", "standby", "vcore compute", "vcore standby"} {
			if _, ok := priced[server+" "+component]; ok != (component == c.component || component == c.standby) {
				t.Errorf("%s: %s priced: %t", c.sku, component, ok)
			}
		}
	}
}

// sqlEdit sets attributes of one resource of a golden, known, before it is
// priced.
func sqlEdit(address string, set map[string]any) func(change map[string]any) {
	return func(change map[string]any) {
		if change["address"] == address {
			after := change["change"].(map[string]any)["after"].(map[string]any)
			unknown, _ := change["change"].(map[string]any)["after_unknown"].(map[string]any)
			for key, value := range set {
				after[key] = value
				delete(unknown, key)
			}
		}
	}
}

// TestASQLDatabasePaysItsSizeAndItsLicence prices a vCore database's
// compute from its own size's price, each size its own, and, licence
// included, the SQL Server licence beside it: a Global price for each
// vCore-hour. With Azure Hybrid Benefit the compute is priced alone and the
// licence is named as the customer's own.
func TestASQLDatabasePaysItsSizeAndItsLicence(t *testing.T) {
	const compute, licence = "azurerm_mssql_database.catalog compute", "azurerm_mssql_database.catalog sql licence"
	prices, licences := map[string]string{}, map[string]string{}
	for sku, hours := range map[string]string{"GP_Gen5_2": "1488", "GP_Gen5_4": "2976", "GP_Gen5_8": "5952", "BC_Gen5_4": "2976"} {
		priced, _ := azurePriced(t, "az-sql-typical", sqlEdit("azurerm_mssql_database.catalog", map[string]any{"sku_name": sku, "zone_redundant": false}))
		part, ok := priced[compute]
		if !ok || part.Quantity.String() != "744" || part.Unit != "Hours" || part.Region != "westeurope" {
			t.Fatalf("%s compute: %+v", sku, part)
		}
		prices[sku] = part.UnitPrice.String()
		part, ok = priced[licence]
		if !ok || part.Quantity.String() != hours || part.Unit != "Hours" || part.Region != "Global" || part.Quality != mapping.Complete || part.UnitPrice.Sign() <= 0 {
			t.Fatalf("%s licence: %+v", sku, part)
		}
		licences[sku[:2]+" "+part.UnitPrice.String()] = sku
	}
	if len(slices.Compact(slices.Sorted(maps.Values(prices)))) != len(prices) {
		t.Errorf("two sizes share one price: %v", prices)
	}
	if len(licences) != 2 {
		t.Errorf("each tier pays one licence price for each vCore: %v", licences)
	}
	for _, license := range []any{"LicenseIncluded", nil} {
		priced, _ := azurePriced(t, "az-sql-typical", sqlEdit("azurerm_mssql_database.catalog", map[string]any{"license_type": license}))
		if _, ok := priced[licence]; !ok {
			t.Errorf("license_type %v: the licence is not priced", license)
		}
	}
	priced, left := azurePriced(t, "az-sql-typical", sqlEdit("azurerm_mssql_database.catalog", map[string]any{"license_type": "BasePrice"}))
	if part, ok := priced[compute]; !ok || part.Quality != mapping.Complete {
		t.Errorf("the compute with the hybrid benefit: %+v", part)
	}
	if _, ok := priced[licence]; ok {
		t.Error("the licence is priced with the hybrid benefit")
	}
	if reason := left[licence]; !strings.Contains(reason, "customer's own SQL Server licence") {
		t.Errorf("hybrid benefit named %q", reason)
	}
}

// TestHyperscalePaysNoLicence prices a Hyperscale database's and pool's
// compute with no licence line, with Azure Hybrid Benefit too, which names
// the December 2023 change.
func TestHyperscalePaysNoLicence(t *testing.T) {
	for _, license := range []string{"LicenseIncluded", "BasePrice"} {
		priced, left := azurePriced(t, "az-sql-typical", sqlEdit("azurerm_mssql_database.events", map[string]any{"license_type": license}))
		if _, ok := priced["azurerm_mssql_database.events hyperscale compute"]; !ok {
			t.Errorf("%s: no compute", license)
		}
		if _, ok := priced["azurerm_mssql_database.events sql licence"]; ok {
			t.Errorf("%s: Hyperscale pays a licence", license)
		}
		named := strings.Contains(left["azurerm_mssql_database.events hybrid benefit"], "since December 2023")
		if named != (license == "BasePrice") {
			t.Errorf("%s: hybrid benefit named %q", license, left["azurerm_mssql_database.events hybrid benefit"])
		}
		priced, _ = azurePriced(t, "az-sql-typical", poolEdit("HS_Gen5", license))
		if part, ok := priced["azurerm_mssql_elasticpool.tenants hyperscale compute"]; !ok || part.Quantity.String() != "2976" {
			t.Errorf("%s: a Hyperscale pool's compute %+v", license, part)
		}
		if _, ok := priced["azurerm_mssql_elasticpool.tenants sql licence"]; ok {
			t.Errorf("%s: a Hyperscale pool pays a licence", license)
		}
	}
}

// TestAVCorePoolPaysItsLicence prices a General Purpose or Business
// Critical pool's licence for each vCore-hour, and with Azure Hybrid Benefit
// its compute alone.
func TestAVCorePoolPaysItsLicence(t *testing.T) {
	for _, sku := range []string{"GP_Gen5", "BC_Gen5"} {
		priced, _ := azurePriced(t, "az-sql-typical", poolEdit(sku, "LicenseIncluded"))
		if part, ok := priced["azurerm_mssql_elasticpool.tenants sql licence"]; !ok || part.Quantity.String() != "2976" || part.Region != "Global" {
			t.Errorf("%s: licence %+v", sku, part)
		}
		priced, left := azurePriced(t, "az-sql-typical", poolEdit(sku, "BasePrice"))
		if _, ok := priced["azurerm_mssql_elasticpool.tenants compute"]; !ok {
			t.Errorf("%s with the hybrid benefit: no compute", sku)
		}
		if _, ok := priced["azurerm_mssql_elasticpool.tenants sql licence"]; ok {
			t.Errorf("%s with the hybrid benefit: the licence is priced", sku)
		}
		if !strings.Contains(left["azurerm_mssql_elasticpool.tenants sql licence"], "customer's own") {
			t.Errorf("%s: hybrid benefit named %q", sku, left["azurerm_mssql_elasticpool.tenants sql licence"])
		}
	}
}

// TestAZoneRedundantServerlessDatabasePaysForItsZoneRedundancy prices what
// zone redundancy adds to each vCore-hour of a serverless database.
func TestAZoneRedundantServerlessDatabasePaysForItsZoneRedundancy(t *testing.T) {
	priced, _ := azurePriced(t, "az-sql-typical", nil)
	if part, ok := priced["azurerm_mssql_database.reports serverless zone redundancy"]; !ok || part.Quantity.String() != "372" {
		t.Errorf("serverless zone redundancy %+v", part)
	}
	priced, left := azurePriced(t, "az-sql-typical", sqlEdit("azurerm_mssql_database.reports", map[string]any{"zone_redundant": false}))
	if part, ok := priced["azurerm_mssql_database.reports serverless zone redundancy"]; ok {
		t.Errorf("priced without zone redundancy: %+v", part)
	}
	if reason, ok := left["azurerm_mssql_database.reports serverless zone redundancy"]; ok {
		t.Errorf("named without zone redundancy: %q", reason)
	}
}

// poolEdit sets the tenants pool's sku name and licence type.
func poolEdit(sku, license string) func(change map[string]any) {
	return func(change map[string]any) {
		if change["address"] == "azurerm_mssql_elasticpool.tenants" {
			after := change["change"].(map[string]any)["after"].(map[string]any)
			after["license_type"] = license
			after["sku"].([]any)[0].(map[string]any)["name"] = sku
		}
	}
}

// TestAHyperscaleDatabasePaysEachVCoreOfEachReplica prices a Hyperscale
// database's compute as its vCores times the primary and each named replica.
func TestAHyperscaleDatabasePaysEachVCoreOfEachReplica(t *testing.T) {
	for replicas, want := range map[int]string{0: "1488", 1: "2976", 3: "5952"} {
		priced, _ := azurePriced(t, "az-sql-typical", sqlEdit("azurerm_mssql_database.events", map[string]any{"read_replica_count": replicas}))
		if got := priced["azurerm_mssql_database.events hyperscale compute"].Quantity.String(); got != want {
			t.Errorf("%v replicas: %s hours, want %s", replicas, got, want)
		}
	}
}

// TestADTUDatabasePaysEachDayAndItsStoragePastTheIncluded prices a DTU
// database by the day and the storage above what its size includes.
func TestADTUDatabasePaysEachDayAndItsStoragePastTheIncluded(t *testing.T) {
	for size, want := range map[int]string{250: "", 251: "1", 500: "250"} {
		priced, _ := azurePriced(t, "az-sql-typical", sqlEdit("azurerm_mssql_database.archive", map[string]any{"max_size_gb": size}))
		if got := priced["azurerm_mssql_database.archive dtu"].Quantity.String(); got != "31" {
			t.Errorf("%v GB: %s days", size, got)
		}
		got := ""
		if part, ok := priced["azurerm_mssql_database.archive extra storage"]; ok {
			got = part.Quantity.String()
		}
		if got != want {
			t.Errorf("%v GB: extra storage %q, want %q", size, got, want)
		}
	}
}

// TestAnAutoscaledScaleSetPaysItsMinimum prices a scale set an autoscale
// setting targets at the setting's first minimum, at defaulted_attribute
// unless the usage file gives a count, and
// one no setting targets, of either type, at its own count.
func TestAnAutoscaledScaleSetPaysItsMinimum(t *testing.T) {
	priced, _ := azureParts(t, "az-vmss-typical", nil)
	if got := priced["azurerm_linux_virtual_machine_scale_set.workers compute"]; got != "2232 Hours defaulted_attribute" {
		t.Errorf("autoscaled: %q", got)
	}
	if got := priced["azurerm_linux_virtual_machine_scale_set.cache compute"]; got != "1488 Hours complete" {
		t.Errorf("not autoscaled: %q", got)
	}
	// The setting's target is a scale set of another type, which the plan
	// knows: it does not target this one.
	if got := priced["azurerm_windows_virtual_machine_scale_set.app compute"]; got != "2232 Hours complete" {
		t.Errorf("a Windows scale set beside an autoscaled Linux one: %q", got)
	}
}

// TestAnUltraCapableScaleSetPaysForEachVCPU prices the reservation of a
// scale set that can take Ultra Disks for each vCPU of each VM.
func TestAnUltraCapableScaleSetPaysForEachVCPU(t *testing.T) {
	for size, want := range map[string]string{"Standard_D4s_v5": "5952", "Standard_D8s_v5": "11904", "Standard_E8-2s_v5": "2976"} {
		priced, _ := azurePriced(t, "az-vmss-typical", sqlEdit("azurerm_orchestrated_virtual_machine_scale_set.jobs", map[string]any{"sku_name": size}))
		if got := priced["azurerm_orchestrated_virtual_machine_scale_set.jobs ultra disk compatibility"].Quantity.String(); got != want {
			t.Errorf("%s: %s hours, want %s", size, got, want)
		}
	}
}

// TestALoadBalancerPaysEachChainThatPointsAtIt counts the frontends and
// network interfaces of the plan that chain to a gateway load balancer; an
// interface the change deletes no longer counts.
func TestALoadBalancerPaysEachChainThatPointsAtIt(t *testing.T) {
	priced, _ := azureParts(t, "az-network-typical", nil)
	var chains []string
	for key, part := range priced {
		if strings.HasSuffix(key, " gateway chains") {
			chains = append(chains, part)
		}
	}
	if len(chains) != 1 || priced["azurerm_lb.inspect gateway chains"] != "1488 Hours complete" {
		t.Errorf("chains: %q", chains)
	}
	priced, _ = azureParts(t, "az-network-typical", func(change map[string]any) {
		if change["type"] == "azurerm_network_interface" {
			change["change"] = as(change, "delete")["change"]
		}
	})
	if got := priced["azurerm_lb.inspect gateway chains"]; got != "744 Hours complete" {
		t.Errorf("without the interface's chain: %q", got)
	}
}

// TestABlobAccountPaysEachCapacityTierAndAShareItsAccountsRedundancy splits
// a hot account's capacity at 50 and 500 TB, and prices a share of a
// read-access account at the redundancy Azure Files sells it as.
func TestABlobAccountPaysEachCapacityTierAndAShareItsAccountsRedundancy(t *testing.T) {
	priced, _ := azurePriced(t, "az-storage-typical", nil)
	for component, want := range map[string]string{"capacity first 50 tb": "51200", "capacity next 450 tb": "460800", "capacity over 500 tb": "88000"} {
		if got := priced["azurerm_storage_account.lake "+component].Quantity.String(); got != want {
			t.Errorf("%s: %s GB, want %s", component, got, want)
		}
	}
	if _, ok := priced["azurerm_storage_account.media capacity over 500 tb"]; ok {
		t.Error("80 TB pays the tier over 500 TB")
	}
	if got := priced["azurerm_storage_share.team capacity"].SkuPriceID; !strings.Contains(got, "/GRS Data Stored/") {
		t.Errorf("a share of an RA-GRS account is priced from %q", got)
	}
}

// jobsEdit changes the after state of the orchestrated scale set of
// az-vmss-typical, and marks the attributes it names known.
func jobsEdit(edit func(after map[string]any), known ...string) func(change map[string]any) {
	return func(change map[string]any) {
		if change["address"] == "azurerm_orchestrated_virtual_machine_scale_set.jobs" {
			edit(change["change"].(map[string]any)["after"].(map[string]any))
			unknown, _ := change["change"].(map[string]any)["after_unknown"].(map[string]any)
			for _, key := range known {
				delete(unknown, key)
			}
		}
	}
}

// publicIP answers the public_ip_address block of the first IP
// configuration of the first network interface of a scale set's after state.
func publicIP(after map[string]any) map[string]any {
	nic := after["network_interface"].([]any)[0].(map[string]any)
	config := nic["ip_configuration"].([]any)[0].(map[string]any)
	return config["public_ip_address"].([]any)[0].(map[string]any)
}

// TestAnOrchestratedScaleSetsEphemeralOSDiskIsNotAManagedDisk names an
// orchestrated scale set's ephemeral OS disk and prices no managed disk for
// it, as for the other scale sets and VMs.
func TestAnOrchestratedScaleSetsEphemeralOSDiskIsNotAManagedDisk(t *testing.T) {
	priced, left := azurePriced(t, "az-vmss-typical", jobsEdit(func(after map[string]any) {
		disk := after["os_disk"].([]any)[0].(map[string]any)
		disk["storage_account_type"] = "Standard_LRS"
		disk["diff_disk_settings"] = []any{map[string]any{"option": "Local", "placement": "ResourceDisk"}}
	}))
	for _, component := range []string{"os disk", "os disk transactions"} {
		if part, ok := priced["azurerm_orchestrated_virtual_machine_scale_set.jobs "+component]; ok {
			t.Errorf("an ephemeral OS disk priced as %s: %+v", component, part)
		}
	}
	if reason := left["azurerm_orchestrated_virtual_machine_scale_set.jobs ephemeral os disk"]; !strings.Contains(reason, "not priced as a managed disk") {
		t.Errorf("ephemeral OS disk named %q", reason)
	}
	priced, left = azurePriced(t, "az-vmss-typical", nil)
	if _, ok := priced["azurerm_orchestrated_virtual_machine_scale_set.jobs os disk"]; !ok {
		t.Error("a managed OS disk is not priced")
	}
	if reason, ok := left["azurerm_orchestrated_virtual_machine_scale_set.jobs ephemeral os disk"]; ok {
		t.Errorf("a managed OS disk named ephemeral: %q", reason)
	}
}

// TestAScaleSetsPublicIPIsPricedWhenItsSKUIsStated prices each VM's public
// IP of an orchestrated scale set that states a Standard IPv4 SKU, and names
// the public IP of any other.
func TestAScaleSetsPublicIPIsPricedWhenItsSKUIsStated(t *testing.T) {
	const key = "azurerm_orchestrated_virtual_machine_scale_set.jobs public ip"
	for sku, meter := range map[string]string{"Standard_Regional": "/Standard IPv4 Static Public IP/", "Standard_Global": "/Global IPv4 Static Public IP/"} {
		priced, _ := azurePriced(t, "az-vmss-typical", jobsEdit(func(after map[string]any) { publicIP(after)["sku_name"] = sku }))
		part, ok := priced[key]
		if !ok || part.Quantity.String() != "1488" || part.Unit != "Hours" || !strings.Contains(part.SkuPriceID, meter) {
			t.Errorf("%s: %+v", sku, part)
		}
	}
	for name, edit := range map[string]func(after map[string]any){
		"basic": func(after map[string]any) { publicIP(after)["sku_name"] = "Basic_Regional" },
		"ipv6":  func(after map[string]any) { publicIP(after)["version"] = "IPv6" },
		"unset": func(after map[string]any) { delete(publicIP(after), "sku_name") },
	} {
		priced, left := azurePriced(t, "az-vmss-typical", jobsEdit(edit))
		if part, ok := priced[key]; ok {
			t.Errorf("%s: priced %+v", name, part)
		}
		if !strings.Contains(left[key], "Standard SKU for IPv4") {
			t.Errorf("%s: named %q", name, left[key])
		}
	}
	priced, left := azurePriced(t, "az-vmss-typical", jobsEdit(func(after map[string]any) {
		nic := after["network_interface"].([]any)[0].(map[string]any)
		nic["ip_configuration"] = append(nic["ip_configuration"].([]any), map[string]any{"name": "second", "public_ip_address": []any{map[string]any{"name": "second"}}})
	}))
	if _, ok := priced[key]; !ok {
		t.Error("a second IP configuration takes the first public IP's price away")
	}
	if !strings.Contains(left["azurerm_orchestrated_virtual_machine_scale_set.jobs more public ips"], "Only the public IP of the first") {
		t.Errorf("a second public IP named %q", left["azurerm_orchestrated_virtual_machine_scale_set.jobs more public ips"])
	}
	if !strings.Contains(left["azurerm_linux_virtual_machine_scale_set.cache public ip"], "does not state the IP's SKU") {
		t.Errorf("a uniform scale set's public IP named %q", left["azurerm_linux_virtual_machine_scale_set.cache public ip"])
	}
}

// TestAnApplicationGatewayPaysTheHigherOfItsReservedAndUsedCapacityUnits
// prices a gateway's capacity units at the 10 Azure reserves for each
// instance of its count or autoscale minimum, or at the units used when they
// are more, and a Basic gateway's, which reserves none, at the units used. A
// v1 gateway, which azurerm no longer creates, is named.
func TestAnApplicationGatewayPaysTheHigherOfItsReservedAndUsedCapacityUnits(t *testing.T) {
	priced, left := azureParts(t, "az-appgw-typical", nil)
	for key, want := range map[string]string{
		"azurerm_application_gateway.shop fixed hours":     "744 Hours complete",
		"azurerm_application_gateway.shop capacity units":  "26040 Hours assumed_usage",
		"azurerm_application_gateway.api capacity units":   "7440 Hours assumed_usage",
		"azurerm_application_gateway.admin fixed hours":    "744 Hours complete",
		"azurerm_application_gateway.admin capacity units": "2232 Hours assumed_usage",
	} {
		if priced[key] != want {
			t.Errorf("%s is %q, want %q (%s)", key, priced[key], want, left[key])
		}
	}
	priced, _ = azureParts(t, "az-appgw-minimal", nil)
	if got := priced["azurerm_application_gateway.web capacity units"]; got != "14880 Hours defaulted_attribute" {
		t.Errorf("two instances with no usage given: %q", got)
	}
	priced, left = azureParts(t, "az-appgw-minimal", func(change map[string]any) {
		if change["address"] == "azurerm_application_gateway.web" {
			after := change["change"].(map[string]any)["after"].(map[string]any)
			after["sku"] = []any{map[string]any{"name": "Standard_Medium", "tier": "Standard", "capacity": 2}}
		}
	})
	for key := range priced {
		if strings.HasPrefix(key, "azurerm_application_gateway.") {
			t.Errorf("a v1 gateway's %s is priced", key)
		}
	}
	if reason := left["azurerm_application_gateway.web v1 gateway"]; !strings.Contains(reason, "retired") {
		t.Errorf("a v1 gateway is named %q", reason)
	}
}

// TestAFlowLogOfASecurityGroupHasItsOwnPrice: Azure makes no new flow log of
// a network security group, and the provider plans none. One that already
// exists is priced by the meter of its kind.
func TestAFlowLogOfASecurityGroupHasItsOwnPrice(t *testing.T) {
	for target, want := range map[string]string{
		"virtualNetworks":       "Standard VNet Flow Logs Collected",
		"networkSecurityGroups": "Standard Network Logs Collected",
	} {
		parts, left := azurePriced(t, "az-netops-unknowns", sqlEdit("azurerm_network_watcher_flow_log.nowhere", map[string]any{
			"location":           "westeurope",
			"target_resource_id": "/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/example/providers/Microsoft.Network/" + target + "/old",
		}))
		if got := parts["azurerm_network_watcher_flow_log.nowhere logs"].SkuPriceID; !strings.Contains(got, "/"+want+"/") {
			t.Errorf("a flow log of %s is priced by %q, want the meter %s; left out %v", target, got, want, left)
		}
	}
}
