package main

import (
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/prices/aws"
)

// TestTheInfrastructurePageNamesEveryTypeAMappingPrices finds each resource
// type a shipped mapping prices in docs/infrastructure.md, a link to each
// list of the types with no charge of their own, and the page's
// steps for the Google key and its word that Google's prices are not yet
// checked against the live API.
func TestTheInfrastructurePageNamesEveryTypeAMappingPrices(t *testing.T) {
	page := readFile(t, filepath.Join(repositoryRoot, "docs", "infrastructure.md"))
	names, err := fs.Glob(mappings.Files, "*/*.yaml")
	if err != nil || len(names) == 0 {
		t.Fatalf("no mappings: %v", err)
	}
	azures, err := fs.Glob(mappings.Files, "azure/azapi/*/*.yaml")
	if err != nil || len(azures) == 0 {
		t.Fatalf("no mapping of a type of Azure's own: %v", err)
	}
	for _, name := range append(names, azures...) {
		switch path.Base(name) {
		case mapping.SharedTables:
			continue
		case mapping.FreeTypes:
			if !strings.Contains(page, "(../internal/infra/mappings/"+name+")") {
				t.Errorf("docs/infrastructure.md does not link %s", name)
			}
			continue
		}
		kind := strings.TrimSuffix(strings.TrimPrefix(name, "azure/azapi/"), ".yaml")
		if !strings.HasPrefix(name, "azure/azapi/") {
			kind = strings.TrimSuffix(path.Base(name), ".yaml")
		}
		if !strings.Contains(page, "`"+kind+"`") {
			t.Errorf("docs/infrastructure.md does not name %s", kind)
		}
	}
	for _, want := range []string{
		"#### Make a Google API key",
		"`COSTROID_GCP_API_KEY`",
		"Google's prices have not yet been checked against the live API.",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("docs/infrastructure.md does not say %q", want)
		}
	}
}

// TestABuildReadsEveryServiceAnAWSMappingPrices holds the services `prices
// build` reads of AWS when none is named to those the shipped mappings take
// prices from, and docs/prices.md to the same list: a service that one of them
// leaves out has no price for whoever builds a bundle without a plan. A build
// of Azure or Google reads fewer services on purpose, and the page says which.
func TestABuildReadsEveryServiceAnAWSMappingPrices(t *testing.T) {
	page := readFile(t, filepath.Join(repositoryRoot, "docs", "prices.md"))
	names, err := fs.Glob(mappings.Files, "aws/*.yaml")
	if err != nil || len(names) == 0 {
		t.Fatalf("no mappings: %v", err)
	}
	service := regexp.MustCompile(`(?m)^    service: (\w+)$`)
	for _, name := range names {
		for _, found := range service.FindAllStringSubmatch(readFile(t, filepath.Join(repositoryRoot, "internal", "infra", "mappings", filepath.FromSlash(name))), -1) {
			if !slices.Contains(aws.Services, found[1]) {
				t.Errorf("%s takes prices from %s, which a build does not read unless it is named", name, found[1])
			}
		}
	}
	for _, s := range aws.Services {
		if !strings.Contains(page, "`"+s+"`") {
			t.Errorf("docs/prices.md does not say that a build reads %s", s)
		}
	}
}
