package main

import (
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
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
	for _, name := range names {
		switch path.Base(name) {
		case mapping.SharedTables:
			continue
		case mapping.FreeTypes:
			if !strings.Contains(page, "(../internal/infra/mappings/"+name+")") {
				t.Errorf("docs/infrastructure.md does not link %s", name)
			}
			continue
		}
		kind := strings.TrimSuffix(path.Base(name), ".yaml")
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
