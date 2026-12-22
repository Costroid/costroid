package estimate

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/Costroid/costroid/internal/infra/estimate/estimatetest"
	"github.com/Costroid/costroid/internal/infra/mappings"
	"github.com/Costroid/costroid/internal/infra/plan"
	"github.com/Costroid/costroid/internal/infra/usage"
)

// azapiSetting and azapiType are what these tests read of plan.AzapiTypes.
type azapiSetting struct {
	From   string `yaml:"from"`
	Parent bool   `yaml:"parent"`
	To     string `yaml:"to"`
	On     string `yaml:"on"`
}

type azapiType struct {
	As       string                  `yaml:"as"`
	Settings map[string]azapiSetting `yaml:"settings"`
	Ignores  map[string]string       `yaml:"ignores"`
}

func azapiTypes(t *testing.T) map[string]azapiType {
	t.Helper()
	text, err := fs.ReadFile(mappings.Files, plan.AzapiTypes)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Types map[string]azapiType `yaml:"types"`
	}
	if err := yaml.Unmarshal(text, &file); err != nil {
		t.Fatal(err)
	}
	return file.Types
}

var (
	// ownPath is an attribute a mapping reads of its own resource.
	ownPath = regexp.MustCompile(`\b(?:attr|known|known_later|configured|values|quantities)\("([^"]+)"`)
	// otherPaths are the texts a mapping writes after another type, among
	// them the attributes it reads of a resource of that type.
	otherPaths = regexp.MustCompile(`"(azurerm_[a-z0-9_]+)"((?:, "[^"]*")+)`)
)

// TestEveryAttributeAPriceReadsHasItsPlaceInTheBody holds every attribute of
// azurerm that a mapping reads, of its own resource or of one it refers to,
// to a property of the body of each Azure type that makes the same thing, or
// to the reason there is none. A mapping that starts to read another
// attribute fails here until its property is found.
func TestEveryAttributeAPriceReadsHasItsPlaceInTheBody(t *testing.T) {
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	// Every resource has these, and they are not the body's.
	own := []string{"id", "location", "name", "tags"}
	reads := map[string]map[string]bool{}
	read := func(kind, path string) {
		if reads[kind] == nil {
			reads[kind] = map[string]bool{}
		}
		if !slices.Contains(own, path) {
			reads[kind][path] = true
		}
	}
	kinds := kindsOfAttributes(t)
	files, err := fs.Glob(mappings.Files, "azure/azurerm_*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no mapping of azurerm: %v", err)
	}
	for _, file := range files {
		text, err := fs.ReadFile(mappings.Files, file)
		if err != nil {
			t.Fatal(err)
		}
		kind := strings.TrimSuffix(filepath.Base(file), ".yaml")
		for _, match := range ownPath.FindAllStringSubmatch(string(text), -1) {
			read(kind, match[1])
		}
		for _, match := range otherPaths.FindAllStringSubmatch(string(text), -1) {
			for _, path := range strings.Split(strings.Trim(match[2], `, "`), `", "`) {
				if kinds[match[1]][indexed.ReplaceAllString(path, "[]")] != "" {
					read(match[1], path)
				}
			}
		}
	}
	makes := map[string]string{}
	for name, of := range azapiTypes(t) {
		if other, twice := makes[of.As]; twice {
			t.Errorf("%s and %s are both %s", name, other, of.As)
		}
		makes[of.As] = name
		_, priced := set.Lookup(azurerm, of.As)
		if _, free := set.Free(azurerm, of.As); !priced && !free {
			t.Errorf("%s is %s, which nothing prices or lists as free", name, of.As)
		}
		for path := range reads[of.As] {
			_, placed := of.Settings[path]
			if reason := of.Ignores[path]; placed == (reason != "") {
				t.Errorf("%s: a price reads %s of %s: give its property of the body, or the reason there is none", name, path, of.As)
			}
		}
		for path := range of.Ignores {
			if !reads[of.As][path] {
				t.Errorf("%s: says why %s has no property, and no price reads it", name, path)
			}
		}
	}
}

// TestAPlanOfAzapiCostsWhatTheSamePlanOfAzurermDoes writes the resources of
// every golden plan of Azure again as the azapi provider would, and holds
// each part of each to the price it has in the plan of azurerm.
func TestAPlanOfAzapiCostsWhatTheSamePlanOfAzurermDoes(t *testing.T) {
	f := newFixture(t)
	types := azapiTypes(t)
	var mu sync.Mutex
	compared := map[string]int{}
	eachGolden(t, func(t *testing.T, dir string) {
		if !strings.HasPrefix(filepath.Base(dir), "az-") || strings.HasPrefix(filepath.Base(dir), "az-azapi-") {
			return
		}
		data, err := os.ReadFile(filepath.Join(dir, "plan.json"))
		if err != nil {
			t.Fatal(err)
		}
		stated, err := os.ReadFile(filepath.Join(dir, "usage.yaml"))
		if err != nil {
			stated = []byte("version: 1\n")
		}
		written, renamed := asAzapi(t, data, types)
		if len(renamed) == 0 {
			return
		}
		statedAgain := string(stated)
		for from, to := range renamed {
			statedAgain = regexp.MustCompile(regexp.QuoteMeta(from)+`\b`).ReplaceAllString(statedAgain, to)
		}
		was, is := map[string]Resource{}, map[string]Resource{}
		for _, side := range []struct {
			plan, usage []byte
			into        map[string]Resource
		}{{data, stated, was}, {written, []byte(statedAgain), is}} {
			p, err := plan.Parse(side.plan)
			if err != nil {
				t.Fatalf("%s: %v", dir, err)
			}
			u, err := usage.Parse(side.usage)
			if err != nil {
				t.Fatalf("%s: %v\n%s", dir, err, side.usage)
			}
			result, err := Run(Options{Plan: p, Mappings: f.mappings, Usage: u, Bundle: f.bundle, At: estimatetest.At})
			if err != nil {
				t.Fatalf("%s: %v", dir, err)
			}
			for _, resource := range result.Resources {
				side.into[resource.Address] = resource
			}
		}
		for address, before := range was {
			again := address
			for from, to := range renamed {
				again = regexp.MustCompile(regexp.QuoteMeta(from)+`\b`).ReplaceAllString(again, to)
			}
			after, ok := is[again]
			if !ok {
				t.Fatalf("%s: %s is not in the plan written again", dir, again)
			}
			if again != address {
				mu.Lock()
				compared[before.Type]++
				mu.Unlock()
			}
			if a, b := costsOf(before), costsOf(after); a != b || (before.Free != "") != (after.Free != "") {
				t.Errorf("%s: %s as azurerm:\n%s\nas azapi:\n%s%s", dir, address, a, b, after.Unsupported)
			}
		}
	})
	if raceSlowdown != 1 {
		return // Some goldens are left out, so not every type is compared.
	}
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	for name, of := range types {
		if _, priced := set.Lookup(azurerm, of.As); priced && compared[of.As] == 0 {
			t.Errorf("no golden plan holds a %s to compare %s with", of.As, name)
		}
	}
}

// TestTheGuideListsTheAzureTypesWithAPrice holds the table of the guide to
// the types a mapping prices, its count to the others, and its example to a
// resource of a golden plan.
func TestTheGuideListsTheAzureTypesWithAPrice(t *testing.T) {
	text, err := os.ReadFile("../../../docs/infrastructure.md")
	if err != nil {
		t.Fatal(err)
	}
	set, err := shipped()
	if err != nil {
		t.Fatal(err)
	}
	configuration, err := os.ReadFile("testdata/plans/az-azapi-typical/main.tf")
	if err != nil {
		t.Fatal(err)
	}
	example := regexp.MustCompile("(?ms)^```hcl\n(resource \"azapi_resource\" .*?^}\n)```$").FindSubmatch(text)
	if example == nil || !bytes.Contains(configuration, example[1]) {
		t.Error("the guide's example is no resource of az-azapi-typical")
	}
	listed := map[string]string{}
	for _, row := range regexp.MustCompile("(?m)^\\| `(Microsoft\\.[^`]+)` \\| `(azurerm_[a-z0-9_]+)` \\|$").FindAllStringSubmatch(string(text), -1) {
		listed[row[1]] = row[2]
	}
	priced := map[string]string{}
	others := 0
	for name, of := range azapiTypes(t) {
		if _, ok := set.Lookup(azurerm, of.As); ok {
			priced[name] = of.As
		} else {
			others++
		}
	}
	if !maps.Equal(listed, priced) {
		t.Errorf("the guide lists %v, and the types with a price are %v", listed, priced)
	}
	if others <= 110 || !strings.Contains(string(text), "More than 110 others have no charge of their own") {
		t.Errorf("%d other types are read, and the guide counts more than 110 of them", others)
	}
}

// costsOf writes what a resource's parts cost before and after the change.
func costsOf(r Resource) string {
	var out strings.Builder
	for _, side := range [][]Priced{r.Before, r.After} {
		for _, part := range side {
			out.WriteString(part.Component + ": " + part.SkuPriceID + ", " + part.Quantity.String() + " x " + part.UnitPrice.String() + " in " + part.Region + "\n")
		}
		out.WriteString("--\n")
	}
	return out.String()
}

// asAzapi writes a plan's resources of the azurerm types that types names as
// the azapi provider would, and answers the new address of each. An attribute
// the configuration does not give is not in the body, as Azure fills it in.
func asAzapi(t *testing.T, data []byte, types map[string]azapiType) ([]byte, map[string]string) {
	t.Helper()
	names := map[string]string{}
	for name, of := range types {
		names[of.As] = name
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	renamed := map[string]string{}
	configs := map[string]map[string]any{}
	var walk func(prefix string, module map[string]any)
	walk = func(prefix string, module map[string]any) {
		for _, r := range list(module["resources"]) {
			configs[prefix+r["address"].(string)] = r
		}
		for name, call := range object(module["module_calls"]) {
			walk(prefix+"module."+name+".", object(object(call)["module"]))
		}
	}
	walk("", object(object(doc["configuration"])["root_module"]))
	written := map[string]bool{}
	for _, change := range list(doc["resource_changes"]) {
		kind := change["type"].(string)
		name, listed := names[kind]
		if !listed || change["mode"] != "managed" {
			continue
		}
		of := types[name]
		from := kind + "." + change["name"].(string)
		renamed[from] = "azapi_resource." + kind + "_" + change["name"].(string)
		change["type"], change["provider_name"] = "azapi_resource", "registry.terraform.io/azure/azapi"
		at := indexed.ReplaceAllString(regexp.MustCompile(`\["[^"]*"\]`).ReplaceAllString(change["address"].(string), ""), "")
		config := configs[at]
		given := object(config["expressions"])
		of.write(name, object(change["change"]), given)
		if config == nil || written[at] {
			continue
		}
		written[at] = true
		config["type"] = "azapi_resource"
		config["expressions"] = of.expressions(given)
	}
	text, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	// Longer names first, so that a name that starts another is not taken
	// for it.
	for _, from := range slices.SortedFunc(maps.Keys(renamed), func(a, b string) int { return len(b) - len(a) }) {
		text = regexp.MustCompile(`\b`+regexp.QuoteMeta(from)+`\b`).ReplaceAll(text, []byte(renamed[from]))
	}
	return text, renamed
}

// write turns a change of the azurerm type into one of azapi's.
func (of azapiType) write(name string, change, given map[string]any) {
	for _, side := range []string{"before", "after"} {
		if change[side] == nil {
			continue
		}
		values, unknown := object(change[side]), map[string]any{}
		if side == "after" {
			unknown = object(change["after_unknown"])
		}
		body, bodyLater := map[string]any{}, map[string]any{}
		out := map[string]any{"type": name + "@2024-05-01", "id": values["id"], "name": values["name"], "location": values["location"], "body": body}
		later := map[string]any{"body": bodyLater, "id": unknown["id"], "location": unknown["location"], "name": unknown["name"]}
		for _, attribute := range slices.Sorted(maps.Keys(of.Settings)) {
			setting := of.Settings[attribute]
			top, inner, nested := strings.Cut(attribute, "[")
			_, configured := given[top]
			switch {
			case setting.Parent:
			case nested:
				_, inner, _ = strings.Cut(inner, "].")
				blocks, laters := list(values[top]), list(unknown[top])
				if !strings.Contains(setting.From, "[].") {
					if len(blocks) > 0 && blocks[0][inner] != nil {
						place(body, setting.From, blocks[0][inner])
					}
					continue
				}
				at, property, _ := strings.Cut(setting.From, "[].")
				items, itemsLater := make([]any, len(blocks)), make([]any, len(blocks))
				for i, block := range blocks {
					item, itemLater := map[string]any{}, map[string]any{}
					if block[inner] != nil && block[inner] != "" {
						place(item, property, block[inner])
					}
					// Azure answers one no configuration gives it.
					if i < len(laters) && laters[i][inner] == true && len(refsIn(object(itemAt(given[top], i))[inner])) > 0 {
						place(itemLater, property, true)
					}
					items[i], itemsLater[i] = item, itemLater
				}
				place(body, at, items)
				place(bodyLater, at, itemsLater)
			case unknown[top] == true:
				if configured {
					place(bodyLater, setting.From, true)
				}
			case setting.On != "":
				if values[top] == true {
					place(body, setting.From, setting.On)
				}
			case values[top] != nil && values[top] != "":
				value := values[top]
				if setting.From == "sku.name" && of.As == "azurerm_storage_account" {
					version := ""
					if values["provisioned_billing_model_version"] == "V2" {
						version = "V2"
					}
					tier, _ := values["account_tier"].(string)
					replication, _ := values["account_replication_type"].(string)
					if tier == "" || replication == "" {
						// Half a name is one that waits for the apply.
						place(bodyLater, setting.From, true)
						continue
					}
					value = tier + version + "_" + replication
				}
				place(body, setting.From, value)
			}
		}
		if of.As == "azurerm_log_analytics_solution" {
			if solution, ok := values["solution_name"].(string); ok {
				place(body, "plan.product", "OMSGallery/"+solution)
			}
		}
		change[side] = out
		if side == "after" {
			change["after_unknown"] = later
		}
	}
	change["before_sensitive"], change["after_sensitive"] = false, false
}

// expressions writes the configuration's expressions as azapi's: what the
// whole body refers to stands in one list.
func (of azapiType) expressions(given map[string]any) map[string]any {
	out := map[string]any{}
	if location := given["location"]; location != nil {
		out["location"] = location
	}
	var refs []any
	for _, attribute := range slices.Sorted(maps.Keys(given)) {
		found := refsIn(given[attribute])
		switch setting := of.Settings[attribute]; {
		case setting.Parent:
			out["parent_id"] = map[string]any{"references": found}
		case attribute != "location" && attribute != "name" && attribute != "resource_group_name":
			refs = append(refs, found...)
		}
	}
	out["body"] = map[string]any{}
	if len(refs) > 0 {
		out["body"] = map[string]any{"references": refs}
	}
	return out
}

// itemAt is the item of a list at an index, nil past its end.
func itemAt(value any, index int) any {
	items, _ := value.([]any)
	if index >= len(items) {
		return nil
	}
	return items[index]
}

func refsIn(expression any) []any {
	switch e := expression.(type) {
	case map[string]any:
		if refs, ok := e["references"].([]any); ok {
			return refs
		}
		var out []any
		for _, key := range slices.Sorted(maps.Keys(e)) {
			out = append(out, refsIn(e[key])...)
		}
		return out
	case []any:
		var out []any
		for _, inner := range e {
			out = append(out, refsIn(inner)...)
		}
		return out
	}
	return nil
}

// place sets the property at path of a body.
func place(body map[string]any, path string, value any) {
	names := strings.Split(path, ".")
	for _, name := range names[:len(names)-1] {
		inner, ok := body[name].(map[string]any)
		if !ok {
			inner = map[string]any{}
			body[name] = inner
		}
		body = inner
	}
	body[names[len(names)-1]] = value
}

func object(value any) map[string]any {
	m, _ := value.(map[string]any)
	return m
}

func list(value any) []map[string]any {
	items, _ := value.([]any)
	out := make([]map[string]any, len(items))
	for i, item := range items {
		out[i] = object(item)
	}
	return out
}
