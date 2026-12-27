package estimate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestASpotRequestIsPricedAsItsInstance makes each aws_instance of the goldens
// an aws_spot_instance_request, which takes the same attributes. Each part has
// the same price and quantity as the instance's, and the same parts are left
// out. The hours alone have another name, and say what share of the On-Demand
// price they take. The goldens of Spot instances are left aside, as a request
// has no market options, those of instances made from a launch template, which
// the provider does not hand to a request, and those of CloudFormation and
// Pulumi, which name it otherwise.
func TestASpotRequestIsPricedAsItsInstance(t *testing.T) {
	f := newFixture(t)
	read := func(t *testing.T, dir, kind string) []Resource {
		doc := readDocument(t, dir)
		// A request that the plan has itself stands beside no instance.
		if changes, ok := doc["resource_changes"].([]any); ok {
			doc["resource_changes"] = slices.DeleteFunc(changes, func(change any) bool {
				return change.(map[string]any)["type"] == "aws_spot_instance_request"
			})
		}
		data, err := json.Marshal(retyped(map[string]any(doc), kind))
		if err != nil {
			t.Fatal(err)
		}
		text, _ := os.ReadFile(filepath.Join(dir, "usage.yaml"))
		file := &usage.File{}
		if len(text) > 0 {
			if file, err = usage.Parse([]byte(strings.ReplaceAll(string(text), "aws_instance", kind))); err != nil {
				t.Fatal(err)
			}
		}
		result := estimateOf(t, f, []byte(strings.ReplaceAll(string(data), "aws_instance.", kind+".")), file)
		return slices.DeleteFunc(result.Sorted(), func(r Resource) bool { return r.Type != kind })
	}
	var seen atomic.Int64
	eachGolden(t, func(t *testing.T, dir string) {
		name := filepath.Base(dir)
		if doc := readDocument(t, dir); strings.HasPrefix(name, "spot-") || strings.HasPrefix(name, "instance-templates") || doc.ofStack() || doc.ofPreview() {
			return
		}
		instances, requests := read(t, dir, "aws_instance"), read(t, dir, "aws_spot_instance_request")
		if len(instances) != len(requests) {
			t.Fatalf("%s: %d instances and %d requests", dir, len(instances), len(requests))
		}
		for n, instance := range instances {
			want, got := statedBy(instance), statedBy(requests[n])
			if !slices.Equal(got, want) {
				t.Errorf("%s: %s is priced as\n%s\nand as a request as\n%s", dir, instance.Address, strings.Join(want, "\n"), strings.Join(got, "\n"))
			}
			seen.Add(1)
		}
	})
	// The third of the goldens the race detector holds changes with each golden
	// added, and how many instances it has says nothing.
	if raceSlowdown == 1 && seen.Load() < 40 {
		t.Errorf("the goldens hold %d instances, too few to compare", seen.Load())
	}
}

// retyped is the document with each aws_instance of another type, at the
// version of that type's schema.
func retyped(value any, kind string) any {
	switch value := value.(type) {
	case map[string]any:
		copied := map[string]any{}
		for key, inner := range value {
			copied[key] = retyped(inner, kind)
		}
		if value["type"] == "aws_instance" {
			copied["type"] = kind
			if _, ok := value["schema_version"]; ok && kind != "aws_instance" {
				copied["schema_version"] = 0
			}
		}
		return copied
	case []any:
		copied := make([]any, len(value))
		for n, inner := range value {
			copied[n] = retyped(inner, kind)
		}
		return copied
	}
	return value
}

// statedBy are the lines that say what a resource's parts cost and which are
// left out, with the hours of a request named as an instance's.
func statedBy(r Resource) []string {
	named := func(name string) string { return strings.ReplaceAll(name, "spot compute", "compute") }
	var out []string
	for _, side := range [][]Priced{r.Before, r.After} {
		for _, part := range side {
			out = append(out, strings.Join([]string{named(part.Component), part.Region, part.SkuPriceID, part.Quantity.String(), part.Cost.String()}, " "))
		}
		out = append(out, "")
	}
	for _, left := range r.LeftOut {
		if left.Component != "spot prices" {
			out = append(out, "left out "+named(left.Component))
		}
	}
	return out
}
