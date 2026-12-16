package estimate

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
// SSD are named, and so are the egress load balancer's rules.
func TestAnAKSClusterPaysForItsEgressAddressesAndItsNodesManagedOSDisks(t *testing.T) {
	priced, left := azureParts(t, "az-aks-typical", nil)
	for key, want := range map[string]string{
		"azurerm_kubernetes_cluster.prod egress public ip":              "1488 Hours defaulted_attribute",
		"azurerm_kubernetes_cluster.prod default pool os disks":         "4 Months defaulted_attribute",
		"azurerm_kubernetes_cluster_node_pool.memory os disks":          "1 Months defaulted_attribute",
		"azurerm_kubernetes_cluster_node_pool.windows os disks":         "2 Months defaulted_attribute",
		"azurerm_kubernetes_cluster.lts egress public ip":               "744 Hours defaulted_attribute",
		"azurerm_kubernetes_cluster_node_pool.local os disks":           "",
		"azurerm_kubernetes_cluster_node_pool.plain os disks":           "",
		"azurerm_kubernetes_cluster_node_pool.local ephemeral os disks": "",
	} {
		if got := priced[key]; got != want {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
	for _, key := range []string{
		"azurerm_kubernetes_cluster.prod egress load balancer rules",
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

// TestAPaidImageIsNamedAndAClientLicenceIsTheLinuxPrice names the software
// charge of a Red Hat image, and not of the same image on the customer's own
// subscription or of Ubuntu; a Windows 11 VM with the customer's own licence
// pays what the same size pays without Windows.
func TestAPaidImageIsNamedAndAClientLicenceIsTheLinuxPrice(t *testing.T) {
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
	for key, want := range map[string]bool{
		"azurerm_linux_virtual_machine.rhel image software":      true,
		"azurerm_linux_virtual_machine.rhel_byos image software": false,
		"azurerm_linux_virtual_machine.api image software":       false,
	} {
		if named[key] != want {
			t.Errorf("%s named %t, want %t", key, named[key], want)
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
// vCore, twice with high availability, and names a series the price list
// prices by size only.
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
		if want == "" && !strings.Contains(left[key], "E2ds_v5 at a price per vCore") {
			t.Errorf("%s: named %q", sku, left[key])
		}
		if _, ok := priced["azurerm_mysql_flexible_server.shop compute"]; ok || left["azurerm_mysql_flexible_server.shop compute"] != "" {
			t.Errorf("%s: the Burstable part is priced or named: %q", sku, left["azurerm_mysql_flexible_server.shop compute"])
		}
	}
}

// sqlEdit sets attributes of one resource of a golden before it is priced.
func sqlEdit(address string, set map[string]any) func(change map[string]any) {
	return func(change map[string]any) {
		if change["address"] == address {
			after := change["change"].(map[string]any)["after"].(map[string]any)
			for key, value := range set {
				after[key] = value
			}
		}
	}
}

// TestASQLDatabasePaysItsSizeAndLeavesTheHybridBenefitOut prices a vCore
// database from its own size's price, each size its own, and with Azure
// Hybrid Benefit leaves the compute out with its reason: the price list
// states no price without the SQL Server licence.
func TestASQLDatabasePaysItsSizeAndLeavesTheHybridBenefitOut(t *testing.T) {
	const key = "azurerm_mssql_database.catalog compute"
	prices := map[string]string{}
	for _, sku := range []string{"GP_Gen5_2", "GP_Gen5_4", "GP_Gen5_8", "BC_Gen5_4"} {
		priced, _ := azurePriced(t, "az-sql-typical", sqlEdit("azurerm_mssql_database.catalog", map[string]any{"sku_name": sku, "zone_redundant": false}))
		part, ok := priced[key]
		if !ok || part.Quantity.String() != "744" || part.Unit != "Hours" {
			t.Fatalf("%s: %+v", sku, part)
		}
		prices[sku] = part.UnitPrice.String()
	}
	if len(slices.Compact(slices.Sorted(maps.Values(prices)))) != len(prices) {
		t.Errorf("two sizes share one price: %v", prices)
	}
	priced, left := azurePriced(t, "az-sql-typical", sqlEdit("azurerm_mssql_database.catalog", map[string]any{"license_type": "BasePrice"}))
	if _, ok := priced[key]; ok {
		t.Error("the compute is priced with the hybrid benefit")
	}
	if reason := left["azurerm_mssql_database.catalog compute with hybrid benefit"]; !strings.Contains(reason, "states no price without it") {
		t.Errorf("hybrid benefit named %q", reason)
	}
}

// TestAHyperscaleDatabasePaysEachVCoreOfEachReplica prices a Hyperscale
// database's compute as its vCores times the primary and each named replica.
func TestAHyperscaleDatabasePaysEachVCoreOfEachReplica(t *testing.T) {
	for replicas, want := range map[float64]string{0: "1488", 1: "2976", 3: "5952"} {
		priced, _ := azurePriced(t, "az-sql-typical", sqlEdit("azurerm_mssql_database.events", map[string]any{"read_replica_count": replicas}))
		if got := priced["azurerm_mssql_database.events hyperscale compute"].Quantity.String(); got != want {
			t.Errorf("%v replicas: %s hours, want %s", replicas, got, want)
		}
	}
}

// TestADTUDatabasePaysEachDayAndItsStoragePastTheIncluded prices a DTU
// database by the day and the storage above what its size includes.
func TestADTUDatabasePaysEachDayAndItsStoragePastTheIncluded(t *testing.T) {
	for size, want := range map[float64]string{250: "", 251: "1", 500: "250"} {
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
