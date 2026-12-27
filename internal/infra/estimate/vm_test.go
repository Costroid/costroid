package estimate

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/decimal"
	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/azure"
	"github.com/Costroid/costroid/internal/prices/azure/azuretest"
)

// vmItem is a price of the service Virtual Machines, as the API names it. Its
// price is its place in the list, so that each is told from the others.
type vmItem struct {
	region, size, product, sku, meter, kind, term string
}

// vmPrices builds a bundle of every class from items and answers it with the
// product of each price. The sizes of atZero cost nothing.
func vmPrices(t *testing.T, items []vmItem, atZero ...string) (*prices.Bundle, map[string]vmItem) {
	t.Helper()
	server, by, regions := &azuretest.Server{Parts: map[[2]string][]map[string]any{}}, map[string]vmItem{}, []string(nil)
	for i, vm := range items {
		item := azuretest.Item("Virtual Machines", vm.region, i)
		delete(item, "savingsPlan")
		price := json.Number(fmt.Sprintf("%d.%03d", (i+1)/1000, (i+1)%1000))
		if slices.Contains(atZero, vm.size) {
			price = "0"
		}
		item["armSkuName"], item["productName"], item["skuName"], item["meterName"] = vm.size, vm.product, vm.sku, vm.meter
		item["type"], item["unitOfMeasure"], item["tierMinimumUnits"] = vm.kind, "1 Hour", 0
		item["retailPrice"], item["unitPrice"] = price, price
		delete(item, "reservationTerm")
		if vm.term != "" {
			item["reservationTerm"] = vm.term
		}
		at := [2]string{"Virtual Machines", vm.region}
		if len(server.Parts[at]) == 0 {
			regions = append(regions, vm.region)
		}
		server.Parts[at] = append(server.Parts[at], item)
		by[decimal.MustParse(price.String()).String()] = vm
	}
	listening := httptest.NewServer(server)
	t.Cleanup(listening.Close)
	out := t.TempDir()
	builder, err := prices.NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	services := []string{"Virtual Machines"}
	result, err := azure.Build(context.Background(), azure.Options{
		Endpoint: listening.URL + "/api/retail/prices", Services: services, Regions: regions, Classes: prices.Classes, Client: listening.Client(),
		Interval: time.Nanosecond, Now: func() time.Time { return estimatetest.At }, Sleep: func(context.Context, time.Duration) error { return nil },
	}, builder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := builder.Finish(prices.Manifest{
		Generator: prices.Generator{Name: "costroid", Version: "test", Commit: "0000000"}, BuiltAt: "2026-12-15T12:00:00Z",
		Request: prices.Request{Provider: azure.Provider, Services: services, Regions: regions, Classes: prices.Classes}, Sources: result.Sources,
	}, nil); err != nil {
		t.Fatal(err)
	}
	bundle, err := prices.Open(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	return bundle, by
}

// vmPart is the part of a VM of a size as the mappings state it.
func vmPart(size, system string, spot bool) mapping.Part {
	part := mapping.Part{Component: "compute", Service: "Virtual Machines", Class: prices.ClassOnDemand, Category: "Compute", Unit: "Hours", Where: map[string]string{"armSkuName": size}, VMSystem: system}
	if spot {
		part.WhereEnding = map[string]string{"skuName": " Spot"}
	}
	return part
}

// vmPriced answers the item a VM is priced from, or why it is not priced.
func vmPriced(t *testing.T, bundle *prices.Bundle, by map[string]vmItem, region, size, system string, spot bool) (vmItem, string) {
	t.Helper()
	priced, left := new(Result).lookup(Options{Bundle: bundle, At: estimatetest.At}, azure.Provider, region, vmPart(size, system, spot))
	if left != nil {
		return vmItem{}, left.Reason
	}
	item, ok := by[priced.UnitPrice.String()]
	if !ok {
		t.Fatalf("%s: no item has the price %s", size, priced.UnitPrice)
	}
	return item, ""
}

// TestAVMThatTheListStatesAtZeroIsNotPriced leaves out a VM, of either system
// and on the Spot market too, whose price Azure's list states as zero.
func TestAVMThatTheListStatesAtZeroIsNotPriced(t *testing.T) {
	const size, product = "Standard_M96bs_2_v4", "Virtual Machines Mbsv4 series "
	var items []vmItem
	for _, system := range []string{"Linux", "Windows"} {
		for _, sku := range []string{size, size + " Spot"} {
			items = append(items, vmItem{"eastus", size, product + system, sku, sku, "Consumption", ""})
		}
	}
	items = append(items, vmItem{"eastus", "Standard_X1", "Virtual Machines X Series", "X1", "X1", "Consumption", ""})
	bundle, by := vmPrices(t, items, size)
	for _, system := range []string{"Linux", "Windows"} {
		for _, spot := range []bool{false, true} {
			if item, why := vmPriced(t, bundle, by, "eastus", size, system, spot); !strings.Contains(why, "states USD 0 for it in eastus") {
				t.Errorf("%s, spot %t: %+v %q", system, spot, item, why)
			}
		}
	}
	if _, why := vmPriced(t, bundle, by, "eastus", "Standard_X1", "Linux", false); why != "" {
		t.Errorf("a size with a price: %s", why)
	}
}

// TestAVMIsPricedFromTheProductOfItsSystem prices a VM of each system among
// the products Azure sells its size under: Cloud Services at the price of
// Windows, a Windows product named otherwise than " Windows" at the end, a
// product of a ten-year reservation alone, and two products alike.
func TestAVMIsPricedFromTheProductOfItsSystem(t *testing.T) {
	var items []vmItem
	sell := func(size, product string, skus ...string) {
		for _, sku := range skus {
			items = append(items, vmItem{"westeurope", size, product, sku, sku, "Consumption", ""})
		}
	}
	sell("Standard_B2as_v2", "Virtual Machines Basv2 Series", "B2as v2", "B2as v2 Spot", "B2as v2 Low Priority")
	sell("Standard_B2as_v2", "Virtual Machines Basv2 Series Windows", "B2as v2", "B2as v2 Spot", "B2as v2 Low Priority")
	sell("Standard_B2as_v2", "Basv2 Series Cloud Services", "B2as v2", "B2as v2 Low Priority")
	sell("Standard_DC2as_v7", "DCasv7 Series VM", "DC2asv7", "DC2asv7 Spot")
	sell("Standard_DC2as_v7", "DCasv7 Series Windows VM", "DC2asv7", "DC2asv7 Spot")
	sell("Standard_D32ads_v5", "Virtual Machines Dadsv5 Series", "D32ads v5", "D32ads v5 Spot")
	items = append(items, vmItem{"westeurope", "Standard_D32ads_v5", "Virtual Machines Dadsv5 Series v8", "D32ads v5", "D32ads v5", "Reservation", "10 Years"})
	sell("Standard_X1", "Virtual Machines X Series", "X1")
	sell("Standard_X1", "Virtual Machines X Series Linux", "X1")
	bundle, by := vmPrices(t, items)
	for _, tt := range []struct {
		size, system string
		spot         bool
		want         string
	}{
		{"Standard_B2as_v2", "Linux", false, "Virtual Machines Basv2 Series"},
		{"Standard_B2as_v2", "Windows", false, "Virtual Machines Basv2 Series Windows"},
		{"Standard_B2as_v2", "Linux", true, "Virtual Machines Basv2 Series"},
		{"Standard_B2as_v2", "Windows", true, "Virtual Machines Basv2 Series Windows"},
		{"Standard_DC2as_v7", "Linux", false, "DCasv7 Series VM"},
		{"Standard_DC2as_v7", "Windows", true, "DCasv7 Series Windows VM"},
		{"Standard_D32ads_v5", "Linux", false, "Virtual Machines Dadsv5 Series"},
		{"Standard_D32ads_v5", "Linux", true, "Virtual Machines Dadsv5 Series"},
		// Azure takes the name of a size in any case, and so does a plan.
		{"STANDARD_D32ADS_V5", "Linux", false, "Virtual Machines Dadsv5 Series"},
	} {
		item, why := vmPriced(t, bundle, by, "westeurope", tt.size, tt.system, tt.spot)
		if why != "" || item.product != tt.want || strings.HasSuffix(item.sku, " Spot") != tt.spot || strings.HasSuffix(item.sku, " Low Priority") {
			t.Errorf("%s %s, spot %t: %+v %s, want %s", tt.size, tt.system, tt.spot, item, why, tt.want)
		}
	}
	for system, want := range map[string]string{"Linux": "state 2 products of a Linux VM", "Windows": "state 0 products of a Windows VM"} {
		if item, why := vmPriced(t, bundle, by, "westeurope", "Standard_X1", system, false); !strings.Contains(why, want) {
			t.Errorf("Standard_X1 %s: %+v %q, want %q", system, item, why, want)
		}
	}
}
