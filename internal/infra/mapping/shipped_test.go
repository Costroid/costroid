package mapping_test

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
	"go.yaml.in/yaml/v3"
)

// TestEveryShippedProgramCostsUnderATenthOfTheLimit makes the shipped
// mappings' programs with a tenth of CostLimit and runs each on every golden
// plan, with and without its usage file, and with and without a Local Zone in
// the prices. No part may run out of cost.
func TestEveryShippedProgramCostsUnderATenthOfTheLimit(t *testing.T) {
	restore := mapping.SetCostLimit(mapping.CostLimit / 10)
	defer restore()
	set, err := mapping.Load(mappings.Files, nil)
	if err != nil {
		t.Fatal(err)
	}
	dirs, err := filepath.Glob(filepath.Join("..", "estimate", "testdata", "plans", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no golden plans: %v", err)
	}
	ran := 0
	for _, dir := range dirs {
		data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
		if err != nil {
			t.Fatal(err)
		}
		p, err := plan.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		files := []*usage.File{{}}
		if text, err := os.ReadFile(filepath.Join(dir, "usage.yaml")); err == nil {
			file, err := usage.Parse(text)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, file)
		}
		for _, resource := range p.Resources {
			m, mapped := set.Lookup(resource.Provider, resource.Type)
			if !mapped || resource.Deletes() {
				continue
			}
			for _, file := range files {
				for _, localZones := range []bool{false, true} {
					in := mapping.Input{
						Address: resource.Address, Type: resource.Type, After: resource.After, MonthHours: 744, Region: "eu-central-1",
						HasLocalZone: func(string) bool { return localZones },
						At:           time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC),
						Subnets: func(paths ...string) ([]string, bool) {
							return p.SubnetZones(resource, resource.After, paths...)
						},
						Usage: func(key string) (mapping.Value, bool) {
							value, ok := file.Lookup(usage.Of{Address: resource.Address, Type: resource.Type}, key)
							return mapping.Value{Number: value.Number, Text: value.Text, From: value.From}, ok
						},
					}
					parts, err := m.Evaluate(in)
					if err != nil {
						t.Fatal(err)
					}
					for _, part := range parts {
						ran++
						if strings.Contains(part.Unsupported, "cost") {
							t.Errorf("%s %s: %s", resource.Address, part.Component, part.Unsupported)
						}
					}
					if _, err := m.Unpriced(in); err != nil {
						t.Fatal(err)
					}
					for remedy := range m.Remedies {
						ran++
						if _, why, err := m.RemedyValue(remedy, in); err != nil || strings.Contains(why, "cost limit") {
							t.Errorf("%s %s: %s, %v", resource.Address, remedy, why, err)
						}
					}
				}
			}
		}
	}
	if ran == 0 {
		t.Fatal("no program ran")
	}
}

// TestEveryVMSizeIsPricedByItsSystem reads the shipped mappings of Azure: a
// part that asks for a VM size by its armSkuName says which system it runs,
// as Azure sells one size under several products. A dedicated host has a SKU
// and no system.
func TestEveryVMSizeIsPricedByItsSystem(t *testing.T) {
	names, err := fs.Glob(mappings.Files, "azure/azurerm_*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	asked := 0
	for _, name := range names {
		text, err := fs.ReadFile(mappings.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Components []struct {
				Name     string            `yaml:"name"`
				Service  string            `yaml:"service"`
				Where    map[string]string `yaml:"where"`
				VMSystem string            `yaml:"vm_system"`
			} `yaml:"components"`
		}
		if err := yaml.Unmarshal(text, &m); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, c := range m.Components {
			if c.Service != "Virtual Machines" || c.Where["armSkuName"] == "" || name == "azure/azurerm_dedicated_host.yaml" {
				continue
			}
			asked++
			if c.VMSystem == "" {
				t.Errorf("%s: %s asks for a VM size and states no vm_system", name, c.Name)
			}
		}
	}
	if asked == 0 {
		t.Error("no mapping asks for a VM size")
	}
}

// TestAnALBIsAnLB holds aws_alb's mapping to aws_lb's: the provider names one
// resource type twice, and the two files differ only in the type.
func TestAnALBIsAnLB(t *testing.T) {
	lb, err := mappings.Files.ReadFile("aws/aws_lb.yaml")
	if err != nil {
		t.Fatal(err)
	}
	alb, err := mappings.Files.ReadFile("aws/aws_alb.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Replace(string(alb), "\ntype: aws_alb\n", "\ntype: aws_lb\n", 1) != string(lb) {
		t.Error("aws/aws_alb.yaml says more than aws/aws_lb.yaml with another type")
	}
}

// TestEveryRegionAzureDataCanGoToHasAContinent holds the regions that each
// Azure mapping's cross_region_to takes to those of the shared table of
// continents, which pick the price: a region in one and not the other would
// be refused, or read and never priced. Every continent of the table has the
// name the price of data to another one gives it. The mappings price that
// data by the same expressions.
func TestEveryRegionAzureDataCanGoToHasAContinent(t *testing.T) {
	read := func(name string) (file struct {
		Usage map[string]struct {
			Values []string `yaml:"values"`
		} `yaml:"usage"`
		Tables     map[string]mapping.Table `yaml:"tables"`
		Let        map[string]string        `yaml:"let"`
		Components []map[string]any         `yaml:"components"`
	}) {
		t.Helper()
		text, err := fs.ReadFile(mappings.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(text, &file); err != nil {
			t.Fatal(err)
		}
		return file
	}
	tables := read("azure/" + mapping.SharedTables).Tables
	regions := slices.Sorted(maps.Keys(tables["continent"].Values))
	for region, continent := range tables["continent"].Values {
		if tables["sending_continent"].Values[continent] == "" {
			t.Errorf("%s is in %q, which sending_continent does not hold", region, continent)
		}
	}
	names, err := fs.Glob(mappings.Files, "azure/azurerm_*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	first := map[string]map[string]any{}
	for _, name := range names {
		file := read(name)
		to, sends := file.Usage["cross_region_to"]
		if !sends {
			continue
		}
		if !slices.Equal(slices.Sorted(slices.Values(to.Values)), regions) {
			t.Errorf("%s: cross_region_to takes %q, and the table of continents holds %q", name, to.Values, regions)
		}
		for _, component := range []string{"data to another region", "data to another continent"} {
			at := slices.IndexFunc(file.Components, func(c map[string]any) bool { return c["name"] == component })
			if at < 0 {
				t.Fatalf("%s: takes cross_region_to and prices no %s", name, component)
			}
			part := file.Components[at]
			part["here"], part["one_continent"] = file.Let["here"], file.Let["one_continent"]
			if first[component] == nil {
				first[component] = part
			} else if !reflect.DeepEqual(part, first[component]) {
				t.Errorf("%s prices %s by %v, and another mapping by %v", name, component, part, first[component])
			}
		}
	}
	if len(first) == 0 {
		t.Error("no Azure mapping prices data to another region")
	}
}

// eksTables reads the version tables of the EKS mapping.
func eksTables(t *testing.T) (standard, extended map[string]time.Time) {
	t.Helper()
	text, err := fs.ReadFile(mappings.Files, "aws/aws_eks_cluster.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Tables map[string]mapping.Table `yaml:"tables"`
	}
	if err := yaml.Unmarshal(text, &file); err != nil {
		t.Fatal(err)
	}
	read := func(name string) map[string]time.Time {
		out := map[string]time.Time{}
		for version, moment := range file.Tables[name].Values {
			at, err := time.Parse(time.RFC3339, moment)
			if err != nil {
				t.Fatalf("%s %s: %v", name, version, err)
			}
			out[version] = at
		}
		return out
	}
	return read("standard_support_ends"), read("extended_support_ends")
}

// TestEKSExtendedSupportEndsAYearAfterStandardSupport holds the two tables
// to AWS's rule: each version's extended support lasts 12 months after its
// standard support ends.
func TestEKSExtendedSupportEndsAYearAfterStandardSupport(t *testing.T) {
	standard, extended := eksTables(t)
	if len(standard) == 0 || len(standard) != len(extended) {
		t.Fatalf("%d versions end standard support and %d extended support", len(standard), len(extended))
	}
	for version, ends := range standard {
		if !extended[version].Equal(ends.AddDate(1, 0, 0)) {
			t.Errorf("%s: standard support ends %s and extended support %s", version, ends, extended[version])
		}
	}
}

// TestTheEKSVersionTableIsCurrent runs in the weekly schema job, which sets
// COSTROID_CHECK_TABLES. AWS adds a Kubernetes version about every four
// months, and standard support lasts 14 months, so when the newest version
// of the table leaves standard support within 10 months a newer one is out:
// read the Kubernetes versions page again and add it. Until then, a cluster
// of a version the table does not hold prices its cluster hours and leaves
// extended support out by name.
func TestTheEKSVersionTableIsCurrent(t *testing.T) {
	if os.Getenv("COSTROID_CHECK_TABLES") == "" {
		t.Skip("the weekly schema job sets COSTROID_CHECK_TABLES")
	}
	standard, _ := eksTables(t)
	var newest string
	for version, ends := range standard {
		if newest == "" || ends.After(standard[newest]) {
			newest = version
		}
	}
	if due := standard[newest].AddDate(0, -10, 0); time.Now().After(due) {
		t.Errorf("the newest version of the EKS table, %s, leaves standard support on %s: a newer version is likely out since %s, so add it from the Kubernetes versions page", newest, standard[newest].Format("2006-01-02"), due.Format("2006-01-02"))
	}
}

// TestASetForAPlansTypesPricesThemAndKnowsTheRest loads two types of the
// shipped mappings: they answer as the whole set's do, the set still knows
// every other type and its usage keys, and a type nobody named is refused
// aloud, never priced as nothing. A type stays refused once its usage keys are
// read.
func TestASetForAPlansTypesPricesThemAndKnowsTheRest(t *testing.T) {
	set, err := mapping.Load(mappings.Files, []string{"aws_instance", "azurerm_public_ip", "aws_no_such_type"})
	if err != nil {
		t.Fatal(err)
	}
	for provider, resourceType := range map[string]string{"hashicorp/aws": "aws_instance", "hashicorp/azurerm": "azurerm_public_ip"} {
		if m, ok := set.Lookup(provider, resourceType); !ok || m.Type != resourceType {
			t.Errorf("%s has no mapping", resourceType)
		}
	}
	if _, ok := set.Lookup("hashicorp/aws", "aws_no_such_type"); ok {
		t.Error("a type no mapping prices has one")
	}
	if known, mapped := set.Declared("aws_db_proxy_target", "vcpus"); !known || !mapped {
		t.Errorf("vcpus of aws_db_proxy_target: known %t, mapped %t", known, mapped)
	}
	if known, mapped := set.Declared("aws_eks_cluster", "no_such_key"); known || !mapped {
		t.Errorf("no_such_key of aws_eks_cluster: known %t, mapped %t", known, mapped)
	}
	if set.Reads("no_such_key") {
		t.Error("a mapping reads no_such_key")
	}
	if !set.Reads("acu_hours") {
		t.Error("no mapping reads acu_hours")
	}
	if _, ok := set.Free("hashicorp/aws", "aws_db_proxy"); !ok {
		t.Error("aws_db_proxy is not free")
	}
	defer func() {
		if said, _ := recover().(string); !strings.Contains(said, "aws/aws_eks_cluster.yaml was not compiled") {
			t.Errorf("a type nobody named: %q", said)
		}
	}()
	set.Lookup("hashicorp/aws", "aws_eks_cluster")
}
