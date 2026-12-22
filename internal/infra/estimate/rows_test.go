package estimate

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf8"

	"github.com/Costroid/costroid/internal/focusfile"
	"github.com/Costroid/costroid/internal/infra/mapping"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/usage"
)

func TestADescriptionPastTheContractDropsReasonsFromTheEnd(t *testing.T) {
	var reasons []string
	for range 12 {
		reasons = append(reasons, "availability_zone is not known until apply, so the prices are eu-central-1's")
	}
	notes := focusfile.Notes{Priced: &focusfile.Priced{BundleID: "0123456789abcdef", ManifestSHA256: strings.Repeat("a", 64), Quality: "defaulted_attribute"}}
	text := describe("aws_instance.web", notes, reasons)
	if utf8.RuneCountInString(text) > focusfile.MaxText || !strings.Contains(text, " more") {
		t.Errorf("%d characters: %s", utf8.RuneCountInString(text), text)
	}
	if !strings.Contains(text, "quality defaulted_attribute: ") || focusfile.Resource(text) != "aws_instance.web" {
		t.Errorf("%s names the resource %q", text, focusfile.Resource(text))
	}
	long := describe("module.a."+strings.Repeat("x", 600), notes, []string{"a; b"})
	if utf8.RuneCountInString(long) > focusfile.MaxText || strings.Contains(strings.TrimPrefix(long, "resource name "), "; b") {
		t.Errorf("a long address gave %d characters: %s", utf8.RuneCountInString(long), long)
	}
}

func TestTwoLongAddressesThatShareTheirStartNameTwoResources(t *testing.T) {
	notes := focusfile.Notes{Priced: &focusfile.Priced{BundleID: "0123456789abcdef", ManifestSHA256: strings.Repeat("a", 64), Quality: "complete"}}
	start := "module.edge." + strings.Repeat("x", 280)
	a := focusfile.Resource(describe(start+`["a"]`, notes, nil))
	b := focusfile.Resource(describe(start+`["b"]`, notes, nil))
	if a == b {
		t.Fatalf("two addresses read back as one name: %s", a)
	}
	for _, name := range []string{a, b} {
		if utf8.RuneCountInString(name) != keptAddress+16 || !strings.HasPrefix(name, start[:keptAddress]+"...#") {
			t.Errorf("a long address reads back as %q", name)
		}
	}
	if short := focusfile.Resource(describe("aws_instance.web", notes, nil)); short != "aws_instance.web" {
		t.Errorf("a short address reads back as %q", short)
	}
}

func TestAResourceInALocalZoneIsPricedThereAndAnUnknownZoneInItsRegion(t *testing.T) {
	f := newFixture(t)
	result, _ := f.run(t, "testdata/plans/istanbul")
	for _, resource := range result.Resources {
		for _, part := range resource.After {
			if part.Region != "eu-central-1-ist-1" {
				t.Errorf("%s %s is priced in %s", resource.Address, part.Component, part.Region)
			}
		}
	}
	result, _ = f.run(t, "testdata/plans/minimal")
	compute := result.Resources[0].After[0]
	if compute.Region != "eu-central-1" || !strings.Contains(strings.Join(compute.Reasons, ", "), "availability_zone defaulted to eu-central-1") {
		t.Errorf("an unknown zone gave %+v", compute)
	}
}

func TestARemovedResourceStatesWhatItCostAndARowAtZero(t *testing.T) {
	f := newFixture(t)
	result, data := f.run(t, "testdata/plans/update")
	rows := result.Rows(RowOptions{Source: "infrastructure", Plan: data})
	removed := rows[0]
	notes := focusfile.ReadNotes(removed.ChargeDescription)
	if removed.SkuMeter != "removed" || removed.ListCost.Sign() != 0 || notes.Prior.String() != "4" || notes.Change.String() != "-4" || notes.Resources != 3 {
		t.Errorf("the removed volume's row: %s %s %s", removed.SkuMeter, removed.ListCost, removed.ChargeDescription)
	}
}

func TestAPriceAttributesMarkedSensitivePickAreNeverNamed(t *testing.T) {
	f := newFixture(t)
	doc := readDocument(t, "testdata/plans/minimal")
	change := doc.changes()[0]
	inner := change["change"].(map[string]any)
	after := inner["after"].(map[string]any)
	after["instance_type"] = "secret9.large"
	inner["after_sensitive"] = map[string]any{"instance_type": true}
	result := estimateOf(t, f, doc.with([]map[string]any{change}), &usage.File{})
	resource := result.Resources[0]
	if len(resource.LeftOut) == 0 {
		t.Fatalf("an instance type no price states was priced: %+v", resource)
	}
	for _, left := range resource.LeftOut {
		if strings.Contains(left.Reason, "secret9") {
			t.Errorf("a sensitive value was named: %s", left.Reason)
		}
	}
	if !strings.Contains(resource.LeftOut[0].Reason, "sensitive") {
		t.Errorf("the reason is %q", resource.LeftOut[0].Reason)
	}
}

// TestAPriceInAnotherUnitThanTheMappingsIsLeftOut changes the unit the
// instance's compute part asks for: the price the bundle answers states
// Hours, so the part is left out, never priced in a unit it does not state.
func TestAPriceInAnotherUnitThanTheMappingsIsLeftOut(t *testing.T) {
	f := newFixture(t)
	files := fstest.MapFS{}
	err := fs.WalkDir(mappings.Files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(mappings.Files, path)
		if strings.HasSuffix(path, "aws_instance.yaml") {
			data = []byte(strings.Replace(string(data), "unit: Hours", "unit: Days", 1))
		}
		files[path] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.mappings, err = mapping.Load(files, nil); err != nil {
		t.Fatal(err)
	}
	result, _ := f.run(t, "testdata/plans/minimal")
	resource := result.Resources[0]
	if len(resource.After) != 0 || len(resource.LeftOut) == 0 || !strings.Contains(resource.LeftOut[0].Reason, "states the unit Hours, and the mapping prices Days") {
		t.Errorf("a part in another unit gave %+v", resource)
	}
}
