package mapping_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// TestEveryShippedProgramCostsUnderATenthOfTheLimit makes the shipped
// mappings' programs with a tenth of CostLimit and runs each on every golden
// plan, with and without its usage file, and with and without a Local Zone in
// the prices. No part may run out of cost.
func TestEveryShippedProgramCostsUnderATenthOfTheLimit(t *testing.T) {
	restore := mapping.SetCostLimit(mapping.CostLimit / 10)
	defer restore()
	set, err := mapping.Load(mappings.Files)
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
							value, ok := file.Lookup(resource.Address, resource.Type, key)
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
				}
			}
		}
	}
	if ran == 0 {
		t.Fatal("no program ran")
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
