// Package estimatetest builds a price bundle for tests from price list files
// in the shape of AWS's: EC2 in eu-central-1, its Istanbul Local Zone and
// us-east-1, Elastic Load Balancing and RDS in eu-central-1 and Istanbul, and
// EKS in eu-central-1; and from pages in the shape of the Azure Retail
// Prices API's, for West Europe and North Europe. Every price in them is
// invented.
package estimatetest

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws"
	"github.com/Costroid/costroid/internal/prices/aws/awstest"
	"github.com/Costroid/costroid/internal/prices/azure"
	"github.com/Costroid/costroid/internal/prices/azure/azuretest"
)

// files holds one price list file for each service and region, as
// prices/<service>/<region>.csv.
//
//go:embed prices/*/*.csv prices/azure/*.json
var files embed.FS

// Regions and Services are what the bundle is built for. A service has no
// file for some of the regions, as EKS has none for Istanbul, and the
// bundle says so.
var (
	Regions  = []string{"eu-central-1", "eu-central-1-ist-1", "us-east-1"}
	Services = []string{"AWSELB", "AmazonEC2", "AmazonEKS", "AmazonRDS"}
	// AzureRegions and AzureServices are Azure's: its prices are in
	// prices/azure/<region>.json, each an array of the API's items.
	AzureRegions  = []string{"Global", "northeurope", "westeurope"}
	AzureServices = []string{"Azure Database for MySQL", "Azure Database for PostgreSQL", "Azure Kubernetes Service", "Load Balancer", "NAT Gateway", "SQL Database", "Storage", "Virtual Machines", "Virtual Network"}
)

// At is a moment the bundle's prices hold at, in December 2026.
var At = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

// PriceList serves the files in the shape of AWS's price list, with their
// offer and region indexes.
func PriceList(t testing.TB) *awstest.PriceList {
	t.Helper()
	lists := map[[2]string][]byte{}
	names, err := fs.Glob(files, "prices/*/*.csv")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		data, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		service, region := path.Base(path.Dir(name)), strings.TrimSuffix(path.Base(name), ".csv")
		if !slices.Contains(Services, service) || !slices.Contains(Regions, region) {
			t.Fatalf("%s is not a service and region the bundle is built for", name)
		}
		lists[[2]string{service, region}] = data
	}
	return awstest.NewPriceList(lists)
}

// RetailPrices serves the Azure prices in the shape of the Retail Prices
// API, a part for each service and region.
func RetailPrices(t testing.TB) *azuretest.Server {
	t.Helper()
	parts := map[[2]string][]map[string]any{}
	names, err := fs.Glob(files, "prices/azure/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		data, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var items []map[string]any
		decoder := json.NewDecoder(strings.NewReader(string(data)))
		decoder.UseNumber()
		if err := decoder.Decode(&items); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		region := strings.TrimSuffix(path.Base(name), ".json")
		if !slices.Contains(AzureRegions, region) {
			t.Fatalf("%s is not a region the bundle is built for", name)
		}
		for _, item := range items {
			service, _ := item["serviceName"].(string)
			if !slices.Contains(AzureServices, service) || item["armRegionName"] != region {
				t.Fatalf("%s holds a price of %q in %v, which the bundle is not built for", name, service, item["armRegionName"])
			}
			parts[[2]string{service, region}] = append(parts[[2]string{service, region}], item)
		}
	}
	return &azuretest.Server{Parts: parts}
}

// Bundle builds the bundle into a directory of the test's own, unsigned, and
// answers the directory, which prices.Open reads.
func Bundle(t testing.TB) string {
	t.Helper()
	return BundleOf(t, append(slices.Clone(Services), AzureServices...), append(slices.Clone(Regions), AzureRegions...), nil, nil)
}

// BundleOf builds a bundle of the services and regions given, each read from
// the provider whose it is, and with only set, of only the {service,
// region} pairs it names; localZonesOf names pairs whose Local Zones it
// holds too. A bundle of both providers names each source's, as a build
// for a plan of both does.
func BundleOf(t testing.TB, services, regions []string, only, localZonesOf map[[2]string]bool) string {
	t.Helper()
	out := t.TempDir()
	builder, err := prices.NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	ofAzure := func(names, azureNames []string, want bool) []string {
		var kept []string
		for _, name := range names {
			if slices.Contains(azureNames, name) == want {
				kept = append(kept, name)
			}
		}
		return kept
	}
	classes := []string{prices.ClassOnDemand}
	var providers []string
	var sources []prices.Source
	var absent []prices.Absent
	if awsServices, awsRegions := ofAzure(services, AzureServices, false), ofAzure(regions, AzureRegions, false); len(awsServices) > 0 && len(awsRegions) > 0 {
		result, err := aws.Build(context.Background(), aws.Options{
			PriceList: awstest.Base, Services: awsServices, Regions: awsRegions, Classes: classes, Only: only, LocalZonesOf: localZonesOf,
			Client: awstest.Client(PriceList(t)), Now: func() time.Time { return At },
			Sleep:   func(context.Context, time.Duration) error { return nil },
			Backoff: []time.Duration{0, 0, 0},
		}, builder)
		if err != nil {
			t.Fatal(err)
		}
		providers, sources, absent = append(providers, aws.Provider), result.Sources, result.Absent
	}
	if azureServices, azureRegions := ofAzure(services, AzureServices, true), ofAzure(regions, AzureRegions, true); len(azureServices) > 0 && len(azureRegions) > 0 {
		// A bundle of only some pairs is one for a plan, which reads only
		// the products a plan is priced from, as prices build does.
		var narrow map[string]string
		if only != nil {
			narrow = azure.ForPlan
		}
		// The API's own URL, answered in memory, so the manifest names no
		// mirror and is the same on every run.
		result, err := azure.Build(context.Background(), azure.Options{
			Services: azureServices, Regions: azureRegions, Classes: classes, Only: only, Narrow: narrow,
			Client: awstest.Client(RetailPrices(t)), Interval: time.Nanosecond, Waits: []time.Duration{0, 0, 0}, Now: func() time.Time { return At },
			Sleep: func(context.Context, time.Duration) error { return nil },
		}, builder)
		if err != nil {
			t.Fatal(err)
		}
		if len(providers) > 0 {
			for i := range sources {
				sources[i].Provider = aws.Provider
			}
			for i := range absent {
				absent[i].Provider = aws.Provider
			}
			for i := range result.Sources {
				result.Sources[i].Provider = azure.Provider
			}
		}
		providers, sources = append(providers, azure.Provider), append(sources, result.Sources...)
	}
	_, err = builder.Finish(prices.Manifest{
		Generator: prices.Generator{Name: "costroid", Version: "test", Commit: "0000000"},
		BuiltAt:   "2026-12-15T12:00:00Z",
		Request:   prices.Request{Provider: strings.Join(providers, ","), Services: slices.Sorted(slices.Values(services)), Regions: slices.Sorted(slices.Values(regions)), Classes: classes},
		Sources:   sources,
		Absent:    absent,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
