package estimate

import (
	"fmt"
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
// golden, a bundle of only the groups Needs names, and holds the estimate
// from it to the estimate from the whole fixture bundle: every part priced at
// the same price and quantity, and every part left out still left out. Only
// the quality of a part whose zone the plan does not tell may differ, since
// a bundle of a plan's needs holds a Local Zone only where the plan names one.
func TestABundleOfAPlansNeedsPricesWhatTheWholeBundlePrices(t *testing.T) {
	f := newFixture(t)
	for _, dir := range goldens(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			whole, _ := f.run(t, dir)
			p, file := readGolden(t, dir)
			needs, _, err := Needs(p, f.mappings, file, estimatetest.At)
			if err != nil {
				t.Fatal(err)
			}
			only := map[[2]string]bool{}
			var services, regions []string
			for _, need := range needs {
				if need.Provider != "aws" || need.Class != prices.ClassOnDemand {
					t.Fatalf("a golden needs %+v", need)
				}
				only[[2]string{need.Service, need.Location}] = true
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
			bundle, err := prices.Open(estimatetest.BundleOf(t, slices.Compact(slices.Sorted(slices.Values(services))), slices.Compact(slices.Sorted(slices.Values(regions))), only), nil)
			if err != nil {
				t.Fatal(err)
			}
			built, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: file, Bundle: bundle, At: estimatetest.At})
			if err != nil {
				t.Fatal(err)
			}
			if got, want := priced(built), priced(whole); got != want {
				t.Errorf("from the plan's needs:\n%s\nfrom the whole bundle:\n%s", got, want)
			}
		})
	}
}

// priced is each resource's parts as their prices and quantities, and the
// parts left out, without their quality.
func priced(r *Result) string {
	var b strings.Builder
	for _, resource := range r.Sorted() {
		fmt.Fprintf(&b, "%s unsupported=%t\n", resource.Address, resource.Unsupported != "")
		for _, side := range [][]Priced{resource.Before, resource.After} {
			for _, part := range side {
				fmt.Fprintf(&b, "  %s %s %s x %s = %s\n", part.Component, part.SkuPriceID, part.UnitPrice, part.Quantity, part.Cost)
			}
		}
		for _, left := range resource.LeftOut {
			fmt.Fprintf(&b, "  left out %s\n", left.Component)
		}
	}
	return b.String()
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
// The minimal plan's instance needs EC2 in Frankfurt alone, until the plan
// also makes a subnet in Istanbul: the instance's zone could then be there,
// so EC2 in Istanbul is needed too.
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
			got = append(got, need.Service+" "+need.Location)
		}
		return got
	}
	p, file := readGolden(t, filepath.Join("testdata", "plans", "lb-typical"))
	if got, want := needs(p, file), []string{"AWSELB eu-central-1", "AWSELB eu-central-1-ist-1"}; !slices.Equal(got, want) {
		t.Errorf("lb-typical needs %q, want %q", got, want)
	}
	_, unmapped, err := Needs(p, f.mappings, file, estimatetest.At)
	if err != nil || !slices.ContainsFunc(unmapped, func(u Unmapped) bool { return u.Type == "aws_subnet" }) {
		t.Errorf("unmapped %+v, %v: want the plan's subnets", unmapped, err)
	}

	minimal := readDocument(t, filepath.Join("testdata", "plans", "minimal"))
	p, file = readGolden(t, filepath.Join("testdata", "plans", "minimal"))
	if got, want := needs(p, file), []string{"AmazonEC2 eu-central-1"}; !slices.Equal(got, want) {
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
	p, err = plan.Parse(minimal.with(append(minimal.changes(), edge)))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := needs(p, file), []string{"AmazonEC2 eu-central-1", "AmazonEC2 eu-central-1-ist-1"}; !slices.Equal(got, want) {
		t.Errorf("minimal with a subnet in Istanbul needs %q, want %q", got, want)
	}
}

// TestABuildForAPlanReadsOnlyThePairsItNeeds builds Elastic Load Balancing
// in Frankfurt and EC2 in Istanbul, though the fixture price list holds both
// services in both places: a plan's needs are pairs, not every service in
// every region it names.
func TestABuildForAPlanReadsOnlyThePairsItNeeds(t *testing.T) {
	only := map[[2]string]bool{{"AWSELB", "eu-central-1"}: true, {"AmazonEC2", "eu-central-1-ist-1"}: true}
	bundle, err := prices.Open(estimatetest.BundleOf(t, []string{"AWSELB", "AmazonEC2"}, []string{"eu-central-1", "eu-central-1-ist-1"}, only), nil)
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
