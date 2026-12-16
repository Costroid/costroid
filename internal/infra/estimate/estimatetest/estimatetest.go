// Package estimatetest builds a price bundle for tests from price list files
// in the shape of AWS's: EC2 in eu-central-1, its Istanbul Local Zone and
// us-east-1, Elastic Load Balancing and RDS in eu-central-1 and Istanbul, and
// EKS in eu-central-1. Every price in them is invented.
package estimatetest

import (
	"context"
	"embed"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/prices"
	"github.com/Costroid/costroid/internal/prices/aws"
	"github.com/Costroid/costroid/internal/prices/aws/awstest"
)

// files holds one price list file for each service and region, as
// prices/<service>/<region>.csv.
//
//go:embed prices/*/*.csv
var files embed.FS

// Regions and Services are what the bundle is built for. A service has no
// file for some of the regions, as EKS has none for Istanbul, and the
// bundle says so.
var (
	Regions  = []string{"eu-central-1", "eu-central-1-ist-1", "us-east-1"}
	Services = []string{"AWSELB", "AmazonEC2", "AmazonEKS", "AmazonRDS"}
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

// Bundle builds the bundle into a directory of the test's own, unsigned, and
// answers the directory, which prices.Open reads.
func Bundle(t testing.TB) string {
	t.Helper()
	return BundleOf(t, Services, Regions, nil, nil)
}

// BundleOf builds a bundle of the services and regions given, and with only
// set, of only the {service, region} pairs it names; localZonesOf names
// pairs whose Local Zones it holds too.
func BundleOf(t testing.TB, services, regions []string, only, localZonesOf map[[2]string]bool) string {
	t.Helper()
	out := t.TempDir()
	builder, err := prices.NewBuilder(out)
	if err != nil {
		t.Fatal(err)
	}
	defer builder.Abort()
	opts := aws.Options{
		PriceList: awstest.Base, Services: services, Regions: regions, Classes: []string{prices.ClassOnDemand}, Only: only, LocalZonesOf: localZonesOf,
		Client: awstest.Client(PriceList(t)), Now: func() time.Time { return At },
		Sleep:   func(context.Context, time.Duration) error { return nil },
		Backoff: []time.Duration{0, 0, 0},
	}
	result, err := aws.Build(context.Background(), opts, builder)
	if err != nil {
		t.Fatal(err)
	}
	_, err = builder.Finish(prices.Manifest{
		Generator: prices.Generator{Name: "costroid", Version: "test", Commit: "0000000"},
		BuiltAt:   "2026-12-15T12:00:00Z",
		Request:   prices.Request{Provider: aws.Provider, Services: opts.Services, Regions: opts.Regions, Classes: opts.Classes},
		Sources:   result.Sources,
		Absent:    result.Absent,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
