package estimate

import (
	"path/filepath"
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
