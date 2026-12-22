package estimate

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
	"github.com/Costroid/costroid/internal/prices"
)

// TestABundleOfAPlansNeedsPricesWhatTheWholeBundlePrices builds, for each
// golden, a bundle of only the groups Needs names, reading only the products
// of Azure's Storage a plan is priced from, as a build for a plan does, and
// holds the estimate
// from it to the estimate from the whole fixture bundle: the same summary,
// quality included, and the same rows byte for byte, but for the bundle's
// id and its manifest's SHA-256, which name the bundle the rows came from:
// the rows are written with the whole bundle's.
func TestABundleOfAPlansNeedsPricesWhatTheWholeBundlePrices(t *testing.T) {
	f := newFixture(t)
	for _, dir := range goldens(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			whole, data := f.run(t, dir)
			p, file := readGolden(t, dir)
			needs, _, err := Needs(p, f.mappings, file, estimatetest.At)
			if err != nil {
				t.Fatal(err)
			}
			only, localZonesOf := map[[2]string]bool{}, map[[2]string]bool{}
			var services, regions []string
			for _, need := range needs {
				if !slices.Contains([]string{"aws", "azure", "google"}, need.Provider) || need.Class != prices.ClassOnDemand {
					t.Fatalf("a golden needs %+v", need)
				}
				only[[2]string{need.Service, need.Location}] = true
				if need.LocalZones {
					localZonesOf[[2]string{need.Service, need.Location}] = true
				}
				services, regions = append(services, need.Service), append(regions, need.Location)
			}
			if len(needs) == 0 {
				for _, resource := range whole.Resources {
					if len(resource.After)+len(resource.Before) > 0 {
						t.Fatalf("%s is priced, and the plan needs no prices", resource.Address)
					}
				}
				return
			}
			bundle, err := prices.Open(estimatetest.BundleOf(t, slices.Compact(slices.Sorted(slices.Values(services))), slices.Compact(slices.Sorted(slices.Values(regions))), only, localZonesOf), nil)
			if err != nil {
				t.Fatal(err)
			}
			built, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: bundle, At: estimatetest.At})
			if err != nil {
				t.Fatal(err)
			}
			// A region the price list does not hold is named with its bundle.
			got := strings.ReplaceAll(summary(built), built.BundleID, whole.BundleID)
			if want := summary(whole); got != want {
				t.Errorf("from the plan's needs:\n%s\nfrom the whole bundle:\n%s", got, want)
			}
			built.BundleID, built.ManifestSHA256 = whole.BundleID, whole.ManifestSHA256
			if got, want := rowsOf(t, built, data), rowsOf(t, whole, data); !bytes.Equal(got, want) {
				t.Errorf("the rows from the plan's needs differ:\n%s\nfrom the whole bundle:\n%s", got, want)
			}
		})
	}
}

func readGolden(t *testing.T, dir string) (*plan.Plan, *usage.File) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	file := &usage.File{}
	if text, err := os.ReadFile(filepath.Join(dir, "usage.yaml")); err == nil {
		if file, err = usage.Parse(text); err != nil {
			t.Fatal(err)
		}
	}
	return p, file
}

// TestNeedsNamesEachGroupOnceAndTheLocalZonesThePlanNames reads the groups
// two plans need. The load balancers of lb-typical need Elastic Load
// Balancing in Frankfurt and, for the one on a subnet in Istanbul, there.
// Balancers that face the internet need VPC's price of a public address too.
// The minimal plan's instance states no zone, so it needs EC2, and VPC for
// the public address it may have, in Frankfurt and the region's Local Zones,
// which tell whether its zone could change its price. A subnet of the plan
// in Istanbul needs both there by name.
func TestNeedsNamesEachGroupOnceAndTheLocalZonesThePlanNames(t *testing.T) {
	f := newFixture(t)
	needs := func(p *plan.Plan, file *usage.File) []string {
		t.Helper()
		found, _, err := Needs(p, f.mappings, file, estimatetest.At)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, need := range found {
			text := need.Service + " " + need.Location
			if need.LocalZones {
				text += " and its Local Zones"
			}
			got = append(got, text)
		}
		return got
	}
	p, file := readGolden(t, filepath.Join("testdata", "plans", "lb-typical"))
	if got, want := needs(p, file), []string{"AWSDataTransfer eu-central-1", "AWSDataTransfer eu-central-1-ist-1", "AWSELB eu-central-1", "AWSELB eu-central-1-ist-1", "AmazonVPC eu-central-1", "AmazonVPC eu-central-1-ist-1"}; !slices.Equal(got, want) {
		t.Errorf("lb-typical needs %q, want %q", got, want)
	}
	// Its subnets are free, so no resource of it waits for a mapping.
	if _, unmapped, err := Needs(p, f.mappings, file, estimatetest.At); err != nil || len(unmapped) != 0 {
		t.Errorf("unmapped %+v, %v, want none", unmapped, err)
	}
	p, file = readGolden(t, filepath.Join("testdata", "plans", "nodes-unknowns"))
	if _, unmapped, err := Needs(p, f.mappings, file, estimatetest.At); err != nil || !slices.ContainsFunc(unmapped, func(u Unmapped) bool { return u.Type == "terraform_data" }) {
		t.Errorf("unmapped %+v, %v: want the plan's terraform_data", unmapped, err)
	}

	minimal := readDocument(t, filepath.Join("testdata", "plans", "minimal"))
	p, file = readGolden(t, filepath.Join("testdata", "plans", "minimal"))
	if got, want := needs(p, file), []string{"AWSDataTransfer eu-central-1 and its Local Zones", "AmazonEC2 eu-central-1 and its Local Zones", "AmazonVPC eu-central-1 and its Local Zones"}; !slices.Equal(got, want) {
		t.Errorf("minimal needs %q, want %q", got, want)
	}
	var edge map[string]any
	for _, change := range readDocument(t, filepath.Join("testdata", "plans", "istanbul")).changes() {
		if change["address"] == "aws_subnet.edge" {
			edge = change
		}
	}
	if edge == nil {
		t.Fatal("the istanbul golden makes no aws_subnet.edge")
	}
	p, err := plan.Parse(minimal.with(append(minimal.changes(), edge)))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := needs(p, file), []string{"AWSDataTransfer eu-central-1 and its Local Zones", "AWSDataTransfer eu-central-1-ist-1", "AmazonEC2 eu-central-1 and its Local Zones", "AmazonEC2 eu-central-1-ist-1", "AmazonVPC eu-central-1 and its Local Zones", "AmazonVPC eu-central-1-ist-1"}; !slices.Equal(got, want) {
		t.Errorf("minimal with a subnet in Istanbul needs %q, want %q", got, want)
	}
}

// TestABuildForAPlanReadsOnlyThePairsItNeeds builds Elastic Load Balancing
// in Frankfurt and EC2 in Istanbul, though the fixture price list holds both
// services in both places: a plan's needs are pairs, not every service in
// every region it names.
func TestABuildForAPlanReadsOnlyThePairsItNeeds(t *testing.T) {
	only := map[[2]string]bool{{"AWSELB", "eu-central-1"}: true, {"AmazonEC2", "eu-central-1-ist-1"}: true}
	bundle, err := prices.Open(estimatetest.BundleOf(t, []string{"AWSELB", "AmazonEC2"}, []string{"eu-central-1", "eu-central-1-ist-1"}, only, nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	var read []string
	for _, source := range bundle.Manifest.Sources {
		read = append(read, source.Service+" "+source.Region)
	}
	slices.Sort(read)
	if want := []string{"AWSELB eu-central-1", "AmazonEC2 eu-central-1-ist-1"}; !slices.Equal(read, want) {
		t.Errorf("the build read %q, want %q", read, want)
	}
}
